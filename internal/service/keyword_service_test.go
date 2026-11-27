package service

import (
	"context"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func TestKeywordService_ExtractExcludeWithoutDeletingProductAndCompareShare(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "kw_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	kwSvc := NewKeywordService(kwRepo, nil)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "پالس اکسیمتر انگشتی بیورر PO30", Brand: "Beurer", CategoryName: "تجهیزات تشخیصی"},
		{Name: "دستگاه اکسیژن‌ساز ۵ لیتری یوول", Brand: "Yuwell", CategoryName: "تجهیزات تنفسی"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ۱. استخراج دسته‌ای کلمات کلیدی
	batchRes, err := kwSvc.ExtractBatch(ctx, true, 100)
	if err != nil || batchRes.ProcessedProducts != 2 || batchRes.TotalKeywords < 20 {
		t.Fatalf("خطا در استخراج دسته‌ای: res=%+v err=%v", batchRes, err)
	}

	// ۲. بررسی لیست کلمات کلیدی محصول ۱ (نباید هیچ عدد حجم جعلی ثبت شده باشد)
	p1Keywords, err := kwSvc.ListByProduct(ctx, 1, false)
	if err != nil || len(p1Keywords) < 10 {
		t.Fatalf("خطا در خواندن کلمات کلیدی محصول ۱: len=%d err=%v", len(p1Keywords), err)
	}
	for _, kw := range p1Keywords {
		if kw.AvgMonthlySearches != nil || kw.DataStatus != "not_fetched" {
			t.Errorf("پیش از دریافت داده گوگل، کلیدواژه نباید حجم جعلی داشته باشد: %+v", kw)
		}
	}

	// ۳. حذف (Exclude) یک کلمه کلیدی نامرتبط بدون حذف محصول + اطمینان از عدم بازگشت در استخراج مجدد
	targetKwID := p1Keywords[len(p1Keywords)-1].KeywordID
	if err := kwSvc.SetExcluded(ctx, 1, targetKwID, true); err != nil {
		t.Fatalf("خطا در Exclude کردن کلیدواژه: %v", err)
	}

	// استخراج مجدد نباید انتخاب حذف دستی کاربر را بازنویسی کند
	if _, err := kwSvc.ExtractForProduct(ctx, 1); err != nil {
		t.Fatalf("خطا در استخراج مجدد: %v", err)
	}

	activeAfterExclude, _ := kwSvc.ListByProduct(ctx, 1, false)
	for _, kw := range activeAfterExclude {
		if kw.KeywordID == targetKwID {
			t.Error("کلیدواژه حذف‌شده توسط کاربر پس از استخراج مجدد نباید دوباره فعال شود")
		}
	}

	activeProducts, _ := prodRepo.CountActive(ctx)
	if activeProducts != 2 {
		t.Fatalf("حذف کلیدواژه نباید باعث حذف محصول شود: active=%d", activeProducts)
	}

	// ۴. افزودن کلیدواژه دستی
	manual, err := kwSvc.AddManualKeyword(ctx, analytics.AddManualKeywordRequest{
		ProductID:      1,
		Term:           "قیمت پالس اکسیمتر آلمانی اصل",
		KeywordType:    "long_tail",
		IntentType:     "transactional",
		RelevanceScore: 0.95,
	})
	if err != nil || manual.SourceType != "manual" {
		t.Fatalf("خطا در افزودن کلیدواژه دستی: view=%+v err=%v", manual, err)
	}

	// ۵. تست محاسبه معتبر سهم نسبی تقاضا صرفاً وقتی منبع و geo_scope یکسان باشد
	kwA := activeAfterExclude[0].KeywordID
	kwB := activeAfterExclude[1].KeywordID
	_, _ = db.DB().ExecContext(ctx, `
		INSERT INTO keyword_metrics_history (keyword_id, provider_name, geo_scope, data_nature, data_status, avg_monthly_searches, competition)
		VALUES (?, 'manual_import', 'IR', 'source_estimated', 'data_available', 3000, 'low'),
		       (?, 'manual_import', 'IR', 'source_estimated', 'data_available', 1000, 'medium');
	`, kwA, kwB)

	compared, err := kwSvc.ListByProduct(ctx, 1, false)
	if err != nil {
		t.Fatalf("خطا در ListByProduct با متریک: %v", err)
	}
	if compared[0].DemandSharePct == nil || *compared[0].DemandSharePct != 75.0 {
		t.Errorf("سهم نسبی کلیدواژه اول باید 75%% باشد: %+v", compared[0])
	}
	if compared[1].DemandSharePct == nil || *compared[1].DemandSharePct != 25.0 {
		t.Errorf("سهم نسبی کلیدواژه دوم باید 25%% باشد: %+v", compared[1])
	}
}