package db

import (
	"os"
	"path/filepath"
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
}
