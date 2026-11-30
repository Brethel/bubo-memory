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

	// F11: /v1/version exists; unknown routes return JSON {"detail":"Not Found"}.
	getReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/v1/version", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err = srv.Client().Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/v1/version status = %d, want 200", res.StatusCode)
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
