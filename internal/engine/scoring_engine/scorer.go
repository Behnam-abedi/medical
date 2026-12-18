package scoring_engine

import (
	"fmt"
	"math"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

const (
	FactorMonthlySearchVolume  = "monthly_search_volume"
	FactorQoQGrowth            = "qoq_growth"
	FactorYoYGrowth            = "yoy_growth"
	FactorDemandStability      = "demand_stability"
	FactorSeasonality          = "seasonality"
	FactorAdCompetition        = "ad_competition"
	FactorRelatedKeywordsCount = "related_keywords_count"
	FactorBrandDemand          = "brand_demand"
	FactorPurchaseIntent       = "purchase_intent"
)

type factorDef struct {
	key     string
	labelFA string
	defW    float64
}

var orderedFactors = []factorDef{
	{FactorMonthlySearchVolume, "حجم جستجوی ماهانه", 22},
	{FactorQoQGrowth, "رشد فصلی تعدیل‌شده (QoQ)", 16},
	{FactorYoYGrowth, "رشد سالانه تعدیل‌شده (YoY)", 15},
	{FactorDemandStability, "پایداری تقاضا", 13},
	{FactorSeasonality, "وضعیت فصلی بودن", 8},
	{FactorAdCompetition, "رقابت تبلیغاتی", 8},
	{FactorRelatedKeywordsCount, "تعداد کلیدواژه‌های مرتبط دارای داده", 7},
	{FactorBrandDemand, "تقاضای برند مرتبط", 6},
	{FactorPurchaseIntent, "قصد خرید جستجوگران", 5},
}

// Scorer موتور محاسباتی Demand Score و Business Opportunity Score با حذف وزن داده‌های ناموجود است.
type Scorer struct{}

// New نمونه جدید موتور امتیازدهی می‌سازد.
func New() *Scorer {
	return &Scorer{}
}

// DefaultDemandWeights وزن‌های استاندارد ۹ معیار Demand Score را برمی‌گرداند.
func DefaultDemandWeights() map[string]float64 {
	weights := make(map[string]float64, len(orderedFactors))
	for _, f := range orderedFactors {
		weights[f.key] = f.defW
	}
	return weights
}

// DefaultVersionConfig نسخه پایه v1.0.0 را برای استفاده در تست‌ها یا fallback برمی‌گرداند.
func DefaultVersionConfig() analytics.ScoringVersionConfig {
	return analytics.ScoringVersionConfig{
		ID:              1,
		VersionTag:      "v1.0.0",
		FormulaSemver:   "1.0.0",
		Weights:         DefaultDemandWeights(),
		BusinessWeights: DefaultBusinessWeights(),
		Thresholds: analytics.ScoringThresholds{
			MinConfidenceForScore:    40,
			MinBaseVolumeForFullGrow: 200,
			VolumeDampingLogBase:     10,
		},
		IsActive: true,
	}
}

// Calculate امتیاز تقاضا (Demand Score)، امتیاز فرصت تجاری (Business Opportunity Score) و Data Confidence را محاسبه می‌کند.
func (s *Scorer) Calculate(in analytics.ProductScoreInput, now time.Time) analytics.ProductScoreResult {
	if now.IsZero() {
		now = time.Now().UTC()
	}

	ver := in.ScoringVersion
	if len(ver.Weights) == 0 {
		ver.Weights = DefaultDemandWeights()
	}
	if len(ver.BusinessWeights) == 0 {
		ver.BusinessWeights = DefaultBusinessWeights()
	}
	if ver.VersionTag == "" {
		ver.VersionTag = "v1.0.0"
	}
	in.ScoringVersion = ver

	minConf := ver.Thresholds.MinConfidenceForScore
	if minConf <= 0 {
		minConf = 40
	}

	trend := in.TrendAnalysis
	activeKeywords := make([]analytics.ProductKeywordView, 0, len(in.Keywords))
	dataKeywordsCount := 0
	transactionalCount := 0
	commercialCount := 0

	var (
		compIndexSum float64
		compIndexCnt int
		compLevel    string
		kwVolSum     int64
		kwVolCnt     int
	)

	for _, kw := range in.Keywords {
		if kw.IsExcluded {
			continue
		}
		activeKeywords = append(activeKeywords, kw)
		if kw.IntentType == "transactional" {
			transactionalCount++
		} else if kw.IntentType == "commercial" {
			commercialCount++
		}
		if kw.DataStatus == string(common.DataStatusAvailable) {
			dataKeywordsCount++
			if kw.AvgMonthlySearches != nil {
				kwVolSum += *kw.AvgMonthlySearches
				kwVolCnt++
			}
			if kw.CompetitionIndex != nil {
				compIndexSum += *kw.CompetitionIndex
				compIndexCnt++
			}
			if compLevel == "" && kw.Competition != "" {
				compLevel = strings.ToLower(strings.TrimSpace(kw.Competition))
			}
		}
	}

	var avgVolPtr *int64
	if trend.AvgMonthlySearches != nil && trend.DataNature != string(common.DataNatureRelativeIndex) {
		v := int64(math.Round(*trend.AvgMonthlySearches))
		avgVolPtr = &v
	} else if kwVolCnt > 0 {
		avgVolPtr = &kwVolSum
	}

	hasRealMarketData := trend.DataStatus == string(common.DataStatusAvailable) || dataKeywordsCount > 0 || in.BrandAnalysis.KnownBrandsCount > 0

	factors := make([]analytics.ScoreFactorBreakdown, 0, len(orderedFactors))
	totalConfiguredWeight := 0.0
	availableWeightSum := 0.0
	excludedFactors := make([]string, 0)

	for _, def := range orderedFactors {
		baseW := ver.Weights[def.key]
		if baseW <= 0 {
			continue
		}
		totalConfiguredWeight += baseW

		fb := analytics.ScoreFactorBreakdown{
			Key:        def.key,
			LabelFA:    def.labelFA,
			BaseWeight: baseW,
		}

		switch def.key {
		case FactorMonthlySearchVolume:
			if avgVolPtr != nil && *avgVolPtr >= 0 {
				sc := scoreMonthlyVolume(float64(*avgVolPtr))
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%d جستجو/ماه", *avgVolPtr)
				fb.Note = "مقیاس لگاریتمی بر پایه میانگین جستجوی ماهانه واقعی"
			} else if trend.AvgMonthlySearches != nil && trend.DataNature == string(common.DataNatureRelativeIndex) {
				sc := clamp100(*trend.AvgMonthlySearches)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%.0f/100 (شاخص نسبی)", *trend.AvgMonthlySearches)
				fb.Note = "بر پایه شاخص نسبی Google Trends"
			} else {
				fb.Note = "حجم جستجو ثبت نشده؛ وزن از محاسبه حذف شد"
			}

		case FactorQoQGrowth:
			if trend.AdjustedQoQGrowthPct != nil {
				sc := scoreGrowthPct(*trend.AdjustedQoQGrowthPct)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%+.1f٪ (تعدیل‌شده)", *trend.AdjustedQoQGrowthPct)
				fb.Note = "رشد فصلی تعدیل‌شده بر پایه حجم پایه (Volume-Damped)"
			} else {
				fb.Note = "داده کافی برای رشد فصلی (حداقل ۶ ماه) موجود نیست"
			}

		case FactorYoYGrowth:
			if trend.AdjustedYoYGrowthPct != nil {
				sc := scoreGrowthPct(*trend.AdjustedYoYGrowthPct)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%+.1f٪ (تعدیل‌شده)", *trend.AdjustedYoYGrowthPct)
				fb.Note = "رشد سالانه تعدیل‌شده بر پایه حجم پایه"
			} else {
				fb.Note = "داده کافی برای رشد سالانه (حداقل ۱۵ ماه) موجود نیست"
			}

		case FactorDemandStability:
			if trend.StabilityScore != nil {
				sc := clamp100(*trend.StabilityScore)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%.1f از ۱۰۰", sc)
				fb.Note = "محاسبه‌شده از ضریب تغییرات (CV) در بازه ۲۴ ماهه"
			} else {
				fb.Note = "سری ماهانه کافی برای سنجش پایداری موجود نیست"
			}

		case FactorSeasonality:
			switch trend.SeasonalityStatus {
			case common.SeasonalityNonSeasonal:
				sc := 85.0
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = "غیرفصلی (مستمر)"
				fb.Note = "تقاضای مستمر در طول سال ریسک خواب موجودی را کاهش می‌دهد"
			case common.SeasonalitySeasonal:
				sc := 52.0
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("فصلی (اوج: %s)", trend.PeakMonthLabelFA)
				fb.Note = "محصول فصلی نیازمند برنامه‌ریزی دقیق زمان خرید است"
			default:
				fb.Note = "کمتر از ۱۲ ماه داده معتبر؛ وضعیت فصلی نامشخص است"
			}

		case FactorAdCompetition:
			if compIndexCnt > 0 {
				avgComp := compIndexSum / float64(compIndexCnt)
				sc := scoreCompetitionIndex(avgComp)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("شاخص %.0f از ۱۰۰", avgComp)
				fb.Note = "بر پایه میانگین شاخص رقابت تبلیغاتی کلیدواژه‌های دارای داده"
			} else if compLevel != "" {
				sc := scoreCompetitionLevel(compLevel)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = translateCompFA(compLevel)
				fb.Note = "بر پایه سطح رقابت گزارش‌شده منبع"
			} else {
				fb.Note = "اطلاعات رقابت تبلیغاتی موجود نیست"
			}

		case FactorRelatedKeywordsCount:
			if dataKeywordsCount > 0 {
				sc := scoreRelatedKeywordsCount(dataKeywordsCount)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%d کلیدواژه دارای داده", dataKeywordsCount)
				fb.Note = "گستردگی تقاضا در عبارات مختلف جستجو"
			} else {
				fb.Note = "هنوز کلیدواژه‌ای با داده جستجو برای این محصول ثبت نشده است"
			}

		case FactorBrandDemand:
			if in.BrandAnalysis.KnownBrandsCount > 0 && len(in.BrandAnalysis.Brands) > 0 {
				topBrand := in.BrandAnalysis.Brands[0]
				if topBrand.DemandMetric != nil {
					sc := scoreMonthlyVolume(*topBrand.DemandMetric)
					if topBrand.IsGrowing {
						sc = math.Min(100, sc+10)
					}
					fb.Available = true
					fb.RawScore = &sc
					fb.ObservedValueStr = fmt.Sprintf("%s (%.0f)", topBrand.BrandName, *topBrand.DemandMetric)
					fb.Note = "بر پایه تقاضای برندهای مرتبط با داده معتبر"
				} else {
					fb.Note = "داده معتبری برای برندهای مرتبط ثبت نشده است"
				}
			} else {
				fb.Note = "تقاضای برند مرتبط نامشخص است"
			}

		case FactorPurchaseIntent:
			if hasRealMarketData && len(activeKeywords) > 0 {
				intentRatio := (float64(transactionalCount) + 0.6*float64(commercialCount)) / float64(len(activeKeywords))
				sc := clamp100(30.0 + intentRatio*70.0)
				fb.Available = true
				fb.RawScore = &sc
				fb.ObservedValueStr = fmt.Sprintf("%d قصد خرید / %d تجاری", transactionalCount, commercialCount)
				fb.Note = "نسبت کلیدواژه‌های دارای قصد خرید و تجاری"
			} else {
				fb.Note = "در نبود داده بازار واقعی، قصد خرید به‌تنهایی نمره نمی‌گیرد"
			}
		}

		if fb.Available {
			availableWeightSum += baseW
		} else {
			excludedFactors = append(excludedFactors, def.labelFA)
		}
		factors = append(factors, fb)
	}

	availableWeightPct := 0.0
	if totalConfiguredWeight > 0 {
		availableWeightPct = round1((availableWeightSum / totalConfiguredWeight) * 100.0)
	}

	dataConfidence := computeDataConfidence(
		hasRealMarketData,
		availableWeightPct,
		trend,
		dataKeywordsCount,
		in.BrandAnalysis.KnownBrandsCount,
	)

	var demandScorePtr *float64
	scoreStatus := "insufficient_data"

	if hasRealMarketData && availableWeightSum > 0 {
		totalScore := 0.0
		for i := range factors {
			if !factors[i].Available || factors[i].RawScore == nil {
				continue
			}
			effW := round2((factors[i].BaseWeight / availableWeightSum) * 100.0)
			pts := round2((*factors[i].RawScore) * (effW / 100.0))
			factors[i].EffectiveWeight = effW
			factors[i].WeightedPoints = &pts
			totalScore += (*factors[i].RawScore) * (factors[i].BaseWeight / availableWeightSum)
		}

		if dataConfidence >= minConf {
			finalScore := round1(clamp100(totalScore))
			demandScorePtr = &finalScore
			scoreStatus = "scored"
		}
	}

	posReasons, negReasons := buildScoreReasons(
		demandScorePtr,
		dataConfidence,
		minConf,
		availableWeightPct,
		factors,
		excludedFactors,
		trend,
		compLevel,
	)

	trendDir := trend.TrendDirection
	if trendDir == "" {
		trendDir = common.TrendInsufficientData
	}
	seasonSt := trend.SeasonalityStatus
	if seasonSt == "" {
		seasonSt = common.SeasonalityInsufficient
	}

	providerName := trend.ProviderName
	geoScope := trend.GeoScope
	if providerName == "" && len(activeKeywords) > 0 {
		for _, kw := range activeKeywords {
			if kw.DataStatus == string(common.DataStatusAvailable) && kw.ProviderName != "" {
				providerName = kw.ProviderName
				geoScope = kw.GeoScope
				break
			}
		}
	}

	var summaryText string
	if demandScorePtr != nil {
		summaryText = fmt.Sprintf(
			"امتیاز تقاضا: %.1f از ۱۰۰ (نسخه %s) | اطمینان داده: %.0f٪ | پوشش معیارها: %.0f٪.",
			*demandScorePtr, ver.VersionTag, dataConfidence, availableWeightPct,
		)
	} else {
		summaryText = fmt.Sprintf(
			"امتیاز محاسبه نشد (داده ناکافی) — اطمینان داده فعلی %.0f٪ کمتر از آستانه مجاز %.0f٪ است.",
			dataConfidence, minConf,
		)
	}

	res := analytics.ProductScoreResult{
		ProductID:          in.ProductID,
		ProductName:        in.ProductName,
		SnapshotID:         in.SnapshotID,
		ScoringVersionID:   ver.ID,
		ScoringVersionTag:  ver.VersionTag,
		ScoreStatus:        scoreStatus,
		DemandScore:        demandScorePtr,
		DataConfidence:     dataConfidence,
		AvailableWeightPct: availableWeightPct,
		ProviderName:       providerName,
		GeoScope:           geoScope,
		AvgMonthlySearches: avgVolPtr,
		QoQGrowthPct:       trend.AdjustedQoQGrowthPct,
		YoYGrowthPct:       trend.AdjustedYoYGrowthPct,
		StabilityScore:     trend.StabilityScore,
		TrendDirection:     trendDir,
		SeasonalityStatus:  seasonSt,
		PeakMonth:          trend.PeakMonth,
		Competition:        compLevel,
		ExcludedFactors:    excludedFactors,
		Factors:            factors,
		PositiveReasons:    posReasons,
		NegativeReasons:    negReasons,
		SummaryText:        summaryText,
		CalculatedAt:       now,
	}

	// محاسبه هم‌زمان Business Opportunity Score بر پایه همان نسخه و داده‌های واقعی
	biz := s.CalculateBusinessOpportunity(in, res)
	res.BusinessOpportunity = &biz
	res.BusinessOpportunityScore = biz.Score

	return res
}

func scoreMonthlyVolume(vol float64) float64 {
	if vol <= 0 {
		return 0
	}
	return round1(clamp100((math.Log10(vol+1.0) / math.Log10(15001.0)) * 100.0))
}

func scoreGrowthPct(adjPct float64) float64 {
	return round1(clamp100(50.0 + adjPct))
}

func scoreCompetitionIndex(idx float64) float64 {
	return round1(clamp100(95.0 - idx*0.65))
}

func scoreCompetitionLevel(level string) float64 {
	switch level {
	case "low":
		return 82.0
	case "medium":
		return 62.0
	case "high":
		return 38.0
	default:
		return 50.0
	}
}

func scoreRelatedKeywordsCount(cnt int) float64 {
	if cnt <= 0 {
		return 0
	}
	if cnt >= 10 {
		return 100.0
	}
	return round1(clamp100(25.0 + math.Log10(float64(cnt)+1.0)/math.Log10(11.0)*75.0))
}

func computeDataConfidence(
	hasRealMarketData bool,
	availableWeightPct float64,
	trend analytics.ProductTrendAnalysis,
	dataKeywordsCount int,
	knownBrandsCount int,
) float64 {
	if !hasRealMarketData {
		return 0
	}

	weightPart := (availableWeightPct / 100.0) * 55.0

	monthPart := 0.0
	if trend.TotalWindowMonths > 0 {
		monthPart = (float64(trend.ValidMonthsCount) / float64(trend.TotalWindowMonths)) * 25.0
	}

	richnessPart := math.Min(14.0, float64(dataKeywordsCount)*3.5)
	if knownBrandsCount > 0 {
		richnessPart += 6.0
	}

	return round1(clamp100(weightPart + monthPart + richnessPart))
}

func buildScoreReasons(
	demandScore *float64,
	confidence float64,
	minConf float64,
	availableWeightPct float64,
	factors []analytics.ScoreFactorBreakdown,
	excluded []string,
	trend analytics.ProductTrendAnalysis,
	compLevel string,
) ([]string, []string) {
	pos := make([]string, 0, 6)
	neg := make([]string, 0, 6)

	if demandScore == nil {
		neg = append(neg, fmt.Sprintf("اطمینان داده (%.0f٪) کمتر از حداقل آستانه مجاز (%.0f٪) است؛ جهت جلوگیری از خطای تصمیم‌گیری امتیازی صادر نشد.", confidence, minConf))
	} else if *demandScore >= 75 {
		pos = append(pos, fmt.Sprintf("امتیاز تقاضای بالا (%.1f از ۱۰۰) نشان‌دهنده کشش قوی بازار است.", *demandScore))
	} else if *demandScore < 45 {
		neg = append(neg, fmt.Sprintf("امتیاز تقاضای پایین (%.1f از ۱۰۰)؛ در مقایسه با سایر محصولات اولویت کمتری دارد.", *demandScore))
	}

	for _, f := range factors {
		if !f.Available || f.RawScore == nil {
			continue
		}
		if *f.RawScore >= 72 {
			pos = append(pos, fmt.Sprintf("%s قوی است (%s — نمره %.0f).", f.LabelFA, f.ObservedValueStr, *f.RawScore))
		} else if *f.RawScore <= 40 {
			neg = append(neg, fmt.Sprintf("%s ضعیف است (%s — نمره %.0f).", f.LabelFA, f.ObservedValueStr, *f.RawScore))
		}
	}

	if compLevel == "high" {
		neg = append(neg, "رقابت تبلیغاتی در این محصول بالا است و ممکن است حاشیه سود را تحت فشار بگذارد.")
	}

	if trend.BaseVolumeDampingFactor > 0 && trend.BaseVolumeDampingFactor < 0.75 {
		neg = append(neg, fmt.Sprintf("به دلیل حجم پایه پایین، ضریب تعدیل %.2f روی رشد اعمال شده است.", trend.BaseVolumeDampingFactor))
	}

	if len(excluded) > 0 {
		neg = append(neg, fmt.Sprintf("داده‌های %d معیار (%s) موجود نبود و وزن آن‌ها بدون صفرگذاری، بین %.0f٪ معیارهای موجود بازتوزیع شد.",
			len(excluded), strings.Join(excluded, "، "), availableWeightPct))
	}

	return pos, neg
}

func translateCompFA(level string) string {
	switch level {
	case "low":
		return "کم"
	case "medium":
		return "متوسط"
	case "high":
		return "بالا"
	default:
		return level
	}
}

func clamp100(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }