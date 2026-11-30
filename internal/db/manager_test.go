package db

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCreatesIsolatedWALBank(t *testing.T) {
	dataDir := t.TempDir()
	manager, err := NewManager(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	database, err := manager.Open("project_alpha")
	if err != nil {
		t.Fatal(err)
	}

	var journalMode string
	if err := database.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal mode = %q, want wal", journalMode)
	}
	info, err := os.Stat(filepath.Join(dataDir, "project_alpha.db"))
	if err != nil {
		t.Fatalf("bank database missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("bank database permissions = %04o, want 0600", info.Mode().Perm())
	}
}

func TestOpenRejectsPathTraversal(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.Open("../../etc/passwd"); err == nil {
		t.Fatal("expected invalid bank ID error")
	}

	// Second Open on the same bank returns the pooled connection.
	if db1, err := manager.Open("project_alpha"); err != nil {
		t.Fatal(err)
	} else if db2, err := manager.Open("project_alpha"); err != nil || db1 != db2 {
		t.Fatalf("pooled Open mismatch: %v vs %v (%v)", db1, db2, err)
	}
}

// TestListContextMappingsEmptyAndNoteAndScanBranches covers the empty-list
// return and scan/error paths of the context-map CRUD.
func TestListContextMappingsEmptyAndNoteAndScanBranches(t *testing.T) {
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()

	if _, err := manager.ListContextMappings("../bad"); err == nil {
		t.Fatal("expected error for invalid bank ID")
	}
	mappings, err := manager.ListContextMappings("empty_bank")
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings) != 0 {
		t.Fatalf("mappings = %+v, want empty", mappings)
	}

	if _, err := manager.PutContextMapping("ctx_bank", ContextMapping{Alias: "alias_one", Canonical: "canonical_one", Kind: "term", Note: "A glossary note"}); err != nil {
		t.Fatal(err)
	}
	mappings, err = manager.ListContextMappings("ctx_bank")
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings) != 1 || mappings[0].Alias != "alias_one" || mappings[0].Kind != "term" || mappings[0].Note != "A glossary note" || mappings[0].UpdatedAt == "" {
		t.Fatalf("mappings = %+v", mappings)
	}

	// Empty kind defaults to entity on upsert.
	stored, err := manager.PutContextMapping("ctx_bank", ContextMapping{Alias: "alias_two", Canonical: "canonical_two"})
	if err != nil || stored.Kind != "entity" {
		t.Fatalf("stored = %+v, err = %v", stored, err)
	}
	if _, err := manager.RelevantContextMappings("../bad"); err == nil {
		t.Fatal("expected error for invalid bank ID in RelevantContextMappings")
	}
}

func TestManagerLifecycleAndContextValidationBranches(t *testing.T) {
	if _, err := NewManager(""); err == nil {
		t.Fatal("expected error for empty data directory")
	}
	dir := t.TempDir()
	manager, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if manager.DataDir() != dir {
		t.Fatalf("DataDir = %q, want %q", manager.DataDir(), dir)
	}

	if _, err := manager.CreateBank("../bad", "Name"); !errors.Is(err, ErrInvalidBankID) {
		t.Fatalf("CreateBank invalid ID err = %v", err)
	}
	if _, err := manager.CreateBank("valid", "   "); !errors.Is(err, ErrInvalidBankName) {
		t.Fatalf("CreateBank empty name err = %v", err)
	}
	if _, err := manager.GetBank("../bad"); !errors.Is(err, ErrInvalidBankID) {
		t.Fatalf("GetBank invalid ID err = %v", err)
	}
	if _, err := manager.GetBank("missing"); !errors.Is(err, ErrBankNotFound) {
		t.Fatalf("GetBank missing err = %v", err)
	}
	if err := manager.DeleteBank("../bad"); !errors.Is(err, ErrInvalidBankID) {
		t.Fatalf("DeleteBank invalid ID err = %v", err)
	}
	if err := manager.DeleteBank("missing"); !errors.Is(err, ErrBankNotFound) {
		t.Fatalf("DeleteBank missing err = %v", err)
	}

	if _, err := manager.CreateBank("b1", "Bank 1"); err != nil {
		t.Fatal(err)
	}
	if bank, err := manager.GetBank("b1"); err != nil || bank.Name != "Bank 1" {
		t.Fatalf("GetBank(b1) = %+v, %v", bank, err)
	}
	if status, err := manager.BankStatus("b1"); err != nil || !status.Available || status.Name != "Bank 1" {
		t.Fatalf("BankStatus(b1) = %+v, %v", status, err)
	}
	if _, err := manager.BankStatus("missing"); !errors.Is(err, ErrBankNotFound) {
		t.Fatalf("BankStatus(missing) err = %v", err)
	}
	if err := manager.DeleteBank("b1"); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []ContextMapping{
		{Alias: "", Canonical: "ok"},
		{Alias: "ok", Canonical: "ok", Kind: "invalid"},
		{Alias: "ok", Canonical: "ok", Note: strings.Repeat("x", maxContextNoteBytes+1)},
	} {
		if _, err := manager.PutContextMapping("b2", bad); !errors.Is(err, ErrInvalidContextMap) {
			t.Fatalf("PutContextMapping(%+v) err = %v, want ErrInvalidContextMap", bad, err)
		}
	}
}
