package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/xiayf/nezha/internal/archive"
)

// Archive compresses files and folders.
type Archive struct{}

// CompressRequest describes one compression job.
type CompressRequest struct {
	Source   string `json:"source"`
	Output   string `json:"output"`
	Password string `json:"password"`
	Use7z    bool   `json:"use7z"`
}

// Detect7z reports whether 7z is installed, or configured in settings.
func (Archive) Detect7z() bool {
	settings, err := loadToolSettings()
	if err != nil {
		return false
	}
	return archive.Detect7zWith(settings.SevenZipPath)
}

// Compress archives Source into Output. It uses 7z when requested and
// available, and ZIP otherwise; a non-empty Password encrypts the archive.
func (Archive) Compress(ctx context.Context, request CompressRequest) error {
	source := strings.TrimSpace(request.Source)
	output := strings.TrimSpace(request.Output)
	if source == "" {
		return fmt.Errorf("请先选择要压缩的文件或文件夹")
	}
	if output == "" {
		return fmt.Errorf("请选择压缩包的存放位置")
	}
	settings, err := loadToolSettings()
	if err != nil {
		return err
	}
	if request.Use7z && archive.Detect7zWith(settings.SevenZipPath) {
		return archive.Compress7zWith(ctx, settings.SevenZipPath, source, output, request.Password)
	}
	return archive.CompressZIP(source, output, request.Password)
}
