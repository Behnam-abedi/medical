package service

import (
	"context"
	"fmt"

	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/repository/sqlite"
)

// NameCountStat آمار نام و تعداد برای نمایش برترین دسته‌بندی‌ها و برندها در داشبورد.
type NameCountStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// DashboardOverview نمای جامع و کاملاً واقعی وضعیت بانک محصولات، پردازش‌ها و سلامت سامانه.
type DashboardOverview struct {
	TotalProducts          int64             `json:"totalProducts"`
	ProcessedProducts      int64             `json:"processedProducts"`
	UnprocessedProducts    int64             `json:"unprocessedProducts"`
	ErrorProducts          int64             `json:"errorProducts"`
	IncompleteDataProducts int64             `json:"incompleteDataProducts"`
	HasAnalyticsData       bool              `json:"hasAnalyticsData"`
	RisingProducts         int64             `json:"risingProducts"`
	FallingProducts        int64             `json:"fallingProducts"`
	StableProducts         int64             `json:"stableProducts"`
	SeasonalProducts       int64             `json:"seasonalProducts"`
	TotalCategories        int64             `json:"totalCategories"`
	UncategorizedProducts  int64             `json:"uncategorizedProducts"`
	TotalKeywords          int64             `json:"totalKeywords"`
	PendingMergeCandidates int64             `json:"pendingMergeCandidates"`
	RecoverableJobsCount   int64             `json:"recoverableJobsCount"`
	OpenErrorsCount        int64             `json:"openErrorsCount"`
	LastUpdatedAt          string            `json:"lastUpdatedAt"`
	TopCategories          []NameCountStat   `json:"topCategories"`
	TopBrands              []NameCountStat   `json:"topBrands"`
	RecentJobs             []ops.Job         `json:"recentJobs"`
	RecentErrors           []ops.ErrorRecord `json:"recentErrors"`
	RecentLogs             []ops.SystemLog   `json:"recentLogs"`
}

// DashboardService سرویس تجمیع آمارهای واقعی داشبورد از دیتابیس و مخازن سیستم است.
type DashboardService struct {
	db        *sqlite.Database
	jobRepo   ops.JobRepository
	errorRepo ops.ErrorRepository
	logRepo   ops.LogRepository
}

// NewDashboardService نمونه جدید سرویس داشبورد را می‌سازد.
func NewDashboardService(
	db *sqlite.Database,
	jobRepo ops.JobRepository,
	errorRepo ops.ErrorRepository,
	logRepo ops.LogRepository,
) *DashboardService {
	return &DashboardService{
		db:        db,
		jobRepo:   jobRepo,
		errorRepo: errorRepo,
		logRepo:   logRepo,
	}
}

// GetOverview تمام شاخص‌های واقعی داشبورد را بدون تولید هیچ عدد جعلی استخراج می‌کند.
func (s *DashboardService) GetOverview(ctx context.Context) (DashboardOverview, error) {
	overview := DashboardOverview{
		TopCategories: make([]NameCountStat, 0),
		TopBrands:     make([]NameCountStat, 0),
		RecentJobs:    make([]ops.Job, 0),
		RecentErrors:  make([]ops.ErrorRecord, 0),
		RecentLogs:    make([]ops.SystemLog, 0),
	}

	var scoredCount int64
	const mainStatsSQL = `
		WITH latest_scores AS (
			SELECT
				psh.product_id,
				psh.demand_score,
				psh.data_confidence_score,
				psh.trend_direction,
				psh.seasonality_status
			FROM product_scores_history psh
			INNER JOIN (
				SELECT product_id, MAX(id) AS max_id
				FROM product_scores_history
				GROUP BY product_id
			) latest ON latest.max_id = psh.id
		)
		SELECT
			COUNT(*) AS total_active,
			COALESCE(SUM(CASE WHEN p.processing_status = 'completed' THEN 1 ELSE 0 END), 0) AS processed_cnt,
			COALESCE(SUM(CASE WHEN p.processing_status IN ('pending', 'paused', 'partially_completed', 'running') THEN 1 ELSE 0 END), 0) AS unprocessed_cnt,
			COALESCE(SUM(CASE WHEN p.processing_status IN ('failed', 'retry_scheduled') THEN 1 ELSE 0 END), 0) AS error_cnt,
			COALESCE(SUM(CASE WHEN p.category_id IS NULL THEN 1 ELSE 0 END), 0) AS uncategorized_cnt,
			COALESCE(SUM(CASE WHEN ls.product_id IS NULL OR ls.demand_score IS NULL OR ls.data_confidence_score < 60 OR ls.trend_direction = 'insufficient_data' THEN 1 ELSE 0 END), 0) AS incomplete_cnt,
			COALESCE(SUM(CASE WHEN ls.product_id IS NOT NULL THEN 1 ELSE 0 END), 0) AS scored_cnt,
			COALESCE(SUM(CASE WHEN ls.trend_direction = 'rising' THEN 1 ELSE 0 END), 0) AS rising_cnt,
			COALESCE(SUM(CASE WHEN ls.trend_direction = 'falling' THEN 1 ELSE 0 END), 0) AS falling_cnt,
			COALESCE(SUM(CASE WHEN ls.trend_direction = 'stable' THEN 1 ELSE 0 END), 0) AS stable_cnt,
			COALESCE(SUM(CASE WHEN ls.seasonality_status = 'seasonal' THEN 1 ELSE 0 END), 0) AS seasonal_cnt
		FROM products p
		LEFT JOIN latest_scores ls ON ls.product_id = p.id
		WHERE p.is_merged = 0;
	`

	if err := s.db.DB().QueryRowContext(ctx, mainStatsSQL).Scan(
		&overview.TotalProducts,
		&overview.ProcessedProducts,
		&overview.UnprocessedProducts,
		&overview.ErrorProducts,
		&overview.UncategorizedProducts,
		&overview.IncompleteDataProducts,
		&scoredCount,
		&overview.RisingProducts,
		&overview.FallingProducts,
		&overview.StableProducts,
		&overview.SeasonalProducts,
	); err != nil {
		return overview, fmt.Errorf("خطا در محاسبه آمار اصلی داشبورد: %w", err)
	}
	overview.HasAnalyticsData = scoredCount > 0

	_ = s.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM categories;").Scan(&overview.TotalCategories)
	_ = s.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM keywords;").Scan(&overview.TotalKeywords)
	_ = s.db.DB().QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM product_merge_candidates mc
		INNER JOIN products pa ON pa.id = mc.product_a_id AND pa.is_merged = 0
		INNER JOIN products pb ON pb.id = mc.product_b_id AND pb.is_merged = 0
		WHERE mc.status = 'pending';
	`).Scan(&overview.PendingMergeCandidates)
	_ = s.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM jobs WHERE status IN ('paused', 'pending');").Scan(&overview.RecoverableJobsCount)
	_ = s.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM error_records WHERE status IN ('open', 'retrying');").Scan(&overview.OpenErrorsCount)

	_ = s.db.DB().QueryRowContext(ctx, `
		SELECT COALESCE(MAX(ts), '') FROM (
			SELECT MAX(last_processed_at) AS ts FROM products WHERE is_merged = 0 AND last_processed_at IS NOT NULL
			UNION ALL
			SELECT MAX(finished_at) AS ts FROM jobs WHERE finished_at IS NOT NULL
			UNION ALL
			SELECT MAX(first_imported_at) AS ts FROM products WHERE is_merged = 0
		);
	`).Scan(&overview.LastUpdatedAt)

	catRows, err := s.db.DB().QueryContext(ctx, `
		SELECT c.name, COUNT(p.id) AS cnt
		FROM categories c
		INNER JOIN products p ON p.category_id = c.id AND p.is_merged = 0
		GROUP BY c.id
		ORDER BY cnt DESC, c.name ASC
		LIMIT 6;
	`)
	if err == nil {
		for catRows.Next() {
			var stat NameCountStat
			if scanErr := catRows.Scan(&stat.Name, &stat.Count); scanErr == nil {
				overview.TopCategories = append(overview.TopCategories, stat)
			}
		}
		_ = catRows.Close()
	}

	brandRows, err := s.db.DB().QueryContext(ctx, `
		SELECT TRIM(brand) AS b, COUNT(*) AS cnt
		FROM products
		WHERE is_merged = 0 AND TRIM(brand) <> ''
		GROUP BY LOWER(TRIM(brand))
		ORDER BY cnt DESC, b ASC
		LIMIT 6;
	`)
	if err == nil {
		for brandRows.Next() {
			var stat NameCountStat
			if scanErr := brandRows.Scan(&stat.Name, &stat.Count); scanErr == nil {
				overview.TopBrands = append(overview.TopBrands, stat)
			}
		}
		_ = brandRows.Close()
	}

	if s.jobRepo != nil {
		if recentJobs, err := s.jobRepo.ListJobs(ctx, 5); err == nil {
			overview.RecentJobs = recentJobs
		}
	}

	if s.errorRepo != nil {
		if errRes, err := s.errorRepo.List(ctx, ops.ErrorQuery{Status: "open", Page: 1, PageSize: 5}); err == nil {
			overview.RecentErrors = errRes.Items
		}
	}

	if s.logRepo != nil {
		if logRes, err := s.logRepo.List(ctx, ops.LogQuery{Page: 1, PageSize: 6}); err == nil {
			overview.RecentLogs = logRes.Items
		}
	}

	return overview, nil
}