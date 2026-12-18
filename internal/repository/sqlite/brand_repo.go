package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/engine/brand_analyzer"
	"medmarket-intelligence/internal/utils/textutil"
)

// BrandRepository پیاده‌سازی SQLite برای تحلیل برندها و گزارش تحلیلی کلمات کلیدی.
type BrandRepository struct {
	db *Database
}

// NewBrandRepository نمونه جدید مخزن تحلیل برند را می‌سازد.
func NewBrandRepository(db *Database) *BrandRepository {
	return &BrandRepository{db: db}
}

// LoadProductBrandInput اطلاعات یک محصول، برندهای هم‌دسته و متریک‌های واقعی کلیدواژه‌های برندی مرتبط را بارگذاری می‌کند.
func (r *BrandRepository) LoadProductBrandInput(ctx context.Context, productID int64) (analytics.ProductBrandInput, error) {
	var (
		in    analytics.ProductBrandInput
		catID sql.NullInt64
	)
	in.BrandKeywordMap = make(map[string][]analytics.BrandKeywordMetricData)

	err := r.db.DB().QueryRowContext(ctx, `
		SELECT p.id, p.name, p.brand, p.category_id, COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.id = ? AND p.is_merged = 0;
	`, productID).Scan(&in.ProductID, &in.ProductName, &in.ProductBrand, &catID, &in.CategoryName)
	if err != nil {
		if err == sql.ErrNoRows {
			return in, fmt.Errorf("محصول فعالی با شناسه %d یافت نشد", productID)
		}
		return in, err
	}

	// بارگذاری برندهای موجود در همان دسته‌بندی از کاتالوگ واقعی
	if catID.Valid {
		bRows, bErr := r.db.DB().QueryContext(ctx, `
			SELECT DISTINCT TRIM(brand)
			FROM products
			WHERE is_merged = 0 AND category_id = ? AND TRIM(brand) <> ''
			LIMIT 20;
		`, catID.Int64)
		if bErr == nil {
			for bRows.Next() {
				var b string
				if bRows.Scan(&b) == nil {
					in.CatalogBrands = append(in.CatalogBrands, b)
				}
			}
			_ = bRows.Close()
		}
	}

	// بارگذاری کلیدواژه‌های برندی متصل به این محصول + کلیدواژه‌های برندی مرتبط موجود در مخزن
	kwRows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			k.id,
			k.term,
			COALESCE(kmh.id, 0),
			COALESCE(kmh.provider_name, ''),
			COALESCE(kmh.geo_scope, ''),
			COALESCE(kmh.period_start, ''),
			COALESCE(kmh.period_end, ''),
			COALESCE(kmh.data_status, 'no_data'),
			kmh.avg_monthly_searches,
			COALESCE(kmh.fetched_at, '')
		FROM product_keywords pk
		INNER JOIN keywords k ON k.id = pk.keyword_id
		LEFT JOIN keyword_metrics_history kmh ON kmh.id = (
			SELECT km2.id
			FROM keyword_metrics_history km2
			WHERE km2.keyword_id = k.id
			ORDER BY km2.fetched_at DESC, km2.id DESC
			LIMIT 1
		)
		WHERE pk.product_id = ? AND pk.is_excluded = 0 AND (k.is_brand_keyword = 1 OR k.keyword_type = 'brand');
	`, productID)
	if err != nil {
		return in, fmt.Errorf("خطا در خواندن کلیدواژه‌های برندی محصول: %w", err)
	}
	defer kwRows.Close()

	type rawKwRow struct {
		metricHistID int64
		data         analytics.BrandKeywordMetricData
	}
	loaded := make([]rawKwRow, 0)

	for kwRows.Next() {
		var (
			row        rawKwRow
			statusStr  string
			avgVol     sql.NullInt64
			fetchedStr string
		)
		if err := kwRows.Scan(
			&row.data.KeywordID,
			&row.data.Term,
			&row.metricHistID,
			&row.data.ProviderName,
			&row.data.GeoScope,
			&row.data.PeriodStart,
			&row.data.PeriodEnd,
			&statusStr,
			&avgVol,
			&fetchedStr,
		); err != nil {
			return in, err
		}
		row.data.DataStatus = common.DataStatus(statusStr)
		if avgVol.Valid {
			v := avgVol.Int64
			row.data.AvgMonthlySearches = &v
		}
		if fetchedStr != "" {
			row.data.FetchedAt = parseSQLiteTime(fetchedStr)
		}
		loaded = append(loaded, row)
	}
	if err := kwRows.Err(); err != nil {
		return in, err
	}

	extraProbes, _ := r.loadConfirmedBrandProbes(ctx)

	// بارگذاری نقاط ماهانه واقعی برای محاسبه درصد رشد برند
	for i := range loaded {
		if loaded[i].metricHistID > 0 {
			mvs, mvErr := r.loadMonthlyVolumes(ctx, loaded[i].metricHistID)
			if mvErr == nil {
				loaded[i].data.MonthlyVolumes = mvs
			}
		}

		matchedBrand := detectBrandKeyFromTermWithProbes(loaded[i].data.Term, in.ProductBrand, extraProbes)
		if matchedBrand != "" {
			in.BrandKeywordMap[matchedBrand] = append(in.BrandKeywordMap[matchedBrand], loaded[i].data)
		}
	}

	return in, nil
}

// ListProductIDsForBrandAnalysis شناسه‌های محصولات فعال برای اجرای تحلیل دسته‌ای برندها را برمی‌گرداند.
func (r *BrandRepository) ListProductIDsForBrandAnalysis(ctx context.Context, limit int) ([]int64, error) {
	if limit <= 0 || limit > 20000 {
		limit = 2000
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id FROM products
		WHERE is_merged = 0
		ORDER BY id ASC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0, minInt(limit, 512))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SaveBrandMetricsBatch رکوردهای تحلیل برند را به‌صورت Append-Only در brand_metrics_history ذخیره می‌کند.
func (r *BrandRepository) SaveBrandMetricsBatch(ctx context.Context, records []analytics.BrandMetricHistory) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}

	saved := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO brand_metrics_history (
				product_id, brand_name, snapshot_id, provider_name,
				comparison_group_id, period_start, period_end, geo_scope,
				data_status, demand_metric, growth_pct, data_confidence, fetched_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, rec := range records {
			var snapID sql.NullInt64
			if rec.SnapshotID != nil && *rec.SnapshotID > 0 {
				snapID = sql.NullInt64{Int64: *rec.SnapshotID, Valid: true}
			}

			var demandVal, growthVal sql.NullFloat64
			status := rec.DataStatus
			if status == "" {
				status = common.DataStatusNoData
			}
			if status == common.DataStatusAvailable && rec.DemandMetric != nil {
				demandVal = sql.NullFloat64{Float64: *rec.DemandMetric, Valid: true}
				if rec.GrowthPct != nil {
					growthVal = sql.NullFloat64{Float64: *rec.GrowthPct, Valid: true}
				}
			} else {
				status = common.DataStatusNoData
			}

			fetched := rec.FetchedAt
			if fetched.IsZero() {
				fetched = time.Now().UTC()
			}

			provider := strings.TrimSpace(rec.ProviderName)
			if provider == "" {
				provider = "brand_analyzer"
			}
			geo := strings.TrimSpace(rec.GeoScope)
			if geo == "" {
				geo = "IR"
			}

			if _, execErr := stmt.ExecContext(
				ctx,
				rec.ProductID,
				strings.TrimSpace(rec.BrandName),
				snapID,
				provider,
				strings.TrimSpace(rec.ComparisonGroupID),
				strings.TrimSpace(rec.PeriodStart),
				strings.TrimSpace(rec.PeriodEnd),
				geo,
				string(status),
				demandVal,
				growthVal,
				rec.DataConfidence,
				fetched.UTC().Format("2006-01-02T15:04:05.000Z"),
			); execErr != nil {
				return fmt.Errorf("خطا در ثبت تاریخچه برند %q: %w", rec.BrandName, execErr)
			}
			saved++
		}
		return nil
	})
	return saved, err
}

// ListBrandHistoryForProduct آخرین رکوردهای ثبت‌شده تحلیل برند برای یک محصول مشخص را برمی‌گرداند.
func (r *BrandRepository) ListBrandHistoryForProduct(ctx context.Context, productID int64) ([]analytics.BrandMetricHistory, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			bm.id, bm.product_id, bm.brand_name, bm.snapshot_id, bm.provider_name,
			bm.comparison_group_id, bm.period_start, bm.period_end, bm.geo_scope,
			bm.data_status, bm.demand_metric, bm.growth_pct, bm.data_confidence, bm.fetched_at
		FROM brand_metrics_history bm
		INNER JOIN (
			SELECT brand_name, MAX(id) AS max_id
			FROM brand_metrics_history
			WHERE product_id = ?
			GROUP BY LOWER(TRIM(brand_name))
		) latest ON latest.max_id = bm.id
		ORDER BY CASE WHEN bm.demand_metric IS NULL THEN 1 ELSE 0 END ASC, bm.demand_metric DESC, bm.brand_name ASC;
	`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]analytics.BrandMetricHistory, 0)
	for rows.Next() {
		var (
			rec        analytics.BrandMetricHistory
			snapID     sql.NullInt64
			statusStr  string
			demandVal  sql.NullFloat64
			growthVal  sql.NullFloat64
			fetchedStr string
		)
		if err := rows.Scan(
			&rec.ID,
			&rec.ProductID,
			&rec.BrandName,
			&snapID,
			&rec.ProviderName,
			&rec.ComparisonGroupID,
			&rec.PeriodStart,
			&rec.PeriodEnd,
			&rec.GeoScope,
			&statusStr,
			&demandVal,
			&growthVal,
			&rec.DataConfidence,
			&fetchedStr,
		); err != nil {
			return nil, err
		}
		if snapID.Valid {
			v := snapID.Int64
			rec.SnapshotID = &v
		}
		rec.DataStatus = common.DataStatus(statusStr)
		if demandVal.Valid {
			v := demandVal.Float64
			rec.DemandMetric = &v
		}
		if growthVal.Valid {
			v := growthVal.Float64
			rec.GrowthPct = &v
		}
		rec.FetchedAt = parseSQLiteTime(fetchedStr)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ListAggregatedBrands نمای تجمعی تمام برندهای بازار (از جدول رسمی brands + کاتالوگ محصولات + تاریخچه brand_metrics_history + کلیدواژه‌های برندی) را با کنترل قابلیت مقایسه برمی‌گرداند.
func (r *BrandRepository) ListAggregatedBrands(ctx context.Context, query analytics.BrandListQuery) (analytics.BrandComparisonResult, error) {
	limit := query.Limit
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}

	extraProbes, confirmedFaByKey := r.loadConfirmedBrandProbes(ctx)

	type brandAgg struct {
		canonicalName            string
		productCount             int64
		keywordCount             int
		providerName             string
		geoScope                 string
		periodStart              string
		periodEnd                string
		sourceSignatures         map[string]struct{}
		hasData                  bool
		uniqueKeywordDemand      float64
		uniqueKeywordDemandCount int
		demandMax                float64
		hasDemandMax             bool
		growthSum                float64
		growthCount              int
		confSum                  float64
		confCount                int
		latestFetched            string
	}

	aggMap := make(map[string]*brandAgg)
	aliasKeyToMainKey := make(map[string]string)
	canonicalByMainKey := make(map[string]string)

	resolveCanonicalKey := func(rawName string) (string, string) {
		canon := brand_analyzer.CanonicalizeBrand(rawName)
		if canon == "" {
			return "", ""
		}
		k := strings.ToLower(textutil.NormalizePersian(canon))
		if mapped, ok := aliasKeyToMainKey[k]; ok {
			if cName, cOK := canonicalByMainKey[mapped]; cOK && cName != "" {
				return mapped, cName
			}
			if existing, exOK := aggMap[mapped]; exOK {
				return mapped, existing.canonicalName
			}
		}
		return k, canon
	}

	getOrCreate := func(rawName string) *brandAgg {
		key, canon := resolveCanonicalKey(rawName)
		if key == "" || canon == "" {
			return nil
		}
		if existing, ok := aggMap[key]; ok {
			return existing
		}
		entry := &brandAgg{
			canonicalName:    canon,
			sourceSignatures: make(map[string]struct{}),
		}
		aggMap[key] = entry
		return entry
	}
	recordSource := func(entry *brandAgg, prov, geo, pStart, pEnd string) {
		if prov == "" && geo == "" && pStart == "" && pEnd == "" {
			return
		}
		sig := prov + "|" + geo + "|" + pStart + "|" + pEnd
		entry.sourceSignatures[sig] = struct{}{}
		if len(entry.sourceSignatures) == 1 {
			entry.providerName = prov
			entry.geoScope = geo
			entry.periodStart = pStart
			entry.periodEnd = pEnd
		} else {
			entry.providerName = "mixed"
			entry.geoScope = "mixed"
			entry.periodStart = ""
			entry.periodEnd = ""
		}
	}

	// ۰. ساخت دیکشنری نگاشت از جدول رسمی brands (بدون افزودن برندهای ۰ محصوله به خروجی)
	masterBrandIDToName := make(map[int64]string)
	masterRows, mErr := r.db.DB().QueryContext(ctx, `
		SELECT id, name, name_fa, aliases_json
		FROM brands
		WHERE status <> 'inactive';
	`)
	if mErr == nil {
		for masterRows.Next() {
			var (
				bid         int64
				bName, bFA  string
				aliasesJSON string
			)
			if masterRows.Scan(&bid, &bName, &bFA, &aliasesJSON) != nil {
				continue
			}
			canon := brand_analyzer.CanonicalizeBrand(bName)
			if canon == "" {
				continue
			}
			mainKey := strings.ToLower(textutil.NormalizePersian(canon))
			if mainKey == "" {
				continue
			}
			masterBrandIDToName[bid] = canon
			canonicalByMainKey[mainKey] = canon
			aliasKeyToMainKey[mainKey] = mainKey
			if normRaw := strings.ToLower(textutil.NormalizePersian(bName)); normRaw != "" {
				aliasKeyToMainKey[normRaw] = mainKey
			}
			if strings.TrimSpace(bFA) != "" {
				confirmedFaByKey[mainKey] = strings.TrimSpace(bFA)
				if normFA := strings.ToLower(textutil.NormalizePersian(bFA)); normFA != "" {
					aliasKeyToMainKey[normFA] = mainKey
				}
			}
			for _, al := range decodeAliasesJSON(aliasesJSON) {
				if normAl := strings.ToLower(textutil.NormalizePersian(al)); normAl != "" {
					aliasKeyToMainKey[normAl] = mainKey
				}
			}
		}
		_ = masterRows.Close()
	}

	// ۱. شمارش دقیق محصولات فعال متصل به هر برند (چه از طریق brand_id و چه فیلد متنی brand)
	prodRows, err := r.db.DB().QueryContext(ctx, `
		SELECT brand_id, TRIM(COALESCE(brand, '')), COUNT(*)
		FROM products
		WHERE is_merged = 0 AND (brand_id IS NOT NULL OR TRIM(COALESCE(brand, '')) <> '')
		GROUP BY brand_id, LOWER(TRIM(COALESCE(brand, '')));
	`)
	if err != nil {
		return analytics.BrandComparisonResult{}, fmt.Errorf("خطا در خواندن برندهای کاتالوگ: %w", err)
	}
	for prodRows.Next() {
		var (
			bid   sql.NullInt64
			bName string
			cnt   int64
		)
		if scanErr := prodRows.Scan(&bid, &bName, &cnt); scanErr != nil {
			_ = prodRows.Close()
			return analytics.BrandComparisonResult{}, scanErr
		}
		if bid.Valid {
			if masterName, ok := masterBrandIDToName[bid.Int64]; ok {
				if entry := getOrCreate(masterName); entry != nil {
					entry.productCount += cnt
					continue
				}
			}
		}
		if strings.TrimSpace(bName) != "" {
			if entry := getOrCreate(bName); entry != nil {
				entry.productCount += cnt
			}
		}
	}
	_ = prodRows.Close()

	// ۲. آخرین رکوردهای تحلیل‌شده برند در brand_metrics_history (فقط محصولات فعال غیرمدغم)
	histWhere := []string{"p.is_merged = 0"}
	histArgs := make([]any, 0, 2)
	if p := strings.TrimSpace(query.ProviderName); p != "" && p != "all" {
		histWhere = append(histWhere, "bm.provider_name = ?")
		histArgs = append(histArgs, p)
	}
	if g := strings.TrimSpace(query.GeoScope); g != "" && g != "all" {
		histWhere = append(histWhere, "bm.geo_scope = ?")
		histArgs = append(histArgs, g)
	}

	histRows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			bm.brand_name, bm.provider_name, bm.geo_scope, bm.period_start, bm.period_end,
			bm.data_status, bm.demand_metric, bm.growth_pct, bm.data_confidence, bm.fetched_at
		FROM brand_metrics_history bm
		INNER JOIN products p ON p.id = bm.product_id AND p.is_merged = 0
		INNER JOIN (
			SELECT bm2.product_id, LOWER(TRIM(bm2.brand_name)) AS bkey, MAX(bm2.id) AS max_id
			FROM brand_metrics_history bm2
			INNER JOIN products p2 ON p2.id = bm2.product_id AND p2.is_merged = 0
			GROUP BY bm2.product_id, LOWER(TRIM(bm2.brand_name))
		) latest ON latest.max_id = bm.id
		WHERE `+strings.Join(histWhere, " AND ")+`;
	`, histArgs...)
	if err != nil {
		return analytics.BrandComparisonResult{}, fmt.Errorf("خطا در خواندن تاریخچه برندها: %w", err)
	}
	for histRows.Next() {
		var (
			bName, prov, geo, pStart, pEnd, statusStr, fetchedStr string
			demandVal, growthVal                                  sql.NullFloat64
			conf                                                  float64
		)
		if scanErr := histRows.Scan(&bName, &prov, &geo, &pStart, &pEnd, &statusStr, &demandVal, &growthVal, &conf, &fetchedStr); scanErr != nil {
			_ = histRows.Close()
			return analytics.BrandComparisonResult{}, scanErr
		}
		hasRealDemand := statusStr == string(common.DataStatusAvailable) && demandVal.Valid
		histKey, _ := resolveCanonicalKey(bName)
		if histKey == "" {
			continue
		}
		entry, alreadyInCatalog := aggMap[histKey]
		if !alreadyInCatalog && !hasRealDemand {
			// از ساختن ردیف‌های کاذب ۰ محصوله و بدون داده (ناشی از قوانین خانواده رقیب) در صفحه برندها جلوگیری می‌شود
			continue
		}
		if entry == nil {
			entry = getOrCreate(bName)
		}
		if entry == nil {
			continue
		}
		if fetchedStr > entry.latestFetched {
			entry.latestFetched = fetchedStr
		}
		if statusStr == string(common.DataStatusAvailable) && demandVal.Valid {
			entry.hasData = true
			if !entry.hasDemandMax || demandVal.Float64 > entry.demandMax {
				entry.demandMax = demandVal.Float64
				entry.hasDemandMax = true
			}
			entry.confSum += conf
			entry.confCount++
			recordSource(entry, prov, geo, pStart, pEnd)
			if growthVal.Valid {
				entry.growthSum += growthVal.Float64
				entry.growthCount++
			}
		}
	}
	_ = histRows.Close()

	// ۳. شمارش و تجمیع بدون تکرار کلیدواژه‌های برندی متصل به محصولات فعال (جلوگیری از دوباره‌شماری کلیدواژه‌های مشترک)
	kwFilterWhere := []string{"(k.is_brand_keyword = 1 OR k.keyword_type = 'brand')"}
	kwFilterArgs := make([]any, 0, 2)
	if p := strings.TrimSpace(query.ProviderName); p != "" && p != "all" {
		kwFilterWhere = append(kwFilterWhere, "(kmh.provider_name IS NULL OR kmh.provider_name = ?)")
		kwFilterArgs = append(kwFilterArgs, p)
	}
	if g := strings.TrimSpace(query.GeoScope); g != "" && g != "all" {
		kwFilterWhere = append(kwFilterWhere, "(kmh.geo_scope IS NULL OR kmh.geo_scope = ?)")
		kwFilterArgs = append(kwFilterArgs, g)
	}

	kwRows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			k.id,
			k.term,
			COALESCE(kmh.provider_name, ''),
			COALESCE(kmh.geo_scope, ''),
			COALESCE(kmh.period_start, ''),
			COALESCE(kmh.period_end, ''),
			COALESCE(kmh.data_status, 'no_data'),
			kmh.avg_monthly_searches
		FROM keywords k
		LEFT JOIN keyword_metrics_history kmh ON kmh.id = (
			SELECT km2.id
			FROM keyword_metrics_history km2
			WHERE km2.keyword_id = k.id
			ORDER BY km2.fetched_at DESC, km2.id DESC
			LIMIT 1
		)
		WHERE `+strings.Join(kwFilterWhere, " AND ")+`
		  AND EXISTS (
			SELECT 1
			FROM product_keywords pk
			INNER JOIN products p ON p.id = pk.product_id AND p.is_merged = 0
			WHERE pk.keyword_id = k.id AND pk.is_excluded = 0
		  );
	`, kwFilterArgs...)
	if err == nil {
		for kwRows.Next() {
			var (
				kwID                            int64
				term, prov, geo, pStart, pEnd   string
				statusStr                       string
				avgVol                          sql.NullInt64
			)
			if kwRows.Scan(&kwID, &term, &prov, &geo, &pStart, &pEnd, &statusStr, &avgVol) == nil {
				key := detectBrandKeyFromTermWithProbes(term, "", extraProbes)
				if key != "" {
					if entry, ok := aggMap[key]; ok {
						entry.keywordCount++
						if statusStr == string(common.DataStatusAvailable) && avgVol.Valid {
							entry.hasData = true
							entry.uniqueKeywordDemand += float64(avgVol.Int64)
							entry.uniqueKeywordDemandCount++
							recordSource(entry, prov, geo, pStart, pEnd)
						}
					}
				}
			}
		}
		_ = kwRows.Close()
	}

	searchNorm := textutil.NormalizePersian(query.Search)
	items := make([]analytics.BrandAnalysisItem, 0, len(aggMap))

	for key, entry := range aggMap {
		faName := confirmedFaByKey[key]
		if faName == "" {
			faName = brand_analyzer.LookupPersianName(entry.canonicalName)
		}
		if searchNorm != "" {
			if !strings.Contains(textutil.NormalizePersian(entry.canonicalName), searchNorm) &&
				!strings.Contains(textutil.NormalizePersian(faName), searchNorm) {
				continue
			}
		}

		var demandPtr *float64
		var growthPtr *float64
		var conf float64
		status := string(common.DataStatusNoData)

		if entry.hasData {
			var rawDemand float64
			hasDemand := false
			if entry.uniqueKeywordDemandCount > 0 {
				rawDemand = entry.uniqueKeywordDemand
				hasDemand = true
			} else if entry.hasDemandMax {
				rawDemand = entry.demandMax
				hasDemand = true
			}
			if hasDemand {
				d := math.Round(rawDemand*10) / 10
				demandPtr = &d
				status = string(common.DataStatusAvailable)
				if entry.confCount > 0 {
					conf = math.Round((entry.confSum/float64(entry.confCount))*10) / 10
				} else {
					conf = 55
				}
				if entry.growthCount > 0 {
					g := math.Round((entry.growthSum/float64(entry.growthCount))*10) / 10
					growthPtr = &g
				}
			}
		}

		isGrowing, recStatus, recReason := brand_analyzer.ClassifyRecommendation(demandPtr, growthPtr, conf)

		if query.OnlyWithData && status != string(common.DataStatusAvailable) {
			continue
		}
		if query.OnlyGrowing && !isGrowing {
			continue
		}
		if query.OnlyRecommended && recStatus != "recommended" {
			continue
		}

		items = append(items, analytics.BrandAnalysisItem{
			BrandName:            entry.canonicalName,
			BrandFA:              faName,
			ProductCount:         entry.productCount,
			KeywordCount:         entry.keywordCount,
			ProviderName:         entry.providerName,
			GeoScope:             entry.geoScope,
			PeriodStart:          entry.periodStart,
			PeriodEnd:            entry.periodEnd,
			DataStatus:           status,
			DemandMetric:         demandPtr,
			GrowthPct:            growthPtr,
			DataConfidence:       conf,
			IsGrowing:            isGrowing,
			RecommendationStatus: recStatus,
			RecommendationReason: recReason,
			FetchedAt:            entry.latestFetched,
		})
	}

	comp := brand_analyzer.BuildBrandComparison("تحلیل و مقایسه برندهای بازار تجهیزات پزشکی", nil, items)
	if len(comp.Brands) > limit {
		comp.Brands = comp.Brands[:limit]
	}
	return comp, nil
}

// GetKeywordAnalyticsSummary گزارش تحلیلی جامع کلمات کلیدی (توزیع قصد کاربر، پوشش داده و برترین عبارات واقعی) را تولید می‌کند.
func (r *BrandRepository) GetKeywordAnalyticsSummary(ctx context.Context, topLimit int) (analytics.KeywordAnalyticsSummary, error) {
	if topLimit <= 0 || topLimit > 50 {
		topLimit = 15
	}

	summary := analytics.KeywordAnalyticsSummary{
		IntentBreakdown:       make([]analytics.KeywordGroupStat, 0),
		TypeBreakdown:         make([]analytics.KeywordGroupStat, 0),
		TopKeywords:           make([]analytics.ProductKeywordView, 0),
		TopCommercialKeywords: make([]analytics.ProductKeywordView, 0),
		TopBrandKeywords:      make([]analytics.ProductKeywordView, 0),
	}

	const statusSQL = `
		WITH latest_km AS (
			SELECT kmh.keyword_id, kmh.data_status, kmh.avg_monthly_searches
			FROM keyword_metrics_history kmh
			INNER JOIN (
				SELECT keyword_id, MAX(id) AS max_id
				FROM keyword_metrics_history
				GROUP BY keyword_id
			) l ON l.max_id = kmh.id
		)
		SELECT
			COUNT(k.id),
			COALESCE(SUM(CASE WHEN lkm.data_status = 'data_available' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN lkm.data_status = 'no_data' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN lkm.data_status = 'fetch_error' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN lkm.keyword_id IS NULL THEN 1 ELSE 0 END), 0)
		FROM keywords k
		LEFT JOIN latest_km lkm ON lkm.keyword_id = k.id;
	`
	if err := r.db.DB().QueryRowContext(ctx, statusSQL).Scan(
		&summary.TotalUniqueKeywords,
		&summary.WithDataCount,
		&summary.NoDataCount,
		&summary.FetchErrorCount,
		&summary.NotFetchedCount,
	); err != nil {
		return summary, fmt.Errorf("خطا در محاسبه آمار پوشش کلمات کلیدی: %w", err)
	}

	if summary.TotalUniqueKeywords > 0 {
		summary.DataCoveragePct = math.Round((float64(summary.WithDataCount)/float64(summary.TotalUniqueKeywords))*1000) / 10
	}

	loadGroupBreakdown := func(col string) ([]analytics.KeywordGroupStat, error) {
		q := fmt.Sprintf(`
			WITH latest_km AS (
				SELECT kmh.keyword_id, kmh.data_status, kmh.avg_monthly_searches
				FROM keyword_metrics_history kmh
				INNER JOIN (
					SELECT keyword_id, MAX(id) AS max_id
					FROM keyword_metrics_history
					GROUP BY keyword_id
				) l ON l.max_id = kmh.id
			)
			SELECT
				k.%s,
				COUNT(k.id),
				COALESCE(SUM(CASE WHEN lkm.data_status = 'data_available' THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN lkm.data_status = 'no_data' THEN 1 ELSE 0 END), 0),
				SUM(CASE WHEN lkm.data_status = 'data_available' AND lkm.avg_monthly_searches IS NOT NULL THEN lkm.avg_monthly_searches ELSE NULL END)
			FROM keywords k
			LEFT JOIN latest_km lkm ON lkm.keyword_id = k.id
			GROUP BY k.%s
			ORDER BY COUNT(k.id) DESC;
		`, col, col)

		rows, qErr := r.db.DB().QueryContext(ctx, q)
		if qErr != nil {
			return nil, qErr
		}
		defer rows.Close()

		out := make([]analytics.KeywordGroupStat, 0)
		for rows.Next() {
			var (
				st     analytics.KeywordGroupStat
				volSum sql.NullInt64
			)
			if sErr := rows.Scan(&st.Key, &st.KeywordCount, &st.WithDataCount, &st.NoDataCount, &volSum); sErr != nil {
				return nil, sErr
			}
			if volSum.Valid {
				v := volSum.Int64
				st.TotalVolume = &v
			}
			out = append(out, st)
		}
		return out, rows.Err()
	}

	var err error
	if summary.IntentBreakdown, err = loadGroupBreakdown("intent_type"); err != nil {
		return summary, err
	}
	if summary.TypeBreakdown, err = loadGroupBreakdown("keyword_type"); err != nil {
		return summary, err
	}

	kwRepo := NewKeywordRepository(r.db)

	if topAll, err := kwRepo.List(ctx, analytics.KeywordListQuery{
		DataStatus: "data_available",
		SortBy:     "volume",
		SortDir:    "desc",
		Page:       1,
		PageSize:   topLimit,
	}); err == nil {
		summary.TopKeywords = topAll.Items
	}

	if topComm, err := kwRepo.List(ctx, analytics.KeywordListQuery{
		DataStatus: "data_available",
		IntentType: "transactional",
		SortBy:     "volume",
		SortDir:    "desc",
		Page:       1,
		PageSize:   topLimit,
	}); err == nil {
		summary.TopCommercialKeywords = topComm.Items
	}

	if topBrand, err := kwRepo.List(ctx, analytics.KeywordListQuery{
		DataStatus: "data_available",
		OnlyBrand:  true,
		SortBy:     "volume",
		SortDir:    "desc",
		Page:       1,
		PageSize:   topLimit,
	}); err == nil {
		summary.TopBrandKeywords = topBrand.Items
	}

	return summary, nil
}

func (r *BrandRepository) loadMonthlyVolumes(ctx context.Context, metricHistID int64) ([]analytics.KeywordMonthlyVolume, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, metric_history_id, keyword_id, year_month, search_volume, data_status
		FROM keyword_monthly_volumes
		WHERE metric_history_id = ?
		ORDER BY year_month ASC;
	`, metricHistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]analytics.KeywordMonthlyVolume, 0)
	for rows.Next() {
		var (
			mv    analytics.KeywordMonthlyVolume
			vol   sql.NullInt64
			stStr string
		)
		if err := rows.Scan(&mv.ID, &mv.MetricHistoryID, &mv.KeywordID, &mv.YearMonth, &vol, &stStr); err != nil {
			return nil, err
		}
		if vol.Valid {
			v := vol.Int64
			mv.SearchVolume = &v
		}
		mv.DataStatus = common.DataStatus(stStr)
		out = append(out, mv)
	}
	return out, rows.Err()
}

func (r *BrandRepository) loadConfirmedBrandProbes(ctx context.Context) ([]brandProbe, map[string]string) {
	probes := make([]brandProbe, 0)
	faByKey := make(map[string]string)

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT name, name_fa, aliases_json
		FROM brands
		WHERE status = 'confirmed';
	`)
	if err != nil {
		return probes, faByKey
	}
	defer rows.Close()

	for rows.Next() {
		var name, nameFA, aliasesJSON string
		if rows.Scan(&name, &nameFA, &aliasesJSON) != nil {
			continue
		}
		canon := brand_analyzer.CanonicalizeBrand(name)
		if canon == "" {
			continue
		}
		key := strings.ToLower(textutil.NormalizePersian(canon))
		if key == "" {
			continue
		}
		if strings.TrimSpace(nameFA) != "" {
			faByKey[key] = strings.TrimSpace(nameFA)
		}
		addProbe := func(raw string) {
			norm := textutil.NormalizePersian(raw)
			if norm != "" {
				probes = append(probes, brandProbe{normAlias: norm, canonicalKey: key})
			}
		}
		addProbe(name)
		addProbe(nameFA)
		for _, alias := range decodeAliasesJSON(aliasesJSON) {
			addProbe(alias)
		}
	}
	return probes, faByKey
}

func detectBrandKeyFromTerm(term string, fallbackBrand string) string {
	return detectBrandKeyFromTermWithProbes(term, fallbackBrand, nil)
}

func detectBrandKeyFromTermWithProbes(term string, fallbackBrand string, extraProbes []brandProbe) string {
	normTerm := textutil.NormalizePersian(term)
	if normTerm == "" {
		return ""
	}
	padded := " " + normTerm + " "

	// ۱. بررسی تطابق با برندهای تأییدشده در جدول رسمی brands
	for _, b := range extraProbes {
		if b.normAlias != "" && strings.Contains(padded, " "+b.normAlias+" ") {
			return b.canonicalKey
		}
	}

	// ۲. بررسی تطابق با برندهای شناخته‌شده پزشکی
	if canon := brand_analyzer.CanonicalizeBrand(term); canon != term {
		return strings.ToLower(textutil.NormalizePersian(canon))
	}

	// ۳. بررسی وجود نام یکی از برندهای شناخته‌شده درون عبارت (مثلاً «خرید فشارسنج امرن»)
	for _, b := range knownBrandProbeList {
		if strings.Contains(padded, " "+b.normAlias+" ") {
			return b.canonicalKey
		}
	}

	// ۴. بررسی وجود صریح نام برند fallback (لاتین یا فارسی) درون کلیدواژه — بدون نسبت‌دادن اشتباه در صورت نبود نام برند
	if fb := brand_analyzer.CanonicalizeBrand(fallbackBrand); fb != "" {
		fbNorm := textutil.NormalizePersian(fb)
		if fbNorm != "" && strings.Contains(padded, " "+fbNorm+" ") {
			return strings.ToLower(fbNorm)
		}
		if fa := brand_analyzer.LookupPersianName(fb); fa != "" {
			faNorm := textutil.NormalizePersian(fa)
			if faNorm != "" && strings.Contains(padded, " "+faNorm+" ") {
				return strings.ToLower(fbNorm)
			}
		}
	}
	return ""
}

type brandProbe struct {
	normAlias    string
	canonicalKey string
}

var knownBrandProbeList = []brandProbe{
	{"omron", "omron"}, {"امرن", "omron"}, {"عمرون", "omron"},
	{"beurer", "beurer"}, {"بیورر", "beurer"},
	{"microlife", "microlife"}, {"میکرولایف", "microlife"},
	{"rossmax", "rossmax"}, {"روسماکس", "rossmax"},
	{"yuwell", "yuwell"}, {"یوول", "yuwell"},
	{"zenithmed", "zenithmed"}, {"زنیت مد", "zenithmed"},
	{"littmann", "littmann"}, {"لیتمن", "littmann"},
	{"riester", "riester"}, {"ریستر", "riester"},
	{"accu-chek", "accu-chek"}, {"اکیوچک", "accu-chek"},
	{"glucocard", "glucocard"}, {"گلوکوکارت", "glucocard"},
	{"easygluco", "easygluco"}, {"ایزی گلوکو", "easygluco"},
	{"citizen", "citizen"}, {"سیتیزن", "citizen"},
	{"b.well", "b.well"}, {"بی ول", "b.well"},
	{"welch allyn", "welch allyn"}, {"ولش الن", "welch allyn"},
	{"longfian", "longfian"}, {"لانگفیان", "longfian"},
	{"nidek", "nidek"}, {"نایدک", "nidek"},
	{"choicemmed", "choicemmed"}, {"چویس مد", "choicemmed"},
	{"jumper", "jumper"}, {"جامپر", "jumper"},
	{"apex", "apex"}, {"اپکس", "apex"},
	{"empex", "empex"}, {"امپکس", "empex"},
	{"saadat", "saadat"}, {"سعادت", "saadat"},
	{"soha", "soha"}, {"سها", "soha"},
}