package logoscode

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunSkipsReasoningParts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	bin := filepath.Join(t.TempDir(), "logoscode")
	script := `#!/bin/sh
printf '%s\n' '{"type":"text_start","part":{"id":"r1","type":"reasoning"}}'
printf '%s\n' '{"type":"text_delta","partID":"r1","delta":"hidden thinking"}'
printf '%s\n' '{"type":"reasoning_delta","delta":"also hidden"}'
printf '%s\n' '{"type":"text_start","part":{"id":"t1","type":"text"}}'
printf '%s\n' '{"type":"text_delta","partID":"t1","delta":"visible answer"}'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}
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
