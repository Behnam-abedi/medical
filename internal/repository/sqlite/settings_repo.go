package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"medmarket-intelligence/internal/domain/ops"
)

// SettingsRepository پیاده‌سازی SQLite برای تنظیمات غیرحساس پردازش.
type SettingsRepository struct {
	db *Database
}

// NewSettingsRepository نمونه جدید مخزن تنظیمات را می‌سازد.
func NewSettingsRepository(db *Database) *SettingsRepository {
	return &SettingsRepository{db: db}
}

// GetProcessingSettings تنظیمات فعلی Worker Pool، Timeout، Retry و Rate Limit را می‌خواند.
func (r *SettingsRepository) GetProcessingSettings(ctx context.Context) (ops.ProcessingSettings, error) {
	cfg := ops.ProcessingSettings{
		WorkerCount:       4,
		RequestTimeoutSec: 30,
		MaxRetries:        3,
		RateLimitPerSec:   20,
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT key, value FROM app_settings
		WHERE key IN ('worker_count', 'request_timeout_sec', 'max_retries', 'rate_limit_per_sec');
	`)
	if err != nil {
		return cfg, fmt.Errorf("خطا در خواندن تنظیمات پردازش: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return cfg, err
		}
		switch k {
		case "worker_count":
			if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 32 {
				cfg.WorkerCount = n
			}
		case "request_timeout_sec":
			if n, err := strconv.Atoi(v); err == nil && n >= 5 && n <= 300 {
				cfg.RequestTimeoutSec = n
			}
		case "max_retries":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 10 {
				cfg.MaxRetries = n
			}
		case "rate_limit_per_sec":
			if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
				cfg.RateLimitPerSec = f
			}
		}
	}

	return cfg, rows.Err()
}

// SaveProcessingSettings تنظیمات پردازش موازی را پس از اعتبارسنجی ذخیره می‌کند.
func (r *SettingsRepository) SaveProcessingSettings(ctx context.Context, cfg ops.ProcessingSettings) error {
	if cfg.WorkerCount < 1 || cfg.WorkerCount > 32 {
		return fmt.Errorf("تعداد Workerها باید بین ۱ تا ۳۲ باشد")
	}
	if cfg.RequestTimeoutSec < 5 || cfg.RequestTimeoutSec > 300 {
		return fmt.Errorf("زمان انتظار درخواست باید بین ۵ تا ۳۰۰ ثانیه باشد")
	}
	if cfg.MaxRetries < 0 || cfg.MaxRetries > 10 {
		return fmt.Errorf("تعداد تلاش مجدد باید بین ۰ تا ۱۰ باشد")
	}
	if cfg.RateLimitPerSec < 0 || cfg.RateLimitPerSec > 1000 {
		return fmt.Errorf("محدودیت نرخ درخواست باید بین ۰ تا ۱۰۰۰ درخواست بر ثانیه باشد")
	}

	pairs := map[string]string{
		"worker_count":        strconv.Itoa(cfg.WorkerCount),
		"request_timeout_sec": strconv.Itoa(cfg.RequestTimeoutSec),
		"max_retries":         strconv.Itoa(cfg.MaxRetries),
		"rate_limit_per_sec":  strconv.FormatFloat(cfg.RateLimitPerSec, 'f', 2, 64),
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO app_settings (key, value, category, updated_at)
			VALUES (?, ?, 'processing', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
			ON CONFLICT(key) DO UPDATE SET
				value = excluded.value,
				updated_at = excluded.updated_at
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for k, v := range pairs {
			if _, execErr := stmt.ExecContext(ctx, k, v); execErr != nil {
				return execErr
			}
		}
		return nil
	})
}