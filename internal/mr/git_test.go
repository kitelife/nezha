package mr

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRequestNormalize(t *testing.T) {
	dir := t.TempDir()
	req, err := Request{RepoPath: dir, TargetBranch: " refs/heads/feature/x "}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if req.BaseBranch != "master" {
		t.Errorf("base branch = %q, want master", req.BaseBranch)
	}
	if req.TargetBranch != "feature/x" {
		t.Errorf("target branch = %q", req.TargetBranch)
	}

	if _, err := (Request{RepoPath: dir}).Normalize(); err == nil {
		t.Error("missing target branch was accepted")
	}
	if _, err := (Request{RepoPath: dir, TargetBranch: "a..b"}).Normalize(); err == nil {
		t.Error("invalid target branch was accepted")
	}
	if _, err := (Request{RepoPath: dir, TargetBranch: "same", BaseBranch: "same"}).Normalize(); err == nil {
		t.Error("identical branches were accepted")
	}
	if _, err := (Request{RepoPath: filepath.Join(dir, "missing"), TargetBranch: "x"}).Normalize(); err == nil {
		t.Error("missing directory was accepted")
	}
	if _, err := (Request{RepoPath: dir, TargetBranch: "x", BaseBranch: "bad branch"}).Normalize(); err == nil {
		t.Error("branch with a space was accepted")
	}
}

func TestParseNameStatus(t *testing.T) {
	files := parseNameStatus("M\ta.go\nA\tb.go\nD\tc.go\nR100\told.go\tnew.go\n")
	want := []FileChange{
		{Status: "M", Path: "a.go"},
		{Status: "A", Path: "b.go"},
		{Status: "D", Path: "c.go"},
		{Status: "R100", Path: "old.go -> new.go"},
	}
	if len(files) != len(want) {
		t.Fatalf("files = %+v", files)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("files[%d] = %+v, want %+v", i, files[i], want[i])
		}
	}
}

func TestTruncateStatKeepsWholeLines(t *testing.T) {
	stat := strings.Repeat(" a.txt | 1 +\n", 2000)
	got := truncateStat(stat)
	if len(got) <= maxStatBytes || !strings.HasSuffix(got, "变更统计已截断，完整改动请查看 diff 附件或按文件读取]") {
		t.Fatalf("stat was not truncated cleanly: %q", got)
	}
	if short := truncateStat(" a.txt | 1 +"); short != " a.txt | 1 +" {
		t.Errorf("small stat changed: %q", short)
	}
}

func TestTruncatePatchKeepsWholeFiles(t *testing.T) {
	patch := "diff --git a/a b/a\n+one\n" + strings.Repeat("x", 100) + "\ndiff --git a/b b/b\n+two\n"
	got, truncated := truncatePatch(patch, 60)
	if !truncated {
		t.Fatal("patch was not truncated")
	}
	if !strings.Contains(got, "diff --git a/a b/a") || strings.Contains(got, "diff --git a/b b/b") {
		t.Fatalf("truncated patch cut mid-file: %q", got)
	}
	if full, truncated := truncatePatch("short\n", 60); truncated || full != "short\n" {
		t.Fatalf("small patch changed: %q, %v", full, truncated)
	}
}

func TestGitFlow(t *testing.T) {
	git := requireGit(t)
	remote, work := initRepo(t, git)

	repo, err := ResolveRepo(context.Background(), work)
	if err != nil {
		t.Fatalf("ResolveRepo: %v", err)
	}
	if repo.Remote != "origin" {
		t.Fatalf("remote = %q, want origin", repo.Remote)
	}
	ok, err := repo.BranchExists(context.Background(), "feature")
	if err != nil || !ok {
		t.Fatalf("feature branch: %v, %v", ok, err)
	}
	ok, err = repo.BranchExists(context.Background(), "no-such-branch")
	if err != nil || ok {
		t.Fatalf("missing branch: %v, %v", ok, err)
	}
	if err := repo.Fetch(context.Background(), "feature", "master"); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	baseRef, err := repo.ResolveRef(context.Background(), "master")
	if err != nil {
		t.Fatalf("ResolveRef: %v", err)
	}
	if want := "refs/remotes/origin/master"; baseRef != want {
		t.Fatalf("base ref = %q, want %q", baseRef, want)
	}

	worktree := filepath.Join(t.TempDir(), "wt")
	if err := repo.AddWorktree(context.Background(), worktree, repo.RemoteRef("feature")); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	diff, err := repo.Diff(context.Background(), worktree, baseRef)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if !strings.Contains(diff.Patch, "+feature line") {
		t.Errorf("patch misses the change: %q", diff.Patch)
	}
	if !strings.Contains(diff.Stat, "a.txt") {
		t.Errorf("stat = %q", diff.Stat)
	}
	if len(diff.Files) != 1 || diff.Files[0].Path != "a.txt" || diff.Files[0].Status != "M" {
		t.Errorf("files = %+v", diff.Files)
	}
	if len(diff.Commits) != 1 || diff.Commits[0] != "feature" {
		t.Errorf("commits = %q", diff.Commits)
	}
	if diff.Truncated {
		t.Error("small diff was truncated")
	}

	// An empty comparison is an error, not an empty report.
	if _, err := repo.Diff(context.Background(), worktree, repo.RemoteRef("feature")); err == nil {
		t.Error("diffing a branch against itself succeeded")
	}

	if err := repo.RemoveWorktree(context.Background(), worktree); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Errorf("worktree still exists: %v", err)
	}
	_ = remote
}

func TestResolveRepoWithoutRemote(t *testing.T) {
	git := requireGit(t)
	dir := t.TempDir()
	run(t, git, dir, "init", "--initial-branch=master")
	run(t, git, dir, "config", "user.email", "test@example.com")
	run(t, git, dir, "config", "user.name", "Test")
	writeFile(t, filepath.Join(dir, "a.txt"), "x\n")
	run(t, git, dir, "add", ".")
	run(t, git, dir, "commit", "-m", "base")

	if _, err := ResolveRepo(context.Background(), dir); err == nil {
		t.Error("a repository without remotes was accepted")
	}
}

func TestResolveRepoRejectsPlainDirectory(t *testing.T) {
	if _, err := ResolveRepo(context.Background(), t.TempDir()); err == nil {
		t.Error("a plain directory was accepted as a repository")
	}
}

func requireGit(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	return git
}

func initRepo(t *testing.T, git string) (remote, work string) {
	t.Helper()
	root := t.TempDir()
	remote = filepath.Join(root, "remote.git")
	work = filepath.Join(root, "work")
	run(t, git, root, "init", "--bare", "--initial-branch=master", remote)
	run(t, git, root, "clone", remote, work)
	run(t, git, work, "config", "user.email", "test@example.com")
	run(t, git, work, "config", "user.name", "Test")
	writeFile(t, filepath.Join(work, "a.txt"), "base line\n")
	run(t, git, work, "add", ".")
	run(t, git, work, "commit", "-m", "base")
	run(t, git, work, "push", "origin", "master")
	run(t, git, work, "checkout", "-b", "feature")
	writeFile(t, filepath.Join(work, "a.txt"), "base line\nfeature line\n")
	run(t, git, work, "add", ".")
	run(t, git, work, "commit", "-m", "feature")
	run(t, git, work, "push", "-u", "origin", "feature")
	run(t, git, work, "checkout", "master")
	return remote, work
}

func run(t *testing.T, git, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(git, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
