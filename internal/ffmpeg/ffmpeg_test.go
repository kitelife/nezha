package ffmpeg

import (
	"path/filepath"
	"testing"
)

func TestFixedPath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"/home/me/videos/a.mp4", "/home/me/videos/修复后_a.mp4"},
		{"/home/me/videos/无标题.mov", "/home/me/videos/修复后_无标题.mov"},
		{"a.mp4", "修复后_a.mp4"},
	}
	for _, test := range tests {
		want := filepath.FromSlash(test.want)
		if got := FixedPath(filepath.FromSlash(test.input)); got != want {
			t.Errorf("FixedPath(%q) = %q, want %q", test.input, got, want)
		}
	}
}
