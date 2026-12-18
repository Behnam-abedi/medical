package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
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
	return r.ImportBatchWithMeta(ctx, product.ImportBatchMeta{}, rows)
}

// ImportBatchWithMeta محصولات را همراه با ثبت رکورد بسته ورود (برای پیگیری و امکان حذف مستقل فایل واردشده) درج می‌کند.
func (r *ProductRepository) ImportBatchWithMeta(ctx context.Context, meta product.ImportBatchMeta, rows []product.ImportRowInput) (product.ImportBatchResult, error) {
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
		var batchIDNull sql.NullInt64
		fileName := strings.TrimSpace(meta.FileName)
		if fileName != "" {
			batchRes, batchErr := tx.ExecContext(ctx, `
				INSERT INTO import_batches (file_name, sheet_name, default_source_site, total_rows)
				VALUES (?, ?, ?, ?)
			`, fileName, strings.TrimSpace(meta.SheetName), strings.TrimSpace(meta.DefaultSourceSite), len(rows))
			if batchErr != nil {
				return fmt.Errorf("خطا در ثبت بسته ورود فایل: %w", batchErr)
			}
			bid, idErr := batchRes.LastInsertId()
			if idErr != nil {
				return fmt.Errorf("خطا در دریافت شناسه بسته ورود: %w", idErr)
			}
			batchIDNull = sql.NullInt64{Int64: bid, Valid: true}
		}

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
			INSERT INTO categories (name, slug, source_type, status, is_confirmed, import_batch_id)
			VALUES (?, ?, 'import', 'confirmed', 1, ?)
		`)
		if err != nil {
			return fmt.Errorf("خطا در آماده‌سازی دستور درج دسته‌بندی: %w", err)
		}
		defer insertCatStmt.Close()

		insertProdStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO products (
				external_code, name, normalized_name, brand, category_id, raw_import_category, description, processing_status, import_batch_id
			) VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?)
		`)
		if err != nil {
			return fmt.Errorf("خطا در آماده‌سازی دستور درج محصول: %w", err)
		}
		defer insertProdStmt.Close()

		insertProdCatStmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO product_categories (product_id, category_id, is_primary, source_type)
			VALUES (?, ?, 1, 'import')
		`)
		if err != nil {
			return fmt.Errorf("خطا در آماده‌سازی دستور درج اتصال دسته‌بندی محصول: %w", err)
		}
		defer insertProdCatStmt.Close()

		insertSourceStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_sources (
				product_id, original_product_id, source_site, source_url, source_product_id,
				buy_price, sell_price, stock_status, raw_keywords
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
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
			if catName != "" && !meta.SkipAutoCreateCategories {
				slug := textutil.MakeSlug(catName)
				if existingID, ok := catCache[slug]; ok {
					categoryID = sql.NullInt64{Int64: existingID, Valid: true}
				} else {
					res, execErr := insertCatStmt.ExecContext(ctx, catName, slug, batchIDNull)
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
				catName,
				strings.TrimSpace(row.Description),
				batchIDNull,
			)
			if err != nil {
				return fmt.Errorf("خطا در درج محصول %q: %w", name, err)
			}

			productID, err := prodRes.LastInsertId()
			if err != nil {
				return fmt.Errorf("خطا در دریافت شناسه محصول: %w", err)
			}

			if categoryID.Valid {
				if _, linkErr := insertProdCatStmt.ExecContext(ctx, productID, categoryID.Int64); linkErr != nil {
					return fmt.Errorf("خطا در ثبت اتصال دسته‌بندی محصول %q: %w", name, linkErr)
				}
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

		if batchIDNull.Valid {
			if result.ImportedCount == 0 {
				if _, delErr := tx.ExecContext(ctx, "DELETE FROM import_batches WHERE id = ?;", batchIDNull.Int64); delErr != nil {
					return fmt.Errorf("خطا در پاک‌سازی بسته ورود خالی: %w", delErr)
				}
			} else {
				if _, updErr := tx.ExecContext(ctx, `
					UPDATE import_batches
					SET imported_count = ?,
					    skipped_empty_name_count = ?,
					    created_categories_count = ?
					WHERE id = ?;
				`, result.ImportedCount, result.SkippedEmptyNameCount, result.CreatedCategoriesCount, batchIDNull.Int64); updErr != nil {
					return fmt.Errorf("خطا در به‌روزرسانی آمار بسته ورود: %w", updErr)
				}
				bid := batchIDNull.Int64
				result.ImportBatchID = &bid
			}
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
	LEFT JOIN product_score_details psd ON psd.score_history_id = psh.id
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

	if query.ImportBatchID != nil && *query.ImportBatchID > 0 {
		whereParts = append(whereParts, "p.import_batch_id = ?")
		args = append(args, *query.ImportBatchID)
	}

	appendAdvancedProductFilterSQL(query.ToAdvancedFilter(), &whereParts, &args, advancedFilterSQLOptions{
		CompetitionExprSQL: latestCompetitionSubquery,
	})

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

// buildMinimalProductCountJoins فقط JOINهایی را برای کوئری COUNT(*) اضافه می‌کند که در شرط WHERE واقعاً ارجاع شده‌اند.
// از آنجا که تمام JOINهای baseProductFilterJoins از نوع ۱-به-۱ و LEFT JOIN هستند، حذف JOINهای بلااستفاده روی تعداد کل تأثیری ندارد
// ولی زمان شمارش کاتالوگ ۲۳٬۰۰۰ محصولی را از چند ثانیه به چند میلی‌ثانیه کاهش می‌دهد.
func buildMinimalProductCountJoins(whereClause string) string {
	var b strings.Builder
	b.WriteString("FROM products p\n")
	if strings.Contains(whereClause, "c.") {
		b.WriteString("LEFT JOIN categories c ON c.id = p.category_id\n")
	}
	if strings.Contains(whereClause, "ps.") {
		b.WriteString(`LEFT JOIN product_sources ps ON ps.id = (
			SELECT MIN(s1.id) FROM product_sources s1 WHERE s1.product_id = p.id
		)` + "\n")
	}
	if strings.Contains(whereClause, "psh.") || strings.Contains(whereClause, "psd.") {
		b.WriteString(`LEFT JOIN product_scores_history psh ON psh.id = (
			SELECT psh2.id
			FROM product_scores_history psh2
			WHERE psh2.product_id = p.id
			ORDER BY psh2.calculated_at DESC, psh2.id DESC
			LIMIT 1
		)` + "\n")
	}
	if strings.Contains(whereClause, "psd.") {
		b.WriteString("LEFT JOIN product_score_details psd ON psd.score_history_id = psh.id\n")
	}
	return b.String()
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
	countSQL := "SELECT COUNT(*) " + buildMinimalProductCountJoins(whereClause) + " " + whereClause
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

// GetByID جزئیات کامل یک محصول به همراه تمامی منابع ثبت‌شده، وضعیت بررسی و سوابق ادغام آن را برمی‌گرداند.
func (r *ProductRepository) GetByID(ctx context.Context, id int64) (*product.ProductDetail, error) {
	const prodSQL = `
		SELECT
			p.id, p.external_code, p.name, p.normalized_name, p.brand, p.brand_id,
			p.category_id, p.suggested_category_id, COALESCE(p.raw_import_category, ''),
			p.description, p.processing_status,
			p.is_merged, p.merged_into_id, p.import_batch_id,
			COALESCE(p.ai_cat_brand_status, 'unreviewed'), p.ai_cat_brand_confidence,
			COALESCE(p.ai_cat_brand_note, ''), p.ai_cat_brand_reviewed_at,
			p.first_imported_at, p.last_processed_at,
			p.created_at, p.updated_at, COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.id = ?
	`

	p, catName, err := scanProductRow(r.db.DB().QueryRowContext(ctx, prodSQL, id))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("محصولی با شناسه %d یافت نشد", id)
		}
		return nil, fmt.Errorf("خطا در خواندن جزئیات محصول: %w", err)
	}

	categories, err := NewCategoryRepository(r.db).ListCategoriesForProduct(ctx, id)
	if err != nil {
		return nil, err
	}

	sources, err := r.listProductSourcesByProductID(ctx, id)
	if err != nil {
		return nil, err
	}

	sourcesByID := make(map[int64]product.ProductSource, len(sources))
	sourcesByOrigID := make(map[int64][]product.ProductSource)
	for _, s := range sources {
		sourcesByID[s.ID] = s
		if s.OriginalProductID != nil && *s.OriginalProductID > 0 {
			sourcesByOrigID[*s.OriginalProductID] = append(sourcesByOrigID[*s.OriginalProductID], s)
		}
	}

	mergedFrom, err := r.listMergedSourceProducts(ctx, id, sourcesByID, sourcesByOrigID)
	if err != nil {
		return nil, err
	}

	var mergedInto *product.ProductBrief
	if p.IsMerged && p.MergedIntoID != nil && *p.MergedIntoID > 0 {
		var (
			brief product.ProductBrief
			cID   sql.NullInt64
		)
		if mErr := r.db.DB().QueryRowContext(ctx, `
			SELECT p.id, p.name, p.brand, p.category_id, COALESCE(c.name, '')
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			WHERE p.id = ?
		`, *p.MergedIntoID).Scan(&brief.ID, &brief.Name, &brief.Brand, &cID, &brief.CategoryName); mErr == nil {
			if cID.Valid {
				v := cID.Int64
				brief.CategoryID = &v
			}
			mergedInto = &brief
		}
	}

	return &product.ProductDetail{
		Product:           p,
		CategoryName:      catName,
		Categories:        categories,
		Sources:           sources,
		MergeCount:        len(mergedFrom),
		MergedFrom:        mergedFrom,
		MergedIntoProduct: mergedInto,
	}, nil
}

func scanProductRow(scanner rowScanner) (product.Product, string, error) {
	var (
		p               product.Product
		catName         string
		brandID         sql.NullInt64
		catID           sql.NullInt64
		suggestedCatID  sql.NullInt64
		mergedIntoID    sql.NullInt64
		importBatchID   sql.NullInt64
		aiCatConf       sql.NullFloat64
		aiCatReviewedAt sql.NullString
		isMergedInt     int
		statusStr       string
		firstImported   string
		lastProcessed   sql.NullString
		createdAtStr    string
		updatedAtStr    string
	)

	err := scanner.Scan(
		&p.ID,
		&p.ExternalCode,
		&p.Name,
		&p.NormalizedName,
		&p.Brand,
		&brandID,
		&catID,
		&suggestedCatID,
		&p.RawImportCategory,
		&p.Description,
		&statusStr,
		&isMergedInt,
		&mergedIntoID,
		&importBatchID,
		&p.AICatBrandStatus,
		&aiCatConf,
		&p.AICatBrandNote,
		&aiCatReviewedAt,
		&firstImported,
		&lastProcessed,
		&createdAtStr,
		&updatedAtStr,
		&catName,
	)
	if err != nil {
		return product.Product{}, "", err
	}

	p.ProcessingStatus = common.ProcessingStatus(statusStr)
	p.IsMerged = isMergedInt == 1
	if strings.TrimSpace(p.AICatBrandStatus) == "" {
		p.AICatBrandStatus = "unreviewed"
	}
	if brandID.Valid {
		v := brandID.Int64
		p.BrandID = &v
	}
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
	if importBatchID.Valid {
		v := importBatchID.Int64
		p.ImportBatchID = &v
	}
	if aiCatConf.Valid {
		v := aiCatConf.Float64
		p.AICatBrandConfidence = &v
	}
	if aiCatReviewedAt.Valid && aiCatReviewedAt.String != "" {
		t := parseSQLiteTime(aiCatReviewedAt.String)
		p.AICatBrandReviewedAt = &t
	}
	p.FirstImportedAt = parseSQLiteTime(firstImported)
	p.CreatedAt = parseSQLiteTime(createdAtStr)
	p.UpdatedAt = parseSQLiteTime(updatedAtStr)
	if lastProcessed.Valid && lastProcessed.String != "" {
		t := parseSQLiteTime(lastProcessed.String)
		p.LastProcessedAt = &t
	}
	return p, catName, nil
}

func (r *ProductRepository) listProductSourcesByProductID(ctx context.Context, productID int64) ([]product.ProductSource, error) {
	sourceRows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, product_id, original_product_id, source_site, source_url, source_product_id,
			buy_price, sell_price, stock_status, raw_keywords, created_at, updated_at
		FROM product_sources
		WHERE product_id = ?
		ORDER BY id ASC
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن منابع محصول: %w", err)
	}
	defer sourceRows.Close()

	sources := make([]product.ProductSource, 0)
	for sourceRows.Next() {
		var (
			s          product.ProductSource
			origProdID sql.NullInt64
			buyPrice   sql.NullInt64
			sellPrice  sql.NullInt64
			createdStr string
			updatedStr string
		)
		if err := sourceRows.Scan(
			&s.ID,
			&s.ProductID,
			&origProdID,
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

		if origProdID.Valid {
			v := origProdID.Int64
			s.OriginalProductID = &v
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
	return sources, sourceRows.Err()
}

func (r *ProductRepository) listMergedSourceProducts(
	ctx context.Context,
	primaryID int64,
	primarySourcesByID map[int64]product.ProductSource,
	primarySourcesByOrigID map[int64][]product.ProductSource,
) ([]product.MergedSourceProduct, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			p.id, p.external_code, p.name, p.normalized_name, p.brand, p.brand_id,
			p.category_id, p.suggested_category_id, COALESCE(p.raw_import_category, ''),
			p.description, p.processing_status,
			p.is_merged, p.merged_into_id, p.import_batch_id,
			COALESCE(p.ai_cat_brand_status, 'unreviewed'), p.ai_cat_brand_confidence,
			COALESCE(p.ai_cat_brand_note, ''), p.ai_cat_brand_reviewed_at,
			p.first_imported_at, p.last_processed_at,
			p.created_at, p.updated_at, COALESCE(c.name, ''),
			h.id, h.merged_at, COALESCE(h.note, ''), COALESCE(h.snapshot_json, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN product_merge_history h ON h.id = (
			SELECT h2.id
			FROM product_merge_history h2
			WHERE h2.primary_product_id = ?
			  AND h2.merged_product_id = p.id
			  AND h2.reverted_at IS NULL
			ORDER BY h2.id DESC
			LIMIT 1
		)
		WHERE p.merged_into_id = ? AND p.is_merged = 1
		ORDER BY COALESCE(h.merged_at, p.updated_at) DESC, p.id ASC
	`, primaryID, primaryID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن محصولات اولیه ادغام‌شده: %w", err)
	}
	defer rows.Close()

	out := make([]product.MergedSourceProduct, 0)
	for rows.Next() {
		var (
			p               product.Product
			catName         string
			brandID         sql.NullInt64
			catID           sql.NullInt64
			suggestedCatID  sql.NullInt64
			mergedIntoID    sql.NullInt64
			importBatchID   sql.NullInt64
			aiCatConf       sql.NullFloat64
			aiCatReviewedAt sql.NullString
			isMergedInt     int
			statusStr       string
			firstImported   string
			lastProcessed   sql.NullString
			createdAtStr    string
			updatedAtStr    string
			histID          sql.NullInt64
			mergedAtStr     sql.NullString
			mergeNote       string
			snapshotJSON    string
		)
		if scanErr := rows.Scan(
			&p.ID,
			&p.ExternalCode,
			&p.Name,
			&p.NormalizedName,
			&p.Brand,
			&brandID,
			&catID,
			&suggestedCatID,
			&p.RawImportCategory,
			&p.Description,
			&statusStr,
			&isMergedInt,
			&mergedIntoID,
			&importBatchID,
			&p.AICatBrandStatus,
			&aiCatConf,
			&p.AICatBrandNote,
			&aiCatReviewedAt,
			&firstImported,
			&lastProcessed,
			&createdAtStr,
			&updatedAtStr,
			&catName,
			&histID,
			&mergedAtStr,
			&mergeNote,
			&snapshotJSON,
		); scanErr != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف محصول ادغام‌شده: %w", scanErr)
		}

		p.ProcessingStatus = common.ProcessingStatus(statusStr)
		p.IsMerged = isMergedInt == 1
		if strings.TrimSpace(p.AICatBrandStatus) == "" {
			p.AICatBrandStatus = "unreviewed"
		}
		if brandID.Valid {
			v := brandID.Int64
			p.BrandID = &v
		}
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
		if importBatchID.Valid {
			v := importBatchID.Int64
			p.ImportBatchID = &v
		}
		if aiCatConf.Valid {
			v := aiCatConf.Float64
			p.AICatBrandConfidence = &v
		}
		if aiCatReviewedAt.Valid && aiCatReviewedAt.String != "" {
			t := parseSQLiteTime(aiCatReviewedAt.String)
			p.AICatBrandReviewedAt = &t
		}
		p.FirstImportedAt = parseSQLiteTime(firstImported)
		p.CreatedAt = parseSQLiteTime(createdAtStr)
		p.UpdatedAt = parseSQLiteTime(updatedAtStr)
		if lastProcessed.Valid && lastProcessed.String != "" {
			t := parseSQLiteTime(lastProcessed.String)
			p.LastProcessedAt = &t
		}

		item := product.MergedSourceProduct{
			Product:      p,
			CategoryName: catName,
			MergeNote:    mergeNote,
			Sources:      make([]product.ProductSource, 0),
		}
		if histID.Valid {
			v := histID.Int64
			item.HistoryID = &v
		}
		if mergedAtStr.Valid && mergedAtStr.String != "" {
			v := mergedAtStr.String
			item.MergedAt = &v
		}

		// تطبیق منابع متعلق به این محصول اولیه از طریق original_product_id و fallback اسنپ‌شات ادغام
		seenSrc := make(map[int64]struct{})
		for _, src := range primarySourcesByOrigID[p.ID] {
			seenSrc[src.ID] = struct{}{}
			item.Sources = append(item.Sources, src)
		}
		if strings.TrimSpace(snapshotJSON) != "" {
			var snap product.MergeSnapshot
			if json.Unmarshal([]byte(snapshotJSON), &snap) == nil {
				for _, sid := range snap.MovedSourceIDs {
					if _, dup := seenSrc[sid]; dup {
						continue
					}
					if src, ok := primarySourcesByID[sid]; ok {
						seenSrc[sid] = struct{}{}
						item.Sources = append(item.Sources, src)
					}
				}
			}
		}

		out = append(out, item)
	}
	return out, rows.Err()
}

// CountActive تعداد کل محصولات غیرمدغم موجود در بانک را برمی‌گرداند.
func (r *ProductRepository) CountActive(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE is_merged = 0;").Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

// ListImportBatches فهرست فایل‌ها/لیست‌های محصولات واردشده را به همراه تعداد محصولات فعال باقی‌مانده برمی‌گرداند.
func (r *ProductRepository) ListImportBatches(ctx context.Context, limit int) ([]product.ImportBatchRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			ib.id,
			ib.file_name,
			ib.sheet_name,
			ib.default_source_site,
			ib.total_rows,
			ib.imported_count,
			ib.skipped_empty_name_count,
			ib.created_categories_count,
			COUNT(CASE WHEN p.id IS NOT NULL AND p.is_merged = 0 THEN 1 END) AS active_products_count,
			ib.created_at
		FROM import_batches ib
		LEFT JOIN products p ON p.import_batch_id = ib.id
		GROUP BY ib.id
		ORDER BY ib.id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فهرست بسته‌های ورود: %w", err)
	}
	defer rows.Close()

	out := make([]product.ImportBatchRecord, 0)
	for rows.Next() {
		var item product.ImportBatchRecord
		if scanErr := rows.Scan(
			&item.ID,
			&item.FileName,
			&item.SheetName,
			&item.DefaultSourceSite,
			&item.TotalRows,
			&item.ImportedCount,
			&item.SkippedEmptyNameCount,
			&item.CreatedCategoriesCount,
			&item.ActiveProductsCount,
			&item.CreatedAt,
		); scanErr != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف بسته ورود: %w", scanErr)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListIDsByQuery تمام شناسه‌های محصولات منطبق با فیلترهای فعال (در همه صفحات، مطابق ترتیب فعلی) را برمی‌گرداند.
func (r *ProductRepository) ListIDsByQuery(ctx context.Context, query product.ProductListQuery) ([]int64, error) {
	whereClause, args := buildProductWhereClause(query)
	orderByClause := buildProductOrderBy(query.SortBy, query.SortDir)
	sqlQuery := `
		SELECT p.id
		` + baseProductFilterJoins + `
		` + whereClause + `
		` + orderByClause + `
	`
	rows, err := r.db.DB().QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در واکشی شناسه‌های محصولات فیلترشده: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0, 64)
	for rows.Next() {
		var id int64
		if scanErr := rows.Scan(&id); scanErr != nil {
			return nil, fmt.Errorf("خطا در خواندن شناسه محصول فیلترشده: %w", scanErr)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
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