package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Brethel/bubo-memory/internal/consolidation"
	"github.com/Brethel/bubo-memory/internal/db"
	"github.com/Brethel/bubo-memory/internal/logger"
	"github.com/Brethel/bubo-memory/internal/retain"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxContentBytes  = 1 << 20
	maxTags          = 32
	defaultPrepLimit = 5
	maxPrepLimit     = 20
)

var (
	ErrUnauthorizedBank = errors.New("cross-bank access denied for scoped MCP session")
	validTag            = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,64}$`)
	inlineSecretPattern = regexp.MustCompile(`(?i)\b(sk-[a-zA-Z0-9_-]{8,}|ya29\.[a-zA-Z0-9._-]{8,}|gh[pousr]_[a-zA-Z0-9]{8,})\b`)
)

// WHY: Post-tool ambient observation filters routine read-only tools so directory
// listings and file reads never pollute the bank or trigger consolidation.
var filteredReadOnlyTools = map[string]struct{}{
	"read": {}, "ls": {}, "cat": {}, "pwd": {},
	"find": {}, "grep": {}, "ffgrep": {}, "fffind": {},
	"head": {}, "tail": {}, "stat": {},
}

type Options struct {
	ScopedBankID string
}

type RetainInput struct {
	BankID     string   `json:"bank_id,omitempty" jsonschema:"Target bank ID (optional when server is scoped to a single bank)"`
	Content    string   `json:"content" jsonschema:"Fact, decision, lesson, or tool event summary to persist"`
	DocumentID string   `json:"document_id,omitempty" jsonschema:"Optional source document or turn identifier"`
	Timestamp  string   `json:"timestamp,omitempty" jsonschema:"Optional RFC3339 timestamp"`
	Tags       []string `json:"tags,omitempty" jsonschema:"Optional classification tags"`
	ToolName   string   `json:"tool_name,omitempty" jsonschema:"Optional tool name for post-tool ambient capture filtering"`
}

type RetainOutput struct {
	Success     bool   `json:"success"`
	BankID      string `json:"bank_id"`
	FactsCount  int    `json:"facts_count"`
	ContentHash string `json:"content_hash,omitempty"`
	Skipped     bool   `json:"skipped,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type RecallInput struct {
	BankID             string   `json:"bank_id,omitempty" jsonschema:"Target bank ID (optional when server is scoped to a single bank)"`
	Query              string   `json:"query" jsonschema:"Search query"`
	Budget             int      `json:"budget,omitempty" jsonschema:"Maximum number of memories to return (1-100)"`
	Types              []string `json:"types,omitempty" jsonschema:"Optional memory type filter: world, experience, observation"`
	Tags               []string `json:"tags,omitempty" jsonschema:"Optional tag filter"`
	PreferObservations bool     `json:"prefer_observations,omitempty" jsonschema:"Boost consolidated observations ahead of raw facts"`
}

type RecallOutput struct {
	BankID  string            `json:"bank_id"`
	Results []db.RecallResult `json:"results"`
}

type ReflectInput struct {
	BankID  string `json:"bank_id,omitempty" jsonschema:"Target bank ID (optional when server is scoped to a single bank)"`
	Query   string `json:"query" jsonschema:"Question to synthesize from verified observations and history"`
	Context string `json:"context,omitempty" jsonschema:"Optional task context"`
	Budget  int    `json:"budget,omitempty" jsonschema:"Maximum number of observations to inspect (1-100)"`
}

type ReflectOutput struct {
	BankID  string   `json:"bank_id"`
	Text    string   `json:"text"`
	BasedOn []string `json:"based_on"`
}

type PrepareInput struct {
	BankID string `json:"bank_id,omitempty" jsonschema:"Target bank ID (optional when server is scoped to a single bank)"`
	Task   string `json:"task" jsonschema:"Incoming user prompt or task description"`
	Budget int    `json:"budget,omitempty" jsonschema:"Maximum memories to assemble (default 5, max 20)"`
}

type PrepareOutput struct {
	BankID   string              `json:"bank_id"`
	Skipped  bool                `json:"skipped,omitempty"`
	Context  string              `json:"context"`
	Memories []db.RecallResult   `json:"memories"`
	Mappings []db.ContextMapping `json:"mappings,omitempty"`
}

type StatusInput struct {
	BankID string `json:"bank_id,omitempty" jsonschema:"Target bank ID (optional when server is scoped to a single bank)"`
}

type StatusOutput struct {
	BankID               string `json:"bank_id"`
	Name                 string `json:"name"`
	Available            bool   `json:"available"`
	Version              string `json:"version"`
	FactsCount           int    `json:"facts_count"`
	ObservationsCount    int    `json:"observations_count"`
	ContextMappingsCount int    `json:"context_mappings_count"`
}

type adapter struct {
	version string
	manager *db.Manager
	opts    Options
}

// WHY: Keep the MCP surface deliberately limited to retain, recall, reflect,
// prepare, and status; destructive operations (e.g. bank deletion) and
// cross-bank access outside the authorized scope are never exposed.
func New(version string, manager *db.Manager, opts Options) *mcp.Server {
	a := &adapter{
		version: version,
		manager: manager,
		opts:    Options{ScopedBankID: strings.TrimSpace(opts.ScopedBankID)},
	}
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "bubo-memory",
		Version: version,
	}, nil)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "retain",
		Description: "Persist facts, decisions, lessons, or filtered ambient tool observations into the project bank",
	}, a.handleRetain)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "recall",
		Description: "Retrieve relevant project knowledge using hybrid vector, BM25, and entity-graph RRF recall",
	}, a.handleRecall)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "reflect",
		Description: "Synthesize grounded answers with verifiable based_on citations from observations and supersession history",
	}, a.handleReflect)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "prepare",
		Description: "Assemble bounded, delimited project memory context for an incoming task or session restore",
	}, a.handlePrepare)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "status",
		Description: "Inspect bank availability and basic memory diagnostics",
	}, a.handleStatus)

	return srv
}

// WHY: Serve the same 5-tool MCP surface over Streamable HTTP (/mcp) while
// enforcing optional per-session bank scoping via ?bank_id= or X-Bubo-Bank
// at the outer HTTP boundary before protocol framing.
func NewHTTPHandler(version string, manager *db.Manager, opts Options) http.Handler {
	defaultScope := strings.TrimSpace(opts.ScopedBankID)
	defaultSrv := New(version, manager, Options{ScopedBankID: defaultScope})
	streamable := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		scoped, ok := resolveHTTPBankScope(r, manager, defaultScope)
		if !ok {
			return nil
		}
		if scoped == defaultScope {
			return defaultSrv
		}
		return New(version, manager, Options{ScopedBankID: scoped})
	}, nil)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := resolveHTTPBankScope(r, manager, defaultScope); !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid or unauthorized bank_id"}`))
			return
		}
		streamable.ServeHTTP(w, r)
	})
}

func resolveHTTPBankScope(r *http.Request, manager *db.Manager, defaultScope string) (string, bool) {
	scoped := defaultScope
	for _, candidate := range []string{
		strings.TrimSpace(r.Header.Get("X-Bubo-Bank")),
		strings.TrimSpace(r.URL.Query().Get("bank_id")),
	} {
		if candidate == "" {
			continue
		}
		if scoped != "" && candidate != scoped {
			return "", false
		}
		scoped = candidate
	}
	if scoped == defaultScope {
		return scoped, true
	}
	if _, err := manager.GetBank(scoped); err != nil {
		return "", false
	}
	return scoped, true
}

func (a *adapter) resolveBank(requested string) (string, error) {
	bankID := strings.TrimSpace(requested)
	if a.opts.ScopedBankID != "" {
		if bankID == "" {
			bankID = a.opts.ScopedBankID
		} else if bankID != a.opts.ScopedBankID {
			return "", fmt.Errorf("%w: session is scoped to %q, cannot access %q", ErrUnauthorizedBank, a.opts.ScopedBankID, bankID)
		}
	}
	if bankID == "" {
		return "", db.ErrInvalidBankID
	}
	if _, err := a.manager.GetBank(bankID); err != nil {
		return "", err
	}
	return bankID, nil
}

func jsonToolResult[T any](out T) (*mcp.CallToolResult, T, error) {
	body, err := json.Marshal(out)
	if err != nil {
		return nil, out, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(body)}},
	}, out, nil
}

func redactInlineSecrets(text string) string {
	return inlineSecretPattern.ReplaceAllStringFunc(text, logger.RedactSecret)
}

func (a *adapter) handleRetain(ctx context.Context, _ *mcp.CallToolRequest, args RetainInput) (*mcp.CallToolResult, RetainOutput, error) {
	bankID, err := a.resolveBank(args.BankID)
	if err != nil {
		return nil, RetainOutput{}, err
	}
	if tool := strings.ToLower(strings.TrimSpace(args.ToolName)); tool != "" {
		if _, skip := filteredReadOnlyTools[tool]; skip {
			return jsonToolResult(RetainOutput{
				Success: true,
				BankID:  bankID,
				Skipped: true,
				Reason:  "filtered_read_only_tool",
			})
		}
	}
	content := strings.TrimSpace(redactInlineSecrets(args.Content))
	if content == "" || len(content) > maxContentBytes {
		return nil, RetainOutput{}, fmt.Errorf("content must be between 1 and %d bytes", maxContentBytes)
	}
	timestamp := strings.TrimSpace(args.Timestamp)
	if timestamp != "" {
		if _, err := time.Parse(time.RFC3339, timestamp); err != nil {
			return nil, RetainOutput{}, fmt.Errorf("invalid RFC3339 timestamp: %w", err)
		}
	}
	if len(args.Tags) > maxTags {
		return nil, RetainOutput{}, fmt.Errorf("tags cannot exceed %d entries", maxTags)
	}
	for _, tag := range args.Tags {
		if !validTag.MatchString(tag) {
			return nil, RetainOutput{}, fmt.Errorf("invalid tag %q", tag)
		}
	}
	docID := strings.TrimSpace(args.DocumentID)
	if docID == "" {
		docID = "doc_" + uuid.Must(uuid.NewV7()).String()
	}
	// WHY: Explicit MCP retain is atomic: one content string is one fact, so
	// paths, URLs, and dotted identifiers round-trip intact. Sentence
	// decomposition stays on the HTTP transcript-ingest path (Extract).
	facts := retain.Single(docID, content)
	for i := range facts {
		facts[i].MentionedAt = timestamp
		facts[i].Tags = args.Tags
	}
	if err := a.manager.RetainAndConsolidate(ctx, bankID, facts, nil); err != nil {
		return nil, RetainOutput{}, err
	}
	sum := sha256.Sum256([]byte(facts[0].Text))
	return jsonToolResult(RetainOutput{
		Success:     true,
		BankID:      bankID,
		FactsCount:  len(facts),
		ContentHash: hex.EncodeToString(sum[:]),
	})
}

func (a *adapter) handleRecall(_ context.Context, _ *mcp.CallToolRequest, args RecallInput) (*mcp.CallToolResult, RecallOutput, error) {
	bankID, err := a.resolveBank(args.BankID)
	if err != nil {
		return nil, RecallOutput{}, err
	}
	results, err := a.manager.Recall(bankID, db.RecallQuery{
		Query:              args.Query,
		Budget:             db.NewFlexBudget(args.Budget),
		Types:              args.Types,
		Tags:               args.Tags,
		PreferObservations: args.PreferObservations,
	})
	if err != nil {
		return nil, RecallOutput{}, err
	}
	return jsonToolResult(RecallOutput{
		BankID:  bankID,
		Results: results,
	})
}

func (a *adapter) handleReflect(_ context.Context, _ *mcp.CallToolRequest, args ReflectInput) (*mcp.CallToolResult, ReflectOutput, error) {
	bankID, err := a.resolveBank(args.BankID)
	if err != nil {
		return nil, ReflectOutput{}, err
	}
	resp, _, err := a.manager.Reflect(bankID, db.ReflectRequest{
		Query:   args.Query,
		Context: args.Context,
		Budget:  db.NewFlexBudget(args.Budget),
	})
	if err != nil {
		return nil, ReflectOutput{}, err
	}
	return jsonToolResult(ReflectOutput{
		BankID:  bankID,
		Text:    resp.Text,
		BasedOn: resp.BasedOn,
	})
}

func (a *adapter) handlePrepare(_ context.Context, _ *mcp.CallToolRequest, args PrepareInput) (*mcp.CallToolResult, PrepareOutput, error) {
	bankID, err := a.resolveBank(args.BankID)
	if err != nil {
		return nil, PrepareOutput{}, err
	}
	task := strings.TrimSpace(args.Task)
	if !consolidation.Eligible(task) {
		return jsonToolResult(PrepareOutput{
			BankID:   bankID,
			Skipped:  true,
			Context:  "",
			Memories: []db.RecallResult{},
		})
	}

	budget := args.Budget
	if budget <= 0 {
		budget = defaultPrepLimit
	} else if budget > maxPrepLimit {
		budget = maxPrepLimit
	}
	memories, err := a.manager.Recall(bankID, db.RecallQuery{
		Query:              task,
		Budget:             db.NewFlexBudget(budget),
		PreferObservations: true,
	})
	if err != nil {
		return nil, PrepareOutput{}, err
	}
	terms := []string{task}
	for _, m := range memories {
		terms = append(terms, m.Text)
	}
	mappings, err := a.manager.RelevantContextMappings(bankID, terms...)
	if err != nil {
		return nil, PrepareOutput{}, err
	}

	var b strings.Builder
	if len(memories) > 0 || len(mappings) > 0 {
		fmt.Fprintf(&b, "<bubo_memory bank=%q>\n", bankID)
		for _, m := range memories {
			fmt.Fprintf(&b, "- [%s id=%s] %s\n", m.Type, m.ID, m.Text)
		}
		if glossary := db.FormatContextPrompt(mappings); glossary != "" {
			fmt.Fprintf(&b, "Glossary:\n%s\n", glossary)
		}
		b.WriteString("</bubo_memory>")
	}
	return jsonToolResult(PrepareOutput{
		BankID:   bankID,
		Context:  b.String(),
		Memories: memories,
		Mappings: mappings,
	})
}

func (a *adapter) handleStatus(_ context.Context, _ *mcp.CallToolRequest, args StatusInput) (*mcp.CallToolResult, StatusOutput, error) {
	bankID, err := a.resolveBank(args.BankID)
	if err != nil {
		return nil, StatusOutput{}, err
	}
	status, err := a.manager.BankStatus(bankID)
	if err != nil {
		return nil, StatusOutput{}, err
	}
	return jsonToolResult(StatusOutput{
		BankID:               status.ID,
		Name:                 status.Name,
		Available:            status.Available,
		Version:              a.version,
		FactsCount:           status.FactsCount,
		ObservationsCount:    status.ObservationsCount,
		ContextMappingsCount: status.ContextMappingsCount,
	})
}
