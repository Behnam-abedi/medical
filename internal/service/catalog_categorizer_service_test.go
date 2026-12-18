package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestCatalogCategorizerService_Phase4_ThresholdMultiCatBrandProposalsReviewTrackingAndUndo(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "phase4_categorizer_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	catRepo := sqlite.NewCategoryRepository(db)
	brandMaster := sqlite.NewBrandMasterRepository(db)
	stateRepo := sqlite.NewCategorizerStateRepository(db)

	svc := NewCatalogCategorizerService(prodRepo, catRepo, nil, nil)
	svc.SetBrandAndStateRepos(brandMaster, stateRepo)

	// ۱. ایجاد دسته‌بندی‌ها و برندهای تأییدشده و پیشنهادی
	catBP, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "فشارسنج", Status: "confirmed"})
	catHome, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "تجهیزات خانگی", Status: "confirmed"})
	_, _ = catRepo.Create(ctx, product.CreateCategoryInput{Name: "دسته پیشنهادی تاییدنشده", Status: "suggested"})
	_, _ = brandMaster.Create(ctx, product.CreateBrandInput{Name: "Omron", NameFA: "امرن", Status: "confirmed"})
	_, _ = brandMaster.Create(ctx, product.CreateBrandInput{Name: "PendingBrand", Status: "suggested"})

	_, err = prodRepo.ImportBatchWithMeta(ctx, product.ImportBatchMeta{
		FileName:                 "p4.csv",
		SkipAutoCreateCategories: true,
	}, []product.ImportRowInput{
		{Name: "فشارسنج بازویی امرن M3"},
		{Name: "تجهیز پزشکی مبهم برند جدید"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ۲. بررسی تزریق فقط دسته‌ها و برندهای confirmed به پرامپت دستی
	batch1, err := svc.BuildManualCategorizationBatch(ctx, ManualCategorizationBatchRequest{
		BatchNumber:       1,
		BatchSize:         500,
		UncategorizedOnly: true,
		IncludeReviewed:   false,
	})
	if err != nil {
		t.Fatalf("خطا در ساخت بسته دستی: %v", err)
	}
	if batch1.ItemsInBatch != 2 || len(batch1.ExistingCategories) != 2 || len(batch1.ExistingBrands) != 1 {
		t.Fatalf("تزریق دسته‌ها و برندهای تأییدشده نادرست است: cats=%v brands=%v items=%d", batch1.ExistingCategories, batch1.ExistingBrands, batch1.ItemsInBatch)
	}
	if strings.Contains(batch1.PromptText, "دسته پیشنهادی تاییدنشده") || strings.Contains(batch1.PromptText, "PendingBrand") {
		t.Fatal("موارد suggested نباید به‌عنوان تأییدشده در پرامپت تزریق شوند")
	}

	// ۳. پارس پاسخ ساختاریافته شامل یک مورد ≥۹۰٪ (چنددسته‌ای + برند تأییدشده) و یک مورد زیر ۹۰٪ با دسته و برند جدید
	rawJSON := `{
		"new_categories": ["تجهیزات تخصصی نوین"],
		"new_brands": ["NewMedBrand"],
		"items": [
			{
				"id": 1,
				"primary_category": "فشارسنج",
				"secondary_categories": ["تجهیزات خانگی"],
				"brand": "Omron",
				"category_confidence": 96,
				"brand_confidence": 97,
				"reason": ""
			},
			{
				"id": 2,
				"primary_category": "تجهیزات تخصصی نوین",
				"secondary_categories": [],
				"brand": "NewMedBrand",
				"category_confidence": 78,
				"brand_confidence": 81,
				"reason": "عنوان محصول مبهم است"
			}
		]
	}`

	preview, err := svc.PreviewManualCategorizationResponse(ctx, rawJSON)
	if err != nil {
		t.Fatalf("خطا در پیش‌نمایش پاسخ AI: %v", err)
	}
	if preview.AutoApplyReadyCount != 1 || preview.ManualReviewCount != 1 {
		t.Fatalf("تفکیک آستانه ۹۰٪ نادرست است: ready=%d manual=%d", preview.AutoApplyReadyCount, preview.ManualReviewCount)
	}
	if !preview.Items[0].AutoApplyEligible || preview.Items[1].AutoApplyEligible || !preview.Items[1].NeedsManualReview {
		t.Fatalf("پرچم‌های آستانه ۹۰٪ نادرست است: item0=%+v item1=%+v", preview.Items[0], preview.Items[1])
	}

	// ۴. اعمال مورد ≥۹۰٪ (چنددسته‌ای + برند) و ارسال مورد دوم به صف بررسی دستی
	applyRes, err := svc.ApplyCategorization(ctx, []CategorizationApplyItem{
		{
			ProductID:           preview.Items[0].ProductID,
			CategoryName:        preview.Items[0].TargetCategory,
			SecondaryCategories: preview.Items[0].SecondaryCategories,
			BrandName:           preview.Items[0].TargetBrand,
			CategoryConfidence:  preview.Items[0].CategoryConfidence,
			BrandConfidence:     preview.Items[0].BrandConfidence,
			Source:              "ai_auto",
		},
	})
	if err != nil || applyRes.UpdatedProductsCount != 1 || applyRes.UpdatedBrandsCount != 1 {
		t.Fatalf("اعمال مورد ≥۹۰٪ ناموفق بود: %+v err=%v", applyRes, err)
	}

	queued, err := svc.QueueManualReviewItems(ctx, "manual", []CategorizationPreviewItem{preview.Items[1]})
	if err != nil || queued != 1 {
		t.Fatalf("ذخیره در صف بررسی دستی ناموفق بود: queued=%d err=%v", queued, err)
	}

	// بررسی اینکه محصول ۱ هر دو دسته (اصلی + فرعی) و برند Omron و وضعیت reviewed را گرفته است
	det1, err := prodRepo.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("خطا در GetByID محصول ۱: %v", err)
	}
	if len(det1.Categories) != 2 || det1.Product.CategoryID == nil || *det1.Product.CategoryID != catBP.ID ||
		det1.Product.Brand != "Omron" || det1.Product.BrandID == nil || det1.Product.AICatBrandStatus != "reviewed" {
		t.Fatalf("نتیجه اعمال چنددسته‌ای و برند روی محصول ۱ کامل نیست: prod=%+v cats=%+v", det1.Product, det1.Categories)
	}
	_ = catHome

	// بررسی اینکه دسته و برند جدید محصول ۲ فقط به‌صورت suggested ثبت شده‌اند (نه confirmed)
	allCats, _ := catRepo.ListWithCounts(ctx)
	foundSuggestedCat := false
	for _, c := range allCats {
		if c.Name == "تجهیزات تخصصی نوین" {
			if c.Status != "suggested" || c.IsConfirmed {
				t.Fatalf("دسته جدید صف بررسی دستی نباید خودکار confirmed شود: %+v", c)
			}
			foundSuggestedCat = true
		}
	}
	if !foundSuggestedCat {
		t.Fatal("دسته جدید محصول ۲ باید به‌صورت suggested ثبت شده باشد")
	}

	// ۵. بررسی عدم ارسال تکراری محصولات بررسی‌شده در بسته بعدی (IncludeReviewed=false -> ۰ محصول؛ IncludeReviewed=true -> ۲ محصول)
	batchNext, err := svc.BuildManualCategorizationBatch(ctx, ManualCategorizationBatchRequest{
		BatchNumber:       1,
		BatchSize:         500,
		UncategorizedOnly: false,
		IncludeReviewed:   false,
	})
	if err != nil || batchNext.ItemsInBatch != 0 {
		t.Fatalf("محصولات بررسی‌شده و صف دستی نباید دوباره بدون درخواست ارسال شوند: items=%d err=%v", batchNext.ItemsInBatch, err)
	}
	batchReReview, err := svc.BuildManualCategorizationBatch(ctx, ManualCategorizationBatchRequest{
		BatchNumber:       1,
		BatchSize:         500,
		UncategorizedOnly: false,
		IncludeReviewed:   true,
	})
	if err != nil || batchReReview.ItemsInBatch != 2 {
		t.Fatalf("با IncludeReviewed=true باید هر ۲ محصول برگردند: items=%d err=%v", batchReReview.ItemsInBatch, err)
	}

	// ۶. تأیید پیشنهاد محصول ۲ از صف بررسی دستی
	proposals, err := svc.ListPendingProposals(ctx, 50)
	if err != nil || len(proposals) != 1 || proposals[0].ProductID != 2 {
		t.Fatalf("صف بررسی دستی باید دقیقاً ۱ پیشنهاد برای محصول ۲ داشته باشد: %+v err=%v", proposals, err)
	}
	if _, err := svc.ApproveProposals(ctx, []int64{proposals[0].ID}); err != nil {
		t.Fatalf("تأیید پیشنهاد صف دستی ناموفق بود: %v", err)
	}
	det2, _ := prodRepo.GetByID(ctx, 2)
	if det2.Product.Brand != "NewMedBrand" || det2.CategoryName != "تجهیزات تخصصی نوین" || det2.Product.AICatBrandStatus != "reviewed" {
		t.Fatalf("پس از تأیید صف دستی، دسته و برند محصول ۲ باید اعمال شوند: %+v", det2)
	}

	// ۷. بررسی تاریخچه تغییرات و بازگردانی (Undo) برای محصول ۱
	hist, err := svc.ListChangeHistory(ctx, 50)
	if err != nil || len(hist) != 2 {
		t.Fatalf("تاریخچه باید ۲ تغییر ثبت کرده باشد: len=%d err=%v", len(hist), err)
	}
	var prod1HistID int64
	for _, h := range hist {
		if h.ProductID == 1 {
			prod1HistID = h.ID
			break
		}
	}
	if prod1HistID == 0 {
		t.Fatal("رکورد تاریخچه محصول ۱ یافت نشد")
	}
	if err := svc.UndoChange(ctx, prod1HistID); err != nil {
		t.Fatalf("خطا در UndoChange محصول ۱: %v", err)
	}
	det1AfterUndo, _ := prodRepo.GetByID(ctx, 1)
	if det1AfterUndo.Product.CategoryID != nil || len(det1AfterUndo.Categories) != 0 ||
		det1AfterUndo.Product.Brand != "" || det1AfterUndo.Product.BrandID != nil ||
		det1AfterUndo.Product.AICatBrandStatus != "unreviewed" {
		t.Fatalf("پس از Undo باید محصول ۱ دقیقاً به وضعیت اولیه بدون دسته و بدون برند برگردد: prod=%+v cats=%+v", det1AfterUndo.Product, det1AfterUndo.Categories)
	}
}

func TestCatalogCategorizerService_APIScanAllAndCumulativeCategoryInjectionAcrossChunksAndRuns(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "categorizer_cumulative_chunks_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	catRepo := sqlite.NewCategoryRepository(db)
	brandMaster := sqlite.NewBrandMasterRepository(db)
	stateRepo := sqlite.NewCategorizerStateRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	aiRepo := sqlite.NewAIRepository(db)

	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)

	svc := NewCatalogCategorizerService(prodRepo, catRepo, aiSvc, nil)
	svc.SetBrandAndStateRepos(brandMaster, stateRepo)

	rows := make([]product.ImportRowInput, 0, 25)
	for i := 1; i <= 25; i++ {
		rows = append(rows, product.ImportRowInput{
			Name: fmt.Sprintf("تجهیز پزشکی شماره %d", i),
		})
	}
	if _, err := prodRepo.ImportBatchWithMeta(ctx, product.ImportBatchMeta{
		FileName:                 "all_cats.csv",
		SkipAutoCreateCategories: true,
	}, rows); err != nil {
		t.Fatalf("خطا در درج ۲۵ محصول تست: %v", err)
	}

	var receivedPrompts []string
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
		receivedPrompts = append(receivedPrompts, userMsg)

		// تکه اول دسته اصلی «تجهیزات تنفسی» و دسته فرعی «مراقبت خانگی» را می‌سازد
		callIdx := len(receivedPrompts)
		catPrimary := "تجهیزات تنفسی"
		catSec := "مراقبت خانگی"
		startID := (callIdx-1)*10 + 1
		endID := startID + 9
		if endID > 25 {
			endID = 25
		}
		items := make([]map[string]any, 0, 10)
		for id := startID; id <= endID; id++ {
			items = append(items, map[string]any{
				"id":                   id,
				"primary_category":     catPrimary,
				"secondary_categories": []string{catSec},
				"brand":                "Omron",
				"category_confidence":  95,
				"brand_confidence":     95,
				"reason":               "",
			})
		}
		payload, _ := json.Marshal(map[string]any{
			"new_categories": []string{catPrimary, catSec},
			"new_brands":     []string{"Omron"},
			"items":          items,
		})

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": string(payload)}},
			},
			"usage": map[string]int{"prompt_tokens": 300, "completion_tokens": 80, "total_tokens": 380},
		})
	}))
	defer openAISrv.Close()

	aiSvc.SetClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_ = secrets.Set(security.KeyOpenAIAPIKey, "sk-cat-chunks-test")
	_, _ = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled: true, ActiveProvider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini",
		Temperature: 0.1, MaxOutputTokens: 1500, TimeoutSec: 30,
		MonthlyBudgetUSD: 10.0, MaxRunCostUSD: 2.0, InputPricePer1M: 0.15, OutputPricePer1M: 0.60,
	})

	// اجرای یکجا روی کل ۲۵ محصول در ۳ تکه ۱۰تایی با AutoApply=true و AutoApproveNewHighConfidence=true
	res, err := svc.RunAPICategorization(ctx, APICategorizationRequest{
		ScanAllUnreviewed:            true,
		ChunkSize:                    10,
		UncategorizedOnly:            true,
		IncludeReviewed:              false,
		AutoApply:                    true,
		AutoApproveNewHighConfidence: true,
	})
	if err != nil {
		t.Fatalf("خطا در اجرای RunAPICategorization: %v", err)
	}
	if res.ScannedCount != 25 || res.ChunksProcessed != 3 || res.AutoAppliedCount != 25 || res.CreatedCategoriesCount != 2 {
		t.Fatalf("باید هر ۲۵ محصول متصل و ۲ دسته جدید ایجاد شوند: %+v", res)
	}
	// بررسی اینکه تکه دوم و سوم هر دو دسته‌های ایجادشده در تکه اول (اصلی + فرعی) را در پرامپت دریافت کرده‌اند
	if len(receivedPrompts) != 3 {
		t.Fatalf("انتظار ۳ فراخوانی تکه بود ولی %d ثبت شد", len(receivedPrompts))
	}
	if !strings.Contains(receivedPrompts[1], "تجهیزات تنفسی") || !strings.Contains(receivedPrompts[1], "مراقبت خانگی") {
		t.Fatalf("تکه ۲ باید دسته‌های اصلی و فرعی ایجادشده در تکه ۱ را دریافت کند تا دسته تکراری نسازد؛ prompt2=%s", receivedPrompts[1])
	}
	if !strings.Contains(receivedPrompts[2], "تجهیزات تنفسی") || !strings.Contains(receivedPrompts[2], "مراقبت خانگی") {
		t.Fatalf("تکه ۳ نیز باید دسته‌های قبلی را دریافت کند؛ prompt3=%s", receivedPrompts[2])
	}

	// بررسی اینکه تمام ۲۵ محصول در دیتابیس وضعیت reviewed گرفته و دسته‌ها ایجاد شده‌اند
	statsAfter, err := svc.GetReviewStats(ctx)
	if err != nil || statsAfter.UnreviewedCount != 0 || statsAfter.ReviewedCount != 25 {
		t.Fatalf("پس از اسکن کامل، هر ۲۵ محصول باید دسته‌بندی قطعی شده باشند: %+v err=%v", statsAfter, err)
	}

	// بررسی بازیابی آیتم‌های سالم در صورت بریده شدن انتهای JSON طولانی
	truncatedJSON := `{"new_categories":["گوشی پزشکی"],"items":[{"id":1,"primary_category":"گوشی پزشکی","category_confidence":95},{"id":2,"primary_category":"گوشی پزشکی","category_confidence":92},{"id":3,"primary_ca`
	salvaged, sErr := aiclient.ParseCategorizationResponse(truncatedJSON)
	if sErr != nil || len(salvaged.Assignments) != 2 {
		t.Fatalf("پارس بازیابی JSON بریده‌شده باید ۲ آیتم سالم اول را استخراج کند: len=%d err=%v", len(salvaged.Assignments), sErr)
	}
}
