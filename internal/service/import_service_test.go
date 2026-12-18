package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func setupTestImportService(t *testing.T) (*ImportService, *sqlite.ProductRepository, *sqlite.Database) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "import_test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	repo := sqlite.NewProductRepository(db)
	return NewImportService(repo), repo, db
}

func TestImportService_CSVWithBOMAndOptionalPrices(t *testing.T) {
	svc, repo, _ := setupTestImportService(t)

	csvContent := "\ufeffنام محصول,برند,دسته‌بندی,قیمت فروش,وضعیت موجودی,سایت منبع,لینک محصول\n" +
		"دستگاه فشارسنج بازویی امرن M3,Omron,تجهیزات پزشکی خانگی,۳,۲۵۰,۰۰۰ تومان,موجود,medshop.ir,https://medshop.ir/m3\n" +
		"پالس اکسیمتر انگشتی بیورر PO30,Beurer,تجهیزات تشخیصی,,ناموجود,medshop.ir,https://medshop.ir/po30\n" +
		"تب‌سنج لیزری غیرتماسی,Microlife,تجهیزات پزشکی خانگی,تماس بگیرید,تماس بگیرید,medshop.ir,https://medshop.ir/th1\n" +
		",بدون نام نباید وارد شود,تجهیزات خانگی,100000,موجود,medshop.ir,\n"

	// چون قیمت اول ویرگول دارد، آن را در کوتیشن قرار می‌دهیم تا CSV استاندارد باشد.
	csvContent = strings.Replace(csvContent, "۳,۲۵۰,۰۰۰ تومان", "\"۳,۲۵۰,۰۰۰ تومان\"", 1)

	csvPath := filepath.Join(t.TempDir(), "products.csv")
	if err := os.WriteFile(csvPath, []byte(csvContent), 0o644); err != nil {
		t.Fatalf("خطا در نوشتن فایل CSV تست: %v", err)
	}

	inspect, err := svc.InspectFile(csvPath, "")
	if err != nil {
		t.Fatalf("خطا در InspectFile: %v", err)
	}
	if inspect.EstimatedRows != 4 {
		t.Errorf("تعداد ردیف تخمینی باید 4 باشد ولی %d شد", inspect.EstimatedRows)
	}
	if inspect.SuggestedMapping.Name != 0 || inspect.SuggestedMapping.Brand != 1 || inspect.SuggestedMapping.SellPrice != 3 {
		t.Errorf("نگاشت خودکار ستون‌ها نادرست است: %+v", inspect.SuggestedMapping)
	}

	res, err := svc.ImportFile(context.Background(), ImportRequest{
		FilePath: cleanOrRaw(csvPath),
		Mapping:  inspect.SuggestedMapping,
	})
	if err != nil {
		t.Fatalf("خطا در ImportFile: %v", err)
	}

	if res.ImportedCount != 3 {
		t.Errorf("باید ۳ محصول وارد شود ولی %d شد", res.ImportedCount)
	}
	if res.SkippedEmptyNameCount != 1 {
		t.Errorf("باید ۱ ردیف بدون نام رد شود ولی %d شد", res.SkippedEmptyNameCount)
	}
	if res.CreatedCategoriesCount != 0 {
		t.Errorf("هنگام ایمپورت فایل نباید دسته‌بندی خودکار ساخته شود ولی %d شد", res.CreatedCategoriesCount)
	}
	if res.UnparsedPriceCount != 1 {
		t.Errorf("باید ۱ هشدار قیمت غیرعددی ثبت شود ولی %d شد", res.UnparsedPriceCount)
	}

	// بررسی ذخیره مقدار خام دسته‌بندی فایل روی محصول و استخراج مستقل به‌عنوان پیشنهاد
	detail0, err := repo.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("خطا در GetByID: %v", err)
	}
	if detail0.Product.RawImportCategory != "تجهیزات پزشکی خانگی" {
		t.Errorf("مقدار خام دسته‌بندی فایل روی محصول ذخیره نشده است: %q", detail0.Product.RawImportCategory)
	}

	list, err := repo.List(context.Background(), product.ProductListQuery{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("خطا در لیست محصولات: %v", err)
	}
	if list.Total != 3 || len(list.Items) != 3 {
		t.Fatalf("انتظار ۳ محصول در دیتابیس بود ولی total=%d len=%d", list.Total, len(list.Items))
	}

	// بررسی ثبت دقیق قیمت اول و خالی بودن قیمت دوم
	detail, err := repo.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("خطا در GetByID: %v", err)
	}
	if len(detail.Sources) != 1 || detail.Sources[0].SellPrice == nil || *detail.Sources[0].SellPrice != 3250000 {
		t.Errorf("قیمت محصول اول به‌درستی ثبت نشده است: %+v", detail.Sources)
	}
}

func TestImportService_ExcelWithManualMapping(t *testing.T) {
	svc, repo, _ := setupTestImportService(t)

	xlsxPath := filepath.Join(t.TempDir(), "catalog.xlsx")
	f := excelize.NewFile()
	sheet := "Catalog"
	index, err := f.NewSheet(sheet)
	if err != nil {
		t.Fatalf("خطا در ایجاد شیت: %v", err)
	}
	f.SetActiveSheet(index)
	_ = f.DeleteSheet("Sheet1")

	rows := [][]any{
		{"ColA", "ColB", "ColC"},
		{"تشک مواج سلولی زنیت مد", "ZenithMed", "4500000"},
		{"گوشی پزشکی لیتمن کلاسیک 3", "Littmann", ""},
	}
	for i, r := range rows {
		cell := fmt.Sprintf("A%d", i+1)
		if err := f.SetSheetRow(sheet, cell, &r); err != nil {
			t.Fatalf("خطا در نوشتن ردیف Excel: %v", err)
		}
	}
	if err := f.SaveAs(xlsxPath); err != nil {
		t.Fatalf("خطا در ذخیره فایل Excel: %v", err)
	}
	_ = f.Close()

	inspect, err := svc.InspectFile(xlsxPath, sheet)
	if err != nil {
		t.Fatalf("خطا در Inspect Excel: %v", err)
	}
	if inspect.SelectedSheet != sheet || inspect.EstimatedRows != 2 {
		t.Fatalf("نتیجه Inspect اکسل نادرست است: %+v", inspect)
	}

	// نگاشت دستی ستون‌های بدون عنوان استاندارد
	manualMap := DefaultUnmappedColumns()
	manualMap.Name = 0
	manualMap.Brand = 1
	manualMap.SellPrice = 2

	res, err := svc.ImportFile(context.Background(), ImportRequest{
		FilePath:          xlsxPath,
		SheetName:         sheet,
		Mapping:           manualMap,
		DefaultSourceSite: "manual-catalog.ir",
	})
	if err != nil {
		t.Fatalf("خطا در ایمپورت Excel: %v", err)
	}
	if res.ImportedCount != 2 {
		t.Fatalf("انتظار ۲ محصول بود ولی %d شد", res.ImportedCount)
	}

	searchRes, err := repo.List(context.Background(), product.ProductListQuery{
		Search:   "لیتم",
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("خطا در جستجو: %v", err)
	}
	if searchRes.Total != 1 || searchRes.Items[0].SourceSite != "manual-catalog.ir" {
		t.Errorf("نتیجه جستجو یا منبع پیش‌فرض نادرست است: %+v", searchRes)
	}
}

func TestImportService_Scale11000Products(t *testing.T) {
	svc, repo, _ := setupTestImportService(t)

	const totalCount = 11000
	var b strings.Builder
	b.Grow(totalCount * 90)
	b.WriteString("نام محصول,برند,دسته‌بندی,قیمت فروش,وضعیت موجودی,سایت منبع\n")

	categories := []string{"تجهیزات خانگی", "تجهیزات بیمارستانی", "مصرفی پزشکی", "ارتوپدی", "تشخیصی"}
	brands := []string{"Omron", "Beurer", "Microlife", "Rossmax", "Littmann"}

	for i := 1; i <= totalCount; i++ {
		price := ""
		stock := "ناموجود"
		if i%3 != 0 {
			price = fmt.Sprintf("%d", 150000+(i*1000))
			stock = "موجود"
		}
		fmt.Fprintf(&b, "محصول تجهیزات پزشکی شماره %d,%s,%s,%s,%s,site%d.ir\n",
			i, brands[i%len(brands)], categories[i%len(categories)], price, stock, (i%30)+1)
	}

	csvPath := filepath.Join(t.TempDir(), "scale_11000.csv")
	if err := os.WriteFile(csvPath, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("خطا در ساخت فایل تست ۱۱ هزار محصول: %v", err)
	}

	inspect, err := svc.InspectFile(csvPath, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل ۱۱ هزارتایی: %v", err)
	}

	res, err := svc.ImportFile(context.Background(), ImportRequest{
		FilePath: csvPath,
		Mapping:  inspect.SuggestedMapping,
	})
	if err != nil {
		t.Fatalf("خطا در ایمپورت ۱۱ هزار محصول: %v", err)
	}

	if res.ImportedCount != totalCount {
		t.Fatalf("انتظار ورود %d محصول بود ولی %d وارد شد", totalCount, res.ImportedCount)
	}
	if res.CreatedCategoriesCount != 0 {
		t.Errorf("هنگام ایمپورت ۱۱ هزار محصول نباید دسته‌بندی خودکار ساخته شود ولی %d ساخته شد", res.CreatedCategoriesCount)
	}

	pageRes, err := repo.List(context.Background(), product.ProductListQuery{
		Page:     220,
		PageSize: 50,
	})
	if err != nil {
		t.Fatalf("خطا در صفحه‌بندی صفحه ۲۲۰: %v", err)
	}
	if pageRes.Total != totalCount || pageRes.TotalPages != 220 || len(pageRes.Items) != 50 {
		t.Errorf("صفحه‌بندی ۱۱ هزار محصول نادرست است: total=%d pages=%d items=%d",
			pageRes.Total, pageRes.TotalPages, len(pageRes.Items))
	}
}

func cleanOrRaw(p string) string {
	return p
}

func TestImportService_BatchTrackingFilterAndCascadeDeletion(t *testing.T) {
	ctx := context.Background()
	svc, repo, db := setupTestImportService(t)
	catRepo := sqlite.NewCategoryRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	kwSvc := NewKeywordService(kwRepo, nil)
	errRepo := sqlite.NewErrorRepository(db)
	jobRepo := sqlite.NewJobRepository(db)

	// ایجاد یک دسته‌بندی دستی (نباید با حذف فایل‌های ایمپورت پاک شود)
	manualCat, err := catRepo.Create(ctx, product.CreateCategoryInput{Name: "دسته دستی کاربر"})
	if err != nil {
		t.Fatalf("خطا در ساخت دسته دستی: %v", err)
	}

	csv1 := filepath.Join(t.TempDir(), "list_one.csv")
	_ = os.WriteFile(csv1, []byte(
		"\ufeffنام محصول,برند,دسته‌بندی,قیمت فروش\n"+
			"فشارسنج بازویی امرن,Omron,دسته مشترک فایل‌ها,2500000\n"+
			"گوشی پزشکی لیتمن,Littmann,دسته اختصاصی فایل یک,3200000\n",
	), 0o644)

	insp1, err := svc.InspectFile(csv1, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل ۱: %v", err)
	}
	res1, err := svc.ImportFile(ctx, ImportRequest{FilePath: csv1, Mapping: insp1.SuggestedMapping})
	if err != nil || res1.ImportBatchID == nil || res1.ImportedCount != 2 {
		t.Fatalf("خطا در ایمپورت فایل ۱: res=%+v err=%v", res1, err)
	}

	csv2 := filepath.Join(t.TempDir(), "list_two.csv")
	_ = os.WriteFile(csv2, []byte(
		"\ufeffنام محصول,برند,دسته‌بندی,قیمت فروش\n"+
			"پالس اکسیمتر انگشتی جدید,Beurer,دسته مشترک فایل‌ها,1400000\n"+
			"دستگاه بخور سرد جدید,Zygmed,دسته اختصاصی فایل دو,1900000\n",
	), 0o644)

	insp2, err := svc.InspectFile(csv2, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل ۲: %v", err)
	}
	res2, err := svc.ImportFile(ctx, ImportRequest{FilePath: csv2, Mapping: insp2.SuggestedMapping})
	if err != nil || res2.ImportBatchID == nil || res2.ImportedCount != 2 {
		t.Fatalf("خطا در ایمپورت فایل ۲: res=%+v err=%v", res2, err)
	}

	batches, err := svc.ListImportBatches(ctx, 50)
	if err != nil || len(batches) != 2 {
		t.Fatalf("انتظار ۲ بسته ورود بود ولی len=%d err=%v", len(batches), err)
	}

	// استخراج مستقل دسته‌بندی‌های خام موجود در فایل‌های ۱ و ۲ به‌صورت پیشنهادی
	extracted, err := catRepo.ExtractFromImportRaw(ctx, nil)
	if err != nil {
		t.Fatalf("خطا در استخراج دسته‌های فایل‌های واردشده: %v", err)
	}
	if extracted.FoundUniqueCount != 3 || extracted.CreatedSuggestedCount != 3 {
		t.Fatalf("انتظار ۳ دسته پیشنهادی یکتا از فایل‌ها بود: %+v", extracted)
	}
	for _, c := range extracted.SuggestedCategories {
		if c.Status != "suggested" || c.IsConfirmed || c.SourceType != "import" {
			t.Fatalf("دسته استخراج‌شده باید پیشنهادی با منبع import باشد: %+v", c)
		}
	}

	// فیلتر لیست محصولات بر اساس بسته دوم
	filtered, err := repo.List(ctx, product.ProductListQuery{
		ImportBatchID: res2.ImportBatchID,
		Page:          1,
		PageSize:      20,
	})
	if err != nil || filtered.Total != 2 {
		t.Fatalf("فیلتر بسته دوم باید ۲ محصول برگرداند: total=%d err=%v", filtered.Total, err)
	}

	// ایجاد پیشرفت میانی روی فایل ۲ (استخراج کلمه کلیدی، خطا و Job متوقف‌شده)
	if _, err := kwSvc.ExtractBatch(ctx, true, 20); err != nil {
		t.Fatalf("خطا در استخراج کلیدواژه: %v", err)
	}
	batch2ProdIDs := []int64{filtered.Items[0].ID, filtered.Items[1].ID}
	_, _ = errRepo.Record(ctx, ops.RecordErrorInput{
		ProductID:     &batch2ProdIDs[0],
		ProductName:   filtered.Items[0].Name,
		Stage:         "metrics_fetch",
		ErrorCategory: common.ErrCategoryNetwork,
		ErrorMessage:  "خطای تست وابسته به فایل ۲",
	})
	pausedJob, err := jobRepo.CreateJobWithItems(ctx, ops.Job{
		JobType:     ops.JobTypeLocalCatalogPrep,
		Title:       "صف تست فایل ۲",
		WorkerCount: 2,
		ConfigJSON:  "{}",
	}, batch2ProdIDs, "catalog_validate", 2)
	if err != nil {
		t.Fatalf("خطا در ساخت Job تست: %v", err)
	}
	_ = jobRepo.UpdateJobStatus(ctx, pausedJob.ID, common.StatusPaused)

	// شبیه‌سازی Job در حال اجرا باید مانع حذف شود
	_ = jobRepo.UpdateJobStatus(ctx, pausedJob.ID, common.StatusRunning)
	if _, err := svc.DeleteImportBatch(ctx, *res2.ImportBatchID); err == nil {
		t.Fatal("حذف بسته هنگام وجود Job در حال اجرا باید مسدود شود")
	}
	_ = jobRepo.UpdateJobStatus(ctx, pausedJob.ID, common.StatusPaused)

	// حذف کامل فایل دوم
	delRes2, err := svc.DeleteImportBatch(ctx, *res2.ImportBatchID)
	if err != nil {
		t.Fatalf("خطا در حذف بسته دوم: %v", err)
	}
	if delRes2.DeletedProducts != 2 || delRes2.DeletedCategories != 1 || delRes2.DeletedJobs != 1 {
		t.Fatalf("گزارش حذف بسته دوم دقیق نیست: %+v", delRes2)
	}

	// فایل اول و دسته مشترک و دسته دستی باید کاملاً سالم مانده باشند
	activeAfterDel2, _ := repo.CountActive(ctx)
	if activeAfterDel2 != 2 {
		t.Fatalf("پس از حذف فایل ۲ باید ۲ محصول فایل ۱ باقی بمانند: %d", activeAfterDel2)
	}
	catsAfterDel2, _ := catRepo.ListWithCounts(ctx)
	catNames := make(map[string]bool)
	for _, c := range catsAfterDel2 {
		catNames[c.Name] = true
	}
	if !catNames[manualCat.Name] || !catNames["دسته مشترک فایل‌ها"] || !catNames["دسته اختصاصی فایل یک"] {
		t.Fatalf("دسته‌های فایل ۱ یا دسته دستی نباید حذف می‌شدند: %+v", catsAfterDel2)
	}
	if catNames["دسته اختصاصی فایل دو"] {
		t.Fatal("دسته اختصاصی فایل ۲ باید پاک شده باشد")
	}

	// حذف فایل اول نیز باید محصولات آن، دسته اختصاصی آن و دسته مشترک فایل‌ها را پاک کند ولی دسته دستی حفظ شود
	delRes1, err := svc.DeleteImportBatch(ctx, *res1.ImportBatchID)
	if err != nil {
		t.Fatalf("خطا در حذف بسته اول: %v", err)
	}
	if delRes1.DeletedProducts != 2 || delRes1.DeletedCategories != 2 {
		t.Fatalf("گزارش حذف بسته اول دقیق نیست (باید هر ۲ دسته import خالی‌شده پاک شوند): %+v", delRes1)
	}

	activeFinal, _ := repo.CountActive(ctx)
	if activeFinal != 0 {
		t.Fatalf("پس از حذف هر دو بسته باید ۰ محصول بماند: %d", activeFinal)
	}

	catsFinal, _ := catRepo.ListWithCounts(ctx)
	if len(catsFinal) != 1 || catsFinal[0].ID != manualCat.ID {
		t.Fatalf("پس از حذف تمام فایل‌های واردشده باید فقط دسته دستی باقی بماند: %+v", catsFinal)
	}

	var kwCount int
	_ = db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM keywords;").Scan(&kwCount)
	if kwCount != 0 {
		t.Fatalf("کلیدواژه‌های بدون سابقه مربوط به فایل‌های حذف‌شده باید پاک شده باشند: kwCount=%d", kwCount)
	}
}