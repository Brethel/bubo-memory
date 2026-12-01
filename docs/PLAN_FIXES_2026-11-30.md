# Dogfooding Day 1 — Fixes Plan (2026-11-30)

**Source evidence:** internal dogfooding diagnostics (`docs/dogfooding/`, removed from the repository — private). The fix IDs below reference the GAPS numbering from that evidence; the live gap ledger is `docs/dogfooding/` locally only.

**Method:** every item below is traceable to a reproduced probe or tool output in those files. Each fix follows the standing BDD → TDD → code → integration-test order, with a reproducer fixture written first. No fix ships without the failing test that demonstrates the defect it removes.

---

## Status ledger (updated 2026-12-01)

| Fix | Status | Where |
|---|---|---|
| F1 explicit retain atomic (MCP) | ✅ done | `retain.Single`, MCP retain |
| F2 boundary-safe splitting | ✅ done | `internal/retain/extractor.go` `splitSentences` hardening |
| F3 honest retain response (`facts_count`/`dropped_count`/`content_hash`) | ✅ done | HTTP retain response; MCP returns `content_hash` |
| F4 consolidation quality gate | ✅ done | `consolidation.Eligible` rejects fragments pre-triage |
| F5 fragment labels + recall floor | ✅ done | fragments excluded from `prepare`; `minVectorRecallSimilarity = 0.20` |
| F6 measured ranking | ⏳ open | blocked on labelled eval corpus (single fixture exists) |
| F7 lenient `/v1` decoding | ✅ done | `internal/api/handler.go` `decodeJSON` |
| F8 budget enum ∪ int | ✅ done | `db.FlexBudget` |
| F9 colon bank IDs | ✅ done | `bankFileName` escaping |
| F10 bank auto-create on retain | ✅ done | retain handler |
| F11 JSON 404 + `/version` | ✅ done | `internal/api/handler.go` |
| F12 server `Instructions` + `readOnlyHint` | ✅ done | `internal/mcpserver/server.go` |
| F13 ambient allowlist | ✅ done | MCP state-changing tool allowlist; `read_only` override |
| F13 (redaction extension) | ⚠️ partially done | wider patterns shipped; full GAPS #20 pattern list needs a verification pass |
| F14 reproducer gate | ✅ enforced ongoing | no fix lands without a failing fixture first |

**Post-plan additions shipped under the same discipline** (all GAPS-report items):
GAPS #6 document upsert/append, #7/#8 JSON 404 + version endpoints, #9 `operation_id` + **idempotency** (bank-scoped, SQLite, `409` on fingerprint mismatch, TTL indefinite), #11 `GET /documents` with `q`/`tags`/`tags_match`/pagination, #14 reflect `based_on` object shape, #15 `BankProfileResponse` (`bank_id`/`disposition`/`mission`) + `PATCH` + bank list, #16 `{"detail"}` error bodies, #18 optional bearer auth (`-api-token`), #12 Pages API (`/pages`, `/pages/folders`, `/pages/tree`, `/pages/{id}`, `/pages/search`, `/pages/nodes/{id}`).

**Decisions closed:** #10 server-side LLM default rejected — request-scoped `X-LLM-*` only; corrupted `prj_dogfood` rows → rebuild policy (implementation pending, BDD fixture first).

**Still open:** #12 remainder (page delete/export, `tag_groups`, async generation, observation-backed refresh), #13 `/import` + `/config`, #17 backlog (mental models, directives, webhooks, audit logs), #20 redaction audit, F6 ranking calibration, v1.1 audit/benchmarks/compat-matrix work.

---

## Theme 1 — Entity: retain text splitter (split on `.`, `/`, `~`)

**Observed:** one sentence retained → `facts_count: 8`; recall returned 2 cut-off sentence halves + 4 single-token noise facts (`MS`, `OB`, `OB`, `Orquestrador`). A second session shredded paths at `/`, `~/`, and before extensions (`.md`, `.mjs`). `[✅ Certain]`

**Action:** stop the naive token/sentence split on explicit retain; keep raw input intact.

**Fix F1 — Explicit retain is atomic.**
- Treat one MCP `retain` `content` string (under the existing 1 MiB cap) as exactly one fact. Sentence splitting belongs to ambient transcript ingest, not explicit retain.
- Regression fixtures: the exact transbordo/QSA sentence and the exact browser-skill sentence from the diagnostics. Assert byte-for-byte text equality, row count = 1, and no observation derived from a fragment.

**Fix F2 — If splitting stays anywhere, split only on real boundaries.**
- Split only on `. ` / `! ` / `? ` (punctuation + whitespace), never on `.` between word characters (`\w\.\w`), never on `/` or `~`. Treat `~/...`, `/...`, `scheme://host/path`, and dotted identifiers (`Foo.Bar.Baz`) as single tokens.
- Unit tests: URL with scheme/host/path/query intact; dotted identifier intact; abbreviation + decimal cases split only at documented boundaries.

---

## Theme 2 — Entity: `facts_count` and `success: true`

**Observed:** `success: true, facts_count: 8` followed by only 5–6 recallable rows from the document; no way for the caller to detect shredding without a recall. `[✅ Certain]`

**Action:** return the real stored count, plus drop count and a content hash.

**Fix F3 — Honest retain response.**
- `facts_count` = committed, recallable facts created by that call (counted after commit, not after extraction).
- Add `dropped_count` plus structured skip reasons for chunks rejected by validation.
- Add a stable `content_hash` (e.g., SHA-256 of stored text) so callers can verify round-trip integrity without echoing the text.
- Contract tests: count == recallable rows; partial failure/rollback reports no phantom rows; hash matches stored text.

---

## Theme 3 — Entity: observation consolidation (`proof_count`)

**Observed:** the cut-off sentence "… lives in Ouribank" became an observation with `proof_count: 2` — the *highest* rank in the bank; a path fragment `pi/agent/skills/.../SKILL` became an observation with `proof_count: 2`. `[✅ Certain]`

**Action:** block bad shards from becoming observations.

**Fix F4 — Consolidation quality gate.**
- A candidate fact that fails the fragment check (no proposition, path-only, below minimum length/token floor) must not be consolidated — no `new`, no `confirms` on it, no `proof_count` inflation.
- Consolidation tests: fragment-only fact produces zero triage calls and zero observation mutations; re-running consolidation after fixing source facts supersedes or excludes previously broken observations.
- Sequencing: F4 must not ship after F1 without re-checking existing banks; broken observations already stored need supersession or exclusion (see F6).

---

## Theme 4 — Entity: `prepare` and `recall` ranking

**Observed:** `prepare` injected unrelated NVO-774 memories and damaged skill fragments into unrelated tasks; a focused browser query returned unrelated NVO-774 and diagram material at similar scores (~0.03–0.05). No fragment warning. `[✅ Certain]`

**Action:** filter low-score noise and mark broken rows.

**Fix F5 — Label fragments and gate context assembly.**
- Rows failing the fragment check are marked (stored flag or derived at read time) and excluded from `prepare` by default; if ever returned, they carry an explicit `fragment`/`unverified` label.
- Recall results expose a score floor; below-floor hits are dropped or labelled, never silently mixed.

**Fix F6 — Measured ranking, not anecdote.**
- Build the dogfood-labelled evaluation set first (precision@k, recall@k, nDCG@k per the internal diagnostic §4.4). No BM25/vector/graph weight or threshold tuning before that fixture exists.
- Assert `prepare` excludes a known unrelated memory below the relevance threshold; compare `prefer_observations` on/off and tag filters; use deterministic embeddings so ranking tests are stable.

---

## Theme 5 — Entity: Hindsight wire contract (`/v1` routes, types, bank IDs)

**Observed:** the stock Hindsight pi plugin fails on every core call: retain `400 unknown field "strategy"`, recall/reflect `400 cannot unmarshal "low" into budget of type int`, `PUT /banks/coding-agent::demo` → 400, retain into a missing bank → 404. Bubo implements 8 of 103 Hindsight paths. `[✅ Certain]`

**Action:** fix strict JSON, budget enum, bank auto-create, and `:` bank IDs.

**Fix F7 — Lenient decoding on `/v1` (GAPS #1, #3).**
- Drop `DisallowUnknownFields()` on `/v1` routes (Hindsight sends `strategy`, `observation_scopes`, `metadata`, `update_mode`, `operation_id`, `max_tokens`); keep the 1 MiB cap; debug-log ignored keys.

**Fix F8 — `budget` enum ∪ int (GAPS #2).**
- Custom `UnmarshalJSON` accepting `"low" | "mid" | "high"` or an int; map enum to fixed counts.

**Fix F9 — Accept `:` in bank IDs, escape only in the filename (GAPS #4).**
- Widen `validBankID` to allow `:`; keep filesystem path safety by escaping in `{bank_id}.db`. Existing banks keep working; the path-traversal guard stays.

**Fix F10 — Bank auto-create on retain (GAPS #5).**
- Retain into a missing bank mints it (`name = id`), matching Hindsight semantics. Keep explicit `GET`/`DELETE` 404 behavior otherwise. Bank-ID validation still applies.

**Fix F11 — JSON 404 shape + `/version` (GAPS #7, #8).**
- Unknown `/v1` routes return `{"detail":"Not Found"}` so the client's `isEndpointMissing` latches instead of retrying.
- Add `GET /version` and `GET /v1/version`.

Sequencing: F7–F11 are P0 and contained in `internal/api` + `internal/db`. Contract tests reuse the probe script from the internal gap report (Reproduce section); pass criteria: probes #1–5 return 2xx, #7 returns the JSON 404 body.

---

## Theme 6 — Entity: client vs server contract (`APPEND_SYSTEM.md`, `Instructions`, `readOnlyHint`)

**Observed/decided:** the harness-prompt "Project memory" block hardcodes pi tool names, bank id, tag vocabulary, and session-id rules; the MCP server publishes no `Instructions`; `tools/list` shows no annotations, so pi treats `recall`/`status` as potentially destructive; the hardcoded read-only denylist missed `hypa_read`, `ctx_search`, `mssql_query`, `jira_issue`, `confluence_page` in one session. `[✅ Certain]`

**Action:** put rules in server `Instructions` and enforce read-only allowlists.

**Fix F12 — Server `Instructions` (decision recorded in GAPS §7).**
- Pass `&mcp.ServerOptions{Instructions: ...}` from `internal/mcpserver.New`; text is harness-neutral (no tool prefix, bank id, or session id); draft text in GAPS §8.
- Add `readOnlyHint: true` to `recall`, `reflect`, `prepare`, `status` annotations.
- Delete the "Project memory" section from `~/.pi/agent/APPEND_SYSTEM.md` in the same change (single source of truth).

**Fix F13 — Ambient capture allowlist, not denylist.**
- Flip `filteredReadOnlyTools` to an allowlist of state-changing tools (`edit`, `write`, `bash`); add optional `read_only` boolean on `RetainInput` (client classification wins); move the fallback list to config.
- Extend `inlineSecretPattern` beyond `sk-`/`ya29.`/`gh*_` (GAPS #20: cookies, JWTs, passwords) — with tests for the new patterns.
- Tests: denied/allowlisted tool events; PII/secret patterns rejected with `skipped` + reason.

---

## Theme 7 — Blunt reality check: dogfood evidence so far

**Observed:** all conclusions above come from a handful of anecdotal sessions; scores ~0.03–0.05 were observed but no labelled evaluation set exists; no latency measurements were collected. `[✅ Certain]`

**Action:** run the fixed test bank before tuning rank or adding features.

**Fix F14 — Reproducer bank first.**
- Before any ranking work: create a fixture bank with the labelled cases from the internal diagnostic §4.1–§4.4 (round-trip contract, count semantics, consolidation safety, relevance).
- Rule: no recall/prepare ranking change, and no new features (pages, import, mental models), land without a failing test from that bank first. P2 GAPS items (#11–13, pages, `/import`) stay blocked behind this.
- Add latency benchmarks (p50/p95 retain/recall/prepare) only after correctness gates pass.

---

## Execution order

| Wave | Fixes | Exit condition |
|---|---|---|
| 1 | F1, F3 (atomic retain + honest response), F4 (consolidation gate), with regression fixtures | Round-trip contract tests pass; no observation from fragments |
| 2 | F7–F11 (Hindsight P0 contract) | GAPS probe script #1–5 returns 2xx; JSON 404 body |
| 3 | F12, F13 (server-side contract + allowlist) | `tools/list` shows Instructions + `readOnlyHint`; allowlist tests pass |
| 4 | F2, F5, F6 (splitter hardening, labelling, measured ranking) | Labelled eval set exists; prepare excludes known-unrelated memory |
| 5 | F14 ongoing gate | No feature/ranking work without a failing fixture test |

Cleanup note (from DIAG-…5160 §5.1): the corrupted `doc_01a22cdf-…` and `doc_01a22dc2-…` rows in `prj_dogfood` need a delete/purge path (admin API or MCP tool decision) — tracked as a follow-up to F3/F4, since MCP deliberately exposes no destructive tool.

## 🚨 Verification discipline

- `[⚠️ Likely]` items in the source diagnostics (e.g., RC-1 "naive `split('.')`", the missing 8th fact, `facts_count` counting chunks before drop) are inferences from tool output, **not** confirmed source readings. Each fix's reproducer must confirm the mechanism in the Go source before the fix lands; any item whose mechanism disproves the inference is reclassified in the local (private) dogfooding notes with a dated note, not silently folded into this plan.
- Short, aggressively pruned notes (including the themes above) can drop exact field names, route paths, or URLs when skimmed. Always verify exact identifiers against the source diagnostic files before implementing: e.g., `DisallowUnknownFields()` in `internal/api/handler.go`; `budget` enum values `low|mid|high`; `filteredReadOnlyTools` in `internal/mcpserver/server.go`; `validBankID` regex in `internal/db`.
