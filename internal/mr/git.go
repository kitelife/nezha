package mr

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Network operations get their own ceiling so a credential prompt or a slow
// remote cannot stall a review forever.
const gitNetworkTimeout = 2 * time.Minute

// MaxPatchBytes is the largest diff passed to the model as an attachment.
// Larger diffs are summarized and the model reads the files in the worktree.
// A multi-megabyte patch is hundreds of thousands of tokens, which crowds out
// the reasoning the review depends on.
const MaxPatchBytes = 512 << 10

// maxStatBytes bounds the --stat summary, which grows with the number of files
// and otherwise has no ceiling.
const maxStatBytes = 8 << 10

// maxCommitSubjects bounds how many commit titles are carried into the prompt.
const maxCommitSubjects = 20

// Repo is a resolved repository and the remote branches are read from.
type Repo struct {
	Root   string
	Remote string
}

// Diff holds what the review needs to know about the change.
type Diff struct {
	BaseRef          string
	Patch            string
	Stat             string
	Files            []FileChange
	Commits          []string
	CommitsTruncated bool
	Truncated        bool
}

// ResolveRepo finds the top level of the repository containing dir and picks
// the remote to read branches from.
func ResolveRepo(ctx context.Context, dir string) (Repo, error) {
	out, err := gitOutput(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Repo{}, fmt.Errorf("不是 git 仓库: %s", dir)
	}
	root := strings.TrimSpace(out)
	if root == "" {
		return Repo{}, fmt.Errorf("不是 git 仓库: %s", dir)
	}
	remotes, err := gitOutput(ctx, root, "remote")
	if err != nil {
		return Repo{}, err
	}
	var names []string
	for _, line := range strings.Split(remotes, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return Repo{}, fmt.Errorf("仓库未配置远程仓库，无法确认目标分支")
	}
	remote := names[0]
	for _, name := range names {
		if name == "origin" {
			remote = "origin"
			break
		}
	}
	return Repo{Root: root, Remote: remote}, nil
}

// BranchExists reports whether the remote has the branch.
func (r Repo) BranchExists(ctx context.Context, branch string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, gitNetworkTimeout)
	defer cancel()
	out, err := gitOutput(ctx, r.Root, "ls-remote", "--heads", r.Remote, branch)
	if err != nil {
		return false, fmt.Errorf("查询远程分支失败: %w", err)
	}
	return strings.TrimSpace(out) != "", nil
}

// Fetch updates the remote-tracking refs for the branches. A branch missing
// on the remote is not fetched; callers check existence first.
func (r Repo) Fetch(ctx context.Context, branches ...string) error {
	ctx, cancel := context.WithTimeout(ctx, gitNetworkTimeout)
	defer cancel()
	args := []string{"fetch", "--no-tags", r.Remote}
	for _, branch := range branches {
		args = append(args, fmt.Sprintf("+%s:refs/remotes/%s/%s", branch, r.Remote, branch))
	}
	_, err := gitOutput(ctx, r.Root, args...)
	if err != nil {
		return fmt.Errorf("拉取分支失败: %w", err)
	}
	return nil
}

// RemoteRef returns the full remote-tracking ref for a branch.
func (r Repo) RemoteRef(branch string) string {
	return "refs/remotes/" + r.Remote + "/" + branch
}

// ResolveRef finds a usable ref for a branch: the remote-tracking ref first,
// then a local branch.
func (r Repo) ResolveRef(ctx context.Context, branch string) (string, error) {
	candidates := []string{r.RemoteRef(branch), "refs/heads/" + branch, branch}
	for _, ref := range candidates {
		if _, err := gitOutput(ctx, r.Root, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref, nil
		}
	}
	return "", fmt.Errorf("找不到分支 %s，请确认分支名", branch)
}

// AddWorktree creates a detached worktree for ref at path.
func (r Repo) AddWorktree(ctx context.Context, path, ref string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建任务目录失败: %w", err)
	}
	// A leftover worktree with the same path would fail the add; remove it
	// first. The path is owned by the app and named after the task id.
	_ = os.RemoveAll(path)
	if _, err := gitOutput(ctx, r.Root, "worktree", "add", "--detach", "--force", path, ref); err != nil {
		return fmt.Errorf("创建 worktree 失败: %w", err)
	}
	return nil
}

// RemoveWorktree removes the worktree and its administrative entry.
func (r Repo) RemoveWorktree(ctx context.Context, path string) error {
	if _, err := gitOutput(ctx, r.Root, "worktree", "remove", "--force", path); err != nil {
		// The repository may be gone or the worktree already deleted; fall
		// back to removing the directory and pruning stale metadata.
		_ = os.RemoveAll(path)
		_, _ = gitOutput(ctx, r.Root, "worktree", "prune")
		return nil
	}
	_, _ = gitOutput(ctx, r.Root, "worktree", "prune")
	return nil
}

// Diff reviews target (checked out as HEAD in worktree) against base using
// three-dot semantics: only changes introduced since the common ancestor.
func (r Repo) Diff(ctx context.Context, worktree, baseRef string) (Diff, error) {
	if _, err := gitOutput(ctx, worktree, "merge-base", baseRef, "HEAD"); err != nil {
		return Diff{}, fmt.Errorf("两个分支没有共同祖先，无法比较")
	}
	stat, err := gitOutput(ctx, worktree, "diff", "--stat", "--no-color", "--no-ext-diff", baseRef+"...HEAD")
	if err != nil {
		return Diff{}, fmt.Errorf("生成 diff 失败: %w", err)
	}
	stat = strings.Trim(stat, "\n")
	if stat == "" {
		return Diff{}, fmt.Errorf("两个分支之间没有差异")
	}
	nameStatus, err := gitOutput(ctx, worktree, "diff", "--name-status", "--find-renames", "--no-color", "--no-ext-diff", baseRef+"...HEAD")
	if err != nil {
		return Diff{}, fmt.Errorf("生成变更文件列表失败: %w", err)
	}
	patch, err := gitOutput(ctx, worktree, "diff", "--no-color", "--no-ext-diff", baseRef+"...HEAD")
	if err != nil {
		return Diff{}, fmt.Errorf("生成 diff 失败: %w", err)
	}
	diff := Diff{
		BaseRef: baseRef,
		Stat:    truncateStat(stat),
		Files:   parseNameStatus(nameStatus),
	}
	diff.Commits, diff.CommitsTruncated = commitSubjects(ctx, worktree, baseRef)
	diff.Patch, diff.Truncated = truncatePatch(patch, MaxPatchBytes)
	return diff, nil
}

// commitSubjects returns the non-merge commit titles the target branch added
// since the common ancestor. They give the model the change intent that a diff
// alone does not carry. A missing log (shallow clone, unusual base) must not
// fail the review, so errors are ignored.
func commitSubjects(ctx context.Context, worktree, baseRef string) ([]string, bool) {
	out, err := gitOutput(ctx, worktree, "log", "--no-merges", "--format=%s", baseRef+"..HEAD")
	if err != nil {
		return nil, false
	}
	subjects := splitLines(out)
	if len(subjects) <= maxCommitSubjects {
		return subjects, false
	}
	return subjects[:maxCommitSubjects], true
}

// parseNameStatus turns `git diff --name-status` lines into file changes. A
// rename or copy line carries the old and new path in separate fields.
func parseNameStatus(out string) []FileChange {
	var files []FileChange
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		status := strings.TrimSpace(fields[0])
		path := fields[1]
		if (strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C")) && len(fields) >= 3 {
			path = fields[1] + " -> " + fields[2]
		}
		files = append(files, FileChange{Status: status, Path: path})
	}
	return files
}

// truncateStat caps the stat summary at a whole line.
func truncateStat(stat string) string {
	if len(stat) <= maxStatBytes {
		return stat
	}
	cut := strings.LastIndexByte(stat[:maxStatBytes], '\n')
	if cut <= 0 {
		cut = maxStatBytes
	}
	return stat[:cut] + "\n[变更统计已截断，完整改动请查看 diff 附件或按文件读取]"
}

// truncatePatch cuts a patch at a file boundary so the model never sees half
// a hunk, and reports whether it had to cut.
func truncatePatch(patch string, max int) (string, bool) {
	if len(patch) <= max {
		return patch, false
	}
	cut := strings.LastIndex(patch[:max], "\ndiff --git ")
	if cut <= 0 {
		cut = max
	}
	return patch[:cut] + "\n\n[diff 已截断，剩余变更请在工作区中按文件查看]\n", true
}

func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// gitOutput runs git in dir and returns stdout, folding stderr into the error
// so the page shows what actually went wrong.
func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir, "--no-pager", "-c", "core.quotepath=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	// Never wait for a credential prompt: a desktop app has no terminal.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return stdout.String(), nil
}
