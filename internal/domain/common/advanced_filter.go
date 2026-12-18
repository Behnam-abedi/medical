package common

// AdvancedFilter ساختار یکپارچه و مشترک فیلترهای پیشرفته برای تمامی بخش‌های سامانه
// (تمامی محصولات، پردازش‌شده، ۱۰۰ محصول برتر، روندها، فرصت‌ها، تحلیل AI، مقایسه، کلمات کلیدی و لیست موجودی).
type AdvancedFilter struct {
	Brand                      string   `json:"brand"`
	CategoryID                 *int64   `json:"categoryId"`
	UncategorizedOnly          bool     `json:"uncategorizedOnly"`
	ProcessingStatus           string   `json:"processingStatus"`
	StockStatus                string   `json:"stockStatus"`
	PriceFilter                string   `json:"priceFilter"`
	TrendDirection             string   `json:"trendDirection"`
	SeasonalityStatus          string   `json:"seasonalityStatus"`
	Competition                string   `json:"competition"`
	PurchaseIntent             string   `json:"purchaseIntent"` // all | transactional | commercial | informational | navigational
	MinDemandScore             *float64 `json:"minDemandScore"`
	MaxDemandScore             *float64 `json:"maxDemandScore"`
	MinBusinessScore           *float64 `json:"minBusinessScore"`
	MaxBusinessScore           *float64 `json:"maxBusinessScore"`
	MinConfidence              *float64 `json:"minConfidence"`
	MaxConfidence              *float64 `json:"maxConfidence"`
	MinDataCoverage            *float64 `json:"minDataCoverage"`            // پوشش داده (٪) — available_weight_pct
	MaxDataCoverage            *float64 `json:"maxDataCoverage"`            // پوشش داده (٪)
	MinSearchVolume            *int64   `json:"minSearchVolume"`            // حجم جستجوی ماهانه
	MaxSearchVolume            *int64   `json:"maxSearchVolume"`            // حجم جستجوی ماهانه
	MinQoQGrowth               *float64 `json:"minQoqGrowth"`               // رشد فصلی تعدیل‌شده (٪)
	MaxQoQGrowth               *float64 `json:"maxQoqGrowth"`               // رشد فصلی تعدیل‌شده (٪)
	MinYoYGrowth               *float64 `json:"minYoyGrowth"`               // رشد سالانه تعدیل‌شده (٪)
	MaxYoYGrowth               *float64 `json:"maxYoyGrowth"`               // رشد سالانه تعدیل‌شده (٪)
	MinStabilityScore          *float64 `json:"minStabilityScore"`          // پایداری تقاضا (۰ تا ۱۰۰)
	MaxStabilityScore          *float64 `json:"maxStabilityScore"`          // پایداری تقاضا (۰ تا ۱۰۰)
	MinRelatedKeywordsWithData *int     `json:"minRelatedKeywordsWithData"` // کلمات کلیدی مرتبط دارای داده
	MaxRelatedKeywordsWithData *int     `json:"maxRelatedKeywordsWithData"` // کلمات کلیدی مرتبط دارای داده
	OnlyIncompleteData         bool     `json:"onlyIncompleteData"`
	OnlyWithErrors             bool     `json:"onlyWithErrors"`
}
