package agentcli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func fakeCLI(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	path := filepath.Join(t.TempDir(), "agentcli")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}
	return path
}

func TestRunSkipsReasoningParts(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"text_start","part":{"id":"r1","type":"reasoning"}}'
printf '%s\n' '{"type":"text_delta","partID":"r1","delta":"hidden thinking"}'
printf '%s\n' '{"type":"reasoning_delta","delta":"also hidden"}'
printf '%s\n' '{"type":"text_start","part":{"id":"t1","type":"text"}}'
printf '%s\n' '{"type":"text_delta","partID":"t1","delta":"visible answer"}'
`)
	var got strings.Builder
	err := Run(context.Background(), Config{Command: bin}, "hi", Options{
		OnText: func(delta string) error {
			got.WriteString(delta)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got.String() != "visible answer" {
		t.Fatalf("text = %q, want only the visible answer", got.String())
	}
}

func TestArgsExpandPlaceholdersAndAppendDefaults(t *testing.T) {
	cases := []struct {
		name     string
		cfg      Config
		prompt   string
		wantArgs []string
	}{
		{
			name:     "placeholders",
			cfg:      Config{Model: "gpt-5", ExtraArgs: "--model {model} -p {prompt}"},
			prompt:   "hi",
			wantArgs: []string{"--model", "gpt-5", "-p", "hi"},
		},
		{
			name:     "append model flag and prompt",
			cfg:      Config{Model: "acme/model", ExtraArgs: "run --format json"},
			prompt:   "hi",
			wantArgs: []string{"run", "--format", "json", "--model", "acme/model", "hi"},
		},
		{
			name:     "append prompt only",
			cfg:      Config{ExtraArgs: "run --format json --dangerously-skip-permissions"},
			prompt:   "review",
			wantArgs: []string{"run", "--format", "json", "--dangerously-skip-permissions", "review"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Args(c.cfg, c.prompt); !slices.Equal(got, c.wantArgs) {
				t.Fatalf("Args = %q, want %q", got, c.wantArgs)
			}
		})
	}
}

func TestRunPlainTextOutput(t *testing.T) {
	bin := fakeCLI(t, `printf '第一段\n\n第二段\n'`)
	var got strings.Builder
	err := Run(context.Background(), Config{Command: bin}, "hi", Options{
		OnText: func(text string) error {
			got.WriteString(text)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got.String() != "第一段\n\n第二段\n" {
		t.Fatalf("plain output = %q", got.String())
	}
}

func TestRunClaudeStreamJSON(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"春"}}}'
printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"晓"}}}'
printf '%s\n' '{"type":"result","result":"春晓"}'
`)
	var got strings.Builder
	err := Run(context.Background(), Config{Command: bin}, "hi", Options{
		OnText: func(text string) error {
			got.WriteString(text)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got.String() != "春晓" {
		t.Fatalf("stream output = %q", got.String())
	}
}

func TestRunUsesResultFallback(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"result","result":"完整回答"}'`)
	var got strings.Builder
	err := Run(context.Background(), Config{Command: bin}, "hi", Options{
		OnText: func(text string) error {
			got.WriteString(text)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got.String() != "完整回答" {
		t.Fatalf("fallback = %q", got.String())
	}
}

func TestRunReportsErrorEvent(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"error","error":{"name":"UnknownError","data":{"message":"Model not found"}}}'`)
	err := Run(context.Background(), Config{Command: bin}, "hi", Options{})
	if err == nil || !strings.Contains(err.Error(), "Model not found") {
		t.Fatalf("err = %v, want the CLI's message", err)
	}
}

func TestSplitArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"--attach http://localhost:4096", []string{"--attach", "http://localhost:4096"}},
		{`--label "two words" --path 'a b'`, []string{"--label", "two words", "--path", "a b"}},
		{`--path a\ b`, []string{"--path", "a b"}},
		{`--empty ""  --flag`, []string{"--empty", "", "--flag"}},
	}
	for _, c := range cases {
		if got := SplitArgs(c.in); !slices.Equal(got, c.want) {
			t.Errorf("SplitArgs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestStripControlArgs(t *testing.T) {
	got := StripControlArgs([]string{"run", "E\x00Q = \u0000α\nnext\tline\r\x1b"})
	want := []string{"run", "EQ = α\nnext\tline"}
	if !slices.Equal(got, want) {
		t.Fatalf("StripControlArgs = %q, want %q", got, want)
	}
}
