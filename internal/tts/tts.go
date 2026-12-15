// Package tts synthesizes spoken audio through the system speech engine or
// a cloud provider, caching results on disk so repeated lines start at once.
package tts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/xiayf/nezha/internal/ai"
)

// The synthesis engines.
const (
	EngineSystem = "system"
	EngineCloud  = "cloud"
)

// defaultCacheLimit caps how many synthesized clips stay cached; the oldest
// are evicted beyond it.
const defaultCacheLimit = 200

// Options select the engine and voice for one synthesis.
type Options struct {
	// Engine is "system" or "cloud"; "" means system.
	Engine string `json:"engine"`
	// Voice names the timbre; "" lets the engine pick its default.
	Voice string `json:"voice"`
	// Model overrides the cloud speech model; "" uses the provider's model.
	Model string `json:"model"`
}

// Voice is one system speech voice.
type Voice struct {
	Name   string `json:"name"`
	Locale string `json:"locale"`
}

// Manager synthesizes text into audio bytes and caches the results under a
// data directory. A nil directory disables caching.
type Manager struct {
	mu    sync.Mutex
	dir   string
	limit int

	client *ai.Client

	// synth stands in for the real engines in tests.
	synth func(ctx context.Context, text string, opts Options, cloud *ai.Config) ([]byte, error)
}

// New creates a manager caching under dir. An empty dir disables the cache.
func New(dir string) *Manager {
	return &Manager{dir: dir, limit: defaultCacheLimit, client: ai.NewClient()}
}

// NormalizeEngine maps an unknown engine name to the system engine.
func NormalizeEngine(engine string) string {
	if strings.EqualFold(strings.TrimSpace(engine), EngineCloud) {
		return EngineCloud
	}
	return EngineSystem
}

// Synthesize returns the audio bytes for text, serving a cached clip when
// one exists. Cloud synthesis needs the caller's AI config.
func (m *Manager) Synthesize(ctx context.Context, text string, opts Options, cloud *ai.Config) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("朗读内容为空")
	}
	opts.Engine = NormalizeEngine(opts.Engine)
	if opts.Engine == EngineCloud && cloud == nil {
		return nil, fmt.Errorf("云端语音需要可用的 AI 模型配置")
	}

	fetch := m.synth
	if fetch == nil {
		fetch = m.realSynth
	}
	if m.dir == "" {
		return fetch(ctx, text, opts, cloud)
	}

	key := cacheKey(opts, text)
	if data, err := m.load(key); err == nil {
		return data, nil
	}
	data, err := fetch(ctx, text, opts, cloud)
	if err != nil {
		return nil, err
	}
	// A cache write failure only costs speed, not playback.
	_ = m.store(key, data)
	return data, nil
}

// realSynth dispatches to the selected engine.
func (m *Manager) realSynth(ctx context.Context, text string, opts Options, cloud *ai.Config) ([]byte, error) {
	if opts.Engine == EngineCloud {
		return m.synthesizeCloud(ctx, text, opts, cloud)
	}
	return synthesizeSystem(ctx, text, opts)
}

// cacheKey hashes the engine settings and the text into a cache file name.
func cacheKey(opts Options, text string) string {
	sum := sha256.Sum256([]byte(opts.Engine + "\x00" + opts.Voice + "\x00" + opts.Model + "\x00" + text))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) path(key string) string {
	return filepath.Join(m.dir, key+".wav")
}

// load returns a cached clip, if one exists.
func (m *Manager) load(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return os.ReadFile(m.path(key))
}

// store writes a clip atomically and evicts the oldest entries beyond the
// limit.
func (m *Manager) store(key string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(m.dir, ".tts-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, m.path(key)); err != nil {
		os.Remove(name)
		return err
	}
	m.evict()
	return nil
}

// evict removes the oldest cached clips beyond the limit. The caller holds
// the mutex.
func (m *Manager) evict() {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return
	}
	type clip struct {
		name    string
		modTime int64
	}
	var clips []clip
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || len(name) != 68 || !strings.HasSuffix(name, ".wav") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		clips = append(clips, clip{name: name, modTime: info.ModTime().UnixNano()})
	}
	if len(clips) <= m.limit {
		return
	}
	sort.Slice(clips, func(i, j int) bool { return clips[i].modTime < clips[j].modTime })
	for _, c := range clips[:len(clips)-m.limit] {
		os.Remove(filepath.Join(m.dir, c.name))
	}
}
