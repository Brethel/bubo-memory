# Implementing Ontologies on Bubo

This guide explains how to model, retain, evolve, and query **ontologies** (concept taxonomies, partonomies, dependencies, and glossaries) using only Bubo's standard v1.0 features — plus an honest account of what Bubo **cannot** do, and the supported workarounds.

All diagrams follow **Peter Coad's four-color archetype** convention (see the [README glossary](../README.md#8-color-as-syntax-glossary)).


---

## Table of Contents

1. [Design Stance: Bubo Remembers, the Agent Reasons](#1-design-stance-bubo-remembers-the-agent-reasons)
2. [The Ontology Toolkit Already in Every `{bank_id}.db`](#2-the-ontology-toolkit-already-in-every-bank_iddb)
3. [Assertion Patterns for Ontology Statements](#3-assertion-patterns-for-ontology-statements)
4. [Identity Resolution via the Context Map](#4-identity-resolution-via-the-context-map)
5. [Querying Ontology Knowledge](#5-querying-ontology-knowledge)
6. [Ontology Evolution: Proof Counts and History](#6-ontology-evolution-proof-counts-and-history)
7. [Hard Limitations](#7-hard-limitations)
8. [Workarounds](#8-workarounds)
9. [Lean Verdict: When to Pair Bubo with a Real Ontology Engine](#9-lean-verdict-when-to-pair-bubo-with-a-real-ontology-engine)

---

## 1. Design Stance: Bubo Remembers, the Agent Reasons

Bubo is a **biomimetic memory engine**, not a description-logic reasoner. Its architecture intentionally delegates inference:

- **Bubo** stores assertions, ranks them by corroboration, resolves canonical identities, and retrieves by meaning, keyword, and association.
- **The calling agent (LLM)** performs classification, transitive reasoning, and consistency checking *over the retrieved, cited assertions*.

This division of labor is what keeps Bubo a single Go binary with zero inference machinery, while still allowing rich, ontology-shaped knowledge to accumulate and evolve over time.

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Agent["AI Agent / LLM<br/>(PPT: The Reasoner)"]:::ppt
    Q["Ontology Question<br/>(Moment-Interval)"]:::mi
    Recall["Bubo Recall & Reflect<br/>(Role: Assertion Retrieval + Citation)"]:::role
    Store[("observations + entity_links + context_map<br/>(PPT: Assertion Memory)")]:::ppt
    Cited["Cited Assertions<br/>(Moment-Interval: based_on IDs)"]:::mi
    Answer["Inferred Answer<br/>(Moment-Interval: produced by the agent)"]:::mi

    Q --> Agent
    Agent -->|"query"| Recall
    Recall -->|"reads"| Store
    Store --> Cited
    Cited --> Agent
    Agent -->|"transitive / logical inference"| Answer
```

---

## 2. The Ontology Toolkit Already in Every `{bank_id}.db`

Every standard Bubo table already carries part of an ontology workload:

| Ontology Concern | Bubo Mechanism | Standard Feature? |
| :--- | :--- | :--- |
| **Identity resolution** (`postgres` = `PostgreSQL`) | `context_map` alias → canonical, enforced at retain time | ✅ v1.0 |
| **Class membership** (`is-a` statements) | `world` facts consolidating into `observations` | ✅ v1.0 |
| **Mereology** (`part-of`, `requires`) | Same assertion pattern | ✅ v1.0 |
| **Concept association traversal** | `entity_links` co-occurrence graph + 2-hop recall expansion | ✅ v1.0 |
| **Terminology glossary with kinds** | `context_map.kind` (`entity`, `term`, `system`) + `note` | ✅ v1.0 |
| **Ontology evolution auditing** | `observations.history` (`{timestamp, old_text, reason}`) | ✅ v1.0 |
| **Definition corroboration strength** | `observations.proof_count` | ✅ v1.0 |
| **Grounded answering** | `reflect` with `based_on` citation IDs | ✅ v1.0 |
| **Typed / predicated relations** | `entity_links` edges carry no relation type | ❌ Not in v1.0 |
| **Transitive inference** (`A is-a B`, `B is-a C` → `A is-a C`) | Engine never infers uncited conclusions | ❌ Not in v1.0 (by design) |
| **Schema / class registry (TBox)** | `context_map` is a glossary, not a taxonomy table | ❌ Not in v1.0 |
| **SPARQL / OWL / DL reasoning** | Out of scope for a `<15 MB` memory binary | ❌ Out of scope |

---

## 3. Assertion Patterns for Ontology Statements

The core trick: **encode ontology relations as standardized natural-language assertions**, retain them like any other fact, and let consolidation, recall, and reflect handle the rest.

Recommended phrasing conventions (consistent verb templates make BM25 recall reliable):

| Relation | Assertion Template | Example Retained Content |
| :--- | :--- | :--- |
| `is-a` (taxonomy) | `"<X> is a <Y>"` | `"SQLite is a relational database"` |
| `instance-of` | `"<X> is an instance of <Y>"` | `"project_alpha is an instance of memory bank"` |
| `part-of` (mereology) | `"<X> is part of <Y>"` | `"The billing service is part of the payments platform"` |
| `requires` (dependency) | `"<X> requires <Y>"` | `"The deploy pipeline requires the artifact registry"` |
| `relates-to` (weak association) | `"<X> relates to <Y>"` | `"Grafana relates to observability"` |

```sh
# Retain ontology assertions into a dedicated shared-knowledge bank
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/bu_ontology/memories \
  -H "Content-Type: application/json" \
  -d '{
    "items": [
      {"content": "SQLite is a relational database.", "tags": ["ontology", "is-a"]},
      {"content": "PostgreSQL is a relational database.", "tags": ["ontology", "is-a"]},
      {"content": "The billing service is part of the payments platform.", "tags": ["ontology", "part-of"]}
    ]
  }'
```

Tagging each assertion with its relation (`is-a`, `part-of`, `requires`) is the **workaround for typed relations**: although `entity_links` edges carry no predicate, the *observation text* does — and recall filters (`tags: ["is-a"]`) retrieve assertions by relation type.

```mermaid
flowchart TB
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Raw["Raw Ontology Assertion<br/>(Moment-Interval: SQLite is a relational database)"]:::mi
    Extract["Fact Extraction<br/>(Role: deterministic or X-LLM-*)"]:::role
    Gate["Signal & Durability Gate<br/>(Role: ontology defs always pass)"]:::role
    Consolidate["Epistemic Consolidation<br/>(Role: new / confirms / supersedes)"]:::role
    Tag["Relation Tag Convention<br/>(Description: is-a, part-of, requires)"]:::desc
    Obs[("observations<br/>(PPT: Assertion + proof_count)")]:::ppt
    FTS[("memory_fts<br/>(PPT: BM25 Index)")]:::ppt
    Graph[("entity_links<br/>(PPT: Canonical Concept Graph)")]:::ppt

    Raw --> Extract
    Tag -.->|"classifies"| Raw
    Extract --> Gate
    Gate --> Consolidate
    Consolidate -->|"new observation"| Obs
    Consolidate -->|"BM25 + graph index"| FTS
    Consolidate -->|"concept nodes"| Graph
```

---

## 4. Identity Resolution via the Context Map

Ontologies fail fast when the same concept enters memory under different names. Bubo's `context_map` solves this **structurally** — aliases are resolved to canonical names *inside the retain transaction*, so the entity graph never accumulates duplicate concept nodes.

```sh
# Register aliases before retaining ontology content
curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/bu_ontology/context-map \
  -d '{"alias": "pg", "canonical": "PostgreSQL", "kind": "entity", "note": "Relational database engine"}'

curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/bu_ontology/context-map \
  -d '{"alias": "sqlite", "canonical": "SQLite", "kind": "entity", "note": "Embedded relational database"}'

curl -s -X PUT http://127.0.0.1:28268/v1/default/banks/bu_ontology/context-map \
  -d '{"alias": "rdbms", "canonical": "relational database", "kind": "term", "note": "Class term"}'
```

After these mappings, retaining *"pg is a rdbms"* produces entity links for **`PostgreSQL`** and **`relational database`** — the canonical forms — never the raw aliases.

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    F1["Fact: 'pg is a rdbms'<br/>(Moment-Interval)"]:::mi
    CM[("context_map<br/>(Description: pg→PostgreSQL, rdbms→relational database)")]:::desc
    Res["Canonical Resolver<br/>(Role: in-transaction alias lookup)"]:::role
    L1["entity_links: PostgreSQL ↔ memory_id<br/>(PPT)"]:::ppt
    L2["entity_links: relational database ↔ memory_id<br/>(PPT)"]:::ppt

    F1 --> Res
    CM -->|"alias lookup"| Res
    Res --> L1
    Res --> L2
```

---

## 5. Querying Ontology Knowledge

Three complementary retrieval paths serve ontology questions:

### 5.1 Relation-Typed Recall (BM25 + Tags)

Because assertion verbs are standardized, exact-keyword BM25 finds relation statements directly, and tag filters scope by relation type:

```sh
# "Which engines are relational databases?" → retrieve is-a assertions
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/bu_ontology/memories/recall \
  -H "Content-Type: application/json" \
  -d '{"query": "is a relational database", "tags": ["is-a"], "budget": 10}'
```

### 5.2 Association Expansion (2-Hop Entity Graph)

Questions about a concept automatically surface *associated* concepts through `entity_links` co-occurrence — e.g., asking about "PostgreSQL" also surfaces "relational database", "ACID", and whatever else co-occurs in retained assertions.

### 5.3 Grounded Synthesis (Reflect)

`reflect` returns only cited assertions, so the agent's taxonomy reasoning stays auditable:

```sh
curl -s -X POST http://127.0.0.1:28268/v1/default/banks/bu_ontology/reflect \
  -H "Content-Type: application/json" \
  -d '{"query": "Is SQLite a relational database?", "budget": 5}'
# {"text":"SQLite is a relational database","based_on":["obs_..."]}
```

---

## 6. Ontology Evolution: Proof Counts and History

Ontologies drift. Bubo models that drift as epistemic history instead of silent overwrites:

- A **repeated, corroborated definition** bumps `proof_count` — well-established concepts become visible retrieval signals.
- A **contradicting assertion** (`"The billing service was migrated out of the payments platform"`) triggers a `supersedes` verdict: observation text updates, `proof_count` increments, and the **old definition is preserved** in `history` with `{timestamp, old_text, reason}`.
- Nothing is ever silently deleted — the ontology's full change lineage stays queryable.

```mermaid
flowchart TB
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    Def1["Observation: 'Billing is part of payments platform'<br/>(PPT: proof_count = 3)"]:::ppt
    New["New Fact: 'Billing migrated out of payments platform'<br/>(Moment-Interval)"]:::mi
    Triage["Consolidation Triage<br/>(Role: supersedes verdict)"]:::role
    Def2["Observation: 'Billing is standalone'<br/>(PPT: proof_count = 4)"]:::ppt
    Hist["history JSON<br/>(Moment-Interval: {ts, 'Billing is part of payments platform', reason})"]:::mi

    New --> Triage
    Def1 -->|"superseded by"| Triage
    Triage --> Def2
    Triage -->|"appends old belief"| Hist
    Def2 -->|"current belief"| Hist
```

---

## 7. Hard Limitations

Be honest about the boundary — these are architectural, not missing features:

1. **No typed/predicated graph edges**: `entity_links` records *that* two concepts co-occur in a memory, never *how*. `is-a` and `part-of` are indistinguishable at the edge level. (Workaround: §8.1.)
2. **No transitive inference**: `SQLite is-a relational database` + `relational database is-a DBMS` will **never** let Bubo conclude `SQLite is-a DBMS`. Retrieval caps at 2-hop graph expansion; `reflect` never fabricates uncited conclusions. Inference must happen in the calling agent. (Workaround: §8.2.)
3. **No TBox / class registry**: there is no table defining classes, hierarchies, or cardinality constraints. `context_map` is a flat glossary, not a taxonomy definition. (Workaround: §8.3.)
4. **No OWL / DL / SPARQL**: consistency checking, subsumption reasoning, and property-path queries are out of scope for a `<15 MB` memory binary.
5. **Assertion quality is the user's discipline**: if humans retain sloppy ontology statements ("SQLite is kind of a database thing"), retrieval and reflect faithfully propagate the sloppiness. Garbage in, cited garbage out.

---

## 8. Workarounds

### 8.1 Typed Relations via Tag Conventions + Verb Templates

Edge predicates are missing, but **observation text and item tags are not**:

- Standardize assertion verbs (`is-a`, `part-of`, `requires`, `relates-to`).
- Tag every retained assertion with its relation: `"tags": ["ontology", "is-a"]`.
- Retrieve relation-typed statements with recall tag filters; the agent re-reads the verb from the cited text.

This gives you a **queryable, relation-aware assertion store** without changing the schema.

### 8.2 Transitive Closure in the Calling Agent

Let the agent do the chaining — this is the biomimetic contract:

1. `recall` the direct assertions (`"SQLite is-a relational database"`, `"relational database is-a DBMS"`).
2. The agent chains them: `SQLite is-a DBMS`.
3. Optionally, **retain the derived conclusion back into Bubo** — it becomes a first-class observation with its own proof trail, making derived knowledge durable and citable later.

```mermaid
flowchart LR
    classDef mi fill:#FADBD8,stroke:#C0392B,stroke-width:2px,color:#1B2631
    classDef role fill:#FCF3CF,stroke:#D4AC0D,stroke-width:2px,color:#1B2631
    classDef ppt fill:#D5F5E3,stroke:#1E8449,stroke-width:2px,color:#1B2631
    classDef desc fill:#D6EAF8,stroke:#2874A6,stroke-width:2px,color:#1B2631

    A1["Assertion 1: SQLite is-a relational database<br/>(Moment-Interval)"]:::mi
    A2["Assertion 2: relational database is-a DBMS<br/>(Moment-Interval)"]:::mi
    Agent["Agent Chaining Step<br/>(Role: transitive inference)"]:::role
    Der["Derived: SQLite is-a DBMS<br/>(Moment-Interval)"]:::mi
    ReRetain["Re-retain into Bubo<br/>(Role: materialize derived fact)"]:::role
    Store[("observations<br/>(PPT: derived assertion, citable)")]:::ppt

    A1 --> Agent
    A2 --> Agent
    Agent --> Der
    Der --> ReRetain
    ReRetain --> Store
```

### 8.3 TBox-as-Assertions

There is no class-registry table, but **class definitions are themselves assertions**:

- Retain `"A relational database is a database that stores data in tables with relations"`.
- Retain `"SQLite is-a relational database"`, `"PostgreSQL is-a relational database"`.
- Recall `tags: ["is-a"]` + query `"relational database"` reconstructs the class extension at query time.

The taxonomy lives in the same observation store as everything else — queryable, corroborated, versioned — just not as a separate schema.

### 8.4 Dedicated Shared-Ontology Bank

Combine with [Multi-Bank Composition](ARCHITECTURE.md#3-multi-bank-composition-shared-knowledge--project-knowledge): keep the ontology in a shared `bu_ontology` bank, compose client-side with project banks. Project teams inherit org-wide concepts without copy-pasting them.


---

## 9. Lean Verdict: When to Pair Bubo with a Real Ontology Engine

Adding typed edges, a TBox table, or a reasoner to Bubo would be the first step toward rebuilding a triple store — the exact enterprise drift Bubo exists to avoid.

**Stay on pure Bubo when:**
- The ontology's job is *grounding agent answers* with citable, evolving definitions (the common coding-agent case).
- Inference at query time by the LLM is acceptable.
- Assertions number in the hundreds or low thousands.

**Pair with a dedicated engine (Apache Jena/Fuseki, GraphDB, Protégé+HermiT, or a simple RDF triple store) when:**
- You need guarantees: consistency checking, subsumption classification, cardinality constraints.
- The ontology is a regulated product artifact, not agent context.
- Assertions grow large enough that linear retrieval stops being instant.

Bubo remains the **memory layer**; the ontology engine remains the **reasoning layer**. Composition happens client-side, exactly like multi-bank knowledge layering.
