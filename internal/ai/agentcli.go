package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/xiayf/nezha/internal/agentcli"
)

// conversationPrompt folds an ask conversation into one Agent CLI message,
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

// runAgentCLI runs the CLI with a prompt and hands its streamed text deltas to
// send.
func runAgentCLI(ctx context.Context, cfg AgentCLIConfig, prompt string, send func(string) error) error {
	return agentcli.Run(ctx, agentcli.Config{
		Command:   cfg.Command,
		Model:     cfg.Model,
		ExtraArgs: cfg.ExtraArgs,
	}, prompt, agentcli.Options{OnText: send})
}
