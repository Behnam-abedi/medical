package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/utils/textutil"
)

// CategorySEORepository پیاده‌سازی SQLite برای تحلیل سئوی دسته‌بندی‌ها، SERP، URLهای فروشگاه و بریف محتوا.
type CategorySEORepository struct {
	db *Database
}

// NewCategorySEORepository نمونه جدید مخزن تحلیل سئوی دسته‌بندی‌ها را می‌سازد.
func NewCategorySEORepository(db *Database) *CategorySEORepository {
	return &CategorySEORepository{db: db}
}

func (r *CategorySEORepository) GetCategoryMeta(ctx context.Context, categoryID int64) (string, string, []string, int64, error) {
	var (
		name       string
		parentName string
		prodCount  int64
	)
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			c.name,
			COALESCE(parent.name, ''),
			(
				SELECT COUNT(DISTINCT pid) FROM (
					SELECT pc.product_id AS pid
					FROM product_categories pc
					INNER JOIN products p1 ON p1.id = pc.product_id AND p1.is_merged = 0
					WHERE pc.category_id = c.id
					UNION
					SELECT p2.id AS pid
					FROM products p2
					WHERE p2.category_id = c.id AND p2.is_merged = 0
				)
			) AS product_count
		FROM categories c
		LEFT JOIN categories parent ON parent.id = c.parent_id
		WHERE c.id = ?;
	`, categoryID).Scan(&name, &parentName, &prodCount)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", "", nil, 0, fmt.Errorf("دسته‌بندی با شناسه %d یافت نشد", categoryID)
		}
		return "", "", nil, 0, err
	}

	childRows, err := r.db.DB().QueryContext(ctx, `
		SELECT name FROM categories
		WHERE parent_id = ? AND COALESCE(status, 'confirmed') <> 'inactive'
		ORDER BY name ASC;
	`, categoryID)
	if err != nil {
		return name, parentName, nil, prodCount, err
	}
	defer childRows.Close()

	children := make([]string, 0)
	for childRows.Next() {
		var ch string
		if childRows.Scan(&ch) == nil && strings.TrimSpace(ch) != "" {
			children = append(children, strings.TrimSpace(ch))
		}
	}
	return name, parentName, children, prodCount, childRows.Err()
}

func (r *CategorySEORepository) ListCategoryProductKeywords(ctx context.Context, categoryID int64, limit int) ([]analytics.CategoryKeywordItem, error) {
	if limit <= 0 || limit > 300 {
		limit = 120
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT DISTINCT
			k.id, k.term, k.normalized_term, k.language, k.intent_type, k.keyword_type, k.is_brand_keyword
		FROM keywords k
		INNER JOIN product_keywords pk ON pk.keyword_id = k.id AND pk.is_excluded = 0
		INNER JOIN products p ON p.id = pk.product_id AND p.is_merged = 0
		WHERE p.category_id = ?
		   OR EXISTS (
			   SELECT 1 FROM product_categories pc
			   WHERE pc.product_id = p.id AND pc.category_id = ?
		   )
		ORDER BY pk.relevance_score DESC, k.id ASC
		LIMIT ?;
	`, categoryID, categoryID, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن کلیدواژه‌های محصولات این دسته‌بندی: %w", err)
	}
	defer rows.Close()

	out := make([]analytics.CategoryKeywordItem, 0)
	for rows.Next() {
		var (
			item    analytics.CategoryKeywordItem
			isBrand int
		)
		item.CategoryID = categoryID
		if scanErr := rows.Scan(
			&item.KeywordID,
			&item.Term,
			&item.NormalizedTerm,
			&item.Language,
			&item.IntentType,
			&item.KeywordType,
			&isBrand,
		); scanErr != nil {
			return nil, scanErr
		}
		item.IsBrandKeyword = isBrand == 1
		out = append(out, item)
	}
	return out, rows.Err()
}


func (r *CategorySEORepository) UpsertCategoryKeywords(
	ctx context.Context,
	categoryID int64,
	items []analytics.ExtractedKeyword,
	role string,
	sourceType string,
) (int, error) {
	if categoryID <= 0 || len(items) == 0 {
		return 0, nil
	}
	switch role {
	case "primary", "secondary", "question", "comparison", "brand", "modifier":
	default:
		role = "secondary"
	}
	switch sourceType {
	case "extracted", "product_rollup", "manual", "ai":
	default:
		sourceType = "extracted"
	}

	saved := 0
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

		upsertCatKwStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO category_keywords (category_id, keyword_id, role, source_type, is_excluded)
			VALUES (?, ?, ?, ?, 0)
			ON CONFLICT(category_id, keyword_id) DO UPDATE SET
				source_type = CASE WHEN category_keywords.source_type = 'manual' THEN 'manual' ELSE excluded.source_type END
		`)
		if err != nil {
			return err
		}
		defer upsertCatKwStmt.Close()

		for _, kw := range items {
			term := strings.TrimSpace(kw.Term)
			if term == "" {
				continue
			}
			norm := kw.NormalizedTerm
			if norm == "" {
				norm = textutil.NormalizePersian(term)
			}
			if norm == "" {
				continue
			}
			lang := kw.Language
			if lang == "" {
				lang = "fa"
			}
			kwType := kw.KeywordType
			if kwType == "" {
				kwType = "secondary"
			}
			intent := kw.IntentType
			if intent == "" {
				intent = "unknown"
			}
			brandInt := 0
			if kw.IsBrandKeyword {
				brandInt = 1
			}
			if _, execErr := upsertKwStmt.ExecContext(ctx, term, norm, lang, kwType, intent, brandInt); execErr != nil {
				return execErr
			}
			var kwID int64
			if err := getKwIDStmt.QueryRowContext(ctx, norm, lang).Scan(&kwID); err != nil {
				return err
			}
			itemRole := role
			if kw.IsBrandKeyword {
				itemRole = "brand"
			} else if kwType == "primary" {
				itemRole = "primary"
			} else if intent == "comparison" {
				itemRole = "comparison"
			} else if intent == "informational" {
				itemRole = "question"
			}
			if _, execErr := upsertCatKwStmt.ExecContext(ctx, categoryID, kwID, itemRole, sourceType); execErr != nil {
				return execErr
			}
			saved++
		}
		return nil
	})
	return saved, err
}

func (r *CategorySEORepository) ListCategoryKeywordsWithMetrics(ctx context.Context, categoryID int64) ([]analytics.CategoryKeywordItem, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			ck.category_id,
			k.id,
			k.term,
			k.normalized_term,
			k.language,
			k.intent_type,
			k.keyword_type,
			k.is_brand_keyword,
			ck.role,
			ck.cluster_name,
			ck.source_type,
			ck.is_excluded,
			COALESCE(kmh.data_status, 'no_data'),
			kmh.avg_monthly_searches,
			COALESCE(kmh.competition, ''),
			kmh.competition_index,
			kmh.top_bid_low,
			kmh.top_bid_high,
			COALESCE(kmh.provider_name, ''),
			COALESCE(kmh.geo_scope, '')
		FROM category_keywords ck
		INNER JOIN keywords k ON k.id = ck.keyword_id
		LEFT JOIN keyword_metrics_history kmh ON kmh.id = (
			SELECT km2.id
			FROM keyword_metrics_history km2
			WHERE km2.keyword_id = k.id
			ORDER BY km2.fetched_at DESC, km2.id DESC
			LIMIT 1
		)
		WHERE ck.category_id = ?
		ORDER BY COALESCE(kmh.avg_monthly_searches, -1) DESC, k.term ASC;
	`, categoryID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن کلیدواژه‌های دسته‌بندی: %w", err)
	}
	defer rows.Close()

	out := make([]analytics.CategoryKeywordItem, 0)
	for rows.Next() {
		var (
			item                analytics.CategoryKeywordItem
			isBrand, isExcl     int
			avgVol              sql.NullInt64
			compIdx             sql.NullFloat64
			bidLow, bidHigh     sql.NullInt64
		)
		if err := rows.Scan(
			&item.CategoryID,
			&item.KeywordID,
			&item.Term,
			&item.NormalizedTerm,
			&item.Language,
			&item.IntentType,
			&item.KeywordType,
			&isBrand,
			&item.Role,
			&item.ClusterName,
			&item.SourceType,
			&isExcl,
			&item.DataStatus,
			&avgVol,
			&item.Competition,
			&compIdx,
			&bidLow,
			&bidHigh,
			&item.ProviderName,
			&item.GeoScope,
		); err != nil {
			return nil, err
		}
		item.IsBrandKeyword = isBrand == 1
		item.IsExcluded = isExcl == 1
		if avgVol.Valid {
			v := avgVol.Int64
			item.AvgMonthlySearches = &v
		}
		if compIdx.Valid {
			v := compIdx.Float64
			item.CompetitionIndex = &v
		}
		// استخراج CPC واقعی از بازه پیشنهاد Google Ads در صورت موجود بودن
		if bidLow.Valid && bidHigh.Valid {
			v := float64(bidLow.Int64+bidHigh.Int64) / 2_000_000.0
			item.CPC = &v
		} else if bidLow.Valid {
			v := float64(bidLow.Int64) / 1_000_000.0
			item.CPC = &v
		} else if bidHigh.Valid {
			v := float64(bidHigh.Int64) / 1_000_000.0
			item.CPC = &v
		}
		out = append(out, item)
	}
	return out, rows.Err()
}


func (r *CategorySEORepository) LoadCategoryMonthlyTrend(ctx context.Context, categoryID int64) ([]analytics.CategorySEOTrendPoint, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		WITH latest_km AS (
			SELECT kmh.keyword_id, kmh.id AS metric_id
			FROM keyword_metrics_history kmh
			INNER JOIN (
				SELECT keyword_id, MAX(id) AS max_id
				FROM keyword_metrics_history
				GROUP BY keyword_id
			) l ON l.max_id = kmh.id
		)
		SELECT
			kmv.year_month,
			SUM(kmv.search_volume) AS total_vol,
			COUNT(DISTINCT ck.keyword_id) AS kw_cnt
		FROM category_keywords ck
		INNER JOIN latest_km lkm ON lkm.keyword_id = ck.keyword_id
		INNER JOIN keyword_monthly_volumes kmv ON kmv.metric_history_id = lkm.metric_id
		WHERE ck.category_id = ?
		  AND ck.is_excluded = 0
		  AND kmv.data_status = 'data_available'
		  AND kmv.search_volume IS NOT NULL
		GROUP BY kmv.year_month
		ORDER BY kmv.year_month ASC;
	`, categoryID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن روند ماهانه دسته‌بندی: %w", err)
	}
	defer rows.Close()

	out := make([]analytics.CategorySEOTrendPoint, 0)
	for rows.Next() {
		var pt analytics.CategorySEOTrendPoint
		if err := rows.Scan(&pt.YearMonth, &pt.TotalVolume, &pt.KwCount); err != nil {
			return nil, err
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}


func (r *CategorySEORepository) SetCategoryKeywordExcluded(ctx context.Context, categoryID int64, keywordID int64, excluded bool) error {
	val := 0
	if excluded {
		val = 1
	}
	_, err := r.db.DB().ExecContext(ctx, `
		UPDATE category_keywords SET is_excluded = ? WHERE category_id = ? AND keyword_id = ?;
	`, val, categoryID, keywordID)
	return err
}

func (r *CategorySEORepository) SaveSEOSnapshot(ctx context.Context, res analytics.CategorySEOAnalysisResult) error {
	rawJSON, err := json.Marshal(res)
	if err != nil {
		return err
	}
	var score, avgComp, orgDiff sql.NullFloat64
	var totalVol sql.NullInt64
	if res.SEOScore != nil {
		score = sql.NullFloat64{Float64: *res.SEOScore, Valid: true}
	}
	if res.AvgAdCompetitionIndex != nil {
		avgComp = sql.NullFloat64{Float64: *res.AvgAdCompetitionIndex, Valid: true}
	}
	if res.OrganicDifficultyScore != nil {
		orgDiff = sql.NullFloat64{Float64: *res.OrganicDifficultyScore, Valid: true}
	}
	if res.TotalMonthlyVolume != nil {
		totalVol = sql.NullInt64{Int64: *res.TotalMonthlyVolume, Valid: true}
	}
	hasSerp := 0
	if res.HasSERPData {
		hasSerp = 1
	}

	_, err = r.db.DB().ExecContext(ctx, `
		INSERT INTO category_seo_snapshots (
			category_id, seo_score, data_level, coverage_pct,
			total_keywords, keywords_with_data, total_monthly_volume,
			avg_competition_index, organic_difficulty_score, has_serp_data, analysis_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, res.CategoryID, score, res.DataLevel, res.CoveragePct,
		res.TotalKeywords, res.KeywordsWithData, totalVol,
		avgComp, orgDiff, hasSerp, string(rawJSON))
	return err
}

func (r *CategorySEORepository) GetLatestSEOSnapshot(ctx context.Context, categoryID int64) (*analytics.CategorySEOAnalysisResult, error) {
	var raw string
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT analysis_json
		FROM category_seo_snapshots
		WHERE category_id = ?
		ORDER BY id DESC
		LIMIT 1;
	`, categoryID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var res analytics.CategorySEOAnalysisResult
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (r *CategorySEORepository) SaveSERPResults(ctx context.Context, records []analytics.SERPResultRecord) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}

	saved := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		// پاک‌سازی رکوردهای قبلی همین کلیدواژه‌ها تا جدیدترین تصویر SERP جایگزین شود
		clearedTerms := make(map[string]struct{})
		delStmt, err := tx.PrepareContext(ctx, `DELETE FROM serp_results WHERE normalized_term = ?;`)
		if err != nil {
			return err
		}
		defer delStmt.Close()

		findKwStmt, err := tx.PrepareContext(ctx, `SELECT id FROM keywords WHERE normalized_term = ? LIMIT 1;`)
		if err != nil {
			return err
		}
		defer findKwStmt.Close()

		insStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO serp_results (
				keyword_id, query_term, normalized_term, position, domain, url, title, snippet, page_type, source_type
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer insStmt.Close()

		for _, rec := range records {
			term := strings.TrimSpace(rec.QueryTerm)
			norm := rec.NormalizedTerm
			if norm == "" {
				norm = textutil.NormalizePersian(term)
			}
			if norm == "" || rec.Position < 1 || rec.Position > 100 {
				continue
			}
			if _, cleared := clearedTerms[norm]; !cleared {
				if _, delErr := delStmt.ExecContext(ctx, norm); delErr != nil {
					return delErr
				}
				clearedTerms[norm] = struct{}{}
			}
			var kwID sql.NullInt64
			var foundID int64
			if findKwStmt.QueryRowContext(ctx, norm).Scan(&foundID) == nil && foundID > 0 {
				kwID = sql.NullInt64{Int64: foundID, Valid: true}
			}
			pt := rec.PageType
			switch pt {
			case "category", "product", "blog", "marketplace", "informational", "unknown":
			default:
				pt = "unknown"
			}
			src := rec.SourceType
			if src != "serp_api" {
				src = "manual_import"
			}
			if _, insErr := insStmt.ExecContext(
				ctx, kwID, term, norm, rec.Position,
				strings.TrimSpace(rec.Domain), strings.TrimSpace(rec.URL),
				strings.TrimSpace(rec.Title), strings.TrimSpace(rec.Snippet), pt, src,
			); insErr != nil {
				return insErr
			}
			saved++
		}
		return nil
	})
	return saved, err
}

func (r *CategorySEORepository) ListSERPResultsForTerms(ctx context.Context, normalizedTerms []string) ([]analytics.SERPResultRecord, error) {
	seen := make(map[string]struct{}, len(normalizedTerms))
	clean := make([]string, 0, len(normalizedTerms))
	for _, t := range normalizedTerms {
		nt := strings.TrimSpace(t)
		if nt == "" {
			continue
		}
		if _, dup := seen[nt]; dup {
			continue
		}
		seen[nt] = struct{}{}
		clean = append(clean, nt)
	}
	if len(clean) == 0 {
		return []analytics.SERPResultRecord{}, nil
	}

	out := make([]analytics.SERPResultRecord, 0)
	const chunkSize = 200
	for start := 0; start < len(clean); start += chunkSize {
		end := start + chunkSize
		if end > len(clean) {
			end = len(clean)
		}
		chunk := clean[start:end]
		ph := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, c := range chunk {
			ph[i] = "?"
			args[i] = c
		}
		rows, err := r.db.DB().QueryContext(ctx, fmt.Sprintf(`
			SELECT id, keyword_id, query_term, normalized_term, position, domain, url, title, snippet, page_type, source_type, fetched_at
			FROM serp_results
			WHERE normalized_term IN (%s)
			ORDER BY normalized_term ASC, position ASC;
		`, strings.Join(ph, ",")), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var (
				rec  analytics.SERPResultRecord
				kwID sql.NullInt64
			)
			if scanErr := rows.Scan(
				&rec.ID, &kwID, &rec.QueryTerm, &rec.NormalizedTerm,
				&rec.Position, &rec.Domain, &rec.URL, &rec.Title,
				&rec.Snippet, &rec.PageType, &rec.SourceType, &rec.FetchedAt,
			); scanErr != nil {
				_ = rows.Close()
				return nil, scanErr
			}
			if kwID.Valid {
				v := kwID.Int64
				rec.KeywordID = &v
			}
			out = append(out, rec)
		}
		if closeErr := rows.Close(); closeErr != nil {
			return nil, closeErr
		}
	}
	return out, nil
}

func (r *CategorySEORepository) UpsertStoreSiteURLs(ctx context.Context, urls []analytics.StoreSiteURLRecord, replaceAll bool) (analytics.StoreURLImportResult, error) {
	var res analytics.StoreURLImportResult
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if replaceAll {
			if _, err := tx.ExecContext(ctx, "DELETE FROM store_site_urls;"); err != nil {
				return err
			}
		}

		checkStmt, err := tx.PrepareContext(ctx, "SELECT id FROM store_site_urls WHERE normalized_url = ?;")
		if err != nil {
			return err
		}
		defer checkStmt.Close()

		upsertStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO store_site_urls (url, normalized_url, path_slug, title, page_type, import_source)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(normalized_url) DO UPDATE SET
				url = excluded.url,
				path_slug = excluded.path_slug,
				title = CASE WHEN excluded.title <> '' THEN excluded.title ELSE store_site_urls.title END,
				page_type = CASE WHEN excluded.page_type <> 'unknown' THEN excluded.page_type ELSE store_site_urls.page_type END,
				import_source = excluded.import_source,
				imported_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		`)
		if err != nil {
			return err
		}
		defer upsertStmt.Close()

		for _, u := range urls {
			if strings.TrimSpace(u.NormalizedURL) == "" {
				continue
			}
			var existingID int64
			existed := checkStmt.QueryRowContext(ctx, u.NormalizedURL).Scan(&existingID) == nil && existingID > 0
			if _, execErr := upsertStmt.ExecContext(ctx, u.URL, u.NormalizedURL, u.PathSlug, u.Title, u.PageType, u.ImportSource); execErr != nil {
				return execErr
			}
			if existed {
				res.UpdatedCount++
			} else {
				res.ImportedCount++
			}
		}
		return tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM store_site_urls;").Scan(&res.TotalStored)
	})
	if err != nil {
		return res, err
	}
	res.Message = fmt.Sprintf("%d آدرس جدید ثبت و %d آدرس به‌روزرسانی شد (مجموع صفحات ذخیره‌شده سایت: %d).", res.ImportedCount, res.UpdatedCount, res.TotalStored)
	return res, nil
}

func (r *CategorySEORepository) ListStoreSiteURLs(ctx context.Context, limit int) ([]analytics.StoreSiteURLRecord, int64, error) {
	if limit <= 0 || limit > 50000 {
		limit = 5000
	}
	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM store_site_urls;").Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, url, normalized_url, path_slug, title, page_type, import_source, imported_at
		FROM store_site_urls
		ORDER BY id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]analytics.StoreSiteURLRecord, 0)
	for rows.Next() {
		var u analytics.StoreSiteURLRecord
		if err := rows.Scan(&u.ID, &u.URL, &u.NormalizedURL, &u.PathSlug, &u.Title, &u.PageType, &u.ImportSource, &u.ImportedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (r *CategorySEORepository) ClearStoreSiteURLs(ctx context.Context) (int64, error) {
	res, err := r.db.DB().ExecContext(ctx, "DELETE FROM store_site_urls;")
	if err != nil {
		return 0, err
	}
	aff, _ := res.RowsAffected()
	return aff, nil
}

func (r *CategorySEORepository) SaveContentBrief(ctx context.Context, brief analytics.CategoryContentBrief) (analytics.CategoryContentBrief, error) {
	rawJSON, _ := json.Marshal(brief)
	genBy := brief.GeneratedBy
	if genBy != "ai_assisted" {
		genBy = "local_structured"
	}
	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO category_content_briefs (
			category_id, cluster_name, page_type, target_keyword, existing_url,
			brief_markdown, brief_json, generated_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, brief.CategoryID, brief.ClusterName, brief.PageType, brief.TargetKeyword,
		brief.ExistingURL, brief.BriefMarkdown, string(rawJSON), genBy)
	if err != nil {
		return brief, fmt.Errorf("خطا در ذخیره بریف محتوا: %w", err)
	}
	id, _ := res.LastInsertId()
	brief.ID = id
	return brief, nil
}

func (r *CategorySEORepository) ListContentBriefs(ctx context.Context, categoryID int64, limit int) ([]analytics.CategoryContentBrief, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, brief_json, brief_markdown, generated_by, created_at
		FROM category_content_briefs
		WHERE category_id = ?
		ORDER BY id DESC
		LIMIT ?;
	`, categoryID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]analytics.CategoryContentBrief, 0)
	for rows.Next() {
		var (
			id           int64
			rawJSON      string
			md           string
			genBy        string
			createdAtStr string
		)
		if err := rows.Scan(&id, &rawJSON, &md, &genBy, &createdAtStr); err != nil {
			return nil, err
		}
		var b analytics.CategoryContentBrief
		_ = json.Unmarshal([]byte(rawJSON), &b)
		b.ID = id
		if b.BriefMarkdown == "" {
			b.BriefMarkdown = md
		}
		b.GeneratedBy = genBy
		b.CreatedAt = createdAtStr
		out = append(out, b)
	}
	return out, rows.Err()
}


const categorySEOWeightsSettingKey = "category_seo_weights_json"

func (r *CategorySEORepository) GetCategorySEOWeights(ctx context.Context) (analytics.CategorySEOWeightsConfig, error) {
	def := analytics.DefaultCategorySEOWeights()
	var raw string
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT value FROM app_settings WHERE key = ?;
	`, categorySEOWeightsSettingKey).Scan(&raw)
	if err == sql.ErrNoRows || strings.TrimSpace(raw) == "" {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("خطا در خواندن وزن‌های سئوی دسته‌بندی: %w", err)
	}
	var parsed analytics.CategorySEOWeightsConfig
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return def, nil
	}
	if parsed.TotalWeight() <= 0 {
		return def, nil
	}
	if parsed.MinCoverageForScore < 10 || parsed.MinCoverageForScore > 100 {
		parsed.MinCoverageForScore = def.MinCoverageForScore
	}
	return parsed, nil
}

func (r *CategorySEORepository) SaveCategorySEOWeights(ctx context.Context, cfg analytics.CategorySEOWeightsConfig) error {
	vals := []float64{cfg.SearchVolume, cfg.DemandTrend, cfg.CommercialValue, cfg.ClusterDepth, cfg.AdCompetition, cfg.OrganicSERP}
	for _, v := range vals {
		if v < 0 || v > 100 {
			return fmt.Errorf("هر وزن باید عددی بین ۰ تا ۱۰۰ باشد")
		}
	}
	if cfg.TotalWeight() <= 0 {
		return fmt.Errorf("مجموع وزن‌های سئوی دسته‌بندی باید بزرگ‌تر از صفر باشد")
	}
	if cfg.MinCoverageForScore < 10 || cfg.MinCoverageForScore > 100 {
		return fmt.Errorf("حداقل پوشش داده برای صدور امتیاز باید بین ۱۰ تا ۱۰۰ درصد باشد")
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = r.db.DB().ExecContext(ctx, `
		INSERT INTO app_settings (key, value, category, updated_at)
		VALUES (?, ?, 'category_seo', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		ON CONFLICT(key) DO UPDATE SET
			value = excluded.value,
			category = 'category_seo',
			updated_at = excluded.updated_at;
	`, categorySEOWeightsSettingKey, string(raw))
	return err
}

const aiTaxonomyAdvisorPlanSettingKey = "ai_taxonomy_advisor_plan_json"

func (r *CategorySEORepository) GetAITaxonomyPlan(ctx context.Context) (*analytics.AITaxonomyPlanResult, error) {
	var raw string
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT value FROM app_settings WHERE key = ?;
	`, aiTaxonomyAdvisorPlanSettingKey).Scan(&raw)
	if err == sql.ErrNoRows || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن پیشنهادهای ذخیره‌شده چیدمان دسته‌بندی: %w", err)
	}
	var parsed analytics.AITaxonomyPlanResult
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, nil
	}
	if len(parsed.Suggestions) == 0 {
		return nil, nil
	}
	return &parsed, nil
}

func (r *CategorySEORepository) SaveAITaxonomyPlan(ctx context.Context, plan analytics.AITaxonomyPlanResult) error {
	raw, err := json.Marshal(plan)
	if err != nil {
		return fmt.Errorf("خطا در سریال‌سازی پیشنهادهای چیدمان: %w", err)
	}
	_, err = r.db.DB().ExecContext(ctx, `
		INSERT INTO app_settings (key, value, category, updated_at)
		VALUES (?, ?, 'category_seo', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		ON CONFLICT(key) DO UPDATE SET
			value = excluded.value,
			category = 'category_seo',
			updated_at = excluded.updated_at;
	`, aiTaxonomyAdvisorPlanSettingKey, string(raw))
	return err
}

func (r *CategorySEORepository) ClearAITaxonomyPlan(ctx context.Context) error {
	_, err := r.db.DB().ExecContext(ctx, "DELETE FROM app_settings WHERE key = ?;", aiTaxonomyAdvisorPlanSettingKey)
	return err
}
