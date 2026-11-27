package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func TestApp_Top100OpportunitiesAndGroupComparisonFlow(t *testing.T) {
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketIntelAppTest")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیر تست: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}

	application := NewApp(paths, db)
	application.SetSecretStore(security.NewMemorySecretStore())
	application.Startup(context.Background())
	defer application.Shutdown(context.Background())

	// ۱. ورود ۳ محصول با وضعیت‌های متفاوت
	prodCSV := filepath.Join(tempDir, "products.csv")
	_ = os.WriteFile(prodCSV, []byte(
		"\ufeffنام محصول,برند,دسته‌بندی,قیمت خرید,قیمت فروش,موجودی,سایت منبع\n"+
			"دستگاه فشارسنج بازویی امرن M3,Omron,تجهیزات خانگی,2000000,3200000,ناموجود,med1.ir\n"+
			"پالس اکسیمتر انگشتی بیورر PO30,Beurer,تجهیزات خانگی,1400000,1600000,موجود,med1.ir\n"+
			"تجهیز بدون داده گوگل,Generic,تجهیزات تخصصی,,,ناموجود,med2.ir\n",
	), 0o644)

	insp, err := application.InspectImportFile(prodCSV, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل محصولات: %v", err)
	}
	if _, err := application.ImportProductsFile(service.ImportRequest{
		FilePath: prodCSV,
		Mapping:  insp.SuggestedMapping,
	}); err != nil {
		t.Fatalf("خطا در Import محصولات: %v", err)
	}
	if _, err := application.ExtractBatchKeywords(true, 20); err != nil {
		t.Fatalf("خطا در استخراج کلیدواژه‌ها: %v", err)
	}

	// ۲. ورود ۱۲ ماه داده واقعی برای محصول ۱ و ۲
	metricsCSV := filepath.Join(tempDir, "metrics.csv")
	_ = os.WriteFile(metricsCSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),"+
			"2025-11,2025-12,2026-01,2026-02,2026-03,2026-04,2026-05,2026-06,2026-07,2026-08,2026-09,2026-10\n"+
			"دستگاه فشارسنج بازویی امرن M3,2800,Low,24,1600,1800,2000,2200,2400,2600,2800,3000,3200,3500,3800,4100\n"+
			"پالس اکسیمتر انگشتی بیورر PO30,1000,High,84,900,920,940,960,,980,1000,1010,1020,1030,1040,1050\n",
	), 0o644)

	if _, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath:     metricsCSV,
		ProviderName: "keyword_planner_csv",
		GeoScope:     "Global-All",
	}); err != nil {
		t.Fatalf("خطا در ورود فایل متریک‌ها: %v", err)
	}

	// ۳. محاسبه امتیازها (Demand + Business Opportunity)
	if _, err := application.ScoreProductsBatch(false, 20); err != nil {
		t.Fatalf("خطا در ScoreProductsBatch: %v", err)
	}

	// ۴. بررسی GetTopProducts
	top, err := application.GetTopProducts(analytics.TopProductsQuery{
		SortBy:        "business_opportunity",
		MinConfidence: 40,
		Limit:         100,
	})
	if err != nil || top.TotalEligible != 2 || top.ExcludedNoScore != 1 {
		t.Fatalf("نتیجه GetTopProducts نادرست است: %+v err=%v", top, err)
	}
	if top.Items[0].ProductID != 1 || top.Items[0].Rank != 1 {
		t.Errorf("رتبه اول باید محصول ۱ باشد: %+v", top.Items[0])
	}

	// ۵. بررسی DetectMarketOpportunities
	opps, err := application.DetectMarketOpportunities(analytics.OpportunityQuery{
		OpportunityType: "all",
		MinConfidence:   40,
	})
	if err != nil || opps.TotalOpportunities < 3 {
		t.Fatalf("نتیجه DetectMarketOpportunities نادرست است: total=%d counts=%+v err=%v", opps.TotalOpportunities, opps.TypeCounts, err)
	}
	if opps.TypeCounts[analytics.OpportunityHighDemandLowComp] != 1 || opps.TypeCounts[analytics.OpportunitySupplyGap] != 1 {
		t.Errorf("انواع فرصت شناسایی‌شده ناقص است: %+v", opps.TypeCounts)
	}

	// ۶. بررسی CompareProducts (۲ محصول هم‌منبع)
	cmp, err := application.CompareProducts([]int64{1, 2})
	if err != nil || !cmp.TrendChartComparable || cmp.ProductCount != 2 {
		t.Fatalf("نتیجه CompareProducts نادرست است: comparable=%v count=%d err=%v", cmp.TrendChartComparable, cmp.ProductCount, err)
	}
	if cmp.Highlights.BestOpportunityProductID == nil || *cmp.Highlights.BestOpportunityProductID != 1 {
		t.Errorf("برترین فرصت تجاری در مقایسه باید محصول ۱ باشد: %+v", cmp.Highlights)
	}
}