package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHTTPV1AndMCPIntegration(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	srv := httptest.NewServer(NewHandler("bubo-1.0.0", manager))
	defer srv.Close()

	ctx := context.Background()

	// 1. Create banks and context mapping via Hindsight /v1/ HTTP endpoints.
	for _, bankID := range []string{"project_alpha", "project_beta"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, srv.URL+"/v1/default/banks/"+bankID, strings.NewReader(`{"name":"`+bankID+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT bank %s status = %d", bankID, resp.StatusCode)
		}
	}

	// 2. Connect official Go MCP SDK client over Streamable HTTP to /mcp?bank_id=project_alpha.
	client := mcp.NewClient(&mcp.Implementation{Name: "api-integration-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             srv.URL + "/mcp?bank_id=project_alpha",
		HTTPClient:           srv.Client(),
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	// 3. Retain via /mcp and verify via Hindsight /v1/ recall + MCP reflect/status.
	retainRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"content": "Primary cache cluster uses Valkey on port 6379.",
			"tags":    []string{"infra"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if retainRes.IsError {
		t.Fatalf("MCP retain error: %+v", retainRes.Content)
	}

	recallReq, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/default/banks/project_alpha/memories/recall", strings.NewReader(`{"query":"Valkey port 6379"}`))
	if err != nil {
		t.Fatal(err)
	}
	recallReq.Header.Set("Content-Type", "application/json")
	recallResp, err := srv.Client().Do(recallReq)
	if err != nil {
		t.Fatal(err)
	}
	defer recallResp.Body.Close()
	if recallResp.StatusCode != http.StatusOK || recallResp.Header.Get("X-Correlation-ID") == "" {
		t.Fatalf("/v1/ recall status = %d, X-Correlation-ID = %q", recallResp.StatusCode, recallResp.Header.Get("X-Correlation-ID"))
	}
	var recallPayload struct {
		Results []db.RecallResult `json:"results"`
	}
	if err := json.NewDecoder(recallResp.Body).Decode(&recallPayload); err != nil {
		t.Fatal(err)
	}
	if len(recallPayload.Results) != 2 {
		t.Fatalf("/v1/ recall results = %+v, want 2 (fact + observation)", recallPayload.Results)
	}

	// 4. Cross-bank tool call over scoped /mcp session is rejected.
	crossRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "status",
		Arguments: map[string]any{"bank_id": "project_beta"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !crossRes.IsError {
		t.Fatalf("expected cross-bank error on /mcp?bank_id=project_alpha, got %+v", crossRes)
	}

	// 5. Status on authorized bank succeeds.
	statusRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "status",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	tc := statusRes.Content[0].(*mcp.TextContent)
	var statusOut mcpserver.StatusOutput
	if err := json.Unmarshal([]byte(tc.Text), &statusOut); err != nil {
		t.Fatal(err)
	}
	if statusOut.BankID != "project_alpha" || statusOut.FactsCount != 1 || statusOut.ObservationsCount != 1 {
		t.Fatalf("statusOut = %+v", statusOut)
	}
}
