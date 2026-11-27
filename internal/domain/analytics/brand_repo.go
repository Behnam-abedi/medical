package analytics

import (
	"context"
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// BrandKeywordMetricData داده واقعی یک کلیدواژه برندی (همراه با نقاط ماهانه در دسترس) برای موتور تحلیل برند.
type BrandKeywordMetricData struct {
	KeywordID          int64
	Term               string
	ProviderName       string
	GeoScope           string
	PeriodStart        string
	PeriodEnd          string
	DataStatus         common.DataStatus
	AvgMonthlySearches *int64
	MonthlyVolumes     []KeywordMonthlyVolume
	FetchedAt          time.Time
}

// ProductBrandInput اطلاعات ورودی یک محصول برای شناسایی برندهای مرتبط و ارزیابی آن‌ها.
type ProductBrandInput struct {
	ProductID       int64
	ProductName     string
	ProductBrand    string
	CategoryName    string
	CatalogBrands   []string
	BrandKeywordMap map[string][]BrandKeywordMetricData // کلید: نام نرمال‌شده برند
}

// BrandAnalysisItem نمای کامل تحلیلی یک برند (برای نمایش کلی یا مقایسه درون یک محصول).
type BrandAnalysisItem struct {
	BrandName            string   `json:"brandName"`
	BrandFA              string   `json:"brandFa"`
	ProductCount         int64    `json:"productCount"`
	KeywordCount         int      `json:"keywordCount"`
	ProviderName         string   `json:"providerName"`
	GeoScope             string   `json:"geoScope"`
	PeriodStart          string   `json:"periodStart"`
	PeriodEnd            string   `json:"periodEnd"`
	ComparisonGroupID    string   `json:"comparisonGroupId"`
	DataStatus           string   `json:"dataStatus"` // data_available | no_data
	DemandMetric         *float64 `json:"demandMetric"`
	GrowthPct            *float64 `json:"growthPct"`
	DataConfidence       float64  `json:"dataConfidence"`
	DemandSharePct       *float64 `json:"demandSharePct"` // صرفاً در صورت یکسان بودن منبع، دوره و geoScope محاسبه می‌شود
	IsGrowing            bool     `json:"isGrowing"`
	RecommendationStatus string   `json:"recommendationStatus"` // recommended | watch | low_demand | unknown_data
	RecommendationReason string   `json:"recommendationReason"`
	FetchedAt            string   `json:"fetchedAt"`
}

// BrandComparisonResult خروجی مقایسه برندهای مرتبط با یک محصول یا کل بازار با کنترل قابلیت مقایسه.
type BrandComparisonResult struct {
	ScopeTitle          string              `json:"scopeTitle"`
	ProductID           *int64              `json:"productId,omitempty"`
	Comparable          bool                `json:"comparable"`
	ComparabilityReason string              `json:"comparabilityReason"`
	ProviderName        string              `json:"providerName"`
	GeoScope            string              `json:"geoScope"`
	PeriodStart         string              `json:"periodStart"`
	PeriodEnd           string              `json:"periodEnd"`
	TotalBrands         int                 `json:"totalBrands"`
	KnownBrandsCount    int                 `json:"knownBrandsCount"`
	UnknownBrandsCount  int                 `json:"unknownBrandsCount"`
	GrowingBrandsCount  int                 `json:"growingBrandsCount"`
	Brands              []BrandAnalysisItem `json:"brands"`
}

// BrandListQuery فیلترهای صفحه «تحلیل برندها».
type BrandListQuery struct {
	Search           string `json:"search"`
	OnlyGrowing      bool   `json:"onlyGrowing"`
	OnlyWithData     bool   `json:"onlyWithData"`
	OnlyRecommended  bool   `json:"onlyRecommended"`
	ProviderName     string `json:"providerName"`
	GeoScope         string `json:"geoScope"`
	Limit            int    `json:"limit"`
}

// BrandAnalysisRunResult گزارش اجرای تحلیل برندها و ذخیره در brand_metrics_history.
type BrandAnalysisRunResult struct {
	AnalyzedProducts   int   `json:"analyzedProducts"`
	AnalyzedBrands     int   `json:"analyzedBrands"`
	SavedRecords       int   `json:"savedRecords"`
	KnownBrandsCount   int   `json:"knownBrandsCount"`
	UnknownBrandsCount int   `json:"unknownBrandsCount"`
	DurationMs         int64 `json:"durationMs"`
}

// KeywordGroupStat آمار تجمعی کلمات کلیدی بر اساس نوع یا قصد کاربر (صرفاً بر پایه داده‌های واقعی).
type KeywordGroupStat struct {
	Key             string `json:"key"`
	KeywordCount    int64  `json:"keywordCount"`
	WithDataCount   int64  `json:"withDataCount"`
	NoDataCount     int64  `json:"noDataCount"`
	TotalVolume     *int64 `json:"totalVolume"`
}

// KeywordAnalyticsSummary گزارش جامع تحلیل کلمات کلیدی (زیرمرحله ۱۳).
type KeywordAnalyticsSummary struct {
	TotalUniqueKeywords   int64                `json:"totalUniqueKeywords"`
	WithDataCount         int64                `json:"withDataCount"`
	NoDataCount           int64                `json:"noDataCount"`
	FetchErrorCount       int64                `json:"fetchErrorCount"`
	NotFetchedCount       int64                `json:"notFetchedCount"`
	DataCoveragePct       float64              `json:"dataCoveragePct"`
	IntentBreakdown       []KeywordGroupStat   `json:"intentBreakdown"`
	TypeBreakdown         []KeywordGroupStat   `json:"typeBreakdown"`
	TopKeywords           []ProductKeywordView `json:"topKeywords"`
	TopCommercialKeywords []ProductKeywordView `json:"topCommercialKeywords"`
	TopBrandKeywords      []ProductKeywordView `json:"topBrandKeywords"`
}

// BrandRepository قرارداد مستقل دسترسی به داده‌های تحلیل برندها و خلاصه تحلیلی کلمات کلیدی.
type BrandRepository interface {
	LoadProductBrandInput(ctx context.Context, productID int64) (ProductBrandInput, error)
	ListProductIDsForBrandAnalysis(ctx context.Context, limit int) ([]int64, error)
	SaveBrandMetricsBatch(ctx context.Context, records []BrandMetricHistory) (int, error)
	ListBrandHistoryForProduct(ctx context.Context, productID int64) ([]BrandMetricHistory, error)
	ListAggregatedBrands(ctx context.Context, query BrandListQuery) (BrandComparisonResult, error)
	GetKeywordAnalyticsSummary(ctx context.Context, topLimit int) (KeywordAnalyticsSummary, error)
}