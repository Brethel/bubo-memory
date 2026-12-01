package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func setupTestSession(t *testing.T, scopedBank string) (*db.Manager, *mcp.ClientSession) {
	t.Helper()
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.Close() })

	if _, err := manager.CreateBank("project_alpha", "Alpha Project"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateBank("project_beta", "Beta Project"); err != nil {
		t.Fatal(err)
	}

	server := New("bubo-1.0.0", manager, Options{ScopedBankID: scopedBank})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { clientSession.Close() })
	return manager, clientSession
}

func decodeToolText(t *testing.T, res *mcp.CallToolResult, out any) {
	t.Helper()
	if res.IsError {
		t.Fatalf("unexpected tool error: %+v", res.Content)
	}
	if len(res.Content) == 0 {
		t.Fatal("empty tool content")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] type = %T, want *mcp.TextContent", res.Content[0])
	}
	if err := json.Unmarshal([]byte(text.Text), out); err != nil {
		t.Fatalf("unmarshal %q: %v", text.Text, err)
	}
}

func TestToolSurfaceIsSmallAndFreeOfDestructiveTools(t *testing.T) {
	_, session := setupTestSession(t, "project_alpha")
	initRes := session.InitializeResult()
	if initRes == nil || !strings.Contains(initRes.Instructions, "Before the first action on a task, call prepare") || !strings.Contains(initRes.Instructions, "call recall") || !strings.Contains(initRes.Instructions, "Call retain") {
		t.Fatalf("unexpected server instructions: %+v", initRes)
	}

	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	readOnlyByTool := map[string]bool{}
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.Annotations != nil {
			readOnlyByTool[tool.Name] = tool.Annotations.ReadOnlyHint
		}
	}
	slices.Sort(names)
	want := []string{"prepare", "recall", "reflect", "retain", "status"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}
	for _, roTool := range []string{"prepare", "recall", "reflect", "status"} {
		if !readOnlyByTool[roTool] {
			t.Fatalf("tool %q ReadOnlyHint = false, want true", roTool)
		}
	}
	if readOnlyByTool["retain"] {
		t.Fatal("tool \"retain\" ReadOnlyHint = true, want false")
	}
}

func TestRetainRecallReflectPrepareAndStatusFlow(t *testing.T) {
	manager, session := setupTestSession(t, "project_alpha")
	ctx := context.Background()

	if _, err := manager.PutContextMapping("project_alpha", db.ContextMapping{
		Alias:     "auth_service",
		Canonical: "user-svc",
		Kind:      "entity",
		Note:      "Core user auth service",
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Retain a durable fact.
	retainRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"content": "The auth_service database was migrated to SQLite3.",
			"tags":    []string{"infra"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var retainOut RetainOutput
	decodeToolText(t, retainRes, &retainOut)
	if !retainOut.Success || retainOut.BankID != "project_alpha" || retainOut.FactsCount != 1 {
		t.Fatalf("retainOut = %+v", retainOut)
	}

	// F1/F3: explicit retain round-trips the content intact with a verifiable hash.
	if !strings.Contains(retainOut.ContentHash, "") || len(retainOut.ContentHash) != 64 {
		t.Fatalf("content hash = %q, want 64-char sha256 hex", retainOut.ContentHash)
	}
	sum := sha256.Sum256([]byte("The auth_service database was migrated to SQLite3."))
	if retainOut.ContentHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("content hash = %q, want sha256 of stored text", retainOut.ContentHash)
	}

	// 2. Recall.
	recallRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "recall",
		Arguments: map[string]any{
			"query":               "auth_service database",
			"prefer_observations": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var recallOut RecallOutput
	decodeToolText(t, recallRes, &recallOut)
	if len(recallOut.Results) == 0 || !strings.Contains(recallOut.Results[0].Text, "SQLite3") {
		t.Fatalf("recallOut = %+v", recallOut)
	}

	// 3. Reflect.
	reflectRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "reflect",
		Arguments: map[string]any{
			"query": "What database does auth_service use?",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var reflectOut ReflectOutput
	decodeToolText(t, reflectRes, &reflectOut)
	if !strings.Contains(reflectOut.Text, "SQLite3") || len(reflectOut.BasedOn.Memories) == 0 {
		t.Fatalf("reflectOut = %+v", reflectOut)
	}

	// 4. Prepare (non-trivial task vs trivial greeting).
	prepRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "prepare",
		Arguments: map[string]any{
			"task": "Verify auth_service database migration",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var prepOut PrepareOutput
	decodeToolText(t, prepRes, &prepOut)
	if prepOut.Skipped || !strings.Contains(prepOut.Context, "<bubo_memory") || !strings.Contains(prepOut.Context, "SQLite3") || !strings.Contains(prepOut.Context, "user-svc") {
		t.Fatalf("prepOut = %+v", prepOut)
	}

	trivialRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "prepare",
		Arguments: map[string]any{
			"task": "good morning",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var trivialOut PrepareOutput
	decodeToolText(t, trivialRes, &trivialOut)
	if !trivialOut.Skipped || trivialOut.Context != "" {
		t.Fatalf("trivialOut = %+v, want skipped with empty context", trivialOut)
	}

	// 5. Status.
	statusRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "status",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var statusOut StatusOutput
	decodeToolText(t, statusRes, &statusOut)
	if !statusOut.Available || statusOut.BankID != "project_alpha" || statusOut.FactsCount != 1 || statusOut.ObservationsCount != 1 || statusOut.ContextMappingsCount != 1 {
		t.Fatalf("statusOut = %+v", statusOut)
	}
}

func TestAmbientFilteringAndSecretRedactionAndAuthorizationBoundary(t *testing.T) {
	_, session := setupTestSession(t, "project_alpha")
	ctx := context.Background()

	// Routine read-only tool and unallowlisted query tools are filtered out on write path.
	for _, toolName := range []string{"ls", "hypa_read", "ctx_search", "mssql_query", "jira_issue"} {
		skipRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name: "retain",
			Arguments: map[string]any{
				"tool_name": toolName,
				"content":   " tool output for " + toolName,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		var skipOut RetainOutput
		decodeToolText(t, skipRes, &skipOut)
		if !skipOut.Skipped {
			t.Fatalf("expected %s tool event to be skipped, got %+v", toolName, skipOut)
		}
	}

	// Explicit read_only=true flag skips retain even for an allowlisted tool name.
	roRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"tool_name": "bash",
			"read_only": true,
			"content":   "git status --short",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var roOut RetainOutput
	decodeToolText(t, roRes, &roOut)
	if !roOut.Skipped {
		t.Fatalf("expected read_only=true to be skipped, got %+v", roOut)
	}

	// Secret tokens, JWTs, passwords, and CPF/CNPJ in ambient tool output are redacted before persistence.
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTYifQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
	secretRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"tool_name": "edit",
			"content":   "Configured token sk-live-998877665544332211 jwt " + jwt + " password=supersecretvalue cpf 123.456.789-00 cnpj 12.345.678/0001-90 for staging deployment.",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var secretOut RetainOutput
	decodeToolText(t, secretRes, &secretOut)
	if secretOut.Skipped || !secretOut.Success {
		t.Fatalf("secretOut = %+v", secretOut)
	}

	recallRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall",
		Arguments: map[string]any{"query": "staging deployment"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var recallOut RecallOutput
	decodeToolText(t, recallRes, &recallOut)
	if len(recallOut.Results) == 0 {
		t.Fatalf("expected recall result, got %+v", recallOut)
	}
	for _, forbidden := range []string{"sk-live-998877665544332211", jwt, "supersecretvalue", "123.456.789-00", "12.345.678/0001-90"} {
		if strings.Contains(recallOut.Results[0].Text, forbidden) {
			t.Fatalf("sensitive value %q leaked into recall result: %q", forbidden, recallOut.Results[0].Text)
		}
	}

	// Cross-bank access from a scoped session is rejected.
	crossRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "recall",
		Arguments: map[string]any{
			"bank_id": "project_beta",
			"query":   "staging",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !crossRes.IsError {
		t.Fatalf("expected cross-bank error, got %+v", crossRes)
	}

	// Validation error branches across tools.
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"retain", map[string]any{"content": "   "}},
		{"retain", map[string]any{"content": "Valid fact text here", "timestamp": "not-rfc3339"}},
		{"retain", map[string]any{"content": "Valid fact text here", "tags": []string{"bad tag!"}}},
		{"recall", map[string]any{"query": ""}},
		{"reflect", map[string]any{"query": ""}},
	} {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Fatalf("expected tool error for %s(%v)", tc.name, tc.args)
		}
	}

	// Unscoped session requires explicit existing bank_id.
	_, unscoped := setupTestSession(t, "")
	for _, args := range []map[string]any{
		{},
		{"bank_id": "missing_bank"},
	} {
		res, err := unscoped.CallTool(ctx, &mcp.CallToolParams{Name: "status", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Fatalf("expected error for unscoped status(%v)", args)
		}
	}
}

func TestNewHTTPHandlerScopesBankAndRejectsInvalidScope(t *testing.T) {
	manager, err := db.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("project_alpha", "Alpha Project"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateBank("project_beta", "Beta Project"); err != nil {
		t.Fatal(err)
	}

	httpSrv := httptest.NewServer(NewHTTPHandler("bubo-1.0.0", manager, Options{}))
	defer httpSrv.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "unit-http-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             httpSrv.URL + "?bank_id=project_alpha",
		HTTPClient:           httpSrv.Client(),
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	statusRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "status", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	var statusOut StatusOutput
	decodeToolText(t, statusRes, &statusOut)
	if statusOut.BankID != "project_alpha" || !statusOut.Available {
		t.Fatalf("statusOut = %+v", statusOut)
	}

	// Scoped HTTP session rejects cross-bank tool call.
	crossRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "status",
		Arguments: map[string]any{"bank_id": "project_beta"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !crossRes.IsError {
		t.Fatalf("expected cross-bank error over HTTP MCP, got %+v", crossRes)
	}

	// Invalid bank_id query returns HTTP 400.
	badReq, err := http.NewRequest(http.MethodPost, httpSrv.URL+"?bank_id=../bad", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	badResp, err := httpSrv.Client().Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	defer badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid bank_id status = %d, want 400", badResp.StatusCode)
	}
}
