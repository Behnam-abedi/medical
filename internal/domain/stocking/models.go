package stocking

// StockingItem ردیف کامل یک محصول در «لیست محصولات جهت موجود کردن در سایت» همراه با یادداشت (نوت) و شاخص‌های واقعی بازار.
type StockingItem struct {
	ID                       int64    `json:"id"`
	ProductID                int64    `json:"productId"`
	ProductName              string   `json:"productName"`
	Brand                    string   `json:"brand"`
	CategoryName             string   `json:"categoryName"`
	ExternalCode             string   `json:"externalCode"`
	BuyPrice                 *int64   `json:"buyPrice"`
	SellPrice                *int64   `json:"sellPrice"`
	StockStatus              string   `json:"stockStatus"`
	SourceSite               string   `json:"sourceSite"`
	DemandScore              *float64 `json:"demandScore"`
	BusinessOpportunityScore *float64 `json:"businessOpportunityScore"`
	DataConfidenceScore      *float64 `json:"dataConfidenceScore"`
	AvgMonthlySearches       *int64   `json:"avgMonthlySearches"`
	QoQGrowthPct             *float64 `json:"qoqGrowthPct"`
	TrendDirection           string   `json:"trendDirection"`
	Competition              string   `json:"competition"`
	Note                     string   `json:"note"`
	Priority                 string   `json:"priority"`  // high | medium | low
	Status                   string   `json:"status"`    // planned | ordered | stocked
	TargetQty                *int     `json:"targetQty"` // تعداد هدف اختیاری
	CreatedAt                string   `json:"createdAt"`
	UpdatedAt                string   `json:"updatedAt"`
}

// ListQuery فیلترهای جستجو و نمایش درون صفحه لیست موجودکردن در سایت.
type ListQuery struct {
	Search   string `json:"search"`
	Status   string `json:"status"`   // all | planned | ordered | stocked
	Priority string `json:"priority"` // all | high | medium | low
}

// ListResult خروجی فهرست محصولات لیست موجودی همراه با آمار خلاصه.
type ListResult struct {
	TotalCount   int            `json:"totalCount"`
	PlannedCount int            `json:"plannedCount"`
	OrderedCount int            `json:"orderedCount"`
	StockedCount int            `json:"stockedCount"`
	HighCount    int            `json:"highCount"`
	Items        []StockingItem `json:"items"`
}

// AddProductsRequest ورودی افزودن یک یا چند محصول به لیست موجودی.
type AddProductsRequest struct {
	ProductIDs []int64 `json:"productIds"`
	DefaultNote string `json:"defaultNote"`
	Priority   string  `json:"priority"`
}

// AddProductsResult نتیجه افزودن محصولات به لیست موجودی.
type AddProductsResult struct {
	AddedCount   int `json:"addedCount"`
	SkippedCount int `json:"skippedCount"`
	TotalInList  int `json:"totalInList"`
}

// UpdateItemRequest ورودی ویرایش نوت، اولویت، وضعیت یا تعداد یک محصول در لیست موجودی.
type UpdateItemRequest struct {
	ProductID int64  `json:"productId"`
	Note      string `json:"note"`
	Priority  string `json:"priority"`
	Status    string `json:"status"`
	TargetQty *int   `json:"targetQty"`
}

// ExportRequest درخواست خروجی گرفتن از لیست موجودکردن در سایت با فرمت HTML یا PDF.
type ExportRequest struct {
	Format       string    `json:"format"`       // html | pdf
	OutputPath   string    `json:"outputPath"`
	Title        string    `json:"title"`
	CalendarMode string    `json:"calendarMode"` // jalali | gregorian
	Filter       ListQuery `json:"filter"`
}

// ExportResult گزارش خروجی ذخیره‌شده لیست موجودی.
type ExportResult struct {
	Format     string `json:"format"`
	FilePath   string `json:"filePath"`
	ItemCount  int    `json:"itemCount"`
	SizeBytes  int64  `json:"sizeBytes"`
	DurationMs int64  `json:"durationMs"`
	Note       string `json:"note"`
}
