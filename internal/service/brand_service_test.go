package service

import (
	"context"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func TestBrandAndKeywordAnalyticsService_FullSQLiteFlow(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "brand_svc_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)

	// ۱. درج ۲ محصول از دو برند مطرح
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه فشارسنج بازویی امرن M3", Brand: "Omron", CategoryName: "تجهیزات خانگی"},
		{Name: "فشارسنج بازویی بیورر BM28", Brand: "Beurer", CategoryName: "تجهیزات خانگی"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ۲. استخراج ۱۲گانه کلمات کلیدی
	if _, err := kwSvc.ExtractBatch(ctx, true, 100); err != nil {
		t.Fatalf("خطا در استخراج کلمات کلیدی: %v", err)
	}

	// ۳. ثبت متریک واقعی هم‌منبع برای کلیدواژه‌های برندی Omron و Beurer (با ۶ ماه روند رشد برای Omron)
	volOmron := int64(2400)
	volBeurer := int64(800)
	m1, m2 := int64(1800), int64(2700)
	_, err = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term:               "امرن",
			Language:           "fa",
			ProviderName:       "google_ads",
			GeoScope:           "Global-All",
			PeriodStart:        "2026-05",
			PeriodEnd:          "2026-10",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &volOmron,
			MonthlyVolumes: []analytics.MonthlyVolumeInput{
				{YearMonth: "2026-05", SearchVolume: &m1, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-06", SearchVolume: &m1, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-07", SearchVolume: &m1, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-08", SearchVolume: &m2, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-09", SearchVolume: &m2, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-10", SearchVolume: &m2, DataStatus: common.DataStatusAvailable},
			},
		},
		{
			Term:               "بیورر",
			Language:           "fa",
			ProviderName:       "google_ads",
			GeoScope:           "Global-All",
			PeriodStart:        "2026-05",
			PeriodEnd:          "2026-10",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &volBeurer,
		},
	})
	if err != nil {
		t.Fatalf("خطا در ثبت متریک برندها: %v", err)
	}

	// ۴. اجرای تحلیل گروهی برندها و بررسی ذخیره در brand_metrics_history
	runRes, err := brandSvc.AnalyzeBrandsBatch(ctx, 100)
	if err != nil || runRes.AnalyzedProducts != 2 || runRes.SavedRecords == 0 {
		t.Fatalf("خطا در AnalyzeBrandsBatch: res=%+v err=%v", runRes, err)
	}

	// ۵. بررسی نمای تجمعی برندهای بازار و قابلیت مقایسه سهم تقاضا
	agg, err := brandSvc.ListBrandAnalytics(ctx, analytics.BrandListQuery{Limit: 50})
	if err != nil {
		t.Fatalf("خطا در ListBrandAnalytics: %v", err)
	}
	if !agg.Comparable || agg.KnownBrandsCount != 2 || agg.GrowingBrandsCount != 1 {
		t.Fatalf("نتیجه مقایسه تجمعی برندها نادرست است: %+v", agg)
	}
	if agg.Brands[0].BrandName != "Omron" || agg.Brands[0].DemandSharePct == nil || *agg.Brands[0].DemandSharePct != 75.0 {
		t.Errorf("برند برتر باید Omron با سهم 75%% باشد: %+v", agg.Brands[0])
	}

	// ۶. بررسی گزارش تحلیلی کلمات کلیدی (زیرمرحله ۱۳)
	kwSummary, err := brandSvc.GetKeywordAnalyticsSummary(ctx, 10)
	if err != nil {
		t.Fatalf("خطا در GetKeywordAnalyticsSummary: %v", err)
	}
	if kwSummary.WithDataCount != 2 || len(kwSummary.TopBrandKeywords) < 2 {
		t.Errorf("گزارش تحلیلی کلمات کلیدی نادرست است: withData=%d topBrand=%d", kwSummary.WithDataCount, len(kwSummary.TopBrandKeywords))
	}
}