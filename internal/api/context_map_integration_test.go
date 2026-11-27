package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
)

func TestContextMapEndpoints(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("bank", "Bank"); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler("test", manager)

	body, _ := json.Marshal(map[string]string{"alias": "auth_service", "canonical": "user-svc", "kind": "entity", "note": "authentication service"})
	request := httptest.NewRequest(http.MethodPut, "/v1/default/banks/bank/context-map", bytes.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/default/banks/bank/context-map", nil)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", response.Code, response.Body.String())
	}
	var result struct {
		Mappings []db.ContextMapping `json:"mappings"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Mappings) != 1 || result.Mappings[0].Canonical != "user-svc" {
		t.Fatalf("mappings = %#v", result.Mappings)
	}
}
