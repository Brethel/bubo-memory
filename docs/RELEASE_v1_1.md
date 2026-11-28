# Release v1.1 — Planned Improvements

This document tracks the roadmap for Bubo `v1.1`, filtered through the **leaner-and-meaner** bar: every feature must either preserve Hindsight wire parity, close a real CRUD gap, or follow an existing codebase pattern. Everything else waits for a demonstrated user need (YAGNI).

Rejected and deferred candidates are listed at the bottom with reasons, so they are not re-proposed without new evidence.

---

## 1. In Scope for v1.1

### 1.1 OpenAPI HTTP Interface

Publish a machine-readable [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0) contract for Bubo's HTTP surface so client SDKs, harness plugins, and dashboards generate against the actual wire contract.

| # | Operation | Method & Path | Status |
| :- | :--- | :--- | :--- |
| 1 | Health | `GET /health` | Existing |
| 2 | Create / Update Bank | `PUT /v1/default/banks/{bank_id}` | Existing |
| 3 | Get Bank | `GET /v1/default/banks/{bank_id}` | Existing |
| 4 | Delete Bank | `DELETE /v1/default/banks/{bank_id}` | Existing |
| 5 | List Banks | `GET /v1/default/banks` | **New** — Hindsight wire parity; returns id, name, fact/observation counts, last write time |
| 6 | Retain Memories | `POST /v1/default/banks/{bank_id}/memories` | Existing |
| 7 | Recall | `POST /v1/default/banks/{bank_id}/memories/recall` | Existing |
| 8 | Reflect | `POST /v1/default/banks/{bank_id}/reflect` | Existing |
| 9 | List Context Mappings | `GET /v1/default/banks/{bank_id}/context-map` | Existing |
| 10 | Put Context Mapping | `PUT /v1/default/banks/{bank_id}/context-map` | Existing |
| 11 | Delete Context Mapping | `DELETE /v1/default/banks/{bank_id}/context-map/{alias}` | **New** — removes one alias without touching the rest of the glossary |

Deliverables:

- `docs/openapi.yaml` (OpenAPI 3.1, single source of truth; request/response/error schemas for all endpoints above).
- Served live at `GET /openapi.yaml` and `GET /openapi.json` so clients never load a stale spec.
- CI contract tests validating the spec against actual handler responses.
- Hindsight v1 wire contracts (`retain`, `recall`, `reflect`, bank CRUD) locked to preserve drop-in client compatibility.

### 1.2 Pluggable Embedding Provider Arm

Upgrade recall quality behind the existing dynamic-provider pattern:

- New `X-Embedding-Base-URL`, `X-Embedding-Model`, and `X-Embedding-Key` request headers negotiate an OpenAI-compatible `/embeddings` endpoint per request.
- Reuses the `internal/llm.Client` transport (timeout, size cap, bearer forwarding, `401` propagation).
- Absent headers keep the deterministic local 64-dim hash vectors. No persisted configuration, no network calls unless asked.
- Consolidation candidate retrieval and the recall vector arm both consume the resolved embedder through one interface.

---

## 2. Rejected or Deferred (Do Not Re-Propose Without New Evidence)

| Candidate | Verdict | Reason |
| :--- | :--- | :--- |
| `GET /v1/default/banks/{bank_id}/stats` endpoint | **Cut** | Per-bank counts ship inside `List Banks`; one SQLite query against `{bank_id}.db` covers the rest. A dedicated endpoint is bloat. |
| Persisted bank-level LLM defaults (`meta` table) | **Re-scoped / Deferred** | Storing `llm_api_key` in `meta` persists secrets to disk, contradicting Bubo's security invariant. Only non-secret defaults (`base_url`, `model`) would qualify; keys stay header-only. No BDD scenario demands tier-2 resolution yet. |
| Async consolidation worker + job status endpoint | **Rejected** | Local consolidation is sub-millisecond; provider mode is one HTTP call. A queue, worker pool, and job probe add a distributed system for a problem we do not have. |
| Temporal recall arm (4th RRF arm) | **Deferred** | `mentioned_at`/`event_date` columns already exist, so this can activate later without wire changes. No BDD scenario or user request demands it. |
| TTL sweeper / retention policy | **Rejected** | Background daemons, config surfaces, and vacuum scheduling are exactly the bloat Bubo exists to avoid on restricted hardware. `DELETE` of a bank or manual SQL covers cleanup today. |
| Snapshot / backup export endpoint | **Rejected** | The filesystem already solves it: `sqlite3 project.db "VACUUM INTO 'backup.db'"` or a plain copy in WAL mode. Spec Section 4.1 documents this as a feature. |
| Authentication middleware for TCP | **Rejected** | The security model is already correct: loopback TCP by default and `0600` Unix Domain Sockets for IPC. Token management would add credential lifecycle code with no threat-model payoff. |
| Prometheus `/metrics` endpoint | **Rejected** | `-vv` structured slog with correlation IDs covers diagnosis. A metrics registry in a `<15 MB` single binary contradicts the mission. |

---

## 3. Delivery Discipline

- Same vertical-slice rules as v1.0: **BDD → TDD → Code → Integration Tests**, strict Godog, race detector, `go vet`.
- No new third-party dependencies for the OpenAPI work: the spec is authored by hand and embedded via `go:embed`; contract tests use the existing `httptest` harness.
- The embedding provider arm ships only if its full slice (client, headers, tests, BDD scenario) lands together.
