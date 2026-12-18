package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	aiclient "medmarket-intelligence/internal/ai"
	"medmarket-intelligence/internal/config"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/ops"
	domainreport "medmarket-intelligence/internal/domain/report"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func TestReleaseAudit_EndToEndSecurityDataIntegrityAndFullPipeline(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketReleaseAudit")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیر تست انتشار: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}

	application := NewApp(paths, db)
	memVault := security.NewMemorySecretStore()
	application.SetSecretStore(memVault)
	application.Startup(ctx)
	defer application.Shutdown(ctx)

	// ۱. بررسی سلامت دیتابیس، WAL، Foreign Keys و نسخه مایگریشن ۹
	dbStatus, err := application.GetDatabaseStatus()
	if err != nil || !dbStatus.Connected || strings.ToLower(dbStatus.JournalMode) != "wal" || !dbStatus.ForeignKeysEnabled || dbStatus.SchemaVersion != 19 {
		t.Fatalf("وضعیت دیتابیس آماده انتشار نیست: %+v err=%v", dbStatus, err)
	}

	// ۲. ثبت کلیدهای حساس در مخزن امن (برای ممیزی عدم نشت در کل سامانه)
	secretOpenAI := "sk-live-audit-secret-9988776655"
	_ = memVault.Set(security.KeyOpenAIAPIKey, secretOpenAI)

	// ۳. ورود محصولات، استخراج کلیدواژه‌ها و ورود متریک‌های واقعی ۱۲ ماهه
	prodCSV := filepath.Join(tempDir, "catalog.csv")
	_ = os.WriteFile(prodCSV, []byte(
		"\ufeffنام محصول,برند,دسته‌بندی,قیمت خرید,قیمت فروش,موجودی,سایت منبع\n"+
			"دستگاه فشارسنج بازویی امرن M3,Omron,تجهیزات خانگی,2000000,3200000,ناموجود,med1.ir\n"+
			"پالس اکسیمتر انگشتی بیورر PO30,Beurer,تجهیزات خانگی,1400000,1750000,موجود,med1.ir\n"+
			"تجهیز بدون داده گوگل,Generic,تجهیزات تخصصی,,,ناموجود,med2.ir\n",
	), 0o644)

	insp, err := application.InspectImportFile(prodCSV, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل کاتالوگ: %v", err)
	}
	impRes, err := application.ImportProductsFile(service.ImportRequest{
		FilePath: prodCSV,
		Mapping:  insp.SuggestedMapping,
	})
	if err != nil || impRes.ImportedCount != 3 {
		t.Fatalf("ورود محصولات ناموفق بود: %+v err=%v", impRes, err)
	}
	if _, err := application.ExtractBatchKeywords(true, 50); err != nil {
		t.Fatalf("خطا در استخراج کلیدواژه‌ها: %v", err)
	}

	metricsCSV := filepath.Join(tempDir, "metrics.csv")
	_ = os.WriteFile(metricsCSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),"+
			"2025-11,2025-12,2026-01,2026-02,2026-03,2026-04,2026-05,2026-06,2026-07,2026-08,2026-09,2026-10\n"+
			"دستگاه فشارسنج بازویی امرن M3,2800,Low,24,1600,1800,2000,2200,2400,2600,2800,3000,3200,3500,3800,4100\n"+
			"پالس اکسیمتر انگشتی بیورر PO30,1100,Medium,55,950,960,970,,990,1010,1030,1050,1070,1090,1110,1130\n",
	), 0o644)
	if _, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath: metricsCSV, ProviderName: "keyword_planner_csv", GeoScope: "Global-All",
	}); err != nil {
		t.Fatalf("خطا در ورود متریک‌های بازار: %v", err)
	}

	// ۴. امتیازدهی (Demand + Business Opportunity) و بررسی عدم تولید عدد جعلی برای محصول ۳
	batchScore, err := application.ScoreProductsBatch(false, 50)
	if err != nil || batchScore.ScoredCount != 2 || batchScore.InsufficientCount != 1 {
		t.Fatalf("امتیازدهی گروهی نادرست است: %+v err=%v", batchScore, err)
	}

	// ۵. بررسی ۱۰۰ محصول برتر، فرصت‌های بازار و مقایسه گروهی
	top, err := application.GetTopProducts(analytics.TopProductsQuery{SortBy: "business_opportunity", MinConfidence: 40, Limit: 100})
	if err != nil || top.TotalEligible != 2 || top.ExcludedNoScore != 1 {
		t.Fatalf("خروجی ۱۰۰ محصول برتر نادرست است: %+v err=%v", top, err)
	}
	opps, err := application.DetectMarketOpportunities(analytics.OpportunityQuery{OpportunityType: "all", MinConfidence: 40})
	if err != nil || opps.TotalOpportunities == 0 {
		t.Fatalf("فرصت‌های بازار شناسایی نشدند: %+v err=%v", opps, err)
	}
	cmp, err := application.CompareProducts([]int64{1, 2})
	if err != nil || !cmp.TrendChartComparable {
		t.Fatalf("مقایسه گروهی ناموفق بود: %+v err=%v", cmp, err)
	}

	// ۶. تحلیل AI با سرور شبیه‌ساز OpenAI
	mockReply := `{"marketVerdict":"strong_buy","executiveSummary":"تقاضای صعودی با حاشیه سود ۳۷.۵٪ و شکاف عرضه.","targetBuyers":["مصرف‌کننده خانگی"],"strengths":["رقابت کم"],"risks":["تأمین موجودی"],"recommendedActions":["خرید فوری"],"missingDataNotes":[]}`
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": mockReply}}},
			"usage":   map[string]int{"prompt_tokens": 450, "completion_tokens": 170, "total_tokens": 620},
		})
	}))
	defer openAISrv.Close()

	application.SetAIClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_, _ = application.SaveAISettings(domainai.Settings{
		Enabled: true, ActiveProvider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini",
		Temperature: 0.2, MaxOutputTokens: 700, TimeoutSec: 30,
		MonthlyBudgetUSD: 10.0, MaxRunCostUSD: 1.0, InputPricePer1M: 0.15, OutputPricePer1M: 0.60,
	})
	if _, err := application.AnalyzeProductWithAI(1); err != nil {
		t.Fatalf("تحلیل AI محصول ۱ ناموفق بود: %v", err)
	}

	// ۷. تولید گزارش ماهانه + خروجی Excel و HTML چاپی (با تست XSS)
	rep, err := application.GenerateMonthlyReport(domainreport.GenerateMonthlyReportRequest{
		ReportMonth: "2026-11", MinConfidence: 40, Notes: "آزمون نهایی <script>alert('xss')</script>",
	})
	if err != nil || rep.KPIs.ScoredProductsCount != 2 {
		t.Fatalf("تولید گزارش ماهانه ناموفق بود: %+v err=%v", rep, err)
	}
	htmlExport, err := application.ExportMonthlyReport(domainreport.ExportReportRequest{ReportID: rep.ID, Format: "html"})
	if err != nil {
		t.Fatalf("خروجی HTML گزارش ناموفق بود: %v", err)
	}
	if _, err := application.ExportMonthlyReport(domainreport.ExportReportRequest{ReportID: rep.ID, Format: "xlsx"}); err != nil {
		t.Fatalf("خروجی Excel گزارش ناموفق بود: %v", err)
	}

	// ۸. خروجی تنظیمات و بکاپ کامل
	settingsOut := filepath.Join(paths.BackupsDir, "audit_settings.json")
	if _, err := application.ExportSettings(settingsOut); err != nil {
		t.Fatalf("خروجی تنظیمات ناموفق بود: %v", err)
	}
	fullZip := filepath.Join(paths.BackupsDir, "audit_full.zip")
	if _, err := application.ExportFullBackup(fullZip); err != nil {
		t.Fatalf("بکاپ کامل ZIP ناموفق بود: %v", err)
	}

	// ۹. ممیزی سخت‌گیرانه عدم نشت کلید API و ایمنی XSS در تمام خروجی‌ها
	checkNoSecret := func(label string, content string) {
		if strings.Contains(content, secretOpenAI) {
			t.Fatalf("نقص امنیتی بحرانی: کلید API در %s نشت کرده است!", label)
		}
	}

	logsRes, _ := application.ListLogs(ops.LogQuery{Page: 1, PageSize: 200})
	for _, lg := range logsRes.Items {
		checkNoSecret("system_logs", lg.Message+" "+lg.DetailsJSON)
	}
	rawLog, _ := os.ReadFile(filepath.Join(paths.LogsDir, "medmarket.jsonl"))
	checkNoSecret("medmarket.jsonl", string(rawLog))

	rawSettings, _ := os.ReadFile(settingsOut)
	checkNoSecret("audit_settings.json", string(rawSettings))

	rawHTML, _ := os.ReadFile(htmlExport.FilePath)
	checkNoSecret("monthly_report.html", string(rawHTML))
	if strings.Contains(string(rawHTML), "<script>alert('xss')</script>") {
		t.Fatal("نقص امنیتی XSS در خروجی HTML گزارش ماهانه!")
	}
}