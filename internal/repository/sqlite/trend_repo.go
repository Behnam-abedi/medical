package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

// TrendRepository پیاده‌سازی SQLite برای بارگذاری سری‌های ماهانه و Trends موردنیاز تحلیل روند ۲۴ ماهه.
type TrendRepository struct {
	db          *Database
	historyRepo *HistoryRepository
}

// NewTrendRepository نمونه جدید مخزن تحلیل روند را می‌سازد.
func NewTrendRepository(db *Database) *TrendRepository {
	return &TrendRepository{
		db:          db,
		historyRepo: NewHistoryRepository(db),
	}
}

// LoadProductTrendInput آخرین متریک‌ها، سری‌های ماهانه و سری‌های Google Trends یک محصول را بدون بازنویسی بارگذاری می‌کند.
func (r *TrendRepository) LoadProductTrendInput(ctx context.Context, productID int64) (analytics.ProductTrendInput, error) {
	var in analytics.ProductTrendInput
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT p.id, p.name, p.brand, COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.id = ? AND p.is_merged = 0;
	`, productID).Scan(&in.ProductID, &in.ProductName, &in.Brand, &in.CategoryName)
	if err != nil {
		if err == sql.ErrNoRows {
			return in, fmt.Errorf("محصول فعالی با شناسه %d یافت نشد", productID)
		}
		return in, err
	}

	series, err := r.loadKeywordMonthlySeriesForProduct(ctx, productID)
	if err != nil {
		return in, err
	}
	in.KeywordSeries = series

	pid := productID
	trends, err := r.historyRepo.ListTrendsHistory(ctx, &pid, nil, 10)
	if err == nil {
		in.RelativeTrends = trends
	}

	return in, nil
}

// LoadBatchTrendInputs محصولات فعال (یا صرفاً محصولات دارای متریک/روند ثبت‌شده) را برای نمای صفحات صعودی/نزولی/پایدار بارگذاری می‌کند.
func (r *TrendRepository) LoadBatchTrendInputs(ctx context.Context, onlyWithMetrics bool, limit int) ([]analytics.ProductTrendInput, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}

	whereExtra := ""
	if onlyWithMetrics {
		whereExtra = `
			AND (
				EXISTS (
					SELECT 1
					FROM product_keywords pk
					INNER JOIN keyword_metrics_history kmh ON kmh.keyword_id = pk.keyword_id
					WHERE pk.product_id = p.id AND pk.is_excluded = 0 AND kmh.data_status = 'data_available'
				)
				OR EXISTS (
					SELECT 1 FROM trends_series_history t
					WHERE t.product_id = p.id AND t.data_status = 'data_available'
				)
			)
		`
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT p.id, p.name, p.brand, COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.is_merged = 0`+whereExtra+`
		ORDER BY p.id ASC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن محصولات برای تحلیل روند: %w", err)
	}

	baseList := make([]analytics.ProductTrendInput, 0, minInt(limit, 256))
	for rows.Next() {
		var in analytics.ProductTrendInput
		if scanErr := rows.Scan(&in.ProductID, &in.ProductName, &in.Brand, &in.CategoryName); scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		baseList = append(baseList, in)
	}
	if closeErr := rows.Close(); closeErr != nil {
		return nil, closeErr
	}

	for i := range baseList {
		series, sErr := r.loadKeywordMonthlySeriesForProduct(ctx, baseList[i].ProductID)
		if sErr != nil {
			return nil, sErr
		}
		baseList[i].KeywordSeries = series

		pid := baseList[i].ProductID
		if tr, tErr := r.historyRepo.ListTrendsHistory(ctx, &pid, nil, 5); tErr == nil {
			baseList[i].RelativeTrends = tr
		}
	}

	return baseList, nil
}

func (r *TrendRepository) loadKeywordMonthlySeriesForProduct(ctx context.Context, productID int64) ([]analytics.ProductKeywordMonthlySeries, error) {
	// برای هر ترکیب (keyword_id, provider_name, geo_scope)، آخرین رکورد تاریخچه را می‌گیریم
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			k.id,
			k.term,
			pk.relevance_score,
			kmh.id,
			kmh.provider_name,
			kmh.geo_scope,
			kmh.data_nature,
			kmh.unit,
			kmh.data_status,
			kmh.avg_monthly_searches,
			kmh.fetched_at
		FROM product_keywords pk
		INNER JOIN keywords k ON k.id = pk.keyword_id
		INNER JOIN keyword_metrics_history kmh ON kmh.id = (
			SELECT km2.id
			FROM keyword_metrics_history km2
			WHERE km2.keyword_id = k.id AND km2.data_status = 'data_available'
			ORDER BY km2.fetched_at DESC, km2.id DESC
			LIMIT 1
		)
		WHERE pk.product_id = ? AND pk.is_excluded = 0
		ORDER BY pk.relevance_score DESC, k.id ASC;
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن متریک کلیدواژه‌های محصول #%d: %w", productID, err)
	}

	type loadedRow struct {
		metricHistID int64
		item         analytics.ProductKeywordMonthlySeries
	}
	loaded := make([]loadedRow, 0)

	for rows.Next() {
		var (
			lr         loadedRow
			natureStr  string
			statusStr  string
			avgVol     sql.NullInt64
			fetchedStr string
		)
		if scanErr := rows.Scan(
			&lr.item.KeywordID,
			&lr.item.Term,
			&lr.item.RelevanceScore,
			&lr.metricHistID,
			&lr.item.ProviderName,
			&lr.item.GeoScope,
			&natureStr,
			&lr.item.Unit,
			&statusStr,
			&avgVol,
			&fetchedStr,
		); scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		lr.item.DataNature = common.DataNature(natureStr)
		lr.item.DataStatus = common.DataStatus(statusStr)
		if avgVol.Valid {
			v := avgVol.Int64
			lr.item.AvgMonthlySearches = &v
		}
		lr.item.FetchedAt = parseSQLiteTime(fetchedStr)
		loaded = append(loaded, lr)
	}
	if closeErr := rows.Close(); closeErr != nil {
		return nil, closeErr
	}

	out := make([]analytics.ProductKeywordMonthlySeries, 0, len(loaded))
	for _, lr := range loaded {
		mvRows, mvErr := r.db.DB().QueryContext(ctx, `
			SELECT id, metric_history_id, keyword_id, year_month, search_volume, data_status
			FROM keyword_monthly_volumes
			WHERE metric_history_id = ?
			ORDER BY year_month ASC;
		`, lr.metricHistID)
		if mvErr != nil {
			return nil, mvErr
		}
		for mvRows.Next() {
			var (
				mv    analytics.KeywordMonthlyVolume
				vol   sql.NullInt64
				stStr string
			)
			if sErr := mvRows.Scan(&mv.ID, &mv.MetricHistoryID, &mv.KeywordID, &mv.YearMonth, &vol, &stStr); sErr != nil {
				_ = mvRows.Close()
				return nil, sErr
			}
			if vol.Valid {
				v := vol.Int64
				mv.SearchVolume = &v
			}
			mv.DataStatus = common.DataStatus(stStr)
			lr.item.MonthlyVolumes = append(lr.item.MonthlyVolumes, mv)
		}
		if closeErr := mvRows.Close(); closeErr != nil {
			return nil, closeErr
		}
		out = append(out, lr.item)
	}

	return out, nil
}