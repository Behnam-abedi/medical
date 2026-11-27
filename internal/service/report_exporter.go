package service

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	domainreport "medmarket-intelligence/internal/domain/report"
)

func exportReportToExcel(rec domainreport.MonthlyReportRecord, outputPath string) (domainreport.ExportReportResult, error) {
	started := time.Now()
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("خطا در ایجاد پوشه خروجی: %w", err)
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#0F766E"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})

	// شیت ۱: خلاصه مدیریتی
	const sheetSummary = "خلاصه مدیریتی"
	_ = f.SetSheetName("Sheet1", sheetSummary)
	_ = f.SetSheetView(sheetSummary, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})

	summaryRows := [][]any{
		{"شاخص", "مقدار"},
		{"عنوان گزارش", rec.Title},
		{"دوره گزارش", rec.ReportMonth},
		{"تاریخ تولید (UTC)", rec.GeneratedAt},
		{"نسخه الگوریتم امتیازدهی", rec.ScoringVersionTag},
		{"حداقل آستانه اطمینان داده (٪)", rec.MinConfidence},
		{"کل محصولات فعال کاتالوگ", rec.KPIs.TotalActiveProducts},
		{"محصولات امتیازدار معتبر", rec.KPIs.ScoredProductsCount},
		{"محصولات فاقد امتیاز / داده ناکافی", rec.KPIs.UnscoredProductsCount},
		{"محصولات صعودی", rec.KPIs.RisingCount},
		{"محصولات پایدار", rec.KPIs.StableCount},
		{"محصولات نزولی", rec.KPIs.FallingCount},
		{"محصولات فصلی", rec.KPIs.SeasonalCount},
		{"محصولات اولویت بالای سرمایه‌گذاری", rec.KPIs.HighPriorityCount},
		{"میانگین Demand Score", optFloatExcel(rec.KPIs.AvgDemandScore)},
		{"میانگین Business Opportunity Score", optFloatExcel(rec.KPIs.AvgBusinessOpportunityScore)},
		{"تعداد فرصت‌های جدید شناسایی‌شده", rec.KPIs.TotalOpportunities},
		{"تعداد خطاهای باز سیستم", rec.KPIs.OpenErrorsCount},
		{"تحلیل‌های AI ماه جاری", rec.KPIs.MonthAIAnalysesCount},
		{"هزینه AI ماه جاری (USD)", rec.KPIs.MonthAICostUSD},
		{"وضعیت مقایسه با دوره قبل", rec.Comparison.Note},
		{"یادداشت مدیریتی", rec.Notes},
	}
	writeExcelRows(f, sheetSummary, summaryRows, headerStyle)
	_ = f.SetColWidth(sheetSummary, "A", "A", 36)
	_ = f.SetColWidth(sheetSummary, "B", "B", 55)

	// شیت ۲: برترین محصولات
	const sheetTop = "برترین محصولات"
	_, _ = f.NewSheet(sheetTop)
	_ = f.SetSheetView(sheetTop, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	topRows := [][]any{
		{"رتبه", "شناسه", "نام محصول", "برند", "دسته‌بندی", "فرصت تجاری", "Demand Score", "اطمینان ٪", "جستجوی ماهانه", "رشد QoQ ٪", "حاشیه سود ٪", "رقابت", "موجودی"},
	}
	for _, it := range rec.TopProducts {
		topRows = append(topRows, []any{
			it.Rank,
			it.ProductID,
			it.ProductName,
			it.Brand,
			it.CategoryName,
			optFloatExcel(it.BusinessOpportunityScore),
			optFloatExcel(it.DemandScore),
			it.DataConfidence,
			optInt64Excel(it.AvgMonthlySearches),
			optFloatExcel(it.QoQGrowthPct),
			optFloatExcel(it.ProfitMarginPct),
			it.Competition,
			it.StockStatus,
		})
	}
	writeExcelRows(f, sheetTop, topRows, headerStyle)
	_ = f.SetColWidth(sheetTop, "C", "C", 38)
	_ = f.SetColWidth(sheetTop, "D", "E", 22)

	// شیت ۳: فرصت‌های بازار
	const sheetOpp = "فرصت‌های بازار"
	_, _ = f.NewSheet(sheetOpp)
	_ = f.SetSheetView(sheetOpp, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	oppRows := [][]any{
		{"محصول", "برند", "نوع فرصت", "اولویت", "امتیاز فرصت", "سیگنال‌های مستند", "پیشنهاد اجرایی"},
	}
	for _, opp := range rec.Opportunities {
		oppRows = append(oppRows, []any{
			opp.Product.ProductName,
			opp.Product.Brand,
			opp.OpportunityTypeLabel,
			opp.PriorityLevel,
			opp.OpportunityScore,
			strings.Join(opp.MatchedSignals, " | "),
			opp.ActionHint,
		})
	}
	writeExcelRows(f, sheetOpp, oppRows, headerStyle)
	_ = f.SetColWidth(sheetOpp, "A", "A", 34)
	_ = f.SetColWidth(sheetOpp, "C", "C", 26)
	_ = f.SetColWidth(sheetOpp, "F", "G", 45)

	// شیت ۴: دسته‌بندی‌ها
	const sheetCats = "دسته‌بندی‌ها"
	_, _ = f.NewSheet(sheetCats)
	_ = f.SetSheetView(sheetCats, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	catRows := [][]any{
		{"دسته‌بندی", "کل محصولات", "محصولات امتیازدار", "میانگین Demand Score", "میانگین فرصت تجاری"},
	}
	for _, c := range rec.TopCategories {
		catRows = append(catRows, []any{
			c.CategoryName,
			c.ProductCount,
			c.ScoredCount,
			optFloatExcel(c.AvgDemandScore),
			optFloatExcel(c.AvgBusinessScore),
		})
	}
	writeExcelRows(f, sheetCats, catRows, headerStyle)
	_ = f.SetColWidth(sheetCats, "A", "A", 32)

	// شیت ۵: تحلیل‌های هوش مصنوعی
	const sheetAI = "تحلیل‌های AI"
	_, _ = f.NewSheet(sheetAI)
	_ = f.SetSheetView(sheetAI, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	aiRows := [][]any{
		{"محصول", "ارائه‌دهنده / مدل", "حکم بازار", "جمع‌بندی مدیریتی", "اقدامات پیشنهادی", "تاریخ"},
	}
	for _, a := range rec.AIHighlights {
		aiRows = append(aiRows, []any{
			a.ProductName,
			a.Provider + "/" + a.ModelName,
			a.MarketVerdict,
			a.ExecutiveSummary,
			strings.Join(a.RecommendedActions, " | "),
			a.CreatedAt,
		})
	}
	writeExcelRows(f, sheetAI, aiRows, headerStyle)
	_ = f.SetColWidth(sheetAI, "A", "A", 32)
	_ = f.SetColWidth(sheetAI, "D", "E", 48)

	if err := f.SaveAs(outputPath); err != nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("خطا در ذخیره فایل Excel گزارش: %w", err)
	}

	fi, _ := os.Stat(outputPath)
	var sz int64
	if fi != nil {
		sz = fi.Size()
	}

	return domainreport.ExportReportResult{
		ReportID:   rec.ID,
		Format:     "xlsx",
		FilePath:   outputPath,
		Sheets:     []string{sheetSummary, sheetTop, sheetOpp, sheetCats, sheetAI},
		SizeBytes:  sz,
		DurationMs: time.Since(started).Milliseconds(),
	}, nil
}

// exportReportToPrintableHTML گزارش چاپی استاندارد RTL و کاملاً آفلاین (بدون CDN) با خروجی امن در برابر XSS تولید می‌کند.
// کاربر می‌تواند این فایل را مستقیماً با Ctrl+P در مرورگر یا سیستم چاپ ویندوز به PDF باکیفیت تبدیل کند.
func exportReportToPrintableHTML(rec domainreport.MonthlyReportRecord, outputPath string) (domainreport.ExportReportResult, error) {
	started := time.Now()
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("خطا در ایجاد پوشه خروجی HTML: %w", err)
	}

	funcMap := template.FuncMap{
		"fmtFloat": func(v *float64) string {
			if v == nil {
				return "—"
			}
			return fmt.Sprintf("%.1f", *v)
		},
		"fmtSignedFloat": func(v *float64) string {
			if v == nil {
				return "—"
			}
			return fmt.Sprintf("%+.1f٪", *v)
		},
		"fmtInt64": func(v *int64) string {
			if v == nil {
				return "—"
			}
			return fmt.Sprintf("%d", *v)
		},
		"join": func(list []string) string {
			return strings.Join(list, " • ")
		},
	}

	tmpl, err := template.New("monthly_report").Funcs(funcMap).Parse(printableReportHTMLTemplate)
	if err != nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("خطا در آماده‌سازی قالب چاپی: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, rec); err != nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("خطا در رندر گزارش چاپی HTML: %w", err)
	}

	if err := os.WriteFile(outputPath, buf.Bytes(), 0o644); err != nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("خطا در ذخیره فایل گزارش چاپی: %w", err)
	}

	return domainreport.ExportReportResult{
		ReportID:   rec.ID,
		Format:     "html",
		FilePath:   outputPath,
		Sheets:     []string{"printable_a4_pdf"},
		SizeBytes:  int64(buf.Len()),
		DurationMs: time.Since(started).Milliseconds(),
	}, nil
}

func writeExcelRows(f *excelize.File, sheet string, rows [][]any, headerStyle int) {
	for rIdx, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, rIdx+1)
		_ = f.SetSheetRow(sheet, cell, &row)
		if rIdx == 0 && len(row) > 0 {
			endCell, _ := excelize.CoordinatesToCellName(len(row), 1)
			_ = f.SetCellStyle(sheet, "A1", endCell, headerStyle)
		}
	}
}

func optFloatExcel(v *float64) any {
	if v == nil {
		return "—"
	}
	return *v
}

func optInt64Excel(v *int64) any {
	if v == nil {
		return "—"
	}
	return *v
}

func boolPtr(b bool) *bool { return &b }

const printableReportHTMLTemplate = `<!DOCTYPE html>
<html lang="fa" dir="rtl">
<head>
<meta charset="UTF-8" />
<meta name="viewport" content="width=device-width, initial-scale=1.0" />
<title>{{.Title}} — MedMarket Intelligence</title>
<style>
  * { box-sizing: border-box; }
  body {
    margin: 0; padding: 24px;
    font-family: "Vazirmatn", "IRANYekan", "Tahoma", "Segoe UI", sans-serif;
    color: #0f172a; background: #f8fafc; font-size: 12px; line-height: 1.7;
  }
  .page { max-width: 1020px; margin: 0 auto; background: #ffffff; padding: 28px; border-radius: 14px; border: 1px solid #e2e8f0; }
  .header { display: flex; justify-content: space-between; align-items: flex-start; border-bottom: 2px solid #0f766e; padding-bottom: 14px; margin-bottom: 18px; }
  .header h1 { margin: 0 0 4px 0; font-size: 19px; color: #0f766e; }
  .meta { color: #475569; font-size: 11px; }
  .print-btn { background: #0f766e; color: #fff; border: none; padding: 8px 16px; border-radius: 8px; cursor: pointer; font-family: inherit; font-size: 12px; }
  .kpi-grid { display: grid; grid-template-columns: repeat(4, 1fr); gap: 10px; margin-bottom: 20px; }
  .kpi { border: 1px solid #e2e8f0; border-radius: 10px; padding: 10px 12px; background: #f8fafc; }
  .kpi-label { font-size: 11px; color: #64748b; }
  .kpi-val { font-size: 18px; font-weight: 700; color: #0f172a; margin-top: 2px; }
  .note-box { background: #f0fdfa; border: 1px solid #99f6e4; border-radius: 10px; padding: 10px 14px; margin-bottom: 18px; }
  h2 { font-size: 14px; color: #0f172a; border-right: 4px solid #0f766e; padding-right: 8px; margin: 22px 0 10px 0; }
  table { width: 100%; border-collapse: collapse; margin-bottom: 16px; font-size: 11px; }
  th, td { border: 1px solid #e2e8f0; padding: 6px 8px; text-align: right; vertical-align: top; }
  th { background: #f1f5f9; color: #334155; font-weight: 700; }
  tr:nth-child(even) td { background: #fcfcfd; }
  .footer { margin-top: 24px; padding-top: 10px; border-top: 1px solid #e2e8f0; font-size: 10px; color: #64748b; display: flex; justify-content: space-between; }
  @media print {
    body { background: #fff; padding: 0; }
    .page { border: none; border-radius: 0; padding: 0; max-width: 100%; }
    .no-print { display: none !important; }
    h2 { page-break-after: avoid; }
    tr { page-break-inside: avoid; }
  }
</style>
</head>
<body>
<div class="page">
  <div class="header">
    <div>
      <h1>{{.Title}}</h1>
      <div class="meta">دوره: {{.ReportMonth}} | نسخه الگوریتم: {{.ScoringVersionTag}} | آستانه اطمینان داده: {{.MinConfidence}}٪ | تولید: {{.GeneratedAt}}</div>
    </div>
    <button class="print-btn no-print" onclick="window.print()">چاپ / ذخیره PDF</button>
  </div>

  <div class="kpi-grid">
    <div class="kpi"><div class="kpi-label">کل محصولات فعال</div><div class="kpi-val">{{.KPIs.TotalActiveProducts}}</div></div>
    <div class="kpi"><div class="kpi-label">محصولات امتیازدار معتبر</div><div class="kpi-val">{{.KPIs.ScoredProductsCount}}</div></div>
    <div class="kpi"><div class="kpi-label">میانگین فرصت تجاری</div><div class="kpi-val">{{fmtFloat .KPIs.AvgBusinessOpportunityScore}}</div></div>
    <div class="kpi"><div class="kpi-label">میانگین Demand Score</div><div class="kpi-val">{{fmtFloat .KPIs.AvgDemandScore}}</div></div>
    <div class="kpi"><div class="kpi-label">صعودی / پایدار / نزولی</div><div class="kpi-val">{{.KPIs.RisingCount}} / {{.KPIs.StableCount}} / {{.KPIs.FallingCount}}</div></div>
    <div class="kpi"><div class="kpi-label">اولویت بالای سرمایه‌گذاری</div><div class="kpi-val">{{.KPIs.HighPriorityCount}}</div></div>
    <div class="kpi"><div class="kpi-label">فرصت‌های جدید بازار</div><div class="kpi-val">{{.KPIs.TotalOpportunities}}</div></div>
    <div class="kpi"><div class="kpi-label">تحلیل AI ماه (هزینه)</div><div class="kpi-val">{{.KPIs.MonthAIAnalysesCount}} (${{printf "%.4f" .KPIs.MonthAICostUSD}})</div></div>
  </div>

  <div class="note-box">
    <strong>مقایسه با دوره قبل:</strong> {{.Comparison.Note}}
    {{if .Notes}}<br /><strong>یادداشت مدیریتی:</strong> {{.Notes}}{{end}}
  </div>

  <h2>برترین محصولات دوره</h2>
  <table>
    <thead>
      <tr><th>رتبه</th><th>محصول</th><th>برند</th><th>فرصت تجاری</th><th>Demand</th><th>جستجوی ماهانه</th><th>رشد QoQ</th><th>حاشیه سود</th><th>اطمینان</th></tr>
    </thead>
    <tbody>
      {{range .TopProducts}}
      <tr>
        <td>#{{.Rank}}</td>
        <td>{{.ProductName}}</td>
        <td>{{.Brand}}</td>
        <td>{{fmtFloat .BusinessOpportunityScore}}</td>
        <td>{{fmtFloat .DemandScore}}</td>
        <td>{{fmtInt64 .AvgMonthlySearches}}</td>
        <td>{{fmtSignedFloat .QoQGrowthPct}}</td>
        <td>{{fmtFloat .ProfitMarginPct}}٪</td>
        <td>{{.DataConfidence}}٪</td>
      </tr>
      {{else}}
      <tr><td colspan="9">محصول امتیازدهی‌شده‌ای در این دوره ثبت نشده است.</td></tr>
      {{end}}
    </tbody>
  </table>

  <h2>فرصت‌های جدید شناسایی‌شده</h2>
  <table>
    <thead>
      <tr><th>محصول</th><th>نوع فرصت</th><th>امتیاز</th><th>سیگنال‌های مستند</th><th>پیشنهاد اجرایی</th></tr>
    </thead>
    <tbody>
      {{range .Opportunities}}
      <tr>
        <td>{{.Product.ProductName}}</td>
        <td>{{.OpportunityTypeLabel}}</td>
        <td>{{.OpportunityScore}}</td>
        <td>{{join .MatchedSignals}}</td>
        <td>{{.ActionHint}}</td>
      </tr>
      {{else}}
      <tr><td colspan="5">فرصتی با آستانه اطمینان انتخاب‌شده شناسایی نشد.</td></tr>
      {{end}}
    </tbody>
  </table>

  <h2>عملکرد دسته‌بندی‌های پزشکی</h2>
  <table>
    <thead>
      <tr><th>دسته‌بندی</th><th>کل محصولات</th><th>امتیازدار</th><th>میانگین Demand</th><th>میانگین فرصت تجاری</th></tr>
    </thead>
    <tbody>
      {{range .TopCategories}}
      <tr>
        <td>{{.CategoryName}}</td>
        <td>{{.ProductCount}}</td>
        <td>{{.ScoredCount}}</td>
        <td>{{fmtFloat .AvgDemandScore}}</td>
        <td>{{fmtFloat .AvgBusinessScore}}</td>
      </tr>
      {{else}}
      <tr><td colspan="5">دسته‌بندی ثبت نشده است.</td></tr>
      {{end}}
    </tbody>
  </table>

  {{if .AIHighlights}}
  <h2>گزیده تحلیل‌های هوش مصنوعی (AI Product Intelligence)</h2>
  <table>
    <thead>
      <tr><th>محصول</th><th>مدل</th><th>حکم</th><th>جمع‌بندی مدیریتی</th></tr>
    </thead>
    <tbody>
      {{range .AIHighlights}}
      <tr>
        <td>{{.ProductName}}</td>
        <td dir="ltr">{{.Provider}}/{{.ModelName}}</td>
        <td>{{.MarketVerdict}}</td>
        <td>{{.ExecutiveSummary}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{end}}

  <div class="footer">
    <span>تولیدشده توسط سامانه MedMarket Intelligence — صرفاً مبتنی بر داده‌های واقعی ثبت‌شده (بدون داده‌سازی)</span>
    <span>دوره {{.ReportMonth}}</span>
  </div>
</div>
</body>
</html>`