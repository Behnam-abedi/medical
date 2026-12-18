package analytics

import (
	"context"
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// TrendMonthPoint یک نقطه ماهانه در تایم‌لاین ۲۴ ماهه (مقدار nil یعنی ماه فاقد داده و هرگز عدد صفر جعلی نیست).
type TrendMonthPoint struct {
	YearMonth    string            `json:"yearMonth"`    // قالب YYYY-MM
	LabelFA      string            `json:"labelFa"`      // نمایش کوتاه فارسی ماه
	Value        *float64          `json:"value"`        // nil برای ماه فاقد داده
	DataStatus   common.DataStatus `json:"dataStatus"`   // data_available | no_data
	IsPeak       bool              `json:"isPeak"`
	KeywordCount int               `json:"keywordCount"`
}

// ProductKeywordMonthlySeries داده ماهانه آخرین رکورد یک کلیدواژه متصل به محصول (برای ورودی موتور تحلیل روند).
type ProductKeywordMonthlySeries struct {
	KeywordID          int64
	Term               string
	RelevanceScore     float64
	ProviderName       string
	GeoScope           string
	DataNature         common.DataNature
	Unit               string
	DataStatus         common.DataStatus
	AvgMonthlySearches *int64
	MonthlyVolumes     []KeywordMonthlyVolume
	FetchedAt          time.Time
}

// ProductTrendInput ورودی کامل یک محصول برای موتور محاسباتی تحلیل تقاضا و روند ۲۴ ماهه.
type ProductTrendInput struct {
	ProductID      int64
	ProductName    string
	Brand          string
	CategoryName   string
	KeywordSeries  []ProductKeywordMonthlySeries
	RelativeTrends []TrendsSeriesView
}

// ProductTrendAnalysis خروجی جامع تحلیل تقاضا، رشد تعدیل‌شده، پایداری، فصلی بودن و تایم‌لاین ۲۴ ماهه یک محصول.
type ProductTrendAnalysis struct {
	ProductID               int64              `json:"productId"`
	ProductName             string             `json:"productName"`
	Brand                   string             `json:"brand"`
	CategoryName            string             `json:"categoryName"`
	ProviderName            string             `json:"providerName"`
	GeoScope                string             `json:"geoScope"`
	DataNature              string             `json:"dataNature"`
	Unit                    string             `json:"unit"`
	DataStatus              string             `json:"dataStatus"` // data_available | no_data
	AvgMonthlySearches      *float64           `json:"avgMonthlySearches"`
	LatestMonthVolume       *float64           `json:"latestMonthVolume"`
	TotalWindowMonths       int                `json:"totalWindowMonths"`
	ValidMonthsCount        int                `json:"validMonthsCount"`
	MissingMonthsCount      int                `json:"missingMonthsCount"`
	QoQGrowthPct            *float64           `json:"qoqGrowthPct"`
	AdjustedQoQGrowthPct    *float64           `json:"adjustedQoqGrowthPct"`
	YoYGrowthPct            *float64           `json:"yoyGrowthPct"`
	AdjustedYoYGrowthPct    *float64           `json:"adjustedYoyGrowthPct"`
	BaseVolumeDampingFactor float64            `json:"baseVolumeDampingFactor"`
	SlopePerMonthPct        *float64           `json:"slopePerMonthPct"`
	StabilityScore          *float64           `json:"stabilityScore"`
	CoefficientOfVariation  *float64           `json:"coefficientOfVariation"`
	TrendDirection          string             `json:"trendDirection"`    // rising | falling | stable | insufficient_data
	SeasonalityStatus       string             `json:"seasonalityStatus"` // seasonal | non_seasonal | insufficient_data
	PeakMonth               string             `json:"peakMonth"`         // YYYY-MM
	PeakMonthLabelFA        string             `json:"peakMonthLabelFa"`
	PeakToMedianRatio       *float64           `json:"peakToMedianRatio"`
	TrendConfidence         float64            `json:"trendConfidence"`
	PositiveSignals         []string           `json:"positiveSignals"`
	RiskSignals             []string           `json:"riskSignals"`
	SummaryText             string             `json:"summaryText"`
	Series24M               []TrendMonthPoint  `json:"series24m"`
	RelativeTrends          []TrendsSeriesView `json:"relativeTrends"`
	AnalyzedAt              string             `json:"analyzedAt"`
}

// TrendOverviewQuery پارامترهای فیلتر صفحات «محصولات صعودی»، «نزولی»، «پایدار» و تحلیل تقاضا.
type TrendOverviewQuery struct {
	Search            string                 `json:"search"`
	TrendDirection    string                 `json:"trendDirection"`    // all | rising | falling | stable | insufficient_data
	SeasonalityStatus string                 `json:"seasonalityStatus"` // all | seasonal | non_seasonal | insufficient_data
	CategoryName      string                 `json:"categoryName"`
	Brand             string                 `json:"brand"`
	OnlyWithData      bool                   `json:"onlyWithData"`
	SortBy            string                 `json:"sortBy"` // adjusted_qoq | adjusted_yoy | volume | stability | confidence
	Limit             int                    `json:"limit"`
	AdvancedFilter    *common.AdvancedFilter `json:"advancedFilter,omitempty"`
}

// TrendOverviewResult خروجی نمای کلی روند تقاضای محصولات با آمار تفکیکی واقعی.
type TrendOverviewResult struct {
	TotalEvaluated    int                    `json:"totalEvaluated"`
	RisingCount       int                    `json:"risingCount"`
	FallingCount      int                    `json:"fallingCount"`
	StableCount       int                    `json:"stableCount"`
	SeasonalCount     int                    `json:"seasonalCount"`
	InsufficientCount int                    `json:"insufficientCount"`
	Items             []ProductTrendAnalysis `json:"items"`
}

// TrendRepository قرارداد مستقل دسترسی به داده‌های تاریخی موردنیاز تحلیل روند ۲۴ ماهه.
type TrendRepository interface {
	LoadProductTrendInput(ctx context.Context, productID int64) (ProductTrendInput, error)
	LoadBatchTrendInputs(ctx context.Context, onlyWithMetrics bool, limit int) ([]ProductTrendInput, error)
	LoadBatchTrendInputsFiltered(ctx context.Context, query TrendOverviewQuery, onlyWithMetrics bool, limit int) ([]ProductTrendInput, error)
}