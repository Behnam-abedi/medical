-- +goose Up

CREATE TABLE IF NOT EXISTS categorization_change_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    source TEXT NOT NULL DEFAULT 'ai_manual' CHECK (source IN ('ai_auto', 'ai_manual', 'user')),
    before_categories_json TEXT NOT NULL DEFAULT '[]',
    after_categories_json TEXT NOT NULL DEFAULT '[]',
    before_brand_id INTEGER NULL,
    before_brand_name TEXT NOT NULL DEFAULT '',
    after_brand_id INTEGER NULL,
    after_brand_name TEXT NOT NULL DEFAULT '',
    confidence REAL NULL,
    note TEXT NOT NULL DEFAULT '',
    applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    reverted_at TEXT NULL
);

CREATE INDEX IF NOT EXISTS idx_cat_change_history_product_id
    ON categorization_change_history(product_id);

CREATE INDEX IF NOT EXISTS idx_cat_change_history_applied_at
    ON categorization_change_history(applied_at DESC);

CREATE TABLE IF NOT EXISTS ai_cat_brand_proposals (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    primary_category TEXT NOT NULL DEFAULT '',
    secondary_categories_json TEXT NOT NULL DEFAULT '[]',
    brand_name TEXT NOT NULL DEFAULT '',
    category_confidence REAL NULL,
    brand_confidence REAL NULL,
    reason TEXT NOT NULL DEFAULT '',
    mode TEXT NOT NULL DEFAULT 'manual' CHECK (mode IN ('manual', 'api')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    reviewed_at TEXT NULL
);

CREATE INDEX IF NOT EXISTS idx_ai_cat_brand_proposals_status
    ON ai_cat_brand_proposals(status);

CREATE INDEX IF NOT EXISTS idx_ai_cat_brand_proposals_product_id
    ON ai_cat_brand_proposals(product_id);

-- +goose Down

DROP INDEX IF EXISTS idx_ai_cat_brand_proposals_product_id;
DROP INDEX IF EXISTS idx_ai_cat_brand_proposals_status;
DROP TABLE IF EXISTS ai_cat_brand_proposals;
DROP INDEX IF EXISTS idx_cat_change_history_applied_at;
DROP INDEX IF EXISTS idx_cat_change_history_product_id;
DROP TABLE IF EXISTS categorization_change_history;
