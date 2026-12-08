// Package ffmpeg names the files video repair writes.
package ffmpeg

import "path/filepath"

// FixedPath returns where the repaired copy of input goes: next to it,
// named 修复后_<name>.
func FixedPath(input string) string {
	return filepath.Join(filepath.Dir(input), "修复后_"+filepath.Base(input))
}
