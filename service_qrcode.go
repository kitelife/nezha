package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

// QrCode saves generated QR code images.
type QrCode struct{}

// Save asks where to save the PNG whose base64 data (with or without a
// data: URL prefix) it receives, writes it there, and returns the path. It
// returns "" when the user cancels.
func (QrCode) Save(ctx context.Context, data string) (string, error) {
	if _, encoded, ok := strings.Cut(data, ","); ok {
		data = encoded
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", fmt.Errorf("Base64 解码失败: %w", err)
	}

	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.CallerWindow(ctx),
		Title:       "保存二维码",
		DefaultPath: "qrcode.png",
		Filters: []mygo.FileFilter{
			{Name: "PNG 图片", Extensions: []string{"png"}},
		},
	})
	if err != nil || target == "" {
		return "", err
	}
	if err := os.WriteFile(target, decoded, 0o644); err != nil {
		return "", fmt.Errorf("写入文件失败: %w", err)
	}
	return target, nil
}
