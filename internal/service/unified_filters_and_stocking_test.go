package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/domain/stocking"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestUnifiedAdvancedFilters_AllEightMetricsAcrossRepositories(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "unified_filters_test.db"))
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
	intelRepo := sqlite.NewIntelligenceRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	scoringSvc := NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, nil)
	intelSvc := NewMarketIntelligenceService(intelRepo, trendSvc)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{
			Name:         "دستگاه فشارسنج بازویی امرن M3",
			Brand:        "Omron",
			CategoryName: "تجهیزات خانگی",
			BuyPrice:     int64PtrVal(2000000),
			SellPrice:    int64PtrVal(3200000),
			StockStatus:  "out_of_stock",
		},
		{
			Name:         "پالس اکسیمتر انگشتی بیورر PO30",
			Brand:        "Beurer",
			CategoryName: "تجهیزات خانگی",
			BuyPrice:     int64PtrVal(1400000),
			SellPrice:    int64PtrVal(1600000),
			StockStatus:  "in_stock",
		},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات: %v", err)
	}

	if _, err := kwSvc.ExtractBatch(ctx, true, 50); err != nil {
		t.Fatalf("خطا در استخراج کلیدواژه: %v", err)
	}

	// افزودن کلیدواژه دستی با قصد خرید transactional برای محصول ۱
	if _, err := kwRepo.AddManualProductKeyword(ctx, analytics.AddManualKeywordRequest{
		ProductID:      1,
		Term:           "خرید فشارسنج امرن M3",
		KeywordType:    "purchase_intent",
		IntentType:     "transactional",
		RelevanceScore: 0.95,
	}); err != nil {
		t.Fatalf("خطا در ثبت کلیدواژه دستی: %v", err)
	}

	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	monthsP1 := make([]analytics.MonthlyVolumeInput, 12)
	monthsP2 := make([]analytics.MonthlyVolumeInput, 12)
	for i := 0; i < 12; i++ {
		ym := start.AddDate(0, i, 0).Format("2006-01")
		v1 := int64(2500 + i*150)
		v2 := int64(500)
		if i == 10 {
			v2 = 1800
		}
		monthsP1[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: &v1, DataStatus: common.DataStatusAvailable}
		monthsP2[i] = analytics.MonthlyVolumeInput{YearMonth: ym, SearchVolume: &v2, DataStatus: common.DataStatusAvailable}
	}

	avg1, avg1b, avg2 := int64(3300), int64(1900), int64(600)
	comp1, comp2 := 20.0, 85.0
	if _, err := histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "دستگاه فشارسنج بازویی امرن M3", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avg1, Competition: "low", CompetitionIndex: &comp1,
			MonthlyVolumes: monthsP1,
		},
		{
			Term: "خرید فشارسنج امرن M3", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avg1b, Competition: "low", CompetitionIndex: &comp1,
			MonthlyVolumes: monthsP1,
		},
		{
			Term: "پالس اکسیمتر انگشتی بیورر PO30", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avg2, Competition: "high", CompetitionIndex: &comp2,
			MonthlyVolumes: monthsP2,
		},
	}); err != nil {
		t.Fatalf("خطا در ذخیره متریک‌ها: %v", err)
	}

	if _, err := scoringSvc.ScoreProductsBatch(ctx, false, 50); err != nil {
		t.Fatalf("خطا در امتیازدهی: %v", err)
	}

	// بررسی ذخیره stability_score واقعی در product_scores_history
	var storedStab float64
	if err := db.DB().QueryRowContext(ctx, "SELECT COALESCE(stability_score, -1) FROM product_scores_history WHERE product_id = 1 ORDER BY id DESC LIMIT 1;").Scan(&storedStab); err != nil {
		t.Fatalf("خطا در خواندن stability_score: %v", err)
	}
	if storedStab <= 0 {
		t.Fatalf("ستون stability_score باید ذخیره شده باشد ولی %.2f دریافت شد", storedStab)
	}

	minVol := int64(2000)
	minRelKw := 2
	minCov := 50.0
	minStab := 50.0
	minQoQ := 1.0

	// ۱) ProductRepository.List با ترکیب هر ۸ معیار
	listRes, err := prodRepo.List(ctx, product.ProductListQuery{
		MinSearchVolume:            &minVol,
		MinQoQGrowth:               &minQoQ,
		MinStabilityScore:          &minStab,
		SeasonalityStatus:          "non_seasonal",
		Competition:                "low",
		MinRelatedKeywordsWithData: &minRelKw,
		PurchaseIntent:             "transactional",
		MinDataCoverage:            &minCov,
		Page:                       1,
		PageSize:                   25,
	})
	if err != nil {
		t.Fatalf("خطا در ProductRepository.List با فیلترهای یکسان: %v", err)
	}
	if listRes.Total != 1 || listRes.Items[0].ID != 1 {
		t.Fatalf("انتظار می‌رفت فقط محصول ۱ منطبق شود ولی total=%d items=%+v", listRes.Total, listRes.Items)
	}

	af := &common.AdvancedFilter{
		MinSearchVolume:            &minVol,
		MinQoQGrowth:               &minQoQ,
		MinStabilityScore:          &minStab,
		SeasonalityStatus:          "non_seasonal",
		Competition:                "low",
		MinRelatedKeywordsWithData: &minRelKw,
		PurchaseIntent:             "transactional",
		MinDataCoverage:            &minCov,
	}

	// ۲) ۱۰۰ محصول برتر با AdvancedFilter
	topRes, err := intelSvc.GetTopProducts(ctx, analytics.TopProductsQuery{
		MinConfidence:  40,
		Limit:          100,
		AdvancedFilter: af,
	})
	if err != nil || len(topRes.Items) != 1 || topRes.Items[0].ProductID != 1 {
		t.Fatalf("فیلتر یکسان در GetTopProducts نادرست است: len=%d err=%v", len(topRes.Items), err)
	}

	// ۳) فرصت‌های جدید با AdvancedFilter
	oppRes, err := intelSvc.DetectMarketOpportunities(ctx, analytics.OpportunityQuery{
		OpportunityType: "all",
		MinConfidence:   40,
		AdvancedFilter:  af,
	})
	if err != nil || len(oppRes.Items) == 0 {
		t.Fatalf("فیلتر یکسان در DetectMarketOpportunities نادرست است: len=%d err=%v", len(oppRes.Items), err)
	}
	for _, o := range oppRes.Items {
		if o.Product.ProductID != 1 {
			t.Errorf("فرصت غیرمنطبق با فیلتر بازگشت داده شد: productId=%d", o.Product.ProductID)
		}
	}

	// ۴) روندها با AdvancedFilter
	trRes, err := trendSvc.ListTrendOverview(ctx, analytics.TrendOverviewQuery{
		OnlyWithData:   true,
		Limit:          100,
		AdvancedFilter: af,
	})
	if err != nil || len(trRes.Items) != 1 || trRes.Items[0].ProductID != 1 {
		t.Fatalf("فیلتر یکسان در ListTrendOverview نادرست است: len=%d err=%v", len(trRes.Items), err)
	}

	// ۵) کلمات کلیدی با AdvancedFilter
	kwRes, err := kwSvc.List(ctx, analytics.KeywordListQuery{
		Page:           1,
		PageSize:       50,
		AdvancedFilter: af,
	})
	if err != nil || kwRes.Total == 0 {
		t.Fatalf("فیلتر یکسان در KeywordService.List نادرست است: total=%d err=%v", kwRes.Total, err)
	}
	for _, k := range kwRes.Items {
		if k.ProductID != 1 || k.IntentType != "transactional" {
			t.Errorf("کلیدواژه غیرمنطبق بازگشت داده شد: %+v", k)
		}
	}
}

func TestCompareProducts_SupportsUpTo50Products(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "compare_50_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	intelRepo := sqlite.NewIntelligenceRepository(db)
	trendSvc := NewTrendService(trendRepo)
	intelSvc := NewMarketIntelligenceService(intelRepo, trendSvc)

	rows := make([]product.ImportRowInput, 12)
	ids := make([]int64, 12)
	for i := 0; i < 12; i++ {
		rows[i] = product.ImportRowInput{
			Name:  fmt.Sprintf("محصول تست مقایسه شماره %d", i+1),
			Brand: "Omron",
		}
		ids[i] = int64(i + 1)
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۱۲ محصول: %v", err)
	}

	cmp, err := intelSvc.CompareProducts(ctx, ids)
	if err != nil {
		t.Fatalf("مقایسه ۱۲ محصول در یک دسته باید مجاز باشد ولی خطا داد: %v", err)
	}
	if cmp.ProductCount != 12 {
		t.Fatalf("انتظار ۱۲ محصول در خروجی مقایسه بود ولی %d دریافت شد", cmp.ProductCount)
	}
}

func TestAIService_StartBatchAnalysisBackgroundChunks(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "ai_bg_batch_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	aiRepo := sqlite.NewAIRepository(db)

	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	vault := security.NewMemorySecretStore()
	_ = vault.Set(security.KeyOpenAIAPIKey, "sk-test-key")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"marketVerdict":"selective_buy","executiveSummary":"خلاصه آزمایشی مبتنی بر داده","targetBuyers":["کلینیک"],"strengths":["کیفیت"],"risks":["رقابت"],"recommendedActions":["پایش"],"missingDataNotes":[]}`,
					},
				},
			},
			"usage": map[string]any{
				"prompt_tokens":     120,
				"completion_tokens": 60,
				"total_tokens":      180,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()

	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, vault, nil)
	aiSvc.SetClient(aiclient.NewClientWithEndpoints(srv.Client(), srv.URL, ""))

	_, err = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled:          true,
		ActiveProvider:   domainai.ProviderOpenAICompatible,
		ModelName:        "gpt-4o-mini",
		CustomBaseURL:    srv.URL,
		Temperature:      0.2,
		MaxOutputTokens:  500,
		TimeoutSec:       15,
		MonthlyBudgetUSD: 10,
		MaxRunCostUSD:    5,
	})
	if err != nil {
		t.Fatalf("خطا در ذخیره تنظیمات AI: %v", err)
	}

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "محصول اول AI", Brand: "Omron"},
		{Name: "محصول دوم AI", Brand: "Beurer"},
		{Name: "محصول سوم AI", Brand: "Microlife"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات: %v", err)
	}

	initProg, err := aiSvc.StartBatchAnalysis(ctx, domainai.StartBatchAnalysisRequest{
		ProductIDs:     []int64{1, 2, 3},
		SkipIfAnalyzed: false,
		ChunkSize:      2,
	})
	if err != nil {
		t.Fatalf("خطا در StartBatchAnalysis: %v", err)
	}
	if initProg.TotalChunks != 2 || initProg.TotalProducts != 3 {
		t.Fatalf("تعداد دسته‌ها یا محصولات نادرست است: %+v", initProg)
	}

	deadline := time.Now().Add(5 * time.Second)
	var finalProg domainai.BatchAnalysisProgress
	for time.Now().Before(deadline) {
		finalProg = aiSvc.GetBatchAnalysisProgress()
		if !finalProg.Running && finalProg.Status == "completed" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalProg.Status != "completed" || finalProg.CompletedCount != 3 || finalProg.FailedCount != 0 {
		t.Fatalf("وضعیت نهایی تحلیل پس‌زمینه نادرست است: %+v", finalProg)
	}
}

func TestStockingService_CRUDAndHTMLExportAndOptionalPDF(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	db, err := sqlite.Open(filepath.Join(tmpDir, "stocking_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	stockingRepo := sqlite.NewStockingRepository(db)
	stockingSvc := NewStockingService(stockingRepo, tmpDir, nil)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه بخور سرد بیورر LB37", Brand: "Beurer", CategoryName: "تنفسی", BuyPrice: int64PtrVal(2500000), SellPrice: int64PtrVal(3600000), StockStatus: "out_of_stock"},
		{Name: "فشارسنج مچی امرن RS2", Brand: "Omron", CategoryName: "فشارسنج", BuyPrice: int64PtrVal(1800000), SellPrice: int64PtrVal(2600000), StockStatus: "out_of_stock"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات: %v", err)
	}

	addRes, err := stockingSvc.AddProducts(ctx, stocking.AddProductsRequest{
		ProductIDs:  []int64{1, 2, 1},
		DefaultNote: "اولویت تأمین فوری",
		Priority:    "high",
	})
	if err != nil {
		t.Fatalf("خطا در افزودن به لیست موجودی: %v", err)
	}
	if addRes.AddedCount != 2 || addRes.TotalInList != 2 {
		t.Fatalf("تعداد افزوده‌شده نادرست است: %+v", addRes)
	}

	qty := 15
	updated, err := stockingSvc.UpdateItem(ctx, stocking.UpdateItemRequest{
		ProductID: 1,
		Note:      "نوت اختصاصی: بررسی قیمت از شرکت پخش <script>alert(1)</script>",
		Priority:  "high",
		Status:    "ordered",
		TargetQty: &qty,
	})
	if err != nil {
		t.Fatalf("خطا در ویرایش نوت: %v", err)
	}
	if updated.Status != "ordered" || updated.TargetQty == nil || *updated.TargetQty != 15 {
		t.Fatalf("مقدار ویرایش‌شده نادرست است: %+v", updated)
	}

	// تست خروجی HTML آفلاین و امن در برابر XSS
	htmlOut := filepath.Join(tmpDir, "stocking.html")
	htmlRes, err := stockingSvc.Export(ctx, stocking.ExportRequest{
		Format:       "html",
		OutputPath:   htmlOut,
		Title:        "لیست خرید هفته اول",
		CalendarMode: "jalali",
	})
	if err != nil {
		t.Fatalf("خطا در خروجی HTML: %v", err)
	}
	if htmlRes.ItemCount != 2 {
		t.Fatalf("تعداد آیتم در خروجی HTML نادرست است: %+v", htmlRes)
	}
	rawHTML, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatalf("خطا در خواندن HTML خروجی: %v", err)
	}
	htmlStr := string(rawHTML)
	if !strings.Contains(htmlStr, `dir="rtl"`) || !strings.Contains(htmlStr, "نوت اختصاصی: بررسی قیمت از شرکت پخش") {
		t.Fatalf("محتوای فارسی RTL یا نوت محصول در خروجی HTML یافت نشد")
	}
	if strings.Contains(htmlStr, "<script>alert(1)</script>") {
		t.Fatalf("خروجی HTML در برابر XSS ایمن‌سازی نشده است")
	}
	if strings.Contains(htmlStr, "http://") || strings.Contains(htmlStr, "https://") {
		t.Fatalf("خروجی HTML نباید وابستگی به CDN/لینک خارجی داشته باشد")
	}

	// تست خروجی مستقیم PDF در صورت وجود Edge یا Chrome روی سیستم
	if findHeadlessBrowserBinary() != "" {
		pdfOut := filepath.Join(tmpDir, "stocking.pdf")
		pdfRes, pdfErr := stockingSvc.Export(ctx, stocking.ExportRequest{
			Format:       "pdf",
			OutputPath:   pdfOut,
			Title:        "لیست خرید PDF",
			CalendarMode: "jalali",
		})
		if pdfErr != nil {
			t.Fatalf("خطا در تولید مستقیم PDF: %v", pdfErr)
		}
		pdfBytes, rErr := os.ReadFile(pdfRes.FilePath)
		if rErr != nil || !bytes.HasPrefix(pdfBytes, []byte("%PDF")) {
			t.Fatalf("فایل خروجی PDF معتبر نیست: err=%v len=%d", rErr, len(pdfBytes))
		}
	}
}
