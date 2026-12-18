package analytics

import (
	"context"

	"medmarket-intelligence/internal/domain/common"
)

// ExtractedKeyword یک کلمه کلیدی استخراج‌شده برای یک محصول پیش از ذخیره در دیتابیس.
type ExtractedKeyword struct {
	Term           string  `json:"term"`
	NormalizedTerm string  `json:"normalizedTerm"`
	Language       string  `json:"language"`       // "fa" | "en"
	KeywordType    string  `json:"keywordType"`    // primary | alternative | synonym | english | related | long_tail | commercial | purchase_intent | informational | common_typo | brand | use_case
	IntentType     string  `json:"intentType"`     // transactional | commercial | informational | navigational | unknown
	IsBrandKeyword bool    `json:"isBrandKeyword"`
	RelevanceScore float64 `json:"relevanceScore"`
	SourceType     string  `json:"sourceType"`     // extracted | manual | imported_seed
}

// KeywordListQuery پارامترهای جستجو، فیلتر و صفحه‌بندی صفحه «کلمات کلیدی».
type KeywordListQuery struct {
	Search          string                 `json:"search"`
	ProductID       *int64                 `json:"productId"`
	KeywordType     string                 `json:"keywordType"`
	IntentType      string                 `json:"intentType"`
	Language        string                 `json:"language"`
	DataStatus      string                 `json:"dataStatus"` // all | data_available | no_data | fetch_error | not_fetched
	OnlyBrand       bool                   `json:"onlyBrand"`
	IncludeExcluded bool                   `json:"includeExcluded"`
	SortBy          string                 `json:"sortBy"`  // relevance | volume | competition | id
	SortDir         string                 `json:"sortDir"` // asc | desc
	Page            int                    `json:"page"`
	PageSize        int                    `json:"pageSize"`
	AdvancedFilter  *common.AdvancedFilter `json:"advancedFilter,omitempty"`
}

// ProductKeywordView نمای کامل هر کلمه کلیدی متصل به محصول همراه با آخرین متریک‌های واقعی (بدون عدد ساختگی).
type ProductKeywordView struct {
	LinkID             int64    `json:"linkId"`
	ProductID          int64    `json:"productId"`
	ProductName        string   `json:"productName"`
	KeywordID          int64    `json:"keywordId"`
	Term               string   `json:"term"`
	Language           string   `json:"language"`
	KeywordType        string   `json:"keywordType"`
	IntentType         string   `json:"intentType"`
	IsBrandKeyword     bool     `json:"isBrandKeyword"`
	RelevanceScore     float64  `json:"relevanceScore"`
	SourceType         string   `json:"sourceType"`
	IsExcluded         bool     `json:"isExcluded"`
	AvgMonthlySearches *int64   `json:"avgMonthlySearches"`
	Competition        string   `json:"competition"`
	CompetitionIndex   *float64 `json:"competitionIndex"`
	DataStatus         string   `json:"dataStatus"` // data_available | no_data | fetch_error | not_fetched
	ProviderName       string   `json:"providerName"`
	GeoScope           string   `json:"geoScope"`
	DataNature         string   `json:"dataNature"`
	HasMonthlyHistory  bool     `json:"hasMonthlyHistory"`
	DemandSharePct     *float64 `json:"demandSharePct"`
	FetchedAt          string   `json:"fetchedAt"`
}

// KeywordListResult خروجی صفحه‌بندی‌شده لیست کلمات کلیدی.
type KeywordListResult struct {
	Items      []ProductKeywordView `json:"items"`
	Total      int64                `json:"total"`
	Page       int                  `json:"page"`
	PageSize   int                  `json:"pageSize"`
	TotalPages int                  `json:"totalPages"`
}

// KeywordOverviewStats آمار کلی واقعی مخزن کلمات کلیدی.
type KeywordOverviewStats struct {
	TotalUniqueKeywords    int64            `json:"totalUniqueKeywords"`
	TotalProductLinks      int64            `json:"totalProductLinks"`
	ActiveProductLinks     int64            `json:"activeProductLinks"`
	ExcludedLinks          int64            `json:"excludedLinks"`
	ProductsWithKeywords   int64            `json:"productsWithKeywords"`
	ProductsWithoutKeyword int64            `json:"productsWithoutKeywords"`
	BrandKeywordsCount     int64            `json:"brandKeywordsCount"`
	TypeCounts             map[string]int64 `json:"typeCounts"`
	IntentCounts           map[string]int64 `json:"intentCounts"`
}

// AddManualKeywordRequest ورودی افزودن دستی یک کلمه کلیدی به محصول مشخص.
type AddManualKeywordRequest struct {
	ProductID      int64   `json:"productId"`
	Term           string  `json:"term"`
	KeywordType    string  `json:"keywordType"`
	IntentType     string  `json:"intentType"`
	IsBrandKeyword bool    `json:"isBrandKeyword"`
	RelevanceScore float64 `json:"relevanceScore"`
}

// ProductKeywordSourceInput داده‌های ورودی یک محصول برای موتور استخراج کلمات کلیدی.
type ProductKeywordSourceInput struct {
	ProductID    int64
	Name         string
	Brand        string
	CategoryName string
	Description  string
	RawKeywords  string
}

// KeywordRepository قرارداد مستقل ذخیره‌سازی و خواندن کلمات کلیدی.
type KeywordRepository interface {
	GetProductForExtraction(ctx context.Context, productID int64) (ProductKeywordSourceInput, error)
	ListProductsForBatchExtraction(ctx context.Context, onlyWithoutKeywords bool, limit int) ([]ProductKeywordSourceInput, error)
	UpsertProductKeywords(ctx context.Context, productID int64, extracted []ExtractedKeyword) (int, error)
	AddManualProductKeyword(ctx context.Context, req AddManualKeywordRequest) (ProductKeywordView, error)
	SetProductKeywordExcluded(ctx context.Context, productID int64, keywordID int64, excluded bool) error
	List(ctx context.Context, query KeywordListQuery) (KeywordListResult, error)
	ListByProduct(ctx context.Context, productID int64, includeExcluded bool) ([]ProductKeywordView, error)
	GetStats(ctx context.Context) (KeywordOverviewStats, error)
}