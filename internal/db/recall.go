package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/recall"
)

var ErrInvalidRecallQuery = errors.New("invalid recall query")

const (
	defaultRecallBudget        = 10
	maxRecallBudget            = 100
	maxQueryBytes              = 4096
	minQueryTokenLen           = 2
	maxGraphHops               = 2
	observationPreferenceBoost = 0.001
	minVectorRecallSimilarity  = 0.20
	memoryTypeObservation      = "observation"
)

type RecallQuery struct {
	Query              string     `json:"query"`
	Budget             FlexBudget `json:"budget"`
	Types              []string   `json:"types"`
	PreferObservations bool       `json:"prefer_observations"`
	Tags               []string   `json:"tags"`
}

type RecallResult struct {
	ID          string         `json:"id"`
	Text        string         `json:"text"`
	Type        string         `json:"type"`
	DocumentID  string         `json:"document_id,omitempty"`
	MentionedAt string         `json:"mentioned_at,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	Score       float64        `json:"score"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

type storedMemory struct {
	result RecallResult
	vec    []float32
}

func (m *Manager) Recall(bankID string, req RecallQuery) ([]RecallResult, error) {
	if err := validateBankID(bankID); err != nil {
		return nil, err
	}
	query := strings.TrimSpace(req.Query)
	if query == "" || len(query) > maxQueryBytes {
		return nil, fmt.Errorf("%w: query must be between 1 and %d bytes", ErrInvalidRecallQuery, maxQueryBytes)
	}
	budget := req.Budget.Int(defaultRecallBudget)
	if budget < 1 || budget > maxRecallBudget {
		return nil, fmt.Errorf("%w: budget must be between 1 and %d", ErrInvalidRecallQuery, maxRecallBudget)
	}

	allowedTypes, err := parseAllowedRecallTypes(req.Types)
	if err != nil {
		return nil, err
	}

	database, err := m.Open(bankID)
	if err != nil {
		return nil, err
	}
	memories, err := loadRecallMemories(database, allowedTypes, req.Tags)
	if err != nil {
		return nil, err
	}
	if len(memories) == 0 {
		return []RecallResult{}, nil
	}

	vectorArm := rankByVector(query, memories)
	bm25Arm, err := rankByBM25(database, query, memories)
	if err != nil {
		return nil, err
	}
	seeds := bm25Arm
	if len(seeds) == 0 && len(vectorArm) > 0 {
		seeds = vectorArm[:1]
	}
	graphArm, err := rankByGraph(database, seeds, memories)
	if err != nil {
		return nil, err
	}

	fused := recall.FuseRRF(recall.DefaultK, vectorArm, bm25Arm, graphArm)
	if req.PreferObservations {
		for i := range fused {
			if memories[fused[i].ID].result.Type == memoryTypeObservation {
				fused[i].Score += observationPreferenceBoost
			}
		}

		sort.Slice(fused, func(i, j int) bool {
			if fused[i].Score == fused[j].Score {
				return fused[i].ID < fused[j].ID
			}
			return fused[i].Score > fused[j].Score
		})
	}
	if len(fused) > budget {
		fused = fused[:budget]
	}

	results := make([]RecallResult, 0, len(fused))
	for _, item := range fused {
		mem := memories[item.ID].result
		mem.Score = item.Score
		results = append(results, mem)
	}
	return results, nil
}

func parseAllowedRecallTypes(types []string) (map[string]bool, error) {
	if len(types) == 0 {
		return map[string]bool{"world": true, "experience": true, "observation": true}, nil
	}
	allowed := make(map[string]bool, len(types))
	for _, kind := range types {
		switch kind {
		case "world", "experience", "observation":
			allowed[kind] = true
		default:
			return nil, fmt.Errorf("%w: unsupported memory type %q", ErrInvalidRecallQuery, kind)
		}
	}
	return allowed, nil
}

func loadRecallMemories(database *sql.DB, allowed map[string]bool, requiredTags []string) (map[string]storedMemory, error) {
	memories := make(map[string]storedMemory)
	if allowed["world"] || allowed["experience"] {
		rows, err := database.Query(`SELECT id, COALESCE(document_id, ''), text, fact_type, embedding, COALESCE(mentioned_at, ''), COALESCE(metadata, '{}') FROM facts`)
		if err != nil {
			return nil, fmt.Errorf("load facts for recall: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, docID, text, factType, mentionedAt, metaRaw string
			var blob []byte
			if err := rows.Scan(&id, &docID, &text, &factType, &blob, &mentionedAt, &metaRaw); err != nil {
				return nil, fmt.Errorf("scan fact for recall: %w", err)
			}
			if !allowed[factType] {
				continue
			}
			var meta struct {
				Tags []string `json:"tags"`
			}
			_ = json.Unmarshal([]byte(metaRaw), &meta)
			if !hasAllTags(meta.Tags, requiredTags) {
				continue
			}
			vec := consolidation.DecodeVector(blob)
			if len(vec) == 0 {
				vec = consolidation.Embed(text)
			}
			memories[id] = storedMemory{
				result: RecallResult{
					ID:          id,
					Text:        text,
					Type:        factType,
					DocumentID:  docID,
					MentionedAt: mentionedAt,
					Tags:        meta.Tags,
				},
				vec: vec,
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if allowed["observation"] && len(requiredTags) == 0 {

		rows, err := database.Query(`SELECT id, text, proof_count, embedding FROM observations`)
		if err != nil {
			return nil, fmt.Errorf("load observations for recall: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, text string
			var proofCount int
			var blob []byte
			if err := rows.Scan(&id, &text, &proofCount, &blob); err != nil {
				return nil, fmt.Errorf("scan observation for recall: %w", err)
			}
			vec := consolidation.DecodeVector(blob)
			if len(vec) == 0 {
				vec = consolidation.Embed(text)
			}
			memories[id] = storedMemory{
				result: RecallResult{
					ID:       id,
					Text:     text,
					Type:     "observation",
					Metadata: map[string]any{"proof_count": proofCount},
				},
				vec: vec,
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return memories, nil
}

func hasAllTags(itemTags, required []string) bool {
	if len(required) == 0 {
		return true
	}
	set := make(map[string]struct{}, len(itemTags))
	for _, t := range itemTags {
		set[t] = struct{}{}
	}
	for _, req := range required {
		if _, ok := set[req]; !ok {
			return false
		}
	}
	return true
}

func rankByVector(query string, memories map[string]storedMemory) []string {
	queryVec := consolidation.Embed(query)
	type scored struct {
		id  string
		sim float32
	}
	var hits []scored
	// WHY: 64-bucket FNV-1a hash vectors have ~33% 1-bucket collision probability
	// across unrelated 25-word sentences (sim ~0.04-0.12). Requiring a minimum
	// cosine floor suppresses hash-collision noise while keeping true semantic
	// and synonym matches (F5/F6).
	for id, mem := range memories {
		if sim := consolidation.CosineSimilarity(queryVec, mem.vec); sim >= minVectorRecallSimilarity {
			hits = append(hits, scored{id: id, sim: sim})
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].sim == hits[j].sim {
			return hits[i].id < hits[j].id
		}
		return hits[i].sim > hits[j].sim
	})
	ids := make([]string, 0, len(hits))
	for _, h := range hits {
		ids = append(ids, h.id)
	}
	return ids
}

func rankByBM25(database *sql.DB, query string, memories map[string]storedMemory) ([]string, error) {
	ftsExpr := buildFTSMatchQuery(query)
	if ftsExpr == "" {
		return nil, nil
	}
	rows, err := database.Query(`SELECT id FROM memory_fts WHERE memory_fts MATCH ? ORDER BY bm25(memory_fts), id ASC`, ftsExpr)
	if err != nil {
		return nil, fmt.Errorf("bm25 search: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if _, ok := memories[id]; ok {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

func buildFTSMatchQuery(query string) string {
	tokens := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var parts []string
	seen := make(map[string]struct{})
	for _, tok := range tokens {
		// WHY: Share consolidation.IsStopWord so the BM25 arm and hash-vector
		// embedder filter the exact same English function words.
		if len(tok) < minQueryTokenLen || consolidation.IsStopWord(tok) {
			continue
		}
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		parts = append(parts, `"`+tok+`"`)
	}
	return strings.Join(parts, " OR ")
}

func rankByGraph(database *sql.DB, seeds []string, memories map[string]storedMemory) ([]string, error) {
	if len(seeds) == 0 {
		return nil, nil
	}
	frontier := append([]string(nil), seeds...)
	visited := make(map[string]struct{}, len(seeds))
	var ordered []string
	// WHY: Batch all frontier IDs into a single IN(...) query per hop instead of
	// issuing N+1 queries across seeds.
	for hop := 0; hop < maxGraphHops && len(frontier) > 0; hop++ {
		placeholders := strings.TrimRight(strings.Repeat("?,", len(frontier)), ",")
		args := make([]any, len(frontier))
		for i, id := range frontier {
			args[i] = id
		}
		query := fmt.Sprintf(`
			SELECT DISTINCT e2.memory_id
			FROM entity_links e1
			JOIN entity_links e2 ON e1.entity_name = e2.entity_name
			WHERE e1.memory_id IN (%s)
			ORDER BY e2.memory_id ASC`, placeholders)
		rows, err := database.Query(query, args...)
		if err != nil {
			return nil, fmt.Errorf("graph expansion: %w", err)
		}
		var next []string
		for rows.Next() {
			var neighborID string
			if err := rows.Scan(&neighborID); err != nil {
				rows.Close()
				return nil, err
			}
			if _, ok := memories[neighborID]; !ok {
				continue
			}
			if _, seen := visited[neighborID]; seen {
				continue
			}
			visited[neighborID] = struct{}{}
			ordered = append(ordered, neighborID)
			next = append(next, neighborID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
		frontier = next
	}
	return ordered, nil
}
