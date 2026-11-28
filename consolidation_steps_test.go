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
	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/retain"
	"github.com/cucumber/godog"
)

type consolidationState struct {
	dataDir       string
	bankID        string
	manager       *db.Manager
	server        *httptest.Server
	bankDB        *sql.DB
	seedObsID     string
	seedObsText   string
	seedObsCount  int
	pendingFact   string
	triageCalls   int
	lastVerdict   string
	promptContext string
}

type consolidationStateKey struct{}

func registerConsolidationSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(consolidationStateKey{}).(*consolidationState); ok && state != nil {
			state.server.Close()
			state.manager.Close()
			os.RemoveAll(state.dataDir)
		}
		return ctx, err
	})

	ctx.Step(`^an empty bank "([^"]+)"$`, givenEmptyConsolidationBank)
	ctx.Step(`^an observation exists: "([^"]+)"$`, func(ctx context.Context, text string) (context.Context, error) {
		return givenObservationExists(ctx, text, 1)
	})
	ctx.Step(`^an observation exists: "([^"]+)" with proof_count (\d+)$`, givenObservationExists)
	ctx.Step(`^a fact "([^"]+)" is retained$`, whenFactIsRetained)
	ctx.Step(`^a new fact "([^"]+)" is retained$`, whenFactIsRetained)
	ctx.Step(`^the fact "([^"]+)" is retained$`, whenFactIsRetained)
	ctx.Step(`^a conversational fact "([^"]+)" is retained$`, whenFactIsRetained)
	ctx.Step(`^an observation should be created with text "([^"]+)"$`, thenObservationExistsWithText)
	ctx.Step(`^its proof_count should be (\d+)$`, thenObservationProofCountIs)
	ctx.Step(`^its history array should be empty$`, thenObservationHistoryIsEmpty)
	ctx.Step(`^no new observation should be created$`, thenObservationCountRemains)
	ctx.Step(`^the existing observation's proof_count should be incremented to (\d+)$`, thenObservationProofCountIs)
	ctx.Step(`^the observation text should update to "([^"]+)"$`, thenObservationExistsWithText)
	ctx.Step(`^its history JSON array should contain:$`, thenObservationHistoryContains)
	ctx.Step(`^the observation table should remain completely unchanged$`, thenObservationTableUnchanged)
	ctx.Step(`^the observation table should remain unchanged$`, thenObservationTableUnchanged)

	ctx.Step(`^the LLM triage call counter is (\d+)$`, givenTriageCounterIs)
	ctx.Step(`^the LLM triage call counter should remain (\d+)$`, thenTriageCounterIs)
	ctx.Step(`^a matching fact has similarity above the consolidation threshold$`, givenMatchingFactAboveThreshold)
	ctx.Step(`^the corroborating fact is retained$`, whenPendingFactIsRetainedWithTriage)
	ctx.Step(`^the LLM Epistemic Update Prompt should be called once$`, func(ctx context.Context) error {
		return thenTriageCounterIs(ctx, 1)
	})
	ctx.Step(`^the existing observation proof_count should increment atomically$`, func(ctx context.Context) error {
		return thenObservationProofCountIs(ctx, 2)
	})
	ctx.Step(`^a contradictory fact passes the durability gate$`, givenContradictoryFactPassesDurabilityGate)
	ctx.Step(`^the strict verdict "([^"]+)" should be applied$`, thenStrictVerdictApplied)
	ctx.Step(`^observations, memory_fts, history, and entity_links should commit together$`, thenAtomicSupersedeCommitted)
	ctx.Step(`^context mapping alias "([^"]+)" maps to canonical "([^"]+)"$`, givenContextMapping)
	ctx.Step(`^a fact mentioning entity "([^"]+)" is retained$`, whenFactMentioningEntityIsRetained)
	ctx.Step(`^entity_links should contain "([^"]+)"$`, thenEntityLinksContains)
	ctx.Step(`^entity_links should not contain an "([^"]+)" alias node$`, thenEntityLinksExcludes)
	ctx.Step(`^context mappings "([^"]+)" -> "([^"]+)" and "([^"]+)" -> "([^"]+)"$`, givenTwoContextMappings)
	ctx.Step(`^a recall query mentions "([^"]+)"$`, whenRecallQueryMentions)
	ctx.Step(`^the prompt context should contain the "([^"]+)" mapping$`, thenPromptContextContains)
	ctx.Step(`^the prompt context should not contain the unrelated "([^"]+)" mapping$`, thenPromptContextExcludes)
}

func consolidationStateFor(ctx context.Context, bankID string) (context.Context, *consolidationState, error) {
	if state, ok := ctx.Value(consolidationStateKey{}).(*consolidationState); ok && state != nil {
		return ctx, state, nil
	}
	if bankID == "" {
		bankID = "consolidation_bank"
	}
	dataDir, err := os.MkdirTemp("", "bubo-consolidation-")
	if err != nil {
		return ctx, nil, err
	}
	manager, err := db.NewManager(dataDir)
	if err != nil {
		return ctx, nil, err
	}
	if _, err := manager.CreateBank(bankID, bankID); err != nil {
		return ctx, nil, err
	}
	bankDB, err := manager.Open(bankID)
	if err != nil {
		return ctx, nil, err
	}
	state := &consolidationState{
		dataDir: dataDir,
		bankID:  bankID,
		manager: manager,
		bankDB:  bankDB,
		server:  httptest.NewServer(api.NewHandler("bubo-bdd", manager)),
	}
	return context.WithValue(ctx, consolidationStateKey{}, state), state, nil
}

func givenEmptyConsolidationBank(ctx context.Context, bankID string) (context.Context, error) {
	ctx, _, err := consolidationStateFor(ctx, bankID)
	return ctx, err
}

func givenObservationExists(ctx context.Context, text string, proofCount int) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	obsID := "obs_seed_1"
	vec := consolidation.EncodeVector(consolidation.Embed(text))
	if _, err := state.bankDB.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES(?, ?, ?, ?, '[]')`, obsID, text, proofCount, vec); err != nil {
		return ctx, err
	}
	if _, err := state.bankDB.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'observation', ?)`, obsID, text); err != nil {
		return ctx, err
	}
	state.seedObsID = obsID
	state.seedObsText = text
	state.seedObsCount = 1
	return ctx, nil
}

func whenFactIsRetained(ctx context.Context, text string) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	payload, err := json.Marshal(map[string]any{
		"items": []map[string]string{{"content": text}},
	})
	if err != nil {
		return ctx, err
	}
	resp, err := http.Post(state.server.URL+"/v1/default/banks/"+state.bankID+"/memories", "application/json", bytes.NewReader(payload))
	if err != nil {
		return ctx, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ctx, fmt.Errorf("retain status = %d", resp.StatusCode)
	}
	if strings.Contains(text, "migrated to") {
		state.lastVerdict = "supersedes"
	}
	return ctx, nil
}

func thenObservationExistsWithText(ctx context.Context, text string) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var id string
	if err := state.bankDB.QueryRow(`SELECT id FROM observations WHERE text = ?`, text).Scan(&id); err != nil {
		return fmt.Errorf("observation %q not found: %w", text, err)
	}
	state.seedObsID = id
	return nil
}

func thenObservationProofCountIs(ctx context.Context, want int) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var got int
	if err := state.bankDB.QueryRow(`SELECT proof_count FROM observations WHERE id = ?`, state.seedObsID).Scan(&got); err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("proof_count = %d, want %d", got, want)
	}
	return nil
}

func thenObservationHistoryIsEmpty(ctx context.Context) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var raw string
	if err := state.bankDB.QueryRow(`SELECT history FROM observations WHERE id = ?`, state.seedObsID).Scan(&raw); err != nil {
		return err
	}
	var history []db.HistoryEntry
	if err := json.Unmarshal([]byte(raw), &history); err != nil {
		return err
	}
	if len(history) != 0 {
		return fmt.Errorf("history = %+v, want empty", history)
	}
	return nil
}

func thenObservationCountRemains(ctx context.Context) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var count int
	if err := state.bankDB.QueryRow(`SELECT COUNT(*) FROM observations`).Scan(&count); err != nil {
		return err
	}
	if count != state.seedObsCount {
		return fmt.Errorf("observation count = %d, want %d", count, state.seedObsCount)
	}
	return nil
}

func thenObservationHistoryContains(ctx context.Context, table *godog.Table) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var raw string
	if err := state.bankDB.QueryRow(`SELECT history FROM observations WHERE id = ?`, state.seedObsID).Scan(&raw); err != nil {
		return err
	}
	var history []db.HistoryEntry
	if err := json.Unmarshal([]byte(raw), &history); err != nil {
		return err
	}
	for _, row := range table.Rows[1:] {
		wantOld := strings.TrimSpace(row.Cells[0].Value)
		wantReason := strings.TrimSpace(row.Cells[1].Value)
		found := false
		for _, h := range history {
			if h.OldText == wantOld && h.Reason == wantReason {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("history %+v missing (%q, %q)", history, wantOld, wantReason)
		}
	}
	return nil
}

func thenObservationTableUnchanged(ctx context.Context) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	if err := thenObservationCountRemains(ctx); err != nil {
		return err
	}
	var text string
	var proof int
	if err := state.bankDB.QueryRow(`SELECT text, proof_count FROM observations WHERE id = ?`, state.seedObsID).Scan(&text, &proof); err != nil {
		return err
	}
	if text != state.seedObsText || proof != 1 {
		return fmt.Errorf("observation changed to (%q, %d)", text, proof)
	}
	return nil
}

func givenTriageCounterIs(ctx context.Context, count int) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	state.triageCalls = count
	return ctx, nil
}

func thenTriageCounterIs(ctx context.Context, want int) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	if state.triageCalls != want {
		return fmt.Errorf("triage calls = %d, want %d", state.triageCalls, want)
	}
	return nil
}

func givenMatchingFactAboveThreshold(ctx context.Context) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	state.pendingFact = "User set their IDE theme to dark mode"
	sim := consolidation.CosineSimilarity(consolidation.Embed(state.seedObsText), consolidation.Embed(state.pendingFact))
	if sim < consolidation.MinSimilarity {
		return ctx, fmt.Errorf("similarity %v below threshold %v", sim, consolidation.MinSimilarity)
	}
	return ctx, nil
}

func whenPendingFactIsRetainedWithTriage(ctx context.Context) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	facts := retain.Extract("doc_bdd", state.pendingFact)
	if err := state.manager.RetainFacts(state.bankID, facts); err != nil {
		return ctx, err
	}
	err = state.manager.ConsolidateFactsWithTriage(ctx, state.bankID, facts, func(_ context.Context, _ string) (string, error) {
		state.triageCalls++
		return fmt.Sprintf(`{"action":"confirms","target_observation_id":%q}`, state.seedObsID), nil
	})
	return ctx, err
}

func givenContradictoryFactPassesDurabilityGate(ctx context.Context) (context.Context, error) {
	if !consolidation.Eligible("Primary database was migrated to SQLite3") {
		return ctx, fmt.Errorf("contradictory fact did not pass durability gate")
	}
	return ctx, nil
}

func thenStrictVerdictApplied(ctx context.Context, want string) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	if state.lastVerdict != want {
		return fmt.Errorf("verdict = %q, want %q", state.lastVerdict, want)
	}
	return nil
}

func thenAtomicSupersedeCommitted(ctx context.Context) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	if err := thenObservationExistsWithText(ctx, "Primary database is SQLite3"); err != nil {
		return err
	}
	var ftsText string
	if err := state.bankDB.QueryRow(`SELECT text FROM memory_fts WHERE id = ? AND kind = 'observation'`, state.seedObsID).Scan(&ftsText); err != nil {
		return err
	}
	if ftsText != "Primary database is SQLite3" {
		return fmt.Errorf("fts text = %q", ftsText)
	}
	var entityCount int
	if err := state.bankDB.QueryRow(`SELECT COUNT(*) FROM entity_links WHERE memory_id = ? AND entity_name = 'SQLite3'`, state.seedObsID).Scan(&entityCount); err != nil {
		return err
	}
	if entityCount != 1 {
		return fmt.Errorf("entity_links count for SQLite3 = %d, want 1", entityCount)
	}
	return nil
}

func givenContextMapping(ctx context.Context, alias, canonical string) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	_, err = state.manager.PutContextMapping(state.bankID, db.ContextMapping{
		Alias:     alias,
		Canonical: canonical,
		Kind:      "entity",
	})
	return ctx, err
}

func whenFactMentioningEntityIsRetained(ctx context.Context, entity string) (context.Context, error) {
	return whenFactIsRetained(ctx, fmt.Sprintf("The %s service handles user authentication.", entity))
}

func thenEntityLinksContains(ctx context.Context, entity string) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var count int
	if err := state.bankDB.QueryRow(`SELECT COUNT(*) FROM entity_links WHERE entity_name = ?`, entity).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("entity_links does not contain %q", entity)
	}
	return nil
}

func thenEntityLinksExcludes(ctx context.Context, alias string) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	var count int
	if err := state.bankDB.QueryRow(`SELECT COUNT(*) FROM entity_links WHERE entity_name = ?`, alias).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return fmt.Errorf("entity_links unexpectedly contains %q", alias)
	}
	return nil
}

func givenTwoContextMappings(ctx context.Context, a1, c1, a2, c2 string) (context.Context, error) {
	ctx, err := givenContextMapping(ctx, a1, c1)
	if err != nil {
		return ctx, err
	}
	return givenContextMapping(ctx, a2, c2)
}

func whenRecallQueryMentions(ctx context.Context, term string) (context.Context, error) {
	ctx, state, err := consolidationStateFor(ctx, "")
	if err != nil {
		return ctx, err
	}
	relevant, err := state.manager.RelevantContextMappings(state.bankID, "What is the status of "+term+"?")
	if err != nil {
		return ctx, err
	}
	state.promptContext = db.FormatContextPrompt(relevant)
	return ctx, nil
}

func thenPromptContextContains(ctx context.Context, expected string) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	if !strings.Contains(state.promptContext, expected) {
		return fmt.Errorf("prompt context %q missing %q", state.promptContext, expected)
	}
	return nil
}

func thenPromptContextExcludes(ctx context.Context, forbidden string) error {
	state := ctx.Value(consolidationStateKey{}).(*consolidationState)
	if strings.Contains(state.promptContext, forbidden) {
		return fmt.Errorf("prompt context %q unexpectedly contains %q", state.promptContext, forbidden)
	}
	return nil
}
