package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/db"
)

func TestReflectEndpointCitationsHistoryAndProviderErrors(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.CreateBank("reflect_bank", "Reflect Bank"); err != nil {
		t.Fatal(err)
	}
	database, err := manager.Open("reflect_bank")
	if err != nil {
		t.Fatal(err)
	}
	text := "User API rate limit is 100 requests per minute"
	vec := consolidation.EncodeVector(consolidation.Embed(text))
	if _, err := database.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES('obs_rate', ?, 1, ?, '[]')`, text, vec); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES('obs_rate', 'observation', ?)`, text); err != nil {
		t.Fatal(err)
	}

	handler := NewHandler("test", manager)

	body, _ := json.Marshal(map[string]any{"query": "What is my rate limit?", "budget": 5})
	req := httptest.NewRequest(http.MethodPost, "/v1/default/banks/reflect_bank/reflect", bytes.NewReader(body))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
	var payload db.ReflectResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.Text, "100 requests per minute") || len(payload.BasedOn.Memories) != 1 || payload.BasedOn.Memories[0] != "obs_rate" {
		t.Fatalf("payload = %+v", payload)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()

	req401 := httptest.NewRequest(http.MethodPost, "/v1/default/banks/reflect_bank/reflect", bytes.NewReader(body))
	req401.Header.Set("X-LLM-Base-URL", upstream.URL+"/v1")
	req401.Header.Set("X-LLM-Model", "test-model")
	req401.Header.Set("X-LLM-Key", "expired-token")
	resp401 := httptest.NewRecorder()
	handler.ServeHTTP(resp401, req401)
	if resp401.Code != http.StatusUnauthorized || resp401.Header().Get("X-Correlation-ID") == "" {
		t.Fatalf("status = %d, corr = %q", resp401.Code, resp401.Header().Get("X-Correlation-ID"))
	}
}
