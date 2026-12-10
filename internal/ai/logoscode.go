package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/xiayf/nezha/internal/logoscode"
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

// runLogoscode runs the CLI with a prompt and hands its streamed text deltas to
// send.
func runLogoscode(ctx context.Context, cfg LogoscodeConfig, prompt string, send func(string) error) error {
	return logoscode.Run(ctx, logoscode.Config{
		Command:   cfg.Command,
		Model:     cfg.Model,
		ExtraArgs: cfg.ExtraArgs,
	}, prompt, logoscode.Options{OnText: send})
}

// splitArgs and stripControlArgs keep the existing tests and callers close to
// the shared implementation.
func splitArgs(s string) []string { return logoscode.SplitArgs(s) }

func stripControlArgs(args []string) []string { return logoscode.StripControlArgs(args) }
