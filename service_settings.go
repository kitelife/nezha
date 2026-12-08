package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/cos"
	"github.com/xiayf/nezha/internal/execpath"
)

const (
	settingsFileName = "settings.json"
	cosConfigName    = "fileshare-cos.json"
)

// ToolSettings is the optional executable paths for the tools.
type ToolSettings struct {
	FFmpegPath   string `json:"ffmpeg_path"`
	SevenZipPath string `json:"seven_zip_path"`
}

// COSSettings is the editable Tencent Cloud COS configuration.
type COSSettings struct {
	SecretID  string `json:"secret_id"`
	SecretKey string `json:"secret_key"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
	Prefix    string `json:"prefix"`
}

// SettingsData is everything the settings page reads and writes.
type SettingsData struct {
	FFmpegPath   string      `json:"ffmpeg_path"`
	SevenZipPath string      `json:"seven_zip_path"`
	COS          COSSettings `json:"cos"`
}

// Settings exposes the app and tool configuration to the page, so users do
// not have to edit the JSON files in the data directory by hand.
type Settings struct{}

// Load returns the current settings, with empty values when nothing is
// configured yet.
func (Settings) Load() (SettingsData, error) {
	tools, err := loadToolSettings()
	if err != nil {
		return SettingsData{}, err
	}
	cosConfig, err := loadCOSSettings()
	if err != nil {
		return SettingsData{}, err
	}
	return SettingsData{
		FFmpegPath:   tools.FFmpegPath,
		SevenZipPath: tools.SevenZipPath,
		COS:          cosConfig,
	}, nil
}

// Save stores the settings. Empty executable paths fall back to automatic
// lookup, and an empty COS section removes the COS configuration.
func (Settings) Save(data SettingsData) error {
	tools := ToolSettings{
		FFmpegPath:   strings.TrimSpace(data.FFmpegPath),
		SevenZipPath: strings.TrimSpace(data.SevenZipPath),
	}
	if tools.FFmpegPath != "" && !execpath.IsExecutable(tools.FFmpegPath) {
		return fmt.Errorf("ffmpeg 路径不可执行: %s", tools.FFmpegPath)
	}
	if tools.SevenZipPath != "" && !execpath.IsExecutable(tools.SevenZipPath) {
		return fmt.Errorf("7z 路径不可执行: %s", tools.SevenZipPath)
	}
	cosConfig, err := normalizeCOSSettings(data.COS)
	if err != nil {
		return err
	}
	if err := saveToolSettings(tools); err != nil {
		return err
	}
	return writeCOSSettings(cosConfig)
}

// loadToolSettings reads settings.json. A missing file is not an error.
func loadToolSettings() (ToolSettings, error) {
	path, err := settingsPath()
	if err != nil {
		return ToolSettings{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ToolSettings{}, nil
		}
		return ToolSettings{}, fmt.Errorf("读取设置失败: %w", err)
	}
	var tools ToolSettings
	if err := json.Unmarshal(data, &tools); err != nil {
		return ToolSettings{}, fmt.Errorf("解析设置失败: %w", err)
	}
	return tools, nil
}

func saveToolSettings(tools ToolSettings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(tools, "", "  ")
	if err != nil {
		return fmt.Errorf("编码设置失败: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建设置目录失败: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("写入设置失败: %w", err)
	}
	return nil
}

func loadCOSSettings() (COSSettings, error) {
	path, err := cosSettingsPath()
	if err != nil {
		return COSSettings{}, err
	}
	cfg, err := cos.ReadConfig(path)
	if err != nil {
		return COSSettings{}, err
	}
	return COSSettings{
		SecretID:  cfg.SecretID,
		SecretKey: cfg.SecretKey,
		Bucket:    cfg.Bucket,
		Region:    cfg.Region,
		Prefix:    cfg.Prefix,
	}, nil
}

func normalizeCOSSettings(settings COSSettings) (cos.Config, error) {
	cfg := cos.Config{
		SecretID:  strings.TrimSpace(settings.SecretID),
		SecretKey: strings.TrimSpace(settings.SecretKey),
		Bucket:    strings.TrimSpace(settings.Bucket),
		Region:    strings.TrimSpace(settings.Region),
		Prefix:    strings.TrimSpace(settings.Prefix),
	}
	if cfg.SecretID == "" && cfg.SecretKey == "" && cfg.Bucket == "" && cfg.Region == "" {
		return cos.Config{}, nil
	}
	if cfg.SecretID == "" || cfg.SecretKey == "" || cfg.Bucket == "" || cfg.Region == "" {
		return cos.Config{}, fmt.Errorf("COS 配置不完整，请填写 SecretId、SecretKey、Bucket 和 Region")
	}
	return cfg, nil
}

func writeCOSSettings(cfg cos.Config) error {
	path, err := cosSettingsPath()
	if err != nil {
		return err
	}
	if cfg.SecretID == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("清除 COS 配置失败: %w", err)
		}
		return nil
	}
	return cos.WriteConfig(path, cfg)
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", fmt.Errorf("获取数据目录失败: %w", err)
	}
	return filepath.Join(dir, settingsFileName), nil
}

func cosSettingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", fmt.Errorf("获取数据目录失败: %w", err)
	}
	return filepath.Join(dir, cosConfigName), nil
}
