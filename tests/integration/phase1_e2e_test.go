package integration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"medmarket-intelligence/internal/app"
	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/service"
)

// TestPhase1_CompleteEndToEndWorkflow کل چرخه واقعی مرحله اول را به‌صورت یکپارچه تست می‌کند:
// راه‌اندازی WAL+Migration -> ایمپورت CSV -> دسته‌بندی -> تشابه‌یابی و Undo -> فیلتر و Export ->
// اجرای Job با Worker Pool -> داشبورد واقعی -> بکاپ کامل ZIP، حذف و بازیابی کامل -> بررسی لاگ و مرکز خطاها.
func TestPhase1_CompleteEndToEndWorkflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	root := t.TempDir()
	paths, err := config.ResolvePathsFromBase(root, "MedMarketPhase1E2E")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیرها: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس SQLite: %v", err)
	}

	application := app.NewApp(paths, db)
	liveLogEvents := 0
	liveJobEvents := 0
	application.SetEventEmitter(func(_ context.Context, eventName string, _ ...interface{}) {
		if eventName == "system:log" {
			liveLogEvents++
		}
		if eventName == "jobs:progress" {
			liveJobEvents++
		}
	})
	application.Startup(ctx)
	defer application.Shutdown(context.Background())

	// ۱. بررسی وضعیت دیتابیس (WAL، Foreign Keys و مایگریشن نسخه ۲)
	dbStatus, err := application.GetDatabaseStatus()
	if err != nil || !dbStatus.Connected || !dbStatus.ForeignKeysEnabled || dbStatus.SchemaVersion < 2 {
		t.Fatalf("وضعیت دیتابیس نامعتبر است: %+v err=%v", dbStatus, err)
	}

	// ۲. ورود فایل CSV با ترکیبی از محصولات قیمت‌دار، بدون قیمت و مشابه
	csvPath := filepath.Join(root, "phase1_catalog.csv")
	csvContent := "\ufeffنام محصول,برند,دسته‌بندی,قیمت فروش,موجودی,سایت منبع,کلمات کلیدی\n" +
		"دستگاه فشارسنج بازویی دیجیتال امرن M3,Omron,تجهیزات خانگی,3200000,موجود,med1.ir,\"فشارسنج امرن, فشار خون دیجیتال\"\n" +
		"فشارسنج دیجیتال بازویی امرن M3,Omron,تجهیزات خانگی,3350000,موجود,med2.ir,فشارسنج بازویی\n" +
		"پالس اکسیمتر انگشتی بیورر PO30,Beurer,تجهیزات تشخیصی,,ناموجود,med1.ir,اکسیمتر انگشتی\n" +
		"دستگاه اکسیژن‌ساز ۵ لیتری یوول,Yuwell,تجهیزات تنفسی,24500000,موجود,med3.ir,اکسیژن ساز ۵ لیتری\n"
	if err := os.WriteFile(csvPath, []byte(csvContent), 0o644); err != nil {
		t.Fatalf("خطا در ساخت فایل CSV تست: %v", err)
	}

	inspected, err := application.InspectImportFile(csvPath, "")
	if err != nil || inspected.EstimatedRows != 4 {
		t.Fatalf("خطا در Inspect فایل: %+v err=%v", inspected, err)
	}

	impRes, err := application.ImportProductsFile(service.ImportRequest{
		FilePath: csvPath,
		Mapping:  inspected.SuggestedMapping,
	})
	if err != nil || impRes.ImportedCount != 4 {
		t.Fatalf("خطا در Import فایل: %+v err=%v", impRes, err)
	}

	// ۳. مدیریت دسته‌بندی‌ها
	if _, err := application.SeedStandardMedicalCategories(); err != nil {
		t.Fatalf("خطا در Seed دسته‌بندی‌های استاندارد: %v", err)
	}

	// ۴. تشابه‌یابی (بدون ادغام خودکار)، ادغام دستی و سپس Undo Merge
	scanRes, err := application.ScanDuplicateCandidates(product.DedupScanOptions{MinSimilarity: 0.65, MaxCandidates: 50})
	if err != nil || scanRes.PendingTotal < 1 {
		t.Fatalf("باید حداقل ۱ جفت مشابه (فشارسنج امرن) کشف شود: %+v err=%v", scanRes, err)
	}

	cands, err := application.ListMergeCandidates(1, 10)
	if err != nil || len(cands.Items) == 0 {
		t.Fatalf("خطا در ListMergeCandidates: %v", err)
	}
	cid := cands.Items[0].ID
	hist, err := application.ApproveMerge(product.ApproveMergeRequest{
		CandidateID:      &cid,
		PrimaryProductID: cands.Items[0].ProductA.ID,
		MergedProductID:  cands.Items[0].ProductB.ID,
	})
	if err != nil {
		t.Fatalf("خطا در ادغام دستی: %v", err)
	}
	if err := application.RevertMerge(hist.ID); err != nil {
		t.Fatalf("خطا در Undo Merge: %v", err)
	}

	// ۵. فیلتر ترکیبی و Export دقیق به Excel و CSV (فقط برند Omron => دقیقاً ۲ محصول)
	filterQuery := product.ProductListQuery{
		Brand:       "Omron",
		PriceFilter: "with_price",
		SortBy:      "id",
		SortDir:     "asc",
		Page:        1,
		PageSize:    50,
	}
	filtered, err := application.ListProducts(filterQuery)
	if err != nil || filtered.Total != 2 {
		t.Fatalf("انتظار ۲ محصول Omron دارای قیمت بود ولی %+v شد (err=%v)", filtered, err)
	}

	expXlsx, err := application.ExportProducts(service.ExportRequest{
		Format:     "xlsx",
		Mode:       "separate_sheets",
		Columns:    []string{"id", "name", "brand", "sell_price", "demand_score"},
		Query:      filterQuery,
		OutputPath: filepath.Join(paths.ExportsDir, "e2e_omron.xlsx"),
	})
	if err != nil || expXlsx.ExportedRows != 2 || len(expXlsx.Sheets) != 2 {
		t.Fatalf("خطا در Export اکسل دو شیتی: %+v err=%v", expXlsx, err)
	}

	// ۶. پیش‌نمایش و اجرای Job پردازش محلی روی تمام ۴ محصول با Worker Pool
	preview, err := application.PreviewJob(ops.CreateJobRequest{
		JobType:         ops.JobTypeLocalCatalogPrep,
		ScopeType:       ops.ScopeAll,
		WorkerCount:     2,
		RateLimitPerSec: 0,
		MaxRetries:      2,
	})
	if err != nil || preview.TargetCount != 4 {
		t.Fatalf("پیش‌نمایش Job باید ۴ محصول باشد: %+v err=%v", preview, err)
	}

	job, err := application.StartJob(ops.CreateJobRequest{
		JobType:         ops.JobTypeLocalCatalogPrep,
		ScopeType:       ops.ScopeAll,
		WorkerCount:     2,
		RateLimitPerSec: 0,
		MaxRetries:      2,
	})
	if err != nil {
		t.Fatalf("خطا در StartJob: %v", err)
	}
	if err := application.WaitJobForTest(ctx, job.ID); err != nil {
		t.Fatalf("خطا در انتظار پایان Job: %v", err)
	}

	jobsList, err := application.ListJobs(10)
	if err != nil || len(jobsList) != 1 || jobsList[0].Status != common.StatusCompleted || jobsList[0].CompletedItems != 4 {
		t.Fatalf("وضعیت نهایی Job نامعتبر است: %+v err=%v", jobsList, err)
	}

	// ۷. بررسی داشبورد واقعی پس از پردازش
	overview, err := application.GetDashboardOverview()
	if err != nil {
		t.Fatalf("خطا در GetDashboardOverview: %v", err)
	}
	if overview.TotalProducts != 4 || overview.ProcessedProducts != 4 || overview.UnprocessedProducts != 0 {
		t.Errorf("آمار داشبورد پس از پردازش تطابق ندارد: %+v", overview)
	}
	if overview.TotalKeywords < 4 {
		t.Errorf("کلمات کلیدی پایه باید توسط مرحله local_keyword_seed ثبت شده باشند: %d", overview.TotalKeywords)
	}
	if overview.HasAnalyticsData {
		t.Error("در مرحله اول بدون داده گوگل، HasAnalyticsData باید false بماند (عدم تولید داده جعلی)")
	}

	// ۸. بکاپ کامل ZIP، حذف تمام محصولات و بازیابی ۱۰۰٪ کامل از ZIP
	backupZip := filepath.Join(paths.BackupsDir, "e2e_full.zip")
	if _, err := application.ExportFullBackup(backupZip); err != nil {
		t.Fatalf("خطا در ExportFullBackup: %v", err)
	}

	if _, err := application.DeleteAllData(service.DeleteDataRequest{
		Scope:                    service.DeleteScopeProductsAndAnalytics,
		ConfirmPhrase:            service.ConfirmPhrasesByScope[service.DeleteScopeProductsAndAnalytics],
		CreateBackupBeforeDelete: false,
	}); err != nil {
		t.Fatalf("خطا در DeleteAllData: %v", err)
	}

	ovEmpty, _ := application.GetDashboardOverview()
	if ovEmpty.TotalProducts != 0 {
		t.Fatalf("پس از حذف باید ۰ محصول باشد ولی %d است", ovEmpty.TotalProducts)
	}

	if _, err := application.ImportFullBackup(backupZip); err != nil {
		t.Fatalf("خطا در ImportFullBackup: %v", err)
	}

	ovRestored, err := application.GetDashboardOverview()
	if err != nil || ovRestored.TotalProducts != 4 || ovRestored.ProcessedProducts != 4 || ovRestored.TotalKeywords < 4 {
		t.Fatalf("پس از بازیابی بکاپ کامل تمام ۴ محصول و کلیدواژه‌ها باید برگردند: %+v err=%v", ovRestored, err)
	}

	// ۹. بررسی ثبت رویدادهای زنده و لاگ‌ها
	if liveLogEvents == 0 || liveJobEvents == 0 {
		t.Errorf("رویدادهای زنده لاگ (%d) و پیشرفت صف (%d) باید منتشر شده باشند", liveLogEvents, liveJobEvents)
	}

	errSummary, err := application.GetErrorSummary()
	if err != nil || errSummary.OpenCount != 0 {
		t.Fatalf("نباید هیچ خطای بازی در سناریوی سالم ثبت شده باشد: %+v err=%v", errSummary, err)
	}
}