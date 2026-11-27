package analytics

import (
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// DataSnapshot شناسه مستقل هر نوبت بروزرسانی دستی جهت حفظ کامل تاریخچه.
type DataSnapshot struct {
	ID             int64                   `json:"id"`
	RunType        string                  `json:"runType"`
	ScopeSummary   string                  `json:"scopeSummary"`
	TargetCount    int                     `json:"targetCount"`
	CompletedCount int                     `json:"completedCount"`
	NoDataCount    int                     `json:"noDataCount"`
	FailedCount    int                     `json:"failedCount"`
	Status         common.ProcessingStatus `json:"status"`
	StartedAt      time.Time               `json:"startedAt"`
	FinishedAt     *time.Time              `json:"finishedAt"`
}

// Keyword مخزن مستقل کلمات کلیدی.
type Keyword struct {
	ID             int64     `json:"id"`
	Term           string    `json:"term"`
	NormalizedTerm string    `json:"normalizedTerm"`
	Language       string    `json:"language"`
	KeywordType    string    `json:"keywordType"`
	IntentType     string    `json:"intentType"`
	IsBrandKeyword bool      `json:"isBrandKeyword"`
	CreatedAt      time.Time `json:"createdAt"`
}

// ProductKeyword ارتباط میان محصول و کلمه کلیدی با امکان حذف کلمه نامرتبط بدون حذف محصول.
type ProductKeyword struct {
	ID             int64     `json:"id"`
	ProductID      int64     `json:"productId"`
	KeywordID      int64     `json:"keywordId"`
	RelevanceScore float64   `json:"relevanceScore"`
	SourceType     string    `json:"sourceType"`
	IsExcluded     bool      `json:"isExcluded"`
	CreatedAt      time.Time `json:"createdAt"`
}

// KeywordMetricHistory رکورد تاریخی معیارهای کلمه کلیدی با متادیتای کامل منبع و اعتبار.
type KeywordMetricHistory struct {
	ID                 int64             `json:"id"`
	KeywordID          int64             `json:"keywordId"`
	SnapshotID         *int64            `json:"snapshotId"`
	ProviderName       string            `json:"providerName"`
	ProviderRequestID  string            `json:"providerRequestId"`
	FetchedAt          time.Time         `json:"fetchedAt"`
	PeriodStart        string            `json:"periodStart"`
	PeriodEnd          string            `json:"periodEnd"`
	GeoScope           string            `json:"geoScope"`
	DataType           string            `json:"dataType"`
	Unit               string            `json:"unit"`
	DataNature         common.DataNature `json:"dataNature"`
	DataStatus         common.DataStatus `json:"dataStatus"`
	ValidityStatus     string            `json:"validityStatus"`
	AvgMonthlySearches *int64            `json:"avgMonthlySearches"`
	Competition        string            `json:"competition"`
	CompetitionIndex   *float64          `json:"competitionIndex"`
	TopBidLow          *int64            `json:"topBidLow"`
	TopBidHigh         *int64            `json:"topBidHigh"`
	RawMetaJSON        string            `json:"rawMetaJson"`
}

// KeywordMonthlyVolume سری زمانی ماهانه بدون ساخت عدد مصنوعی برای ماه‌های خالی.
type KeywordMonthlyVolume struct {
	ID              int64             `json:"id"`
	MetricHistoryID int64             `json:"metricHistoryId"`
	KeywordID       int64             `json:"keywordId"`
	YearMonth       string            `json:"yearMonth"`
	SearchVolume    *int64            `json:"searchVolume"`
	DataStatus      common.DataStatus `json:"dataStatus"`
}

// TrendsSeriesHistory تاریخچه داده‌های نسبی روند جستجو همراه با شناسه گروه نرمال‌سازی.
type TrendsSeriesHistory struct {
	ID                int64             `json:"id"`
	ProductID         *int64            `json:"productId"`
	KeywordID         *int64            `json:"keywordId"`
	SnapshotID        *int64            `json:"snapshotId"`
	ProviderName      string            `json:"providerName"`
	ComparisonGroupID string            `json:"comparisonGroupId"`
	AnchorTerm        string            `json:"anchorTerm"`
	GeoScope          string            `json:"geoScope"`
	PeriodStart       string            `json:"periodStart"`
	PeriodEnd         string            `json:"periodEnd"`
	DataNature        common.DataNature `json:"dataNature"`
	DataStatus        common.DataStatus `json:"dataStatus"`
	PointsJSON        string            `json:"pointsJson"`
	FetchedAt         time.Time         `json:"fetchedAt"`
}

// ScoringVersion نسخه‌بندی کامل فرمول و وزن‌های امتیازدهی جهت مقایسه تاریخی پایدار.
type ScoringVersion struct {
	ID             int64     `json:"id"`
	VersionTag     string    `json:"versionTag"`
	FormulaSemver  string    `json:"formulaSemver"`
	WeightsJSON    string    `json:"weightsJson"`
	ThresholdsJSON string    `json:"thresholdsJson"`
	Description    string    `json:"description"`
	IsActive       bool      `json:"isActive"`
	CreatedAt      time.Time `json:"createdAt"`
}

// ProductScoreHistory تاریخچه مستقل امتیاز تقاضا، فرصت تجاری و اطمینان داده.
type ProductScoreHistory struct {
	ID                      int64     `json:"id"`
	ProductID               int64     `json:"productId"`
	SnapshotID              *int64    `json:"snapshotId"`
	ScoringVersionID        int64     `json:"scoringVersionId"`
	DemandScore             *float64  `json:"demandScore"`
	BusinessOpportunity     *float64  `json:"businessOpportunityScore"`
	BusinessScoreStatus     string    `json:"businessScoreStatus"`
	DataConfidenceScore     float64   `json:"dataConfidenceScore"`
	AvgMonthlySearches      *int64    `json:"avgMonthlySearches"`
	QoQGrowthPct            *float64  `json:"qoqGrowthPct"`
	YoYGrowthPct            *float64  `json:"yoyGrowthPct"`
	VolumeDampedGrowthScore *float64  `json:"volumeDampedGrowthScore"`
	StabilityScore          *float64  `json:"stabilityScore"`
	SeasonalityStatus       string    `json:"seasonalityStatus"`
	PeakMonth               string    `json:"peakMonth"`
	TrendDirection          string    `json:"trendDirection"`
	PositiveFactorsJSON     string    `json:"positiveFactorsJson"`
	NegativeFactorsJSON     string    `json:"negativeFactorsJson"`
	ExplanationSummary      string    `json:"explanationSummary"`
	CalculatedAt            time.Time `json:"calculatedAt"`
}

// BrandMetricHistory تاریخچه تحلیل برندها با رعایت قابلیت مقایسه منبع و دوره.
type BrandMetricHistory struct {
	ID                int64             `json:"id"`
	ProductID         int64             `json:"productId"`
	BrandName         string            `json:"brandName"`
	SnapshotID        *int64            `json:"snapshotId"`
	ProviderName      string            `json:"providerName"`
	ComparisonGroupID string            `json:"comparisonGroupId"`
	PeriodStart       string            `json:"periodStart"`
	PeriodEnd         string            `json:"periodEnd"`
	GeoScope          string            `json:"geoScope"`
	DataStatus        common.DataStatus `json:"dataStatus"`
	DemandMetric      *float64          `json:"demandMetric"`
	GrowthPct         *float64          `json:"growthPct"`
	DataConfidence    float64           `json:"dataConfidence"`
	FetchedAt         time.Time         `json:"fetchedAt"`
}

// AIRecommendation خروجی اعتبارسنجی‌شده هوش مصنوعی همراه با هش ورودی برای کنترل مصرف توکن.
type AIRecommendation struct {
	ID                     int64     `json:"id"`
	ProductID              int64     `json:"productId"`
	SnapshotID             *int64    `json:"snapshotId"`
	ProviderName           string    `json:"providerName"`
	ModelName              string    `json:"modelName"`
	InputHash              string    `json:"inputHash"`
	AIScore                *float64  `json:"aiScore"`
	PurchaseRecommendation string    `json:"purchaseRecommendation"`
	ConfidenceLevel        string    `json:"confidenceLevel"`
	PositiveFactorsJSON    string    `json:"positiveFactorsJson"`
	NegativeFactorsJSON    string    `json:"negativeFactorsJson"`
	RisksJSON              string    `json:"risksJson"`
	MissingInfoJSON        string    `json:"missingInfoJson"`
	ReasoningSummary       string    `json:"reasoningSummary"`
	PromptTokens           int       `json:"promptTokens"`
	CompletionTokens       int       `json:"completionTokens"`
	EstimatedCostUSD       *float64  `json:"estimatedCostUsd"`
	CreatedAt              time.Time `json:"createdAt"`
}