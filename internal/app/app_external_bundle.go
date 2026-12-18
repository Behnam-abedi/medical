package app

import (
	"fmt"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/service"
)

// SelectExternalBundleFile پنجره انتخاب فایل CSV/Excel برای یکی از ۴ فایل بسته خروجی نرم‌افزار کلیدواژه را باز می‌کند.
func (a *App) SelectExternalBundleFile(slot string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	title := "انتخاب فایل بسته خروجی (CSV یا Excel)"
	switch strings.ToLower(strings.TrimSpace(slot)) {
	case "products":
		title = "انتخاب فایل ۱: خروجی کامل محصولات (Products)"
	case "product_keywords":
		title = "انتخاب فایل ۲: جدول رابط محصول ↔ کلمه (Product Keywords)"
	case "central_keywords":
		title = "انتخاب فایل ۳: بانک مرکزی کلمات یکتا (Central Keywords)"
	case "monthly_metrics":
		title = "انتخاب فایل ۴: سری زمانی ماهانه ۱۲/۲۴ ماهه (Monthly Metrics)"
	}

	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: title,
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "فایل‌های CSV و Excel (*.csv;*.xlsx)", Pattern: "*.csv;*.xlsx"},
		},
	})
}

// CheckExternalBundleFile نوع و تعداد ردیف فایل انتخاب‌شده را بررسی می‌کند.
func (a *App) CheckExternalBundleFile(filePath string) (service.ExternalBundleFileCheck, error) {
	return a.externalBundleImportSvc.CheckExternalBundleFile(filePath)
}

// ImportExternalBundle بسته ۴ فایلی (Products، Product Keywords، Central Keywords، Monthly Metrics) را به‌صورت دقیق و یکپارچه وارد می‌کند.
func (a *App) ImportExternalBundle(req service.ExternalBundleImportRequest) (service.ExternalBundleImportResult, error) {
	return a.externalBundleImportSvc.ImportBundle(a.runtimeCtx(), req)
}
