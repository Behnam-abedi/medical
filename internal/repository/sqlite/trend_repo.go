package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/utils/textutil"
)

const trendBatchChunkSize = 400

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

	seriesByProd, err := r.loadKeywordMonthlySeriesBatch(ctx, []int64{productID})
	if err != nil {
		return in, err
	}
	if series := seriesByProd[productID]; len(series) > 0 {
		in.KeywordSeries = series
	} else {
		in.KeywordSeries = make([]analytics.ProductKeywordMonthlySeries, 0)
	}

	pid := productID
	trends, err := r.historyRepo.ListTrendsHistory(ctx, &pid, nil, 10)
	if err == nil {
		in.RelativeTrends = trends
	}

	return in, nil
}

// LoadBatchTrendInputs محصولات فعال (یا صرفاً محصولات دارای متریک/روند ثبت‌شده) را برای نمای صفحات صعودی/نزولی/پایدار بارگذاری می‌کند.
func (r *TrendRepository) LoadBatchTrendInputs(ctx context.Context, onlyWithMetrics bool, limit int) ([]analytics.ProductTrendInput, error) {
	return r.LoadBatchTrendInputsFiltered(ctx, analytics.TrendOverviewQuery{}, onlyWithMetrics, limit)
}

// LoadBatchTrendInputsFiltered محصولات منطبق با فیلترهای پیشرفته یکسان را برای تحلیل روند ۲۴ ماهه بارگذاری می‌کند.
func (r *TrendRepository) LoadBatchTrendInputsFiltered(
	ctx context.Context,
	query analytics.TrendOverviewQuery,
	onlyWithMetrics bool,
	limit int,
) ([]analytics.ProductTrendInput, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}

	whereParts := []string{"p.is_merged = 0"}
	args := make([]any, 0, 16)

	if s := strings.TrimSpace(query.Search); s != "" {
		likeRaw := "%" + s + "%"
		likeNorm := "%" + textutil.NormalizePersian(s) + "%"
		whereParts = append(whereParts, "(p.name LIKE ? OR p.normalized_name LIKE ? OR p.brand LIKE ? OR p.external_code LIKE ?)")
		args = append(args, likeRaw, likeNorm, likeRaw, likeRaw)
	}
	if b := strings.TrimSpace(query.Brand); b != "" && b != "all" {
		whereParts = append(whereParts, "LOWER(TRIM(p.brand)) = LOWER(TRIM(?))")
		args = append(args, b)
	}
	if cn := strings.TrimSpace(query.CategoryName); cn != "" && cn != "all" {
		whereParts = append(whereParts, "LOWER(TRIM(COALESCE(c.name, ''))) = LOWER(TRIM(?))")
		args = append(args, cn)
	}

	if query.AdvancedFilter != nil {
		appendAdvancedProductFilterSQL(query.AdvancedFilter, &whereParts, &args, advancedFilterSQLOptions{
			SkipTrendDirection: true,
			SkipSeasonality:    true,
			SkipLiveMetrics:    true,
			CompetitionExprSQL: latestCompetitionSubquery,
		})
	}

	whereSQL := strings.Join(whereParts, " AND ")

	// فقط JOINهایی که در فیلترها استفاده شده‌اند اضافه می‌شوند (جلوگیری از Subqueryهای اضافی روی ۲۳٬۰۰۰+ محصول)
	var fromBuilder strings.Builder
	cteSQL := ""
	if onlyWithMetrics {
		cteSQL = `
		WITH eligible_products AS (
			SELECT DISTINCT pk.product_id
			FROM product_keywords pk
			INNER JOIN keyword_metrics_history kmh ON kmh.keyword_id = pk.keyword_id
			WHERE pk.is_excluded = 0 AND kmh.data_status = 'data_available'
			UNION
			SELECT DISTINCT t.product_id
			FROM trends_series_history t
			WHERE t.product_id IS NOT NULL AND t.data_status = 'data_available'
		)
		`
		fromBuilder.WriteString("\nFROM products p\nINNER JOIN eligible_products ep ON ep.product_id = p.id\n")
	} else {
		fromBuilder.WriteString("\nFROM products p\n")
	}
	fromBuilder.WriteString("LEFT JOIN categories c ON c.id = p.category_id\n")
	if strings.Contains(whereSQL, "ps.") {
		fromBuilder.WriteString(`LEFT JOIN product_sources ps ON ps.id = (
			SELECT MIN(s1.id) FROM product_sources s1 WHERE s1.product_id = p.id
		)` + "\n")
	}
	needPSH := strings.Contains(whereSQL, "psh.") || strings.Contains(whereSQL, "psd.")
	if needPSH {
		fromBuilder.WriteString(`LEFT JOIN product_scores_history psh ON psh.id = (
			SELECT psh2.id
			FROM product_scores_history psh2
			WHERE psh2.product_id = p.id
			ORDER BY psh2.calculated_at DESC, psh2.id DESC
			LIMIT 1
		)` + "\n")
	}
	if strings.Contains(whereSQL, "psd.") {
		fromBuilder.WriteString("LEFT JOIN product_score_details psd ON psd.score_history_id = psh.id\n")
	}

	args = append(args, limit)
	rows, err := r.db.DB().QueryContext(ctx, cteSQL+`
		SELECT p.id, p.name, p.brand, COALESCE(c.name, '')
		`+fromBuilder.String()+`
		WHERE `+whereSQL+`
		ORDER BY p.id ASC
		LIMIT ?;
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن محصولات برای تحلیل روند: %w", err)
	}

	baseList := make([]analytics.ProductTrendInput, 0, minInt(limit, 256))
	productIDs := make([]int64, 0, minInt(limit, 256))
	for rows.Next() {
		var in analytics.ProductTrendInput
		if scanErr := rows.Scan(&in.ProductID, &in.ProductName, &in.Brand, &in.CategoryName); scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		baseList = append(baseList, in)
		productIDs = append(productIDs, in.ProductID)
	}
	if closeErr := rows.Close(); closeErr != nil {
		return nil, closeErr
	}
	if len(baseList) == 0 {
		return baseList, nil
	}

	// بارگذاری دسته‌ای تمام سری‌های کلیدواژه و حجم ماهانه (حذف هزاران کوئری N+1)
	seriesByProd, err := r.loadKeywordMonthlySeriesBatch(ctx, productIDs)
	if err != nil {
		return nil, err
	}

	// بارگذاری دسته‌ای سری‌های Google Trends فقط در صورت وجود رکورد در جدول
	trendsByProd, _ := r.loadTrendsHistoryBatch(ctx, productIDs, 5)

	for i := range baseList {
		pid := baseList[i].ProductID
		if s := seriesByProd[pid]; len(s) > 0 {
			baseList[i].KeywordSeries = s
		} else {
			baseList[i].KeywordSeries = make([]analytics.ProductKeywordMonthlySeries, 0)
		}
		if tr := trendsByProd[pid]; len(tr) > 0 {
			baseList[i].RelativeTrends = tr
		}
	}

	return baseList, nil
}

// loadKeywordMonthlySeriesBatch سری کلیدواژه‌ها و نقاط ماهانه را برای مجموعه‌ای از محصولات به‌صورت دسته‌ای (Batch) بارگذاری می‌کند.
func (r *TrendRepository) loadKeywordMonthlySeriesBatch(
	ctx context.Context,
	productIDs []int64,
) (map[int64][]analytics.ProductKeywordMonthlySeries, error) {
	result := make(map[int64][]analytics.ProductKeywordMonthlySeries, len(productIDs))
	if len(productIDs) == 0 {
		return result, nil
	}

	type loadedRow struct {
		productID    int64
		metricHistID int64
		item         analytics.ProductKeywordMonthlySeries
	}

	allLoaded := make([]loadedRow, 0, len(productIDs)*4)
	uniqueMetricIDs := make([]int64, 0, len(productIDs)*2)
	seenMetricIDs := make(map[int64]struct{}, len(productIDs)*2)

	for start := 0; start < len(productIDs); start += trendBatchChunkSize {
		end := start + trendBatchChunkSize
		if end > len(productIDs) {
			end = len(productIDs)
		}
		chunk := productIDs[start:end]

		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}

		q := fmt.Sprintf(`
			SELECT
				pk.product_id,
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
			WHERE pk.product_id IN (%s) AND pk.is_excluded = 0
			ORDER BY pk.product_id ASC, pk.relevance_score DESC, k.id ASC;
		`, strings.Join(placeholders, ","))

		rows, err := r.db.DB().QueryContext(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("خطا در خواندن دسته‌ای متریک کلیدواژه‌های محصولات: %w", err)
		}

		for rows.Next() {
			var (
				lr         loadedRow
				natureStr  string
				statusStr  string
				avgVol     sql.NullInt64
				fetchedStr string
			)
			if scanErr := rows.Scan(
				&lr.productID,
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
			allLoaded = append(allLoaded, lr)

			if _, exists := seenMetricIDs[lr.metricHistID]; !exists {
				seenMetricIDs[lr.metricHistID] = struct{}{}
				uniqueMetricIDs = append(uniqueMetricIDs, lr.metricHistID)
			}
		}
		if closeErr := rows.Close(); closeErr != nil {
			return nil, closeErr
		}
	}

	if len(allLoaded) == 0 {
		return result, nil
	}

	// بارگذاری دسته‌ای نقاط ماهانه فقط یک‌بار به ازای هر metric_history_id یکتا (کلیدواژه‌های مشترک فقط یک‌بار خوانده می‌شوند)
	monthlyByHistID := make(map[int64][]analytics.KeywordMonthlyVolume, len(uniqueMetricIDs))
	for start := 0; start < len(uniqueMetricIDs); start += trendBatchChunkSize {
		end := start + trendBatchChunkSize
		if end > len(uniqueMetricIDs) {
			end = len(uniqueMetricIDs)
		}
		chunk := uniqueMetricIDs[start:end]

		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}

		q := fmt.Sprintf(`
			SELECT id, metric_history_id, keyword_id, year_month, search_volume, data_status
			FROM keyword_monthly_volumes
			WHERE metric_history_id IN (%s)
			ORDER BY metric_history_id ASC, year_month ASC;
		`, strings.Join(placeholders, ","))

		mvRows, mvErr := r.db.DB().QueryContext(ctx, q, args...)
		if mvErr != nil {
			return nil, fmt.Errorf("خطا در خواندن دسته‌ای حجم ماهانه کلیدواژه‌ها: %w", mvErr)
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
			monthlyByHistID[mv.MetricHistoryID] = append(monthlyByHistID[mv.MetricHistoryID], mv)
		}
		if closeErr := mvRows.Close(); closeErr != nil {
			return nil, closeErr
		}
	}

	for _, lr := range allLoaded {
		if mvs := monthlyByHistID[lr.metricHistID]; len(mvs) > 0 {
			lr.item.MonthlyVolumes = mvs
		}
		result[lr.productID] = append(result[lr.productID], lr.item)
	}

	return result, nil
}

// loadTrendsHistoryBatch سری‌های Google Trends را به‌صورت دسته‌ای (هم مستقیم بر اساس product_id و هم از طریق کلیدواژه‌های محصول) بارگذاری می‌کند.
func (r *TrendRepository) loadTrendsHistoryBatch(
	ctx context.Context,
	productIDs []int64,
	perProductLimit int,
) (map[int64][]analytics.TrendsSeriesView, error) {
	out := make(map[int64][]analytics.TrendsSeriesView)
	if len(productIDs) == 0 || perProductLimit <= 0 {
		return out, nil
	}

	// اگر جدول trends_series_history خالی باشد، از اجرای کوئری‌های دسته‌ای صرف‌نظر می‌کنیم
	var hasAny int
	if err := r.db.DB().QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM trends_series_history LIMIT 1);").Scan(&hasAny); err != nil || hasAny == 0 {
		return out, err
	}

	for start := 0; start < len(productIDs); start += trendBatchChunkSize {
		end := start + trendBatchChunkSize
		if end > len(productIDs) {
			end = len(productIDs)
		}
		chunk := productIDs[start:end]

		placeholders := make([]string, len(chunk))
		args := make([]any, 0, len(chunk)*2)
		for i, id := range chunk {
			placeholders[i] = "?"
			args = append(args, id)
		}
		for _, id := range chunk {
			args = append(args, id)
		}
		phStr := strings.Join(placeholders, ",")

		q := fmt.Sprintf(`
			WITH matched_trends AS (
				SELECT t.product_id AS target_product_id, t.id AS trend_id
				FROM trends_series_history t
				WHERE t.product_id IN (%s)
				UNION
				SELECT pk.product_id AS target_product_id, t.id AS trend_id
				FROM product_keywords pk
				INNER JOIN trends_series_history t ON t.keyword_id = pk.keyword_id
				WHERE pk.product_id IN (%s) AND pk.is_excluded = 0
			)
			SELECT
				mt.target_product_id,
				t.id, t.product_id, t.keyword_id, COALESCE(k.term, ''), t.snapshot_id,
				t.provider_name, t.comparison_group_id, t.anchor_term, t.geo_scope,
				t.period_start, t.period_end, t.data_nature, t.data_status,
				t.points_json, t.fetched_at
			FROM matched_trends mt
			INNER JOIN trends_series_history t ON t.id = mt.trend_id
			LEFT JOIN keywords k ON k.id = t.keyword_id
			ORDER BY mt.target_product_id ASC, t.fetched_at DESC, t.id DESC;
		`, phStr, phStr)

		rows, err := r.db.DB().QueryContext(ctx, q, args...)
		if err != nil {
			return out, err
		}

		for rows.Next() {
			var (
				targetPID  int64
				v          analytics.TrendsSeriesView
				prodID     sql.NullInt64
				kwID       sql.NullInt64
				snapID     sql.NullInt64
				natureStr  string
				statusStr  string
				pointsJSON string
				fetchedStr string
			)
			if scanErr := rows.Scan(
				&targetPID,
				&v.ID,
				&prodID,
				&kwID,
				&v.Term,
				&snapID,
				&v.ProviderName,
				&v.ComparisonGroupID,
				&v.AnchorTerm,
				&v.GeoScope,
				&v.PeriodStart,
				&v.PeriodEnd,
				&natureStr,
				&statusStr,
				&pointsJSON,
				&fetchedStr,
			); scanErr != nil {
				_ = rows.Close()
				return out, scanErr
			}
			if len(out[targetPID]) >= perProductLimit {
				continue
			}
			if prodID.Valid {
				val := prodID.Int64
				v.ProductID = &val
			}
			if kwID.Valid {
				val := kwID.Int64
				v.KeywordID = &val
			}
			if snapID.Valid {
				val := snapID.Int64
				v.SnapshotID = &val
			}
			v.DataNature = common.DataNature(natureStr)
			v.DataStatus = common.DataStatus(statusStr)
			v.FetchedAt = parseSQLiteTime(fetchedStr)
			v.Points = make([]analytics.TrendsPointValue, 0)
			_ = json.Unmarshal([]byte(pointsJSON), &v.Points)
			out[targetPID] = append(out[targetPID], v)
		}
		if closeErr := rows.Close(); closeErr != nil {
			return out, closeErr
		}
	}

	return out, nil
}
