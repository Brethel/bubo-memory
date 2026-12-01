package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrPageNameTaken mirrors Hindsight's 409 for duplicate page names,
	// enforced case-insensitively within the same folder (PostgreSQL-backed
	// reference only; SQLite re-implements the same rule).
	ErrPageNameTaken    = errors.New("page name already taken")
	ErrPageNotFound     = errors.New("page not found")
	ErrInvalidPagePatch = errors.New("empty page patch")
	ErrInvalidPageName  = errors.New("invalid page name")
)

// PageNode is one tree entry: kind is "folder" or "page". Field names mirror
// the Hindsight page-tree response (GAPS #12).
type PageNode struct {
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	Name          string      `json:"name"`
	ParentID      string      `json:"parent_id,omitempty"`
	MentalModelID string      `json:"mental_model_id,omitempty"`
	Description   string      `json:"description,omitempty"`
	Tags          []string    `json:"tags"`
	Timestamp     string      `json:"timestamp"`
	IsStale       bool        `json:"is_stale"`
	Children      []*PageNode `json:"children"`
}

// PageDocument is the read-page response (GAPS #12).
type PageDocument struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags"`
	Timestamp   string   `json:"timestamp"`
	Body        string   `json:"body"`
	Markdown    string   `json:"markdown"`
}

// PageSearchHit is one search result (GAPS #12).
type PageSearchHit struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	MentalModelID string  `json:"mental_model_id,omitempty"`
	Snippet       string  `json:"snippet"`
	Score         float64 `json:"score"`
	UpdatedAt     string  `json:"updated_at"`
}

type pageRow struct {
	id, kind, name, parentID, sourceQuery string
	tags                                  []string
	body, mentalModelID                   string
	updatedAt                             time.Time
}

func loadPageRows(rows *sql.Rows) ([]pageRow, error) {
	defer rows.Close()
	out := make([]pageRow, 0)
	for rows.Next() {
		var r pageRow
		var parent, mental, tagsJSON string
		var updated string
		if err := rows.Scan(&r.id, &r.kind, &r.name, &parent, &r.sourceQuery, &tagsJSON, &r.body, &mental, &updated); err != nil {
			return nil, err
		}
		r.parentID = parent
		r.mentalModelID = mental
		_ = json.Unmarshal([]byte(tagsJSON), &r.tags)
		if t, err := time.Parse(time.RFC3339, updated); err == nil {
			r.updatedAt = t
		} else {
			r.updatedAt = time.Now().UTC()
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (r pageRow) node() *PageNode {
	return &PageNode{
		ID: r.id, Kind: r.kind, Name: r.name, ParentID: r.parentID,
		MentalModelID: r.mentalModelID, Tags: r.tags,
		Timestamp: r.updatedAt.UTC().Format(time.RFC3339), Children: []*PageNode{},
	}
}

func (r pageRow) document() PageDocument {
	pageType := "note"
	for _, tag := range r.tags {
		if strings.HasPrefix(tag, "type:") {
			pageType = strings.TrimPrefix(tag, "type:")
		}
	}
	markdown := fmt.Sprintf("---\nid: %s\ntype: %s\ntitle: %s\ntags: [%s]\ntimestamp: %s\n---\n\n%s",
		r.id, pageType, r.name, strings.Join(r.tags, ", "), r.updatedAt.UTC().Format(time.RFC3339), r.body)
	return PageDocument{
		ID: r.id, Name: r.name, Type: pageType, Tags: r.tags,
		Timestamp: r.updatedAt.UTC().Format(time.RFC3339), Body: r.body, Markdown: markdown,
	}
}

// synthesizePageBody collects fact texts matching the source query via FTS.
// WHY: Hindsight pages are built from consolidated observations; Bubo has no
// mental models, so the page body is a direct view over matching facts until
// observation-backed synthesis is calibrated (GAPS #12, ranking epic).
func (m *Manager) synthesizePageBody(database *sql.DB, sourceQuery string) (string, error) {
	if strings.TrimSpace(sourceQuery) == "" {
		return "", nil
	}
	rows, err := database.Query(`SELECT text FROM memory_fts WHERE memory_fts MATCH ? LIMIT 50`, sourceQuery)
	if err != nil {
		return "", fmt.Errorf("synthesize page body: %w", err)
	}
	defer rows.Close()
	var texts []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return "", err
		}
		texts = append(texts, text)
	}
	return strings.Join(texts, "\n\n"), rows.Err()
}

func (m *Manager) nameTaken(database *sql.DB, name, parentID string) (bool, error) {
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM pages WHERE parent_id IS ? AND LOWER(name) = LOWER(?)`, nullIfEmpty(parentID), name).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// CreatePageFolder inserts a tree node with kind "folder".
func (m *Manager) CreatePageFolder(bankID, name, parentID string) (PageNode, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return PageNode{}, ErrInvalidPageName
	}
	database, err := m.Open(bankID)
	if err != nil {
		return PageNode{}, err
	}
	if taken, err := m.nameTaken(database, name, parentID); err != nil {
		return PageNode{}, err
	} else if taken {
		return PageNode{}, ErrPageNameTaken
	}
	node := PageNode{ID: "kp-" + uuid.Must(uuid.NewV7()).String(), Kind: "folder", Name: name, ParentID: parentID, Tags: []string{}, Children: []*PageNode{}}
	if err := insertPageRow(database, node, "", "", "", []string{}); err != nil {
		return PageNode{}, err
	}
	return node, nil
}

// CreatePage synthesizes a page body from facts matching source_query and
// returns (node, operation_id). Hindsight generates content asynchronously and
// reports operation_id; Bubo is synchronous, so the id is returned for wire
// compatibility only.
func (m *Manager) CreatePage(bankID, name, sourceQuery, parentID string, tags []string) (PageNode, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return PageNode{}, "", ErrInvalidPageName
	}
	if tags == nil {
		tags = []string{}
	}
	database, err := m.Open(bankID)
	if err != nil {
		return PageNode{}, "", err
	}
	if taken, err := m.nameTaken(database, name, parentID); err != nil {
		return PageNode{}, "", err
	} else if taken {
		return PageNode{}, "", ErrPageNameTaken
	}
	body, err := m.synthesizePageBody(database, sourceQuery)
	if err != nil {
		return PageNode{}, "", err
	}
	pageID := "kp-" + uuid.Must(uuid.NewV7()).String()
	mentalModelID := "mm-" + uuid.Must(uuid.NewV7()).String()
	node := PageNode{ID: pageID, Kind: "page", Name: name, ParentID: parentID, MentalModelID: mentalModelID, Tags: tags, Children: []*PageNode{}}
	if err := insertPageRow(database, node, sourceQuery, mentalModelID, body, tags); err != nil {
		return PageNode{}, "", err
	}
	return node, "op-" + uuid.Must(uuid.NewV7()).String(), nil
}

func insertPageRow(database *sql.DB, node PageNode, sourceQuery, mentalModelID, body string, tags []string) error {
	tagsJSON, _ := json.Marshal(tags)
	if _, err := database.Exec(`INSERT INTO pages(id, kind, name, parent_id, source_query, tags, body, mental_model_id)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		node.ID, node.Kind, node.Name, nullIfEmpty(node.ParentID), sourceQuery, string(tagsJSON), body, mentalModelID); err != nil {
		return fmt.Errorf("insert page: %w", err)
	}
	if _, err := database.Exec(`INSERT INTO pages_fts(id, name, body) VALUES(?, ?, ?)`, node.ID, node.Name, body); err != nil {
		return fmt.Errorf("index page: %w", err)
	}
	return nil
}

// GetPageTree returns the bank's pages as a nested forest; orphaned parents
// collapse to roots so clients always see a valid tree.
func (m *Manager) GetPageTree(bankID string) ([]*PageNode, error) {
	database, err := m.Open(bankID)
	if err != nil {
		return nil, err
	}
	rows, err := database.Query(`SELECT id, kind, name, COALESCE(parent_id, ''), source_query, tags, body, mental_model_id, COALESCE(updated_at, CURRENT_TIMESTAMP) FROM pages ORDER BY name`)
	if err != nil {
		return nil, err
	}
	pageRows, err := loadPageRows(rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*PageNode, len(pageRows))
	for i := range pageRows {
		byID[pageRows[i].id] = pageRows[i].node()
	}
	roots := make([]*PageNode, 0)
	for i := range pageRows {
		row := pageRows[i]
		node := byID[row.id]
		if parent, ok := byID[row.parentID]; ok {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}
	return roots, nil
}

// GetPage returns the full page document including synthesized body.
func (m *Manager) GetPage(bankID, pageID string) (PageDocument, error) {
	database, err := m.Open(bankID)
	if err != nil {
		return PageDocument{}, err
	}
	rows, err := database.Query(`SELECT id, kind, name, COALESCE(parent_id, ''), source_query, tags, body, mental_model_id, COALESCE(updated_at, CURRENT_TIMESTAMP) FROM pages WHERE id = ?`, pageID)
	if err != nil {
		return PageDocument{}, err
	}
	pageRows, err := loadPageRows(rows)
	if err != nil {
		return PageDocument{}, err
	}
	if len(pageRows) == 0 {
		return PageDocument{}, ErrPageNotFound
	}
	return pageRows[0].document(), nil
}

// UpdatePageNode renames/moves a node and optionally rewrites tags; every
// field applies only when the pointer is non-nil. An all-nil patch is a 400.
func (m *Manager) UpdatePageNode(bankID, nodeID string, name, parentID *string, tags []string) (PageNode, error) {
	if name == nil && parentID == nil && tags == nil {
		return PageNode{}, ErrInvalidPagePatch
	}
	database, err := m.Open(bankID)
	if err != nil {
		return PageNode{}, err
	}
	var existing pageRow
	var parent, mental, tagsJSON, updated string
	err = database.QueryRow(`SELECT id, kind, name, COALESCE(parent_id, ''), source_query, tags, body, mental_model_id, COALESCE(updated_at, CURRENT_TIMESTAMP) FROM pages WHERE id = ?`, nodeID).
		Scan(&existing.id, &existing.kind, &existing.name, &parent, &existing.sourceQuery, &tagsJSON, &existing.body, &mental, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return PageNode{}, ErrPageNotFound
	}
	if err != nil {
		return PageNode{}, err
	}
	existing.parentID = parent
	_ = json.Unmarshal([]byte(tagsJSON), &existing.tags)
	existing.mentalModelID = mental

	newName := existing.name
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if trimmed == "" {
			return PageNode{}, ErrInvalidPageName
		}
		if trimmed != existing.name {
			if taken, err := m.nameTaken(database, trimmed, existing.parentID); err != nil {
				return PageNode{}, err
			} else if taken {
				return PageNode{}, ErrPageNameTaken
			}
		}
		newName = trimmed
	}
	newParent := existing.parentID
	if parentID != nil {
		newParent = *parentID
	}
	newTags := existing.tags
	if tags != nil {
		newTags = tags
	}
	if _, err := database.Exec(`UPDATE pages SET name = ?, parent_id = ?, tags = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		newName, nullIfEmpty(newParent), mustJSON(newTags), nodeID); err != nil {
		return PageNode{}, err
	}
	if name != nil {
		// FTS5 deletes need a rowid we don't carry; a rebuild keeps the index
		// consistent and is cheap at page-tree scale.
		if _, err := database.Exec(`INSERT INTO pages_fts(pages_fts) VALUES('rebuild')`); err != nil {
			return PageNode{}, fmt.Errorf("reindex pages: %w", err)
		}
	}
	return PageNode{ID: nodeID, Kind: existing.kind, Name: newName, ParentID: newParent, MentalModelID: existing.mentalModelID, Tags: newTags, Children: []*PageNode{}}, nil
}

func mustJSON(tags []string) string {
	b, _ := json.Marshal(tags)
	return string(b)
}

// bodyChanged is trivially false for renames only; kept as a named hook for
// the future observation-backed refresh path.
func bodyChanged(_ *string, _ pageRow) bool { return false }

// SearchPages runs hybrid FTS search over page names and bodies, ranked by
// BM25 with the same RRF-style ordering as recall. FTS-only for now; the
// vector prong lands with the ranking calibration epic.
func (m *Manager) SearchPages(bankID, query string, limit int) ([]PageSearchHit, int, error) {
	database, err := m.Open(bankID)
	if err != nil {
		return nil, 0, err
	}
	if strings.TrimSpace(query) == "" {
		return nil, 0, fmt.Errorf("%w: search query must be between 1 and %d bytes", ErrInvalidRecallQuery, 512)
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	rows, err := database.Query(`SELECT id FROM pages_fts WHERE pages_fts MATCH ? ORDER BY rank LIMIT ?`, query, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	hits := make([]PageSearchHit, 0, len(ids))
	for rank, id := range ids {
		doc, err := m.GetPage(bankID, id)
		if err != nil {
			continue
		}
		// Small recency-free score: first hit ranks highest.
		hits = append(hits, PageSearchHit{
			ID: doc.ID, Name: doc.Name, MentalModelID: pageMentalModel(database, id),
			Snippet: firstLine(doc.Body), Score: 1.0 / float64(rank+1), UpdatedAt: doc.Timestamp,
		})
	}
	return hits, len(hits), nil
}

func pageMentalModel(database *sql.DB, id string) string {
	var mm string
	_ = database.QueryRow(`SELECT mental_model_id FROM pages WHERE id = ?`, id).Scan(&mm)
	return mm
}

func firstLine(s string) string {
	if len(s) > 160 {
		s = s[:160]
	}
	return strings.SplitN(s, "\n", 2)[0]
}
