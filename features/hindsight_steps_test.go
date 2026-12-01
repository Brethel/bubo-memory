package bubo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/cucumber/godog"
)

type hgState struct {
	dataDir    string
	manager    *db.Manager
	httpServer *httptest.Server
	baseURL    string
	lastStatus int
	lastBody   string
}

type hgStateKey struct{}

func registerHindsightSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if st, ok := ctx.Value(hgStateKey{}).(*hgState); ok && st != nil {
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

	ctx.Step(`^a Hindsight-shaped retain with unknown fields into bank "([^"]+)"$`, givenHindsightRetainIntoBank)
	ctx.Step(`^the retain response must be 200 with success true$`, thenRetainResponse200Success)
	ctx.Step(`^the client recalls with budget "([^"]+)" and extra fields$`, whenClientRecallsWithBudget)
	ctx.Step(`^the recall response must be 200$`, thenRecallResponse200)
	ctx.Step(`^the client reflects with budget "([^"]+)"$`, whenClientReflectsWithBudget)
	ctx.Step(`^the reflect response must be 200$`, thenReflectResponse200)
	ctx.Step(`^the client creates bank "([^"]+)"$`, whenClientCreatesBank)
	ctx.Step(`^the bank creation response must be 200$`, thenBankCreationResponse200)
	ctx.Step(`^the bank file on disk must not contain the colon$`, thenBankFileHasNoColon)
	ctx.Step(`^the client retains into missing bank "([^"]+)"$`, whenClientRetainsIntoMissingBank)
	ctx.Step(`^the bank "([^"]+)" must exist afterwards$`, thenBankMustExistAfterwards)
	ctx.Step(`^the client gets "([^"]+)"$`, whenClientGets)
	ctx.Step(`^the response must be 200$`, thenResponseStatusIs200)
	ctx.Step(`^the response must be 404 with JSON detail "([^"]+)"$`, thenResponseIsJSON404)
	ctx.Step(`^the client retains document "([^"]+)" with content "([^"]+)" into bank "([^"]+)" (\d+) times$`, whenClientRetainsDocumentNTimes)
	ctx.Step(`^the client recalls "([^"]+)" from bank "([^"]+)" with type "([^"]+)"$`, whenClientRecallsFromBankWithType)
	ctx.Step(`^the recall result count must be (\d+)$`, thenRecallResultCountMustBe)
	ctx.Step(`^the client retains document "([^"]+)" with content "([^"]+)" and update_mode "([^"]+)" into bank "([^"]+)"$`, whenClientRetainsDocumentWithUpdateMode)
}

func hgStateFrom(ctx context.Context) (*hgState, error) {
	st, ok := ctx.Value(hgStateKey{}).(*hgState)
	if !ok || st == nil {
		return nil, fmt.Errorf("hindsight scenario state not initialized")
	}
	return st, nil
}

func startHindsightDaemon(ctx context.Context) (*hgState, error) {
	dataDir, err := os.MkdirTemp("", "bubo-hg-bdd-")
	if err != nil {
		return nil, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return nil, err
	}
	srv := httptest.NewServer(api.NewHandler("bubo-bdd-hg", manager))
	return &hgState{
		dataDir:    dataDir,
		manager:    manager,
		httpServer: srv,
		baseURL:    srv.URL,
	}, nil
}

func hgDo(ctx context.Context, method, path, body string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var req *http.Request
	if method == http.MethodGet {
		req, err = http.NewRequestWithContext(ctx, method, st.baseURL+path, nil)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, st.baseURL+path, strings.NewReader(body))
	}
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	st.lastStatus = resp.StatusCode
	st.lastBody = string(respBody)
	return nil
}

const hgRetainBody = `{"items":[{"content":"Probe: staging uses PostgreSQL 16.","context":"session","document_id":"d1","tags":["diag"],"strategy":"conversation","observation_scopes":"combined","metadata":{"k":"v"},"update_mode":"replace"}],"async":true,"operation_id":"op-1"}`

func givenHindsightRetainIntoBank(ctx context.Context, bankID string) (context.Context, error) {
	st, err := startHindsightDaemon(ctx)
	if err != nil {
		return ctx, err
	}
	ctx = context.WithValue(ctx, hgStateKey{}, st)
	if err := hgDo(ctx, http.MethodPut, "/v1/default/banks/"+bankID, `{"name":"`+bankID+`"}`); err != nil {
		return ctx, err
	}
	return ctx, hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/memories", hgRetainBody)
}

func thenRetainResponse200Success(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 200 {
		return fmt.Errorf("retain status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	if !strings.Contains(st.lastBody, `"success":true`) {
		return fmt.Errorf("retain body = %s, want success true", st.lastBody)
	}
	return nil
}

func whenClientRecallsWithBudget(ctx context.Context, budget string) error {
	body := fmt.Sprintf(`{"types":["observation"],"budget":%q,"max_tokens":2000,"include":{"entities":null},"query":"staging database"}`, budget)
	return hgDo(ctx, http.MethodPost, "/v1/default/banks/hg_bank/memories/recall", body)
}

func thenRecallResponse200(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 200 {
		return fmt.Errorf("recall status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	return nil
}

func whenClientReflectsWithBudget(ctx context.Context, budget string) error {
	body := fmt.Sprintf(`{"query":"which database does staging use?","budget":%q}`, budget)
	return hgDo(ctx, http.MethodPost, "/v1/default/banks/hg_bank/reflect", body)
}

func thenReflectResponse200(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 200 {
		return fmt.Errorf("reflect status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	return nil
}

func whenClientCreatesBank(ctx context.Context, bankID string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPut, "/v1/default/banks/"+bankID, `{"name":"x"}`)
}

func thenBankCreationResponse200(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 200 {
		return fmt.Errorf("bank creation status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	return nil
}

func thenBankFileHasNoColon(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(st.dataDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ":") {
			return fmt.Errorf("bank filename contains raw colon: %s", e.Name())
		}
	}
	return nil
}

func whenClientRetainsIntoMissingBank(ctx context.Context, bankID string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/memories", `{"items":[{"content":"Probe: queue depth limit is 50."}]}`)
}

func thenBankMustExistAfterwards(ctx context.Context, bankID string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if _, err := st.manager.GetBank(bankID); err != nil {
		return fmt.Errorf("bank %q missing after auto-create retain: %v", bankID, err)
	}
	return nil
}

func whenClientGets(ctx context.Context, path string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodGet, path, "")
}

func thenResponseStatusIs200(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 200 {
		return fmt.Errorf("GET status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	return nil
}

func thenResponseIsJSON404(ctx context.Context, detail string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 404 {
		return fmt.Errorf("status = %d, want 404; body = %s", st.lastStatus, st.lastBody)
	}
	var payload struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &payload); err != nil {
		return fmt.Errorf("404 body is not JSON: %v (body = %s)", err, st.lastBody)
	}
	if payload.Detail != detail {
		return fmt.Errorf("detail = %q, want %q", payload.Detail, detail)
	}
	return nil
}

func whenClientRetainsDocumentNTimes(ctx context.Context, docID, content, bankID string, times int) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	payload := fmt.Sprintf(`{"items":[{"content":%q,"document_id":%q}]}`, content, docID)
	for i := 0; i < times; i++ {
		if err := hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/memories", payload); err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

func whenClientRecallsFromBankWithType(ctx context.Context, query, bankID, memType string) error {
	payload := fmt.Sprintf(`{"query":%q,"types":[%q],"budget":50}`, query, memType)
	return hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/memories/recall", payload)
}

func thenRecallResultCountMustBe(ctx context.Context, want int) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != 200 {
		return fmt.Errorf("recall status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	var payload struct {
		Results []db.RecallResult `json:"results"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &payload); err != nil {
		return err
	}
	if len(payload.Results) != want {
		return fmt.Errorf("recall result count = %d, want %d: %+v", len(payload.Results), want, payload.Results)
	}
	return nil
}

func whenClientRetainsDocumentWithUpdateMode(ctx context.Context, docID, content, updateMode, bankID string) error {
	payload := fmt.Sprintf(`{"items":[{"content":%q,"document_id":%q,"update_mode":%q}]}`, content, docID, updateMode)
	return hgDo(ctx, http.MethodPost, "/v1/default/banks/"+bankID+"/memories", payload)
}
