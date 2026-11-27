package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domainai "medmarket-intelligence/internal/domain/ai"
)

func f64(v float64) *float64 { return &v }

func TestClient_OpenAIAndGeminiAndCompatibleProviders(t *testing.T) {
	validJSON := `{"marketVerdict":"strong_buy","executiveSummary":"تقاضای بالا و حاشیه سود مطلوب.","targetBuyers":["مصرف‌کننده خانگی"],"strengths":["رشد صعودی"],"risks":["نوسان نرخ ارز"],"recommendedActions":["تأمین موجودی"],"missingDataNotes":[]}`

	// ۱. تست OpenAI
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test-openai" {
			t.Errorf("هدر Authorization نادرست بود: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": validJSON}},
			},
			"usage": map[string]int{"prompt_tokens": 420, "completion_tokens": 180, "total_tokens": 600},
		})
	}))
	defer openAISrv.Close()

	// ۲. تست Gemini (بررسی ارسال کلید در هدر x-goog-api-key و نه در URL)
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "gem-secret") {
			t.Error("کلید Gemini هرگز نباید در Query String قرار گیرد")
		}
		if r.Header.Get("x-goog-api-key") != "gem-secret-key" {
			t.Errorf("هدر x-goog-api-key نادرست بود: %s", r.Header.Get("x-goog-api-key"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]string{{"text": "```json\n" + validJSON + "\n```"}}}},
			},
			"usageMetadata": map[string]int{"promptTokenCount": 380, "candidatesTokenCount": 160, "totalTokenCount": 540},
		})
	}))
	defer geminiSrv.Close()

	client := NewClientWithEndpoints(openAISrv.Client(), openAISrv.URL, geminiSrv.URL)

	resOAI, err := client.Complete(context.Background(), CompletionRequest{
		Provider:        domainai.ProviderOpenAI,
		ModelName:       "gpt-4o-mini",
		APIKey:          "sk-test-openai",
		SystemPrompt:    SystemPrompt,
		UserPrompt:      "{}",
		Temperature:     0.2,
		MaxOutputTokens: 500,
	})
	if err != nil || resOAI.TotalTokens != 600 {
		t.Fatalf("خطا در OpenAI Complete: res=%+v err=%v", resOAI, err)
	}

	resGem, err := client.Complete(context.Background(), CompletionRequest{
		Provider:        domainai.ProviderGemini,
		ModelName:       "gemini-2.5-flash",
		APIKey:          "gem-secret-key",
		SystemPrompt:    SystemPrompt,
		UserPrompt:      "{}",
		Temperature:     0.2,
		MaxOutputTokens: 500,
	})
	if err != nil || resGem.TotalTokens != 540 {
		t.Fatalf("خطا در Gemini Complete: res=%+v err=%v", resGem, err)
	}

	// بررسی پارس JSON با بلوک ```json و قفل ضدداده‌سازی برای محصول بدون داده کافی
	parsedGood, err := ParseStructuredResponse(resGem.RawText, domainai.ProductContextPayload{
		DemandScore:    f64(78),
		DataConfidence: 75,
	})
	if err != nil || parsedGood.MarketVerdict != domainai.VerdictStrongBuy {
		t.Fatalf("پارس پاسخ معتبر ناموفق بود: %+v err=%v", parsedGood, err)
	}

	// قفل ایمنی: اگر محصول داده کافی ندارد، حتی اگر مدل strong_buy بدهد، خروجی به insufficient_data محدود می‌شود
	parsedGuard, err := ParseStructuredResponse(resGem.RawText, domainai.ProductContextPayload{
		DemandScore:      nil,
		DataConfidence:   15,
		MissingDataFlags: []string{"حجم جستجوی ماهانه ثبت نشده است"},
	})
	if err != nil || parsedGuard.MarketVerdict != domainai.VerdictInsufficientData || len(parsedGuard.MissingDataNotes) == 0 {
		t.Fatalf("قفل ایمنی ضدتخیل برای داده ناکافی عمل نکرد: %+v err=%v", parsedGuard, err)
	}
}

func TestPricing_TokenEstimateAndCostCalculation(t *testing.T) {
	faTokens := EstimateTextTokens("دستگاه فشارسنج بازویی دیجیتال امرن با حافظه ۶۰ نفره")
	if faTokens < 20 {
		t.Errorf("تخمین توکن متن فارسی بیش از حد پایین است: %d", faTokens)
	}
	cost := CalculateCostUSD(1000, 500, 0.15, 0.60)
	// (1000/1e6)*0.15 + (500/1e6)*0.60 = 0.00015 + 0.00030 = 0.00045
	if cost != 0.00045 {
		t.Errorf("محاسبه هزینه دلاری دقیق نیست: expected=0.00045 got=%f", cost)
	}
}