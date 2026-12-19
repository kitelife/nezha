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
