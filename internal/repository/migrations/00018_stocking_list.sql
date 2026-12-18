-- +goose Up
CREATE TABLE IF NOT EXISTS stocking_list_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id INTEGER NOT NULL UNIQUE REFERENCES products(id) ON DELETE CASCADE,
    note TEXT NOT NULL DEFAULT '',
    priority TEXT NOT NULL DEFAULT 'medium',
    status TEXT NOT NULL DEFAULT 'planned',
    target_qty INTEGER NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE INDEX IF NOT EXISTS idx_stocking_list_items_status ON stocking_list_items(status);
CREATE INDEX IF NOT EXISTS idx_stocking_list_items_priority ON stocking_list_items(priority);

-- پر کردن خودکار ستون stability_score برای رکوردهای امتیازدهی‌شده قبلی از روی جزئیات ذخیره‌شده
UPDATE product_scores_history
SET stability_score = (
    SELECT CAST(json_extract(je.value, '$.rawScore') AS REAL)
    FROM product_score_details psd, json_each(psd.factors_breakdown_json) je
    WHERE psd.score_history_id = product_scores_history.id
      AND json_extract(je.value, '$.key') = 'demand_stability'
      AND json_extract(je.value, '$.rawScore') IS NOT NULL
    LIMIT 1
)
WHERE stability_score IS NULL
  AND EXISTS (
      SELECT 1 FROM product_score_details psd
      WHERE psd.score_history_id = product_scores_history.id
  );

-- +goose Down
DROP INDEX IF EXISTS idx_stocking_list_items_priority;
DROP INDEX IF EXISTS idx_stocking_list_items_status;
DROP TABLE IF EXISTS stocking_list_items;
