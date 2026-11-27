package scoring_engine

import (
	"math"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

func i64(v int64) *int64     { return &v }
func f64(v float64) *float64 { return &v }

func TestScorer_RedistributesMissingWeightsWithoutZeroPenalization(t *testing.T) {
	scorer := New()

	// محصول با حجم خوب، رشد فصلی مثبت، پایداری بالا اما بدون YoY، بدون رقابت تبلیغاتی و بدون داده برند
	in := analytics.ProductScoreInput{
		ProductID:      1,
		ProductName:    "فشارسنج بازویی امرن",
		ScoringVersion: DefaultVersionConfig(),
		TrendAnalysis: analytics.ProductTrendAnalysis{
			ProductID:               1,
			ProviderName:            "google_ads",
			GeoScope:                "Global-All",
			DataNature:              string(common.DataNatureSourceEstimated),
			DataStatus:              string(common.DataStatusAvailable),
			AvgMonthlySearches:      f64(3200),
			TotalWindowMonths:       24,
			ValidMonthsCount:        18,
			AdjustedQoQGrowthPct:    f64(25.0),
			AdjustedYoYGrowthPct:    nil, // ناموجود
			BaseVolumeDampingFactor: 1.0,
			StabilityScore:          f64(82.0),
			TrendDirection:          common.TrendRising,
			SeasonalityStatus:       common.SeasonalityNonSeasonal,
		},
		Keywords: []analytics.ProductKeywordView{
			{KeywordID: 1, Term: "خرید فشارسنج امرن", IntentType: "transactional", DataStatus: string(common.DataStatusAvailable), AvgMonthlySearches: i64(2000)},
			{KeywordID: 2, Term: "قیمت فشارسنج امرن", IntentType: "commercial", DataStatus: string(common.DataStatusAvailable), AvgMonthlySearches: i64(1200)},
			{KeywordID: 3, Term: "فشارسنج بازویی", IntentType: "commercial", DataStatus: string(common.DataStatusAvailable), AvgMonthlySearches: i64(900)},
		},
	}

	res := scorer.Calculate(in, time.Now())

	if res.ScoreStatus != "scored" || res.DemandScore == nil {
		t.Fatalf("با داده کافی باید امتیاز صادر شود: status=%s conf=%.1f", res.ScoreStatus, res.DataConfidence)
	}
	if *res.DemandScore < 70 {
		t.Errorf("با بازتوزیع وزن معیارهای ناموجود (عدم صفرگذاری)، امتیاز باید بالای ۷۰ باشد ولی %.1f شد", *res.DemandScore)
	}

	// مجموع وزن‌های مؤثر (EffectiveWeight) معیارهای موجود باید حدود ۱۰۰٪ باشد
	effSum := 0.0
	for _, f := range res.Factors {
		if f.Available {
			effSum += f.EffectiveWeight
		} else if f.EffectiveWeight != 0 {
			t.Errorf("معیار ناموجود %s نباید وزن مؤثر داشته باشد: %.2f", f.Key, f.EffectiveWeight)
		}
	}
	if math.Abs(effSum-100.0) > 0.5 {
		t.Errorf("مجموع وزن‌های مؤثر بازتوزیع‌شده باید ۱۰۰٪ باشد ولی %.2f شد", effSum)
	}
	if len(res.ExcludedFactors) == 0 || len(res.PositiveReasons) == 0 || len(res.NegativeReasons) == 0 {
		t.Errorf("دلایل شفاف و فهرست معیارهای حذف‌شده باید ثبت شوند: excluded=%v pos=%v neg=%v",
			res.ExcludedFactors, res.PositiveReasons, res.NegativeReasons)
	}
}

func TestScorer_ReturnsNilScoreWhenConfidenceBelowThresholdOrNoMarketData(t *testing.T) {
	scorer := New()

	// محصول بدون هیچ داده جستجو/روند (صرفاً کلیدواژه‌های استخراج‌شده آفلاین)
	offlineOnly := analytics.ProductScoreInput{
		ProductID:      2,
		ProductName:    "محصول صرفاً آفلاین",
		ScoringVersion: DefaultVersionConfig(),
		TrendAnalysis: analytics.ProductTrendAnalysis{
			ProductID:         2,
			DataStatus:        string(common.DataStatusNoData),
			TotalWindowMonths: 24,
			ValidMonthsCount:  0,
			TrendDirection:    common.TrendInsufficientData,
			SeasonalityStatus: common.SeasonalityInsufficient,
		},
		Keywords: []analytics.ProductKeywordView{
			{KeywordID: 10, Term: "خرید محصول آفلاین", IntentType: "transactional", DataStatus: "not_fetched"},
		},
	}

	res := scorer.Calculate(offlineOnly, time.Now())
	if res.DemandScore != nil || res.ScoreStatus != "insufficient_data" || res.DataConfidence != 0 {
		t.Fatalf("در نبود داده بازار واقعی هرگز نباید DemandScore صادر شود: %+v", res)
	}

	// محصول با داده بسیار ناچیز (اطمینان داده زیر آستانه ۴۰)
	weakData := analytics.ProductScoreInput{
		ProductID:      3,
		ProductName:    "محصول با داده بسیار کم",
		ScoringVersion: DefaultVersionConfig(),
		TrendAnalysis: analytics.ProductTrendAnalysis{
			ProductID:          3,
			DataStatus:         string(common.DataStatusAvailable),
			AvgMonthlySearches: f64(300),
			TotalWindowMonths:  24,
			ValidMonthsCount:   0,
			TrendDirection:     common.TrendInsufficientData,
			SeasonalityStatus:  common.SeasonalityInsufficient,
		},
	}
	weakRes := scorer.Calculate(weakData, time.Now())
	if weakRes.DataConfidence >= 40 || weakRes.DemandScore != nil || weakRes.ScoreStatus != "insufficient_data" {
		t.Fatalf("وقتی DataConfidence (%.1f) زیر ۴۰ است، DemandScore باید nil باشد: %+v", weakRes.DataConfidence, weakRes)
	}
}