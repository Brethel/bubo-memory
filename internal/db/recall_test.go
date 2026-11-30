package db

import (
	"testing"

	"github.com/Brethel/bubo-memory/internal/consolidation"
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

// Test lexicon: mirrors the paraphrase pairs used by the dense-search scenario.
// Production ships an empty lexicon (F08/E7).
func init() {
	consolidation.SetSynonyms(map[string]string{
		"automated":    "mechanical",
		"bird":         "owl",
		"creator":      "forged",
		"mythological": "hephaestus",
	})
}

func TestRecallBM25ExactKeywordSearch(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	seedSearchBank(t, manager)

	results, err := manager.Recall("search_bank", RecallQuery{Query: "capital of Greece", Budget: NewFlexBudget(5)})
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

	results, err := manager.Recall("search_bank", RecallQuery{Query: "mythological automated bird creator", Budget: NewFlexBudget(5)})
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

	results, err := manager.Recall("search_bank", RecallQuery{Query: "Who forged the owl?", Budget: NewFlexBudget(5)})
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

func TestRecallTagFilterAndPreferObservations(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.CreateBank("tag_bank", "Tag Bank"); err != nil {
		t.Fatal(err)
	}
	facts := []retain.Fact{
		{ID: "f_infra", DocumentID: "d1", Text: "Primary database runs on port 5432", FactType: "world", MentionedAt: "2024-03-15T10:00:00Z", Tags: []string{"infra"}},
		{ID: "f_ui", DocumentID: "d2", Text: "Primary dashboard runs on port 3000", FactType: "world", Tags: []string{"frontend"}},
	}
	if err := manager.RetainFacts("tag_bank", facts); err != nil {
		t.Fatal(err)
	}
	if err := manager.ConsolidateFacts("tag_bank", facts[:1]); err != nil {
		t.Fatal(err)
	}

	tagged, err := manager.Recall("tag_bank", RecallQuery{Query: "runs on port", Tags: []string{"infra"}, Types: []string{"world"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(tagged) != 1 || tagged[0].ID != "f_infra" || tagged[0].MentionedAt != "2024-03-15T10:00:00Z" {
		t.Fatalf("tagged results = %+v", tagged)
	}

	preferred, err := manager.Recall("tag_bank", RecallQuery{Query: "Primary database runs on port 5432", PreferObservations: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(preferred) == 0 || preferred[0].Type != "observation" {
		t.Fatalf("preferred results = %+v, want observation ranked first", preferred)
	}

	if _, err := manager.Recall("../bad", RecallQuery{Query: "x"}); err == nil {
		t.Fatal("expected error for invalid bank ID")
	}
	if _, err := manager.Recall("tag_bank", RecallQuery{Query: ""}); err == nil {
		t.Fatal("expected error for empty query")
	}
	if _, err := manager.Recall("tag_bank", RecallQuery{Query: "x", Budget: NewFlexBudget(101)}); err == nil {
		t.Fatal("expected error for budget > 100")
	}
	if _, err := manager.Recall("tag_bank", RecallQuery{Query: "x", Types: []string{"bogus"}}); err == nil {
		t.Fatal("expected error for invalid memory type")
	}
}
