-- +goose Up

ALTER TABLE products ADD COLUMN ai_relevance_status TEXT NOT NULL DEFAULT 'unreviewed';
ALTER TABLE products ADD COLUMN ai_relevance_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN ai_relevance_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN ai_relevance_reviewed_at TEXT NULL;

CREATE INDEX IF NOT EXISTS idx_products_ai_relevance_status ON products(ai_relevance_status);

-- +goose Down

DROP INDEX IF EXISTS idx_products_ai_relevance_status;
ALTER TABLE products DROP COLUMN ai_relevance_reviewed_at;
ALTER TABLE products DROP COLUMN ai_relevance_mode;
ALTER TABLE products DROP COLUMN ai_relevance_reason;
ALTER TABLE products DROP COLUMN ai_relevance_status;
