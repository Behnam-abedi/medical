-- +goose Up

CREATE INDEX IF NOT EXISTS idx_kmh_kw_latest
    ON keyword_metrics_history(keyword_id, fetched_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_kmh_dedup_lookup
    ON keyword_metrics_history(provider_name, geo_scope, data_status, keyword_id, id DESC);

CREATE INDEX IF NOT EXISTS idx_bmh_prod_brand_latest
    ON brand_metrics_history(product_id, brand_name, id DESC);

CREATE INDEX IF NOT EXISTS idx_psh_prod_latest
    ON product_scores_history(product_id, id DESC);

CREATE INDEX IF NOT EXISTS idx_pk_prod_active
    ON product_keywords(product_id, is_excluded, relevance_score DESC);

-- +goose Down

DROP INDEX IF EXISTS idx_pk_prod_active;
DROP INDEX IF EXISTS idx_psh_prod_latest;
DROP INDEX IF EXISTS idx_bmh_prod_brand_latest;
DROP INDEX IF EXISTS idx_kmh_dedup_lookup;
DROP INDEX IF EXISTS idx_kmh_kw_latest;