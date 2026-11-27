package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestAIService_CostEstimateSingleBatchBudgetCutoffAndAntiFabrication(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "ai_svc_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	aiRepo := sqlite.NewAIRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	scoringSvc := NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, nil)

	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)

	// ۱. درج ۲ محصول (محصول ۱ با داده کامل، محصول ۲ بدون داده بازار)
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{
			Name: "دستگاه فشارسنج بازویی امرن M3", Brand: "Omron", CategoryName: "تجهیزات خانگی",
			BuyPrice: int64PtrVal(2000000), SellPrice: int64PtrVal(3200000), StockStatus: "in_stock", SourceSite: "med.ir",
		},
		{
			Name: "محصول جدید بدون هیچ داده گوگل", Brand: "Unknown", CategoryName: "تجهیزات تخصصی",
		},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}
	_, _ = kwSvc.ExtractBatch(ctx, true, 20)

	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	months := make([]analytics.MonthlyVolumeInput, 12)
	for i := 0; i < 12; i++ {
		v := int64(1500 + i*180)
		months[i] = analytics.MonthlyVolumeInput{
			YearMonth: start.AddDate(0, i, 0).Format("2006-01"), SearchVolume: &v, DataStatus: common.DataStatusAvailable,
		}
	}
	avgV := int64(2490)
	compIdx := 28.0
	_, _ = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "دستگاه فشارسنج بازویی امرن M3", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avgV, Competition: "low", CompetitionIndex: &compIdx, MonthlyVolumes: months,
		},
	})
	_, _ = scoringSvc.ScoreProductsBatch(ctx, false, 20)

	// ۲. بررسی پیش‌نمایش هزینه در حالت غیرفعال و بدون کلید API
	estBlocked, err := aiSvc.EstimateCost(ctx, []int64{1})
	if err != nil || estBlocked.BlockingReason == "" || estBlocked.APIKeyConfigured {
		t.Fatalf("پیش‌نمایش در حالت غیرفعال/بدون کلید باید BlockingReason داشته باشد: %+v err=%v", estBlocked, err)
	}

	// ۳. راه‌اندازی سرور شبیه‌ساز OpenAI، ثبت کلید و فعال‌سازی AI
	mockReply := `{"marketVerdict":"strong_buy","executiveSummary":"محصول دارای تقاضای صعودی و حاشیه سود ۳۷.۵٪ است.","targetBuyers":["مصرف‌کننده خانگی","داروخانه‌ها"],"strengths":["رشد فصلی مثبت"],"risks":["وابستگی به برند وارداتی"],"recommendedActions":["تأمین موجودی فصل آینده"],"missingDataNotes":[]}`
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": mockReply}}},
			"usage":   map[string]int{"prompt_tokens": 500, "completion_tokens": 200, "total_tokens": 700},
		})
	}))
	defer openAISrv.Close()

	aiSvc.SetClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_ = secrets.Set(security.KeyOpenAIAPIKey, "sk-mock-ai-service-test")

	_, err = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled:          true,
		ActiveProvider:   domainai.ProviderOpenAI,
		ModelName:        "gpt-4o-mini",
		Temperature:      0.2,
		MaxOutputTokens:  700,
		TimeoutSec:       30,
		MonthlyBudgetUSD: 5.0,
		MaxRunCostUSD:    1.0,
		InputPricePer1M:  0.15,
		OutputPricePer1M: 0.60,
	})
	if err != nil {
		t.Fatalf("خطا در SaveSettings: %v", err)
	}

	// ۴. تحلیل تکی محصول ۱ (دارای داده کامل -> strong_buy)
	rec1, err := aiSvc.AnalyzeProduct(ctx, 1)
	if err != nil || rec1.Status != "completed" || rec1.MarketVerdict != domainai.VerdictStrongBuy || rec1.TotalTokens != 700 {
		t.Fatalf("تحلیل تکی محصول ۱ ناموفق بود: rec=%+v err=%v", rec1, err)
	}

	// ۵. تحلیل گروهی روی [1, 2] با SkipIfAnalyzed=true ->
	// محصول ۱ باید رد شود، محصول ۲ تحلیل شود و با قفل ضدتخیل به insufficient_data محدود گردد!
	batchRes, err := aiSvc.AnalyzeProductsBatch(ctx, domainai.BatchAnalysisRequest{
		ProductIDs:     []int64{1, 2},
		SkipIfAnalyzed: true,
	})
	if err != nil {
		t.Fatalf("خطا در AnalyzeProductsBatch: %v", err)
	}
	if batchRes.SkippedCount != 1 || batchRes.CompletedCount != 1 || len(batchRes.Results) != 1 {
		t.Fatalf("نتیجه تحلیل گروهی نادرست است: %+v", batchRes)
	}
	if batchRes.Results[0].MarketVerdict != domainai.VerdictInsufficientData {
		t.Errorf("محصول ۲ فاقد داده حتی در صورت پاسخ strong_buy مدل باید به insufficient_data محدود شود: %s", batchRes.Results[0].MarketVerdict)
	}

	// ۶. بررسی توقف ایمن در مرز سقف بودجه ماهانه
	_, _ = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled:          true,
		ActiveProvider:   domainai.ProviderOpenAI,
		ModelName:        "gpt-4o-mini",
		Temperature:      0.2,
		MaxOutputTokens:  700,
		TimeoutSec:       30,
		MonthlyBudgetUSD: 0.0001, // کمتر از هزینه ثبت‌شده تا این لحظه
		MaxRunCostUSD:    1.0,
		InputPricePer1M:  0.15,
		OutputPricePer1M: 0.60,
	})

	stoppedBatch, err := aiSvc.AnalyzeProductsBatch(ctx, domainai.BatchAnalysisRequest{
		ProductIDs:     []int64{1, 2},
		SkipIfAnalyzed: false,
	})
	if err != nil || !stoppedBatch.StoppedByBudget || stoppedBatch.CompletedCount != 0 {
		t.Fatalf("در صورت تکمیل بودجه ماهانه باید اجرای گروهی فوراً متوقف شود: %+v err=%v", stoppedBatch, err)
	}

	// ۷. بررسی آمار مصرف دفتر کل
	usage, err := aiSvc.GetUsageSummary(ctx)
	if err != nil || usage.MonthCallsCount != 2 || usage.MonthTotalTokens != 1400 || usage.AllTimeAnalyses != 2 {
		t.Fatalf("آمار مصرف دفتر کل دقیق نیست: %+v err=%v", usage, err)
	}
}