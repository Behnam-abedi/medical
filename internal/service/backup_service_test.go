package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func setupBackupTest(t *testing.T) (*sqlite.Database, *sqlite.ProductRepository, *BackupService, string) {
	t.Helper()
	root := t.TempDir()
	dbPath := filepath.Join(root, "data", "medmarket.db")
	backupsDir := filepath.Join(root, "backups")
	tempDir := filepath.Join(root, "temp")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	prodRepo := sqlite.NewProductRepository(db)
	backupSvc := NewBackupService(db, backupsDir, tempDir, "0.7.0-test")
	return db, prodRepo, backupSvc, root
}

func TestBackupService_FullBackupAndRestoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	_, prodRepo, backupSvc, root := setupBackupTest(t)

	price := int64(3100000)
	_, err := prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه اکسیژن‌ساز ۵ لیتری", Brand: "Yuwell", CategoryName: "تجهیزات تنفسی", SellPrice: &price},
		{Name: "فشارسنج بازویی دیجیتال", Brand: "Omron", CategoryName: "تجهیزات خانگی"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	zipPath := filepath.Join(root, "backups", "test_full_backup.zip")
	expRes, err := backupSvc.ExportFullBackup(ctx, zipPath)
	if err != nil {
		t.Fatalf("خطا در ExportFullBackup: %v", err)
	}
	if expRes.SizeBytes == 0 {
		t.Fatal("حجم فایل بکاپ کامل نباید صفر باشد")
	}

	_, err = backupSvc.DeleteAllData(ctx, DeleteDataRequest{
		Scope:                    DeleteScopeProductsAndAnalytics,
		ConfirmPhrase:            ConfirmPhrasesByScope[DeleteScopeProductsAndAnalytics],
		CreateBackupBeforeDelete: false,
	})
	if err != nil {
		t.Fatalf("خطا در DeleteAllData: %v", err)
	}

	countAfterDelete, _ := prodRepo.CountActive(ctx)
	if countAfterDelete != 0 {
		t.Fatalf("پس از حذف محصولات باید ۰ محصول باقی بماند ولی %d است", countAfterDelete)
	}

	impRes, err := backupSvc.ImportFullBackup(ctx, zipPath)
	if err != nil {
		t.Fatalf("خطا در ImportFullBackup: %v", err)
	}
	if impRes.SafetyBackup == "" {
		t.Error("پیش از بازیابی باید بکاپ ایمنی خودکار ساخته شود")
	}

	countAfterRestore, err := prodRepo.CountActive(ctx)
	if err != nil || countAfterRestore != 2 {
		t.Fatalf("پس از بازیابی باید دقیقاً ۲ محصول برگردد ولی %d شد (err=%v)", countAfterRestore, err)
	}
}

func TestBackupService_DatabaseBackupRejectsCorruptFile(t *testing.T) {
	ctx := context.Background()
	_, prodRepo, backupSvc, root := setupBackupTest(t)

	_, _ = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "پالس اکسیمتر انگشتی"},
	})

	dbBackupPath := filepath.Join(root, "backups", "snap.db")
	if _, err := backupSvc.BackupDatabase(ctx, dbBackupPath); err != nil {
		t.Fatalf("خطا در BackupDatabase: %v", err)
	}

	corruptPath := filepath.Join(root, "corrupt.db")
	_ = os.WriteFile(corruptPath, []byte("not-a-valid-sqlite-database"), 0o644)

	if _, err := backupSvc.RestoreDatabase(ctx, corruptPath); err == nil {
		t.Fatal("بازیابی فایل خراب باید با خطا متوقف شود")
	}

	countStillSafe, _ := prodRepo.CountActive(ctx)
	if countStillSafe != 1 {
		t.Fatalf("پس از رد فایل خراب، دیتابیس فعال باید کاملاً دست‌نخورده باشد: count=%d", countStillSafe)
	}

	if _, err := backupSvc.RestoreDatabase(ctx, dbBackupPath); err != nil {
		t.Fatalf("خطا در RestoreDatabase سالم: %v", err)
	}
}

func TestBackupService_ExportAndImportSettings(t *testing.T) {
	ctx := context.Background()
	db, _, backupSvc, root := setupBackupTest(t)

	if _, err := db.DB().ExecContext(ctx, "UPDATE app_settings SET value = '8' WHERE key = 'worker_count';"); err != nil {
		t.Fatalf("خطا در تغییر تنظیم تست: %v", err)
	}

	settingsPath := filepath.Join(root, "backups", "settings.json")
	if _, err := backupSvc.ExportSettings(ctx, settingsPath); err != nil {
		t.Fatalf("خطا در ExportSettings: %v", err)
	}

	_, _ = db.DB().ExecContext(ctx, "UPDATE app_settings SET value = '4' WHERE key = 'worker_count';")

	impRes, err := backupSvc.ImportSettings(ctx, settingsPath)
	if err != nil {
		t.Fatalf("خطا در ImportSettings: %v", err)
	}
	if impRes.ImportedRecords == 0 {
		t.Fatal("تعداد رکوردهای واردشده تنظیمات نباید صفر باشد")
	}

	var workerVal string
	if err := db.DB().QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key = 'worker_count';").Scan(&workerVal); err != nil {
		t.Fatalf("خطا در خواندن worker_count: %v", err)
	}
	if workerVal != "8" {
		t.Errorf("انتظار مقدار 8 پس از ImportSettings بود ولی %q دریافت شد", workerVal)
	}
}

func TestBackupService_DeleteAllData_ThreeScopesAndAuditLog(t *testing.T) {
	ctx := context.Background()
	db, prodRepo, backupSvc, _ := setupBackupTest(t)

	_, _ = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "تب‌سنج غیرتماسی", CategoryName: "تجهیزات خانگی"},
	})
	_, _ = db.DB().ExecContext(ctx, "UPDATE products SET processing_status = 'completed' WHERE id = 1;")
	_, _ = db.DB().ExecContext(ctx, `
		INSERT INTO product_scores_history (product_id, scoring_version_id, demand_score, data_confidence_score)
		VALUES (1, 1, 82.0, 90.0);
	`)

	if _, err := backupSvc.DeleteAllData(ctx, DeleteDataRequest{
		Scope:         DeleteScopeExternalData,
		ConfirmPhrase: "WRONG PHRASE",
	}); err == nil {
		t.Fatal("عبارت تأیید نادرست باید رد شود")
	}

	res1, err := backupSvc.DeleteAllData(ctx, DeleteDataRequest{
		Scope:                    DeleteScopeExternalData,
		ConfirmPhrase:            ConfirmPhrasesByScope[DeleteScopeExternalData],
		CreateBackupBeforeDelete: true,
	})
	if err != nil {
		t.Fatalf("خطا در DeleteScopeExternalData: %v", err)
	}
	if res1.SafetyBackupPath == "" {
		t.Error("باید بکاپ ایمنی قبل از حذف ساخته شده باشد")
	}
	if _, statErr := os.Stat(res1.SafetyBackupPath); statErr != nil {
		t.Errorf("فایل بکاپ قبل از حذف روی دیسک یافت نشد: %v", statErr)
	}

	activeAfterExternal, _ := prodRepo.CountActive(ctx)
	if activeAfterExternal != 1 {
		t.Fatalf("در حالت external_data محصول نباید پاک شود: active=%d", activeAfterExternal)
	}
	detail, _ := prodRepo.GetByID(ctx, 1)
	if detail.Product.ProcessingStatus != "pending" {
		t.Errorf("وضعیت محصول باید به pending برگردد ولی %s است", detail.Product.ProcessingStatus)
	}

	_, err = backupSvc.DeleteAllData(ctx, DeleteDataRequest{
		Scope:                    DeleteScopeFactoryReset,
		ConfirmPhrase:            ConfirmPhrasesByScope[DeleteScopeFactoryReset],
		CreateBackupBeforeDelete: false,
	})
	if err != nil {
		t.Fatalf("خطا در DeleteScopeFactoryReset: %v", err)
	}

	activeAfterReset, _ := prodRepo.CountActive(ctx)
	if activeAfterReset != 0 {
		t.Fatalf("پس از Factory Reset باید ۰ محصول باشد ولی %d است", activeAfterReset)
	}

	var logCount int
	_ = db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM system_logs WHERE request_type = 'delete_all_data';").Scan(&logCount)
	if logCount == 0 {
		t.Error("عملیات حذف باید در جدول system_logs ثبت شده باشد")
	}
}

// TestBackupService_DeleteAllData_Scale11000ProductsFast تضمین می‌کند Factory Reset روی ۱۱ هزار محصول با بکاپ کامل زیر چند ثانیه انجام شود.
func TestBackupService_DeleteAllData_Scale11000ProductsFast(t *testing.T) {
	ctx := context.Background()
	_, prodRepo, backupSvc, _ := setupBackupTest(t)

	const total = 11000
	rows := make([]product.ImportRowInput, total)
	for i := 0; i < total; i++ {
		rows[i] = product.ImportRowInput{
			Name:         fmt.Sprintf("تجهیز پزشکی شماره %d", i+1),
			Brand:        "Omron",
			CategoryName: "تجهیزات تشخیصی",
			SourceSite:   "site.ir",
		}
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۱۱ هزار محصول: %v", err)
	}

	started := time.Now()
	res, err := backupSvc.DeleteAllData(ctx, DeleteDataRequest{
		Scope:                    DeleteScopeFactoryReset,
		ConfirmPhrase:            ConfirmPhrasesByScope[DeleteScopeFactoryReset],
		CreateBackupBeforeDelete: true,
	})
	elapsed := time.Since(started)

	if err != nil {
		t.Fatalf("خطا در Factory Reset روی ۱۱ هزار محصول: %v", err)
	}
	if elapsed > 10*time.Second {
		t.Errorf("عملیات بکاپ + Factory Reset روی ۱۱ هزار محصول بیش از حد کند بود: %v", elapsed)
	}
	if res.SafetyBackupPath == "" {
		t.Error("بکاپ پیش از حذف ساخته نشده است")
	}

	remaining, _ := prodRepo.CountActive(ctx)
	if remaining != 0 {
		t.Fatalf("باید ۰ محصول باقی بماند ولی %d باقی مانده است", remaining)
	}
}