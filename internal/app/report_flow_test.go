package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/config"
	domainreport "medmarket-intelligence/internal/domain/report"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func TestApp_MonthlyReportGenerateCompareExportAndDeleteFlow(t *testing.T) {
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketReportAppTest")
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

	// ۱. ورود محصول، کلیدواژه، متریک ۱۲ ماهه و امتیازدهی
	prodCSV := filepath.Join(tempDir, "products.csv")
	_ = os.WriteFile(prodCSV, []byte(
		"\ufeffنام محصول,برند,دسته‌بندی,قیمت خرید,قیمت فروش,موجودی,سایت منبع\n"+
			"دستگاه فشارسنج بازویی امرن M3,Omron,تجهیزات خانگی,2000000,3200000,ناموجود,med.ir\n",
	), 0o644)
	insp, _ := application.InspectImportFile(prodCSV, "")
	_, _ = application.ImportProductsFile(service.ImportRequest{FilePath: prodCSV, Mapping: insp.SuggestedMapping})
	_, _ = application.ExtractBatchKeywords(true, 10)

	metricsCSV := filepath.Join(tempDir, "metrics.csv")
	_ = os.WriteFile(metricsCSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),"+
			"2025-11,2025-12,2026-01,2026-02,2026-03,2026-04,2026-05,2026-06,2026-07,2026-08,2026-09,2026-10\n"+
			"دستگاه فشارسنج بازویی امرن M3,2600,Low,25,1500,1600,1800,1900,2100,2300,2500,2700,2900,3100,3400,3700\n",
	), 0o644)
	_, _ = application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath: metricsCSV, ProviderName: "keyword_planner_csv", GeoScope: "Global-All",
	})
	_, _ = application.ScoreProduct(1)

	// ۲. تولید گزارش اول و دوم و بررسی مقایسه خودکار
	rep1, err := application.GenerateMonthlyReport(domainreport.GenerateMonthlyReportRequest{
		ReportMonth:   "2026-10",
		MinConfidence: 40,
		Notes:         "دوره مبنا",
	})
	if err != nil || rep1.ID == 0 || rep1.KPIs.ScoredProductsCount != 1 {
		t.Fatalf("تولید گزارش اول ناموفق بود: rep=%+v err=%v", rep1, err)
	}

	rep2, err := application.GenerateMonthlyReport(domainreport.GenerateMonthlyReportRequest{
		ReportMonth:   "2026-11",
		MinConfidence: 40,
	})
	if err != nil || !rep2.Comparison.Comparable {
		t.Fatalf("تولید گزارش دوم یا مقایسه با گزارش اول ناموفق بود: rep=%+v err=%v", rep2, err)
	}

	// ۳. بررسی لیست و خواندن جزئیات گزارش
	list, err := application.ListMonthlyReports(20)
	if err != nil || len(list) != 2 {
		t.Fatalf("فهرست گزارش‌ها باید ۲ عضو داشته باشد: len=%d err=%v", len(list), err)
	}

	loaded, err := application.GetMonthlyReport(rep2.ID)
	if err != nil || loaded == nil || len(loaded.TopProducts) != 1 {
		t.Fatalf("خواندن جزئیات گزارش دوم ناموفق بود: loaded=%+v err=%v", loaded, err)
	}

	// ۴. خروجی Excel و HTML چاپی
	xlsxRes, err := application.ExportMonthlyReport(domainreport.ExportReportRequest{
		ReportID: rep2.ID,
		Format:   "xlsx",
	})
	if err != nil || len(xlsxRes.Sheets) != 5 || xlsxRes.SizeBytes == 0 {
		t.Fatalf("خروجی Excel گزارش ناموفق بود: %+v err=%v", xlsxRes, err)
	}

	htmlRes, err := application.ExportMonthlyReport(domainreport.ExportReportRequest{
		ReportID: rep2.ID,
		Format:   "html",
	})
	if err != nil || htmlRes.SizeBytes == 0 {
		t.Fatalf("خروجی HTML گزارش ناموفق بود: %+v err=%v", htmlRes, err)
	}

	// ۵. حذف گزارش اول و بررسی باقی‌ماندن گزارش دوم
	if err := application.DeleteMonthlyReport(rep1.ID); err != nil {
		t.Fatalf("خطا در حذف گزارش اول: %v", err)
	}
	listAfter, _ := application.ListMonthlyReports(20)
	if len(listAfter) != 1 || listAfter[0].ID != rep2.ID {
		t.Fatalf("پس از حذف گزارش اول باید ۱ گزارش باقی بماند: %+v", listAfter)
	}
}