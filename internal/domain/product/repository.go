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
	ImportBatchID          *int64   `json:"importBatchId"`
	TotalRows              int      `json:"totalRows"`
	ImportedCount          int      `json:"importedCount"`
	SkippedEmptyNameCount  int      `json:"skippedEmptyNameCount"`
	CreatedCategoriesCount int      `json:"createdCategoriesCount"`
	UnparsedPriceCount     int      `json:"unparsedPriceCount"`
	Warnings               []string `json:"warnings"`
	DurationMs             int64    `json:"durationMs"`
}

// ProductBrief نمای سبک و سریع یک محصول فعال برای عملیات پالایش هوشمند و دسته‌بندی دسته‌ای (۵۰۰تایی).
type ProductBrief struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Brand        string `json:"brand"`
	CategoryID   *int64 `json:"categoryId"`
	CategoryName string `json:"categoryName"`
}

// ProductListQuery پارامترهای جستجو، فیلتر ترکیبی پیشرفته، مرتب‌سازی و صفحه‌بندی سمت دیتابیس.
type ProductListQuery struct {
	Search             string   `json:"search"`
	Brand              string   `json:"brand"`
	CategoryID         *int64   `json:"categoryId"`
	ImportBatchID      *int64   `json:"importBatchId"`
	UncategorizedOnly  bool     `json:"uncategorizedOnly"`
	ProcessingStatus   string   `json:"processingStatus"`
	StockStatus        string   `json:"stockStatus"`
	PriceFilter        string   `json:"priceFilter"`
	TrendDirection             string   `json:"trendDirection"`
	SeasonalityStatus          string   `json:"seasonalityStatus"`
	Competition                string   `json:"competition"`
	PurchaseIntent             string   `json:"purchaseIntent"`
	MinDemandScore             *float64 `json:"minDemandScore"`
	MaxDemandScore             *float64 `json:"maxDemandScore"`
	MinBusinessScore           *float64 `json:"minBusinessScore"`
	MaxBusinessScore           *float64 `json:"maxBusinessScore"`
	MinConfidence              *float64 `json:"minConfidence"`
	MaxConfidence              *float64 `json:"maxConfidence"`
	MinDataCoverage            *float64 `json:"minDataCoverage"`
	MaxDataCoverage            *float64 `json:"maxDataCoverage"`
	MinSearchVolume            *int64   `json:"minSearchVolume"`
	MaxSearchVolume            *int64   `json:"maxSearchVolume"`
	MinQoQGrowth               *float64 `json:"minQoqGrowth"`
	MaxQoQGrowth               *float64 `json:"maxQoqGrowth"`
	MinYoYGrowth               *float64 `json:"minYoyGrowth"`
	MaxYoYGrowth               *float64 `json:"maxYoyGrowth"`
	MinStabilityScore          *float64 `json:"minStabilityScore"`
	MaxStabilityScore          *float64 `json:"maxStabilityScore"`
	MinRelatedKeywordsWithData *int     `json:"minRelatedKeywordsWithData"`
	MaxRelatedKeywordsWithData *int     `json:"maxRelatedKeywordsWithData"`
	OnlyIncompleteData         bool     `json:"onlyIncompleteData"`
	OnlyWithErrors             bool     `json:"onlyWithErrors"`
	SortBy                     string   `json:"sortBy"`
	SortDir                    string   `json:"sortDir"`
	Page                       int      `json:"page"`
	PageSize                   int      `json:"pageSize"`
}

// ToAdvancedFilter فیلترهای پیشرفته یکپارچه را از ProductListQuery استخراج می‌کند.
func (q ProductListQuery) ToAdvancedFilter() *common.AdvancedFilter {
	return &common.AdvancedFilter{
		Brand:                      q.Brand,
		CategoryID:                 q.CategoryID,
		UncategorizedOnly:          q.UncategorizedOnly,
		ProcessingStatus:           q.ProcessingStatus,
		StockStatus:                q.StockStatus,
		PriceFilter:                q.PriceFilter,
		TrendDirection:             q.TrendDirection,
		SeasonalityStatus:          q.SeasonalityStatus,
		Competition:                q.Competition,
		PurchaseIntent:             q.PurchaseIntent,
		MinDemandScore:             q.MinDemandScore,
		MaxDemandScore:             q.MaxDemandScore,
		MinBusinessScore:           q.MinBusinessScore,
		MaxBusinessScore:           q.MaxBusinessScore,
		MinConfidence:              q.MinConfidence,
		MaxConfidence:              q.MaxConfidence,
		MinDataCoverage:            q.MinDataCoverage,
		MaxDataCoverage:            q.MaxDataCoverage,
		MinSearchVolume:            q.MinSearchVolume,
		MaxSearchVolume:            q.MaxSearchVolume,
		MinQoQGrowth:               q.MinQoQGrowth,
		MaxQoQGrowth:               q.MaxQoQGrowth,
		MinYoYGrowth:               q.MinYoYGrowth,
		MaxYoYGrowth:               q.MaxYoYGrowth,
		MinStabilityScore:          q.MinStabilityScore,
		MaxStabilityScore:          q.MaxStabilityScore,
		MinRelatedKeywordsWithData: q.MinRelatedKeywordsWithData,
		MaxRelatedKeywordsWithData: q.MaxRelatedKeywordsWithData,
		OnlyIncompleteData:         q.OnlyIncompleteData,
		OnlyWithErrors:             q.OnlyWithErrors,
	}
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

// MergedSourceProduct اطلاعات یک محصول اولیه که در محصول نهایی ادغام شده است (همراه با منابع و سابقه ادغام).
type MergedSourceProduct struct {
	Product      Product         `json:"product"`
	CategoryName string          `json:"categoryName"`
	HistoryID    *int64          `json:"historyId"`
	MergedAt     *string         `json:"mergedAt"`
	MergeNote    string          `json:"mergeNote"`
	Sources      []ProductSource `json:"sources"`
}

// ProductDetail اطلاعات کامل یک محصول به همراه تمامی منابع، دسته‌بندی‌ها، قیمت‌های مستقل و سوابق ادغام آن.
type ProductDetail struct {
	Product           Product               `json:"product"`
	CategoryName      string                `json:"categoryName"`
	Categories        []ProductCategoryLink `json:"categories"`
	Sources           []ProductSource       `json:"sources"`
	MergeCount        int                   `json:"mergeCount"`
	MergedFrom        []MergedSourceProduct `json:"mergedFrom"`
	MergedIntoProduct *ProductBrief         `json:"mergedIntoProduct"`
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
	ImportBatchWithMeta(ctx context.Context, meta ImportBatchMeta, rows []ImportRowInput) (ImportBatchResult, error)
	ListImportBatches(ctx context.Context, limit int) ([]ImportBatchRecord, error)
	DeleteImportBatch(ctx context.Context, batchID int64) (DeleteImportBatchResult, error)
	List(ctx context.Context, query ProductListQuery) (ProductListResult, error)
	ListForExport(ctx context.Context, query ProductListQuery) ([]ExportRow, error)
	GetFilterOptions(ctx context.Context) (FilterOptions, error)
	GetByID(ctx context.Context, id int64) (*ProductDetail, error)
	CountActive(ctx context.Context) (int64, error)
	ListActiveBriefs(ctx context.Context, offset int, limit int, uncategorizedOnly bool) ([]ProductBrief, int64, error)
	ListActiveBriefsByIDs(ctx context.Context, ids []int64) ([]ProductBrief, error)
	DeleteProductsByIDs(ctx context.Context, ids []int64) (int64, error)
	ListIDsByQuery(ctx context.Context, query ProductListQuery) ([]int64, error)
	ListRelevanceBatchBriefs(ctx context.Context, batchNumber int, batchSize int, includeReviewed bool) (RelevanceBatchSelection, error)
	ListUnreviewedRelevanceBriefs(ctx context.Context, limit int) ([]ProductBrief, RelevanceReviewStats, error)
	ResetCleanerBatches(ctx context.Context, batchSize int) (int, error)
	SaveRelevanceReviews(ctx context.Context, records []RelevanceReviewRecord) (int64, error)
	ListFlaggedIrrelevant(ctx context.Context, limit int) ([]RelevanceFlaggedItem, error)
	GetRelevanceReviewStats(ctx context.Context) (RelevanceReviewStats, error)
}

// RelevanceReviewRecord وضعیت ثبت‌شده برای بررسی مرتبط‌بودن هر محصول در دیتابیس.
type RelevanceReviewRecord struct {
	ProductID int64
	Status    string // unreviewed | flagged_irrelevant | kept_relevant | kept_by_user
	Reason    string
	Mode      string // manual | api
}

// RelevanceReviewStats آمار کلی وضعیت بررسی محصولات توسط هوش مصنوعی.
type RelevanceReviewStats struct {
	TotalActive            int64 `json:"totalActive"`
	TotalReviewed          int64 `json:"totalReviewed"`
	TotalUnreviewed        int64 `json:"totalUnreviewed"`
	TotalFlaggedIrrelevant int64 `json:"totalFlaggedIrrelevant"`
	TotalKept              int64 `json:"totalKept"`
}

// RelevanceBatchSelection خروجی یک صفحه ثابت از محصولات برای پالایش با تفکیک بررسی‌شده و بررسی‌نشده.
type RelevanceBatchSelection struct {
	Stats               RelevanceReviewStats `json:"stats"`
	BatchNumber         int                  `json:"batchNumber"`
	TotalBatches        int                  `json:"totalBatches"`
	PageTotal           int                  `json:"pageTotal"`
	PageUnreviewedCount int                  `json:"pageUnreviewedCount"`
	PageAlreadyReviewed int                  `json:"pageAlreadyReviewed"`
	AllPageReviewed     bool                 `json:"allPageReviewed"`
	PageEmptyDeleted    bool                 `json:"pageEmptyDeleted"`
	PageProductIDs      []int64              `json:"pageProductIds"`
	Items               []ProductBrief       `json:"items"`
}

// RelevanceFlaggedItem محصول علامت‌گذاری‌شده به‌عنوان نامرتبط که هنوز توسط کاربر حذف یا حفظ نشده است.
type RelevanceFlaggedItem struct {
	ProductID    int64   `json:"productId"`
	ProductName  string  `json:"productName"`
	Brand        string  `json:"brand"`
	CategoryName string  `json:"categoryName"`
	Reason       string  `json:"reason"`
	Mode         string  `json:"mode"`
	ReviewedAt   *string `json:"reviewedAt"`
}