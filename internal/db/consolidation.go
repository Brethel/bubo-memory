package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/Brethel/bubo-memory/internal/retain"
)

const (
	maxObservationCandidates = 5
	initialProofCount        = 1
	emptyHistoryJSON         = "[]"
	microsecondsPerMS        = 1000.0
)

type HistoryEntry struct {
	Timestamp string `json:"timestamp"`
	OldText   string `json:"old_text"`
	Reason    string `json:"reason"`
}

type TriageFunc func(ctx context.Context, prompt string) (string, error)

type evaluatedTriage struct {
	verdict      consolidation.Verdict
	scanMS       float64
	promptTokens int
}

type queryRunner interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func findCandidateObservations(q queryRunner, queryText string, limit int) ([]consolidation.Candidate, error) {
	rows, err := q.Query(`SELECT id, text, proof_count, embedding FROM observations`)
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

// WHY: RetainAndConsolidate runs remote triage before opening the SQLite write
// transaction and then commits episodic facts and consolidated observations
// together so a consolidation failure never leaves half-committed facts behind.
func (m *Manager) RetainAndConsolidate(ctx context.Context, bankID string, facts []retain.Fact, triage TriageFunc) error {
	return m.RetainAndConsolidateIdempotent(ctx, bankID, facts, triage, "", "")
}

func (m *Manager) RetainAndConsolidateIdempotent(ctx context.Context, bankID string, facts []retain.Fact, triage TriageFunc, operationID, fingerprint string) error {
	if err := validateBankID(bankID); err != nil {
		return err
	}
	for _, fact := range facts {
		if err := validateRetainedFact(fact); err != nil {
			return err
		}
	}
	database, err := m.Open(bankID)
	if err != nil {
		return err
	}
	precomputed, err := m.evaluateExternalTriage(ctx, bankID, database, facts, triage)
	if err != nil {
		return err
	}
	transaction, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin retain and consolidation transaction: %w", err)
	}
	rollback := func(cause error) error {
		_ = transaction.Rollback()
		return cause
	}
	if operationID != "" {
		var prior string
		err := transaction.QueryRow(`SELECT request_fingerprint FROM idempotency WHERE operation_id = ?`, operationID).Scan(&prior)
		if err == nil {
			if prior != fingerprint {
				_ = transaction.Rollback()
				return fmt.Errorf("operation_id already used with different request")
			}
			_ = transaction.Rollback()
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return rollback(err)
		}
		if _, err := transaction.Exec(`INSERT INTO idempotency(operation_id, request_fingerprint) VALUES(?, ?)`, operationID, fingerprint); err != nil {
			return rollback(err)
		}
	}
	if err := insertRetainedFactsTx(transaction, facts); err != nil {
		return rollback(err)
	}
	if err := consolidateFactsTx(ctx, transaction, facts, precomputed); err != nil {
		return rollback(err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit retain and consolidation: %w", err)
	}
	return nil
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
	// WHY: Evaluate external LLM triage before opening the SQLite write
	// transaction so slow network calls never hold a database write lock.
	precomputed, err := m.evaluateExternalTriage(ctx, bankID, database, facts, triage)
	if err != nil {
		return err
	}
	transaction, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin consolidation transaction: %w", err)
	}
	if err := consolidateFactsTx(ctx, transaction, facts, precomputed); err != nil {
		_ = transaction.Rollback()
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit consolidation: %w", err)
	}
	return nil
}

func (m *Manager) evaluateExternalTriage(ctx context.Context, bankID string, database *sql.DB, facts []retain.Fact, triage TriageFunc) (map[string]evaluatedTriage, error) {
	if triage == nil {
		return nil, nil
	}
	results := make(map[string]evaluatedTriage, len(facts))
	for _, fact := range facts {
		if !consolidation.Eligible(fact.Text) {
			continue
		}
		scanStarted := time.Now()
		candidates, err := findCandidateObservations(database, fact.Text, maxObservationCandidates)
		scanMS := float64(time.Since(scanStarted).Microseconds()) / microsecondsPerMS
		if err != nil {
			return nil, fmt.Errorf("find observation candidates: %w", err)
		}
		// WHY: Inject only context_map entries matching the fact or candidate
		// observations so triage prompts stay context-aware without table bloat.
		texts := make([]string, 0, 1+len(candidates))
		texts = append(texts, fact.Text)
		for _, c := range candidates {
			texts = append(texts, c.Text)
		}
		relevant, err := m.RelevantContextMappings(bankID, texts...)
		if err != nil {
			return nil, err
		}
		prompt := consolidation.BuildTriagePrompt(fact.Text, candidates, FormatContextPrompt(relevant))
		raw, err := triage(ctx, prompt)
		if err != nil {
			return nil, fmt.Errorf("consolidation triage: %w", err)
		}
		verdict, err := consolidation.ParseVerdict([]byte(raw))
		if err != nil {
			return nil, err
		}
		results[fact.ID] = evaluatedTriage{
			verdict:      verdict,
			scanMS:       scanMS,
			promptTokens: len(strings.Fields(prompt)),
		}
	}
	return results, nil
}

func consolidateFactsTx(ctx context.Context, transaction *sql.Tx, facts []retain.Fact, precomputed map[string]evaluatedTriage) error {
	for _, fact := range facts {
		if !consolidation.Eligible(fact.Text) {
			continue
		}
		var (
			verdict      consolidation.Verdict
			scanMS       float64
			promptTokens int
		)
		if evaluated, ok := precomputed[fact.ID]; ok {
			verdict = evaluated.verdict
			scanMS = evaluated.scanMS
			promptTokens = evaluated.promptTokens
		} else {
			scanStarted := time.Now()
			candidates, err := findCandidateObservations(transaction, fact.Text, maxObservationCandidates)
			scanMS = float64(time.Since(scanStarted).Microseconds()) / microsecondsPerMS
			if err != nil {
				return fmt.Errorf("find observation candidates: %w", err)
			}
			prompt := consolidation.BuildTriagePrompt(fact.Text, candidates, "")
			promptTokens = len(strings.Fields(prompt))
			verdict = consolidation.Triage(fact.Text, candidates)
		}

		logger.LoggerFromContext(ctx).Log(ctx, logger.LevelTrace, "epistemic triage evaluated",
			"action", verdict.Action,
			"cosine_scan_ms", scanMS,
			"prompt_tokens", promptTokens,
		)

		switch verdict.Action {
		case consolidation.ActionUnrelated:
			continue
		case consolidation.ActionNew:
			observationID := "obs_" + fact.ID
			embedding := consolidation.EncodeVector(consolidation.Embed(verdict.Text))
			if _, err := transaction.Exec(`INSERT INTO observations(id, text, proof_count, embedding, history) VALUES(?, ?, ?, ?, ?)`, observationID, verdict.Text, initialProofCount, embedding, emptyHistoryJSON); err != nil {
				return fmt.Errorf("insert observation: %w", err)
			}
			if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'observation', ?)`, observationID, verdict.Text); err != nil {
				return fmt.Errorf("index observation: %w", err)
			}
			if err := linkCanonicalEntities(transaction, observationID, fact.Entities); err != nil {
				return err
			}
		case consolidation.ActionConfirms:
			// WHY: Check RowsAffected so a hallucinated target_observation_id fails
			// cleanly instead of silently dropping the confirmation and linking
			// entities to a non-existent observation ID.
			res, err := transaction.Exec(`UPDATE observations SET proof_count = proof_count + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, verdict.Target)
			if err != nil {
				return fmt.Errorf("confirm observation: %w", err)
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("check confirmed observation rows: %w", err)
			}
			if affected == 0 {
				return fmt.Errorf("confirmed observation %q not found", verdict.Target)
			}
			if err := linkCanonicalEntities(transaction, verdict.Target, fact.Entities); err != nil {
				return err
			}
		case consolidation.ActionSupersedes:
			var oldText, historyJSON string
			if err := transaction.QueryRow(`SELECT text, history FROM observations WHERE id = ?`, verdict.Target).Scan(&oldText, &historyJSON); err != nil {
				return fmt.Errorf("load superseded observation: %w", err)
			}
			var history []HistoryEntry
			if historyJSON != "" {
				if err := json.Unmarshal([]byte(historyJSON), &history); err != nil {
					return fmt.Errorf("decode observation history: %w", err)
				}
			}
			history = append(history, HistoryEntry{
				Timestamp: time.Now().UTC().Format(time.RFC3339),
				OldText:   oldText,
				Reason:    verdict.Reason,
			})
			updatedHistory, err := json.Marshal(history)
			if err != nil {
				return fmt.Errorf("encode observation history: %w", err)
			}
			embedding := consolidation.EncodeVector(consolidation.Embed(verdict.Text))
			if _, err := transaction.Exec(`UPDATE observations SET text = ?, proof_count = proof_count + 1, embedding = ?, history = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, verdict.Text, embedding, string(updatedHistory), verdict.Target); err != nil {
				return fmt.Errorf("supersede observation: %w", err)
			}
			if _, err := transaction.Exec(`DELETE FROM memory_fts WHERE id = ? AND kind = 'observation'`, verdict.Target); err != nil {
				return fmt.Errorf("delete old observation fts: %w", err)
			}
			if _, err := transaction.Exec(`INSERT INTO memory_fts(id, kind, text) VALUES(?, 'observation', ?)`, verdict.Target, verdict.Text); err != nil {
				return fmt.Errorf("index superseded observation: %w", err)
			}
			if err := linkCanonicalEntities(transaction, verdict.Target, fact.Entities); err != nil {
				return err
			}
		}
	}
	return nil
}
