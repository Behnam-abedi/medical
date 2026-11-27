package app

import (
	"fmt"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	domainreport "medmarket-intelligence/internal/domain/report"
)

func (a *App) GenerateMonthlyReport(req domainreport.GenerateMonthlyReportRequest) (domainreport.MonthlyReportRecord, error) {
	return a.reportService.GenerateMonthlyReport(a.runtimeCtx(), req)
}

func (a *App) ListMonthlyReports(limit int) ([]domainreport.MonthlyReportSummary, error) {
	return a.reportService.ListReports(a.runtimeCtx(), limit)
}

func (a *App) GetMonthlyReport(reportID int64) (*domainreport.MonthlyReportRecord, error) {
	return a.reportService.GetReport(a.runtimeCtx(), reportID)
}

func (a *App) DeleteMonthlyReport(reportID int64) error {
	return a.reportService.DeleteReport(a.runtimeCtx(), reportID)
}

func (a *App) SelectReportExportPath(format string, reportMonth string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	ext := strings.ToLower(strings.TrimSpace(format))
	if ext != "html" {
		ext = "xlsx"
	}

	monthPart := strings.TrimSpace(reportMonth)
	if monthPart == "" {
		monthPart = time.Now().Format("2006-01")
	}
	ts := time.Now().Format("20060102_150405")
	defaultFile := fmt.Sprintf("medmarket_monthly_report_%s_%s.%s", monthPart, ts, ext)

	title := "ذخیره خروجی Excel گزارش ماهانه"
	filter := wailsruntime.FileFilter{DisplayName: "فایل Excel چندشیتی (*.xlsx)", Pattern: "*.xlsx"}
	if ext == "html" {
		title = "ذخیره گزارش چاپی/PDF (HTML آفلاین)"
		filter = wailsruntime.FileFilter{DisplayName: "فایل گزارش چاپی HTML (*.html)", Pattern: "*.html"}
	}

	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            title,
		DefaultDirectory: a.paths.ExportsDir,
		DefaultFilename:  defaultFile,
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) ExportMonthlyReport(req domainreport.ExportReportRequest) (domainreport.ExportReportResult, error) {
	return a.reportService.ExportReport(a.runtimeCtx(), req)
}