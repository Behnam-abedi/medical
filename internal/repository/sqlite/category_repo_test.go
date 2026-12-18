package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/domain/product"
)

func TestCategoryRepository_Phase2_MultiCategoryBulkStatusCycleAndExtraction(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "phase2_categories_test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	catRepo := NewCategoryRepository(db)
	prodRepo := NewProductRepository(db)

	// ۱. ایمپورت با SkipAutoCreateCategories = true و بررسی ذخیره raw_import_category بدون ساخت خودکار دسته
	impRes, err := prodRepo.ImportBatchWithMeta(ctx, product.ImportBatchMeta{
		FileName:                 "raw_cats.csv",
		SkipAutoCreateCategories: true,
	}, []product.ImportRowInput{
		{Name: "دستگاه اکسیژن‌ساز ۵ لیتری", CategoryName: "تجهیزات تنفسی"},
		{Name: "فشارسنج بازویی امرن", CategoryName: "تجهیزات پایش علائم حیاتی"},
		{Name: "پالس اکسیمتر انگشتی", CategoryName: "تجهیزات تنفسی"},
	})
	if err != nil {
		t.Fatalf("خطا در ایمپورت محصولات تست: %v", err)
	}
	if impRes.CreatedCategoriesCount != 0 {
		t.Fatalf("با SkipAutoCreateCategories نباید دسته‌بندی ساخته شود: %d", impRes.CreatedCategoriesCount)
	}

	// ۲. استخراج مستقل دسته‌های موجود در فایل به عنوان suggested و عدم تکرار در اجرای دوم
	ext1, err := catRepo.ExtractFromImportRaw(ctx, nil)
	if err != nil {
		t.Fatalf("خطا در ExtractFromImportRaw: %v", err)
	}
	if ext1.FoundUniqueCount != 2 || ext1.CreatedSuggestedCount != 2 || ext1.AlreadyExistingCount != 0 {
		t.Fatalf("نتیجه استخراج اول نادرست است: %+v", ext1)
	}
	for _, sc := range ext1.SuggestedCategories {
		if sc.Status != "suggested" || sc.IsConfirmed || sc.SourceType != "import" {
			t.Fatalf("وضعیت یا منبع دسته استخراج‌شده نادرست است: %+v", sc)
		}
	}

	ext2, err := catRepo.ExtractFromImportRaw(ctx, nil)
	if err != nil {
		t.Fatalf("خطا در اجرای دوم ExtractFromImportRaw: %v", err)
	}
	if ext2.CreatedSuggestedCount != 0 || ext2.AlreadyExistingCount != 2 {
		t.Fatalf("اجرای دوم نباید دسته تکراری بسازد: %+v", ext2)
	}

	// ۳. تغییر گروهی وضعیت (suggested -> confirmed -> inactive)
	catA := ext1.SuggestedCategories[0]
	catB := ext1.SuggestedCategories[1]
	catC, err := catRepo.Create(ctx, product.CreateCategoryInput{Name: "تجهیزات خانگی"})
	if err != nil {
		t.Fatalf("خطا در ایجاد دسته سوم: %v", err)
	}

	updated, err := catRepo.UpdateStatusBatch(ctx, product.BulkUpdateCategoryStatusRequest{
		CategoryIDs: []int64{catA.ID, catB.ID},
		Status:      "confirmed",
	})
	if err != nil || updated != 2 {
		t.Fatalf("تأیید گروهی باید ۲ ردیف را تغییر دهد: updated=%d err=%v", updated, err)
	}

	// ۴. جلوگیری از حلقه چندمرحله‌ای در ساختار والد (A -> B -> C -> A)
	if _, err := catRepo.Update(ctx, product.UpdateCategoryInput{
		ID:       catB.ID,
		Name:     catB.Name,
		ParentID: &catA.ID,
		Status:   "confirmed",
	}); err != nil {
		t.Fatalf("تنظیم والد catB -> catA نباید خطا بدهد: %v", err)
	}
	if _, err := catRepo.Update(ctx, product.UpdateCategoryInput{
		ID:       catC.ID,
		Name:     catC.Name,
		ParentID: &catB.ID,
		Status:   "confirmed",
	}); err != nil {
		t.Fatalf("تنظیم والد catC -> catB نباید خطا بدهد: %v", err)
	}
	if _, err := catRepo.Update(ctx, product.UpdateCategoryInput{
		ID:       catA.ID,
		Name:     catA.Name,
		ParentID: &catC.ID,
		Status:   "confirmed",
	}); err == nil {
		t.Fatal("تنظیم والد چرخه‌ای A -> C -> B -> A باید رد شود")
	}

	// ۵. اتصال چنددسته‌ای محصول (دسته اصلی + دسته فرعی)، فیلتر در هر دو دسته و ترفیع دسته دوم پس از حذف دسته اصلی
	if err := catRepo.SetProductCategories(ctx, product.SetProductCategoriesRequest{
		ProductID:         1,
		CategoryIDs:       []int64{catA.ID, catB.ID},
		PrimaryCategoryID: &catA.ID,
	}); err != nil {
		t.Fatalf("خطا در SetProductCategories: %v", err)
	}

	detail, err := prodRepo.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("خطا در GetByID: %v", err)
	}
	if len(detail.Categories) != 2 || !detail.Categories[0].IsPrimary || detail.Categories[0].CategoryID != catA.ID {
		t.Fatalf("دسته‌بندی‌های چندگانه محصول به‌درستی ثبت نشده‌اند: %+v", detail.Categories)
	}

	// فیلتر محصول بر اساس دسته فرعی (catB) باید محصول ۱ را برگرداند
	listBySecondary, err := prodRepo.List(ctx, product.ProductListQuery{
		CategoryID: &catB.ID,
		Page:       1,
		PageSize:   10,
	})
	if err != nil || listBySecondary.Total != 1 || listBySecondary.Items[0].ID != 1 {
		t.Fatalf("فیلتر بر اساس دسته فرعی باید محصول ۱ را برگرداند: %+v err=%v", listBySecondary, err)
	}

	// شمارش محصولات فعال در ListWithCounts باید برای هر دو دسته catA و catB برابر ۱ باشد
	allCats, err := catRepo.ListWithCounts(ctx)
	if err != nil {
		t.Fatalf("خطا در ListWithCounts: %v", err)
	}
	countsByID := make(map[int64]int64)
	for _, c := range allCats {
		countsByID[c.ID] = c.ProductCount
	}
	if countsByID[catA.ID] != 1 || countsByID[catB.ID] != 1 {
		t.Fatalf("تعداد محصولات هر دو دسته متصل باید ۱ باشد: catA=%d catB=%d", countsByID[catA.ID], countsByID[catB.ID])
	}

	// حذف دسته اصلی (catA) باید دسته فرعی (catB) را به‌صورت خودکار به دسته اصلی محصول ۱ ترفیع دهد
	if err := catRepo.Delete(ctx, catA.ID); err != nil {
		t.Fatalf("خطا در حذف دسته اصلی: %v", err)
	}
	detailAfterPrimaryDel, err := prodRepo.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("خطا در GetByID پس از حذف دسته اصلی: %v", err)
	}
	if detailAfterPrimaryDel.Product.CategoryID == nil || *detailAfterPrimaryDel.Product.CategoryID != catB.ID {
		t.Fatalf("پس از حذف دسته اصلی باید catB به دسته اصلی ترفیع یابد: %+v", detailAfterPrimaryDel.Product.CategoryID)
	}
	if len(detailAfterPrimaryDel.Categories) != 1 || !detailAfterPrimaryDel.Categories[0].IsPrimary {
		t.Fatalf("باید ۱ دسته اصلی باقی بماند: %+v", detailAfterPrimaryDel.Categories)
	}

	// ۶. حذف گروهی دسته‌بندی‌ها بدون حذف محصولات
	bulkDel, err := catRepo.DeleteBatch(ctx, []int64{catB.ID, catC.ID})
	if err != nil || bulkDel.DeletedCount != 2 {
		t.Fatalf("حذف گروهی دسته‌بندی‌ها باید ۲ دسته را حذف کند: %+v err=%v", bulkDel, err)
	}
	activeCount, err := prodRepo.CountActive(ctx)
	if err != nil || activeCount != 3 {
		t.Fatalf("حذف دسته‌بندی‌ها هرگز نباید محصولات را حذف کند: active=%d err=%v", activeCount, err)
	}
}
