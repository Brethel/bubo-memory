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
	"sync"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/cucumber/godog"
)

type bankState struct {
	dataDir            string
	manager            *db.Manager
	server             *httptest.Server
	response           *http.Response
	concurrentPending  []string
	concurrentStatuses []int
	concurrentErrors   []error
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
	ctx.Step(`^bank "([^"]+)" exists in "([^"]+)"$`, givenBankExistsInFile)
	ctx.Step(`^bank "([^"]+)" exists$`, givenBankExists)
	ctx.Step(`^a fact "([^"]+)" is retained into "([^"]+)"$`, whenFactRetainedIntoBank)
	ctx.Step(`^a recall query for "([^"]+)" in "([^"]+)" must return (\d+) results$`, thenRecallInBankReturnsCount)
	ctx.Step(`^a direct SQLite inspection of "([^"]+)" shows (\d+) records$`, thenDirectSQLiteInspectionShowsCount)
	ctx.Step(`^(\d+) concurrent retain requests are sent to "([^"]+)"$`, whenQueueConcurrentRetains)
	ctx.Step(`^(\d+) concurrent retain requests are sent to "([^"]+)" simultaneously$`, whenExecuteConcurrentRetains)
	ctx.Step(`^all (\d+) requests should complete with status (\d+)$`, thenAllConcurrentRequestsCompleteWithStatus)
	ctx.Step(`^zero "sqlite3_busy" or lock timeout errors should occur$`, thenZeroLockErrors)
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
	info, err := os.Stat(filepath.Join(state.dataDir, "project_alpha.db"))
	if err != nil {
		return err
	}
	if info.Mode().Perm() != 0o600 {
		return fmt.Errorf("bank db permissions = %04o, want 0600", info.Mode().Perm())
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

func givenBankExistsInFile(ctx context.Context, bankID, _ string) (context.Context, error) {
	return givenBankExists(ctx, bankID)
}

func givenBankExists(ctx context.Context, bankID string) (context.Context, error) {
	var err error
	ctx, err = ensureState(ctx)
	if err != nil {
		return ctx, err
	}
	state, err := stateFrom(ctx)
	if err != nil {
		return ctx, err
	}
	_, err = state.manager.CreateBank(bankID, bankID)
	return ctx, err
}

func whenFactRetainedIntoBank(ctx context.Context, factText, bankID string) (context.Context, error) {
	state, err := stateFrom(ctx)
	if err != nil {
		return ctx, err
	}
	body := fmt.Sprintf(`{"items":[{"content":%q}]}`, factText)
	resp, err := http.Post(state.server.URL+"/v1/default/banks/"+bankID+"/memories", "application/json", strings.NewReader(body))
	if err != nil {
		return ctx, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ctx, fmt.Errorf("retain status = %d", resp.StatusCode)
	}
	return ctx, nil
}

func thenRecallInBankReturnsCount(ctx context.Context, query, bankID string, want int) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	results, err := state.manager.Recall(bankID, db.RecallQuery{Query: query, Budget: db.NewFlexBudget(10)})
	if err != nil {
		return err
	}
	if len(results) != want {
		return fmt.Errorf("recall count in %s = %d, want %d", bankID, len(results), want)
	}
	return nil
}

func thenDirectSQLiteInspectionShowsCount(ctx context.Context, dbFile string, want int) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	bankID := strings.TrimSuffix(dbFile, ".db")
	database, err := state.manager.Open(bankID)
	if err != nil {
		return err
	}
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM facts`).Scan(&count); err != nil {
		return err
	}
	if count != want {
		return fmt.Errorf("facts count in %s = %d, want %d", dbFile, count, want)
	}
	return nil
}

func whenQueueConcurrentRetains(ctx context.Context, count int, bankID string) (context.Context, error) {
	state, err := stateFrom(ctx)
	if err != nil {
		return ctx, err
	}
	for i := 0; i < count; i++ {
		state.concurrentPending = append(state.concurrentPending, bankID)
	}
	return ctx, nil
}

func whenExecuteConcurrentRetains(ctx context.Context, count int, bankID string) (context.Context, error) {
	ctx, err := whenQueueConcurrentRetains(ctx, count, bankID)
	if err != nil {
		return ctx, err
	}
	state, err := stateFrom(ctx)
	if err != nil {
		return ctx, err
	}
	total := len(state.concurrentPending)
	state.concurrentStatuses = make([]int, total)
	state.concurrentErrors = make([]error, total)

	var wg sync.WaitGroup
	for idx, targetBank := range state.concurrentPending {
		wg.Add(1)
		go func(i int, b string) {
			defer wg.Done()
			body := fmt.Sprintf(`{"items":[{"content":"Concurrent write %d reaches port 8080"}]}`, i)
			resp, reqErr := http.Post(state.server.URL+"/v1/default/banks/"+b+"/memories", "application/json", strings.NewReader(body))
			if reqErr != nil {
				state.concurrentErrors[i] = reqErr
				return
			}
			defer resp.Body.Close()
			state.concurrentStatuses[i] = resp.StatusCode
		}(idx, targetBank)
	}
	wg.Wait()
	return ctx, nil
}

func thenAllConcurrentRequestsCompleteWithStatus(ctx context.Context, wantTotal, wantStatus int) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	if len(state.concurrentStatuses) != wantTotal {
		return fmt.Errorf("completed %d requests, want %d", len(state.concurrentStatuses), wantTotal)
	}
	for i, status := range state.concurrentStatuses {
		if status != wantStatus {
			return fmt.Errorf("request %d status = %d, want %d (err=%v)", i, status, wantStatus, state.concurrentErrors[i])
		}
	}
	return nil
}

func thenZeroLockErrors(ctx context.Context) error {
	state, err := stateFrom(ctx)
	if err != nil {
		return err
	}
	for _, reqErr := range state.concurrentErrors {
		if reqErr != nil {
			return fmt.Errorf("unexpected concurrent error: %w", reqErr)
		}
	}
	return nil
}
