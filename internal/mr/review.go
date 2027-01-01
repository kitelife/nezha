package mr

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/xiayf/nezha/internal/agentcli"
)

// ReviewTimeout is the ceiling for one review. A large diff may legitimately
// take a while, but a stalled CLI must not run forever.
const ReviewTimeout = 30 * time.Minute

// ReviewDiffFile is the diff copy placed in the worktree root so the agent
// CLI can read it with its read tools.
const ReviewDiffFile = "nezha-review.diff"

// ReviewConfig describes one Agent CLI review run.
type ReviewConfig struct {
	Command   string
	Model     string
	ExtraArgs string
	Worktree  string
	PatchPath string
	Prompt    string
	OnText    func(string) error
	OnTool    func(agentcli.Tool)
}

// Review runs the configured agent CLI inside the worktree. The prompt asks
// for a read-only review; the worktree scopes reads to a disposable copy and
// is a cwd, not a sandbox.
func Review(ctx context.Context, cfg ReviewConfig) error {
	if cfg.PatchPath != "" && cfg.Worktree != "" {
		data, err := os.ReadFile(cfg.PatchPath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(cfg.Worktree, ReviewDiffFile), data, 0o600); err != nil {
			return err
		}
	}
	return agentcli.Run(ctx, agentcli.Config{
		Command:   cfg.Command,
		Model:     cfg.Model,
		ExtraArgs: cfg.ExtraArgs,
	}, cfg.Prompt, agentcli.Options{
		Dir:     cfg.Worktree,
		Timeout: ReviewTimeout,
		OnText:  cfg.OnText,
		OnTool:  cfg.OnTool,
	})
}
