//go:build bdd

package bubo_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/cucumber/godog"
)

type retainState struct {
	dataDir string
	manager *db.Manager
	server  *httptest.Server
	bankDB  *sql.DB
	resp    *http.Response
}

type retainStateKey struct{}

func registerRetainSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(retainStateKey{}).(*retainState); ok && state != nil {
			if state.resp != nil {
				state.resp.Body.Close()
			}
			state.server.Close()
			state.manager.Close()
			os.RemoveAll(state.dataDir)
		}
		return ctx, err
	})
	ctx.Step(`^a memory bank "([^"]+)" exists$`, retainBankExists)
	ctx.Step(`^the client retains:$`, retainConversation)
	ctx.Step(`^the facts table in "([^"]+)" should contain:$`, factsShouldContain)
	ctx.Step(`^full-text index "([^"]+)" should index each extracted fact$`, ftsShouldContainFacts)
	ctx.Step(`^entity "([^"]+)" should be linked to the conversation memory$`, entityShouldBeLinked)
}

func retainStateFor(ctx context.Context) (context.Context, *retainState, error) {
	if state, ok := ctx.Value(retainStateKey{}).(*retainState); ok && state != nil {
		return ctx, state, nil
	}
	dataDir, err := os.MkdirTemp("", "bubo-retain-")
	if err != nil {
		return ctx, nil, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, nil, err
	}
	state := &retainState{dataDir: dataDir, manager: manager}
	state.server = httptest.NewServer(api.NewHandler("bubo-bdd", manager))
	return context.WithValue(ctx, retainStateKey{}, state), state, nil
}

func retainBankExists(ctx context.Context, bankID string) (context.Context, error) {
	ctx, state, err := retainStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	if _, err := state.manager.CreateBank(bankID, bankID); err != nil {
		return ctx, err
	}
	state.bankDB, err = state.manager.Open(bankID)
	return ctx, err
}

func retainConversation(ctx context.Context, doc *godog.DocString) (context.Context, error) {
	ctx, state, err := retainStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	payload := map[string]any{"items": []map[string]string{{"content": doc.Content}}}
	body, err := json.Marshal(payload)
	if err != nil {
		return ctx, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, state.server.URL+"/v1/default/banks/dev_bank/memories", bytes.NewReader(body))
	if err != nil {
		return ctx, err
	}
	req.Header.Set("Content-Type", "application/json")
	state.resp, err = http.DefaultClient.Do(req)
	return ctx, err
}

func factsShouldContain(ctx context.Context, _ string, table *godog.Table) error {
	state, ok := ctx.Value(retainStateKey{}).(*retainState)
	if !ok || state.bankDB == nil {
		return fmt.Errorf("bank database is not initialized")
	}
	for _, row := range table.Rows[1:] {
		var factType, text string
		if err := state.bankDB.QueryRow("SELECT fact_type, text FROM facts WHERE fact_type = ? AND text = ?", row.Cells[0].Value, strings.TrimSpace(row.Cells[1].Value)).Scan(&factType, &text); err != nil {
			return fmt.Errorf("fact %q/%q not found: %w", row.Cells[0].Value, row.Cells[1].Value, err)
		}
	}
	return nil
}

func ftsShouldContainFacts(ctx context.Context, _ string) error {
	state, ok := ctx.Value(retainStateKey{}).(*retainState)
	if !ok || state.bankDB == nil {
		return fmt.Errorf("bank database is not initialized")
	}
	var facts, indexed int
	if err := state.bankDB.QueryRow("SELECT COUNT(*) FROM facts").Scan(&facts); err != nil {
		return err
	}
	if err := state.bankDB.QueryRow("SELECT COUNT(*) FROM memory_fts WHERE kind = 'fact'").Scan(&indexed); err != nil {
		return err
	}
	if facts != indexed {
		return fmt.Errorf("facts = %d, indexed facts = %d", facts, indexed)
	}
	return nil
}

func entityShouldBeLinked(ctx context.Context, entity string) error {
	state, ok := ctx.Value(retainStateKey{}).(*retainState)
	if !ok || state.bankDB == nil {
		return fmt.Errorf("bank database is not initialized")
	}
	var count int
	if err := state.bankDB.QueryRow("SELECT COUNT(*) FROM entity_links WHERE entity_name = ?", entity).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("entity %q is not linked", entity)
	}
	return nil
}
