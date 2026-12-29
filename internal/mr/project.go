package mr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Project is a saved repository entry so a review can be started by picking a
// project instead of browsing for its directory each time.
type Project struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	RepoPath  string `json:"repo_path"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// NormalizeProject trims the fields, expands a leading ~ and validates that the
// repository directory exists.
func NormalizeProject(p Project) (Project, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.RepoPath = expandHome(strings.TrimSpace(p.RepoPath))
	if p.Name == "" {
		return Project{}, fmt.Errorf("请填写项目名称")
	}
	if p.RepoPath == "" {
		return Project{}, fmt.Errorf("请选择代码库目录")
	}
	if !filepath.IsAbs(p.RepoPath) {
		abs, err := filepath.Abs(p.RepoPath)
		if err != nil {
			return Project{}, fmt.Errorf("解析代码库目录失败: %w", err)
		}
		p.RepoPath = abs
	}
	if info, err := os.Stat(p.RepoPath); err != nil || !info.IsDir() {
		return Project{}, fmt.Errorf("代码库目录不存在或不是目录: %s", p.RepoPath)
	}
	return p, nil
}
