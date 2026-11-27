package service

import (
	"context"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func setupDedupAndCategoryTest(t *testing.T) (*sqlite.ProductRepository, *sqlite.CategoryRepository, *sqlite.DedupRepository, *DedupService) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "dedup_cat_test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	prodRepo := sqlite.NewProductRepository(db)
	catRepo := sqlite.NewCategoryRepository(db)
	dedupRepo := sqlite.NewDedupRepository(db)
	dedupSvc := NewDedupService(dedupRepo)
	return prodRepo, catRepo, dedupRepo, dedupSvc
}

func TestDedupService_DetectsSemanticDuplicatesAndSupportsUndoMerge(t *testing.T) {
	ctx := context.Background()
	prodRepo, _, dedupRepo, dedupSvc := setupDedupAndCategoryTest(t)

	price1 := int64(2500000)
	price2 := int64(2700000)
	_, err := prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه فشارسنج دیجیتال", Brand: "Omron", SellPrice: &price1, SourceSite: "siteA.ir"},
		{Name: "دستگاه اندازه‌گیری فشار خون", Brand: "Omron", SellPrice: &price2, SourceSite: "siteB.ir"},
		{Name: "یورین باتل سلفون دار", SourceSite: "siteA.ir"},
		{Name: "یورین باتل بدون سلفون", SourceSite: "siteB.ir"},
		{Name: "یخچال پزشکی ۴۲۰ لیتری", SourceSite: "siteA.ir"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ۱. اسکن تشابه: هیچ محصولی نباید خودکار ادغام شود
	scanRes, err := dedupSvc.ScanDuplicates(ctx, product.DedupScanOptions{
		MinSimilarity: 0.55,
		MaxCandidates: 50,
	})
	if err != nil {
		t.Fatalf("خطا در ScanDuplicates: %v", err)
	}
	if scanRes.PendingTotal < 2 {
		t.Fatalf("انتظار حداقل ۲ پیشنهاد تشابه (فشارسنج و یورین باتل) بود ولی %d یافت شد", scanRes.PendingTotal)
	}

	activeCountBefore, _ := prodRepo.CountActive(ctx)
	if activeCountBefore != 5 {
		t.Fatalf("اسکن تشابه نباید هیچ محصولی را خودکار ادغام کند؛ تعداد فعال=%d", activeCountBefore)
	}

	// ۲. دریافت لیست پیشنهادها و تأیید دستی ادغام اولین جفت
	pending, err := dedupRepo.ListPendingCandidates(ctx, 1, 20)
	if err != nil {
		t.Fatalf("خطا در ListPendingCandidates: %v", err)
	}
	first := pending.Items[0]
	candID := first.ID

	hist, err := dedupRepo.ApproveMerge(ctx, product.ApproveMergeRequest{
		CandidateID:      &candID,
		PrimaryProductID: first.ProductA.ID,
		MergedProductID:  first.ProductB.ID,
		Note:             "تست ادغام دستی",
	})
	if err != nil {
		t.Fatalf("خطا در ApproveMerge: %v", err)
	}
	if hist.MovedSourcesCount != 1 {
		t.Errorf("باید ۱ منبع منتقل شده باشد ولی %d ثبت شد", hist.MovedSourcesCount)
	}

	activeAfterMerge, _ := prodRepo.CountActive(ctx)
	if activeAfterMerge != 4 {
		t.Fatalf("پس از ادغام باید ۴ محصول فعال باقی بماند ولی %d است", activeAfterMerge)
	}

	primaryDetail, err := prodRepo.GetByID(ctx, first.ProductA.ID)
	if err != nil {
		t.Fatalf("خطا در GetByID محصول اصلی: %v", err)
	}
	if len(primaryDetail.Sources) != 2 {
		t.Errorf("محصول اصلی پس از ادغام باید ۲ منبع داشته باشد ولی %d دارد", len(primaryDetail.Sources))
	}

	// ۳. بازگردانی کامل ادغام (Undo Merge)
	if err := dedupRepo.RevertMerge(ctx, hist.ID); err != nil {
		t.Fatalf("خطا در RevertMerge: %v", err)
	}

	activeAfterUndo, _ := prodRepo.CountActive(ctx)
	if activeAfterUndo != 5 {
		t.Fatalf("پس از Undo Merge باید دوباره ۵ محصول فعال باشد ولی %d است", activeAfterUndo)
	}

	primaryAfterUndo, _ := prodRepo.GetByID(ctx, first.ProductA.ID)
	mergedAfterUndo, _ := prodRepo.GetByID(ctx, first.ProductB.ID)
	if len(primaryAfterUndo.Sources) != 1 || len(mergedAfterUndo.Sources) != 1 {
		t.Errorf("پس از Undo منابع باید به حالت اولیه برگردند: primary=%d merged=%d",
			len(primaryAfterUndo.Sources), len(mergedAfterUndo.Sources))
	}

	// ۴. رد کردن پیشنهاد و اطمینان از عدم پیشنهاد مجدد در اسکن بعدی
	if err := dedupRepo.RejectCandidate(ctx, candID); err != nil {
		t.Fatalf("خطا در RejectCandidate: %v", err)
	}
	rescan, err := dedupSvc.ScanDuplicates(ctx, product.DedupScanOptions{MinSimilarity: 0.55, MaxCandidates: 50})
	if err != nil {
		t.Fatalf("خطا در اسکن مجدد: %v", err)
	}
	if rescan.PendingTotal >= scanRes.PendingTotal {
		t.Errorf("پیشنهاد ردشده نباید مجدداً در حالت Pending ثبت شود: قبل=%d بعد=%d", scanRes.PendingTotal, rescan.PendingTotal)
	}
}

func TestCategoryRepository_CRUDSeedAndSafeDelete(t *testing.T) {
	ctx := context.Background()
	prodRepo, catRepo, _, _ := setupDedupAndCategoryTest(t)

	createdStd, err := catRepo.SeedStandardMedical(ctx)
	if err != nil {
		t.Fatalf("خطا در SeedStandardMedical: %v", err)
	}
	if createdStd != 6 {
		t.Fatalf("باید ۶ دسته‌بندی استاندارد ساخته شود ولی %d ساخته شد", createdStd)
	}

	custom, err := catRepo.Create(ctx, product.CreateCategoryInput{Name: "مانیتورینگ علائم حیاتی"})
	if err != nil {
		t.Fatalf("خطا در Create دسته‌بندی: %v", err)
	}

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "مانیتور علائم حیاتی ساعادت"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصول: %v", err)
	}

	updatedCount, err := catRepo.AssignProductsCategory(ctx, product.AssignCategoryRequest{
		ProductIDs: []int64{1},
		CategoryID: &custom.ID,
	})
	if err != nil || updatedCount != 1 {
		t.Fatalf("خطا در اختصاص دسته‌بندی: count=%d err=%v", updatedCount, err)
	}

	// حذف دسته‌بندی نباید باعث حذف محصول شود
	if err := catRepo.Delete(ctx, custom.ID); err != nil {
		t.Fatalf("خطا در حذف دسته‌بندی: %v", err)
	}

	detail, err := prodRepo.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("محصول نباید با حذف دسته‌بندی پاک شود: %v", err)
	}
	if detail.Product.CategoryID != nil {
		t.Errorf("پس از حذف دسته‌بندی، category_id محصول باید nil باشد")
	}
}