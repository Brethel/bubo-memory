# Bubo Incremental Implementation Plan

This plan turns `docs/BUBO_PROJECT.md` into small, testable vertical slices. Each slice leaves the repository buildable and adds executable acceptance coverage before moving on.

## Current baseline

Already scaffolded:

- Go 1.26 module.
- `cmd/bubo` process with `GET /health`.
- Per-bank SQLite manager with bank ID allow-listing.
- WAL-enabled schema with facts, observations, FTS5, and entity links.
- 9 Godog feature files containing 28 scenarios and 123 steps.
- Unit-test and Godog runner wiring.

`go test ./...` and `go vet ./...` pass. Godog steps are still undefined except for the tagged Slice 1 bank lifecycle scenarios.

## v0.1 Must-Have — Thin MCP Adapter

**Goal:** Make Bubo usable by MCP-aware coding agents during normal operation without replacing its HTTP API, backend, or physical bank model.

### Scope

- Add a thin MCP server layer using the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk/mcp`) over existing Bubo services.
- Keep the MCP tool surface deliberately small (no destructive administrative tools such as bank deletion):
  - `retain` — persist facts, decisions, lessons, and filtered ambient tool events into the authorized bank;
  - `recall` — retrieve relevant project knowledge from the authorized bank;
  - `reflect` — synthesize grounded answers with `based_on` citations from verified observations and history;
  - `prepare` — assemble bounded, delimited context (observations, facts, and relevant context-map terms) for an incoming task or session restore, skipping trivial low-signal prompts;
  - `status` — inspect bank availability and basic diagnostics (`bank_id`, `name`, `version`, and memory counts).
- Enforce explicit bank and authorization boundaries:
  - Every operation requires a valid, existing bank ID; missing or invalid bank IDs fail safely without creating banks or leaking across banks.
  - When the MCP server is scoped to a specific bank (`-mcp-bank`), any tool call targeting a different `bank_id` is rejected as unauthorized cross-bank access.
  - Destructive operations (`DELETE /banks/{bank_id}`, raw SQL, cross-bank global queries) are never exposed through MCP.
- Model automatic capture and injection during normal agent use after PMB's read/write lifecycle separation:
  - **Prompt-submit auto-recall (`prepare`):** before the agent responds, assemble bounded `<bubo_memory>` context from the selected bank; trivial greetings or empty prompts inject nothing;
  - **Post-tool ambient observation (`retain` with `tool_name`):** filter out routine read-only tools (`read`, `ls`, `cat`, `pwd`, `find`, `grep`), redact secrets from content, and atomically retain/consolidate edits, test/build results, commits, and decisions;
  - **Session-start restore (`prepare`):** reconstruct a bounded continuation summary from top corroborated observations and recent facts;
  - **Safe degradation:** invalid, empty, or filtered events never block normal agent operation or leak across banks.
- Keep HTTP endpoints, `db.Manager`, transactional behavior, bank-per-file isolation, validation, logging, and request-scoped LLM credentials unchanged.
- Do not duplicate memory or consolidation logic in the adapter. MCP handlers delegate to the same validated `db.Manager` / extraction / consolidation pipeline.

### Tests

- Add BDD scenarios for MCP retain, recall, reflect, and explicit bank selection.
- Add integration coverage proving MCP calls reach the same service behavior as HTTP calls.
- Verify prompt-submit auto-recall injects only bounded, delimited memories from the selected bank.
- Verify post-tool observation records edits, tests/builds, commits, and decisions while filtering routine reads and directory listings.
- Verify session-start restore works after a fresh session and context compaction, with a bounded continuation context.
- Verify automatic capture writes to the selected bank and automatic recall/reflect injection uses only that bank's data.
- Verify capability detection, install preview, disable/uninstall, and unsupported-hook fallback.
- Verify invalid or missing bank selection fails safely without cross-bank reads or writes.
- Verify secrets and raw tool payloads are not persisted; test event size, count, and prompt-injection boundaries.
- Verify MCP requests preserve correlation IDs, secret redaction, size limits, and upstream error mapping.
- Run the adapter against a local MCP client or protocol fixture in CI; no external LLM credentials required.

### Exit gate

```sh
go test ./...
go test -race ./...
go vet ./...
```

## Progress
### Slice 1A complete — bank creation and path safety

- BDD scenarios tagged `@slice1` and bound in `bank_steps_test.go`.
- API unit tests written before implementation in `internal/api/banks_test.go`.
- Production bank CRUD handler and manager methods implemented.
- HTTP integration coverage added in `internal/api/banks_integration_test.go`.
- Verified with `go test ./...`, `go test -race ./internal/db ./internal/api`, and strict Godog:
  - 2 scenarios passed.
  - 8 steps passed.

Remaining Slice 1 work: physical retain/recall isolation and concurrent retain requests, which depend on later retain implementation.

### Slice 2A complete — correlation IDs and secret redaction

- BDD scenarios tagged `@slice2` and bound in `observability_steps_test.go`.
- Logger unit tests cover redaction, JSON output, context logging, and correlation propagation.
- Production middleware now generates/preserves UUID v7 correlation IDs, emits structured JSON request logs, and redacts sensitive attributes.

- HTTP integration coverage verifies response headers, log correlation, and token redaction.
- Verified with strict Godog:
  - 4 tagged scenarios passed.
  - 14 tagged steps passed.

Remaining Slice 2 work: configurable DEBUG/TRACE telemetry and consolidation-specific trace fields.

### Slice 3 complete — TCP and Unix socket transport

- BDD scenarios tagged `@slice3` and bound in `transport_steps_test.go`.
- Listener unit tests cover `0600` permissions, stale socket replacement, active socket rejection, and Unix URL parsing.
- Production transport supports TCP and Unix sockets, stale socket cleanup, safe non-socket refusal, graceful shutdown, and CLI `-listen`/`-network` options.
- HTTP integration coverage verifies Unix socket requests and shutdown cleanup.
- Verified with strict Godog:
  - 6 tagged scenarios passed.
  - 22 tagged steps passed.

### Slice 4 complete — deterministic retain and fact persistence

- BDD scenario tagged `@slice4` and bound in `retain_steps_test.go`.
- Unit tests cover deterministic extraction, empty input, atomic fact persistence, FTS indexing, entity links, and rollback.
- Production retain endpoint implemented:
  - `POST /v1/default/banks/{bank_id}/memories`
  - bounded request size and item count;
  - deterministic fact extraction;
  - transactional facts, FTS5, and entity-link writes.
- HTTP integration coverage verifies the full retain flow and three extracted facts.
- Verified with strict Godog:
  - 7 tagged scenarios passed.
  - 27 tagged steps passed.

### Slice 5 complete — dynamic LLM provider negotiation

- BDD scenarios tagged `@slice5` and bound in `llm_steps_test.go`.
- Added `internal/llm` OpenAI-compatible client with:
  - per-request base URL, model, and key headers;
  - HTTP(S) URL validation;
  - bearer authorization;
  - bounded timeout and response size;
  - upstream status propagation, including `401`.
- Retain handler dispatches provider-backed extraction when complete `X-LLM-*` headers are present; deterministic extraction remains default.
- Bank metadata and Ollama fallback resolution remain deferred until provider configuration storage is added; this is still required for full Section 5 resolution-hierarchy parity.
- Credentials are redacted by existing request logging middleware.
- Verified with strict Godog:
  - 10 scenarios passed.
  - 41 steps passed.

### Slice 6 complete — selective consolidation and context mapping

- Added per-bank `context_map` schema and validated descriptive mapping CRUD (`GET` and `PUT /v1/default/banks/{bank_id}/context-map`).
- Retained and consolidated entity links now resolve aliases to canonical names transactionally.
- Added `internal/consolidation` signal/durability gate, float32 vector embedding/cosine similarity, top-5 candidate retrieval, and strict JSON verdict validation (`new`, `confirms`, `supersedes`, `unrelated`).
- Added atomic observation updates (`proof_count`, JSON `history`, `memory_fts`, and `entity_links`) plus relevant-only context mapping filtering (`RelevantContextMappings` and `FormatContextPrompt`).
- Bound and enabled `@slice6` scenarios in `consolidation_steps_test.go` and `bdd_test.go`.
- Verified with strict Godog:
  - 19 scenarios passed.
  - 81 steps passed.

### Slice 7 complete — hybrid recall and Reciprocal Rank Fusion

- Added `internal/recall` Reciprocal Rank Fusion merger (`k=60`, `score = sum(1.0 / (60 + rank))`, deduplication across arms, stable tie-breaking).
- Added `db.Manager.Recall` combining three retrieval arms:
  - semantic float32 cosine similarity scan;
  - SQLite FTS5 BM25 full-text search;
  - 2-hop entity co-occurrence graph expansion over `entity_links`.
- Added `POST /v1/default/banks/{bank_id}/memories/recall` handler with strict query, budget, and type validation.
- Added RRF unit tests, DB recall unit tests, HTTP integration tests, and bound `@slice7` scenarios in `recall_steps_test.go`.
- Verified with strict Godog:
  - 23 scenarios passed.
  - 95 steps passed.

### Slice 8 complete — disposition-guided reflect

- Added `db.Manager.Reflect` recalling verified observations, matching superseded `history` entries, injecting relevant-only `context_map` mappings into the reflect prompt, and returning strictly grounded `based_on` citation IDs.
- Added `POST /v1/default/banks/{bank_id}/reflect` handler supporting both deterministic local synthesis and dynamic `X-LLM-*` provider completion with upstream status/correlation propagation.
- Added DB reflect unit tests, HTTP reflect integration tests, and bound `@slice8` scenarios in `reflect_steps_test.go`.
- Verified with strict Godog:
  - 25 scenarios passed.
  - 102 steps passed.

### Slice 9 complete — production hardening, TRACE telemetry, and full BDD suite

- Bound and enabled the remaining 3 BDD scenarios (`Physical database data isolation`, `Concurrent writes across separate projects do not lock`, and `Diagnostic telemetry at TRACE verbosity`).
- Removed the Godog tag filter in `bdd_test.go` so all 28 scenarios across all 9 feature files run in strict mode.
- Tightened per-bank `{bank_id}.db` file permissions to `0600` on initialization.
- Wired CLI `-v`, `-vv`, `-log-level`, and `-version` flags with structured JSON logging in `cmd/bubo/main.go`.
- Added RFC3339 `timestamp` and `tags` validation/persistence on retain plus `tags` filtering and `prefer_observations` ranking boost on recall.
- Verified with strict Godog:
  - 28 scenarios passed.
  - 116 steps passed.

## Historical alignment notes (Slice 6 planning artifacts)

These notes predate the Slice 6 implementation and are retained for the delivery log.

## Review alignment with `docs/BUBO_PROJECT.md`

- The specification now requires `context_map`, selective consolidation gates, strict verdict validation, canonical entity normalization, and relevant-only prompt injection.
- Acceptance coverage for those requirements is staged in `features/selective_consolidation_context.feature` and the existing `features/epistemic_consolidation.feature`, both tagged `@slice6` and intentionally excluded from strict execution until implemented.
- Current `@slice1` through `@slice5` execution remains unchanged; `bdd_test.go` must add `@slice6` only after bindings and production behavior exist.
- Section 5 still lists bank metadata and Ollama as resolution fallbacks. Slice 5 currently implements request-header negotiation only, so this remains an explicit gap rather than a completed claim.


## Slice 6 — Selective consolidation and context map

**Goal:** Add durable observation updates only when facts pass signal, durability, and candidate gates, while resolving lightweight per-bank aliases without prompt bloat.

### Build

- Add `context_map` to every per-bank schema and expose:
  - `GET /v1/default/banks/{bank_id}/context-map`;
  - `PUT /v1/default/banks/{bank_id}/context-map`.
- Accept only descriptive alias, canonical, kind, and short note values. Reject policy, permission, state-machine, and action-trigger content.
- Normalize retained entities through matching context-map aliases before writing `entity_links`.
- Add signal/durability gating before LLM consolidation triage.
- Retrieve top 5 observation candidates with cosine similarity and FTS5 BM25. Call triage only when similarity or novelty thresholds pass.
- Validate verdict JSON strictly against `new`, `confirms`, `supersedes`, or `unrelated`.
- Commit observations, proof counts, history, FTS rows, and entity links in one transaction.
- Inject only mappings matching query terms or selected candidates into recall/reflect prompts.

### Tests

- Add unit tests for map validation, alias normalization, low-signal skips, candidate thresholds, strict verdict rejection, and rollback.
- Add fake-provider integration tests asserting zero triage calls for ephemeral facts and one call for eligible corroborating/contradictory facts.
- Bind and pass `@slice6` scenarios in `features/epistemic_consolidation.feature` and `features/selective_consolidation_context.feature`.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Ephemeral|Corroborating|Contradictory|Context_aliases|Recall_and_reflect)'
```

## Delivery rules

1. One vertical slice at a time: transport, service, persistence, and tests land together.
2. Keep external behavior from the feature files as contract. Do not invent alternate payloads.
3. Every trust-boundary input gets allow-list validation and size limits.
4. No LLM call is required for deterministic local tests. Use fake providers in tests.
5. Run `go test ./...` after every slice.
6. Enable strict Godog execution only for implemented scenarios; undefined steps must fail CI.
7. Keep banks physically isolated: no shared-bank SQL fallback.


## Slice 1 — Bank lifecycle API

**Goal:** Make bank CRUD and physical file isolation executable.

### Build

- Add bank feature handler for:
  - `PUT /v1/default/banks/{bank_id}`
  - `GET /v1/default/banks/{bank_id}`
  - `DELETE /v1/default/banks/{bank_id}`
- Connect handlers to `internal/db.Manager`.
- Store bank name in `meta`.
- Add JSON response/error helpers.
- Add request method/path checks and `Content-Type: application/json`.
- Delete only validated bank database paths.

### Tests

- Unit-test create, get, delete, missing bank, invalid bank ID.
- Bind and pass these scenarios:
  - Creating a bank initializes a dedicated database file.
  - Path traversal injection is rejected.
  - Physical database data isolation.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Creating|Path_traversal|Physical_database)'
```

## Slice 2 — Correlation IDs and structured logging

**Goal:** Establish request tracing before adding complex handlers.

### Build

- Add `internal/logger` using `log/slog` JSON output.
- Add correlation-ID middleware:
  - Preserve valid incoming `X-Correlation-ID`.
  - Generate time-ordered UUID v7 when absent.
  - Return ID in response header.

  - Attach ID to request context and every request log.
- Add secret redaction for `X-LLM-Key` and `Authorization`.
- Add `info`, `debug`, and `trace` levels.
- Add request start/finish logs with method, path, status, duration.

### Tests

- Test correlation ID propagation and UUID shape.
- Test token redaction, including short and malformed values.
- Capture slog output and assert no raw token appears.
- Bind observability scenarios for correlation IDs and redaction.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Generating|Secret_redaction)'
```

## Slice 3 — Unix socket and TCP transport

**Goal:** Make local IPC and normal HTTP transport reliable.

### Build

- Add listener configuration for:
  - loopback TCP, default `127.0.0.1:28268`;
  - Unix socket, `unix:///path/to/bubo.sock`.
- Remove stale Unix socket only when it is a socket and not an active listener.
- Set socket mode to `0600` after bind.
- Shut down listeners cleanly on `SIGINT`/`SIGTERM`.
- Reuse the same HTTP handler and middleware for both transports.

### Tests

- Test socket creation, mode, health request, stale socket cleanup.
- Test invalid listen schemes and permission failures.
- Bind both transport scenarios.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Connecting|Cleaning_up_stale)'
```

## Slice 4 — Retain deterministic facts

**Goal:** Accept retain requests and persist atomic episodic facts without an LLM dependency.

### Build

- Add retain slice:
  - handler;
  - request validation;
  - fact repository;
  - deterministic extraction adapter interface.
- Implement request contract:
  - `POST /v1/default/banks/{bank_id}/memories`.
- Enforce body size, required content, valid timestamps, and bounded tags/metadata.
- Persist facts with parameterized SQL.
- Insert fact rows into FTS5 and entity links in one transaction.
- Use a fake extractor for acceptance tests; keep provider integration behind an interface.

### Tests

- Test successful retain, malformed JSON, oversized body, missing content, and rollback.
- Test facts, FTS rows, and entity links are committed atomically.
- Bind the fact extraction scenario.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/Decomposing'
```

## Slice 5 — Dynamic LLM client

**Goal:** Add per-request provider negotiation without static provider state.

### Build

- Add `internal/llm` client for OpenAI-compatible endpoints.
- Resolve config in order:
  1. request `X-LLM-*` headers;
  2. bank `meta` values;
  3. Ollama local default.
- Validate base URL scheme and host before outbound calls.
- Apply bounded timeout, response-size limit, and cancellation.
- Forward API key only as `Authorization: Bearer ...`.
- Never log raw credentials.
- Return upstream status, including `401`, without replacing correlation headers.

### Tests

- Use `httptest.Server` to assert endpoint, model, auth header, timeout, and 401 behavior.
- Assert logs contain redacted, not raw, credentials.
- Bind all dynamic-provider scenarios.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Passing_custom|Passing_browser|Upstream_401)'
```

## Slice 6 — Epistemic consolidation

**Goal:** Turn retained facts into durable observations.

### Build

- Add consolidation service and repository methods for:
  - `new`;
  - `confirms`;
  - `supersedes`;
  - `unrelated`.
- Add candidate lookup interface. Start with deterministic text matching; add embeddings later.
- Store proof count and JSON history transactionally.
- Keep transient facts out of observations.
- Emit debug/trace telemetry for action, candidate, and timing.

### Tests

- Test each verdict and rollback path.
- Test history append preserves prior observation text.
- Test proof count increments exactly once.
- Use fake triage provider; no network in unit tests.
- Bind all consolidation scenarios.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(A_novel|A_corroborating|A_contradictory|Transient)'
```

## Slice 7 — FTS5 and hybrid recall

**Goal:** Implement useful local recall before semantic/vector complexity.

### Build

- Add recall endpoint:
  - `POST /v1/default/banks/{bank_id}/memories/recall`.
- Implement FTS5 BM25 arm first.
- Add entity graph expansion up to two hops.
- Add temporal and type filters.
- Add RRF merger with `k=60`, deduplicating by memory ID.
- Return stable result ordering for equal scores.
- Add vector arm behind an interface; initially use a no-op/fake implementation.

### Tests

- Test BM25 ranking, graph expansion, filters, deduplication, and RRF arithmetic.
- Test empty query, invalid budget, and bounded result count.
- Bind exact keyword, graph, and RRF scenarios.
- Add semantic scenario once embedding fake is available.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Exact_keyword|Graph_co-occurrence|Reciprocal|Dense_semantic)'
```

## Slice 8 — Reflect

**Goal:** Return grounded answers based only on recalled observations.

### Build

- Add `POST /v1/default/banks/{bank_id}/reflect`.
- Recall observations first, then pass bounded context to a reflect provider.
- Return `text` and `based_on` IDs.
- Reject or clearly report no-evidence requests; never fabricate citations.
- Preserve correlation ID and upstream auth/error behavior.

### Tests

- Test citation IDs are sourced from recalled observations.
- Test conflicting history produces current-state wording.
- Test no-result behavior and provider failure.
- Bind both reflect scenarios.

### Exit gate

```sh
go test ./...
go test -tags bdd . -run 'TestFeatures/(Reflecting_with|Reflecting_over)'
```

## Slice 9 — Production hardening

**Goal:** Make binary and storage behavior safe under normal operation.

### Build

- Add graceful shutdown and open-database cleanup.
- Add bounded concurrency per bank.
- Add SQLite busy timeout and transaction retry only for transient busy errors.
- Add database file permission checks (`0600`) where supported.
- Add configuration validation and useful startup errors.
- Add version output and build metadata.
- Add race, vet, and vulnerability checks to CI.

### Tests

- Run concurrent writes across separate banks.
- Verify no cross-bank rows or files.
- Verify no secret leakage in all log levels.
- Run race detector on package tests.

### Exit gate

```sh
go test ./...
go test -race ./...
go vet ./...
go test -tags bdd .
```

## Slice order summary

| Slice | Capability | Acceptance coverage |
|---:|---|---:|
| 1 | Bank CRUD and isolation | 3 scenarios |
| 2 | Correlation IDs and logs | 2 scenarios |
| 3 | TCP and Unix socket transport | 2 scenarios |
| 4 | Retain and fact persistence | 1 scenario |
| 5 | Dynamic LLM negotiation | 3 scenarios |
| 6 | Observation consolidation | 4 scenarios |
| 7 | Recall and RRF | 4 scenarios |
| 8 | Reflect | 2 scenarios |
| 9 | Hardening and full verification | 4 cross-cutting scenarios |

## Explicitly deferred

- Provider-specific OAuth flows. Caller owns login and token refresh.
- Framework SDKs and generated clients. HTTP contract comes first.
- Background worker processes. Start synchronous; add async only when measured need exists.
- Postgres, vector extensions, and hosted search. SQLite remains source of truth.
- Performance tuning before profiling real workloads.
