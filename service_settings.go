package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/xiayf/nezha/internal/ai"
	"github.com/xiayf/nezha/internal/cos"
	"github.com/xiayf/nezha/internal/execpath"
	"github.com/xiayf/nezha/internal/tts"
)

const (
	settingsFileName = "settings.json"
	cosConfigName    = "fileshare-cos.json"
)

// AIProviderSettings is one model service used by the classics Q&A.
type AIProviderSettings struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Token   string `json:"token"`
	Model   string `json:"model"`
	Style   string `json:"style"`
}

// AgentCLISettings configures the local agent CLI engine.
type AgentCLISettings struct {
	Command   string `json:"command"`
	Model     string `json:"model"`
	ExtraArgs string `json:"extra_args"`
}

// AISettings selects where questions go: a model service or a local agent
// CLI. Proxy is an optional HTTP proxy for model requests, such as
// http://127.0.0.1:7897.
type AISettings struct {
	Engine      string               `json:"engine"`
	AgentCLI    AgentCLISettings     `json:"agent_cli"`
	Providers   []AIProviderSettings `json:"providers"`
	ActiveIndex int                  `json:"active_index"`
	Proxy       string               `json:"proxy"`
}

// UnmarshalJSON also accepts the pre-Agent-CLI layout, where the same fields
// lived under "logoscode", so existing settings.json files keep working.
func (a *AISettings) UnmarshalJSON(data []byte) error {
	type plain AISettings
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var legacy struct {
		Logoscode *AgentCLISettings `json:"logoscode"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return err
	}
	if legacy.Logoscode != nil && p.AgentCLI == (AgentCLISettings{}) {
		p.AgentCLI = *legacy.Logoscode
	}
	*a = AISettings(p)
	return nil
}

// SpeechSettings configures the read-aloud voice and speech recognition used
// by the classics page.
type SpeechSettings struct {
	// Engine is "system" or "cloud"; "" means system.
	Engine string `json:"engine"`
	// SystemVoice names a system speech voice, such as Tingting.
	SystemVoice string `json:"system_voice"`
	// CloudVoice names a cloud speech voice, such as alloy.
	CloudVoice string `json:"cloud_voice"`
	// Model overrides the cloud speech model; "" uses the provider's model.
	Model string `json:"model"`
	// RecognizeModel overrides the cloud speech-to-text model; "" lets the
	// provider pick its default (whisper-1, or mimo-v2.5-asr for MiMo).
	RecognizeModel string `json:"recognize_model"`
	// WhisperCommand names the local whisper CLI; "" finds it on PATH.
	WhisperCommand string `json:"whisper_command"`
	// WhisperModel is a whisper.cpp ggml model file, or a model name for
	// OpenAI's whisper CLI; "" lets the CLI pick its default. A bare ggml
	// file name is searched in the user data models directory.
	WhisperModel string `json:"whisper_model"`
}

// ToolSettings is the optional executable paths and model configuration.
type ToolSettings struct {
	FFmpegPath   string         `json:"ffmpeg_path"`
	SevenZipPath string         `json:"seven_zip_path"`
	AI           AISettings     `json:"ai"`
	Speech       SpeechSettings `json:"speech"`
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
	FFmpegPath   string         `json:"ffmpeg_path"`
	SevenZipPath string         `json:"seven_zip_path"`
	COS          COSSettings    `json:"cos"`
	AI           AISettings     `json:"ai"`
	Speech       SpeechSettings `json:"speech"`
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
		AI:           normalizeAISettings(tools.AI),
		Speech:       normalizeSpeechSettings(tools.Speech),
	}, nil
}

// Save stores the settings. Empty executable paths fall back to automatic
// lookup, and an empty COS section removes the COS configuration.
func (Settings) Save(data SettingsData) error {
	tools := ToolSettings{
		FFmpegPath:   strings.TrimSpace(data.FFmpegPath),
		SevenZipPath: strings.TrimSpace(data.SevenZipPath),
		AI:           normalizeAISettings(data.AI),
		Speech:       normalizeSpeechSettings(data.Speech),
	}
	if tools.FFmpegPath != "" && !execpath.IsExecutable(tools.FFmpegPath) {
		return fmt.Errorf("ffmpeg 路径不可执行: %s", tools.FFmpegPath)
	}
	if tools.SevenZipPath != "" && !execpath.IsExecutable(tools.SevenZipPath) {
		return fmt.Errorf("7z 路径不可执行: %s", tools.SevenZipPath)
	}
	if err := ai.ValidateProxy(tools.AI.Proxy); err != nil {
		return err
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

// normalizeAISettings trims the provider fields, drops empty slots and keeps
// the active index in range, so a hand-edited settings file stays usable.
func normalizeAISettings(cfg AISettings) AISettings {
	engine := ai.EngineProvider
	switch strings.ToLower(strings.TrimSpace(cfg.Engine)) {
	case ai.EngineAgentCLI, "logoscode":
		engine = ai.EngineAgentCLI
	}
	out := AISettings{
		Engine: engine,
		AgentCLI: AgentCLISettings{
			Command:   strings.TrimSpace(cfg.AgentCLI.Command),
			Model:     strings.TrimSpace(cfg.AgentCLI.Model),
			ExtraArgs: strings.TrimSpace(cfg.AgentCLI.ExtraArgs),
		},
		Providers: []AIProviderSettings{},
		Proxy:     strings.TrimSpace(cfg.Proxy),
	}
	for _, p := range cfg.Providers {
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimSpace(p.BaseURL)
		p.Token = strings.TrimSpace(p.Token)
		p.Model = strings.TrimSpace(p.Model)
		p.Style = strings.TrimSpace(p.Style)
		if p.BaseURL == "" && p.Model == "" {
			continue
		}
		switch p.Style {
		case "anthropic", "openai":
		default:
			if strings.Contains(strings.ToLower(p.BaseURL), "anthropic.com") {
				p.Style = "anthropic"
			} else {
				p.Style = "openai"
			}
		}
		out.Providers = append(out.Providers, p)
	}
	out.ActiveIndex = cfg.ActiveIndex
	if out.ActiveIndex < 0 || out.ActiveIndex >= len(out.Providers) {
		out.ActiveIndex = 0
	}
	return out
}

// normalizeSpeechSettings trims the speech fields and maps an unknown engine
// to the system engine.
func normalizeSpeechSettings(cfg SpeechSettings) SpeechSettings {
	engine := tts.EngineSystem
	if strings.EqualFold(strings.TrimSpace(cfg.Engine), tts.EngineCloud) {
		engine = tts.EngineCloud
	}
	return SpeechSettings{
		Engine:         engine,
		SystemVoice:    strings.TrimSpace(cfg.SystemVoice),
		CloudVoice:     strings.TrimSpace(cfg.CloudVoice),
		Model:          strings.TrimSpace(cfg.Model),
		RecognizeModel: strings.TrimSpace(cfg.RecognizeModel),
		WhisperCommand: strings.TrimSpace(cfg.WhisperCommand),
		WhisperModel:   strings.TrimSpace(cfg.WhisperModel),
	}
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
