package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/netproxy"
)

// ProxyRepository پیاده‌سازی SQLite برای ذخیره و بازیابی تنظیمات پروکسی شبکه.
type ProxyRepository struct {
	db *Database
}

// NewProxyRepository نمونه جدید مخزن پروکسی شبکه را می‌سازد.
func NewProxyRepository(db *Database) *ProxyRepository {
	return &ProxyRepository{db: db}
}

func (r *ProxyRepository) GetProxyConfig(ctx context.Context) (ops.ProxyConfig, error) {
	var (
		cfg        ops.ProxyConfig
		enabledInt int
	)

	err := r.db.DB().QueryRowContext(ctx, `
		SELECT enabled, protocol, host, port, username, password, COALESCE(updated_at, '')
		FROM network_proxy_settings
		WHERE id = 1;
	`).Scan(
		&enabledInt,
		&cfg.Protocol,
		&cfg.Host,
		&cfg.Port,
		&cfg.Username,
		&cfg.Password,
		&cfg.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return ops.DefaultProxyConfig(), nil
		}
		return ops.ProxyConfig{}, fmt.Errorf("خطا در خواندن تنظیمات پروکسی شبکه: %w", err)
	}

	cfg.Enabled = enabledInt == 1
	return cfg, nil
}

func (r *ProxyRepository) SaveProxyConfig(ctx context.Context, cfg ops.ProxyConfig) (ops.ProxyConfig, error) {
	valid, err := netproxy.ValidateConfig(cfg)
	if err != nil {
		return ops.ProxyConfig{}, err
	}

	enabledInt := 0
	if valid.Enabled {
		enabledInt = 1
	}
	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	_, err = r.db.DB().ExecContext(ctx, `
		INSERT INTO network_proxy_settings (
			id, enabled, protocol, host, port, username, password, updated_at
		) VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			enabled = excluded.enabled,
			protocol = excluded.protocol,
			host = excluded.host,
			port = excluded.port,
			username = excluded.username,
			password = excluded.password,
			updated_at = excluded.updated_at;
	`,
		enabledInt,
		strings.ToLower(strings.TrimSpace(valid.Protocol)),
		strings.TrimSpace(valid.Host),
		valid.Port,
		strings.TrimSpace(valid.Username),
		valid.Password,
		nowStr,
	)
	if err != nil {
		return ops.ProxyConfig{}, fmt.Errorf("خطا در ذخیره تنظیمات پروکسی شبکه: %w", err)
	}

	return r.GetProxyConfig(ctx)
}