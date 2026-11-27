package brand_analyzer

import (
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

func int64Ptr(v int64) *int64 { return &v }

func TestAnalyzer_IdentifiesMedicalFamilyBrandsAndComputesComparableShares(t *testing.T) {
	analyzer := New()

	// سری ۶ ماهه رو به رشد برای Omron (۳ ماه اول: 3000، ۳ ماه اخیر: 4500 => +50%)
	omronMonths := []analytics.KeywordMonthlyVolume{
		{YearMonth: "2026-05", SearchVolume: int64Ptr(1000), DataStatus: common.DataStatusAvailable},
		{YearMonth: "2026-06", SearchVolume: int64Ptr(1000), DataStatus: common.DataStatusAvailable},
		{YearMonth: "2026-07", SearchVolume: int64Ptr(1000), DataStatus: common.DataStatusAvailable},
		{YearMonth: "2026-08", SearchVolume: int64Ptr(1500), DataStatus: common.DataStatusAvailable},
		{YearMonth: "2026-09", SearchVolume: int64Ptr(1500), DataStatus: common.DataStatusAvailable},
		{YearMonth: "2026-10", SearchVolume: int64Ptr(1500), DataStatus: common.DataStatusAvailable},
	}

	in := analytics.ProductBrandInput{
		ProductID:    1,
		ProductName:  "دستگاه فشارسنج بازویی دیجیتال",
		CategoryName: "تجهیزات پزشکی خانگی",
		BrandKeywordMap: map[string][]analytics.BrandKeywordMetricData{
			"omron": {
				{
					KeywordID:          10,
					Term:               "فشارسنج امرن",
					ProviderName:       "google_ads",
					GeoScope:           "Global-All",
					PeriodStart:        "2026-05",
					PeriodEnd:          "2026-10",
					DataStatus:         common.DataStatusAvailable,
					AvgMonthlySearches: int64Ptr(1500),
					MonthlyVolumes:     omronMonths,
				},
			},
			"beurer": {
				{
					KeywordID:          11,
					Term:               "فشارسنج بیورر",
					ProviderName:       "google_ads",
					GeoScope:           "Global-All",
					PeriodStart:        "2026-05",
					PeriodEnd:          "2026-10",
					DataStatus:         common.DataStatusAvailable,
					AvgMonthlySearches: int64Ptr(500),
				},
			},
			// Microlife و Rossmax بدون داده => باید وضعیت نامشخص بگیرند
		},
	}

	hist, comp := analyzer.AnalyzeProduct(in, time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC))
	if len(hist) < 4 {
		t.Fatalf("برای فشارسنج باید حداقل ۴ برند مرتبط (Omron, Beurer, Microlife, Rossmax) شناسایی شود؛ len=%d", len(hist))
	}

	if !comp.Comparable {
		t.Fatalf("Omron و Beurer از منبع و دوره یکسان هستند و باید قابل مقایسه باشند: %s", comp.ComparabilityReason)
	}
	if comp.KnownBrandsCount != 2 || comp.UnknownBrandsCount < 2 || comp.GrowingBrandsCount != 1 {
		t.Fatalf("آمار برندهای شناخته‌شده/نامشخص/رو‌به‌رشد نادرست است: %+v", comp)
	}

	// برند اول باید Omron با سهم 75%، رشد 50% و وضعیت recommended باشد
	top := comp.Brands[0]
	if top.BrandName != "Omron" || top.DemandSharePct == nil || *top.DemandSharePct != 75.0 {
		t.Errorf("برند اول باید Omron با سهم 75%% باشد: %+v", top)
	}
	if top.GrowthPct == nil || *top.GrowthPct != 50.0 || !top.IsGrowing || top.RecommendationStatus != "recommended" {
		t.Errorf("رشد یا پیشنهاد Omron نادرست است: %+v", top)
	}

	// برندهای بدون داده باید unknown_data باشند و هیچ سهم تقاضا یا عدد جعلی نگیرند
	for _, b := range comp.Brands {
		if b.BrandName == "Microlife" || b.BrandName == "Rossmax" {
			if b.RecommendationStatus != "unknown_data" || b.DemandMetric != nil || b.DemandSharePct != nil {
				t.Errorf("برند %s بدون داده باید unknown_data و nil باشد: %+v", b.BrandName, b)
			}
		}
	}
}

func TestBuildBrandComparison_RejectsSharesWhenSourcesOrScopesMismatch(t *testing.T) {
	v1 := 2000.0
	v2 := 1000.0
	comp := BuildBrandComparison("تست عدم تجانس منابع", nil, []analytics.BrandAnalysisItem{
		{
			BrandName:      "Omron",
			ProviderName:   "google_ads",
			GeoScope:       "Global-All",
			DataStatus:     string(common.DataStatusAvailable),
			DemandMetric:   &v1,
			DataConfidence: 80,
		},
		{
			BrandName:      "Beurer",
			ProviderName:   "google_search_console",
			GeoScope:       "IR",
			DataStatus:     string(common.DataStatusAvailable),
			DemandMetric:   &v2,
			DataConfidence: 80,
		},
	})

	if comp.Comparable {
		t.Fatal("مقایسه سهم تقاضا بین دو منبع متفاوت (google_ads و google_search_console) باید غیرمجاز اعلام شود")
	}
	for _, b := range comp.Brands {
		if b.DemandSharePct != nil {
			t.Errorf("وقتی داده‌ها قابل مقایسه نیستند، DemandSharePct باید nil باشد: %+v", b)
		}
	}
}