package db

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/Brethel/bubo-memory/internal/retain"
)

func TestConsolidateFactsSkipsEphemeralAndConfirmsDurable(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	facts := []retain.Fact{
		{ID: "fact-noise", DocumentID: "doc", Text: "Hi there", FactType: "experience"},
		{ID: "fact-durable", DocumentID: "doc", Text: "User prefers dark mode in all editors", FactType: "world"},
	}
	if err := manager.ConsolidateFacts("bank", facts); err != nil {
		t.Fatal(err)
	}
	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var observations, proof int
	if err := database.QueryRow("SELECT COUNT(*), COALESCE(MAX(proof_count), 0) FROM observations").Scan(&observations, &proof); err != nil {
		t.Fatal(err)
	}
	if observations != 1 || proof != 1 {
		t.Fatalf("observations=%d proof=%d", observations, proof)
	}
	if err := manager.ConsolidateFacts("bank", []retain.Fact{{ID: "fact-again", Text: facts[1].Text, FactType: "world"}}); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT proof_count FROM observations").Scan(&proof); err != nil {
		t.Fatal(err)
	}
	if proof != 2 {
		t.Fatalf("proof=%d, want 2", proof)
	}
}

func TestConsolidateFactsSimilarityCorroborationAndSupersession(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if err := manager.ConsolidateFacts("bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "User prefers dark mode in all editors", FactType: "world"},
		{ID: "f2", DocumentID: "d1", Text: "Primary database is PostgreSQL", FactType: "world", Entities: []string{"PostgreSQL"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.ConsolidateFacts("bank", []retain.Fact{
		{ID: "f3", DocumentID: "d2", Text: "User set their IDE theme to dark mode", FactType: "experience", Entities: []string{"IDE"}},
		{ID: "f4", DocumentID: "d2", Text: "Primary database was migrated to SQLite3", FactType: "world", Entities: []string{"SQLite3"}},
	}); err != nil {
		t.Fatal(err)
	}

	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var darkProof int
	if err := database.QueryRow(`SELECT proof_count FROM observations WHERE text = ?`, "User prefers dark mode in all editors").Scan(&darkProof); err != nil {
		t.Fatal(err)
	}
	if darkProof != 2 {
		t.Fatalf("dark mode proof_count = %d, want 2", darkProof)
	}

	var dbProof int
	var historyRaw string
	if err := database.QueryRow(`SELECT proof_count, history FROM observations WHERE text = ?`, "Primary database is SQLite3").Scan(&dbProof, &historyRaw); err != nil {
		t.Fatal(err)
	}
	if dbProof != 2 {
		t.Fatalf("database proof_count = %d, want 2", dbProof)
	}
	var history []HistoryEntry
	if err := json.Unmarshal([]byte(historyRaw), &history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].OldText != "Primary database is PostgreSQL" || history[0].Reason != "Migrated to SQLite3 on retain" {
		t.Fatalf("history = %+v", history)
	}
}

func TestConsolidateFactsWithTriageGateAndInvalidVerdictRollback(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if err := manager.ConsolidateFacts("bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Server port is 8080", FactType: "world"},
	}); err != nil {
		t.Fatal(err)
	}

	calls := 0
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f2", DocumentID: "d2", Text: "User said good morning", FactType: "experience"},
	}, func(_ context.Context, _ string) (string, error) {
		calls++
		return `{"action":"unrelated"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("triage calls for ephemeral fact = %d, want 0", calls)
	}

	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f3", DocumentID: "d3", Text: "Server port was migrated to 9090", FactType: "world"},
	}, func(_ context.Context, _ string) (string, error) {
		calls++
		return `{"action":"invalid_action"}`, nil
	})
	if err == nil {
		t.Fatal("expected error for invalid verdict")
	}
	if calls != 1 {
		t.Fatalf("triage calls = %d, want 1", calls)
	}
}

func TestRelevantContextMappingsFiltersUnrelatedEntries(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.PutContextMapping("bank", ContextMapping{Alias: "auth_service", Canonical: "user-svc"}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.PutContextMapping("bank", ContextMapping{Alias: "billing", Canonical: "payments"}); err != nil {
		t.Fatal(err)
	}

	relevant, err := manager.RelevantContextMappings("bank", "Check auth_service latency")
	if err != nil {
		t.Fatal(err)
	}
	prompt := FormatContextPrompt(relevant)
	if !strings.Contains(prompt, "user-svc") || strings.Contains(prompt, "billing") {
		t.Fatalf("prompt = %q", prompt)
	}
}

func TestConsolidateFactsEmitsTraceTelemetry(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	var logs bytes.Buffer
	ctx := logger.WithLogger(context.Background(), logger.NewJSON(&logs, logger.LevelTrace))
	if err := manager.ConsolidateFactsWithTriage(ctx, "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Dev server runs on port 8080", FactType: "world"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal trace log: %v (%s)", err, logs.String())
	}
	if entry["level"] != "TRACE" || entry["action"] != "new" || entry["cosine_scan_ms"] == nil || entry["prompt_tokens"] == nil {
		t.Fatalf("trace log entry = %+v", entry)
	}
}

func TestConsolidateConfirmsMissingTargetAndInjectsContextMap(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.PutContextMapping("bank", ContextMapping{Alias: "auth_service", Canonical: "user-svc"}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.PutContextMapping("bank", ContextMapping{Alias: "billing", Canonical: "payments"}); err != nil {
		t.Fatal(err)
	}

	var capturedPrompt string
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "The auth_service handles login requests", FactType: "world"},
	}, func(_ context.Context, prompt string) (string, error) {
		capturedPrompt = prompt
		return `{"action":"confirms","target_observation_id":"obs_does_not_exist"}`, nil
	})
	if err == nil {
		t.Fatal("expected error when confirms targets non-existent observation")
	}
	if !strings.Contains(capturedPrompt, "user-svc") || strings.Contains(capturedPrompt, "billing") {
		t.Fatalf("triage prompt context mapping mismatch: %q", capturedPrompt)
	}
}

func TestRetainAndConsolidateRollsBackFactsOnTriageFailure(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	err = manager.RetainAndConsolidate(context.Background(), "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Primary database runs on port 5432", FactType: "world"},
	}, func(_ context.Context, _ string) (string, error) {
		return `{"action":"bogus"}`, nil
	})
	if err == nil {
		t.Fatal("expected triage validation error")
	}
	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var factCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM facts`).Scan(&factCount); err != nil {
		t.Fatal(err)
	}
	if factCount != 0 {
		t.Fatalf("facts count = %d after consolidation failure, want 0", factCount)
	}
}
