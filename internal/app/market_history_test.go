package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func TestApp_MarketDataImportSnapshotsAndComparisonFlow(t *testing.T) {
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketHistoryTest")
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

	// ۱. ورود دو دوره متوالی فایل متریک کلمات کلیدی (تست Append-Only + مقایسه دوره‌ها)
	csv1Path := filepath.Join(tempDir, "period1.csv")
	_ = os.WriteFile(csv1Path, []byte("\ufeffKeyword,Avg. monthly searches,Competition\nفشارسنج بازویی,1200,Low\n"), 0o644)

	res1, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath:     csv1Path,
		ProviderName: "manual_keyword_import",
		GeoScope:     "IR",
		ScopeSummary: "دوره آبان",
	})
	if err != nil || res1.SavedRecords != 1 {
		t.Fatalf("خطا در ورود دوره اول: res=%+v err=%v", res1, err)
	}

	csv2Path := filepath.Join(tempDir, "period2.csv")
	_ = os.WriteFile(csv2Path, []byte("\ufeffKeyword,Avg. monthly searches,Competition\nفشارسنج بازویی,1800,Low\n"), 0o644)

	res2, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath:     csv2Path,
		ProviderName: "manual_keyword_import",
		GeoScope:     "IR",
		ScopeSummary: "دوره آذر",
	})
	if err != nil || res2.SavedRecords != 1 {
		t.Fatalf("خطا در ورود دوره دوم: res=%+v err=%v", res2, err)
	}

	// ۲. بررسی فهرست اسنپ‌شات‌ها و مقایسه دو دوره
	snaps, err := application.ListDataSnapshots(20)
	if err != nil || len(snaps) != 2 {
		t.Fatalf("باید ۲ اسنپ‌شات مستقل ثبت شده باشد: len=%d err=%v", len(snaps), err)
	}

	comp, err := application.CompareDataSnapshots(res1.SnapshotID, res2.SnapshotID, 50)
	if err != nil || comp.TotalCompared != 1 || comp.ImprovedCount != 1 {
		t.Fatalf("نتیجه مقایسه دو اسنپ‌شات نادرست است: %+v err=%v", comp, err)
	}
	if comp.Items[0].DeltaAbs == nil || *comp.Items[0].DeltaAbs != 600 {
		t.Errorf("تغییر مطلق باید +600 باشد: %+v", comp.Items[0])
	}

	// ۳. بررسی حفظ هر ۲ رکورد تاریخی برای کلیدواژه ۱
	hist, err := application.GetKeywordMetricHistory(1, 10)
	if err != nil || len(hist) != 2 {
		t.Fatalf("تاریخچه کلیدواژه باید هر ۲ دوره را حفظ کرده باشد: len=%d err=%v", len(hist), err)
	}

	// ۴. ورود فایل رسمی Google Trends CSV و بررسی ثبت در تاریخچه Trends
	trendsPath := filepath.Join(tempDir, "trends.csv")
	_ = os.WriteFile(trendsPath, []byte("Category: All categories\n\nMonth,فشارسنج بازویی: (Iran)\n2026-09,62\n2026-10,88\n"), 0o644)

	trendsRes, err := application.ImportGoogleTrendsCSV(service.TrendsCSVImportRequest{
		FilePath:          trendsPath,
		ComparisonGroupID: "app-test-group",
		GeoScope:          "IR",
	})
	if err != nil || trendsRes.SavedRecords != 1 {
		t.Fatalf("خطا در ورود فایل Trends: res=%+v err=%v", trendsRes, err)
	}

	trendsList, err := application.ListTrendsHistory(nil, nil, 10)
	if err != nil || len(trendsList) != 1 || trendsList[0].ComparisonGroupID != "app-test-group" {
		t.Fatalf("تاریخچه Trends نادرست است: %+v err=%v", trendsList, err)
	}
}