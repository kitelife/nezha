package tts

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"

	"github.com/xiayf/nezha/internal/execpath"
)

// synthesizeSystem renders text through the operating system's speech engine.
func synthesizeSystem(ctx context.Context, text string, opts Options) ([]byte, error) {
	if runtime.GOOS != "darwin" {
		return nil, fmt.Errorf("当前平台（%s）暂不支持系统语音朗读，请使用云端引擎", runtime.GOOS)
	}
	return synthesizeSay(ctx, text, opts)
}

// synthesizeSay renders text with the macOS `say` command as a 22.05 kHz
// 16-bit little-endian PCM wav file.
func synthesizeSay(ctx context.Context, text string, opts Options) ([]byte, error) {
	bin, err := execpath.Look("say")
	if err != nil {
		return nil, err
	}
	out, err := os.CreateTemp("", "nezha-tts-*.wav")
	if err != nil {
		return nil, fmt.Errorf("创建临时文件失败: %w", err)
	}
	target := out.Name()
	out.Close()
	defer os.Remove(target)

	args := []string{"-o", target, "--data-format=LEI16@22050"}
	if voice := strings.TrimSpace(opts.Voice); voice != "" {
		args = append(args, "-v", voice)
	}
	args = append(args, text)

	cmd := exec.CommandContext(ctx, bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("系统语音合成失败: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return os.ReadFile(target)
}

// SystemVoices lists the Chinese voices installed on the system, Chinese
// locales first. Platforms without a system engine report none.
func SystemVoices(ctx context.Context) ([]Voice, error) {
	if runtime.GOOS != "darwin" {
		return nil, nil
	}
	bin, err := execpath.Look("say")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, "-v", "?")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("读取系统语音列表失败: %w", err)
	}
	var voices []Voice
	for _, line := range strings.Split(string(output), "\n") {
		// A line looks like "Tingting            zh_CN    # 您好，我是婷婷。";
		// the sample after '#' is dropped and the last field is the locale.
		head, _, ok := strings.Cut(line, "#")
		if !ok {
			continue
		}
		fields := strings.Fields(head)
		if len(fields) < 2 {
			continue
		}
		locale := fields[len(fields)-1]
		if !strings.HasPrefix(locale, "zh") {
			continue
		}
		voices = append(voices, Voice{Name: strings.Join(fields[:len(fields)-1], " "), Locale: locale})
	}
	sort.Slice(voices, func(i, j int) bool {
		if voices[i].Locale != voices[j].Locale {
			return voices[i].Locale < voices[j].Locale
		}
		return voices[i].Name < voices[j].Name
	})
	return voices, nil
}
