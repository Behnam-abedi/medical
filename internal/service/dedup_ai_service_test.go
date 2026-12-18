package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestDedupAIService_PreviewAutoExecuteConfidenceGuardAndUndo(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "dedup_ai_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	dedupRepo := sqlite.NewDedupRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	aiRepo := sqlite.NewAIRepository(db)

	dedupSvc := NewDedupService(dedupRepo)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	secrets := security.NewMemorySecretStore()
	aiSvc := NewAIService(aiRepo, prodRepo, scoringRepo, kwRepo, trendSvc, brandSvc, secrets, nil)
	dedupAISvc := NewDedupAIService(dedupRepo, aiSvc, nil)

	// ۱. درج ۲ جفت مشابه:
	// جفت اول: دقیقاً یکسان (فشارسنج امرن M3) -> باید ادغام شود
	// جفت دوم: سایز متفاوت (دستکش نیتریل M در برابر L) -> باید رد شود
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج بازویی امرن مدل M3", Brand: "Omron", SourceSite: "site1.ir"},
		{Name: "دستگاه فشارسنج بازویی امرن M3", Brand: "Omron", SourceSite: "site2.ir"},
		{Name: "دستکش معاینه نیتریل بدون پودر اوپا سایز M", Brand: "Oppa", SourceSite: "site1.ir"},
		{Name: "دستکش معاینه نیتریل بدون پودر اوپا سایز L", Brand: "Oppa", SourceSite: "site2.ir"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	// ۲. اجرای اسکن تشابه‌یابی برای پر کردن صف کاندیداها
	scanRes, err := dedupSvc.ScanDuplicates(ctx, product.DedupScanOptions{MinSimilarity: 0.65, MaxCandidates: 50})
	if err != nil || scanRes.PendingTotal < 2 {
		t.Fatalf("اسکن تشابه‌یابی باید حداقل ۲ جفت کاندیدا پیدا می‌کرد: %+v err=%v", scanRes, err)
	}

	pendingList, err := dedupRepo.ListPendingCandidates(ctx, 1, 20)
	if err != nil || len(pendingList.Items) < 2 {
		t.Fatalf("خطا در خواندن صف کاندیداها: %+v err=%v", pendingList, err)
	}

	var omronCandID, gloveCandID int64
	for _, c := range pendingList.Items {
		if c.ProductA.Brand == "Omron" && c.ProductB.Brand == "Omron" {
			omronCandID = c.ID
		}
		if c.ProductA.Brand == "Oppa" && c.ProductB.Brand == "Oppa" {
			gloveCandID = c.ID
		}
	}
	if omronCandID == 0 || gloveCandID == 0 {
		t.Fatalf("کاندیداهای مورد انتظار یافت نشدند: omron=%d glove=%d", omronCandID, gloveCandID)
	}

	// ۳. سرور شبیه‌ساز OpenAI: جفت امرن -> merge با اطمینان ۹۷٪؛ جفت دستکش -> reject با اطمینان ۹۹٪
	mockContent := fmt.Sprintf(
		`{"decisions":[{"candidate_id":%d,"action":"merge","keep":"A","confidence":97,"reason":"دقیقاً یکسان (Omron M3)"},{"candidate_id":%d,"action":"reject","keep":"A","confidence":99,"reason":"تفاوت سایز M و L"}]}`,
		omronCandID, gloveCandID,
	)
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": mockContent}}},
			"usage":   map[string]int{"prompt_tokens": 480, "completion_tokens": 90, "total_tokens": 570},
		})
	}))
	defer openAISrv.Close()

	aiSvc.SetClient(aiclient.NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, ""))
	_ = secrets.Set(security.KeyOpenAIAPIKey, "sk-dedup-ai-test")
	_, _ = aiSvc.SaveSettings(ctx, domainai.Settings{
		Enabled: true, ActiveProvider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini",
		Temperature: 0.1, MaxOutputTokens: 2000, TimeoutSec: 30,
		MonthlyBudgetUSD: 10.0, MaxRunCostUSD: 2.0, InputPricePer1M: 0.15, OutputPricePer1M: 0.60,
	})

	// ۴. تست حالت پیش‌نمایش (AutoExecute: false) -> صف نباید تغییر کند
	previewRes, err := dedupAISvc.RunAIDedupReview(ctx, AIDedupReviewRequest{
		MaxCandidates:  20,
		ChunkSize:      10,
		MinConfidence:  85,
		AutoExecute:    false,
		ExecuteRejects: true,
	})
	if err != nil || previewRes.ReviewedCount != 2 || previewRes.SuggestedMergeCount != 1 || previewRes.SuggestedRejectCount != 1 || previewRes.ExecutedMergeCount != 0 {
		t.Fatalf("نتیجه پیش‌نمایش AI نادرست است: %+v err=%v", previewRes, err)
	}
	stillPending, _ := dedupRepo.CountPendingCandidates(ctx)
	if stillPending != scanRes.PendingTotal {
		t.Fatalf("در حالت پیش‌نمایش نباید تغییری در صف اعمال شود: before=%d after=%d", scanRes.PendingTotal, stillPending)
	}

	// ۵. تست حالت اجرای خودکار (AutoExecute: true) -> ۱ ادغام + ۱ رد + حفظ تاریخچه برای Undo
	execRes, err := dedupAISvc.RunAIDedupReview(ctx, AIDedupReviewRequest{
		MaxCandidates:  20,
		ChunkSize:      10,
		MinConfidence:  85,
		AutoExecute:    true,
		ExecuteRejects: true,
	})
	if err != nil || execRes.ExecutedMergeCount != 1 || execRes.ExecutedRejectCount != 1 || execRes.FailedCount != 0 {
		t.Fatalf("نتیجه اجرای خودکار AI نادرست است: %+v err=%v", execRes, err)
	}

	activeCount, _ := prodRepo.CountActive(ctx)
	if activeCount != 3 {
		t.Fatalf("پس از ادغام جفت امرن و رد جفت دستکش باید دقیقاً ۳ محصول فعال بماند: active=%d", activeCount)
	}

	// ۶. تضمین قابلیت بازگشت ادغام خودکار AI (Undo Merge)
	history, err := dedupRepo.ListMergeHistory(ctx, 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("تاریخچه ادغام باید ۱ رکورد داشته باشد: len=%d err=%v", len(history), err)
	}
	if err := dedupRepo.RevertMerge(ctx, history[0].ID); err != nil {
		t.Fatalf("بازگردانی (Undo) ادغام انجام‌شده توسط AI ناموفق بود: %v", err)
	}
	activeAfterUndo, _ := prodRepo.CountActive(ctx)
	if activeAfterUndo != 4 {
		t.Fatalf("پس از Undo باید دوباره ۴ محصول فعال وجود داشته باشد: active=%d", activeAfterUndo)
	}
}