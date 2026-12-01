package db

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Brethel/bubo-memory/internal/consolidation"
)

func TestReflectWithVerifiableCitations(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.CreateBank("reflect_bank", "Reflect Bank"); err != nil {
		t.Fatal(err)
	}
	database, err := manager.Open("reflect_bank")
	if err != nil {
		t.Fatal(err)
	}
	text := "User API rate limit is 100 requests per minute"
	vec := consolidation.EncodeVector(consolidation.Embed(text))
	if _, err := database.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES('obs_rate', ?, 1, ?, '[]')`, text, vec); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES('obs_rate', 'observation', ?)`, text); err != nil {
		t.Fatal(err)
	}

	resp, _, err := manager.Reflect("reflect_bank", ReflectRequest{Query: "What is my rate limit?", Budget: NewFlexBudget(5)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Text, "100 requests per minute") {
		t.Fatalf("text = %q, want rate limit statement", resp.Text)
	}
	if len(resp.BasedOn.Memories) != 1 || resp.BasedOn.Memories[0] != "obs_rate" {
		t.Fatalf("based_on.memories = %+v, want [obs_rate]", resp.BasedOn.Memories)
	}
}

func TestReflectOverConflictingObservationHistory(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.CreateBank("reflect_bank", "Reflect Bank"); err != nil {
		t.Fatal(err)
	}
	database, err := manager.Open("reflect_bank")
	if err != nil {
		t.Fatal(err)
	}
	history, _ := json.Marshal([]HistoryEntry{{
		Timestamp: "2024-03-15T10:00:00Z",
		OldText:   "Primary database is PostgreSQL",
		Reason:    "Migrated to SQLite on retain",
	}})
	text := "Primary database is SQLite"
	vec := consolidation.EncodeVector(consolidation.Embed(text))
	if _, err := database.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES('obs_db', ?, 2, ?, ?)`, text, vec, string(history)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES('obs_db', 'observation', ?)`, text); err != nil {
		t.Fatal(err)
	}

	resp, _, err := manager.Reflect("reflect_bank", ReflectRequest{Query: "Are we currently using PostgreSQL?", Budget: NewFlexBudget(5)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Text, "PostgreSQL") || !strings.Contains(resp.Text, "retired") || !strings.Contains(resp.Text, "SQLite") {
		t.Fatalf("text = %q, want clarification that PostgreSQL was retired in favor of SQLite", resp.Text)
	}
	if len(resp.BasedOn.Memories) == 0 || resp.BasedOn.Memories[0] != "obs_db" {
		t.Fatalf("based_on.memories = %+v, want [obs_db]", resp.BasedOn.Memories)
	}
}

func TestReflectNoEvidenceDoesNotFabricateCitations(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("empty_bank", "Empty Bank"); err != nil {
		t.Fatal(err)
	}

	resp, _, err := manager.Reflect("empty_bank", ReflectRequest{Query: "What is our deployment region?", Budget: NewFlexBudget(5)})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.BasedOn.Memories) != 0 {
		t.Fatalf("based_on.memories = %+v, want empty", resp.BasedOn.Memories)
	}

	if _, err := manager.PutContextMapping("empty_bank", ContextMapping{Alias: "region_alias", Canonical: "eu-west-1"}); err != nil {
		t.Fatal(err)
	}
	if _, prompt, err := manager.Reflect("empty_bank", ReflectRequest{Query: "Check region_alias", Context: "Deploy check"}); err != nil || !strings.Contains(prompt, "Deploy check") || !strings.Contains(prompt, "eu-west-1") {
		t.Fatalf("Reflect with context/mappings prompt = %q, err = %v", prompt, err)
	}

	for _, bad := range []ReflectRequest{
		{Query: ""},
		{Query: "ok", Context: strings.Repeat("c", maxReflectTextBytes+1)},
		{Query: "ok", Budget: NewFlexBudget(101)},
	} {
		if _, _, err := manager.Reflect("empty_bank", bad); err == nil {
			t.Fatalf("Reflect(%+v) unexpectedly succeeded", bad)
		}
	}
	if _, _, err := manager.Reflect("../bad", ReflectRequest{Query: "ok"}); err == nil {
		t.Fatal("expected error for invalid bank ID")
	}
}
