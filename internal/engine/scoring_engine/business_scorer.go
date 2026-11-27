package scoring_engine

import (
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

const (
	BizFactorDemandStrength   = "biz_demand_strength"
	BizFactorGrowthMomentum   = "biz_growth_momentum"
	BizFactorProfitMargin     = "biz_profit_margin"
	BizFactorCompetitionGap   = "biz_competition_gap"
	BizFactorMarketStability  = "biz_market_stability"
)

var orderedBusinessFactors = []factorDef{
	{BizFactorDemandStrength, "قدرت تقاضای بازار (Demand Score)", 30},
	{BizFactorGrowthMomentum, "شتاب رشد تعدیل‌شده", 20},
	{BizFactorProfitMargin, "حاشیه سود واقعی ثبت‌شده", 20},
	{BizFactorCompetitionGap, "شکاف رقابت و عرضه", 15},
	{BizFactorMarketStability, "پایداری و غیرفصلی بودن", 15},
}

// DefaultBusinessWeights وزن‌های استاندارد ۵ معیار امتیاز فرصت تجاری را برمی‌گرداند (جمع ۱۰۰).
func DefaultBusinessWeights() map[string]float64 {
	m := make(map[string]float64, len(orderedBusinessFactors))
	for _, f := range orderedBusinessFactors {
		m[f.key] = f.defW
	}
	return m
}

// CalculateBusinessOpportunity امتیاز فرصت تجاری (۰ تا ۱۰۰) را صرفاً بر پایه داده‌های واقعی محاسبه می‌کند.
// قوانین کلیدی:
// ۱. اگر DemandScore به دلیل ناکافی بودن داده nil باشد، امتیاز فرصت تجاری نیز nil و وضعیت insufficient_data خواهد بود.
// ۲. اگر قیمت خرید یا فروش ثبت نشده باشد، معیار حاشیه سود هرگز صفر نمی‌شود؛ وزن آن حذف و بین معیارهای موجود بازتوزیع می‌شود.
func (s *Scorer) CalculateBusinessOpportunity(
	in analytics.ProductScoreInput,
	demandRes analytics.ProductScoreResult,
) analytics.BusinessOpportunityBreakdown {
	bizWeights := in.ScoringVersion.BusinessWeights
	if len(bizWeights) == 0 {
		bizWeights = DefaultBusinessWeights()
	}

	out := analytics.BusinessOpportunityBreakdown{
		Status:          "insufficient_data",
		Tier:            "insufficient_data",
		ExcludedFactors: make([]string, 0),
		Factors:         make([]analytics.ScoreFactorBreakdown, 0, len(orderedBusinessFactors)),
		PositiveReasons: make([]string, 0),
		NegativeReasons: make([]string, 0),
	}

	// محاسبه حاشیه سود واقعی صرفاً در صورت وجود هر دو قیمت خرید و فروش معتبر (>0)
	var marginPctPtr *float64
	if in.Commercial.BuyPrice != nil && in.Commercial.SellPrice != nil &&
		*in.Commercial.BuyPrice > 0 && *in.Commercial.SellPrice > 0 {
		sell := float64(*in.Commercial.SellPrice)
		buy := float64(*in.Commercial.BuyPrice)
		margin := round1(((sell - buy) / sell) * 100.0)
		marginPctPtr = &margin
		out.ProfitMarginPct = marginPctPtr
	}

	totalConfigured := 0.0
	availableWeightSum := 0.0

	for _, def := range orderedBusinessFactors {
		baseW := bizWeights[def.key]
		if baseW <= 0 {
			continue
		}
		totalConfigured += baseW

		fb := analytics.ScoreFactorBreakdown{
			Key:        def.key,
			LabelFA:    def.labelFA,
			BaseWeight: baseW,
		}

		switch def.key {
		case BizFactorDemandStrength:
			if demandRes.DemandScore != nil {
				sc := clamp100(*demandRes.DemandScore)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%.1f از ۱۰۰", sc)
				fb.Note = "بر پایه امتیاز تقاضای تاییدشده (Demand Score)"
			} else {
				fb.Note = "امتیاز تقاضا به دلیل داده ناکافی محاسبه نشده است"
			}

		case BizFactorGrowthMomentum:
			growthVal := chooseBestGrowth(in.TrendAnalysis.AdjustedQoQGrowthPct, in.TrendAnalysis.AdjustedYoYGrowthPct)
			if growthVal != nil {
				sc := scoreGrowthPct(*growthVal)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%+.1f٪ (تعدیل‌شده)", *growthVal)
				fb.Note = "ترکیب وزن‌دار رشد فصلی و سالانه تعدیل‌شده بر پایه حجم پایه"
			} else {
				fb.Note = "سری ماهانه کافی برای محاسبه شتاب رشد موجود نیست"
			}

		case BizFactorProfitMargin:
			if marginPctPtr != nil {
				sc := scoreProfitMargin(*marginPctPtr)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%.1f٪ حاشیه سود", *marginPctPtr)
				fb.Note = "محاسبه‌شده مستقیم از قیمت خرید و فروش ثبت‌شده در کاتالوگ"
			} else {
				fb.Note = "قیمت خرید یا فروش ثبت نشده؛ وزن حاشیه سود بدون صفرگذاری حذف شد"
			}

		case BizFactorCompetitionGap:
			sc, obs, ok := scoreCompetitionAndSupplyGap(demandRes.Competition, in.Commercial)
			if ok {
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = obs
				fb.Note = "ترکیب رقابت تبلیغاتی و وضعیت تعدد منابع / موجودی بازار"
			} else {
				fb.Note = "داده رقابت تبلیغاتی یا وضعیت عرضه موجود نیست"
			}

		case BizFactorMarketStability:
			sc, obs, ok := scoreStabilityAndSeasonality(in.TrendAnalysis)
			if ok {
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = obs
				fb.Note = "ارزیابی ریسک نوسان و فصلی بودن تقاضا در طول سال"
			} else {
				fb.Note = "داده کافی برای پایداری یا فصلی بودن موجود نیست"
			}
		}

		if fb.Available {
			availableWeightSum += baseW
		} else {
			out.ExcludedFactors = append(out.ExcludedFactors, def.labelFA)
		}
		out.Factors = append(out.Factors, fb)
	}

	if totalConfigured > 0 {
		out.AvailableWeightPct = round1((availableWeightSum / totalConfigured) * 100.0)
	}

	// اگر DemandScore به دلیل Confidence ناکافی صادر نشده باشد، Business Opportunity Score نیز نباید صادر شود
	if demandRes.DemandScore == nil || availableWeightSum <= 0 {
		out.NegativeReasons = append(out.NegativeReasons, "به دلیل نبود امتیاز تقاضای معتبر (داده ناکافی)، امتیاز فرصت تجاری محاسبه نشد.")
		out.SummaryText = "فرصت تجاری نامشخص است؛ ابتدا داده‌های جستجو و روند محصول را تکمیل کنید."
		return out
	}

	totalScore := 0.0
	for i := range out.Factors {
		if !out.Factors[i].Available || out.Factors[i].RawScore == nil {
			continue
		}
		effW := round2((out.Factors[i].BaseWeight / availableWeightSum) * 100.0)
		pts := round2((*out.Factors[i].RawScore) * (effW / 100.0))
		out.Factors[i].EffectiveWeight = effW
		out.Factors[i].WeightedPoints = &pts
		totalScore += (*out.Factors[i].RawScore) * (out.Factors[i].BaseWeight / availableWeightSum)
	}

	finalScore := round1(clamp100(totalScore))
	out.Score = &finalScore
	out.Status = "scored"
	out.Tier = classifyOpportunityTier(finalScore)

	// دلایل شفاف تجاری
	for _, f := range out.Factors {
		if !f.Available || f.RawScore == nil {
			continue
		}
		if *f.RawScore >= 72 {
			out.PositiveReasons = append(out.PositiveReasons, fmt.Sprintf("%s عالی است (%s — نمره %.0f).", f.LabelFA, f.ObservedValueStr, *f.RawScore))
		} else if *f.RawScore <= 40 {
			out.NegativeReasons = append(out.NegativeReasons, fmt.Sprintf("%s ریسک دارد (%s — نمره %.0f).", f.LabelFA, f.ObservedValueStr, *f.RawScore))
		}
	}

	if marginPctPtr != nil && *marginPctPtr <= 0 {
		out.NegativeReasons = append(out.NegativeReasons, fmt.Sprintf("قیمت فروش کمتر یا مساوی قیمت خرید است (حاشیه سود %.1f٪).", *marginPctPtr))
	}

	if len(out.ExcludedFactors) > 0 {
		out.NegativeReasons = append(out.NegativeReasons, fmt.Sprintf("داده‌های %d معیار تجاری (%s) ثبت نشده بود و وزن آن‌ها بین %.0f٪ معیارهای موجود بازتوزیع شد.",
			len(out.ExcludedFactors), strings.Join(out.ExcludedFactors, "، "), out.AvailableWeightPct))
	}

	out.SummaryText = fmt.Sprintf(
		"امتیاز فرصت تجاری: %.1f از ۱۰۰ (%s) | پوشش معیارهای تجاری: %.0f٪.",
		finalScore, translateOpportunityTierFA(out.Tier), out.AvailableWeightPct,
	)

	return out
}

func chooseBestGrowth(qoq *float64, yoy *float64) *float64 {
	switch {
	case qoq != nil && yoy != nil:
		v := round1(0.55*(*qoq) + 0.45*(*yoy))
		return &v
	case qoq != nil:
		return qoq
	case yoy != nil:
		return yoy
	default:
		return nil
	}
}

func scoreProfitMargin(marginPct float64) float64 {
	// <0% -> 5, 0% -> 15, 15% -> 52, 30% -> 82, 45%+ -> 100
	if marginPct <= 0 {
		return 5.0
	}
	if marginPct >= 45 {
		return 100.0
	}
	return round1(clamp100(15.0 + (marginPct/45.0)*85.0))
}

func scoreCompetitionAndSupplyGap(competition string, comm analytics.ProductCommercialSnapshot) (float64, string, bool) {
	parts := make([]string, 0, 2)
	scoreSum := 0.0
	scoreWeight := 0.0

	if competition != "" {
		compScore := scoreCompetitionLevel(competition)
		scoreSum += compScore * 0.65
		scoreWeight += 0.65
		parts = append(parts, "رقابت "+translateCompFA(competition))
	}

	if comm.SourcesCount > 0 || comm.StockStatus != "" {
		supplyScore := 65.0
		if comm.StockStatus == "out_of_stock" {
			// کمبود موجودی در بازار در صورت وجود تقاضا یعنی شکاف عرضه (فرصت تامین)
			supplyScore = 88.0
			parts = append(parts, "ناموجود در منبع (شکاف عرضه)")
		} else if comm.SourcesCount == 1 {
			supplyScore = 76.0
			parts = append(parts, "عرضه محدود (۱ منبع)")
		} else if comm.SourcesCount >= 4 {
			supplyScore = 45.0
			parts = append(parts, fmt.Sprintf("عرضه اشباع (%d منبع)", comm.SourcesCount))
		} else if comm.SourcesCount > 1 {
			supplyScore = 62.0
			parts = append(parts, fmt.Sprintf("%d منبع عرضه", comm.SourcesCount))
		}
		scoreSum += supplyScore * 0.35
		scoreWeight += 0.35
	}

	if scoreWeight == 0 {
		return 0, "", false
	}
	return round1(clamp100(scoreSum / scoreWeight)), strings.Join(parts, " • "), true
}

func scoreStabilityAndSeasonality(trend analytics.ProductTrendAnalysis) (float64, string, bool) {
	hasStab := trend.StabilityScore != nil
	hasSea := trend.SeasonalityStatus == common.SeasonalitySeasonal || trend.SeasonalityStatus == common.SeasonalityNonSeasonal
	if !hasStab && !hasSea {
		return 0, "", false
	}

	seaScore := 65.0
	seaLabel := ""
	if trend.SeasonalityStatus == common.SeasonalityNonSeasonal {
		seaScore = 88.0
		seaLabel = "غیرفصلی"
	} else if trend.SeasonalityStatus == common.SeasonalitySeasonal {
		seaScore = 48.0
		seaLabel = "فصلی"
	}

	switch {
	case hasStab && hasSea:
		sc := round1(clamp100(0.65*(*trend.StabilityScore) + 0.35*seaScore))
		return sc, fmt.Sprintf("پایداری %.0f٪ • %s", *trend.StabilityScore, seaLabel), true
	case hasStab:
		return round1(clamp100(*trend.StabilityScore)), fmt.Sprintf("پایداری %.0f٪", *trend.StabilityScore), true
	default:
		return seaScore, seaLabel, true
	}
}

func classifyOpportunityTier(score float64) string {
	switch {
	case score >= 75:
		return "high_priority"
	case score >= 55:
		return "promising"
	case score >= 35:
		return "moderate"
	default:
		return "low_priority"
	}
}

func translateOpportunityTierFA(tier string) string {
	switch tier {
	case "high_priority":
		return "اولویت بالای سرمایه‌گذاری"
	case "promising":
		return "فرصت جذاب"
	case "moderate":
		return "فرصت متوسط"
	case "low_priority":
		return "اولویت پایین"
	default:
		return "داده ناکافی"
	}
}