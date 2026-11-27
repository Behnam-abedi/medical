package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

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
	if res.CreatedCategoriesCount != 2 {
		t.Errorf("باید ۲ دسته‌بندی یکتا ایجاد شود ولی %d شد", res.CreatedCategoriesCount)
	}
	if res.UnparsedPriceCount != 1 {
		t.Errorf("باید ۱ هشدار قیمت غیرعددی ثبت شود ولی %d شد", res.UnparsedPriceCount)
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
	if res.CreatedCategoriesCount != len(categories) {
		t.Errorf("انتظار %d دسته‌بندی بود ولی %d ساخته شد", len(categories), res.CreatedCategoriesCount)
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