package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	domainreport "medmarket-intelligence/internal/domain/report"
)

// ReportRepository پیاده‌سازی SQLite برای استخراج KPIهای واقعی و ذخیره آرشیو Append-Only گزارش‌های ماهانه.
type ReportRepository struct {
	db *Database
}

// NewReportRepository نمونه جدید مخزن گزارش‌های ماهانه را می‌سازد.
func NewReportRepository(db *Database) *ReportRepository {
	return &ReportRepository{db: db}
}

// ComputeCatalogMetrics شاخص‌های کلیدی کاتالوگ، روندها، خطاهای باز و آمار برترین دسته‌بندی‌ها را مستقیماً از SQLite محاسبه می‌کند.
func (r *ReportRepository) ComputeCatalogMetrics(
	ctx context.Context,
	minConfidence float64,
) (domainreport.MonthlyReportKPIs, []domainreport.CategoryReportStat, string, error) {
	if minConfidence <= 0 {
		minConfidence = 40
	}

	var (
		kpis       domainreport.MonthlyReportKPIs
		avgDemand  sql.NullFloat64
		avgBiz     sql.NullFloat64
		activeVer  string
	)

	_ = r.db.DB().QueryRowContext(ctx, `
		SELECT COALESCE(version_tag, 'v1.0.0')
		FROM scoring_versions
		WHERE is_active = 1
		ORDER BY id DESC
		LIMIT 1;
	`).Scan(&activeVer)
	if activeVer == "" {
		activeVer = "v1.0.0"
	}

	_ = r.db.DB().QueryRowContext(ctx, `
		SELECT COUNT(*) FROM error_records WHERE status IN ('open', 'retrying');
	`).Scan(&kpis.OpenErrorsCount)

	err := r.db.DB().QueryRowContext(ctx, `
		WITH latest_scores AS (
			SELECT p.id AS product_id, psh.id AS score_id,
			       psh.demand_score, psh.business_opportunity_score,
			       psh.data_confidence_score, psh.trend_direction, psh.seasonality_status,
			       COALESCE(bod.opportunity_tier, 'insufficient_data') AS opportunity_tier
			FROM products p
			LEFT JOIN product_scores_history psh ON psh.id = (
				SELECT psh2.id
				FROM product_scores_history psh2
				WHERE psh2.product_id = p.id
				ORDER BY psh2.id DESC
				LIMIT 1
			)
			LEFT JOIN business_opportunity_details bod ON bod.score_history_id = psh.id
			WHERE p.is_merged = 0
		)
		SELECT
			COUNT(*) AS total_active,
			COALESCE(SUM(CASE WHEN demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS scored_cnt,
			COALESCE(SUM(CASE WHEN trend_direction = 'rising' AND demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS rising_cnt,
			COALESCE(SUM(CASE WHEN trend_direction = 'falling' AND demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS falling_cnt,
			COALESCE(SUM(CASE WHEN trend_direction = 'stable' AND demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS stable_cnt,
			COALESCE(SUM(CASE WHEN seasonality_status = 'seasonal' AND demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS seasonal_cnt,
			COALESCE(SUM(CASE WHEN opportunity_tier = 'high_priority' AND demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS high_prio_cnt,
			AVG(CASE WHEN demand_score IS NOT NULL AND data_confidence_score >= ? THEN demand_score END) AS avg_demand,
			AVG(CASE WHEN business_opportunity_score IS NOT NULL AND data_confidence_score >= ? THEN business_opportunity_score END) AS avg_biz
		FROM latest_scores;
	`,
		minConfidence, minConfidence, minConfidence, minConfidence,
		minConfidence, minConfidence, minConfidence, minConfidence,
	).Scan(
		&kpis.TotalActiveProducts,
		&kpis.ScoredProductsCount,
		&kpis.RisingCount,
		&kpis.FallingCount,
		&kpis.StableCount,
		&kpis.SeasonalCount,
		&kpis.HighPriorityCount,
		&avgDemand,
		&avgBiz,
	)
	if err != nil {
		return kpis, nil, activeVer, fmt.Errorf("خطا در محاسبه KPIهای گزارش ماهانه: %w", err)
	}

	kpis.UnscoredProductsCount = kpis.TotalActiveProducts - kpis.ScoredProductsCount
	if kpis.UnscoredProductsCount < 0 {
		kpis.UnscoredProductsCount = 0
	}
	if avgDemand.Valid {
		v := math.Round(avgDemand.Float64*10) / 10
		kpis.AvgDemandScore = &v
	}
	if avgBiz.Valid {
		v := math.Round(avgBiz.Float64*10) / 10
		kpis.AvgBusinessOpportunityScore = &v
	}

	catRows, err := r.db.DB().QueryContext(ctx, `
		WITH latest_scores AS (
			SELECT p.id AS product_id,
			       COALESCE(NULLIF(TRIM(c.name), ''), 'بدون دسته‌بندی') AS category_name,
			       psh.demand_score, psh.business_opportunity_score, psh.data_confidence_score
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			LEFT JOIN product_scores_history psh ON psh.id = (
				SELECT psh2.id
				FROM product_scores_history psh2
				WHERE psh2.product_id = p.id
				ORDER BY psh2.id DESC
				LIMIT 1
			)
			WHERE p.is_merged = 0
		)
		SELECT
			category_name,
			COUNT(*) AS product_cnt,
			COALESCE(SUM(CASE WHEN demand_score IS NOT NULL AND data_confidence_score >= ? THEN 1 ELSE 0 END), 0) AS scored_cnt,
			AVG(CASE WHEN demand_score IS NOT NULL AND data_confidence_score >= ? THEN demand_score END) AS avg_demand,
			AVG(CASE WHEN business_opportunity_score IS NOT NULL AND data_confidence_score >= ? THEN business_opportunity_score END) AS avg_biz
		FROM latest_scores
		GROUP BY category_name
		ORDER BY scored_cnt DESC, product_cnt DESC, category_name ASC
		LIMIT 12;
	`, minConfidence, minConfidence, minConfidence)
	if err != nil {
		return kpis, nil, activeVer, fmt.Errorf("خطا در محاسبه آمار دسته‌بندی‌های گزارش: %w", err)
	}
	defer catRows.Close()

	cats := make([]domainreport.CategoryReportStat, 0, 12)
	for catRows.Next() {
		var (
			st  domainreport.CategoryReportStat
			ad  sql.NullFloat64
			ab  sql.NullFloat64
		)
		if scanErr := catRows.Scan(&st.CategoryName, &st.ProductCount, &st.ScoredCount, &ad, &ab); scanErr != nil {
			return kpis, nil, activeVer, scanErr
		}
		if ad.Valid {
			v := math.Round(ad.Float64*10) / 10
			st.AvgDemandScore = &v
		}
		if ab.Valid {
			v := math.Round(ab.Float64*10) / 10
			st.AvgBusinessScore = &v
		}
		cats = append(cats, st)
	}
	if err := catRows.Err(); err != nil {
		return kpis, nil, activeVer, err
	}

	return kpis, cats, activeVer, nil
}

func (r *ReportRepository) SaveReport(ctx context.Context, rec domainreport.MonthlyReportRecord) (domainreport.MonthlyReportRecord, error) {
	if strings.TrimSpace(rec.GeneratedAt) == "" {
		rec.GeneratedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}

	kpisJSON, err := json.Marshal(rec.KPIs)
	if err != nil {
		return rec, err
	}
	payloadJSON, err := json.Marshal(rec)
	if err != nil {
		return rec, err
	}

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO monthly_reports (
			report_month, title, scoring_version_tag, min_confidence,
			notes, kpis_json, payload_json, generated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?);
	`,
		rec.ReportMonth,
		rec.Title,
		rec.ScoringVersionTag,
		rec.MinConfidence,
		rec.Notes,
		string(kpisJSON),
		string(payloadJSON),
		rec.GeneratedAt,
	)
	if err != nil {
		return rec, fmt.Errorf("خطا در ثبت گزارش ماهانه در دیتابیس: %w", err)
	}

	id, _ := res.LastInsertId()
	rec.ID = id
	return rec, nil
}

func (r *ReportRepository) GetReportByID(ctx context.Context, id int64) (*domainreport.MonthlyReportRecord, error) {
	var (
		rec         domainreport.MonthlyReportRecord
		payloadJSON string
		genAt       string
	)
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT id, report_month, title, scoring_version_tag, min_confidence, notes, payload_json, generated_at
		FROM monthly_reports
		WHERE id = ?;
	`, id).Scan(
		&rec.ID,
		&rec.ReportMonth,
		&rec.Title,
		&rec.ScoringVersionTag,
		&rec.MinConfidence,
		&rec.Notes,
		&payloadJSON,
		&genAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("خطا در خواندن گزارش ماهانه #%d: %w", id, err)
	}

	if err := json.Unmarshal([]byte(payloadJSON), &rec); err != nil {
		return nil, fmt.Errorf("خطا در بازیابی ساختار گزارش ماهانه #%d: %w", id, err)
	}
	rec.ID = id
	rec.GeneratedAt = genAt
	if rec.TopProducts == nil {
		rec.TopProducts = make([]analytics.RankedProductItem, 0)
	}
	if rec.Opportunities == nil {
		rec.Opportunities = make([]analytics.MarketOpportunityItem, 0)
	}
	if rec.TopCategories == nil {
		rec.TopCategories = make([]domainreport.CategoryReportStat, 0)
	}
	if rec.AIHighlights == nil {
		rec.AIHighlights = make([]domainai.AnalysisRecord, 0)
	}
	return &rec, nil
}

func (r *ReportRepository) GetLatestBefore(ctx context.Context, excludeID int64) (*domainreport.MonthlyReportSummary, error) {
	var (
		sum      domainreport.MonthlyReportSummary
		kpisJSON string
	)
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT id, report_month, title, scoring_version_tag, min_confidence, notes, kpis_json, generated_at
		FROM monthly_reports
		WHERE id <> ?
		ORDER BY id DESC
		LIMIT 1;
	`, excludeID).Scan(
		&sum.ID,
		&sum.ReportMonth,
		&sum.Title,
		&sum.ScoringVersionTag,
		&sum.MinConfidence,
		&sum.Notes,
		&kpisJSON,
		&sum.GeneratedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(kpisJSON), &sum.KPIs)
	return &sum, nil
}

func (r *ReportRepository) ListReports(ctx context.Context, limit int) ([]domainreport.MonthlyReportSummary, error) {
	if limit <= 0 || limit > 120 {
		limit = 36
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, report_month, title, scoring_version_tag, min_confidence, notes, kpis_json, generated_at
		FROM monthly_reports
		ORDER BY id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فهرست گزارش‌های ماهانه: %w", err)
	}
	defer rows.Close()

	out := make([]domainreport.MonthlyReportSummary, 0)
	for rows.Next() {
		var (
			sum      domainreport.MonthlyReportSummary
			kpisJSON string
		)
		if scanErr := rows.Scan(
			&sum.ID,
			&sum.ReportMonth,
			&sum.Title,
			&sum.ScoringVersionTag,
			&sum.MinConfidence,
			&sum.Notes,
			&kpisJSON,
			&sum.GeneratedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		_ = json.Unmarshal([]byte(kpisJSON), &sum.KPIs)
		out = append(out, sum)
	}
	return out, rows.Err()
}

func (r *ReportRepository) DeleteReport(ctx context.Context, id int64) error {
	_, err := r.db.DB().ExecContext(ctx, "DELETE FROM monthly_reports WHERE id = ?;", id)
	return err
}