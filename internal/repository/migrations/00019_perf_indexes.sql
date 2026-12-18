-- +goose Up
-- ایندکس‌های ترکیبی و پوششی برای حذف اسکن کامل جداول و Temp B-Tree در دیتابیس‌های بزرگ (۲۰٬۰۰۰+ محصول)

CREATE INDEX IF NOT EXISTS idx_kmh_kw_status_latest
    ON keyword_metrics_history(keyword_id, data_status, fetched_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_psh_prod_calc_id
    ON product_scores_history(product_id, calculated_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_products_merged_id
    ON products(is_merged, id);

CREATE INDEX IF NOT EXISTS idx_trends_prod_status_fetched
    ON trends_series_history(product_id, data_status, fetched_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_product_sources_prod_id_asc
    ON product_sources(product_id, id ASC);

CREATE INDEX IF NOT EXISTS idx_pk_kw_excluded_prod
    ON product_keywords(keyword_id, is_excluded, product_id);

-- +goose Down
DROP INDEX IF EXISTS idx_pk_kw_excluded_prod;
DROP INDEX IF EXISTS idx_product_sources_prod_id_asc;
DROP INDEX IF EXISTS idx_trends_prod_status_fetched;
DROP INDEX IF EXISTS idx_products_merged_id;
DROP INDEX IF EXISTS idx_psh_prod_calc_id;
DROP INDEX IF EXISTS idx_kmh_kw_status_latest;
