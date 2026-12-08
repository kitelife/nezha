package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/execpath"
	"github.com/xiayf/nezha/internal/ffmpeg"
)

// Video repairs broken video files by remuxing them with ffmpeg.
type Video struct{}

// FixProgress reports how many files a Fix call has handled.
type FixProgress struct {
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Input string `json:"input"`
}

// FixResult is the outcome for one input file.
type FixResult struct {
	Input  string `json:"input"`
	Output string `json:"output"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// Fix remuxes each input into 修复后_<name> in the same directory. Results
// are also streamed through progress as each file finishes.
func (Video) Fix(ctx context.Context, inputs []string, progress *mygo.Channel[FixProgress]) ([]FixResult, error) {
	settings, err := loadToolSettings()
	if err != nil {
		return nil, err
	}
	binary, err := execpath.LookOverride("ffmpeg", settings.FFmpegPath)
	if err != nil {
		return nil, err
	}

	results := make([]FixResult, 0, len(inputs))
	for index, input := range inputs {
		if err := ctx.Err(); err != nil {
			return results, err
		}

		output := ffmpeg.FixedPath(input)
		result := FixResult{Input: input, Output: output}

		cmd := exec.CommandContext(ctx, binary, "-y", "-i", input, "-c", "copy", output)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			result.Error = strings.TrimSpace(stderr.String())
			if result.Error == "" {
				result.Error = err.Error()
			}
		} else {
			result.OK = true
		}
		results = append(results, result)

		if progress != nil {
			if err := progress.Send(FixProgress{Done: index + 1, Total: len(inputs), Input: input}); err != nil {
				if errors.Is(err, mygo.ErrChannelClosed) {
					return results, nil
				}
				return results, err
			}
		}
	}
	return results, nil
}
