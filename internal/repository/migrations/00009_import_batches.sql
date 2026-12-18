-- +goose Up

CREATE TABLE IF NOT EXISTS import_batches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    file_name TEXT NOT NULL DEFAULT '',
    sheet_name TEXT NOT NULL DEFAULT '',
    default_source_site TEXT NOT NULL DEFAULT '',
    total_rows INTEGER NOT NULL DEFAULT 0,
    imported_count INTEGER NOT NULL DEFAULT 0,
    skipped_empty_name_count INTEGER NOT NULL DEFAULT 0,
    created_categories_count INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

ALTER TABLE products ADD COLUMN import_batch_id INTEGER NULL;
ALTER TABLE categories ADD COLUMN import_batch_id INTEGER NULL;

CREATE INDEX IF NOT EXISTS idx_products_import_batch_id ON products(import_batch_id);
CREATE INDEX IF NOT EXISTS idx_categories_import_batch_id ON categories(import_batch_id);

-- +goose Down

DROP INDEX IF EXISTS idx_categories_import_batch_id;
DROP INDEX IF EXISTS idx_products_import_batch_id;
ALTER TABLE categories DROP COLUMN import_batch_id;
ALTER TABLE products DROP COLUMN import_batch_id;
DROP TABLE IF EXISTS import_batches;
