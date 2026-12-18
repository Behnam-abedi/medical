package ai

import (
	"context"
	"time"
)

// ارائه‌دهندگان پشتیبانی‌شده در ماژول AI Product Intelligence.
const (
	ProviderOpenAI           = "openai"
	ProviderGemini           = "gemini"
	ProviderOpenAICompatible = "openai_compatible"
)

// احکام ساختاریافته و استاندارد تحلیل بازار توسط هوش مصنوعی.
const (
	VerdictStrongBuy        = "strong_buy"
	VerdictSelectiveBuy     = "selective_buy"
	VerdictMonitor          = "monitor"
	VerdictAvoid            = "avoid"
	VerdictInsufficientData = "insufficient_data"
)

const PromptVersionV1 = "v1.0.0"

// Settings تنظیمات غیرحساس ماژول AI (کلیدهای API جداگانه در مخزن امن سیستم‌عامل نگهداری می‌شوند).
type Settings struct {
	Enabled          bool    `json:"enabled"`
	ActiveProvider   string  `json:"activeProvider"` // openai | gemini | openai_compatible
	ModelName        string  `json:"modelName"`
	CustomBaseURL    string  `json:"customBaseUrl"`
	Temperature      float64 `json:"temperature"`
	MaxOutputTokens  int     `json:"maxOutputTokens"`
	TimeoutSec       int     `json:"timeoutSec"`
	MonthlyBudgetUSD float64 `json:"monthlyBudgetUsd"`
	MaxRunCostUSD    float64 `json:"maxRunCostUsd"`
	InputPricePer1M  float64 `json:"inputPricePer1m"`
	OutputPricePer1M float64 `json:"outputPricePer1m"`
	UpdatedAt        string  `json:"updatedAt"`
}

// DefaultSettings مقادیر پیش‌فرض محافظه‌کارانه ماژول AI را برمی‌گرداند.
func DefaultSettings() Settings {
	return Settings{
		Enabled:          false,
		ActiveProvider:   ProviderOpenAI,
		ModelName:        "gpt-4o-mini",
		CustomBaseURL:    "",
		Temperature:      0.2,
		MaxOutputTokens:  900,
		TimeoutSec:       45,
		MonthlyBudgetUSD: 10.0,
		MaxRunCostUSD:    1.5,
		InputPricePer1M:  0.15,
		OutputPricePer1M: 0.60,
	}
}

// ProductContextPayload بسته داده‌های کاملاً واقعی یک محصول که به مدل ارسال می‌شود (بدون هیچ عدد ساختگی).
type ProductContextPayload struct {
	ProductID                int64            `json:"productId"`
	ProductName              string           `json:"productName"`
	Brand                    string           `json:"brand"`
	CategoryName             string           `json:"categoryName"`
	Description              string           `json:"description"`
	BuyPrice                 *int64           `json:"buyPrice"`
	SellPrice                *int64           `json:"sellPrice"`
	ProfitMarginPct          *float64         `json:"profitMarginPct"`
	StockStatus              string           `json:"stockStatus"`
	SourcesCount             int              `json:"sourcesCount"`
	DemandScore              *float64         `json:"demandScore"`
	BusinessOpportunityScore *float64         `json:"businessOpportunityScore"`
	DataConfidence           float64          `json:"dataConfidence"`
	AvgMonthlySearches       *int64           `json:"avgMonthlySearches"`
	AdjustedQoQGrowthPct     *float64         `json:"adjustedQoqGrowthPct"`
	AdjustedYoYGrowthPct     *float64         `json:"adjustedYoyGrowthPct"`
	TrendDirection           string           `json:"trendDirection"`
	SeasonalityStatus        string           `json:"seasonalityStatus"`
	PeakMonth                string           `json:"peakMonth"`
	ValidMonthsCount         int              `json:"validMonthsCount"`
	MissingMonthsCount       int              `json:"missingMonthsCount"`
	Competition              string           `json:"competition"`
	ProviderName             string           `json:"providerName"`
	GeoScope                 string           `json:"geoScope"`
	TopKeywords              []KeywordFact    `json:"topKeywords"`
	RelatedBrands            []BrandFact      `json:"relatedBrands"`
	MissingDataFlags         []string         `json:"missingDataFlags"`
}

// KeywordFact خلاصه واقعی یک کلیدواژه برای تزریق به پرامپت AI.
type KeywordFact struct {
	Term               string `json:"term"`
	IntentType         string `json:"intentType"`
	AvgMonthlySearches *int64 `json:"avgMonthlySearches"`
	Competition        string `json:"competition"`
	DataStatus         string `json:"dataStatus"`
}

// BrandFact خلاصه واقعی یک برند مرتبط برای تزریق به پرامپت AI.
type BrandFact struct {
	BrandName      string   `json:"brandName"`
	DemandMetric   *float64 `json:"demandMetric"`
	DemandSharePct *float64 `json:"demandSharePct"`
	GrowthPct      *float64 `json:"growthPct"`
	Status         string   `json:"status"`
}

// CostEstimate پیش‌نمایش دقیق توکن، هزینه و وضعیت بودجه پیش از تأیید اجرای تحلیل AI توسط کاربر.
type CostEstimate struct {
	Provider               string  `json:"provider"`
	ModelName              string  `json:"modelName"`
	TargetProducts         int     `json:"targetProducts"`
	EstimatedPromptTokens  int     `json:"estimatedPromptTokens"`
	EstimatedOutputTokens  int     `json:"estimatedOutputTokens"`
	EstimatedTotalTokens   int     `json:"estimatedTotalTokens"`
	EstimatedCostUSD       float64 `json:"estimatedCostUsd"`
	MonthlyBudgetUSD       float64 `json:"monthlyBudgetUsd"`
	MonthSpentUSD          float64 `json:"monthSpentUsd"`
	RemainingBudgetUSD     float64 `json:"remainingBudgetUsd"`
	MaxRunCostUSD          float64 `json:"maxRunCostUsd"`
	WithinBudget           bool    `json:"withinBudget"`
	APIKeyConfigured       bool    `json:"apiKeyConfigured"`
	BlockingReason         string  `json:"blockingReason"`
}

// AnalysisRecord یک رکورد کامل و Append-Only از تحلیل هوش مصنوعی برای یک محصول.
type AnalysisRecord struct {
	ID                   int64    `json:"id"`
	ProductID            int64    `json:"productId"`
	ProductName          string   `json:"productName"`
	Provider             string   `json:"provider"`
	ModelName            string   `json:"modelName"`
	PromptVersion        string   `json:"promptVersion"`
	DataConfidenceAtRun  float64  `json:"dataConfidenceAtRun"`
	InputSnapshotJSON    string   `json:"inputSnapshotJson"`
	Status               string   `json:"status"` // completed | failed
	MarketVerdict        string   `json:"marketVerdict"`
	ExecutiveSummary     string   `json:"executiveSummary"`
	TargetBuyers         []string `json:"targetBuyers"`
	Strengths            []string `json:"strengths"`
	Risks                []string `json:"risks"`
	RecommendedActions   []string `json:"recommendedActions"`
	MissingDataNotes     []string `json:"missingDataNotes"`
	PromptTokens         int      `json:"promptTokens"`
	CompletionTokens     int      `json:"completionTokens"`
	TotalTokens          int      `json:"totalTokens"`
	EstimatedCostUSD     float64  `json:"estimatedCostUsd"`
	DurationMs           int64    `json:"durationMs"`
	ErrorMessage         string   `json:"errorMessage"`
	CreatedAt            string   `json:"createdAt"`
}

// UsageLedgerEntry ردیف ثبت‌شده در دفتر کل مصرف API هوش مصنوعی.
type UsageLedgerEntry struct {
	ProductID        *int64
	BatchID          string
	Provider         string
	ModelName        string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	EstimatedCostUSD float64
	Status           string // success | failed
}

// UsageSummary آمار واقعی مصرف ماهانه و کل توکن و هزینه هوش مصنوعی.
type UsageSummary struct {
	MonthStart          string  `json:"monthStart"`
	MonthlyBudgetUSD    float64 `json:"monthlyBudgetUsd"`
	MonthSpentUSD       float64 `json:"monthSpentUsd"`
	RemainingBudgetUSD  float64 `json:"remainingBudgetUsd"`
	BudgetUsedPct       float64 `json:"budgetUsedPct"`
	MonthCallsCount     int     `json:"monthCallsCount"`
	MonthFailedCalls    int     `json:"monthFailedCalls"`
	MonthTotalTokens    int64   `json:"monthTotalTokens"`
	AllTimeAnalyses     int     `json:"allTimeAnalyses"`
	ActiveProvider      string  `json:"activeProvider"`
	ActiveModel         string  `json:"activeModel"`
	APIKeyConfigured    bool    `json:"apiKeyConfigured"`
	Enabled             bool    `json:"enabled"`
}

// BatchAnalysisRequest ورودی اجرای تحلیل گروهی هوش مصنوعی روی محصولات انتخابی یا برترین محصولات.
type BatchAnalysisRequest struct {
	ProductIDs       []int64 `json:"productIds"`
	SkipIfAnalyzed   bool    `json:"skipIfAnalyzed"`
	MaxProductsLimit int     `json:"maxProductsLimit"`
}

// BatchAnalysisResult گزارش کامل اجرای گروهی تحلیل هوش مصنوعی.
type BatchAnalysisResult struct {
	BatchID             string           `json:"batchId"`
	RequestedCount      int              `json:"requestedCount"`
	CompletedCount      int              `json:"completedCount"`
	SkippedCount        int              `json:"skippedCount"`
	FailedCount         int              `json:"failedCount"`
	StoppedByBudget     bool             `json:"stoppedByBudget"`
	StopReason          string           `json:"stopReason"`
	TotalTokens         int              `json:"totalTokens"`
	TotalCostUSD        float64          `json:"totalCostUsd"`
	DurationMs          int64            `json:"durationMs"`
	Results             []AnalysisRecord `json:"results"`
}

// StartBatchAnalysisRequest ورودی اجرای پس‌زمینه و تکه‌بندی‌شده تحلیل هوشمند (مثلاً ۱۰ تا ۱۰ تا).
type StartBatchAnalysisRequest struct {
	ProductIDs     []int64 `json:"productIds"`
	SkipIfAnalyzed bool    `json:"skipIfAnalyzed"`
	ChunkSize      int     `json:"chunkSize"` // پیش‌فرض ۱۰
}

// BatchAnalysisProgress وضعیت زنده و ماندگار عملیات پس‌زمینه تحلیل هوشمند محصولات.
type BatchAnalysisProgress struct {
	Running            bool    `json:"running"`
	Status             string  `json:"status"` // idle | running | paused | completed | failed
	BatchID            string  `json:"batchId"`
	ChunkSize          int     `json:"chunkSize"`
	TotalProducts      int     `json:"totalProducts"`
	ProcessedProducts  int     `json:"processedProducts"`
	CompletedCount     int     `json:"completedCount"`
	SkippedCount       int     `json:"skippedCount"`
	FailedCount        int     `json:"failedCount"`
	CurrentChunk       int     `json:"currentChunk"`
	TotalChunks        int     `json:"totalChunks"`
	TotalTokens        int     `json:"totalTokens"`
	TotalCostUSD       float64 `json:"totalCostUsd"`
	StoppedByBudget    bool    `json:"stoppedByBudget"`
	StopReason         string  `json:"stopReason"`
	CurrentProductName string  `json:"currentProductName"`
	RemainingIDs       []int64 `json:"remainingIds"`
	StartedAt          string  `json:"startedAt"`
	UpdatedAt          string  `json:"updatedAt"`
	ErrorMessage       string  `json:"errorMessage"`
}

// Repository قرارداد مستقل لایه دیتابیس برای ماژول AI Product Intelligence.
type Repository interface {
	GetSettings(ctx context.Context) (Settings, error)
	SaveSettings(ctx context.Context, cfg Settings) (Settings, error)
	SaveAnalysis(ctx context.Context, rec AnalysisRecord) (AnalysisRecord, error)
	RecordUsage(ctx context.Context, entry UsageLedgerEntry) error
	GetLatestAnalysis(ctx context.Context, productID int64) (*AnalysisRecord, error)
	ListProductAnalyses(ctx context.Context, productID int64, limit int) ([]AnalysisRecord, error)
	ListRecentAnalyses(ctx context.Context, limit int) ([]AnalysisRecord, error)
	GetUsageSince(ctx context.Context, since time.Time) (spentUSD float64, calls int, failed int, tokens int64, allTimeAnalyses int, err error)
}