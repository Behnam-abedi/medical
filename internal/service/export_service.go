package service

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/product"
)

// ExportColumnSpec مشخصات هر ستون قابل انتخاب برای خروجی Excel/CSV.
type ExportColumnSpec struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Group          string `json:"group"` // "base" | "analytics"
	DefaultChecked bool   `json:"defaultChecked"`
}

// ExportRequest درخواست خروجی گرفتن دقیقاً مطابق فیلترهای فعال کاربر.
type ExportRequest struct {
	Format       string                   `json:"format"`       // "xlsx" | "csv"
	Mode         string                   `json:"mode"`         // "combined" | "base_only" | "analytics_only" | "separate_sheets"
	Columns      []string                 `json:"columns"`      // کلیدهای ستون‌های انتخاب‌شده
	Query        product.ProductListQuery `json:"query"`        // دقیقاً فیلتر و مرتب‌سازی فعال جدول
	OutputPath   string                   `json:"outputPath"`   // مسیر فایل مقصد
	CalendarMode string                   `json:"calendarMode"` // "jalali" | "gregorian"
}

// ExportResult گزارش نهایی فایل خروجی ایجادشده.
type ExportResult struct {
	FilePath     string   `json:"filePath"`
	Format       string   `json:"format"`
	Mode         string   `json:"mode"`
	ExportedRows int      `json:"exportedRows"`
	ColumnCount  int      `json:"columnCount"`
	Sheets       []string `json:"sheets"`
	DurationMs   int64    `json:"durationMs"`
}

var allExportColumns = []ExportColumnSpec{
	{Key: "id", Label: "شناسه سیستم", Group: "base", DefaultChecked: true},
	{Key: "external_code", Label: "کد محصول", Group: "base", DefaultChecked: false},
	{Key: "name", Label: "نام محصول", Group: "base", DefaultChecked: true},
	{Key: "brand", Label: "برند", Group: "base", DefaultChecked: true},
	{Key: "category_name", Label: "دسته‌بندی", Group: "base", DefaultChecked: true},
	{Key: "sell_price", Label: "قیمت فروش (تومان)", Group: "base", DefaultChecked: true},
	{Key: "buy_price", Label: "قیمت خرید (تومان)", Group: "base", DefaultChecked: false},
	{Key: "stock_status", Label: "وضعیت موجودی", Group: "base", DefaultChecked: true},
	{Key: "source_site", Label: "سایت منبع", Group: "base", DefaultChecked: true},
	{Key: "source_url", Label: "لینک محصول", Group: "base", DefaultChecked: false},
	{Key: "sources_count", Label: "تعداد منابع", Group: "base", DefaultChecked: false},
	{Key: "processing_status", Label: "وضعیت پردازش", Group: "base", DefaultChecked: true},
	{Key: "description", Label: "توضیحات", Group: "base", DefaultChecked: false},
	{Key: "first_imported_at", Label: "تاریخ ورود به سیستم", Group: "base", DefaultChecked: false},
	{Key: "last_processed_at", Label: "آخرین پردازش", Group: "base", DefaultChecked: false},
	{Key: "demand_score", Label: "امتیاز تقاضا (Demand Score)", Group: "analytics", DefaultChecked: true},
	{Key: "business_opportunity_score", Label: "امتیاز فرصت تجاری", Group: "analytics", DefaultChecked: true},
	{Key: "data_confidence_score", Label: "اطمینان داده (Confidence)", Group: "analytics", DefaultChecked: true},
	{Key: "avg_monthly_searches", Label: "میانگین جستجوی ماهانه", Group: "analytics", DefaultChecked: true},
	{Key: "qoq_growth_pct", Label: "رشد سه‌ماهه (%)", Group: "analytics", DefaultChecked: true},
	{Key: "yoy_growth_pct", Label: "رشد سالانه YoY (%)", Group: "analytics", DefaultChecked: true},
	{Key: "trend_direction", Label: "جهت روند", Group: "analytics", DefaultChecked: true},
	{Key: "seasonality_status", Label: "وضعیت فصلی بودن", Group: "analytics", DefaultChecked: false},
	{Key: "peak_month", Label: "ماه اوج تقاضا", Group: "analytics", DefaultChecked: false},
	{Key: "competition", Label: "رقابت تبلیغاتی", Group: "analytics", DefaultChecked: true},
	{Key: "scoring_version", Label: "نسخه الگوریتم امتیازدهی", Group: "analytics", DefaultChecked: false},
}

// ExportService موتور تولید فایل‌های Excel و CSV از لیست محصولات فیلترشده است.
type ExportService struct {
	repo       product.Repository
	exportsDir string
}

// NewExportService نمونه جدید سرویس خروجی را می‌سازد.
func NewExportService(repo product.Repository, exportsDir string) *ExportService {
	return &ExportService{
		repo:       repo,
		exportsDir: exportsDir,
	}
}

// AvailableColumns فهرست کامل ستون‌های قابل انتخاب (پایه و تحلیلی) را برمی‌گرداند.
func (s *ExportService) AvailableColumns() []ExportColumnSpec {
	out := make([]ExportColumnSpec, len(allExportColumns))
	copy(out, allExportColumns)
	return out
}

// ExportProducts دقیقاً لیست محصولات مطابق فیلتر فعال را در قالب Excel یا CSV ذخیره می‌کند.
func (s *ExportService) ExportProducts(ctx context.Context, req ExportRequest) (ExportResult, error) {
	started := time.Now()

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "xlsx" && format != "csv" {
		return ExportResult{}, fmt.Errorf("فرمت خروجی %q پشتیبانی نمی‌شود (فقط xlsx و csv)", req.Format)
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "combined"
	}
	if mode == "separate_sheets" && format != "xlsx" {
		mode = "combined"
	}

	selectedCols := resolveExportColumns(req.Columns, mode)
	if len(selectedCols) == 0 {
		return ExportResult{}, fmt.Errorf("حداقل یک ستون باید برای خروجی انتخاب شود")
	}

	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		ts := time.Now().Format("20060102_150405")
		outputPath = filepath.Join(s.exportsDir, fmt.Sprintf("medmarket_export_%s.%s", ts, format))
	}
	if !strings.HasSuffix(strings.ToLower(outputPath), "."+format) {
		outputPath += "." + format
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o750); err != nil {
		return ExportResult{}, fmt.Errorf("خطا در ایجاد پوشه خروجی: %w", err)
	}

	rows, err := s.repo.ListForExport(ctx, req.Query)
	if err != nil {
		return ExportResult{}, err
	}

	sheets := make([]string, 0, 2)
	switch format {
	case "csv":
		if err := writeCSVExport(outputPath, rows, selectedCols, req.CalendarMode); err != nil {
			return ExportResult{}, err
		}
	case "xlsx":
		writtenSheets, err := writeExcelExport(outputPath, rows, selectedCols, mode, req.CalendarMode)
		if err != nil {
			return ExportResult{}, err
		}
		sheets = writtenSheets
	}

	return ExportResult{
		FilePath:     outputPath,
		Format:       format,
		Mode:         mode,
		ExportedRows: len(rows),
		ColumnCount:  len(selectedCols),
		Sheets:       sheets,
		DurationMs:   time.Since(started).Milliseconds(),
	}, nil
}

func resolveExportColumns(requested []string, mode string) []ExportColumnSpec {
	byKey := make(map[string]ExportColumnSpec, len(allExportColumns))
	for _, spec := range allExportColumns {
		byKey[spec.Key] = spec
	}

	picked := make([]ExportColumnSpec, 0, len(allExportColumns))
	seen := make(map[string]struct{}, len(allExportColumns))

	if len(requested) > 0 {
		for _, key := range requested {
			spec, ok := byKey[key]
			if !ok {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			if mode == "base_only" && spec.Group != "base" {
				continue
			}
			if mode == "analytics_only" && spec.Group != "analytics" && spec.Key != "id" && spec.Key != "name" {
				continue
			}
			seen[key] = struct{}{}
			picked = append(picked, spec)
		}
	}

	if len(picked) == 0 {
		for _, spec := range allExportColumns {
			switch mode {
			case "base_only":
				if spec.Group == "base" && spec.DefaultChecked {
					picked = append(picked, spec)
				}
			case "analytics_only":
				if (spec.Group == "analytics" && spec.DefaultChecked) || spec.Key == "id" || spec.Key == "name" {
					picked = append(picked, spec)
				}
			default:
				if spec.DefaultChecked {
					picked = append(picked, spec)
				}
			}
		}
	}

	return picked
}

func writeCSVExport(outputPath string, rows []product.ExportRow, cols []ExportColumnSpec, calendarMode string) error {
	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("خطا در ساخت فایل CSV خروجی: %w", err)
	}
	defer f.Close()

	// درج UTF-8 BOM جهت نمایش بی‌نقص حروف فارسی هنگام باز کردن مستقیم در Excel ویندوز
	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return fmt.Errorf("خطا در نوشتن سرآیند UTF-8 BOM: %w", err)
	}

	writer := csv.NewWriter(f)
	headers := make([]string, len(cols))
	for i, c := range cols {
		headers[i] = c.Label
	}
	if err := writer.Write(headers); err != nil {
		return fmt.Errorf("خطا در نوشتن سرستون‌های CSV: %w", err)
	}

	record := make([]string, len(cols))
	for _, row := range rows {
		for i, col := range cols {
			record[i] = formatCellForCSV(row, col.Key, calendarMode)
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("خطا در نوشتن ردیف CSV: %w", err)
		}
	}

	writer.Flush()
	return writer.Error()
}

func writeExcelExport(outputPath string, rows []product.ExportRow, cols []ExportColumnSpec, mode string, calendarMode string) ([]string, error) {
	f := excelize.NewFile()
	defer f.Close()

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#0F766E"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "right",
			Vertical:   "center",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("خطا در ایجاد استایل سرستون اکسل: %w", err)
	}

	writtenSheets := make([]string, 0, 2)

	writeSheet := func(sheetName string, sheetCols []ExportColumnSpec) error {
		idx, sheetErr := f.NewSheet(sheetName)
		if sheetErr != nil {
			return sheetErr
		}
		if len(writtenSheets) == 0 {
			f.SetActiveSheet(idx)
		}

		rtl := true
		_ = f.SetSheetView(sheetName, 0, &excelize.ViewOptions{RightToLeft: &rtl})

		sw, swErr := f.NewStreamWriter(sheetName)
		if swErr != nil {
			return swErr
		}

		headerCells := make([]any, len(sheetCols))
		for i, c := range sheetCols {
			headerCells[i] = excelize.Cell{StyleID: headerStyle, Value: c.Label}
		}
		if err := sw.SetRow("A1", headerCells); err != nil {
			return err
		}

		rowCells := make([]any, len(sheetCols))
		for rIdx, row := range rows {
			for cIdx, col := range sheetCols {
				rowCells[cIdx] = formatCellForExcel(row, col.Key, calendarMode)
			}
			cellAddr, addrErr := excelize.CoordinatesToCellName(1, rIdx+2)
			if addrErr != nil {
				return addrErr
			}
			if err := sw.SetRow(cellAddr, rowCells); err != nil {
				return err
			}
		}

		if err := sw.Flush(); err != nil {
			return err
		}

		writtenSheets = append(writtenSheets, sheetName)
		return nil
	}

	if mode == "separate_sheets" {
		baseCols := make([]ExportColumnSpec, 0, len(cols))
		analyticsCols := make([]ExportColumnSpec, 0, len(cols)+2)
		hasIDInAnalytics := false
		hasNameInAnalytics := false

		for _, c := range cols {
			if c.Group == "base" {
				baseCols = append(baseCols, c)
			} else {
				analyticsCols = append(analyticsCols, c)
			}
		}

		for _, c := range analyticsCols {
			if c.Key == "id" {
				hasIDInAnalytics = true
			}
			if c.Key == "name" {
				hasNameInAnalytics = true
			}
		}

		// در شیت تحلیلی همیشه شناسه و نام محصول به‌عنوان مرجع ردیف‌ها قرار می‌گیرند
		prefix := make([]ExportColumnSpec, 0, 2)
		if !hasIDInAnalytics {
			prefix = append(prefix, allExportColumns[0])
		}
		if !hasNameInAnalytics {
			prefix = append(prefix, allExportColumns[2])
		}
		analyticsCols = append(prefix, analyticsCols...)

		if len(baseCols) > 0 {
			if err := writeSheet("اطلاعات پایه", baseCols); err != nil {
				return nil, err
			}
		}
		if len(analyticsCols) > len(prefix) {
			if err := writeSheet("اطلاعات تحلیلی", analyticsCols); err != nil {
				return nil, err
			}
		}
		if len(writtenSheets) == 0 {
			if err := writeSheet("محصولات", cols); err != nil {
				return nil, err
			}
		}
	} else {
		sheetTitle := "محصولات فیلترشده"
		if mode == "base_only" {
			sheetTitle = "اطلاعات پایه محصولات"
		} else if mode == "analytics_only" {
			sheetTitle = "اطلاعات تحلیلی محصولات"
		}
		if err := writeSheet(sheetTitle, cols); err != nil {
			return nil, err
		}
	}

	_ = f.DeleteSheet("Sheet1")

	if err := f.SaveAs(outputPath); err != nil {
		return nil, fmt.Errorf("خطا در ذخیره فایل Excel خروجی: %w", err)
	}

	return writtenSheets, nil
}

func formatCellForExcel(row product.ExportRow, key string, calendarMode string) any {
	switch key {
	case "id":
		return row.ID
	case "external_code":
		return sanitizeFormulaText(row.ExternalCode)
	case "name":
		return sanitizeFormulaText(row.Name)
	case "brand":
		return sanitizeFormulaText(row.Brand)
	case "category_name":
		return sanitizeFormulaText(row.CategoryName)
	case "description":
		return sanitizeFormulaText(row.Description)
	case "buy_price":
		if row.BuyPrice == nil {
			return nil
		}
		return *row.BuyPrice
	case "sell_price":
		if row.SellPrice == nil {
			return nil
		}
		return *row.SellPrice
	case "stock_status":
		return translateStockStatus(row.StockStatus)
	case "source_site":
		return sanitizeFormulaText(row.SourceSite)
	case "source_url":
		return sanitizeFormulaText(row.SourceURL)
	case "sources_count":
		return row.SourcesCount
	case "processing_status":
		return translateProcessingStatus(row.ProcessingStatus)
	case "first_imported_at":
		return FormatDateTimeForCalendar(row.FirstImportedAt, calendarMode)
	case "last_processed_at":
		return FormatDateTimeForCalendar(row.LastProcessedAt, calendarMode)
	case "demand_score":
		if row.DemandScore == nil {
			return nil
		}
		return *row.DemandScore
	case "business_opportunity_score":
		if row.BusinessOpportunityScore == nil {
			return nil
		}
		return *row.BusinessOpportunityScore
	case "data_confidence_score":
		if row.DataConfidenceScore == nil {
			return nil
		}
		return *row.DataConfidenceScore
	case "avg_monthly_searches":
		if row.AvgMonthlySearches == nil {
			return nil
		}
		return *row.AvgMonthlySearches
	case "qoq_growth_pct":
		if row.QoQGrowthPct == nil {
			return nil
		}
		return *row.QoQGrowthPct
	case "yoy_growth_pct":
		if row.YoYGrowthPct == nil {
			return nil
		}
		return *row.YoYGrowthPct
	case "trend_direction":
		return translateTrendDirection(row.TrendDirection)
	case "seasonality_status":
		return row.SeasonalityStatus
	case "peak_month":
		return FormatYearMonthForCalendar(row.PeakMonth, calendarMode)
	case "competition":
		return translateCompetition(row.Competition)
	case "scoring_version":
		return row.ScoringVersion
	default:
		return nil
	}
}

func formatCellForCSV(row product.ExportRow, key string, calendarMode string) string {
	val := formatCellForExcel(row, key, calendarMode)
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', 2, 64)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// sanitizeFormulaText از تزریق فرمول مخرب (CSV/Excel Formula Injection) در فیلدهای متنی جلوگیری می‌کند.
func sanitizeFormulaText(raw string) string {
	if raw == "" {
		return ""
	}
	switch raw[0] {
	case '=', '+', '-', '@':
		return "'" + raw
	default:
		return raw
	}
}

func translateStockStatus(status string) string {
	switch status {
	case "in_stock":
		return "موجود"
	case "out_of_stock":
		return "ناموجود"
	case "call_for_price":
		return "تماس بگیرید"
	case "unknown", "":
		return "نامشخص"
	default:
		return status
	}
}

func translateProcessingStatus(status string) string {
	switch status {
	case "pending":
		return "پردازش‌نشده"
	case "running":
		return "در حال پردازش"
	case "completed":
		return "تکمیل‌شده"
	case "partially_completed":
		return "تکمیل ناقص"
	case "failed":
		return "خطا"
	case "paused":
		return "متوقف‌شده"
	case "cancelled":
		return "لغوشده"
	case "retry_scheduled":
		return "در صف تلاش مجدد"
	default:
		return status
	}
}

func translateTrendDirection(trend string) string {
	switch trend {
	case "rising":
		return "صعودی"
	case "falling":
		return "نزولی"
	case "stable":
		return "پایدار"
	case "insufficient_data", "":
		return "داده ناکافی"
	default:
		return trend
	}
}

func translateCompetition(comp string) string {
	switch strings.ToLower(comp) {
	case "low":
		return "پایین"
	case "medium":
		return "متوسط"
	case "high":
		return "بالا"
	default:
		return ""
	}
}