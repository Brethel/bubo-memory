package db

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/retain"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema embed.FS

// WHY: The Hindsight default bank template is "coding-agent::{gitProject}".
// Colons are legal in bank IDs and escaped in the filename so the ID round-trips
// while the filesystem path stays portable.
var validBankID = regexp.MustCompile(`^[a-zA-Z0-9:_-]+$`)

// bankFileName escapes characters that are unsafe or awkward in filenames
// while keeping the mapping deterministic and collision-free.
func bankFileName(bankID string) string {
	const hexEscape = "%"
	escaped := strings.ReplaceAll(bankID, "%", "%25")
	escaped = strings.ReplaceAll(escaped, ":", "__")
	return escaped + ".db"
}

const (
	bankDirPerm          = 0o700
	bankFilePerm         = 0o600
	maxBankNameLen       = 256
	maxContextNoteBytes  = 1024
	defaultContextKind   = "entity"
	contextKindTerm      = "term"
	contextKindSystem    = "system"
	factTypeWorld        = "world"
	factTypeExperience   = "experience"
	emptyFactMetadataStr = "{}"
)

var (
	ErrInvalidBankID     = errors.New("invalid bank ID")
	ErrInvalidBankName   = errors.New("invalid bank name")
	ErrBankNotFound      = errors.New("bank not found")
	ErrInvalidContextMap = errors.New("invalid context mapping")
)

type ContextMapping struct {
	Alias     string `json:"alias"`
	Canonical string `json:"canonical"`
	Kind      string `json:"kind"`
	Note      string `json:"note"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

var validContextTerm = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)

type Bank struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Mission     string `json:"mission,omitempty"`
	Disposition string `json:"disposition,omitempty"`
}

// BankProfileResponse mirrors the Hindsight spec shape {bank_id, name,
// disposition, mission} returned by bank GET/PUT/PATCH (GAPS #15).
type BankProfileResponse struct {
	BankID      string `json:"bank_id"`
	Name        string `json:"name"`
	Disposition string `json:"disposition"`
	Mission     string `json:"mission"`
}

func (b Bank) Profile() BankProfileResponse {
	return BankProfileResponse{BankID: b.ID, Name: b.Name, Disposition: b.Disposition, Mission: b.Mission}
}

type BankStatus struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Available            bool   `json:"available"`
	FactsCount           int    `json:"facts_count"`
	ObservationsCount    int    `json:"observations_count"`
	ContextMappingsCount int    `json:"context_mappings_count"`
}

// WHY: Manager focuses on SQLite file lifecycle, context_map CRUD, and fact
// persistence; consolidation, recall, and reflect live in dedicated files.
type Manager struct {
	dataDir string
	mu      sync.Mutex
	dbs     map[string]*sql.DB
}

func NewManager(dataDir string) (*Manager, error) {
	if dataDir == "" {
		return nil, fmt.Errorf("data directory cannot be empty")
	}
	if err := os.MkdirAll(dataDir, bankDirPerm); err != nil {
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

	path := filepath.Join(m.dataDir, bankFileName(bankID))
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
	if err := os.Chmod(path, bankFilePerm); err != nil {
		database.Close()
		return nil, fmt.Errorf("set bank database permissions: %w", err)
	}

	m.dbs[bankID] = database
	return database, nil
}

func (m *Manager) CreateBank(bankID, name string) (Bank, error) {
	return m.UpsertBank(bankID, name, "", "")
}

// UpsertBank creates or updates a bank profile. Empty fields keep existing
// values; defaults fill disposition for new banks (GAPS #15).
func (m *Manager) UpsertBank(bankID, name, mission, disposition string) (Bank, error) {
	if err := validateBankID(bankID); err != nil {
		return Bank{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxBankNameLen {
		return Bank{}, fmt.Errorf("%w: name must be between 1 and %d characters", ErrInvalidBankName, maxBankNameLen)
	}
	mission = strings.TrimSpace(mission)
	disposition = strings.TrimSpace(disposition)
	if len(mission) > maxBankNameLen || len(disposition) > maxBankNameLen {
		return Bank{}, fmt.Errorf("%w: mission/disposition must be at most %d characters", ErrInvalidBankName, maxBankNameLen)
	}
	database, err := m.Open(bankID)
	if err != nil {
		return Bank{}, err
	}
	_, _ = database.Exec(`INSERT INTO meta(key, value) VALUES('bank_id', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, bankID)
	if _, err := database.Exec(`INSERT INTO meta(key, value) VALUES('name', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, name); err != nil {
		return Bank{}, fmt.Errorf("save bank metadata: %w", err)
	}
	setMeta := func(key, value string) error {
		if value == "" {
			return nil
		}
		if _, err := database.Exec(`INSERT INTO meta(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
			return err
		}
		return nil
	}
	if err := setMeta("mission", mission); err != nil {
		return Bank{}, fmt.Errorf("save bank mission: %w", err)
	}
	if disposition != "" {
		if err := setMeta("disposition", disposition); err != nil {
			return Bank{}, fmt.Errorf("save bank disposition: %w", err)
		}
	} else if _, err := database.Exec(`INSERT OR IGNORE INTO meta(key, value) VALUES('disposition', 'balanced')`); err != nil {
		return Bank{}, fmt.Errorf("save bank disposition: %w", err)
	}
	return Bank{ID: bankID, Name: name, Mission: mission, Disposition: disposition}, nil
}

type Document struct {
	ID   string   `json:"id"`
	Tags []string `json:"tags,omitempty"`
}

func (m *Manager) ListDocuments(bankID string, limit, offset int, query string, tags []string, tagsMatch string) ([]Document, int, error) {
	database, err := m.Open(bankID)
	if err != nil {
		return nil, 0, err
	}
	where := []string{"document_id IS NOT NULL", "document_id != ''"}
	args := []any{}
	if query != "" {
		where = append(where, "LOWER(text) LIKE LOWER(?)")
		args = append(args, "%"+query+"%")
	}
	if len(tags) > 0 {
		clauses := make([]string, 0, len(tags))
		for _, tag := range tags {
			clauses = append(clauses, "EXISTS (SELECT 1 FROM facts tf, json_each(json_extract(tf.metadata, '$.tags')) jt WHERE tf.document_id = facts.document_id AND jt.value = ?)")
			args = append(args, tag)
		}
		joiner := " OR "
		if tagsMatch == "all" {
			joiner = " AND "
		}
		where = append(where, "("+strings.Join(clauses, joiner)+")")
	}
	base := " FROM facts WHERE " + strings.Join(where, " AND ")
	var total int
	if err := database.QueryRow("SELECT COUNT(DISTINCT document_id)"+base, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	pageArgs := append(append([]any{}, args...), limit, offset)
	rows, err := database.Query("SELECT DISTINCT document_id"+base+" ORDER BY document_id LIMIT ? OFFSET ?", pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	items := make([]Document, 0, len(ids))
	for _, id := range ids {
		var metadata string
		_ = database.QueryRow(`SELECT metadata FROM facts WHERE document_id = ? ORDER BY id LIMIT 1`, id).Scan(&metadata)
		var meta struct {
			Tags []string `json:"tags"`
		}
		_ = json.Unmarshal([]byte(metadata), &meta)
		items = append(items, Document{ID: id, Tags: meta.Tags})
	}
	return items, total, nil
}

func (m *Manager) ListBanks() ([]Bank, error) {
	entries, err := os.ReadDir(m.dataDir)
	if err != nil {
		return nil, fmt.Errorf("list bank directory: %w", err)
	}
	banks := make([]Bank, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".db")
		database, err := m.Open(id)
		if err != nil {
			continue
		}
		var bankID, name string
		_ = database.QueryRow("SELECT value FROM meta WHERE key = 'bank_id'").Scan(&bankID)
		if bankID == "" {
			bankID = id
		}
		if err := database.QueryRow("SELECT value FROM meta WHERE key = 'name'").Scan(&name); err != nil {
			continue
		}
		banks = append(banks, Bank{ID: bankID, Name: name})
	}
	return banks, nil
}

func (m *Manager) GetBank(bankID string) (Bank, error) {
	if err := validateBankID(bankID); err != nil {
		return Bank{}, err
	}
	path := filepath.Join(m.dataDir, bankFileName(bankID))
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
	var name, mission, disposition string
	if err := database.QueryRow("SELECT value FROM meta WHERE key = 'name'").Scan(&name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Bank{}, ErrBankNotFound
		}
		return Bank{}, fmt.Errorf("read bank metadata: %w", err)
	}
	_ = database.QueryRow("SELECT value FROM meta WHERE key = 'mission'").Scan(&mission)
	_ = database.QueryRow("SELECT value FROM meta WHERE key = 'disposition'").Scan(&disposition)
	if _, err := database.Exec(`INSERT INTO meta(key, value) VALUES('bank_id', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, bankID); err != nil {
		return Bank{}, fmt.Errorf("save bank ID metadata: %w", err)
	}
	return Bank{ID: bankID, Name: name, Mission: mission, Disposition: disposition}, nil
}

// WHY: Provide a single read-only status/diagnostics check for a bank without
// auto-creating missing databases or exposing raw SQL.
func (m *Manager) BankStatus(bankID string) (BankStatus, error) {
	bank, err := m.GetBank(bankID)
	if err != nil {
		return BankStatus{}, err
	}
	database, err := m.Open(bankID)
	if err != nil {
		return BankStatus{}, err
	}
	status := BankStatus{ID: bank.ID, Name: bank.Name, Available: true}
	if err := database.QueryRow(`SELECT
		(SELECT COUNT(*) FROM facts),
		(SELECT COUNT(*) FROM observations),
		(SELECT COUNT(*) FROM context_map)`).Scan(
		&status.FactsCount,
		&status.ObservationsCount,
		&status.ContextMappingsCount,
	); err != nil {
		return BankStatus{}, fmt.Errorf("read bank status counts: %w", err)
	}
	return status, nil
}

func (m *Manager) DeleteBank(bankID string) error {
	if err := validateBankID(bankID); err != nil {
		return err
	}
	path := filepath.Join(m.dataDir, bankFileName(bankID))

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

func validateContextMapping(mapping ContextMapping) error {
	mapping.Alias = strings.TrimSpace(mapping.Alias)
	mapping.Canonical = strings.TrimSpace(mapping.Canonical)
	mapping.Kind = strings.TrimSpace(mapping.Kind)
	mapping.Note = strings.TrimSpace(mapping.Note)
	if !validContextTerm.MatchString(mapping.Alias) || !validContextTerm.MatchString(mapping.Canonical) {
		return fmt.Errorf("%w: alias and canonical must use letters, numbers, _, ., :, or -", ErrInvalidContextMap)
	}
	if mapping.Kind == "" {
		mapping.Kind = defaultContextKind
	}
	if mapping.Kind != defaultContextKind && mapping.Kind != contextKindTerm && mapping.Kind != contextKindSystem {
		return fmt.Errorf("%w: kind must be entity, term, or system", ErrInvalidContextMap)
	}
	if len(mapping.Note) > maxContextNoteBytes {
		return fmt.Errorf("%w: note exceeds %d bytes", ErrInvalidContextMap, maxContextNoteBytes)
	}
	lower := strings.ToLower(mapping.Note)
	for _, forbidden := range []string{"policy", "permission", "state machine", "action trigger", "execute"} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("%w: mapping must remain descriptive", ErrInvalidContextMap)
		}
	}
	return nil
}

func (m *Manager) ListContextMappings(bankID string) ([]ContextMapping, error) {
	if err := validateBankID(bankID); err != nil {
		return nil, err
	}
	database, err := m.Open(bankID)
	if err != nil {
		return nil, err
	}
	rows, err := database.Query(`SELECT alias, canonical, kind, note, updated_at FROM context_map ORDER BY alias`)
	if err != nil {
		return nil, fmt.Errorf("list context mappings: %w", err)
	}
	defer rows.Close()
	var mappings []ContextMapping
	for rows.Next() {
		var mapping ContextMapping
		if err := rows.Scan(&mapping.Alias, &mapping.Canonical, &mapping.Kind, &mapping.Note, &mapping.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan context mapping: %w", err)
		}
		mappings = append(mappings, mapping)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read context mappings: %w", err)
	}
	return mappings, nil
}

func (m *Manager) PutContextMapping(bankID string, mapping ContextMapping) (ContextMapping, error) {
	if err := validateBankID(bankID); err != nil {
		return ContextMapping{}, err
	}
	mapping.Alias, mapping.Canonical, mapping.Kind, mapping.Note = strings.TrimSpace(mapping.Alias), strings.TrimSpace(mapping.Canonical), strings.TrimSpace(mapping.Kind), strings.TrimSpace(mapping.Note)
	if err := validateContextMapping(mapping); err != nil {
		return ContextMapping{}, err
	}
	if mapping.Kind == "" {
		mapping.Kind = defaultContextKind
	}
	database, err := m.Open(bankID)
	if err != nil {
		return ContextMapping{}, err
	}
	if _, err := database.Exec(`INSERT INTO context_map(alias, canonical, kind, note, updated_at) VALUES(?, ?, ?, ?, CURRENT_TIMESTAMP) ON CONFLICT(alias) DO UPDATE SET canonical=excluded.canonical, kind=excluded.kind, note=excluded.note, updated_at=CURRENT_TIMESTAMP`, mapping.Alias, mapping.Canonical, mapping.Kind, mapping.Note); err != nil {
		return ContextMapping{}, fmt.Errorf("save context mapping: %w", err)
	}
	return mapping, nil
}

func (m *Manager) RelevantContextMappings(bankID string, texts ...string) ([]ContextMapping, error) {
	all, err := m.ListContextMappings(bankID)
	if err != nil {
		return nil, err
	}
	combined := strings.ToLower(strings.Join(texts, "\n"))
	var relevant []ContextMapping
	for _, mapping := range all {
		if strings.Contains(combined, strings.ToLower(mapping.Alias)) || strings.Contains(combined, strings.ToLower(mapping.Canonical)) {
			relevant = append(relevant, mapping)
		}
	}
	return relevant, nil
}

func FormatContextPrompt(mappings []ContextMapping) string {
	if len(mappings) == 0 {
		return ""
	}
	var b strings.Builder
	for _, m := range mappings {
		fmt.Fprintf(&b, "- %s -> %s (%s)\n", m.Alias, m.Canonical, m.Kind)
	}
	return strings.TrimSpace(b.String())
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
	if err := insertRetainedFactsTx(transaction, facts); err != nil {
		_ = transaction.Rollback()
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit retained facts: %w", err)
	}
	return nil
}

func validateRetainedFact(fact retain.Fact) error {
	if fact.ID == "" || fact.DocumentID == "" || fact.Text == "" || (fact.FactType != factTypeWorld && fact.FactType != factTypeExperience) {
		return fmt.Errorf("invalid fact %q", fact.ID)
	}
	return nil
}

func insertRetainedFactsTx(transaction *sql.Tx, facts []retain.Fact) error {
	replacedDocs := make(map[string]bool)
	for _, fact := range facts {
		if err := validateRetainedFact(fact); err != nil {
			return err
		}
		// WHY: Hindsight re-sends full session transcripts under the same
		// document_id and expects document upsert unless update_mode="append"
		// (GAPS #6). Delete prior facts for each replaced document_id once per tx.
		if fact.ReplaceDocument && !replacedDocs[fact.DocumentID] {
			replacedDocs[fact.DocumentID] = true
			if _, err := transaction.Exec(`DELETE FROM memory_fts WHERE kind = 'fact' AND id IN (SELECT id FROM facts WHERE document_id = ?)`, fact.DocumentID); err != nil {
				return fmt.Errorf("replace document fts: %w", err)
			}
			if _, err := transaction.Exec(`DELETE FROM entity_links WHERE memory_id IN (SELECT id FROM facts WHERE document_id = ?)`, fact.DocumentID); err != nil {
				return fmt.Errorf("replace document entity links: %w", err)
			}
			if _, err := transaction.Exec(`DELETE FROM facts WHERE document_id = ?`, fact.DocumentID); err != nil {
				return fmt.Errorf("replace document facts: %w", err)
			}
		}
		embedding := consolidation.EncodeVector(consolidation.Embed(fact.Text))

		metadata := emptyFactMetadataStr
		if len(fact.Tags) > 0 {
			encodedMeta, err := json.Marshal(map[string]any{"tags": fact.Tags})
			if err != nil {
				return fmt.Errorf("encode fact metadata: %w", err)
			}
			metadata = string(encodedMeta)
		}
		if _, err := transaction.Exec(`INSERT INTO facts(id, document_id, text, fact_type, embedding, mentioned_at, metadata) VALUES(?, ?, ?, ?, ?, NULLIF(?, ''), ?)`, fact.ID, fact.DocumentID, fact.Text, fact.FactType, embedding, fact.MentionedAt, metadata); err != nil {
			return fmt.Errorf("insert fact: %w", err)
		}
		if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'fact', ?)`, fact.ID, fact.Text); err != nil {
			return fmt.Errorf("index fact: %w", err)
		}
		if err := linkCanonicalEntities(transaction, fact.ID, fact.Entities); err != nil {
			return err
		}
	}
	return nil
}

func linkCanonicalEntities(tx *sql.Tx, memoryID string, entities []string) error {
	for _, entity := range entities {
		canonical := entity
		if err := tx.QueryRow(`SELECT canonical FROM context_map WHERE alias = ?`, entity).Scan(&canonical); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("resolve context mapping: %w", err)
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO entity_links(entity_name, memory_id) VALUES(?, ?)`, canonical, memoryID); err != nil {
			return fmt.Errorf("link entity: %w", err)
		}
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
