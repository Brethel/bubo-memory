package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFromHeadersValidatesAndTrimsProviderConfig(t *testing.T) {
	config, err := FromHeaders(http.Header{
		"X-Llm-Base-Url": []string{"https://api.example.test/v1/"},
		"X-Llm-Model":    []string{"model"},
		"X-Llm-Key":      []string{"secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if config.BaseURL != "https://api.example.test/v1" || config.Model != "model" || config.Key != "secret" {
		t.Fatalf("config = %+v", config)
	}
	if empty, err := FromHeaders(http.Header{}); err != nil || empty.BaseURL != "" {
		t.Fatalf("empty FromHeaders = %+v, %v", empty, err)
	}
	for _, h := range []http.Header{
		{"X-Llm-Base-Url": {"https://api.example.test"}},
		{"X-Llm-Base-Url": {"ftp://api.example.test"}, "X-Llm-Model": {"m"}, "X-Llm-Key": {"k"}},
		{"X-Llm-Base-Url": {"https://user:pass@api.example.test"}, "X-Llm-Model": {"m"}, "X-Llm-Key": {"k"}},
		{"X-Llm-Base-Url": {"https://api.example.test"}, "X-Llm-Model": {strings.Repeat("m", 300)}, "X-Llm-Key": {"k"}},
	} {
		if _, err := FromHeaders(h); err == nil {
			t.Fatalf("FromHeaders(%v) unexpectedly succeeded", h)
		}
	}
}

func TestCompleteSendsOpenAICompatibleRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("request = %s %s auth=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var payload struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.Model != "deepseek-chat" {
			t.Errorf("model = %q", payload.Model)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"facts"}}]}`))
	}))
	defer server.Close()

	content, err := NewClient(nil).Complete(context.Background(), Config{BaseURL: server.URL + "/v1", Model: "deepseek-chat", Key: "secret"}, "prompt")
	if err != nil {
		t.Fatal(err)
	}
	if content != "facts" {
		t.Fatalf("content = %q", content)
	}
}

func TestCompletePreservesUpstream401(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("expired"))
	}))
	defer server.Close()

	_, err := NewClient(&http.Client{}).Complete(context.Background(), Config{BaseURL: server.URL, Model: "model", Key: "secret"}, "prompt")
	upstream := new(UpstreamError)
	if !strings.Contains(err.Error(), "401") || !errorAs(err, upstream) {
		t.Fatalf("error = %v", err)
	}

	// Empty choices, malformed JSON, and oversized response error branches.
	for _, body := range []string{`{"choices":[]}`, `not-json`, strings.Repeat("a", maxResponseBytes+10)} {
		badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		if _, err := NewClient(badSrv.Client()).Complete(context.Background(), Config{BaseURL: badSrv.URL, Model: "m", Key: "k"}, "p"); err == nil {
			badSrv.Close()
			t.Fatalf("Complete unexpectedly succeeded for body len %d", len(body))
		}
		badSrv.Close()
	}
}

func errorAs(err error, target *UpstreamError) bool {
	for err != nil {
		if candidate, ok := err.(*UpstreamError); ok {
			*target = *candidate
			return true
		}
		err = nil
	}
	return false
}
