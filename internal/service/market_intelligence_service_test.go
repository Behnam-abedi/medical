package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func TestMarketIntelligenceService_Top100OpportunitiesAndGroupCompare(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "market_intel_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	intelRepo := sqlite.NewIntelligenceRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	scoringSvc := NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, nil)
	intelSvc := NewMarketIntelligenceService(intelRepo, trendSvc)

	// ۱. درج ۳ محصول:
	// محصول ۱: پرتقاضا، رقابت کم، حاشیه سود ۳۷.۵٪، ناموجود (شکاف عرضه)
	// محصول ۲: تقاضای متوسط، رقابت بالا، موجود
	// محصول ۳: بدون هیچ داده گوگل (نباید وارد ۱۰۰ محصول برتر یا فرصت‌ها شود)
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{
			Name:         "دستگاه فشارسنج بازویی امرن M3",
			Brand:        "Omron",
			CategoryName: "تجهیزات خانگی",
			BuyPrice:     int64PtrVal(2000000),
			SellPrice:    int64PtrVal(3200000),
			StockStatus:  "out_of_stock",
			SourceSite:   "med1.ir",
		},
		{
			Name:         "پالس اکسیمتر انگشتی بیورر PO30",
			Brand:        "Beurer",
			CategoryName: "تجهیزات خانگی",
			BuyPrice:     int64PtrVal(1400000),
			SellPrice:    int64PtrVal(1600000),
			StockStatus:  "in_stock",
			SourceSite:   "med1.ir",
		},
		{
			Name:         "محصول بدون داده بازار",
			Brand:        "Generic",
			CategoryName: "تجهیزات تخصصی",
		},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	if _, err := kwSvc.ExtractBatch(ctx, true, 50); err != nil {
		t.Fatalf("خطا در استخراج کلمات کلیدی: %v", err)
	}

	// ۲. ثبت ۱۲ ماه داده واقعی (با ۱ ماه خالی برای محصول ۲ جهت تست حفظ شکاف در مقایسه)
	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	monthsP1 := make([]analytics.MonthlyVolumeInput, 12)
	monthsP2 := make([]analytics.MonthlyVolumeInput, 12)
	for i := 0; i < 12; i++ {
		ym := start.AddDate(0, i, 0).Format("2006-01")
		v1 := int64(1600 + i*220)
		v2 := int64(900 + i*20)
		monthsP1[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: &v1, DataStatus: common.DataStatusAvailable}
		if i == 4 {
			monthsP2[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: nil, DataStatus: common.DataStatusNoData}
		} else {
			monthsP2[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: &v2, DataStatus: common.DataStatusAvailable}
		}
	}

	avg1, avg2 := int64(2810), int64(1010)
	comp1, comp2 := 24.0, 82.0
	_, err = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "دستگاه فشارسنج بازویی امرن M3", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avg1, Competition: "low", CompetitionIndex: &comp1,
			MonthlyVolumes: monthsP1,
		},
		{
			Term: "پالس اکسیمتر انگشتی بیورر PO30", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avg2, Competition: "high", CompetitionIndex: &comp2,
			MonthlyVolumes: monthsP2,
		},
	})
	if err != nil {
		t.Fatalf("خطا در ثبت متریک‌های ماهانه: %v", err)
	}

	// ۳. محاسبه امتیاز هر ۳ محصول
	if _, err := scoringSvc.ScoreProductsBatch(ctx, false, 50); err != nil {
		t.Fatalf("خطا در امتیازدهی گروهی: %v", err)
	}

	// ۴. بررسی «۱۰۰ محصول برتر» -> محصول ۳ بدون داده نباید در لیست باشد و محصول ۱ باید رتبه ۱ باشد
	topRes, err := intelSvc.GetTopProducts(ctx, analytics.TopProductsQuery{
		SortBy:        "business_opportunity",
		MinConfidence: 40,
		Limit:         100,
	})
	if err != nil {
		t.Fatalf("خطا در GetTopProducts: %v", err)
	}
	if topRes.TotalEligible != 2 || topRes.ExcludedNoScore != 1 || len(topRes.Items) != 2 {
		t.Fatalf("نتیجه ۱۰۰ محصول برتر نادرست است: %+v", topRes)
	}
	if topRes.Items[0].ProductID != 1 || topRes.Items[0].Rank != 1 {
		t.Errorf("رتبه ۱ باید محصول ۱ باشد: %+v", topRes.Items[0])
	}

	// ۵. بررسی «فرصت‌های جدید بازار» -> شناسایی شکاف عرضه، تقاضای بالا/رقابت کم، رشد سریع و حاشیه سود برای محصول ۱
	oppRes, err := intelSvc.DetectMarketOpportunities(ctx, analytics.OpportunityQuery{
		OpportunityType: "all",
		MinConfidence:   40,
	})
	if err != nil || oppRes.TotalOpportunities < 3 {
		t.Fatalf("نتیجه شناسایی فرصت‌ها نادرست است: total=%d counts=%+v err=%v", oppRes.TotalOpportunities, oppRes.TypeCounts, err)
	}
	if oppRes.TypeCounts[analytics.OpportunitySupplyGap] != 1 || oppRes.TypeCounts[analytics.OpportunityHighDemandLowComp] != 1 {
		t.Errorf("دسته‌بندی فرصت‌های محصول ۱ ناقص است: %+v", oppRes.TypeCounts)
	}

	// ۶. بررسی «مقایسه گروهی محصولات» (اعتبارسنجی <2، مقایسه محصول ۱ و ۲، محور زمانی یکسان و حفظ شکاف)
	if _, err := intelSvc.CompareProducts(ctx, []int64{1}); err == nil {
		t.Fatal("مقایسه کمتر از ۲ محصول باید خطا برگرداند")
	}

	cmp, err := intelSvc.CompareProducts(ctx, []int64{1, 2})
	if err != nil {
		t.Fatalf("خطا در CompareProducts: %v", err)
	}
	if !cmp.TrendChartComparable || cmp.ProductCount != 2 || len(cmp.UnifiedMonths) < 12 {
		t.Fatalf("خروجی مقایسه گروهی نادرست است: comparable=%v count=%d months=%d", cmp.TrendChartComparable, cmp.ProductCount, len(cmp.UnifiedMonths))
	}
	if cmp.Highlights.BestOpportunityProductID == nil || *cmp.Highlights.BestOpportunityProductID != 1 {
		t.Errorf("بهترین فرصت تجاری در مقایسه باید محصول ۱ باشد: %+v", cmp.Highlights)
	}
}