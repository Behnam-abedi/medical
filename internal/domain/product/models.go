package product

import (
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// Category ساختار درختی دسته‌بندی محصولات با تفکیک منبع ایجاد و وضعیت سه‌حالته.
type Category struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	ParentID    *int64    `json:"parentId"`
	SourceType  string    `json:"sourceType"`
	Status      string    `json:"status"`
	IsConfirmed bool      `json:"isConfirmed"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ProductCategoryLink اتصال چنددسته‌ای یک محصول به هر دسته‌بندی همراه با دسته‌بندی اصلی و منبع ثبت.
type ProductCategoryLink struct {
	CategoryID   int64    `json:"categoryId"`
	CategoryName string   `json:"categoryName"`
	Slug         string   `json:"slug"`
	Status       string   `json:"status"`
	IsPrimary    bool     `json:"isPrimary"`
	Confidence   *float64 `json:"confidence"`
	SourceType   string   `json:"sourceType"`
}

// Product موجودیت اصلی هر محصول در بانک اطلاعاتی (هیچ محصولی به دلیل امتیاز پایین حذف نمی‌شود).
type Product struct {
	ID                  int64                   `json:"id"`
	ExternalCode        string                  `json:"externalCode"`
	Name                string                  `json:"name"`
	NormalizedName      string                  `json:"normalizedName"`
	Brand                string                  `json:"brand"`
	BrandID              *int64                  `json:"brandId"`
	CategoryID           *int64                  `json:"categoryId"`
	SuggestedCategoryID  *int64                  `json:"suggestedCategoryId"`
	RawImportCategory    string                  `json:"rawImportCategory"`
	Description          string                  `json:"description"`
	ProcessingStatus    common.ProcessingStatus `json:"processingStatus"`
	IsMerged             bool                    `json:"isMerged"`
	MergedIntoID         *int64                  `json:"mergedIntoId"`
	ImportBatchID        *int64                  `json:"importBatchId"`
	AICatBrandStatus     string                  `json:"aiCatBrandStatus"`
	AICatBrandConfidence *float64                `json:"aiCatBrandConfidence"`
	AICatBrandNote       string                  `json:"aiCatBrandNote"`
	AICatBrandReviewedAt *time.Time              `json:"aiCatBrandReviewedAt"`
	FirstImportedAt      time.Time               `json:"firstImportedAt"`
	LastProcessedAt     *time.Time              `json:"lastProcessedAt"`
	CreatedAt           time.Time               `json:"createdAt"`
	UpdatedAt           time.Time               `json:"updatedAt"`
}

// ImportBatchRecord اطلاعات هر فایل/لیست محصولات واردشده برای پیگیری و امکان حذف مستقل آن لیست.
type ImportBatchRecord struct {
	ID                     int64  `json:"id"`
	FileName               string `json:"fileName"`
	SheetName              string `json:"sheetName"`
	DefaultSourceSite      string `json:"defaultSourceSite"`
	TotalRows              int    `json:"totalRows"`
	ImportedCount          int    `json:"importedCount"`
	SkippedEmptyNameCount  int    `json:"skippedEmptyNameCount"`
	CreatedCategoriesCount int    `json:"createdCategoriesCount"`
	ActiveProductsCount    int64  `json:"activeProductsCount"`
	CreatedAt              string `json:"createdAt"`
}

// ImportBatchMeta مشخصات فایل ورودی هنگام ثبت یک لیست جدید محصولات.
type ImportBatchMeta struct {
	FileName                 string
	SheetName                string
	DefaultSourceSite        string
	SkipAutoCreateCategories bool
}

// DeleteImportBatchResult گزارش حذف کامل یک لیست واردشده و تمام اطلاعات وابسته به آن.
type DeleteImportBatchResult struct {
	BatchID           int64  `json:"batchId"`
	FileName          string `json:"fileName"`
	DeletedProducts   int64  `json:"deletedProducts"`
	DeletedCategories int64  `json:"deletedCategories"`
	DeletedKeywords   int64  `json:"deletedKeywords"`
	DeletedJobs       int64  `json:"deletedJobs"`
	Message           string `json:"message"`
}

// ProductSource اطلاعات منبع، قیمت خرید/فروش و موجودی به‌صورت مستقل از امتیاز تقاضا.
type ProductSource struct {
	ID                int64     `json:"id"`
	ProductID         int64     `json:"productId"`
	OriginalProductID *int64    `json:"originalProductId"`
	SourceSite        string    `json:"sourceSite"`
	SourceURL       string    `json:"sourceUrl"`
	SourceProductID string    `json:"sourceProductId"`
	BuyPrice        *int64    `json:"buyPrice"`
	SellPrice       *int64    `json:"sellPrice"`
	StockStatus     string    `json:"stockStatus"`
	RawKeywords     string    `json:"rawKeywords"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// MergeCandidate پیشنهاد سیستمی برای محصولات مشابه در انتظار تأیید یا رد دستی کاربر.
type MergeCandidate struct {
	ID              int64      `json:"id"`
	ProductAID      int64      `json:"productAId"`
	ProductBID      int64      `json:"productBId"`
	SimilarityScore float64    `json:"similarityScore"`
	MatchReason     string     `json:"matchReason"`
	Status          string     `json:"status"`
	ReviewedAt      *time.Time `json:"reviewedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// MergeHistory تاریخچه کامل ادغام‌ها همراه با Snapshot جهت امکان بازگردانی (Undo Merge).
type MergeHistory struct {
	ID               int64      `json:"id"`
	PrimaryProductID int64      `json:"primaryProductId"`
	MergedProductID  int64      `json:"mergedProductId"`
	SnapshotJSON     string     `json:"snapshotJson"`
	MergedAt         time.Time  `json:"mergedAt"`
	RevertedAt       *time.Time `json:"revertedAt"`
	Note             string     `json:"note"`
}