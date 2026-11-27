-- +goose Up

CREATE INDEX IF NOT EXISTS idx_products_merged_into_id ON products(merged_into_id);
CREATE INDEX IF NOT EXISTS idx_products_suggested_category_id ON products(suggested_category_id);
CREATE INDEX IF NOT EXISTS idx_categories_parent_id ON categories(parent_id);
CREATE INDEX IF NOT EXISTS idx_merge_candidates_product_b ON product_merge_candidates(product_b_id);
CREATE INDEX IF NOT EXISTS idx_merge_history_primary ON product_merge_history(primary_product_id);
CREATE INDEX IF NOT EXISTS idx_merge_history_merged ON product_merge_history(merged_product_id);
CREATE INDEX IF NOT EXISTS idx_product_keywords_keyword_id ON product_keywords(keyword_id);
CREATE INDEX IF NOT EXISTS idx_kw_metrics_snapshot_id ON keyword_metrics_history(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_trends_product_id ON trends_series_history(product_id);
CREATE INDEX IF NOT EXISTS idx_trends_keyword_id ON trends_series_history(keyword_id);
CREATE INDEX IF NOT EXISTS idx_trends_snapshot_id ON trends_series_history(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_scores_snapshot_id ON product_scores_history(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_scores_version_id ON product_scores_history(scoring_version_id);
CREATE INDEX IF NOT EXISTS idx_brand_metrics_snapshot_id ON brand_metrics_history(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_ai_rec_snapshot_id ON ai_recommendations(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_error_records_job_id ON error_records(job_id);
CREATE INDEX IF NOT EXISTS idx_error_records_job_item_id ON error_records(job_item_id);

-- +goose Down

DROP INDEX IF EXISTS idx_error_records_job_item_id;
DROP INDEX IF EXISTS idx_error_records_job_id;
DROP INDEX IF EXISTS idx_ai_rec_snapshot_id;
DROP INDEX IF EXISTS idx_brand_metrics_snapshot_id;
DROP INDEX IF EXISTS idx_scores_version_id;
DROP INDEX IF EXISTS idx_scores_snapshot_id;
DROP INDEX IF EXISTS idx_trends_snapshot_id;
DROP INDEX IF EXISTS idx_trends_keyword_id;
DROP INDEX IF EXISTS idx_trends_product_id;
DROP INDEX IF EXISTS idx_kw_metrics_snapshot_id;
DROP INDEX IF EXISTS idx_product_keywords_keyword_id;
DROP INDEX IF EXISTS idx_merge_history_merged;
DROP INDEX IF EXISTS idx_merge_history_primary;
DROP INDEX IF EXISTS idx_merge_candidates_product_b;
DROP INDEX IF EXISTS idx_categories_parent_id;
DROP INDEX IF EXISTS idx_products_suggested_category_id;
DROP INDEX IF EXISTS idx_products_merged_into_id;