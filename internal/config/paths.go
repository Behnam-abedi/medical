package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AppPaths مسیرهای استاندارد و مستقل از سیستم‌عامل برنامه را نگهداری می‌کند.
type AppPaths struct {
	RootDir    string `json:"rootDir"`
	DataDir    string `json:"dataDir"`
	LogsDir    string `json:"logsDir"`
	BackupsDir string `json:"backupsDir"`
	ExportsDir string `json:"exportsDir"`
	TempDir    string `json:"tempDir"`
}

// ResolvePaths مسیر استاندارد داده‌های برنامه را در سیستم‌عامل فعلی (Windows/Linux/macOS) تعیین و ایجاد می‌کند.
func ResolvePaths(appName string) (AppPaths, error) {
	trimmed := strings.TrimSpace(appName)
	if trimmed == "" {
		return AppPaths{}, fmt.Errorf("نام برنامه برای ساخت مسیرها نمی‌تواند خالی باشد")
	}

	baseDir, err := os.UserConfigDir()
	if err != nil {
		return AppPaths{}, fmt.Errorf("خطا در دریافت مسیر تنظیمات کاربر از سیستم‌عامل: %w", err)
	}

	return ResolvePathsFromBase(baseDir, trimmed)
}

// ResolvePathsFromBase مسیرهای برنامه را درون یک مسیر پایه مشخص می‌سازد (مناسب برای تست و اجرای ایزوله).
func ResolvePathsFromBase(baseDir string, appName string) (AppPaths, error) {
	if strings.TrimSpace(baseDir) == "" {
		return AppPaths{}, fmt.Errorf("مسیر پایه نمی‌تواند خالی باشد")
	}
	if strings.TrimSpace(appName) == "" {
		return AppPaths{}, fmt.Errorf("نام برنامه نمی‌تواند خالی باشد")
	}

	rootDir := filepath.Join(baseDir, appName)
	paths := AppPaths{
		RootDir:    rootDir,
		DataDir:    filepath.Join(rootDir, "data"),
		LogsDir:    filepath.Join(rootDir, "logs"),
		BackupsDir: filepath.Join(rootDir, "backups"),
		ExportsDir: filepath.Join(rootDir, "exports"),
		TempDir:    filepath.Join(rootDir, "temp"),
	}

	dirs := []string{
		paths.RootDir,
		paths.DataDir,
		paths.LogsDir,
		paths.BackupsDir,
		paths.ExportsDir,
		paths.TempDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return AppPaths{}, fmt.Errorf("خطا در ایجاد پوشه %s: %w", dir, err)
		}
	}

	return paths, nil
}