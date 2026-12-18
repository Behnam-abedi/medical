package analytics

import (
	"context"

	"medmarket-intelligence/internal/domain/common"
)

// ثابت‌های دسته‌بندی فرصت‌های جدید بازار (صرفاً مبتنی بر داده‌های واقعی ثبت‌شده).
const (
	OpportunityHighDemandLowComp = "high_demand_low_competition"
	OpportunityFastRising        = "fast_rising_demand"
	OpportunitySupplyGap         = "supply_gap_out_of_stock"
	OpportunityHighMarginGrowth  = "high_margin_opportunity"
	OpportunitySeasonalUpcoming  = "upcoming_seasonal_peak"
)

// RankedProductItem نمای کامل یک محصول امتیازدهی‌شده برای استفاده در «۱۰۰ محصول برتر»، «فرصت‌های جدید» و «مقایسه گروهی».
type RankedProductItem struct {
	Rank                     int      `json:"rank"`
	ProductID                int64    `json:"productId"`
	ProductName              string   `json:"productName"`
	Brand                    string   `json:"brand"`
	CategoryID               *int64   `json:"categoryId"`
	CategoryName             string   `json:"categoryName"`
	ScoringVersionTag        string   `json:"scoringVersionTag"`
	DemandScore              *float64 `json:"demandScore"`
	BusinessOpportunityScore *float64 `json:"businessOpportunityScore"`
	OpportunityTier          string   `json:"opportunityTier"`
	DataConfidence           float64  `json:"dataConfidence"`
	AvgMonthlySearches       *int64   `json:"avgMonthlySearches"`
	QoQGrowthPct             *float64 `json:"qoqGrowthPct"`
	YoYGrowthPct             *float64 `json:"yoyGrowthPct"`
	TrendDirection           string   `json:"trendDirection"`
	SeasonalityStatus        string   `json:"seasonalityStatus"`
	PeakMonth                string   `json:"peakMonth"`
	Competition              string   `json:"competition"`
	ProviderName             string   `json:"providerName"`
	GeoScope                 string   `json:"geoScope"`
	BuyPrice                 *int64   `json:"buyPrice"`
	SellPrice                *int64   `json:"sellPrice"`
	ProfitMarginPct          *float64 `json:"profitMarginPct"`
	StockStatus              string   `json:"stockStatus"`
	SourcesCount             int      `json:"sourcesCount"`
	ScoreSummary             string   `json:"scoreSummary"`
	CalculatedAt             string   `json:"calculatedAt"`
}

// TopProductsQuery فیلترهای صفحه «۱۰۰ محصول برتر».
type TopProductsQuery struct {
	Search         string                 `json:"search"`
	Brand          string                 `json:"brand"`
	CategoryID     *int64                 `json:"categoryId"`
	TrendDirection string                 `json:"trendDirection"` // all | rising | stable | falling
	Competition    string                 `json:"competition"`    // all | low | medium | high
	SortBy         string                 `json:"sortBy"`         // business_opportunity | demand_score | growth_qoq | volume | margin
	MinConfidence  float64                `json:"minConfidence"`  // پیش‌فرض ۴۰
	Limit          int                    `json:"limit"`          // حداکثر ۱۰۰
	AdvancedFilter *common.AdvancedFilter `json:"advancedFilter,omitempty"`
}

// TopProductsResult خروجی صفحه «۱۰۰ محصول برتر» بدون هیچ ردیف جعلی یا بدون امتیاز.
type TopProductsResult struct {
	TotalEligible   int                 `json:"totalEligible"`
	ExcludedNoScore int                 `json:"excludedNoScore"`
	MinConfidence   float64             `json:"minConfidence"`
	SortBy          string              `json:"sortBy"`
	Items           []RankedProductItem `json:"items"`
}

// MarketOpportunityItem یک فرصت واقعی شناسایی‌شده در بازار همراه با امتیاز فرصت، برچسب نوع و دلایل مستند.
type MarketOpportunityItem struct {
	Product              RankedProductItem `json:"product"`
	OpportunityType      string            `json:"opportunityType"`
	OpportunityTypeLabel string            `json:"opportunityTypeLabel"`
	OpportunityScore     float64           `json:"opportunityScore"`
	PriorityLevel        string            `json:"priorityLevel"` // high | medium | watch
	MatchedSignals       []string          `json:"matchedSignals"`
	ActionHint           string            `json:"actionHint"`
}

// OpportunityQuery فیلترهای صفحه «فرصت‌های جدید بازار».
type OpportunityQuery struct {
	Search          string                 `json:"search"`
	OpportunityType string                 `json:"opportunityType"` // all یا یکی از ۵ ثابت Opportunity*
	CategoryID      *int64                 `json:"categoryId"`
	Brand           string                 `json:"brand"`
	MinConfidence   float64                `json:"minConfidence"`
	Limit           int                    `json:"limit"`
	AdvancedFilter  *common.AdvancedFilter `json:"advancedFilter,omitempty"`
}

// OpportunityResult خروجی صفحه «فرصت‌های جدید بازار» با آمار تفکیکی هر دسته فرصت.
type OpportunityResult struct {
	TotalOpportunities int                     `json:"totalOpportunities"`
	TypeCounts         map[string]int          `json:"typeCounts"`
	Items              []MarketOpportunityItem `json:"items"`
}

// ComparedProductItem داده‌های کامل یک محصول درون ماتریس مقایسه گروهی (۲ تا ۱۰ محصول).
type ComparedProductItem struct {
	Product RankedProductItem    `json:"product"`
	Trend   ProductTrendAnalysis `json:"trend"`
}

// ComparisonHighlight برترین محصول هر شاخص در مقایسه فعلی (nil در صورت نبود داده).
type ComparisonHighlight struct {
	BestDemandProductID      *int64 `json:"bestDemandProductId"`
	BestOpportunityProductID *int64 `json:"bestOpportunityProductId"`
	FastestGrowingProductID  *int64 `json:"fastestGrowingProductId"`
	BestMarginProductID      *int64 `json:"bestMarginProductId"`
	HighestVolumeProductID   *int64 `json:"highestVolumeProductId"`
}

// ProductComparisonResult خروجی کامل مقایسه هم‌زمان ۲ تا ۱۰ محصول با کنترل همسانی منابع برای نمودار ۲۴ ماهه.
type ProductComparisonResult struct {
	ProductCount         int                   `json:"productCount"`
	TrendChartComparable bool                  `json:"trendChartComparable"`
	ComparabilityNote    string                `json:"comparabilityNote"`
	UnifiedMonths        []string              `json:"unifiedMonths"` // محور X یکپارچه YYYY-MM برای نمودار ECharts
	Highlights           ComparisonHighlight   `json:"highlights"`
	Items                []ComparedProductItem `json:"items"`
}

// IntelligenceRepository قرارداد مستقل لایه دیتابیس برای ۱۰۰ محصول برتر، فرصت‌ها و مقایسه گروهی.
type IntelligenceRepository interface {
	ListScoredProducts(ctx context.Context, query TopProductsQuery) ([]RankedProductItem, int, error)
	LoadProductsSnapshotByIDs(ctx context.Context, productIDs []int64) ([]RankedProductItem, error)
}