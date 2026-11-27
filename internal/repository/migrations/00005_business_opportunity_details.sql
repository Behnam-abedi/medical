-- +goose Up

CREATE TABLE IF NOT EXISTS business_opportunity_details (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    score_history_id INTEGER NOT NULL UNIQUE REFERENCES product_scores_history(id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    opportunity_status TEXT NOT NULL CHECK (opportunity_status IN ('scored', 'insufficient_data')),
    opportunity_tier TEXT NOT NULL DEFAULT 'insufficient_data'
        CHECK (opportunity_tier IN ('high_priority', 'promising', 'moderate', 'low_priority', 'insufficient_data')),
    profit_margin_pct REAL,
    available_weight_pct REAL NOT NULL DEFAULT 0,
    excluded_factors_json TEXT NOT NULL DEFAULT '[]',
    factors_breakdown_json TEXT NOT NULL DEFAULT '[]',
    positive_reasons_json TEXT NOT NULL DEFAULT '[]',
    negative_reasons_json TEXT NOT NULL DEFAULT '[]',
    summary_text TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_biz_opp_details_product_id ON business_opportunity_details(product_id);
CREATE INDEX IF NOT EXISTS idx_biz_opp_details_history_id ON business_opportunity_details(score_history_id);

-- +goose Down

DROP INDEX IF EXISTS idx_biz_opp_details_history_id;
DROP INDEX IF EXISTS idx_biz_opp_details_product_id;
DROP TABLE IF EXISTS business_opportunity_details;