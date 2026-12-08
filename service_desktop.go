package main

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// Desktop exposes the clipboard and the file manager to the page.
type Desktop struct{}

// CopyText puts text on the clipboard.
func (Desktop) CopyText(text string) error {
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(text)),
	)))
}

// CopyImage puts a PNG on the clipboard. The data is base64 encoded, with or
// without a data: URL prefix.
func (Desktop) CopyImage(data string) error {
	if _, encoded, ok := strings.Cut(data, ","); ok {
		data = encoded
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return fmt.Errorf("Base64 解码失败: %w", err)
	}
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.PNG, decoded),
	)))
}

// OpenFolder opens a directory in the system's file manager.
func (Desktop) OpenFolder(path string) error {
	return mygo.Shell.OpenPath(path)
}
