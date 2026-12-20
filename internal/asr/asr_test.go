package asr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/xiayf/nezha/internal/ai"
)

// writeScript stores an executable shell script and returns its path. Tests
// that need a unix shell skip elsewhere.
func writeScript(t *testing.T, name, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake needs a unix shell")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
	return path
}

func testConfig(baseURL string) *ai.Config {
	return &ai.Config{
		Engine:      ai.EngineProvider,
		ActiveIndex: 0,
		Providers: []ai.Provider{{
			Name:    "test",
			BaseURL: baseURL,
			Token:   "t",
			Model:   "m",
			Style:   ai.StyleOpenAI,
		}},
	}
}

func TestRecognizePrefersCloud(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`{"text":"静夜思"}`))
	}))
	defer server.Close()

	client := ai.NewClientWithHTTP(server.Client())
	// A broken local CLI proves the cloud answer is used before it is tried.
	res, err := Recognize(context.Background(), client, testConfig(server.URL), []byte("wav"), Options{
		Model:   "whisper-1",
		Whisper: filepath.Join(t.TempDir(), "whisper-cli"),
	})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if res.Engine != EngineCloud || res.Text != "静夜思" {
		t.Fatalf("result = %+v, want cloud 静夜思", res)
	}
}

func TestRecognizeFallsBackToWhisperCLI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"message":"boom"}}`))
	}))
	defer server.Close()

	argsLog := filepath.Join(t.TempDir(), "args.txt")
	script := writeScript(t, "whisper-cli",
		"#!/bin/sh\n"+
			"printf '%s\\n' \"$@\" > "+argsLog+"\n"+
			"while [ $# -gt 0 ]; do\n"+
			"  if [ \"$1\" = \"-f\" ]; then printf '%s\\n' '床前明月光' > \"$2.txt\"; fi\n"+
			"  shift\n"+
			"done\n")

	client := ai.NewClientWithHTTP(server.Client())
	res, err := Recognize(context.Background(), client, testConfig(server.URL), []byte("wav"), Options{
		Whisper:      script,
		WhisperModel: "/models/ggml-base.bin",
	})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if res.Engine != EngineLocal || res.Text != "床前明月光" {
		t.Fatalf("result = %+v, want local 床前明月光", res)
	}
	args, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	for _, want := range []string{"-m\n", "/models/ggml-base.bin\n", "-l\n", "zh\n", "-nt\n", "-otxt\n"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("whisper-cli args = %q, missing %q", string(args), want)
		}
	}
}

func TestRecognizeOpenAIWhisperShape(t *testing.T) {
	argsLog := filepath.Join(t.TempDir(), "args.txt")
	script := writeScript(t, "whisper",
		"#!/bin/sh\n"+
			"printf '%s\\n' \"$@\" > "+argsLog+"\n"+
			"outdir=\"\"\n"+
			"while [ $# -gt 0 ]; do\n"+
			"  if [ \"$1\" = \"--output_dir\" ]; then outdir=\"$2\"; fi\n"+
			"  shift\n"+
			"done\n"+
			"printf '%s\\n' '春眠不觉晓' > \"$outdir/speech.txt\"\n")

	client := ai.NewClientWithHTTP(http.DefaultClient)
	res, err := Recognize(context.Background(), client, nil, []byte("wav"), Options{Whisper: script})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if res.Engine != EngineLocal || res.Text != "春眠不觉晓" {
		t.Fatalf("result = %+v, want local 春眠不觉晓", res)
	}
	args, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	for _, want := range []string{"--model\nbase\n", "--language\nzh\n", "--output_format\ntxt\n", "--output_dir\n"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("whisper args = %q, missing %q", string(args), want)
		}
	}
}

func TestRecognizeBothFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":{"message":"no transcription"}}`))
	}))
	defer server.Close()

	client := ai.NewClientWithHTTP(server.Client())
	_, err := Recognize(context.Background(), client, testConfig(server.URL), []byte("wav"), Options{
		Whisper: filepath.Join(t.TempDir(), "missing-whisper"),
	})
	if err == nil {
		t.Fatal("both engines failed but no error returned")
	}
	if !strings.Contains(err.Error(), "云端") || !strings.Contains(err.Error(), "no transcription") {
		t.Errorf("error hides the cloud reason: %v", err)
	}
	if !strings.Contains(err.Error(), "本地") || !strings.Contains(err.Error(), "不可执行") {
		t.Errorf("error hides the local reason: %v", err)
	}
}

func TestRecognizeMiMoCloud(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"静夜思"}}]}`))
	}))
	defer server.Close()

	client := ai.NewClientWithHTTP(server.Client())
	res, err := Recognize(context.Background(), client, testConfig(server.URL), []byte("wav"), Options{
		Model:    "mimo-v2.5-asr",
		Language: "zh",
	})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if res.Engine != EngineCloud || res.Text != "静夜思" {
		t.Fatalf("result = %+v, want cloud 静夜思", res)
	}
}

func TestRecognizeEmptyAudio(t *testing.T) {
	if _, err := Recognize(context.Background(), ai.NewClientWithHTTP(http.DefaultClient), nil, nil, Options{}); err == nil {
		t.Fatal("empty audio accepted")
	}
}

func TestRecognizeResolvesBareModelName(t *testing.T) {
	argsLog := filepath.Join(t.TempDir(), "args.txt")
	script := writeScript(t, "whisper-cli",
		"#!/bin/sh\n"+
			"printf '%s\\n' \"$@\" > "+argsLog+"\n"+
			"while [ $# -gt 0 ]; do\n"+
			"  if [ \"$1\" = \"-f\" ]; then printf '%s\\n' '床前明月光' > \"$2.txt\"; fi\n"+
			"  shift\n"+
			"done\n")
	modelsDir := t.TempDir()
	modelPath := filepath.Join(modelsDir, "ggml-test.bin")
	if err := os.WriteFile(modelPath, []byte("ggml"), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	client := ai.NewClientWithHTTP(http.DefaultClient)
	res, err := Recognize(context.Background(), client, nil, []byte("wav"), Options{
		Whisper:      script,
		WhisperModel: "ggml-test.bin",
		ModelDirs:    []string{filepath.Join(modelsDir, "missing"), modelsDir},
	})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if res.Engine != EngineLocal || res.Text != "床前明月光" {
		t.Fatalf("result = %+v, want local 床前明月光", res)
	}
	args, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	for _, want := range []string{"-m\n", modelPath + "\n"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("whisper-cli args = %q, missing %q", string(args), want)
		}
	}
}

func TestRecognizeMissingBareModelName(t *testing.T) {
	script := writeScript(t, "whisper-cli", "#!/bin/sh\nexit 0\n")
	modelsDir := t.TempDir()

	client := ai.NewClientWithHTTP(http.DefaultClient)
	_, err := Recognize(context.Background(), client, nil, []byte("wav"), Options{
		Whisper:      script,
		WhisperModel: "ggml-missing.bin",
		ModelDirs:    []string{modelsDir},
	})
	if err == nil {
		t.Fatal("missing model accepted")
	}
	if !strings.Contains(err.Error(), "ggml-missing.bin") || !strings.Contains(err.Error(), modelsDir) {
		t.Errorf("error hides the search path: %v", err)
	}
}

func TestResolveWhisperModel(t *testing.T) {
	modelsDir := t.TempDir()
	modelPath := filepath.Join(modelsDir, "ggml-test.bin")
	if err := os.WriteFile(modelPath, []byte("ggml"), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	t.Run("bare name found in later dir", func(t *testing.T) {
		got, err := resolveWhisperModel("ggml-test.bin", []string{t.TempDir(), modelsDir})
		if err != nil {
			t.Fatalf("resolveWhisperModel: %v", err)
		}
		if got != modelPath {
			t.Errorf("got %q, want %q", got, modelPath)
		}
	})

	t.Run("path passes through", func(t *testing.T) {
		for _, want := range []string{"/models/ggml-base.bin", "models/ggml-base.bin"} {
			got, err := resolveWhisperModel(want, []string{modelsDir})
			if err != nil {
				t.Fatalf("resolveWhisperModel(%q): %v", want, err)
			}
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	})

	t.Run("tilde expands", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		want := filepath.Join(home, "models", "ggml-test.bin")
		got, err := resolveWhisperModel("~/models/ggml-test.bin", nil)
		if err != nil {
			t.Fatalf("resolveWhisperModel: %v", err)
		}
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("missing name names the directory", func(t *testing.T) {
		_, err := resolveWhisperModel("ggml-missing.bin", []string{modelsDir})
		if err == nil {
			t.Fatal("missing name accepted")
		}
		if !strings.Contains(err.Error(), "ggml-missing.bin") || !strings.Contains(err.Error(), modelsDir) {
			t.Errorf("error hides the search path: %v", err)
		}
	})

	t.Run("empty model rejected", func(t *testing.T) {
		if _, err := resolveWhisperModel("  ", []string{modelsDir}); err == nil {
			t.Fatal("empty model accepted")
		}
	})

	t.Run("bare name without dirs needs full path", func(t *testing.T) {
		_, err := resolveWhisperModel("ggml-test.bin", nil)
		if err == nil {
			t.Fatal("bare name accepted without search dirs")
		}
		if !strings.Contains(err.Error(), "完整文件路径") {
			t.Errorf("error hides the fix: %v", err)
		}
	})
}
