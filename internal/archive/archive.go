// Package archive compresses files with 7z when it is installed, and with
// ZIP (optionally AES-256 encrypted) otherwise.
package archive

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/yeka/zip"

	"github.com/xiayf/nezha/internal/execpath"
)

// Detect7z reports whether the 7z command is available.
func Detect7z() bool {
	return Detect7zWith("")
}

// Detect7zWith reports whether 7z is available, preferring the executable at
// override when it is not empty.
func Detect7zWith(override string) bool {
	_, err := execpath.LookOverride("7z", override)
	return err == nil
}

// Compress7z archives source into output with 7z. An empty password leaves
// the archive unencrypted; otherwise the file names are encrypted too.
func Compress7z(ctx context.Context, source, output, password string) error {
	return Compress7zWith(ctx, "", source, output, password)
}

// Compress7zWith is Compress7z with an optional executable path.
func Compress7zWith(ctx context.Context, override, source, output, password string) error {
	binary, err := execpath.LookOverride("7z", override)
	if err != nil {
		return err
	}
	args := []string{"a"}
	if password != "" {
		args = append(args, "-p"+password, "-mhe=on")
	}
	args = append(args, output, source)

	cmd := exec.CommandContext(ctx, binary, args...)
	combined, err := cmd.CombinedOutput()
	if err != nil {
		message := string(combined)
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("7z 压缩失败: %s", message)
	}
	return nil
}

// CompressZIP archives source into output as ZIP. A non-empty password
// encrypts every entry with AES-256.
func CompressZIP(source, output, password string) (err error) {
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("读取源路径失败: %w", err)
	}

	file, err := os.Create(output)
	if err != nil {
		return fmt.Errorf("创建输出文件失败: %w", err)
	}
	defer func() {
		if err != nil {
			file.Close()
			os.Remove(output)
		}
	}()

	writer := zip.NewWriter(file)

	if info.IsDir() {
		err = addDir(writer, source, password)
	} else {
		err = addFile(writer, source, filepath.Base(source), password)
	}
	if err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return fmt.Errorf("完成压缩失败: %w", err)
	}
	if err = file.Close(); err != nil {
		return fmt.Errorf("完成压缩失败: %w", err)
	}
	return nil
}

func addDir(writer *zip.Writer, dir, password string) error {
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("读取目录失败: %w", walkErr)
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return fmt.Errorf("路径处理失败: %w", err)
		}
		return addFile(writer, path, filepath.ToSlash(relative), password)
	})
}

func addFile(writer *zip.Writer, path, name, password string) error {
	source, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开文件失败: %w", err)
	}
	defer source.Close()

	var entry io.Writer
	if password != "" {
		entry, err = writer.Encrypt(name, password, zip.AES256Encryption)
	} else {
		entry, err = writer.Create(name)
	}
	if err != nil {
		return fmt.Errorf("创建压缩文件失败: %w", err)
	}
	if _, err := io.Copy(entry, source); err != nil {
		return fmt.Errorf("写入压缩包失败: %w", err)
	}
	return nil
}
