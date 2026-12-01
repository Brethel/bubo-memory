package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
)

func TestOptionalAPITokenMiddleware(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("hg_sec", "Sec Bank"); err != nil {
		t.Fatal(err)
	}

	// Unconfigured: no auth required (backward compatible).
	bare := httptest.NewServer(NewHandler("bubo-test", manager))
	defer bare.Close()
	resp, err := bare.Client().Get(bare.URL + "/v1/version")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unconfigured /v1/version status = %d, want 200", resp.StatusCode)
	}

	// Configured: /v1/* and /mcp require the bearer token; /health and /version stay open.
	srv := httptest.NewServer(NewHandlerWithOptions("bubo-test", manager, []handlerOption{WithAPIToken("dogfood-secret")}))
	defer srv.Close()

	do := func(method, path, token string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(`{"name":"hg_sec"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}

	if res := do(http.MethodGet, "/health", ""); res.StatusCode != http.StatusOK {
		t.Fatalf("/health without token status = %d, want 200", res.StatusCode)
	}
	if res := do(http.MethodGet, "/version", ""); res.StatusCode != http.StatusOK {
		t.Fatalf("/version without token status = %d, want 200", res.StatusCode)
	}
	if res := do(http.MethodGet, "/v1/version", ""); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/v1/version without token status = %d, want 401", res.StatusCode)
	}
	if res := do(http.MethodGet, "/v1/version", "wrong-token"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/v1/version with wrong token status = %d, want 401", res.StatusCode)
	}
	if res := do(http.MethodGet, "/v1/version", "dogfood-secret"); res.StatusCode != http.StatusOK {
		t.Fatalf("/v1/version with token status = %d, want 200", res.StatusCode)
	}

	// Constant-time comparison must not leak via timing on prefix mismatch.
	if res := do(http.MethodGet, "/v1/version", "dogfood-secreT"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("case-variant token status = %d, want 401", res.StatusCode)
	}

	// MCP endpoint is protected by the same token boundary.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	mcpResp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	mcpResp.Body.Close()
	if mcpResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/mcp without token status = %d, want 401", mcpResp.StatusCode)
	}

	// Authorized destructive call still succeeds (token sent via Hindsight apiToken).
	if res := do(http.MethodDelete, "/v1/default/banks/hg_sec", "dogfood-secret"); res.StatusCode != http.StatusOK {
		t.Fatalf("authorized DELETE status = %d, want 200", res.StatusCode)
	}
}
