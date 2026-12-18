-- +goose Up

CREATE TABLE IF NOT EXISTS category_keywords (
    category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    keyword_id INTEGER NOT NULL REFERENCES keywords(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'secondary' CHECK (role IN ('primary', 'secondary', 'question', 'comparison', 'brand', 'modifier')),
    cluster_name TEXT NOT NULL DEFAULT '',
    source_type TEXT NOT NULL DEFAULT 'extracted' CHECK (source_type IN ('extracted', 'product_rollup', 'manual', 'ai')),
    is_excluded INTEGER NOT NULL DEFAULT 0 CHECK (is_excluded IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    PRIMARY KEY (category_id, keyword_id)
);

CREATE INDEX IF NOT EXISTS idx_category_keywords_keyword_id
    ON category_keywords(keyword_id);

CREATE TABLE IF NOT EXISTS category_seo_snapshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    seo_score REAL NULL,
    data_level TEXT NOT NULL DEFAULT 'insufficient' CHECK (data_level IN ('sufficient', 'partial', 'insufficient')),
    coverage_pct REAL NOT NULL DEFAULT 0,
    total_keywords INTEGER NOT NULL DEFAULT 0,
    keywords_with_data INTEGER NOT NULL DEFAULT 0,
    total_monthly_volume INTEGER NULL,
    avg_competition_index REAL NULL,
    organic_difficulty_score REAL NULL,
    has_serp_data INTEGER NOT NULL DEFAULT 0 CHECK (has_serp_data IN (0, 1)),
    analysis_json TEXT NOT NULL DEFAULT '{}',
    analyzed_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_category_seo_snapshots_cat_date
    ON category_seo_snapshots(category_id, analyzed_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS serp_results (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    keyword_id INTEGER NULL REFERENCES keywords(id) ON DELETE SET NULL,
    query_term TEXT NOT NULL,
    normalized_term TEXT NOT NULL,
    position INTEGER NOT NULL CHECK (position >= 1 AND position <= 100),
    domain TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    snippet TEXT NOT NULL DEFAULT '',
    page_type TEXT NOT NULL DEFAULT 'unknown' CHECK (page_type IN ('category', 'product', 'blog', 'marketplace', 'informational', 'unknown')),
    source_type TEXT NOT NULL DEFAULT 'manual_import' CHECK (source_type IN ('manual_import', 'serp_api')),
    fetched_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_serp_results_norm_term
    ON serp_results(normalized_term, position ASC);

CREATE INDEX IF NOT EXISTS idx_serp_results_keyword_id
    ON serp_results(keyword_id);

CREATE TABLE IF NOT EXISTS store_site_urls (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    url TEXT NOT NULL,
    normalized_url TEXT NOT NULL UNIQUE,
    path_slug TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    page_type TEXT NOT NULL DEFAULT 'unknown',
    import_source TEXT NOT NULL DEFAULT '',
    imported_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_store_site_urls_slug
    ON store_site_urls(path_slug);

CREATE TABLE IF NOT EXISTS category_content_briefs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    cluster_name TEXT NOT NULL DEFAULT '',
    page_type TEXT NOT NULL DEFAULT 'category_hub',
    target_keyword TEXT NOT NULL DEFAULT '',
    existing_url TEXT NOT NULL DEFAULT '',
    brief_markdown TEXT NOT NULL DEFAULT '',
    brief_json TEXT NOT NULL DEFAULT '{}',
    generated_by TEXT NOT NULL DEFAULT 'local_structured' CHECK (generated_by IN ('local_structured', 'ai_assisted')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_category_content_briefs_cat_id
    ON category_content_briefs(category_id, id DESC);

-- +goose Down

DROP INDEX IF EXISTS idx_category_content_briefs_cat_id;
DROP TABLE IF EXISTS category_content_briefs;
DROP INDEX IF EXISTS idx_store_site_urls_slug;
DROP TABLE IF EXISTS store_site_urls;
DROP INDEX IF EXISTS idx_serp_results_keyword_id;
DROP INDEX IF EXISTS idx_serp_results_norm_term;
DROP TABLE IF EXISTS serp_results;
DROP INDEX IF EXISTS idx_category_seo_snapshots_cat_date;
DROP TABLE IF EXISTS category_seo_snapshots;
DROP INDEX IF EXISTS idx_category_keywords_keyword_id;
DROP TABLE IF EXISTS category_keywords;
