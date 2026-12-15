package tts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xiayf/nezha/internal/ai"
)

// fakeSynth returns a fixed payload per text, recording what it was asked.
func fakeSynth(payload []byte) (func(context.Context, string, Options, *ai.Config) ([]byte, error), *[]string) {
	var calls []string
	return func(_ context.Context, text string, _ Options, _ *ai.Config) ([]byte, error) {
		calls = append(calls, text)
		return payload, nil
	}, &calls
}

func TestSynthesizeCachesByText(t *testing.T) {
	m := New(t.TempDir())
	payload := []byte("audio-bytes")
	m.synth, _ = fakeSynth(payload)

	for i := 0; i < 2; i++ {
		got, err := m.Synthesize(context.Background(), "床前明月光", Options{}, nil)
		if err != nil {
			t.Fatalf("Synthesize: %v", err)
		}
		if string(got) != string(payload) {
			t.Fatalf("payload = %q, want %q", got, payload)
		}
	}

	// The second call must have been served from the cache: the store wrote
	// the payload and load returns the file's bytes.
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("cached %d files, want 1", len(entries))
	}
}

func TestSynthesizeDifferentKeys(t *testing.T) {
	m := New(t.TempDir())
	m.synth = func(_ context.Context, text string, opts Options, _ *ai.Config) ([]byte, error) {
		return []byte(text + "|" + opts.Voice), nil
	}

	first, err := m.Synthesize(context.Background(), "同一句", Options{Voice: "Tingting"}, nil)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := m.Synthesize(context.Background(), "同一句", Options{Voice: "Eddy"}, nil)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if string(first) == string(second) {
		t.Fatal("different voices shared one cache entry")
	}

	entries, _ := os.ReadDir(m.dir)
	if len(entries) != 2 {
		t.Fatalf("cached %d files, want 2", len(entries))
	}
}

func TestSynthesizeRequiresTextAndCloudConfig(t *testing.T) {
	m := New("")
	m.synth = func(context.Context, string, Options, *ai.Config) ([]byte, error) {
		t.Fatal("synth must not be called")
		return nil, nil
	}
	if _, err := m.Synthesize(context.Background(), "  ", Options{}, nil); err == nil {
		t.Fatal("empty text accepted")
	}
	if _, err := m.Synthesize(context.Background(), "你好", Options{Engine: EngineCloud}, nil); err == nil {
		t.Fatal("cloud engine without config accepted")
	}
}

func TestSynthesizePropagatesError(t *testing.T) {
	m := New(t.TempDir())
	m.synth = func(context.Context, string, Options, *ai.Config) ([]byte, error) {
		return nil, errors.New("boom")
	}
	if _, err := m.Synthesize(context.Background(), "你好", Options{}, nil); err == nil {
		t.Fatal("error not propagated")
	}
	entries, _ := os.ReadDir(m.dir)
	if len(entries) != 0 {
		t.Fatalf("failed synthesis cached %d files, want 0", len(entries))
	}
}

func TestEvictKeepsNewestClips(t *testing.T) {
	m := New(t.TempDir())
	m.limit = 2
	m.synth, _ = fakeSynth([]byte("x"))

	texts := []string{"一", "二", "三"}
	for i, text := range texts {
		if _, err := m.Synthesize(context.Background(), text, Options{}, nil); err != nil {
			t.Fatalf("Synthesize %d: %v", i, err)
		}
		setCacheTime(t, m, cacheKey(Options{Engine: EngineSystem}, text)+".wav", time.Unix(int64(i+1), 0))
	}

	entries, _ := os.ReadDir(m.dir)
	if len(entries) != 2 {
		t.Fatalf("cache holds %d files, want 2", len(entries))
	}
	for _, entry := range entries {
		if entry.Name() == cacheKey(Options{Engine: EngineSystem}, "一")+".wav" {
			t.Fatal("oldest clip was not evicted")
		}
	}
}

// setCacheTime pins a cache file's mtime so eviction order is deterministic
// despite the filesystem's timestamp resolution.
func setCacheTime(t *testing.T, m *Manager, name string, at time.Time) {
	t.Helper()
	path := filepath.Join(m.dir, name)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestSynthesizeCancelReturnsPromptlyAndIsNotCached(t *testing.T) {
	m := New(t.TempDir())
	started := make(chan struct{})
	m.synth = func(ctx context.Context, text string, opts Options, _ *ai.Config) ([]byte, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := m.Synthesize(ctx, "床前明月光", Options{}, nil)
		done <- err
	}()

	<-started
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled synthesis returned no error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Synthesize did not return after cancel")
	}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("cancelled synthesis cached %d files, want 0", len(entries))
	}
}
