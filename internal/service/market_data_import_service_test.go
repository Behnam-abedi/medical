package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/repository/sqlite"
)

func setupMarketImportTest(t *testing.T) (*sqlite.HistoryRepository, *MarketDataImportService) {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "market_import_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	histRepo := sqlite.NewHistoryRepository(db)
	return histRepo, NewMarketDataImportService(histRepo, nil)
}

func TestMarketDataImportService_KeywordPlannerCSVWithMonthlyGapsAndRanges(t *testing.T) {
	ctx := context.Background()
	histRepo, svc := setupMarketImportTest(t)

	csvText := "\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),Searches: Aug 2026,Searches: Sep 2026,Searches: Oct 2026\n" +
		"فشارسنج بازویی,2400,Medium,55,2100,,2700\n" +
		"پالس اکسیمتر انگشتی,100 - 1K,Low,18,,,\n" +
		"کلمه بدون داده گوگل,-,,,,,\n"

	csvPath := filepath.Join(t.TempDir(), "kw_planner.csv")
	if err := os.WriteFile(csvPath, []byte(csvText), 0o644); err != nil {
		t.Fatalf("خطا در ساخت فایل تست: %v", err)
	}

	res, err := svc.ImportKeywordMetricsFile(ctx, KeywordMetricsImportRequest{
		FilePath:     csvPath,
		ProviderName: "keyword_planner_csv",
		GeoScope:     "Global-FA",
		DataNature:   string(common.DataNatureSourceEstimated),
	})
	if err != nil {
		t.Fatalf("خطا در ImportKeywordMetricsFile: %v", err)
	}
	if res.SnapshotID <= 0 || res.SavedRecords != 3 || res.DataAvailableCount != 2 || res.NoDataCount != 1 {
		t.Fatalf("آمار ورود فایل Keyword Planner نادرست است: %+v", res)
	}

	// بررسی کلیدواژه اول: حجم دقیق 2400 و ماه وسط (2026-09) خالی بدون عدد ساختگی
	h1, err := histRepo.ListKeywordMetricHistory(ctx, 1, 5)
	if err != nil || len(h1) != 1 || *h1[0].AvgMonthlySearches != 2400 || len(h1[0].MonthlyVolumes) != 3 {
		t.Fatalf("داده کلیدواژه اول نادرست ثبت شده: %+v err=%v", h1, err)
	}
	if h1[0].MonthlyVolumes[1].YearMonth != "2026-09" || h1[0].MonthlyVolumes[1].SearchVolume != nil {
		t.Errorf("ماه خالی 2026-09 باید nil ثبت شده باشد: %+v", h1[0].MonthlyVolumes[1])
	}

	// بررسی کلیدواژه دوم (بازه 100 - 1K): نباید عدد جعلی وسط بازه ساخته شده باشد
	h2, _ := histRepo.ListKeywordMetricHistory(ctx, 2, 5)
	if h2[0].AvgMonthlySearches != nil || h2[0].ValidityStatus != "range_only_no_point_estimate" || !strings.Contains(h2[0].RawMetaJSON, "100 - 1K") {
		t.Errorf("مقدار بازه‌ای باید بدون عدد میانی جعلی و با متادیتای بازه ذخیره شود: %+v", h2[0])
	}

	// بررسی کلیدواژه سوم (بدون داده): No Data و nil
	h3, _ := histRepo.ListKeywordMetricHistory(ctx, 3, 5)
	if h3[0].DataStatus != common.DataStatusNoData || h3[0].AvgMonthlySearches != nil {
		t.Errorf("کلیدواژه سوم باید No Data باشد: %+v", h3[0])
	}
}

func TestMarketDataImportService_OfficialGoogleTrendsCSV(t *testing.T) {
	ctx := context.Background()
	histRepo, svc := setupMarketImportTest(t)

	trendsCSV := "Category: All categories\n\n" +
		"Month,فشارسنج بازویی: (Iran),پالس اکسیمتر: (Iran)\n" +
		"2026-08,65,40\n" +
		"2026-09,,<1\n" +
		"2026-10,100,52\n"

	csvPath := filepath.Join(t.TempDir(), "multiTimeline.csv")
	if err := os.WriteFile(csvPath, []byte(trendsCSV), 0o644); err != nil {
		t.Fatalf("خطا در نوشتن فایل Trends تست: %v", err)
	}

	res, err := svc.ImportGoogleTrendsCSV(ctx, TrendsCSVImportRequest{
		FilePath:          csvPath,
		ComparisonGroupID: "ir-trends-group-1",
		GeoScope:          "IR",
	})
	if err != nil {
		t.Fatalf("خطا در ImportGoogleTrendsCSV: %v", err)
	}
	if res.SavedRecords != 2 || res.ComparisonGroupID != "ir-trends-group-1" {
		t.Fatalf("نتیجه ورود Google Trends نادرست است: %+v", res)
	}

	series, err := histRepo.ListTrendsHistory(ctx, nil, nil, 10)
	if err != nil || len(series) != 2 {
		t.Fatalf("باید ۲ سری زمانی در یک گروه نرمال‌سازی ذخیره شده باشد: len=%d err=%v", len(series), err)
	}
	if series[0].ComparisonGroupID != series[1].ComparisonGroupID || series[0].DataNature != common.DataNatureRelativeIndex {
		t.Errorf("هر دو سری باید شناسه گروه مقایسه یکسان و ماهیت relative_index داشته باشند: %+v", series)
	}
}

func TestMarketDataImportService_GoogleSearchConsoleActualIranData(t *testing.T) {
	ctx := context.Background()
	histRepo, svc := setupMarketImportTest(t)

	gscCSV := "Top queries,Clicks,Impressions,CTR,Position\n" +
		"خرید فشارسنج امرن,142,3850,3.69%,4.2\n" +
		"قیمت پالس اکسیمتر بیورر,89,2120,4.2%,5.8\n"

	csvPath := filepath.Join(t.TempDir(), "Queries.csv")
	if err := os.WriteFile(csvPath, []byte(gscCSV), 0o644); err != nil {
		t.Fatalf("خطا در نوشتن فایل GSC تست: %v", err)
	}

	res, err := svc.ImportSearchConsoleFile(ctx, SearchConsoleImportRequest{
		FilePath:    csvPath,
		GeoScope:    "IR",
		PeriodStart: "2026-10-01",
		PeriodEnd:   "2026-10-31",
	})
	if err != nil {
		t.Fatalf("خطا در ImportSearchConsoleFile: %v", err)
	}
	if res.SavedRecords != 2 || res.ProviderName != "google_search_console" {
		t.Fatalf("نتیجه ورود GSC نادرست است: %+v", res)
	}

	h1, err := histRepo.ListKeywordMetricHistory(ctx, 1, 5)
	if err != nil || len(h1) != 1 {
		t.Fatalf("خطا در خواندن تاریخچه GSC: %v", err)
	}
	if h1[0].DataNature != common.DataNatureActual || h1[0].GeoScope != "IR" || *h1[0].AvgMonthlySearches != 3850 {
		t.Errorf("داده GSC باید با ماهیت actual و geo=IR ثبت شده باشد: %+v", h1[0])
	}
}