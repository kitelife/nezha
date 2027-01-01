// Package agentcli runs a local agent CLI and turns its plain or JSONL output
// into text deltas and tool activity callbacks. It is shared by the classics
// Q&A (internal/ai) and the MR review (internal/mr).
package agentcli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Config selects the executable, model and argument template.
type Config struct {
	// Command is the CLI executable; an empty value requires the reader to
	// fill one in.
	Command string
	// Model fills the {model} placeholder in ExtraArgs; "" leaves it empty.
	Model string
	// ExtraArgs are the CLI arguments before the prompt. They may contain
	// {prompt} and {model}; when {prompt} is absent the prompt is appended as
	// the last argument.
	ExtraArgs string
}

// Tool describes one tool call the CLI reported, such as reading a file or
// running a command.
type Tool struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Title  string `json:"title"`
}

// Options controls one run.
type Options struct {
	// Dir is the working directory. "" uses the system temporary directory,
	// which keeps the caller's project from shaping the answer.
	Dir string
	// Timeout caps the whole run; "" or 0 means five minutes.
	Timeout time.Duration
	// OnText receives streamed answer text. Returning an error aborts the run.
	OnText func(string) error
	// OnTool receives tool activity as it happens.
	OnTool func(Tool)
}

const defaultTimeout = 5 * time.Minute

// Run starts the CLI with prompt and streams its answer through opts.OnText.
// The CLI may report failures as JSON error events while still exiting
// successfully, so both channels are checked.
func Run(ctx context.Context, cfg Config, prompt string, opts Options) error {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	bin, err := Resolve(cfg.Command)
	if err != nil {
		return err
	}
	args := Args(cfg, prompt)

	cmd := exec.CommandContext(ctx, bin, StripControlArgs(args)...)
	cmd.Dir = opts.Dir
	if cmd.Dir == "" {
		cmd.Dir = os.TempDir()
	}
	cmd.Env = os.Environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("启动 Agent CLI 失败: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 Agent CLI 失败: %w", err)
	}
	scanErr := scan(stdout, opts)
	if scanErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if scanErr != nil {
		return scanErr
	}
	if waitErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		hint := ""
		if strings.TrimSpace(cfg.ExtraArgs) == "" {
			hint = "（未配置命令行参数，部分 CLI 需要指定非交互模式参数）"
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("Agent CLI 执行失败: %s%s", msg, hint)
		}
		return fmt.Errorf("Agent CLI 执行失败: %w%s", waitErr, hint)
	}
	return nil
}

// Args expands the configured argument template. {prompt} and {model} are
// substituted per token; when the template has no {prompt}, the prompt is
// appended as the last argument, which suits CLIs that take the prompt
// positionally. A configured model not referenced by {model} is passed with
// the common --model flag.
func Args(cfg Config, prompt string) []string {
	args := SplitArgs(cfg.ExtraArgs)
	usedPrompt := false
	usedModel := false
	for i, arg := range args {
		if strings.Contains(arg, "{model}") {
			usedModel = true
			arg = strings.ReplaceAll(arg, "{model}", cfg.Model)
		}
		if strings.Contains(arg, "{prompt}") {
			usedPrompt = true
			arg = strings.ReplaceAll(arg, "{prompt}", prompt)
		}
		args[i] = arg
	}
	if cfg.Model != "" && !usedModel {
		args = append(args, "--model", cfg.Model)
	}
	if !usedPrompt {
		args = append(args, prompt)
	}
	return args
}

// SplitArgs splits the extra CLI flags the way a shell would: spaces separate
// them, single or double quotes keep a value together, and a backslash escapes
// the next character.
func SplitArgs(s string) []string {
	var args []string
	var word strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case quote != 0:
			if r == quote {
				quote = 0
			} else if r == '\\' && quote == '"' {
				escaped = true
			} else {
				word.WriteRune(r)
			}
		case r == '\\':
			escaped, inWord = true, true
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case unicode.IsSpace(r):
			if inWord {
				args = append(args, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		args = append(args, word.String())
	}
	return args
}

// StripControlArgs removes the control characters argv cannot carry. A NUL
// byte anywhere in an argument makes exec fail with EINVAL, and a text layer
// introduces one whenever a glyph has no Unicode mapping. Tabs and newlines
// stay: they are prompt layout.
func StripControlArgs(args []string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = strings.Map(func(r rune) rune {
			if r == '\n' || r == '\t' || !unicode.IsControl(r) {
				return r
			}
			return -1
		}, arg)
	}
	return out
}

// Resolve finds the CLI: an explicit path, or a command looked up on PATH. A
// desktop app's PATH may omit user install directories, so an absolute path
// always works.
func Resolve(configured string) (string, error) {
	configured = strings.TrimSpace(configured)
	if configured == "" {
		return "", errors.New("请在设置中填写 Agent CLI 可执行文件路径")
	}
	if p, err := exec.LookPath(configured); err == nil {
		return p, nil
	}
	if info, err := os.Stat(configured); err == nil && !info.IsDir() {
		if abs, err := filepath.Abs(configured); err == nil {
			return abs, nil
		}
		return configured, nil
	}
	return "", fmt.Errorf("找不到 Agent CLI 可执行文件: %s", configured)
}

// event is one JSON line of an agent CLI's structured output. Simple
// streaming CLIs emit {type:"text_delta",delta:"..."} and {type:"error",...};
// Claude's stream-json wraps deltas as
// {type:"stream_event",event:{delta:{type:"text_delta",text:"..."}}}. Plain
// text output is passed through untouched.
type event struct {
	Type   string          `json:"type"`
	Delta  json.RawMessage `json:"delta"`
	PartID string          `json:"partID"`
	Part   *part           `json:"part"`
	Event  json.RawMessage `json:"event"`
	Error  struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
	Message struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
	Result  string `json:"result"`
	IsError bool   `json:"is_error"`
}

type part struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Tool  string `json:"tool"`
	Title string `json:"title"`
	State struct {
		Status string `json:"status"`
		Title  string `json:"title"`
		Input  struct {
			FilePath    string `json:"filePath"`
			Path        string `json:"path"`
			Pattern     string `json:"pattern"`
			Command     string `json:"command"`
			Description string `json:"description"`
			Prompt      string `json:"prompt"`
		} `json:"input"`
	} `json:"state"`
}

// isReasoningPart reports whether a text part carries model reasoning rather
// than the user-visible answer.
func isReasoningPart(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "reasoning", "thinking", "analysis", "reasoning_delta", "thinking_delta":
		return true
	}
	return false
}

// toolTitle picks the most specific label the event carries: the tool's own
// title, then the file or pattern it works on.
func toolTitle(p *part) string {
	for _, value := range []string{
		p.State.Title, p.Title, p.State.Input.FilePath, p.State.Input.Path,
		p.State.Input.Pattern, p.State.Input.Command, p.State.Input.Description,
		p.State.Input.Prompt,
	} {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// deltaText decodes a delta field that is a plain string.
func deltaText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return ""
}

// scan reads the CLI's output and forwards text to send. Recognized JSONL
// events (text deltas/errors and Claude stream-json deltas) are interpreted;
// any other non-empty line is passed through as plain text so a plain-output
// CLI works without a wrapper. Claude's non-streaming result or assistant
// message is used as a fallback when no deltas arrived.
func scan(r io.Reader, opts Options) error {
	batch := newDeltaBatcher(opts.OnText)
	defer batch.Close()

	// The CLI may also stream a reasoning part. Track which part each delta
	// belongs to, so thinking is never shown as the answer.
	partTypes := map[string]string{}

	reader := bufio.NewReaderSize(r, 64<<10)
	plain := false
	sawDelta := false
	fallback := ""
	emit := func(text string) error {
		if text == "" {
			return nil
		}
		sawDelta = true
		return batch.Add(text)
	}
	for {
		raw, readErr := reader.ReadString('\n')
		if len(raw) > 0 {
			line := strings.TrimSpace(raw)
			if line == "" {
				if plain {
					if err := batch.Add(raw); err != nil {
						return err
					}
				}
			} else {
				var ev event
				if json.Unmarshal([]byte(line), &ev) != nil || ev.Type == "" {
					plain = true
					if err := batch.Add(raw); err != nil {
						return err
					}
				} else {
					switch ev.Type {
					case "text", "text_start":
						if ev.Part != nil && ev.Part.ID != "" {
							partTypes[ev.Part.ID] = ev.Part.Type
						}
					case "reasoning", "reasoning_delta", "thinking", "thinking_delta":
						// Reasoning is not part of the answer.
					case "text_delta":
						if !isReasoningPart(partTypes[ev.PartID]) {
							if err := emit(deltaText(ev.Delta)); err != nil {
								return err
							}
						}
					case "stream_event":
						var inner struct {
							Type  string `json:"type"`
							Delta struct {
								Type string `json:"type"`
								Text string `json:"text"`
							} `json:"delta"`
						}
						if json.Unmarshal(ev.Event, &inner) == nil && inner.Delta.Type == "text_delta" && inner.Delta.Text != "" {
							if err := emit(inner.Delta.Text); err != nil {
								return err
							}
						}
					case "tool_use":
						if opts.OnTool != nil && ev.Part != nil && ev.Part.Tool != "" {
							opts.OnTool(Tool{
								Name:   ev.Part.Tool,
								Status: ev.Part.State.Status,
								Title:  toolTitle(ev.Part),
							})
						}
					case "error":
						msg := ev.Error.Data.Message
						if msg == "" {
							msg = ev.Error.Message
						}
						if msg == "" {
							msg = ev.Error.Name
						}
						if msg == "" {
							msg = "Agent CLI 返回错误"
						}
						batch.fail(errors.New(msg))
						return batch.Close()
					case "result":
						if ev.IsError {
							msg := ev.Result
							if msg == "" {
								msg = "Agent CLI 返回错误"
							}
							batch.fail(errors.New(msg))
							return batch.Close()
						}
						if ev.Result != "" {
							fallback = ev.Result
						}
					case "assistant":
						var text strings.Builder
						for _, block := range ev.Message.Content {
							if block.Type == "text" {
								text.WriteString(block.Text)
							}
						}
						if text.Len() > 0 {
							fallback = text.String()
						}
					}
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("读取 Agent CLI 输出失败: %w", readErr)
		}
	}
	if !plain && !sawDelta && fallback != "" {
		if err := batch.Add(fallback); err != nil {
			return err
		}
	}
	return batch.Close()
}

// The CLI streams tokens, and sending each as its own value costs an IPC round
// trip and a render per token. The batcher coalesces deltas for a short window
// to keep the page smooth while the answer still feels immediate.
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
	if send == nil {
		send = func(string) error { return nil }
	}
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
