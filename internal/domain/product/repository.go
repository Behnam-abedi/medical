package product

import (
	"context"

	"medmarket-intelligence/internal/domain/common"
)

// ImportRowInput ساختار استاندارد یک ردیف معتبر برای ورود به دیتابیس.
type ImportRowInput struct {
	ExternalCode    string
	Name            string
	NormalizedName  string
	Brand           string
	CategoryName    string
	Description     string
	BuyPrice        *int64
	SellPrice       *int64
	StockStatus     string
	SourceSite      string
	SourceURL       string
	SourceProductID string
	RawKeywords     string
}

// ImportBatchResult گزارش شفاف نتیجه ورود دسته‌ای محصولات.
type ImportBatchResult struct {
	TotalRows              int      `json:"totalRows"`
	ImportedCount          int      `json:"importedCount"`
	SkippedEmptyNameCount  int      `json:"skippedEmptyNameCount"`
	CreatedCategoriesCount int      `json:"createdCategoriesCount"`
	UnparsedPriceCount     int      `json:"unparsedPriceCount"`
	Warnings               []string `json:"warnings"`
	DurationMs             int64    `json:"durationMs"`
}

// ProductListQuery پارامترهای جستجو، فیلتر ترکیبی پیشرفته، مرتب‌سازی و صفحه‌بندی سمت دیتابیس.
type ProductListQuery struct {
	Search             string   `json:"search"`
	Brand              string   `json:"brand"`
	CategoryID         *int64   `json:"categoryId"`
	UncategorizedOnly  bool     `json:"uncategorizedOnly"`
	ProcessingStatus   string   `json:"processingStatus"`
	StockStatus        string   `json:"stockStatus"`
	PriceFilter        string   `json:"priceFilter"`
	TrendDirection     string   `json:"trendDirection"`
	Competition        string   `json:"competition"`
	MinDemandScore     *float64 `json:"minDemandScore"`
	MaxDemandScore     *float64 `json:"maxDemandScore"`
	MinBusinessScore   *float64 `json:"minBusinessScore"`
	MaxBusinessScore   *float64 `json:"maxBusinessScore"`
	MinConfidence      *float64 `json:"minConfidence"`
	MaxConfidence      *float64 `json:"maxConfidence"`
	MinSearchVolume    *int64   `json:"minSearchVolume"`
	MaxSearchVolume    *int64   `json:"maxSearchVolume"`
	MinQoQGrowth       *float64 `json:"minQoqGrowth"`
	MaxQoQGrowth       *float64 `json:"maxQoqGrowth"`
	MinYoYGrowth       *float64 `json:"minYoyGrowth"`
	MaxYoYGrowth       *float64 `json:"maxYoyGrowth"`
	OnlyIncompleteData bool     `json:"onlyIncompleteData"`
	OnlyWithErrors     bool     `json:"onlyWithErrors"`
	SortBy             string   `json:"sortBy"`
	SortDir            string   `json:"sortDir"`
	Page               int      `json:"page"`
	PageSize           int      `json:"pageSize"`
}

// ProductListItem ردیف خلاصه هر محصول برای جدول پیشرفته (مقادیر تحلیلی ناموجود به‌صورت nil برمی‌گردند).
type ProductListItem struct {
	ID                       int64                   `json:"id"`
	ExternalCode             string                  `json:"externalCode"`
	Name                     string                  `json:"name"`
	Brand                    string                  `json:"brand"`
	CategoryID               *int64                  `json:"categoryId"`
	CategoryName             string                  `json:"categoryName"`
	ProcessingStatus         common.ProcessingStatus `json:"processingStatus"`
	BuyPrice                 *int64                  `json:"buyPrice"`
	SellPrice                *int64                  `json:"sellPrice"`
	StockStatus              string                  `json:"stockStatus"`
	SourceSite               string                  `json:"sourceSite"`
	SourcesCount             int                     `json:"sourcesCount"`
	DemandScore              *float64                `json:"demandScore"`
	BusinessOpportunityScore *float64                `json:"businessOpportunityScore"`
	DataConfidenceScore      *float64                `json:"dataConfidenceScore"`
	AvgMonthlySearches       *int64                  `json:"avgMonthlySearches"`
	QoQGrowthPct             *float64                `json:"qoqGrowthPct"`
	YoYGrowthPct             *float64                `json:"yoyGrowthPct"`
	TrendDirection           string                  `json:"trendDirection"`
	SeasonalityStatus        string                  `json:"seasonalityStatus"`
	PeakMonth                string                  `json:"peakMonth"`
	Competition              string                  `json:"competition"`
	HasOpenErrors            bool                    `json:"hasOpenErrors"`
	FirstImportedAt          string                  `json:"firstImportedAt"`
	LastProcessedAt          string                  `json:"lastProcessedAt"`
}

// ProductListResult خروجی صفحه‌بندی‌شده لیست محصولات.
type ProductListResult struct {
	Items      []ProductListItem `json:"items"`
	Total      int64             `json:"total"`
	Page       int               `json:"page"`
	PageSize   int               `json:"pageSize"`
	TotalPages int               `json:"totalPages"`
}

// ProductDetail اطلاعات کامل یک محصول به همراه تمامی منابع و قیمت‌های مستقل آن.
type ProductDetail struct {
	Product      Product         `json:"product"`
	CategoryName string          `json:"categoryName"`
	Sources      []ProductSource `json:"sources"`
}

// FilterOptions مقادیر واقعی موجود در دیتابیس برای پر کردن فیلترهای رابط کاربری.
type FilterOptions struct {
	Brands      []string            `json:"brands"`
	Categories  []CategoryWithCount `json:"categories"`
	SourceSites []string            `json:"sourceSites"`
}

// ExportRow ردیف کامل اطلاعات پایه و تحلیلی هر محصول برای خروجی Excel و CSV.
type ExportRow struct {
	ID                       int64
	ExternalCode             string
	Name                     string
	Brand                    string
	CategoryName             string
	Description              string
	BuyPrice                 *int64
	SellPrice                *int64
	StockStatus              string
	SourceSite               string
	SourceURL                string
	SourcesCount             int
	ProcessingStatus         string
	FirstImportedAt          string
	LastProcessedAt          string
	DemandScore              *float64
	BusinessOpportunityScore *float64
	DataConfidenceScore      *float64
	AvgMonthlySearches       *int64
	QoQGrowthPct             *float64
	YoYGrowthPct             *float64
	TrendDirection           string
	SeasonalityStatus        string
	PeakMonth                string
	Competition              string
	ScoringVersion           string
}

// Repository قرارداد مستقل دسترسی به داده‌های محصولات (قابل پیاده‌سازی برای SQLite و PostgreSQL).
type Repository interface {
	ImportBatch(ctx context.Context, rows []ImportRowInput) (ImportBatchResult, error)
	List(ctx context.Context, query ProductListQuery) (ProductListResult, error)
	ListForExport(ctx context.Context, query ProductListQuery) ([]ExportRow, error)
	GetFilterOptions(ctx context.Context) (FilterOptions, error)
	GetByID(ctx context.Context, id int64) (*ProductDetail, error)
	CountActive(ctx context.Context) (int64, error)
}