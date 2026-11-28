package db

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/Brethel/bubo-memory/internal/retain"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema embed.FS

var validBankID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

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

type HistoryEntry struct {
	Timestamp string `json:"timestamp"`
	OldText   string `json:"old_text"`
	Reason    string `json:"reason"`
}

type TriageFunc func(ctx context.Context, prompt string) (string, error)

var validContextTerm = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)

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
	if err := os.Chmod(path, 0o600); err != nil {
		database.Close()
		return nil, fmt.Errorf("set bank database permissions: %w", err)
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

func validateContextMapping(mapping ContextMapping) error {
	mapping.Alias = strings.TrimSpace(mapping.Alias)
	mapping.Canonical = strings.TrimSpace(mapping.Canonical)
	mapping.Kind = strings.TrimSpace(mapping.Kind)
	mapping.Note = strings.TrimSpace(mapping.Note)
	if !validContextTerm.MatchString(mapping.Alias) || !validContextTerm.MatchString(mapping.Canonical) {
		return fmt.Errorf("%w: alias and canonical must use letters, numbers, _, ., :, or -", ErrInvalidContextMap)
	}
	if mapping.Kind == "" {
		mapping.Kind = "entity"
	}
	if mapping.Kind != "entity" && mapping.Kind != "term" && mapping.Kind != "system" {
		return fmt.Errorf("%w: kind must be entity, term, or system", ErrInvalidContextMap)
	}
	if len(mapping.Note) > 1024 {
		return fmt.Errorf("%w: note exceeds 1024 bytes", ErrInvalidContextMap)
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
		mapping.Kind = "entity"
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
	rollback := func(cause error) error {
		_ = transaction.Rollback()
		return cause
	}
	for _, fact := range facts {
		if fact.ID == "" || fact.DocumentID == "" || fact.Text == "" || (fact.FactType != "world" && fact.FactType != "experience") {
			return rollback(fmt.Errorf("invalid fact %q", fact.ID))
		}
		embedding := consolidation.EncodeVector(consolidation.Embed(fact.Text))
		metadata := "{}"
		if len(fact.Tags) > 0 {
			encodedMeta, err := json.Marshal(map[string]any{"tags": fact.Tags})
			if err != nil {
				return rollback(fmt.Errorf("encode fact metadata: %w", err))
			}
			metadata = string(encodedMeta)
		}
		if _, err := transaction.Exec(`INSERT INTO facts(id, document_id, text, fact_type, embedding, mentioned_at, metadata) VALUES(?, ?, ?, ?, ?, NULLIF(?, ''), ?)`, fact.ID, fact.DocumentID, fact.Text, fact.FactType, embedding, fact.MentionedAt, metadata); err != nil {
			return rollback(fmt.Errorf("insert fact: %w", err))
		}

		if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'fact', ?)`, fact.ID, fact.Text); err != nil {
			return rollback(fmt.Errorf("index fact: %w", err))
		}
		if err := linkCanonicalEntities(transaction, fact.ID, fact.Entities); err != nil {
			return rollback(err)
		}
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit retained facts: %w", err)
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

func findCandidateObservations(tx *sql.Tx, queryText string, limit int) ([]consolidation.Candidate, error) {
	rows, err := tx.Query(`SELECT id, text, proof_count, embedding FROM observations`)
	if err != nil {
		return nil, fmt.Errorf("query observations: %w", err)
	}
	defer rows.Close()

	queryVec := consolidation.Embed(queryText)
	var candidates []consolidation.Candidate
	for rows.Next() {
		var c consolidation.Candidate
		var blob []byte
		if err := rows.Scan(&c.ID, &c.Text, &c.ProofCount, &blob); err != nil {
			return nil, fmt.Errorf("scan observation: %w", err)
		}
		obsVec := consolidation.DecodeVector(blob)
		if len(obsVec) == 0 {
			obsVec = consolidation.Embed(c.Text)
		}
		c.Similarity = consolidation.CosineSimilarity(queryVec, obsVec)
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Similarity > candidates[j].Similarity
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates, nil
}

func (m *Manager) ConsolidateFacts(bankID string, facts []retain.Fact) error {
	return m.ConsolidateFactsWithTriage(context.Background(), bankID, facts, nil)
}

func (m *Manager) ConsolidateFactsWithTriage(ctx context.Context, bankID string, facts []retain.Fact, triage TriageFunc) error {
	if err := validateBankID(bankID); err != nil {
		return err
	}
	database, err := m.Open(bankID)
	if err != nil {
		return err
	}
	transaction, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin consolidation transaction: %w", err)
	}
	rollback := func(cause error) error { _ = transaction.Rollback(); return cause }
	for _, fact := range facts {
		if !consolidation.Eligible(fact.Text) {
			continue
		}
		scanStarted := time.Now()
		candidates, err := findCandidateObservations(transaction, fact.Text, 5)
		scanMS := float64(time.Since(scanStarted).Microseconds()) / 1000.0
		if err != nil {
			return rollback(fmt.Errorf("find observation candidates: %w", err))
		}
		prompt := consolidation.BuildTriagePrompt(fact.Text, candidates, "")
		promptTokens := len(strings.Fields(prompt))
		var verdict consolidation.Verdict
		if triage != nil {
			raw, err := triage(ctx, prompt)
			if err != nil {
				return rollback(fmt.Errorf("consolidation triage: %w", err))
			}
			verdict, err = consolidation.ParseVerdict([]byte(raw))
			if err != nil {
				return rollback(err)
			}
		} else {
			verdict = consolidation.Triage(fact.Text, candidates)
		}
		logger.LoggerFromContext(ctx).Log(ctx, logger.LevelTrace, "epistemic triage evaluated",
			"action", verdict.Action,
			"cosine_scan_ms", scanMS,
			"prompt_tokens", promptTokens,
		)

		switch verdict.Action {
		case "unrelated":
			continue
		case "new":
			observationID := "obs_" + fact.ID
			embedding := consolidation.EncodeVector(consolidation.Embed(verdict.Text))
			if _, err := transaction.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES(?, ?, 1, ?, '[]')`, observationID, verdict.Text, embedding); err != nil {
				return rollback(fmt.Errorf("insert observation: %w", err))
			}
			if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'observation', ?)`, observationID, verdict.Text); err != nil {
				return rollback(fmt.Errorf("index observation: %w", err))
			}
			if err := linkCanonicalEntities(transaction, observationID, fact.Entities); err != nil {
				return rollback(err)
			}
		case "confirms":
			if _, err := transaction.Exec(`UPDATE observations SET proof_count = proof_count + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, verdict.Target); err != nil {
				return rollback(fmt.Errorf("confirm observation: %w", err))
			}
			if err := linkCanonicalEntities(transaction, verdict.Target, fact.Entities); err != nil {
				return rollback(err)
			}
		case "supersedes":
			var oldText, historyJSON string
			if err := transaction.QueryRow(`SELECT text, history FROM observations WHERE id = ?`, verdict.Target).Scan(&oldText, &historyJSON); err != nil {
				return rollback(fmt.Errorf("load superseded observation: %w", err))
			}
			var history []HistoryEntry
			if historyJSON != "" {
				if err := json.Unmarshal([]byte(historyJSON), &history); err != nil {
					return rollback(fmt.Errorf("decode observation history: %w", err))
				}
			}
			history = append(history, HistoryEntry{
				Timestamp: time.Now().UTC().Format(time.RFC3339),
				OldText:   oldText,
				Reason:    verdict.Reason,
			})
			updatedHistory, err := json.Marshal(history)
			if err != nil {
				return rollback(fmt.Errorf("encode observation history: %w", err))
			}
			embedding := consolidation.EncodeVector(consolidation.Embed(verdict.Text))
			if _, err := transaction.Exec(`UPDATE observations SET text = ?, proof_count = proof_count + 1, embedding = ?, history = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, verdict.Text, embedding, string(updatedHistory), verdict.Target); err != nil {
				return rollback(fmt.Errorf("supersede observation: %w", err))
			}
			if _, err := transaction.Exec(`DELETE FROM memory_fts WHERE id = ? AND kind = 'observation'`, verdict.Target); err != nil {
				return rollback(fmt.Errorf("delete old observation fts: %w", err))
			}
			if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'observation', ?)`, verdict.Target, verdict.Text); err != nil {
				return rollback(fmt.Errorf("index superseded observation: %w", err))
			}
			if err := linkCanonicalEntities(transaction, verdict.Target, fact.Entities); err != nil {
				return rollback(err)
			}
		}
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit consolidation: %w", err)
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
