package ai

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
	"time"
	"unicode"
)

// conversationPrompt folds an ask conversation into one logoscode message,
// since the CLI call is stateless from the app's point of view.
func conversationPrompt(system string, msgs []Message) string {
	var b strings.Builder
	b.WriteString(system)
	b.WriteString("\n\nConversation so far:\n")
	for _, m := range msgs {
		role := "User"
		if m.Role == "assistant" {
			role = "Assistant"
		}
		fmt.Fprintf(&b, "\n%s:\n%s\n", role, m.Content)
	}
	return b.String()
}

// logoscodeEvent is one JSON line of `logoscode run --format json`.
type logoscodeEvent struct {
	Type  string `json:"type"`
	Delta string `json:"delta"`
	Error struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
}

// runLogoscode runs the CLI with a prompt and hands its streamed text deltas to
// send. The CLI reports model and tool failures as JSON error events while
// still exiting successfully, so both channels are checked.
func runLogoscode(ctx context.Context, cfg LogoscodeConfig, prompt string, send func(string) error) error {
	// Match the HTTP client's ceiling so a stalled CLI cannot run forever.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	bin, err := resolveLogoscode(cfg.Command)
	if err != nil {
		return err
	}
	args := []string{"run", "--format", "json"}
	// Extra flags go before the prompt, which must stay last.
	args = append(args, splitArgs(cfg.ExtraArgs)...)
	if cfg.Model != "" {
		args = append(args, "-m", cfg.Model)
	}
	args = append(args, prompt)

	cmd := exec.CommandContext(ctx, bin, stripControlArgs(args)...)
	// A neutral directory keeps the reader's project (AGENTS.md, tools) from
	// shaping the answer.
	cmd.Dir = os.TempDir()
	// A desktop app can inherit NODE from its launcher. The CLI carries its
	// own Node runtime and rejects a foreign one, so let it pick the embedded
	// runtime: the same as running `env -u NODE logoscode ...`.
	cmd.Env = envWithout(os.Environ(), "NODE", "NODE_OPTIONS")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("启动 logoscode 失败: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 logoscode 失败: %w", err)
	}
	scanErr := scanLogoscode(stdout, send)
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

// splitArgs splits the extra CLI flags the way a shell would: spaces separate
// them, single or double quotes keep a value together, and a backslash escapes
// the next character.
func splitArgs(s string) []string {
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

// stripControlArgs removes the control characters argv cannot carry. A NUL
// byte anywhere in an argument makes exec fail with EINVAL, and a text layer
// introduces one whenever a glyph has no Unicode mapping. Tabs and newlines
// stay: they are prompt layout.
func stripControlArgs(args []string) []string {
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

// scanLogoscode reads the CLI's JSONL output and forwards text deltas.
func scanLogoscode(r io.Reader, send func(string) error) error {
	batch := newDeltaBatcher(send)
	defer batch.Close()

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev logoscodeEvent
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "text_delta":
			// "text" events repeat the whole part (and the user's prompt);
			// only the deltas keep the answer from being duplicated.
			if ev.Delta != "" {
				if err := batch.Add(ev.Delta); err != nil {
					return err
				}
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

// envWithout copies env, dropping the named variables.
func envWithout(env []string, names ...string) []string {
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

// resolveLogoscode finds the CLI: an explicit path, PATH, or the usual install
// locations a desktop app's PATH may omit.
func resolveLogoscode(configured string) (string, error) {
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
