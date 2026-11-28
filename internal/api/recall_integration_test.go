package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/retain"
)

func TestRecallEndpointHybridSearchAndValidation(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.CreateBank("search_bank", "Search Bank"); err != nil {
		t.Fatal(err)
	}
	if err := manager.RetainFacts("search_bank", []retain.Fact{
		{ID: "mem_1", DocumentID: "doc_1", Text: "Project Bubo was started in March 2024", FactType: "world", Entities: []string{"Bubo"}},
		{ID: "mem_2", DocumentID: "doc_2", Text: "The mechanical owl Bubo was forged by Hephaestus", FactType: "world", Entities: []string{"Bubo", "Heph"}},
		{ID: "mem_3", DocumentID: "doc_3", Text: "Athens is the historical capital of Greece", FactType: "world", Entities: []string{"Athens"}},
		{ID: "mem_4", DocumentID: "doc_4", Text: "Hephaestus is the Greek god of metallurgy and craftsmen", FactType: "world", Entities: []string{"Heph"}},
	}); err != nil {
		t.Fatal(err)
	}

	handler := NewHandler("test", manager)

	body, _ := json.Marshal(map[string]any{"query": "capital of Greece", "budget": 5})
	req := httptest.NewRequest(http.MethodPost, "/v1/default/banks/search_bank/memories/recall", bytes.NewReader(body))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
	var payload struct {
		Results []db.RecallResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Results) == 0 || payload.Results[0].ID != "mem_3" {
		t.Fatalf("results = %+v, want mem_3 first", payload.Results)
	}

	invalidBody, _ := json.Marshal(map[string]any{"query": "   ", "budget": 5})
	invalidReq := httptest.NewRequest(http.MethodPost, "/v1/default/banks/search_bank/memories/recall", bytes.NewReader(invalidBody))
	invalidResp := httptest.NewRecorder()
	handler.ServeHTTP(invalidResp, invalidReq)
	if invalidResp.Code != http.StatusBadRequest {
		t.Fatalf("empty query status = %d, want 400", invalidResp.Code)
	}
}
