package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpen_AppliesWALForeignKeysAndMigrations(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "medmarket_test.db")

	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن و مایگریشن دیتابیس: %v", err)
	}
	defer func() {
		if closeErr := database.Close(); closeErr != nil {
			t.Errorf("خطا در بستن دیتابیس: %v", closeErr)
		}
	}()

	status, err := database.Status(context.Background())
	if err != nil {
		t.Fatalf("خطا در دریافت وضعیت دیتابیس: %v", err)
	}

	if !status.Connected {
		t.Error("وضعیت Connected باید true باشد")
	}
	if strings.ToLower(status.JournalMode) != "wal" {
		t.Errorf("حالت JournalMode باید wal باشد ولی %s دریافت شد", status.JournalMode)
	}
	if !status.ForeignKeysEnabled {
		t.Error("تنظیم foreign_keys باید فعال باشد")
	}
	if status.SchemaVersion != 19 {
		t.Errorf("نسخه Schema باید 19 باشد ولی %d دریافت شد", status.SchemaVersion)
	}
	if status.ActiveScoringVersion != "v1.0.0" {
		t.Errorf("نسخه پایه امتیازدهی باید v1.0.0 باشد ولی %q دریافت شد", status.ActiveScoringVersion)
	}
	if status.TotalProducts != 0 {
		t.Errorf("دیتابیس اولیه نباید محصول جعلی داشته باشد: %d", status.TotalProducts)
	}
}

func TestMigrations_DownAndUpReversibility(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "medmarket_rollback_test.db")

	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در Open اولیه: %v", err)
	}
	defer database.Close()

	// بازگشت مایگریشن‌های ۱۹ تا ۱
	for step := 19; step >= 1; step-- {
		if err := database.MigrateDown(); err != nil {
			t.Fatalf("خطا در بازگشت Migration %d (Down): %v", step, err)
		}
	}

	var tableCount int
	err = database.DB().QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'products';",
	).Scan(&tableCount)
	if err != nil {
		t.Fatalf("خطا در بررسی جداول پس از Down: %v", err)
	}
	if tableCount != 0 {
		t.Errorf("جدول products پس از Down کامل نباید وجود داشته باشد")
	}

	if err := database.MigrateUp(); err != nil {
		t.Fatalf("خطا در اجرای مجدد Migration (Up): %v", err)
	}

	status, err := database.Status(context.Background())
	if err != nil {
		t.Fatalf("خطا در وضعیت پس از Up مجدد: %v", err)
	}
	if status.SchemaVersion != 19 || status.ActiveScoringVersion != "v1.0.0" {
		t.Errorf("وضعیت پس از بازگشت و اجرای مجدد نامعتبر است: %+v", status)
	}
}

func TestConstraints_ForeignKeysAndNoDataNotAllowedInErrors(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "medmarket_constraints_test.db")

	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در Open: %v", err)
	}
	defer database.Close()

	_, fkErr := database.DB().Exec(
		"INSERT INTO product_sources (product_id, source_site) VALUES (99999, 'example.ir');",
	)
	if fkErr == nil {
		t.Error("درج منبع برای product_id ناموجود باید به دلیل Foreign Key رد شود")
	}

	_, checkErr := database.DB().Exec(
		"INSERT INTO error_records (stage, error_category, error_message) VALUES ('keyword_metrics', 'no_data', 'test');",
	)
	if checkErr == nil {
		t.Error("ثبت no_data در error_records باید توسط قید CHECK دیتابیس رد شود")
	}
}

func TestWithTx_RollbacksOnError(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "medmarket_tx_test.db")

	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در Open: %v", err)
	}
	defer database.Close()

	simulatedErr := errors.New("خطای شبیه‌سازی‌شده برای تست Rollback")
	err = database.WithTx(context.Background(), func(tx *sql.Tx) error {
		if _, execErr := tx.Exec(
			"INSERT INTO categories (name, slug) VALUES ('تست تراکنش', 'tx-test');",
		); execErr != nil {
			return execErr
		}
		return simulatedErr
	})

	if !errors.Is(err, simulatedErr) {
		t.Fatalf("انتظار دریافت خطای شبیه‌سازی‌شده بود ولی دریافت شد: %v", err)
	}

	var count int
	if err := database.DB().QueryRow("SELECT COUNT(*) FROM categories;").Scan(&count); err != nil {
		t.Fatalf("خطا در شمارش categories: %v", err)
	}
	if count != 0 {
		t.Errorf("تراکنش ناموفق باید Rollback شود ولی %d ردیف باقی مانده است", count)
	}
}