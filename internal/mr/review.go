package mr

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/xiayf/nezha/internal/logoscode"
)

// ReviewTimeout is the ceiling for one review. A large diff may legitimately
// take a while, but a stalled CLI must not run forever.
const ReviewTimeout = 30 * time.Minute

// ReviewAgentName is the read-only agent defined by the config below.
const ReviewAgentName = "mr-review"

// reviewAgentConfig defines a default-deny agent: only reading, searching and
// listing stay available. Tools are disabled in the map and every permission
// is denied first, then the read-only permissions are allowed; the CLI applies
// the last matching rule, so these allows must stay after the wildcard deny.
// --dangerously-skip-permissions cannot re-open a denied permission (it only
// auto-approves permissions that are not explicitly denied), which is what
// makes this the runner-level enforcement of the prompt's read-only rules.
const reviewAgentConfig = `{
  "$schema": "https://opencode.ai/config.json",
  "agent": {
    "mr-review": {
      "description": "只读代码评审：仅允许读取、搜索和列目录",
      "mode": "primary",
      "tools": {
        "bash": false,
        "edit": false,
        "write": false,
        "patch": false,
        "multiedit": false,
        "webfetch": false,
        "task": false,
        "skill": false,
        "todowrite": false,
        "todoread": false
      },
      "permission": {
        "*": "deny",
        "read": "allow",
        "grep": "allow",
        "glob": "allow",
        "list": "allow",
        "external_directory": "deny",
        "doom_loop": "deny",
        "sso_login": "deny"
      }
    }
  }
}
`

// WriteReviewAgentConfig writes the read-only agent config used by Review.
func WriteReviewAgentConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(reviewAgentConfig), 0o600)
}

// ReviewConfig describes one logoscode review run.
type ReviewConfig struct {
	Command     string
	Model       string
	ExtraArgs   string
	Worktree    string
	Title       string
	PatchPath   string
	AgentConfig string
	Prompt      string
	OnText      func(string) error
	OnTool      func(logoscode.Tool)
}

// Review runs the local logoscode CLI inside the worktree with the read-only
// review agent. Permissions are skipped so a headless run never waits for
// approval, but the agent config denies every write, command, network and
// external-directory permission, so skipping only applies to harmless reads.
// The worktree scopes reads to a disposable copy; it is a cwd, not a sandbox.
func Review(ctx context.Context, cfg ReviewConfig) error {
	opts := logoscode.Options{
		Dir:             cfg.Worktree,
		Title:           cfg.Title,
		SkipPermissions: true,
		Agent:           ReviewAgentName,
		ConfigPath:      cfg.AgentConfig,
		Pure:            true,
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
