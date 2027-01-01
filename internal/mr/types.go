// Package mr runs a code review of one branch against another. It resolves
// the repository, creates a dedicated git worktree for the target branch,
// reviews the diff with the configured Agent CLI and keeps the task, its
// progress and the report in SQLite.
package mr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Task status values.
const (
	StatusPending  = "pending"
	StatusRunning  = "running"
	StatusSuccess  = "success"
	StatusFailed   = "failed"
	StatusCanceled = "canceled"
)

// Task stages, in execution order.
const (
	StageQueued     = "queued"
	StageValidating = "validating"
	StageChecking   = "checking_remote"
	StagePreparing  = "preparing_worktree"
	StageDiffing    = "diffing"
	StageReviewing  = "reviewing"
	StageDone       = "done"
)

// Request is what the page submits.
type Request struct {
	RepoPath     string `json:"repo_path"`
	TargetBranch string `json:"target_branch"`
	BaseBranch   string `json:"base_branch"`
}

// Task is one review job. Report and LogLines are omitted from list results
// and filled by Get.
type Task struct {
	ID           int64    `json:"id"`
	RepoPath     string   `json:"repo_path"`
	TargetBranch string   `json:"target_branch"`
	BaseBranch   string   `json:"base_branch"`
	Status       string   `json:"status"`
	Stage        string   `json:"stage"`
	Percent      int      `json:"percent"`
	Message      string   `json:"message"`
	DiffStat     string   `json:"diff_stat"`
	Report       string   `json:"report"`
	Error        string   `json:"error"`
	WorktreePath string   `json:"worktree_path"`
	LogLines     []string `json:"log_lines"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
	FinishedAt   string   `json:"finished_at"`
	DurationMS   int64    `json:"duration_ms"`
}

// Done reports whether the task reached a terminal status.
func (t Task) Done() bool {
	switch t.Status {
	case StatusSuccess, StatusFailed, StatusCanceled:
		return true
	}
	return false
}

// Normalize trims the request, expands a leading ~ and defaults the base
// branch to master.
func (r Request) Normalize() (Request, error) {
	r.RepoPath = expandHome(strings.TrimSpace(r.RepoPath))
	r.TargetBranch = normalizeBranch(r.TargetBranch)
	r.BaseBranch = normalizeBranch(r.BaseBranch)
	if r.BaseBranch == "" {
		r.BaseBranch = "master"
	}
	if r.RepoPath == "" {
		return Request{}, fmt.Errorf("请选择代码库目录")
	}
	if !filepath.IsAbs(r.RepoPath) {
		abs, err := filepath.Abs(r.RepoPath)
		if err != nil {
			return Request{}, fmt.Errorf("解析代码库目录失败: %w", err)
		}
		r.RepoPath = abs
	}
	if info, err := os.Stat(r.RepoPath); err != nil || !info.IsDir() {
		return Request{}, fmt.Errorf("代码库目录不存在或不是目录: %s", r.RepoPath)
	}
	if r.TargetBranch == "" {
		return Request{}, fmt.Errorf("请填写目标分支")
	}
	if err := validateBranch(r.TargetBranch); err != nil {
		return Request{}, fmt.Errorf("目标分支不合法: %w", err)
	}
	if err := validateBranch(r.BaseBranch); err != nil {
		return Request{}, fmt.Errorf("比对分支不合法: %w", err)
	}
	if r.TargetBranch == r.BaseBranch {
		return Request{}, fmt.Errorf("目标分支与比对分支不能相同")
	}
	return r, nil
}

func expandHome(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// normalizeBranch accepts the common ways a branch is written in a terminal
// and returns the bare branch name.
func normalizeBranch(branch string) string {
	branch = strings.TrimSpace(branch)
	branch = strings.TrimPrefix(branch, "refs/heads/")
	for _, remote := range []string{"origin/", "upstream/"} {
		if strings.HasPrefix(branch, remote) {
			branch = strings.TrimPrefix(branch, remote)
		}
	}
	return branch
}

// validateBranch rejects names git would refuse, without requiring a
// repository. The rules mirror `git check-ref-format --branch` closely
// enough to catch typos before any network work starts.
func validateBranch(branch string) error {
	if branch == "" {
		return fmt.Errorf("分支名不能为空")
	}
	if strings.HasPrefix(branch, "-") {
		return fmt.Errorf("分支名不能以 - 开头")
	}
	if strings.HasPrefix(branch, "/") || strings.HasSuffix(branch, "/") {
		return fmt.Errorf("分支名不能以 / 开头或结尾")
	}
	if strings.Contains(branch, "//") {
		return fmt.Errorf("分支名不能包含连续的 /")
	}
	if strings.HasSuffix(branch, ".") {
		return fmt.Errorf("分支名不能以 . 结尾")
	}
	if strings.Contains(branch, "..") {
		return fmt.Errorf("分支名不能包含 ..")
	}
	if strings.Contains(branch, "@{") {
		return fmt.Errorf("分支名不能包含 @{")
	}
	for _, r := range branch {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("分支名不能包含控制字符")
		}
		if strings.ContainsRune(` ~^:?*[\`, r) {
			return fmt.Errorf("分支名不能包含字符 %q", r)
		}
	}
	return nil
}
