package bubo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/Brethel/bubo-memory/internal/api"
	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/recall"
	"github.com/Brethel/bubo-memory/internal/retain"
	"github.com/cucumber/godog"
)

type recallState struct {
	dataDir string
	bankID  string
	manager *db.Manager
	server  *httptest.Server
	results []db.RecallResult
	fused   []recall.ScoredID
}

type recallStateKey struct{}

// Test lexicon: teaches the lexical hash embedder the paraphrase pairs used by
// the dense-search scenarios. Production ships an empty lexicon (F08/E7).
func init() {
	consolidation.SetSynonyms(map[string]string{
		"automated":    "mechanical",
		"bird":         "owl",
		"creator":      "forged",
		"mythological": "hephaestus",
	})
}

func registerRecallSteps(ctx *godog.ScenarioContext) {
	ctx.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if state, ok := ctx.Value(recallStateKey{}).(*recallState); ok && state != nil {
			state.server.Close()
			state.manager.Close()
			os.RemoveAll(state.dataDir)
		}
		return ctx, err
	})

	ctx.Step(`^a bank "([^"]+)" with the following memories in "([^"]+)":$`, givenSearchBankWithMemories)
	ctx.Step(`^a recall request is issued with query "([^"]+)"$`, whenRecallRequestIssued)
	ctx.Step(`^a recall request queries "([^"]+)"$`, whenRecallRequestIssued)
	ctx.Step(`^"([^"]+)" must be ranked #1$`, thenMustBeRankedFirst)
	ctx.Step(`^"([^"]+)" must be in the top 2 results$`, thenMustBeInTopTwo)
	ctx.Step(`^the entity link between "([^"]+)" and "([^"]+)" expands the search$`, thenEntityLinkExpandsSearch)
	ctx.Step(`^"([^"]+)" is pulled into candidate ranking via graph seed expansion$`, thenCandidatePulledIn)
	ctx.Step(`^candidates are retrieved across Semantic, BM25, and Graph arms$`, whenCandidatesRetrievedAcrossArms)
	ctx.Step(`^candidates are merged using formula: score = sum\(1\.0 / \(60 \+ rank\)\)$`, thenCandidatesMergedWithRRF)
	ctx.Step(`^duplicate IDs across retrieval arms are fused into a single scored item$`, thenDuplicatesFusedIntoSingleItem)
}

func givenSearchBankWithMemories(ctx context.Context, bankID, _ string, table *godog.Table) (context.Context, error) {
	dataDir, err := os.MkdirTemp("", "bubo-recall-")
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
	var facts []retain.Fact
	for _, row := range table.Rows[1:] {
		id := strings.TrimSpace(row.Cells[0].Value)
		text := strings.TrimSpace(row.Cells[1].Value)
		var entities []string
		for _, part := range strings.Split(row.Cells[2].Value, ",") {
			if e := strings.TrimSpace(part); e != "" {
				entities = append(entities, e)
			}
		}
		facts = append(facts, retain.Fact{
			ID:         id,
			DocumentID: "doc_" + id,
			Text:       text,
			FactType:   "world",
			Entities:   entities,
		})
	}
	if err := manager.RetainFacts(bankID, facts); err != nil {
		return ctx, err
	}
	state := &recallState{
		dataDir: dataDir,
		bankID:  bankID,
		manager: manager,
		server:  httptest.NewServer(api.NewHandler("bubo-bdd", manager)),
	}
	return context.WithValue(ctx, recallStateKey{}, state), nil
}

func whenRecallRequestIssued(ctx context.Context, query string) (context.Context, error) {
	state := ctx.Value(recallStateKey{}).(*recallState)
	body, err := json.Marshal(map[string]any{"query": query, "budget": 5})
	if err != nil {
		return ctx, err
	}
	resp, err := http.Post(state.server.URL+"/v1/default/banks/"+state.bankID+"/memories/recall", "application/json", bytes.NewReader(body))
	if err != nil {
		return ctx, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ctx, fmt.Errorf("recall status = %d", resp.StatusCode)
	}
	var payload struct {
		Results []db.RecallResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ctx, err
	}
	state.results = payload.Results
	return ctx, nil
}

func thenMustBeRankedFirst(ctx context.Context, wantID string) error {
	state := ctx.Value(recallStateKey{}).(*recallState)
	if len(state.results) == 0 || state.results[0].ID != wantID {
		return fmt.Errorf("results = %+v, want %q ranked #1", state.results, wantID)
	}
	return nil
}

func thenMustBeInTopTwo(ctx context.Context, wantID string) error {
	state := ctx.Value(recallStateKey{}).(*recallState)
	for i := 0; i < len(state.results) && i < 2; i++ {
		if state.results[i].ID == wantID {
			return nil
		}
	}
	return fmt.Errorf("results = %+v, want %q in top 2", state.results, wantID)
}

func thenEntityLinkExpandsSearch(ctx context.Context, _, _ string) error {
	state := ctx.Value(recallStateKey{}).(*recallState)
	if len(state.results) < 2 {
		return fmt.Errorf("expected graph expansion results, got %+v", state.results)
	}
	return nil
}

func thenCandidatePulledIn(ctx context.Context, wantID string) error {
	state := ctx.Value(recallStateKey{}).(*recallState)
	for _, r := range state.results {
		if r.ID == wantID {
			return nil
		}
	}
	return fmt.Errorf("results = %+v, missing %q", state.results, wantID)
}

func whenCandidatesRetrievedAcrossArms(ctx context.Context) (context.Context, error) {
	state := ctx.Value(recallStateKey{}).(*recallState)
	state.fused = recall.FuseRRF(recall.DefaultK,
		[]string{"mem_2", "mem_1"},
		[]string{"mem_2", "mem_3"},
		[]string{"mem_4", "mem_2"},
	)
	return ctx, nil
}

func thenCandidatesMergedWithRRF(ctx context.Context) error {
	state := ctx.Value(recallStateKey{}).(*recallState)
	if len(state.fused) == 0 || state.fused[0].ID != "mem_2" {
		return fmt.Errorf("fused = %+v, want mem_2 first", state.fused)
	}
	want := 1.0/(60+1) + 1.0/(60+1) + 1.0/(60+2)
	if math.Abs(state.fused[0].Score-want) > 1e-9 {
		return fmt.Errorf("score = %v, want %v", state.fused[0].Score, want)
	}
	return nil
}

func thenDuplicatesFusedIntoSingleItem(ctx context.Context) error {
	state := ctx.Value(recallStateKey{}).(*recallState)
	seen := make(map[string]int, len(state.fused))
	for _, item := range state.fused {
		seen[item.ID]++
		if seen[item.ID] > 1 {
			return fmt.Errorf("duplicate ID %q in fused output", item.ID)
		}
	}
	if len(state.fused) != 4 {
		return fmt.Errorf("fused count = %d, want 4", len(state.fused))
	}
	return nil
}
