package tts

import (
	"context"
	"fmt"
	"strings"

	"github.com/xiayf/nezha/internal/ai"
)

// synthesizeCloud renders text through the active provider's OpenAI-compatible
// /v1/audio/speech endpoint.
func (m *Manager) synthesizeCloud(ctx context.Context, text string, opts Options, cloud *ai.Config) ([]byte, error) {
	provider, err := cloud.Active()
	if err != nil {
		return nil, err
	}
	if provider.Style != ai.StyleOpenAI {
		return nil, fmt.Errorf("当前 AI 服务（%s 风格）不支持语音合成，请选择 openai 风格的服务", provider.Style)
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = provider.Model
	}
	return m.client.Speech(ctx, provider, text, model, strings.TrimSpace(opts.Voice))
}
