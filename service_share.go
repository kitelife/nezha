package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/cos"
	"github.com/xiayf/nezha/internal/store"
)

// Share uploads files to Tencent Cloud COS and keeps their history in the
// same SQLite database earlier versions wrote.
type Share struct {
	once  sync.Once
	store *store.Store
	err   error
}

// UploadedFile is one row of the upload history.
type UploadedFile struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	URL        string `json:"url"`
	UploadTime string `json:"upload_time"`
}

// NewShare returns the file sharing service.
func NewShare() *Share {
	return &Share{}
}

// Upload sends the file at filePath to COS and records it.
func (s *Share) Upload(ctx context.Context, filePath string) (UploadedFile, error) {
	if err := s.init(); err != nil {
		return UploadedFile{}, err
	}
	config, err := loadCOSConfig()
	if err != nil {
		return UploadedFile{}, err
	}

	result, err := cos.Upload(ctx, config, filePath)
	if err != nil {
		return UploadedFile{}, err
	}

	uploadTime := time.Now().Format(time.RFC3339)
	id, err := s.store.Insert(result.Name, result.Size, result.URL, uploadTime)
	if err != nil {
		return UploadedFile{}, err
	}
	return UploadedFile{
		ID:         id,
		Name:       result.Name,
		Size:       result.Size,
		URL:        result.URL,
		UploadTime: uploadTime,
	}, nil
}

// List returns the uploaded files, newest first.
func (s *Share) List() ([]UploadedFile, error) {
	if err := s.init(); err != nil {
		return nil, err
	}
	records, err := s.store.List()
	if err != nil {
		return nil, err
	}
	files := make([]UploadedFile, 0, len(records))
	for _, record := range records {
		files = append(files, UploadedFile{
			ID:         record.ID,
			Name:       record.Name,
			Size:       record.Size,
			URL:        record.URL,
			UploadTime: record.UploadTime,
		})
	}
	return files, nil
}

// Delete removes the file from COS and from the history.
func (s *Share) Delete(ctx context.Context, fileID int64) error {
	if err := s.init(); err != nil {
		return err
	}
	config, err := loadCOSConfig()
	if err != nil {
		return err
	}
	fileURL, err := s.store.URL(fileID)
	if err != nil {
		return err
	}
	if err := cos.Delete(ctx, config, fileURL); err != nil {
		return err
	}
	return s.store.Delete(fileID)
}

func (s *Share) init() error {
	s.once.Do(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			s.err = fmt.Errorf("获取数据目录失败: %w", err)
			return
		}
		s.store, s.err = store.Open(filepath.Join(dir, "db", "fileshare.db"))
	})
	return s.err
}

func loadCOSConfig() (cos.Config, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return cos.Config{}, fmt.Errorf("获取数据目录失败: %w", err)
	}
	config, err := cos.LoadConfig(filepath.Join(dir, "fileshare-cos.json"))
	if err != nil {
		return cos.Config{}, fmt.Errorf("%w；请先在「设置」中配置文件分享", err)
	}
	return config, nil
}
