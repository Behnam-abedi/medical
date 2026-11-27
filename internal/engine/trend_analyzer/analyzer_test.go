package trend_analyzer

import (
	"fmt"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

func i64(v int64) *int64 { return &v }

func build24MonthSeries(vols []int64, skipIdx map[int]bool) []analytics.KeywordMonthlyVolume {
	start := time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC)
	out := make([]analytics.KeywordMonthlyVolume, 0, len(vols))
	for i, v := range vols {
		ym := start.AddDate(0, i, 0).Format("2006-01")
		if skipIdx != nil && skipIdx[i] {
			out = append(out, analytics.KeywordMonthlyVolume{
				YearMonth:    ym,
				SearchVolume: nil,
				DataStatus:   common.DataStatusNoData,
			})
			continue
		}
		out = append(out, analytics.KeywordMonthlyVolume{
			YearMonth:    ym,
			SearchVolume: i64(v),
			DataStatus:   common.DataStatusAvailable,
		})
	}
	return out
}

func TestAnalyzer_24MonthRisingTrendPreservesMissingGaps(t *testing.T) {
	analyzer := New()

	// ۲۴ ماه با رشد مستمر از 1000 تا 3300 و یک ماه خالی در اندیس 10
	vols := make([]int64, 24)
	for i := 0; i < 24; i++ {
		vols[i] = int64(1000 + i*100)
	}
	series := build24MonthSeries(vols, map[int]bool{10: true})

	res := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   1,
		ProductName: "فشارسنج بازویی امرن M3",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID:      1,
				Term:           "فشارسنج امرن",
				ProviderName:   "google_ads",
				GeoScope:       "Global-All",
				DataNature:     common.DataNatureSourceEstimated,
				Unit:           "searches_per_month",
				DataStatus:     common.DataStatusAvailable,
				MonthlyVolumes: series,
			},
		},
	}, time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC))

	if res.TrendDirection != string(common.TrendRising) {
		t.Fatalf("روند باید rising تشخیص داده شود ولی %s شد", res.TrendDirection)
	}
	if res.ValidMonthsCount != 23 || res.MissingMonthsCount != 1 || len(res.Series24M) != 24 {
		t.Fatalf("تعداد ماه‌های معتبر/خالی نادرست است: valid=%d missing=%d len=%d", res.ValidMonthsCount, res.MissingMonthsCount, len(res.Series24M))
	}
	if res.Series24M[10].Value != nil || res.Series24M[10].DataStatus != common.DataStatusNoData {
		t.Errorf("ماه خالی اندیس 10 باید nil و no_data باقی بماند: %+v", res.Series24M[10])
	}
	if res.QoQGrowthPct == nil || *res.QoQGrowthPct <= 0 || res.YoYGrowthPct == nil || *res.YoYGrowthPct <= 0 {
		t.Errorf("QoQ و YoY باید مثبت باشند: qoq=%v yoy=%v", res.QoQGrowthPct, res.YoYGrowthPct)
	}
	if res.BaseVolumeDampingFactor != 1.0 {
		t.Errorf("برای حجم پایه بالای 200 ضریب تعدیل باید 1.0 باشد ولی %f شد", res.BaseVolumeDampingFactor)
	}
}

func TestAnalyzer_VolumeDampedGrowthPreventsTinyBaseInflation(t *testing.T) {
	analyzer := New()

	// محصول کوچک: 10 در ۳ ماه اول -> 30 در ۳ ماه اخیر (+200% رشد خام اما حجم بسیار ناچیز)
	tinyVols := []int64{10, 10, 10, 30, 30, 30}
	tinySeries := build24MonthSeries(tinyVols, nil)

	// محصول پرتقاضا: 2000 در ۳ ماه اول -> 2600 در ۳ ماه اخیر (+30% رشد واقعی)
	strongVols := []int64{2000, 2000, 2000, 2600, 2600, 2600}
	strongSeries := build24MonthSeries(strongVols, nil)

	tinyRes := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   10,
		ProductName: "محصول کم‌حجم",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID: 1, ProviderName: "google_ads", GeoScope: "Global-All",
				DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: tinySeries,
			},
		},
	}, time.Now())

	strongRes := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   11,
		ProductName: "محصول پرتقاضا",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID: 2, ProviderName: "google_ads", GeoScope: "Global-All",
				DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: strongSeries,
			},
		},
	}, time.Now())

	if tinyRes.BaseVolumeDampingFactor >= 0.65 {
		t.Errorf("ضریب تعدیل محصول کم‌حجم باید پایین باشد تا رشد کاذب کنترل شود: %f", tinyRes.BaseVolumeDampingFactor)
	}
	if *tinyRes.AdjustedQoQGrowthPct >= *tinyRes.QoQGrowthPct {
		t.Errorf("رشد تعدیل‌شده محصول کم‌حجم (%f) باید کمتر از رشد خام (%f) باشد", *tinyRes.AdjustedQoQGrowthPct, *tinyRes.QoQGrowthPct)
	}
	if *strongRes.AdjustedQoQGrowthPct != *strongRes.QoQGrowthPct {
		t.Errorf("محصول با حجم پایه 2000 نباید جریمه تعدیل بگیرد: raw=%f adj=%f", *strongRes.QoQGrowthPct, *strongRes.AdjustedQoQGrowthPct)
	}
}

func TestAnalyzer_DetectsSeasonalityAndPeakMonthAcross24Months(t *testing.T) {
	analyzer := New()

	// دستگاه بخور سرد: اوج شدید در ماه‌های آذر/دی (اندیس‌های 1 و 13) در ۲ سال پیاپی
	vols := []int64{
		1200, 3400, 2600, 1100, 800, 700, 650, 700, 750, 900, 1100, 1400,
		1300, 3600, 2700, 1150, 850, 720, 680, 710, 760, 950, 1150, 1450,
	}
	series := build24MonthSeries(vols, nil)

	res := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   20,
		ProductName: "دستگاه بخور سرد اولتراسونیک",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID: 5, ProviderName: "google_ads", GeoScope: "Global-All",
				DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: series,
			},
		},
	}, time.Now())

	if res.SeasonalityStatus != string(common.SeasonalitySeasonal) {
		t.Fatalf("دستگاه بخور سرد باید فصلی (seasonal) تشخیص داده شود ولی %s شد (ratio=%v cv=%v)",
			res.SeasonalityStatus, res.PeakToMedianRatio, res.CoefficientOfVariation)
	}
	if res.PeakMonth != "2025-12" {
		t.Errorf("ماه اوج باید 2025-12 باشد ولی %s تشخیص داده شد", res.PeakMonth)
	}
}

func TestAnalyzer_FallingTrendAndInsufficientData(t *testing.T) {
	analyzer := New()

	// روند نزولی واضح
	fallingVols := []int64{3000, 2800, 2500, 2100, 1700, 1300}
	fallRes := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   30,
		ProductName: "محصول با افت تقاضا",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID: 6, ProviderName: "google_ads", GeoScope: "Global-All",
				DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: build24MonthSeries(fallingVols, nil),
			},
		},
	}, time.Now())

	if fallRes.TrendDirection != string(common.TrendFalling) {
		t.Errorf("روند باید falling باشد ولی %s شد", fallRes.TrendDirection)
	}

	// داده ناکافی (فقط ۲ ماه)
	shortVols := []int64{1000, 1200}
	insuffRes := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   31,
		ProductName: "محصول با داده ناکافی",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID: 7, ProviderName: "google_ads", GeoScope: "Global-All",
				DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: build24MonthSeries(shortVols, nil),
			},
		},
	}, time.Now())

	if insuffRes.TrendDirection != string(common.TrendInsufficientData) || insuffRes.SeasonalityStatus != string(common.SeasonalityInsufficient) {
		t.Errorf("با ۲ ماه داده، روند و فصلی بودن باید insufficient_data باشند: dir=%s season=%s",
			insuffRes.TrendDirection, insuffRes.SeasonalityStatus)
	}
}

func TestAnalyzer_NeverSumsIncompatibleProviders(t *testing.T) {
	analyzer := New()

	// دو منبع نامتجانس: google_ads (۶ ماه، هر ماه 1000) و google_search_console (۲ ماه، هر ماه 5000)
	// موتور باید فقط غنی‌ترین منبع (google_ads) را انتخاب کند و هرگز 1000 + 5000 = 6000 نکند.
	res := analyzer.Analyze(analytics.ProductTrendInput{
		ProductID:   40,
		ProductName: "محصول چندمنبعی",
		KeywordSeries: []analytics.ProductKeywordMonthlySeries{
			{
				KeywordID: 10, ProviderName: "google_ads", GeoScope: "Global-All",
				DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: build24MonthSeries([]int64{1000, 1000, 1000, 1000, 1000, 1000}, nil),
			},
			{
				KeywordID: 11, ProviderName: "google_search_console", GeoScope: "IR",
				DataNature: common.DataNatureActual, DataStatus: common.DataStatusAvailable,
				MonthlyVolumes: build24MonthSeries([]int64{5000, 5000}, nil),
			},
		},
	}, time.Now())

	if res.ProviderName != "google_ads" {
		t.Fatalf("باید منبع غنی‌تر google_ads انتخاب شود ولی %s انتخاب شد", res.ProviderName)
	}
	if res.AvgMonthlySearches == nil || *res.AvgMonthlySearches != 1000 {
		t.Errorf("میانگین باید دقیقاً 1000 باشد (بدون جمع با منبع GSC): got=%v (summary=%s)",
			res.AvgMonthlySearches, fmt.Sprint(res.SummaryText))
	}
}