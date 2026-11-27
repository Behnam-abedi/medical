-- +goose Up

-- تنظیمات غیرحساس ماژول AI (کلیدهای API هرگز در این جدول ذخیره نمی‌شوند و فقط در SecretStore سیستم‌عامل هستند)
CREATE TABLE IF NOT EXISTS ai_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled INTEGER NOT NULL DEFAULT 0,
    active_provider TEXT NOT NULL DEFAULT 'openai'
        CHECK (active_provider IN ('openai', 'gemini', 'openai_compatible')),
    model_name TEXT NOT NULL DEFAULT 'gpt-4o-mini',
    custom_base_url TEXT NOT NULL DEFAULT '',
    temperature REAL NOT NULL DEFAULT 0.2,
    max_output_tokens INTEGER NOT NULL DEFAULT 900,
    timeout_sec INTEGER NOT NULL DEFAULT 45,
    monthly_budget_usd REAL NOT NULL DEFAULT 10.0,
    max_run_cost_usd REAL NOT NULL DEFAULT 1.5,
    input_price_per_1m REAL NOT NULL DEFAULT 0.15,
    output_price_per_1m REAL NOT NULL DEFAULT 0.60,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

INSERT OR IGNORE INTO ai_settings (id) VALUES (1);

-- تاریخچه غیرقابل‌بازنویسی (Append-Only) تحلیل‌های هوش مصنوعی هر محصول
CREATE TABLE IF NOT EXISTS ai_analysis_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    model_name TEXT NOT NULL,
    prompt_version TEXT NOT NULL DEFAULT 'v1.0.0',
    data_confidence_at_run REAL NOT NULL DEFAULT 0,
    input_snapshot_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL CHECK (status IN ('completed', 'failed')),
    market_verdict TEXT NOT NULL DEFAULT 'insufficient_data'
        CHECK (market_verdict IN ('strong_buy', 'selective_buy', 'monitor', 'avoid', 'insufficient_data')),
    executive_summary TEXT NOT NULL DEFAULT '',
    target_buyers_json TEXT NOT NULL DEFAULT '[]',
    strengths_json TEXT NOT NULL DEFAULT '[]',
    risks_json TEXT NOT NULL DEFAULT '[]',
    recommended_actions_json TEXT NOT NULL DEFAULT '[]',
    missing_data_notes_json TEXT NOT NULL DEFAULT '[]',
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    estimated_cost_usd REAL NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_ai_hist_product_latest
    ON ai_analysis_history(product_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_ai_hist_created_at
    ON ai_analysis_history(created_at DESC);

-- دفتر کل مصرف توکن و هزینه برای اعمال دقیق سقف بودجه ماهانه
CREATE TABLE IF NOT EXISTS ai_usage_ledger (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER REFERENCES products(id) ON DELETE SET NULL,
    batch_id TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL,
    model_name TEXT NOT NULL,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens INTEGER NOT NULL DEFAULT 0,
    estimated_cost_usd REAL NOT NULL DEFAULT 0,
    status TEXT NOT NULL CHECK (status IN ('success', 'failed')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_ai_usage_created_at
    ON ai_usage_ledger(created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS idx_ai_usage_created_at;
DROP TABLE IF EXISTS ai_usage_ledger;
DROP INDEX IF EXISTS idx_ai_hist_created_at;
DROP INDEX IF EXISTS idx_ai_hist_product_latest;
DROP TABLE IF EXISTS ai_analysis_history;
DROP TABLE IF EXISTS ai_settings;