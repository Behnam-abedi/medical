package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func TestApp_DeleteAndClearAllErrorsStopsRetryAndPreservesProducts(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketErrorClearTest")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیر تست: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}

	application := NewApp(paths, db)
	application.SetSecretStore(security.NewMemorySecretStore())
	application.Startup(ctx)
	defer application.Shutdown(ctx)

	// ۱. درج ۲ محصول
	prodCSV := filepath.Join(tempDir, "products.csv")
	_ = os.WriteFile(prodCSV, []byte(
		"\ufeffنام محصول,برند,سایت منبع\n"+
			"فشارسنج بازویی امرن M3,Omron,med1.ir\n"+
			"تب‌سنج لیزری بیورر FT85,Beurer,med1.ir\n",
	), 0o644)
	insp, err := application.InspectImportFile(prodCSV, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل محصولات: %v", err)
	}
	if _, err := application.ImportProductsFile(service.ImportRequest{
		FilePath: prodCSV,
		Mapping:  insp.SuggestedMapping,
	}); err != nil {
		t.Fatalf("خطا در ورود محصولات: %v", err)
	}

	// ۲. ثبت خطای واقعی برای هر دو محصول
	pid1 := int64(1)
	pid2 := int64(2)
	rec1, err := application.errorService.RecordError(ctx, ops.RecordErrorInput{
		ProductID:     &pid1,
		ProductName:   "فشارسنج بازویی امرن M3",
		Stage:         "metrics_fetch",
		ErrorCategory: common.ErrCategoryNetwork,
		ErrorCode:     "TIMEOUT",
		ErrorMessage:  "قطع اتصال موقت شبکه",
	})
	if err != nil {
		t.Fatalf("خطا در ثبت خطای محصول ۱: %v", err)
	}
	_, err = application.errorService.RecordError(ctx, ops.RecordErrorInput{
		ProductID:     &pid2,
		ProductName:   "تب‌سنج لیزری بیورر FT85",
		Stage:         "metrics_fetch",
		ErrorCategory: common.ErrCategoryAPIRateLimit,
		ErrorCode:     "429",
		ErrorMessage:  "محدودیت نرخ درخواست",
	})
	if err != nil {
		t.Fatalf("خطا در ثبت خطای محصول ۲: %v", err)
	}

	// ۳. پاک کردن دائمی خطای محصول ۱ -> باید از لیست خطاها حذف و محصول ۱ paused شود
	delRes, err := application.DeleteErrorItems([]int64{rec1.ID})
	if err != nil || delRes.AffectedErrors != 1 || delRes.AffectedProducts != 1 {
		t.Fatalf("نتیجه DeleteErrorItems نادرست است: %+v err=%v", delRes, err)
	}

	sumAfterDel, err := application.GetErrorSummary()
	if err != nil || sumAfterDel.TotalErrors != 1 || sumAfterDel.OpenCount != 1 {
		t.Fatalf("پس از پاک کردن خطای اول باید فقط ۱ خطا باقی بماند: %+v err=%v", sumAfterDel, err)
	}

	det1, err := application.GetProductDetail(pid1)
	if err != nil || det1 == nil || det1.Product.ProcessingStatus != "paused" {
		t.Fatalf("محصول ۱ باید حفظ شود و وضعیتش به paused تغییر کند تا Retry نشود: %+v err=%v", det1, err)
	}

	// ۴. بررسی اینکه RetryAllOpenErrors دیگر سراغ محصول ۱ نمی‌رود (فقط محصول ۲)
	retryRes, err := application.RetryAllOpenErrors()
	if err != nil || retryRes.AffectedErrors != 1 || retryRes.AffectedProducts != 1 {
		t.Fatalf("RetryAllOpenErrors باید فقط روی خطای باقی‌مانده (محصول ۲) اعمال شود: %+v err=%v", retryRes, err)
	}

	// ۵. خالی کردن کامل لیست خطاها -> لیست باید ۰ شود و محصول ۲ از retry_scheduled به paused برود
	clearRes, err := application.ClearAllErrors()
	if err != nil || clearRes.AffectedErrors != 1 || clearRes.AffectedProducts != 1 {
		t.Fatalf("نتیجه ClearAllErrors نادرست است: %+v err=%v", clearRes, err)
	}

	sumFinal, err := application.GetErrorSummary()
	if err != nil || sumFinal.TotalErrors != 0 {
		t.Fatalf("پس از ClearAllErrors لیست خطاها باید کاملاً خالی باشد: %+v err=%v", sumFinal, err)
	}

	det2, err := application.GetProductDetail(pid2)
	if err != nil || det2 == nil || det2.Product.ProcessingStatus != "paused" {
		t.Fatalf("محصول ۲ پس از خالی کردن خطاها باید حفظ شود و از صف Retry خارج شده باشد: %+v err=%v", det2, err)
	}
}