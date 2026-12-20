// Package asr turns recorded speech into text. The cloud transcription
// endpoint is tried first; a local whisper CLI stands in when the cloud is
// unavailable or fails.
package asr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/xiayf/nezha/internal/ai"
	"github.com/xiayf/nezha/internal/execpath"
)

// The engines that may produce a result.
const (
	EngineCloud = "cloud"
	EngineLocal = "local"
)

// Options select the cloud model and the local whisper CLI.
type Options struct {
	// Model overrides the cloud transcription model; "" lets the provider
	// pick its default (whisper-1, or mimo-v2.5-asr for Xiaomi MiMo).
	Model string
	// Whisper names the local CLI; "" searches whisper-cli, then whisper.
	Whisper string
	// WhisperModel is a whisper.cpp ggml model file, or a model name for
	// OpenAI's whisper CLI; "" lets the CLI pick its default. A bare ggml
	// file name is searched in ModelDirs and expanded to an absolute path.
	WhisperModel string
	// ModelDirs holds the directories searched for a bare ggml model file
	// name, such as the app's <user data>/models.
	ModelDirs []string
	// Language is passed to the recognizer; "" means "zh".
	Language string
}

// Result is the recognized text and the engine that produced it.
type Result struct {
	Text   string `json:"text"`
	Engine string `json:"engine"`
}

// Recognize turns recorded audio (16 kHz mono PCM16 WAV) into text. A nil or
// failing cloud config falls through to the local whisper CLI; when both fail
// the error names both reasons so the user knows what to configure or install.
func Recognize(ctx context.Context, client *ai.Client, cfg *ai.Config, audio []byte, opts Options) (Result, error) {
	if len(audio) == 0 {
		return Result{}, errors.New("录音内容为空")
	}
	language := strings.TrimSpace(opts.Language)
	if language == "" {
		language = "zh"
	}

	var cloudErr error
	if cfg == nil {
		cloudErr = errors.New("未配置可用的云端 AI 模型（需 openai 风格）")
	} else {
		text, err := client.Transcribe(ctx, *cfg, audio, "speech.wav", opts.Model, language)
		if err == nil {
			return Result{Text: text, Engine: EngineCloud}, nil
		}
		cloudErr = err
	}

	text, localErr := recognizeLocal(ctx, audio, opts, language)
	if localErr == nil {
		return Result{Text: text, Engine: EngineLocal}, nil
	}
	return Result{}, fmt.Errorf("语音识别失败：云端：%v；本地：%v", cloudErr, localErr)
}

// recognizeLocal transcribes audio with a local whisper CLI. whisper.cpp's
// whisper-cli takes a ggml model file and writes <input>.txt beside the wav;
// OpenAI's whisper CLI takes a model name and writes <name>.txt into an output
// directory.
func recognizeLocal(ctx context.Context, audio []byte, opts Options, language string) (string, error) {
	if runtime.GOOS == "windows" {
		return "", errors.New("Windows 暂不支持本地 whisper 识别")
	}
	bin, err := lookWhisper(opts.Whisper)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "nezha-asr-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(dir)
	wavPath := filepath.Join(dir, "speech.wav")
	if err := os.WriteFile(wavPath, audio, 0o600); err != nil {
		return "", fmt.Errorf("写入录音失败: %w", err)
	}

	var (
		args []string
		out  string
	)
	cpp := isWhisperCPP(bin)
	if cpp {
		model, err := resolveWhisperModel(opts.WhisperModel, opts.ModelDirs)
		if err != nil {
			return "", err
		}
		args = []string{"-m", model, "-f", wavPath, "-l", language, "-nt", "-otxt"}
		out = wavPath + ".txt"
	} else {
		model := strings.TrimSpace(opts.WhisperModel)
		if model == "" {
			model = "base"
		}
		args = []string{
			wavPath, "--model", model, "--language", language,
			"--output_format", "txt", "--output_dir", dir,
		}
		out = filepath.Join(dir, "speech.txt")
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("本地 whisper 识别失败: %w: %s", err, tail(strings.TrimSpace(stderr.String()), 300))
	}
	data, readErr := os.ReadFile(out)
	if readErr != nil && cpp {
		// Some whisper.cpp builds drop the audio extension from the output name.
		if alt, err := os.ReadFile(strings.TrimSuffix(wavPath, ".wav") + ".txt"); err == nil {
			data, readErr = alt, nil
		}
	}
	if readErr != nil {
		return "", fmt.Errorf("读取本地 whisper 输出失败: %w", readErr)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", errors.New("本地 whisper 没有返回文本")
	}
	return text, nil
}

// resolveWhisperModel turns the configured whisper.cpp model into a file
// path. A bare file name is searched in the given directories and expanded to
// an absolute path; anything with a path separator is used as configured,
// with a leading "~" expanded against the user's home directory.
func resolveWhisperModel(model string, dirs []string) (string, error) {
	model = expandHome(strings.TrimSpace(model))
	if model == "" {
		return "", errors.New("本地 whisper 需要指定 ggml 模型文件")
	}
	if strings.ContainsAny(model, `/\`) {
		return model, nil
	}
	for _, dir := range dirs {
		candidate := filepath.Join(dir, model)
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate, nil
		}
	}
	if len(dirs) == 0 {
		return "", fmt.Errorf("本地 whisper 模型 %s 需要填完整文件路径（未配置模型查找目录）", model)
	}
	return "", fmt.Errorf("本地 whisper 模型文件不存在: %s（已在 %s 下查找）", model, strings.Join(dirs, "、"))
}

// expandHome resolves a leading "~" or "~/" against the user's home
// directory; the CLI is exec'd without a shell, which would not expand it.
func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// lookWhisper resolves the local CLI: an explicit path wins, otherwise
// whisper.cpp's command is preferred over OpenAI's script.
func lookWhisper(override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		return execpath.LookOverride("whisper", override)
	}
	if bin, err := execpath.Look("whisper-cli"); err == nil {
		return bin, nil
	}
	return execpath.Look("whisper")
}

// isWhisperCPP reports whether bin is whisper.cpp's CLI, whose flags differ
// from OpenAI's whisper CLI. Anything else is treated as OpenAI's.
func isWhisperCPP(bin string) bool {
	name := strings.ToLower(filepath.Base(bin))
	return strings.Contains(name, "whisper-cli") || strings.Contains(name, "whisper-cpp")
}

func tail(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return "…" + s[len(s)-limit:]
}
