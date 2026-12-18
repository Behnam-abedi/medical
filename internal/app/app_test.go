package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/service"
)

func TestApp_SystemInfoImportCategoryDedupAndLogsFlow(t *testing.T) {
	paths, err := config.ResolvePathsFromBase(t.TempDir(), "MedMarketAppTest")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیرهای تست: %v", err)
	}

	dbPath := filepath.Join(paths.DataDir, "medmarket.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}

	application := NewApp(paths, db)

	emittedCount := 0
	application.SetEventEmitter(func(_ context.Context, eventName string, _ ...interface{}) {
		if eventName == "system:log" {
			emittedCount++
		}
	})

	application.Startup(context.Background())
	defer application.Shutdown(context.Background())

	if info := application.GetSystemInfo(); info.AppName != AppName {
		t.Errorf("نام برنامه نادرست است: %s", info.AppName)
	}

	if emittedCount == 0 {
		t.Error("رویداد زنده راه‌اندازی (system:log) باید از طریق EventEmitter ارسال شده باشد")
	}

	csvPath := filepath.Join(t.TempDir(), "app_import.csv")
	csvData := "نام محصول,برند,قیمت فروش,موجودی,سایت منبع\n" +
		"فشارسنج بازویی دیجیتال,Beurer,1950000,موجود,site1.ir\n" +
		"دستگاه فشارسنج دیجیتال بازویی,Beurer,2050000,موجود,site2.ir\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o644); err != nil {
		t.Fatalf("خطا در نوشتن فایل تست: %v", err)
	}

	inspect, err := application.InspectImportFile(csvPath, "")
	if err != nil {
		t.Fatalf("خطا در InspectImportFile: %v", err)
	}

	importRes, err := application.ImportProductsFile(service.ImportRequest{
		FilePath: csvPath,
		Mapping:  inspect.SuggestedMapping,
	})
	if err != nil || importRes.ImportedCount != 2 {
		t.Fatalf("خطا در ورود ۲ محصول: res=%+v err=%v", importRes, err)
	}

	seeded, err := application.SeedStandardMedicalCategories()
	if err != nil || seeded != 6 {
		t.Fatalf("خطا در Seed دسته‌بندی‌ها: seeded=%d err=%v", seeded, err)
	}
	cats, err := application.ListCategories()
	if err != nil || len(cats) != 6 {
		t.Fatalf("خطا در ListCategories: len=%d err=%v", len(cats), err)
	}
	if _, err := application.AssignProductsCategory(product.AssignCategoryRequest{
		ProductIDs: []int64{1, 2},
		CategoryID: &cats[0].ID,
	}); err != nil {
		t.Fatalf("خطا در AssignProductsCategory: %v", err)
	}

	scanRes, err := application.ScanDuplicateCandidates(product.DedupScanOptions{MinSimilarity: 0.60, MaxCandidates: 50})
	if err != nil || scanRes.PendingTotal != 1 {
		t.Fatalf("خطا در ScanDuplicateCandidates: res=%+v err=%v", scanRes, err)
	}
	candidates, err := application.ListMergeCandidates(1, 10)
	if err != nil || len(candidates.Items) != 1 {
		t.Fatalf("خطا در ListMergeCandidates: %v", err)
	}

	candID := candidates.Items[0].ID
	hist, err := application.ApproveMerge(product.ApproveMergeRequest{
		CandidateID:      &candID,
		PrimaryProductID: candidates.Items[0].ProductA.ID,
		MergedProductID:  candidates.Items[0].ProductB.ID,
	})
	if err != nil {
		t.Fatalf("خطا در ApproveMerge: %v", err)
	}

	if err := application.RevertMerge(hist.ID); err != nil {
		t.Fatalf("خطا در RevertMerge: %v", err)
	}

	logsRes, err := application.ListLogs(ops.LogQuery{Page: 1, PageSize: 20})
	if err != nil || logsRes.Total == 0 {
		t.Fatalf("سیستم لاگ باید رویدادهای عملیات را ثبت کرده باشد: res=%+v err=%v", logsRes, err)
	}

	errSummary, err := application.GetErrorSummary()
	if err != nil || errSummary.OpenCount != 0 {
		t.Fatalf("آمار مرکز خطاها باید بدون خطای باز باشد: summary=%+v err=%v", errSummary, err)
	}

	dbStatus, err := application.GetDatabaseStatus()
	if err != nil {
		t.Fatalf("خطا در GetDatabaseStatus: %v", err)
	}
	if dbStatus.TotalProducts != 2 || dbStatus.TotalCategories != 6 {
		t.Errorf("شمارنده‌های دیتابیس پس از Undo نادرست است: %+v", dbStatus)
	}

	// بررسی متد DeleteProducts برای حذف انتخابی یک محصول
	delRes, err := application.DeleteProducts([]int64{1})
	if err != nil || delRes.DeletedCount != 1 {
		t.Fatalf("خطا در DeleteProducts: res=%+v err=%v", delRes, err)
	}
	afterDelStatus, err := application.GetDatabaseStatus()
	if err != nil || afterDelStatus.TotalProducts != 1 {
		t.Fatalf("تعداد محصولات پس از حذف تکی باید ۱ باشد: %+v err=%v", afterDelStatus, err)
	}
}

func TestApp_BulkOperationsByFilterAcrossPages(t *testing.T) {
	paths, err := config.ResolvePathsFromBase(t.TempDir(), "MedMarketBulkFilterTest")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیرهای تست: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}

	application := NewApp(paths, db)
	application.Startup(context.Background())
	defer application.Shutdown(context.Background())

	_, err = application.productRepo.ImportBatch(context.Background(), []product.ImportRowInput{
		{Name: "گوشی پزشکی مدل A", NormalizedName: "گوشی پزشکی مدل a", Brand: "TargetBrand", SourceSite: "s1"},
		{Name: "گوشی پزشکی مدل B", NormalizedName: "گوشی پزشکی مدل b", Brand: "TargetBrand", SourceSite: "s1"},
		{Name: "گوشی پزشکی مدل C", NormalizedName: "گوشی پزشکی مدل c", Brand: "TargetBrand", SourceSite: "s1"},
		{Name: "فشارسنج دیجیتال X", NormalizedName: "فشارسنج دیجیتال x", Brand: "OtherBrand", SourceSite: "s1"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	cat, err := application.CreateCategory(product.CreateCategoryInput{
		Name: "دسته‌بندی تست چندصفحه‌ای",
	})
	if err != nil {
		t.Fatalf("خطا در ایجاد دسته: %v", err)
	}

	filterQuery := product.ProductListQuery{
		Brand:    "TargetBrand",
		Page:     1,
		PageSize: 1, // صفحه فعلی فقط ۱ ردیف دارد اما فیلتر کل ۳ ردیف را شامل می‌شود
	}

	pageRes, err := application.ListProducts(filterQuery)
	if err != nil || len(pageRes.Items) != 1 || pageRes.Total != 3 {
		t.Fatalf("صفحه‌بندی فیلترشده نادرست است: total=%d len=%d err=%v", pageRes.Total, len(pageRes.Items), err)
	}

	updatedCount, err := application.AssignProductsCategoryByFilter(AssignCategoryByFilterRequest{
		Query:      filterQuery,
		CategoryID: &cat.ID,
	})
	if err != nil || updatedCount != 3 {
		t.Fatalf("تخصیص گروهی دسته روی همه صفحات فیلترشده باید ۳ محصول را به‌روزرسانی کند: updated=%d err=%v", updatedCount, err)
	}

	delRes, err := application.DeleteProductsByFilter(filterQuery)
	if err != nil || delRes.DeletedCount != 3 {
		t.Fatalf("حذف گروهی روی همه صفحات فیلترشده باید ۳ محصول را حذف کند: res=%+v err=%v", delRes, err)
	}

	remaining, err := application.GetDatabaseStatus()
	if err != nil || remaining.TotalProducts != 1 {
		t.Fatalf("محصول غیرفیلترشده (OtherBrand) باید دست‌نخورده باقی بماند: total=%d err=%v", remaining.TotalProducts, err)
	}
}