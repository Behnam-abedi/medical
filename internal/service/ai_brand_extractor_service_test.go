package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestAIBrandExtractorService_UnifiesBrandsCountsProductsAndEliminatesZeroGhostRows(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "ai_brand_extractor_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	brandMaster := sqlite.NewBrandMasterRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	aiRepo := sqlite.NewAIRepository(db)

	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)
	extractor := NewAIBrandExtractorService(brandMaster, aiSvc, nil)

	// ۱. درج ۶ محصول بدون ستون برند (مشابه سناریوی واقعی کاربر)
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه فشارسنج بازویی امرن مدل M3"},
		{Name: "فشارسنج مچی دیجیتال Omron RS2"},
		{Name: "نبولایزر کمپرسوری عمرون مدل C28"},
		{Name: "سرنگ انسولین یکبار مصرف سوپا ۱ سی‌سی"},
		{Name: "آنژیوکت آبی Supa بسته ۱۰۰ عددی"},
		{Name: "آبسلانگ چوبی معاینه بسته ۱۰۰ عددی"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات بدون برند: %v", err)
	}

	// حتی اگر کاربر ابتدا روی AnalyzeBrandsBatch سنتی بزند، نباید ۲۱ برند کاذب ۰ محصوله لیست را پر کند
	_, _ = brandSvc.AnalyzeBrandsBatch(ctx, 100)
	aggBefore, err := brandSvc.ListBrandAnalytics(ctx, analytics.BrandListQuery{Limit: 100})
	if err != nil {
		t.Fatalf("خطا در ListBrandAnalytics پیش از AI: %v", err)
	}
	if aggBefore.TotalBrands != 0 {
		t.Fatalf("پیش از ثبت برند واقعی نباید برندهای کاذب ۰ محصوله نمایش داده شوند؛ total=%d brands=%+v", aggBefore.TotalBrands, aggBefore.Brands)
	}

	// ۲. سرور شبیه‌ساز AI که املای متفاوت (امرن / Omron / عمرون و سوپا / Supa) برمی‌گرداند و برای محصول ۶ برند نمی‌سازد
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		userMsg := ""
		for _, m := range body.Messages {
			if m.Role == "user" {
				userMsg = m.Content
			}
		}

		items := make([]map[string]any, 0)
		if strings.Contains(userMsg, "1 |") {
			items = append(items,
				map[string]any{"id": 1, "brand": "امرن", "brand_fa": "امرن"},
				map[string]any{"id": 2, "brand": "Omron", "brand_fa": "امرن"},
				map[string]any{"id": 3, "brand": "عمرون", "brand_fa": "امرن"},
			)
		}
		if strings.Contains(userMsg, "4 |") {
			items = append(items,
				map[string]any{"id": 4, "brand": "Supa", "brand_fa": "سوپا"},
				map[string]any{"id": 5, "brand": "سوپا", "brand_fa": "سوپا"},
				map[string]any{"id": 6, "brand": "بدون برند", "brand_fa": ""},
			)
		}
		rawItems, _ := json.Marshal(map[string]any{"items": items})

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": string(rawItems)}},
			},
			"usage": map[string]int{"prompt_tokens": 300, "completion_tokens": 60, "total_tokens": 360},
		})
	}))
	defer openAISrv.Close()

	aiSvc.SetClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_ = secrets.Set(security.KeyOpenAIAPIKey, "sk-brand-extract-test")
	_, _ = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled: true, ActiveProvider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini",
		Temperature: 0.1, MaxOutputTokens: 1500, TimeoutSec: 30,
		MonthlyBudgetUSD: 10.0, MaxRunCostUSD: 2.0, InputPricePer1M: 0.15, OutputPricePer1M: 0.60,
	})

	// ۳. اجرای اسکن هوشمند برند روی کل کاتالوگ در ۲ تکه
	scanRes, err := extractor.RunAPIScan(ctx, APIBrandScanRequest{
		ScanAllUnreviewed: true,
		ChunkSize:         15,
	})
	if err != nil {
		t.Fatalf("خطا در اجرای RunAPIScan: %v", err)
	}
	if scanRes.ScannedCount != 6 || scanRes.AssignedCount != 5 || scanRes.NoBrandCount != 1 || scanRes.CreatedBrandsCount != 2 {
		t.Fatalf("نتیجه اسکن برند نادرست است: %+v", scanRes)
	}
	if scanRes.Stats.UnreviewedNoBrand != 0 {
		t.Fatalf("تمام محصولات باید بررسی‌شده باشند؛ unreviewed=%d", scanRes.Stats.UnreviewedNoBrand)
	}

	// ۴. بررسی تجمیع دقیق محصولات در صفحه برندها (Omron -> ۳ محصول، Supa -> ۲ محصول، بدون ردیف «بدون برند»)
	aggAfter, err := brandSvc.ListBrandAnalytics(ctx, analytics.BrandListQuery{Limit: 100})
	if err != nil {
		t.Fatalf("خطا در ListBrandAnalytics پس از AI: %v", err)
	}
	if aggAfter.TotalBrands != 2 {
		t.Fatalf("باید دقیقاً ۲ برند یکتا (Omron و Supa) وجود داشته باشد؛ got=%d (%+v)", aggAfter.TotalBrands, aggAfter.Brands)
	}
	if aggAfter.Brands[0].BrandName != "Omron" || aggAfter.Brands[0].ProductCount != 3 {
		t.Fatalf("برند اول باید Omron با ۳ محصول باشد؛ got=%+v", aggAfter.Brands[0])
	}
	if aggAfter.Brands[1].BrandName != "Supa" || aggAfter.Brands[1].ProductCount != 2 {
		t.Fatalf("برند دوم باید Supa با ۲ محصول باشد؛ got=%+v", aggAfter.Brands[1])
	}

	// ۵. بررسی واکشی لیست محصولات هر برند برای نمایش در مودال BrandProductsModal
	omronProds, err := prodRepo.List(ctx, product.ProductListQuery{Brand: "Omron", Page: 1, PageSize: 20})
	if err != nil || omronProds.Total != 3 {
		t.Fatalf("فیلتر محصولات برند Omron باید هر ۳ محصول را برگرداند: total=%d err=%v", omronProds.Total, err)
	}
	supaProds, err := prodRepo.List(ctx, product.ProductListQuery{Brand: "Supa", Page: 1, PageSize: 20})
	if err != nil || supaProds.Total != 2 {
		t.Fatalf("فیلتر محصولات برند Supa باید هر ۲ محصول را برگرداند: total=%d err=%v", supaProds.Total, err)
	}
}
