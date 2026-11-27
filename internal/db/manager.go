package db

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/Brethel/bubo-memory/internal/retain"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema embed.FS

var validBankID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

var (
	ErrInvalidBankID   = errors.New("invalid bank ID")
	ErrInvalidBankName = errors.New("invalid bank name")
	ErrBankNotFound    = errors.New("bank not found")
)

type Bank struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Manager struct {
	dataDir string
	mu      sync.Mutex
	dbs     map[string]*sql.DB
}

func NewManager(dataDir string) (*Manager, error) {
	if dataDir == "" {
		return nil, fmt.Errorf("data directory cannot be empty")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	return &Manager{dataDir: dataDir, dbs: make(map[string]*sql.DB)}, nil
}

func (m *Manager) DataDir() string {
	return m.dataDir
}

func validateBankID(bankID string) error {
	if !validBankID.MatchString(bankID) {
		return fmt.Errorf("%w: %q must contain only letters, numbers, hyphens, or underscores", ErrInvalidBankID, bankID)
	}
	return nil
}

func (m *Manager) Open(bankID string) (*sql.DB, error) {
	if err := validateBankID(bankID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if database, ok := m.dbs[bankID]; ok {
		return database, nil
	}

	path := filepath.Join(m.dataDir, bankID+".db")
	database, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open bank database: %w", err)
	}
	// One connection keeps writes deterministic while separate bank files stay isolated.
	database.SetMaxOpenConns(1)

	schemaSQL, err := schema.ReadFile("schema.sql")
	if err != nil {
		database.Close()
		return nil, fmt.Errorf("read schema: %w", err)
	}
	if _, err := database.Exec(string(schemaSQL)); err != nil {
		database.Close()
		return nil, fmt.Errorf("initialize bank database: %w", err)
	}

	m.dbs[bankID] = database
	return database, nil
}

func (m *Manager) CreateBank(bankID, name string) (Bank, error) {
	if err := validateBankID(bankID); err != nil {
		return Bank{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 256 {
		return Bank{}, fmt.Errorf("%w: name must be between 1 and 256 characters", ErrInvalidBankName)
	}
	database, err := m.Open(bankID)
	if err != nil {
		return Bank{}, err
	}
	if _, err := database.Exec(`INSERT INTO meta(key, value) VALUES('name', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, name); err != nil {
		return Bank{}, fmt.Errorf("save bank metadata: %w", err)
	}
	return Bank{ID: bankID, Name: name}, nil
}

func (m *Manager) GetBank(bankID string) (Bank, error) {
	if err := validateBankID(bankID); err != nil {
		return Bank{}, err
	}
	path := filepath.Join(m.dataDir, bankID+".db")
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Bank{}, ErrBankNotFound
		}
		return Bank{}, fmt.Errorf("stat bank database: %w", err)
	}
	database, err := m.Open(bankID)
	if err != nil {
		return Bank{}, err
	}
	var name string
	if err := database.QueryRow("SELECT value FROM meta WHERE key = 'name'").Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Bank{}, ErrBankNotFound
		}
		return Bank{}, fmt.Errorf("read bank metadata: %w", err)
	}
	return Bank{ID: bankID, Name: name}, nil
}

func (m *Manager) DeleteBank(bankID string) error {
	if err := validateBankID(bankID); err != nil {
		return err
	}
	path := filepath.Join(m.dataDir, bankID+".db")

	m.mu.Lock()
	if database, ok := m.dbs[bankID]; ok {
		if err := database.Close(); err != nil {
			m.mu.Unlock()
			return fmt.Errorf("close bank database: %w", err)
		}
		delete(m.dbs, bankID)
	}
	m.mu.Unlock()

	removed := false
	for _, suffix := range []string{"", "-wal", "-shm"} {
		err := os.Remove(path + suffix)
		switch {
		case err == nil:
			removed = true
		case errors.Is(err, os.ErrNotExist):
		default:
			return fmt.Errorf("delete bank database: %w", err)
		}
	}
	if !removed {
		return ErrBankNotFound
	}
	return nil
}

func (m *Manager) RetainFacts(bankID string, facts []retain.Fact) error {
	if err := validateBankID(bankID); err != nil {
		return err
	}
	database, err := m.Open(bankID)
	if err != nil {
		return err
	}
	transaction, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin retain transaction: %w", err)
	}
	rollback := func(cause error) error {
		_ = transaction.Rollback()
		return cause
	}
	for _, fact := range facts {
		if fact.ID == "" || fact.DocumentID == "" || fact.Text == "" || (fact.FactType != "world" && fact.FactType != "experience") {
			return rollback(fmt.Errorf("invalid fact %q", fact.ID))
		}
		if _, err := transaction.Exec(`INSERT INTO facts(id, document_id, text, fact_type) VALUES(?, ?, ?, ?)`, fact.ID, fact.DocumentID, fact.Text, fact.FactType); err != nil {
			return rollback(fmt.Errorf("insert fact: %w", err))
		}
		if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'fact', ?)`, fact.ID, fact.Text); err != nil {
			return rollback(fmt.Errorf("index fact: %w", err))
		}
		for _, entity := range fact.Entities {
			if _, err := transaction.Exec(`INSERT OR IGNORE INTO entity_links(entity_name, memory_id) VALUES(?, ?)`, entity, fact.ID); err != nil {
				return rollback(fmt.Errorf("link entity: %w", err))
			}
		}
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit retained facts: %w", err)
	}
	return nil
}

func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error
	for bankID, database := range m.dbs {
		if err := database.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("close bank %q: %w", bankID, err)
		}
	}
	m.dbs = make(map[string]*sql.DB)
	return firstErr
}
