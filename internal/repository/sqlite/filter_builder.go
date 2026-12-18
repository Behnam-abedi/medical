package sqlite

import (
	"strings"

	"medmarket-intelligence/internal/domain/common"
)

const relatedKeywordsWithDataSubquery = `(
	SELECT COUNT(DISTINCT pk_d.keyword_id)
	FROM product_keywords pk_d
	WHERE pk_d.product_id = p.id
	  AND pk_d.is_excluded = 0
	  AND EXISTS (
		SELECT 1
		FROM keyword_metrics_history kmh_d
		WHERE kmh_d.keyword_id = pk_d.keyword_id
		  AND kmh_d.data_status = 'data_available'
	  )
)`

const stabilityScoreExpr = `COALESCE(
	psh.stability_score,
	(
		SELECT CAST(json_extract(je.value, '$.rawScore') AS REAL)
		FROM product_score_details psd_st, json_each(psd_st.factors_breakdown_json) je
		WHERE psd_st.score_history_id = psh.id
		  AND json_extract(je.value, '$.key') = 'demand_stability'
		  AND json_extract(je.value, '$.rawScore') IS NOT NULL
		LIMIT 1
	)
)`

const dataCoverageExpr = `COALESCE(psd.available_weight_pct, psh.data_confidence_score)`

type advancedFilterSQLOptions struct {
	// KeywordMode برای صفحه کلمات کلیدی فعال می‌شود تا رقابت، حجم جستجو و قصد خرید روی خود کلمه کلیدی نیز اعمال شود.
	KeywordMode bool
	// SkipTrendAndSeasonalityWhenUnscored در صفحه روندها اجازه می‌دهد فیلترهای وابسته به تحلیل زنده در سرویس نیز بررسی شوند.
	SkipTrendDirection bool
	SkipSeasonality    bool
	SkipLiveMetrics    bool
	CompetitionExprSQL string
}

// appendAdvancedProductFilterSQL شرط‌های فیلتر پیشرفته یکسان را روی کوئری‌های مبتنی بر aliasهای p، ps، psh و psd اضافه می‌کند.
func appendAdvancedProductFilterSQL(
	af *common.AdvancedFilter,
	whereParts *[]string,
	args *[]any,
	opts advancedFilterSQLOptions,
) {
	if af == nil {
		return
	}

	compExpr := opts.CompetitionExprSQL
	if strings.TrimSpace(compExpr) == "" {
		compExpr = latestCompetitionSubquery
	}

	if brand := strings.TrimSpace(af.Brand); brand != "" && brand != "all" {
		if brand == "__empty__" {
			*whereParts = append(*whereParts, "TRIM(p.brand) = '' AND p.brand_id IS NULL")
		} else {
			*whereParts = append(*whereParts, `(
				LOWER(TRIM(p.brand)) = LOWER(TRIM(?))
				OR p.brand_id IN (
					SELECT b.id FROM brands b
					WHERE LOWER(TRIM(b.name)) = LOWER(TRIM(?))
					   OR (TRIM(b.name_fa) <> '' AND LOWER(TRIM(b.name_fa)) = LOWER(TRIM(?)))
				)
				OR LOWER(TRIM(p.brand)) IN (
					SELECT LOWER(TRIM(b2.name_fa)) FROM brands b2
					WHERE LOWER(TRIM(b2.name)) = LOWER(TRIM(?)) AND TRIM(b2.name_fa) <> ''
				)
			)`)
			*args = append(*args, brand, brand, brand, brand)
		}
	}

	if af.UncategorizedOnly {
		*whereParts = append(*whereParts, "(p.category_id IS NULL AND NOT EXISTS (SELECT 1 FROM product_categories pc WHERE pc.product_id = p.id))")
	} else if af.CategoryID != nil && *af.CategoryID > 0 {
		*whereParts = append(*whereParts, "(p.category_id = ? OR EXISTS (SELECT 1 FROM product_categories pc WHERE pc.product_id = p.id AND pc.category_id = ?))")
		*args = append(*args, *af.CategoryID, *af.CategoryID)
	}

	if status := strings.TrimSpace(af.ProcessingStatus); status != "" && status != "all" {
		*whereParts = append(*whereParts, "p.processing_status = ?")
		*args = append(*args, status)
	}

	if stock := strings.TrimSpace(af.StockStatus); stock != "" && stock != "all" {
		*whereParts = append(*whereParts, "COALESCE(ps.stock_status, 'unknown') = ?")
		*args = append(*args, stock)
	}

	switch strings.TrimSpace(af.PriceFilter) {
	case "with_price":
		*whereParts = append(*whereParts, "ps.sell_price IS NOT NULL")
	case "without_price":
		*whereParts = append(*whereParts, "ps.sell_price IS NULL")
	}

	if !opts.SkipTrendDirection {
		if trend := strings.TrimSpace(af.TrendDirection); trend != "" && trend != "all" {
			if trend == "insufficient_data" {
				*whereParts = append(*whereParts, "(psh.id IS NULL OR psh.trend_direction = 'insufficient_data')")
			} else {
				*whereParts = append(*whereParts, "psh.trend_direction = ?")
				*args = append(*args, trend)
			}
		}
	}

	if !opts.SkipSeasonality {
		if seas := strings.TrimSpace(af.SeasonalityStatus); seas != "" && seas != "all" {
			if seas == "insufficient_data" {
				*whereParts = append(*whereParts, "(psh.id IS NULL OR psh.seasonality_status IN ('insufficient_data', 'unknown', ''))")
			} else {
				*whereParts = append(*whereParts, "psh.seasonality_status = ?")
				*args = append(*args, seas)
			}
		}
	}

	if comp := strings.ToLower(strings.TrimSpace(af.Competition)); comp != "" && comp != "all" {
		if opts.KeywordMode {
			*whereParts = append(*whereParts, "(LOWER(COALESCE(kmh.competition, '')) = ? OR "+compExpr+" = ?)")
			*args = append(*args, comp, comp)
		} else {
			*whereParts = append(*whereParts, compExpr+" = ?")
			*args = append(*args, comp)
		}
	}

	if intent := strings.ToLower(strings.TrimSpace(af.PurchaseIntent)); intent != "" && intent != "all" {
		if opts.KeywordMode {
			*whereParts = append(*whereParts, "LOWER(k.intent_type) = ?")
			*args = append(*args, intent)
		} else {
			*whereParts = append(*whereParts, `EXISTS (
				SELECT 1
				FROM product_keywords pk_i
				INNER JOIN keywords k_i ON k_i.id = pk_i.keyword_id
				WHERE pk_i.product_id = p.id
				  AND pk_i.is_excluded = 0
				  AND LOWER(k_i.intent_type) = ?
			)`)
			*args = append(*args, intent)
		}
	}

	if af.MinDemandScore != nil {
		*whereParts = append(*whereParts, "psh.demand_score IS NOT NULL AND psh.demand_score >= ?")
		*args = append(*args, *af.MinDemandScore)
	}
	if af.MaxDemandScore != nil {
		*whereParts = append(*whereParts, "psh.demand_score IS NOT NULL AND psh.demand_score <= ?")
		*args = append(*args, *af.MaxDemandScore)
	}

	if af.MinBusinessScore != nil {
		*whereParts = append(*whereParts, "psh.business_opportunity_score IS NOT NULL AND psh.business_opportunity_score >= ?")
		*args = append(*args, *af.MinBusinessScore)
	}
	if af.MaxBusinessScore != nil {
		*whereParts = append(*whereParts, "psh.business_opportunity_score IS NOT NULL AND psh.business_opportunity_score <= ?")
		*args = append(*args, *af.MaxBusinessScore)
	}

	if af.MinConfidence != nil {
		*whereParts = append(*whereParts, "psh.id IS NOT NULL AND psh.data_confidence_score >= ?")
		*args = append(*args, *af.MinConfidence)
	}
	if af.MaxConfidence != nil {
		*whereParts = append(*whereParts, "psh.id IS NOT NULL AND psh.data_confidence_score <= ?")
		*args = append(*args, *af.MaxConfidence)
	}

	if af.MinDataCoverage != nil {
		*whereParts = append(*whereParts, "psh.id IS NOT NULL AND "+dataCoverageExpr+" IS NOT NULL AND "+dataCoverageExpr+" >= ?")
		*args = append(*args, *af.MinDataCoverage)
	}
	if af.MaxDataCoverage != nil {
		*whereParts = append(*whereParts, "psh.id IS NOT NULL AND "+dataCoverageExpr+" IS NOT NULL AND "+dataCoverageExpr+" <= ?")
		*args = append(*args, *af.MaxDataCoverage)
	}

	if !opts.SkipLiveMetrics {
		if af.MinSearchVolume != nil {
			if opts.KeywordMode {
				*whereParts = append(*whereParts, "COALESCE(kmh.avg_monthly_searches, psh.avg_monthly_searches) IS NOT NULL AND COALESCE(kmh.avg_monthly_searches, psh.avg_monthly_searches) >= ?")
			} else {
				*whereParts = append(*whereParts, "psh.avg_monthly_searches IS NOT NULL AND psh.avg_monthly_searches >= ?")
			}
			*args = append(*args, *af.MinSearchVolume)
		}
		if af.MaxSearchVolume != nil {
			if opts.KeywordMode {
				*whereParts = append(*whereParts, "COALESCE(kmh.avg_monthly_searches, psh.avg_monthly_searches) IS NOT NULL AND COALESCE(kmh.avg_monthly_searches, psh.avg_monthly_searches) <= ?")
			} else {
				*whereParts = append(*whereParts, "psh.avg_monthly_searches IS NOT NULL AND psh.avg_monthly_searches <= ?")
			}
			*args = append(*args, *af.MaxSearchVolume)
		}

		if af.MinQoQGrowth != nil {
			*whereParts = append(*whereParts, "psh.qoq_growth_pct IS NOT NULL AND psh.qoq_growth_pct >= ?")
			*args = append(*args, *af.MinQoQGrowth)
		}
		if af.MaxQoQGrowth != nil {
			*whereParts = append(*whereParts, "psh.qoq_growth_pct IS NOT NULL AND psh.qoq_growth_pct <= ?")
			*args = append(*args, *af.MaxQoQGrowth)
		}

		if af.MinYoYGrowth != nil {
			*whereParts = append(*whereParts, "psh.yoy_growth_pct IS NOT NULL AND psh.yoy_growth_pct >= ?")
			*args = append(*args, *af.MinYoYGrowth)
		}
		if af.MaxYoYGrowth != nil {
			*whereParts = append(*whereParts, "psh.yoy_growth_pct IS NOT NULL AND psh.yoy_growth_pct <= ?")
			*args = append(*args, *af.MaxYoYGrowth)
		}

		if af.MinStabilityScore != nil {
			*whereParts = append(*whereParts, stabilityScoreExpr+" IS NOT NULL AND "+stabilityScoreExpr+" >= ?")
			*args = append(*args, *af.MinStabilityScore)
		}
		if af.MaxStabilityScore != nil {
			*whereParts = append(*whereParts, stabilityScoreExpr+" IS NOT NULL AND "+stabilityScoreExpr+" <= ?")
			*args = append(*args, *af.MaxStabilityScore)
		}
	}

	if af.MinRelatedKeywordsWithData != nil {
		*whereParts = append(*whereParts, relatedKeywordsWithDataSubquery+" >= ?")
		*args = append(*args, *af.MinRelatedKeywordsWithData)
	}
	if af.MaxRelatedKeywordsWithData != nil {
		*whereParts = append(*whereParts, relatedKeywordsWithDataSubquery+" <= ?")
		*args = append(*args, *af.MaxRelatedKeywordsWithData)
	}

	if af.OnlyIncompleteData {
		*whereParts = append(*whereParts, "(psh.id IS NULL OR psh.data_confidence_score < 60 OR psh.demand_score IS NULL OR psh.trend_direction = 'insufficient_data')")
	}

	if af.OnlyWithErrors {
		*whereParts = append(*whereParts, "(p.processing_status = 'failed' OR EXISTS (SELECT 1 FROM error_records er WHERE er.product_id = p.id AND er.status IN ('open', 'retrying')))")
	}
}
