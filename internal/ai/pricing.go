package ai

import (
	"math"
	"strings"
	"unicode/utf8"

	domainai "medmarket-intelligence/internal/domain/ai"
)

// ModelPricingPreset نرخ مرجع هر ۱ میلیون توکن ورودی و خروجی برای مدل‌های رایج (قابل ویرایش توسط کاربر).
type ModelPricingPreset struct {
	Provider         string  `json:"provider"`
	ModelName        string  `json:"modelName"`
	InputPricePer1M  float64 `json:"inputPricePer1m"`
	OutputPricePer1M float64 `json:"outputPricePer1m"`
}

// KnownModelPresets لیست مدل‌های پیشنهادی با قیمت مرجع استاندارد.
var KnownModelPresets = []ModelPricingPreset{
	{Provider: domainai.ProviderOpenAI, ModelName: "gpt-4o-mini", InputPricePer1M: 0.15, OutputPricePer1M: 0.60},
	{Provider: domainai.ProviderOpenAI, ModelName: "gpt-4o", InputPricePer1M: 2.50, OutputPricePer1M: 10.00},
	{Provider: domainai.ProviderOpenAI, ModelName: "gpt-4.1-mini", InputPricePer1M: 0.40, OutputPricePer1M: 1.60},
	{Provider: domainai.ProviderGemini, ModelName: "gemini-2.5-flash", InputPricePer1M: 0.15, OutputPricePer1M: 0.60},
	{Provider: domainai.ProviderGemini, ModelName: "gemini-2.0-flash", InputPricePer1M: 0.10, OutputPricePer1M: 0.40},
	{Provider: domainai.ProviderGemini, ModelName: "gemini-2.5-pro", InputPricePer1M: 1.25, OutputPricePer1M: 5.00},
}

// EstimateTextTokens تخمین محافظه‌کارانه تعداد توکن متن دوزبانه (فارسی + انگلیسی/JSON).
// متن فارسی در توکنایزرهای استاندارد حدود ۲ تا ۲.۵ کاراکتر به ازای هر توکن مصرف می‌کند و انگلیسی حدود ۴ کاراکتر.
func EstimateTextTokens(text string) int {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}

	asciiCount := 0
	nonASCIICount := 0
	for _, r := range trimmed {
		if r < utf8.RuneSelf {
			asciiCount++
		} else {
			nonASCIICount++
		}
	}

	est := float64(asciiCount)/3.8 + float64(nonASCIICount)/2.1 + 12.0
	return int(math.Ceil(est))
}

// CalculateCostUSD هزینه تقریبی دلاری را بر پایه نرخ هر یک میلیون توکن محاسبه می‌کند.
func CalculateCostUSD(promptTokens int, completionTokens int, inputPer1M float64, outputPer1M float64) float64 {
	if inputPer1M < 0 {
		inputPer1M = 0
	}
	if outputPer1M < 0 {
		outputPer1M = 0
	}
	inCost := (float64(promptTokens) / 1_000_000.0) * inputPer1M
	outCost := (float64(completionTokens) / 1_000_000.0) * outputPer1M
	total := inCost + outCost
	return math.Round(total*1_000_000.0) / 1_000_000.0
}

// ResolveEffectivePrices نرخ مؤثر ورودی/خروجی را از تنظیمات کاربر یا جدول مرجع استخراج می‌کند.
func ResolveEffectivePrices(cfg domainai.Settings) (float64, float64) {
	if cfg.InputPricePer1M > 0 || cfg.OutputPricePer1M > 0 {
		return cfg.InputPricePer1M, cfg.OutputPricePer1M
	}
	modelLow := strings.ToLower(strings.TrimSpace(cfg.ModelName))
	for _, p := range KnownModelPresets {
		if strings.ToLower(p.ModelName) == modelLow {
			return p.InputPricePer1M, p.OutputPricePer1M
		}
	}
	return 0.15, 0.60
}