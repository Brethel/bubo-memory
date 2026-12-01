package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Brethel/bubo-memory/internal/consolidation"
)

var ErrInvalidReflectRequest = errors.New("invalid reflect request")

const (
	defaultReflectBudget = 5
	maxReflectBudget     = 100
	maxReflectTextBytes  = 4096
	minHistoryTokenLen   = 3
)

type ReflectRequest struct {
	Query   string     `json:"query"`
	Context string     `json:"context"`
	Budget  FlexBudget `json:"budget"`
}

type ReflectObservation struct {
	ID         string         `json:"id"`
	Text       string         `json:"text"`
	ProofCount int            `json:"proof_count"`
	History    []HistoryEntry `json:"history,omitempty"`
}

type ReflectResponse struct {
	Text    string           `json:"text"`
	BasedOn BasedOnCitations `json:"based_on"`
}

// BasedOnCitations mirrors the Hindsight spec shape {memories, mental_models,
// directives} so typed SDKs decode; Bubo has no mental models or directives
// yet, so those arrays are always empty (GAPS #14).
type BasedOnCitations struct {
	Memories     []string `json:"memories"`
	MentalModels []string `json:"mental_models"`
	Directives   []string `json:"directives"`
}

func (m *Manager) Reflect(bankID string, req ReflectRequest) (ReflectResponse, string, error) {
	if err := validateBankID(bankID); err != nil {
		return ReflectResponse{}, "", err
	}
	query := strings.TrimSpace(req.Query)
	if query == "" || len(query) > maxReflectTextBytes {
		return ReflectResponse{}, "", fmt.Errorf("%w: query must be between 1 and %d bytes", ErrInvalidReflectRequest, maxReflectTextBytes)
	}
	if len(req.Context) > maxReflectTextBytes {
		return ReflectResponse{}, "", fmt.Errorf("%w: context exceeds %d bytes", ErrInvalidReflectRequest, maxReflectTextBytes)
	}
	budget := req.Budget.Int(defaultReflectBudget)
	if budget < 1 || budget > maxReflectBudget {
		return ReflectResponse{}, "", fmt.Errorf("%w: budget must be between 1 and %d", ErrInvalidReflectRequest, maxReflectBudget)
	}

	recalled, err := m.Recall(bankID, RecallQuery{
		Query:              query,
		Budget:             FlexBudget{set: true, Value: budget},
		Types:              []string{"observation"},
		PreferObservations: true,
	})
	if err != nil {
		return ReflectResponse{}, "", err
	}

	database, err := m.Open(bankID)
	if err != nil {
		return ReflectResponse{}, "", err
	}
	observations, err := loadReflectObservations(database, query, recalled, budget)
	if err != nil {
		return ReflectResponse{}, "", err
	}

	texts := []string{query, req.Context}
	for _, obs := range observations {
		texts = append(texts, obs.Text)
	}
	relevantMappings, err := m.RelevantContextMappings(bankID, texts...)
	if err != nil {
		return ReflectResponse{}, "", err
	}
	prompt := BuildReflectPrompt(query, req.Context, FormatContextPrompt(relevantMappings), observations)
	return SynthesizeReflection(observations), prompt, nil
}

func loadReflectObservations(database *sql.DB, query string, recalled []RecallResult, budget int) ([]ReflectObservation, error) {
	seen := make(map[string]struct{}, len(recalled))
	var observations []ReflectObservation

	for _, r := range recalled {
		obs, err := fetchReflectObservation(database, r.ID)
		if err != nil {
			return nil, err
		}
		seen[obs.ID] = struct{}{}
		observations = append(observations, obs)
	}
	if len(observations) >= budget {
		return observations[:budget], nil
	}

	tokens := queryTokensForHistory(query)
	if len(tokens) == 0 {
		return observations, nil
	}
	rows, err := database.Query(`SELECT id, text, proof_count, history FROM observations ORDER BY updated_at DESC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query observation history: %w", err)
	}
	defer rows.Close()
	for rows.Next() && len(observations) < budget {
		var obs ReflectObservation
		var historyRaw string
		if err := rows.Scan(&obs.ID, &obs.Text, &obs.ProofCount, &historyRaw); err != nil {
			return nil, err
		}
		if _, exists := seen[obs.ID]; exists {
			continue
		}
		lowerCombined := strings.ToLower(obs.Text + "\n" + historyRaw)
		matched := false
		for _, tok := range tokens {
			if strings.Contains(lowerCombined, tok) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if historyRaw != "" {
			_ = json.Unmarshal([]byte(historyRaw), &obs.History)
		}
		seen[obs.ID] = struct{}{}
		observations = append(observations, obs)
	}
	return observations, rows.Err()
}

func fetchReflectObservation(database *sql.DB, id string) (ReflectObservation, error) {
	var obs ReflectObservation
	var historyRaw string
	err := database.QueryRow(`SELECT id, text, proof_count, history FROM observations WHERE id = ?`, id).Scan(&obs.ID, &obs.Text, &obs.ProofCount, &historyRaw)
	if err != nil {
		return ReflectObservation{}, fmt.Errorf("load observation %q: %w", id, err)
	}
	if historyRaw != "" {
		_ = json.Unmarshal([]byte(historyRaw), &obs.History)
	}
	return obs, nil
}

func queryTokensForHistory(query string) []string {
	raw := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var out []string
	// WHY: Use the shared consolidation.IsStopWord check instead of a separate
	// prompt-specific word exclusion list.
	for _, tok := range raw {
		if len(tok) >= minHistoryTokenLen && !consolidation.IsStopWord(tok) {
			out = append(out, tok)
		}
	}
	return out
}

func BuildReflectPrompt(query, reqContext, contextSummary string, observations []ReflectObservation) string {
	var b strings.Builder
	b.WriteString("Answer strictly from verified observations.\nQuery: ")
	b.WriteString(query)
	if strings.TrimSpace(reqContext) != "" {
		b.WriteString("\nContext: ")
		b.WriteString(strings.TrimSpace(reqContext))
	}
	if contextSummary != "" {
		b.WriteString("\nContext mappings:\n")
		b.WriteString(contextSummary)
	}
	b.WriteString("\nVerified observations:\n")
	for _, obs := range observations {
		fmt.Fprintf(&b, "- [%s] %s", obs.ID, obs.Text)
		if len(obs.History) > 0 {
			last := obs.History[len(obs.History)-1]
			fmt.Fprintf(&b, " (superseded %q: %s)", last.OldText, last.Reason)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func SynthesizeReflection(observations []ReflectObservation) ReflectResponse {
	if len(observations) == 0 {
		return ReflectResponse{
			Text:    "No verified observations available to answer the query.",
			BasedOn: BasedOnCitations{Memories: []string{}},
		}
	}
	basedOn := make([]string, 0, len(observations))
	parts := make([]string, 0, len(observations))
	for _, obs := range observations {
		basedOn = append(basedOn, obs.ID)
		if len(obs.History) > 0 {
			prev := obs.History[len(obs.History)-1].OldText
			parts = append(parts, fmt.Sprintf("The earlier belief %q was retired in favor of %q.", prev, obs.Text))
			parts = append(parts, obs.Text)
			continue
		}
		parts = append(parts, obs.Text)
	}
	return ReflectResponse{
		Text:    strings.Join(parts, " "),
		BasedOn: BasedOnCitations{Memories: basedOn},
	}
}
