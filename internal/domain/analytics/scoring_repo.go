package analytics

import (
	"context"
	"time"
)

// ScoringVersionConfig نسخه الگوریتم امتیازدهی خوانده‌شده از جدول scoring_versions.
type ScoringVersionConfig struct {
	ID              int64              `json:"id"`
	VersionTag      string             `json:"versionTag"`
	FormulaSemver   string             `json:"formulaSemver"`
	Weights         map[string]float64 `json:"weights"`         // وزن‌های Demand Score
	BusinessWeights map[string]float64 `json:"businessWeights"` // وزن‌های Business Opportunity Score
	Thresholds      ScoringThresholds  `json:"thresholds"`
	Description     string             `json:"description"`
	IsActive        bool               `json:"isActive"`
	CreatedAt       string             `json:"createdAt"`
}

// CreateScoringVersionRequest ورودی ساخت یک نسخه جدید و قابل تنظیم از وزن‌ها و آستانه‌های امتیازدهی.
type CreateScoringVersionRequest struct {
	VersionTag      string             `json:"versionTag"`
	FormulaSemver   string             `json:"formulaSemver"`
	Weights         map[string]float64 `json:"weights"`
	BusinessWeights map[string]float64 `json:"businessWeights"`
	Thresholds      ScoringThresholds  `json:"thresholds"`
	Description     string             `json:"description"`
	Activate        bool               `json:"activate"`
}

// ScoringThresholds آستانه‌های کنترلی نسخه امتیازدهی.
type ScoringThresholds struct {
	MinConfidenceForScore    float64 `json:"min_confidence_for_score"`
	MinBaseVolumeForFullGrow float64 `json:"min_base_volume_for_full_growth"`
	VolumeDampingLogBase     float64 `json:"volume_damping_log_base"`
}

// ScoreFactorBreakdown جزئیات شفاف محاسبه هر معیار در Demand Score یا Business Opportunity Score.
type ScoreFactorBreakdown struct {
	Key              string   `json:"key"`
	LabelFA          string   `json:"labelFa"`
	BaseWeight       float64  `json:"baseWeight"`
	EffectiveWeight  float64  `json:"effectiveWeight"`
	Available        bool     `json:"available"`
	RawScore         *float64 `json:"rawScore"`
	WeightedPoints   *float64 `json:"weightedPoints"`
	ObservedValueStr string   `json:"observedValueStr"`
	Note             string   `json:"note"`
}

// ProductCommercialSnapshot اطلاعات تجاری واقعی ثبت‌شده برای یک محصول (از product_sources بدون حدس‌زنی).
type ProductCommercialSnapshot struct {
	BuyPrice     *int64 `json:"buyPrice"`
	SellPrice    *int64 `json:"sellPrice"`
	StockStatus  string `json:"stockStatus"`
	SourcesCount int    `json:"sourcesCount"`
}

// BusinessOpportunityBreakdown خروجی تفصیلی موتور Business Opportunity Score.
type BusinessOpportunityBreakdown struct {
	Score              *float64               `json:"score"`
	Status             string                 `json:"status"` // scored | insufficient_data
	Tier               string                 `json:"tier"`   // high_priority | promising | moderate | low_priority | insufficient_data
	ProfitMarginPct    *float64               `json:"profitMarginPct"`
	AvailableWeightPct float64                `json:"availableWeightPct"`
	ExcludedFactors    []string               `json:"excludedFactors"`
	Factors            []ScoreFactorBreakdown `json:"factors"`
	PositiveReasons    []string               `json:"positiveReasons"`
	NegativeReasons    []string               `json:"negativeReasons"`
	SummaryText        string                 `json:"summaryText"`
}

// ProductScoreInput تمام سیگنال‌های واقعی جمع‌آوری‌شده یک محصول برای موتور امتیازدهی.
type ProductScoreInput struct {
	ProductID      int64
	ProductName    string
	TrendAnalysis  ProductTrendAnalysis
	Keywords       []ProductKeywordView
	BrandAnalysis  BrandComparisonResult
	Commercial     ProductCommercialSnapshot
	SnapshotID     *int64
	ScoringVersion ScoringVersionConfig
}

// ProductScoreResult خروجی کامل، قابل توضیح و قابل ذخیره موتور امتیازدهی (شامل Demand و Business Opportunity).
type ProductScoreResult struct {
	ScoreHistoryID           int64                         `json:"scoreHistoryId"`
	ProductID                int64                         `json:"productId"`
	ProductName              string                        `json:"productName"`
	SnapshotID               *int64                        `json:"snapshotId"`
	ScoringVersionID         int64                         `json:"scoringVersionId"`
	ScoringVersionTag        string                        `json:"scoringVersionTag"`
	ScoreStatus              string                        `json:"scoreStatus"`              // scored | insufficient_data
	DemandScore              *float64                      `json:"demandScore"`              // nil وقتی DataConfidence < آستانه باشد
	BusinessOpportunityScore *float64                      `json:"businessOpportunityScore"` // nil وقتی داده کافی نباشد
	BusinessOpportunity      *BusinessOpportunityBreakdown `json:"businessOpportunity"`
	DataConfidence           float64                       `json:"dataConfidence"`
	AvailableWeightPct       float64                       `json:"availableWeightPct"`
	ProviderName             string                        `json:"providerName"`
	GeoScope                 string                        `json:"geoScope"`
	AvgMonthlySearches       *int64                        `json:"avgMonthlySearches"`
	QoQGrowthPct             *float64                      `json:"qoqGrowthPct"`
	YoYGrowthPct             *float64                      `json:"yoyGrowthPct"`
	StabilityScore           *float64                      `json:"stabilityScore"`
	TrendDirection           string                        `json:"trendDirection"`
	SeasonalityStatus        string                        `json:"seasonalityStatus"`
	PeakMonth                string                        `json:"peakMonth"`
	Competition              string                        `json:"competition"`
	ExcludedFactors          []string                      `json:"excludedFactors"`
	Factors                  []ScoreFactorBreakdown        `json:"factors"`
	PositiveReasons          []string                      `json:"positiveReasons"`
	NegativeReasons          []string                      `json:"negativeReasons"`
	SummaryText              string                        `json:"summaryText"`
	CalculatedAt             time.Time                     `json:"calculatedAt"`
}

// ScoringVersionComparison مقایسه زنده و دقیق دو نسخه مختلف الگوریتم امتیازدهی روی یک محصول مشخص.
type ScoringVersionComparison struct {
	ProductID           int64                `json:"productId"`
	ProductName         string               `json:"productName"`
	VersionA            ScoringVersionConfig `json:"versionA"`
	VersionB            ScoringVersionConfig `json:"versionB"`
	ResultA             ProductScoreResult   `json:"resultA"`
	ResultB             ProductScoreResult   `json:"resultB"`
	DemandScoreDelta    *float64             `json:"demandScoreDelta"`
	BusinessScoreDelta  *float64             `json:"businessScoreDelta"`
	ConfidenceDelta     float64              `json:"confidenceDelta"`
}

// BatchScoringResult گزارش اجرای دسته‌ای محاسبه امتیازها.
type BatchScoringResult struct {
	ProcessedProducts int   `json:"processedProducts"`
	ScoredCount       int   `json:"scoredCount"`
	InsufficientCount int   `json:"insufficientCount"`
	DurationMs        int64 `json:"durationMs"`
}

// ScoringRepository قرارداد مستقل دسترسی به نسخه‌های امتیازدهی و تاریخچه امتیاز محصولات.
type ScoringRepository interface {
	GetActiveScoringVersion(ctx context.Context) (ScoringVersionConfig, error)
	GetScoringVersionByID(ctx context.Context, versionID int64) (ScoringVersionConfig, error)
	ListScoringVersions(ctx context.Context) ([]ScoringVersionConfig, error)
	CreateScoringVersion(ctx context.Context, req CreateScoringVersionRequest) (ScoringVersionConfig, error)
	ActivateScoringVersion(ctx context.Context, versionID int64) (ScoringVersionConfig, error)
	LoadProductCommercialSnapshot(ctx context.Context, productID int64) (ProductCommercialSnapshot, error)
	SaveProductScore(ctx context.Context, res ProductScoreResult) (ProductScoreResult, error)
	GetLatestProductScore(ctx context.Context, productID int64) (*ProductScoreResult, error)
	ListProductScoreHistory(ctx context.Context, productID int64, limit int) ([]ProductScoreResult, error)
	ListProductIDsForScoring(ctx context.Context, onlyWithMarketData bool, limit int) ([]int64, error)
}