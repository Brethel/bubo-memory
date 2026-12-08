# BUBO: The Minimal Biomimetic Memory Engine

> *"Hephaestus built Bubo out of brass and gold, giving the owl all the wisdom of Athena without the Olympian drama."*  
> — *Clash of the Titans (1981)*

---

## 1. Executive Summary & Problem Statement

### 1.1 The Diagnosis [✅ Certain]

Hindsight proved that **biomimetic memory** (episodic facts consolidating bottom-up into semantic beliefs with proof counts and history) solves AI agent amnesia. 

Unfortunately, Hindsight suffered from extreme enterprise bloat:
- **1,348,954 lines of code** across 4,460 files.
- Monorepo containing 5 runtimes: Python (FastAPI), TypeScript (Next.js 93k lines), Rust (CLI 20k lines), Go (generated client), Node.js (lifecycle manager).
- Separate background polling worker process (`hindsight-worker`).
- Dual-dialect Alembic migrations supporting **Oracle 23ai** and PostgreSQL with pgvector.
- 27 custom LLM provider adapters, OAuth lockfiles, and Claude Code/Cursor scraping harnesses.
- 50 separate framework integrations doing identical HTTP calls.
- 66 KB `.env.example` file (996 lines).
- Microsecond SQL query tuning for a system where 98% of wall-clock latency is remote LLM HTTP calls.

### 1.2 The Remedy: Project Bubo

**Bubo** is a ruthless distillation of the biomimetic memory engine into a **single static binary** written in **Go** backed by **SQLite3**.

- **Zero External Dependencies**: Single binary executable (`bubo`). No Python, Node, Postgres, or Docker daemon required.
- **Physical Multi-Project Database Isolation**: Every bank/project is an **autonomous SQLite database file** (`{data_dir}/{bank_id}.db`). Zero cross-project context pollution, zero lock contention.
- **Dynamic Provider Negotiation (Zero Static Envvars)**: Bubo accepts active provider configurations via per-request `X-LLM-*` headers, dynamically adapting when the harness switches models. Zero daemon restarts.
- **Native MCP Server**: Five scoped, non-destructive MCP tools (`retain`, `recall`, `reflect`, `prepare`, `status`) over stdio (`-mcp`) or Streamable HTTP (`/mcp`), with per-session bank authorization (`-mcp-bank`, `?bank_id=`, `X-Bubo-Bank`). Existing Hindsight client SDKs keep working unchanged over `/v1/`.
- **Progressive Structured Diagnostics**: Built-in JSON structured logging (`log/slog`) with Correlation-IDs, 3 verbosity tiers (`INFO`, `DEBUG`, `TRACE`), and guaranteed secret redaction.
- **Fast Local IPC**: Native Unix Domain Socket (`.sock`) with POSIX 0600 permissions, plus loopback TCP.
- **SQLite3 Data Store**: WAL mode, FTS5 for BM25 text search, BLOB storage for vector embeddings, and recursive CTEs for entity graph navigation.
- **Contract Compatibility**: 100% drop-in wire-compatible with the Hindsight v1 API for `/retain`, `/recall`, `/reflect`, and bank CRUD. Existing client SDKs work unchanged.
- **Resource Footprint**: <15 MB RAM idle (vs ~2 GB for the Hindsight Docker stack). Sub-millisecond internal database latency.

---

## 2. System Architecture

```
                  ┌────────────────────────────────────────────────────────┐
                  │                 CLIENT / AGENT                         │
                  │  (Python SDK / TS SDK / LangGraph / Curl / Raw HTTP)   │
                  └──────────────────────────┬─────────────────────────────┘
                                             │
                       ┌─────────────────────┴─────────────────────┐
                       │                                           │
                       ▼                                           ▼
             Unix Domain Socket                               Loopback TCP
             unix:///tmp/bubo.sock                        http://127.0.0.1:28268
          (POSIX 0600 File Security)                     (Container / Remote Dev)
                       │                                           │
                       └─────────────────────┬─────────────────────┘
                                             │ (Propagates X-Correlation-ID & X-LLM-* Headers)
                                             ▼
        ┌────────────────────────────────────────────────────────────────────────┐
        │                             BUBO CORE                                  │
        │                                                                        │
        │  [ HTTP / REST Router (Standard Library net/http) ]                     │
        │    • POST /v1/default/banks/{id}/memories         (Retain)             │
        │    • POST /v1/default/banks/{id}/memories/recall  (Recall)             │
        │    • POST /v1/default/banks/{id}/reflect          (Reflect)            │
        │    • Bank CRUD & Health Probes                                         │
        │                                                                        │
        │  [ Middleware Pipeline ]                                               │
        │    • Correlation-ID Injector (UUID v7)                                 │

        │    • Progressive Structured Logger (log/slog: INFO/DEBUG/TRACE)        │
        │    • Dynamic LLM Context Resolver (Header -> Meta DB -> Ollama)        │
        │    • Lightweight Context Map Resolver (aliases -> canonical terms)     │
        │                                                                        │
        │  ┌────────────────────────┐         ┌───────────────────────────────┐  │
        │  │ Retain & Extraction    │         │ Epistemic Consolidator        │  │
        │  │ • LLM Fact Extraction  │         │ • "The Memory That Learns"    │  │
        │  │ • Entity & Date Parser │         │ • Nearest-Obs Candidate Match │  │
        │  │ • Vector Embeddings    │         │ • Belief Triage (LLM)         │  │
        │  └───────────┬────────────┘         │ • Proof & History Accounting  │  │
        │              │                      └───────────────┬───────────────┘  │
        │              ▼                                      ▼                  │
        │  ┌──────────────────────────────────────────────────────────────────┐  │
        │  │ Hybrid Recall Engine (Reciprocal Rank Fusion - RRF k=60)         │  │
        │  │  Arm 1: In-Memory / Vector Cosine Distance                       │  │
        │  │  Arm 2: SQLite FTS5 BM25 Full-Text Search                        │  │
        │  │  Arm 3: 2-Hop Entity Co-occurrence Graph                         │  │
        │  │  Arm 4: Temporal Window Filtering                                │  │
        │  └──────────────────────────────────┬───────────────────────────────┘  │
        │                                     │                                  │
        │  ┌──────────────────────────────────▼───────────────────────────────┐  │
        │  │ DBManager (Thread-Safe Lazy Connection & Schema Registry)        │  │
        │  │ Path Traversal Sanitizer: ^[a-zA-Z0-9_\-]+$                      │  │
        │  └──────────────────────────────────┬───────────────────────────────┘  │
        └─────────────────────────────────────┼──────────────────────────────────┘
                                              │
                      ┌───────────────────────┴───────────────────────┐
                      ▼                                               ▼
         ┌─────────────────────────┐                     ┌─────────────────────────┐
         │ project_frontend.db     │                     │ project_backend.db      │
         │ (WAL Mode, mode 0600)   │                     │ (WAL Mode, mode 0600)   │
         │ • facts                 │                     │ • facts                 │
         │ • observations          │                     │ • observations          │
         │ • memory_fts (FTS5)     │                     │ • memory_fts (FTS5)     │
         │ • entity_links (Graph)  │                     │ • entity_links (Graph)  │
         └─────────────────────────┘                     └─────────────────────────┘
```

---

## 3. Technology Stack & Dependencies

| Layer | Selection | Justification |
| :--- | :--- | :--- |
| **Language** | Go 1.22+ | Compiles to single static binary, zero runtime baggage, superior concurrency primitives (channels/goroutines). |
| **HTTP Transport** | `net/http` (Go standard library) | Go 1.22+ supports method + path pattern matching natively (`POST /v1/...`). Zero third-party router dependency required. |
| **Database** | SQLite3 (`mattn/go-sqlite3` or `modernc.org/sqlite`) | In-process, rock-solid, zero-maintenance. Run with `_journal_mode=WAL` and `_busy_timeout=5000`. |
| **Multi-Tenancy** | Database-per-project (`{bank_id}.db`) | Physical disk isolation, zero lock contention, zero blast radius, microsecond localized scans. |
| **Text Search** | SQLite `FTS5` extension | Standard BM25 ranking built directly into SQLite. Zero external Elasticsearch/Typesense overhead. |
| **Vector Math** | Pure Go float32 SIMD/Loop Cosine Similarity | For typical agent memory banks (<50k facts), scanning 50k vectors in Go takes <4 ms. Embeddings stored as raw IEEE 754 float32 byte arrays in SQLite BLOBs. |
| **Logging** | Go `log/slog` (Standard Library) | Zero-alloc structured JSON logging. Native support for log levels, correlation IDs, and attribute redaction. |
| **LLM Client** | Unified OpenAI-compatible HTTP client | Dynamic per-request client resolving endpoint, model, and auth header in-flight. |
| **BDD Testing** | `cucumber/godog` via `go test` | Map Gherkin blocks directly into `features/*.feature`. Matches spec verbatim, keeps plain-text specs as executable source of truth, and isolates scenario state via per-scenario struct receivers (avoiding global state races across parallel SQLite banks). |

---

## 4. Multi-Project Database Architecture

Instead of sharing a monolithic SQLite file across all projects, Bubo implements **physical database isolation**:

### 4.1 Advantages of File-Per-Project (`{bank_id}.db`)

1. **Zero Lock Contention**: SQLite in WAL mode permits concurrent readers, but **strictly one writer per database file**. Shoving 10 projects into one file creates serialization bottlenecks on `sqlite3_busy`. Separate files enable 10 concurrent writers across 10 projects with zero contention.
2. **Zero Context Pollution**: Physical filesystem boundaries prevent cross-tenant memory leakage. It is architecturally impossible for a bug in a SQL `WHERE` clause to pull Project Alpha's secrets into Project Beta's recall.
3. **Linear Vector Scan Performance**: Cosine scans only inspect the target project's working set (e.g. 1,000 facts) rather than filtering through 100,000 cross-tenant rows. Scan time drops from ~8 ms to <0.2 ms.
4. **Portability & Worktree Integration**: 
   - Global Daemon Mode: Stores databases in `$HOME/.local/share/bubo/banks/{bank_id}.db`.
   - Local Project Mode: Stores database directly in git worktrees: `./.bubo/memory.db`.
   - Backup / Archival: Archiving or deleting a project is simply `rm project.db` or `cp project.db /backup/`.

### 4.2 SQLite3 Per-Project Schema (`bubo_schema.sql`)

Because each database file is dedicated to a single bank, tables do not require `bank_id` foreign keys or compound indexes.

```sql
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;
PRAGMA synchronous = NORMAL;

-- 1. Bank Metadata & Default Settings
CREATE TABLE IF NOT EXISTS meta (
    key TEXT PRIMARY KEY,
    value TEXT
);

-- 2. Episodic Facts (Raw retained units)
CREATE TABLE IF NOT EXISTS facts (
    id TEXT PRIMARY KEY,
    document_id TEXT,
    text TEXT NOT NULL,
    fact_type TEXT NOT NULL CHECK (fact_type IN ('world', 'experience')),
    embedding BLOB, -- Packed IEEE 754 float32 byte slice
    event_date DATETIME,
    mentioned_at DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    metadata JSON DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_facts_doc ON facts(document_id);
CREATE INDEX IF NOT EXISTS idx_facts_date ON facts(mentioned_at);

-- 3. Consolidated Observations ("The Memory That Learns")
CREATE TABLE IF NOT EXISTS observations (
    id TEXT PRIMARY KEY,
    text TEXT NOT NULL,
    proof_count INTEGER DEFAULT 1,
    embedding BLOB,
    history JSON DEFAULT '[]', -- Array of {timestamp, old_text, reason}
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 4. Full-Text Search (FTS5) for BM25
CREATE VIRTUAL TABLE IF NOT EXISTS memory_fts USING fts5(
    id UNINDEXED,
    kind UNINDEXED, -- 'fact' or 'observation'
    text,
    tokenize = 'porter unicode61'
);

-- 5. Entity Graph
CREATE TABLE IF NOT EXISTS entity_links (
    entity_name TEXT NOT NULL,
    memory_id TEXT NOT NULL,
    PRIMARY KEY (entity_name, memory_id)
);
CREATE INDEX IF NOT EXISTS idx_entity_lookup ON entity_links(entity_name);

-- 6. Lightweight per-bank context aliases and glossary notes
-- Descriptive only: no policy, permission, state-machine, or action-trigger data.
CREATE TABLE IF NOT EXISTS context_map (
    alias TEXT PRIMARY KEY,
    canonical TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'entity', -- 'entity', 'term', or 'system'
    note TEXT DEFAULT '',
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

### 4.3 Connection & Lifecycle Management (`DBManager`)

```go
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	_ "github.com/mattn/go-sqlite3"
)

var validBankID = regexp.MustCompile(`^[a-zA-Z0-9_\-]+$`)

type DBManager struct {
	dataDir string
	mu      sync.RWMutex
	dbs     map[string]*sql.DB
}

func NewDBManager(dataDir string) (*DBManager, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &DBManager{
		dataDir: dataDir,
		dbs:     make(map[string]*sql.DB),
	}, nil
}

// GetDB retrieves or opens the dedicated SQLite database for bankID.
func (m *DBManager) GetDB(bankID string) (*sql.DB, error) {
	// Guard against directory traversal attacks (e.g. bank_id = "../../etc/passwd")
	if !validBankID.MatchString(bankID) {
		return nil, fmt.Errorf("invalid bank_id %q: must be alphanumeric, hyphen, or underscore", bankID)
	}

	m.mu.RLock()
	db, exists := m.dbs[bankID]
	m.mu.RUnlock()
	if exists {
		return db, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if db, exists := m.dbs[bankID]; exists {
		return db, nil
	}

	dbPath := filepath.Join(m.dataDir, fmt.Sprintf("%s.db", bankID))
	dsn := fmt.Sprintf("file:%s?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=ON", dbPath)

	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db %s: %w", dbPath, err)
	}

	if err := initSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("init schema for %s: %w", bankID, err)
	}

	m.dbs[bankID] = db
	return db, nil
}
```

---

## 5. Dynamic LLM Negotiation (Zero Static Envvars)

Hindsight bloated to 27 provider implementations because it attempted to scrape host CLI tokens and maintain stateful auth caches. Bubo eliminates all static environment variables by letting the caller pass the active runtime configuration dynamically.

### 5.1 Resolution Hierarchy

> **Implementation note (2026-12-01):** only step 1 (per-request headers) is implemented. Bank-stored provider credentials and the zero-config Ollama default were evaluated during dogfooding (GAPS #10) and **rejected**: local runs must never make unrequested outbound calls or persist secrets. Header-less requests use deterministic local extraction/consolidation/reflect.

For every operation requiring an LLM (Fact Extraction, Embedding, Consolidation, Reflect):
1. **Per-Request Headers**: The harness sends the currently active model and base URL via HTTP headers:
   - `X-LLM-Base-URL`: Endpoint (e.g., `https://api.openai.com/v1`, `https://api.deepseek.com/v1`, `http://localhost:11434/v1`)
   - `X-LLM-Model`: Model identifier (e.g., `gpt-4o-mini`, `deepseek-chat`, `llama3.2`)
   - `X-LLM-Key`: Bearer token (sanitized from all logs)
2. **Bank Configuration**: If headers are absent, Bubo queries the bank's SQLite `meta` table (set during `PUT /v1/default/banks/{id}`).
3. **Zero-Config Local Default**: If neither is provided, Bubo defaults to local Ollama (`http://127.0.0.1:11434/v1`, `llama3.2`).

```go
type LLMConfig struct {
	BaseURL string
	Model   string
	APIKey  string
}

func ResolveLLMConfig(r *http.Request, db *sql.DB) LLMConfig {
	// 1. Per-request dynamic headers (Primary)
	if base := r.Header.Get("X-LLM-Base-URL"); base != "" {
		return LLMConfig{
			BaseURL: base,
			Model:   r.Header.Get("X-LLM-Model"),
			APIKey:  r.Header.Get("X-LLM-Key"),
		}
	}

	// 2. Bank metadata table
	if db != nil {
		var base, model, key string
		_ = db.QueryRow("SELECT value FROM meta WHERE key = 'llm_base_url'").Scan(&base)
		_ = db.QueryRow("SELECT value FROM meta WHERE key = 'llm_model'").Scan(&model)
		_ = db.QueryRow("SELECT value FROM meta WHERE key = 'llm_api_key'").Scan(&key)
		if base != "" {
			return LLMConfig{BaseURL: base, Model: model, APIKey: key}
		}
	}

	// 3. Zero-config fallback
	return LLMConfig{BaseURL: "http://127.0.0.1:11434/v1", Model: "llama3.2"}
}
```

### 5.2 Universal Bearer Token Semantics (API Keys & Browser OAuth)

Bubo treats `X-LLM-Key` as an **opaque bearer token**. It does not know or care whether the credential originated from a developer console (`sk-...`) or a browser OAuth login (e.g., Google Gemini / Antigravity `ya29...`):

1. **Zero OAuth in Bubo**: The client harness manages browser logins, token refresh loops, and OAuth callbacks.
2. **Standard Forwarding**: Bubo injects the token verbatim into the upstream HTTP call: `Authorization: Bearer <X-LLM-Key>`.
3. **OpenAI Wire Compatibility**: Modern providers (including Google Gemini via `https://generativelanguage.googleapis.com/v1beta/openai/`) natively accept standard OpenAI `/chat/completions` and `/embeddings` requests authorized with Bearer tokens.
4. **401 Token Expiry Propagation**: If the upstream provider rejects an expired token with `401 Unauthorized`, Bubo propagates the 401 response directly back to the harness. The harness refreshes its OAuth token and replays the request. Bubo remains completely stateless.

---

## 6. Progressive Structured Observability & Diagnostics

Bubo enforces strict production observability using Go's standard `log/slog` with zero third-party logging packages.

### 6.1 Core Observability Invariants

1. **Traceability via Correlation-IDs**: Every request receives or generates an `X-Correlation-ID` (time-ordered UUID v7) at ingress. The correlation ID propagates through every function call, goroutine, and log line.

2. **Secret Sanitization**: Keys, tokens, passwords, and sensitive headers (`X-LLM-Key`, `Authorization`) are strictly redacted (`sk-****1234`) before writing to the log stream.
3. **Immediate Logging in Catch Blocks**: Any error logs immediately at the point of failure with state capture and stack traces.

### 6.2 Progressive Verbosity Tiers

Configured via CLI flag (`--log-level=info|debug|trace` or `-v` / `-vv`):

| Level | Flag | Included Telemetry | Example Log Event |
| :--- | :--- | :--- | :--- |
| **INFO** (Level 0) | *(default)* | Request started/finished, status codes, bank ID, total latency, unhandled errors. | `{"time":"...","level":"INFO","msg":"request completed","correlation_id":"a8b3...","bank_id":"proj_x","method":"POST","path":"/recall","status":200,"duration_ms":1.4}` |
| **DEBUG** (Level 1) | `-v` / `--verbose` | Fact extraction counts, vector cosine timing, FTS match counts, SQLite transaction duration. | `{"time":"...","level":"DEBUG","msg":"hybrid search completed","correlation_id":"a8b3...","vector_hits":5,"fts_hits":3,"graph_hits":2,"fused_hits":6,"cosine_scan_ms":0.18}` |
| **TRACE** (Level 2) | `-vv` | Sanitized prompt contents, raw LLM token metrics, RRF rank fusion score matrix, epistemic triage action breakdowns. | `{"time":"...","level":"TRACE","msg":"epistemic triage evaluated","correlation_id":"a8b3...","action":"supersedes","target_obs_id":"obs_01","proof_count":3,"prompt_tokens":340}` |

```go
package logger

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
)

type correlationKey struct{}

// CorrelationMiddleware guarantees every request has a correlation ID.
func CorrelationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corrID := r.Header.Get("X-Correlation-ID")
		if corrID == "" {
			corrID = uuid.Must(uuid.NewV7()).String()
		}

		w.Header().Set("X-Correlation-ID", corrID)

		ctx := context.WithValue(r.Context(), correlationKey{}, corrID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RedactSecret masks sensitive tokens (e.g. sk-1234567890abcdef -> sk-****cdef).
func RedactSecret(secret string) string {
	if len(secret) <= 8 {
		return "****"
	}
	return secret[:3] + "****" + secret[len(secret)-4:]
}
```

---

## 7. Wire-Compatible API Contracts

To ensure complete client drop-in compatibility, Bubo implements the exact HTTP wire formats expected by Hindsight clients.

### 7.1 Retain: `POST /v1/default/banks/{bank_id}/memories`

#### Request Payload
```json
{
  "items": [
    {
      "content": "Alice reported that the production database was switched from PostgreSQL to SQLite on March 15.",
      "context": "Slack standup discussion",
      "document_id": "doc_slack_20240315",
      "timestamp": "2024-03-15T10:00:00Z",
      "tags": ["infra", "database"]
    }
  ],
  "async": false
}
```

#### Response Payload (`200 OK`)
```json
{
  "success": true,
  "bank_id": "agent_production",
  "items_count": 1,
  "async": false
}
```

---

### 7.2 Recall: `POST /v1/default/banks/{bank_id}/memories/recall`

#### Request Payload
```json
{
  "query": "What database are we using in production?",
  "budget": 5,
  "types": ["world", "experience", "observation"],
  "prefer_observations": true,
  "tags": ["infra"]
}
```

#### Response Payload (`200 OK`)
```json
{
  "results": [
    {
      "id": "obs_01HZX8...",
      "text": "The production database is SQLite (migrated from PostgreSQL on March 15).",
      "type": "observation",
      "document_id": "doc_slack_20240315",
      "mentioned_at": "2024-03-15T10:00:00Z",
      "tags": ["infra"],
      "metadata": {
        "proof_count": 3
      },
      "source_fact_ids": ["fact_01HZX1...", "fact_01HZX2..."]
    }
  ]
}
```

---

### 7.3 Reflect: `POST /v1/default/banks/{bank_id}/reflect`

#### Request Payload
```json
{
  "query": "Should I run an ALTER TABLE command on the PostgreSQL cluster?",
  "context": "Preparing database migration script",
  "budget": 5
}
```

#### Response Payload (`200 OK`)
```json
{
  "text": "No. The production database was migrated from PostgreSQL to SQLite on March 15. PostgreSQL is no longer in use.",
  "based_on": ["obs_01HZX8..."]
}
```

---

### 7.4 Bank Management & Health

- `GET /health` -> `{"status": "ok", "version": "bubo-0.1.0"}`
- `PUT /v1/default/banks/{bank_id}` -> `{"id": "...", "name": "..."}`
- `GET /v1/default/banks/{bank_id}` -> `{"id": "...", "name": "..."}`
- `DELETE /v1/default/banks/{bank_id}` -> `{"success": true}` (unlinks and deletes `{bank_id}.db`)
- `GET /v1/default/banks/{bank_id}/context-map` -> descriptive aliases, canonical names, and notes for that bank
- `PUT /v1/default/banks/{bank_id}/context-map` -> create or replace one validated descriptive context mapping

Context mappings are strictly descriptive. Bubo must reject or ignore attempts to store policy rules, permissions, state machines, or action triggers in `context_map`. During retain/extraction, aliases resolve to canonical entity names before `entity_links` are written. Recall and reflect inject only mappings matching query terms or selected candidates; they never dump the full table into prompts.

### 7.5 Native MCP Server (`-mcp` stdio & `/mcp` Streamable HTTP)

Bubo embeds an MCP server built on the official Go MCP SDK with a deliberately small, non-destructive tool surface:

| Tool | Responsibility |
| :--- | :--- |
| `retain` | Persist facts, decisions, lessons, or ambient tool events (routine read-only tools filtered; inline secrets redacted) |
| `recall` | Retrieve relevant project knowledge (hybrid BM25 + vector + graph, RRF) |
| `reflect` | Synthesize grounded answers with verifiable `based_on` citations |
| `prepare` | Assemble bounded, delimited `<bubo_memory>` context for an incoming task; trivial prompts are skipped |
| `status` | Inspect bank availability and memory counts |

Bank selection is explicit and authorized per session: `-mcp-bank` (server-wide scope), `?bank_id=` (HTTP query), or `X-Bubo-Bank` (header). Cross-bank tool calls are rejected; destructive operations (bank deletion, raw SQL) are never exposed over MCP. MCP handlers delegate to the same `db.Manager`, extraction, and consolidation pipeline as the HTTP endpoints.

---

## 8. The Epistemic Consolidation Core ("The Memory That Learns")

This is the cognitive heart of Bubo.

When a new fact is retained, consolidation is selective rather than unconditional:
1. **Signal & Durability Gate**: Bubo classifies signal and durability before calling the LLM. Greetings, transient chatter, and facts below the configurable confidence/signal threshold skip consolidation triage and do not mutate `observations`.
2. **Candidate Similarity Gate**: For eligible facts, Bubo queries `{bank_id}.db` using cosine vector similarity and FTS5 BM25 for the top 5 existing observations. Bubo invokes the LLM Epistemic Update Prompt only when a candidate meets the minimum similarity threshold or the fact passes a novelty/durability check that justifies a new observation.
3. **Context Map Resolution**: Aliases in `context_map` normalize extracted entities to canonical names. Only mappings matching the fact, query, or selected candidates are included in retain, recall, and reflect prompts.
4. **Strict Verdict**: The LLM response must validate against a strict JSON schema with exactly one action: `new`, `confirms`, `supersedes`, or `unrelated`, plus only fields required for that action. Invalid verdicts fail without mutation.
   - `action: "new"`: Fact expresses novel durable knowledge -> Insert into `observations`.
   - `action: "confirms"`: Fact corroborates an existing observation -> Increment `proof_count`.
   - `action: "supersedes"`: Fact updates or contradicts an existing observation -> Update text, bump `proof_count`, and append prior text to `history` log.
   - `action: "unrelated"`: Fact is irrelevant or momentary noise -> Do not touch observations.
5. **Atomic Commit**: After strict validation, mutations to `observations`, `proof_count`, `history`, `memory_fts`, and `entity_links` commit inside one SQLite transaction on `{bank_id}.db`. Failed gates, invalid verdicts, or upstream errors leave all unchanged.

---

## 9. BDD Acceptance Features (Executable Specifications)

These Gherkin specifications define Bubo's feature requirements and will drive acceptance testing.

```gherkin
Feature: Bank Lifecycle, Physical File Separation, and Concurrency
  As an AI agent runtime
  I want memory banks to be stored in dedicated SQLite files
  So that projects never cross-pollinate, context is isolated, and concurrent writers do not block

  Scenario: Creating a bank initializes a dedicated database file
    Given Bubo is running with data directory "/tmp/bubo_data"
    When the client sends a PUT request to "/v1/default/banks/project_alpha" with name "Alpha Project"
    Then the response status should be 200
    And the file "/tmp/bubo_data/project_alpha.db" must exist on disk
    And the database should have WAL mode enabled

  Scenario: Path traversal injection is rejected
    When the client sends a PUT request to "/v1/default/banks/..%2F..%2Fetc%2Fpasswd"
    Then the response status should be 400
    And no file outside the data directory should be accessed or created

  Scenario: Physical database data isolation
    Given bank "project_alpha" exists in "project_alpha.db"
    And bank "project_beta" exists in "project_beta.db"
    When a fact "SuperSecretKey = 9999" is retained into "project_alpha"
    Then a recall query for "SuperSecretKey" in "project_beta" must return 0 results
    And a direct SQLite inspection of "project_beta.db" shows 0 records

  Scenario: Concurrent writes across separate projects do not lock
    Given bank "project_alpha" exists
    And bank "project_beta" exists
    When 5 concurrent retain requests are sent to "project_alpha"
    And 5 concurrent retain requests are sent to "project_beta" simultaneously
    Then all 10 requests should complete with status 200
    And zero "sqlite3_busy" or lock timeout errors should occur
```

```gherkin
Feature: Dynamic LLM Provider Negotiation
  As a developer switching models during agent sessions
  I want Bubo to adopt model and endpoint settings from per-request headers
  So that I never have to restart the daemon or manage static environment variables

  Scenario: Passing custom provider via request headers
    Given Bubo is listening on "unix:///tmp/bubo.sock"
    When a retain request is sent with headers:
      | Header           | Value                         |
      | X-LLM-Base-URL   | https://api.deepseek.com/v1   |
      | X-LLM-Model      | deepseek-chat                 |
      | X-LLM-Key        | sk-secret-12345               |
    Then Bubo must dispatch the fact extraction prompt to "https://api.deepseek.com/v1"
    And the request to DeepSeek must specify model "deepseek-chat"
    And the API key "sk-secret-12345" must be used for authorization
    And the key must be redacted in all internal logs

  Scenario: Passing browser OAuth access token (e.g. Gemini Antigravity)
    Given Bubo is listening on "unix:///tmp/bubo.sock"
    When a retain request is sent with headers:
      | Header           | Value                                                         |
      | X-LLM-Base-URL   | https://generativelanguage.googleapis.com/v1beta/openai/      |
      | X-LLM-Model      | gemini-2.0-flash                                              |
      | X-LLM-Key        | ya29.a0AfH6SMC...oauth-access-token...                        |
    Then Bubo must dispatch the call with header "Authorization: Bearer ya29.a0AfH6SMC...oauth-access-token..."
    And the token must be redacted in all internal logs

  Scenario: Upstream 401 token expiration propagation
    Given Bubo receives a request with an expired token in "X-LLM-Key"
    When upstream returns HTTP 401 Unauthorized
    Then Bubo must return HTTP 401 Unauthorized to the client harness
    And the response must carry the "X-Correlation-ID" for tracing
```

```gherkin
Feature: Progressive Structured Logging and Observability
  As a system engineer diagnosing memory operations
  I want structured JSON logs with correlation IDs and verbosity controls
  So that I can trace queries end-to-end without leaking API secrets

  Scenario: Generating and propagating correlation IDs
    When a request is submitted without an "X-Correlation-ID" header
    Then the response header must contain a valid UUID v7 "X-Correlation-ID"
    And every structured log entry generated by that request must contain the same "correlation_id"


  Scenario: Secret redaction in logs
    When a request is received with header "X-LLM-Key: sk-live-998877665544332211"
    Then the log stream must never contain "998877665544332211"
    And any log printing the token must show "sk-****2211"

  Scenario: Diagnostic telemetry at TRACE verbosity
    Given Bubo is running with flag "-vv"
    When an epistemic consolidation action is evaluated
    Then the log stream must record a TRACE entry containing:
      | key             | presence |
      | action          | required |
      | cosine_scan_ms  | required |
      | prompt_tokens   | required |
```

```gherkin
Feature: Retain and Fact Extraction
  As an AI agent
  I want conversations decomposed into atomic facts
  So that episodic memories can be indexed and queried

  Scenario: Decomposing a conversation turn into facts
    Given a memory bank "dev_bank" exists
    When the client retains:
      """
      I spoke with Bob today. We decided to rewrite the memory engine in Go because Python was too slow.
      """
    Then the facts table in "dev_bank.db" should contain:
      | fact_type   | text                                             |
      | experience  | User spoke with Bob today                        |
      | experience  | Team decided to rewrite the memory engine in Go  |
      | world       | Python was too slow                              |
    And full-text index "memory_fts" should index each extracted fact
    And entity "Bob" should be linked to the conversation memory
```

```gherkin
Feature: Epistemic Consolidation (The Memory That Learns)
  As an intelligent memory system
  I want observations to synthesize, evolve, and handle contradictions
  So that long-term agent beliefs mirror real-world updates

  Scenario: A novel fact creates a new observation
    Given an empty bank "learner_bank"
    When a fact "Dev server runs on port 8080" is retained
    Then an observation should be created with text "Dev server runs on port 8080"
    And its proof_count should be 1
    And its history array should be empty

  Scenario: A corroborating fact strengthens an observation
    Given an observation exists: "User prefers dark mode in all editors" with proof_count 1
    When a new fact "User set their IDE theme to dark mode" is retained
    Then no new observation should be created
    And the existing observation's proof_count should be incremented to 2

  Scenario: A contradictory fact supersedes an observation and logs history
    Given an observation exists: "Primary database is PostgreSQL" with proof_count 2
    When a new fact "Primary database was migrated to SQLite3" is retained
    Then the observation text should update to "Primary database is SQLite3"
    And its proof_count should be 3
    And its history JSON array should contain:
      | old_text                        | reason                          |
      | Primary database is PostgreSQL  | Migrated to SQLite3 on retain   |

  Scenario: Transient small-talk is ignored during consolidation
    Given an observation exists: "Server port is 8080"
    When a conversational fact "User said good morning" is retained
    Then the observation table should remain completely unchanged
```

```gherkin
Feature: Selective Consolidation Gating and Lightweight Context Mapping
  As an agent memory runtime
  I want low-signal facts skipped and aliases normalized
  So that consolidation stays durable, cheap, and context-aware

  Scenario: Ephemeral facts do not trigger consolidation
    Given an observation exists: "Server port is 8080"
    And the LLM triage call counter is 0
    When a conversational fact "User said good morning" is retained
    Then the LLM triage call counter should remain 0
    And the observation table should remain unchanged

  Scenario: Corroborating facts pass the similarity gate
    Given an observation exists: "User prefers dark mode in all editors"
    And a matching fact has similarity above the consolidation threshold
    When the corroborating fact is retained
    Then the LLM Epistemic Update Prompt should be called once
    And the existing observation proof_count should increment atomically

  Scenario: Contradictory facts supersede atomically
    Given an observation exists: "Primary database is PostgreSQL"
    And a contradictory fact passes the durability gate
    When the fact "Primary database was migrated to SQLite3" is retained
    Then the strict verdict "supersedes" should be applied
    And observations, memory_fts, history, and entity_links should commit together

  Scenario: Context aliases normalize entity links
    Given context mapping alias "auth_service" maps to canonical "user-svc"
    When a fact mentioning entity "auth_service" is retained
    Then entity_links should contain "user-svc"
    And entity_links should not contain an "auth_service" alias node

  Scenario: Recall and reflect inject only relevant context mappings
    Given context mappings "auth_service" -> "user-svc" and "billing" -> "payments"
    When a recall query mentions "auth_service"
    Then the prompt context should contain the "user-svc" mapping
    And the prompt context should not contain the unrelated "billing" mapping

```

```gherkin
Feature: Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion
  As an AI agent
  I want multi-prong search combining semantic similarity, exact keywords, and graph connections
  So that recall retrieves the exact relevant memories without blind spots

  Background:
    Given a bank "search_bank" with the following memories in "search_bank.db":
      | id     | text                                                     | entities    |
      | mem_1  | Project Bubo was started in March 2024                   | Bubo        |
      | mem_2  | The mechanical owl Bubo was forged by Hephaestus         | Bubo, Heph  |
      | mem_3  | Athens is the historical capital of Greece               | Athens      |
      | mem_4  | Hephaestus is the Greek god of metallurgy and craftsmen  | Heph        |

  Scenario: Exact keyword search via FTS5 BM25
    When a recall request is issued with query "capital of Greece"
    Then "mem_3" must be ranked #1

  Scenario: Dense semantic similarity search
    When a recall request is issued with query "mythological automated bird creator"
    Then "mem_2" must be in the top 2 results

  Scenario: Graph co-occurrence expansion
    When a recall request queries "Who forged the owl?"
    Then the entity link between "Bubo" and "Hephaestus" expands the search
    And "mem_4" is pulled into candidate ranking via graph seed expansion

  Scenario: Reciprocal Rank Fusion (RRF) deduplication and scoring
    When candidates are retrieved across Semantic, BM25, and Graph arms
    Then candidates are merged using formula: score = sum(1.0 / (60 + rank))
    And duplicate IDs across retrieval arms are fused into a single scored item
```

```gherkin
Feature: Disposition-Guided Reflect
  As an agent reasoning over memory
  I want synthesized answers grounded strictly in verified observations
  So that hallucinations are avoided

  Scenario: Reflecting with verifiable citations
    Given an observation exists: "User API rate limit is 100 requests per minute" with id "obs_rate"
    When a reflect request is submitted: "What is my rate limit?"
    Then the response text must state "100 requests per minute"
    And the "based_on" array must contain "obs_rate"

  Scenario: Reflecting over conflicting observations
    Given an observation history shows a migration from PostgreSQL to SQLite
    When a reflect request asks: "Are we currently using PostgreSQL?"
    Then the response must clarify that PostgreSQL was retired in favor of SQLite
```

```gherkin
Feature: Transport Layer & Local Security
  As a developer running local agents
  I want Unix Domain Sockets for safe, collision-free IPC
  And loopback TCP for standard HTTP clients

  Scenario: Connecting via Unix Domain Socket
    Given Bubo is configured to listen on "unix:///tmp/bubo.sock"
    When Bubo starts up
    Then the socket file "/tmp/bubo.sock" must exist
    And its file mode permissions must be exactly 0600 (owner read/write only)
    And an HTTP request over the socket to "/health" returns 200 OK

  Scenario: Cleaning up stale sockets on restart
    Given a dead socket file exists at "/tmp/bubo.sock"
    When Bubo starts up with "unix:///tmp/bubo.sock"
    Then Bubo removes the dead socket and starts successfully without crashing
```

---

## 10. Implementation Roadmap & Execution Plan

| Phase | Milestone | Deliverable |
| :--- | :--- | :--- |
| **Phase 1** | **Multi-Project SQLite Manager** | `internal/db`: `DBManager` with lazy connection pooling, path traversal guards (`^[a-zA-Z0-9_\-]+$`), dedicated `{bank_id}.db` files in WAL mode, schema initialization, and FTS5 configuration. |
| **Phase 2** | **Dynamic LLM Client & Vector Math** | `internal/llm`: HTTP client resolving `X-LLM-*` headers dynamically per request. Zero-alloc float32 SIMD/loop cosine distance function. |
| **Phase 3** | **Structured Observability Pipeline** | `internal/logger`: `log/slog` JSON pipeline with correlation ID propagation, secret token masking (`sk-****`), and 3 verbosity tiers (`INFO`, `DEBUG`, `TRACE`). |
| **Phase 4** | **Retain, Context Map & Selective Consolidation Pipeline** | `internal/engine/retain.go`, `internal/engine/context_map.go`, and `internal/engine/consolidator.go`: `context_map` schema migration and CRUD, alias normalization, signal/durability and candidate-similarity gates, strict verdict validation, selective epistemic triage, and atomic delta updates. |
| **Phase 5** | **Hybrid Recall & RRF** | `internal/engine/recall.go`: 4-arm search (Vector, BM25 FTS5, Entity Graph, Temporal) fused via Reciprocal Rank Fusion ($k=60$). |
| **Phase 6** | **Reflect & Transport** | `internal/api`: Wire handlers matching Hindsight OpenAPI contract. Dual listener supporting Unix Domain Sockets (`mode 0600`) and TCP. |
| **Phase 7** | **Acceptance Verification** | Run the BDD test suite via `cucumber/godog` (`go test`) against the compiled `bubo` binary and SQLite stores. Include `context_map`, selective consolidation gates, canonical entity-link normalization, relevant-only prompt injection, and Hindsight v1 wire-parity checks. |
