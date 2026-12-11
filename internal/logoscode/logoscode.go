// Package logoscode runs the local logoscode CLI and turns its JSONL event
// stream into text deltas and tool activity callbacks. It is shared by the
// classics Q&A (internal/ai) and the MR review (internal/mr).
package logoscode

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

// Config selects the executable and the model flags.
type Config struct {
	// Command is the logoscode executable; "" finds it on PATH and in the
	// usual install locations.
	Command string
	// Model is passed as -m (provider/model); "" lets logoscode choose.
	Model string
	// ExtraArgs are additional flags for `logoscode run`, before the prompt.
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
	// Title names the CLI session.
	Title string
	// Attach lists files passed with -f, such as a diff.
	Attach []string
	// SkipPermissions passes --dangerously-skip-permissions, required for
	// headless runs that need tools; without it the CLI waits for approval.
	SkipPermissions bool
	// Agent selects a named agent from the CLI config; "" uses the default.
	Agent string
	// ConfigPath points the CLI at an extra config file through
	// OPENCODE_CONFIG. The CLI merges it with the user's global config, so a
	// caller can define an agent without editing the user's files.
	ConfigPath string
	// Pure disables external plugins for the run.
	Pure bool
	// Timeout caps the whole run; "" or 0 means five minutes.
	Timeout time.Duration
	// OnText receives streamed answer text. Returning an error aborts the run.
	OnText func(string) error
	// OnTool receives tool activity as it happens.
	OnTool func(Tool)
}

const defaultTimeout = 5 * time.Minute

// Run starts the CLI with prompt and streams its answer through opts.OnText.
// The CLI reports model and tool failures as JSON error events while still
// exiting successfully, so both channels are checked.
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
	args := []string{"run", "--format", "json"}
	if opts.Pure {
		args = append(args, "--pure")
	}
	if opts.SkipPermissions {
		args = append(args, "--dangerously-skip-permissions")
	}
	// Extra flags go before the prompt, which must stay last.
	args = append(args, SplitArgs(cfg.ExtraArgs)...)
	if opts.Agent != "" {
		args = append(args, "--agent", opts.Agent)
	}
	if cfg.Model != "" {
		args = append(args, "-m", cfg.Model)
	}
	if opts.Dir != "" {
		args = append(args, "--dir", opts.Dir)
	}
	if opts.Title != "" {
		args = append(args, "--title", opts.Title)
	}
	for _, file := range opts.Attach {
		// --file=... keeps yargs from reading the prompt that follows as one
		// more attachment, which happens with a bare -f path.
		args = append(args, "--file="+file)
	}
	// -- ends option parsing so the prompt can never be read as another value
	// of an array option such as --file, which yargs would otherwise do when
	// an attachment is followed by the positional prompt.
	args = append(args, "--", prompt)

	cmd := exec.CommandContext(ctx, bin, StripControlArgs(args)...)
	cmd.Dir = opts.Dir
	if cmd.Dir == "" {
		cmd.Dir = os.TempDir()
	}
	// A desktop app can inherit NODE from its launcher. The CLI carries its
	// own Node runtime and rejects a foreign one, so let it pick the embedded
	// runtime: the same as running `env -u NODE logoscode ...`. Any config the
	// launcher already pointed at is dropped so an explicit ConfigPath wins.
	cmd.Env = EnvWithout(os.Environ(), "NODE", "NODE_OPTIONS", "OPENCODE_CONFIG", "LOGOSCODE_CONFIG")
	if opts.ConfigPath != "" {
		cmd.Env = append(cmd.Env, "OPENCODE_CONFIG="+opts.ConfigPath)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("启动 logoscode 失败: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 logoscode 失败: %w", err)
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
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("logoscode 执行失败: %s", msg)
		}
		return fmt.Errorf("logoscode 执行失败: %w", waitErr)
	}
	return nil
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

// EnvWithout copies env, dropping the named variables.
func EnvWithout(env []string, names ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range names {
			if strings.EqualFold(name, n) {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

// Resolve finds the CLI: an explicit path, PATH, or the usual install
// locations a desktop app's PATH may omit.
func Resolve(configured string) (string, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		if p, err := exec.LookPath(configured); err == nil {
			return p, nil
		}
		if info, err := os.Stat(configured); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(configured); err == nil {
				return abs, nil
			}
			return configured, nil
		}
		return "", fmt.Errorf("找不到 logoscode 可执行文件: %s", configured)
	}
	if override := strings.TrimSpace(os.Getenv("NEZHA_LOGOSCODE")); override != "" {
		if info, err := os.Stat(override); err == nil && !info.IsDir() {
			return override, nil
		}
	}
	if p, err := exec.LookPath("logoscode"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".local", "bin", "logoscode"),
		filepath.Join(home, ".logoscode", "bin", "logoscode"),
	} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("未找到 logoscode 命令，请在设置中填写可执行文件路径")
}

// event is one JSON line of `logoscode run --format json`.
type event struct {
	Type   string `json:"type"`
	Delta  string `json:"delta"`
	PartID string `json:"partID"`
	Part   *part  `json:"part"`
	Error  struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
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

// scan reads the CLI's JSONL output and forwards text deltas and tool events.
func scan(r io.Reader, opts Options) error {
	batch := newDeltaBatcher(opts.OnText)
	defer batch.Close()

	// The CLI may also stream a reasoning part. Track which part each delta
	// belongs to, so thinking is never shown as the answer.
	partTypes := map[string]string{}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev event
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "text", "text_start":
			if ev.Part != nil && ev.Part.ID != "" {
				partTypes[ev.Part.ID] = ev.Part.Type
			}
		case "reasoning", "reasoning_delta", "thinking", "thinking_delta":
			// Reasoning is not part of the answer.
		case "text_delta":
			if isReasoningPart(partTypes[ev.PartID]) {
				continue
			}
			// "text" events repeat the whole part (and the user's prompt);
			// only the deltas keep the answer from being duplicated.
			if ev.Delta != "" {
				if err := batch.Add(ev.Delta); err != nil {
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
				msg = "logoscode 返回错误"
			}
			batch.fail(errors.New(msg))
			return batch.Close()
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("读取 logoscode 输出失败: %w", err)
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
