package main

import (
	"context"

	"github.com/egoist/mygo"
)

// Files opens the system's file and folder pickers for the page.
type Files struct{}

// PickVideos asks for one or more files to repair.
func (Files) PickVideos(ctx context.Context) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   mygo.CallerWindow(ctx),
		Title:    "选择视频文件",
		Multiple: true,
	})
}

// PickFile asks for one file, optionally limited to extensions. It returns
// "" when the user cancels.
func (Files) PickFile(ctx context.Context, extensions []string) (string, error) {
	options := mygo.OpenDialogOptions{
		Parent: mygo.CallerWindow(ctx),
		Title:  "选择文件",
	}
	if len(extensions) > 0 {
		options.Filters = []mygo.FileFilter{{Name: "文件", Extensions: extensions}}
	}
	paths, err := mygo.Dialog.Open(options)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// PickFolder asks for a directory. It returns "" when the user cancels.
func (Files) PickFolder(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    mygo.CallerWindow(ctx),
		Title:     "选择文件夹",
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
