-- +goose Up

ALTER TABLE products ADD COLUMN ai_cat_brand_status TEXT NOT NULL DEFAULT 'unreviewed';
ALTER TABLE products ADD COLUMN ai_cat_brand_confidence REAL NULL;
ALTER TABLE products ADD COLUMN ai_cat_brand_note TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN ai_cat_brand_reviewed_at TEXT NULL;

ALTER TABLE product_sources ADD COLUMN original_product_id INTEGER NULL;

UPDATE product_sources
SET original_product_id = product_id
WHERE original_product_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_products_ai_cat_brand_status
    ON products(ai_cat_brand_status);

CREATE INDEX IF NOT EXISTS idx_product_sources_original_product_id
    ON product_sources(original_product_id);

-- +goose Down

DROP INDEX IF EXISTS idx_product_sources_original_product_id;
DROP INDEX IF EXISTS idx_products_ai_cat_brand_status;
ALTER TABLE product_sources DROP COLUMN original_product_id;
ALTER TABLE products DROP COLUMN ai_cat_brand_reviewed_at;
ALTER TABLE products DROP COLUMN ai_cat_brand_note;
ALTER TABLE products DROP COLUMN ai_cat_brand_confidence;
ALTER TABLE products DROP COLUMN ai_cat_brand_status;
