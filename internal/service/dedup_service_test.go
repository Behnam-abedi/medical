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

func TestDedup_DossierMergedTraceabilityAndSourcePreservationOnPrimaryDelete(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "dossier_merge_trace_test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	dedupRepo := sqlite.NewDedupRepository(db)

	p1Sell := int64(2500000)
	p2Sell := int64(2600000)
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{
			ExternalCode:   "SKU-A",
			Name:           "فشارسنج بازویی امرن M3",
			NormalizedName: "فشارسنج بازویی امرن m3",
			Brand:          "Omron",
			CategoryName:   "فشارسنج",
			Description:    "نسخه اصلی محصول",
			SellPrice:      &p1Sell,
			SourceSite:     "site-a.ir",
			SourceURL:      "https://site-a.ir/p/m3",
			RawKeywords:    "فشارسنج امرن",
		},
		{
			ExternalCode:   "SKU-B",
			Name:           "دستگاه فشارسنج بازویی دیجیتال امرن مدل M3",
			NormalizedName: "دستگاه فشارسنج بازویی دیجیتال امرن مدل m3",
			Brand:          "Omron",
			CategoryName:   "تجهیزات خانگی",
			Description:    "نسخه اولیه سایت دوم",
			SellPrice:      &p2Sell,
			SourceSite:     "site-b.ir",
			SourceURL:      "https://site-b.ir/p/omron-m3",
			RawKeywords:    "فشارسنج دیجیتال m3",
		},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	hist, err := dedupRepo.ApproveMerge(ctx, product.ApproveMergeRequest{
		PrimaryProductID: 1,
		MergedProductID:  2,
		Note:             "ادغام دو منبع یکسان",
	})
	if err != nil {
		t.Fatalf("خطا در ادغام محصولات: %v", err)
	}

	// ۱. بررسی پرونده محصول نهایی: نمایش وضعیت ادغام، لیست محصولات اولیه و منابع هرکدام + وضعیت مستقل دسته‌بندی/برند
	primaryDetail, err := prodRepo.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("خطا در GetByID محصول اصلی: %v", err)
	}
	if primaryDetail.Product.AICatBrandStatus != "unreviewed" {
		t.Errorf("وضعیت بررسی دسته‌بندی/برند باید مستقل و unreviewed باشد: %q", primaryDetail.Product.AICatBrandStatus)
	}
	if primaryDetail.MergeCount != 1 || len(primaryDetail.MergedFrom) != 1 {
		t.Fatalf("پرونده محصول نهایی باید ۱ محصول اولیه ادغام‌شده را نشان دهد: mergeCount=%d len=%d", primaryDetail.MergeCount, len(primaryDetail.MergedFrom))
	}
	mf := primaryDetail.MergedFrom[0]
	if mf.Product.ID != 2 || mf.Product.ExternalCode != "SKU-B" || mf.Product.Description != "نسخه اولیه سایت دوم" || mf.MergeNote != "ادغام دو منبع یکسان" {
		t.Errorf("مشخصات محصول اولیه ادغام‌شده ناقص است: %+v", mf)
	}
	if len(mf.Sources) != 1 || mf.Sources[0].SourceSite != "site-b.ir" || mf.Sources[0].OriginalProductID == nil || *mf.Sources[0].OriginalProductID != 2 {
		t.Errorf("منبع محصول اولیه ادغام‌شده باید با original_product_id=2 قابل ردیابی باشد: %+v", mf.Sources)
	}

	// ۲. بررسی پرونده خود محصول ادغام‌شده: ارجاع به محصول نهایی
	mergedDetail, err := prodRepo.GetByID(ctx, 2)
	if err != nil {
		t.Fatalf("خطا در GetByID محصول ادغام‌شده: %v", err)
	}
	if !mergedDetail.Product.IsMerged || mergedDetail.MergedIntoProduct == nil || mergedDetail.MergedIntoProduct.ID != 1 {
		t.Fatalf("پرونده محصول ادغام‌شده باید به محصول نهایی #1 اشاره کند: %+v", mergedDetail.MergedIntoProduct)
	}

	// ۳. بازگردانی (Undo) باید همچنان بدون خطا کار کند
	if err := dedupRepo.RevertMerge(ctx, hist.ID); err != nil {
		t.Fatalf("خطا در RevertMerge: %v", err)
	}
	afterRevert, err := prodRepo.GetByID(ctx, 1)
	if err != nil || afterRevert.MergeCount != 0 || len(afterRevert.MergedFrom) != 0 {
		t.Fatalf("پس از Undo نباید محصول ادغام‌شده باقی بماند: mergeCount=%d err=%v", afterRevert.MergeCount, err)
	}

	// ۴. ادغام مجدد و سپس حذف محصول اصلی -> منابع محصول اولیه باید حفظ و به محصول #2 برگردانده شوند
	if _, err := dedupRepo.ApproveMerge(ctx, product.ApproveMergeRequest{
		PrimaryProductID: 1,
		MergedProductID:  2,
		Note:             "ادغام مجدد جهت تست حفظ منابع",
	}); err != nil {
		t.Fatalf("خطا در ادغام مجدد: %v", err)
	}
	if deleted, err := prodRepo.DeleteProductsByIDs(ctx, []int64{1}); err != nil || deleted != 1 {
		t.Fatalf("خطا در حذف محصول اصلی: deleted=%d err=%v", deleted, err)
	}
	survivor, err := prodRepo.GetByID(ctx, 2)
	if err != nil {
		t.Fatalf("محصول اولیه پس از حذف محصول اصلی باید باقی بماند: %v", err)
	}
	if survivor.Product.IsMerged || survivor.Product.MergedIntoID != nil {
		t.Errorf("محصول اولیه باید آزاد شده باشد: isMerged=%v mergedInto=%v", survivor.Product.IsMerged, survivor.Product.MergedIntoID)
	}
	if len(survivor.Sources) != 1 || survivor.Sources[0].SourceSite != "site-b.ir" {
		t.Errorf("منبع محصول اولیه باید پس از حذف محصول اصلی به خود محصول #2 بازگردانده شود: %+v", survivor.Sources)
	}
}