// Package ai streams chat completions from a user-configured model service.
// Both Anthropic's Messages API and the OpenAI-compatible chat completions
// API are supported, which covers Anthropic, DeepSeek, Moonshot, Ollama and
// most other providers.
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/netproxy"
)

// The two wire formats a provider may speak.
const (
	StyleOpenAI    = "openai"
	StyleAnthropic = "anthropic"
)

// Where questions come from.
const (
	// EngineProvider sends requests to a configured model service.
	EngineProvider = "provider"
	// EngineAgentCLI runs a local agent CLI instead, such as claude or codex.
	EngineAgentCLI = "agentcli"
)

// Provider is one model service the user configured.
type Provider struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Token   string `json:"token"`
	Model   string `json:"model"`
	Style   string `json:"style"`
}

// AgentCLIConfig configures the local agent CLI engine.
type AgentCLIConfig struct {
	// Command is the CLI executable; "" requires the reader to fill one in.
	Command string `json:"command"`
	// Model fills the {model} placeholder in ExtraArgs; "" leaves it empty.
	Model string `json:"model"`
	// ExtraArgs are the CLI arguments before the prompt. They may contain
	// {prompt} and {model}; when {prompt} is absent the prompt is appended as
	// the last argument.
	ExtraArgs string `json:"extra_args"`
}

// Config selects where a question goes: a configured provider or a local
// agent CLI. Proxy overrides the system and environment proxy when set, such
// as http://127.0.0.1:7897.
type Config struct {
	Engine      string         `json:"engine"`
	AgentCLI    AgentCLIConfig `json:"agent_cli"`
	Providers   []Provider     `json:"providers"`
	ActiveIndex int            `json:"active_index"`
	Proxy       string         `json:"proxy"`
}

// Message is one turn of a conversation: "user" or "assistant".
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Normalize trims the fields, drops empty provider slots and maps an unknown
// style or engine to the OpenAI provider format.
func Normalize(cfg Config) Config {
	out := Config{
		Engine: normalizeEngine(cfg.Engine),
		AgentCLI: AgentCLIConfig{
			Command:   strings.TrimSpace(cfg.AgentCLI.Command),
			Model:     strings.TrimSpace(cfg.AgentCLI.Model),
			ExtraArgs: strings.TrimSpace(cfg.AgentCLI.ExtraArgs),
		},
		Proxy: strings.TrimSpace(cfg.Proxy),
	}
	for _, p := range cfg.Providers {
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimSpace(p.BaseURL)
		p.Token = strings.TrimSpace(p.Token)
		p.Model = strings.TrimSpace(p.Model)
		p.Style = normalizeStyle(p.Style, p.BaseURL)
		if p.BaseURL == "" && p.Model == "" {
			continue
		}
		out.Providers = append(out.Providers, p)
	}
	out.ActiveIndex = cfg.ActiveIndex
	if out.ActiveIndex < 0 || out.ActiveIndex >= len(out.Providers) {
		out.ActiveIndex = 0
	}
	return out
}

func normalizeEngine(engine string) string {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case EngineAgentCLI, "logoscode":
		return EngineAgentCLI
	}
	return EngineProvider
}

func normalizeStyle(style, baseURL string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case StyleAnthropic:
		return StyleAnthropic
	case StyleOpenAI:
		return StyleOpenAI
	}
	if strings.Contains(strings.ToLower(baseURL), "anthropic.com") {
		return StyleAnthropic
	}
	return StyleOpenAI
}

// Validate reports whether the config can answer a question: the Agent CLI
// engine needs no provider, the provider engine needs a complete active one.
func (cfg Config) Validate() error {
	if normalizeEngine(cfg.Engine) == EngineAgentCLI {
		return nil
	}
	_, err := cfg.Active()
	return err
}

// Active returns the provider the user selected.
func (cfg Config) Active() (Provider, error) {
	if len(cfg.Providers) == 0 {
		return Provider{}, errors.New("尚未配置 AI 模型，请先在设置中填写模型服务")
	}
	if cfg.ActiveIndex < 0 || cfg.ActiveIndex >= len(cfg.Providers) {
		return Provider{}, errors.New("未选择可用的 AI 模型，请先在设置中选择")
	}
	p := cfg.Providers[cfg.ActiveIndex]
	if p.BaseURL == "" || p.Model == "" {
		return Provider{}, errors.New("当前 AI 模型配置不完整（接口地址 / 模型名），请先在设置中补全")
	}
	return p, nil
}

// Client asks configured model services and streams their answers.
type Client struct {
	http *http.Client

	mu      sync.Mutex
	proxied map[string]*http.Client

	// speechChat remembers provider+model pairs whose speech endpoint
	// answered 404, so later calls go straight to the chat-completions
	// TTS format instead of probing again.
	speechChat map[string]bool
	// transcribeChat remembers provider+model pairs whose transcription
	// endpoint answered 404, so later calls use the chat-completions ASR
	// format directly.
	transcribeChat map[string]bool
}

// NewClient follows the proxy configured in the environment (HTTPS_PROXY,
// HTTP_PROXY and NO_PROXY), then the system proxy settings, as browsers do.
func NewClient() *Client {
	transport := netproxy.Transport()
	systemProxy := transport.Proxy
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if proxy, err := http.ProxyFromEnvironment(req); err != nil || proxy != nil {
			return proxy, err
		}
		if systemProxy != nil {
			return systemProxy(req)
		}
		return nil, nil
	}
	transport.TLSHandshakeTimeout = 15 * time.Second
	return &Client{http: &http.Client{Timeout: 5 * time.Minute, Transport: transport}}
}

// NewClientWithHTTP builds a client around an existing HTTP client, which
// tests use to point the calls at a local server.
func NewClientWithHTTP(client *http.Client) *Client {
	return &Client{http: client}
}

// clientFor returns the HTTP client a request should use. An empty proxy keeps
// the default client; a configured one is built on first use and cached.
func (c *Client) clientFor(proxy string) (*http.Client, error) {
	proxy = strings.TrimSpace(proxy)
	if proxy == "" {
		return c.http, nil
	}
	u, err := parseProxyURL(proxy)
	if err != nil {
		return nil, err
	}
	key := u.String()

	c.mu.Lock()
	defer c.mu.Unlock()
	if client, ok := c.proxied[key]; ok {
		return client, nil
	}
	base, _ := c.http.Transport.(*http.Transport)
	if base == nil {
		base = http.DefaultTransport.(*http.Transport)
	}
	transport := base.Clone()
	transport.Proxy = http.ProxyURL(u)
	client := &http.Client{Timeout: c.http.Timeout, Transport: transport}
	if c.proxied == nil {
		c.proxied = map[string]*http.Client{}
	}
	c.proxied[key] = client
	return client, nil
}

// parseProxyURL accepts a full proxy URL or just host:port, defaulting to the
// http scheme.
func parseProxyURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("代理地址无效: %w", err)
	}
	if u.Host == "" {
		return nil, errors.New("代理地址缺少主机名")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("代理地址协议不受支持: %s", u.Scheme)
	}
	return u, nil
}

// ValidateProxy checks a proxy address the client accepts. An empty address is
// valid and means no dedicated proxy.
func ValidateProxy(raw string) error {
	_, err := parseProxyURL(raw)
	return err
}

// Ask sends the conversation and hands every streamed text delta to send.
func (c *Client) Ask(ctx context.Context, cfg Config, system string, history []Message, send func(string) error) error {
	msgs, err := normalizeHistory(history)
	if err != nil {
		return err
	}
	cfg = Normalize(cfg)
	if cfg.Engine == EngineAgentCLI {
		return runAgentCLI(ctx, cfg.AgentCLI, conversationPrompt(system, msgs), send)
	}
	p, err := cfg.Active()
	if err != nil {
		return err
	}
	client, err := c.clientFor(cfg.Proxy)
	if err != nil {
		return err
	}
	request := &Client{http: client}
	switch p.Style {
	case StyleAnthropic:
		return request.anthropic(ctx, p, system, msgs, send)
	default:
		return request.openai(ctx, p, system, msgs, send)
	}
}

// Complete sends one prompt and returns the whole reply instead of streaming
// it to the page.
func (c *Client) Complete(ctx context.Context, cfg Config, system, prompt string) (string, error) {
	var out strings.Builder
	if err := c.Ask(ctx, cfg, system, []Message{{Role: "user", Content: prompt}}, func(delta string) error {
		out.WriteString(delta)
		return nil
	}); err != nil {
		return "", err
	}
	return out.String(), nil
}

// normalizeHistory drops empty turns, merges neighbors of the same role and
// requires the conversation to end with the user's question.
func normalizeHistory(history []Message) ([]Message, error) {
	var msgs []Message
	for _, m := range history {
		role := strings.TrimSpace(m.Role)
		content := strings.TrimSpace(m.Content)
		if role != "user" && role != "assistant" {
			return nil, fmt.Errorf("无效的对话角色: %q", m.Role)
		}
		if content == "" {
			continue
		}
		if n := len(msgs); n > 0 && msgs[n-1].Role == role {
			msgs[n-1].Content += "\n\n" + content
			continue
		}
		msgs = append(msgs, Message{Role: role, Content: content})
	}
	if len(msgs) == 0 {
		return nil, errors.New("对话为空")
	}
	if msgs[len(msgs)-1].Role != "user" {
		return nil, errors.New("对话必须以用户的提问结尾")
	}
	return msgs, nil
}

// anthropicMessagesURL joins a base URL with the Messages API path,
// tolerating bases that already end in /v1 or the full path.
func anthropicMessagesURL(base string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/v1/messages") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/messages"
	}
	return base + "/v1/messages"
}

// openaiChatURL joins a base URL with the chat completions path, tolerating
// bases that end in /v1 or the full path.
func openaiChatURL(base string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

type anthropicEvent struct {
	Type  string `json:"type"`
	Delta struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"delta"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) anthropic(ctx context.Context, p Provider, system string, msgs []Message, send func(string) error) error {
	messages := make([]map[string]string, len(msgs))
	for i, m := range msgs {
		messages[i] = map[string]string{"role": m.Role, "content": m.Content}
	}
	body, err := json.Marshal(map[string]any{
		"model":      p.Model,
		"max_tokens": 8192,
		"stream":     true,
		"system":     system,
		"messages":   messages,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, anthropicMessagesURL(p.BaseURL), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("x-api-key", p.Token)
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	batch := newDeltaBatcher(send)
	defer batch.Close()
	forEachSSE(resp.Body, func(payload string) bool {
		var ev anthropicEvent
		if json.Unmarshal([]byte(payload), &ev) != nil {
			return true
		}
		switch ev.Type {
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				if err := batch.Add(ev.Delta.Text); err != nil {
					return false
				}
			}
		case "message_stop":
			return false
		case "error":
			if ev.Error != nil {
				batch.fail(errors.New(ev.Error.Message))
			}
			return false
		}
		return true
	})
	return batch.Close()
}

type openaiEvent struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) openai(ctx context.Context, p Provider, system string, msgs []Message, send func(string) error) error {
	messages := make([]map[string]string, 0, len(msgs)+1)
	messages = append(messages, map[string]string{"role": "system", "content": system})
	for _, m := range msgs {
		messages = append(messages, map[string]string{"role": m.Role, "content": m.Content})
	}
	body, err := json.Marshal(map[string]any{
		"model":    p.Model,
		"stream":   true,
		"messages": messages,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openaiChatURL(p.BaseURL), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}

	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	batch := newDeltaBatcher(send)
	defer batch.Close()
	forEachSSE(resp.Body, func(payload string) bool {
		var ev openaiEvent
		if json.Unmarshal([]byte(payload), &ev) != nil {
			return true
		}
		if ev.Error != nil {
			batch.fail(errors.New(ev.Error.Message))
			return false
		}
		for _, choice := range ev.Choices {
			if choice.Delta.Content != "" {
				if err := batch.Add(choice.Delta.Content); err != nil {
					return false
				}
			} else if choice.Message.Content != "" {
				if err := batch.Add(choice.Message.Content); err != nil {
					return false
				}
			}
		}
		return true
	})
	return batch.Close()
}

// speechRequest is the body of an OpenAI-compatible /v1/audio/speech call.
type speechRequest struct {
	Model          string `json:"model"`
	Input          string `json:"input"`
	Voice          string `json:"voice"`
	ResponseFormat string `json:"response_format"`
}

// speechURL joins a base URL with the audio speech path, tolerating bases
// that end in /v1 or the full path.
func speechURL(base string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/audio/speech") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/audio/speech"
	}
	return base + "/v1/audio/speech"
}

// transcribeURL joins a base URL with the audio transcriptions path,
// tolerating bases that end in /v1 or the full path.
func transcribeURL(base string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/audio/transcriptions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/audio/transcriptions"
	}
	return base + "/v1/audio/transcriptions"
}

// isDeepSeekBaseURL reports whether a provider's base URL points at DeepSeek's
// API, whose speech and transcription tools live under /v1/tools.
func isDeepSeekBaseURL(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "deepseek")
}

// toolsURL joins a base URL with a DeepSeek tools path such as "tts" or
// "asr", tolerating bases that end in /v1 or /v1/tools.
func toolsURL(base, tool string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/v1/tools/"+tool) {
		return base
	}
	if strings.HasSuffix(base, "/v1/tools") {
		return base + "/" + tool
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/tools/" + tool
	}
	return base + "/v1/tools/" + tool
}

// toolsSpeechRequest is the body of DeepSeek's /v1/tools/tts call. The voice
// is stella (default) or tide; the language follows the text automatically.
type toolsSpeechRequest struct {
	Text    string `json:"text"`
	VoiceID string `json:"voice_id,omitempty"`
	Format  string `json:"format"`
}

// speechDeepSeek synthesizes through DeepSeek's tools TTS endpoint, which
// streams a wav (or pcm) body back as the response.
func (c *Client) speechDeepSeek(ctx context.Context, p Provider, input, voice string) ([]byte, error) {
	text := strings.TrimSpace(input)
	if text == "" {
		return nil, fmt.Errorf("朗读内容为空")
	}
	body, err := json.Marshal(toolsSpeechRequest{
		Text:    text,
		VoiceID: strings.TrimSpace(voice),
		Format:  "wav",
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, toolsURL(p.BaseURL, "tts"), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("读取语音失败: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("语音服务没有返回音频")
	}
	return data, nil
}

// StatusError is an API error reply; Code carries its HTTP status code.
type StatusError struct {
	Code   int
	Status string
	Detail string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("API 错误 (%s): %s", e.Status, e.Detail)
}

// Speech synthesizes input into spoken audio and returns the raw audio bytes.
// Voice selects the timbre; "" lets the provider pick its default. DeepSeek
// providers use their /v1/tools/tts endpoint (voice_id stella or tide). Other
// providers post to the OpenAI-compatible /v1/audio/speech endpoint, with a
// 404 falling back to the chat-completions audio format (as MiMo's TTS models
// need) and remembering the working way.
func (c *Client) Speech(ctx context.Context, p Provider, input, model, voice string) ([]byte, error) {
	if isDeepSeekBaseURL(p.BaseURL) {
		return c.speechDeepSeek(ctx, p, input, voice)
	}
	key := p.BaseURL + "\x00" + model
	if c.speechPrefersChat(key) {
		return c.speechViaChat(ctx, p, input, model, voice)
	}
	data, err := c.speechViaEndpoint(ctx, p, input, model, voice)
	if err == nil {
		return data, nil
	}
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusNotFound {
		return nil, err
	}
	data, err = c.speechViaChat(ctx, p, input, model, voice)
	if err != nil {
		return nil, err
	}
	c.setSpeechPrefersChat(key)
	return data, nil
}

func (c *Client) speechPrefersChat(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.speechChat[key]
}

func (c *Client) setSpeechPrefersChat(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.speechChat == nil {
		c.speechChat = map[string]bool{}
	}
	c.speechChat[key] = true
}

// speechViaEndpoint posts to the OpenAI /v1/audio/speech endpoint.
func (c *Client) speechViaEndpoint(ctx context.Context, p Provider, input, model, voice string) ([]byte, error) {
	body, err := json.Marshal(speechRequest{
		Model:          model,
		Input:          input,
		Voice:          voice,
		ResponseFormat: "wav",
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, speechURL(p.BaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("读取语音失败: %w", err)
	}
	return data, nil
}

// speechChatMessage is one message of a chat-completions TTS request.
type speechChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// speechChatAudio selects the output format and voice of a chat-completions
// TTS request.
type speechChatAudio struct {
	Format string `json:"format"`
	Voice  string `json:"voice,omitempty"`
}

type speechChatRequest struct {
	Model    string              `json:"model"`
	Messages []speechChatMessage `json:"messages"`
	Audio    speechChatAudio     `json:"audio"`
}

// speechViaChat synthesizes through a chat-completions endpoint that takes
// the text in an assistant message and returns base64 audio, as the MiMo
// TTS models do. The text may open with "(风格)" tags, which the model does
// not read aloud.
func (c *Client) speechViaChat(ctx context.Context, p Provider, input, model, voice string) ([]byte, error) {
	body, err := json.Marshal(speechChatRequest{
		Model:    model,
		Messages: []speechChatMessage{{Role: "assistant", Content: input}},
		Audio:    speechChatAudio{Format: "wav", Voice: voice},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openaiChatURL(p.BaseURL), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("读取语音失败: %w", err)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Audio *struct {
					Data string `json:"data"`
				} `json:"audio"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("解析语音响应失败: %w", err)
	}
	if len(out.Choices) == 0 || out.Choices[0].Message.Audio == nil || strings.TrimSpace(out.Choices[0].Message.Audio.Data) == "" {
		return nil, fmt.Errorf("模型未返回语音数据: %s", strings.TrimSpace(string(data)))
	}
	payload := out.Choices[0].Message.Audio.Data
	if prefix, encoded, ok := strings.Cut(payload, ","); ok && strings.HasPrefix(prefix, "data:") {
		payload = encoded
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("语音 Base64 解码失败: %w", err)
	}
	return decoded, nil
}

// Transcribe sends recorded speech to the active provider and returns the
// recognized text. DeepSeek providers use their /v1/tools/asr endpoint, which
// takes the recording as multipart file data and detects the language from
// the audio. Other OpenAI-compatible providers post multipart to
// /v1/audio/transcriptions (model defaults to whisper-1) — MiMo's ASR models
// (mimo-v2.5-asr) instead take an input_audio part on /v1/chat/completions,
// and a provider whose transcriptions endpoint answers 404 falls back to that
// same chat format on later calls. language is an optional hint such as "zh".
func (c *Client) Transcribe(ctx context.Context, cfg Config, audio []byte, filename, model, language string) (string, error) {
	if len(audio) == 0 {
		return "", errors.New("录音内容为空")
	}
	cfg = Normalize(cfg)
	p, err := cfg.Active()
	if err != nil {
		return "", err
	}
	if p.Style != StyleOpenAI {
		return "", fmt.Errorf("当前 AI 服务（%s 风格）不支持语音识别，请选择 openai 风格的服务", p.Style)
	}
	httpClient, err := c.clientFor(cfg.Proxy)
	if err != nil {
		return "", err
	}
	request := &Client{http: httpClient}
	if isDeepSeekBaseURL(p.BaseURL) {
		return request.transcribeDeepSeek(ctx, p, audio, filename)
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultTranscribeModel(p.BaseURL)
	}
	if usesChatASR(model, p.BaseURL) {
		return request.transcribeViaChat(ctx, p, audio, filename, model, language)
	}
	key := p.BaseURL + "\x00" + model
	if c.transcribePrefersChat(key) {
		return request.transcribeViaChat(ctx, p, audio, filename, model, language)
	}
	text, err := request.transcribe(ctx, p, audio, filename, model, language)
	if err == nil {
		return text, nil
	}
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusNotFound {
		return "", err
	}
	text, err = request.transcribeViaChat(ctx, p, audio, filename, model, language)
	if err != nil {
		return "", err
	}
	c.setTranscribePrefersChat(key)
	return text, nil
}

// isMiMoBaseURL reports whether a provider's base URL points at Xiaomi MiMo's
// API, whose ASR models are served through chat completions.
func isMiMoBaseURL(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "xiaomimimo")
}

// defaultTranscribeModel picks the model a provider expects when the settings
// leave it empty: MiMo serves ASR as mimo-v2.5-asr, every other
// OpenAI-compatible provider as whisper-1.
func defaultTranscribeModel(baseURL string) string {
	if isMiMoBaseURL(baseURL) {
		return "mimo-v2.5-asr"
	}
	return "whisper-1"
}

// usesChatASR reports whether the model takes the chat-completions ASR format
// (an input_audio user message) rather than /v1/audio/transcriptions.
func usesChatASR(model, baseURL string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if isMiMoBaseURL(baseURL) {
		return true
	}
	return strings.HasPrefix(m, "mimo") && strings.Contains(m, "asr")
}

func (c *Client) transcribePrefersChat(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.transcribeChat[key]
}

func (c *Client) setTranscribePrefersChat(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.transcribeChat == nil {
		c.transcribeChat = map[string]bool{}
	}
	c.transcribeChat[key] = true
}

// asrInputAudio carries one recording as a data URL, which both MiMo and
// other chat-completions ASR providers accept.
type asrInputAudio struct {
	Data   string `json:"data"`
	Format string `json:"format,omitempty"`
}

type asrContentPart struct {
	Type       string        `json:"type"`
	InputAudio asrInputAudio `json:"input_audio"`
}

type asrChatMessage struct {
	Role    string           `json:"role"`
	Content []asrContentPart `json:"content"`
}

// asrOptions carries the language hint of the chat-completions ASR format.
// MiMo accepts auto, zh and en; it auto-detects when omitted.
type asrOptions struct {
	Language string `json:"language,omitempty"`
}

type asrChatRequest struct {
	Model      string           `json:"model"`
	Messages   []asrChatMessage `json:"messages"`
	ASROptions *asrOptions      `json:"asr_options,omitempty"`
}

// transcribeViaChat asks an ASR chat model (such as mimo-v2.5-asr) to
// transcribe the recording, which travels base64 encoded inside the user
// message's input_audio part, and reads the text from the reply message.
func (c *Client) transcribeViaChat(ctx context.Context, p Provider, audio []byte, filename, model, language string) (string, error) {
	format, mime := "wav", "audio/wav"
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(filename)), ".mp3") {
		format, mime = "mp3", "audio/mpeg"
	}
	request := asrChatRequest{
		Model: strings.TrimSpace(model),
		Messages: []asrChatMessage{{
			Role: "user",
			Content: []asrContentPart{{
				Type:       "input_audio",
				InputAudio: asrInputAudio{Data: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(audio)},
			}},
		}},
	}
	if strings.EqualFold(format, "mp3") {
		request.Messages[0].Content[0].InputAudio.Format = format
	}
	if lang := strings.TrimSpace(language); lang != "" {
		request.ASROptions = &asrOptions{Language: lang}
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openaiChatURL(p.BaseURL), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("读取识别结果失败: %w", err)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("解析识别结果失败: %w", err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("识别结果为空: %s", strings.TrimSpace(string(data)))
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// transcribeDeepSeek posts the recording to DeepSeek's tools ASR endpoint,
// which takes multipart file data and answers {text, duration_ms}; the
// language is detected from the audio, so no language hint is sent.
func (c *Client) transcribeDeepSeek(ctx context.Context, p Provider, audio []byte, filename string) (string, error) {
	if strings.TrimSpace(filename) == "" {
		filename = "speech.wav"
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(audio); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, toolsURL(p.BaseURL, "asr"), &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("读取识别结果失败: %w", err)
	}
	return parseTranscriptionText(data)
}

// parseTranscriptionText reads the text field shared by the OpenAI
// transcriptions reply and DeepSeek's ASR reply.
func parseTranscriptionText(data []byte) (string, error) {
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("解析识别结果失败: %w", err)
	}
	text := strings.TrimSpace(out.Text)
	if text == "" {
		return "", fmt.Errorf("识别结果为空: %s", strings.TrimSpace(string(data)))
	}
	return text, nil
}

// transcribe posts one recording as multipart form data to the provider's
// transcriptions endpoint and reads the text out of its JSON reply.
func (c *Client) transcribe(ctx context.Context, p Provider, audio []byte, filename, model, language string) (string, error) {
	if strings.TrimSpace(filename) == "" {
		filename = "speech.wav"
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "whisper-1"
	}
	language = strings.TrimSpace(language)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(audio); err != nil {
		return "", err
	}
	_ = writer.WriteField("model", model)
	if language != "" {
		_ = writer.WriteField("language", language)
	}
	_ = writer.WriteField("response_format", "json")
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, transcribeURL(p.BaseURL), &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("读取识别结果失败: %w", err)
	}
	return parseTranscriptionText(data)
}

// do posts the request and turns a non-200 reply into a readable error.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	detail := strings.TrimSpace(string(msg))
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(msg, &e) == nil && e.Error.Message != "" {
		detail = e.Error.Message
	}
	return nil, &StatusError{Code: resp.StatusCode, Status: resp.Status, Detail: detail}
}

// forEachSSE reads a server-sent event stream and calls handle for each data
// payload, stopping when handle returns false.
func forEachSSE(r io.Reader, handle func(payload string) bool) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "" || data == "[DONE]" {
			if data == "[DONE]" {
				return
			}
			continue
		}
		if !handle(data) {
			return
		}
	}
}

// The page is woken by every value a channel sends, so forwarding each token
// as its own value costs an IPC round trip and a render per token. The
// batcher coalesces deltas for a short window to keep the page smooth while
// the answer still feels immediate.
const (
	deltaBatchBytes    = 2 << 10
	deltaBatchInterval = 50 * time.Millisecond
)

type deltaBatcher struct {
	send   func(string) error
	sendMu sync.Mutex

	mu      sync.Mutex
	pending strings.Builder
	err     error

	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

func newDeltaBatcher(send func(string) error) *deltaBatcher {
	b := &deltaBatcher{send: send, stop: make(chan struct{}), done: make(chan struct{})}
	go b.loop()
	return b
}

func (b *deltaBatcher) loop() {
	ticker := time.NewTicker(deltaBatchInterval)
	defer ticker.Stop()
	defer close(b.done)
	for {
		select {
		case <-b.stop:
			_ = b.flush()
			return
		case <-ticker.C:
			if err := b.flush(); err != nil {
				b.mu.Lock()
				if b.err == nil {
					b.err = err
				}
				b.mu.Unlock()
			}
		}
	}
}

func (b *deltaBatcher) Add(delta string) error {
	if delta == "" {
		return nil
	}
	b.mu.Lock()
	if b.err != nil {
		err := b.err
		b.mu.Unlock()
		return err
	}
	b.pending.WriteString(delta)
	size := b.pending.Len()
	b.mu.Unlock()
	if size >= deltaBatchBytes {
		return b.flush()
	}
	return nil
}

// fail records an error the stream reported, so Close returns it.
func (b *deltaBatcher) fail(err error) {
	b.mu.Lock()
	if b.err == nil {
		b.err = err
	}
	b.mu.Unlock()
}

func (b *deltaBatcher) flush() error {
	b.sendMu.Lock()
	defer b.sendMu.Unlock()

	b.mu.Lock()
	if b.err != nil {
		err := b.err
		b.mu.Unlock()
		return err
	}
	if b.pending.Len() == 0 {
		b.mu.Unlock()
		return nil
	}
	text := b.pending.String()
	b.pending.Reset()
	b.mu.Unlock()

	if err := b.send(text); err != nil {
		b.fail(err)
		return err
	}
	return nil
}

func (b *deltaBatcher) Close() error {
	b.closeOnce.Do(func() {
		close(b.stop)
		<-b.done
		b.closeErr = b.flush()
		if b.closeErr == nil {
			b.mu.Lock()
			b.closeErr = b.err
			b.mu.Unlock()
		}
	})
	return b.closeErr
}
