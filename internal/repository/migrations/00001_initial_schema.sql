-- +goose Up

CREATE TABLE categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    parent_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
    source_type TEXT NOT NULL DEFAULT 'manual' CHECK (source_type IN ('manual', 'ai_suggested', 'import')),
    is_confirmed INTEGER NOT NULL DEFAULT 1 CHECK (is_confirmed IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE products (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    external_code TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    normalized_name TEXT NOT NULL,
    brand TEXT NOT NULL DEFAULT '',
    category_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
    suggested_category_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
    description TEXT NOT NULL DEFAULT '',
    processing_status TEXT NOT NULL DEFAULT 'pending' CHECK (
        processing_status IN (
            'pending', 'running', 'completed', 'partially_completed',
            'failed', 'paused', 'cancelled', 'retry_scheduled'
        )
    ),
    is_merged INTEGER NOT NULL DEFAULT 0 CHECK (is_merged IN (0, 1)),
    merged_into_id INTEGER NULL REFERENCES products(id) ON DELETE SET NULL,
    first_imported_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    last_processed_at TEXT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE product_sources (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    source_site TEXT NOT NULL DEFAULT '',
    source_url TEXT NOT NULL DEFAULT '',
    source_product_id TEXT NOT NULL DEFAULT '',
    buy_price INTEGER NULL,
    sell_price INTEGER NULL,
    stock_status TEXT NOT NULL DEFAULT 'unknown',
    raw_keywords TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE product_merge_candidates (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_a_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    product_b_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    similarity_score REAL NOT NULL CHECK (similarity_score >= 0 AND similarity_score <= 1),
    match_reason TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_at TEXT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (product_a_id, product_b_id)
);

CREATE TABLE product_merge_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    primary_product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    merged_product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    snapshot_json TEXT NOT NULL,
    merged_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    reverted_at TEXT NULL,
    note TEXT NOT NULL DEFAULT ''
);

CREATE TABLE data_snapshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_type TEXT NOT NULL,
    scope_summary TEXT NOT NULL DEFAULT '',
    target_count INTEGER NOT NULL DEFAULT 0,
    completed_count INTEGER NOT NULL DEFAULT 0,
    no_data_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (
        status IN (
            'pending', 'running', 'completed', 'partially_completed',
            'failed', 'paused', 'cancelled', 'retry_scheduled'
        )
    ),
    started_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    finished_at TEXT NULL
);

CREATE TABLE keywords (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    term TEXT NOT NULL,
    normalized_term TEXT NOT NULL,
    language TEXT NOT NULL DEFAULT 'fa',
    keyword_type TEXT NOT NULL DEFAULT 'primary',
    intent_type TEXT NOT NULL DEFAULT 'unknown',
    is_brand_keyword INTEGER NOT NULL DEFAULT 0 CHECK (is_brand_keyword IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (normalized_term, language)
);

CREATE TABLE product_keywords (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    keyword_id INTEGER NOT NULL REFERENCES keywords(id) ON DELETE CASCADE,
    relevance_score REAL NOT NULL DEFAULT 0,
    source_type TEXT NOT NULL DEFAULT 'extracted',
    is_excluded INTEGER NOT NULL DEFAULT 0 CHECK (is_excluded IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (product_id, keyword_id)
);

CREATE TABLE keyword_metrics_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    keyword_id INTEGER NOT NULL REFERENCES keywords(id) ON DELETE CASCADE,
    snapshot_id INTEGER NULL REFERENCES data_snapshots(id) ON DELETE SET NULL,
    provider_name TEXT NOT NULL,
    provider_request_id TEXT NOT NULL DEFAULT '',
    fetched_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    period_start TEXT NOT NULL DEFAULT '',
    period_end TEXT NOT NULL DEFAULT '',
    geo_scope TEXT NOT NULL DEFAULT 'IR',
    data_type TEXT NOT NULL DEFAULT 'search_volume',
    unit TEXT NOT NULL DEFAULT 'searches_per_month',
    data_nature TEXT NOT NULL CHECK (data_nature IN ('actual', 'source_estimated', 'relative_index')),
    data_status TEXT NOT NULL CHECK (data_status IN ('data_available', 'no_data', 'fetch_error')),
    validity_status TEXT NOT NULL DEFAULT 'valid',
    avg_monthly_searches INTEGER NULL,
    competition TEXT NOT NULL DEFAULT '',
    competition_index REAL NULL,
    top_bid_low INTEGER NULL,
    top_bid_high INTEGER NULL,
    raw_meta_json TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE keyword_monthly_volumes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    metric_history_id INTEGER NOT NULL REFERENCES keyword_metrics_history(id) ON DELETE CASCADE,
    keyword_id INTEGER NOT NULL REFERENCES keywords(id) ON DELETE CASCADE,
    year_month TEXT NOT NULL,
    search_volume INTEGER NULL,
    data_status TEXT NOT NULL CHECK (data_status IN ('data_available', 'no_data', 'fetch_error')),
    UNIQUE (metric_history_id, year_month)
);

CREATE TABLE trends_series_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NULL REFERENCES products(id) ON DELETE CASCADE,
    keyword_id INTEGER NULL REFERENCES keywords(id) ON DELETE CASCADE,
    snapshot_id INTEGER NULL REFERENCES data_snapshots(id) ON DELETE SET NULL,
    provider_name TEXT NOT NULL,
    comparison_group_id TEXT NOT NULL,
    anchor_term TEXT NOT NULL DEFAULT '',
    geo_scope TEXT NOT NULL DEFAULT 'IR',
    period_start TEXT NOT NULL DEFAULT '',
    period_end TEXT NOT NULL DEFAULT '',
    data_nature TEXT NOT NULL DEFAULT 'relative_index' CHECK (data_nature IN ('actual', 'source_estimated', 'relative_index')),
    data_status TEXT NOT NULL CHECK (data_status IN ('data_available', 'no_data', 'fetch_error')),
    points_json TEXT NOT NULL DEFAULT '[]',
    fetched_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE scoring_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    version_tag TEXT NOT NULL UNIQUE,
    formula_semver TEXT NOT NULL,
    weights_json TEXT NOT NULL,
    thresholds_json TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_active INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE product_scores_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    snapshot_id INTEGER NULL REFERENCES data_snapshots(id) ON DELETE SET NULL,
    scoring_version_id INTEGER NOT NULL REFERENCES scoring_versions(id) ON DELETE RESTRICT,
    demand_score REAL NULL,
    business_opportunity_score REAL NULL,
    business_score_status TEXT NOT NULL DEFAULT 'pending_economic_data',
    data_confidence_score REAL NOT NULL DEFAULT 0,
    avg_monthly_searches INTEGER NULL,
    qoq_growth_pct REAL NULL,
    yoy_growth_pct REAL NULL,
    volume_damped_growth_score REAL NULL,
    stability_score REAL NULL,
    seasonality_status TEXT NOT NULL DEFAULT 'unknown',
    peak_month TEXT NOT NULL DEFAULT '',
    trend_direction TEXT NOT NULL DEFAULT 'insufficient_data',
    positive_factors_json TEXT NOT NULL DEFAULT '[]',
    negative_factors_json TEXT NOT NULL DEFAULT '[]',
    explanation_summary TEXT NOT NULL DEFAULT '',
    calculated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE brand_metrics_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    brand_name TEXT NOT NULL,
    snapshot_id INTEGER NULL REFERENCES data_snapshots(id) ON DELETE SET NULL,
    provider_name TEXT NOT NULL,
    comparison_group_id TEXT NOT NULL DEFAULT '',
    period_start TEXT NOT NULL DEFAULT '',
    period_end TEXT NOT NULL DEFAULT '',
    geo_scope TEXT NOT NULL DEFAULT 'IR',
    data_status TEXT NOT NULL CHECK (data_status IN ('data_available', 'no_data', 'fetch_error')),
    demand_metric REAL NULL,
    growth_pct REAL NULL,
    data_confidence REAL NOT NULL DEFAULT 0,
    fetched_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE ai_recommendations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    snapshot_id INTEGER NULL REFERENCES data_snapshots(id) ON DELETE SET NULL,
    provider_name TEXT NOT NULL,
    model_name TEXT NOT NULL,
    input_hash TEXT NOT NULL,
    ai_score REAL NULL,
    purchase_recommendation TEXT NOT NULL DEFAULT '',
    confidence_level TEXT NOT NULL DEFAULT 'low',
    positive_factors_json TEXT NOT NULL DEFAULT '[]',
    negative_factors_json TEXT NOT NULL DEFAULT '[]',
    risks_json TEXT NOT NULL DEFAULT '[]',
    missing_info_json TEXT NOT NULL DEFAULT '[]',
    reasoning_summary TEXT NOT NULL DEFAULT '',
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    estimated_cost_usd REAL NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_type TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (
        status IN (
            'pending', 'running', 'completed', 'partially_completed',
            'failed', 'paused', 'cancelled', 'retry_scheduled'
        )
    ),
    total_items INTEGER NOT NULL DEFAULT 0,
    completed_items INTEGER NOT NULL DEFAULT 0,
    partial_items INTEGER NOT NULL DEFAULT 0,
    failed_items INTEGER NOT NULL DEFAULT 0,
    no_data_items INTEGER NOT NULL DEFAULT 0,
    worker_count INTEGER NOT NULL DEFAULT 4,
    config_json TEXT NOT NULL DEFAULT '{}',
    started_at TEXT NULL,
    paused_at TEXT NULL,
    finished_at TEXT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE job_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    priority INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (
        status IN (
            'pending', 'running', 'completed', 'partially_completed',
            'failed', 'paused', 'cancelled', 'retry_scheduled'
        )
    ),
    current_stage TEXT NOT NULL DEFAULT '',
    completed_stages_json TEXT NOT NULL DEFAULT '[]',
    retry_count INTEGER NOT NULL DEFAULT 0,
    max_retries INTEGER NOT NULL DEFAULT 3,
    next_retry_at TEXT NULL,
    idempotency_key TEXT NOT NULL UNIQUE,
    last_error_code TEXT NOT NULL DEFAULT '',
    last_error_message TEXT NOT NULL DEFAULT '',
    started_at TEXT NULL,
    finished_at TEXT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE error_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NULL REFERENCES jobs(id) ON DELETE SET NULL,
    job_item_id INTEGER NULL REFERENCES job_items(id) ON DELETE SET NULL,
    product_id INTEGER NULL REFERENCES products(id) ON DELETE SET NULL,
    product_name TEXT NOT NULL DEFAULT '',
    stage TEXT NOT NULL,
    error_category TEXT NOT NULL CHECK (
        error_category IN (
            'network_error', 'api_authentication_error', 'api_quota_error',
            'api_rate_limit', 'invalid_keyword', 'database_error',
            'parsing_error', 'internal_processing_error'
        )
    ),
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL,
    technical_details TEXT NOT NULL DEFAULT '',
    retry_count INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'retrying', 'resolved', 'dismissed')),
    occurred_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    resolved_at TEXT NULL
);

CREATE TABLE system_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    level TEXT NOT NULL CHECK (level IN ('DEBUG', 'INFO', 'WARN', 'ERROR', 'FATAL')),
    operation_id TEXT NOT NULL DEFAULT '',
    product_id INTEGER NULL,
    product_name TEXT NOT NULL DEFAULT '',
    module TEXT NOT NULL,
    api_name TEXT NOT NULL DEFAULT '',
    request_type TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    request_status TEXT NOT NULL DEFAULT '',
    retry_count INTEGER NOT NULL DEFAULT 0,
    error_code TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL,
    details_json TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE app_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT 'general',
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- ایندکس‌های ترکیبی برای مقیاس ۱۱ تا ۱۰۰ هزار محصول
CREATE INDEX idx_products_normalized_name ON products(normalized_name);
CREATE INDEX idx_products_brand ON products(brand);
CREATE INDEX idx_products_category_id ON products(category_id);
CREATE INDEX idx_products_status_merged ON products(processing_status, is_merged);
CREATE INDEX idx_product_sources_product_id ON product_sources(product_id);
CREATE INDEX idx_product_sources_site ON product_sources(source_site);
CREATE INDEX idx_merge_candidates_status ON product_merge_candidates(status, similarity_score DESC);
CREATE INDEX idx_keywords_normalized ON keywords(normalized_term, language);
CREATE INDEX idx_product_keywords_product ON product_keywords(product_id, is_excluded);
CREATE INDEX idx_kw_metrics_kw_fetched ON keyword_metrics_history(keyword_id, fetched_at DESC);
CREATE INDEX idx_kw_metrics_status ON keyword_metrics_history(data_status, provider_name);
CREATE INDEX idx_kw_monthly_kw_ym ON keyword_monthly_volumes(keyword_id, year_month);
CREATE INDEX idx_trends_group ON trends_series_history(comparison_group_id, fetched_at DESC);
CREATE INDEX idx_scores_prod_calc ON product_scores_history(product_id, calculated_at DESC);
CREATE INDEX idx_scores_demand_trend ON product_scores_history(demand_score DESC, trend_direction);
CREATE INDEX idx_brand_metrics_prod ON brand_metrics_history(product_id, fetched_at DESC);
CREATE INDEX idx_ai_rec_prod_hash ON ai_recommendations(product_id, input_hash);
CREATE INDEX idx_job_items_queue ON job_items(job_id, status, priority DESC);
CREATE INDEX idx_job_items_product ON job_items(product_id);
CREATE INDEX idx_job_items_retry ON job_items(status, next_retry_at);
CREATE INDEX idx_error_records_status_cat ON error_records(status, error_category, occurred_at DESC);
CREATE INDEX idx_error_records_product ON error_records(product_id);
CREATE INDEX idx_system_logs_created_level ON system_logs(created_at DESC, level);
CREATE INDEX idx_system_logs_module ON system_logs(module, created_at DESC);
CREATE INDEX idx_system_logs_product ON system_logs(product_id);
CREATE INDEX idx_system_logs_operation ON system_logs(operation_id);

-- مقداردهی اولیه نسخه پایه الگوریتم امتیازدهی (بدون هیچ داده محصول جعلی)
INSERT INTO scoring_versions (
    version_tag,
    formula_semver,
    weights_json,
    thresholds_json,
    description,
    is_active
) VALUES (
    'v1.0.0',
    '1.0.0',
    '{"monthly_search_volume":22,"qoq_growth":16,"yoy_growth":15,"demand_stability":13,"seasonality":8,"ad_competition":8,"related_keywords_count":7,"brand_demand":6,"purchase_intent":5}',
    '{"min_confidence_for_score":40,"min_base_volume_for_full_growth":200,"volume_damping_log_base":10}',
    'نسخه پایه الگوریتم امتیازدهی MedMarket Intelligence با رشد تعدیل‌شده بر پایه حجم و حذف وزن داده‌های ناموجود',
    1
);

-- تنظیمات غیرحساس پیش‌فرض سامانه
INSERT INTO app_settings (key, value, category) VALUES
    ('worker_count', '4', 'processing'),
    ('request_timeout_sec', '30', 'processing'),
    ('max_retries', '3', 'processing'),
    ('target_country', 'IR', 'market'),
    ('primary_language', 'fa', 'market'),
    ('currency_unit', 'toman', 'display');

-- +goose Down

DROP TABLE IF EXISTS app_settings;
DROP TABLE IF EXISTS system_logs;
DROP TABLE IF EXISTS error_records;
DROP TABLE IF EXISTS job_items;
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS ai_recommendations;
DROP TABLE IF EXISTS brand_metrics_history;
DROP TABLE IF EXISTS product_scores_history;
DROP TABLE IF EXISTS scoring_versions;
DROP TABLE IF EXISTS trends_series_history;
DROP TABLE IF EXISTS keyword_monthly_volumes;
DROP TABLE IF EXISTS keyword_metrics_history;
DROP TABLE IF EXISTS product_keywords;
DROP TABLE IF EXISTS keywords;
DROP TABLE IF EXISTS data_snapshots;
DROP TABLE IF EXISTS product_merge_history;
DROP TABLE IF EXISTS product_merge_candidates;
DROP TABLE IF EXISTS product_sources;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS categories;