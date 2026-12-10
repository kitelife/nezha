package mr

import (
	"context"
	"time"

	"github.com/xiayf/nezha/internal/logoscode"
)

// ReviewTimeout is the ceiling for one review. A large diff may legitimately
// take a while, but a stalled CLI must not run forever.
const ReviewTimeout = 30 * time.Minute

// ReviewConfig describes one logoscode review run.
type ReviewConfig struct {
	Command   string
	Model     string
	ExtraArgs string
	Worktree  string
	Title     string
	PatchPath string
	Prompt    string
	OnText    func(string) error
	OnTool    func(logoscode.Tool)
}

// Review runs the local logoscode CLI inside the worktree. Tools are allowed
// without approval: the run is headless, and the worktree is a disposable copy
// of the repository, so the model can inspect files without touching the
// user's checkout.
func Review(ctx context.Context, cfg ReviewConfig) error {
	opts := logoscode.Options{
		Dir:             cfg.Worktree,
		Title:           cfg.Title,
		SkipPermissions: true,
		Timeout:         ReviewTimeout,
		OnText:          cfg.OnText,
		OnTool:          cfg.OnTool,
	}
	if cfg.PatchPath != "" {
		opts.Attach = []string{cfg.PatchPath}
	}
	return logoscode.Run(ctx, logoscode.Config{
		Command:   cfg.Command,
		Model:     cfg.Model,
		ExtraArgs: cfg.ExtraArgs,
	}, cfg.Prompt, opts)
}
