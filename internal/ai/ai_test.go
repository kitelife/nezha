package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNormalizeHistory(t *testing.T) {
	msgs, err := normalizeHistory([]Message{
		{Role: "user", Content: "第一问"},
		{Role: "user", Content: "补充"},
		{Role: "assistant", Content: "回答"},
		{Role: "user", Content: "  "},
		{Role: "user", Content: "追问"},
	})
	if err != nil {
		t.Fatalf("normalizeHistory: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("got %d messages, want 3: %+v", len(msgs), msgs)
	}
	if msgs[0].Content != "第一问\n\n补充" {
		t.Errorf("neighbors were not merged: %q", msgs[0].Content)
	}
	if _, err := normalizeHistory([]Message{{Role: "assistant", Content: "hi"}}); err == nil {
		t.Error("conversation not ending with a user turn was accepted")
	}
	if _, err := normalizeHistory(nil); err == nil {
		t.Error("empty conversation was accepted")
	}
}

func TestNormalizeConfig(t *testing.T) {
	cfg := Normalize(Config{
		Providers: []Provider{
			{Name: " a ", BaseURL: " https://api.anthropic.com ", Model: " m "},
			{Name: "empty"},
			{Name: "b", BaseURL: "https://api.deepseek.com", Model: "deepseek-chat", Style: "weird"},
		},
		ActiveIndex: 9,
	})
	if len(cfg.Providers) != 2 {
		t.Fatalf("got %d providers, want 2", len(cfg.Providers))
	}
	if cfg.Providers[0].Style != StyleAnthropic {
		t.Errorf("anthropic base got style %q", cfg.Providers[0].Style)
	}
	if cfg.Providers[1].Style != StyleOpenAI {
		t.Errorf("unknown style was not normalized: %q", cfg.Providers[1].Style)
	}
	if cfg.ActiveIndex != 0 {
		t.Errorf("active index not clamped: %d", cfg.ActiveIndex)
	}
	if _, err := (Config{}).Active(); err == nil {
		t.Error("empty config was accepted as active")
	}
}

func TestAPIURLs(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://api.anthropic.com", "https://api.anthropic.com/v1/messages"},
		{"https://api.anthropic.com/v1", "https://api.anthropic.com/v1/messages"},
		{"https://proxy.example/v1/messages/", "https://proxy.example/v1/messages"},
	}
	for _, c := range cases {
		if got := anthropicMessagesURL(c.in); got != c.want {
			t.Errorf("anthropicMessagesURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	openai := []struct{ in, want string }{
		{"https://api.deepseek.com", "https://api.deepseek.com/v1/chat/completions"},
		{"https://api.deepseek.com/v1", "https://api.deepseek.com/v1/chat/completions"},
		{"http://127.0.0.1:11434/v1/chat/completions", "http://127.0.0.1:11434/v1/chat/completions"},
	}
	for _, c := range openai {
		if got := openaiChatURL(c.in); got != c.want {
			t.Errorf("openaiChatURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestOpenAIStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("unexpected auth header %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	var out strings.Builder
	err := NewClientWithHTTP(srv.Client()).Ask(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Token: "secret", Model: "m", Style: StyleOpenAI}},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(s string) error {
		out.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if out.String() != "你好" {
		t.Errorf("got %q, want 你好", out.String())
	}
}

func TestComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"notes\\\":\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"[\\\"a\\\"]}\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	reply, err := NewClientWithHTTP(srv.Client()).Complete(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Model: "m", Style: StyleOpenAI}},
	}, "system", "prompt")
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if reply != `{"notes":["a"]}` {
		t.Errorf("got %q", reply)
	}
}

func TestAnthropicStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"春\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"晓\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	var out strings.Builder
	err := NewClientWithHTTP(srv.Client()).Ask(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Model: "m", Style: StyleAnthropic}},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(s string) error {
		out.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if out.String() != "春晓" {
		t.Errorf("got %q, want 春晓", out.String())
	}
}

func TestProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"invalid token"}}`)
	}))
	defer srv.Close()

	err := NewClientWithHTTP(srv.Client()).Ask(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Model: "m", Style: StyleOpenAI}},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("got error %v, want one carrying the provider message", err)
	}
}

func TestParseProxyURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"127.0.0.1:7897", "http://127.0.0.1:7897"},
		{"http://127.0.0.1:7897", "http://127.0.0.1:7897"},
		{"socks5://user:pass@127.0.0.1:1080", "socks5://user:pass@127.0.0.1:1080"},
	}
	for _, c := range cases {
		u, err := parseProxyURL(c.in)
		if err != nil {
			t.Errorf("parseProxyURL(%q): %v", c.in, err)
			continue
		}
		if u.String() != c.want {
			t.Errorf("parseProxyURL(%q) = %q, want %q", c.in, u.String(), c.want)
		}
	}
	for _, in := range []string{"ftp://127.0.0.1:21", "http://", "://bad"} {
		if _, err := parseProxyURL(in); err == nil {
			t.Errorf("parseProxyURL(%q) returned no error", in)
		}
	}
	if u, err := parseProxyURL("  "); err != nil || u != nil {
		t.Errorf("parseProxyURL(blank) = %v, %v", u, err)
	}
}

func TestConfiguredProxy(t *testing.T) {
	var gotPath string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.URL.Host != "example.invalid" {
			t.Errorf("proxy got host %q, want example.invalid", r.URL.Host)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer proxy.Close()

	reply, err := NewClientWithHTTP(&http.Client{}).Complete(context.Background(), Config{
		Providers: []Provider{{BaseURL: "http://example.invalid", Model: "m", Style: StyleOpenAI}},
		Proxy:     proxy.URL,
	}, "system", "问")
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if reply != "好" {
		t.Errorf("got %q, want 好", reply)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("proxy path = %q", gotPath)
	}
}

func TestInvalidProxy(t *testing.T) {
	_, err := NewClientWithHTTP(&http.Client{}).Complete(context.Background(), Config{
		Providers: []Provider{{BaseURL: "http://example.invalid", Model: "m", Style: StyleOpenAI}},
		Proxy:     "ftp://127.0.0.1:21",
	}, "system", "问")
	if err == nil || !strings.Contains(err.Error(), "代理地址") {
		t.Fatalf("got error %v, want a proxy error", err)
	}
}

// fakeCLI writes an executable stand-in for an agent CLI that prints the
// given shell lines.
func fakeCLI(t *testing.T, lines string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	path := filepath.Join(t.TempDir(), "agentcli")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+lines), 0o755); err != nil {
		t.Fatalf("writing the fake CLI: %v", err)
	}
	return path
}

func TestAskUsesAgentCLIEngine(t *testing.T) {
	bin := fakeCLI(t, `echo '{"type":"text_delta","delta":"你好"}'
echo '{"type":"text_delta","delta":"，世界。"}'
`)
	var got strings.Builder
	err := NewClient().Ask(context.Background(), Config{
		Engine:   EngineAgentCLI,
		AgentCLI: AgentCLIConfig{Command: bin},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(s string) error {
		got.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if got.String() != "你好，世界。" {
		t.Fatalf("deltas = %q", got.String())
	}
}

func TestCompleteUsesAgentCLIEngine(t *testing.T) {
	bin := fakeCLI(t, `echo '{"type":"text_delta","delta":"{\"notes\":[]}"}'
`)
	reply, err := NewClient().Complete(context.Background(), Config{
		Engine:   EngineAgentCLI,
		AgentCLI: AgentCLIConfig{Command: bin},
	}, "system", "prompt")
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if reply != `{"notes":[]}` {
		t.Fatalf("reply = %q", reply)
	}
}

func TestAgentCLIEventErrors(t *testing.T) {
	bin := fakeCLI(t, `echo '{"type":"error","error":{"name":"UnknownError","data":{"message":"Model not found"}}}'
`)
	err := runAgentCLI(context.Background(), AgentCLIConfig{Command: bin}, "hi", func(string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "Model not found") {
		t.Fatalf("err = %v, want the CLI's message", err)
	}
}

func TestAgentCLIExpandsPlaceholders(t *testing.T) {
	bin := fakeCLI(t, `printf '{"type":"text_delta","delta":"%s"}\n' "$*"
`)
	var got strings.Builder
	err := runAgentCLI(context.Background(), AgentCLIConfig{
		Command:   bin,
		Model:     "gpt-5",
		ExtraArgs: "--model {model} -p {prompt}",
	}, "hi", func(s string) error {
		got.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("agent CLI: %v", err)
	}
	want := "--model gpt-5 -p hi"
	if got.String() != want {
		t.Fatalf("args = %q, want %q", got.String(), want)
	}
}

func TestAgentCLIAppendsModelAndPrompt(t *testing.T) {
	bin := fakeCLI(t, `printf '{"type":"text_delta","delta":"%s"}\n' "$*"
`)
	var got strings.Builder
	err := runAgentCLI(context.Background(), AgentCLIConfig{
		Command:   bin,
		Model:     "deepseek/deepseek-chat",
		ExtraArgs: `run --format json --attach "http://localhost:4096"`,
	}, "hi", func(s string) error {
		got.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("agent CLI: %v", err)
	}
	want := "run --format json --attach http://localhost:4096 --model deepseek/deepseek-chat hi"
	if got.String() != want {
		t.Fatalf("args = %q, want %q", got.String(), want)
	}
}

func TestAgentCLIDropsControlCharacters(t *testing.T) {
	bin := fakeCLI(t, `echo '{"type":"text_delta","delta":"ok"}'
`)
	var got strings.Builder
	err := runAgentCLI(context.Background(), AgentCLIConfig{Command: bin}, "E\x00Q = \u0000α\nnext\tline", func(s string) error {
		got.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("agent CLI: %v", err)
	}
	if got.String() != "ok" {
		t.Fatalf("deltas = %q", got.String())
	}
}

func TestAgentCLIPlainTextOutput(t *testing.T) {
	bin := fakeCLI(t, `printf '第一段\n\n第二段\n'`)
	var got strings.Builder
	err := runAgentCLI(context.Background(), AgentCLIConfig{Command: bin}, "hi", func(s string) error {
		got.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("agent CLI: %v", err)
	}
	if got.String() != "第一段\n\n第二段\n" {
		t.Fatalf("plain output = %q", got.String())
	}
}

func TestAgentCLIClaudeStreamJSON(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"春"}}}'
printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"晓"}}}'
`)
	var got strings.Builder
	err := runAgentCLI(context.Background(), AgentCLIConfig{Command: bin}, "hi", func(s string) error {
		got.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("agent CLI: %v", err)
	}
	if got.String() != "春晓" {
		t.Fatalf("claude output = %q", got.String())
	}
}

func TestConversationPromptCarriesHistory(t *testing.T) {
	got := conversationPrompt("SYS", []Message{
		{Role: "user", Content: "第一问"},
		{Role: "assistant", Content: "回答"},
		{Role: "user", Content: "追问"},
	})
	for _, want := range []string{"SYS", "第一问", "Assistant:", "回答", "User:", "追问"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt misses %q: %s", want, got)
		}
	}
}

func TestSpeechUsesEndpointWhenAvailable(t *testing.T) {
	var speechHits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/speech":
			speechHits++
			w.Write([]byte("endpoint-audio"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewClientWithHTTP(server.Client())
	p := Provider{BaseURL: server.URL, Token: "t", Model: "m"}
	data, err := client.Speech(context.Background(), p, "你好", "m", "alloy")
	if err != nil {
		t.Fatalf("Speech: %v", err)
	}
	if string(data) != "endpoint-audio" {
		t.Fatalf("data = %q", data)
	}
	if speechHits != 1 {
		t.Fatalf("speech endpoint hit %d times, want 1", speechHits)
	}
}

func TestSpeechFallsBackToChatOn404(t *testing.T) {
	var endpointHits, chatHits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/speech":
			endpointHits++
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"message":"no such endpoint"}}`))
		case "/v1/chat/completions":
			chatHits++
			var body struct {
				Model    string `json:"model"`
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
				Audio struct {
					Format string `json:"format"`
					Voice  string `json:"voice"`
				} `json:"audio"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if len(body.Messages) != 1 || body.Messages[0].Role != "assistant" || body.Messages[0].Content != "床前明月光" {
				t.Errorf("messages = %+v, want one assistant message with the text", body.Messages)
			}
			if body.Audio.Format != "wav" || body.Audio.Voice != "冰糖" {
				t.Errorf("audio = %+v, want wav/冰糖", body.Audio)
			}
			fmt.Fprintf(w, `{"choices":[{"message":{"audio":{"data":%q}}}]}`, base64.StdEncoding.EncodeToString([]byte("chat-audio")))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewClientWithHTTP(server.Client())
	p := Provider{BaseURL: server.URL, Token: "t", Model: "mimo-v2.5-tts"}

	for i := 0; i < 2; i++ {
		data, err := client.Speech(context.Background(), p, "床前明月光", "mimo-v2.5-tts", "冰糖")
		if err != nil {
			t.Fatalf("Speech %d: %v", i, err)
		}
		if string(data) != "chat-audio" {
			t.Fatalf("data %d = %q", i, data)
		}
	}
	// The 404 must have been probed once; the second call goes straight to chat.
	if endpointHits != 1 {
		t.Fatalf("speech endpoint hit %d times, want 1", endpointHits)
	}
	if chatHits != 2 {
		t.Fatalf("chat endpoint hit %d times, want 2", chatHits)
	}
}

func TestSpeechPropagatesOtherErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"bad voice"}}`))
	}))
	defer server.Close()

	client := NewClientWithHTTP(server.Client())
	p := Provider{BaseURL: server.URL, Token: "t", Model: "m"}
	_, err := client.Speech(context.Background(), p, "你好", "m", "alloy")
	if err == nil {
		t.Fatal("400 accepted")
	}
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusBadRequest {
		t.Fatalf("err = %v, want 400 StatusError", err)
	}
	if !strings.Contains(err.Error(), "bad voice") {
		t.Errorf("error hides the detail: %v", err)
	}
}

func TestIsDeepSeekBaseURL(t *testing.T) {
	for _, base := range []string{"https://api.deepseek.com", "https://api.deepseek.com/v1", "https://API.DEEPSEEK.com/"} {
		if !isDeepSeekBaseURL(base) {
			t.Errorf("isDeepSeekBaseURL(%q) = false, want true", base)
		}
	}
	for _, base := range []string{"https://api.example.com", "https://api.xiaomimimo.com/v1"} {
		if isDeepSeekBaseURL(base) {
			t.Errorf("isDeepSeekBaseURL(%q) = true, want false", base)
		}
	}
}

func TestToolsURL(t *testing.T) {
	cases := map[string]string{
		"https://api.deepseek.com":              "https://api.deepseek.com/v1/tools/tts",
		"https://api.deepseek.com/":             "https://api.deepseek.com/v1/tools/tts",
		"https://api.deepseek.com/v1":           "https://api.deepseek.com/v1/tools/tts",
		"https://api.deepseek.com/v1/tools":     "https://api.deepseek.com/v1/tools/tts",
		"https://api.deepseek.com/v1/tools/tts": "https://api.deepseek.com/v1/tools/tts",
	}
	for base, want := range cases {
		if got := toolsURL(base, "tts"); got != want {
			t.Errorf("toolsURL(%q, tts) = %q, want %q", base, got, want)
		}
	}
}

// hostRewriteTransport sends requests for the provider's real host to a local
// httptest server, so DeepSeek's URL-based routing can be exercised offline.
type hostRewriteTransport struct{ target *url.URL }

func (h hostRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = h.target.Scheme
	clone.URL.Host = h.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func deepSeekTestClient(t *testing.T, handler http.HandlerFunc) (*Client, Config) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	client := NewClientWithHTTP(&http.Client{Transport: hostRewriteTransport{target: target}})
	cfg := Config{ActiveIndex: 0, Providers: []Provider{{
		BaseURL: "https://api.deepseek.com/v1",
		Token:   "ds-key",
		Model:   "deepseek-chat",
		Style:   StyleOpenAI,
	}}}
	return client, cfg
}

func TestSpeechDeepSeekUsesToolsEndpoint(t *testing.T) {
	client, cfg := deepSeekTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/tools/tts" {
			t.Errorf("path = %s, want /v1/tools/tts", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer ds-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		var body struct {
			Text    string `json:"text"`
			VoiceID string `json:"voice_id"`
			Format  string `json:"format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.Text != "床前明月光" || body.VoiceID != "stella" || body.Format != "wav" {
			t.Errorf("body = %+v, want wav/stella text", body)
		}
		w.Write([]byte("wav-bytes"))
	})
	p, err := cfg.Active()
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	data, err := client.Speech(context.Background(), p, "床前明月光", "", "stella")
	if err != nil {
		t.Fatalf("Speech: %v", err)
	}
	if string(data) != "wav-bytes" {
		t.Fatalf("data = %q", data)
	}
}

func TestTranscribeDeepSeekUsesToolsEndpoint(t *testing.T) {
	client, cfg := deepSeekTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/tools/asr" {
			t.Errorf("path = %s, want /v1/tools/asr", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer ds-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.FormValue("language"); got != "" {
			t.Errorf("language = %q, DeepSeek ASR has no language field", got)
		}
		if got := r.FormValue("model"); got != "" {
			t.Errorf("model = %q, DeepSeek ASR has no model field", got)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("file: %v", err)
			return
		}
		defer file.Close()
		data, _ := io.ReadAll(file)
		if string(data) != "PCM" {
			t.Errorf("file bytes = %q", data)
		}
		if header.Filename != "speech.wav" {
			t.Errorf("filename = %q, want speech.wav", header.Filename)
		}
		w.Write([]byte(`{"request_id":"r","text":" 上海今天天气怎么样？ ","duration_ms":3200}`))
	})
	text, err := client.Transcribe(context.Background(), cfg, []byte("PCM"), "speech.wav", "whisper-1", "zh")
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if text != "上海今天天气怎么样？" {
		t.Fatalf("text = %q", text)
	}
}

func TestTranscribeURL(t *testing.T) {
	cases := map[string]string{
		"https://api.example.com":                         "https://api.example.com/v1/audio/transcriptions",
		"https://api.example.com/":                        "https://api.example.com/v1/audio/transcriptions",
		"https://api.example.com/v1":                      "https://api.example.com/v1/audio/transcriptions",
		"https://api.example.com/v1/audio/transcriptions": "https://api.example.com/v1/audio/transcriptions",
	}
	for base, want := range cases {
		if got := transcribeURL(base); got != want {
			t.Errorf("transcribeURL(%q) = %q, want %q", base, got, want)
		}
	}
}

func TestTranscribePostsMultipart(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("multipart: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.FormValue("model"); got != "whisper-1" {
			t.Errorf("model = %q, want whisper-1 by default", got)
		}
		if got := r.FormValue("language"); got != "zh" {
			t.Errorf("language = %q", got)
		}
		if got := r.FormValue("response_format"); got != "json" {
			t.Errorf("response_format = %q", got)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("file: %v", err)
			return
		}
		defer file.Close()
		data, _ := io.ReadAll(file)
		if string(data) != "PCM" {
			t.Errorf("file bytes = %q", data)
		}
		if header.Filename != "speech.wav" {
			t.Errorf("filename = %q, want speech.wav by default", header.Filename)
		}
		w.Write([]byte(`{"text":" 床前明月光 "}`))
	}))
	defer server.Close()

	client := NewClientWithHTTP(server.Client())
	cfg := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: server.URL, Token: "t", Model: "m", Style: StyleOpenAI}}}
	text, err := client.Transcribe(context.Background(), cfg, []byte("PCM"), "", "", "zh")
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if text != "床前明月光" {
		t.Fatalf("text = %q", text)
	}
}

func TestDefaultTranscribeModel(t *testing.T) {
	if got := defaultTranscribeModel("https://api.xiaomimimo.com/v1"); got != "mimo-v2.5-asr" {
		t.Errorf("MiMo default = %q, want mimo-v2.5-asr", got)
	}
	if got := defaultTranscribeModel("https://api.example.com/v1"); got != "whisper-1" {
		t.Errorf("other default = %q, want whisper-1", got)
	}
	cases := map[string]bool{
		"mimo-v2.5-asr":      true,
		"mimo-v2.5-asr-2026": true,
		"whisper-1":          false,
	}
	for model, want := range cases {
		if got := usesChatASR(model, "https://api.example.com/v1"); got != want {
			t.Errorf("usesChatASR(%q) = %v, want %v", model, got, want)
		}
	}
	if !usesChatASR("any-model", "https://api.xiaomimimo.com/v1") {
		t.Error("MiMo base URL should always use the chat ASR format")
	}
}

func TestTranscribeMiMoUsesChatCompletions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s, want /v1/chat/completions", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content []struct {
					Type       string `json:"type"`
					InputAudio struct {
						Data   string `json:"data"`
						Format string `json:"format"`
					} `json:"input_audio"`
				} `json:"content"`
			} `json:"messages"`
			ASROptions struct {
				Language string `json:"language"`
			} `json:"asr_options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.Model != "mimo-v2.5-asr" {
			t.Errorf("model = %q, want mimo-v2.5-asr", body.Model)
		}
		if len(body.Messages) != 1 || body.Messages[0].Role != "user" || len(body.Messages[0].Content) != 1 {
			t.Fatalf("messages = %+v, want one user message with one part", body.Messages)
		}
		part := body.Messages[0].Content[0]
		if part.Type != "input_audio" {
			t.Errorf("part type = %q, want input_audio", part.Type)
		}
		wantData := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString([]byte("PCM"))
		if part.InputAudio.Data != wantData {
			t.Errorf("input_audio.data = %q, want %q", part.InputAudio.Data, wantData)
		}
		if body.ASROptions.Language != "zh" {
			t.Errorf("asr_options.language = %q, want zh", body.ASROptions.Language)
		}
		if r.Header.Get("Authorization") != "Bearer t" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":" 床前明月光 "}}]}`))
	}))
	defer server.Close()

	client := NewClientWithHTTP(server.Client())
	cfg := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: server.URL, Token: "t", Model: "m", Style: StyleOpenAI}}}
	text, err := client.Transcribe(context.Background(), cfg, []byte("PCM"), "speech.wav", "mimo-v2.5-asr", "zh")
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if text != "床前明月光" {
		t.Fatalf("text = %q", text)
	}
}

func TestTranscribeFallsBackToChatOn404(t *testing.T) {
	var endpointHits, chatHits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/transcriptions":
			endpointHits++
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"message":"no such endpoint"}}`))
		case "/v1/chat/completions":
			chatHits++
			w.Write([]byte(`{"choices":[{"message":{"content":"大江东去"}}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewClientWithHTTP(server.Client())
	cfg := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: server.URL, Token: "t", Model: "m", Style: StyleOpenAI}}}
	for i := 0; i < 2; i++ {
		text, err := client.Transcribe(context.Background(), cfg, []byte("PCM"), "speech.wav", "custom-asr", "zh")
		if err != nil {
			t.Fatalf("Transcribe %d: %v", i, err)
		}
		if text != "大江东去" {
			t.Fatalf("text %d = %q", i, text)
		}
	}
	if endpointHits != 1 {
		t.Fatalf("transcriptions endpoint hit %d times, want 1", endpointHits)
	}
	if chatHits != 2 {
		t.Fatalf("chat endpoint hit %d times, want 2", chatHits)
	}
}

func TestTranscribeRejections(t *testing.T) {
	client := NewClientWithHTTP(http.DefaultClient)
	cfg := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: "https://api.example.com", Token: "t", Model: "m", Style: StyleOpenAI}}}
	if _, err := client.Transcribe(context.Background(), cfg, nil, "", "", "zh"); err == nil {
		t.Error("empty audio accepted")
	}

	anthropic := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: "https://api.anthropic.com", Token: "t", Model: "m", Style: StyleAnthropic}}}
	if _, err := client.Transcribe(context.Background(), anthropic, []byte("PCM"), "", "", "zh"); err == nil || !strings.Contains(err.Error(), "openai") {
		t.Errorf("anthropic provider accepted: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"text":"  "}`))
	}))
	defer server.Close()
	empty := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: server.URL, Token: "t", Model: "m", Style: StyleOpenAI}}}
	if _, err := client.Transcribe(context.Background(), empty, []byte("PCM"), "", "", "zh"); err == nil {
		t.Error("empty text accepted")
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"model not found"}}`))
	}))
	defer failing.Close()
	bad := Config{ActiveIndex: 0, Providers: []Provider{{BaseURL: failing.URL, Token: "t", Model: "m", Style: StyleOpenAI}}}
	_, err := client.Transcribe(context.Background(), bad, []byte("PCM"), "", "", "zh")
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Errorf("400 detail lost: %v", err)
	}
}
