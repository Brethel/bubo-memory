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
	ctx.Step(`^Bubo is running with API token "([^"]+)"$`, givenBuboRunningWithAPIToken)
	ctx.Step(`^the client gets "([^"]+)" without a token$`, whenClientGetsWithoutToken)
	ctx.Step(`^the client gets "([^"]+)" with token "([^"]+)"$`, whenClientGetsWithToken)
	ctx.Step(`^the response must be 401 with JSON detail$`, thenResponseIs401WithJSONDetail)
	ctx.Step(`^the client deletes bank "([^"]+)" with token "([^"]+)"$`, whenClientDeletesBankWithToken)
	ctx.Step(`^the client posts "([^"]+)" to "([^"]+)"$`, whenClientPostsRaw)
	ctx.Step(`^the response must be 400 with JSON detail$`, thenResponseIs400WithJSONDetail)
	ctx.Step(`^the retain response operation_id must be "([^"]+)"$`, thenRetainOperationIDMustBe)
	ctx.Step(`^the client posts an async retain with operation "([^"]+)" to "([^"]+)"$`, whenClientPostsAsyncRetain)
	ctx.Step(`^the client posts the same async retain with operation "([^"]+)" to "([^"]+)"$`, whenClientPostsSameAsyncRetain)
	ctx.Step(`^the client puts empty body to "([^"]+)"$`, whenClientPutsEmptyBody)
	ctx.Step(`^the bank list must contain "([^"]+)"$`, thenBankListContains)
	ctx.Step(`^the document list must contain "([^"]+)" with total (\d+)$`, thenDocumentListContains)
	ctx.Step(`^the document list must have total (\d+)$`, thenDocumentListTotal)
	ctx.Step(`^the client patches bank "([^"]+)" with (?:name|mission) "([^"]+)"$`, whenClientPatchesBank)
	ctx.Step(`^the client puts bank "([^"]+)" with mission "([^"]+)"$`, whenClientPutsBankWithMission)
	ctx.Step(`^the bank profile must have bank_id "([^"]+)" and mission "([^"]+)"$`, thenBankProfileMustHaveBankIDAndMission)
	ctx.Step(`^the client posts an invalid budget enum to "([^"]+)"$`, whenClientPostsInvalidBudgetEnum)
	ctx.Step(`^the client posts a valid query to missing bank reflect "([^"]+)"$`, whenClientPostsValidQueryToMissingBankReflect)
	ctx.Step(`^the client posts a valid query to missing bank recall "([^"]+)"$`, whenClientPostsValidQueryToMissingBankRecall)
}

func hgStateFrom(ctx context.Context) (*hgState, error) {
	st, ok := ctx.Value(hgStateKey{}).(*hgState)
	if !ok || st == nil {
		return nil, fmt.Errorf("hindsight scenario state not initialized")
	}
	return st, nil
}

func startHindsightDaemon(ctx context.Context, apiToken ...string) (*hgState, error) {
	dataDir, err := os.MkdirTemp("", "bubo-hg-bdd-")
	if err != nil {
		return nil, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return nil, err
	}
	var opts []api.HandlerOption
	if len(apiToken) > 0 && apiToken[0] != "" {
		opts = append(opts, api.WithAPIToken(apiToken[0]))
	}
	srv := httptest.NewServer(api.NewHandlerWithOptions("bubo-bdd-hg", manager, opts))
	return &hgState{
		dataDir:    dataDir,
		manager:    manager,
		httpServer: srv,
		baseURL:    srv.URL,
	}, nil
}

func hgDo(ctx context.Context, method, path, body string, bearer ...string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var req *http.Request
	if method == http.MethodGet || body == "" {
		req, err = http.NewRequestWithContext(ctx, method, st.baseURL+path, nil)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, st.baseURL+path, strings.NewReader(body))
	}
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if len(bearer) > 0 && bearer[0] != "" {
		req.Header.Set("Authorization", "Bearer "+bearer[0])
	}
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

func givenBuboRunningWithAPIToken(ctx context.Context, token string) (context.Context, error) {
	st, err := startHindsightDaemon(ctx, token)
	if err != nil {
		return ctx, err
	}
	// Seed a bank so the authorized DELETE step has a target.
	if _, err := st.manager.CreateBank("hg_sec", "Sec Bank"); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, hgStateKey{}, st), nil
}

func whenClientGetsWithoutToken(ctx context.Context, path string) error {
	return hgDo(ctx, http.MethodGet, path, "")
}

func whenClientGetsWithToken(ctx context.Context, path, token string) error {
	return hgDo(ctx, http.MethodGet, path, "", token)
}

func thenResponseIs401WithJSONDetail(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != http.StatusUnauthorized {
		return fmt.Errorf("status = %d, want 401; body = %s", st.lastStatus, st.lastBody)
	}
	var payload struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &payload); err != nil || payload.Detail == "" {
		return fmt.Errorf("401 body is not JSON with detail: %s", st.lastBody)
	}
	return nil
}

func whenClientDeletesBankWithToken(ctx context.Context, bankID, token string) error {
	return hgDo(ctx, http.MethodDelete, "/v1/default/banks/"+bankID, "", token)
}

func whenClientPostsRaw(ctx context.Context, body, path string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPost, path, body)
}

func thenResponseIs400WithJSONDetail(ctx context.Context) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != http.StatusBadRequest {
		return fmt.Errorf("status = %d, want 400; body = %s", st.lastStatus, st.lastBody)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(st.lastBody), &payload); err != nil || payload["detail"] == nil {
		return fmt.Errorf("400 body is not JSON with detail: %s", st.lastBody)
	}
	return nil
}

func whenClientPostsValidQueryToMissingBankRecall(ctx context.Context, path string) (context.Context, error) {
	return ctx, hgDo(ctx, http.MethodPost, path, `{"query":"x"}`)
}

func whenClientPostsValidQueryToMissingBankReflect(ctx context.Context, path string) (context.Context, error) {
	return ctx, hgDo(ctx, http.MethodPost, path, `{"query":"x"}`)
}

func whenClientPostsInvalidBudgetEnum(ctx context.Context, path string) (context.Context, error) {
	if st, err := hgStateFrom(ctx); err == nil {
		if _, err := st.manager.CreateBank("hg_err", "Error"); err != nil {
			return ctx, err
		}
	}
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPost, path, `{"query":"x","budget":"enormous"}`)
}

func whenClientPostsAsyncRetain(ctx context.Context, operationID, path string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, sErr := startHindsightDaemon(ctx)
		if sErr != nil {
			return ctx, sErr
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPost, path, fmt.Sprintf(`{"items":[{"content":"async deploy note"}],"async":true,"operation_id":%q}`, operationID))
}

func thenRetainOperationIDMustBe(ctx context.Context, want string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var payload struct {
		OperationID string `json:"operation_id"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &payload); err != nil {
		return err
	}
	if payload.OperationID != want {
		return fmt.Errorf("operation_id = %q, want %q", payload.OperationID, want)
	}
	return nil
}

func whenClientPutsEmptyBody(ctx context.Context, path string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, e := startHindsightDaemon(ctx)
		if e != nil {
			return ctx, e
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPut, path, `{}`)
}

func whenClientPatchesBank(ctx context.Context, bankID, value string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, e := startHindsightDaemon(ctx)
		if e != nil {
			return ctx, e
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPatch, "/v1/default/banks/"+bankID, fmt.Sprintf(`{"mission":%q}`, value))
}

func thenBankListContains(ctx context.Context, want string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != http.StatusOK {
		return fmt.Errorf("status = %d", st.lastStatus)
	}
	var banks []db.Bank
	if err := json.Unmarshal([]byte(st.lastBody), &banks); err != nil {
		return err
	}
	for _, bank := range banks {
		if bank.ID == want {
			return nil
		}
	}
	return fmt.Errorf("bank list missing %q: %+v", want, banks)
}

func thenDocumentListContains(ctx context.Context, id string, total int) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var p struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &p); err != nil {
		return err
	}
	if p.Total != total {
		return fmt.Errorf("total=%d", p.Total)
	}
	for _, x := range p.Items {
		if x.ID == id {
			return nil
		}
	}
	return fmt.Errorf("missing %s", id)
}

func thenDocumentListTotal(ctx context.Context, total int) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	var p struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &p); err != nil {
		return err
	}
	if p.Total != total {
		return fmt.Errorf("total=%d want %d", p.Total, total)
	}
	return nil
}

func whenClientPostsSameAsyncRetain(ctx context.Context, operationID, path string) (context.Context, error) {
	return whenClientPostsAsyncRetain(ctx, operationID, path)
}

func whenClientPutsBankWithMission(ctx context.Context, bankID, mission string) (context.Context, error) {
	if _, err := hgStateFrom(ctx); err != nil {
		st, e := startHindsightDaemon(ctx)
		if e != nil {
			return ctx, e
		}
		ctx = context.WithValue(ctx, hgStateKey{}, st)
	}
	return ctx, hgDo(ctx, http.MethodPut, "/v1/default/banks/"+bankID, fmt.Sprintf(`{"mission":%q}`, mission))
}

func thenBankProfileMustHaveBankIDAndMission(ctx context.Context, bankID, mission string) error {
	st, err := hgStateFrom(ctx)
	if err != nil {
		return err
	}
	if st.lastStatus != http.StatusOK {
		return fmt.Errorf("status = %d, body = %s", st.lastStatus, st.lastBody)
	}
	var p struct {
		BankID  string `json:"bank_id"`
		Mission string `json:"mission"`
	}
	if err := json.Unmarshal([]byte(st.lastBody), &p); err != nil {
		return err
	}
	if p.BankID != bankID || p.Mission != mission {
		return fmt.Errorf("profile bank_id=%q mission=%q, want %q/%q", p.BankID, p.Mission, bankID, mission)
	}
	return nil
}
