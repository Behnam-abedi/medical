package service

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/stocking"
)

type stockingExportTemplateData struct {
	Title       string
	GeneratedAt string
	Summary     stocking.ListResult
	Items       []stocking.StockingItem
}

func renderStockingHTML(title string, generatedAt string, listRes stocking.ListResult) ([]byte, error) {
	funcMap := template.FuncMap{
		"inc": func(i int) int { return i + 1 },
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
			return formatNumberCommas(*v)
		},
		"fmtIntPtr": func(v *int) string {
			if v == nil {
				return "—"
			}
			return fmt.Sprintf("%d", *v)
		},
		"priorityFA": func(p string) string {
			switch p {
			case "high":
				return "اولویت بالا"
			case "low":
				return "اولویت پایین"
			default:
				return "متوسط"
			}
		},
		"statusFA": func(st string) string {
			switch st {
			case "ordered":
				return "سفارش‌داده‌شده"
			case "stocked":
				return "موجودشده در سایت"
			default:
				return "برنامه‌ریزی‌شده"
			}
		},
		"trendFA": func(tr string) string {
			switch tr {
			case "rising":
				return "صعودی"
			case "falling":
				return "نزولی"
			case "stable":
				return "پایدار"
			default:
				return "داده ناکافی"
			}
		},
	}

	tmpl, err := template.New("stocking_list").Funcs(funcMap).Parse(stockingListHTMLTemplate)
	if err != nil {
		return nil, fmt.Errorf("خطا در آماده‌سازی قالب HTML لیست موجودی: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, stockingExportTemplateData{
		Title:       title,
		GeneratedAt: generatedAt,
		Summary:     listRes,
		Items:       listRes.Items,
	}); err != nil {
		return nil, fmt.Errorf("خطا در رندر HTML لیست موجودی: %w", err)
	}
	return buf.Bytes(), nil
}

func exportStockingListToHTML(title string, generatedAt string, listRes stocking.ListResult, outputPath string) (stocking.ExportResult, error) {
	started := time.Now()
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return stocking.ExportResult{}, fmt.Errorf("خطا در ایجاد پوشه خروجی HTML: %w", err)
	}

	htmlBytes, err := renderStockingHTML(title, generatedAt, listRes)
	if err != nil {
		return stocking.ExportResult{}, err
	}

	if err := os.WriteFile(outputPath, htmlBytes, 0o644); err != nil {
		return stocking.ExportResult{}, fmt.Errorf("خطا در ذخیره فایل HTML لیست موجودی: %w", err)
	}

	return stocking.ExportResult{
		Format:     "html",
		FilePath:   outputPath,
		ItemCount:  len(listRes.Items),
		SizeBytes:  int64(len(htmlBytes)),
		DurationMs: time.Since(started).Milliseconds(),
		Note:       "فایل HTML استاندارد و آفلاین فارسی ذخیره شد (قابل مشاهده در مرورگر و چاپ مستقیم).",
	}, nil
}

func exportStockingListToPDF(ctx context.Context, title string, generatedAt string, listRes stocking.ListResult, outputPath string) (stocking.ExportResult, error) {
	started := time.Now()
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return stocking.ExportResult{}, fmt.Errorf("خطا در ایجاد پوشه خروجی PDF: %w", err)
	}

	absOut, err := filepath.Abs(outputPath)
	if err != nil {
		return stocking.ExportResult{}, err
	}

	browserBin := findHeadlessBrowserBinary()
	if browserBin == "" {
		return stocking.ExportResult{}, fmt.Errorf("برای تولید مستقیم فایل PDF، مرورگر Microsoft Edge یا Google Chrome روی سیستم یافت نشد؛ لطفاً از خروجی HTML استفاده کرده و با Ctrl+P ذخیره PDF بگیرید")
	}

	htmlBytes, err := renderStockingHTML(title, generatedAt, listRes)
	if err != nil {
		return stocking.ExportResult{}, err
	}

	tmpDir, err := os.MkdirTemp("", "medmarket-stocking-pdf-*")
	if err != nil {
		return stocking.ExportResult{}, fmt.Errorf("خطا در ایجاد فایل موقت تبدیل PDF: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	tmpHTML := filepath.Join(tmpDir, "stocking_list.html")
	if err := os.WriteFile(tmpHTML, htmlBytes, 0o644); err != nil {
		return stocking.ExportResult{}, fmt.Errorf("خطا در نوشتن فایل موقت HTML: %w", err)
	}

	fileURI := pathToFileURI(tmpHTML)
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		runCtx,
		browserBin,
		"--headless",
		"--disable-gpu",
		"--no-sandbox",
		"--no-pdf-header-footer",
		"--print-to-pdf="+absOut,
		fileURI,
	)
	outBytes, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return stocking.ExportResult{}, fmt.Errorf("خطا در تولید مستقیم PDF توسط مرورگر (%v): %s", runErr, strings.TrimSpace(string(outBytes)))
	}

	fi, statErr := os.Stat(absOut)
	if statErr != nil || fi.Size() < 100 {
		return stocking.ExportResult{}, fmt.Errorf("فایل PDF خروجی ایجاد نشد یا خالی است؛ لطفاً مسیر ذخیره را بررسی کنید")
	}

	return stocking.ExportResult{
		Format:     "pdf",
		FilePath:   absOut,
		ItemCount:  len(listRes.Items),
		SizeBytes:  fi.Size(),
		DurationMs: time.Since(started).Milliseconds(),
		Note:       "فایل PDF فارسی به‌صورت مستقیم و با کیفیت چاپی A4 تولید و ذخیره شد.",
	}, nil
}

func findHeadlessBrowserBinary() string {
	candidates := make([]string, 0, 8)
	if runtime.GOOS == "windows" {
		pf := os.Getenv("ProgramFiles")
		pf86 := os.Getenv("ProgramFiles(x86)")
		localApp := os.Getenv("LOCALAPPDATA")
		candidates = append(candidates,
			filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(localApp, "Google", "Chrome", "Application", "chrome.exe"),
		)
	}
	for _, p := range candidates {
		if p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	for _, name := range []string{"msedge", "chrome", "google-chrome", "chromium", "chromium-browser"} {
		if bin, err := exec.LookPath(name); err == nil && bin != "" {
			return bin
		}
	}
	return ""
}

func pathToFileURI(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	u := url.URL{Scheme: "file", Path: slash}
	return u.String()
}

func formatNumberCommas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	res := strings.Join(parts, ",")
	if neg {
		return "-" + res
	}
	return res
}

const stockingListHTMLTemplate = `<!DOCTYPE html>
<html lang="fa" dir="rtl">
<head>
<meta charset="UTF-8" />
<meta name="viewport" content="width=device-width, initial-scale=1.0" />
<title>{{.Title}}</title>
<style>
  @page { size: A4 landscape; margin: 12mm; }
  * { box-sizing: border-box; }
  body {
    font-family: Vazirmatn, Tahoma, "Segoe UI", Arial, sans-serif;
    background: #f8fafc;
    color: #0f172a;
    margin: 0;
    padding: 20px;
    font-size: 12px;
    line-height: 1.65;
  }
  .container {
    max-width: 1240px;
    margin: 0 auto;
    background: #ffffff;
    border: 1px solid #e2e8f0;
    border-radius: 14px;
    padding: 22px;
  }
  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    border-bottom: 2px solid #0f766e;
    padding-bottom: 12px;
    margin-bottom: 16px;
  }
  .header h1 {
    margin: 0;
    font-size: 18px;
    color: #0f172a;
  }
  .meta {
    color: #475569;
    font-size: 11px;
  }
  .print-btn {
    background: #0f766e;
    color: #ffffff;
    border: none;
    border-radius: 8px;
    padding: 8px 14px;
    font-family: inherit;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .kpis {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    gap: 10px;
    margin-bottom: 16px;
  }
  .kpi {
    background: #f8fafc;
    border: 1px solid #e2e8f0;
    border-radius: 10px;
    padding: 10px 12px;
  }
  .kpi .label { color: #64748b; font-size: 11px; }
  .kpi .val { font-size: 17px; font-weight: 700; color: #0f172a; margin-top: 2px; }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 11px;
  }
  th {
    background: #0f766e;
    color: #ffffff;
    padding: 8px 6px;
    text-align: right;
    font-weight: 600;
    border: 1px solid #0d9488;
  }
  td {
    padding: 7px 6px;
    border: 1px solid #e2e8f0;
    vertical-align: top;
  }
  tr:nth-child(even) td { background: #f8fafc; }
  .badge {
    display: inline-block;
    padding: 2px 7px;
    border-radius: 999px;
    font-size: 10px;
    font-weight: 600;
    white-space: nowrap;
  }
  .p-high { background: #fee2e2; color: #b91c1c; }
  .p-medium { background: #fef3c7; color: #92400e; }
  .p-low { background: #e2e8f0; color: #334155; }
  .s-planned { background: #e0f2fe; color: #0369a1; }
  .s-ordered { background: #ede9fe; color: #6d28d9; }
  .s-stocked { background: #dcfce7; color: #15803d; }
  .note-cell {
    min-width: 190px;
    white-space: pre-wrap;
    color: #1e293b;
    background: #fffbeb !important;
  }
  @media print {
    body { background: #ffffff; padding: 0; }
    .container { border: none; border-radius: 0; padding: 0; max-width: none; }
    .no-print { display: none !important; }
    tr { page-break-inside: avoid; }
  }
</style>
</head>
<body>
  <div class="container">
    <div class="header">
      <div>
        <h1>{{.Title}}</h1>
        <div class="meta">تاریخ تولید خروجی: {{.GeneratedAt}} | تعداد محصولات در این خروجی: {{len .Items}} مورد</div>
      </div>
      <button class="print-btn no-print" onclick="window.print()">چاپ / ذخیره PDF</button>
    </div>

    <div class="kpis">
      <div class="kpi"><div class="label">تعداد محصولات خروجی</div><div class="val">{{len .Items}}</div></div>
      <div class="kpi"><div class="label">اولویت بالا</div><div class="val">{{.Summary.HighCount}}</div></div>
      <div class="kpi"><div class="label">برنامه‌ریزی‌شده</div><div class="val">{{.Summary.PlannedCount}}</div></div>
      <div class="kpi"><div class="label">سفارش‌داده‌شده</div><div class="val">{{.Summary.OrderedCount}}</div></div>
      <div class="kpi"><div class="label">موجودشده در سایت</div><div class="val">{{.Summary.StockedCount}}</div></div>
    </div>

    <table>
      <thead>
        <tr>
          <th>#</th>
          <th>نام محصول</th>
          <th>برند / دسته‌بندی</th>
          <th>قیمت خرید / فروش</th>
          <th>تقاضا / فرصت</th>
          <th>جستجوی ماهانه</th>
          <th>رشد فصلی</th>
          <th>تعداد هدف</th>
          <th>اولویت / وضعیت</th>
          <th>نوت و یادداشت خرید</th>
        </tr>
      </thead>
      <tbody>
        {{range $idx, $it := .Items}}
        <tr>
          <td>{{inc $idx}}</td>
          <td><strong>{{$it.ProductName}}</strong>{{if $it.ExternalCode}}<div class="meta">کد: {{$it.ExternalCode}}</div>{{end}}</td>
          <td>{{if $it.Brand}}{{$it.Brand}}{{else}}—{{end}}<div class="meta">{{if $it.CategoryName}}{{$it.CategoryName}}{{else}}بدون دسته{{end}}</div></td>
          <td>خرید: {{fmtInt64 $it.BuyPrice}}<br/>فروش: {{fmtInt64 $it.SellPrice}}</td>
          <td>تقاضا: <strong>{{fmtFloat $it.DemandScore}}</strong><br/>فرصت: {{fmtFloat $it.BusinessOpportunityScore}}</td>
          <td>{{fmtInt64 $it.AvgMonthlySearches}}</td>
          <td>{{fmtSignedFloat $it.QoQGrowthPct}}<div class="meta">{{trendFA $it.TrendDirection}}</div></td>
          <td>{{fmtIntPtr $it.TargetQty}}</td>
          <td>
            <span class="badge p-{{$it.Priority}}">{{priorityFA $it.Priority}}</span><br/>
            <span class="badge s-{{$it.Status}}" style="margin-top:4px;">{{statusFA $it.Status}}</span>
          </td>
          <td class="note-cell">{{if $it.Note}}{{$it.Note}}{{else}}—{{end}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
  </div>
</body>
</html>`
