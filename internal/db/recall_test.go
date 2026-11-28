package db

import (
	"testing"

	"github.com/Brethel/bubo-memory/internal/retain"
)

func seedSearchBank(t *testing.T, manager *Manager) {
	t.Helper()
	if _, err := manager.CreateBank("search_bank", "Search Bank"); err != nil {
		t.Fatal(err)
	}
	facts := []retain.Fact{
		{ID: "mem_1", DocumentID: "doc_1", Text: "Project Bubo was started in March 2024", FactType: "world", Entities: []string{"Bubo"}},
		{ID: "mem_2", DocumentID: "doc_2", Text: "The mechanical owl Bubo was forged by Hephaestus", FactType: "world", Entities: []string{"Bubo", "Heph"}},
		{ID: "mem_3", DocumentID: "doc_3", Text: "Athens is the historical capital of Greece", FactType: "world", Entities: []string{"Athens"}},
		{ID: "mem_4", DocumentID: "doc_4", Text: "Hephaestus is the Greek god of metallurgy and craftsmen", FactType: "world", Entities: []string{"Heph"}},
	}
	if err := manager.RetainFacts("search_bank", facts); err != nil {
		t.Fatal(err)
	}
}

func TestRecallBM25ExactKeywordSearch(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	seedSearchBank(t, manager)

	results, err := manager.Recall("search_bank", RecallQuery{Query: "capital of Greece", Budget: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 || results[0].ID != "mem_3" {
		t.Fatalf("results = %+v, want mem_3 ranked #1", results)
	}
}

func TestRecallDenseSemanticSearch(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	seedSearchBank(t, manager)

	results, err := manager.Recall("search_bank", RecallQuery{Query: "mythological automated bird creator", Budget: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) < 1 || (results[0].ID != "mem_2" && (len(results) < 2 || results[1].ID != "mem_2")) {
		t.Fatalf("results = %+v, want mem_2 in top 2", results)
	}
}

func TestRecallGraphCoOccurrenceExpansion(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	seedSearchBank(t, manager)

	results, err := manager.Recall("search_bank", RecallQuery{Query: "Who forged the owl?", Budget: 5})
	if err != nil {
		t.Fatal(err)
	}
	foundMem4 := false
	for _, r := range results {
		if r.ID == "mem_4" {
			foundMem4 = true
			break
		}
	}
	if !foundMem4 {
		t.Fatalf("results = %+v, want mem_4 pulled in via graph expansion", results)
	}
}
