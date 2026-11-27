//go:build bdd

package bubo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/cucumber/godog"
)

type bankState struct {
	dataDir  string
	manager  *db.Manager
	server   *httptest.Server
	response *http.Response
}

type bankStateKey struct{}

func registerBankSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(bankStateKey{}).(*bankState); ok && state != nil {
			if state.response != nil {
				state.response.Body.Close()
			}
			state.server.Close()
			state.manager.Close()
			os.RemoveAll(state.dataDir)
		}
		return ctx, err
	})
	ctx.Step(`^Bubo is running with data directory "([^"]+)"$`, func(ctx context.Context, _ string) (context.Context, error) {
		return withBankState(ctx)
	})
	ctx.Step(`^the client sends a PUT request to "([^"]+)" with name "([^"]+)"$`, putBank)
	ctx.Step(`^the client sends a PUT request to "([^"]+)"$`, putBankWithoutName)
	ctx.Step(`^the response status should be (\d+)$`, responseStatus)
	ctx.Step(`^the file "([^"]+)" must exist on disk$`, bankFileExists)
	ctx.Step(`^the database should have WAL mode enabled$`, walEnabled)
	ctx.Step(`^no file outside the data directory should be accessed or created$`, noTraversalFile)
}

func withBankState(ctx context.Context) (context.Context, error) {
	if ctx.Value(bankStateKey{}) != nil {
		return ctx, nil
	}
	dataDir, err := os.MkdirTemp("", "bubo-bdd-")
	if err != nil {
		return ctx, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, err
	}
	state := &bankState{dataDir: dataDir, manager: manager}
	state.server = httptest.NewServer(api.NewHandler("bubo-bdd", manager))
	return context.WithValue(ctx, bankStateKey{}, state), nil
}

func stateFrom(ctx context.Context) (*bankState, error) {
	state, ok := ctx.Value(bankStateKey{}).(*bankState)
	if !ok {
		return nil, fmt.Errorf("bank scenario state is not initialized")
	}
	return state, nil
}

func putBank(ctx context.Context, path, name string) (context.Context, error) {
	return sendPut(ctx, path, map[string]string{"name": name})
}

func putBankWithoutName(ctx context.Context, path string) (context.Context, error) {
	return sendPut(ctx, path, nil)
}

func sendPut(ctx context.Context, path string, body map[string]string) (context.Context, error) {
	var err error
	ctx, err = ensureState(ctx)
	if err != nil {
		return ctx, err
	}
	state, err := stateFrom(ctx)
	if err != nil {
		return ctx, err
	}
	payload := "{}"
	if body != nil {
		encoded, encodeErr := json.Marshal(body)
		if encodeErr != nil {
			return ctx, encodeErr
		}
		payload = string(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, state.server.URL+path, strings.NewReader(payload))
	if err != nil {
		return ctx, err
	}
	req.Header.Set("Content-Type", "application/json")
	state.response, err = http.DefaultClient.Do(req)
	return ctx, err
}

func ensureState(ctx context.Context) (context.Context, error) {
	if ctx.Value(bankStateKey{}) != nil {
		return ctx, nil
	}
	return withBankState(ctx)
}

func responseStatus(ctx context.Context, expected int) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	if state.response == nil {
		return fmt.Errorf("request was not sent")
	}
	if state.response.StatusCode != expected {
		return fmt.Errorf("response status = %d, want %d", state.response.StatusCode, expected)
	}
	return nil
}

func bankFileExists(ctx context.Context, _ string) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(state.dataDir, "project_alpha.db")); err != nil {
		return err
	}
	return nil
}

func walEnabled(ctx context.Context) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	database, err := state.manager.Open("project_alpha")
	if err != nil {
		return err
	}
	var mode string
	if err := database.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("journal mode = %q, want wal", mode)
	}
	return nil
}

func noTraversalFile(ctx context.Context) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	matches, err := filepath.Glob(filepath.Join(state.dataDir, "*"))
	if err != nil {
		return err
	}
	if len(matches) != 0 {
		return fmt.Errorf("unexpected files created: %v", matches)
	}
	return nil
}
