package market_intelligence

import (
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

func f64(v float64) *float64 { return &v }
func i64(v int64) *int64     { return &v }

func TestAnalyzer_DetectsDataBackedOpportunitiesAndSkipsInsufficientData(t *testing.T) {
	analyzer := New()
	now := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)

	items := []analytics.RankedProductItem{
		{
			ProductID:                1,
			ProductName:              "فشارسنج بازویی امرن M3",
			DemandScore:              f64(78),
			BusinessOpportunityScore: f64(82),
			DataConfidence:           80,
			AvgMonthlySearches:       i64(2400),
			QoQGrowthPct:             f64(24.0),
			TrendDirection:           common.TrendRising,
			SeasonalityStatus:        common.SeasonalityNonSeasonal,
			Competition:              "low",
			ProfitMarginPct:          f64(34.0),
			StockStatus:              "out_of_stock",
		},
		{
			ProductID:                2,
			ProductName:              "دستگاه بخور سرد اولتراسونیک",
			DemandScore:              f64(64),
			BusinessOpportunityScore: f64(62),
			DataConfidence:           72,
			AvgMonthlySearches:       i64(1800),
			TrendDirection:           common.TrendStable,
			SeasonalityStatus:        common.SeasonalitySeasonal,
			PeakMonth:                "2026-01", // ۲ ماه بعد از نوامبر
			Competition:              "medium",
			StockStatus:              "in_stock",
		},
		{
			// داده ناکافی -> هرگز نباید وارد لیست فرصت‌ها شود
			ProductID:          3,
			ProductName:        "محصول با اطمینان پایین",
			DemandScore:        f64(95),
			DataConfidence:     25,
			AvgMonthlySearches: i64(5000),
			Competition:        "low",
			StockStatus:        "out_of_stock",
		},
		{
			// بدون امتیاز -> هرگز نباید وارد لیست فرصت‌ها شود
			ProductID:      4,
			ProductName:    "محصول بدون امتیاز",
			DemandScore:    nil,
			DataConfidence: 0,
		},
	}

	opps := analyzer.DetectOpportunities(items, 40, now)
	if len(opps) < 5 {
		t.Fatalf("باید حداقل ۵ فرصت واقعی (۴ نوع برای محصول ۱ + فرصت فصلی برای محصول ۲) شناسایی شود؛ len=%d", len(opps))
	}

	seenTypes := make(map[string]bool)
	for _, o := range opps {
		if o.Product.ProductID == 3 || o.Product.ProductID == 4 {
			t.Fatalf("محصول #%d با داده ناکافی نباید به عنوان فرصت بازار شناسایی می‌شد", o.Product.ProductID)
		}
		seenTypes[o.OpportunityType] = true
	}

	requiredTypes := []string{
		analytics.OpportunitySupplyGap,
		analytics.OpportunityHighDemandLowComp,
		analytics.OpportunityFastRising,
		analytics.OpportunityHighMarginGrowth,
		analytics.OpportunitySeasonalUpcoming,
	}
	for _, rt := range requiredTypes {
		if !seenTypes[rt] {
			t.Errorf("نوع فرصت %q شناسایی نشد", rt)
		}
	}
}

func TestAnalyzer_ComparisonDetectsSourceMismatchAndHighlightsLeaders(t *testing.T) {
	analyzer := New()

	// حالت ۱: منابع یکسان (قابل مقایسه روی نمودار ۲۴ ماهه)
	sameSource := analyzer.BuildComparisonResult([]analytics.ComparedProductItem{
		{
			Product: analytics.RankedProductItem{
				ProductID: 1, DemandScore: f64(82), BusinessOpportunityScore: f64(75),
				AvgMonthlySearches: i64(3000), ProfitMarginPct: f64(22),
			},
			Trend: analytics.ProductTrendAnalysis{
				ProviderName: "google_ads", GeoScope: "Global-All", DataNature: string(common.DataNatureSourceEstimated),
				DataStatus: string(common.DataStatusAvailable),
				Series24M:  []analytics.TrendMonthPoint{{YearMonth: "2026-09", Value: f64(2800)}, {YearMonth: "2026-10", Value: f64(3100)}},
			},
		},
		{
			Product: analytics.RankedProductItem{
				ProductID: 2, DemandScore: f64(70), BusinessOpportunityScore: f64(84),
				AvgMonthlySearches: i64(1800), ProfitMarginPct: f64(38), QoQGrowthPct: f64(28),
			},
			Trend: analytics.ProductTrendAnalysis{
				ProviderName: "google_ads", GeoScope: "Global-All", DataNature: string(common.DataNatureSourceEstimated),
				DataStatus: string(common.DataStatusAvailable),
				Series24M:  []analytics.TrendMonthPoint{{YearMonth: "2026-09", Value: nil}, {YearMonth: "2026-10", Value: f64(1900)}},
			},
		},
	})

	if !sameSource.TrendChartComparable || len(sameSource.UnifiedMonths) != 2 {
		t.Fatalf("با منابع یکسان نمودار باید قابل مقایسه و محور زمانی ۲ ماهه باشد: %+v", sameSource)
	}
	if *sameSource.Highlights.BestDemandProductID != 1 || *sameSource.Highlights.BestOpportunityProductID != 2 || *sameSource.Highlights.BestMarginProductID != 2 {
		t.Errorf("برترین‌های مقایسه نادرست تشخیص داده شدند: %+v", sameSource.Highlights)
	}

	// حالت ۲: منابع نامتجانس (google_ads در برابر google_search_console) -> TrendChartComparable باید false باشد
	mismatch := analyzer.BuildComparisonResult([]analytics.ComparedProductItem{
		{
			Product: analytics.RankedProductItem{ProductID: 1},
			Trend: analytics.ProductTrendAnalysis{
				ProviderName: "google_ads", GeoScope: "Global-All", DataNature: string(common.DataNatureSourceEstimated),
				DataStatus: string(common.DataStatusAvailable),
				Series24M:  []analytics.TrendMonthPoint{{YearMonth: "2026-10", Value: f64(2000)}},
			},
		},
		{
			Product: analytics.RankedProductItem{ProductID: 2},
			Trend: analytics.ProductTrendAnalysis{
				ProviderName: "google_search_console", GeoScope: "IR", DataNature: string(common.DataNatureActual),
				DataStatus: string(common.DataStatusAvailable),
				Series24M:  []analytics.TrendMonthPoint{{YearMonth: "2026-10", Value: f64(1500)}},
			},
		},
	})

	if mismatch.TrendChartComparable {
		t.Fatal("مقایسه نمودار بین google_ads و google_search_console نباید قابل مقایسه اعلام شود")
	}
}