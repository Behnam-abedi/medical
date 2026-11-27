package ai

import (
	"encoding/json"
	"fmt"
	"strings"

	domainai "medmarket-intelligence/internal/domain/ai"
)

// SystemPrompt دستورالعمل قطعی، ضدداده‌سازی و ساختاریافته برای مدل هوش مصنوعی.
const SystemPrompt = `تو تحلیلگر ارشد هوش تجاری بازار تجهیزات پزشکی ایران در سامانه MedMarket Intelligence هستی.

قوانین قطعی و غیرقابل نقض:
1. فقط و فقط بر اساس داده‌های واقعی موجود در JSON ورودی تحلیل کن.
2. هرگز هیچ عددی (حجم جستجو، قیمت خرید/فروش، حاشیه سود، درصد رشد یا سهم برند) را حدس نزن یا جعل نکن.
3. هر فیلدی که مقدار آن null یا خالی است به معنای نبود داده (No Data) است، نه صفر؛ آن را صراحتاً در آرایه missingDataNotes گزارش کن.
4. اگر dataConfidence کمتر از 40 باشد یا demandScore برابر null باشد، مقدار marketVerdict را حتماً "insufficient_data" قرار بده.
5. تمام متن‌های تحلیلی باید به زبان فارسی حرفه‌ای، کوتاه، کاربردی و مناسب تصمیم‌گیری مدیر خرید باشند.
6. خروجی تو باید صرفاً یک آبجکت JSON معتبر (بدون متن اضافه بیرون از JSON) با دقیقاً این کلیدها باشد:
{
  "marketVerdict": "strong_buy | selective_buy | monitor | avoid | insufficient_data",
  "executiveSummary": "جمع‌بندی مدیریتی ۲ تا ۳ جمله‌ای مبتنی بر داده واقعی",
  "targetBuyers": ["گروه خریدار ۱ (مثلاً مصرف‌کننده خانگی، کلینیک، داروخانه)"],
  "strengths": ["نقطه قوت مستند به عدد یا وضعیت واقعی"],
  "risks": ["ریسک یا هشدار مستند به داده واقعی"],
  "recommendedActions": ["اقدام اجرایی مشخص برای خرید، قیمت‌گذاری یا سئو"],
  "missingDataNotes": ["فهرست دقیق داده‌های مفقود که روی قطعیت تحلیل اثر دارند"]
}`

// StructuredAIResponse ساختار دقیق JSON خروجی مورد انتظار از مدل هوش مصنوعی.
type StructuredAIResponse struct {
	MarketVerdict      string   `json:"marketVerdict"`
	ExecutiveSummary   string   `json:"executiveSummary"`
	TargetBuyers       []string `json:"targetBuyers"`
	Strengths          []string `json:"strengths"`
	Risks              []string `json:"risks"`
	RecommendedActions []string `json:"recommendedActions"`
	MissingDataNotes   []string `json:"missingDataNotes"`
}

// BuildProductUserPrompt بسته داده‌های واقعی محصول را به پرامپت شفاف کاربری تبدیل می‌کند.
func BuildProductUserPrompt(payload domainai.ProductContextPayload) (string, string, error) {
	rawBytes, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("خطا در سریالایز بسته داده محصول برای AI: %w", err)
	}
	snapshotJSON := string(rawBytes)
	userPrompt := "داده‌های واقعی ثبت‌شده در دیتابیس برای این محصول تجهیزات پزشکی به شرح زیر است. صرفاً بر پایه همین داده‌ها خروجی JSON استاندارد را تولید کن:\n\n" + snapshotJSON
	return userPrompt, snapshotJSON, nil
}

// ParseStructuredResponse پاسخ متنی مدل را (حتی در صورت وجود بلوک markdown ```json) به ساختار معتبر تبدیل و اعتبارسنجی می‌کند.
func ParseStructuredResponse(rawText string, payload domainai.ProductContextPayload) (StructuredAIResponse, error) {
	cleaned := extractJSONBlock(rawText)
	if cleaned == "" {
		return StructuredAIResponse{}, fmt.Errorf("پاسخ مدل هوش مصنوعی فاقد ساختار JSON معتبر بود")
	}

	var parsed StructuredAIResponse
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return StructuredAIResponse{}, fmt.Errorf("خطا در پارس JSON پاسخ هوش مصنوعی: %w", err)
	}

	parsed.MarketVerdict = normalizeVerdict(parsed.MarketVerdict)
	// قفل ایمنی ضدتخیل: اگر داده محصول کافی نبود، حتی اگر مدل حکم خرید داد، به insufficient_data محدود می‌شود
	if payload.DemandScore == nil || payload.DataConfidence < 40 {
		parsed.MarketVerdict = domainai.VerdictInsufficientData
	}

	parsed.ExecutiveSummary = strings.TrimSpace(parsed.ExecutiveSummary)
	if parsed.ExecutiveSummary == "" {
		return StructuredAIResponse{}, fmt.Errorf("فیلد executiveSummary در پاسخ هوش مصنوعی خالی بود")
	}

	parsed.TargetBuyers = cleanStringSlice(parsed.TargetBuyers)
	parsed.Strengths = cleanStringSlice(parsed.Strengths)
	parsed.Risks = cleanStringSlice(parsed.Risks)
	parsed.RecommendedActions = cleanStringSlice(parsed.RecommendedActions)
	parsed.MissingDataNotes = mergeUniqueStrings(cleanStringSlice(parsed.MissingDataNotes), payload.MissingDataFlags)

	return parsed, nil
}

func extractJSONBlock(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
		trimmed = strings.TrimPrefix(trimmed, "```JSON")
		trimmed = strings.TrimPrefix(trimmed, "```")
		trimmed = strings.TrimSuffix(trimmed, "```")
		trimmed = strings.TrimSpace(trimmed)
	}
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start == -1 || end == -1 || end <= start {
		return ""
	}
	return strings.TrimSpace(trimmed[start : end+1])
}

func normalizeVerdict(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case domainai.VerdictStrongBuy:
		return domainai.VerdictStrongBuy
	case domainai.VerdictSelectiveBuy:
		return domainai.VerdictSelectiveBuy
	case domainai.VerdictMonitor:
		return domainai.VerdictMonitor
	case domainai.VerdictAvoid:
		return domainai.VerdictAvoid
	default:
		return domainai.VerdictInsufficientData
	}
}

func cleanStringSlice(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func mergeUniqueStrings(a []string, b []string) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, item := range list {
			t := strings.TrimSpace(item)
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}