package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/logger"
)

func TestObservabilityOverHTTP(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	var logs bytes.Buffer
	server := httptest.NewServer(api.NewHandler("test", manager, logger.NewJSON(&logs, logger.LevelInfo)))
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL+"/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-LLM-Key", "sk-live-998877665544332211")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	correlationID := response.Header.Get("X-Correlation-ID")
	if correlationID == "" {
		t.Fatal("missing X-Correlation-ID")
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["correlation_id"] != correlationID {
			t.Fatalf("correlation_id = %v, want %s", entry["correlation_id"], correlationID)
		}
	}
	if strings.Contains(logs.String(), "998877665544332211") {
		t.Fatalf("raw secret found in logs: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "sk-****2211") {
		t.Fatalf("redacted secret missing from logs: %s", logs.String())
	}
}
