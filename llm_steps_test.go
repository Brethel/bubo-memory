//go:build bdd

package bubo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/cucumber/godog"
)

type llmState struct {
	dataDir   string
	manager   *db.Manager
	server    *httptest.Server
	upstream  *httptest.Server
	logs      bytes.Buffer
	model     string
	authority string
	response  *http.Response
	always401 bool
}

type llmStateKey struct{}

func registerLLMSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(llmStateKey{}).(*llmState); ok && state != nil {
			if state.response != nil {
				state.response.Body.Close()
			}
			state.server.Close()
			state.upstream.Close()
			state.manager.Close()
			os.RemoveAll(state.dataDir)
		}
		return ctx, err
	})
	ctx.Step(`^Bubo is listening on "([^"]+)"$`, llmListening)
	ctx.Step(`^Bubo receives a request with an expired token in "X-LLM-Key"$`, expiredTokenRequest)
	ctx.Step(`^a retain request is sent with headers:$`, retainWithProviderHeaders)
	ctx.Step(`^Bubo must dispatch the fact extraction prompt to "([^"]+)"$`, llmPromptDispatched)
	ctx.Step(`^the request to DeepSeek must specify model "([^"]+)"$`, modelDispatched)
	ctx.Step(`^the API key "([^"]+)" must be used for authorization$`, authorizationDispatched)
	ctx.Step(`^Bubo must dispatch the call with header "([^"]+)"$`, authorizationHeaderDispatched)
	ctx.Step(`^the key must be redacted in all internal logs$`, keyRedacted)
	ctx.Step(`^the token must be redacted in all internal logs$`, keyRedacted)
	ctx.Step(`^upstream returns HTTP 401 Unauthorized$`, func(ctx context.Context) error { return nil })
	ctx.Step(`^Bubo must return HTTP 401 Unauthorized to the client harness$`, statusIs401)
	ctx.Step(`^the response must carry the "X-Correlation-ID" for tracing$`, correlationPresent)
}

func llmStateFor(ctx context.Context) (context.Context, *llmState, error) {
	if state, ok := ctx.Value(llmStateKey{}).(*llmState); ok && state != nil {
		return ctx, state, nil
	}
	dataDir, err := os.MkdirTemp("", "bubo-llm-")
	if err != nil {
		return ctx, nil, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, nil, err
	}
	state := &llmState{dataDir: dataDir, manager: manager}
	if _, err := manager.CreateBank("dev_bank", "Dev"); err != nil {
		return ctx, nil, err
	}
	state.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		state.model = payload.Model
		state.authority = r.Header.Get("Authorization")
		if state.always401 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"facts\":[{\"fact_type\":\"experience\",\"text\":\"User spoke with Bob today\",\"entities\":[\"Bob\"]}]}"}}]}`))
	}))
	state.server = httptest.NewServer(api.NewHandler("bubo-bdd", manager, logger.NewJSON(&state.logs, 0)))
	return context.WithValue(ctx, llmStateKey{}, state), state, nil
}

func llmListening(ctx context.Context, _ string) (context.Context, error) {
	ctx, _, err := llmStateFor(ctx)
	return ctx, err
}

func retainWithProviderHeaders(ctx context.Context, table *godog.Table) (context.Context, error) {
	ctx, state, err := llmStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	requestHeaders := make(map[string]string)
	for _, row := range table.Rows[1:] {
		requestHeaders[row.Cells[0].Value] = row.Cells[1].Value
	}
	for key, value := range requestHeaders {
		if key == "X-LLM-Base-URL" {
			value = state.upstream.URL + "/v1"
		}
		requestHeaders[key] = value
	}
	return sendProviderRetain(ctx, state, requestHeaders)
}

func sendProviderRetain(ctx context.Context, state *llmState, headers map[string]string) (context.Context, error) {
	body := strings.NewReader(`{"items":[{"content":"I spoke with Bob today."}]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, state.server.URL+"/v1/default/banks/dev_bank/memories", body)
	if err != nil {
		return ctx, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	state.response, err = http.DefaultClient.Do(req)
	return ctx, err
}

func expiredTokenRequest(ctx context.Context) (context.Context, error) {
	ctx, state, err := llmStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	state.always401 = true
	return sendProviderRetain(ctx, state, map[string]string{
		"X-LLM-Base-URL": state.upstream.URL + "/v1",
		"X-LLM-Model":    "model",
		"X-LLM-Key":      "expired-token",
	})
}

func llmPromptDispatched(ctx context.Context, _ string) error {
	state, ok := ctx.Value(llmStateKey{}).(*llmState)
	if !ok || state.model == "" {
		return fmt.Errorf("provider was not called")
	}
	return nil
}

func modelDispatched(ctx context.Context, model string) error {
	state := ctx.Value(llmStateKey{}).(*llmState)
	if state.model != model {
		return fmt.Errorf("model = %q, want %q", state.model, model)
	}
	return nil
}

func authorizationHeaderDispatched(ctx context.Context, expected string) error {
	state := ctx.Value(llmStateKey{}).(*llmState)
	expected = strings.TrimPrefix(expected, "Authorization: ")
	if state.authority != expected {
		return fmt.Errorf("authorization = %q, want %q", state.authority, expected)
	}
	return nil
}

func authorizationDispatched(ctx context.Context, key string) error {
	state := ctx.Value(llmStateKey{}).(*llmState)
	if state.authority != "Bearer "+key {
		return fmt.Errorf("authorization = %q", state.authority)
	}
	return nil
}

func keyRedacted(ctx context.Context) error {
	state := ctx.Value(llmStateKey{}).(*llmState)
	if strings.Contains(state.logs.String(), "sk-secret-12345") || strings.Contains(state.logs.String(), "oauth-access-token") {
		return fmt.Errorf("raw provider credential found in logs")
	}
	return nil
}

func statusIs401(ctx context.Context) error {
	state := ctx.Value(llmStateKey{}).(*llmState)
	if state.response.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("status = %d", state.response.StatusCode)
	}
	return nil
}

func correlationPresent(ctx context.Context) error {
	state := ctx.Value(llmStateKey{}).(*llmState)
	if state.response.Header.Get("X-Correlation-ID") == "" {
		return fmt.Errorf("missing correlation ID")
	}
	return nil
}
