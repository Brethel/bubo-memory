<p align="center">
  <img src="docs/bubo-logo.png" alt="Bubo Logo" width="180" height="180" />
</p>

# Bubo (`bubo-memory`)

> **The Minimal Biomimetic Memory Engine for AI Agents** — a zero-bloat, single-binary Go runtime backed by physically isolated per-project SQLite3 databases (`{bank_id}.db`), full-text BM25 (`FTS5`), float32 vector cosine similarity, 2-hop entity graphs, selective epistemic consolidation, an idempotent retain path, and **Hindsight v1 client plugin protocol compatibility** including the knowledge Pages surface (validated by Bubo's 58-scenario BDD contract suite; versioned compatibility matrix landing in v1.1).

>
> *"Some projects claim to be Something-on-Steroids—larger, bulkier, heavier. 
> **Bubo is Hindsight-on-Ozempic™**: compatible with Hindsight's client plugin protocol, just radically leaner, faster, and free of container bloat."*


[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![SQLite3 WAL + FTS5](https://img.shields.io/badge/SQLite3-WAL%20%2B%20FTS5-003B57?logo=sqlite&logoColor=white)](internal/db/schema.sql)
[![BDD Godog](https://img.shields.io/badge/BDD-58%20Scenarios%20Passing-2EA44F)](features/)
[![Hindsight Protocol](https://img.shields.io/badge/Hindsight%20Client%20Protocol-Wire%20Compatible-6F42C1)](docs/RELEASE_1.1_PLAN.md)

[![Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20Bubo-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/brethel)


---


## 1. What Bubo Proposed to Be

Most agent memory engines require heavyweight multi-container stacks (Python workers, external PostgreSQL/`pgvector` clusters, Redis queues, and dozens of static provider SDKs). For local coding agents and multi-worktree developer harnesses, that operational tax is backwards. While other projects brag about being *"Something-on-Steroids"* (bigger, heavier, more moving parts), **Bubo is Hindsight-on-Ozempic™**: it sheds the multi-gigabyte container diet down to a single static Go binary while remaining **wire-compatible with the Hindsight v1 client plugin protocol**.


**Bubo** was designed around four strict principles:

1. **Hindsight Client Plugin Protocol Compatibility + Dynamic `X-LLM-*` Negotiation**: Any existing Hindsight client plugin, harness, or SDK can point straight at Bubo with zero client code changes (`/v1/default/banks/{bank_id}/memories`, `/memories/recall`, `/reflect`, bank CRUD, `/documents`, the `/pages` knowledge surface, and `/health`). Runtime model endpoints and credentials (`X-LLM-Base-URL`, `X-LLM-Model`, `X-LLM-Key`) are negotiated per request without persisting secrets or restarting the daemon. Compatibility is enforced by Bubo's executable BDD contract suite (58 scenarios) today; a versioned compatibility matrix and the remaining behavioral deviation (synchronous consolidation despite the `async` flag — see [Known Limitations](#6-compatibility-and-limitations)) land in v1.1 per [Epic E5](docs/RELEASE_1.1_PLAN.md#10-epic-e5--hindsight-compatibility-p0).

2. **Single Static Go Binary, Zero Daemon Bloat**: One self-contained binary using Go's standard `net/http` router, `log/slog` structured logging, and embedded SQLite3 (`WAL` + `FTS5`).
3. **Physical Database-Per-Bank Isolation (`{bank_id}.db`)**: Every project or memory bank lives in its own `0600` SQLite file. Concurrent writes to different banks never contend on a shared write lock, and cross-project memory leakage is impossible by construction.
4. **Biomimetic Memory That Learns**:
   - **Episodic Facts** (`world` and `experience`) capture atomic events from raw turns.
   - **Selective Epistemic Consolidation** filters out conversational noise (`"good morning"`), retrieves top-5 nearest observations via cosine similarity, and atomically confirms, creates, or supersedes long-term **Observations** while recording an auditable JSON `history` trail.
   - **Lightweight Context Map** resolves project-specific aliases (`auth_service` $\rightarrow$ `user-svc`) into canonical entity graph links and injects *only* relevant glossary entries into prompts.

### 1.1 Why Not Just Scattered Markdown Files?

The most common "agent memory" approach is also the simplest: keep knowledge in `AGENTS.md`, `CLAUDE.md`, `NOTES.md`, or a folder of markdown snippets and paste them into context. It works — until it doesn't. Bubo is precisely the upgrade path when those files become the bottleneck:

| Concern | Scattered Markdown Files | Bubo |
| :--- | :--- | :--- |
| **Context budget** | Files grow unboundedly; whole documents get pasted into every session, burning tokens on stale content. | Budgeted recall returns only the top-k *relevant* memories per query (`budget` + RRF ranking), so context stays small and on-topic. |
| **Retrieval quality** | `grep`-style lexical matching only; a paraphrase misses the note. | Three fused arms — FTS5 BM25 keywords, float32 cosine similarity, 2-hop entity graph — so exact terms, paraphrases, and related concepts all surface. |
| **Memory lifecycle** | Nothing ever forgets; contradictions pile up as adjacent paragraphs. | Selective consolidation confirms, creates, or **supersedes** observations atomically; ephemeral chatter ("good morning") is gated out entirely. |
| **Change history** | Edits silently overwrite; "what did we used to believe?" is unanswerable. | Supersession appends `{timestamp, old_text, reason}` to an auditable `history`; `reflect` answers "are we still on PostgreSQL?" from retirement provenance. |
| **Dedup & identity** | The same fact phrased five ways lives as five diverging notes; `postgres`, `pg`, and `PostgreSQL` drift apart. | `proof_count` corroborates repeated facts; `context_map` canonicalizes aliases so the entity graph never duplicates a concept. |
| **Isolation** | One shared `AGENTS.md` blends worktrees, clients, and secrets into a single leak surface. | Physically isolated `{bank_id}.db` files (`0600`): per-project, per-business-unit, zero cross-bank leakage by construction. |
| **Concurrent writers** | Multiple agents editing one notes file race and clobber each other. | SQLite WAL transactions per bank; concurrent writers across banks never contend (BDD-verified). |
| **Citations** | A paragraph carries no provenance — who asserted it, when, how often. | Every observation carries `proof_count` + `history`; `reflect` returns `based_on` IDs, never fabricated sources. |
| **Trust boundaries** | Instructions and data live in the same plaintext file, inviting prompt injection via a poisoned note. | Retrieved memory is untrusted data, delimited and injected only where relevant; credentials stay in request-scoped headers, never on disk. |

Markdown files are great for *documents humans curate*. Bubo is built for *memory machines accumulate*: atomic facts in, corroborated beliefs out, contradictions superseded with receipts, and only the relevant slice recalled per query.

---
```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Harness["AI Agent Harness<br/>(PPT: Caller)"]:::ppt
    Headers["Per-Request Headers<br/>(Description: X-LLM-* / X-Correlation-ID)"]:::desc
    Req["Memory Operation<br/>(Moment-Interval: Retain / Recall / Reflect)"]:::mi
    Transport["Transport & Middleware<br/>(Role: Unix 0600 / TCP + Redacting Logger)"]:::role
    Engine["Bubo Core Engine<br/>(Role: Extraction, Gated Consolidation, RRF)"]:::role
    LLM["OpenAI-Compatible Provider<br/>(Role: Dynamic Upstream LLM)"]:::role

    subgraph IsolatedStorage["Physical Per-Bank SQLite3 Storage (0700 Dir / 0600 Files)"]
        BankA[("project_alpha.db<br/>(PPT: Isolated Bank File)")]:::ppt
        BankB[("project_beta.db<br/>(PPT: Isolated Bank File)")]:::ppt
    end

    Harness -->|" attaches "| Headers
    Harness -->|" dispatches "| Req
    Headers --> Transport
    Req --> Transport
    Transport --> Engine
    Engine -->|" optional X-LLM-* call "| LLM
    Engine -->|" WAL atomic tx "| BankA
    Engine -->|" WAL atomic tx "| BankB
```

---


## Table of Contents

1. [What Bubo Proposed to Be](#1-what-bubo-proposed-to-be)
2. [Five-Minute Quickstart](#2-five-minute-quickstart)
   - [2.1 Build & Start the Daemon](#21-build--start-the-daemon)
   - [2.2 CLI Flags](#22-cli-flags)
3. [Working Demonstration: Complete API Walkthrough (`curl`)](#3-working-demonstration-complete-api-walkthrough-curl)
   - [3.1 Health Check](#31-health-check)
   - [3.2 Create an Isolated Memory Bank](#32-create-an-isolated-memory-bank-project_alphadb)
   - [3.3 Register a Lightweight Context Mapping](#33-register-a-lightweight-context-mapping-alias-rightarrow-canonical)
   - [3.4 Retain Memories](#34-retain-memories-deterministic-local-mode-or-dynamic-x-llm--provider-mode)
   - [3.5 Hybrid Multi-Strategy Recall](#35-hybrid-multi-strategy-recall-vector-cosine--fts5-bm25--2-hop-graph--rrf)
   - [3.6 Disposition-Guided Reflect](#36-disposition-guided-reflect-grounded-strictly-in-verified-observations--history)
4. [Measured Results & Executable BDD Specifications](#4-measured-results--executable-bdd-specifications)
5. [Compatibility](#5-compatibility)
6. [Compatibility and Limitations](#6-compatibility-and-limitations)
7. [Architecture Documentation](#7-architecture-documentation) → [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)
8. [Color-as-Syntax Glossary](#8-color-as-syntax-glossary)


## 2. Five-Minute Quickstart

### 2.1 Build & Start the Daemon


```sh
# Build the single static binary into ./bin/bubo
make build

# Run over loopback TCP (default 127.0.0.1:28268) with TRACE (-vv) structured JSON logs
./bin/bubo -data-dir .bubo -addr 127.0.0.1:28268 -vv

# Or run over a local Unix Domain Socket (created with strict 0600 permissions)
./bin/bubo -data-dir .bubo -listen unix:///tmp/bubo.sock -v
```

### 2.2 CLI Flags


> **Why port 28268?** `2826` spells BUBO on a telephone keypad, with an extra `8` in memory of its original port, `8888`. Even our port number has a memory.

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-addr` | `127.0.0.1:28268` | TCP address or socket path when `-listen` is omitted |
| `-network` | `tcp` | Network type (`tcp` or `unix`) when using `-addr` |
| `-listen` | *(empty)* | Explicit listener URL (`tcp://127.0.0.1:28268` or `unix:///tmp/bubo.sock`) |
| `-data-dir` | `.bubo` | Directory for isolated `{bank_id}.db` SQLite files (`0700` dir, `0600` files) |
| `-log-level` | `info` | Structured JSON log level: `info`, `debug`, or `trace` |
| `-v` | `false` | Shortcut for `-log-level=debug` |
| `-vv` | `false` | Shortcut for `-log-level=trace` (emits consolidation & cosine scan telemetry) |
| `-version` | `false` | Print binary version (`bubo-0.1.0`) and exit |
| `-mcp` | `false` | Run as an MCP server over stdio instead of the HTTP daemon |
| `-mcp-bank` | *(empty)* | Optional bank ID authorization boundary for MCP mode (session is scoped to that bank) |
| `-api-token` | *(empty)* | Optional bearer token required on every `/v1/*` and `/mcp` request; empty disables auth (defense-in-depth for shared hosts; `/health` and `/version` stay open) |

---


## 3. Working Demonstration: Complete API Walkthrough (`curl`)



### 3.1 Health Check
```sh
curl -s http://127.0.0.1:28268/health
# {"status":"ok","version":"bubo-0.1.0"}
```

### 3.2 Create an Isolated Memory Bank (`project_alpha.db`)
```sh
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/project_alpha \
  -H "Content-Type: application/json" \
  -d '{"name": "Alpha Project", "mission": "Ship the CLI."}'
# {"bank_id":"project_alpha","name":"Alpha Project","disposition":"balanced","mission":"Ship the CLI."}

# PATCH works too, and GET lists banks: GET /v1/default/banks
```

### 3.3 Register a Lightweight Context Mapping (Alias $\rightarrow$ Canonical)
Context mappings are strictly descriptive (`entity`, `term`, or `system`). Policy, permission, state-machine, or action-trigger rules are rejected at the boundary.
```sh
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/project_alpha/context-map \
  -H "Content-Type: application/json" \
  -d '{
    "alias": "auth_service",
    "canonical": "user-svc",
    "kind": "entity",
    "note": "Core user authentication microservice"
  }'
```

### 3.4 Retain Memories (Deterministic Local Mode or Dynamic `X-LLM-*` Provider Mode)
```sh
# Deterministic local extraction + selective consolidation (zero external API calls)
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/project_alpha/memories \
  -H "Content-Type: application/json" \
  -d '{
    "items": [
      {
        "content": "The auth_service database was migrated to SQLite3.",
        "document_id": "doc_standup_01",
        "timestamp": "2024-03-15T10:00:00Z",
        "tags": ["infra", "database"]
      }
    ]
  }'
# {"async":false,"bank_id":"project_alpha","items_count":1,"facts_count":1,"dropped_count":0,"success":true,"operation_id":""}

# Same document_id upserts (replaces the document's facts) unless "update_mode": "append"
# Repeating an async retain with the same operation_id and payload is idempotent:
# a different payload under the same operation_id returns 409 Conflict.

# Or negotiate an OpenAI-compatible LLM provider per request (API key or OAuth bearer token)
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/project_alpha/memories \
  -H "Content-Type: application/json" \
  -H "X-LLM-Base-URL: https://api.deepseek.com/v1" \
  -H "X-LLM-Model: deepseek-chat" \
  -H "X-LLM-Key: sk-your-ephemeral-token" \
  -d '{"items":[{"content":"Primary database is SQLite3."}]}'
```

### 3.5 Hybrid Multi-Strategy Recall (Vector Cosine + FTS5 BM25 + 2-Hop Graph + RRF)
```sh
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/project_alpha/memories/recall \
  -H "Content-Type: application/json" \
  -d '{
    "query": "What database does auth_service use?",
    "budget": 5,
    "types": ["world", "experience", "observation"],
    "prefer_observations": true,
    "tags": ["infra"]
  }'
```

### 3.6 Disposition-Guided Reflect (Grounded strictly in verified `observations` & `history`)

```sh
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/project_alpha/reflect \
  -H "Content-Type: application/json" \
  -d '{
    "query": "Are we still running PostgreSQL or SQLite3?",
    "context": "Preparing migration checklist",
    "budget": 5
  }'
# {"text":"The auth_service database is SQLite3","based_on":{"memories":["obs_fact_..."],"mental_models":[],"directives":[]}}

# Bonus surfaces (Hindsight-compatible):
#   GET  /v1/default/banks/{bank}/documents?q=&tags=&tags_match=&limit=&offset=  -> {items:[{id,tags}],total}
#   POST /v1/default/banks/{bank}/pages                -> {page_id, mental_model_id, operation_id}
#   POST /v1/default/banks/{bank}/pages/folders        -> folder node
#   GET  /v1/default/banks/{bank}/pages/tree           -> {roots:[nodes]}
#   GET  /v1/default/banks/{bank}/pages/{id}           -> {id,name,type,tags,timestamp,body,markdown}
#   GET  /v1/default/banks/{bank}/pages/search?q=      -> {results:[{id,name,snippet,score,...}],total}
#   PATCH /v1/default/banks/{bank}/pages/nodes/{id}    -> rename/move (409 dup name, 400 empty body, 404 unknown node)
```


## 4. Measured Results & Executable BDD Specifications



Bubo was built slice-by-slice using **BDD $\rightarrow$ TDD (Unit) $\rightarrow$ Production Code $\rightarrow$ Integration Tests**. All 10 Gherkin feature specifications in [`features/`](features/) run in strict `cucumber/godog` mode — by default, as part of every `go test ./...` run:

| Feature File | Scenarios | Covered Capabilities |
| :--- | :--- | :--- |
| [`features/bank_lifecycle.feature`](features/bank_lifecycle.feature) | 4 | Bank CRUD, `0600` WAL files, path traversal rejection, physical cross-bank isolation, 10-way concurrent writes |
| [`features/observability.feature`](features/observability.feature) | 3 | UUID v7 `X-Correlation-ID` generation/propagation, `sk-****` secret redaction, `-vv` `TRACE` consolidation telemetry |
| [`features/transport_security.feature`](features/transport_security.feature) | 2 | Unix Domain Socket `0600` IPC and stale socket cleanup on restart |
| [`features/retain_and_fact_extraction.feature`](features/retain_and_fact_extraction.feature) | 1 | Multi-clause conversation decomposition into `world`/`experience` facts, `FTS5`, and entity links |
| [`features/dynamic_llm_provider.feature`](features/dynamic_llm_provider.feature) | 3 | Per-request `X-LLM-*` dispatch, browser OAuth bearer forwarding, upstream `401` propagation |
| [`features/epistemic_consolidation.feature`](features/epistemic_consolidation.feature) | 4 | Novel observations, corroborating `proof_count` increments, contradictory supersession + `history`, small-talk skip |
| [`features/selective_consolidation_context.feature`](features/selective_consolidation_context.feature) | 5 | Zero-call ephemeral gating, similarity gating, atomic supersession, `context_map` alias normalization, relevant-only prompt injection |
| [`features/hybrid_recall.feature`](features/hybrid_recall.feature) | 4 | FTS5 BM25 ranking, dense semantic similarity, 2-hop entity graph expansion, RRF ($k=60$) deduplication |
| [`features/reflect.feature`](features/reflect.feature) | 2 | Verifiable `based_on` citations (Hindsight object shape) and supersession history clarification |
| [`features/mcp_server.feature`](features/mcp_server.feature) | 11 | Scoped 5-tool MCP surface (`retain`/`recall`/`reflect`/`prepare`/`status`), `/v1/` + `/mcp` coexistence, ambient tool-event filtering with secret redaction, cross-bank authorization rejection, server `Instructions` + `readOnlyHint` |
| [`features/hindsight_contract.feature`](features/hindsight_contract.feature) | 15 | Hindsight wire shapes: lenient decoding, budget enums, colon bank IDs, auto-create, JSON 404, `/version`, `operation_id` idempotency + `409` conflicts, `detail` error bodies, document upsert/append, bank profile shape, optional bearer auth |
| [`features/pages.feature`](features/pages.feature) | 3 | Hindsight Pages surface: folders, page synthesis from facts, tree, read (`body`/`markdown`), search, node rename, `409`/`400`/`404` error semantics |

```sh
# Run all unit, integration, and BDD tests (Godog suite included by default)
go test -count=1 ./...

# Run the BDD suite alone, verbose
go test -v ./features

# Run with the Go race detector enabled
go test -race ./...

# Run static analysis
go vet ./...

# Equivalently via make
test-bdd

```

See [`docs/BUBO_PROJECT.md`](docs/BUBO_PROJECT.md) for the complete architecture specification, [`docs/PLAN.md`](docs/PLAN.md) for the vertical-slice delivery log, and [`docs/ONTOLOGIES_ON_BUBO.md`](docs/ONTOLOGIES_ON_BUBO.md) for how to implement ontologies (taxonomies, partonomies, glossaries) with standard Bubo features — including hard limitations and supported workarounds.


---


## 5. Compatibility

Bubo speaks two protocols on one binary:

- **Hindsight v1 HTTP** (`/v1/`): existing Hindsight client plugins and SDKs work unchanged (`--server self-hosted --api-url http://127.0.0.1:28268`), including the coding-agent flows that need `document_id` upsert, `operation_id` idempotency, `GET /documents`, and the `/pages` knowledge surface. Every error body is Hindsight's `{"detail": ...}` shape; unknown `/v1` routes return the JSON `404` the client latches on. Set `-api-token` to require the bearer token the Hindsight client sends via its `apiToken` option.
- **Native MCP**: five scoped, non-destructive tools (`retain`, `recall`, `reflect`, `prepare`, `status`) over stdio (`bubo -mcp`) or Streamable HTTP (`/mcp?bank_id=...`). Bank selection is explicit and authorized per session (`-mcp-bank`, `?bank_id=`, `X-Bubo-Bank`); cross-bank and destructive operations are never exposed over MCP.

See [`docs/AGENT_HARNESSES.md`](docs/AGENT_HARNESSES.md) for per-harness wiring, including non-Hindsight MCP clients.

Because Bubo is wire-compatible with Hindsight's v1 client plugin protocol — a compatibility enforced by Bubo's executable BDD contract suite and formally versioned by the v1.1 compatibility matrix (Epic E5) — existing Hindsight coding-agent plugins and extensions connect to Bubo out of the box (`--server self-hosted --api-url http://127.0.0.1:28268`).


See **[`docs/AGENT_HARNESSES.md`](docs/AGENT_HARNESSES.md)** for direct plugin links and step-by-step connection instructions for:
1. **Claude Code** (`claude-code`)
2. **OpenCode** (`opencode` / `opencode2`)
3. **OpenAI Codex CLI** (`codex`)
4. **Cursor** (`cursor-cli` / Cursor IDE)
5. **Cline** (`cline-cli`)
6. **Pi (`pi.dev`)** (`pi`)

---


## 6. Compatibility and Limitations

Bubo's radical simplicity is deliberate—every architectural choice trades horizontal cloud scale for local speed, physical isolation, and zero operational overhead. You should understand where those trade-offs stop working in your favor.

### 6.1 When Bubo Is *Not* Recommended

- **Multi-Node Distributed Clusters or Serverless Deployments**: Bubo stores each bank as a local SQLite3 file (`{dataDir}/{bank_id}.db` in `WAL` mode). SQLite `WAL` requires a single host kernel with POSIX shared memory (`-shm`). Do **not** run multiple Bubo instances against a shared NFS, EFS, or SMB network mount. If you need horizontally scaled stateless workers writing to a shared cluster across regions, use PostgreSQL/`pgvector` or Hindsight Cloud.
- **Million-Vector Corpora per Single Bank**: Bubo scans packed `float32` vectors in Go memory per bank (`O(N)` linear cosine scan). For typical per-repository coding agent memory (`1,000`–`50,000` memories per project), a linear scan takes under `1–4 ms` and avoids index-rebuild complexity. If a single bank must hold `>500,000` dense high-dimensional embeddings, an approximate nearest-neighbor (ANN / HNSW) vector database is a better fit.
- **High-Concurrency Writes to the *Same* Bank**: Physical file separation gives zero lock contention *across* different project banks (`project_alpha.db` vs. `project_beta.db`), but each individual bank connection pool is intentionally pinned to `MaxOpenConns(1)` to serialize writes deterministically. If hundreds of concurrent agents hammer the *same* `bank_id` with simultaneous writes, requests will queue behind SQLite's `busy_timeout(5000)`.
- **Cross-Bank Global Search**: Physical isolation means `project_alpha.db` and `project_beta.db` share no tables or indexes. Bubo cannot execute a single SQL query across all banks at once; cross-project federation must be queried bank-by-bank at the client layer.

### 6.2 Known Shortcomings & v0.1 Limitations

1. **Local Deterministic Embeddings Are Lexical/Synonym Hash Vectors**:
   - When running offline without an external embedding provider, `consolidation.Embed` uses a 64-dimensional FNV-1a token-hash vector with small synonym normalization. It is fast, deterministic, and zero-dependency, but it does not have the deep semantic generalization of a `1536`-dimensional neural embedding model.
2. **Synchronous Consolidation on `POST /memories`**:
   - The retain payload accepts `"async": true|false` for Hindsight wire compatibility, and Bubo echoes an `operation_id` (caller-supplied, or a UUIDv7 when `async` is set). Same `operation_id` + same payload replays without duplicating facts; same `operation_id` + different payload returns `409 Conflict`. Extraction and consolidation still execute synchronously within the request lifecycle rather than offloading to a background queue — the id is protocol-compatible acknowledgement, not background execution.
3. **Bank ID Character Set (`^[a-zA-Z0-9:_-]+$`)**:
   - Path traversal is impossible by construction: bank IDs accept letters, numbers, hyphens, underscores, and now **colons** (Hindsight's `coding-agent::{gitProject}` template works as-is); the colon is escaped deterministically inside the `{bank_id}.db` filename. Slashes and spaces stay rejected.
4. **Bank Auto-Create on Retain Only**:
   - Retain into a missing bank mints it (`name = id`), matching Hindsight semantics. Recall, reflect, `GET`, and `DELETE` still return `404` for missing banks, so typo'd bank IDs can't scatter orphan `.db` files through read paths.
5. **Per-Request `X-LLM-*` Headers, No Server-Side Credential Fallback (Decision Closed)**:
   - Dynamic LLM provider negotiation is strictly request-scoped via `X-LLM-Base-URL`, `X-LLM-Model`, and `X-LLM-Key` headers (falling back to deterministic local extraction/consolidation/reflect when absent). A server-side default provider was evaluated and **rejected**: local runs never make unrequested outbound network calls and never persist secrets to disk.

---


## 7. Architecture Documentation

Bubo's architectural decisions, domain schema, consolidation pipeline, hybrid RRF recall, disposition-guided reflect, and multi-bank composition are documented in detail in **[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)**:

- **[1. Key Project & Architecture Decisions](docs/ARCHITECTURE.md#1-key-project--architecture-decisions)**
  - [1.1 Physical Database-Per-Bank Isolation vs. Shared Multi-Tenant Tables](docs/ARCHITECTURE.md#11-physical-database-per-bank-isolation-vs-shared-multi-tenant-tables)
  - [1.2 Dual Transport Security (Loopback TCP & `0600` Unix Domain Sockets)](docs/ARCHITECTURE.md#12-dual-transport-security-loopback-tcp--0600-unix-domain-sockets)
  - [1.3 Deterministic Local Baseline with Optional Per-Request LLM Escalation](docs/ARCHITECTURE.md#13-deterministic-local-baseline-with-optional-per-request-llm-escalation)
- **[2. Technical Inner Workings](docs/ARCHITECTURE.md#2-technical-inner-workings)**
  - [2.1 Per-Bank Domain Model (`facts`, `observations`, `memory_fts`, `entity_links`, `context_map`)](docs/ARCHITECTURE.md#21-per-bank-domain-model)
  - [2.2 Retain & Selective Epistemic Consolidation](docs/ARCHITECTURE.md#22-retain--selective-epistemic-consolidation)
  - [2.3 Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion ($k=60$)](docs/ARCHITECTURE.md#23-hybrid-multi-strategy-recall-with-reciprocal-rank-fusion)
  - [2.4 Disposition-Guided Reflect](docs/ARCHITECTURE.md#24-disposition-guided-reflect)
  - [2.5 Dynamic LLM Negotiation & Secret-Safe Observability](docs/ARCHITECTURE.md#25-dynamic-llm-negotiation--secret-safe-observability)
- **[3. Multi-Bank Composition: Shared Knowledge + Project Knowledge](docs/ARCHITECTURE.md#3-multi-bank-composition-shared-knowledge--project-knowledge)**
- **[4. Native MCP Server: `-mcp` stdio & `/mcp` Streamable HTTP](docs/ARCHITECTURE.md#4-native-mcp-server--mcp-stdio--mcp-streamable-http)**


---

## 8. Color-as-Syntax Glossary

Most contemporary architectural diagrams use colors as decoration. Someone makes the database blue, the microservices green, and the API gateway purple because apparently software architecture now requires interior decorating skills.
The diagrams in this document use **Peter Coad's Four Color Archetypes** (*Color Modeling*), where color encodes domain semantics at a glance:

| Archetype | Color | Hex Fill / Stroke | Meaning in Bubo |
| :--- | :--- | :--- | :--- |
| **Moment-Interval (`mi`)** | **Pink** | `#FADBD8` / `#C0392B` | Time-bound events, requests, transactions, episodic facts, verdicts, and historical state transitions (`RetainRequest`, `EpisodicFact`, `ConsolidationVerdict`, `HistoryEntry`, `RecallQuery`, `TraceEvent`). |
| **Role (`role`)** | **Yellow** | `#FCF3CF` / `#D4AC0D` | Active behavioral responsibilities, gates, negotiants, and pipeline stages (`CorrelationMiddleware`, `SignalDurabilityGate`, `SimilarityGate`, `ContextAliasResolver`, `RRFMerger`, `DynamicLLMClient`). |
| **Party, Place, or Thing (`ppt`)** | **Green** | `#D5F5E3` / `#1E8449` | Durable tangible stores, callers, and persisted graph/index structures (`AgentHarness`, `DBManager`, `BankDatabase {bank_id}.db`, `Observation`, `MemoryFTS5`, `EntityGraph`). |
| **Description (`desc`)** | **Blue** | `#D6EAF8` / `#2874A6` | Catalog-like descriptive metadata, schemas, and configuration values (`ContextMapEntry`, `BankMetadata`, `VerdictSchema`, `LLMConfig`). |

The value here is not the palette. It is that assigning a color forced the architect to make a semantic decision, establishing what kind of responsibility that class should have.
That makes color modeling a design diagnostic technique, not merely a documentation convention.

( yes, I'm THAT old... )

I find it particularly relevant to agentic development, since the agent must classify every element before rendering it.

That provides several advantages:
- Consistent documentation across different agents and model providers.
- Explicit semantic decisions during diagram generation.
- Reviewable diagram source code.
- Automated checks for unclassified nodes.
- Less arbitrary visual variation across documentation.

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    D["Description (Blue)<br/>Catalog / Schema / Alias Note"]:::desc
    P["Party, Place, Thing (Green)<br/>Bank DB / Observation / FTS5"]:::ppt
    R["Role (Yellow)<br/>Gate / Resolver / Merger"]:::role
    M["Moment-Interval (Pink)<br/>Request / Fact / Verdict / History"]:::mi

    D -->|" describes / classifies "| P
    P -->|" plays / participates in "| R
    R -->|" executes / records "| M
```

## 🍺 Support Bubo-memory on Ko-fi

In the best open-source tradition, Bubo is the result of scratching my own itch.
I wanted persistent memory for my AI coding agents without constantly reminding them to remember, maintaining heavyweight container stacks, or sacrificing half my available RAM to infrastructure.
So I built Bubo: lean, dependency-minimal, open-source infrastructure for local-first AI agents.
No grand ambitions of revolutionizing artificial intelligence. No distributed infrastructure looking for a problem to solve.
Just a little owl hooting in the background, without bringing my work laptop's questionable hardware to its knees.

<p align="center">
  <a href="https://ko-fi.com/brethel">
  <img
    width="223"
    height="30"
    alt="Support me on Ko-fi"
    src="https://raw.githubusercontent.com/Brethel/bubo-memory/develop/docs/ko-fi-support.svg"
  />
  </a>
</p>

> **Free software. Questionable fuel.**
> This project is free, but the beer, buffalo wings, and LLM tokens that fuel its development aren't.
> If you find it useful, consider buying me a beer, sponsoring a chicken wing, or funding a few thousand tokens of artificial intelligence.
> Every contribution helps turn questionable dietary choices into useful software.
>
> **[https://ko-fi.com/brethel](https://ko-fi.com/brethel)**

---
