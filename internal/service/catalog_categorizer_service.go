package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/utils/textutil"
)

// AutoApplyConfidenceThreshold حداقل درصد اطمینان مجاز برای اعمال خودکار دسته‌بندی/برند روی موارد تأییدشده.
const AutoApplyConfidenceThreshold = 90.0

// ManualCategorizationBatchRequest ورودی تولید بسته دستی ۵۰۰تایی همراه با لیست دسته‌بندی‌ها و برندهای تأییدشده.
type ManualCategorizationBatchRequest struct {
	BatchNumber       int  `json:"batchNumber"`       // شروع از ۱
	BatchSize         int  `json:"batchSize"`         // پیش‌فرض ۵۰۰ (۲۰ تا ۱۰۰۰)
	UncategorizedOnly bool `json:"uncategorizedOnly"` // اگر true باشد فقط محصولات بدون دسته‌بندی می‌آیند
	IncludeReviewed   bool `json:"includeReviewed"`   // اگر false باشد (پیش‌فرض) محصولات قبلاً بررسی‌شده دوباره ارسال نمی‌شوند
}

// ManualCategorizationBatchResult خروجی بسته دستی دسته‌بندی و برندگذاری آماده کپی یا ذخیره فایل متنی.
type ManualCategorizationBatchResult struct {
	BatchNumber        int                         `json:"batchNumber"`
	BatchSize          int                         `json:"batchSize"`
	UncategorizedOnly  bool                        `json:"uncategorizedOnly"`
	IncludeReviewed    bool                        `json:"includeReviewed"`
	TotalProducts      int64                       `json:"totalProducts"`
	TotalBatches       int                         `json:"totalBatches"`
	ItemsInBatch       int                         `json:"itemsInBatch"`
	RangeStart         int                         `json:"rangeStart"`
	RangeEnd           int                         `json:"rangeEnd"`
	ExistingCategories []string                    `json:"existingCategories"`
	ExistingBrands     []string                    `json:"existingBrands"`
	ReviewStats        product.CatBrandReviewStats `json:"reviewStats"`
	PromptText         string                      `json:"promptText"`
	EstimatedChars     int                         `json:"estimatedChars"`
	Items              []product.ProductBrief      `json:"items"`
}

// APICategorizationRequest ورودی اجرای خودکار دسته‌بندی و برندگذاری از طریق API هوش مصنوعی.
type APICategorizationRequest struct {
	BatchNumber                  int  `json:"batchNumber"`                  // شماره بسته (فقط در حالت بازبررسی موارد بررسی‌شده کاربرد دارد)
	BatchSize                    int  `json:"batchSize"`                    // تعداد کل محصولات این اجرا (مثلاً ۱۰۰، ۲۰۰، ۵۰۰، ۱۰۰۰، ۲۰۰۰)
	ScanAllUnreviewed            bool `json:"scanAllUnreviewed"`            // اگر true باشد تمام محصولات بررسی‌نشده باقی‌مانده را ۵۰ تا ۵۰ تا بررسی می‌کند
	ChunkSize                    int  `json:"chunkSize"`                    // تعداد محصول در هر درخواست API (پیش‌فرض ۵۰)
	UncategorizedOnly            bool `json:"uncategorizedOnly"`            // فقط محصولات دسته‌بندی‌نشده یا همه
	IncludeReviewed              bool `json:"includeReviewed"`              // بازبررسی مجدد محصولات بررسی‌شده
	AutoApply                    bool `json:"autoApply"`                    // اگر true باشد در پایان هر تکه ۵۰تایی، موارد واجد شرایط اعمال و بقیه در صف بررسی دستی ذخیره می‌شوند
	AutoApproveNewHighConfidence bool `json:"autoApproveNewHighConfidence"` // اگر true باشد دسته‌ها و برندهای جدید با اطمینان ≥ ۹۰٪ نیز خودکار ایجاد، تأیید و به محصولات متصل می‌شوند
}

// APICategorizationProgress وضعیت زنده و پایدار پیشرفت دسته‌بندی هوشمند با API (برای بازیابی پس از تغییر صفحه، توقف موقت و ادامه).
type APICategorizationProgress struct {
	Running                bool    `json:"running"`
	Status                 string  `json:"status"` // "idle" | "running" | "paused" | "completed" | "failed"
	CancelRequested        bool    `json:"cancelRequested"`
	TotalTarget            int     `json:"totalTarget"`
	ScannedSoFar           int     `json:"scannedSoFar"`
	CurrentChunk           int     `json:"currentChunk"`
	TotalChunks            int     `json:"totalChunks"`
	ActiveCategoriesCount  int     `json:"activeCategoriesCount"`
	CreatedCategoriesSoFar int     `json:"createdCategoriesSoFar"`
	AutoAppliedSoFar       int64   `json:"autoAppliedSoFar"`
	QueuedReviewSoFar      int     `json:"queuedReviewSoFar"`
	FailedChunksSoFar      int     `json:"failedChunksSoFar"`
	LastMessage            string  `json:"lastMessage"`
	TotalTokens            int     `json:"totalTokens"`
	TotalCostUSD           float64 `json:"totalCostUsd"`
}

// CategorizationPreviewItem پیش‌نمایش تغییر دسته‌بندی چندگانه و برند یک محصول پیش از اعمال نهایی.
type CategorizationPreviewItem struct {
	ProductID           int64    `json:"productId"`
	ProductName         string   `json:"productName"`
	Brand               string   `json:"brand"`
	CurrentCategory     string   `json:"currentCategory"`
	TargetCategory      string   `json:"targetCategory"`
	SecondaryCategories []string `json:"secondaryCategories"`
	TargetBrand         string   `json:"targetBrand"`
	IsNewCategory       bool     `json:"isNewCategory"`
	IsNewBrand          bool     `json:"isNewBrand"`
	CategoryConfidence  *float64 `json:"categoryConfidence"`
	BrandConfidence     *float64 `json:"brandConfidence"`
	Reason              string   `json:"reason"`
	AutoApplyEligible   bool     `json:"autoApplyEligible"`
	NeedsManualReview   bool     `json:"needsManualReview"`
	Changed             bool     `json:"changed"`
}

// CategoryGroupSummary خلاصه تعداد محصولات اختصاص‌یافته به هر دسته در پیش‌نمایش.
type CategoryGroupSummary struct {
	CategoryName  string `json:"categoryName"`
	IsNewCategory bool   `json:"isNewCategory"`
	ProductCount  int    `json:"productCount"`
}

// CategorizationPreviewResult گزارش کامل پیش‌نمایش یا اجرای خودکار دسته‌بندی و برندگذاری هوشمند.
type CategorizationPreviewResult struct {
	Mode                   string                      `json:"mode"` // "manual" | "api"
	ScannedCount           int                         `json:"scannedCount"`
	MatchedCount           int                         `json:"matchedCount"`
	UnknownIDsCount        int                         `json:"unknownIdsCount"`
	NewCategoriesToCreate  []string                    `json:"newCategoriesToCreate"`
	NewBrandsToCreate      []string                    `json:"newBrandsToCreate"`
	ExistingCategoriesUsed []string                    `json:"existingCategoriesUsed"`
	CategorySummaries      []CategoryGroupSummary      `json:"categorySummaries"`
	Items                  []CategorizationPreviewItem `json:"items"`
	AutoApplyReadyCount    int                         `json:"autoApplyReadyCount"`
	ManualReviewCount      int                         `json:"manualReviewCount"`
	QueuedProposalsCount   int                         `json:"queuedProposalsCount"`
	ChunksProcessed        int                         `json:"chunksProcessed"`
	TotalTokens            int                         `json:"totalTokens"`
	TotalCostUSD           float64                     `json:"totalCostUsd"`
	AutoAppliedCount       int64                       `json:"autoAppliedCount"`
	CreatedCategoriesCount int                         `json:"createdCategoriesCount"`
	Warnings               []string                    `json:"warnings"`
	DurationMs             int64                       `json:"durationMs"`
}

// CategorizationApplyItem یک ردیف تأییدشده برای اعمال نهایی دسته‌بندی چندگانه و برند روی دیتابیس.
type CategorizationApplyItem struct {
	ProductID           int64    `json:"productId"`
	CategoryName        string   `json:"categoryName"`
	SecondaryCategories []string `json:"secondaryCategories,omitempty"`
	BrandName           string   `json:"brandName,omitempty"`
	CategoryConfidence  *float64 `json:"categoryConfidence,omitempty"`
	BrandConfidence     *float64 `json:"brandConfidence,omitempty"`
	Reason              string   `json:"reason,omitempty"`
	Source              string   `json:"source,omitempty"` // "ai_auto" | "ai_manual" | "user"
}

// CategorizationApplyResult گزارش نهایی اعمال دسته‌بندی‌ها و برندها به محصولات.
type CategorizationApplyResult struct {
	RequestedCount         int      `json:"requestedCount"`
	UpdatedProductsCount   int64    `json:"updatedProductsCount"`
	UpdatedBrandsCount     int64    `json:"updatedBrandsCount"`
	CreatedCategoriesCount int      `json:"createdCategoriesCount"`
	CreatedCategoryNames   []string `json:"createdCategoryNames"`
	CreatedBrandsCount     int      `json:"createdBrandsCount"`
	CreatedBrandNames      []string `json:"createdBrandNames"`
	QueuedForReviewCount   int      `json:"queuedForReviewCount"`
	Message                string   `json:"message"`
}

// CatalogCategorizerService سرویس دسته‌بندی و برندگذاری هوشمند محصولات (API مستقیم + بسته دستی ۵۰۰تایی).
type CatalogCategorizerService struct {
	productRepo     product.Repository
	categoryRepo    product.CategoryRepository
	brandMasterRepo product.BrandMasterRepository
	stateRepo       product.CategorizerStateRepository
	aiSvc           *AIService
	log             *logger.Logger

	mu         sync.Mutex
	scanCancel context.CancelFunc
	progress   APICategorizationProgress
}

// NewCatalogCategorizerService نمونه جدید سرویس دسته‌بندی هوشمند را می‌سازد.
func NewCatalogCategorizerService(
	productRepo product.Repository,
	categoryRepo product.CategoryRepository,
	aiSvc *AIService,
	log *logger.Logger,
) *CatalogCategorizerService {
	return &CatalogCategorizerService{
		productRepo:  productRepo,
		categoryRepo: categoryRepo,
		aiSvc:        aiSvc,
		log:          log,
	}
}

// SetBrandAndStateRepos مخازن برند رسمی و وضعیت بررسی/صف پیشنهادها/تاریخچه را متصل می‌کند.
func (s *CatalogCategorizerService) SetBrandAndStateRepos(
	brandMasterRepo product.BrandMasterRepository,
	stateRepo product.CategorizerStateRepository,
) {
	s.brandMasterRepo = brandMasterRepo
	s.stateRepo = stateRepo
}

// GetReviewStats آمار کلی وضعیت بررسی دسته‌بندی و برند محصولات را برمی‌گرداند.
func (s *CatalogCategorizerService) GetReviewStats(ctx context.Context) (product.CatBrandReviewStats, error) {
	if s.stateRepo == nil {
		return product.CatBrandReviewStats{}, nil
	}
	return s.stateRepo.GetReviewStats(ctx)
}

// ListPendingProposals فهرست پیشنهادهای زیر آستانه ۹۰٪ یا نیازمند تأیید دستی را برمی‌گرداند.
func (s *CatalogCategorizerService) ListPendingProposals(ctx context.Context, limit int) ([]product.AICatBrandProposal, error) {
	if s.stateRepo == nil {
		return []product.AICatBrandProposal{}, nil
	}
	return s.stateRepo.ListPendingProposals(ctx, limit)
}

// ListChangeHistory تاریخچه تغییرات دسته‌بندی و برند محصولات را برای بررسی یا Undo برمی‌گرداند.
func (s *CatalogCategorizerService) ListChangeHistory(ctx context.Context, limit int) ([]product.CategorizationChangeRecord, error) {
	if s.stateRepo == nil {
		return []product.CategorizationChangeRecord{}, nil
	}
	return s.stateRepo.ListChangeHistory(ctx, limit)
}

// UndoChange یک تغییر دسته‌بندی و برند را به حالت دقیق قبلی بازمی‌گرداند.
func (s *CatalogCategorizerService) UndoChange(ctx context.Context, historyID int64) error {
	if s.stateRepo == nil {
		return fmt.Errorf("مخزن تاریخچه تغییرات مقداردهی نشده است")
	}
	if err := s.stateRepo.RevertChange(ctx, historyID); err != nil {
		return err
	}
	if s.log != nil {
		s.log.Warn(ctx, "catalog_categorizer", fmt.Sprintf("تغییر دسته‌بندی/برند #%d به حالت قبلی بازگردانی شد (Undo).", historyID), map[string]any{
			"historyId": historyID,
		})
	}
	return nil
}

// QueueManualReviewItems موارد نیازمند بررسی دستی را در صف ذخیره کرده و دسته‌ها/برندهای جدید را به‌صورت پیشنهادی ثبت می‌کند.
func (s *CatalogCategorizerService) QueueManualReviewItems(
	ctx context.Context,
	mode string,
	items []CategorizationPreviewItem,
) (int, error) {
	if s.stateRepo == nil || len(items) == 0 {
		return 0, nil
	}
	if mode != "api" {
		mode = "manual"
	}

	// ثبت دسته‌بندی‌ها و برندهای جدید به‌صورت suggested (هرگز confirmed خودکار نمی‌شوند)
	s.ensureSuggestedCategoriesAndBrands(ctx, items)

	proposals := make([]product.AICatBrandProposal, 0, len(items))
	for _, it := range items {
		if it.ProductID <= 0 {
			continue
		}
		proposals = append(proposals, product.AICatBrandProposal{
			ProductID:           it.ProductID,
			PrimaryCategory:     it.TargetCategory,
			SecondaryCategories: it.SecondaryCategories,
			BrandName:           it.TargetBrand,
			CategoryConfidence:  it.CategoryConfidence,
			BrandConfidence:     it.BrandConfidence,
			Reason:              it.Reason,
			Mode:                mode,
		})
	}
	saved, err := s.stateRepo.SavePendingProposals(ctx, proposals)
	if err != nil {
		return 0, err
	}

	for _, it := range items {
		if it.ProductID <= 0 {
			continue
		}
		conf := it.CategoryConfidence
		if conf == nil {
			conf = it.BrandConfidence
		}
		_ = s.stateRepo.UpdateProductReviewStatus(ctx, it.ProductID, "needs_manual_review", conf, it.Reason)
	}
	return saved, nil
}

// ApproveProposals پیشنهادهای انتخاب‌شده از صف بررسی دستی را تأیید و روی محصولات اعمال می‌کند.
func (s *CatalogCategorizerService) ApproveProposals(ctx context.Context, proposalIDs []int64) (CategorizationApplyResult, error) {
	if s.stateRepo == nil {
		return CategorizationApplyResult{}, fmt.Errorf("مخزن صف پیشنهادها مقداردهی نشده است")
	}
	proposals, err := s.stateRepo.GetPendingProposalsByIDs(ctx, proposalIDs)
	if err != nil {
		return CategorizationApplyResult{}, err
	}
	if len(proposals) == 0 {
		return CategorizationApplyResult{}, fmt.Errorf("هیچ پیشنهاد فعالی با شناسه‌های انتخاب‌شده یافت نشد")
	}

	applyItems := make([]CategorizationApplyItem, 0, len(proposals))
	approvedIDs := make([]int64, 0, len(proposals))
	for _, p := range proposals {
		applyItems = append(applyItems, CategorizationApplyItem{
			ProductID:           p.ProductID,
			CategoryName:        p.PrimaryCategory,
			SecondaryCategories: p.SecondaryCategories,
			BrandName:           p.BrandName,
			CategoryConfidence:  p.CategoryConfidence,
			BrandConfidence:     p.BrandConfidence,
			Reason:              p.Reason,
			Source:              "user",
		})
		approvedIDs = append(approvedIDs, p.ID)
	}

	res, err := s.ApplyCategorization(ctx, applyItems)
	if err != nil {
		return CategorizationApplyResult{}, err
	}
	_, _ = s.stateRepo.MarkProposalsStatus(ctx, approvedIDs, "approved")
	return res, nil
}

// RejectProposals پیشنهادهای انتخاب‌شده از صف بررسی دستی را رد می‌کند.
func (s *CatalogCategorizerService) RejectProposals(ctx context.Context, proposalIDs []int64) (int64, error) {
	if s.stateRepo == nil {
		return 0, fmt.Errorf("مخزن صف پیشنهادها مقداردهی نشده است")
	}
	proposals, err := s.stateRepo.GetPendingProposalsByIDs(ctx, proposalIDs)
	if err != nil {
		return 0, err
	}
	updated, err := s.stateRepo.MarkProposalsStatus(ctx, proposalIDs, "rejected")
	if err != nil {
		return 0, err
	}
	for _, p := range proposals {
		_ = s.stateRepo.UpdateProductReviewStatus(ctx, p.ProductID, "reviewed", nil, "پیشنهاد هوش مصنوعی توسط کاربر رد شد")
	}
	return updated, nil
}

// BuildManualCategorizationBatch بسته ۵۰۰تایی محصولات بررسی‌نشده را همراه با دسته‌بندی‌ها و برندهای تأییدشده آماده می‌کند.
func (s *CatalogCategorizerService) BuildManualCategorizationBatch(
	ctx context.Context,
	req ManualCategorizationBatchRequest,
) (ManualCategorizationBatchResult, error) {
	batchSize := req.BatchSize
	if batchSize <= 0 {
		batchSize = 500
	}
	if batchSize < 20 {
		batchSize = 20
	}
	if batchSize > 1000 {
		batchSize = 1000
	}

	batchNum := req.BatchNumber
	if batchNum < 1 {
		batchNum = 1
	}

	existingCats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return ManualCategorizationBatchResult{}, err
	}
	existingNames := extractConfirmedCategoryNames(existingCats)
	existingBrands := s.loadConfirmedBrandNames(ctx)

	var stats product.CatBrandReviewStats
	if s.stateRepo != nil {
		stats, _ = s.stateRepo.GetReviewStats(ctx)
	}

	offset := (batchNum - 1) * batchSize
	items, total, err := s.listBatchProducts(ctx, offset, batchSize, req.UncategorizedOnly, req.IncludeReviewed)
	if err != nil {
		return ManualCategorizationBatchResult{}, err
	}

	totalBatches := int(math.Ceil(float64(total) / float64(batchSize)))
	if totalBatches == 0 {
		totalBatches = 1
	}
	if batchNum > totalBatches && total > 0 {
		batchNum = totalBatches
		offset = (batchNum - 1) * batchSize
		items, total, err = s.listBatchProducts(ctx, offset, batchSize, req.UncategorizedOnly, req.IncludeReviewed)
		if err != nil {
			return ManualCategorizationBatchResult{}, err
		}
	}

	promptInputs := toCategoryPromptInputs(items)
	promptText := ""
	if len(promptInputs) > 0 {
		promptText = aiclient.BuildManualCategorizationPromptPacketWithBrands(
			batchNum,
			totalBatches,
			existingNames,
			existingBrands,
			promptInputs,
		)
	}

	rangeStart := 0
	rangeEnd := 0
	if len(items) > 0 {
		rangeStart = offset + 1
		rangeEnd = offset + len(items)
	}

	return ManualCategorizationBatchResult{
		BatchNumber:        batchNum,
		BatchSize:          batchSize,
		UncategorizedOnly:  req.UncategorizedOnly,
		IncludeReviewed:    req.IncludeReviewed,
		TotalProducts:      total,
		TotalBatches:       totalBatches,
		ItemsInBatch:       len(items),
		RangeStart:         rangeStart,
		RangeEnd:           rangeEnd,
		ExistingCategories: existingNames,
		ExistingBrands:     existingBrands,
		ReviewStats:        stats,
		PromptText:         promptText,
		EstimatedChars:     len([]rune(promptText)),
		Items:              items,
	}, nil
}

// PreviewManualCategorizationResponse پاسخ JSON کپی‌شده از هوش مصنوعی را تحلیل و با دسته‌ها، برندها و آستانه ۹۰٪ تطبیق می‌دهد.
func (s *CatalogCategorizerService) PreviewManualCategorizationResponse(
	ctx context.Context,
	rawAIResponse string,
) (CategorizationPreviewResult, error) {
	started := time.Now()
	parsed, err := aiclient.ParseCategorizationResponse(rawAIResponse)
	if err != nil {
		return CategorizationPreviewResult{}, err
	}

	res, err := s.enrichCategorization(ctx, "manual", 0, parsed.Assignments)
	if err != nil {
		return CategorizationPreviewResult{}, err
	}
	res.DurationMs = time.Since(started).Milliseconds()
	return res, nil
}

// GetAPICategorizationProgress آخرین وضعیت پیشرفت اجرای خودکار دسته‌بندی با API را برمی‌گرداند.
func (s *CatalogCategorizerService) GetAPICategorizationProgress() APICategorizationProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress.Status == "" {
		s.progress.Status = "idle"
	}
	return s.progress
}

// CancelAPICategorization درخواست توقف امن اجرای در حال انجام API را ثبت می‌کند.
func (s *CatalogCategorizerService) CancelAPICategorization() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.progress.Running || s.scanCancel == nil {
		return false
	}
	s.progress.CancelRequested = true
	s.progress.LastMessage = "درخواست توقف موقت ثبت شد؛ در حال ذخیره امن تکه فعلی..."
	s.scanCancel()
	return true
}

// StartAPICategorization عملیات دسته‌بندی هوشمند با API را در پس‌زمینه آغاز می‌کند تا با جابه‌جایی کاربر بین صفحات قطع نشود.
func (s *CatalogCategorizerService) StartAPICategorization(req APICategorizationRequest) (APICategorizationProgress, error) {
	if s.aiSvc == nil {
		return APICategorizationProgress{}, fmt.Errorf("سرویس هوش مصنوعی مقداردهی نشده است")
	}

	s.mu.Lock()
	if s.progress.Running {
		prog := s.progress
		s.mu.Unlock()
		return prog, nil
	}
	bgCtx, cancelFn := context.WithCancel(context.Background())
	s.scanCancel = cancelFn
	s.progress = APICategorizationProgress{
		Running:     true,
		Status:      "running",
		LastMessage: "در حال آماده‌سازی لیست محصولات بررسی‌نشده و دسته‌بندی‌های فعلی...",
	}
	progSnapshot := s.progress
	s.mu.Unlock()

	go func() {
		defer cancelFn()
		_, _ = s.runAPICategorizationCore(bgCtx, req, true)
	}()

	return progSnapshot, nil
}

// RunAPICategorization محصولات بررسی‌نشده را تکه به تکه (پیش‌فرض ۵۰تایی) به API ارسال کرده و دسته‌های موجود + دسته‌های ایجادشده در تکه‌های قبلی را در هر تکه تزریق می‌کند.
func (s *CatalogCategorizerService) RunAPICategorization(
	ctx context.Context,
	req APICategorizationRequest,
) (CategorizationPreviewResult, error) {
	return s.runAPICategorizationCore(ctx, req, false)
}

func (s *CatalogCategorizerService) runAPICategorizationCore(
	ctx context.Context,
	req APICategorizationRequest,
	preLocked bool,
) (CategorizationPreviewResult, error) {
	started := time.Now()
	if s.aiSvc == nil {
		if preLocked {
			s.mu.Lock()
			s.progress.Running = false
			s.progress.Status = "failed"
			s.progress.LastMessage = "سرویس هوش مصنوعی مقداردهی نشده است"
			s.scanCancel = nil
			s.mu.Unlock()
		}
		return CategorizationPreviewResult{}, fmt.Errorf("سرویس هوش مصنوعی مقداردهی نشده است")
	}

	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = 50
	}
	if chunkSize < 10 {
		chunkSize = 10
	}
	if chunkSize > 100 {
		chunkSize = 100
	}

	offset := 0
	limit := req.BatchSize
	if !req.IncludeReviewed {
		if req.ScanAllUnreviewed {
			limit = 100000
		} else if limit <= 0 {
			limit = 500
		} else if limit > 100000 {
			limit = 100000
		}
	} else {
		if limit <= 0 {
			limit = 500
		}
		if limit > 2000 {
			limit = 2000
		}
		batchNum := req.BatchNumber
		if batchNum < 1 {
			batchNum = 1
		}
		offset = (batchNum - 1) * limit
	}

	existingCats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		if preLocked {
			s.mu.Lock()
			s.progress.Running = false
			s.progress.Status = "failed"
			s.progress.LastMessage = err.Error()
			s.scanCancel = nil
			s.mu.Unlock()
		}
		return CategorizationPreviewResult{}, err
	}

	runningCategories := make([]string, 0, len(existingCats)+32)
	runningSlugSet := make(map[string]struct{}, len(existingCats)+32)
	addRunningCategory := func(raw string) {
		clean := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
		slug := textutil.MakeSlug(clean)
		if slug == "" {
			return
		}
		if _, exists := runningSlugSet[slug]; !exists {
			runningSlugSet[slug] = struct{}{}
			runningCategories = append(runningCategories, clean)
		}
	}
	for _, c := range existingCats {
		if c.Status == "inactive" {
			continue
		}
		if c.Status == "confirmed" || (c.Status == "" && c.IsConfirmed) || c.SourceType == "ai_suggested" {
			addRunningCategory(c.Name)
		}
	}

	runningBrands := make([]string, 0, 64)
	runningBrandSlugSet := make(map[string]struct{}, 64)
	addRunningBrand := func(raw string) {
		clean := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
		bSlug := textutil.MakeSlug(clean)
		if bSlug == "" {
			return
		}
		if _, exists := runningBrandSlugSet[bSlug]; !exists {
			runningBrandSlugSet[bSlug] = struct{}{}
			runningBrands = append(runningBrands, clean)
		}
	}
	for _, b := range s.loadConfirmedBrandNames(ctx) {
		addRunningBrand(b)
	}
	if s.brandMasterRepo != nil {
		if allBrands, bErr := s.brandMasterRepo.ListWithCounts(ctx); bErr == nil {
			for _, b := range allBrands {
				if b.Status != "inactive" && b.SourceType == "ai" {
					addRunningBrand(b.Name)
				}
			}
		}
	}

	items, _, err := s.listBatchProducts(ctx, offset, limit, req.UncategorizedOnly, req.IncludeReviewed)
	if err != nil {
		if preLocked {
			s.mu.Lock()
			s.progress.Running = false
			s.progress.Status = "failed"
			s.progress.LastMessage = err.Error()
			s.scanCancel = nil
			s.mu.Unlock()
		}
		return CategorizationPreviewResult{}, err
	}
	if len(items) == 0 {
		msg := "محصول بررسی‌نشده‌ای در این فیلتر باقی نمانده است (در صورت نیاز گزینه «بازبررسی مجدد محصولات بررسی‌شده» را فعال کنید)."
		if preLocked {
			s.mu.Lock()
			s.progress.Running = false
			s.progress.Status = "completed"
			s.progress.LastMessage = msg
			s.scanCancel = nil
			s.mu.Unlock()
		}
		return CategorizationPreviewResult{
			Mode:                   "api",
			NewCategoriesToCreate:  []string{},
			NewBrandsToCreate:      []string{},
			ExistingCategoriesUsed: []string{},
			CategorySummaries:      []CategoryGroupSummary{},
			Items:                  []CategorizationPreviewItem{},
			Warnings:               []string{msg},
			DurationMs:             time.Since(started).Milliseconds(),
		}, nil
	}

	totalChunks := (len(items) + chunkSize - 1) / chunkSize
	scanCtx := ctx
	var localCancel context.CancelFunc
	if !preLocked {
		scanCtx, localCancel = context.WithCancel(ctx)
		defer localCancel()

		s.mu.Lock()
		if s.progress.Running {
			s.mu.Unlock()
			return CategorizationPreviewResult{}, fmt.Errorf("یک عملیات دسته‌بندی هوشمند API هم‌اکنون در حال اجرا است")
		}
		s.scanCancel = localCancel
		s.progress = APICategorizationProgress{
			Running:               true,
			Status:                "running",
			TotalTarget:           len(items),
			TotalChunks:           totalChunks,
			ActiveCategoriesCount: len(runningCategories),
			LastMessage:           fmt.Sprintf("شروع بررسی %d محصول در %d تکه...", len(items), totalChunks),
		}
		s.mu.Unlock()
	} else {
		s.mu.Lock()
		s.progress.TotalTarget = len(items)
		s.progress.TotalChunks = totalChunks
		s.progress.ActiveCategoriesCount = len(runningCategories)
		s.progress.LastMessage = fmt.Sprintf("شروع بررسی %d محصول در %d تکه...", len(items), totalChunks)
		s.mu.Unlock()
	}

	batchID := fmt.Sprintf("categorize-%d", started.UnixNano())
	if s.log != nil {
		s.log.Log(context.Background(), logger.Entry{
			Level:         common.LogLevelInfo,
			OperationID:   batchID,
			Module:        "catalog_categorizer",
			RequestType:   "batch_start",
			RequestStatus: "running",
			Message:       fmt.Sprintf("شروع دسته‌بندی هوشمند API برای %d محصول در %d تکه %dتایی (%d دسته اولیه در حافظه).", len(items), totalChunks, chunkSize, len(runningCategories)),
			Details: map[string]any{
				"totalProducts":   len(items),
				"totalChunks":     totalChunks,
				"chunkSize":       chunkSize,
				"initialCats":     len(runningCategories),
				"autoApply":       req.AutoApply,
				"autoCreateNew90": req.AutoApproveNewHighConfidence,
			},
		})
	}

	finalStatus := "completed"
	finalMsg := ""
	defer func() {
		s.mu.Lock()
		s.progress.Running = false
		if finalStatus != "" {
			s.progress.Status = finalStatus
		}
		if finalMsg != "" {
			s.progress.LastMessage = finalMsg
		}
		s.scanCancel = nil
		s.mu.Unlock()
	}()

	allAssignments := make([]aiclient.CategorizationAssignment, 0, len(items))
	warnings := make([]string, 0)
	totalTokens := 0
	totalCost := 0.0
	chunksDone := 0
	failedChunks := 0
	scannedTotal := 0
	var incrementalAutoApplied int64
	incrementalCreatedCats := 0
	incrementalQueued := 0

	for start := 0; start < len(items); start += chunkSize {
		if scanCtx.Err() != nil {
			finalStatus = "paused"
			finalMsg = fmt.Sprintf("متوقف شد: %d از %d محصول بررسی و ذخیره شد. برای ادامه روی دکمه «ادامه بررسی» کلیک کنید.", scannedTotal, len(items))
			warnings = append(warnings, finalMsg)
			if s.log != nil {
				s.log.Warn(context.Background(), "catalog_categorizer", finalMsg, map[string]any{
					"batchId":      batchID,
					"scannedSoFar": scannedTotal,
				})
			}
			break
		}
		end := start + chunkSize
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]
		chunkIndex := (start / chunkSize) + 1

		sendingMsg := fmt.Sprintf("در حال ارسال و دریافت تکه %d از %d (%d محصول • %d دسته فعال در پرامپت)...", chunkIndex, totalChunks, len(chunk), len(runningCategories))
		s.mu.Lock()
		s.progress.CurrentChunk = chunkIndex
		s.progress.ActiveCategoriesCount = len(runningCategories)
		s.progress.LastMessage = sendingMsg
		s.mu.Unlock()

		if s.log != nil {
			s.log.Log(context.Background(), logger.Entry{
				Level:         common.LogLevelInfo,
				OperationID:   batchID,
				Module:        "catalog_categorizer",
				RequestType:   "chunk_send",
				RequestStatus: "running",
				Message:       sendingMsg,
				Details: map[string]any{
					"chunkIndex":       chunkIndex,
					"totalChunks":      totalChunks,
					"itemsInChunk":     len(chunk),
					"activeCategories": len(runningCategories),
				},
			})
		}

		userPrompt := aiclient.BuildCategorizationUserPromptWithBrands(
			runningCategories,
			runningBrands,
			toCategoryPromptInputs(chunk),
		)
		rawRes, callErr := s.aiSvc.RunRawJSONPrompt(
			scanCtx,
			batchID,
			aiclient.MedicalCategorizationSystemPrompt,
			userPrompt,
			8192,
		)
		if callErr != nil {
			s.mu.Lock()
			wasCancelled := s.progress.CancelRequested
			s.mu.Unlock()
			if wasCancelled || scanCtx.Err() != nil {
				finalStatus = "paused"
				finalMsg = fmt.Sprintf("متوقف شد در تکه %d: %d محصول قبلی در دیتابیس ذخیره شده‌اند. هر زمان بخواهید می‌توانید ادامه دهید.", chunkIndex, scannedTotal)
				warnings = append(warnings, finalMsg)
				if s.log != nil {
					s.log.Warn(context.Background(), "catalog_categorizer", finalMsg, map[string]any{
						"batchId":      batchID,
						"chunkIndex":   chunkIndex,
						"scannedSoFar": scannedTotal,
					})
				}
				break
			}
			failedChunks++
			if chunksDone == 0 {
				finalStatus = "failed"
				finalMsg = fmt.Sprintf("خطا در تکه اول دسته‌بندی API: %s", callErr.Error())
				return CategorizationPreviewResult{}, callErr
			}
			errMsg := fmt.Sprintf("تکه %d به علت خطای شبکه/API متوقف شد (%d محصول قبلی ذخیره شده‌اند): %s", chunkIndex, scannedTotal, callErr.Error())
			finalStatus = "paused"
			finalMsg = errMsg
			warnings = append(warnings, errMsg)
			if s.log != nil {
				s.log.Error(context.Background(), "catalog_categorizer", "CHUNK_API_FAILED", errMsg, map[string]any{
					"batchId":    batchID,
					"chunkIndex": chunkIndex,
				})
			}
			break
		}

		totalTokens += rawRes.TotalTokens
		totalCost = round6(totalCost + rawRes.EstimatedCostUSD)
		chunksDone++

		parsed, parseErr := aiclient.ParseCategorizationResponse(rawRes.RawText)
		if parseErr != nil {
			failedChunks++
			parseWarn := fmt.Sprintf("خطا در خواندن JSON تکه %d از %d: %s", chunkIndex, totalChunks, parseErr.Error())
			warnings = append(warnings, parseWarn)
			if s.log != nil {
				previewSnippet := rawRes.RawText
				if len(previewSnippet) > 300 {
					previewSnippet = previewSnippet[:300] + "..."
				}
				s.log.Error(context.Background(), "catalog_categorizer", "CHUNK_JSON_PARSE_FAILED", parseWarn, map[string]any{
					"batchId":      batchID,
					"chunkIndex":   chunkIndex,
					"responseHead": previewSnippet,
				})
			}
			s.mu.Lock()
			s.progress.FailedChunksSoFar = failedChunks
			s.progress.LastMessage = parseWarn
			s.progress.TotalTokens = totalTokens
			s.progress.TotalCostUSD = totalCost
			s.mu.Unlock()
			continue
		}

		scannedTotal += len(chunk)

		// تزریق تمام دسته‌ها و برندهای جدیدِ این تکه (اصلی، فرعی و new_categories) به حافظه تکه‌های بعدی
		for _, nc := range parsed.NewCategories {
			addRunningCategory(nc)
		}
		for _, nb := range parsed.NewBrands {
			addRunningBrand(nb)
		}
		for _, a := range parsed.Assignments {
			addRunningCategory(a.CategoryName)
			for _, sec := range a.SecondaryCategories {
				addRunningCategory(sec)
			}
			addRunningBrand(a.BrandName)
		}

		var chunkApplied int64
		chunkCreatedCats := 0
		chunkQueued := 0

		// اگر AutoApply فعال باشد، نتیجه همین تکه ۵۰تایی بلافاصله در دیتابیس ذخیره می‌شود تا دسته‌ها ساخته و محصولات متصل گردند
		if req.AutoApply && len(parsed.Assignments) > 0 {
			dbCtx, dbCancel := context.WithTimeout(context.Background(), 25*time.Second)
			chunkEnriched, enrichErr := s.enrichCategorizationWithOptions(
				dbCtx,
				"api",
				len(chunk),
				parsed.Assignments,
				req.AutoApproveNewHighConfidence,
			)
			if enrichErr == nil {
				eligibleApply := make([]CategorizationApplyItem, 0)
				needsReview := make([]CategorizationPreviewItem, 0)
				for _, it := range chunkEnriched.Items {
					if it.AutoApplyEligible {
						brandToApply := it.TargetBrand
						if req.AutoApproveNewHighConfidence && it.BrandConfidence != nil && *it.BrandConfidence > 0 && *it.BrandConfidence < AutoApplyConfidenceThreshold {
							brandToApply = ""
						}
						eligibleApply = append(eligibleApply, CategorizationApplyItem{
							ProductID:           it.ProductID,
							CategoryName:        it.TargetCategory,
							SecondaryCategories: it.SecondaryCategories,
							BrandName:           brandToApply,
							CategoryConfidence:  it.CategoryConfidence,
							BrandConfidence:     it.BrandConfidence,
							Reason:              it.Reason,
							Source:              "ai_auto",
						})
					} else {
						needsReview = append(needsReview, it)
					}
				}
				if len(eligibleApply) > 0 {
					if applied, applyErr := s.ApplyCategorization(dbCtx, eligibleApply); applyErr != nil {
						warnings = append(warnings, fmt.Sprintf("خطا در اعمال خودکار تکه %d: %s", chunkIndex, applyErr.Error()))
					} else {
						chunkApplied = applied.UpdatedProductsCount
						chunkCreatedCats = applied.CreatedCategoriesCount
						incrementalAutoApplied += applied.UpdatedProductsCount
						incrementalCreatedCats += applied.CreatedCategoriesCount
					}
				}
				if len(needsReview) > 0 {
					if queued, qErr := s.QueueManualReviewItems(dbCtx, "api", needsReview); qErr != nil {
						warnings = append(warnings, fmt.Sprintf("خطا در ثبت صف بررسی دستی تکه %d: %s", chunkIndex, qErr.Error()))
					} else {
						chunkQueued = queued
						incrementalQueued += queued
					}
				}
			}
			dbCancel()
		}

		allAssignments = append(allAssignments, parsed.Assignments...)

		chunkDoneMsg := fmt.Sprintf(
			"تکه %d از %d انجام شد: %d محصول متصل شد • %d دسته جدید ساخته شد • %d در صف دستی (کل دسته‌ها: %d)",
			chunkIndex, totalChunks, chunkApplied, chunkCreatedCats, chunkQueued, len(runningCategories),
		)
		if !req.AutoApply {
			chunkDoneMsg = fmt.Sprintf(
				"تکه %d از %d تحلیل شد (%d محصول از %d • دسته‌های فعال در پرامپت: %d)",
				chunkIndex, totalChunks, scannedTotal, len(items), len(runningCategories),
			)
		}

		if s.log != nil {
			s.log.Log(context.Background(), logger.Entry{
				Level:         common.LogLevelInfo,
				OperationID:   batchID,
				Module:        "catalog_categorizer",
				RequestType:   "chunk_saved",
				DurationMs:    rawRes.DurationMs,
				RequestStatus: "success",
				Message:       chunkDoneMsg,
				Details: map[string]any{
					"chunkIndex":       chunkIndex,
					"totalChunks":      totalChunks,
					"parsedItems":      len(parsed.Assignments),
					"appliedInChunk":   chunkApplied,
					"createdCatsChunk": chunkCreatedCats,
					"queuedInChunk":    chunkQueued,
					"activeCategories": len(runningCategories),
				},
			})
		}

		s.mu.Lock()
		s.progress.ScannedSoFar = scannedTotal
		s.progress.ActiveCategoriesCount = len(runningCategories)
		s.progress.CreatedCategoriesSoFar = incrementalCreatedCats
		s.progress.AutoAppliedSoFar = incrementalAutoApplied
		s.progress.QueuedReviewSoFar = incrementalQueued
		s.progress.FailedChunksSoFar = failedChunks
		s.progress.LastMessage = chunkDoneMsg
		s.progress.TotalTokens = totalTokens
		s.progress.TotalCostUSD = totalCost
		s.mu.Unlock()
	}

	res, err := s.enrichCategorizationWithOptions(
		context.Background(),
		"api",
		scannedTotal,
		allAssignments,
		req.AutoApproveNewHighConfidence,
	)
	if err != nil {
		finalStatus = "failed"
		finalMsg = err.Error()
		return CategorizationPreviewResult{}, err
	}
	res.ChunksProcessed = chunksDone
	res.TotalTokens = totalTokens
	res.TotalCostUSD = totalCost
	res.Warnings = append(res.Warnings, warnings...)
	res.DurationMs = time.Since(started).Milliseconds()

	if req.AutoApply {
		res.AutoAppliedCount = incrementalAutoApplied
		res.CreatedCategoriesCount = incrementalCreatedCats
		res.QueuedProposalsCount = incrementalQueued
		if len(res.Items) > 500 {
			res.Items = res.Items[:500]
		}
	}

	if finalStatus == "completed" {
		finalMsg = fmt.Sprintf(
			"پایان عملیات: %d محصول بررسی شد • %d محصول به دسته‌ها متصل شد • %d دسته جدید ایجاد شد • %d مورد در صف دستی.",
			res.ScannedCount, res.AutoAppliedCount, res.CreatedCategoriesCount, res.QueuedProposalsCount,
		)
	}

	if s.log != nil {
		s.log.Info(context.Background(), "catalog_categorizer", finalMsg, map[string]any{
			"batchId":                batchID,
			"status":                 finalStatus,
			"scannedCount":           res.ScannedCount,
			"matchedCount":           res.MatchedCount,
			"autoAppliedCount":       res.AutoAppliedCount,
			"createdCategoriesCount": res.CreatedCategoriesCount,
			"queuedProposalsCount":   res.QueuedProposalsCount,
			"failedChunks":           failedChunks,
			"totalCostUsd":           res.TotalCostUSD,
		})
	}

	return res, nil
}

// ApplyCategorization دسته‌بندی‌های چندگانه و برندهای تأییدشده توسط کاربر (یا خودکار ≥ ۹۰٪) را اعمال کرده و تاریخچه قابل Undo ثبت می‌کند.
func (s *CatalogCategorizerService) ApplyCategorization(
	ctx context.Context,
	items []CategorizationApplyItem,
) (CategorizationApplyResult, error) {
	if len(items) == 0 {
		return CategorizationApplyResult{}, fmt.Errorf("هیچ موردی برای اعمال دسته‌بندی انتخاب نشده است")
	}

	existingCats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return CategorizationApplyResult{}, err
	}

	catBySlug := make(map[string]product.CategoryWithCount, len(existingCats))
	for _, c := range existingCats {
		catBySlug[c.Slug] = c
		catBySlug[textutil.MakeSlug(c.Name)] = c
	}

	brandBySlug := make(map[string]product.BrandRecord)
	if s.brandMasterRepo != nil {
		if existingBrands, bErr := s.brandMasterRepo.ListWithCounts(ctx); bErr == nil {
			for _, b := range existingBrands {
				brandBySlug[b.Slug] = b
				brandBySlug[textutil.MakeSlug(b.Name)] = b
			}
		}
	}

	createdCatNames := make([]string, 0)
	createdBrandNames := make([]string, 0)
	seenProd := make(map[int64]struct{}, len(items))
	var updatedProducts int64
	var updatedBrands int64

	ensureConfirmedCategory := func(rawName string) (product.CategoryWithCount, error) {
		catName := strings.Join(strings.Fields(strings.TrimSpace(rawName)), " ")
		if catName == "" {
			return product.CategoryWithCount{}, nil
		}
		slug := textutil.MakeSlug(catName)
		if existing, ok := catBySlug[slug]; ok {
			// اگر قبلاً suggested بود و اکنون کاربر آن را اعمال می‌کند، وضعیت آن را confirmed کن
			if existing.Status != "confirmed" {
				_, _ = s.categoryRepo.UpdateStatusBatch(ctx, product.BulkUpdateCategoryStatusRequest{
					CategoryIDs: []int64{existing.ID},
					Status:      "confirmed",
				})
				existing.Status = "confirmed"
				existing.IsConfirmed = true
				catBySlug[slug] = existing
			}
			return existing, nil
		}

		created, createErr := s.categoryRepo.Create(ctx, product.CreateCategoryInput{
			Name:       catName,
			SourceType: "ai",
			Status:     "confirmed",
		})
		if createErr != nil {
			refreshed, listErr := s.categoryRepo.ListWithCounts(ctx)
			if listErr != nil {
				return product.CategoryWithCount{}, createErr
			}
			for _, rc := range refreshed {
				if rc.Slug == slug || textutil.MakeSlug(rc.Name) == slug {
					catBySlug[slug] = rc
					return rc, nil
				}
			}
			return product.CategoryWithCount{}, fmt.Errorf("خطا در ایجاد دسته‌بندی «%s»: %w", catName, createErr)
		}
		catBySlug[slug] = created
		createdCatNames = append(createdCatNames, created.Name)
		return created, nil
	}

	ensureConfirmedBrand := func(rawName string) (*product.BrandRecord, error) {
		if s.brandMasterRepo == nil {
			return nil, nil
		}
		bName := strings.Join(strings.Fields(strings.TrimSpace(rawName)), " ")
		if bName == "" {
			return nil, nil
		}
		slug := textutil.MakeSlug(bName)
		if slug == "" {
			return nil, nil
		}
		if existing, ok := brandBySlug[slug]; ok {
			if existing.Status != "confirmed" {
				_, _ = s.brandMasterRepo.UpdateStatusBatch(ctx, product.BulkUpdateBrandStatusRequest{
					BrandIDs: []int64{existing.ID},
					Status:   "confirmed",
				})
				existing.Status = "confirmed"
				brandBySlug[slug] = existing
			}
			return &existing, nil
		}
		created, createErr := s.brandMasterRepo.Create(ctx, product.CreateBrandInput{
			Name:       bName,
			SourceType: "ai",
			Status:     "confirmed",
		})
		if createErr != nil {
			if refreshed, listErr := s.brandMasterRepo.ListWithCounts(ctx); listErr == nil {
				for _, rb := range refreshed {
					if rb.Slug == slug || textutil.MakeSlug(rb.Name) == slug {
						brandBySlug[slug] = rb
						return &rb, nil
					}
				}
			}
			return nil, fmt.Errorf("خطا در ایجاد برند «%s»: %w", bName, createErr)
		}
		brandBySlug[slug] = created
		createdBrandNames = append(createdBrandNames, created.Name)
		return &created, nil
	}

	for _, it := range items {
		if it.ProductID <= 0 {
			continue
		}
		if _, dup := seenProd[it.ProductID]; dup {
			continue
		}
		primaryName := strings.Join(strings.Fields(strings.TrimSpace(it.CategoryName)), " ")
		brandName := strings.Join(strings.Fields(strings.TrimSpace(it.BrandName)), " ")
		if primaryName == "" && brandName == "" {
			continue
		}
		seenProd[it.ProductID] = struct{}{}

		// ثبت تصویر وضعیت قبلی محصول جهت تاریخچه و Undo
		var beforeCats []product.CategorizationChangeSnapshotCat
		var beforeBrandID *int64
		var beforeBrandName string
		if det, dErr := s.productRepo.GetByID(ctx, it.ProductID); dErr == nil && det != nil {
			beforeBrandID = det.Product.BrandID
			beforeBrandName = det.Product.Brand
			for _, link := range det.Categories {
				beforeCats = append(beforeCats, product.CategorizationChangeSnapshotCat{
					CategoryID:   link.CategoryID,
					CategoryName: link.CategoryName,
					IsPrimary:    link.IsPrimary,
				})
			}
		}

		afterCats := make([]product.CategorizationChangeSnapshotCat, 0)
		catIDs := make([]int64, 0, 1+len(it.SecondaryCategories))
		var primaryID *int64

		if primaryName != "" {
			primCat, cErr := ensureConfirmedCategory(primaryName)
			if cErr != nil {
				return CategorizationApplyResult{}, cErr
			}
			pid := primCat.ID
			primaryID = &pid
			catIDs = append(catIDs, primCat.ID)
			afterCats = append(afterCats, product.CategorizationChangeSnapshotCat{
				CategoryID:   primCat.ID,
				CategoryName: primCat.Name,
				IsPrimary:    true,
			})

			for _, secRaw := range it.SecondaryCategories {
				secCat, sErr := ensureConfirmedCategory(secRaw)
				if sErr != nil {
					return CategorizationApplyResult{}, sErr
				}
				if secCat.ID > 0 && secCat.ID != primCat.ID {
					catIDs = append(catIDs, secCat.ID)
					afterCats = append(afterCats, product.CategorizationChangeSnapshotCat{
						CategoryID:   secCat.ID,
						CategoryName: secCat.Name,
						IsPrimary:    false,
					})
				}
			}

			if err := s.categoryRepo.SetProductCategories(ctx, product.SetProductCategoriesRequest{
				ProductID:         it.ProductID,
				CategoryIDs:       catIDs,
				PrimaryCategoryID: primaryID,
			}); err != nil {
				return CategorizationApplyResult{}, fmt.Errorf("خطا در ثبت دسته‌بندی‌های محصول #%d: %w", it.ProductID, err)
			}
			updatedProducts++
		} else {
			afterCats = beforeCats
		}

		afterBrandID := beforeBrandID
		afterBrandName := beforeBrandName
		if brandName != "" && s.brandMasterRepo != nil {
			br, bErr := ensureConfirmedBrand(brandName)
			if bErr != nil {
				return CategorizationApplyResult{}, bErr
			}
			if br != nil {
				bid := br.ID
				if aff, aErr := s.brandMasterRepo.AssignProductsBrand(ctx, product.AssignBrandRequest{
					ProductIDs: []int64{it.ProductID},
					BrandID:    &bid,
				}); aErr != nil {
					return CategorizationApplyResult{}, fmt.Errorf("خطا در ثبت برند محصول #%d: %w", it.ProductID, aErr)
				} else if aff > 0 {
					updatedBrands += aff
					afterBrandID = &bid
					afterBrandName = br.Name
				}
			}
		}

		// ثبت تاریخچه تغییر (برای Undo) + ثبت وضعیت reviewed در دیتابیس
		if s.stateRepo != nil {
			source := it.Source
			if source == "" {
				source = "ai_manual"
			}
			conf := it.CategoryConfidence
			if conf == nil {
				conf = it.BrandConfidence
			}
			_, _ = s.stateRepo.RecordChange(ctx, product.CategorizationChangeRecord{
				ProductID:        it.ProductID,
				Source:           source,
				BeforeCategories: beforeCats,
				AfterCategories:  afterCats,
				BeforeBrandID:    beforeBrandID,
				BeforeBrandName:  beforeBrandName,
				AfterBrandID:     afterBrandID,
				AfterBrandName:   afterBrandName,
				Confidence:       conf,
				Note:             it.Reason,
			})
			_ = s.stateRepo.UpdateProductReviewStatus(ctx, it.ProductID, "reviewed", conf, it.Reason)
		}
	}

	msg := fmt.Sprintf(
		"دسته‌بندی %d محصول و برند %d محصول اعمال شد (%d دسته جدید، %d برند جدید).",
		updatedProducts, updatedBrands, len(createdCatNames), len(createdBrandNames),
	)
	if s.log != nil {
		s.log.Info(ctx, "catalog_categorizer", msg, map[string]any{
			"updatedProducts":   updatedProducts,
			"updatedBrands":     updatedBrands,
			"createdCategories": len(createdCatNames),
			"createdBrands":     len(createdBrandNames),
		})
	}

	return CategorizationApplyResult{
		RequestedCount:         len(items),
		UpdatedProductsCount:   updatedProducts,
		UpdatedBrandsCount:     updatedBrands,
		CreatedCategoriesCount: len(createdCatNames),
		CreatedCategoryNames:   createdCatNames,
		CreatedBrandsCount:     len(createdBrandNames),
		CreatedBrandNames:      createdBrandNames,
		Message:                msg,
	}, nil
}

func (s *CatalogCategorizerService) listBatchProducts(
	ctx context.Context,
	offset int,
	limit int,
	uncategorizedOnly bool,
	includeReviewed bool,
) ([]product.ProductBrief, int64, error) {
	if s.stateRepo != nil {
		return s.stateRepo.ListProductsForCategorizer(ctx, product.CategorizerBatchQuery{
			Offset:            offset,
			Limit:             limit,
			UncategorizedOnly: uncategorizedOnly,
			IncludeReviewed:   includeReviewed,
		})
	}
	return s.productRepo.ListActiveBriefs(ctx, offset, limit, uncategorizedOnly)
}

func (s *CatalogCategorizerService) loadConfirmedBrandNames(ctx context.Context) []string {
	if s.brandMasterRepo == nil {
		return []string{}
	}
	brands, err := s.brandMasterRepo.ListConfirmed(ctx)
	if err != nil {
		return []string{}
	}
	out := make([]string, 0, len(brands))
	for _, b := range brands {
		if t := strings.TrimSpace(b.Name); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (s *CatalogCategorizerService) ensureSuggestedCategoriesAndBrands(ctx context.Context, items []CategorizationPreviewItem) {
	existingCats, err := s.categoryRepo.ListWithCounts(ctx)
	if err == nil {
		catSlugs := make(map[string]struct{}, len(existingCats))
		for _, c := range existingCats {
			catSlugs[c.Slug] = struct{}{}
			catSlugs[textutil.MakeSlug(c.Name)] = struct{}{}
		}
		for _, it := range items {
			allNames := append([]string{it.TargetCategory}, it.SecondaryCategories...)
			for _, name := range allNames {
				clean := strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
				slug := textutil.MakeSlug(clean)
				if slug == "" {
					continue
				}
				if _, exists := catSlugs[slug]; exists {
					continue
				}
				if _, cErr := s.categoryRepo.Create(ctx, product.CreateCategoryInput{
					Name:       clean,
					SourceType: "ai",
					Status:     "suggested",
				}); cErr == nil {
					catSlugs[slug] = struct{}{}
				}
			}
		}
	}

	if s.brandMasterRepo != nil {
		existingBrands, bErr := s.brandMasterRepo.ListWithCounts(ctx)
		if bErr == nil {
			brandSlugs := make(map[string]struct{}, len(existingBrands))
			for _, b := range existingBrands {
				brandSlugs[b.Slug] = struct{}{}
				brandSlugs[textutil.MakeSlug(b.Name)] = struct{}{}
			}
			for _, it := range items {
				clean := strings.Join(strings.Fields(strings.TrimSpace(it.TargetBrand)), " ")
				slug := textutil.MakeSlug(clean)
				if slug == "" {
					continue
				}
				if _, exists := brandSlugs[slug]; exists {
					continue
				}
				if _, cErr := s.brandMasterRepo.Create(ctx, product.CreateBrandInput{
					Name:       clean,
					SourceType: "ai",
					Status:     "suggested",
				}); cErr == nil {
					brandSlugs[slug] = struct{}{}
				}
			}
		}
	}
}

func (s *CatalogCategorizerService) enrichCategorization(
	ctx context.Context,
	mode string,
	scannedCount int,
	rawAssignments []aiclient.CategorizationAssignment,
) (CategorizationPreviewResult, error) {
	return s.enrichCategorizationWithOptions(ctx, mode, scannedCount, rawAssignments, false)
}

func (s *CatalogCategorizerService) enrichCategorizationWithOptions(
	ctx context.Context,
	mode string,
	scannedCount int,
	rawAssignments []aiclient.CategorizationAssignment,
	allowNewHighConfidence bool,
) (CategorizationPreviewResult, error) {
	res := CategorizationPreviewResult{
		Mode:                   mode,
		ScannedCount:           scannedCount,
		NewCategoriesToCreate:  make([]string, 0),
		NewBrandsToCreate:      make([]string, 0),
		ExistingCategoriesUsed: make([]string, 0),
		CategorySummaries:      make([]CategoryGroupSummary, 0),
		Items:                  make([]CategorizationPreviewItem, 0, len(rawAssignments)),
		Warnings:               make([]string, 0),
	}

	if len(rawAssignments) == 0 {
		return res, nil
	}

	existingCats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return res, err
	}

	confirmedCatBySlug := make(map[string]string, len(existingCats))
	for _, c := range existingCats {
		if c.Status == "confirmed" || (c.Status == "" && c.IsConfirmed) {
			confirmedCatBySlug[c.Slug] = c.Name
			confirmedCatBySlug[textutil.MakeSlug(c.Name)] = c.Name
		}
	}

	confirmedBrandBySlug := make(map[string]string)
	if s.brandMasterRepo != nil {
		if brands, bErr := s.brandMasterRepo.ListConfirmed(ctx); bErr == nil {
			for _, b := range brands {
				confirmedBrandBySlug[b.Slug] = b.Name
				confirmedBrandBySlug[textutil.MakeSlug(b.Name)] = b.Name
				for _, al := range b.Aliases {
					if aSlug := textutil.MakeSlug(al); aSlug != "" {
						confirmedBrandBySlug[aSlug] = b.Name
					}
				}
			}
		}
	}

	assignByProdID := make(map[int64]aiclient.CategorizationAssignment, len(rawAssignments))
	ids := make([]int64, 0, len(rawAssignments))
	for _, a := range rawAssignments {
		if a.ProductID <= 0 {
			continue
		}
		if _, dup := assignByProdID[a.ProductID]; dup {
			continue
		}
		assignByProdID[a.ProductID] = a
		ids = append(ids, a.ProductID)
	}

	briefs, err := s.productRepo.ListActiveBriefsByIDs(ctx, ids)
	if err != nil {
		return res, err
	}

	foundSet := make(map[int64]struct{}, len(briefs))
	newCatCanonical := make(map[string]string)
	groupCounts := make(map[string]int)
	groupIsNew := make(map[string]bool)
	existingUsedSet := make(map[string]struct{})
	newCatSet := make(map[string]struct{})
	newBrandSet := make(map[string]struct{})

	for _, b := range briefs {
		foundSet[b.ID] = struct{}{}
		raw := assignByProdID[b.ID]

		rawTarget := strings.Join(strings.Fields(strings.TrimSpace(raw.CategoryName)), " ")
		slug := textutil.MakeSlug(rawTarget)

		canonicalCat := rawTarget
		isNewCat := rawTarget != ""
		if slug != "" {
			if exName, ok := confirmedCatBySlug[slug]; ok {
				canonicalCat = exName
				isNewCat = false
				existingUsedSet[exName] = struct{}{}
			} else {
				if prevName, ok := newCatCanonical[slug]; ok {
					canonicalCat = prevName
				} else {
					newCatCanonical[slug] = canonicalCat
				}
				newCatSet[canonicalCat] = struct{}{}
			}
		}

		// نگاشت دسته‌های فرعی و بررسی جدیدبودن هر یک
		secCanonical := make([]string, 0, len(raw.SecondaryCategories))
		hasNewSecondary := false
		for _, secRaw := range raw.SecondaryCategories {
			sc := strings.Join(strings.Fields(strings.TrimSpace(secRaw)), " ")
			sSlug := textutil.MakeSlug(sc)
			if sSlug == "" || sSlug == slug {
				continue
			}
			if exName, ok := confirmedCatBySlug[sSlug]; ok {
				secCanonical = append(secCanonical, exName)
			} else {
				secCanonical = append(secCanonical, sc)
				hasNewSecondary = true
				newCatSet[sc] = struct{}{}
			}
		}

		// تطبیق برند با فهرست برندهای تأییدشده
		rawBrand := strings.Join(strings.Fields(strings.TrimSpace(raw.BrandName)), " ")
		canonicalBrand := rawBrand
		isNewBrand := false
		if rawBrand != "" {
			bSlug := textutil.MakeSlug(rawBrand)
			if exBrand, ok := confirmedBrandBySlug[bSlug]; ok {
				canonicalBrand = exBrand
			} else {
				isNewBrand = true
				newBrandSet[rawBrand] = struct{}{}
			}
		}

		// بررسی واجدشرایط‌بودن برای اعمال خودکار (آستانه ≥ ۹۰٪ روی دسته‌ها و برندهای تأییدشده)
		reasons := make([]string, 0)
		if strings.TrimSpace(raw.Reason) != "" {
			reasons = append(reasons, strings.TrimSpace(raw.Reason))
		}
		catConfOK := raw.CategoryConfidence != nil && *raw.CategoryConfidence >= AutoApplyConfidenceThreshold
		if rawTarget != "" && !catConfOK {
			if raw.CategoryConfidence == nil {
				reasons = append(reasons, "درصد اطمینان دسته‌بندی ثبت نشده است")
			} else {
				reasons = append(reasons, fmt.Sprintf("اطمینان دسته‌بندی (%.0f٪) کمتر از آستانه ۹۰٪ است", *raw.CategoryConfidence))
			}
		}
		if !allowNewHighConfidence && (isNewCat || hasNewSecondary) {
			reasons = append(reasons, "شامل دسته‌بندی جدید در انتظار تأیید")
		}

		brandConfOK := true
		if canonicalBrand != "" && !allowNewHighConfidence {
			if isNewBrand {
				brandConfOK = false
				reasons = append(reasons, "شامل برند جدید در انتظار تأیید")
			} else if raw.BrandConfidence == nil || *raw.BrandConfidence < AutoApplyConfidenceThreshold {
				brandConfOK = false
				if raw.BrandConfidence == nil {
					reasons = append(reasons, "درصد اطمینان برند ثبت نشده است")
				} else {
					reasons = append(reasons, fmt.Sprintf("اطمینان برند (%.0f٪) کمتر از آستانه ۹۰٪ است", *raw.BrandConfidence))
				}
			}
		}

		var autoEligible bool
		if allowNewHighConfidence {
			autoEligible = canonicalCat != "" && catConfOK
		} else {
			autoEligible = canonicalCat != "" && !isNewCat && !hasNewSecondary && catConfOK && brandConfOK
		}
		needsManual := !autoEligible

		if autoEligible {
			res.AutoApplyReadyCount++
		} else {
			res.ManualReviewCount++
		}

		changed := textutil.MakeSlug(b.CategoryName) != slug ||
			(canonicalBrand != "" && !strings.EqualFold(strings.TrimSpace(b.Brand), canonicalBrand))

		res.Items = append(res.Items, CategorizationPreviewItem{
			ProductID:           b.ID,
			ProductName:         b.Name,
			Brand:               b.Brand,
			CurrentCategory:     b.CategoryName,
			TargetCategory:      canonicalCat,
			SecondaryCategories: secCanonical,
			TargetBrand:         canonicalBrand,
			IsNewCategory:       isNewCat,
			IsNewBrand:          isNewBrand,
			CategoryConfidence:  raw.CategoryConfidence,
			BrandConfidence:     raw.BrandConfidence,
			Reason:              strings.Join(reasons, " • "),
			AutoApplyEligible:   autoEligible,
			NeedsManualReview:   needsManual,
			Changed:             changed,
		})

		if canonicalCat != "" {
			groupCounts[canonicalCat]++
			groupIsNew[canonicalCat] = isNewCat
		}
	}

	unknownCount := 0
	for _, id := range ids {
		if _, ok := foundSet[id]; !ok {
			unknownCount++
		}
	}
	res.UnknownIDsCount = unknownCount
	res.MatchedCount = len(res.Items)
	if unknownCount > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d شناسه در پاسخ هوش مصنوعی در میان محصولات فعال فعلی یافت نشد.", unknownCount))
	}

	for name := range newCatSet {
		res.NewCategoriesToCreate = append(res.NewCategoriesToCreate, name)
	}
	sort.Strings(res.NewCategoriesToCreate)

	for name := range newBrandSet {
		res.NewBrandsToCreate = append(res.NewBrandsToCreate, name)
	}
	sort.Strings(res.NewBrandsToCreate)

	for name := range existingUsedSet {
		res.ExistingCategoriesUsed = append(res.ExistingCategoriesUsed, name)
	}
	sort.Strings(res.ExistingCategoriesUsed)

	for name, cnt := range groupCounts {
		res.CategorySummaries = append(res.CategorySummaries, CategoryGroupSummary{
			CategoryName:  name,
			IsNewCategory: groupIsNew[name],
			ProductCount:  cnt,
		})
	}
	sort.Slice(res.CategorySummaries, func(i, j int) bool {
		if res.CategorySummaries[i].ProductCount != res.CategorySummaries[j].ProductCount {
			return res.CategorySummaries[i].ProductCount > res.CategorySummaries[j].ProductCount
		}
		return res.CategorySummaries[i].CategoryName < res.CategorySummaries[j].CategoryName
	})

	return res, nil
}

func extractConfirmedCategoryNames(cats []product.CategoryWithCount) []string {
	out := make([]string, 0, len(cats))
	for _, c := range cats {
		if c.Status == "inactive" || (c.Status == "suggested") {
			continue
		}
		if t := strings.TrimSpace(c.Name); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func toCategoryPromptInputs(items []product.ProductBrief) []aiclient.CategoryProductInput {
	out := make([]aiclient.CategoryProductInput, 0, len(items))
	for _, it := range items {
		out = append(out, aiclient.CategoryProductInput{
			ID:              it.ID,
			Name:            it.Name,
			Brand:           it.Brand,
			CurrentCategory: it.CategoryName,
		})
	}
	return out
}
