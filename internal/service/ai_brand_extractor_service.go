package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
)

// ManualBrandBatchRequest درخواست تولید بسته دستی ۵۰۰تایی برای شناسایی برند محصولات.
type ManualBrandBatchRequest struct {
	BatchNumber     int  `json:"batchNumber"`
	BatchSize       int  `json:"batchSize"`
	IncludeReviewed bool `json:"includeReviewed"`
}

// ManualBrandBatchResult خروجی بسته دستی پرامپت شناسایی برند.
type ManualBrandBatchResult struct {
	BatchNumber      int                    `json:"batchNumber"`
	BatchSize        int                    `json:"batchSize"`
	TotalBatches     int                    `json:"totalBatches"`
	ItemsInBatch     int                    `json:"itemsInBatch"`
	PromptText       string                 `json:"promptText"`
	EstimatedChars   int                    `json:"estimatedChars"`
	PromptProductIDs []int64                `json:"promptProductIds"`
	Stats            product.BrandScanStats `json:"stats"`
}

// ManualBrandImportRequest ورودی ثبت پاسخ دستی JSON هوش مصنوعی برای برند محصولات.
type ManualBrandImportRequest struct {
	RawAIResponse      string  `json:"rawAiResponse"`
	ReviewedProductIDs []int64 `json:"reviewedProductIds"`
}

// APIBrandScanRequest ورودی اجرای خودکار شناسایی و ثبت برند محصولات با API هوش مصنوعی.
type APIBrandScanRequest struct {
	BatchSize         int  `json:"batchSize"`         // تعداد محصولات این بررسی (مثلاً ۲۰۰، ۵۰۰، ۱۰۰۰، ۲۰۰۰)
	ScanAllUnreviewed bool `json:"scanAllUnreviewed"` // بررسی یکجای تمام محصولات بررسی‌نشده کاتالوگ
	ChunkSize         int  `json:"chunkSize"`         // تعداد محصول در هر درخواست API (پیش‌فرض ۵۰)
	IncludeReviewed   bool `json:"includeReviewed"`   // بررسی مجدد از ابتدای کاتالوگ
	BatchNumber       int  `json:"batchNumber"`       // شماره بسته در حالت بررسی مجدد
}

// APIBrandScanProgress وضعیت لحظه‌ای پیشرفت اسکن برندها با API.
type APIBrandScanProgress struct {
	Running            bool    `json:"running"`
	CancelRequested    bool    `json:"cancelRequested"`
	TotalTarget        int     `json:"totalTarget"`
	ScannedSoFar       int     `json:"scannedSoFar"`
	CurrentChunk       int     `json:"currentChunk"`
	TotalChunks        int     `json:"totalChunks"`
	AssignedSoFar      int64   `json:"assignedSoFar"`
	NoBrandSoFar       int64   `json:"noBrandSoFar"`
	CreatedBrandsSoFar int     `json:"createdBrandsSoFar"`
	TotalTokens        int     `json:"totalTokens"`
	TotalCostUSD       float64 `json:"totalCostUsd"`
}

// BrandScanResult گزارش کامل نتیجه اجرای شناسایی برند (دستی یا API).
type BrandScanResult struct {
	Mode               string                 `json:"mode"`
	ScannedCount       int                    `json:"scannedCount"`
	AssignedCount      int64                  `json:"assignedCount"`
	NoBrandCount       int64                  `json:"noBrandCount"`
	CreatedBrandsCount int                    `json:"createdBrandsCount"`
	AllReviewed        bool                   `json:"allReviewed"`
	ChunksProcessed    int                    `json:"chunksProcessed"`
	TotalTokens        int                    `json:"totalTokens"`
	TotalCostUSD       float64                `json:"totalCostUsd"`
	DurationMs         int64                  `json:"durationMs"`
	Warnings           []string               `json:"warnings"`
	Message            string                 `json:"message"`
	Stats              product.BrandScanStats `json:"stats"`
}

// AIBrandExtractorService سرویس تخصصی کشف، یکسان‌سازی و ثبت برند محصولات در جدول مرکزی brands.
type AIBrandExtractorService struct {
	brandMasterRepo product.BrandMasterRepository
	aiSvc           *AIService
	log             *logger.Logger

	mu         sync.Mutex
	scanCancel context.CancelFunc
	progress   APIBrandScanProgress
}

// NewAIBrandExtractorService نمونه جدید سرویس استخراج هوشمند برند محصولات را می‌سازد.
func NewAIBrandExtractorService(
	brandMasterRepo product.BrandMasterRepository,
	aiSvc *AIService,
	log *logger.Logger,
) *AIBrandExtractorService {
	return &AIBrandExtractorService{
		brandMasterRepo: brandMasterRepo,
		aiSvc:           aiSvc,
		log:             log,
	}
}

// GetState آمار فعلی وضعیت برند محصولات و تعداد برندهای ثبت‌شده را برمی‌گرداند.
func (s *AIBrandExtractorService) GetState(ctx context.Context) (product.BrandScanStats, error) {
	if s.brandMasterRepo == nil {
		return product.BrandScanStats{}, nil
	}
	return s.brandMasterRepo.GetBrandScanStats(ctx)
}

// GetAPIScanProgress وضعیت زنده اسکن در حال اجرای API را برمی‌گرداند.
func (s *AIBrandExtractorService) GetAPIScanProgress() APIBrandScanProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

// CancelAPIScan درخواست توقف امن اسکن برند را صادر می‌کند (تمام تکه‌های انجام‌شده در دیتابیس محفوظ می‌مانند).
func (s *AIBrandExtractorService) CancelAPIScan() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.progress.Running || s.scanCancel == nil {
		return false
	}
	s.progress.CancelRequested = true
	s.scanCancel()
	return true
}

func (s *AIBrandExtractorService) loadExistingBrandHints(ctx context.Context) []aiclient.ExistingBrandHint {
	if s.brandMasterRepo == nil {
		return nil
	}
	list, err := s.brandMasterRepo.ListWithCounts(ctx)
	if err != nil {
		return nil
	}
	hints := make([]aiclient.ExistingBrandHint, 0, len(list))
	for _, b := range list {
		if b.Status == "inactive" {
			continue
		}
		hints = append(hints, aiclient.ExistingBrandHint{
			Name:   b.Name,
			NameFA: b.NameFA,
		})
	}
	return hints
}

// BuildManualBatch بسته ۵۰۰تایی محصولات بررسی‌نشده را همراه با پرامپت شناسایی برند آماده می‌کند.
func (s *AIBrandExtractorService) BuildManualBatch(
	ctx context.Context,
	req ManualBrandBatchRequest,
) (ManualBrandBatchResult, error) {
	batchSize := req.BatchSize
	if batchSize <= 0 {
		batchSize = 500
	}
	if batchSize < 50 {
		batchSize = 50
	}
	if batchSize > 1000 {
		batchSize = 1000
	}

	batchNum := req.BatchNumber
	if batchNum < 1 {
		batchNum = 1
	}

	offset := 0
	if req.IncludeReviewed {
		offset = (batchNum - 1) * batchSize
	}

	items, stats, err := s.brandMasterRepo.ListProductsForBrandScan(ctx, offset, batchSize, req.IncludeReviewed)
	if err != nil {
		return ManualBrandBatchResult{}, err
	}

	var totalTarget int64
	if req.IncludeReviewed {
		totalTarget = stats.TotalActive
	} else {
		totalTarget = stats.UnreviewedNoBrand
	}
	totalBatches := int((totalTarget + int64(batchSize) - 1) / int64(batchSize))
	if totalBatches < 1 {
		totalBatches = 1
	}
	if !req.IncludeReviewed {
		batchNum = 1
	} else if batchNum > totalBatches {
		batchNum = totalBatches
	}

	promptInputs := make([]aiclient.BrandPromptProductInput, 0, len(items))
	promptIDs := make([]int64, 0, len(items))
	for _, it := range items {
		promptIDs = append(promptIDs, it.ID)
		promptInputs = append(promptInputs, aiclient.BrandPromptProductInput{
			ID:   it.ID,
			Name: it.Name,
		})
	}

	promptText := ""
	if len(promptInputs) > 0 {
		hints := s.loadExistingBrandHints(ctx)
		promptText = aiclient.BuildManualBrandPromptPacket(batchNum, totalBatches, hints, promptInputs)
	}

	return ManualBrandBatchResult{
		BatchNumber:      batchNum,
		BatchSize:        batchSize,
		TotalBatches:     totalBatches,
		ItemsInBatch:     len(items),
		PromptText:       promptText,
		EstimatedChars:   len([]rune(promptText)),
		PromptProductIDs: promptIDs,
		Stats:            stats,
	}, nil
}

// ImportManualResponse خروجی JSON کپی‌شده از هوش مصنوعی را ثبت کرده و برندها را به محصولات متصل می‌کند.
func (s *AIBrandExtractorService) ImportManualResponse(
	ctx context.Context,
	req ManualBrandImportRequest,
) (BrandScanResult, error) {
	started := time.Now()
	decisions, err := aiclient.ParseBrandExtractionResponse(req.RawAIResponse)
	if err != nil {
		return BrandScanResult{}, err
	}

	assignments := mergeBrandDecisionsWithScope(req.ReviewedProductIDs, decisions)
	assigned, noBrand, createdBrands, applyErr := s.brandMasterRepo.ApplyBrandScanAssignments(ctx, assignments, "ai")
	if applyErr != nil {
		return BrandScanResult{}, applyErr
	}

	stats, _ := s.brandMasterRepo.GetBrandScanStats(ctx)
	msg := fmt.Sprintf(
		"برند %d محصول ثبت و یکسان‌سازی شد (%d برند جدید اضافه شد • %d محصول بدون برند تشخیص داده شد).",
		assigned, createdBrands, noBrand,
	)

	return BrandScanResult{
		Mode:               "manual",
		ScannedCount:       len(assignments),
		AssignedCount:      assigned,
		NoBrandCount:       noBrand,
		CreatedBrandsCount: createdBrands,
		DurationMs:         time.Since(started).Milliseconds(),
		Warnings:           []string{},
		Message:            msg,
		Stats:              stats,
	}, nil
}

// RunAPIScan محصولات بررسی‌نشده را در تکه‌های دقیق به API هوش مصنوعی فرستاده و پس از هر تکه بلافاصله برندها را در دیتابیس ثبت و تجمیع می‌کند.
func (s *AIBrandExtractorService) RunAPIScan(
	ctx context.Context,
	req APIBrandScanRequest,
) (BrandScanResult, error) {
	started := time.Now()
	if s.aiSvc == nil {
		return BrandScanResult{}, fmt.Errorf("سرویس هوش مصنوعی فعال نیست")
	}

	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = 50
	}
	if chunkSize < 15 {
		chunkSize = 15
	}
	if chunkSize > 100 {
		chunkSize = 100
	}

	limit := req.BatchSize
	offset := 0
	if !req.IncludeReviewed {
		if req.ScanAllUnreviewed {
			limit = 0
		} else if limit <= 0 {
			limit = 500
		} else if limit > 100000 {
			limit = 100000
		}
	} else {
		if limit <= 0 || limit > 2000 {
			limit = 500
		}
		bNum := req.BatchNumber
		if bNum < 1 {
			bNum = 1
		}
		offset = (bNum - 1) * limit
	}

	items, initialStats, err := s.brandMasterRepo.ListProductsForBrandScan(ctx, offset, limit, req.IncludeReviewed)
	if err != nil {
		return BrandScanResult{}, err
	}
	if len(items) == 0 {
		msg := "تمام محصولات کاتالوگ قبلاً برای شناسایی برند بررسی شده‌اند و مورد بررسی‌نشده‌ای باقی نمانده است."
		if initialStats.TotalActive == 0 {
			msg = "محصول فعالی در دیتابیس وجود ندارد."
		}
		return BrandScanResult{
			Mode:        "api",
			AllReviewed: true,
			Warnings:    []string{msg},
			Message:     msg,
			Stats:       initialStats,
			DurationMs:  time.Since(started).Milliseconds(),
		}, nil
	}

	totalChunks := (len(items) + chunkSize - 1) / chunkSize
	scanCtx, cancelFn := context.WithCancel(ctx)
	defer cancelFn()

	s.mu.Lock()
	if s.progress.Running {
		s.mu.Unlock()
		return BrandScanResult{}, fmt.Errorf("یک عملیات شناسایی هوشمند برند هم‌اکنون در حال اجرا است")
	}
	s.scanCancel = cancelFn
	s.progress = APIBrandScanProgress{
		Running:     true,
		TotalTarget: len(items),
		TotalChunks: totalChunks,
	}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.progress.Running = false
		s.scanCancel = nil
		s.mu.Unlock()
	}()

	batchID := fmt.Sprintf("brand-extract-%d", started.UnixNano())
	warnings := make([]string, 0)
	var (
		totalAssigned int64
		totalNoBrand  int64
		totalCreated  int
		totalTokens   int
		totalCost     float64
		chunksDone    int
		scannedTotal  int
	)

	for start := 0; start < len(items); start += chunkSize {
		if scanCtx.Err() != nil {
			warnings = append(warnings, "عملیات متوقف شد؛ تمام تکه‌های بررسی‌شده تا این لحظه در دیتابیس ذخیره شده‌اند.")
			break
		}
		end := start + chunkSize
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]
		chunkIndex := (start / chunkSize) + 1

		s.mu.Lock()
		s.progress.CurrentChunk = chunkIndex
		s.mu.Unlock()

		chunkIDs := make([]int64, 0, len(chunk))
		promptInputs := make([]aiclient.BrandPromptProductInput, 0, len(chunk))
		for _, it := range chunk {
			chunkIDs = append(chunkIDs, it.ID)
			promptInputs = append(promptInputs, aiclient.BrandPromptProductInput{
				ID:   it.ID,
				Name: it.Name,
			})
		}

		// در ابتدای هر تکه، آخرین لیست برندهای ثبت‌شده خوانده می‌شود تا برندهای کشف‌شده در تکه‌های قبلی هم یکسان‌سازی شوند
		hints := s.loadExistingBrandHints(context.Background())
		userPrompt := aiclient.BuildBrandExtractionUserPrompt(hints, promptInputs)

		rawRes, callErr := s.aiSvc.RunRawJSONPrompt(
			scanCtx,
			batchID,
			aiclient.MedicalBrandExtractionSystemPrompt,
			userPrompt,
			2800,
		)
		if callErr != nil {
			s.mu.Lock()
			wasCancelled := s.progress.CancelRequested
			s.mu.Unlock()
			if wasCancelled || scanCtx.Err() != nil {
				warnings = append(warnings, fmt.Sprintf("عملیات در تکه %d به درخواست شما متوقف شد (%d محصول قبلی در دیتابیس ذخیره شده‌اند).", chunkIndex, scannedTotal))
				break
			}
			if chunksDone == 0 {
				return BrandScanResult{}, callErr
			}
			warnings = append(warnings, fmt.Sprintf("تکه %d به علت خطا متوقف شد (%d محصول قبلی ذخیره شده‌اند): %s", chunkIndex, scannedTotal, callErr.Error()))
			break
		}

		totalTokens += rawRes.TotalTokens
		totalCost = round6(totalCost + rawRes.EstimatedCostUSD)
		chunksDone++

		parsed, parseErr := aiclient.ParseBrandExtractionResponse(rawRes.RawText)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("خطا در خواندن JSON تکه %d (این تکه برای اجرای بعدی دست‌نخورده ماند): %s", chunkIndex, parseErr.Error()))
			s.mu.Lock()
			s.progress.TotalTokens = totalTokens
			s.progress.TotalCostUSD = totalCost
			s.mu.Unlock()
			continue
		}

		scannedTotal += len(chunk)
		assignments := mergeBrandDecisionsWithScope(chunkIDs, parsed)

		dbCtx, dbCancel := context.WithTimeout(context.Background(), 15*time.Second)
		assigned, noBrand, created, applyErr := s.brandMasterRepo.ApplyBrandScanAssignments(dbCtx, assignments, "ai")
		dbCancel()
		if applyErr != nil {
			warnings = append(warnings, fmt.Sprintf("خطا در ذخیره برندهای تکه %d: %s", chunkIndex, applyErr.Error()))
			continue
		}

		totalAssigned += assigned
		totalNoBrand += noBrand
		totalCreated += created

		s.mu.Lock()
		s.progress.ScannedSoFar = scannedTotal
		s.progress.AssignedSoFar = totalAssigned
		s.progress.NoBrandSoFar = totalNoBrand
		s.progress.CreatedBrandsSoFar = totalCreated
		s.progress.TotalTokens = totalTokens
		s.progress.TotalCostUSD = totalCost
		s.mu.Unlock()
	}

	finalStats, _ := s.brandMasterRepo.GetBrandScanStats(context.Background())
	msg := fmt.Sprintf(
		"%d محصول بررسی شد: برند %d محصول ثبت گردید (%d برند جدید اضافه شد • %d محصول بدون برند).",
		scannedTotal, totalAssigned, totalCreated, totalNoBrand,
	)

	if s.log != nil {
		s.log.Info(ctx, "brand_extractor", msg, map[string]any{
			"scanned":       scannedTotal,
			"assigned":      totalAssigned,
			"createdBrands": totalCreated,
			"costUsd":       totalCost,
		})
	}

	return BrandScanResult{
		Mode:               "api",
		ScannedCount:       scannedTotal,
		AssignedCount:      totalAssigned,
		NoBrandCount:       totalNoBrand,
		CreatedBrandsCount: totalCreated,
		ChunksProcessed:    chunksDone,
		TotalTokens:        totalTokens,
		TotalCostUSD:       totalCost,
		DurationMs:         time.Since(started).Milliseconds(),
		Warnings:           warnings,
		Message:            msg,
		Stats:              finalStats,
	}, nil
}

func mergeBrandDecisionsWithScope(
	scopeIDs []int64,
	decisions []aiclient.ExtractedBrandDecision,
) []product.ProductBrandAssignment {
	byID := make(map[int64]aiclient.ExtractedBrandDecision, len(decisions))
	for _, d := range decisions {
		if d.ProductID > 0 {
			byID[d.ProductID] = d
		}
	}

	if len(scopeIDs) == 0 {
		out := make([]product.ProductBrandAssignment, 0, len(decisions))
		for _, d := range decisions {
			if d.ProductID > 0 && strings.TrimSpace(d.Brand) != "" {
				out = append(out, product.ProductBrandAssignment{
					ProductID: d.ProductID,
					BrandName: d.Brand,
					BrandFA:   d.BrandFA,
				})
			}
		}
		return out
	}

	out := make([]product.ProductBrandAssignment, 0, len(scopeIDs))
	seen := make(map[int64]struct{}, len(scopeIDs))
	for _, pid := range scopeIDs {
		if pid <= 0 {
			continue
		}
		if _, dup := seen[pid]; dup {
			continue
		}
		seen[pid] = struct{}{}
		dec := byID[pid]
		out = append(out, product.ProductBrandAssignment{
			ProductID: pid,
			BrandName: dec.Brand,
			BrandFA:   dec.BrandFA,
		})
	}
	return out
}
