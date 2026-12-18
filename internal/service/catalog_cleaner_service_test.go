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
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestCatalogCleanerService_Manual500BatchAPIScanAndFKSafeDeletion(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "cleaner_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	aiRepo := sqlite.NewAIRepository(db)
	errRepo := sqlite.NewErrorRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)
	cleaner := NewCatalogCleanerService(prodRepo, aiSvc, filepath.Join(root, "exports"), nil)

	// ۱. درج ۴ محصول (۲ محصول پزشکی معتبر + ۲ محصول نامرتبط اسکرپ‌شده)
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه فشارسنج بازویی امرن M3", Brand: "Omron", CategoryName: "تجهیزات خانگی", SourceSite: "med.ir"},
		{Name: "رژ لب مایع مات کالیستا شماره 12", Brand: "Callista", CategoryName: "آرایشی", SourceSite: "mix.ir"},
		{Name: "دستکش معاینه نیتریل بدون پودر سایز M", Brand: "Oppa", CategoryName: "مصرفی پزشکی", SourceSite: "med.ir"},
		{Name: "چای ساز برقی تفال مدل BJ551", Brand: "Tefal", CategoryName: "لوازم خانگی", SourceSite: "mix.ir"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ایجاد وابستگی‌های واقعی (کلیدواژه و خطا) روی محصول ۲ جهت تضمین حذف بدون خطای Foreign Key
	_, _ = kwSvc.ExtractBatch(ctx, true, 10)
	pid2 := int64(2)
	_, _ = errRepo.Record(ctx, ops.RecordErrorInput{
		ProductID:     &pid2,
		ProductName:   "رژ لب مایع مات کالیستا شماره 12",
		Stage:         "metrics_fetch",
		ErrorCategory: common.ErrCategoryNetwork,
		ErrorMessage:  "تست وابستگی FK",
	})

	// ۲. تست تولید بسته دستی و بررسی وجود پرامپت تخصصی و هر ۴ محصول
	batch, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber: 1,
		BatchSize:   500,
	})
	if err != nil || batch.ItemsInBatch != 4 || batch.TotalProducts != 4 || batch.TotalBatches != 1 {
		t.Fatalf("نتیجه بسته دستی نادرست است: %+v err=%v", batch, err)
	}
	if !strings.Contains(batch.PromptText, "رژ لب مایع مات") || !strings.Contains(batch.PromptText, "چای ساز برقی") {
		t.Fatal("پرامپت دستی باید شامل لیست محصولات باشد")
	}

	// ۳. تست پارس پاسخ دستی کپی‌شده با فرمت markdown ```json و یک شناسه ناموجود (9999)
	manualReply := "```json\n{\"delete\":[{\"id\":2,\"reason\":\"لوازم آرایشی نامرتبط\"},{\"id\":9999,\"reason\":\"ناموجود\"}]}\n```"
	preview, err := cleaner.PreviewManualRelevanceResponse(ctx, manualReply)
	if err != nil || preview.IrrelevantCount != 1 || preview.UnknownIDsCount != 1 || preview.Candidates[0].ProductID != 2 {
		t.Fatalf("پیش‌نمایش پاسخ دستی نادرست است: %+v err=%v", preview, err)
	}

	// ۴. حذف ایمن محصول ۲ و بررسی حفظ ۳ محصول دیگر و نبود خطای FK
	delRes, err := cleaner.DeleteIrrelevantProducts(ctx, []int64{2})
	if err != nil || delRes.DeletedCount != 1 {
		t.Fatalf("حذف محصول نامرتبط ناموفق بود: %+v err=%v", delRes, err)
	}
	remaining, _ := prodRepo.CountActive(ctx)
	if remaining != 3 {
		t.Fatalf("پس از حذف محصول ۲ باید ۳ محصول باقی بماند؛ remaining=%d", remaining)
	}

	// ۵. تست حالت API مستقیم با AutoDelete=true برای حذف محصول ۴ (چای‌ساز)
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": `{"delete":[{"id":4,"reason":"لوازم خانگی نامرتبط با تجهیزات پزشکی"}]}`}},
			},
			"usage": map[string]int{"prompt_tokens": 550, "completion_tokens": 45, "total_tokens": 595},
		})
	}))
	defer openAISrv.Close()

	aiSvc.SetClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_ = secrets.Set(security.KeyOpenAIAPIKey, "sk-cleaner-test")
	_, _ = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled: true, ActiveProvider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini",
		Temperature: 0.1, MaxOutputTokens: 1500, TimeoutSec: 30,
		MonthlyBudgetUSD: 10.0, MaxRunCostUSD: 2.0, InputPricePer1M: 0.15, OutputPricePer1M: 0.60,
	})

	apiScan, err := cleaner.RunAPIRelevanceScan(ctx, APIRelevanceScanRequest{
		BatchNumber: 1,
		BatchSize:   50,
		ChunkSize:   25,
		AutoDelete:  true,
	})
	if err != nil || apiScan.ScannedCount != 3 || apiScan.IrrelevantCount != 1 || apiScan.AutoDeletedCount != 1 {
		t.Fatalf("نتیجه پالایش API نادرست است: %+v err=%v", apiScan, err)
	}

	finalCount, _ := prodRepo.CountActive(ctx)
	if finalCount != 2 {
		t.Fatalf("در پایان باید فقط ۲ محصول پزشکی واقعی باقی مانده باشد؛ finalCount=%d", finalCount)
	}
}

func TestCatalogCleanerService_ReviewPersistencePageSkipAndKeep(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "cleaner_review_state_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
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
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)
	cleaner := NewCatalogCleanerService(prodRepo, aiSvc, filepath.Join(root, "exports"), nil)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج دیجیتال omron", Brand: "Omron", CategoryName: "تجهیزات پزشکی", SourceSite: "s1"},
		{Name: "ساعت مچی تزئینی فانتزی", Brand: "Gift", CategoryName: "اکسسوری", SourceSite: "s1"},
		{Name: "پالس اکسیمتر انگشتی", Brand: "Beurer", CategoryName: "تجهیزات پزشکی", SourceSite: "s1"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات: %v", err)
	}

	batch1, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber: 1,
		BatchSize:   20,
	})
	if err != nil || len(batch1.PromptProductIDs) != 3 || batch1.AllPageReviewed || batch1.PromptText == "" {
		t.Fatalf("پرامپت اولیه صفحه ۱ نادرست است: %+v err=%v", batch1, err)
	}

	importRes, err := cleaner.ImportManualRelevanceResponse(ctx, ManualRelevanceImportRequest{
		RawAIResponse:      `{"delete": [{"id": 2, "reason": "کالای غیردرمانی"}]}`,
		ReviewedProductIDs: batch1.PromptProductIDs,
	})
	if err != nil || importRes.IrrelevantCount != 1 || importRes.MarkedReviewedCount != 3 {
		t.Fatalf("نتیجه ثبت پاسخ دستی نادرست است: %+v err=%v", importRes, err)
	}

	batch1Again, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber:     1,
		BatchSize:       20,
		IncludeReviewed: false,
	})
	if err != nil || !batch1Again.AllPageReviewed || batch1Again.PromptText != "" || batch1Again.ItemsInBatch != 0 {
		t.Fatalf("صفحه بررسی‌شده نباید دوباره پرامپت بسازد: %+v err=%v", batch1Again, err)
	}

	state, err := cleaner.GetCatalogCleanerState(ctx)
	if err != nil || len(state.FlaggedCandidates) != 1 || state.FlaggedCandidates[0].ProductID != 2 {
		t.Fatalf("لیست علامت‌گذاری‌شده ذخیره‌شده نادرست است: %+v err=%v", state, err)
	}
	if state.Stats.TotalReviewed != 3 || state.Stats.TotalFlaggedIrrelevant != 1 || state.Stats.TotalKept != 2 {
		t.Fatalf("آمار بررسی‌ها نادرست است: %+v", state.Stats)
	}

	keepRes, err := cleaner.KeepIrrelevantProducts(ctx, []int64{2})
	if err != nil || keepRes.KeptCount != 1 {
		t.Fatalf("خطا در ثبت عدم حذف محصول: %+v err=%v", keepRes, err)
	}

	afterKeepState, err := cleaner.GetCatalogCleanerState(ctx)
	if err != nil || len(afterKeepState.FlaggedCandidates) != 0 || afterKeepState.Stats.TotalKept != 3 {
		t.Fatalf("پس از عدم حذف، محصول باید از صف حذف خارج و در حفظ‌شده‌ها ثبت شود: %+v err=%v", afterKeepState, err)
	}

	batch1Rerun, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber:     1,
		BatchSize:       20,
		IncludeReviewed: true,
	})
	if err != nil || batch1Rerun.ItemsInBatch != 3 || batch1Rerun.PromptText == "" {
		t.Fatalf("در حالت بررسی مجدد باید همه محصولات صفحه دوباره آماده شوند: %+v err=%v", batch1Rerun, err)
	}

	apiSkipRes, err := cleaner.RunAPIRelevanceScan(ctx, APIRelevanceScanRequest{
		BatchNumber:     1,
		BatchSize:       20,
		ChunkSize:       10,
		IncludeReviewed: false,
	})
	if err != nil || !apiSkipRes.AllPageReviewed || apiSkipRes.ScannedCount != 0 {
		t.Fatalf("اسکن API روی صفحه بررسی‌شده نباید بدون گزینه بررسی مجدد اجرا شود: %+v err=%v", apiSkipRes, err)
	}
}

func TestCatalogCleanerService_FrozenPagesDoNotShiftAfterDeletion(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "cleaner_frozen_pages_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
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
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)
	cleaner := NewCatalogCleanerService(prodRepo, aiSvc, filepath.Join(root, "exports"), nil)

	rows := make([]product.ImportRowInput, 0, 45)
	for i := 1; i <= 45; i++ {
		rows = append(rows, product.ImportRowInput{
			Name:         fmt.Sprintf("محصول تست شماره %d", i),
			Brand:        "TestBrand",
			CategoryName: "تجهیزات",
			SourceSite:   "s1",
		})
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۴۵ محصول تست: %v", err)
	}

	// ۱. ساخت صفحه‌بندی اولیه با اندازه ۲۰ -> باید ۳ صفحه (۲۰، ۲۰، ۵) شود
	p1, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber: 1,
		BatchSize:   20,
	})
	if err != nil || p1.TotalBatches != 3 || p1.PageTotal != 20 || p1.PromptProductIDs[0] != 1 || p1.PromptProductIDs[19] != 20 {
		t.Fatalf("صفحه‌بندی اولیه صفحه ۱ نادرست است: %+v err=%v", p1, err)
	}

	// ۲. ثبت نتیجه صفحه ۱ و حذف ۱۰ محصول (۱..۱۰)
	if _, err := cleaner.ImportManualRelevanceResponse(ctx, ManualRelevanceImportRequest{
		RawAIResponse:      `{"delete": [{"id": 1, "reason": "x"}, {"id": 2, "reason": "x"}, {"id": 3, "reason": "x"}, {"id": 4, "reason": "x"}, {"id": 5, "reason": "x"}, {"id": 6, "reason": "x"}, {"id": 7, "reason": "x"}, {"id": 8, "reason": "x"}, {"id": 9, "reason": "x"}, {"id": 10, "reason": "x"}]}`,
		ReviewedProductIDs: p1.PromptProductIDs,
	}); err != nil {
		t.Fatalf("خطا در ثبت بررسی صفحه ۱: %v", err)
	}
	if _, err := cleaner.DeleteIrrelevantProducts(ctx, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}); err != nil {
		t.Fatalf("خطا در حذف ۱۰ محصول صفحه ۱: %v", err)
	}

	// ۳. صفحه ۱ باید فقط ۱۰ محصول باقیمانده (۱۱..۲۰) را داشته باشد، کل صفحات ۳ بماند، و هیچ محصولی از صفحه ۲ وارد آن نشود
	p1After, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber:     1,
		BatchSize:       20,
		IncludeReviewed: false,
	})
	if err != nil || p1After.TotalBatches != 3 || p1After.PageTotal != 10 || !p1After.AllPageReviewed || p1After.PromptText != "" {
		t.Fatalf("صفحه ۱ نباید محصولی از صفحه ۲ دریافت کند و باید کامل‌شده باشد: %+v err=%v", p1After, err)
	}

	// ۴. صفحه ۲ باید دقیقاً همان ۲۰ محصول اولیه (۲۱..۴۰) را حفظ کرده باشد
	p2, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber: 2,
		BatchSize:   20,
	})
	if err != nil || p2.PageTotal != 20 || p2.PromptProductIDs[0] != 21 || p2.PromptProductIDs[19] != 40 {
		t.Fatalf("محتوای صفحه ۲ نباید پس از حذف در صفحه ۱ تغییر کند: %+v err=%v", p2, err)
	}

	// ۵. حذف کل باقیمانده صفحه ۱ (۱۱..۲۰) -> صفحه ۱ باید خالی بماند بدون کشیدن صفحه ۲ به صفحه ۱
	if _, err := cleaner.DeleteIrrelevantProducts(ctx, []int64{11, 12, 13, 14, 15, 16, 17, 18, 19, 20}); err != nil {
		t.Fatalf("خطا در حذف باقیمانده صفحه ۱: %v", err)
	}
	p1Empty, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber: 1,
		BatchSize:   20,
	})
	if err != nil || !p1Empty.PageEmptyDeleted || p1Empty.PageTotal != 0 || p1Empty.TotalBatches != 3 || p1Empty.PromptText != "" {
		t.Fatalf("صفحه ۱ پس از حذف همه اعضایش باید خالی بماند: %+v err=%v", p1Empty, err)
	}

	// ۶. افزودن ۵ محصول جدید نباید صفحات ۲ و ۳ را به‌هم بریزد و باید در صفحه ۴ قرار بگیرد
	newRows := make([]product.ImportRowInput, 0, 5)
	for i := 46; i <= 50; i++ {
		newRows = append(newRows, product.ImportRowInput{
			Name:         fmt.Sprintf("محصول جدید شماره %d", i),
			Brand:        "TestBrand",
			CategoryName: "تجهیزات",
			SourceSite:   "s1",
		})
	}
	if _, err := prodRepo.ImportBatch(ctx, newRows); err != nil {
		t.Fatalf("خطا در درج ۵ محصول جدید: %v", err)
	}
	p2Check, err := cleaner.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber: 2,
		BatchSize:   20,
	})
	if err != nil || p2Check.TotalBatches != 4 || p2Check.PageTotal != 20 || p2Check.PromptProductIDs[0] != 21 {
		t.Fatalf("صفحه ۲ بعد از ایمپورت جدید هم باید دست‌نخورده بماند و صفحه ۴ ایجاد شود: %+v err=%v", p2Check, err)
	}

	// ۷. صفحه‌بندی مجدد دستی باید ۳۰ محصول باقی‌مانده را در ۲ صفحه (۲۰ + ۱۰) مرتب کند
	rebuilt, err := cleaner.RebuildCleanerBatches(ctx, 20)
	if err != nil || rebuilt.TotalBatches != 2 || rebuilt.PageTotal != 20 || rebuilt.PromptProductIDs[0] != 21 {
		t.Fatalf("صفحه‌بندی مجدد دستی نادرست است: %+v err=%v", rebuilt, err)
	}
}

func TestCatalogCleanerService_APINextUnreviewedProgressionAndScanAll(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "cleaner_api_progression_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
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
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)
	cleaner := NewCatalogCleanerService(prodRepo, aiSvc, filepath.Join(root, "exports"), nil)

	rows := make([]product.ImportRowInput, 0, 14)
	for i := 1; i <= 14; i++ {
		rows = append(rows, product.ImportRowInput{
			Name:       fmt.Sprintf("محصول تست شماره %d", i),
			SourceSite: "s1",
		})
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۱۴ محصول تست: %v", err)
	}

	var sentPrompts []string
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
		sentPrompts = append(sentPrompts, userMsg)

		// در فراخوانی اول شناسه ۲ و در فراخوانی دوم شناسه ۷ را نامرتبط اعلام می‌کنیم
		respContent := `{"delete":[]}`
		if strings.Contains(userMsg, "ID:2 ") || strings.Contains(userMsg, `"id":2`) || strings.Contains(userMsg, "شماره 2") {
			respContent = `{"delete":[{"id":2,"reason":"نامرتبط ۱"}]}`
		} else if strings.Contains(userMsg, "شماره 7") {
			respContent = `{"delete":[{"id":7,"reason":"نامرتبط ۲"}]}`
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": respContent}},
			},
			"usage": map[string]int{"prompt_tokens": 200, "completion_tokens": 30, "total_tokens": 230},
		})
	}))
	defer openAISrv.Close()

	aiSvc.SetClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_ = secrets.Set(security.KeyOpenAIAPIKey, "sk-progression-test")
	_, _ = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled: true, ActiveProvider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini",
		Temperature: 0.1, MaxOutputTokens: 1500, TimeoutSec: 30,
		MonthlyBudgetUSD: 10.0, MaxRunCostUSD: 2.0, InputPricePer1M: 0.15, OutputPricePer1M: 0.60,
	})

	// اجرای ۱: ۵ محصول اول (۱..۵)
	res1, err := cleaner.RunAPIRelevanceScan(ctx, APIRelevanceScanRequest{
		BatchNumber:     1,
		BatchSize:       5,
		ChunkSize:       10,
		IncludeReviewed: false,
	})
	if err != nil || res1.ScannedCount != 5 || res1.IrrelevantCount != 1 || res1.Stats.TotalUnreviewed != 9 {
		t.Fatalf("اجرای اول باید ۵ محصول اول را بررسی کند و ۹ محصول بررسی‌نشده باقی بگذارد: %+v err=%v", res1, err)
	}

	// اجرای ۲ با همان پارامترها (حتی BatchNumber=1): باید خودکار سراغ محصولات ۶..۱۰ برود و ۱..۵ را تکراری نفرستد!
	res2, err := cleaner.RunAPIRelevanceScan(ctx, APIRelevanceScanRequest{
		BatchNumber:     1,
		BatchSize:       5,
		ChunkSize:       10,
		IncludeReviewed: false,
	})
	if err != nil || res2.ScannedCount != 5 || res2.IrrelevantCount != 1 || res2.Stats.TotalUnreviewed != 4 {
		t.Fatalf("اجرای دوم باید ۵ محصول بعدی (۶..۱۰) را بررسی کند و ۴ محصول بررسی‌نشده باقی بگذارد: %+v err=%v", res2, err)
	}
	if strings.Contains(sentPrompts[1], "شماره 1\n") || !strings.Contains(sentPrompts[1], "شماره 6") {
		t.Fatalf("اجرای دوم نباید محصولات ۱..۵ را دوباره بفرستد؛ prompt=%s", sentPrompts[1])
	}
	if len(res2.Candidates) != 2 {
		t.Fatalf("جدول نامرتبط‌ها باید هر ۲ محصول علامت‌خورده از اجراهای ۱ و ۲ را نگه دارد: len=%d", len(res2.Candidates))
	}

	// اجرای ۳ با ScanAllUnreviewed=true: باید تمام ۴ محصول باقی‌مانده (۱۱..۱۴) را یکجا بررسی کند
	res3, err := cleaner.RunAPIRelevanceScan(ctx, APIRelevanceScanRequest{
		ScanAllUnreviewed: true,
		ChunkSize:         10,
		IncludeReviewed:   false,
	})
	if err != nil || res3.ScannedCount != 4 || res3.Stats.TotalUnreviewed != 0 {
		t.Fatalf("اجرای ScanAllUnreviewed باید تمام ۴ محصول باقی‌مانده را تمام کند: %+v err=%v", res3, err)
	}

	// اجرای ۴: همه ۱۴ محصول بررسی شده‌اند
	res4, err := cleaner.RunAPIRelevanceScan(ctx, APIRelevanceScanRequest{
		BatchSize:       5,
		ChunkSize:       10,
		IncludeReviewed: false,
	})
	if err != nil || !res4.AllPageReviewed || res4.ScannedCount != 0 {
		t.Fatalf("پس از بررسی کامل کاتالوگ باید AllPageReviewed=true برگردد: %+v err=%v", res4, err)
	}
}