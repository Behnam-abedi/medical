package product

import (
	"context"
	"time"
)

// BrandRecord رکورد رسمی هر برند در جدول brands همراه با وضعیت سه‌حالته و تعداد محصولات فعال متصل.
type BrandRecord struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	NameFA       string    `json:"nameFa"`
	Slug         string    `json:"slug"`
	Aliases      []string  `json:"aliases"`
	SourceType   string    `json:"sourceType"`
	Status       string    `json:"status"`
	ProductCount int64     `json:"productCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// CreateBrandInput ورودی ایجاد برند جدید در فهرست رسمی برندها.
type CreateBrandInput struct {
	Name       string   `json:"name"`
	NameFA     string   `json:"nameFa"`
	Aliases    []string `json:"aliases"`
	SourceType string   `json:"sourceType"`
	Status     string   `json:"status"`
}

// UpdateBrandInput ورودی ویرایش مشخصات یا وضعیت یک برند.
type UpdateBrandInput struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	NameFA  string   `json:"nameFa"`
	Aliases []string `json:"aliases"`
	Status  string   `json:"status"`
}

// BulkUpdateBrandStatusRequest ورودی تغییر گروهی وضعیت برندها (تأیید، پیشنهادی، غیرفعال).
type BulkUpdateBrandStatusRequest struct {
	BrandIDs []int64 `json:"brandIds"`
	Status   string  `json:"status"`
}

// BulkDeleteBrandsResult گزارش حذف گروهی برندها بدون حذف محصولات مرتبط.
type BulkDeleteBrandsResult struct {
	RequestedCount int    `json:"requestedCount"`
	DeletedCount   int64  `json:"deletedCount"`
	Message        string `json:"message"`
}

// AssignBrandRequest ورودی اتصال یک برند رسمی (یا حذف برند با nil) به یک یا چند محصول.
type AssignBrandRequest struct {
	ProductIDs []int64 `json:"productIds"`
	BrandID    *int64  `json:"brandId"`
}

// BrandScanStats آمار پوشش شناسایی برند در کل محصولات کاتالوگ.
type BrandScanStats struct {
	TotalActive       int64 `json:"totalActive"`
	WithBrand         int64 `json:"withBrand"`
	ReviewedNoBrand   int64 `json:"reviewedNoBrand"`
	UnreviewedNoBrand int64 `json:"unreviewedNoBrand"`
	TotalBrandsTable  int64 `json:"totalBrandsTable"`
}

// ProductBrandAssignment خروجی تشخیص برند یک محصول (BrandName خالی یعنی محصول عمومی/بدون برند است).
type ProductBrandAssignment struct {
	ProductID int64
	BrandName string
	BrandFA   string
	Aliases   []string
}

// BrandMasterRepository قرارداد دسترسی به جدول رسمی برندها و همگام‌سازی آن‌ها با محصولات.
type BrandMasterRepository interface {
	ListWithCounts(ctx context.Context) ([]BrandRecord, error)
	ListConfirmed(ctx context.Context) ([]BrandRecord, error)
	Create(ctx context.Context, input CreateBrandInput) (BrandRecord, error)
	Update(ctx context.Context, input UpdateBrandInput) (BrandRecord, error)
	Delete(ctx context.Context, id int64) error
	DeleteBatch(ctx context.Context, ids []int64) (BulkDeleteBrandsResult, error)
	UpdateStatusBatch(ctx context.Context, req BulkUpdateBrandStatusRequest) (int64, error)
	AssignProductsBrand(ctx context.Context, req AssignBrandRequest) (int64, error)
	GetBrandScanStats(ctx context.Context) (BrandScanStats, error)
	ListProductsForBrandScan(ctx context.Context, offset int, limit int, includeReviewed bool) ([]ProductBrief, BrandScanStats, error)
	ApplyBrandScanAssignments(ctx context.Context, assignments []ProductBrandAssignment, sourceType string) (assignedProducts int64, noBrandProducts int64, createdBrands int, err error)
}
