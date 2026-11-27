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
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func TestApp_AIProductIntelligenceGeminiAndSecretSafety(t *testing.T) {
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketAIAppTest")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیر تست: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}

	application := NewApp(paths, db)
	memVault := security.NewMemorySecretStore()
	application.SetSecretStore(memVault)
	application.Startup(context.Background())
	defer application.Shutdown(context.Background())

	// ۱. ورود محصول، کلیدواژه، متریک ۱۲ ماهه و امتیازدهی
	prodCSV := filepath.Join(tempDir, "products.csv")
	_ = os.WriteFile(prodCSV, []byte(
		"\ufeffنام محصول,برند,قیمت خرید,قیمت فروش,موجودی,سایت منبع\n"+
			"دستگاه فشارسنج بازویی امرن M3,Omron,2000000,3200000,موجود,med.ir\n",
	), 0o644)
	insp, _ := application.InspectImportFile(prodCSV, "")
	_, _ = application.ImportProductsFile(service.ImportRequest{FilePath: prodCSV, Mapping: insp.SuggestedMapping})
	_, _ = application.ExtractBatchKeywords(true, 10)

	metricsCSV := filepath.Join(tempDir, "metrics.csv")
	_ = os.WriteFile(metricsCSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),"+
			"2025-11,2025-12,2026-01,2026-02,2026-03,2026-04,2026-05,2026-06,2026-07,2026-08,2026-09,2026-10\n"+
			"دستگاه فشارسنج بازویی امرن M3,2600,Low,25,1500,1600,1800,1900,2100,2300,2500,2700,2900,3100,3400,3700\n",
	), 0o644)
	_, _ = application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath: metricsCSV, ProviderName: "keyword_planner_csv", GeoScope: "Global-All",
	})
	_, _ = application.ScoreProduct(1)

	// ۲. سرور شبیه‌ساز Gemini
	secretGeminiKey := "AIzaSy-super-secret-gemini-key-555999"
	mockJSON := `{"marketVerdict":"selective_buy","executiveSummary":"تقاضای صعودی همراه با حاشیه سود ۳۷.۵٪ فرصت خرید هدفمند ایجاد کرده است.","targetBuyers":["مصرف‌کننده خانگی"],"strengths":["رقابت کم"],"risks":["نوسان ارز"],"recommendedActions":["تأمین پله‌ای"],"missingDataNotes":[]}`

	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != secretGeminiKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("invalid key: " + secretGeminiKey))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]string{{"text": mockJSON}}}},
			},
			"usageMetadata": map[string]int{"promptTokenCount": 440, "candidatesTokenCount": 190, "totalTokenCount": 630},
		})
	}))
	defer geminiSrv.Close()

	application.SetAIClient(aiclient.NewClientWithEndpoints(geminiSrv.Client(), "", geminiSrv.URL))
	_ = memVault.Set("gemini_api_key", secretGeminiKey)

	_, err = application.SaveAISettings(domainai.Settings{
		Enabled:          true,
		ActiveProvider:   domainai.ProviderGemini,
		ModelName:        "gemini-2.5-flash",
		Temperature:      0.2,
		MaxOutputTokens:  800,
		TimeoutSec:       30,
		MonthlyBudgetUSD: 10.0,
		MaxRunCostUSD:    1.0,
		InputPricePer1M:  0.15,
		OutputPricePer1M: 0.60,
	})
	if err != nil {
		t.Fatalf("خطا در SaveAISettings: %v", err)
	}

	// ۳. پیش‌نمایش هزینه
	est, err := application.EstimateAICost([]int64{1})
	if err != nil || est.BlockingReason != "" || !est.WithinBudget || !est.APIKeyConfigured {
		t.Fatalf("پیش‌نمایش هزینه نامعتبر است: %+v err=%v", est, err)
	}

	// ۴. اجرای تحلیل AI و بررسی ذخیره تاریخچه و آمار مصرف
	rec, err := application.AnalyzeProductWithAI(1)
	if err != nil || rec.Status != "completed" || rec.MarketVerdict != domainai.VerdictSelectiveBuy {
		t.Fatalf("تحلیل AI محصول ۱ ناموفق بود: %+v err=%v", rec, err)
	}

	recent, err := application.ListRecentAIAnalyses(10)
	if err != nil || len(recent) != 1 {
		t.Fatalf("تاریخچه اخیر AI باید ۱ رکورد داشته باشد: len=%d err=%v", len(recent), err)
	}

	usage, err := application.GetAIUsageSummary()
	if err != nil || usage.MonthCallsCount != 1 || usage.MonthTotalTokens != 630 {
		t.Fatalf("آمار مصرف AI نادرست است: %+v err=%v", usage, err)
	}

	// ۵. تضمین عدم نشت کلید Gemini در لاگ‌های دیتابیس و فایل JSONL
	logsRes, _ := application.ListLogs(ops.LogQuery{Page: 1, PageSize: 100})
	for _, lg := range logsRes.Items {
		if strings.Contains(lg.Message, secretGeminiKey) || strings.Contains(lg.DetailsJSON, secretGeminiKey) {
			t.Fatal("نشت کلید Gemini در جدول system_logs شناسایی شد!")
		}
	}
	rawLogFile, _ := os.ReadFile(filepath.Join(paths.LogsDir, "medmarket.jsonl"))
	if strings.Contains(string(rawLogFile), secretGeminiKey) {
		t.Fatal("نشت کلید Gemini در فایل لاگ JSONL شناسایی شد!")
	}
}