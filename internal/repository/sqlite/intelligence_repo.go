package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/utils/textutil"
)

// IntelligenceRepository پیاده‌سازی SQLite برای استخراج سریع محصولات امتیازدهی‌شده، ۱۰۰ محصول برتر و مقایسه گروهی.
type IntelligenceRepository struct {
	db         *Database
	colsMu     sync.Mutex
	histCols   map[string]bool
	colsLoaded bool
}

// NewIntelligenceRepository نمونه جدید مخزن هوش بازار می‌سازد.
func NewIntelligenceRepository(db *Database) *IntelligenceRepository {
	return &IntelligenceRepository{db: db}
}

// ListScoredProducts آخرین وضعیت امتیازدهی محصولات فعال را همراه با فیلترها برمی‌گرداند.
// خروجی دوم تعداد کل محصولات فعال فاقد امتیاز یا زیر آستانه اطمینان است (برای شفافیت در UI).
func (r *IntelligenceRepository) ListScoredProducts(
	ctx context.Context,
	query analytics.TopProductsQuery,
) ([]analytics.RankedProductItem, int, error) {
	cols, err := r.loadScoreHistoryColumns(ctx)
	if err != nil {
		return nil, 0, err
	}

	minConf := query.MinConfidence
	if minConf <= 0 {
		minConf = 40
	}

	whereParts := []string{
		"p.is_merged = 0",
		"psh.id IS NOT NULL",
		"psh.demand_score IS NOT NULL",
		"psh.data_confidence_score >= ?",
	}
	args := []any{minConf}

	if s := strings.TrimSpace(query.Search); s != "" {
		like := "%" + textutil.NormalizePersian(s) + "%"
		rawLike := "%" + s + "%"
		whereParts = append(whereParts, "(p.normalized_name LIKE ? OR p.name LIKE ? OR p.brand LIKE ?)")
		args = append(args, like, rawLike, rawLike)
	}
	if b := strings.TrimSpace(query.Brand); b != "" && b != "all" {
		whereParts = append(whereParts, "LOWER(TRIM(p.brand)) = LOWER(TRIM(?))")
		args = append(args, b)
	}
	if query.CategoryID != nil && *query.CategoryID > 0 {
		whereParts = append(whereParts, "p.category_id = ?")
		args = append(args, *query.CategoryID)
	}
	if td := strings.TrimSpace(query.TrendDirection); td != "" && td != "all" {
		whereParts = append(whereParts, "psh.trend_direction = ?")
		args = append(args, td)
	}
	if comp := strings.TrimSpace(query.Competition); comp != "" && comp != "all" {
		whereParts = append(whereParts, competitionExpr(cols)+" = LOWER(?)")
		args = append(args, comp)
	}

	if query.AdvancedFilter != nil {
		appendAdvancedProductFilterSQL(query.AdvancedFilter, &whereParts, &args, advancedFilterSQLOptions{
			CompetitionExprSQL: competitionExpr(cols),
		})
	}

	orderSQL := buildRankedOrderSQL(query.SortBy, cols)
	limit := query.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	args = append(args, limit)

	selectSQL := r.buildRankedSelectBase(cols) + `
		WHERE ` + strings.Join(whereParts, " AND ") + `
		ORDER BY ` + orderSQL + `
		LIMIT ?;
	`

	rows, err := r.db.DB().QueryContext(ctx, selectSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("خطا در خواندن فهرست محصولات امتیازدهی‌شده: %w", err)
	}
	defer rows.Close()

	items, err := scanRankedProductRows(rows)
	if err != nil {
		return nil, 0, err
	}

	var totalActive int
	_ = r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE is_merged = 0;").Scan(&totalActive)
	excludedCount := totalActive - len(items)
	if excludedCount < 0 {
		excludedCount = 0
	}

	return items, excludedCount, nil
}

// LoadProductsSnapshotByIDs اطلاعات امتیاز و تجاری مجموعه‌ای از محصولات انتخاب‌شده (۲ تا ۱۰ محصول) را بارگذاری می‌کند.
func (r *IntelligenceRepository) LoadProductsSnapshotByIDs(ctx context.Context, productIDs []int64) ([]analytics.RankedProductItem, error) {
	if len(productIDs) == 0 {
		return []analytics.RankedProductItem{}, nil
	}

	cols, err := r.loadScoreHistoryColumns(ctx)
	if err != nil {
		return nil, err
	}

	placeholders := make([]string, len(productIDs))
	args := make([]any, len(productIDs))
	for i, id := range productIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	querySQL := r.buildRankedSelectBase(cols) + fmt.Sprintf(`
		WHERE p.is_merged = 0 AND p.id IN (%s);
	`, strings.Join(placeholders, ","))

	rows, err := r.db.DB().QueryContext(ctx, querySQL, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در بارگذاری محصولات برای مقایسه گروهی: %w", err)
	}
	defer rows.Close()

	loaded, err := scanRankedProductRows(rows)
	if err != nil {
		return nil, err
	}

	byID := make(map[int64]analytics.RankedProductItem, len(loaded))
	for _, it := range loaded {
		byID[it.ProductID] = it
	}

	ordered := make([]analytics.RankedProductItem, 0, len(productIDs))
	for _, id := range productIDs {
		if it, ok := byID[id]; ok {
			ordered = append(ordered, it)
		}
	}
	return ordered, nil
}

func competitionExpr(cols map[string]bool) string {
	kwCompSubquery := `(
		SELECT LOWER(TRIM(kmh.competition))
		FROM product_keywords pk
		INNER JOIN keyword_metrics_history kmh ON kmh.id = (
			SELECT km2.id
			FROM keyword_metrics_history km2
			WHERE km2.keyword_id = pk.keyword_id
			  AND km2.data_status = 'data_available'
			  AND TRIM(km2.competition) <> ''
			ORDER BY km2.fetched_at DESC, km2.id DESC
			LIMIT 1
		)
		WHERE pk.product_id = p.id AND pk.is_excluded = 0
		ORDER BY pk.relevance_score DESC, pk.keyword_id ASC
		LIMIT 1
	)`
	if cols["competition"] {
		return "COALESCE(NULLIF(LOWER(TRIM(psh.competition)), ''), " + kwCompSubquery + ", '')"
	}
	return "COALESCE(" + kwCompSubquery + ", '')"
}

func (r *IntelligenceRepository) buildRankedSelectBase(cols map[string]bool) string {
	colExpr := func(name string, fallback string) string {
		if cols[name] {
			return "psh." + name
		}
		return fallback
	}

	return `
		SELECT
			p.id,
			p.name,
			p.brand,
			p.category_id,
			COALESCE(c.name, ''),
			COALESCE(sv.version_tag, ''),
			psh.demand_score,
			` + colExpr("business_opportunity_score", "NULL") + `,
			COALESCE(bod.opportunity_tier, 'insufficient_data'),
			COALESCE(psh.data_confidence_score, 0),
			` + colExpr("avg_monthly_searches", "NULL") + `,
			` + colExpr("qoq_growth_pct", "NULL") + `,
			` + colExpr("yoy_growth_pct", "NULL") + `,
			COALESCE(psh.trend_direction, 'insufficient_data'),
			COALESCE(psh.seasonality_status, 'insufficient_data'),
			COALESCE(` + colExpr("peak_month", "''") + `, ''),
			` + competitionExpr(cols) + `,
			COALESCE(psd.provider_name, ''),
			COALESCE(psd.geo_scope, ''),
			ps.buy_price,
			ps.sell_price,
			bod.profit_margin_pct,
			COALESCE(ps.stock_status, 'unknown'),
			COALESCE(ps.sources_count, 0),
			COALESCE(psd.summary_text, ''),
			COALESCE(` + colExpr("calculated_at", "psd.created_at") + `, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN product_scores_history psh ON psh.id = (
			SELECT psh2.id
			FROM product_scores_history psh2
			WHERE psh2.product_id = p.id
			ORDER BY psh2.id DESC
			LIMIT 1
		)
		LEFT JOIN scoring_versions sv ON sv.id = psh.scoring_version_id
		LEFT JOIN product_score_details psd ON psd.score_history_id = psh.id
		LEFT JOIN business_opportunity_details bod ON bod.score_history_id = psh.id
		LEFT JOIN (
			SELECT
				product_id,
				COUNT(*) AS sources_count,
				MAX(CASE WHEN buy_price > 0 THEN buy_price END) AS buy_price,
				MAX(CASE WHEN sell_price > 0 THEN sell_price END) AS sell_price,
				CASE
					WHEN SUM(CASE WHEN LOWER(TRIM(stock_status)) = 'in_stock' THEN 1 ELSE 0 END) > 0 THEN 'in_stock'
					WHEN SUM(CASE WHEN LOWER(TRIM(stock_status)) = 'out_of_stock' THEN 1 ELSE 0 END) > 0 THEN 'out_of_stock'
					ELSE 'unknown'
				END AS stock_status
			FROM product_sources
			GROUP BY product_id
		) ps ON ps.product_id = p.id
	`
}

func buildRankedOrderSQL(sortBy string, cols map[string]bool) string {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "demand_score":
		return "psh.demand_score DESC, psh.data_confidence_score DESC, p.id ASC"
	case "growth_qoq":
		if cols["qoq_growth_pct"] {
			return "CASE WHEN psh.qoq_growth_pct IS NULL THEN 1 ELSE 0 END ASC, psh.qoq_growth_pct DESC, psh.demand_score DESC"
		}
		return "psh.demand_score DESC, p.id ASC"
	case "volume":
		if cols["avg_monthly_searches"] {
			return "CASE WHEN psh.avg_monthly_searches IS NULL THEN 1 ELSE 0 END ASC, psh.avg_monthly_searches DESC, psh.demand_score DESC"
		}
		return "psh.demand_score DESC, p.id ASC"
	case "margin":
		return "CASE WHEN bod.profit_margin_pct IS NULL THEN 1 ELSE 0 END ASC, bod.profit_margin_pct DESC, psh.demand_score DESC"
	default:
		if cols["business_opportunity_score"] {
			return "CASE WHEN psh.business_opportunity_score IS NULL THEN 1 ELSE 0 END ASC, psh.business_opportunity_score DESC, psh.demand_score DESC, psh.data_confidence_score DESC, p.id ASC"
		}
		return "psh.demand_score DESC, psh.data_confidence_score DESC, p.id ASC"
	}
}

func scanRankedProductRows(rows *sql.Rows) ([]analytics.RankedProductItem, error) {
	out := make([]analytics.RankedProductItem, 0)
	for rows.Next() {
		var (
			it        analytics.RankedProductItem
			catID     sql.NullInt64
			demand    sql.NullFloat64
			bizScore  sql.NullFloat64
			avgVol    sql.NullInt64
			qoq       sql.NullFloat64
			yoy       sql.NullFloat64
			buyPrice  sql.NullInt64
			sellPrice sql.NullInt64
			marginPct sql.NullFloat64
		)
		if err := rows.Scan(
			&it.ProductID,
			&it.ProductName,
			&it.Brand,
			&catID,
			&it.CategoryName,
			&it.ScoringVersionTag,
			&demand,
			&bizScore,
			&it.OpportunityTier,
			&it.DataConfidence,
			&avgVol,
			&qoq,
			&yoy,
			&it.TrendDirection,
			&it.SeasonalityStatus,
			&it.PeakMonth,
			&it.Competition,
			&it.ProviderName,
			&it.GeoScope,
			&buyPrice,
			&sellPrice,
			&marginPct,
			&it.StockStatus,
			&it.SourcesCount,
			&it.ScoreSummary,
			&it.CalculatedAt,
		); err != nil {
			return nil, err
		}
		if catID.Valid {
			v := catID.Int64
			it.CategoryID = &v
		}
		if demand.Valid {
			v := demand.Float64
			it.DemandScore = &v
		}
		if bizScore.Valid {
			v := bizScore.Float64
			it.BusinessOpportunityScore = &v
		}
		if avgVol.Valid {
			v := avgVol.Int64
			it.AvgMonthlySearches = &v
		}
		if qoq.Valid {
			v := qoq.Float64
			it.QoQGrowthPct = &v
		}
		if yoy.Valid {
			v := yoy.Float64
			it.YoYGrowthPct = &v
		}
		if buyPrice.Valid {
			v := buyPrice.Int64
			it.BuyPrice = &v
		}
		if sellPrice.Valid {
			v := sellPrice.Int64
			it.SellPrice = &v
		}
		if marginPct.Valid {
			v := marginPct.Float64
			it.ProfitMarginPct = &v
		} else if it.BuyPrice != nil && it.SellPrice != nil && *it.BuyPrice > 0 && *it.SellPrice > 0 {
			m := float64(*it.SellPrice-*it.BuyPrice) / float64(*it.SellPrice) * 100.0
			m = float64(int64(m*10+0.5)) / 10.0
			it.ProfitMarginPct = &m
		}

		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *IntelligenceRepository) loadScoreHistoryColumns(ctx context.Context) (map[string]bool, error) {
	r.colsMu.Lock()
	defer r.colsMu.Unlock()
	if r.colsLoaded && len(r.histCols) > 0 {
		return r.histCols, nil
	}

	rows, err := r.db.DB().QueryContext(ctx, "PRAGMA table_info(product_scores_history);")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			dfltVal    sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltVal, &primaryKey); err != nil {
			return nil, err
		}
		cols[strings.ToLower(strings.TrimSpace(name))] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	r.histCols = cols
	r.colsLoaded = true
	return cols, nil
}