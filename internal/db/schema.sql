PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;
PRAGMA synchronous = NORMAL;

CREATE TABLE IF NOT EXISTS meta (
    key TEXT PRIMARY KEY,
    value TEXT
);
CREATE TABLE IF NOT EXISTS idempotency (
    operation_id TEXT PRIMARY KEY,
    request_fingerprint TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS pages (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('folder', 'page')),
    name TEXT NOT NULL,
    parent_id TEXT,
    source_query TEXT DEFAULT '',
    tags JSON DEFAULT '[]',
    body TEXT DEFAULT '',
    mental_model_id TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_pages_parent ON pages(parent_id);
CREATE VIRTUAL TABLE IF NOT EXISTS pages_fts USING fts5(
    id UNINDEXED,
    name,
    body,
    tokenize = 'porter unicode61'
);

CREATE TABLE IF NOT EXISTS facts (
    id TEXT PRIMARY KEY,
    document_id TEXT,
    text TEXT NOT NULL,
    fact_type TEXT NOT NULL CHECK (fact_type IN ('world', 'experience')),
    embedding BLOB,
    event_date DATETIME,
    mentioned_at DATETIME,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    metadata JSON DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_facts_doc ON facts(document_id);
CREATE INDEX IF NOT EXISTS idx_facts_date ON facts(mentioned_at);

CREATE TABLE IF NOT EXISTS observations (
    id TEXT PRIMARY KEY,
    text TEXT NOT NULL,
    proof_count INTEGER DEFAULT 1,
    embedding BLOB,
    history JSON DEFAULT '[]',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE VIRTUAL TABLE IF NOT EXISTS memory_fts USING fts5(
    id UNINDEXED,
    kind UNINDEXED,
    text,
    tokenize = 'porter unicode61'
);

CREATE TABLE IF NOT EXISTS entity_links (
    entity_name TEXT NOT NULL,
    memory_id TEXT NOT NULL,
    PRIMARY KEY (entity_name, memory_id)
);
CREATE INDEX IF NOT EXISTS idx_entity_lookup ON entity_links(entity_name);

CREATE TABLE IF NOT EXISTS context_map (
    alias TEXT PRIMARY KEY,
    canonical TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'entity' CHECK (kind IN ('entity', 'term', 'system')),
    note TEXT NOT NULL DEFAULT '',
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
