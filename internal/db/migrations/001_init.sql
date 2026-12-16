CREATE TABLE IF NOT EXISTS editions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    domain TEXT NOT NULL,
    date TEXT NOT NULL,
    generated_at TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('ok', 'partial', 'error')),
    model_used TEXT NOT NULL,
    raw_count INTEGER NOT NULL DEFAULT 0,
    read_at TEXT,
    UNIQUE(domain, date)
);

CREATE TABLE IF NOT EXISTS raw_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    domain TEXT NOT NULL,
    topic TEXT NOT NULL,
    source_kind TEXT NOT NULL CHECK (source_kind IN ('grounding', 'rss')),
    source_name TEXT NOT NULL,
    url TEXT NOT NULL UNIQUE,
    canonical_url TEXT NOT NULL,
    guid TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    excerpt TEXT NOT NULL DEFAULT '',
    published_at TEXT,
    fetched_at TEXT NOT NULL,
    edition_id INTEGER REFERENCES editions(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS stories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    edition_id INTEGER NOT NULL REFERENCES editions(id) ON DELETE CASCADE,
    domain TEXT NOT NULL,
    topic TEXT NOT NULL,
    importance TEXT NOT NULL CHECK (importance IN ('top', 'standard', 'brief')),
    rank INTEGER NOT NULL,
    title TEXT NOT NULL,
    hook TEXT NOT NULL,
    summary TEXT NOT NULL,
    why_it_matters TEXT NOT NULL,
    sources_json TEXT NOT NULL DEFAULT '[]',
    raw_item_ids_json TEXT NOT NULL DEFAULT '[]',
    tags_json TEXT NOT NULL DEFAULT '[]',
    first_viewed_at TEXT,
    last_viewed_at TEXT,
    read_at TEXT,
    saved_at TEXT,
    feedback TEXT CHECK (feedback IS NULL OR feedback IN ('up', 'down')),
    feedback_reason TEXT
);

CREATE TABLE IF NOT EXISTS run_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    domain TEXT NOT NULL,
    started_at TEXT NOT NULL,
    finished_at TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('ok', 'partial', 'error')),
    items_fetched INTEGER NOT NULL DEFAULT 0,
    stories_created INTEGER NOT NULL DEFAULT 0,
    model_used TEXT NOT NULL,
    token_usage_json TEXT NOT NULL DEFAULT '{}',
    error_text TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_stories_edition_rank ON stories(edition_id, importance, rank);
CREATE INDEX IF NOT EXISTS idx_stories_domain_topic ON stories(domain, topic);
CREATE INDEX IF NOT EXISTS idx_raw_items_domain_topic_fetched ON raw_items(domain, topic, fetched_at DESC);
CREATE INDEX IF NOT EXISTS idx_raw_items_edition_id ON raw_items(edition_id);
CREATE INDEX IF NOT EXISTS idx_run_logs_domain_started ON run_logs(domain, started_at DESC);
