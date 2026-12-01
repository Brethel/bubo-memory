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
		BankID string `json:"bank_id"`
		Name   string `json:"name"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.BankID != "project_alpha" || response.Name != "Alpha Project" {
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

func TestHandlerValidationAndErrorBranches(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("b1", "Bank 1"); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler("test", manager)

	cases := []struct {
		method string
		path   string
		body   string
		hdrs   map[string]string
		want   int
	}{
		{http.MethodPut, "/v1/default/banks/b1", `{"name":""}`, nil, http.StatusBadRequest},
		{http.MethodPut, "/v1/default/banks/b1", `{"unknown":1}`, nil, http.StatusBadRequest},
		{http.MethodPut, "/v1/default/banks/b1", `{"name":"a"}{"name":"b"}`, nil, http.StatusBadRequest},
		{http.MethodPut, "/v1/default/banks/b1", `{"name":"a"}trailing`, nil, http.StatusBadRequest},
		{http.MethodDelete, "/v1/default/banks/missing", ``, nil, http.StatusNotFound},
		{http.MethodGet, "/v1/default/banks/missing/context-map", ``, nil, http.StatusNotFound},
		{http.MethodPut, "/v1/default/banks/missing/context-map", `{"alias":"a","canonical":"b"}`, nil, http.StatusNotFound},
		{http.MethodPut, "/v1/default/banks/b1/context-map", `bad-json`, nil, http.StatusBadRequest},
		{http.MethodPut, "/v1/default/banks/b1/context-map", `{"alias":"bad","canonical":"b","note":"policy rule"}`, nil, http.StatusBadRequest},
		// WHY: retain auto-creates missing banks (F10). Traversal-style paths are
		// cleaned/redirected by ServeMux (307) before handlers run; bank-ID
		// validation itself is enforced and tested at the db.Manager layer.
		{http.MethodPost, "/v1/default/banks/b1/memories", `bad-json`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/b1/memories", `{"items":[]}`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/b1/memories", `{"items":[{"content":"   "}]}`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/b1/memories", `{"items":[{"content":"ok","tags":["bad tag!"]}]}`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/b1/memories", `{"items":[{"content":"ok"}]}`, map[string]string{"X-LLM-Base-URL": "https://only-url.test"}, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/missing/memories/recall", `{"query":"x"}`, nil, http.StatusNotFound},
		{http.MethodPost, "/v1/default/banks/b1/memories/recall", `bad-json`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/missing/reflect", `{"query":"x"}`, nil, http.StatusNotFound},
		{http.MethodPost, "/v1/default/banks/b1/reflect", `bad-json`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/b1/reflect", `{"query":"   "}`, nil, http.StatusBadRequest},
		{http.MethodPost, "/v1/default/banks/b1/reflect", `{"query":"x"}`, map[string]string{"X-LLM-Base-URL": "https://only-url.test"}, http.StatusBadRequest},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		for k, v := range tc.hdrs {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s (%s) status = %d, want %d; body = %s", tc.method, tc.path, tc.body, rec.Code, tc.want, rec.Body.String())
		}
	}

	nilBodyReq := httptest.NewRequest(http.MethodPut, "/v1/default/banks/b1", nil)
	nilBodyReq.Body = nil
	nilRec := httptest.NewRecorder()
	handler.ServeHTTP(nilRec, nilBodyReq)
	if nilRec.Code != http.StatusBadRequest {
		t.Fatalf("nil body status = %d, want 400", nilRec.Code)
	}

	// /mcp rejects invalid bank scope with 400 Bad Request.
	mcpBadReq := httptest.NewRequest(http.MethodPost, "/mcp?bank_id=../bad", strings.NewReader(`{}`))
	mcpBadRec := httptest.NewRecorder()
	handler.ServeHTTP(mcpBadRec, mcpBadReq)
	if mcpBadRec.Code != http.StatusBadRequest {
		t.Fatalf("POST /mcp?bank_id=../bad status = %d, want 400", mcpBadRec.Code)
	}
}
