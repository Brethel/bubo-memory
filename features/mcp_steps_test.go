package bubo_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/mcpserver"
	"github.com/cucumber/godog"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpState struct {
	dataDir           string
	manager           *db.Manager
	httpServer        *httptest.Server
	serverSession     *mcp.ServerSession
	clientSession     *mcp.ClientSession
	toolNames         []string
	lastResult        *mcp.CallToolResult
	lastRetainContent string
}

type mcpStateKey struct{}

func registerMCPSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if st, ok := ctx.Value(mcpStateKey{}).(*mcpState); ok && st != nil {
			if st.clientSession != nil {
				st.clientSession.Close()
			}
			if st.serverSession != nil {
				st.serverSession.Close()
			}
			if st.httpServer != nil {
				st.httpServer.Close()
			}
			if st.manager != nil {
				st.manager.Close()
			}

			os.RemoveAll(st.dataDir)
		}
		return ctx, nil
	})

	ctx.Step(`^an MCP server is connected for bank "([^"]+)"$`, givenMCPServerForBank)
	ctx.Step(`^the agent lists the available MCP tools$`, whenAgentListsMCPTools)
	ctx.Step(`^the MCP tool list must be exactly "([^"]+)"$`, thenMCPToolListMustBe)
	ctx.Step(`^no destructive bank administration tool is exposed$`, thenNoDestructiveMCPToolExposed)
	ctx.Step(`^the agent calls MCP tool "retain" with content "([^"]+)" and tag "([^"]+)"$`, whenAgentCallsMCPRetainWithTag)
	ctx.Step(`^the agent calls MCP tool "recall" with query "([^"]+)"$`, whenAgentCallsMCPRecall)
	ctx.Step(`^the MCP recall result must contain "([^"]+)"$`, thenMCPRecallResultMustContain)
	ctx.Step(`^the agent calls MCP tool "reflect" with query "([^"]+)"$`, whenAgentCallsMCPReflect)
	ctx.Step(`^the MCP reflect result must state "([^"]+)" with a verifiable citation$`, thenMCPReflectResultMustStateWithCitation)
	ctx.Step(`^the agent calls MCP tool "status"$`, whenAgentCallsMCPStatus)
	ctx.Step(`^the MCP status result must report bank "([^"]+)" as available with (\d+) facts? and (\d+) observations?$`, thenMCPStatusResultMustReport)
	ctx.Step(`^context mapping "([^"]+)" to "([^"]+)" of kind "([^"]+)" exists in "([^"]+)"$`, givenMCPContextMappingExists)
	ctx.Step(`^the agent calls MCP tool "prepare" for task "([^"]+)"$`, whenAgentCallsMCPPrepare)
	ctx.Step(`^the MCP prepare result must include delimited memory context mentioning "([^"]+)" and "([^"]+)"$`, thenMCPPrepareResultMustMention)
	ctx.Step(`^the MCP prepare result must be marked skipped with empty context$`, thenMCPPrepareResultMustBeSkipped)
	ctx.Step(`^the agent calls MCP tool "retain" for tool "([^"]+)" with content "([^"]+)"$`, whenAgentCallsMCPRetainForTool)
	ctx.Step(`^the MCP retain call must be marked skipped$`, thenMCPRetainMustBeSkipped)
	ctx.Step(`^recalling "([^"]+)" via MCP must not expose "([^"]+)"$`, thenRecallingViaMCPMustNotExpose)
	ctx.Step(`^the MCP retain output must report exactly (\d+) fact with content hash of the stored text$`, thenMCPRetainOutputIntactWithHash)
	ctx.Step(`^recalling "([^"]+)" via MCP must return the full sentence intact$`, thenRecallingViaMCPReturnsFullSentence)
	ctx.Step(`^recalling "([^"]+)" via MCP must not return a path fragment fact$`, thenRecallingViaMCPHasNoPathFragment)
	ctx.Step(`^no consolidation triage call is made for the fragment fact$`, thenNoTriageForFragmentFact)
	ctx.Step(`^the agent calls MCP tool "recall" targeting bank "([^"]+)" with query "([^"]+)"$`, whenAgentCallsMCPRecallTargetingBank)
	ctx.Step(`^the MCP tool call must fail with a cross-bank authorization error$`, thenMCPToolCallMustFailCrossBank)
	ctx.Step(`^Bubo HTTP daemon is running with "/v1/" and "/mcp"$`, givenBuboHTTPDaemonWithV1AndMCP)
	ctx.Step(`^bank "([^"]+)" is created via Hindsight HTTP PUT "([^"]+)"$`, givenBankCreatedViaHindsightHTTP)
	ctx.Step(`^an MCP HTTP client connects to "([^"]+)"$`, givenMCPHTTPClientConnectsTo)
	ctx.Step(`^a Hindsight HTTP recall on "([^"]+)" for "([^"]+)" must return (\d+) results$`, thenHindsightHTTPRecallReturnsCount)
	ctx.Step(`^an MCP HTTP client connection to "([^"]+)" must be rejected$`, thenMCPHTTPClientConnectionRejected)
	ctx.Step(`^the MCP initialize instructions must mention "([^"]+)", "([^"]+)", and "([^"]+)"$`, thenMCPInstructionsMustMention)
	ctx.Step(`^the MCP tools "([^"]+)" must have readOnlyHint true$`, thenMCPToolsMustHaveReadOnlyHintTrue)
	ctx.Step(`^the agent calls MCP tool "retain" with read_only true and content "([^"]+)"$`, whenAgentCallsMCPRetainReadOnly)
	ctx.Step(`^the MCP prepare result must not mention "([^"]+)" or "([^"]+)"$`, thenMCPPrepareResultMustNotMention)
}

func mcpStateFrom(ctx context.Context) (*mcpState, error) {
	st, ok := ctx.Value(mcpStateKey{}).(*mcpState)
	if !ok || st == nil {
		return nil, fmt.Errorf("mcp scenario state not initialized")
	}
	return st, nil
}

func decodeMCPResult(res *mcp.CallToolResult, out any) error {
	if res == nil {
		return fmt.Errorf("nil MCP result")
	}
	if res.IsError {
		return fmt.Errorf("unexpected MCP tool error: %+v", res.Content)
	}
	if len(res.Content) == 0 {
		return fmt.Errorf("empty MCP result content")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		return fmt.Errorf("unexpected content type %T", res.Content[0])
	}
	return json.Unmarshal([]byte(tc.Text), out)
}

func givenMCPServerForBank(ctx context.Context, bankID string) (context.Context, error) {
	dataDir, err := os.MkdirTemp("", "bubo-mcp-bdd-")
	if err != nil {
		return ctx, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, err
	}
	if _, err := manager.CreateBank(bankID, bankID); err != nil {
		return ctx, err
	}
	server := mcpserver.New("bubo-1.0.0", manager, mcpserver.Options{ScopedBankID: bankID})
	srvTransport, cliTransport := mcp.NewInMemoryTransports()
	srvSession, err := server.Connect(ctx, srvTransport, nil)
	if err != nil {
		return ctx, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "bdd-agent", Version: "1.0.0"}, nil)
	cliSession, err := client.Connect(ctx, cliTransport, nil)
	if err != nil {
		return ctx, err
	}
	st := &mcpState{
		dataDir:       dataDir,
		manager:       manager,
		serverSession: srvSession,
		clientSession: cliSession,
	}
	return context.WithValue(ctx, mcpStateKey{}, st), nil
}

func whenAgentListsMCPTools(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	st.toolNames = nil
	for _, tool := range res.Tools {
		st.toolNames = append(st.toolNames, tool.Name)
	}
	slices.Sort(st.toolNames)
	return nil
}

func thenMCPToolListMustBe(ctx context.Context, expectedCSV string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	got := strings.Join(st.toolNames, ", ")
	if got != expectedCSV {
		return fmt.Errorf("MCP tools = %q, want %q", got, expectedCSV)
	}
	return nil
}

func thenNoDestructiveMCPToolExposed(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	for _, name := range st.toolNames {
		lower := strings.ToLower(name)
		if strings.Contains(lower, "delete") || strings.Contains(lower, "drop") || strings.Contains(lower, "destroy") {
			return fmt.Errorf("destructive tool exposed: %q", name)
		}
	}
	return nil
}

func whenAgentCallsMCPRetainWithTag(ctx context.Context, content, tag string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"content": content,
			"tags":    []string{tag},
		},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	st.lastRetainContent = content
	var out mcpserver.RetainOutput
	return decodeMCPResult(res, &out)
}

func whenAgentCallsMCPRecall(ctx context.Context, query string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recall",
		Arguments: map[string]any{"query": query},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	return nil
}

func thenMCPRecallResultMustContain(ctx context.Context, snippet string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.RecallOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	for _, r := range out.Results {
		if strings.Contains(r.Text, snippet) {
			return nil
		}
	}
	return fmt.Errorf("recall results %+v do not contain %q", out.Results, snippet)
}

func whenAgentCallsMCPReflect(ctx context.Context, query string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "reflect",
		Arguments: map[string]any{"query": query},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	return nil
}

func thenMCPReflectResultMustStateWithCitation(ctx context.Context, expected string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.ReflectOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if !strings.Contains(out.Text, expected) {
		return fmt.Errorf("reflect text = %q, want substring %q", out.Text, expected)
	}
	if len(out.BasedOn.Memories) == 0 {
		return fmt.Errorf("reflect based_on is empty")
	}
	return nil
}

func whenAgentCallsMCPStatus(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "status",
		Arguments: map[string]any{},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	return nil
}

func thenMCPStatusResultMustReport(ctx context.Context, bankID string, facts, observations int) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	if err := whenAgentCallsMCPStatus(ctx); err != nil {
		return err
	}
	var out mcpserver.StatusOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if !out.Available || out.BankID != bankID || out.FactsCount != facts || out.ObservationsCount != observations {
		return fmt.Errorf("status = %+v, want bank=%q available=true facts=%d observations=%d", out, bankID, facts, observations)
	}
	return nil
}

func givenMCPContextMappingExists(ctx context.Context, alias, canonical, kind, bankID string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	_, err = st.manager.PutContextMapping(bankID, db.ContextMapping{
		Alias:     alias,
		Canonical: canonical,
		Kind:      kind,
	})
	return err
}

func whenAgentCallsMCPPrepare(ctx context.Context, task string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "prepare",
		Arguments: map[string]any{"task": task},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	return nil
}

func thenMCPPrepareResultMustMention(ctx context.Context, first, second string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.PrepareOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if !strings.Contains(out.Context, "<bubo_memory") || !strings.Contains(out.Context, first) || !strings.Contains(out.Context, second) {
		return fmt.Errorf("prepare context = %q, want <bubo_memory> mentioning %q and %q", out.Context, first, second)
	}
	return nil
}

func thenMCPPrepareResultMustBeSkipped(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.PrepareOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if !out.Skipped || out.Context != "" {
		return fmt.Errorf("prepare output = %+v, want skipped=true and empty context", out)
	}
	return nil
}

func whenAgentCallsMCPRetainForTool(ctx context.Context, toolName, content string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"tool_name": toolName,
			"content":   content,
		},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	st.lastRetainContent = content
	return nil
}

func thenMCPRetainMustBeSkipped(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.RetainOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if !out.Skipped {
		return fmt.Errorf("retain output = %+v, want skipped=true", out)
	}
	return nil
}

func thenRecallingViaMCPMustNotExpose(ctx context.Context, query, secret string) error {
	if err := whenAgentCallsMCPRecall(ctx, query); err != nil {
		return err
	}
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.RecallOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if len(out.Results) == 0 {
		return fmt.Errorf("expected recall result for %q", query)
	}
	for _, r := range out.Results {
		if strings.Contains(r.Text, secret) {
			return fmt.Errorf("raw secret %q leaked into recall result %q", secret, r.Text)
		}
	}
	return nil
}

func whenAgentCallsMCPRecallTargetingBank(ctx context.Context, targetBank, query string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	if _, err := st.manager.CreateBank(targetBank, targetBank); err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "recall",
		Arguments: map[string]any{
			"bank_id": targetBank,
			"query":   query,
		},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	return nil
}

func thenMCPToolCallMustFailCrossBank(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastResult == nil || !st.lastResult.IsError {
		return fmt.Errorf("expected MCP tool error for cross-bank access, got %+v", st.lastResult)
	}
	tc, ok := st.lastResult.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(tc.Text, "cross-bank access denied") {
		return fmt.Errorf("error content = %+v, want cross-bank access denied", st.lastResult.Content)
	}
	return nil
}

func givenBuboHTTPDaemonWithV1AndMCP(ctx context.Context) (context.Context, error) {
	dataDir, err := os.MkdirTemp("", "bubo-mcp-http-bdd-")
	if err != nil {
		return ctx, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, err
	}
	httpSrv := httptest.NewServer(api.NewHandler("bubo-1.0.0", manager))
	st := &mcpState{
		dataDir:    dataDir,
		manager:    manager,
		httpServer: httpSrv,
	}
	return context.WithValue(ctx, mcpStateKey{}, st), nil
}

func givenBankCreatedViaHindsightHTTP(ctx context.Context, bankID, path string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, st.httpServer.URL+path, strings.NewReader(fmt.Sprintf(`{"name":%q}`, bankID)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := st.httpServer.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("PUT %s status = %d, want 200", path, resp.StatusCode)
	}
	return nil
}

func givenMCPHTTPClientConnectsTo(ctx context.Context, path string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "bdd-http-agent", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             st.httpServer.URL + path,
		HTTPClient:           st.httpServer.Client(),
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return err
	}
	st.clientSession = session
	return nil
}

func thenHindsightHTTPRecallReturnsCount(ctx context.Context, path, query string, wantCount int) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, st.httpServer.URL+path, strings.NewReader(fmt.Sprintf(`{"query":%q}`, query)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := st.httpServer.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("POST %s status = %d, want 200", path, resp.StatusCode)
	}
	var payload struct {
		Results []db.RecallResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}
	if len(payload.Results) != wantCount {
		return fmt.Errorf("Hindsight HTTP recall count = %d, want %d", len(payload.Results), wantCount)
	}
	return nil
}

func thenMCPHTTPClientConnectionRejected(ctx context.Context, path string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "bdd-http-bad", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             st.httpServer.URL + path,
		HTTPClient:           st.httpServer.Client(),
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err == nil {
		session.Close()
		return fmt.Errorf("expected MCP HTTP connection to %s to fail", path)
	}
	return nil
}

func lastRetainContent(ctx context.Context) (string, error) {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return "", err
	}
	if st.lastRetainContent == "" {
		return "", fmt.Errorf("no retain call recorded in this scenario")
	}
	return st.lastRetainContent, nil
}

func thenMCPRetainOutputIntactWithHash(ctx context.Context, wantCount int) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.RetainOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	if out.FactsCount != wantCount {
		return fmt.Errorf("facts_count = %d, want %d (explicit retain is atomic)", out.FactsCount, wantCount)
	}
	content, err := lastRetainContent(ctx)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(content)))
	if out.ContentHash != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("content_hash = %q, want sha256 of stored text", out.ContentHash)
	}
	return nil
}

func thenRecallingViaMCPReturnsFullSentence(ctx context.Context, query string) error {
	if err := whenAgentCallsMCPRecall(ctx, query); err != nil {
		return err
	}
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.RecallOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	content, err := lastRetainContent(ctx)
	if err != nil {
		return err
	}
	for _, r := range out.Results {
		if r.Text == strings.TrimSpace(content) {
			return nil
		}
	}
	return fmt.Errorf("recall did not return the intact sentence; got %+v", out.Results)
}

func thenRecallingViaMCPHasNoPathFragment(ctx context.Context, query string) error {
	if err := whenAgentCallsMCPRecall(ctx, query); err != nil {
		return err
	}
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.RecallOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	for _, r := range out.Results {
		trimmed := strings.TrimSpace(r.Text)
		if trimmed != "" && !strings.Contains(trimmed, " ") && strings.Contains(trimmed, "/") {
			return fmt.Errorf("path fragment fact leaked into recall: %q", r.Text)
		}
	}
	return nil
}

func thenNoTriageForFragmentFact(ctx context.Context) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	content, err := lastRetainContent(ctx)
	if err != nil {
		return err
	}
	if consolidation.Eligible(strings.TrimSpace(content)) {
		return fmt.Errorf("fragment %q passed the consolidation gate; it must be rejected pre-triage", content)
	}
	// Zero observations after the gated retain prove no triage-driven write.
	status, err := st.manager.BankStatus("project_alpha")
	if err != nil {
		return err
	}
	if status.ObservationsCount != 0 {
		return fmt.Errorf("observations = %d, want 0 after fragment retain", status.ObservationsCount)
	}
	return nil
}

func thenMCPInstructionsMustMention(ctx context.Context, first, second, third string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	initRes := st.clientSession.InitializeResult()
	if initRes == nil {
		return fmt.Errorf("nil InitializeResult")
	}
	for _, term := range []string{first, second, third} {
		if !strings.Contains(initRes.Instructions, term) {
			return fmt.Errorf("MCP Instructions missing %q: %s", term, initRes.Instructions)
		}
	}
	return nil
}

func thenMCPToolsMustHaveReadOnlyHintTrue(ctx context.Context, csv string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	readOnly := map[string]bool{}
	for _, tool := range res.Tools {
		if tool.Annotations != nil {
			readOnly[tool.Name] = tool.Annotations.ReadOnlyHint
		}
	}
	for _, raw := range strings.Split(csv, ",") {
		name := strings.TrimSpace(raw)
		if !readOnly[name] {
			return fmt.Errorf("tool %q readOnlyHint = false, want true", name)
		}
	}
	return nil
}

func whenAgentCallsMCPRetainReadOnly(ctx context.Context, content string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	res, err := st.clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "retain",
		Arguments: map[string]any{
			"read_only": true,
			"content":   content,
		},
	})
	if err != nil {
		return err
	}
	st.lastResult = res
	st.lastRetainContent = content
	return nil
}

func thenMCPPrepareResultMustNotMention(ctx context.Context, first, second string) error {
	st, err := mcpStateFrom(ctx)
	if err != nil {
		return err
	}
	var out mcpserver.PrepareOutput
	if err := decodeMCPResult(st.lastResult, &out); err != nil {
		return err
	}
	for _, forbidden := range []string{first, second} {
		if strings.Contains(out.Context, forbidden) {
			return fmt.Errorf("prepare context unexpectedly mentions %q: %s", forbidden, out.Context)
		}
	}
	return nil
}
