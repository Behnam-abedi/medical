package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/utils/textutil"
)

// KeywordRepository پیاده‌سازی SQLite برای مخزن مستقل کلمات کلیدی و ارتباط آن‌ها با محصولات.
type KeywordRepository struct {
	db *Database
}

// NewKeywordRepository نمونه جدید مخزن کلمات کلیدی را می‌سازد.
func NewKeywordRepository(db *Database) *KeywordRepository {
	return &KeywordRepository{db: db}
}

func (r *KeywordRepository) GetProductForExtraction(ctx context.Context, productID int64) (analytics.ProductKeywordSourceInput, error) {
	var in analytics.ProductKeywordSourceInput
	var rawKw sql.NullString

	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			p.id,
			p.name,
			p.brand,
			COALESCE(c.name, ''),
			p.description,
			(SELECT GROUP_CONCAT(ps.raw_keywords, ',') FROM product_sources ps WHERE ps.product_id = p.id AND TRIM(ps.raw_keywords) <> '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.id = ? AND p.is_merged = 0;
	`, productID).Scan(&in.ProductID, &in.Name, &in.Brand, &in.CategoryName, &in.Description, &rawKw)
	if err != nil {
		if err == sql.ErrNoRows {
			return in, fmt.Errorf("محصول فعالی با شناسه %d یافت نشد", productID)
		}
		return in, err
	}
	if rawKw.Valid {
		in.RawKeywords = rawKw.String
	}
	return in, nil
}

func (r *KeywordRepository) ListProductsForBatchExtraction(ctx context.Context, onlyWithoutKeywords bool, limit int) ([]analytics.ProductKeywordSourceInput, error) {
	if limit <= 0 || limit > 20000 {
		limit = 500
	}

	whereExtra := ""
	if onlyWithoutKeywords {
		whereExtra = " AND NOT EXISTS (SELECT 1 FROM product_keywords pk WHERE pk.product_id = p.id AND pk.source_type = 'extracted')"
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			p.id,
			p.name,
			p.brand,
			COALESCE(c.name, ''),
			p.description,
			COALESCE((SELECT GROUP_CONCAT(ps.raw_keywords, ',') FROM product_sources ps WHERE ps.product_id = p.id AND TRIM(ps.raw_keywords) <> ''), '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.is_merged = 0`+whereExtra+`
		ORDER BY p.id ASC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن محصولات برای استخراج کلمات کلیدی: %w", err)
	}
	defer rows.Close()

	items := make([]analytics.ProductKeywordSourceInput, 0, minInt(limit, 512))
	for rows.Next() {
		var in analytics.ProductKeywordSourceInput
		if err := rows.Scan(&in.ProductID, &in.Name, &in.Brand, &in.CategoryName, &in.Description, &in.RawKeywords); err != nil {
			return nil, err
		}
		items = append(items, in)
	}
	return items, rows.Err()
}

// UpsertProductKeywords کلمات کلیدی استخراج‌شده را اتمیک ذخیره می‌کند و وضعیت حذف دستی (is_excluded) قبلی کاربر را حفظ می‌نماید.
func (r *KeywordRepository) UpsertProductKeywords(ctx context.Context, productID int64, extracted []analytics.ExtractedKeyword) (int, error) {
	if len(extracted) == 0 {
		return 0, nil
	}

	savedCount := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		upsertKwStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keywords (term, normalized_term, language, keyword_type, intent_type, is_brand_keyword)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(normalized_term, language) DO UPDATE SET
				keyword_type = CASE WHEN keywords.keyword_type = 'primary' THEN keywords.keyword_type ELSE excluded.keyword_type END,
				intent_type = CASE WHEN keywords.intent_type = 'unknown' THEN excluded.intent_type ELSE keywords.intent_type END,
				is_brand_keyword = MAX(keywords.is_brand_keyword, excluded.is_brand_keyword)
		`)
		if err != nil {
			return err
		}
		defer upsertKwStmt.Close()

		getKwIDStmt, err := tx.PrepareContext(ctx, `
			SELECT id FROM keywords WHERE normalized_term = ? AND language = ?;
		`)
		if err != nil {
			return err
		}
		defer getKwIDStmt.Close()

		// توجه: روی conflict، مقدار is_excluded کاربر هرگز بازنویسی نمی‌شود تا کلمه‌ای که کاربر حذف کرده برنگردد.
		upsertLinkStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_keywords (product_id, keyword_id, relevance_score, source_type, is_excluded)
			VALUES (?, ?, ?, ?, 0)
			ON CONFLICT(product_id, keyword_id) DO UPDATE SET
				relevance_score = MAX(product_keywords.relevance_score, excluded.relevance_score),
				source_type = CASE WHEN product_keywords.source_type = 'manual' THEN 'manual' ELSE excluded.source_type END
		`)
		if err != nil {
			return err
		}
		defer upsertLinkStmt.Close()

		for _, kw := range extracted {
			brandInt := 0
			if kw.IsBrandKeyword {
				brandInt = 1
			}
			if _, execErr := upsertKwStmt.ExecContext(ctx, kw.Term, kw.NormalizedTerm, kw.Language, kw.KeywordType, kw.IntentType, brandInt); execErr != nil {
				return execErr
			}

			var kwID int64
			if scanErr := getKwIDStmt.QueryRowContext(ctx, kw.NormalizedTerm, kw.Language).Scan(&kwID); scanErr != nil {
				return scanErr
			}

			if _, linkErr := upsertLinkStmt.ExecContext(ctx, productID, kwID, kw.RelevanceScore, kw.SourceType); linkErr != nil {
				return linkErr
			}
			savedCount++
		}

		return nil
	})

	return savedCount, err
}

// AddManualProductKeyword یک کلمه کلیدی دستی به محصول مشخص اضافه می‌کند.
func (r *KeywordRepository) AddManualProductKeyword(ctx context.Context, req analytics.AddManualKeywordRequest) (analytics.ProductKeywordView, error) {
	term := strings.TrimSpace(req.Term)
	if req.ProductID <= 0 {
		return analytics.ProductKeywordView{}, fmt.Errorf("شناسه محصول نامعتبر است")
	}
	if len([]rune(term)) < 2 {
		return analytics.ProductKeywordView{}, fmt.Errorf("عبارت کلیدواژه باید حداقل ۲ کاراکتر باشد")
	}

	norm := textutil.NormalizePersian(term)
	lang := "fa"
	if isASCIIKeyword(norm) {
		lang = "en"
	}

	kwType := strings.TrimSpace(req.KeywordType)
	if kwType == "" {
		kwType = "related"
	}
	intent := strings.TrimSpace(req.IntentType)
	if intent == "" {
		intent = "commercial"
	}
	rel := req.RelevanceScore
	if rel <= 0 || rel > 1 {
		rel = 0.90
	}

	var kwID int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		brandInt := 0
		if req.IsBrandKeyword {
			brandInt = 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO keywords (term, normalized_term, language, keyword_type, intent_type, is_brand_keyword)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(normalized_term, language) DO UPDATE SET
				is_brand_keyword = MAX(keywords.is_brand_keyword, excluded.is_brand_keyword)
		`, term, norm, lang, kwType, intent, brandInt); err != nil {
			return err
		}

		if err := tx.QueryRowContext(ctx, "SELECT id FROM keywords WHERE normalized_term = ? AND language = ?;", norm, lang).Scan(&kwID); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO product_keywords (product_id, keyword_id, relevance_score, source_type, is_excluded)
			VALUES (?, ?, ?, 'manual', 0)
			ON CONFLICT(product_id, keyword_id) DO UPDATE SET
				relevance_score = excluded.relevance_score,
				source_type = 'manual',
				is_excluded = 0
		`, req.ProductID, kwID, rel); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return analytics.ProductKeywordView{}, err
	}

	items, err := r.ListByProduct(ctx, req.ProductID, true)
	if err != nil {
		return analytics.ProductKeywordView{}, err
	}
	for _, it := range items {
		if it.KeywordID == kwID {
			return it, nil
		}
	}
	return analytics.ProductKeywordView{}, fmt.Errorf("کلیدواژه ثبت‌شده یافت نشد")
}

// SetProductKeywordExcluded یک کلمه کلیدی نامرتبط را بدون حذف محصول، از محصول حذف یا بازگردانی می‌کند.
func (r *KeywordRepository) SetProductKeywordExcluded(ctx context.Context, productID int64, keywordID int64, excluded bool) error {
	val := 0
	if excluded {
		val = 1
	}
	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE product_keywords
		SET is_excluded = ?
		WHERE product_id = ? AND keyword_id = ?
	`, val, productID, keywordID)
	if err != nil {
		return fmt.Errorf("خطا در تغییر وضعیت کلمه کلیدی محصول: %w", err)
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return fmt.Errorf("ارتباط کلمه کلیدی با این محصول یافت نشد")
	}
	return nil
}

const keywordViewBaseSQL = `
	FROM product_keywords pk
	INNER JOIN products p ON p.id = pk.product_id AND p.is_merged = 0
	INNER JOIN keywords k ON k.id = pk.keyword_id
	LEFT JOIN keyword_metrics_history kmh ON kmh.id = (
		SELECT km2.id
		FROM keyword_metrics_history km2
		WHERE km2.keyword_id = k.id
		ORDER BY km2.fetched_at DESC, km2.id DESC
		LIMIT 1
	)
`

const keywordViewProductFilterJoins = `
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

func (r *KeywordRepository) List(ctx context.Context, query analytics.KeywordListQuery) (analytics.KeywordListResult, error) {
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

	whereParts := []string{"1 = 1"}
	args := make([]any, 0, 10)

	if !query.IncludeExcluded {
		whereParts = append(whereParts, "pk.is_excluded = 0")
	}
	if query.ProductID != nil && *query.ProductID > 0 {
		whereParts = append(whereParts, "pk.product_id = ?")
		args = append(args, *query.ProductID)
	}
	if s := strings.TrimSpace(query.Search); s != "" {
		like := "%" + s + "%"
		likeNorm := "%" + textutil.NormalizePersian(s) + "%"
		whereParts = append(whereParts, "(k.term LIKE ? OR k.normalized_term LIKE ? OR p.name LIKE ? OR p.normalized_name LIKE ?)")
		args = append(args, like, likeNorm, like, likeNorm)
	}
	if kt := strings.TrimSpace(query.KeywordType); kt != "" && kt != "all" {
		whereParts = append(whereParts, "k.keyword_type = ?")
		args = append(args, kt)
	}
	if it := strings.TrimSpace(query.IntentType); it != "" && it != "all" {
		whereParts = append(whereParts, "k.intent_type = ?")
		args = append(args, it)
	}
	if lang := strings.TrimSpace(query.Language); lang != "" && lang != "all" {
		whereParts = append(whereParts, "k.language = ?")
		args = append(args, lang)
	}
	if query.OnlyBrand {
		whereParts = append(whereParts, "k.is_brand_keyword = 1")
	}
	if ds := strings.TrimSpace(query.DataStatus); ds != "" && ds != "all" {
		if ds == "not_fetched" {
			whereParts = append(whereParts, "kmh.id IS NULL")
		} else {
			whereParts = append(whereParts, "kmh.data_status = ?")
			args = append(args, ds)
		}
	}

	if query.AdvancedFilter != nil {
		appendAdvancedProductFilterSQL(query.AdvancedFilter, &whereParts, &args, advancedFilterSQLOptions{
			KeywordMode:        true,
			CompetitionExprSQL: latestCompetitionSubquery,
		})
	}

	whereClause := "WHERE " + strings.Join(whereParts, " AND ")

	fromSQL := keywordViewBaseSQL
	if strings.Contains(whereClause, "ps.") || strings.Contains(whereClause, "psh.") || strings.Contains(whereClause, "psd.") {
		fromSQL += keywordViewProductFilterJoins
	}

	// برای COUNT(*) فقط JOINهایی را اضافه می‌کنیم که در WHERE واقعاً ارجاع شده‌اند
	var countFrom strings.Builder
	countFrom.WriteString(`
		FROM product_keywords pk
		INNER JOIN products p ON p.id = pk.product_id AND p.is_merged = 0
		INNER JOIN keywords k ON k.id = pk.keyword_id
	`)
	if strings.Contains(whereClause, "kmh.") {
		countFrom.WriteString(`
			LEFT JOIN keyword_metrics_history kmh ON kmh.id = (
				SELECT km2.id
				FROM keyword_metrics_history km2
				WHERE km2.keyword_id = k.id
				ORDER BY km2.fetched_at DESC, km2.id DESC
				LIMIT 1
			)
		`)
	}
	if strings.Contains(whereClause, "ps.") {
		countFrom.WriteString(`
			LEFT JOIN product_sources ps ON ps.id = (
				SELECT MIN(s1.id) FROM product_sources s1 WHERE s1.product_id = p.id
			)
		`)
	}
	if strings.Contains(whereClause, "psh.") || strings.Contains(whereClause, "psd.") {
		countFrom.WriteString(`
			LEFT JOIN product_scores_history psh ON psh.id = (
				SELECT psh2.id
				FROM product_scores_history psh2
				WHERE psh2.product_id = p.id
				ORDER BY psh2.calculated_at DESC, psh2.id DESC
				LIMIT 1
			)
		`)
	}
	if strings.Contains(whereClause, "psd.") {
		countFrom.WriteString("LEFT JOIN product_score_details psd ON psd.score_history_id = psh.id\n")
	}

	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) "+countFrom.String()+" "+whereClause, args...).Scan(&total); err != nil {
		return analytics.KeywordListResult{}, fmt.Errorf("خطا در شمارش کلمات کلیدی: %w", err)
	}

	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages == 0 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	offset := (page - 1) * pageSize

	orderBy := buildKeywordOrderBy(query.SortBy, query.SortDir)
	listArgs := append(append([]any{}, args...), pageSize, offset)

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			pk.id,
			pk.product_id,
			p.name,
			k.id,
			k.term,
			k.language,
			k.keyword_type,
			k.intent_type,
			k.is_brand_keyword,
			pk.relevance_score,
			pk.source_type,
			pk.is_excluded,
			kmh.avg_monthly_searches,
			COALESCE(kmh.competition, ''),
			kmh.competition_index,
			COALESCE(kmh.data_status, 'not_fetched'),
			COALESCE(kmh.provider_name, ''),
			COALESCE(kmh.geo_scope, ''),
			COALESCE(kmh.data_nature, ''),
			CASE WHEN kmh.id IS NOT NULL AND EXISTS (SELECT 1 FROM keyword_monthly_volumes kmv WHERE kmv.metric_history_id = kmh.id) THEN 1 ELSE 0 END,
			COALESCE(kmh.fetched_at, '')
		`+fromSQL+`
		`+whereClause+`
		`+orderBy+`
		LIMIT ? OFFSET ?;
	`, listArgs...)
	if err != nil {
		return analytics.KeywordListResult{}, fmt.Errorf("خطا در خواندن لیست کلمات کلیدی: %w", err)
	}
	defer rows.Close()

	items, err := scanKeywordViews(rows)
	if err != nil {
		return analytics.KeywordListResult{}, err
	}

	return analytics.KeywordListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// ListByProduct تمام کلمات کلیدی یک محصول را برای مقایسه و مدیریت برمی‌گرداند و سهم نسبی معتبر را (صرفاً در صورت یکسان بودن منبع و داده) محاسبه می‌کند.
func (r *KeywordRepository) ListByProduct(ctx context.Context, productID int64, includeExcluded bool) ([]analytics.ProductKeywordView, error) {
	excludedClause := ""
	if !includeExcluded {
		excludedClause = " AND pk.is_excluded = 0"
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			pk.id,
			pk.product_id,
			p.name,
			k.id,
			k.term,
			k.language,
			k.keyword_type,
			k.intent_type,
			k.is_brand_keyword,
			pk.relevance_score,
			pk.source_type,
			pk.is_excluded,
			kmh.avg_monthly_searches,
			COALESCE(kmh.competition, ''),
			kmh.competition_index,
			COALESCE(kmh.data_status, 'not_fetched'),
			COALESCE(kmh.provider_name, ''),
			COALESCE(kmh.geo_scope, ''),
			COALESCE(kmh.data_nature, ''),
			CASE WHEN kmh.id IS NOT NULL AND EXISTS (SELECT 1 FROM keyword_monthly_volumes kmv WHERE kmv.metric_history_id = kmh.id) THEN 1 ELSE 0 END,
			COALESCE(kmh.fetched_at, '')
		`+keywordViewBaseSQL+`
		WHERE pk.product_id = ?`+excludedClause+`
		ORDER BY pk.is_excluded ASC, CASE WHEN kmh.avg_monthly_searches IS NULL THEN 1 ELSE 0 END ASC, kmh.avg_monthly_searches DESC, pk.relevance_score DESC, k.id ASC;
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن کلمات کلیدی محصول: %w", err)
	}
	defer rows.Close()

	items, err := scanKeywordViews(rows)
	if err != nil {
		return nil, err
	}

	// محاسبه سهم نسبی تقاضا در گروه صرفاً زمانی که داده‌ها از یک منبع، یک geo_scope و با حجم معتبر موجود باشند
	var (
		totalVol     int64
		providerRef  string
		geoRef       string
		comparableOK = true
		validCount   = 0
	)
	for _, it := range items {
		if it.IsExcluded || it.DataStatus != "data_available" || it.AvgMonthlySearches == nil {
			continue
		}
		if providerRef == "" {
			providerRef = it.ProviderName
			geoRef = it.GeoScope
		} else if it.ProviderName != providerRef || it.GeoScope != geoRef {
			comparableOK = false
			break
		}
		totalVol += *it.AvgMonthlySearches
		validCount++
	}

	if comparableOK && validCount > 0 && totalVol > 0 {
		for i := range items {
			if !items[i].IsExcluded && items[i].DataStatus == "data_available" && items[i].AvgMonthlySearches != nil {
				share := math.Round((float64(*items[i].AvgMonthlySearches)/float64(totalVol))*1000) / 10
				items[i].DemandSharePct = &share
			}
		}
	}

	return items, nil
}

// GetStats آمار واقعی کلمات کلیدی را به تفکیک نوع و قصد کاربر برمی‌گرداند.
func (r *KeywordRepository) GetStats(ctx context.Context) (analytics.KeywordOverviewStats, error) {
	stats := analytics.KeywordOverviewStats{
		TypeCounts:   make(map[string]int64),
		IntentCounts: make(map[string]int64),
	}

	_ = r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM keywords;").Scan(&stats.TotalUniqueKeywords)
	_ = r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM keywords WHERE is_brand_keyword = 1;").Scan(&stats.BrandKeywordsCount)
	_ = r.db.DB().QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN pk.is_excluded = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN pk.is_excluded = 1 THEN 1 ELSE 0 END), 0),
			COUNT(DISTINCT CASE WHEN pk.is_excluded = 0 THEN pk.product_id END)
		FROM product_keywords pk
		INNER JOIN products p ON p.id = pk.product_id AND p.is_merged = 0;
	`).Scan(&stats.TotalProductLinks, &stats.ActiveProductLinks, &stats.ExcludedLinks, &stats.ProductsWithKeywords)

	var totalActiveProducts int64
	_ = r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE is_merged = 0;").Scan(&totalActiveProducts)
	if totalActiveProducts >= stats.ProductsWithKeywords {
		stats.ProductsWithoutKeyword = totalActiveProducts - stats.ProductsWithKeywords
	}

	typeRows, err := r.db.DB().QueryContext(ctx, "SELECT keyword_type, COUNT(*) FROM keywords GROUP BY keyword_type;")
	if err == nil {
		for typeRows.Next() {
			var t string
			var c int64
			if typeRows.Scan(&t, &c) == nil {
				stats.TypeCounts[t] = c
			}
		}
		_ = typeRows.Close()
	}

	intentRows, err := r.db.DB().QueryContext(ctx, "SELECT intent_type, COUNT(*) FROM keywords GROUP BY intent_type;")
	if err == nil {
		for intentRows.Next() {
			var it string
			var c int64
			if intentRows.Scan(&it, &c) == nil {
				stats.IntentCounts[it] = c
			}
		}
		_ = intentRows.Close()
	}

	return stats, nil
}

func buildKeywordOrderBy(sortBy, sortDir string) string {
	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortDir), "asc") {
		dir = "ASC"
	}
	switch strings.TrimSpace(sortBy) {
	case "volume":
		return fmt.Sprintf("ORDER BY CASE WHEN kmh.avg_monthly_searches IS NULL THEN 1 ELSE 0 END ASC, kmh.avg_monthly_searches %s, pk.relevance_score DESC", dir)
	case "competition":
		return fmt.Sprintf("ORDER BY CASE WHEN kmh.competition_index IS NULL THEN 1 ELSE 0 END ASC, kmh.competition_index %s, pk.relevance_score DESC", dir)
	case "id":
		return fmt.Sprintf("ORDER BY pk.id %s", dir)
	default:
		return fmt.Sprintf("ORDER BY pk.relevance_score %s, pk.id DESC", dir)
	}
}

func scanKeywordViews(rows *sql.Rows) ([]analytics.ProductKeywordView, error) {
	items := make([]analytics.ProductKeywordView, 0)
	for rows.Next() {
		var (
			v             analytics.ProductKeywordView
			isBrandInt    int
			isExcludedInt int
			avgVol        sql.NullInt64
			compIdx       sql.NullFloat64
			hasHistInt    int
		)
		if err := rows.Scan(
			&v.LinkID,
			&v.ProductID,
			&v.ProductName,
			&v.KeywordID,
			&v.Term,
			&v.Language,
			&v.KeywordType,
			&v.IntentType,
			&isBrandInt,
			&v.RelevanceScore,
			&v.SourceType,
			&isExcludedInt,
			&avgVol,
			&v.Competition,
			&compIdx,
			&v.DataStatus,
			&v.ProviderName,
			&v.GeoScope,
			&v.DataNature,
			&hasHistInt,
			&v.FetchedAt,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف کلیدواژه: %w", err)
		}
		v.IsBrandKeyword = isBrandInt == 1
		v.IsExcluded = isExcludedInt == 1
		v.HasMonthlyHistory = hasHistInt == 1
		if avgVol.Valid {
			val := avgVol.Int64
			v.AvgMonthlySearches = &val
		}
		if compIdx.Valid {
			val := compIdx.Float64
			v.CompetitionIndex = &val
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func isASCIIKeyword(s string) bool {
	hasLatin := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			hasLatin = true
		} else if r > 127 {
			return false
		}
	}
	return hasLatin
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}