package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xiayf/nezha/internal/ai"
)

// stopNow must close the stop channel and cancel the synthesis context
// exactly once, whatever the exit path, so in-flight model requests are
// cancelled the moment a reading stops.
func TestSpeechSessionStopNow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &speechSession{stop: make(chan struct{}), cancel: cancel}

	s.stopNow()
	s.stopNow() // idempotent: a second close would panic

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("synthesis context was not cancelled")
	}
	select {
	case <-s.stop:
	case <-time.After(time.Second):
		t.Fatal("stop channel was not closed")
	}
	if !s.stopped() {
		t.Fatal("session did not report stopped")
	}
}

func TestNormalizeStyleTags(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"惆怅 深沉 舒缓", "惆怅 深沉 舒缓"},
		// Prose, punctuation and long words are dropped.
		{"这首诗应该用“平静而悠远”的语气朗读。", ""},
		{"平静而悠远的语气，语速舒缓，带一丝惆怅", "语速舒缓"},
		// At most three tags survive.
		{"温柔 深沉 悲凉 激昂 高亢", "温柔 深沉 悲凉"},
		{"", ""},
		{"  \n ", ""},
		// English words are dropped: the style labels are Chinese.
		{"calm deep gentle", ""},
	}
	for _, c := range cases {
		if got := normalizeStyleTags(c.in); got != c.want {
			t.Errorf("normalizeStyleTags(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSpeechStyleTagsCachesByText(t *testing.T) {
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"平静 悠远 舒缓"}}]}`+"\n\n"+`data: [DONE]`+"\n\n")
	}))
	defer server.Close()

	cfg := ai.Config{Providers: []ai.Provider{{BaseURL: server.URL, Token: "t", Model: "m", Style: "openai"}}}
	client := ai.NewClientWithHTTP(server.Client())
	speechStyleCache = sync.Map{} // isolate the test

	text := "床前明月光，疑是地上霜。"
	first, err := speechStyleTags(context.Background(), client, cfg, text)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first != "平静 悠远 舒缓" {
		t.Fatalf("tags = %q", first)
	}
	second, err := speechStyleTags(context.Background(), client, cfg, text)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second != first {
		t.Fatalf("cached tags differ: %q", second)
	}
	if hits != 1 {
		t.Fatalf("model hit %d times, want 1 (second call must be cached)", hits)
	}
}

func TestCorrectPronunciation(t *testing.T) {
	text := "《山行》，唐 · 杜牧。\n远上寒山石径斜\n白云生处有人家"
	guide := "远上寒山石径斜：yuǎn shàng hán shān shí jìng xié\n白云生处有人家：bái yún shēng chù yǒu rén jiā"
	got, changed := correctPronunciation(text, guide)
	if !changed {
		t.Fatal("correction reported no change")
	}
	if want := "《山行》，唐 · 杜牧。\n远上寒山石径邪\n白云生处有人家"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Without a guide, or with one that matches no line, nothing changes.
	same, changed := correctPronunciation(text, "")
	if changed || same != text {
		t.Fatalf("empty guide changed the text: %q", same)
	}
	same, changed = correctPronunciation("别的句子", "远上寒山石径斜：yuǎn shàng hán shān shí jìng xié")
	if changed || same != "别的句子" {
		t.Fatalf("mismatched guide changed the text: %q", same)
	}

	// Every listed reading is rewritten (the homophone sounds the same), so
	// even everyday readings leave nothing for the engines to guess.
	got, changed = correctPronunciation("相见时难别亦难", "相见时难别亦难：xiāng jiàn shí nán bié yì nán")
	if !changed || got != "香建时难别亦难" {
		t.Fatalf("listed reading was not rewritten: %q", got)
	}
}

func TestParsePolyphoneReadings(t *testing.T) {
	reply := "朝 zhāo\n发 fà\n乐 lè\n没有多音字格式错乱\n将 qiāng\n普通字 明\n"
	readings := parsePolyphoneReadings(reply)
	want := map[string]string{"朝": "zhāo", "发": "fà", "乐": "lè", "将": "qiāng"}
	if len(readings) != len(want) {
		t.Fatalf("readings = %v, want %v", readings, want)
	}
	for char, syllable := range want {
		if readings[char] != syllable {
			t.Errorf("readings[%q] = %q, want %q", char, readings[char], syllable)
		}
	}

	// A reply naming characters or readings the table does not know is
	// filtered out entirely.
	if got := parsePolyphoneReadings("月 yuè\n的 de"); len(got) != 0 {
		t.Fatalf("unknown characters survived: %v", got)
	}
	if got := parsePolyphoneReadings("朝 bogus"); len(got) != 0 {
		t.Fatalf("unknown readings survived: %v", got)
	}
}

func TestSupportsStyleTags(t *testing.T) {
	cases := []struct {
		model, base string
		want        bool
	}{
		{"mimo-v2.5-tts", "https://api.xiaomimimo.com/v1", true},
		{"", "https://api.xiaomimimo.com/v1", true},
		{"", "https://api.deepseek.com/v1", false},
		// A leftover MiMo model name must not enable style tags on DeepSeek.
		{"mimo-v2.5-tts", "https://api.deepseek.com/v1", false},
		{"whisper-1", "https://api.openai.com/v1", false},
		{"", "https://api.example.com/v1", false},
	}
	for _, c := range cases {
		if got := supportsStyleTags(c.model, c.base); got != c.want {
			t.Errorf("supportsStyleTags(%q, %q) = %v, want %v", c.model, c.base, got, c.want)
		}
	}
}

func TestDeepSeekVoiceSelection(t *testing.T) {
	if !isDeepSeekProvider("https://api.deepseek.com/v1") {
		t.Error("DeepSeek base URL not detected")
	}
	if isDeepSeekProvider("https://api.xiaomimimo.com/v1") {
		t.Error("MiMo base URL misdetected as DeepSeek")
	}
	for _, voice := range []string{"stella", "tide"} {
		if !deepSeekVoiceSet[voice] {
			t.Errorf("DeepSeek preset voice %q missing", voice)
		}
	}
	if deepSeekVoiceSet["alloy"] {
		t.Error("OpenAI voice counted as a DeepSeek preset")
	}
}

func TestRecognizeRejectsBadAudio(t *testing.T) {
	ctx := context.Background()
	if _, err := (Speech{}).Recognize(ctx, "not-base64!!", "zh"); err == nil {
		t.Error("invalid base64 accepted")
	}
	if _, err := (Speech{}).Recognize(ctx, "", "zh"); err == nil {
		t.Error("empty audio accepted")
	}
	huge := strings.Repeat("A", 12<<20)
	if _, err := (Speech{}).Recognize(ctx, huge, "zh"); err == nil || !strings.Contains(err.Error(), "录音过大") {
		t.Errorf("oversize audio accepted: %v", err)
	}
}
