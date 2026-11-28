<p align="center">
  <img src="docs/bubo-logo.png" alt="Bubo Logo" width="180" height="180" />
</p>

# Bubo (`bubo-memory`)

> **The Minimal Biomimetic Memory Engine for AI Agents** — a zero-bloat, single-binary Go runtime backed by physically isolated per-project SQLite3 databases (`{bank_id}.db`), full-text BM25 (`FTS5`), float32 vector cosine similarity, 2-hop entity graphs, selective epistemic consolidation, and **Hindsight v1 client plugin protocol compatibility** (validated by Bubo's 28-scenario BDD contract suite; versioned compatibility matrix landing in v1.1).

>
> *"Some projects claim to be Something-on-Steroids—larger, bulkier, heavier. 
> **Bubo is Hindsight-on-Ozempic™**: compatible with Hindsight's client plugin protocol, just radically leaner, faster, and free of container bloat."*


[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![SQLite3 WAL + FTS5](https://img.shields.io/badge/SQLite3-WAL%20%2B%20FTS5-003B57?logo=sqlite&logoColor=white)](internal/db/schema.sql)
[![BDD Godog](https://img.shields.io/badge/BDD-28%20Scenarios%20Passing-2EA44F)](features/)
[![Hindsight Protocol](https://img.shields.io/badge/Hindsight%20Client%20Protocol-Wire%20Compatible-6F42C1)](docs/RELEASE_1.1_PLAN.md)

[![Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20Bubo-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/brethel)


---

## ☕ Support Bubo-memory on Ko-fi

Bubo is built as lean, dependency-minimal open-source infrastructure for local-first AI agents. If Bubo saves you from running heavyweight container stacks or helps your agent harness stay fast and predictable, please consider fueling its development on **Ko-fi**:

<p align="center">
  <a href="https://ko-fi.com/brethel">
  <img
  width="223"
  height="30"
  alt="Support me on Ko-fi"
  src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='223' height='30' viewBox='0 0 223 30'%3E
  %3Crect width='223' height='30' rx='8' fill='%2372A4F2'/%3E
  %3Cg transform='translate(20 4)' stroke-linejoin='round' stroke-linecap='round'%3E
    %3Cpath d='M15 8H18Q22 8 22 12Q22 16 18 16H15' fill='none' stroke='white' stroke-width='5'/%3E
    %3Cpath d='M15 8H18Q22 8 22 12Q22 16 18 16H15' fill='none' stroke='%23202020' stroke-width='2'/%3E
    %3Crect x='2' y='5' width='15' height='16' rx='3' fill='%23FFBB24' stroke='white' stroke-width='5'/%3E
    %3Crect x='2' y='5' width='15' height='16' rx='3' fill='%23FFBB24' stroke='%23202020' stroke-width='2'/%3E
    %3Cpath d='M2 9Q-1 7 2 5Q1 2 5 2Q8 -1 11 2Q15 0 16 4Q20 4 18 8Q16 10 13 8Q10 11 7 8Q4 11 2 9Z' fill='%23FFFFFF' stroke='%23202020' stroke-width='1.5'/%3E
    %3Cpath d='M6 12V17M10 12V17' stroke='%23FFE39A' stroke-width='2'/%3E
    %3Ccircle cx='13.5' cy='14' r='1' fill='%23FFF1C4'/%3E
  %3C/g%3E
  %3Ctext x='56' y='20' font-family='Arial,Helvetica,sans-serif' font-size='13.5' font-weight='600' fill='%23202020' textLength='132' lengthAdjust='spacingAndGlyphs'%3ESupport me on Ko-fi%3C/text%3E
  %3C/svg%3E"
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

## Table of Contents

1. [What Bubo Proposed to Be](#1-what-bubo-proposed-to-be)
2. [How to Build, Run, and Use Bubo](#2-how-to-build-run-and-use-bubo)
   - [2.1 Build & Start the Daemon](#21-build--start-the-daemon)
   - [2.2 Connecting Agentic Coding Harnesses (Claude Code, OpenCode, Codex, Cursor, Cline, Pi)](#22-connecting-agentic-coding-harnesses-claude-code-opencode-codex-cursor-cline-pi)
   - [2.3 Complete API Walkthrough (`curl`)](#23-complete-api-walkthrough-curl)
   - [2.4 Multi-Bank Composition: Shared Knowledge + Project Knowledge](#24-multi-bank-composition-shared-knowledge--project-knowledge)
3. [Key Project & Architecture Decisions](#3-key-project--architecture-decisions)

4. [Inner Workings](#4-inner-workings)
   - [4.1 Per-Bank Domain Model](#41-per-bank-domain-model)
   - [4.2 Retain & Selective Epistemic Consolidation](#42-retain--selective-epistemic-consolidation)
   - [4.3 Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion](#43-hybrid-multi-strategy-recall-with-reciprocal-rank-fusion)
   - [4.4 Disposition-Guided Reflect](#44-disposition-guided-reflect)
   - [4.5 Dynamic LLM Negotiation & Secret-Safe Observability](#45-dynamic-llm-negotiation--secret-safe-observability)
5. [Testing & Executable BDD Specifications](#5-testing--executable-bdd-specifications)
   - [Implementing Ontologies on Bubo → `docs/ONTOLOGIES_ON_BUBO.md`](docs/ONTOLOGIES_ON_BUBO.md)
6. [When Bubo Is Not Recommended: Shortcomings & Known Limitations](#6-when-bubo-is-not-recommended-shortcomings--known-limitations)
7. [Color-as-Syntax Glossary](#7-color-as-syntax-glossary)


---

## 1. What Bubo Proposed to Be

Most agent memory engines require heavyweight multi-container stacks (Python workers, external PostgreSQL/`pgvector` clusters, Redis queues, and dozens of static provider SDKs). For local coding agents and multi-worktree developer harnesses, that operational tax is backwards. While other projects brag about being *"Something-on-Steroids"* (bigger, heavier, more moving parts), **Bubo is Hindsight-on-Ozempic™**: it sheds the multi-gigabyte container diet down to a single static Go binary while remaining **wire-compatible with the Hindsight v1 client plugin protocol**.


**Bubo** was designed around four strict principles:

1. **Hindsight Client Plugin Protocol Compatibility + Dynamic `X-LLM-*` Negotiation**: Any existing Hindsight client plugin, harness, or SDK can point straight at Bubo with zero client code changes (`/v1/default/banks/{bank_id}/memories`, `/memories/recall`, `/reflect`, bank CRUD, and `/health`). Runtime model endpoints and credentials (`X-LLM-Base-URL`, `X-LLM-Model`, `X-LLM-Key`) are negotiated per request without persisting secrets or restarting the daemon. Compatibility is enforced by Bubo's executable BDD contract suite today; a versioned compatibility matrix and published behavioral deviations (synchronous consolidation despite the `async` flag, explicit bank creation, bank ID character restrictions — see [Known Limitations](#6-when-bubo-is-not-recommended-shortcomings--known-limitations)) land in v1.1 per [Epic E5](docs/RELEASE_1.1_PLAN.md#10-epic-e5--hindsight-compatibility-p0).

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

## 2. How to Build, Run, and Use Bubo

### 2.1 Build & Start the Daemon


```sh
# Build the single static binary into ./bin/bubo
make build

# Run over loopback TCP (default 127.0.0.1:8888) with TRACE (-vv) structured JSON logs
./bin/bubo -data-dir .bubo -addr 127.0.0.1:8888 -vv

# Or run over a local Unix Domain Socket (created with strict 0600 permissions)
./bin/bubo -data-dir .bubo -listen unix:///tmp/bubo.sock -v
```

#### CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-addr` | `127.0.0.1:8888` | TCP address or socket path when `-listen` is omitted |
| `-network` | `tcp` | Network type (`tcp` or `unix`) when using `-addr` |
| `-listen` | *(empty)* | Explicit listener URL (`tcp://127.0.0.1:8888` or `unix:///tmp/bubo.sock`) |
| `-data-dir` | `.bubo` | Directory for isolated `{bank_id}.db` SQLite files (`0700` dir, `0600` files) |
| `-log-level` | `info` | Structured JSON log level: `info`, `debug`, or `trace` |
| `-v` | `false` | Shortcut for `-log-level=debug` |
| `-vv` | `false` | Shortcut for `-log-level=trace` (emits consolidation & cosine scan telemetry) |
| `-version` | `false` | Print binary version (`bubo-1.0.0`) and exit |

---

### 2.2 Connecting Agentic Coding Harnesses (Claude Code, OpenCode, Codex, Cursor, Cline, Pi)

Because Bubo is wire-compatible with Hindsight's v1 client plugin protocol — a compatibility enforced by Bubo's executable BDD contract suite and formally versioned by the v1.1 compatibility matrix (Epic E5) — existing Hindsight coding-agent plugins and extensions connect to Bubo out of the box (`--server self-hosted --api-url http://127.0.0.1:8888`).


See **[`docs/AGENT_HARNESSES.md`](docs/AGENT_HARNESSES.md)** for direct plugin links and step-by-step connection instructions for:
1. **Claude Code** (`claude-code`)
2. **OpenCode** (`opencode` / `opencode2`)
3. **OpenAI Codex CLI** (`codex`)
4. **Cursor** (`cursor-cli` / Cursor IDE)
5. **Cline** (`cline-cli`)
6. **Pi (`pi.dev`)** (`pi`)

---

### 2.3 Complete API Walkthrough (`curl`)



#### 1. Health Check
```sh
curl -s http://127.0.0.1:8888/health
# {"status":"ok","version":"bubo-1.0.0"}
```

#### 2. Create an Isolated Memory Bank (`project_alpha.db`)
```sh
curl -s -X PUT http://127.0.0.1:8888/v1/default/banks/project_alpha \
  -H "Content-Type: application/json" \
  -d '{"name": "Alpha Project"}'
# {"id":"project_alpha","name":"Alpha Project"}
```

#### 3. Register a Lightweight Context Mapping (Alias $\rightarrow$ Canonical)
Context mappings are strictly descriptive (`entity`, `term`, or `system`). Policy, permission, state-machine, or action-trigger rules are rejected at the boundary.
```sh
curl -s -X PUT http://127.0.0.1:8888/v1/default/banks/project_alpha/context-map \
  -H "Content-Type: application/json" \
  -d '{
    "alias": "auth_service",
    "canonical": "user-svc",
    "kind": "entity",
    "note": "Core user authentication microservice"
  }'
```

#### 4. Retain Memories (Deterministic Local Mode or Dynamic `X-LLM-*` Provider Mode)
```sh
# Deterministic local extraction + selective consolidation (zero external API calls)
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/project_alpha/memories \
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
# {"async":false,"bank_id":"project_alpha","items_count":1,"success":true}

# Or negotiate an OpenAI-compatible LLM provider per request (API key or OAuth bearer token)
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/project_alpha/memories \
  -H "Content-Type: application/json" \
  -H "X-LLM-Base-URL: https://api.deepseek.com/v1" \
  -H "X-LLM-Model: deepseek-chat" \
  -H "X-LLM-Key: sk-your-ephemeral-token" \
  -d '{"items":[{"content":"Primary database is SQLite3."}]}'
```

#### 5. Hybrid Multi-Strategy Recall (Vector Cosine + FTS5 BM25 + 2-Hop Graph + RRF)
```sh
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/project_alpha/memories/recall \
  -H "Content-Type: application/json" \
  -d '{
    "query": "What database does auth_service use?",
    "budget": 5,
    "types": ["world", "experience", "observation"],
    "prefer_observations": true,
    "tags": ["infra"]
  }'
```

#### 6. Disposition-Guided Reflect (Grounded strictly in verified `observations` & `history`)
```sh
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/project_alpha/reflect \
  -H "Content-Type: application/json" \
  -d '{
    "query": "Are we still running PostgreSQL or SQLite3?",
    "context": "Preparing migration checklist",
    "budget": 5
  }'
# {"text":"The auth_service database is SQLite3","based_on":["obs_fact_..."]}
```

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

### 2.4 Multi-Bank Composition: Shared Knowledge + Project Knowledge

A single Bubo daemon holds **any number of bank databases simultaneously** — `db.Manager` is a lazy connection registry, and every request names its target bank in the URL path. This makes layered knowledge architectures a first-class, zero-code feature:

- **A shared business-unit bank** (`bu_common`) stores org-wide facts: platform decisions, conventions, glossary, vendor choices.
- **Per-project banks** (`project_alpha`, `project_beta`, ...) store repo-specific facts. Physical file isolation guarantees Alpha can never leak into Beta, while both can draw on the shared layer.
- Banks keep independent lifecycles: separate `0600` WAL files, independent backup/delete, independent concurrent writers.

**Composition happens client-side** — the harness recalls from each bank and merges the results (RRF-merging two ranked lists is a 5-line formula). This keeps the Hindsight v1 wire contract untouched and adds no in-server config surface:

```sh
# 1. Create the shared layer and one project bank on the same daemon
curl -s -X PUT http://127.0.0.1:8888/v1/default/banks/bu_common -d '{"name":"Business Unit Knowledge"}'
curl -s -X PUT http://127.0.0.1:8888/v1/default/banks/project_alpha -d '{"name":"Alpha Project"}'

# 2. Retain org-wide knowledge into the shared bank
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/bu_common/memories \
  -d '{"items":[{"content":"The organization standardizes on SQLite3 for local agent memory."}]}'

# 3. Retain project-specific knowledge into the project bank
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/project_alpha/memories \
  -d '{"items":[{"content":"Alpha project uses port 8080 for its dev server."}]}'

# 4. Compose: recall from both banks, merge client-side
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/bu_common/memories/recall -d '{"query":"dev server port"}'
curl -s -X POST http://127.0.0.1:8888/v1/default/banks/project_alpha/memories/recall -d '{"query":"dev server port"}'
```

> **Design boundary:** Bubo deliberately has no in-server cross-bank recall (no `parent_bank` fallback, no federation endpoint). A recall query touches exactly one `{bank_id}.db`. If layered retrieval ever becomes a proven hot path, the smallest future change is a client-side merge helper — not a new wire contract.

---

## 3. Key Project & Architecture Decisions

### 3.1 Physical Database-Per-Bank Isolation vs. Shared Multi-Tenant Tables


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

### 3.2 Dual Transport Security (Loopback TCP & `0600` Unix Domain Sockets)

`internal/transport.Server` supports both TCP (`tcp://127.0.0.1:8888`) and local IPC (`unix:///tmp/bubo.sock`):

- **Active Socket Protection**: Before binding a Unix socket path, Bubo probes whether an active listener already responds on that socket. If active, startup refuses to clobber the running daemon.
- **Safe Stale Socket Cleanup**: If the path is an inactive Unix socket file left behind by a crash, Bubo unlinks it before binding and immediately sets `0600` permissions on the new socket.
- **Regular File Protection**: If a regular file exists at the socket path, Bubo refuses to delete or overwrite it.

### 3.3 Deterministic Local Baseline with Optional Per-Request LLM Escalation

Bubo never requires a live external LLM to run, test, or pass its acceptance suite. When `X-LLM-*` headers are absent, Bubo uses deterministic local sentence/clause extraction, 64-dimensional FNV-1a L2-normalized float32 embeddings, and deterministic consolidation triage. When complete `X-LLM-*` headers are provided, Bubo dispatches OpenAI-compatible `/chat/completions` calls with a 10-second timeout and 1 MiB response cap.

---

## 4. Inner Workings

### 4.1 Per-Bank Domain Model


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


### 4.2 Retain & Selective Epistemic Consolidation


When `POST /v1/default/banks/{bank_id}/memories` is called, Bubo executes a two-phase transactional pipeline:

1. **Episodic Retain (`Manager.RetainFacts`)**:
   - Validates payload limits (1–100 items, $\le 1\text{ MiB}$ content, valid RFC3339 `timestamp`, $\le 32$ allow-listed `tags`).
   - Extracts atomic `world` and `experience` facts and computes 64-dim `float32` embeddings.
   - Resolves any extracted entity aliases through `context_map` (`auth_service` $\rightarrow$ `user-svc`) so raw alias names never pollute `entity_links`.
   - Commits `facts`, `memory_fts`, and canonical `entity_links` in one SQLite transaction.
2. **Selective Epistemic Consolidation (`Manager.ConsolidateFactsWithTriage`)**:
   - **Gate 1 — Signal & Durability Gate (`consolidation.Eligible`)**: Rejects greetings, transient chatter (`"User said good morning"`), and short low-signal utterances *before* any candidate scan or LLM triage call.
   - **Gate 2 — Candidate Similarity Gate (`findCandidateObservations`)**: Scans existing `observations` using float32 cosine similarity to select the top 5 candidates and records `cosine_scan_ms`.
   - **Gate 3 — Strict Verdict Validation (`consolidation.ParseVerdict`)**: Triage must produce a strict JSON verdict with `DisallowUnknownFields()` and exactly one action:
     - `new`: Inserts a new observation with `proof_count = 1`, `history = []`, FTS5 row, and canonical entity links.
     - `confirms`: Increments `proof_count = proof_count + 1` on the target observation.
     - `supersedes`: Appends `{timestamp, old_text, reason}` to `history`, updates observation `text` and `embedding`, increments `proof_count`, refreshes `memory_fts`, and updates canonical `entity_links`.
     - `unrelated`: Leaves `observations` untouched.
   - **Atomic Commit**: All observation, FTS5, history, and entity-link mutations commit inside a single SQLite transaction. Any invalid verdict rolls back the entire transaction.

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

### 4.3 Hybrid Multi-Strategy Recall with Reciprocal Rank Fusion


`POST /v1/default/banks/{bank_id}/memories/recall` eliminates retrieval blind spots by running three complementary search arms in parallel over `{bank_id}.db` and merging their ranked ID lists with **Reciprocal Rank Fusion (RRF, $k=60$)**:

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

### 4.4 Disposition-Guided Reflect


`POST /v1/default/banks/{bank_id}/reflect` synthesizes answers strictly grounded in verified `observations`:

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

### 4.5 Dynamic LLM Negotiation & Secret-Safe Observability


Every HTTP request passes through `logger.CorrelationMiddleware`:

- **UUID v7 Correlation Propagation**: Preserves a valid incoming time-ordered UUID v7 `X-Correlation-ID` or generates a new one, returning it in the response header and attaching `correlation_id` to every structured JSON log line (`INFO`, `DEBUG`, `TRACE`).

- **Automatic Credential Redaction (`logger.RedactSecret`)**: Any log attribute matching `key`, `token`, `authorization`, or `password` (including `X-LLM-Key` API keys and `ya29...` browser OAuth bearer tokens) is masked (`sk-****2211`) before hitting the output stream.
- **Stateless `401` Expiry Propagation**: If an upstream OpenAI-compatible provider returns `401 Unauthorized` for an expired OAuth token, Bubo propagates `401 Unauthorized` and `X-Correlation-ID` directly back to the client harness so it can refresh and retry.

```mermaid
sequenceDiagram
    autonumber
    box rgb(213, 245, 227) PPT (Green): Caller
        participant H as Agent Harness
    end
    box rgb(252, 243, 207) Role (Yellow): Pipeline & Upstream Provider
        participant M as Correlation & Redaction Middleware
        participant E as Bubo Retain/Reflect Handler
        participant U as Upstream OpenAI-Compatible LLM
    end

    rect rgb(250, 219, 216)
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
    end
```

---

## 5. Testing & Executable BDD Specifications


Bubo was built slice-by-slice using **BDD $\rightarrow$ TDD (Unit) $\rightarrow$ Production Code $\rightarrow$ Integration Tests**. All 9 Gherkin feature specifications in [`features/`](features/) run in strict `cucumber/godog` mode — by default, as part of every `go test ./...` run:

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
| [`features/reflect.feature`](features/reflect.feature) | 2 | Verifiable `based_on` citations and supersession history clarification |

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

## 6. When Bubo Is Not Recommended: Shortcomings & Known Limitations

Bubo's radical simplicity is deliberate—every architectural choice trades horizontal cloud scale for local speed, physical isolation, and zero operational overhead. You should understand where those trade-offs stop working in your favor.

### 6.1 When Bubo Is *Not* Recommended

- **Multi-Node Distributed Clusters or Serverless Deployments**: Bubo stores each bank as a local SQLite3 file (`{dataDir}/{bank_id}.db` in `WAL` mode). SQLite `WAL` requires a single host kernel with POSIX shared memory (`-shm`). Do **not** run multiple Bubo instances against a shared NFS, EFS, or SMB network mount. If you need horizontally scaled stateless workers writing to a shared cluster across regions, use PostgreSQL/`pgvector` or Hindsight Cloud.
- **Million-Vector Corpora per Single Bank**: Bubo scans packed `float32` vectors in Go memory per bank (`O(N)` linear cosine scan). For typical per-repository coding agent memory (`1,000`–`50,000` memories per project), a linear scan takes under `1–4 ms` and avoids index-rebuild complexity. If a single bank must hold `>500,000` dense high-dimensional embeddings, an approximate nearest-neighbor (ANN / HNSW) vector database is a better fit.
- **High-Concurrency Writes to the *Same* Bank**: Physical file separation gives zero lock contention *across* different project banks (`project_alpha.db` vs. `project_beta.db`), but each individual bank connection pool is intentionally pinned to `MaxOpenConns(1)` to serialize writes deterministically. If hundreds of concurrent agents hammer the *same* `bank_id` with simultaneous writes, requests will queue behind SQLite's `busy_timeout(5000)`.
- **Cross-Bank Global Search**: Physical isolation means `project_alpha.db` and `project_beta.db` share no tables or indexes. Bubo cannot execute a single SQL query across all banks at once; cross-project federation must be queried bank-by-bank at the client layer.

### 6.2 Known Shortcomings & v1.0 Limitations

1. **Local Deterministic Embeddings Are Lexical/Synonym Hash Vectors**:
   - When running offline without an external embedding provider, `consolidation.Embed` uses a 64-dimensional FNV-1a token-hash vector with small synonym normalization. It is fast, deterministic, and zero-dependency, but it does not have the deep semantic generalization of a `1536`-dimensional neural embedding model.
2. **Synchronous Consolidation on `POST /memories`**:
   - The retain payload accepts `"async": true|false` for Hindsight wire compatibility, but v1.0 executes fact extraction and selective consolidation synchronously within the request lifecycle rather than offloading to a background queue.
3. **Bank ID Character Restrictions (`^[a-zA-Z0-9_-]+$`)**:
   - To make path traversal impossible by construction, Bubo rejects bank IDs containing colons (`:`), slashes (`/`), or spaces. Hindsight plugins that default to `coding-agent::{gitProject}` (with `::`) must set `"bankIdTemplate": "coding-agent__{gitProject}"` in `$HOME/.hindsight/coding-agent.json`.
4. **Explicit Bank Creation Required Before Retain/Recall**:
   - Bubo returns `404 Not Found` if you retain, recall, or reflect against a `bank_id` that has not been initialized via `PUT /v1/default/banks/{bank_id}` first. It does not auto-vivify banks on write, preventing typo'd bank IDs from silently scattering orphan `.db` files on disk.
5. **Per-Request `X-LLM-*` Headers vs. Persisted Bank Provider Fallback**:
   - In v1.0, dynamic LLM provider negotiation is strictly request-scoped via `X-LLM-Base-URL`, `X-LLM-Model`, and `X-LLM-Key` headers (falling back to deterministic local extraction/consolidation/reflect when absent). Storing default LLM provider credentials in the per-bank `meta` table or auto-probing a local Ollama daemon is intentionally omitted in v1.0 so local runs never make unrequested outbound network calls or persist secrets to disk.

---

## 7. Color-as-Syntax Glossary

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
