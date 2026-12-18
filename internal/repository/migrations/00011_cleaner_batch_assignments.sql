-- +goose Up

CREATE TABLE IF NOT EXISTS cleaner_batch_assignments (
    batch_size INTEGER NOT NULL,
    batch_number INTEGER NOT NULL,
    product_id INTEGER NOT NULL,
    assigned_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    PRIMARY KEY (batch_size, product_id),
    FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_cleaner_batches_lookup
    ON cleaner_batch_assignments(batch_size, batch_number, product_id);

-- +goose Down

DROP INDEX IF EXISTS idx_cleaner_batches_lookup;
DROP TABLE IF EXISTS cleaner_batch_assignments;
