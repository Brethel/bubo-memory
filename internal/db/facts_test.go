package db

import (
	"testing"

	"github.com/Brethel/bubo-memory/internal/retain"
)

func TestRetainFactsAtomicallyIndexesFactsAndEntities(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("dev_bank", "Dev"); err != nil {
		t.Fatal(err)
	}

	facts := []retain.Fact{{
		ID: "fact-1", DocumentID: "doc-1", FactType: "experience", Text: "User spoke with Bob today", Entities: []string{"Bob"},
	}}
	if err := manager.RetainFacts("dev_bank", facts); err != nil {
		t.Fatal(err)
	}

	database, err := manager.Open("dev_bank")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM facts WHERE id = 'fact-1'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("facts count = %d, want 1", count)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM memory_fts WHERE id = 'fact-1'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("FTS count = %d, want 1", count)
	}
	if err := database.QueryRow("SELECT COUNT(*) FROM entity_links WHERE entity_name = 'Bob' AND memory_id = 'fact-1'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("entity link count = %d, want 1", count)
	}
}

func TestRetainFactsRollsBackOnInvalidFact(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("dev_bank", "Dev"); err != nil {
		t.Fatal(err)
	}

	err = manager.RetainFacts("dev_bank", []retain.Fact{
		{ID: "fact-1", DocumentID: "doc-1", FactType: "experience", Text: "valid"},
		{ID: "fact-2", DocumentID: "doc-1", FactType: "invalid", Text: "should rollback"},
	})
	if err == nil {
		t.Fatal("expected invalid fact type error")
	}
	database, err := manager.Open("dev_bank")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM facts").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("facts count = %d after rollback, want 0", count)
	}
}
