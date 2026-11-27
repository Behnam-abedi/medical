package scoring_engine

import (
	"math"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

func TestBusinessScorer_CalculatesProfitMarginAndHighPriorityTier(t *testing.T) {
	scorer := New()

	in := analytics.ProductScoreInput{
		ProductID:      1,
		ProductName:    "دستگاه فشارسنج بازویی امرن M3",
		ScoringVersion: DefaultVersionConfig(),
		Commercial: analytics.ProductCommercialSnapshot{
			BuyPrice:     i64(2000000),
			SellPrice:    i64(3200000), // حاشیه سود 37.5%
			StockStatus:  "out_of_stock",
			SourcesCount: 1,
		},
		TrendAnalysis: analytics.ProductTrendAnalysis{
			ProductID:               1,
			ProviderName:            "google_ads",
			GeoScope:                "Global-All",
			DataNature:              string(common.DataNatureSourceEstimated),
			DataStatus:              string(common.DataStatusAvailable),
			AvgMonthlySearches:      f64(4500),
			TotalWindowMonths:       24,
			ValidMonthsCount:        20,
			AdjustedQoQGrowthPct:    f64(28.0),
			AdjustedYoYGrowthPct:    f64(32.0),
			BaseVolumeDampingFactor: 1.0,
			StabilityScore:          f64(84.0),
			TrendDirection:          common.TrendRising,
			SeasonalityStatus:       common.SeasonalityNonSeasonal,
		},
		Keywords: []analytics.ProductKeywordView{
			{KeywordID: 1, Term: "خرید فشارسنج امرن", IntentType: "transactional", DataStatus: string(common.DataStatusAvailable), AvgMonthlySearches: i64(2500), Competition: "low"},
			{KeywordID: 2, Term: "قیمت فشارسنج امرن", IntentType: "commercial", DataStatus: string(common.DataStatusAvailable), AvgMonthlySearches: i64(2000), Competition: "low"},
		},
	}

	res := scorer.Calculate(in, time.Now())
	if res.BusinessOpportunity == nil || res.BusinessOpportunityScore == nil {
		t.Fatalf("باید امتیاز فرصت تجاری محاسبه شود: %+v", res)
	}
	if res.BusinessOpportunity.ProfitMarginPct == nil || *res.BusinessOpportunity.ProfitMarginPct != 37.5 {
		t.Errorf("حاشیه سود واقعی باید 37.5%% باشد: %+v", res.BusinessOpportunity.ProfitMarginPct)
	}
	if res.BusinessOpportunity.Tier != "high_priority" || *res.BusinessOpportunityScore < 75 {
		t.Errorf("این محصول باید در سطح high_priority با نمره >= 75 باشد: score=%v tier=%s", *res.BusinessOpportunityScore, res.BusinessOpportunity.Tier)
	}
}

func TestBusinessScorer_RedistributesWhenPricesMissingAndReturnsNilWhenDemandInsufficient(t *testing.T) {
	scorer := New()

	// ۱. بدون قیمت خرید و فروش -> وزن حاشیه سود باید حذف و بین ۴ معیار دیگر بازتوزیع شود (جمع مؤثر = ۱۰۰٪)
	noPriceInput := analytics.ProductScoreInput{
		ProductID:      2,
		ProductName:    "پالس اکسیمتر بیورر",
		ScoringVersion: DefaultVersionConfig(),
		Commercial: analytics.ProductCommercialSnapshot{
			SourcesCount: 2,
			StockStatus:  "in_stock",
		},
		TrendAnalysis: analytics.ProductTrendAnalysis{
			ProductID:               2,
			ProviderName:            "google_ads",
			GeoScope:                "Global-All",
			DataNature:              string(common.DataNatureSourceEstimated),
			DataStatus:              string(common.DataStatusAvailable),
			AvgMonthlySearches:      f64(2000),
			TotalWindowMonths:       24,
			ValidMonthsCount:        18,
			AdjustedQoQGrowthPct:    f64(15.0),
			BaseVolumeDampingFactor: 1.0,
			StabilityScore:          f64(75.0),
			TrendDirection:          common.TrendRising,
			SeasonalityStatus:       common.SeasonalityNonSeasonal,
		},
		Keywords: []analytics.ProductKeywordView{
			{KeywordID: 5, Term: "پالس اکسیمتر بیورر", IntentType: "commercial", DataStatus: string(common.DataStatusAvailable), AvgMonthlySearches: i64(2000), Competition: "medium"},
		},
	}

	res := scorer.Calculate(noPriceInput, time.Now())
	if res.BusinessOpportunity == nil || res.BusinessOpportunityScore == nil {
		t.Fatalf("نبود قیمت نباید مانع محاسبه فرصت تجاری روی سایر معیارها شود: %+v", res)
	}
	if res.BusinessOpportunity.ProfitMarginPct != nil {
		t.Error("وقتی قیمت ثبت نشده، ProfitMarginPct باید nil باشد")
	}

	effSum := 0.0
	for _, f := range res.BusinessOpportunity.Factors {
		if f.Available {
			effSum += f.EffectiveWeight
		} else if f.Key != BizFactorProfitMargin {
			t.Errorf("معیار غیرمنتظره حذف شده: %s", f.Key)
		}
	}
	if math.Abs(effSum-100.0) > 0.5 {
		t.Errorf("جمع وزن‌های مؤثر پس از حذف حاشیه سود باید ۱۰۰٪ باشد ولی %.2f شد", effSum)
	}

	// ۲. وقتی داده بازار کافی نیست -> هر دو امتیاز Demand و Business Opportunity باید nil باشند
	emptyInput := analytics.ProductScoreInput{
		ProductID:      3,
		ProductName:    "محصول بدون داده",
		ScoringVersion: DefaultVersionConfig(),
		Commercial: analytics.ProductCommercialSnapshot{
			BuyPrice:  i64(100000),
			SellPrice: i64(250000),
		},
		TrendAnalysis: analytics.ProductTrendAnalysis{
			ProductID:         3,
			DataStatus:        string(common.DataStatusNoData),
			TotalWindowMonths: 24,
		},
	}
	emptyRes := scorer.Calculate(emptyInput, time.Now())
	if emptyRes.DemandScore != nil || emptyRes.BusinessOpportunityScore != nil || emptyRes.BusinessOpportunity.Status != "insufficient_data" {
		t.Fatalf("در نبود داده تقاضا، امتیاز فرصت تجاری هرگز نباید صادر شود: %+v", emptyRes)
	}
}