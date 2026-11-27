package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
)

func TestPutBankCreatesDatabaseAndReturnsBank(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	handler := NewHandler("test", manager)
	req := httptest.NewRequest(http.MethodPut, "/v1/default/banks/project_alpha", strings.NewReader(`{"name":"Alpha Project"}`))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.ID != "project_alpha" || response.Name != "Alpha Project" {
		t.Fatalf("response = %+v, want project_alpha / Alpha Project", response)
	}
	if _, err := os.Stat(filepath.Join(manager.DataDir(), "project_alpha.db")); err != nil {
		t.Fatalf("database file missing: %v", err)
	}
}

func TestPutBankRejectsEncodedPathTraversal(t *testing.T) {
	dataDir := t.TempDir()
	manager, err := db.NewManager(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	handler := NewHandler("test", manager)
	req := httptest.NewRequest(http.MethodPut, "/v1/default/banks/..%2F..%2Fetc%2Fpasswd", strings.NewReader(`{"name":"bad"}`))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", recorder.Code, recorder.Body.String())
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("unexpected files in data directory: %v", entries)
	}
}

func TestGetBankReturnsNotFoundForMissingBank(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	req := httptest.NewRequest(http.MethodGet, "/v1/default/banks/missing", nil)
	recorder := httptest.NewRecorder()
	NewHandler("test", manager).ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}
