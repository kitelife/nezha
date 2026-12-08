package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeHistory(t *testing.T) {
	msgs, err := normalizeHistory([]Message{
		{Role: "user", Content: "第一问"},
		{Role: "user", Content: "补充"},
		{Role: "assistant", Content: "回答"},
		{Role: "user", Content: "  "},
		{Role: "user", Content: "追问"},
	})
	if err != nil {
		t.Fatalf("normalizeHistory: %v", err)
	}
	if len(msgs) != 3 {
		t.Fatalf("got %d messages, want 3: %+v", len(msgs), msgs)
	}
	if msgs[0].Content != "第一问\n\n补充" {
		t.Errorf("neighbors were not merged: %q", msgs[0].Content)
	}
	if _, err := normalizeHistory([]Message{{Role: "assistant", Content: "hi"}}); err == nil {
		t.Error("conversation not ending with a user turn was accepted")
	}
	if _, err := normalizeHistory(nil); err == nil {
		t.Error("empty conversation was accepted")
	}
}

func TestNormalizeConfig(t *testing.T) {
	cfg := Normalize(Config{
		Providers: []Provider{
			{Name: " a ", BaseURL: " https://api.anthropic.com ", Model: " m "},
			{Name: "empty"},
			{Name: "b", BaseURL: "https://api.deepseek.com", Model: "deepseek-chat", Style: "weird"},
		},
		ActiveIndex: 9,
	})
	if len(cfg.Providers) != 2 {
		t.Fatalf("got %d providers, want 2", len(cfg.Providers))
	}
	if cfg.Providers[0].Style != StyleAnthropic {
		t.Errorf("anthropic base got style %q", cfg.Providers[0].Style)
	}
	if cfg.Providers[1].Style != StyleOpenAI {
		t.Errorf("unknown style was not normalized: %q", cfg.Providers[1].Style)
	}
	if cfg.ActiveIndex != 0 {
		t.Errorf("active index not clamped: %d", cfg.ActiveIndex)
	}
	if _, err := (Config{}).Active(); err == nil {
		t.Error("empty config was accepted as active")
	}
}

func TestAPIURLs(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://api.anthropic.com", "https://api.anthropic.com/v1/messages"},
		{"https://api.anthropic.com/v1", "https://api.anthropic.com/v1/messages"},
		{"https://proxy.example/v1/messages/", "https://proxy.example/v1/messages"},
	}
	for _, c := range cases {
		if got := anthropicMessagesURL(c.in); got != c.want {
			t.Errorf("anthropicMessagesURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	openai := []struct{ in, want string }{
		{"https://api.deepseek.com", "https://api.deepseek.com/v1/chat/completions"},
		{"https://api.deepseek.com/v1", "https://api.deepseek.com/v1/chat/completions"},
		{"http://127.0.0.1:11434/v1/chat/completions", "http://127.0.0.1:11434/v1/chat/completions"},
	}
	for _, c := range openai {
		if got := openaiChatURL(c.in); got != c.want {
			t.Errorf("openaiChatURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestOpenAIStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("unexpected auth header %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	var out strings.Builder
	err := NewClientWithHTTP(srv.Client()).Ask(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Token: "secret", Model: "m", Style: StyleOpenAI}},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(s string) error {
		out.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if out.String() != "你好" {
		t.Errorf("got %q, want 你好", out.String())
	}
}

func TestComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"notes\\\":\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"[\\\"a\\\"]}\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	reply, err := NewClientWithHTTP(srv.Client()).Complete(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Model: "m", Style: StyleOpenAI}},
	}, "system", "prompt")
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if reply != `{"notes":["a"]}` {
		t.Errorf("got %q", reply)
	}
}

func TestAnthropicStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"春\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"晓\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	var out strings.Builder
	err := NewClientWithHTTP(srv.Client()).Ask(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Model: "m", Style: StyleAnthropic}},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(s string) error {
		out.WriteString(s)
		return nil
	})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if out.String() != "春晓" {
		t.Errorf("got %q, want 春晓", out.String())
	}
}

func TestProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"invalid token"}}`)
	}))
	defer srv.Close()

	err := NewClientWithHTTP(srv.Client()).Ask(context.Background(), Config{
		Providers: []Provider{{BaseURL: srv.URL, Model: "m", Style: StyleOpenAI}},
	}, "system", []Message{{Role: "user", Content: "问"}}, func(string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("got error %v, want one carrying the provider message", err)
	}
}

func TestParseProxyURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"127.0.0.1:7897", "http://127.0.0.1:7897"},
		{"http://127.0.0.1:7897", "http://127.0.0.1:7897"},
		{"socks5://user:pass@127.0.0.1:1080", "socks5://user:pass@127.0.0.1:1080"},
	}
	for _, c := range cases {
		u, err := parseProxyURL(c.in)
		if err != nil {
			t.Errorf("parseProxyURL(%q): %v", c.in, err)
			continue
		}
		if u.String() != c.want {
			t.Errorf("parseProxyURL(%q) = %q, want %q", c.in, u.String(), c.want)
		}
	}
	for _, in := range []string{"ftp://127.0.0.1:21", "http://", "://bad"} {
		if _, err := parseProxyURL(in); err == nil {
			t.Errorf("parseProxyURL(%q) returned no error", in)
		}
	}
	if u, err := parseProxyURL("  "); err != nil || u != nil {
		t.Errorf("parseProxyURL(blank) = %v, %v", u, err)
	}
}

func TestConfiguredProxy(t *testing.T) {
	var gotPath string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.URL.Host != "example.invalid" {
			t.Errorf("proxy got host %q, want example.invalid", r.URL.Host)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer proxy.Close()

	reply, err := NewClientWithHTTP(&http.Client{}).Complete(context.Background(), Config{
		Providers: []Provider{{BaseURL: "http://example.invalid", Model: "m", Style: StyleOpenAI}},
		Proxy:     proxy.URL,
	}, "system", "问")
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if reply != "好" {
		t.Errorf("got %q, want 好", reply)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("proxy path = %q", gotPath)
	}
}

func TestInvalidProxy(t *testing.T) {
	_, err := NewClientWithHTTP(&http.Client{}).Complete(context.Background(), Config{
		Providers: []Provider{{BaseURL: "http://example.invalid", Model: "m", Style: StyleOpenAI}},
		Proxy:     "ftp://127.0.0.1:21",
	}, "system", "问")
	if err == nil || !strings.Contains(err.Error(), "代理地址") {
		t.Fatalf("got error %v, want a proxy error", err)
	}
}
