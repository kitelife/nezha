package mr

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/xiayf/nezha/internal/logoscode"
)

func fakeCLI(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	path := filepath.Join(t.TempDir(), "logoscode")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}
	return path
}

func TestReviewStreamsTextAndTools(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"tool_use","part":{"type":"tool","tool":"read","state":{"status":"completed","title":"a.txt"}}}'
printf '%s\n' '{"type":"text_delta","delta":"# 报告\n"}'
printf '%s\n' '{"type":"text_delta","delta":"没有发现问题。"}'
`)
	var text strings.Builder
	var tools []logoscode.Tool
	err := Review(context.Background(), ReviewConfig{
		Command:  bin,
		Worktree: t.TempDir(),
		Prompt:   "review",
		OnText: func(delta string) error {
			text.WriteString(delta)
			return nil
		},
		OnTool: func(tool logoscode.Tool) {
			tools = append(tools, tool)
		},
	})
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	if text.String() != "# 报告\n没有发现问题。" {
		t.Errorf("text = %q", text.String())
	}
	if len(tools) != 1 || tools[0].Name != "read" || tools[0].Title != "a.txt" {
		t.Errorf("tools = %+v", tools)
	}
}

func TestReviewReportsCLIError(t *testing.T) {
	bin := fakeCLI(t, `printf '%s\n' '{"type":"error","error":{"name":"UnknownError","data":{"message":"模型不可用"}}}'
`)
	err := Review(context.Background(), ReviewConfig{
		Command:  bin,
		Worktree: t.TempDir(),
		Prompt:   "review",
		OnText:   func(string) error { return nil },
	})
	if err == nil || !strings.Contains(err.Error(), "模型不可用") {
		t.Fatalf("err = %v, want the CLI message", err)
	}
}

func TestReviewPassesHeadlessFlags(t *testing.T) {
	bin := fakeCLI(t, `printf '{"type":"text_delta","delta":"%s"}\n' "$*"
`)
	patch := filepath.Join(t.TempDir(), "review.diff")
	if err := os.WriteFile(patch, []byte("diff"), 0o600); err != nil {
		t.Fatalf("write patch: %v", err)
	}
	var args strings.Builder
	err := Review(context.Background(), ReviewConfig{
		Command:   bin,
		Worktree:  t.TempDir(),
		PatchPath: patch,
		Title:     "MR 分析 #1",
		Prompt:    "review",
		OnText: func(delta string) error {
			args.WriteString(delta)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	for _, want := range []string{"--dangerously-skip-permissions", "--dir", "--title", "--file=" + patch, "--", "review"} {
		if !strings.Contains(args.String(), want) {
			t.Errorf("args miss %q: %s", want, args.String())
		}
	}
	// The prompt must stay the final positional argument, not become another
	// value of an array option such as --file.
	if !strings.HasSuffix(strings.TrimSpace(args.String()), "review") {
		t.Errorf("prompt is not the last argument: %s", args.String())
	}
}

func TestReviewPrompt(t *testing.T) {
	prompt := ReviewPrompt(ReviewInput{
		TargetBranch:  "feature/x",
		BaseBranch:    "master",
		BaseRef:       "refs/remotes/origin/master",
		Stat:          " a.txt | 1 +",
		Files:         []string{"a.txt"},
		PatchAttached: true,
	})
	for _, want := range []string{
		"资深软件工程师", "feature/x", "master", "a.txt", "P0", "P1", "P2",
		"影响面", "风险等级", "变更本身", "实现方案",
		"安全", "性能", "测试", "证据", "refs/remotes/origin/master",
		ReportMarker, "输出协议",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt misses %q", want)
		}
	}
	if strings.Contains(prompt, "附件未包含完整 diff") {
		t.Error("attached prompt says the diff is missing")
	}
	truncated := ReviewPrompt(ReviewInput{TargetBranch: "a", BaseBranch: "b", Truncated: true, PatchAttached: true})
	if !strings.Contains(truncated, "已被截断") {
		t.Error("truncated prompt does not say so")
	}
}
