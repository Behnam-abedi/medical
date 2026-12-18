-- +goose Up

ALTER TABLE categories ADD COLUMN status TEXT NOT NULL DEFAULT 'confirmed';

UPDATE categories
SET status = CASE WHEN is_confirmed = 1 THEN 'confirmed' ELSE 'suggested' END;

CREATE INDEX IF NOT EXISTS idx_categories_status
    ON categories(status);

ALTER TABLE products ADD COLUMN raw_import_category TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS product_categories (
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
    confidence REAL NULL,
    source_type TEXT NOT NULL DEFAULT 'manual' CHECK (source_type IN ('manual', 'import', 'ai')),
    assigned_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    PRIMARY KEY (product_id, category_id)
);

CREATE INDEX IF NOT EXISTS idx_product_categories_category_id
    ON product_categories(category_id);

CREATE INDEX IF NOT EXISTS idx_product_categories_primary
    ON product_categories(product_id, is_primary);

INSERT OR IGNORE INTO product_categories (product_id, category_id, is_primary, source_type, assigned_at)
SELECT
    p.id,
    p.category_id,
    1,
    CASE
        WHEN c.source_type IN ('manual', 'import', 'ai') THEN c.source_type
        ELSE 'manual'
    END,
    COALESCE(p.updated_at, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
FROM products p
JOIN categories c ON c.id = p.category_id
WHERE p.category_id IS NOT NULL;

-- +goose Down

DROP INDEX IF EXISTS idx_product_categories_primary;
DROP INDEX IF EXISTS idx_product_categories_category_id;
DROP TABLE IF EXISTS product_categories;
ALTER TABLE products DROP COLUMN raw_import_category;
DROP INDEX IF EXISTS idx_categories_status;
ALTER TABLE categories DROP COLUMN status;
