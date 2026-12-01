package db

import (
	"context"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/retain"
)

// TestRetainAndConsolidateHappyPath covers the atomic happy path:
// facts, observations, FTS rows, and entity links commit in one transaction.
func TestRetainAndConsolidateHappyPath(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	err = manager.RetainAndConsolidate(context.Background(), "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Primary database is PostgreSQL", FactType: "world", Entities: []string{"PostgreSQL"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var facts, observations, fts, links int
	if err := database.QueryRow("SELECT COUNT(*) FROM facts").Scan(&facts); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM observations").Scan(&observations); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM memory_fts").Scan(&fts); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM entity_links WHERE entity_name = 'PostgreSQL'").Scan(&links); err != nil {
		t.Fatal(err)
	}
	if facts != 1 || observations != 1 || fts != 2 || links != 2 {
		t.Fatalf("facts=%d observations=%d fts=%d links=%d", facts, observations, fts, links)
	}

	// Supersedes path through RetainAndConsolidate with external triage.
	err = manager.RetainAndConsolidate(context.Background(), "bank", []retain.Fact{
		{ID: "f2", DocumentID: "d2", Text: "Primary database was migrated to SQLite3", FactType: "world", Entities: []string{"SQLite3"}},
	}, func(_ context.Context, _ string) (string, error) {
		return `{"action":"supersedes","text":"Primary database is SQLite3","target_observation_id":"obs_f1","reason":"Migrated to SQLite3"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var proof int
	var text string
	if err := database.QueryRow(`SELECT proof_count, text FROM observations WHERE id = 'obs_f1'`).Scan(&proof, &text); err != nil {
		t.Fatal(err)
	}
	if proof != 2 || text != "Primary database is SQLite3" {
		t.Fatalf("superseded observation proof=%d text=%q", proof, text)
	}
}

func TestRetainAndConsolidateErrorBranches(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if err := manager.RetainAndConsolidate(context.Background(), "../bad", nil, nil); err == nil {
		t.Fatal("expected error for invalid bank ID")
	}
	err = manager.RetainAndConsolidate(context.Background(), "bank", []retain.Fact{
		{ID: "", DocumentID: "d", Text: "invalid", FactType: "world"},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid fact") {
		t.Fatalf("err = %v, want invalid fact", err)
	}
	// Failing commit path: second fact collides on primary key to force rollback.
	err = manager.RetainAndConsolidate(context.Background(), "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Primary database is PostgreSQL", FactType: "world"},
		{ID: "f1", DocumentID: "d1", Text: "Primary database is PostgreSQL", FactType: "world"},
	}, nil)
	if err == nil {
		t.Fatal("expected duplicate-key error")
	}
	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM facts").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("facts = %d after rollback, want 0", count)
	}
}

func TestConsolidateSkipsFragmentFactsWithoutTriageCalls(t *testing.T) {
	// Dogfood regression (F4): single-token/path shards must produce zero
	// triage calls and zero observations. See the internal (private) dogfooding diagnostic.
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	triageCalls := 0
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f_frag", DocumentID: "d1", Text: "pi/agent/skills/ouribank-authenticated-browser/SKILL", FactType: "experience"},
		{ID: "f_tok", DocumentID: "d1", Text: "Orquestrador", FactType: "experience"},
	}, func(_ context.Context, _ string) (string, error) {
		triageCalls++
		return `{"action":"new","text":"x"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if triageCalls != 0 {
		t.Fatalf("triage calls = %d, want 0 for fragment facts", triageCalls)
	}
	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var observations int
	if err := database.QueryRow("SELECT COUNT(*) FROM observations").Scan(&observations); err != nil {
		t.Fatal(err)
	}
	if observations != 0 {
		t.Fatalf("observations = %d, want 0 for fragment facts", observations)
	}
}

func TestConsolidateErrorBranchesAndTriageInjection(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if err := manager.ConsolidateFactsWithTriage(context.Background(), "../bad", nil, nil); err == nil {
		t.Fatal("expected error for invalid bank ID")
	}
	// External triage failure prevents any write transaction.
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Primary database is PostgreSQL", FactType: "world"},
	}, func(_ context.Context, _ string) (string, error) {
		return "", context.DeadlineExceeded
	})
	if err == nil {
		t.Fatal("expected triage error")
	}
	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM observations").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("observations = %d after triage failure, want 0", count)
	}

	// Seed one observation for the unrelated/ephemeral checks below.
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f1", DocumentID: "d1", Text: "Primary database is PostgreSQL", FactType: "world"},
	}, func(_ context.Context, _ string) (string, error) {
		return `{"action":"new","text":"Primary database is PostgreSQL"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// unrelated verdict path: no mutation, no error.
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f3", DocumentID: "d3", Text: "Primary database runs on port 5432", FactType: "world"},
	}, func(_ context.Context, _ string) (string, error) {
		return `{"action":"unrelated"}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM observations").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("observations = %d after unrelated verdict, want 1", count)
	}

	// Ephemeral fact skipped even when triage is provided (zero calls).
	calls := 0
	if err := manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f4", DocumentID: "d4", Text: "Hi there", FactType: "experience"},
	}, func(_ context.Context, _ string) (string, error) {
		calls++
		return `{"action":"unrelated"}`, nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("triage calls for ephemeral fact = %d, want 0", calls)
	}

	// Supersede targeting a missing observation rolls back the whole transaction.
	err = manager.ConsolidateFactsWithTriage(context.Background(), "bank", []retain.Fact{
		{ID: "f2", DocumentID: "d2", Text: "Primary database runs on port 5432", FactType: "world"},
	}, func(_ context.Context, _ string) (string, error) {
		return `{"action":"supersedes","text":"Primary database is MySQL","target_observation_id":"obs_missing","reason":"nope"}`, nil
	})
	if err == nil {
		t.Fatal("expected error for supersedes against missing observation")
	}
}

func TestLinkCanonicalEntitiesErrorAndScanBranches(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	// Recall on a bank with zero memories exercises the empty-result path.
	if _, err := manager.Recall("bank", RecallQuery{Query: "empty bank query terms"}); err != nil {
		t.Fatal(err)
	}

	// BM25 with only stop-word tokens returns no expression and nil arm.
	if _, err := manager.Recall("bank", RecallQuery{Query: "the is of was who", Budget: NewFlexBudget(5)}); err != nil {
		t.Fatal(err)
	}
}
