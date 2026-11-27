package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/utils/textutil"
)

// ProductRepository پیاده‌سازی SQLite برای قرارداد product.Repository.
type ProductRepository struct {
	db *Database
}

// NewProductRepository نمونه جدید مخزن محصولات را می‌سازد.
func NewProductRepository(db *Database) *ProductRepository {
	return &ProductRepository{db: db}
}

// ImportBatch محصولات را با Prepared Statement درون یک تراکنش اتمیک درج می‌کند.
// قانون پروژه: هیچ محصولی به‌صورت خودکار با محصول دیگر ادغام نمی‌شود.
func (r *ProductRepository) ImportBatch(ctx context.Context, rows []product.ImportRowInput) (product.ImportBatchResult, error) {
	started := time.Now()
	result := product.ImportBatchResult{
		TotalRows: len(rows),
		Warnings:  make([]string, 0),
	}

	if len(rows) == 0 {
		result.DurationMs = time.Since(started).Milliseconds()
		return result, nil
	}

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		catCache := make(map[string]int64)
		existingCats, err := tx.QueryContext(ctx, "SELECT id, slug FROM categories;")
		if err != nil {
			return fmt.Errorf("خطا در بارگذاری دسته‌بندی‌های موجود: %w", err)
		}
		for existingCats.Next() {
			var id int64
			var slug string
			if scanErr := existingCats.Scan(&id, &slug); scanErr != nil {
				_ = existingCats.Close()
				return fmt.Errorf("خطا در خواندن دسته‌بندی: %w", scanErr)
			}
			catCache[slug] = id
		}
		if closeErr := existingCats.Close(); closeErr != nil {
			return closeErr
		}

		insertCatStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO categories (name, slug, source_type, is_confirmed)
			VALUES (?, ?, 'import', 1)
		`)
		if err != nil {
			return fmt.Errorf("خطا در آماده‌سازی دستور درج دسته‌بندی: %w", err)
		}
		defer insertCatStmt.Close()

		insertProdStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO products (
				external_code, name, normalized_name, brand, category_id, description, processing_status
			) VALUES (?, ?, ?, ?, ?, ?, 'pending')
		`)
		if err != nil {
			return fmt.Errorf("خطا در آماده‌سازی دستور درج محصول: %w", err)
		}
		defer insertProdStmt.Close()

		insertSourceStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_sources (
				product_id, source_site, source_url, source_product_id,
				buy_price, sell_price, stock_status, raw_keywords
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return fmt.Errorf("خطا در آماده‌سازی دستور درج منبع محصول: %w", err)
		}
		defer insertSourceStmt.Close()

		for _, row := range rows {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				result.SkippedEmptyNameCount++
				continue
			}

			normName := row.NormalizedName
			if normName == "" {
				normName = textutil.NormalizePersian(name)
			}

			var categoryID sql.NullInt64
			catName := strings.TrimSpace(row.CategoryName)
			if catName != "" {
				slug := textutil.MakeSlug(catName)
				if existingID, ok := catCache[slug]; ok {
					categoryID = sql.NullInt64{Int64: existingID, Valid: true}
				} else {
					res, execErr := insertCatStmt.ExecContext(ctx, catName, slug)
					if execErr != nil {
						return fmt.Errorf("خطا در ایجاد دسته‌بندی %q: %w", catName, execErr)
					}
					newCatID, idErr := res.LastInsertId()
					if idErr != nil {
						return fmt.Errorf("خطا در دریافت شناسه دسته‌بندی: %w", idErr)
					}
					catCache[slug] = newCatID
					categoryID = sql.NullInt64{Int64: newCatID, Valid: true}
					result.CreatedCategoriesCount++
				}
			}

			prodRes, err := insertProdStmt.ExecContext(
				ctx,
				strings.TrimSpace(row.ExternalCode),
				name,
				normName,
				strings.TrimSpace(row.Brand),
				categoryID,
				strings.TrimSpace(row.Description),
			)
			if err != nil {
				return fmt.Errorf("خطا در درج محصول %q: %w", name, err)
			}

			productID, err := prodRes.LastInsertId()
			if err != nil {
				return fmt.Errorf("خطا در دریافت شناسه محصول: %w", err)
			}

			var buyPrice sql.NullInt64
			if row.BuyPrice != nil {
				buyPrice = sql.NullInt64{Int64: *row.BuyPrice, Valid: true}
			}

			var sellPrice sql.NullInt64
			if row.SellPrice != nil {
				sellPrice = sql.NullInt64{Int64: *row.SellPrice, Valid: true}
			}

			stockStatus := strings.TrimSpace(row.StockStatus)
			if stockStatus == "" {
				stockStatus = "unknown"
			}

			if _, err := insertSourceStmt.ExecContext(
				ctx,
				productID,
				strings.TrimSpace(row.SourceSite),
				strings.TrimSpace(row.SourceURL),
				strings.TrimSpace(row.SourceProductID),
				buyPrice,
				sellPrice,
				stockStatus,
				strings.TrimSpace(row.RawKeywords),
			); err != nil {
				return fmt.Errorf("خطا در درج اطلاعات منبع محصول %q: %w", name, err)
			}

			result.ImportedCount++
		}

		return nil
	})

	result.DurationMs = time.Since(started).Milliseconds()
	if err != nil {
		return result, err
	}
	return result, nil
}

const baseProductFilterJoins = `
	FROM products p
	LEFT JOIN categories c ON c.id = p.category_id
	LEFT JOIN product_sources ps ON ps.id = (
		SELECT MIN(s1.id) FROM product_sources s1 WHERE s1.product_id = p.id
	)
	LEFT JOIN product_scores_history psh ON psh.id = (
		SELECT psh2.id
		FROM product_scores_history psh2
		WHERE psh2.product_id = p.id
		ORDER BY psh2.calculated_at DESC, psh2.id DESC
		LIMIT 1
	)
`

const latestCompetitionSubquery = `
	COALESCE((
		SELECT LOWER(kmh.competition)
		FROM product_keywords pk
		INNER JOIN keyword_metrics_history kmh ON kmh.keyword_id = pk.keyword_id
		WHERE pk.product_id = p.id AND pk.is_excluded = 0 AND kmh.competition <> ''
		ORDER BY kmh.fetched_at DESC, kmh.id DESC
		LIMIT 1
	), '')
`

// buildProductWhereClause شرط‌های ترکیبی فیلتر را به‌صورت یکپارچه و امن برای List و ListForExport می‌سازد.
func buildProductWhereClause(query product.ProductListQuery) (string, []any) {
	whereParts := []string{"p.is_merged = 0"}
	args := make([]any, 0, 16)

	if rawSearch := strings.TrimSpace(query.Search); rawSearch != "" {
		likeRaw := "%" + rawSearch + "%"
		likeNorm := "%" + textutil.NormalizePersian(rawSearch) + "%"
		whereParts = append(whereParts, "(p.name LIKE ? OR p.normalized_name LIKE ? OR p.brand LIKE ? OR p.external_code LIKE ?)")
		args = append(args, likeRaw, likeNorm, likeRaw, likeRaw)
	}

	if brand := strings.TrimSpace(query.Brand); brand != "" && brand != "all" {
		if brand == "__empty__" {
			whereParts = append(whereParts, "TRIM(p.brand) = ''")
		} else {
			whereParts = append(whereParts, "LOWER(TRIM(p.brand)) = LOWER(TRIM(?))")
			args = append(args, brand)
		}
	}

	if query.UncategorizedOnly {
		whereParts = append(whereParts, "p.category_id IS NULL")
	} else if query.CategoryID != nil && *query.CategoryID > 0 {
		whereParts = append(whereParts, "p.category_id = ?")
		args = append(args, *query.CategoryID)
	}

	if status := strings.TrimSpace(query.ProcessingStatus); status != "" && status != "all" {
		whereParts = append(whereParts, "p.processing_status = ?")
		args = append(args, status)
	}

	if stock := strings.TrimSpace(query.StockStatus); stock != "" && stock != "all" {
		whereParts = append(whereParts, "COALESCE(ps.stock_status, 'unknown') = ?")
		args = append(args, stock)
	}

	switch strings.TrimSpace(query.PriceFilter) {
	case "with_price":
		whereParts = append(whereParts, "ps.sell_price IS NOT NULL")
	case "without_price":
		whereParts = append(whereParts, "ps.sell_price IS NULL")
	}

	if trend := strings.TrimSpace(query.TrendDirection); trend != "" && trend != "all" {
		if trend == "insufficient_data" {
			whereParts = append(whereParts, "(psh.id IS NULL OR psh.trend_direction = 'insufficient_data')")
		} else {
			whereParts = append(whereParts, "psh.trend_direction = ?")
			args = append(args, trend)
		}
	}

	if comp := strings.ToLower(strings.TrimSpace(query.Competition)); comp != "" && comp != "all" {
		whereParts = append(whereParts, latestCompetitionSubquery+" = ?")
		args = append(args, comp)
	}

	if query.MinDemandScore != nil {
		whereParts = append(whereParts, "psh.demand_score IS NOT NULL AND psh.demand_score >= ?")
		args = append(args, *query.MinDemandScore)
	}
	if query.MaxDemandScore != nil {
		whereParts = append(whereParts, "psh.demand_score IS NOT NULL AND psh.demand_score <= ?")
		args = append(args, *query.MaxDemandScore)
	}

	if query.MinBusinessScore != nil {
		whereParts = append(whereParts, "psh.business_opportunity_score IS NOT NULL AND psh.business_opportunity_score >= ?")
		args = append(args, *query.MinBusinessScore)
	}
	if query.MaxBusinessScore != nil {
		whereParts = append(whereParts, "psh.business_opportunity_score IS NOT NULL AND psh.business_opportunity_score <= ?")
		args = append(args, *query.MaxBusinessScore)
	}

	if query.MinConfidence != nil {
		whereParts = append(whereParts, "psh.id IS NOT NULL AND psh.data_confidence_score >= ?")
		args = append(args, *query.MinConfidence)
	}
	if query.MaxConfidence != nil {
		whereParts = append(whereParts, "psh.id IS NOT NULL AND psh.data_confidence_score <= ?")
		args = append(args, *query.MaxConfidence)
	}

	if query.MinSearchVolume != nil {
		whereParts = append(whereParts, "psh.avg_monthly_searches IS NOT NULL AND psh.avg_monthly_searches >= ?")
		args = append(args, *query.MinSearchVolume)
	}
	if query.MaxSearchVolume != nil {
		whereParts = append(whereParts, "psh.avg_monthly_searches IS NOT NULL AND psh.avg_monthly_searches <= ?")
		args = append(args, *query.MaxSearchVolume)
	}

	if query.MinQoQGrowth != nil {
		whereParts = append(whereParts, "psh.qoq_growth_pct IS NOT NULL AND psh.qoq_growth_pct >= ?")
		args = append(args, *query.MinQoQGrowth)
	}
	if query.MaxQoQGrowth != nil {
		whereParts = append(whereParts, "psh.qoq_growth_pct IS NOT NULL AND psh.qoq_growth_pct <= ?")
		args = append(args, *query.MaxQoQGrowth)
	}

	if query.MinYoYGrowth != nil {
		whereParts = append(whereParts, "psh.yoy_growth_pct IS NOT NULL AND psh.yoy_growth_pct >= ?")
		args = append(args, *query.MinYoYGrowth)
	}
	if query.MaxYoYGrowth != nil {
		whereParts = append(whereParts, "psh.yoy_growth_pct IS NOT NULL AND psh.yoy_growth_pct <= ?")
		args = append(args, *query.MaxYoYGrowth)
	}

	if query.OnlyIncompleteData {
		whereParts = append(whereParts, "(psh.id IS NULL OR psh.data_confidence_score < 60 OR psh.demand_score IS NULL OR psh.trend_direction = 'insufficient_data')")
	}

	if query.OnlyWithErrors {
		whereParts = append(whereParts, "(p.processing_status = 'failed' OR EXISTS (SELECT 1 FROM error_records er WHERE er.product_id = p.id AND er.status IN ('open', 'retrying')))")
	}

	return "WHERE " + strings.Join(whereParts, " AND "), args
}

// buildProductOrderBy با Whitelist کامل، عبارت مرتب‌سازی امن (با NULLS LAST) را می‌سازد.
func buildProductOrderBy(sortBy string, sortDir string) string {
	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortDir), "asc") {
		dir = "ASC"
	}

	switch strings.TrimSpace(sortBy) {
	case "name":
		return fmt.Sprintf("ORDER BY p.normalized_name %s, p.id DESC", dir)
	case "brand":
		return fmt.Sprintf("ORDER BY CASE WHEN TRIM(p.brand) = '' THEN 1 ELSE 0 END ASC, p.brand %s, p.id DESC", dir)
	case "sell_price":
		return fmt.Sprintf("ORDER BY CASE WHEN ps.sell_price IS NULL THEN 1 ELSE 0 END ASC, ps.sell_price %s, p.id DESC", dir)
	case "demand_score":
		return fmt.Sprintf("ORDER BY CASE WHEN psh.demand_score IS NULL THEN 1 ELSE 0 END ASC, psh.demand_score %s, p.id DESC", dir)
	case "business_score":
		return fmt.Sprintf("ORDER BY CASE WHEN psh.business_opportunity_score IS NULL THEN 1 ELSE 0 END ASC, psh.business_opportunity_score %s, p.id DESC", dir)
	case "data_confidence":
		return fmt.Sprintf("ORDER BY CASE WHEN psh.id IS NULL THEN 1 ELSE 0 END ASC, psh.data_confidence_score %s, p.id DESC", dir)
	case "search_volume":
		return fmt.Sprintf("ORDER BY CASE WHEN psh.avg_monthly_searches IS NULL THEN 1 ELSE 0 END ASC, psh.avg_monthly_searches %s, p.id DESC", dir)
	case "qoq_growth":
		return fmt.Sprintf("ORDER BY CASE WHEN psh.qoq_growth_pct IS NULL THEN 1 ELSE 0 END ASC, psh.qoq_growth_pct %s, p.id DESC", dir)
	case "yoy_growth":
		return fmt.Sprintf("ORDER BY CASE WHEN psh.yoy_growth_pct IS NULL THEN 1 ELSE 0 END ASC, psh.yoy_growth_pct %s, p.id DESC", dir)
	case "first_imported_at":
		return fmt.Sprintf("ORDER BY p.first_imported_at %s, p.id DESC", dir)
	default:
		return fmt.Sprintf("ORDER BY p.id %s", dir)
	}
}

// List محصولات فعال را با فیلترهای ترکیبی پیشرفته، مرتب‌سازی و صفحه‌بندی سمت دیتابیس برمی‌گرداند.
func (r *ProductRepository) List(ctx context.Context, query product.ProductListQuery) (product.ProductListResult, error) {
	page := query.Page
	if page < 1 {
		page = 1
	}

	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	whereClause, args := buildProductWhereClause(query)
	orderByClause := buildProductOrderBy(query.SortBy, query.SortDir)

	var total int64
	countSQL := "SELECT COUNT(*) " + baseProductFilterJoins + " " + whereClause
	if err := r.db.DB().QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return product.ProductListResult{}, fmt.Errorf("خطا در شمارش محصولات فیلترشده: %w", err)
	}

	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages == 0 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	offset := (page - 1) * pageSize

	listSQL := `
		SELECT
			p.id,
			p.external_code,
			p.name,
			p.brand,
			p.category_id,
			COALESCE(c.name, '') AS category_name,
			p.processing_status,
			ps.buy_price,
			ps.sell_price,
			COALESCE(ps.stock_status, 'unknown') AS stock_status,
			COALESCE(ps.source_site, '') AS source_site,
			(SELECT COUNT(*) FROM product_sources s2 WHERE s2.product_id = p.id) AS sources_count,
			psh.demand_score,
			psh.business_opportunity_score,
			CASE WHEN psh.id IS NOT NULL THEN psh.data_confidence_score ELSE NULL END AS data_confidence_score,
			psh.avg_monthly_searches,
			psh.qoq_growth_pct,
			psh.yoy_growth_pct,
			COALESCE(psh.trend_direction, 'insufficient_data') AS trend_direction,
			COALESCE(psh.seasonality_status, 'unknown') AS seasonality_status,
			COALESCE(psh.peak_month, '') AS peak_month,
			` + latestCompetitionSubquery + ` AS competition,
			CASE WHEN (
				p.processing_status = 'failed' OR
				EXISTS (SELECT 1 FROM error_records er WHERE er.product_id = p.id AND er.status IN ('open', 'retrying'))
			) THEN 1 ELSE 0 END AS has_open_errors,
			p.first_imported_at,
			COALESCE(p.last_processed_at, '') AS last_processed_at
		` + baseProductFilterJoins + `
		` + whereClause + `
		` + orderByClause + `
		LIMIT ? OFFSET ?;
	`

	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := r.db.DB().QueryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return product.ProductListResult{}, fmt.Errorf("خطا در خواندن لیست پیشرفته محصولات: %w", err)
	}
	defer rows.Close()

	items := make([]product.ProductListItem, 0, pageSize)
	for rows.Next() {
		var (
			item          product.ProductListItem
			catID         sql.NullInt64
			buyPrice      sql.NullInt64
			sellPrice     sql.NullInt64
			demandScore   sql.NullFloat64
			businessScore sql.NullFloat64
			confidence    sql.NullFloat64
			searchVol     sql.NullInt64
			qoqGrowth     sql.NullFloat64
			yoyGrowth     sql.NullFloat64
			hasErrorsInt  int
			statusStr     string
		)
		if err := rows.Scan(
			&item.ID,
			&item.ExternalCode,
			&item.Name,
			&item.Brand,
			&catID,
			&item.CategoryName,
			&statusStr,
			&buyPrice,
			&sellPrice,
			&item.StockStatus,
			&item.SourceSite,
			&item.SourcesCount,
			&demandScore,
			&businessScore,
			&confidence,
			&searchVol,
			&qoqGrowth,
			&yoyGrowth,
			&item.TrendDirection,
			&item.SeasonalityStatus,
			&item.PeakMonth,
			&item.Competition,
			&hasErrorsInt,
			&item.FirstImportedAt,
			&item.LastProcessedAt,
		); err != nil {
			return product.ProductListResult{}, fmt.Errorf("خطا در خواندن ردیف محصول: %w", err)
		}

		item.ProcessingStatus = common.ProcessingStatus(statusStr)
		item.HasOpenErrors = hasErrorsInt == 1
		if catID.Valid {
			v := catID.Int64
			item.CategoryID = &v
		}
		if buyPrice.Valid {
			v := buyPrice.Int64
			item.BuyPrice = &v
		}
		if sellPrice.Valid {
			v := sellPrice.Int64
			item.SellPrice = &v
		}
		if demandScore.Valid {
			v := demandScore.Float64
			item.DemandScore = &v
		}
		if businessScore.Valid {
			v := businessScore.Float64
			item.BusinessOpportunityScore = &v
		}
		if confidence.Valid {
			v := confidence.Float64
			item.DataConfidenceScore = &v
		}
		if searchVol.Valid {
			v := searchVol.Int64
			item.AvgMonthlySearches = &v
		}
		if qoqGrowth.Valid {
			v := qoqGrowth.Float64
			item.QoQGrowthPct = &v
		}
		if yoyGrowth.Valid {
			v := yoyGrowth.Float64
			item.YoYGrowthPct = &v
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return product.ProductListResult{}, err
	}

	return product.ProductListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// ListForExport دقیقاً تمام محصولات منطبق با فیلترهای فعال را بدون محدودیت صفحه برای Export برمی‌گرداند.
func (r *ProductRepository) ListForExport(ctx context.Context, query product.ProductListQuery) ([]product.ExportRow, error) {
	whereClause, args := buildProductWhereClause(query)
	orderByClause := buildProductOrderBy(query.SortBy, query.SortDir)

	exportSQL := `
		SELECT
			p.id,
			p.external_code,
			p.name,
			p.brand,
			COALESCE(c.name, '') AS category_name,
			p.description,
			ps.buy_price,
			ps.sell_price,
			COALESCE(ps.stock_status, 'unknown') AS stock_status,
			COALESCE(ps.source_site, '') AS source_site,
			COALESCE(ps.source_url, '') AS source_url,
			(SELECT COUNT(*) FROM product_sources s2 WHERE s2.product_id = p.id) AS sources_count,
			p.processing_status,
			p.first_imported_at,
			COALESCE(p.last_processed_at, '') AS last_processed_at,
			psh.demand_score,
			psh.business_opportunity_score,
			CASE WHEN psh.id IS NOT NULL THEN psh.data_confidence_score ELSE NULL END AS data_confidence_score,
			psh.avg_monthly_searches,
			psh.qoq_growth_pct,
			psh.yoy_growth_pct,
			COALESCE(psh.trend_direction, 'insufficient_data') AS trend_direction,
			COALESCE(psh.seasonality_status, 'unknown') AS seasonality_status,
			COALESCE(psh.peak_month, '') AS peak_month,
			` + latestCompetitionSubquery + ` AS competition,
			COALESCE(sv.version_tag, '') AS scoring_version
		` + baseProductFilterJoins + `
		LEFT JOIN scoring_versions sv ON sv.id = psh.scoring_version_id
		` + whereClause + `
		` + orderByClause + `;
	`

	rows, err := r.db.DB().QueryContext(ctx, exportSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن داده‌های خروجی فیلترشده: %w", err)
	}
	defer rows.Close()

	result := make([]product.ExportRow, 0, 256)
	for rows.Next() {
		var (
			row           product.ExportRow
			buyPrice      sql.NullInt64
			sellPrice     sql.NullInt64
			demandScore   sql.NullFloat64
			businessScore sql.NullFloat64
			confidence    sql.NullFloat64
			searchVol     sql.NullInt64
			qoqGrowth     sql.NullFloat64
			yoyGrowth     sql.NullFloat64
		)
		if err := rows.Scan(
			&row.ID,
			&row.ExternalCode,
			&row.Name,
			&row.Brand,
			&row.CategoryName,
			&row.Description,
			&buyPrice,
			&sellPrice,
			&row.StockStatus,
			&row.SourceSite,
			&row.SourceURL,
			&row.SourcesCount,
			&row.ProcessingStatus,
			&row.FirstImportedAt,
			&row.LastProcessedAt,
			&demandScore,
			&businessScore,
			&confidence,
			&searchVol,
			&qoqGrowth,
			&yoyGrowth,
			&row.TrendDirection,
			&row.SeasonalityStatus,
			&row.PeakMonth,
			&row.Competition,
			&row.ScoringVersion,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف خروجی: %w", err)
		}

		if buyPrice.Valid {
			v := buyPrice.Int64
			row.BuyPrice = &v
		}
		if sellPrice.Valid {
			v := sellPrice.Int64
			row.SellPrice = &v
		}
		if demandScore.Valid {
			v := demandScore.Float64
			row.DemandScore = &v
		}
		if businessScore.Valid {
			v := businessScore.Float64
			row.BusinessOpportunityScore = &v
		}
		if confidence.Valid {
			v := confidence.Float64
			row.DataConfidenceScore = &v
		}
		if searchVol.Valid {
			v := searchVol.Int64
			row.AvgMonthlySearches = &v
		}
		if qoqGrowth.Valid {
			v := qoqGrowth.Float64
			row.QoQGrowthPct = &v
		}
		if yoyGrowth.Valid {
			v := yoyGrowth.Float64
			row.YoYGrowthPct = &v
		}

		result = append(result, row)
	}

	return result, rows.Err()
}

// GetFilterOptions فهرست واقعی برندها، دسته‌بندی‌ها و سایت‌های منبع موجود در دیتابیس را برمی‌گرداند.
func (r *ProductRepository) GetFilterOptions(ctx context.Context) (product.FilterOptions, error) {
	opts := product.FilterOptions{
		Brands:      make([]string, 0),
		Categories:  make([]product.CategoryWithCount, 0),
		SourceSites: make([]string, 0),
	}

	brandRows, err := r.db.DB().QueryContext(ctx, `
		SELECT DISTINCT TRIM(brand) AS b
		FROM products
		WHERE is_merged = 0 AND TRIM(brand) <> ''
		ORDER BY b COLLATE NOCASE ASC;
	`)
	if err != nil {
		return opts, fmt.Errorf("خطا در دریافت لیست برندها: %w", err)
	}
	for brandRows.Next() {
		var b string
		if scanErr := brandRows.Scan(&b); scanErr != nil {
			_ = brandRows.Close()
			return opts, scanErr
		}
		opts.Brands = append(opts.Brands, b)
	}
	if closeErr := brandRows.Close(); closeErr != nil {
		return opts, closeErr
	}

	siteRows, err := r.db.DB().QueryContext(ctx, `
		SELECT DISTINCT TRIM(ps.source_site) AS s
		FROM product_sources ps
		INNER JOIN products p ON p.id = ps.product_id AND p.is_merged = 0
		WHERE TRIM(ps.source_site) <> ''
		ORDER BY s COLLATE NOCASE ASC;
	`)
	if err != nil {
		return opts, fmt.Errorf("خطا در دریافت لیست سایت‌های منبع: %w", err)
	}
	for siteRows.Next() {
		var s string
		if scanErr := siteRows.Scan(&s); scanErr != nil {
			_ = siteRows.Close()
			return opts, scanErr
		}
		opts.SourceSites = append(opts.SourceSites, s)
	}
	if closeErr := siteRows.Close(); closeErr != nil {
		return opts, closeErr
	}

	catRepo := NewCategoryRepository(r.db)
	cats, err := catRepo.ListWithCounts(ctx)
	if err != nil {
		return opts, err
	}
	opts.Categories = cats

	return opts, nil
}

// GetByID جزئیات کامل یک محصول به همراه تمامی منابع ثبت‌شده آن را برمی‌گرداند.
func (r *ProductRepository) GetByID(ctx context.Context, id int64) (*product.ProductDetail, error) {
	const prodSQL = `
		SELECT
			p.id, p.external_code, p.name, p.normalized_name, p.brand,
			p.category_id, p.suggested_category_id, p.description, p.processing_status,
			p.is_merged, p.merged_into_id, p.first_imported_at, p.last_processed_at,
			p.created_at, p.updated_at, COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.id = ?
	`

	var (
		p              product.Product
		catName        string
		catID          sql.NullInt64
		suggestedCatID sql.NullInt64
		mergedIntoID   sql.NullInt64
		isMergedInt    int
		statusStr      string
		firstImported  string
		lastProcessed  sql.NullString
		createdAtStr   string
		updatedAtStr   string
	)

	err := r.db.DB().QueryRowContext(ctx, prodSQL, id).Scan(
		&p.ID,
		&p.ExternalCode,
		&p.Name,
		&p.NormalizedName,
		&p.Brand,
		&catID,
		&suggestedCatID,
		&p.Description,
		&statusStr,
		&isMergedInt,
		&mergedIntoID,
		&firstImported,
		&lastProcessed,
		&createdAtStr,
		&updatedAtStr,
		&catName,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("محصولی با شناسه %d یافت نشد", id)
		}
		return nil, fmt.Errorf("خطا در خواندن جزئیات محصول: %w", err)
	}

	p.ProcessingStatus = common.ProcessingStatus(statusStr)
	p.IsMerged = isMergedInt == 1
	if catID.Valid {
		v := catID.Int64
		p.CategoryID = &v
	}
	if suggestedCatID.Valid {
		v := suggestedCatID.Int64
		p.SuggestedCategoryID = &v
	}
	if mergedIntoID.Valid {
		v := mergedIntoID.Int64
		p.MergedIntoID = &v
	}

	p.FirstImportedAt = parseSQLiteTime(firstImported)
	p.CreatedAt = parseSQLiteTime(createdAtStr)
	p.UpdatedAt = parseSQLiteTime(updatedAtStr)
	if lastProcessed.Valid && lastProcessed.String != "" {
		t := parseSQLiteTime(lastProcessed.String)
		p.LastProcessedAt = &t
	}

	sourceRows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, product_id, source_site, source_url, source_product_id,
			buy_price, sell_price, stock_status, raw_keywords, created_at, updated_at
		FROM product_sources
		WHERE product_id = ?
		ORDER BY id ASC
	`, id)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن منابع محصول: %w", err)
	}
	defer sourceRows.Close()

	sources := make([]product.ProductSource, 0)
	for sourceRows.Next() {
		var (
			s          product.ProductSource
			buyPrice   sql.NullInt64
			sellPrice  sql.NullInt64
			createdStr string
			updatedStr string
		)
		if err := sourceRows.Scan(
			&s.ID,
			&s.ProductID,
			&s.SourceSite,
			&s.SourceURL,
			&s.SourceProductID,
			&buyPrice,
			&sellPrice,
			&s.StockStatus,
			&s.RawKeywords,
			&createdStr,
			&updatedStr,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف منبع: %w", err)
		}

		if buyPrice.Valid {
			v := buyPrice.Int64
			s.BuyPrice = &v
		}
		if sellPrice.Valid {
			v := sellPrice.Int64
			s.SellPrice = &v
		}
		s.CreatedAt = parseSQLiteTime(createdStr)
		s.UpdatedAt = parseSQLiteTime(updatedStr)
		sources = append(sources, s)
	}

	if err := sourceRows.Err(); err != nil {
		return nil, err
	}

	return &product.ProductDetail{
		Product:      p,
		CategoryName: catName,
		Sources:      sources,
	}, nil
}

// CountActive تعداد کل محصولات غیرمدغم موجود در بانک را برمی‌گرداند.
func (r *ProductRepository) CountActive(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE is_merged = 0;").Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

func parseSQLiteTime(raw string) time.Time {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed
		}
	}
	return time.Time{}
}