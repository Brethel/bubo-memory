package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/retain"
)

// hindsightRetainBody mirrors the stock Hindsight coding-agent payload
// (docs/dogfooding/BUBO_GAPS_2026-11-30.md #1): extra per-item and top-level
// fields that the reference server ignores.
const hindsightRetainBody = `{"items":[{"content":"Probe: staging uses PostgreSQL 16.","context":"session","document_id":"d1","tags":["diag"],"strategy":"conversation","observation_scopes":"combined","metadata":{"k":"v"},"update_mode":"replace"}],"async":true,"operation_id":"op-1"}`

func TestHindsightWireContract(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	srv := httptest.NewServer(NewHandler("bubo-test", manager))
	defer srv.Close()

	post := func(path, body string) *http.Response {
		t.Helper()
		resp, err := srv.Client().Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}

	// F7: unknown Hindsight fields are tolerated (lenient decoding).
	res := post("/v1/default/banks/hg_bank/memories", hindsightRetainBody)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("hindsight retain status = %d, want 200", res.StatusCode)
	}
	var retainPayload struct {
		OperationID string `json:"operation_id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&retainPayload); err != nil {
		t.Fatal(err)
	}
	if retainPayload.OperationID != "op-1" {
		t.Fatalf("operation_id = %q, want op-1", retainPayload.OperationID)
	}

	// F8: budget enums "low"/"high" decode alongside ints.
	res = post("/v1/default/banks/hg_bank/memories/recall", `{"types":["observation"],"budget":"low","max_tokens":2000,"include":{"entities":null},"query":"staging database"}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("recall budget=low status = %d, want 200", res.StatusCode)
	}
	res = post("/v1/default/banks/hg_bank/reflect", `{"query":"which database does staging use?","budget":"high"}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("reflect budget=high status = %d, want 200", res.StatusCode)
	}
	res = post("/v1/default/banks/hg_bank/memories/recall", `{"query":"staging database","budget":50}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("recall budget=50 status = %d, want 200", res.StatusCode)
	}

	// F9: colons allowed in bank IDs; filename escapes them.
	putReq, err := http.NewRequestWithContext(context.Background(), http.MethodPut, srv.URL+"/v1/default/banks/coding-agent::demo", strings.NewReader(`{"name":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err = srv.Client().Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("colon bank status = %d, want 200", res.StatusCode)
	}
	entries, err := os.ReadDir(manager.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ":") {
			t.Fatalf("bank filename contains raw colon: %s", e.Name())
		}
	}

	// F10: retain into a missing bank auto-creates it.
	res = post("/v1/default/banks/hg_autocreate/memories", `{"items":[{"content":"Probe: queue depth limit is 50."}]}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("auto-create retain status = %d, want 200", res.StatusCode)
	}
	if _, err := manager.GetBank("hg_autocreate"); err != nil {
		t.Fatalf("auto-created bank missing: %v", err)
	}

	// F11: /v1/version and /version exist; unknown routes return JSON {"detail":"Not Found"}.
	for _, verPath := range []string{"/v1/version", "/version"} {
		getReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+verPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err = srv.Client().Do(getReq)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", verPath, res.StatusCode)
		}
	}

	// GAPS #6: retaining the same document_id 3x upserts (1 world fact, not 3);
	// update_mode="append" appends to the document.
	for i := 0; i < 3; i++ {
		res = post("/v1/default/banks/hg_bank/memories", `{"items":[{"content":"Probe: the deploy window is Friday 18h.","document_id":"s1"}]}`)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("upsert retain %d status = %d", i, res.StatusCode)
		}
	}
	res = post("/v1/default/banks/hg_bank/memories/recall", `{"query":"deploy window Friday","types":["world"],"budget":50}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("recall after upsert status = %d", res.StatusCode)
	}
	var recallBody struct {
		Results []db.RecallResult `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&recallBody); err != nil {
		t.Fatal(err)
	}
	if len(recallBody.Results) != 1 {
		t.Fatalf("recall after 3x same document_id = %d world facts, want 1: %+v", len(recallBody.Results), recallBody.Results)
	}

	res = post("/v1/default/banks/hg_bank/memories", `{"items":[{"content":"Probe: the deploy window fallback is Saturday 02h.","document_id":"s1","update_mode":"append"}]}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("append retain status = %d", res.StatusCode)
	}
	res = post("/v1/default/banks/hg_bank/memories/recall", `{"query":"deploy window","types":["world"],"budget":50}`)
	recallBody.Results = nil
	if err := json.NewDecoder(res.Body).Decode(&recallBody); err != nil {
		t.Fatal(err)
	}
	if len(recallBody.Results) != 2 {
		t.Fatalf("recall after append = %d world facts, want 2: %+v", len(recallBody.Results), recallBody.Results)
	}

	res = post("/v1/nonexistent", "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route status = %d, want 404", res.StatusCode)
	}
	var errBody struct {
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(res.Body).Decode(&errBody); err != nil {
		t.Fatalf("404 body is not JSON: %v", err)
	}
	if errBody.Detail != "Not Found" {
		t.Fatalf("404 detail = %q, want %q", errBody.Detail, "Not Found")
	}

	// Strict JSON stays enforced where it matters: truly malformed payloads.
	res = post("/v1/default/banks/hg_bank/memories", `{"items":[{"content":"ok"}]} trailing`)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("trailing JSON status = %d, want 400", res.StatusCode)
	}
}

func TestBankProfileResponseShape(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	srv := httptest.NewServer(NewHandler("test", manager))
	defer srv.Close()

	put := func(body string) *http.Response {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/v1/default/banks/hg_profile", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("put status = %d", res.StatusCode)
		}
		var bank map[string]any
		if err := json.NewDecoder(res.Body).Decode(&bank); err != nil {
			t.Fatal(err)
		}
		if bank["id"] != nil {
			t.Fatalf("legacy id key in response: %v", bank)
		}
		if bank["bank_id"] != "hg_profile" {
			t.Fatalf("bank_id = %v", bank["bank_id"])
		}
		return res
	}
	put(`{"mission":"Ship the CLI."}`)

	res, err := srv.Client().Get(srv.URL + "/v1/default/banks/hg_profile")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var bank map[string]any
	if err := json.NewDecoder(res.Body).Decode(&bank); err != nil {
		t.Fatal(err)
	}
	if bank["bank_id"] != "hg_profile" || bank["mission"] != "Ship the CLI." {
		t.Fatalf("profile = %v", bank)
	}
	if _, ok := bank["disposition"]; !ok {
		t.Fatalf("missing disposition: %v", bank)
	}

	req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/v1/default/banks/hg_profile", strings.NewReader(`{"mission":"Ship the TUI."}`))
	req.Header.Set("Content-Type", "application/json")
	res, err = srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d", res.StatusCode)
	}
	res, err = srv.Client().Get(srv.URL + "/v1/default/banks/hg_profile")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&bank); err != nil {
		t.Fatal(err)
	}
	if bank["mission"] != "Ship the TUI." {
		t.Fatalf("mission after patch = %v", bank["mission"])
	}
}

func TestDocumentListFilters(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("docs", "Docs"); err != nil {
		t.Fatal(err)
	}
	facts := []retain.Fact{{ID: "f1", DocumentID: "d1", Text: "Deploy uses PostgreSQL", FactType: "world"}}
	if err := manager.RetainFacts("docs", facts); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler("test", manager))
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + "/v1/default/banks/docs/documents?q=PostgreSQL")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var p struct {
		Total int `json:"total"`
	}
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Total != 1 {
		t.Fatalf("total=%d", p.Total)
	}
}

func TestBankList(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("hg_listed", "Listed"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler("test", manager))
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + "/v1/default/banks")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", res.StatusCode)
	}
	var banks []db.Bank
	if err := json.NewDecoder(res.Body).Decode(&banks); err != nil {
		t.Fatal(err)
	}
	if len(banks) != 1 || banks[0].ID != "hg_listed" {
		t.Fatalf("banks = %+v", banks)
	}
}

func TestBankCompatibilityShapes(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	srv := httptest.NewServer(NewHandler("test", manager))
	defer srv.Close()
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		req, _ := http.NewRequest(method, srv.URL+"/v1/default/banks/hg_shape", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", method, res.StatusCode)
		}
	}
}

func TestHindsightErrorBodiesUseDetailShape(t *testing.T) {
	// GAPS #16: FastAPI-shaped {"detail": ...} on every /v1 error so typed
	// Hindsight SDKs (which read `detail`) surface useful messages.
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("hg_badctx", "Ctx"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler("bubo-test", manager))
	defer srv.Close()

	cases := []struct {
		method, path, body string
		wantStatus         int
		wantDetailSubstr   string
	}{
		{http.MethodPost, "/v1/default/banks/hg_err/memories", `{}`, http.StatusBadRequest, "items"},
		{http.MethodPost, "/v1/default/banks/hg_missing/memories/recall", `{"query":"x"}`, http.StatusNotFound, "bank not found"},
		{http.MethodPost, "/v1/default/banks/hg_missing/reflect", `{"query":"x","budget":"enormous"}`, http.StatusNotFound, "bank not found"},
		{http.MethodPost, "/v1/default/banks/hg_missing/reflect", `{"query":"x","budget":"enormous"}`, http.StatusNotFound, "bank not found"},
		{http.MethodGet, "/v1/default/banks/hg_missing", "", http.StatusNotFound, "bank not found"},
		{http.MethodPut, "/v1/default/banks/hg_badctx/context-map", `{"alias":"a","canonical":"b","note":"policy rule"}`, http.StatusBadRequest, "descriptive"},
	}
	for _, tc := range cases {
		var req *http.Request
		if tc.body == "" {
			req, err = http.NewRequestWithContext(context.Background(), tc.method, srv.URL+tc.path, nil)
		} else {
			req, err = http.NewRequestWithContext(context.Background(), tc.method, srv.URL+tc.path, strings.NewReader(tc.body))
		}
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]any
		decodeErr := json.NewDecoder(res.Body).Decode(&payload)
		res.Body.Close()
		if res.StatusCode != tc.wantStatus {
			t.Fatalf("%s %s status = %d, want %d", tc.method, tc.path, res.StatusCode, tc.wantStatus)
		}
		if decodeErr != nil {
			t.Fatalf("%s %s body is not JSON: %v", tc.method, tc.path, decodeErr)
		}
		if _, hasErrorKey := payload["error"]; hasErrorKey {
			t.Fatalf("%s %s still returns legacy error key: %v", tc.method, tc.path, payload)
		}
		detail, _ := payload["detail"].(string)
		if !strings.Contains(detail, tc.wantDetailSubstr) {
			t.Fatalf("%s %s detail = %q, want substring %q", tc.method, tc.path, detail, tc.wantDetailSubstr)
		}
	}
}
