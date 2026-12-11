package mr

import (
	"os"
	"path/filepath"
)

// UntrustedDataSuffix marks workspace instruction files that belong to the
// reviewed branch. Renaming them keeps the CLI from auto-loading them as
// high-priority instructions, while leaving their content readable as data.
const UntrustedDataSuffix = ".untrusted-data"

// instructionFiles are the project-level files the CLI may load as instructions.
var instructionFiles = []string{
	"AGENTS.md",
	"CLAUDE.md",
	"OPENCODE.md",
	"LOGOSCODE.md",
	"GEMINI.md",
	"CONTEXT.md",
	".cursorrules",
	filepath.Join(".github", "copilot-instructions.md"),
}

// NeutralizeInstructionFiles renames workspace instruction files in the
// disposable worktree. The reviewed branch is untrusted: a modified AGENTS.md
// could otherwise be promoted to a system-level instruction ahead of the
// review prompt. The returned names are the files that were moved.
func NeutralizeInstructionFiles(root string) []string {
	var renamed []string
	for _, name := range instructionFiles {
		path := filepath.Join(root, name)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		target := path + UntrustedDataSuffix
		_ = os.Remove(target)
		if err := os.Rename(path, target); err == nil {
			renamed = append(renamed, name)
		}
	}
	return renamed
}
