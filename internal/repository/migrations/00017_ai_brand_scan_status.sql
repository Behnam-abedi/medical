-- +goose Up

ALTER TABLE products ADD COLUMN ai_brand_status TEXT NOT NULL DEFAULT 'unreviewed';
ALTER TABLE products ADD COLUMN ai_brand_reviewed_at TEXT NULL;

UPDATE products
SET ai_brand_status = 'has_brand',
    ai_brand_reviewed_at = COALESCE(updated_at, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
WHERE TRIM(COALESCE(brand, '')) <> '' OR brand_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_products_ai_brand_status
    ON products(ai_brand_status);

-- +goose Down

DROP INDEX IF EXISTS idx_products_ai_brand_status;
ALTER TABLE products DROP COLUMN ai_brand_reviewed_at;
ALTER TABLE products DROP COLUMN ai_brand_status;
