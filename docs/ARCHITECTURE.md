# Bubo Architecture & Technical Inner Workings

This document details Bubo's architectural choices, per-bank SQLite domain model, selective epistemic consolidation pipeline, three-arm hybrid recall with Reciprocal Rank Fusion (RRF), disposition-guided reflect, dynamic LLM negotiation, and multi-bank composition.

All architectural diagrams follow **Peter Coad's four-color archetype** convention (see the [Color-as-Syntax Glossary](../README.md#8-color-as-syntax-glossary)).

## Table of Contents

1. [Key Project & Architecture Decisions](#1-key-project--architecture-decisions)
   - [1.1 Physical Database-Per-Bank Isolation vs. Shared Multi-Tenant Tables](#11-physical-database-per-bank-isolation-vs-shared-multi-tenant-tables)
   - [1.2 Dual Transport Security (Loopback TCP & `0600` Unix Domain Sockets)](#12-dual-transport-security-loopback-tcp--0600-unix-domain-sockets)
   - [1.3 Deterministic Local Baseline with Optional Per-Request LLM Escalation](#13-deterministic-local-baseline-with-optional-per-request-llm-escalation)
2. [Technical Inner Workings](#2-technical-inner-workings)
   - [2.1 Per-Bank Domain Model](#21-per-bank-domain-model)
   - [2.2 Retain & Selective Epistemic Consolidation](#22-retain--selective-epistemic-consolidation)
   - [2.3 Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion](#23-hybrid-multi-strategy-recall-with-reciprocal-rank-fusion)
   - [2.4 Disposition-Guided Reflect](#24-disposition-guided-reflect)
   - [2.5 Dynamic LLM Negotiation & Secret-Safe Observability](#25-dynamic-llm-negotiation--secret-safe-observability)
3. [Multi-Bank Composition: Shared Knowledge + Project Knowledge](#3-multi-bank-composition-shared-knowledge--project-knowledge)
4. [Native MCP Server: `-mcp` stdio & `/mcp` Streamable HTTP](#4-native-mcp-server--mcp-stdio--mcp-streamable-http)

---

## 1. Key Project & Architecture Decisions

### 1.1 Physical Database-Per-Bank Isolation vs. Shared Multi-Tenant Tables

Instead of storing all projects in a single SQLite file with a `bank_id` column, `internal/db.Manager` maps every bank to `{dataDir}/{bank_id}.db`:

- **Strict Path Traversal Guard**: Bank IDs must match `^[a-zA-Z0-9_-]+$` before any filesystem path is constructed. Payloads like `..%2F..%2Fetc%2Fpasswd` are rejected immediately with `400 Bad Request`.
- **Zero Lock Contention Across Projects**: SQLite in `WAL` mode allows concurrent readers and one writer *per file*. Separate `.db` files let 10 agents retain memories into 10 project banks simultaneously with zero `SQLITE_BUSY` contention.
- **Least-Privilege Filesystem Permissions**: The data directory is created with mode `0700` and every `{bank_id}.db` file is enforced at mode `0600`.
- **O(1) Lifecycle Cleanup**: Deleting a bank (`DELETE /v1/default/banks/{bank_id}`) closes the connection and unlinks `{bank_id}.db`, `{bank_id}.db-wal`, and `{bank_id}.db-shm`.

```mermaid
flowchart TB
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    ReqA["Retain Request: project_alpha<br/>(Moment-Interval)"]:::mi
    ReqB["Retain Request: project_beta<br/>(Moment-Interval)"]:::mi
    AllowList["Bank ID Regex Rule<br/>(Description: ^[a-zA-Z0-9_-]+$)"]:::desc
    Validator["Boundary Validator<br/>(Role: Path Traversal Guard)"]:::role
    Mgr["db.Manager Registry<br/>(PPT: Lazy Connection Pool)"]:::ppt

    subgraph DataDir["Data Directory (mode 0700)"]
        AlphaDB[("project_alpha.db<br/>(PPT: WAL mode, 0600)")]:::ppt
        BetaDB[("project_beta.db<br/>(PPT: WAL mode, 0600)")]:::ppt
    end

    ReqA --> Validator
    ReqB --> Validator
    AllowList -.->|" enforces "| Validator
    Validator --> Mgr
    Mgr -->|" independent writer tx "| AlphaDB
    Mgr -->|" independent writer tx "| BetaDB
```

### 1.2 Dual Transport Security (Loopback TCP & `0600` Unix Domain Sockets)

`internal/transport.Server` supports both TCP (`tcp://127.0.0.1:28268`) and local IPC (`unix:///tmp/bubo.sock`). The default port, `28268`, spells `2826` = BUBO on a telephone keypad, plus an extra `8` in memory of the original port `8888`.

- **Active Socket Protection**: Before binding a Unix socket path, Bubo probes whether an active listener already responds on that socket. If active, startup refuses to clobber the running daemon.
- **Safe Stale Socket Cleanup**: If the path is an inactive Unix socket file left behind by a crash, Bubo unlinks it before binding and immediately sets `0600` permissions on the new socket.
- **Regular File Protection**: If a regular file exists at the socket path, Bubo refuses to delete or overwrite it.

### 1.3 Deterministic Local Baseline with Optional Per-Request LLM Escalation

Bubo never requires a live external LLM to run, test, or pass its acceptance suite. When `X-LLM-*` headers are absent, Bubo uses deterministic local sentence/clause extraction, 64-dimensional FNV-1a L2-normalized float32 embeddings, and deterministic consolidation triage. When complete `X-LLM-*` headers are provided, Bubo dispatches OpenAI-compatible `/chat/completions` calls with a 10-second timeout and 1 MiB response cap.

---

## 2. Technical Inner Workings

### 2.1 Per-Bank Domain Model

Every `{bank_id}.db` file is initialized with six cohesive schema structures in `internal/db/schema.sql`:

1. `meta`: Bank metadata (`name`).
2. `facts`: Atomic episodic memories (`world` or `experience`), packed IEEE 754 `float32` `embedding` BLOB, `mentioned_at` timestamp, and JSON `metadata` (`tags`).
3. `observations`: Consolidated durable beliefs with `proof_count`, `embedding` BLOB, and an append-only JSON `history` array (`[{timestamp, old_text, reason}]`).
4. `memory_fts`: SQLite `FTS5` virtual table (`tokenize = 'porter unicode61'`) indexing both `fact` and `observation` texts for BM25 ranking.
5. `entity_links`: Canonical entity co-occurrence graph (`(entity_name, memory_id)`).
6. `context_map`: Descriptive per-bank alias glossary (`alias` $\rightarrow$ `canonical`, `kind`, `note`).

```mermaid
flowchart TB
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Meta["meta Table<br/>(Description: Bank Name & Config)"]:::desc
    CtxMap["context_map Table<br/>(Description: alias -> canonical, kind, note)"]:::desc
    Resolver["Canonical Entity Resolver<br/>(Role: Alias Normalizer)"]:::role
    Fact["facts Table<br/>(Moment-Interval: Episodic world/experience)"]:::mi
    Obs["observations Table<br/>(PPT: Durable Belief + proof_count)"]:::ppt
    Hist["observations.history JSON<br/>(Moment-Interval: Superseded old_text + reason)"]:::mi
    FTS["memory_fts Virtual Table<br/>(PPT: FTS5 Porter BM25 Index)"]:::ppt
    Graph["entity_links Table<br/>(PPT: Canonical Entity Co-occurrence Graph)"]:::ppt

    Meta -->|" describes bank "| Obs
    CtxMap -->|" supplies aliases to "| Resolver
    Fact -->|" extracts raw entities to "| Resolver
    Obs -->|" links canonical entities via "| Resolver
    Resolver -->|" writes canonical nodes "| Graph
    Fact -->|" indexed in "| FTS
    Obs -->|" indexed in "| FTS
    Obs -->|" records supersession in "| Hist
```

```mermaid
erDiagram
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    meta:::desc {
        TEXT key PK "e.g. name"
        TEXT value "Bank display name"
    }

    facts:::mi {
        TEXT id PK "fact_<uuid_v7>"
        TEXT document_id "idx_facts_doc"
        TEXT text "Atomic episodic statement"
        TEXT fact_type "CHECK: world | experience"
        BLOB embedding "Packed IEEE 754 float32[64]"
        DATETIME event_date "Optional event timestamp"
        DATETIME mentioned_at "RFC3339 idx_facts_date"
        DATETIME created_at "DEFAULT CURRENT_TIMESTAMP"
        JSON metadata "tags array"
    }

    observations:::ppt {
        TEXT id PK "obs_<fact_id>"
        TEXT text "Consolidated durable belief"
        INTEGER proof_count "Corroboration counter"
        BLOB embedding "Packed IEEE 754 float32[64]"
        JSON history "Array of {timestamp, old_text, reason}"
        DATETIME created_at "DEFAULT CURRENT_TIMESTAMP"
        DATETIME updated_at "DEFAULT CURRENT_TIMESTAMP"
    }

    memory_fts:::ppt {
        TEXT id "UNINDEXED: fact or observation ID"
        TEXT kind "UNINDEXED: fact | observation"
        TEXT text "FTS5 porter unicode61 BM25 index"
    }

    entity_links:::ppt {
        TEXT entity_name PK "Canonical entity (idx_entity_lookup)"
        TEXT memory_id PK "References facts.id or observations.id"
    }

    context_map:::desc {
        TEXT alias PK "Raw alias token (e.g. auth_service)"
        TEXT canonical "Canonical entity (e.g. user-svc)"
        TEXT kind "CHECK: entity | term | system"
        TEXT note "Descriptive glossary note (<=1024B)"
        DATETIME updated_at "DEFAULT CURRENT_TIMESTAMP"
    }

    facts ||--o| observations : "consolidates into"
    facts ||--|| memory_fts : "indexed as kind=fact"
    observations ||--|| memory_fts : "indexed as kind=observation"
    facts ||--o{ entity_links : "linked by memory_id"
    observations ||--o{ entity_links : "linked by memory_id"
    context_map ||--o{ entity_links : "normalizes alias to canonical"
```

---

### 2.2 Retain & Selective Epistemic Consolidation

When `POST /v1/default/banks/{bank_id}/memories` (or MCP `retain`) is called, Bubo executes an atomic transactional pipeline:

1. **Episodic Retain (`Manager.RetainFacts`)**:
   - Validates payload limits (1–100 items, $\le 1\text{ MiB}$ content, valid RFC3339 `timestamp`, $\le 32$ allow-listed `tags`).
   - Extracts atomic `world` and `experience` facts and computes 64-dim `float32` embeddings.
   - Resolves any extracted entity aliases through `context_map` (`auth_service` $\rightarrow$ `user-svc`) so raw alias names never pollute `entity_links`.
2. **Selective Epistemic Consolidation (`Manager.RetainAndConsolidate`)**:
   - **Gate 1 — Signal & Durability Gate (`consolidation.Eligible`)**: Rejects greetings, transient chatter (`"User said good morning"`), and short low-signal utterances *before* any candidate scan or LLM triage call.
   - **Gate 2 — Candidate Similarity Gate (`findCandidateObservations`)**: Scans existing `observations` using float32 cosine similarity to select the top 5 candidates and records `cosine_scan_ms`.
   - **Gate 3 — Strict Verdict Validation (`consolidation.ParseVerdict`)**: Triage must produce a strict JSON verdict with `DisallowUnknownFields()` and exactly one action:
     - `new`: Inserts a new observation with `proof_count = 1`, `history = []`, FTS5 row, and canonical entity links.
     - `confirms`: Increments `proof_count = proof_count + 1` on the target observation.
     - `supersedes`: Appends `{timestamp, old_text, reason}` to `history`, updates observation `text` and `embedding`, increments `proof_count`, refreshes `memory_fts`, and updates canonical `entity_links`.
     - `unrelated`: Leaves `observations` untouched.
   - **Atomic Commit**: All retained facts, observations, FTS5 rows, history, and entity-link mutations commit inside a single SQLite write transaction after external triage evaluation completes. Any failure rolls back the entire transaction.

```mermaid
flowchart TB
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Fact["Retained Episodic Fact<br/>(Moment-Interval)"]:::mi
    Gate1["Gate 1: Signal & Durability Gate<br/>(Role: consolidation.Eligible)"]:::role
    Skip["Skipped (0 Triage Calls)<br/>(Moment-Interval: Ephemeral Noise)"]:::mi
    Gate2["Gate 2: Top-5 Cosine Candidate Scan<br/>(Role: MinSimilarity >= 0.25)"]:::role
    ObsStore[("observations + memory_fts<br/>(PPT: Durable Belief Store)")]:::ppt
    Schema["Strict Verdict Schema<br/>(Description: new | confirms | supersedes | unrelated)"]:::desc
    Triage["Epistemic Triage Evaluator<br/>(Role: LLM or Deterministic Triage)"]:::role
    Verdict["Validated Verdict<br/>(Moment-Interval)"]:::mi
    Trace["TRACE Telemetry Entry<br/>(Moment-Interval: action, cosine_scan_ms, prompt_tokens)"]:::mi

    Fact --> Gate1
    Gate1 -->|" ephemeral / greeting "| Skip
    Gate1 -->|" durable signal "| Gate2
    ObsStore -->|" top-5 candidates "| Gate2
    Gate2 --> Triage
    Schema -.->|" validates "| Verdict
    Triage --> Verdict
    Verdict -->|" emits -vv log "| Trace
    Verdict -->|" single atomic SQLite tx "| ObsStore
```

---

### 2.3 Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion

`POST /v1/default/banks/{bank_id}/memories/recall` (and MCP `recall` / `prepare`) eliminates retrieval blind spots by running three complementary search arms in parallel over `{bank_id}.db` and merging their ranked ID lists with **Reciprocal Rank Fusion (RRF, $k=60$)**:

$$\mathrm{RRFScore}(d) = \sum_{a \in \{\mathrm{Vector},\, \mathrm{BM25},\, \mathrm{Graph}\}} \frac{1}{60 + \mathrm{rank}_a(d)}$$

- **Arm 1 — Dense Semantic Vector Cosine (`rankByVector`)**: Embeds the query into a normalized 64-dim `float32` vector (with semantic synonym normalization) and ranks memories by cosine similarity.
- **Arm 2 — Exact Keyword BM25 (`rankByBM25`)**: Tokenizes the query into a safe SQLite `FTS5` `MATCH` expression ordered by `bm25(memory_fts)`.
- **Arm 3 — 2-Hop Entity Co-occurrence Graph (`rankByGraph`)**: Uses top keyword/vector hits as seeds and traverses `entity_links` up to 2 hops (`e1.entity_name = e2.entity_name`) to surface connected memories that share zero keywords with the query (e.g., expanding *"Who forged the owl?"* via `Bubo` $\leftrightarrow$ `Heph` to pull in Hephaestus's biography).
- **Deduplication & Observation Preference**: `recall.FuseRRF` sums scores across arms, deduplicates IDs, optionally boosts verified `observation` records when `prefer_observations: true`, and enforces `tags` and `budget` limits.

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Query["RecallQuery<br/>(Moment-Interval: query, budget, tags)"]:::mi
    Filter["Type & Tag Filter<br/>(Description: world, experience, observation)"]:::desc

    subgraph RetrievalArms["Three-Arm Retrieval over {bank_id}.db"]
        Arm1["Arm 1: Vector Cosine Scan<br/>(Role: float32 CosineSimilarity)"]:::role
        Arm2["Arm 2: FTS5 BM25 Search<br/>(Role: Porter Stemmed Match)"]:::role
        Arm3["Arm 3: 2-Hop Graph Expansion<br/>(Role: Co-occurrence Traversal)"]:::role
    end

    DB[("facts + observations + entity_links<br/>(PPT: Per-Bank SQLite Store)")]:::ppt
    RRF["Reciprocal Rank Fusion<br/>(Role: score = sum(1 / (60 + rank)))"]:::role
    Result["Ranked RecallResults<br/>(Moment-Interval: Deduplicated & Scored)"]:::mi

    Query --> Arm1
    Query --> Arm2
    Filter -.->|" constrains "| DB
    DB --> Arm1
    DB --> Arm2
    Arm2 -->|" seeds "| Arm3
    DB --> Arm3
    Arm1 --> RRF
    Arm2 --> RRF
    Arm3 --> RRF
    RRF --> Result
```

---

### 2.4 Disposition-Guided Reflect

`POST /v1/default/banks/{bank_id}/reflect` (and MCP `reflect`) synthesizes answers strictly grounded in verified `observations`:

1. **Observation Recall + Superseded History Match**: Recalls top observations via RRF and also scans `observations.history` for query terms so questions about retired technologies (e.g., *"Are we currently using PostgreSQL?"* after a migration to SQLite) surface the superseding observation and its retirement history.
2. **Relevant-Only Context Map Injection (`RelevantContextMappings`)**: Filters `context_map` to inject *only* aliases/canonicals mentioned in the query, context, or matched observations—never dumping unrelated glossary rows into the prompt.
3. **Verifiable Citations (`based_on`)**: Returns `{ "text": "...", "based_on": ["obs_..."] }` where every citation ID is guaranteed to come from the recalled observation set. When no observations match, `based_on` is `[]` (never fabricated).

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Req["ReflectRequest<br/>(Moment-Interval: query, context, budget)"]:::mi
    ObsDB[("observations Table<br/>(PPT: Current Beliefs)")]:::ppt
    HistJSON["observations.history<br/>(Moment-Interval: Retired Beliefs)"]:::mi
    CtxMap["Filtered Context Mappings<br/>(Description: Relevant Aliases Only)"]:::desc
    Builder["Reflect Synthesizer / Prompt Builder<br/>(Role: Citation Grounding)"]:::role
    Resp["ReflectResponse<br/>(Moment-Interval: text + based_on IDs)"]:::mi

    Req --> Builder
    ObsDB -->|" recalled observations "| Builder
    HistJSON -->|" supersession provenance "| Builder
    CtxMap -->|" relevant-only terms "| Builder
    Builder --> Resp
```

---

### 2.5 Dynamic LLM Negotiation & Secret-Safe Observability

Every HTTP request passes through `logger.CorrelationMiddleware`:

- **UUID v7 Correlation Propagation**: Preserves a valid incoming time-ordered UUID v7 `X-Correlation-ID` or generates a new one, returning it in the response header and attaching `correlation_id` to every structured JSON log line (`INFO`, `DEBUG`, `TRACE`).
- **Automatic Credential Redaction (`logger.RedactSecret`)**: Any log attribute matching `key`, `token`, `authorization`, or `password` (including `X-LLM-Key` API keys and `ya29...` browser OAuth bearer tokens) is masked (`sk-****2211`) before hitting the output stream.
- **Stateless `401` Expiry Propagation**: If an upstream OpenAI-compatible provider returns `401 Unauthorized` for an expired OAuth token, Bubo propagates `401 Unauthorized` and `X-Correlation-ID` directly back to the client harness so it can refresh and retry.

```mermaid
sequenceDiagram
    autonumber
    participant H as Agent Harness
    participant M as Correlation & Redaction Middleware
    participant E as Bubo Retain/Reflect Handler
    participant U as Upstream OpenAI-Compatible LLM

    H->>M: POST /v1/default/banks/dev/memories (X-LLM-Key: sk-live-998877665544332211)
    Note over M: Generates UUID v7 X-Correlation-ID<br/>Redacts log attribute -> "sk-****2211"
    M->>E: Request Context (correlation_id + logger)
    E->>U: POST /chat/completions (Authorization: Bearer sk-live-...)
    alt Upstream 200 OK
        U-->>E: JSON Completion
        E-->>M: 200 OK (Atomic SQLite Commit)
        M-->>H: 200 OK + X-Correlation-ID
    else Upstream 401 Token Expired
        U-->>E: 401 Unauthorized
        E-->>M: Propagate UpstreamError (401)
        M-->>H: 401 Unauthorized + X-Correlation-ID
    end
```

---

## 3. Multi-Bank Composition: Shared Knowledge + Project Knowledge

A single Bubo daemon holds **any number of bank databases simultaneously** — `db.Manager` is a lazy connection registry, and every request names its target bank in the URL path. This makes layered knowledge architectures a first-class, zero-code feature:

- **A shared business-unit bank** (`bu_common`) stores org-wide facts: platform decisions, conventions, glossary, vendor choices.
- **Per-project banks** (`project_alpha`, `project_beta`, ...) store repo-specific facts. Physical file isolation guarantees Alpha can never leak into Beta, while both can draw on the shared layer.
- Banks keep independent lifecycles: separate `0600` WAL files, independent backup/delete, independent concurrent writers.

**Composition happens client-side** — the harness recalls from each bank and merges the results (RRF-merging two ranked lists is a 5-line formula). This keeps the Hindsight v1 wire contract untouched and adds no in-server config surface:

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Harness["AI Agent Harness<br/>(PPT: Single Daemon Client)"]:::ppt
    Daemon[["One Bubo Daemon<br/>(PPT: Multi-Bank Connection Registry)"]]:::ppt

    subgraph SharedLayer["Business-Unit Shared Knowledge Layer"]
        BuBank[("bu_common.db<br/>(PPT: Org-Wide Facts)")]:::ppt
    end

    subgraph ProjectLayer["Per-Project Knowledge Layers (Physically Isolated)"]
        AlphaDB[("project_alpha.db<br/>(PPT: Alpha Facts Only)")]:::ppt
        BetaDB[("project_beta.db<br/>(PPT: Beta Facts Only)")]:::ppt
    end

    RetainBu["Retain org-wide fact<br/>(Moment-Interval)"]:::mi
    RetainPrj["Retain project fact<br/>(Moment-Interval)"]:::mi
    Compose["Client-side composition<br/>(Role: Two recalls + merge)"]:::role

    Harness --> RetainBu
    Harness --> RetainPrj
    RetainBu --> Daemon
    RetainPrj --> Daemon
    Daemon --> BuBank
    Daemon --> AlphaDB
    Daemon --> BetaDB
    BuBank --> Compose
    AlphaDB --> Compose
    Compose --> Harness
```

```sh
# 1. Create the shared layer and one project bank on the same daemon
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/bu_common -d '{"name":"Business Unit Knowledge"}'
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/project_alpha -d '{"name":"Alpha Project"}'

# 2. Retain org-wide knowledge into the shared bank
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/bu_common/memories \
  -d '{"items":[{"content":"The organization standardizes on SQLite3 for local agent memory."}]}'

# 3. Retain project-specific knowledge into the project bank
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/project_alpha/memories \
  -d '{"items":[{"content":"Alpha project uses port 8080 for its dev server."}]}'

# 4. Compose: recall from both banks, merge client-side
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/bu_common/memories/recall -d '{"query":"dev server port"}'
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/project_alpha/memories/recall -d '{"query":"dev server port"}'
```

> **Design boundary:** Bubo deliberately has no in-server cross-bank recall (no `parent_bank` fallback, no federation endpoint). A recall query touches exactly one `{bank_id}.db`. If layered retrieval ever becomes a proven hot path, the smallest future change is a client-side merge helper — not a new wire contract.

---

## 4. Native MCP Server: `-mcp` stdio & `/mcp` Streamable HTTP

Bubo embeds an MCP server built on the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk/mcp`), exposing the same `db.Manager`, extraction, and consolidation pipeline as the HTTP endpoints through a deliberately small, non-destructive tool surface:

| Tool | Responsibility |
| :--- | :--- |
| `retain` | Persist facts, decisions, lessons, or ambient tool events. Ambient capture is an **allowlist**: only configured state-changing tools (`edit`, `write`, `bash`, `patch`, `apply_patch`, `commit`) pass through, so unknown read-style tools fail closed; inline secrets are redacted before persistence |
| `recall` | Retrieve relevant project knowledge (hybrid BM25 + vector + 2-hop graph, RRF $k=60$; below-floor hash-collision hits are dropped) |
| `reflect` | Synthesize grounded answers with verifiable `based_on` citations from observations and supersession history |
| `prepare` | Assemble bounded, delimited `<bubo_memory bank="...">` context for an incoming task or session restore; trivial low-signal prompts are skipped (`consolidation.Eligible`) |
| `status` | Inspect bank availability, version, and fact/observation/context-map counts |

### 4.1 Transports & Bank Authorization

- **stdio**: `./bin/bubo -mcp -mcp-bank project_alpha` runs the MCP server on stdio for direct harness registration (no TCP listener).
- **Streamable HTTP**: served at `/mcp` on the same daemon as the Hindsight `/v1/` surface; clients connect to `/mcp?bank_id=project_alpha` or set the `X-Bubo-Bank` header.
- **Authorization boundary**: every tool call resolves an explicit, existing bank ID. A scoped session (`-mcp-bank` or a resolved query/header scope) rejects any tool call targeting a different bank (`ErrUnauthorizedBank`); an unscoped session requires a valid `bank_id` argument. Invalid scopes return `400 Bad Request` at the HTTP boundary.

Destructive operations (`DELETE /v1/default/banks/{bank_id}`, raw SQL, cross-bank global queries) are never exposed over MCP — the wire surface is limited to the five memory tools above, enforcing least privilege for agent callers.
