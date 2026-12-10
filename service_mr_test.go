package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/xiayf/nezha/internal/mr"
)

// TestMRRunPipeline exercises the background pipeline with a real repository
// and a stand-in logoscode CLI: fetch, worktree, diff, review and persistence.
func TestMRRunPipeline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	// Ignore the user's global hooks and push options.
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	work := filepath.Join(root, "work")
	runGit(t, git, root, "init", "--bare", "--initial-branch=master", remote)
	runGit(t, git, root, "clone", remote, work)
	for _, args := range [][]string{
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
	} {
		runGit(t, git, work, args...)
	}
	writeTestFile(t, filepath.Join(work, "a.txt"), "base\n")
	runGit(t, git, work, "add", ".")
	runGit(t, git, work, "commit", "-m", "base")
	runGit(t, git, work, "push", "origin", "master")
	runGit(t, git, work, "checkout", "-b", "feature")
	writeTestFile(t, filepath.Join(work, "a.txt"), "base\nfeature\n")
	runGit(t, git, work, "add", ".")
	runGit(t, git, work, "commit", "-m", "feature")
	runGit(t, git, work, "push", "-u", "origin", "feature")
	runGit(t, git, work, "checkout", "master")

	bin := filepath.Join(t.TempDir(), "logoscode")
	script := `#!/bin/sh
printf '%s\n' '{"type":"tool_use","part":{"type":"tool","tool":"read","state":{"status":"completed","title":"a.txt"}}}'
printf '%s\n' '{"type":"text_delta","delta":"I will read the diff first.\n"}'
printf '%s\n' '{"type":"text_delta","delta":"<<<MR_REPORT>>>\n# MR 分析报告\n"}'
printf '%s\n' '{"type":"text_delta","delta":"没有发现问题。"}'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}

	store, err := mr.Open(filepath.Join(t.TempDir(), "db", "mr.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	task := mr.Task{
		RepoPath:     work,
		TargetBranch: "feature",
		BaseBranch:   "master",
		Status:       mr.StatusPending,
		Stage:        mr.StageQueued,
		CreatedAt:    "2026-01-01T00:00:00Z",
		UpdatedAt:    "2026-01-01T00:00:00Z",
	}
	id, err := store.Create(task)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	task.ID = id
	task.WorktreePath = filepath.Join(t.TempDir(), "tasks", "task-1", "worktree")
	if err := store.Update(task); err != nil {
		t.Fatalf("update task: %v", err)
	}

	manager := &mrManager{store: store, dir: filepath.Join(t.TempDir(), "mr"), runs: map[int64]*mrRun{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.active = id
	manager.runs[id] = &mrRun{task: task, cancel: cancel}

	manager.run(ctx, id, mr.Request{
		RepoPath:     work,
		TargetBranch: "feature",
		BaseBranch:   "master",
	}, LogoscodeSettings{Command: bin})

	got, err := store.Get(id)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != mr.StatusSuccess {
		t.Fatalf("status = %q, error = %q", got.Status, got.Error)
	}
	if got.Report != "# MR 分析报告\n没有发现问题。" {
		t.Errorf("report = %q, want the report without the narration", got.Report)
	}
	if strings.Contains(got.Report, "I will read the diff") {
		t.Errorf("narration leaked into the report: %q", got.Report)
	}
	if got.DiffStat == "" || got.FinishedAt == "" || got.DurationMS < 0 {
		t.Errorf("task fields incomplete: %+v", got)
	}
	if len(got.LogLines) == 0 || !strings.Contains(strings.Join(got.LogLines, "\n"), "读取 a.txt") {
		t.Errorf("logs = %q", got.LogLines)
	}
	if _, err := os.Stat(filepath.Join(manager.taskDir(id), "review.diff")); err != nil {
		t.Errorf("review.diff missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(manager.taskDir(id), "report.md")); err != nil {
		t.Errorf("report.md missing: %v", err)
	}
	if manager.active != 0 {
		t.Errorf("active task still set: %d", manager.active)
	}
}

func TestMRRunFailsWhenBranchMissing(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	work := filepath.Join(root, "work")
	runGit(t, git, root, "init", "--bare", "--initial-branch=master", remote)
	runGit(t, git, root, "clone", remote, work)
	runGit(t, git, work, "config", "user.email", "test@example.com")
	runGit(t, git, work, "config", "user.name", "Test")
	writeTestFile(t, filepath.Join(work, "a.txt"), "base\n")
	runGit(t, git, work, "add", ".")
	runGit(t, git, work, "commit", "-m", "base")
	runGit(t, git, work, "push", "origin", "master")

	store, err := mr.Open(filepath.Join(t.TempDir(), "mr.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	task := mr.Task{RepoPath: work, TargetBranch: "missing", BaseBranch: "master", CreatedAt: "t", UpdatedAt: "t"}
	id, err := store.Create(task)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	task.ID = id

	manager := &mrManager{store: store, dir: t.TempDir(), runs: map[int64]*mrRun{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.active = id
	manager.runs[id] = &mrRun{task: task, cancel: cancel}

	manager.run(ctx, id, mr.Request{RepoPath: work, TargetBranch: "missing", BaseBranch: "master"}, LogoscodeSettings{})

	got, err := store.Get(id)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if got.Status != mr.StatusFailed || !strings.Contains(got.Error, "不存在分支") {
		t.Fatalf("task = %+v", got)
	}
}

func runGit(t *testing.T, git, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(git, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
