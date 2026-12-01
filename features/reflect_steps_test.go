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
	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/cucumber/godog"
)

type reflectState struct {
	dataDir  string
	bankID   string
	manager  *db.Manager
	bankDB   *sql.DB
	server   *httptest.Server
	response db.ReflectResponse
}

type reflectStateKey struct{}

func registerReflectSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(reflectStateKey{}).(*reflectState); ok && state != nil {
			state.server.Close()
			state.manager.Close()
			os.RemoveAll(state.dataDir)
		}
		return ctx, err
	})

	ctx.Step(`^an observation exists: "([^"]+)" with id "([^"]+)"$`, givenReflectObservationWithID)
	ctx.Step(`^an observation history shows a migration from PostgreSQL to SQLite$`, givenReflectObservationMigrationHistory)
	ctx.Step(`^a reflect request is submitted: "([^"]+)"$`, whenReflectRequestSubmitted)
	ctx.Step(`^a reflect request asks: "([^"]+)"$`, whenReflectRequestSubmitted)
	ctx.Step(`^the response text must state "([^"]+)"$`, thenReflectTextMustState)
	ctx.Step(`^the "based_on" memories must contain "([^"]+)"$`, thenBasedOnMemoriesMustContain)
	ctx.Step(`^the response must clarify that PostgreSQL was retired in favor of SQLite$`, thenReflectClarifiesMigration)
}

func reflectStateFor(ctx context.Context) (context.Context, *reflectState, error) {
	if state, ok := ctx.Value(reflectStateKey{}).(*reflectState); ok && state != nil {
		return ctx, state, nil
	}
	dataDir, err := os.MkdirTemp("", "bubo-reflect-")
	if err != nil {
		return ctx, nil, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, nil, err
	}
	bankID := "reflect_bank"
	if _, err := manager.CreateBank(bankID, bankID); err != nil {
		return ctx, nil, err
	}
	bankDB, err := manager.Open(bankID)
	if err != nil {
		return ctx, nil, err
	}
	state := &reflectState{
		dataDir: dataDir,
		bankID:  bankID,
		manager: manager,
		bankDB:  bankDB,
		server:  httptest.NewServer(api.NewHandler("bubo-bdd", manager)),
	}
	return context.WithValue(ctx, reflectStateKey{}, state), state, nil
}

func givenReflectObservationWithID(ctx context.Context, text, id string) (context.Context, error) {
	ctx, state, err := reflectStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	vec := consolidation.EncodeVector(consolidation.Embed(text))
	if _, err := state.bankDB.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES(?, ?, 1, ?, '[]')`, id, text, vec); err != nil {
		return ctx, err
	}
	if _, err := state.bankDB.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'observation', ?)`, id, text); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func givenReflectObservationMigrationHistory(ctx context.Context) (context.Context, error) {
	ctx, state, err := reflectStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	history, _ := json.Marshal([]db.HistoryEntry{{
		Timestamp: "2024-03-15T10:00:00Z",
		OldText:   "Primary database is PostgreSQL",
		Reason:    "Migrated to SQLite on retain",
	}})
	text := "Primary database is SQLite"
	vec := consolidation.EncodeVector(consolidation.Embed(text))
	if _, err := state.bankDB.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES('obs_db', ?, 2, ?, ?)`, text, vec, string(history)); err != nil {
		return ctx, err
	}
	if _, err := state.bankDB.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES('obs_db', 'observation', ?)`, text); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func whenReflectRequestSubmitted(ctx context.Context, query string) (context.Context, error) {
	ctx, state, err := reflectStateFor(ctx)
	if err != nil {
		return ctx, err
	}
	body, err := json.Marshal(map[string]any{"query": query, "budget": 5})
	if err != nil {
		return ctx, err
	}
	resp, err := http.Post(state.server.URL+"/v1/default/banks/"+state.bankID+"/reflect", "application/json", bytes.NewReader(body))
	if err != nil {
		return ctx, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ctx, fmt.Errorf("reflect status = %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&state.response); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func thenReflectTextMustState(ctx context.Context, expected string) error {
	state := ctx.Value(reflectStateKey{}).(*reflectState)
	if !strings.Contains(state.response.Text, expected) {
		return fmt.Errorf("reflect text %q does not state %q", state.response.Text, expected)
	}
	return nil
}

func thenBasedOnMemoriesMustContain(ctx context.Context, expectedID string) error {
	state := ctx.Value(reflectStateKey{}).(*reflectState)
	for _, id := range state.response.BasedOn.Memories {
		if id == expectedID {
			return nil
		}
	}
	return fmt.Errorf("based_on %+v does not contain %q", state.response.BasedOn, expectedID)
}

func thenReflectClarifiesMigration(ctx context.Context) error {
	state := ctx.Value(reflectStateKey{}).(*reflectState)
	text := state.response.Text
	if !strings.Contains(text, "PostgreSQL") || !strings.Contains(text, "retired") || !strings.Contains(text, "SQLite") {
		return fmt.Errorf("reflect text %q did not clarify PostgreSQL retirement in favor of SQLite", text)
	}
	return nil
}
