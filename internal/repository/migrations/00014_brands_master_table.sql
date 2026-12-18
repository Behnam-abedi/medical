-- +goose Up

CREATE TABLE IF NOT EXISTS brands (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE,
    name_fa TEXT NOT NULL DEFAULT '',
    slug TEXT NOT NULL UNIQUE,
    aliases_json TEXT NOT NULL DEFAULT '[]',
    source_type TEXT NOT NULL DEFAULT 'manual' CHECK (source_type IN ('manual', 'import', 'ai')),
    status TEXT NOT NULL DEFAULT 'confirmed' CHECK (status IN ('suggested', 'confirmed', 'inactive')),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_brands_status
    ON brands(status);

ALTER TABLE products ADD COLUMN brand_id INTEGER NULL;

CREATE INDEX IF NOT EXISTS idx_products_brand_id
    ON products(brand_id);

-- +goose Down

DROP INDEX IF EXISTS idx_products_brand_id;
ALTER TABLE products DROP COLUMN brand_id;
DROP INDEX IF EXISTS idx_brands_status;
DROP TABLE IF EXISTS brands;
