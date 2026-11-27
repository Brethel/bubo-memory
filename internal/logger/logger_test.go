package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedactSecret(t *testing.T) {
	cases := map[string]string{
		"":                           "****",
		"short":                      "****",
		"sk-live-998877665544332211": "sk-****2211",
	}
	for secret, want := range cases {
		if got := RedactSecret(secret); got != want {
			t.Errorf("RedactSecret(%q) = %q, want %q", secret, got, want)
		}
	}
}

func TestJSONLoggerRedactsSensitiveAttributes(t *testing.T) {
	var output bytes.Buffer
	log := NewJSON(&output, LevelInfo)
	log.Info("request", "api_key", "sk-live-998877665544332211", "authorization", "Bearer secret")

	if strings.Contains(output.String(), "998877665544332211") || strings.Contains(output.String(), "Bearer secret") {
		t.Fatalf("raw secret found in logs: %s", output.String())
	}
	if !strings.Contains(output.String(), "sk-****2211") {
		t.Fatalf("redacted key missing from logs: %s", output.String())
	}
}

func TestCorrelationMiddlewareAddsHeaderAndLogAttribute(t *testing.T) {
	var output bytes.Buffer
	log := NewJSON(&output, LevelInfo)
	handler := CorrelationMiddleware(log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		LoggerFromContext(r.Context()).Info("inside request")
		w.WriteHeader(http.StatusNoContent)
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))

	correlationID := recorder.Header().Get("X-Correlation-ID")
	if correlationID == "" {
		t.Fatal("missing correlation ID response header")
	}
	for _, line := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["correlation_id"] != correlationID {
			t.Fatalf("correlation_id = %v, want %s", entry["correlation_id"], correlationID)
		}
	}
}

func TestLoggerFromContextReturnsDefault(t *testing.T) {
	if LoggerFromContext(context.Background()) == nil {
		t.Fatal("expected non-nil logger")
	}
}
