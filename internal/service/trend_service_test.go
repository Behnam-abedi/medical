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

func TestTrendService_SQLiteRisingFallingAndOverviewFiltering(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "trend_svc_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	trendSvc := NewTrendService(trendRepo)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه فشارسنج بازویی امرن", Brand: "Omron", CategoryName: "تجهیزات خانگی"},
		{Name: "دستگاه تب‌سنج قدیمی", Brand: "Beurer", CategoryName: "تجهیزات خانگی"},
		{Name: "محصول بدون متریک گوگل", Brand: "Yuwell", CategoryName: "تجهیزات تنفسی"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	_, _ = kwSvc.AddManualKeyword(ctx, analytics.AddManualKeywordRequest{
		ProductID: 1, Term: "فشارسنج امرن اصلی", KeywordType: "primary", IntentType: "commercial", RelevanceScore: 1.0,
	})
	_, _ = kwSvc.AddManualKeyword(ctx, analytics.AddManualKeywordRequest{
		ProductID: 2, Term: "تب سنج قدیمی", KeywordType: "primary", IntentType: "commercial", RelevanceScore: 1.0,
	})

	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	risingMonthly := make([]analytics.MonthlyVolumeInput, 12)
	fallingMonthly := make([]analytics.MonthlyVolumeInput, 12)
	for i := 0; i < 12; i++ {
		ym := start.AddDate(0, i, 0).Format("2006-01")
		rv := int64(1000 + i*200)
		fv := int64(3200 - i*200)
		if i == 5 {
			risingMonthly[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: nil, DataStatus: common.DataStatusNoData}
		} else {
			risingMonthly[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: &rv, DataStatus: common.DataStatusAvailable}
		}
		fallingMonthly[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: &fv, DataStatus: common.DataStatusAvailable}
	}

	avgR, avgF := int64(2100), int64(2100)
	_, err = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "فشارسنج امرن اصلی", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avgR, MonthlyVolumes: risingMonthly,
		},
		{
			Term: "تب سنج قدیمی", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avgF, MonthlyVolumes: fallingMonthly,
		},
	})
	if err != nil {
		t.Fatalf("خطا در ذخیره متریک‌های ماهانه: %v", err)
	}

	p1Trend, err := trendSvc.AnalyzeProductTrend(ctx, 1)
	if err != nil {
		t.Fatalf("خطا در AnalyzeProductTrend محصول ۱: %v", err)
	}
	if p1Trend.TrendDirection != string(common.TrendRising) || p1Trend.ValidMonthsCount != 11 {
		t.Fatalf("تحلیل محصول ۱ نادرست است: dir=%s valid=%d", p1Trend.TrendDirection, p1Trend.ValidMonthsCount)
	}

	risingOv, err := trendSvc.ListTrendOverview(ctx, analytics.TrendOverviewQuery{
		TrendDirection: string(common.TrendRising),
	})
	if err != nil || risingOv.RisingCount != 1 || risingOv.FallingCount != 1 || len(risingOv.Items) != 1 {
		t.Fatalf("نمای کلی روندها نادرست است: %+v err=%v", risingOv, err)
	}
	if risingOv.Items[0].ProductID != 1 {
		t.Errorf("محصول صعودی باید محصول #1 باشد ولی #%d برگشت", risingOv.Items[0].ProductID)
	}
}