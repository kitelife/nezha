package execpath

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Look finds an executable by name. It searches PATH first, then the usual
// install locations, which a macOS app started from Finder does not inherit
// from the user's shell.
func Look(name string) (string, error) {
	if override := os.Getenv("NEZHA_" + strings.ToUpper(name)); override != "" {
		if isExecutable(override) {
			return override, nil
		}
		return "", fmt.Errorf("%s 指向的文件不可执行: %s", "NEZHA_"+strings.ToUpper(name), override)
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	for _, dir := range candidates() {
		for _, candidate := range names(name) {
			path := filepath.Join(dir, candidate)
			if isExecutable(path) {
				return path, nil
			}
		}
	}
	return "", fmt.Errorf("未找到 %s，请先安装并确保它在 PATH 中", name)
}

// LookOverride finds name like Look, but uses override when it is not empty:
// the executable path a user configured in the app's settings.
func LookOverride(name, override string) (string, error) {
	override = strings.TrimSpace(override)
	if override == "" {
		return Look(name)
	}
	if isExecutable(override) {
		return override, nil
	}
	return "", fmt.Errorf("%s 路径不可执行: %s", name, override)
}

// IsExecutable reports whether path names an executable file.
func IsExecutable(path string) bool {
	return isExecutable(path)
}

func names(name string) []string {
	if runtime.GOOS == "windows" {
		return []string{name + ".exe", name}
	}
	return []string{name}
}

func candidates() []string {
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		return []string{
			"/opt/homebrew/bin",
			"/usr/local/bin",
			"/opt/local/bin",
			"/usr/bin",
			filepath.Join(home, "bin"),
		}
	case "windows":
		home, _ := os.UserHomeDir()
		local := os.Getenv("LOCALAPPDATA")
		programFiles := os.Getenv("ProgramFiles")
		var dirs []string
		if programFiles != "" {
			dirs = append(dirs,
				filepath.Join(programFiles, "7-Zip"),
				filepath.Join(programFiles, "ffmpeg", "bin"),
			)
		}
		if local != "" {
			dirs = append(dirs,
				filepath.Join(local, "Programs", "7-Zip"),
				filepath.Join(local, "Programs", "ffmpeg", "bin"),
			)
		}
		dirs = append(dirs,
			`C:\7-Zip`,
			`C:\ffmpeg\bin`,
			filepath.Join(home, "scoop", "shims"),
		)
		return dirs
	default:
		return []string{
			"/usr/local/bin",
			"/usr/bin",
			"/bin",
		}
	}
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}
