package execpath

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func fileName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func TestLookUsesPath(t *testing.T) {
	dir := t.TempDir()
	want := writeFile(t, filepath.Join(dir, fileName("ffmpeg")), 0o755)
	t.Setenv("NEZHA_FFMPEG", "")
	t.Setenv("PATH", dir)

	got, err := Look("ffmpeg")
	if err != nil {
		t.Fatalf("Look: %v", err)
	}
	if got != want {
		t.Fatalf("Look = %q, want %q", got, want)
	}
}

func TestLookUsesOverride(t *testing.T) {
	dir := t.TempDir()
	want := writeFile(t, filepath.Join(dir, fileName("ffmpeg")), 0o755)
	t.Setenv("NEZHA_FFMPEG", want)
	t.Setenv("PATH", t.TempDir())

	got, err := Look("ffmpeg")
	if err != nil {
		t.Fatalf("Look: %v", err)
	}
	if got != want {
		t.Fatalf("Look = %q, want %q", got, want)
	}
}

func TestLookRejectsBrokenOverride(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not mark executables on Windows")
	}
	dir := t.TempDir()
	broken := writeFile(t, filepath.Join(dir, "ffmpeg"), 0o644)
	t.Setenv("NEZHA_FFMPEG", broken)

	_, err := Look("ffmpeg")
	if err == nil || !strings.Contains(err.Error(), "不可执行") {
		t.Fatalf("Look error = %v, want 不可执行", err)
	}
}

func TestLookReportsMissing(t *testing.T) {
	t.Setenv("NEZHA_NEZHA_MISSING_XYZ", "")
	t.Setenv("PATH", t.TempDir())

	if _, err := Look("nezha_missing_xyz"); err == nil {
		t.Fatal("Look found an executable that does not exist")
	}
}
