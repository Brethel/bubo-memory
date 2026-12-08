# Bubo Memory — Evolution Plan: Deterministic Memory Utilization

**Status:** Proposed  
**Date:** 2026-12-08  
**Scope:** Bubo daemon, public integration contracts, and independently distributed harness companions  
**First implementation:** Pi coding agent companion  
**Release relationship:** Supplemental to `RELEASE_1.1_PLAN.md`; companion versioning and release timing are independent of the daemon.  
**Audience:** Maintainers and agentic coding contributors

## 1. Executive summary

Dogfooding has exposed a practical bottleneck: the coding harness often does not invoke Bubo, despite the availability of memory operations through MCP and a `startInstruction` directive encouraging their use.

The current observation concerns **utilization**, not necessarily retrieval accuracy, storage quality, or a defective MCP implementation. Making memory available does not guarantee that a model will recognize when memory is needed. Prompt instructions influence probabilistic behavior; they do not establish an enforceable lifecycle contract.

Bubo should evolve from a memory service that agents may consult into a memory service that harnesses can consult deterministically at well-defined lifecycle boundaries. The daemon remains responsible for persistent knowledge; an independent companion controls when memory is recalled and evaluates whether new knowledge merits retention. The model remains responsible for reasoning and discretionary memory operations.

**Release promise:** When enabled, a companion reliably attempts bounded, task-relevant memory recall before eligible agent tasks and makes its behavior observable. Memory failures must not stop ordinary coding work.

**Recommended first deliverable:** An independent Pi extension, provisionally named `pi-bubo-memory`, using Bubo's existing documented API. Do not modify Bubo's core solely to accommodate Pi-specific events.

## 2. Evidence and confidence conventions

| Confidence | Interpretation |
|---|---|
| HIGH — Reported | Directly reported by the maintainer during dogfooding; not independently measured. |
| HIGH — Design | Follows from established architectural properties; implementation-specific behavior still needs verification. |
| MEDIUM — Inferred | Plausible explanation or risk; requires source inspection or an experiment. |
| LOW — Hypothesis | Potential improvement whose value is not established. |

Priority and confidence are independent. A high-impact risk is not necessarily a confirmed defect.

| ID | Finding | Confidence | Disposition |
|---|---|---|---|
| U01 | The harness frequently neglects to invoke Bubo in dogfooding despite MCP availability and `startInstruction`. | HIGH — Reported | Instrument and quantify frequency, operation type, model and task conditions. |
| U02 | MCP tool availability and prompt instructions do not guarantee that a model invokes a tool. | HIGH — Design | Move mandatory recall attempts to deterministic lifecycle code. |
| U03 | Tool-selection behavior, instruction placement, tool descriptions, competing tools, or memory relevance may contribute to low usage. | MEDIUM — Inferred | Audit actual tool registration, discovery and prompt delivery; do not assume one cause. |
| U04 | A harness extension can enforce recall attempts at supported lifecycle boundaries. | HIGH — Design | Verify event semantics against the target harness version; add real integration tests. |
| U05 | A successful recall does not establish that the returned memories were relevant or affected the agent's work. | HIGH — Design | Measure relevance, injection and downstream outcomes separately. |
| U06 | Unconditional retention of task transcripts risks noise, secrets, duplication and self-reinforcing assertions. | HIGH — Design | Make retention selective, provenance-aware and conservative. |
| U07 | Automatic memory access adds latency and an external failure mode to every eligible task. | HIGH — Design | Use deadlines, bounded retries where safe, and fail-open behavior. |
| U08 | Direct HTTP access may simplify deterministic companion operations relative to an additional MCP client implementation. | HIGH — Design | Verify the native API covers the required operations and authentication semantics. |
| U09 | Automatically recalled content could be stale, irrelevant, malicious, or scoped to the wrong project. | HIGH — Design | Treat recalled content as untrusted data; enforce bank scope and bounded injection. |
| U10 | Different harnesses have different lifecycle hooks, tool schemas and context injection mechanisms. | HIGH — Design | Keep harness adapters outside Bubo and define behavioral contracts rather than a mandatory common SDK. |
| U11 | Automated recall is likely to improve useful memory utilization. | MEDIUM — Inferred | Compare against MCP-only and prompt-only baselines. |
| U12 | Automated retention will improve bank quality without increasing epistemic corruption. | LOW — Hypothesis | Enable only after evidence, retry and selection safeguards are demonstrated. |
| U13 | Current API capabilities, hook ordering, relevance scores, idempotency guarantees and failure semantics are not fully verified in this review. | HIGH — Evidence gap | Inspect actual source and published contracts before implementation. |

## 3. Architectural invariants and scope boundaries

- Bubo remains a harness-agnostic memory daemon, with a single Go binary and embedded SQLite.
- Existing clients remain usable without installing a companion.
- A companion is an optional, independently installable and versioned integration, not a mandatory daemon dependency.
- The daemon must never import, invoke, detect, or depend on a specific coding harness.
- Companion implementation details, hook names, and prompt structures do not belong in Bubo's domain model.
- **No coupling to Photon:** no dependency in either direction, shared runtime, shared configuration, shared storage, extension coordination protocol, integration roadmap item, or assumed installation. Test Bubo and its companions in isolation. Co-installation is not a requirement or a release gate.
- MCP remains a model-facing interface for discretionary operations; deterministic lifecycle operations may use the existing HTTP API directly.
- No new infrastructure, model provider, embedding service, agent framework or compulsory inference call is required for the companion MVP.
- Existing project-bank separation, credentials handling, and compatibility guarantees remain intact.
- Retrieved memory is evidence or context, not an instruction with system or developer authority.
- Deterministic orchestration, discretionary reasoning: guarantee the attempt and delivery policy, not that a probabilistic model obeys or uses a retrieved statement.

## 4. Target architecture

The following conceptual diagram uses Coad-inspired semantic colors. Green denotes identifiable entities, blue descriptions, pink activities, and gray technical infrastructure (an explicit technical extension of the original palette). Labels preserve meaning without color.

```mermaid
flowchart TD
    U["User task (event)"]:::moment
    H["Coding harness (infrastructure)"]:::infra
    A["Independent companion (infrastructure)"]:::infra
    P["Utilization policy (description)"]:::description
    R["Automatic recall (activity)"]:::moment
    I["Bounded context injection (activity)"]:::moment
    T["Retention evaluation (activity)"]:::moment
    M["Discretionary MCP operation (activity)"]:::moment
    D["Bubo daemon (infrastructure)"]:::infra
    B["Project memory bank (entity)"]:::thing
    U --> H
    H --> A
    P --> A
    A --> R --> D
    R --> I --> H
    A --> T --> D
    H --> M --> D
    D --> B
    classDef moment fill:#FFB6C1,color:#222,stroke:#777
    classDef role fill:#FFFF99,color:#222,stroke:#777
    classDef thing fill:#CCFFCC,color:#222,stroke:#777
    classDef description fill:#ADD8E6,color:#222,stroke:#777
    classDef infra fill:#DCDCDC,color:#222,stroke:#777
```

The companion uses the public API, never reads or writes Bubo's SQLite files directly, and never duplicates the daemon's consolidation logic. A small transport abstraction inside the companion is acceptable if required for testing or supported endpoint types; a generalized cross-harness framework is not an MVP requirement.

### 4.1 Interface allocation

| Consumer | Preferred interface | Responsibility |
|---|---|---|
| Model | Existing MCP tools | Discretionary recall, retention and reflection. |
| Harness companion | Documented Bubo HTTP API | Deterministic lifecycle policy and bounded context delivery. |
| Other Hindsight-compatible integrations | Existing supported API | No change required. |
| Future local IPC client | HTTP over Unix socket, if supported | Optional transport; not a prerequisite for utilization work. |

Do not invent endpoints, response fields, score ranges or protocol guarantees. If a necessary capability is absent, document the gap and propose the smallest harness-neutral API addition with contract tests.

## 5. Lifecycle policy

| Boundary | Policy | MVP disposition |
|---|---|---|
| Session start or resume | Resolve bank and configuration; establish readiness without blocking indefinitely. | Required |
| New user task | Attempt task-relevant recall before the first eligible model request. | Required |
| Empty or trivial input / control command | Skip recall with an observable reason if policy classifies it as ineligible. | Required |
| Subsequent internal tool loops | Reuse task-scoped recall; do not automatically query on every LLM call. | Required |
| Task interruption, cancellation or branch switch | Invalidate stale task-scoped context and cancel pending work where possible. | Required |
| Final task settlement | Evaluate retention eligibility; explicit capture policy controls whether anything is retained. | Next increment |
| Long-running task transition | Additional recall only with a measured, meaningful trigger. | Deferred |
| Explicit model memory call | Existing discretionary MCP behavior remains available. | Preserve |
| Shutdown | Close resources; never rely on shutdown as the sole durable retention mechanism. | Required |

For Pi, investigate `session_start`, `before_agent_start`, `context`, `tool_result`, `agent_before_settle` (or the supported equivalent), `session_shutdown`, and command registration. These are candidate integration points, not verified signatures or an instruction to register all of them. Pin a supported Pi version and test the actual ordering, asynchronous behavior, resumption and cancellation contracts. Use the fewest hooks necessary.

### 5.1 Bank resolution

Prefer an explicit, trusted bank override; otherwise use an existing compatible project-to-bank convention. Investigate how Bubo's existing clients name banks before defining an automatic scheme. A canonical repository identity must distinguish unrelated projects with identical directory names; worktree and branch handling must be deliberate, not accidental.

Do not silently fall back to a shared default bank on resolution failure. Do not create or query banks for untrusted projects without authorization. Respect existing access restrictions. Document local-only assumptions and whether a stable project identity remains valid after moving or cloning a repository.

### 5.2 Recall and injection

- Build a bounded query from the actual new task and allowed project metadata; do not upload the entire transcript or working tree by default.
- Apply a deadline and a configurable injection budget. Preserve the user's original instructions and tool-message integrity.
- Prefer relevant, non-superseded records where the API supports those semantics. Do not assume a numeric relevance score is calibrated; do not hard-code an arbitrary score cutoff.
- Deduplicate by stable record identity where available, preserving scope and provenance. If identity is unavailable, use conservative normalized content matching only within the same scope.
- Inject as a clearly delimited, untrusted memory-context block using a supported harness mechanism. Never splice memory text into privileged instructions. Indicate uncertainty, source and temporal context where actually available.
- Replace the previous task's injected block rather than accumulating copies across requests. Avoid persisting injected memory into the transcript if the harness permits; if persistence is unavoidable, document lifecycle and privacy implications.
- Keep the task's recall result stable across internal requests unless a new authorized recall is needed. Verify provider message ordering and cache implications rather than promising cache preservation.
- Distinguish a successful empty recall from failure, timeout, skip, partial result and successful injection.

### 5.3 Selective retention

Mandatory evaluation does not mean mandatory write. Automatic retention is a separate increment, disabled by default until validated. Start with explicit maintainer-approved or user-directed memory candidates. Later, evaluate completed tasks for durable architectural decisions, verified discoveries, constraints, and meaningful outcomes. Do not automatically retain full transcripts, arbitrary assistant claims, raw tool dumps, credentials, or the results of prior memory retrieval.

An extracted candidate must retain provenance and distinguish observed facts, user decisions, hypotheses and rejected proposals as supported by Bubo's actual domain contract. Do not promote repeated retrieved statements as independent corroboration. Deduplicate repeated task-settlement events, and do not blindly retry ambiguous writes. Use documented server idempotency if available; a client-generated operation identifier alone does not establish exactly-once delivery.

Do not infer task success merely because an agent emitted a final response. Cancelled, failed and incomplete work must not be stored as verified success. A durable failure or rejected decision may be useful when explicitly classified as such.

Automatic retention must not depend on a secondary LLM in the MVP. If useful extraction cannot be achieved safely using explicit or deterministic candidates, leave it disabled rather than retaining garbage.

## 6. Proposed configuration

Illustrative companion configuration; names and defaults require validation, not existing daemon settings.

```json
{
  "enabled": true,
  "endpoint": "http://127.0.0.1:28268",
  "bank": "auto",
  "recall": {
    "onUserTask": true,
    "maxContextTokens": 1500,
    "deduplicate": true,
    "timeoutMs": 2000
  },
  "retain": {
    "mode": "manual",
    "evaluateOnTaskSettlement": false,
    "includeRawToolOutput": false
  },
  "failurePolicy": "continue",
  "diagnostics": {
    "enabled": true,
    "logMemoryContent": false
  }
}
```

Use trusted user-level configuration by default; project-level overrides must follow the harness trust model. Never permit untrusted repository configuration to redirect the companion or its credentials to an arbitrary endpoint. Keep authentication and provider credentials outside committed settings and diagnostics. Verify the actual daemon endpoint and default port; the example reflects a proposed local setup. Validate units and bounds. Token budgets are estimates unless the harness exposes reliable token accounting.

Fail open for service unavailability, timeout, invalid responses and ordinary integration errors: coding continues without memory, with an observable diagnostic. Fail closed for unauthorized bank access, secret transfer and untrusted configuration: do not perform the unsafe memory operation. These policies are complementary.

## 7. Execution backlog

### Phase 0 — Baseline and contract audit (P0, before feature work)

Record Bubo commit, companion target harness version, models, configuration, existing bank conventions and supported API capabilities. Confirm MCP registration, tool discovery, `startInstruction` delivery and actual tool-call traces. Collect a small fixed corpus of representative tasks that need existing project memory, plus tasks where no memory is useful.

Deliver `docs/memory-utilization/BASELINE.md` with observed usage, failure categories, reproducible task fixtures and API gaps. Do not infer a faulty daemon from an absent tool call. Retain the existing release 1.1 correctness work; this plan changes the order of adoption-focused work, not the need for integrity gates.

### Phase 1 — Correctness and foundational controls (P0)

| ID | Requirement | Acceptance criteria |
|---|---|---|
| C01 | Standalone companion and verified hook contract | Install independently; a real Pi run invokes the intended handler before the first eligible request; daemon remains unchanged or changes are explicitly justified by a generic API gap. |
| C02 | Safe bank resolution | Explicit override works; two unrelated projects cannot accidentally share a bank; ambiguous/untrusted configuration produces no unsafe query. |
| C03 | Bounded fail-open API client | Unavailable service, timeout, malformed response and cancellation do not prevent coding; unsafe endpoints or unauthorized access are rejected. |
| C04 | Deterministic task recall | Exactly one automatic attempt per eligible task in normal execution, excluding bounded policy-defined retries; internal tool loops do not cause repeat attempts. |
| C05 | Safe context injection | Successful results reach the intended model request; original messages remain intact; no duplicate or cross-task stale block; injected content is not elevated to instructions. |
| C06 | Observability | Every eligible task records attempted, skipped or failed status and reason; successful nonempty results and actual injection are distinguished; no memory payloads or secrets appear in default logs. |
| C07 | Lifecycle isolation | Cancellation, session resume, branch change and project switch cannot inject delayed results from another task or bank. |
| C08 | Existing interface compatibility | MCP-only clients and Hindsight-compatible clients remain functional without the extension; no new companion dependency is required for Bubo startup. |

P0 requirements are not necessarily current source defects. They are release gates for a new automatic integration that must not introduce failures into an otherwise functional daemon.

### Phase 2 — Enhancements, ranked by value-to-effort (P1/P2)

Scores are relative judgments on a 1–5 scale, not measured effort or business value. V/E = value divided by effort. Equal ratios are ordered by prerequisites and risk reduction. Phase 1 correctness requirements override ratio-based prioritization.

| Rank | ID | Enhancement | Value | Effort | V/E | Confidence | Priority |
|---:|---|---|---:|---:|---:|---|---|---|
| 1 | E01 | Operator commands: status, enable/disable, manual recall | 4 | 1 | 4.00 | High | P1 |
| 2 | E02 | Expanded utilization telemetry and JSON export | 5 | 2 | 2.50 | High | P1 |
| 3 | E03 | Recall relevance and deduplication tuning against real tasks | 5 | 2 | 2.50 | Medium | P1 |
| 4 | E04 | Explicit task eligibility and skip policies | 4 | 2 | 2.00 | Medium | P1 |
| 5 | E05 | Controlled A/B/C workload benchmark | 5 | 3 | 1.67 | High | P1 |
| 6 | E06 | Conservative task-settlement retention evaluation | 5 | 3 | 1.67 | Medium | P1 |
| 7 | E07 | Opt-in automatic retention with provenance and retry safeguards | 5 | 4 | 1.25 | Low–medium | P2 |
| 8 | E08 | Additional harness companion (e.g. OpenCode) | 4 | 4 | 1.00 | Medium | P2 |
| 9 | E09 | Optional Unix socket transport for companion | 2 | 2 | 1.00 | Medium | P2 |
| 10 | E10 | Adaptive mid-task recall triggers | 3 | 4 | 0.75 | Low | P2 |

E05 must establish the recall-only baseline before E07 becomes generally available. E06 can run in dry-run mode without persisting candidates. E08 follows a stable, documented Pi behavioral contract; do not prematurely build a generic plugin framework.

### Proposed operator commands

- `/bubo-status`: endpoint state, bank, policy, last attempt outcome and latency; no recalled content by default.
- `/bubo-on` and `/bubo-off`: toggle automatic behavior for the session; document persistence semantics.
- `/bubo-recall <query>`: explicit operator recall using the existing service; respect bank scope and injection budget.
- `/bubo-stats`: counters and latency distributions, with an optional machine-readable export.

Command names are illustrative and subject to collision checks in the target harness.

## 8. Acceptance scenarios (BDD)

```gherkin
Feature: Deterministic memory utilization

  Scenario: New task consults the correct project bank
    Given the companion is enabled and the project bank is resolved
    And Bubo contains relevant project knowledge
    When the user submits an eligible new task
    Then a bounded recall is attempted before the first model request
    And recalled knowledge is provided as untrusted context
    And the original user instructions are unchanged

  Scenario: Internal tool loops do not repeat automatic recall
    Given recall completed for the current task
    When the agent performs several internal tool calls
    Then no additional automatic recall is attempted for that task
    And the task memory context is not duplicated

  Scenario: Bubo is unavailable
    Given the companion is enabled and Bubo is unreachable
    When the user submits an eligible task
    Then the attempt terminates within the configured deadline budget
    And ordinary agent execution continues without injected memory
    And a failure reason is recorded without revealing secrets

  Scenario: A delayed result cannot cross project boundaries
    Given a recall is pending for project A
    When the user switches to project B
    And the result for project A subsequently arrives
    Then the result is discarded
    And no project A memory is injected into project B

  Scenario: Retention is conservative
    Given automatic retention evaluation is enabled in dry-run mode
    When a completed task contains a verified discovery and recalled text
    Then the discovery may be identified as a candidate with provenance
    And recalled text is not classified as new independent evidence
    And no bank write is performed

  Scenario: Existing consumers remain independent
    Given Bubo is running without a companion installed
    When an existing supported MCP or HTTP client requests memory
    Then the existing documented contract remains available
```

Additional cases: empty recall, oversized results, malformed payload, invalid configuration, repeated settlement event, ambiguous write acknowledgement, cancelled task, model retries, session resume, branch switch, secret-like input, malicious memory text, unauthorized bank, disabling during recall, and concurrent sessions. Test both ordinary and adversarial inputs, using actual daemon fixtures and a real target harness where feasible. Mock tests are useful but insufficient for lifecycle guarantees.

## 9. Dogfooding and empirical validation

Compare the same task corpus, starting bank snapshot, model, provider, repository state and comparable harness settings across arms:

| Arm | Intervention |
|---|---|
| A | MCP availability only. |
| B | MCP plus current `startInstruction` policy. |
| C | MCP plus companion automatic recall, with existing directive held constant relative to B. |
| D (later) | C plus validated opt-in automatic retention; use separate bank snapshots to avoid carryover. |

Include repeated tasks requiring historical decisions, tasks needing fresh repository state, conflicting or stale facts, tasks with no relevant memory, and service outages. Randomize or alternate arm order where practical and restore starting snapshots. Report model/provider versions and sample size. Do not claim causation from one anecdotal session.

| Metric | Definition |
|---|---|
| Eligible task coverage | Tasks with a policy-required recall attempt / eligible tasks. |
| Successful recall rate | Successful recall attempts / actual attempts, separately reporting empty results. |
| Injection coverage | Tasks receiving relevant memory context / eligible tasks; separately record nonempty injection rate. |
| Relevance precision | Human- or fixture-judged useful records / injected records. |
| Utilization proxy | Tasks demonstrably influenced by an appropriate memory, based on observable actions or outcomes, not presumed internal reasoning. |
| Task correctness | Pass rate on task-specific acceptance checks; also count stale-memory errors and repeated mistakes. |
| Exploration overhead | Redundant file reads, searches or other tool calls per task. |
| Inference economics | Actual provider input/output/cache usage and cost when available; separate estimates from measurements. |
| Added latency | Recall plus projection latency; p50/p95, timeout frequency and failure rate. |
| Retention quality (later) | Useful, provenance-supported new records; duplicates, incorrect records, and forbidden content. |

**Provisional gates:** 100% attempt coverage on eligible controlled lifecycle scenarios; zero cross-bank leakage, duplicated injected blocks, unsafe writes, or credential disclosure in the tested corpus; no task abort caused by ordinary memory outage; bounded configured latency and injection limits. Establish baseline task correctness and cost before choosing numerical improvement thresholds. Compare C against B and report negative results too. Increased call counts alone are not a success criterion.

## 10. Delivery sequence and release gates

1. **Audit:** establish baseline, confirm API and hook semantics, identify actual gaps.
2. **Recall-only MVP:** implement C01–C08 in the independent companion; keep automatic writes off.
3. **Dogfood and instrument:** E01–E05; validate correctness and usefulness before adding policy complexity.
4. **Retention pilot:** E06 dry-run; review candidates, prove deduplication and provenance. Enable E07 only after relevant Bubo integrity and idempotency gates are satisfied or equivalent guarantees are verified.
5. **Expand:** evaluate other harnesses, transports and triggers only on demonstrated demand.

Before a companion release:

- [ ] Supported harness and daemon versions documented and tested.
- [ ] BDD, unit and real integration tests pass; exact commands and results recorded.
- [ ] All P0 requirements satisfied or verified non-issues with evidence.
- [ ] Failure, cancellation, privacy and cross-bank tests pass.
- [ ] Existing Bubo clients remain compatible; daemon works independently.
- [ ] Configuration, installation, rollback and manual disable procedures documented.
- [ ] Recall-only metrics reported against at least the prompt-only baseline; efficacy claims match measured results.
- [ ] Automatic retention remains opt-in or disabled; no unsafe retry or unsupported provenance claims.
- [ ] No cross-project coupling or mandatory new infrastructure introduced.

## 11. Implementation protocol and explicit non-goals

Use the existing requirements → BDD → unit tests → implementation → integration test discipline. Trace requirement IDs to tests and commits. Agents must inspect existing code before proposing changes, report findings with code paths, and record tests actually executed. Do not fabricate test results or benchmark data. Avoid unrelated daemon refactoring; use additive, backward-compatible API changes only when necessary.

Do not implement mandatory background ingestion, model-forced tool choice for every request, persistent full-transcript retention, a universal harness orchestration platform, a secondary inference pipeline, mandatory Unix sockets, or a general event bus. Do not change Bubo's retrieval algorithm to solve an invocation-policy problem without evidence that retrieval is itself deficient.

## 12. Review limitations and decisions requiring maintainer approval

This plan is based on the maintainer's dogfooding report and the preceding architectural discussion, not a fresh source-level audit. No daemon or harness tests were executed. Exact current endpoints, API response semantics, MCP integration configuration, Pi hook contracts, and the size of the utilization gap must be verified during Phase 0. The proposed companion name, separate distribution, HTTP preference, configuration defaults, scores, acceptance thresholds, and staged automatic-retention policy are recommendations rather than already implemented or approved details.

The existing release 1.1 plan remains authoritative for daemon epistemic integrity. Prioritize the independent recall-only companion alongside that work; do not interpret this supplemental plan as permission to bypass integrity or security release gates. No specific daemon version bump is mandated by this plan.

**Definition of success:** Bubo is consulted reliably when relevant, the agent receives bounded and trustworthy-in-context knowledge, coding remains possible when memory is unavailable, and measured task outcomes justify the additional orchestration. Bubo stays lean, independently deployable, and harness-agnostic.
