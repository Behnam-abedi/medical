package product

import (
	"context"
	"time"
)

// CategoryWithCount اطلاعات هر دسته‌بندی همراه با نام والد، وضعیت سه‌حالته و تعداد محصولات فعال آن.
type CategoryWithCount struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	ParentID     *int64    `json:"parentId"`
	ParentName   string    `json:"parentName"`
	SourceType   string    `json:"sourceType"`
	Status       string    `json:"status"`
	IsConfirmed  bool      `json:"isConfirmed"`
	ProductCount int64     `json:"productCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// CreateCategoryInput ورودی ساخت دسته‌بندی جدید.
type CreateCategoryInput struct {
	Name       string `json:"name"`
	ParentID   *int64 `json:"parentId"`
	SourceType string `json:"sourceType,omitempty"`
	Status     string `json:"status,omitempty"`
}

// UpdateCategoryInput ورودی ویرایش نام، والد یا وضعیت دسته‌بندی.
type UpdateCategoryInput struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parentId"`
	Status   string `json:"status"`
}

// AssignCategoryRequest ورودی اختصاص یک دسته‌بندی به یک یا چند محصول.
type AssignCategoryRequest struct {
	ProductIDs []int64 `json:"productIds"`
	CategoryID *int64  `json:"categoryId"`
}

// BulkDeleteCategoriesResult گزارش حذف گروهی دسته‌بندی‌ها بدون حذف محصولات مرتبط.
type BulkDeleteCategoriesResult struct {
	RequestedCount int   `json:"requestedCount"`
	DeletedCount   int64 `json:"deletedCount"`
	Message        string `json:"message"`
}

// BulkUpdateCategoryStatusRequest ورودی تغییر گروهی وضعیت دسته‌بندی‌ها (تأیید، پیشنهادی، غیرفعال).
type BulkUpdateCategoryStatusRequest struct {
	CategoryIDs []int64 `json:"categoryIds"`
	Status      string  `json:"status"`
}

// ExtractImportCategoriesResult گزارش استخراج مستقل دسته‌بندی‌های خام موجود در فایل‌های واردشده به‌عنوان پیشنهاد.
type ExtractImportCategoriesResult struct {
	FoundUniqueCount      int                 `json:"foundUniqueCount"`
	CreatedSuggestedCount int                 `json:"createdSuggestedCount"`
	AlreadyExistingCount  int                 `json:"alreadyExistingCount"`
	SuggestedCategories   []CategoryWithCount `json:"suggestedCategories"`
	Message               string              `json:"message"`
}

// SetProductCategoriesRequest ورودی تنظیم چنددسته‌ای یک محصول (همراه با انتخاب دسته اصلی).
type SetProductCategoriesRequest struct {
	ProductID         int64   `json:"productId"`
	CategoryIDs       []int64 `json:"categoryIds"`
	PrimaryCategoryID *int64  `json:"primaryCategoryId"`
}

// MergeCategoriesRequest ورودی ادغام یک دسته‌بندی کم‌امتیاز/اضافی در یک دسته‌بندی مقصد قوی‌تر (با حفظ و انتقال تمام محصولات).
type MergeCategoriesRequest struct {
	SourceCategoryID int64 `json:"sourceCategoryId"`
	TargetCategoryID int64 `json:"targetCategoryId"`
	DeleteSource     bool  `json:"deleteSource"`
}

// MergeCategoriesResult گزارش ادغام دو دسته‌بندی و انتقال محصولات و زیردسته‌ها.
type MergeCategoriesResult struct {
	SourceCategoryID        int64  `json:"sourceCategoryId"`
	TargetCategoryID        int64  `json:"targetCategoryId"`
	SourceCategoryName      string `json:"sourceCategoryName"`
	TargetCategoryName      string `json:"targetCategoryName"`
	MovedProductsCount      int64  `json:"movedProductsCount"`
	MovedSubcategoriesCount int64  `json:"movedSubcategoriesCount"`
	Message                 string `json:"message"`
}

// CategoryRepository قرارداد دسترسی به دسته‌بندی‌ها.
type CategoryRepository interface {
	ListWithCounts(ctx context.Context) ([]CategoryWithCount, error)
	Create(ctx context.Context, input CreateCategoryInput) (CategoryWithCount, error)
	Update(ctx context.Context, input UpdateCategoryInput) (CategoryWithCount, error)
	Delete(ctx context.Context, id int64) error
	DeleteBatch(ctx context.Context, ids []int64) (BulkDeleteCategoriesResult, error)
	MergeCategoryInto(ctx context.Context, req MergeCategoriesRequest) (MergeCategoriesResult, error)
	UpdateStatusBatch(ctx context.Context, req BulkUpdateCategoryStatusRequest) (int64, error)
	ExtractFromImportRaw(ctx context.Context, importBatchID *int64) (ExtractImportCategoriesResult, error)
	SeedStandardMedical(ctx context.Context) (int, error)
	AssignProductsCategory(ctx context.Context, req AssignCategoryRequest) (int64, error)
	SetProductCategories(ctx context.Context, req SetProductCategoriesRequest) error
	ListCategoriesForProduct(ctx context.Context, productID int64) ([]ProductCategoryLink, error)
	ConfirmSuggestedCategory(ctx context.Context, productID int64) error
	RejectSuggestedCategory(ctx context.Context, productID int64) error
}

// ScanProductLite ساختار سبک هر محصول برای اجرای سریع اسکن تشابه روی ۱۱ تا ۱۰۰ هزار محصول.
type ScanProductLite struct {
	ID             int64
	Name           string
	NormalizedName string
	Brand          string
}

// DetectedCandidate جفت محصول مشابه کشف‌شده توسط موتور تشابه‌یابی.
type DetectedCandidate struct {
	ProductAID      int64
	ProductBID      int64
	SimilarityScore float64
	MatchReason     string
}

// DedupScanOptions تنظیمات قابل کنترل اسکن محصولات مشابه.
type DedupScanOptions struct {
	MinSimilarity float64 `json:"minSimilarity"`
	MaxCandidates int     `json:"maxCandidates"`
}

// DedupScanResult گزارش اجرای اسکن تشابه‌یابی (هیچ ادغام خودکاری انجام نمی‌شود).
type DedupScanResult struct {
	ScannedProducts   int   `json:"scannedProducts"`
	MatchedPairs      int   `json:"matchedPairs"`
	SavedOrUpdated    int   `json:"savedOrUpdated"`
	PendingTotal      int64 `json:"pendingTotal"`
	DurationMs        int64 `json:"durationMs"`
}

// MergeProductSummary خلاصه اطلاعات هر محصول برای مقایسه کنار هم پیش از تأیید ادغام.
type MergeProductSummary struct {
	ID           int64           `json:"id"`
	ExternalCode string          `json:"externalCode"`
	Name         string          `json:"name"`
	Brand        string          `json:"brand"`
	CategoryName string          `json:"categoryName"`
	Description  string          `json:"description"`
	Sources      []ProductSource `json:"sources"`
}

// MergeCandidateView نمای کامل یک جفت محصول مشکوک برای بررسی دستی کاربر.
type MergeCandidateView struct {
	ID              int64               `json:"id"`
	SimilarityScore float64             `json:"similarityScore"`
	MatchReason     string              `json:"matchReason"`
	Status          string              `json:"status"`
	CreatedAt       string              `json:"createdAt"`
	ProductA        MergeProductSummary `json:"productA"`
	ProductB        MergeProductSummary `json:"productB"`
}

// MergeCandidateListResult لیست صفحه‌بندی‌شده پیشنهادهای ادغام در انتظار بررسی.
type MergeCandidateListResult struct {
	Items      []MergeCandidateView `json:"items"`
	Total      int64                `json:"total"`
	Page       int                  `json:"page"`
	PageSize   int                  `json:"pageSize"`
	TotalPages int                  `json:"totalPages"`
}

// ApproveMergeRequest درخواست تأیید دستی ادغام دو محصول.
type ApproveMergeRequest struct {
	CandidateID      *int64 `json:"candidateId"`
	PrimaryProductID int64  `json:"primaryProductId"`
	MergedProductID  int64  `json:"mergedProductId"`
	Note             string `json:"note"`
}

// MergeSnapshot داده‌های ذخیره‌شده درون تاریخچه جهت بازگردانی دقیق ادغام (Undo Merge).
type MergeSnapshot struct {
	CandidateID           *int64  `json:"candidateId,omitempty"`
	MergedProductName     string  `json:"mergedProductName"`
	MergedProductBrand    string  `json:"mergedProductBrand"`
	MergedProductCategory *int64  `json:"mergedProductCategoryId,omitempty"`
	MovedSourceIDs        []int64 `json:"movedSourceIds"`
}

// MergeHistoryView رکورد قابل نمایش تاریخچه ادغام‌ها با وضعیت بازگردانی.
type MergeHistoryView struct {
	ID                 int64  `json:"id"`
	PrimaryProductID   int64  `json:"primaryProductId"`
	PrimaryProductName string `json:"primaryProductName"`
	MergedProductID    int64  `json:"mergedProductId"`
	MergedProductName  string `json:"mergedProductName"`
	MovedSourcesCount  int    `json:"movedSourcesCount"`
	MergedAt           string `json:"mergedAt"`
	RevertedAt         string `json:"revertedAt"`
	IsReverted         bool   `json:"isReverted"`
	Note               string `json:"note"`
}

// DedupRepository قرارداد ذخیره‌سازی و عملیات اتمیک تشابه‌یابی، ادغام و Undo.
type DedupRepository interface {
	ListActiveForScan(ctx context.Context) ([]ScanProductLite, error)
	SaveCandidates(ctx context.Context, candidates []DetectedCandidate) (int, error)
	CountPendingCandidates(ctx context.Context) (int64, error)
	ListPendingCandidates(ctx context.Context, page int, pageSize int) (MergeCandidateListResult, error)
	RejectCandidate(ctx context.Context, candidateID int64) error
	ApproveMerge(ctx context.Context, req ApproveMergeRequest) (MergeHistoryView, error)
	ListMergeHistory(ctx context.Context, limit int) ([]MergeHistoryView, error)
	RevertMerge(ctx context.Context, historyID int64) error
}