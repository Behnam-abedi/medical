package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"medmarket-intelligence/internal/repository/migrations"
)

var migrationMu sync.Mutex

// DatabaseStatus گزارش زنده و واقعی وضعیت دیتابیس SQLite را نگهداری می‌کند.
type DatabaseStatus struct {
	Connected            bool   `json:"connected"`
	Driver               string `json:"driver"`
	FilePath             string `json:"filePath"`
	JournalMode          string `json:"journalMode"`
	ForeignKeysEnabled   bool   `json:"foreignKeysEnabled"`
	SchemaVersion        int64  `json:"schemaVersion"`
	ActiveScoringVersion string `json:"activeScoringVersion"`
	TotalProducts        int64  `json:"totalProducts"`
	TotalCategories      int64  `json:"totalCategories"`
	TotalJobs            int64  `json:"totalJobs"`
	OpenErrors           int64  `json:"openErrors"`
}

// Database مدیریت چرخه عمر، تراکنش‌ها، مایگریشن و بکاپ/بازیابی ایمن SQLite را بر عهده دارد.
type Database struct {
	mu       sync.RWMutex
	db       *sql.DB
	filePath string
}

// Open فایل دیتابیس SQLite را باز می‌کند، تنظیمات پایداری WAL و Foreign Keys را اعمال کرده و Migrationها را اجرا می‌کند.
func Open(dbPath string) (*Database, error) {
	cleaned := strings.TrimSpace(dbPath)
	if cleaned == "" {
		return nil, fmt.Errorf("مسیر فایل دیتابیس نمی‌تواند خالی باشد")
	}

	parentDir := filepath.Dir(cleaned)
	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return nil, fmt.Errorf("خطا در ایجاد پوشه دیتابیس: %w", err)
	}

	sqlDB, err := openConfiguredSQLDB(cleaned)
	if err != nil {
		return nil, err
	}

	database := &Database{
		db:       sqlDB,
		filePath: cleaned,
	}

	if err := database.migrateUpLocked(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("خطا در اجرای Migration دیتابیس: %w", err)
	}

	// اطمینان از وجود آمار Query Planner (sqlite_stat1) و جمع‌وجور نگه داشتن WAL
	database.ensurePlannerStatsLocked()

	return database, nil
}

func openConfiguredSQLDB(dbPath string) (*sql.DB, error) {
	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("خطا در باز کردن دیتابیس SQLite: %w", err)
	}

	// استفاده از یک اتصال دائمی در اپلیکیشن دسکتاپ برای جلوگیری کامل از خطای SQLITE_BUSY در نوشتن هم‌زمان Workerها.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)
	sqlDB.SetConnMaxIdleTime(0)

	if err := configurePragmas(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	return sqlDB, nil
}

func configurePragmas(sqlDB *sql.DB) error {
	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 10000;",
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA cache_size = -64000;",
		"PRAGMA wal_autocheckpoint = 1000;",
	}

	for _, pragma := range pragmas {
		if _, err := sqlDB.Exec(pragma); err != nil {
			return fmt.Errorf("خطا در اعمال تنظیم %s: %w", pragma, err)
		}
	}

	// حافظه نگاشت‌شده (mmap) اختیاری است؛ در صورت عدم پشتیبانی درایور یا سیستم‌عامل بدون خطا رد می‌شود.
	_, _ = sqlDB.Exec("PRAGMA mmap_size = 268435456;")

	return nil
}

// ensurePlannerStatsLocked در صورت نبود آمار sqlite_stat1 روی دیتابیس دارای داده، ANALYZE را یک‌بار اجرا می‌کند
// تا SQLite همیشه بهترین ایندکس و ترتیب JOIN را انتخاب کند.
func (d *Database) ensurePlannerStatsLocked() {
	if d == nil || d.db == nil {
		return
	}
	var statTableExists int
	if err := d.db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'sqlite_stat1';",
	).Scan(&statTableExists); err != nil {
		return
	}
	needAnalyze := statTableExists == 0
	if !needAnalyze {
		var statRows int
		if err := d.db.QueryRow("SELECT COUNT(*) FROM sqlite_stat1;").Scan(&statRows); err == nil && statRows == 0 {
			needAnalyze = true
		}
	}
	if needAnalyze {
		var prodCount int
		if err := d.db.QueryRow("SELECT COUNT(*) FROM products;").Scan(&prodCount); err == nil && prodCount > 0 {
			_, _ = d.db.Exec("ANALYZE;")
		}
	}
	_, _ = d.db.Exec("PRAGMA optimize;")
}

// DB دسترسی کنترل‌شده به *sql.DB را برای Repositoryهای لایه sqlite فراهم می‌کند.
func (d *Database) DB() *sql.DB {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.db
}

// FilePath مسیر فایل دیتابیس روی دیسک را برمی‌گرداند.
func (d *Database) FilePath() string {
	return d.filePath
}

// Close دیتابیس را به‌صورت ایمن می‌بندد.
func (d *Database) Close() error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil {
		return nil
	}
	_, _ = d.db.Exec("PRAGMA optimize;")
	_, _ = d.db.Exec("PRAGMA wal_checkpoint(PASSIVE);")
	err := d.db.Close()
	d.db = nil
	return err
}

// MigrateUp تمام مایگریشن‌های تعبیه‌شده را اجرا می‌کند.
func (d *Database) MigrateUp() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.migrateUpLocked()
}

func (d *Database) migrateUpLocked() error {
	migrationMu.Lock()
	defer migrationMu.Unlock()

	goose.SetLogger(goose.NopLogger())
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("خطا در تنظیم گویش goose: %w", err)
	}
	return goose.Up(d.db, ".")
}

// MigrateDown آخرین مایگریشن اعمال‌شده را به‌صورت کنترل‌شده برمی‌گرداند (برای تست و عملیات Rollback).
func (d *Database) MigrateDown() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	migrationMu.Lock()
	defer migrationMu.Unlock()

	goose.SetLogger(goose.NopLogger())
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("خطا در تنظیم گویش goose: %w", err)
	}
	return goose.Down(d.db, ".")
}

// WithTx عملیات را درون یک تراکنش اتمیک اجرا می‌کند و در صورت خطا یا Panic آن را Rollback می‌کند.
func (d *Database) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) (err error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return fmt.Errorf("اتصال دیتابیس فعال نیست")
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("خطا در شروع تراکنش دیتابیس: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("خطا در ثبت نهایی تراکنش دیتابیس: %w", err)
	}

	return nil
}

// SnapshotTo یک کپی کاملاً یکپارچه و مستقل از دیتابیس فعال (شامل داده‌های WAL) در مسیر مقصد ایجاد می‌کند.
func (d *Database) SnapshotTo(ctx context.Context, destPath string) error {
	cleaned := strings.TrimSpace(destPath)
	if cleaned == "" {
		return fmt.Errorf("مسیر مقصد بکاپ دیتابیس نمی‌تواند خالی باشد")
	}

	if err := os.MkdirAll(filepath.Dir(cleaned), 0o750); err != nil {
		return fmt.Errorf("خطا در ایجاد پوشه بکاپ: %w", err)
	}

	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return fmt.Errorf("اتصال دیتابیس برای تهیه بکاپ فعال نیست")
	}

	// VACUUM INTO در SQLite اجازه رونویسی فایل موجود را نمی‌دهد؛ بنابراین ابتدا در فایل موقت ساخته و سپس جایگزین می‌کنیم.
	tempDest := cleaned + ".snapshot_tmp"
	_ = os.Remove(tempDest)

	if _, err := d.db.ExecContext(ctx, "VACUUM INTO ?;", tempDest); err != nil {
		_ = os.Remove(tempDest)
		return fmt.Errorf("خطا در تهیه Snapshot یکپارچه دیتابیس: %w", err)
	}

	_ = os.Remove(cleaned)
	if err := os.Rename(tempDest, cleaned); err != nil {
		_ = os.Remove(tempDest)
		return fmt.Errorf("خطا در انتقال فایل بکاپ دیتابیس: %w", err)
	}

	return nil
}

// ValidateSQLiteFile سلامت ساختاری و وجود جداول اصلی یک فایل SQLite را پیش از بازیابی بررسی می‌کند.
func ValidateSQLiteFile(ctx context.Context, candidatePath string) error {
	info, err := os.Stat(candidatePath)
	if err != nil {
		return fmt.Errorf("فایل دیتابیس انتخاب‌شده قابل دسترسی نیست: %w", err)
	}
	if info.IsDir() || info.Size() == 0 {
		return fmt.Errorf("فایل انتخاب‌شده یک دیتابیس SQLite معتبر نیست")
	}

	checkDB, err := sql.Open("sqlite", candidatePath)
	if err != nil {
		return fmt.Errorf("فایل انتخاب‌شده به‌عنوان SQLite قابل باز کردن نیست: %w", err)
	}
	defer checkDB.Close()

	checkDB.SetMaxOpenConns(1)

	var integrity string
	if err := checkDB.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil {
		return fmt.Errorf("فایل دیتابیس خراب است یا فرمت SQLite ندارد: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(integrity), "ok") {
		return fmt.Errorf("بررسی سلامت دیتابیس ناموفق بود: %s", integrity)
	}

	requiredTables := []string{"products", "categories", "app_settings", "scoring_versions"}
	for _, table := range requiredTables {
		var count int
		if err := checkDB.QueryRowContext(
			ctx,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?;",
			table,
		).Scan(&count); err != nil || count == 0 {
			return fmt.Errorf("فایل انتخاب‌شده متعلق به MedMarket Intelligence نیست (جدول %q یافت نشد)", table)
		}
	}

	return nil
}

// ReplaceDatabaseFile فایل دیتابیس فعال را پس از اعتبارسنجی، به‌صورت ایمن با فایل بکاپ جایگزین و اتصال را مجدداً برقرار می‌کند.
func (d *Database) ReplaceDatabaseFile(ctx context.Context, sourcePath string) error {
	if err := ValidateSQLiteFile(ctx, sourcePath); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.db != nil {
		_ = d.db.Close()
		d.db = nil
	}

	// حذف فایل‌های کمکی WAL قبلی تا با دیتابیس بازیابی‌شده تداخل نکنند
	_ = os.Remove(d.filePath + "-wal")
	_ = os.Remove(d.filePath + "-shm")

	incomingPath := d.filePath + ".restore_incoming"
	if err := copyFileContents(sourcePath, incomingPath); err != nil {
		// تلاش برای بازگشایی دیتابیس قبلی جهت جلوگیری از قطع سرویس
		d.db, _ = openConfiguredSQLDB(d.filePath)
		return fmt.Errorf("خطا در کپی فایل بازیابی: %w", err)
	}

	rollbackPath := d.filePath + ".restore_prev"
	_ = os.Remove(rollbackPath)
	hadExisting := false
	if _, statErr := os.Stat(d.filePath); statErr == nil {
		if err := os.Rename(d.filePath, rollbackPath); err != nil {
			_ = os.Remove(incomingPath)
			d.db, _ = openConfiguredSQLDB(d.filePath)
			return fmt.Errorf("خطا در جابه‌جایی فایل دیتابیس فعلی: %w", err)
		}
		hadExisting = true
	}

	if err := os.Rename(incomingPath, d.filePath); err != nil {
		if hadExisting {
			_ = os.Rename(rollbackPath, d.filePath)
		}
		_ = os.Remove(incomingPath)
		d.db, _ = openConfiguredSQLDB(d.filePath)
		return fmt.Errorf("خطا در جایگزینی فایل دیتابیس: %w", err)
	}

	newDB, err := openConfiguredSQLDB(d.filePath)
	if err != nil {
		_ = os.Remove(d.filePath)
		if hadExisting {
			_ = os.Rename(rollbackPath, d.filePath)
		}
		d.db, _ = openConfiguredSQLDB(d.filePath)
		return fmt.Errorf("خطا در باز کردن دیتابیس بازیابی‌شده: %w", err)
	}

	d.db = newDB
	if err := d.migrateUpLocked(); err != nil {
		_ = d.db.Close()
		d.db = nil
		_ = os.Remove(d.filePath)
		if hadExisting {
			_ = os.Rename(rollbackPath, d.filePath)
		}
		d.db, _ = openConfiguredSQLDB(d.filePath)
		return fmt.Errorf("خطا در همگام‌سازی Migration روی دیتابیس بازیابی‌شده: %w", err)
	}

	if hadExisting {
		_ = os.Remove(rollbackPath)
	}
	return nil
}

// Status اطلاعات زنده و واقعی دیتابیس، نسخه مایگریشن و شمارنده رکوردها را برمی‌گرداند.
func (d *Database) Status(ctx context.Context) (DatabaseStatus, error) {
	status := DatabaseStatus{
		Driver:   "modernc.org/sqlite (Pure Go)",
		FilePath: d.filePath,
	}

	if d == nil {
		return status, fmt.Errorf("دیتابیس مقداردهی نشده است")
	}

	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.db == nil {
		return status, fmt.Errorf("دیتابیس متصل نیست")
	}

	if err := d.db.PingContext(ctx); err != nil {
		return status, fmt.Errorf("اتصال دیتابیس برقرار نیست: %w", err)
	}
	status.Connected = true

	if err := d.db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&status.JournalMode); err != nil {
		return status, fmt.Errorf("خطا در خواندن journal_mode: %w", err)
	}

	var fkInt int
	if err := d.db.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&fkInt); err != nil {
		return status, fmt.Errorf("خطا در خواندن وضعیت foreign_keys: %w", err)
	}
	status.ForeignKeysEnabled = fkInt == 1

	migrationMu.Lock()
	version, err := goose.GetDBVersion(d.db)
	migrationMu.Unlock()
	if err != nil {
		return status, fmt.Errorf("خطا در خواندن نسخه Migration: %w", err)
	}
	status.SchemaVersion = version

	_ = d.db.QueryRowContext(ctx, "SELECT version_tag FROM scoring_versions WHERE is_active = 1 LIMIT 1;").Scan(&status.ActiveScoringVersion)
	_ = d.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE is_merged = 0;").Scan(&status.TotalProducts)
	_ = d.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM categories;").Scan(&status.TotalCategories)
	_ = d.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM jobs;").Scan(&status.TotalJobs)
	_ = d.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM error_records WHERE status IN ('open', 'retrying');").Scan(&status.OpenErrors)

	return status, nil
}

func copyFileContents(srcPath string, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}

	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return err
	}
	return dst.Close()
}