package db

import (
	"errors"
	"testing"

	"github.com/Brethel/bubo-memory/internal/retain"
)

func TestContextMappingCRUDAndValidation(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	stored, err := manager.PutContextMapping("bank", ContextMapping{Alias: "auth_service", Canonical: "user-svc", Note: "authentication service"})
	if err != nil {
		t.Fatal(err)
	}
	if stored.Kind != "entity" {
		t.Fatalf("kind = %q, want entity", stored.Kind)
	}

	mappings, err := manager.ListContextMappings("bank")
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings) != 1 || mappings[0].Canonical != "user-svc" {
		t.Fatalf("mappings = %#v", mappings)
	}

	if _, err := manager.PutContextMapping("bank", ContextMapping{Alias: "bad", Canonical: "x", Note: "permission rule"}); !errors.Is(err, ErrInvalidContextMap) {
		t.Fatalf("error = %v, want ErrInvalidContextMap", err)
	}
}

func TestRetainFactsNormalizesContextAliases(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.PutContextMapping("bank", ContextMapping{Alias: "auth_service", Canonical: "user-svc"}); err != nil {
		t.Fatal(err)
	}
	fact := retain.Fact{ID: "fact-1", DocumentID: "doc-1", Text: "auth_service owns login", FactType: "world", Entities: []string{"auth_service"}}
	if err := manager.RetainFacts("bank", []retain.Fact{fact}); err != nil {
		t.Fatal(err)
	}

	database, err := manager.Open("bank")
	if err != nil {
		t.Fatal(err)
	}
	var entity string
	if err := database.QueryRow("SELECT entity_name FROM entity_links WHERE memory_id = ?", fact.ID).Scan(&entity); err != nil {
		t.Fatal(err)
	}
	if entity != "user-svc" {
		t.Fatalf("entity = %q, want user-svc", entity)
	}
}
