package product

import (
	"context"
	"time"
)

// CategoryWithCount اطلاعات هر دسته‌بندی همراه با تعداد محصولات فعال آن.
type CategoryWithCount struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	ParentID     *int64    `json:"parentId"`
	ParentName   string    `json:"parentName"`
	SourceType   string    `json:"sourceType"`
	IsConfirmed  bool      `json:"isConfirmed"`
	ProductCount int64     `json:"productCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// CreateCategoryInput ورودی ساخت دسته‌بندی جدید.
type CreateCategoryInput struct {
	Name     string `json:"name"`
	ParentID *int64 `json:"parentId"`
}

// UpdateCategoryInput ورودی ویرایش نام یا والد دسته‌بندی.
type UpdateCategoryInput struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID *int64 `json:"parentId"`
}

// AssignCategoryRequest ورودی اختصاص یک دسته‌بندی به یک یا چند محصول.
type AssignCategoryRequest struct {
	ProductIDs []int64 `json:"productIds"`
	CategoryID *int64  `json:"categoryId"`
}

// CategoryRepository قرارداد دسترسی به دسته‌بندی‌ها.
type CategoryRepository interface {
	ListWithCounts(ctx context.Context) ([]CategoryWithCount, error)
	Create(ctx context.Context, input CreateCategoryInput) (CategoryWithCount, error)
	Update(ctx context.Context, input UpdateCategoryInput) (CategoryWithCount, error)
	Delete(ctx context.Context, id int64) error
	SeedStandardMedical(ctx context.Context) (int, error)
	AssignProductsCategory(ctx context.Context, req AssignCategoryRequest) (int64, error)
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