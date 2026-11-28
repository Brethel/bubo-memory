package db

import (
	"testing"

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
