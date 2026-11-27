package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	domainreport "medmarket-intelligence/internal/domain/report"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestReportService_GenerateCompareAndExportExcelAndPrintableHTML(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "report_svc_test.db"))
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
	aiRepo := sqlite.NewAIRepository(db)
	reportRepo := sqlite.NewReportRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	scoringSvc := NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, nil)
	intelSvc := NewMarketIntelligenceService(intelRepo, trendSvc)
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, security.NewMemorySecretStore(), nil)
	reportSvc := NewReportService(reportRepo, intelSvc, aiSvc, filepath.Join(root, "exports"), nil)

	// ۱. درج ۲ محصول (یکی با داده کامل و یکی بدون داده) + تست ضد XSS در یادداشت گزارش
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{
			Name: "دستگاه فشارسنج بازویی امرن M3", Brand: "Omron", CategoryName: "تجهیزات خانگی",
			BuyPrice: int64PtrVal(2000000), SellPrice: int64PtrVal(3200000), StockStatus: "out_of_stock", SourceSite: "med.ir",
		},
		{
			Name: "محصول بدون داده بازار", Brand: "Generic", CategoryName: "تجهیزات تخصصی",
		},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	_, _ = kwSvc.ExtractBatch(ctx, true, 20)

	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	months := make([]analytics.MonthlyVolumeInput, 12)
	for i := 0; i < 12; i++ {
		v := int64(1500 + i*200)
		months[i] = analytics.MonthlyVolumeInput{
			YearMonth: start.AddDate(0, i, 0).Format("2006-01"), SearchVolume: &v, DataStatus: common.DataStatusAvailable,
		}
	}
	avgV := int64(2600)
	compIdx := 25.0
	_, _ = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "دستگاه فشارسنج بازویی امرن M3", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avgV, Competition: "low", CompetitionIndex: &compIdx, MonthlyVolumes: months,
		},
	})
	_, _ = scoringSvc.ScoreProductsBatch(ctx, false, 20)

	// ۲. تولید گزارش ماه اول
	rep1, err := reportSvc.GenerateMonthlyReport(ctx, domainreport.GenerateMonthlyReportRequest{
		ReportMonth:   "2026-10",
		MinConfidence: 40,
		Notes:         "گزارش پایه <script>alert(1)</script>",
	})
	if err != nil {
		t.Fatalf("خطا در تولید گزارش اول: %v", err)
	}
	if rep1.KPIs.TotalActiveProducts != 2 || rep1.KPIs.ScoredProductsCount != 1 || rep1.KPIs.UnscoredProductsCount != 1 {
		t.Fatalf("آمار KPIهای گزارش اول نادرست است: %+v", rep1.KPIs)
	}
	if rep1.Comparison.Comparable {
		t.Error("اولین گزارش نباید Comparable=true باشد")
	}

	// ۳. تولید گزارش ماه دوم و بررسی مقایسه خودکار با گزارش اول
	rep2, err := reportSvc.GenerateMonthlyReport(ctx, domainreport.GenerateMonthlyReportRequest{
		ReportMonth:   "2026-11",
		MinConfidence: 40,
	})
	if err != nil {
		t.Fatalf("خطا در تولید گزارش دوم: %v", err)
	}
	if !rep2.Comparison.Comparable || rep2.Comparison.PreviousReportID == nil || *rep2.Comparison.PreviousReportID != rep1.ID {
		t.Fatalf("گزارش دوم باید با گزارش اول مقایسه شده باشد: %+v", rep2.Comparison)
	}

	// ۴. خروجی Excel و بررسی ساختار ۵ شیت
	xlsxPath := filepath.Join(root, "exports", "report_test.xlsx")
	expXlsx, err := reportSvc.ExportReport(ctx, domainreport.ExportReportRequest{
		ReportID:   rep1.ID,
		Format:     "xlsx",
		OutputPath: xlsxPath,
	})
	if err != nil || len(expXlsx.Sheets) != 5 || expXlsx.SizeBytes == 0 {
		t.Fatalf("خروجی Excel ناموفق بود: %+v err=%v", expXlsx, err)
	}
	xf, err := excelize.OpenFile(xlsxPath)
	if err != nil {
		t.Fatalf("فایل Excel تولیدشده قابل باز کردن نیست: %v", err)
	}
	if len(xf.GetSheetList()) != 5 {
		t.Errorf("فایل Excel باید ۵ شیت داشته باشد: %v", xf.GetSheetList())
	}
	_ = xf.Close()

	// ۵. خروجی HTML چاپی/PDF و بررسی Escape ایمن XSS و نبود CDN خارجی
	htmlPath := filepath.Join(root, "exports", "report_test.html")
	expHTML, err := reportSvc.ExportReport(ctx, domainreport.ExportReportRequest{
		ReportID:   rep1.ID,
		Format:     "html",
		OutputPath: htmlPath,
	})
	if err != nil || expHTML.SizeBytes == 0 {
		t.Fatalf("خروجی HTML چاپی ناموفق بود: %+v err=%v", expHTML, err)
	}
	rawHTML, _ := os.ReadFile(htmlPath)
	htmlStr := string(rawHTML)
	if strings.Contains(htmlStr, "<script>alert(1)</script>") {
		t.Fatal("تگ script در یادداشت گزارش باید به‌صورت ایمن Escape شده باشد (محافظت XSS)")
	}
	if strings.Contains(htmlStr, "http://") || strings.Contains(htmlStr, "https://") {
		t.Fatal("گزارش چاپی HTML نباید هیچ وابستگی به CDN یا لینک خارجی داشته باشد")
	}
}