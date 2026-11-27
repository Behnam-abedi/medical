package service

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/repository/sqlite"
)

func setupErrorAndLogTest(t *testing.T) (*sqlite.ProductRepository, *ErrorService, *LogService, *logger.Logger, string) {
	t.Helper()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "data", "test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	prodRepo := sqlite.NewProductRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	errRepo := sqlite.NewErrorRepository(db)

	appLogger, err := logger.New(logger.Options{
		LogsDir: filepath.Join(root, "logs"),
		Store:   logRepo,
	})
	if err != nil {
		t.Fatalf("خطا در ساخت Logger تست: %v", err)
	}
	t.Cleanup(func() { _ = appLogger.Close() })

	errSvc := NewErrorService(errRepo, appLogger, filepath.Join(root, "exports"))
	logSvc := NewLogService(logRepo, filepath.Join(root, "exports"))
	return prodRepo, errSvc, logSvc, appLogger, root
}

func TestErrorCenter_RejectsNoDataSupportsRetryRemoveAndExports(t *testing.T) {
	ctx := context.Background()
	prodRepo, errSvc, logSvc, _, root := setupErrorAndLogTest(t)

	_, err := prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه فشارسنج بازویی امرن"},
		{Name: "پالس اکسیمتر انگشتی بیورر"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	p1 := int64(1)
	p2 := int64(2)

	// ۱. قانون طلایی: No Data هرگز نباید در مرکز خطاها ثبت شود
	if _, noDataErr := errSvc.RecordError(ctx, ops.RecordErrorInput{
		ProductID:     &p1,
		ProductName:   "دستگاه فشارسنج بازویی امرن",
		Stage:         "keyword_metrics",
		ErrorCategory: common.ErrorCategory("no_data"),
		ErrorMessage:  "داده‌ای یافت نشد",
	}); noDataErr == nil {
		t.Fatal("ثبت no_data در مرکز خطاها باید رد شود")
	}

	// ۲. ثبت دو خطای واقعی (همراه با کلید محرمانه در جزئیات برای تست Redaction)
	e1, err := errSvc.RecordError(ctx, ops.RecordErrorInput{
		ProductID:        &p1,
		ProductName:      "دستگاه فشارسنج بازویی امرن",
		Stage:            "google_ads_fetch",
		ErrorCategory:    common.ErrCategoryAPIRateLimit,
		ErrorCode:        "HTTP_429",
		ErrorMessage:     "محدودیت نرخ درخواست API با توکن Bearer secretToken987654321",
		TechnicalDetails: "api_key=sk-1234567890abcdef rate limit exceeded",
	})
	if err != nil {
		t.Fatalf("خطا در ثبت خطای اول: %v", err)
	}
	if strings.Contains(e1.ErrorMessage, "secretToken987654321") || strings.Contains(e1.TechnicalDetails, "sk-1234567890abcdef") {
		t.Errorf("اطلاعات محرمانه در مرکز خطاها پاک‌سازی نشده است: %+v", e1)
	}

	e2, err := errSvc.RecordError(ctx, ops.RecordErrorInput{
		ProductID:     &p2,
		ProductName:   "پالس اکسیمتر انگشتی بیورر",
		Stage:         "trends_fetch",
		ErrorCategory: common.ErrCategoryNetwork,
		ErrorCode:     "NET_TIMEOUT",
		ErrorMessage:  "اتصال شبکه قطع شد",
	})
	if err != nil {
		t.Fatalf("خطا در ثبت خطای دوم: %v", err)
	}

	// ۳. بررسی خلاصه آمار مرکز خطاها
	summary, err := errSvc.Summary(ctx)
	if err != nil || summary.OpenCount != 2 || summary.CategoryCounts[string(common.ErrCategoryAPIRateLimit)] != 1 {
		t.Fatalf("آمار مرکز خطاها نادرست است: %+v err=%v", summary, err)
	}

	// ۴. Retry تکی روی خطای اول
	retryRes, err := errSvc.RetryItems(ctx, []int64{e1.ID})
	if err != nil || retryRes.AffectedErrors != 1 || retryRes.AffectedProducts != 1 {
		t.Fatalf("خطا در Retry تکی: res=%+v err=%v", retryRes, err)
	}
	p1Detail, _ := prodRepo.GetByID(ctx, p1)
	if p1Detail.Product.ProcessingStatus != common.StatusRetryScheduled {
		t.Errorf("وضعیت محصول اول باید retry_scheduled باشد ولی %s است", p1Detail.Product.ProcessingStatus)
	}

	// ۵. حذف خطای دوم از صف پردازش بدون حذف خود محصول
	rmRes, err := errSvc.RemoveFromQueue(ctx, []int64{e2.ID})
	if err != nil || rmRes.AffectedErrors != 1 {
		t.Fatalf("خطا در حذف از صف: res=%+v err=%v", rmRes, err)
	}
	activeCount, _ := prodRepo.CountActive(ctx)
	if activeCount != 2 {
		t.Fatalf("حذف از صف نباید هیچ محصولی را از بانک پاک کند: active=%d", activeCount)
	}

	// ۶. خروجی Excel و CSV از مرکز خطاها
	xlsxPath := filepath.Join(root, "exports", "errors.xlsx")
	xlsxRes, err := errSvc.ExportErrors(ctx, ErrorExportRequest{
		Format:     "xlsx",
		Query:      ops.ErrorQuery{ErrorCategory: string(common.ErrCategoryAPIRateLimit)},
		OutputPath: xlsxPath,
	})
	if err != nil || xlsxRes.ExportedRows != 1 {
		t.Fatalf("خطا در Export Excel خطاها: res=%+v err=%v", xlsxRes, err)
	}
	xf, err := excelize.OpenFile(xlsxPath)
	if err != nil {
		t.Fatalf("خطا در خواندن فایل Excel خطاها: %v", err)
	}
	defer xf.Close()
	rows, _ := xf.GetRows("مرکز خطاها")
	if len(rows) != 2 {
		t.Fatalf("فایل Excel خطاها باید ۲ ردیف (۱ هدر + ۱ خطا) داشته باشد ولی %d دارد", len(rows))
	}

	csvPath := filepath.Join(root, "exports", "errors.csv")
	if _, err := errSvc.ExportErrors(ctx, ErrorExportRequest{Format: "csv", OutputPath: csvPath}); err != nil {
		t.Fatalf("خطا در Export CSV خطاها: %v", err)
	}
	rawCSV, _ := os.ReadFile(csvPath)
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Error("فایل CSV خطاها باید UTF-8 BOM داشته باشد")
	}

	// ۷. بررسی ثبت لاگ‌ها، سابقه محصول و خروجی CSV و JSONL لاگ‌ها
	history, err := logSvc.ListProductRetryHistory(ctx, p1, 20)
	if err != nil || len(history) == 0 {
		t.Fatalf("باید سابقه لاگ محصول اول ثبت شده باشد: len=%d err=%v", len(history), err)
	}

	logExportCSV, err := logSvc.ExportLogs(ctx, LogExportRequest{
		Format:     "csv",
		OutputPath: filepath.Join(root, "exports", "logs.csv"),
	})
	if err != nil || logExportCSV.ExportedRows == 0 {
		t.Fatalf("خطا در خروجی CSV لاگ‌ها: res=%+v err=%v", logExportCSV, err)
	}

	logExportJSONL, err := logSvc.ExportLogs(ctx, LogExportRequest{
		Format:     "jsonl",
		OutputPath: filepath.Join(root, "exports", "logs.jsonl"),
	})
	if err != nil || logExportJSONL.ExportedRows == 0 {
		t.Fatalf("خطا در خروجی JSONL لاگ‌ها: res=%+v err=%v", logExportJSONL, err)
	}
}