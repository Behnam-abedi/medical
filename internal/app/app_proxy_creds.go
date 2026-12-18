package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/security"
)

// CredentialsExportEnvelope ساختار فایل JSON اختصاصی برای بکاپ‌گیری و انتقال کلیدهای حساب‌ها به درخواست صریح کاربر.
type CredentialsExportEnvelope struct {
	FormatVersion string            `json:"formatVersion"`
	ExportedAt    string            `json:"exportedAt"`
	Warning       string            `json:"warning"`
	Credentials   map[string]string `json:"credentials"`
}

// CredentialsTransferResult گزارش تعداد کلیدهای صادرشده یا واردشده (بدون هیچ مقدار حساس).
type CredentialsTransferResult struct {
	FilePath     string `json:"filePath"`
	Count        int    `json:"count"`
	SkippedCount int    `json:"skippedCount"`
	Message      string `json:"message"`
}

// --- مدیریت پروکسی شبکه (HTTP / SOCKS5 برای عبور از VPN سیستم) ---

func (a *App) GetProxySettings() (ops.ProxyConfig, error) {
	if a.proxyRepo == nil {
		return ops.DefaultProxyConfig(), nil
	}
	return a.proxyRepo.GetProxyConfig(a.runtimeCtx())
}

func (a *App) SaveProxySettings(cfg ops.ProxyConfig) (ops.ProxyConfig, error) {
	saved, err := a.proxyRepo.SaveProxyConfig(a.runtimeCtx(), cfg)
	if err != nil {
		return ops.ProxyConfig{}, err
	}
	if a.proxyManager != nil {
		if applyErr := a.proxyManager.Apply(saved); applyErr != nil {
			return ops.ProxyConfig{}, applyErr
		}
	}
	if a.logger != nil {
		statusText := "خاموش (اتصال مستقیم)"
		if saved.Enabled {
			statusText = fmt.Sprintf("روشن (%s://%s:%d)", saved.Protocol, saved.Host, saved.Port)
		}
		a.logger.Info(a.runtimeCtx(), "network_proxy", "تنظیمات پروکسی شبکه بروزرسانی شد: "+statusText, map[string]any{
			"enabled":  saved.Enabled,
			"protocol": saved.Protocol,
			"host":     saved.Host,
			"port":     saved.Port,
		})
	}
	return saved, nil
}

func (a *App) TestProxyConnection(targetURL string) ops.ProxyTestResult {
	if a.proxyManager == nil {
		return ops.ProxyTestResult{
			Success: false,
			Message: "مدیر پروکسی مقداردهی نشده است.",
		}
	}
	res := a.proxyManager.TestConnection(a.runtimeCtx(), targetURL)
	if a.logger != nil {
		a.logger.Info(a.runtimeCtx(), "network_proxy", res.Message, map[string]any{
			"success":    res.Success,
			"routeMode":  res.RouteMode,
			"statusCode": res.StatusCode,
			"latencyMs":  res.LatencyMs,
		})
	}
	return res
}

// --- مشاهده، خروجی و ورود کلیدهای حساب‌ها در مخزن امن ---

func (a *App) GetCredentialValue(key string) (string, error) {
	cleanedKey := strings.TrimSpace(key)
	if !security.IsAllowedCredentialKey(cleanedKey) {
		return "", fmt.Errorf("شناسه کلید %q در فهرست کلیدهای مجاز سامانه نیست", cleanedKey)
	}
	if a.secretStore == nil {
		return "", errors.New("مخزن امن کلیدها مقداردهی نشده است")
	}
	val, err := a.secretStore.Get(cleanedKey)
	if err != nil {
		if errors.Is(err, security.ErrSecretNotFound) {
			return "", nil
		}
		return "", err
	}
	return val, nil
}

func (a *App) SelectCredentialsExportPath() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}
	ts := time.Now().Format("20060102_150405")
	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "ذخیره فایل خروجی کلیدهای اتصال حساب‌ها",
		DefaultDirectory: a.paths.BackupsDir,
		DefaultFilename:  fmt.Sprintf("medmarket_credentials_%s.json", ts),
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "فایل کلیدها JSON (*.json)", Pattern: "*.json"},
		},
	})
}

func (a *App) SelectCredentialsImportPath() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}
	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "انتخاب فایل JSON کلیدهای اتصال حساب‌ها برای ورود",
		DefaultDirectory: a.paths.BackupsDir,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "فایل کلیدها JSON (*.json)", Pattern: "*.json"},
		},
	})
}

func (a *App) ExportCredentialsFile(outputPath string) (CredentialsTransferResult, error) {
	if a.secretStore == nil {
		return CredentialsTransferResult{}, errors.New("مخزن امن کلیدها مقداردهی نشده است")
	}
	outPath := strings.TrimSpace(outputPath)
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		outPath = filepath.Join(a.paths.BackupsDir, fmt.Sprintf("medmarket_credentials_%s.json", ts))
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return CredentialsTransferResult{}, fmt.Errorf("خطا در ایجاد پوشه مقصد: %w", err)
	}

	credsMap := make(map[string]string)
	for _, spec := range security.ListAllowedCredentialSpecs() {
		if val, err := a.secretStore.Get(spec.Key); err == nil && strings.TrimSpace(val) != "" {
			credsMap[spec.Key] = strings.TrimSpace(val)
		}
	}

	env := CredentialsExportEnvelope{
		FormatVersion: "1.0",
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		Warning:       "این فایل حاوی کلیدهای اتصال حساب‌های شماست؛ آن را در محل امن نگهداری کرده و در اختیار افراد غیرمجاز قرار ندهید.",
		Credentials:   credsMap,
	}

	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return CredentialsTransferResult{}, fmt.Errorf("خطا در ساخت JSON خروجی کلیدها: %w", err)
	}
	if err := os.WriteFile(outPath, raw, 0o600); err != nil {
		return CredentialsTransferResult{}, fmt.Errorf("خطا در ذخیره فایل کلیدها: %w", err)
	}

	if a.logger != nil {
		a.logger.Warn(a.runtimeCtx(), "security_vault", fmt.Sprintf("خروجی دستی %d کلید امنیتی به درخواست کاربر ذخیره شد.", len(credsMap)), map[string]any{
			"exportedKeysCount": len(credsMap),
		})
	}

	return CredentialsTransferResult{
		FilePath: outPath,
		Count:    len(credsMap),
		Message:  fmt.Sprintf("%d کلید ذخیره‌شده با موفقیت در فایل خروجی ذخیره شد.", len(credsMap)),
	}, nil
}

func (a *App) ImportCredentialsFile(sourcePath string) (CredentialsTransferResult, error) {
	if a.secretStore == nil {
		return CredentialsTransferResult{}, errors.New("مخزن امن کلیدها مقداردهی نشده است")
	}
	src := strings.TrimSpace(sourcePath)
	if src == "" {
		return CredentialsTransferResult{}, errors.New("مسیر فایل کلیدها مشخص نشده است")
	}

	raw, err := os.ReadFile(src)
	if err != nil {
		return CredentialsTransferResult{}, fmt.Errorf("خطا در خواندن فایل کلیدها: %w", err)
	}

	var env CredentialsExportEnvelope
	var flat map[string]string
	credsMap := make(map[string]string)

	if err := json.Unmarshal(raw, &env); err == nil && len(env.Credentials) > 0 {
		credsMap = env.Credentials
	} else if err2 := json.Unmarshal(raw, &flat); err2 == nil && len(flat) > 0 {
		credsMap = flat
	} else {
		return CredentialsTransferResult{}, errors.New("فایل انتخاب‌شده ساختار JSON معتبر کلیدها را ندارد یا خالی است")
	}

	imported := 0
	skipped := 0
	for k, v := range credsMap {
		ck := strings.TrimSpace(k)
		cv := strings.TrimSpace(v)
		if !security.IsAllowedCredentialKey(ck) || cv == "" {
			skipped++
			continue
		}
		if err := a.secretStore.Set(ck, cv); err != nil {
			return CredentialsTransferResult{}, fmt.Errorf("خطا در ذخیره کلید %q: %w", ck, err)
		}
		imported++
	}

	if a.logger != nil {
		a.logger.Info(a.runtimeCtx(), "security_vault", fmt.Sprintf("%d کلید امنیتی از فایل در مخزن امن وارد شد (%d مورد نامعتبر/خالی رد شد).", imported, skipped), map[string]any{
			"importedKeysCount": imported,
			"skippedCount":      skipped,
		})
	}

	return CredentialsTransferResult{
		FilePath:     src,
		Count:        imported,
		SkippedCount: skipped,
		Message:      fmt.Sprintf("%d کلید با موفقیت در مخزن امن ذخیره شد.", imported),
	}, nil
}