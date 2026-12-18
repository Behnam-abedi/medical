package product

import "context"

// CatBrandReviewStats آمار کلی وضعیت بررسی دسته‌بندی و برند محصولات توسط هوش مصنوعی.
type CatBrandReviewStats struct {
	TotalActive            int64 `json:"totalActive"`
	UnreviewedCount        int64 `json:"unreviewedCount"`
	ReviewedCount          int64 `json:"reviewedCount"`
	NeedsManualReviewCount int64 `json:"needsManualReviewCount"`
	PendingProposalsCount  int64 `json:"pendingProposalsCount"`
}

// CategorizerBatchQuery فیلتر دریافت بسته محصولات برای دسته‌بندی و برندگذاری هوشمند.
type CategorizerBatchQuery struct {
	Offset            int
	Limit             int
	UncategorizedOnly bool
	IncludeReviewed   bool
}

// AICatBrandProposal پیشنهاد دسته‌بندی/برند زیر آستانه اطمینان یا نیازمند تأیید دستی کاربر.
type AICatBrandProposal struct {
	ID                  int64    `json:"id"`
	ProductID           int64    `json:"productId"`
	ProductName         string   `json:"productName"`
	CurrentCategory     string   `json:"currentCategory"`
	CurrentBrand        string   `json:"currentBrand"`
	PrimaryCategory     string   `json:"primaryCategory"`
	SecondaryCategories []string `json:"secondaryCategories"`
	BrandName           string   `json:"brandName"`
	CategoryConfidence  *float64 `json:"categoryConfidence"`
	BrandConfidence     *float64 `json:"brandConfidence"`
	Reason              string   `json:"reason"`
	Mode                string   `json:"mode"`
	Status              string   `json:"status"`
	CreatedAt           string   `json:"createdAt"`
}

// CategorizationChangeSnapshotCat تصویر یک دسته‌بندی متصل به محصول برای ثبت تاریخچه و Undo.
type CategorizationChangeSnapshotCat struct {
	CategoryID   int64  `json:"categoryId"`
	CategoryName string `json:"categoryName"`
	IsPrimary    bool   `json:"isPrimary"`
}

// CategorizationChangeRecord رکورد تاریخچه تغییرات دسته‌بندی و برند هر محصول با قابلیت بازگردانی (Undo).
type CategorizationChangeRecord struct {
	ID               int64                             `json:"id"`
	ProductID        int64                             `json:"productId"`
	ProductName      string                            `json:"productName"`
	Source           string                            `json:"source"`
	BeforeCategories []CategorizationChangeSnapshotCat `json:"beforeCategories"`
	AfterCategories  []CategorizationChangeSnapshotCat `json:"afterCategories"`
	BeforeBrandID    *int64                            `json:"beforeBrandId"`
	BeforeBrandName  string                            `json:"beforeBrandName"`
	AfterBrandID     *int64                            `json:"afterBrandId"`
	AfterBrandName   string                            `json:"afterBrandName"`
	Confidence       *float64                          `json:"confidence"`
	Note             string                            `json:"note"`
	AppliedAt        string                            `json:"appliedAt"`
	RevertedAt       *string                           `json:"revertedAt"`
	IsReverted       bool                              `json:"isReverted"`
}

// CategorizerStateRepository قرارداد دسترسی به وضعیت بررسی، صف پیشنهادهای زیر ۹۰٪ و تاریخچه/Undo دسته‌بندی و برند.
type CategorizerStateRepository interface {
	GetReviewStats(ctx context.Context) (CatBrandReviewStats, error)
	ListProductsForCategorizer(ctx context.Context, q CategorizerBatchQuery) ([]ProductBrief, int64, error)
	UpdateProductReviewStatus(ctx context.Context, productID int64, status string, confidence *float64, note string) error
	SavePendingProposals(ctx context.Context, proposals []AICatBrandProposal) (int, error)
	ListPendingProposals(ctx context.Context, limit int) ([]AICatBrandProposal, error)
	GetPendingProposalsByIDs(ctx context.Context, ids []int64) ([]AICatBrandProposal, error)
	MarkProposalsStatus(ctx context.Context, ids []int64, status string) (int64, error)
	RecordChange(ctx context.Context, rec CategorizationChangeRecord) (int64, error)
	ListChangeHistory(ctx context.Context, limit int) ([]CategorizationChangeRecord, error)
	RevertChange(ctx context.Context, historyID int64) error
}
