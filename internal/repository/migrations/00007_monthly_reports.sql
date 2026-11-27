-- +goose Up

CREATE TABLE IF NOT EXISTS monthly_reports (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    report_month TEXT NOT NULL, -- فرمت YYYY-MM (مثلاً 2026-11)
    title TEXT NOT NULL,
    scoring_version_tag TEXT NOT NULL DEFAULT 'v1.0.0',
    min_confidence REAL NOT NULL DEFAULT 40,
    notes TEXT NOT NULL DEFAULT '',
    kpis_json TEXT NOT NULL DEFAULT '{}',
    payload_json TEXT NOT NULL DEFAULT '{}',
    generated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_monthly_reports_month
    ON monthly_reports(report_month DESC, id DESC);

-- +goose Down

DROP INDEX IF EXISTS idx_monthly_reports_month;
DROP TABLE IF EXISTS monthly_reports;