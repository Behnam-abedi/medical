package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
)

func TestBrandMasterRepository_CRUDAssignSyncAndBulkOperations(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "brand_master_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	brandMaster := NewBrandMasterRepository(db)
	prodRepo := NewProductRepository(db)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج بازویی مدل X"},
		{Name: "پالس اکسیمتر مدل Y"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ایجاد برند پیشنهادی و برند تأییدشده
	b1, err := brandMaster.Create(ctx, product.CreateBrandInput{
		Name:       "MedTechPro",
		NameFA:     "مدتک پرو",
		Aliases:    []string{"مد تک پرو", "medtech"},
		SourceType: "ai",
		Status:     "suggested",
	})
	if err != nil {
		t.Fatalf("خطا در ایجاد برند اول: %v", err)
	}
	if b1.Status != "suggested" || b1.SourceType != "ai" || len(b1.Aliases) != 2 {
		t.Fatalf("مشخصات برند اول نادرست است: %+v", b1)
	}

	// جلوگیری از نام تکراری
	if _, err := brandMaster.Create(ctx, product.CreateBrandInput{Name: "medtechpro"}); err == nil {
		t.Fatal("ایجاد برند با نام تکراری باید رد شود")
	}

	// تأیید گروهی وضعیت
	updated, err := brandMaster.UpdateStatusBatch(ctx, product.BulkUpdateBrandStatusRequest{
		BrandIDs: []int64{b1.ID},
		Status:   "confirmed",
	})
	if err != nil || updated != 1 {
		t.Fatalf("تأیید گروهی برند باید ۱ ردیف را تغییر دهد: updated=%d err=%v", updated, err)
	}

	// اتصال برند به محصول ۱ و همگام‌سازی products.brand_id و products.brand
	assigned, err := brandMaster.AssignProductsBrand(ctx, product.AssignBrandRequest{
		ProductIDs: []int64{1},
		BrandID:    &b1.ID,
	})
	if err != nil || assigned != 1 {
		t.Fatalf("اتصال برند به محصول ۱ ناموفق بود: assigned=%d err=%v", assigned, err)
	}

	det, err := prodRepo.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("خطا در GetByID: %v", err)
	}
	if det.Product.BrandID == nil || *det.Product.BrandID != b1.ID || det.Product.Brand != "MedTechPro" {
		t.Fatalf("همگام‌سازی brand_id و brand روی محصول ۱ نادرست است: %+v", det.Product)
	}

	// ویرایش نام برند باید نام متنی products.brand را همگام کند
	b1Updated, err := brandMaster.Update(ctx, product.UpdateBrandInput{
		ID:      b1.ID,
		Name:    "MedTech Plus",
		NameFA:  "مدتک پلاس",
		Aliases: []string{"مدتک", "medtech"},
		Status:  "confirmed",
	})
	if err != nil || b1Updated.ProductCount != 1 {
		t.Fatalf("ویرایش برند یا شمارش محصولات آن نادرست است: %+v err=%v", b1Updated, err)
	}
	det2, _ := prodRepo.GetByID(ctx, 1)
	if det2.Product.Brand != "MedTech Plus" {
		t.Fatalf("تغییر نام برند باید روی products.brand همگام شود: %q", det2.Product.Brand)
	}

	// حذف گروهی برند بدون حذف محصولات
	delRes, err := brandMaster.DeleteBatch(ctx, []int64{b1.ID})
	if err != nil || delRes.DeletedCount != 1 {
		t.Fatalf("حذف گروهی برند ناموفق بود: %+v err=%v", delRes, err)
	}
	activeCount, _ := prodRepo.CountActive(ctx)
	if activeCount != 2 {
		t.Fatalf("حذف برند هرگز نباید محصولات را حذف کند: active=%d", activeCount)
	}
	det3, _ := prodRepo.GetByID(ctx, 1)
	if det3.Product.BrandID != nil || det3.Product.Brand != "" {
		t.Fatalf("پس از حذف برند، ارجاع برند محصول باید پاک شود: brandId=%v brand=%q", det3.Product.BrandID, det3.Product.Brand)
	}
}

func TestBrandRepository_Phase3BugFixes_NoDoubleCountingMergedExclusionAndExactTermMatch(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "brand_bugs_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := NewProductRepository(db)
	kwRepo := NewKeywordRepository(db)
	histRepo := NewHistoryRepository(db)
	brandRepo := NewBrandRepository(db)
	brandMaster := NewBrandMasterRepository(db)

	// ۱. باگ ۳: detectBrandKeyFromTerm نباید کلیدواژه بدون نام برند را به fallback نسبت دهد
	if got := detectBrandKeyFromTerm("فشارسنج دیجیتال بازویی بدون نام", "Omron"); got != "" {
		t.Fatalf("کلیدواژه بدون نام برند نباید به fallback نسبت داده شود ولی %q برگشت", got)
	}
	if got := detectBrandKeyFromTerm("خرید فشارسنج امرن بازویی", "Omron"); got != "omron" {
		t.Fatalf("کلیدواژه دارای نام فارسی برند باید omron را تشخیص دهد ولی %q برگشت", got)
	}

	// ثبت یک برند سفارشی در جدول brands و تشخیص آن از طریق alias
	_, err = brandMaster.Create(ctx, product.CreateBrandInput{
		Name:    "BioCare",
		NameFA:  "بایوکر",
		Aliases: []string{"بیوکر"},
		Status:  "confirmed",
	})
	if err != nil {
		t.Fatalf("خطا در ساخت برند سفارشی: %v", err)
	}
	probes, _ := brandRepo.loadConfirmedBrandProbes(ctx)
	if got := detectBrandKeyFromTermWithProbes("قیمت دستگاه بیوکر خانگی", "", probes); got != "biocare" {
		t.Fatalf("برند تأییدشده جدول brands باید از طریق alias تشخیص داده شود ولی %q برگشت", got)
	}

	// ۲. باگ ۱ و ۲: دو محصول فعال از یک برند با کلیدواژه مشترک نباید دوباره‌شماری شوند، و محصول ادغام‌شده نباید شمارش شود
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج امرن M3", Brand: "Omron"},
		{Name: "فشارسنج امرن M6", Brand: "Omron"},
		{Name: "فشارسنج ادغام‌شده بیورر", Brand: "Beurer"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ادغام محصول ۳ (علامت‌گذاری is_merged = 1)
	if _, err := db.DB().ExecContext(ctx, "UPDATE products SET is_merged = 1, merged_into_id = 1 WHERE id = 3;"); err != nil {
		t.Fatalf("خطا در ادغام محصول ۳: %v", err)
	}

	// اتصال یک کلیدواژه برندی مشترک («امرن») به هر دو محصول فعال ۱ و ۲
	for _, pid := range []int64{1, 2} {
		if _, err := kwRepo.UpsertProductKeywords(ctx, pid, []analytics.ExtractedKeyword{
			{Term: "امرن", NormalizedTerm: "امرن", Language: "fa", KeywordType: "brand", IntentType: "branded", IsBrandKeyword: true, RelevanceScore: 90, SourceType: "extracted"},
		}); err != nil {
			t.Fatalf("خطا در ذخیره کلیدواژه برندی محصول %d: %v", pid, err)
		}
	}

	vol := int64(2400)
	if _, err := histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term:               "امرن",
			Language:           "fa",
			ProviderName:       "google_ads",
			GeoScope:           "Global-All",
			PeriodStart:        "2026-05",
			PeriodEnd:          "2026-10",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &vol,
		},
	}); err != nil {
		t.Fatalf("خطا در ذخیره متریک کلیدواژه: %v", err)
	}

	d2400 := 2400.0
	d9000 := 9000.0
	now := time.Now().UTC()
	if _, err := brandRepo.SaveBrandMetricsBatch(ctx, []analytics.BrandMetricHistory{
		{ProductID: 1, BrandName: "Omron", ProviderName: "google_ads", GeoScope: "Global-All", PeriodStart: "2026-05", PeriodEnd: "2026-10", DataStatus: common.DataStatusAvailable, DemandMetric: &d2400, DataConfidence: 80, FetchedAt: now},
		{ProductID: 2, BrandName: "Omron", ProviderName: "google_ads", GeoScope: "Global-All", PeriodStart: "2026-05", PeriodEnd: "2026-10", DataStatus: common.DataStatusAvailable, DemandMetric: &d2400, DataConfidence: 80, FetchedAt: now},
		// رکورد متعلق به محصول ادغام‌شده ۳ — باید کاملاً نادیده گرفته شود
		{ProductID: 3, BrandName: "Beurer", ProviderName: "google_ads", GeoScope: "Global-All", PeriodStart: "2026-05", PeriodEnd: "2026-10", DataStatus: common.DataStatusAvailable, DemandMetric: &d9000, DataConfidence: 80, FetchedAt: now},
	}); err != nil {
		t.Fatalf("خطا در ذخیره تاریخچه برند: %v", err)
	}

	agg, err := brandRepo.ListAggregatedBrands(ctx, analytics.BrandListQuery{Limit: 50})
	if err != nil {
		t.Fatalf("خطا در ListAggregatedBrands: %v", err)
	}

	if len(agg.Brands) != 1 || agg.Brands[0].BrandName != "Omron" {
		t.Fatalf("محصول ادغام‌شده Beurer نباید در تجمیع برندها ظاهر شود: %+v", agg.Brands)
	}
	if agg.Brands[0].DemandMetric == nil || *agg.Brands[0].DemandMetric != 2400 {
		t.Fatalf("تقاضای برند Omron نباید دوباره‌شماری شود (انتظار 2400 ولی دریافت شد: %+v)", agg.Brands[0].DemandMetric)
	}
	if agg.Brands[0].ProductCount != 2 {
		t.Fatalf("تعداد محصولات فعال Omron باید 2 باشد ولی %d شد", agg.Brands[0].ProductCount)
	}
}
