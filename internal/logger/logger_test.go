package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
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
	parsed, err := uuid.Parse(correlationID)
	if err != nil || parsed.Version() != 7 {
		t.Fatalf("correlation ID %q version = %v, err = %v; want UUIDv7", correlationID, parsed.Version(), err)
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

func TestTraceVerbosityAndParseLevel(t *testing.T) {
	lvl, err := ParseLevel("trace", false, false)
	if err != nil || lvl != LevelTrace {
		t.Fatalf("ParseLevel(trace) = %v, %v", lvl, err)
	}
	lvl, err = ParseLevel("", false, true)
	if err != nil || lvl != LevelTrace {
		t.Fatalf("ParseLevel(-vv) = %v, %v", lvl, err)
	}
	lvl, err = ParseLevel("", true, false)
	if err != nil || lvl != LevelDebug {
		t.Fatalf("ParseLevel(-v) = %v, %v", lvl, err)
	}

	var output bytes.Buffer
	log := NewJSON(&output, LevelTrace)
	log.Log(context.Background(), LevelTrace, "epistemic triage evaluated", "action", "new", "cosine_scan_ms", 0.12, "prompt_tokens", 42)
	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "TRACE" || entry["action"] != "new" || entry["cosine_scan_ms"] == nil || entry["prompt_tokens"] == nil {
		t.Fatalf("trace entry = %+v", entry)
	}

	if lvl, err := ParseLevel("debug", false, false); err != nil || lvl != LevelDebug {
		t.Fatalf("ParseLevel(debug) = %v, %v", lvl, err)
	}
	if lvl, err := ParseLevel("info", false, false); err != nil || lvl != LevelInfo {
		t.Fatalf("ParseLevel(info) = %v, %v", lvl, err)
	}
	if _, err := ParseLevel("invalid", false, false); err == nil {
		t.Fatal("expected error for invalid log level")
	}

	// Exercise nil logger default, valid incoming UUIDv7 preservation, and direct Write without WriteHeader.
	incomingID := uuid.Must(uuid.NewV7()).String()
	h := CorrelationMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sw := &statusWriter{ResponseWriter: w}
		_, _ = sw.Write([]byte("ok"))
	}))
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-Correlation-ID", incomingID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Correlation-ID") != incomingID {
		t.Fatalf("incoming UUIDv7 was not preserved: got %q, want %q", rec.Header().Get("X-Correlation-ID"), incomingID)
	}
}
