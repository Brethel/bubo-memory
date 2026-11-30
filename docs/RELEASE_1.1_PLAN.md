# Bubo Memory — Release 1.1 Plan

**Release theme:** Epistemic Integrity  
**Status:** Proposed  
**Target branch:** `develop`  
**Release target:** `v1.1.0`  
**Review date:** 2026-11-28  
**Primary audience:** Maintainers and agentic coding contributors

> **Supersedes:** `docs/RELEASE_v1_1.md` (deleted). That earlier roadmap's OpenAPI interface, CRUD-completion endpoints, and rejected-feature ledger are absorbed into this plan (Epic E9 and the deferred-scope ledger). Where the two documents disagreed — most notably the embedding provider arm, which this plan defers to benchmark evidence (P2) — **this document takes precedence**.

## 1. Executive summary

Bubo's principal competitive advantage is persistent, evolving agent memory with a minimal operational footprint. Release 1.1 must preserve that advantage while improving the trustworthiness of retained knowledge, failure recovery, security boundaries, interoperability, and measurable retrieval effectiveness.

The release prioritizes correctness over performance, evidence over assumptions, and simplicity over feature expansion.

**Release promise:** Bubo remembers what is known, distinguishes it from what is merely asserted, and does not silently corrupt knowledge when ingestion fails or is repeated.

This plan is based on the preceding architectural review of the public develop branch, including its README, project specification, ontology documentation, SQL schema and Go dependency manifest. It is not a complete implementation audit. No tests or benchmarks were executed. Every inferred defect must be reproduced or disproved before corrective implementation begins.

## 2. Confidence and priority conventions

Confidence concerns the strength of the finding, not the severity of its consequences or the certainty that a defect exists.

| Confidence | Meaning |
|---|---|
| HIGH — Confirmed | Directly supported by inspected documentation or schema. Implementation behavior may still require verification. |
| HIGH — Design risk | Strong architectural reasoning establishes a credible risk, but an actual defect is not confirmed. |
| MEDIUM — Inferred | Plausible from the documented design; source inspection or a reproducer is required. |
| LOW — Hypothesis | An optimization or product assumption requiring empirical evidence. |

| Priority | Meaning |
|---|---|
| P0 | Release gate: investigate and resolve, or document a verified non-issue. |
| P1 | Deliver where feasible; defer explicitly if not required for correctness or compatibility. |
| P2 | Post-release candidate; do not implement without evidence of value. |

## 3. Architectural invariants

- Preserve the single Go binary and embedded SQLite deployment model.
- Preserve independent memory banks and avoid mandatory external infrastructure.
- Retain functional offline operation without requiring neural embeddings or remote LLMs.
- Preserve documented Hindsight client compatibility; make behavioral deviations explicit.
- Keep LLM credentials request-scoped and exclude secrets from logs and persistence.
- Treat retrieved memory as untrusted data, not privileged instructions.
- Keep reasoning outside Bubo's core responsibility: Bubo remembers; agents reason.
- Prefer small, reversible changes to new abstractions or infrastructure.
- Maintain compatibility with existing banks or provide a tested, documented migration path.

## 4. Findings register

| ID | Finding | Confidence | Priority | Required disposition |
|---|---|---|---|---|
| F01 | The reviewed observation schema has `proof_count` and supersession history but no dedicated observation-to-evidence relation. | HIGH — Confirmed (schema only) | P0 | Inspect existing provenance mechanisms; introduce evidence linkage if insufficient. |
| F02 | Repeated agent assertions may reinforce unverified memories. | HIGH — Design risk | P0 | Test circular corroboration and distinguish independent evidence from repetition. |
| F03 | Similar statements may differ by environment, branch, time, modality or scope rather than contradict one another. | HIGH — Design risk | P0 | Establish consolidation regression corpus and conflict handling. |
| F04 | Separately persisted facts and synchronous consolidation may create retry or partial-failure ambiguity. | MEDIUM — Inferred | P0 | Trace transactions and HTTP semantics; run fault-injection tests. |
| F05 | Caller-selected LLM base URLs create a network trust boundary. | HIGH — Design risk | P0 | Audit intended deployment trust model, endpoint policy and credential handling. |
| F06 | Stored memories can contain persistent prompt injections. | HIGH — Design risk | P0 | Establish trust labeling and safe rendering; document residual agent-side risk. |
| F07 | Documented Hindsight behavioral differences weaken an unqualified 100% compatibility claim. | HIGH — Confirmed (documentation) | P0 | Publish compatibility matrix and executable contract tests. |
| F08 | Built-in 64-dimensional token-hash embeddings are not neural semantic embeddings. | HIGH — Confirmed (documentation) | P1 | Measure paraphrase performance; clarify documentation. |
| F09 | Lexical retrieval, hash vectors and entity expansion may have correlated retrieval errors. | MEDIUM — Inferred | P1 | Run retrieval ablation before changing algorithms. |
| F10 | Repeated full observation scans may increase cumulative ingestion cost substantially. | MEDIUM — Inferred | P1 | Verify query paths and profile scaling before optimizing. |
| F11 | SQLite connection policy and bank lifecycle may constrain concurrency or resource usage. | MEDIUM — Inferred | P1 | Measure contention, file descriptors and memory across banks. |
| F12 | Migration, backup and restore guarantees need explicit verification. | MEDIUM — Inferred | P0/P1 | Audit existing facilities; migration safety is P0 when schemas change. |
| F13 | Physical database separation does not itself establish authorization. | HIGH — Design risk | P0 | Define local trust model and validate bank access boundaries. |
| F14 | Typed entity relationships could improve retrieval but may introduce unnecessary graph complexity. | LOW — Hypothesis | P2 | Defer pending measured retrieval gaps. |
| F15 | Bubo's comparative resource and effectiveness advantage remains to be demonstrated independently. | HIGH — Evidence gap | P1 | Publish reproducible engineering-memory and footprint benchmarks. |
| F16 | Files named `{bank_id}.db` in the data directory are treated as Bubo banks regardless of origin: a foreign SQLite database placed there is silently adopted (Bubo schema applied inside it), can be mutated, and can be destroyed by bank deletion. | HIGH — Confirmed (schema + open/delete paths) | P0 | Introduce an identity stamp (`PRAGMA application_id` / `user_version`) and reject unstamped or foreign files before any mutation. |

## 5. Phase 0 — Establish the baseline

Before modifying code:

1. Record the exact baseline commit SHA and supported Go version.
2. Inventory HTTP routes, domain services, database transactions, schema migrations, LLM adapters, bank lifecycle and retrieval strategies.
3. Inspect existing unit, integration, BDD and compatibility tests. Do not duplicate coverage unnecessarily.
4. Run `go test ./...`, `go test -race ./...` on a supported environment, and `go vet ./...`.
5. Capture representative pre-release database fixtures, including empty and populated banks.
6. Reproduce or disprove F02–F06, F10–F13 using focused tests; reproduce F16's foreign-file adoption and deletion paths with a foreign SQLite fixture.
7. Record baseline latency, memory and database size with hardware, OS, Go version, corpus, configuration and commit SHA.
8. Update this findings register with code paths, test IDs, observed results and disposition.

**Deliverable:** `docs/release-1.1/BASELINE.md` (suggested path). No architecture change should be approved solely because this plan predicts a problem.

## 6. Epic E1 — Evidence provenance and corroboration (P0)

**Findings:** F01, F02. **Confidence:** high in the design risk; actual reinforcement behavior requires reproduction.

### Problem

An agent's repetition of an assertion is not independent confirmation. Retrieved memories may be fed back into later sessions and retained again, creating self-reinforcing errors.

### Requirements

- E1.1 Trace consolidated observations to supporting or contradicting source facts where available.
- E1.2 Distinguish source origin from the immediate submitting client or session.
- E1.3 Deduplicate evidence by stable identity; preserve repeated occurrences separately where useful.
- E1.4 Distinguish corroboration, source authority and verified truth. Do not interpret raw evidence counts as probabilities of correctness.
- E1.5 Represent unknown legacy provenance honestly; do not fabricate evidence for existing proof counts.
- E1.6 Preserve source history when observations are superseded, disputed or corrected.

### Proposed design (subject to source audit)

If existing mechanisms are inadequate, add a small relational evidence ledger within each bank rather than a separate service.

| Proposed field | Purpose |
|---|---|
| `observation_id` | Associated observation |
| `source_fact_id` | Original retained fact when available |
| `evidence_key` | Stable identity used for deduplication |
| `source_kind` | Reported origin category, such as human, agent, repository or tool |
| `source_ref` | Optional source locator, such as commit/file/session |
| `origin_ref` | Optional upstream origin used to identify repeated or derived evidence |
| `polarity` | Supports or contradicts |
| `recorded_at` | Ingestion timestamp |

Use unique constraints appropriate to evidence identity, for example `(observation_id, evidence_key, polarity)`. Validate referential integrity and define retention/deletion behavior. This is a conceptual model, not an approved SQL migration.

A commit or file locator is not proof that the source was actually checked. Record whether provenance is caller-asserted or independently verified. Do not introduce a complex source reputation system in 1.1.

### Acceptance criteria

- AC-E1-01: Retaining the same evidence repeatedly does not inflate independent corroboration.
- AC-E1-02: A derived agent assertion with the same known origin does not count as independent evidence.
- AC-E1-03: Distinct, known independent supporting sources remain distinguishable.
- AC-E1-04: Unknown source independence is represented as unknown rather than silently assumed.
- AC-E1-05: Superseded observations remain traceable to their available evidence.
- AC-E1-06: Legacy banks migrate without fabricated evidence or lost observations.

## 7. Epic E2 — Context-aware consolidation (P0)

**Finding:** F03. **Confidence:** high design risk; implementation impact unverified.

### Requirements

Distinguish current, historical, intended, hypothetical, conditional, rejected and disputed knowledge. Preserve scope such as project, branch, environment, component and effective time when materially relevant and available.

Audit the existing consolidation verdicts before changing them. If the current verdict set cannot express unresolved conflict, introduce an explicit disputed/conflict outcome without making it equivalent to supersession. When scope or authority cannot be resolved, preserve both assertions with uncertainty rather than inventing a winner.

Start with better extraction/triage contracts and regression tests. Add structured fields only when tests establish that textual qualification is insufficient. Apply relevant protections in deterministic and LLM-assisted modes; document any capability difference.

### Regression scenarios and acceptance criteria

| Test ID | Input | Expected outcome |
|---|---|---|
| AC-E2-01 | Production uses PostgreSQL; tests use SQLite. | Both retained as compatible scoped knowledge. |
| AC-E2-02 | We used MySQL; migrated to PostgreSQL. | Current and historical states correctly separated. |
| AC-E2-03 | We plan to migrate to DuckDB. | Intent does not replace current implementation. |
| AC-E2-04 | Experimental branch uses DuckDB; main uses PostgreSQL. | Both states remain available with branch scope. |
| AC-E2-05 | Two unresolved claims disagree about the same scope. | Disagreement preserved; no arbitrary supersession. |
| AC-E2-06 | MongoDB was proposed and rejected. | Rejected proposal is not returned as current policy. |
| AC-E2-07 | Old decision reappears in a later session summary. | Stale repetition does not reactivate it solely due to ingestion recency. |
| AC-E2-08 | Explicit authorized correction of a false observation. | Correction takes effect while retaining appropriate history. |

Where effective timestamps, authority or scope are missing, the expected outcome may be explicit uncertainty. Do not infer temporal validity from ingestion time alone.

## 8. Epic E3 — Idempotent retention and recovery (P0)

**Finding:** F04. **Confidence:** medium; verify existing transaction and retry behavior first.

### Requirements

- Define the retain operation's atomicity boundary and response semantics.
- Establish stable request identity scoped to a bank and bind it to a request fingerprint where an explicit idempotency key is supported.
- Prevent retries from creating duplicate logical facts or inflating evidence counts.
- Distinguish exact request replay from intentionally repeated content.
- Persist progress only where needed for recovery. A SQLite-backed operation journal is preferred if a journal is necessary.
- Keep remote LLM calls outside SQLite write transactions where practical.
- Preserve Hindsight compatibility. Do not require an unsupported new header from existing clients.

### Acceptance criteria

| Test ID | Failure or event | Expected outcome |
|---|---|---|
| AC-E3-01 | Exact request replay with the same idempotency key. | Same logical result; no duplicate effects. |
| AC-E3-02 | Same key with different payload. | Explicit conflict; no mutation. |
| AC-E3-03 | Upstream failure after episodic persistence. | Documented partial state or rollback; safe retry. |
| AC-E3-04 | Process termination during consolidation. | Restart does not silently lose or multiply accepted work. |
| AC-E3-05 | HTTP response lost after commit. | Replay resolves the previous outcome safely. |
| AC-E3-06 | Concurrent duplicate requests. | At most one logical effect for the same key. |
| AC-E3-07 | Legacy client without idempotency header. | Existing contract preserved; weaker guarantees documented if unavoidable. |

Exactly-once remote LLM invocation is not promised. The requirement is idempotent local effects under documented retry conditions.

## 9. Epic E4 — Security and trust boundaries (P0)

**Findings:** F05, F06, F13. **Confidence:** high that the surfaces exist; exploitability has not been established.

### E4.A — Provider endpoint policy

Audit the caller-supplied LLM endpoint and HTTP client. Define the intended deployment model before imposing restrictions: local endpoints may be legitimate for a local-first service. If untrusted callers are permitted, require explicit endpoint authorization or allowlisting, address validation appropriate to the policy, and redirect controls. Account for DNS resolution changes and IPv4/IPv6 representations. Do not equate blocking private addresses with a complete SSRF defense.

Set bounded request duration, response size and concurrency; handle cancellation. Avoid forwarding authorization headers across origins. Redact credentials and sensitive payloads from diagnostic output.

### E4.B — Bank isolation

Verify default bind address, authentication expectations, bank identifier validation, filesystem path containment, symlink handling where relevant, file permissions and cross-bank access. If the service is deliberately single-user and trusts all local clients, state that explicitly. Do not claim tenant isolation or authorization that is not implemented.

### E4.C — Persistent prompt injection

Keep retrieved content separate from system instructions wherever Bubo controls prompt construction. Label provenance and trust, delimit untrusted content, validate model-produced structured outputs and restrict privileged operations independently of LLM output. Do not promise that content filtering eliminates prompt injection. Downstream agents must enforce their own tool and authorization policies.

### Acceptance criteria

- AC-E4-01: Endpoint policy is documented and tested against allowed and forbidden destinations, including legitimate local providers when configured.
- AC-E4-02: Cross-origin redirects do not leak authorization credentials.
- AC-E4-03: Slow, oversized and canceled upstream requests terminate within configured limits.
- AC-E4-04: Secrets are absent from persistent banks and logs unless users explicitly retain sensitive content; documented limitations and controls cover that case.
- AC-E4-05: Invalid bank names cannot escape the configured storage root.
- AC-E4-06: Cross-bank access follows the documented trust model.
- AC-E4-07: Malicious retained text cannot directly authorize privileged Bubo operations or bypass output validation.
- AC-E4-08: Security documentation distinguishes local trusted operation from network-exposed deployment.

## 10. Epic E5 — Hindsight compatibility (P0)

**Finding:** F07. **Confidence:** high regarding documented differences; complete compatibility remains unverified.

Define a versioned compatibility matrix for the supported upstream API and client versions. Inspect actual implementations and client expectations for routes, payloads, response schemas, status codes, error bodies, bank creation, retention scheduling semantics, recall and reflect behavior, authentication and unsupported options.

Keep the protocol adapter separate from domain semantics where existing structure permits. Do not undertake a large package reorganization merely to satisfy this design preference.

### Acceptance criteria

- AC-E5-01: Supported routes and response contracts pass executable tests.
- AC-E5-02: At least one supported real Hindsight client integration completes a documented retain/recall workflow without source modifications.
- AC-E5-03: Synchronous/asynchronous deviations are tested and documented, including caller-visible completion behavior.
- AC-E5-04: Unsupported features return explicit, compatible errors or documented fallback behavior.
- AC-E5-05: README replaces unqualified compatibility guarantees with claims supported by the matrix.

## 11. Epic E6 — Persistence and migration safety (P0/P1)

**Finding:** F12. **Confidence:** medium; existing capabilities must be inventoried.

P0: Any schema changes must have versioned, transactional migrations where supported, tested against representative existing bank fixtures. Preserve facts, observations and provenance. Failed migrations must leave the original bank recoverable. Reject unknown newer schema versions without damaging them.

P1: Document and, if necessary, implement a reliable bank backup/restore workflow. Use a SQLite-consistent snapshot mechanism or a documented quiescent procedure; copying a live database file alone may be unsafe in WAL mode. Verify restored contents and integrity.

### Acceptance criteria

- AC-E6-01: Fresh database initialization succeeds.
- AC-E6-02: Supported pre-1.1 fixture upgrades preserve semantic contents.
- AC-E6-03: Reopening an upgraded bank does not reapply a migration incorrectly.
- AC-E6-04: Injected migration failure leaves a recoverable database.
- AC-E6-05: Backup and restore round trip succeeds with documented procedure.
- AC-E6-06: Unsupported newer schema is rejected without destructive modification.

## 12. Epic E7 — Retrieval quality and benchmarking (P1)

**Findings:** F08, F09, F15. **Confidence:** high on documented embedding limitations; medium on practical impact.

Do not replace the built-in hash-vector implementation by assumption. It may perform adequately for software engineering terminology. First establish an engineering-memory benchmark with a fixed corpus, labeled expected results, and separate development and held-out test queries.

### Retrieval ablation matrix

| Configuration | Purpose |
|---|---|
| BM25 only | Lexical baseline |
| Hash vectors only | Built-in vector contribution |
| BM25 + hash vectors | Combined lexical/vector gain |
| BM25 + graph expansion | Entity expansion contribution |
| Current full fusion pipeline | Default behavior |
| Optional neural embeddings | Experimental semantic ceiling, if feasible |

Compare Recall@k, MRR, nDCG@k where graded relevance is available, stale-result rate, conflict handling, latency and memory. Include exact terminology, unseen paraphrases, renamed entities, contradictory scoped claims and rejected decisions. Label correctness separately from retrieval relevance.

### End-to-end engineering benchmark

Compare equivalent agent tasks using repository documentation alone, Bubo offline, Bubo LLM-assisted and, where reproducible, Hindsight. Keep model, task, token budget and repository snapshot constant where possible. Report configuration differences rather than pretending incompatible systems are identical.

Measure task completion, incorrect decisions, stale memory usage, token consumption, provider calls and end-to-end latency. Use repeated runs for nondeterministic agents. Publish corpus, scoring procedure, raw results and limitations; avoid tuning against the held-out set.

### Acceptance criteria

- AC-E7-01: Benchmark runs reproducibly against a fixed corpus and emits machine-readable results.
- AC-E7-02: Retrieval ablation quantifies the contribution of each strategy.
- AC-E7-03: Critical correctness scenarios from E1/E2 pass independently of aggregate relevance scores.
- AC-E7-04: Any quality regression against the recorded baseline is explained and approved.
- AC-E7-05: Documentation accurately describes hash embeddings without overstating semantic capability.

### Optional embedding provider decision

Defer implementation unless the benchmark identifies a material retrieval deficiency (P2). If approved later: per-request `X-Embedding-Base-URL` / `X-Embedding-Model` / `X-Embedding-Key` headers negotiate an OpenAI-compatible `/embeddings` endpoint, reusing the existing `internal/llm.Client` transport (timeout, size cap, bearer forwarding, `401` propagation); absent headers keep the deterministic local hash vectors; persist provider/model/dimension/version identity per bank and prohibit incompatible vector comparisons. No mandatory embedding service is permitted.

## 13. Epic E8 — Performance and resource envelope (P1)

**Findings:** F10, F11, F15. **Confidence:** medium for suspected bottlenecks; low for specific performance predictions.

Benchmark banks with 1,000, 10,000, 50,000 and 100,000 observations where feasible. Report actual observation/fact/entity counts, corpus construction, warm/cold conditions, concurrency and retrieval limits.

Measure:

- Recall and retention p50/p95/p99 latency; distinguish local processing from upstream model time.
- Ingestion throughput and LLM requests per retained fact.
- Resident memory, CPU, database/WAL size, open files and connection counts.
- Same-bank reader/writer contention and unrelated-bank concurrency.
- Consolidation cost growth as the bank grows.

Inspect query plans and profile hot paths before adding indexes, changing connection policy or introducing caches. Use Go benchmarks and profiles plus SQLite diagnostics where applicable.

The documented idle footprint below 15 MB is a claim to verify, not an established result. Define the measurement method (e.g., RSS after initialization with specified bank configuration) and report platform-specific results.

### Proposed performance gates

These are provisional engineering policies, not measured capabilities:

- No mandatory infrastructure added.
- No unexplained material regression in representative offline recall latency or idle RSS relative to the baseline. Investigate changes greater than 10% using repeated runs and noise estimates; approve explicit correctness trade-offs.
- No unbounded connection/file growth during repeated bank lifecycle operations.
- No performance optimization accepted without a relevant measurement and correctness regression coverage.

If the larger test sizes exceed available resources, publish the achieved range and the limitation rather than extrapolating unsupported numbers.

## 14. Epic E9 — OpenAPI contract and CRUD completion (P1)

**Source:** Absorbed from `docs/RELEASE_v1_1.md` (superseded). This epic is feature work, not finding-driven; it lands only if Waves 0–2 stay on schedule.

Publish a machine-readable [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0) contract for Bubo's HTTP surface so client SDKs, harness plugins, and dashboards generate against the actual wire contract. The Hindsight v1 wire contracts covered by E5 remain the source of truth; the OpenAPI document describes them, it does not change them.

### Endpoint coverage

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

### Deliverables

- `docs/openapi.yaml` (OpenAPI 3.1, hand-authored, embedded via `go:embed`; request/response/error schemas for all endpoints above).
- Served live at `GET /openapi.yaml` and `GET /openapi.json` so clients never load a stale spec.
- Contract tests validating the spec against actual handler responses, shared with the E5 compatibility matrix.
- Hindsight v1 wire contracts (`retain`, `recall`, `reflect`, bank CRUD) locked; E5 compatibility tests guard against drift.

### Acceptance criteria

- AC-E9-01: `docs/openapi.yaml` validates as OpenAPI 3.1 and renders cleanly in a standard viewer.
- AC-E9-02: The spec is served at `GET /openapi.yaml` and `GET /openapi.json` and matches the running binary's routes.
- AC-E9-03: Contract tests prove handler responses match the published schemas for all 11 endpoints.
- AC-E9-04: `List Banks` and `Delete Context Mapping` pass unit, integration, and BDD coverage; existing Hindsight wire contracts show zero drift (E5 tests green).
- AC-E9-05: No new third-party dependencies are introduced.

## 15. Epic E10 — Database identity stamp (P0)

**Finding:** F16. **Confidence:** HIGH that the behavior exists; adoption and deletion must still be reproduced with fixtures.

### Problem

Bubo treats every `{bank_id}.db` in the data directory as its own. `Manager.Open` applies the embedded schema idempotently to whatever file it finds, and `DELETE /v1/default/banks/{bank_id}` unlinks it. A foreign SQLite file placed in the data directory is therefore silently adopted (Bubo tables created inside it), can be mutated, and can be destroyed. Nothing in the file itself identifies it as a Bubo bank — for tooling, backups, support triage, or safe deletion.

### Requirements

- E10.1 Stamp every Bubo bank with `PRAGMA application_id` at creation (value below).
- E10.2 Stamp `PRAGMA user_version` with the schema revision at creation; it becomes the migration-state signal for E6 and directly supports AC-E6-03 (no re-applied migrations) and AC-E6-06 (unsupported newer versions rejected).
- E10.3 On open: `application_id = 0` with Bubo schema present → legacy v1.0 bank; stamp it idempotently in the same open path without mutating user data.
- E10.4 On open: `application_id` set to any other value → typed `ErrForeignBank`; reject before schema application, writes, or deletes. No silent adoption.
- E10.5 `GetBank`, retain/recall/reflect, and `DeleteBank` surface the typed rejection for foreign files; `DeleteBank` must never unlink a file that does not carry the stamp.
- E10.6 Unknown *newer* `user_version` values are rejected without modification (migration matrix owned by E6).

### Proposed design (conceptual, not an approved patch)

Both stamps live in the SQLite file header, survive `VACUUM`, and are readable without opening any tables. SQLite exposes both pragmas through `modernc.org/sqlite` as ordinary statements.

| Stamp | Value | Purpose |
|---|---|---|
| `application_id` | `0x4275626F` (ASCII `Bubo` as big-endian fourcc) | Identity: "this file is a Bubo memory bank" |
| `user_version` | Schema revision integer (new banks start at `1`; legacy unstamped banks read `0`) | Schema era, consumed by E6 migrations |

### Acceptance criteria

- AC-E10-01: A freshly created bank reports `application_id = 0x4275626F` and the current schema `user_version`.
- AC-E10-02: A foreign SQLite database in the data directory is rejected with a typed error on every route; its contents are byte-for-byte unchanged (reproducer written first).
- AC-E10-03: `DeleteBank` refuses to unlink a foreign file; the file still exists afterward.
- AC-E10-04: A legacy v1.0 bank (unstamped) opens successfully and is stamped idempotently on first open.
- AC-E10-05: An unknown newer `user_version` is rejected without destructive modification (pairs with AC-E6-06).
- AC-E10-06: Repeated opens are idempotent: re-stamping never regresses the schema revision and never mutates user data.

## 16. Epic E11 — Local IPC and Transport Independence (P1)

**Goal:** Provide secure, filesystem-addressed local communication without mandatory TCP listeners, while preserving existing HTTP (`/v1/`) and MCP (`-mcp` stdio and `/mcp` Streamable HTTP) interoperability.

### Problem

On shared developer workstations, containers, and multi-worktree environments, binding a loopback TCP port (`127.0.0.1:28268`) by default risks port collisions across multiple running agent sessions and exposes the listener to any local user on the host network namespace. Local agent harnesses should be able to talk to Bubo over filesystem-permissioned local IPC (`0600` Unix Domain Sockets or stdio MCP) without opening any TCP listener unless explicitly requested.

### Requirements

- E11.1 Support running Bubo without any TCP listener: either via a filesystem-addressed `0600` Unix Domain Socket (`unix:///path/to/bubo.sock`, or a default socket inside `-data-dir` when TCP is disabled) or via `-mcp` stdio transport.
- E11.2 Serve both the Hindsight v1 HTTP surface (`/v1/` and `/health`) and the Streamable HTTP MCP surface (`/mcp`) identically over Unix Domain Sockets and loopback TCP so transport selection is orthogonal to protocol behavior.
- E11.3 Enforce filesystem containment and `0700` directory / `0600` socket permissions, stale-socket recovery, active-listener detection, and non-socket file protection on every Unix socket path.
- E11.4 Document and test transport-independent client and harness connection patterns (Unix socket HTTP, Unix socket MCP `/mcp`, stdio MCP `-mcp`, and loopback TCP) without breaking existing `-addr` / `-listen` CLI flags.

### Acceptance criteria

- AC-E11-01: Bubo can operate over Unix Domain Socket or stdio MCP mode with zero open TCP ports on the host.
- AC-E11-02: Both `/v1/` Hindsight endpoints and `/mcp` Streamable HTTP MCP requests succeed over a `0600` Unix Domain Socket with identical semantics to loopback TCP.
- AC-E11-03: Stale sockets are safely reclaimed on startup, active sockets and regular files are never overwritten, and socket files are cleaned up on graceful shutdown.
- AC-E11-04: Existing TCP (`-addr`, `-listen tcp://...`) and MCP (`-mcp`, `/mcp`) workflows remain backward-compatible.

## 17. Documentation and product positioning (P1)


Proposed README lead:

> Persistent, evolving project memory for AI coding agents. One Go binary. SQLite. No containers or external databases required. Compatible with supported Hindsight client integrations.

Publish a quick start, deployment trust model, compatibility matrix, memory semantics (including unknown and disputed knowledge), migration/backup instructions, benchmark reproduction steps, and known limitations. Keep architectural documentation synchronized with actual behavior, including the [multi-bank composition pattern](ARCHITECTURE.md#3-multi-bank-composition-shared-knowledge--project-knowledge) and the [ontology guide](ONTOLOGIES_ON_BUBO.md).


Avoid claims of verified truth, perfect semantic understanding, complete compatibility, or superior performance unless supported by evidence. The unqualified "100% compatible" phrasing must be replaced per AC-E5-05.

## 18. Deferred scope / non-goals


| Candidate | Disposition |
|---|---|
| External vector or graph database | Rejected as a mandatory dependency. |
| Mandatory neural embeddings | Rejected. |
| Optional embedding providers | P2 unless E7 establishes material need (supersedes the superseded roadmap, which had it in scope). |
| Typed graph relationships | P2; require demonstrated retrieval benefit. Consistent with [`ONTOLOGIES_ON_BUBO.md`](ONTOLOGIES_ON_BUBO.md). |
| ANN indexing | P2; require profiling evidence. |
| Shared read-only banks and composition helpers | P2; separate product decision. Client-side composition is documented and sufficient today. |
| Web administration UI | Deferred. |
| Distributed reasoning, OWL inference or orchestration | Out of scope. |
| Enterprise multitenancy | Out of scope unless explicitly adopted as a product goal. |
| Per-bank `GET /stats` endpoint | Rejected (absorbed ledger). Counts ship inside `List Banks`; one SQLite query covers the rest. |
| Persisted bank-level LLM provider defaults | Rejected (absorbed ledger). Storing `llm_api_key` in `meta` persists secrets to disk, violating the request-scoped credentials invariant. |
| Async consolidation worker + job status endpoint | Rejected (absorbed ledger). Local consolidation is sub-millisecond; provider mode is one HTTP call. E3 defines retry semantics without a queue. |
| Temporal recall arm (4th RRF arm) | Deferred (absorbed ledger). `mentioned_at`/`event_date` columns exist; can activate later without wire changes. No BDD demand yet. |
| TTL sweeper / retention policy | Rejected (absorbed ledger). Background daemons and vacuum scheduling are the bloat Bubo avoids on restricted hardware. |
| HTTP snapshot/backup export endpoint | Rejected (absorbed ledger). E6 P1 covers backup via a documented SQLite-consistent procedure (`VACUUM INTO` / quiescent copy), not a new endpoint. |
| Authentication middleware for TCP | Rejected (absorbed ledger). E4.B documents the local-trust deployment model instead; loopback bind + `0600` Unix sockets are the security boundary. |
| Prometheus `/metrics` endpoint | Rejected (absorbed ledger). `-vv` structured slog with correlation IDs covers diagnosis; E8 publishes measurements instead. |

## 19. Execution order and dependencies

| Wave | Work | Exit condition |
|---|---|---|
| 0 | Baseline audit, compatibility inventory, reproductions (incl. F16 foreign-fixture reproducer); start E7 corpus construction | Findings validated or reclassified. |
| 1 | E1 evidence semantics, E2 consolidation contracts, E6 migration design, E10 stamp design; E4 audit can proceed independently | Data invariants and migration strategy agreed. |
| 2 | E1/E2 implementation, E3 retry semantics, E6 migration tests, E10 stamp enforcement | Correctness and recovery gates pass. |
| 3 | E4 security hardening, E5 contract tests, E9 OpenAPI contract and CRUD completion, E11 local IPC and transport independence | Trust model, compatibility, transport, and contract gates pass. |
| 4 | E7/E8 benchmarks, documentation, targeted fixes | Results published; regressions adjudicated. |
| 5 | Release candidate and final validation | Release checklist satisfied. |

Start E7 corpus construction during Wave 0 to prevent implementation choices from biasing evaluation. Start E4 remediation earlier if the audit discovers an exploitable issue. Coordinate E1/E3 schema and transaction changes rather than implementing them in incompatible parallel branches.

No calendar commitment or staffing estimate is implied: implementation scope must be refined after the baseline audit.

## 20. Agentic implementation protocol


For each work item, coding agents must:

1. Read repository instructions and locate the relevant code and tests.
2. Report exact evidence (file paths, symbols, existing behavior) and classify the finding as confirmed, disproved, partially confirmed or unresolved.
3. Add a reproducer before fixing a defect when practical.
4. Implement the smallest coherent change preserving architectural invariants.
5. Run focused tests and relevant full-suite checks; report commands and actual results.
6. Update affected contracts, documentation and migration fixtures.
7. Submit a reviewable change with acceptance criteria mapped to tests and known residual risks.

Do not invent passing tests, benchmark numbers, source references or verified findings. Do not perform unrelated refactors. Changes to public API semantics, trust model, mandatory dependencies or existing data require maintainer review.

## 21. Release gate

- [ ] Exact release commit recorded; baseline findings register updated with source evidence.
- [ ] Every P0 finding resolved, disproved with evidence, or explicitly reclassified with maintainer rationale.
- [ ] E1/E2 critical memory correctness regression corpus passes.
- [ ] E3 supported idempotency and fault-injection scenarios pass.
- [ ] E4 security review completed; no known unresolved critical security defect within the supported deployment model.
- [ ] E5 compatibility matrix and contract tests published.
- [ ] E6 upgrade/recovery tests pass for supported database versions.
- [ ] E10 bank identity stamp enforced: foreign databases rejected without modification; legacy banks stamped idempotently.
- [ ] E9 OpenAPI contract published and contract tests green (if Wave 3 capacity allowed; else explicitly deferred with rationale).
- [ ] E11 local IPC and transport independence verified across Unix Domain Socket, stdio MCP, and loopback TCP modes.
- [ ] Full Go test suite, applicable race tests and vet checks pass on supported CI environments.
- [ ] Reproducible baseline and release benchmark results published, or any noncritical deferred measurements explicitly disclosed.
- [ ] No new mandatory runtime infrastructure.
- [ ] README, changelog, upgrade notes, known limitations and deployment guidance updated.
- [ ] Release artifacts smoke-tested using a clean installation and an upgraded bank.
- [ ] Maintainer approves release candidate before tagging `v1.1.0`.

## 22. Review sources and limitations


Primary repository references from the preceding architectural review:

- [README](https://github.com/Brethel/bubo-memory/blob/develop/README.md)
- [Project specification](https://github.com/Brethel/bubo-memory/blob/develop/docs/BUBO_PROJECT.md)
- [Ontology documentation](https://github.com/Brethel/bubo-memory/blob/develop/docs/ONTOLOGIES_ON_BUBO.md)
- [SQL schema](https://github.com/Brethel/bubo-memory/blob/develop/internal/db/schema.sql)
- [Go dependency manifest](https://github.com/Brethel/bubo-memory/blob/develop/go.mod)
- [Hindsight upstream](https://github.com/vectorize-io/hindsight)

The preceding review did not establish the complete implementation tree, exact commit SHA, test results, production workloads, security exploitability or measured performance. Links reference mutable branches; pin them to the baseline commit during Phase 0. Proposed schema fields, thresholds, test IDs, documentation paths and release scope are recommendations, not verified existing features or previously approved decisions.

## 23. Definition of success


Release 1.1 succeeds if Bubo becomes harder to mislead, safer to retry, easier to verify and no harder to deploy. A smaller release that establishes these properties is preferable to a larger release that merely accumulates features.
