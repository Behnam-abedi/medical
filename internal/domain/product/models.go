package product

import (
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// Category ساختار درختی دسته‌بندی محصولات با تفکیک پیشنهاد AI از تأیید کاربر.
type Category struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	ParentID    *int64    `json:"parentId"`
	SourceType  string    `json:"sourceType"`
	IsConfirmed bool      `json:"isConfirmed"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Product موجودیت اصلی هر محصول در بانک اطلاعاتی (هیچ محصولی به دلیل امتیاز پایین حذف نمی‌شود).
type Product struct {
	ID                  int64                   `json:"id"`
	ExternalCode        string                  `json:"externalCode"`
	Name                string                  `json:"name"`
	NormalizedName      string                  `json:"normalizedName"`
	Brand               string                  `json:"brand"`
	CategoryID          *int64                  `json:"categoryId"`
	SuggestedCategoryID *int64                  `json:"suggestedCategoryId"`
	Description         string                  `json:"description"`
	ProcessingStatus    common.ProcessingStatus `json:"processingStatus"`
	IsMerged            bool                    `json:"isMerged"`
	MergedIntoID        *int64                  `json:"mergedIntoId"`
	FirstImportedAt     time.Time               `json:"firstImportedAt"`
	LastProcessedAt     *time.Time              `json:"lastProcessedAt"`
	CreatedAt           time.Time               `json:"createdAt"`
	UpdatedAt           time.Time               `json:"updatedAt"`
}

// ProductSource اطلاعات منبع، قیمت خرید/فروش و موجودی به‌صورت مستقل از امتیاز تقاضا.
type ProductSource struct {
	ID              int64     `json:"id"`
	ProductID       int64     `json:"productId"`
	SourceSite      string    `json:"sourceSite"`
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