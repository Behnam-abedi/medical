package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
)

// ManualRelevanceBatchRequest ورودی تولید بسته دستی (پیش‌فرض ۵۰۰تایی) همراه با پرامپت تخصصی پالایش.
type ManualRelevanceBatchRequest struct {
	BatchNumber     int  `json:"batchNumber"`     // شروع از ۱
	BatchSize       int  `json:"batchSize"`       // پیش‌فرض ۵۰۰ (بین ۵۰ تا ۱۰۰۰)
	IncludeReviewed bool `json:"includeReviewed"` // آیا محصولات قبلاً بررسی‌شده این صفحه هم مجدداً وارد پرامپت شوند؟
}

// ManualRelevanceBatchResult خروجی بسته دستی آماده کپی یا ذخیره فایل برای ارسال به ChatGPT/Gemini/Claude.
type ManualRelevanceBatchResult struct {
	BatchNumber         int                          `json:"batchNumber"`
	BatchSize           int                          `json:"batchSize"`
	TotalProducts       int64                        `json:"totalProducts"`
	TotalBatches        int                          `json:"totalBatches"`
	ItemsInBatch        int                          `json:"itemsInBatch"`
	RangeStart          int                          `json:"rangeStart"`
	RangeEnd            int                          `json:"rangeEnd"`
	PageTotal           int                          `json:"pageTotal"`
	PageUnreviewedCount int                          `json:"pageUnreviewedCount"`
	PageAlreadyReviewed int                          `json:"pageAlreadyReviewed"`
	AllPageReviewed     bool                         `json:"allPageReviewed"`
	PageEmptyDeleted    bool                         `json:"pageEmptyDeleted"`
	Message             string                       `json:"message"`
	PromptText          string                       `json:"promptText"`
	EstimatedChars      int                          `json:"estimatedChars"`
	PromptProductIDs    []int64                      `json:"promptProductIds"`
	Stats               product.RelevanceReviewStats `json:"stats"`
	Items               []product.ProductBrief       `json:"items"`
}

// ManualRelevanceImportRequest درخواست ثبت پاسخ AI دستی همراه با فهرست شناسه‌های بررسی‌شده در صفحه.
type ManualRelevanceImportRequest struct {
	RawAIResponse      string  `json:"rawAiResponse"`
	ReviewedProductIDs []int64 `json:"reviewedProductIds"`
}

// APIRelevanceScanRequest ورودی اجرای خودکار پالایش محصولات نامرتبط از طریق API هوش مصنوعی.
type APIRelevanceScanRequest struct {
	BatchNumber       int  `json:"batchNumber"`       // شماره بسته (فقط هنگام بررسی مجدد بسته مشخص کاربرد دارد)
	BatchSize         int  `json:"batchSize"`         // تعداد کل محصولات این بررسی (پیش‌فرض ۲۰۰؛ تا تمام کاتالوگ)
	ScanAllUnreviewed bool `json:"scanAllUnreviewed"` // اگر true باشد تمام محصولات بررسی‌نشده باقی‌مانده را یکجا بررسی می‌کند
	ChunkSize         int  `json:"chunkSize"`         // تعداد محصول در هر درخواست API (پیش‌فرض ۵۰، برای دقت حداکثری)
	AutoDelete        bool `json:"autoDelete"`        // اگر true باشد بلافاصله حذف می‌کند؛ اگر false باشد لیست پیش‌نمایش برای تأیید برمی‌گرداند
	IncludeReviewed   bool `json:"includeReviewed"`   // بررسی مجدد محصولاتی که قبلاً بررسی شده‌اند (بر اساس شماره بسته)
}

// APIRelevanceScanProgress وضعیت زنده پیشرفت اجرای خودکار پالایش کاتالوگ با API.
type APIRelevanceScanProgress struct {
	Running          bool    `json:"running"`
	CancelRequested  bool    `json:"cancelRequested"`
	TotalTarget      int     `json:"totalTarget"`
	ScannedSoFar     int     `json:"scannedSoFar"`
	CurrentChunk     int     `json:"currentChunk"`
	TotalChunks      int     `json:"totalChunks"`
	FlaggedSoFar     int     `json:"flaggedSoFar"`
	AutoDeletedSoFar int64   `json:"autoDeletedSoFar"`
	TotalTokens      int     `json:"totalTokens"`
	TotalCostUSD     float64 `json:"totalCostUsd"`
}

// RelevanceCandidateItem یک محصول تشخیص‌داده‌شده به‌عنوان نامرتبط آماده بازبینی و حذف یا حفظ توسط کاربر.
type RelevanceCandidateItem struct {
	ProductID    int64   `json:"productId"`
	ProductName  string  `json:"productName"`
	Brand        string  `json:"brand"`
	CategoryName string  `json:"categoryName"`
	Reason       string  `json:"reason"`
	Mode         string  `json:"mode,omitempty"`
	ReviewedAt   *string `json:"reviewedAt,omitempty"`
}

// RelevanceScanResult گزارش کامل نتیجه بررسی (چه در حالت API و چه در حالت پارس پاسخ دستی).
type RelevanceScanResult struct {
	Mode                string                        `json:"mode"` // "api" | "manual"
	ScannedCount        int                           `json:"scannedCount"`
	IrrelevantCount     int                           `json:"irrelevantCount"`
	AutoDeletedCount    int64                         `json:"autoDeletedCount"`
	MarkedReviewedCount int64                         `json:"markedReviewedCount"`
	AllPageReviewed     bool                          `json:"allPageReviewed"`
	UnknownIDsCount     int                           `json:"unknownIdsCount"`
	ChunksProcessed     int                           `json:"chunksProcessed"`
	TotalTokens         int                           `json:"totalTokens"`
	TotalCostUSD        float64                       `json:"totalCostUsd"`
	DurationMs          int64                         `json:"durationMs"`
	Warnings            []string                      `json:"warnings"`
	Stats               *product.RelevanceReviewStats `json:"stats,omitempty"`
	Candidates          []RelevanceCandidateItem      `json:"candidates"`
}

// DeleteProductsResult گزارش حذف ایمن محصولات نامرتبط تأییدشده.
type DeleteProductsResult struct {
	RequestedCount int    `json:"requestedCount"`
	DeletedCount   int64  `json:"deletedCount"`
	Message        string `json:"message"`
}

// KeepProductsResult گزارش ثبت تصمیم «عدم حذف» روی محصولات تشخیص‌داده‌شده.
type KeepProductsResult struct {
	RequestedCount int    `json:"requestedCount"`
	KeptCount      int64  `json:"keptCount"`
	Message        string `json:"message"`
}

// CatalogCleanerState وضعیت کلی آمار بررسی‌ها و محصولات علامت‌گذاری‌شده در انتظار تصمیم.
type CatalogCleanerState struct {
	Stats             product.RelevanceReviewStats `json:"stats"`
	FlaggedCandidates []RelevanceCandidateItem     `json:"flaggedCandidates"`
}

// CatalogCleanerService سرویس پالایش هوشمند کاتالوگ (حذف محصولات نامرتبط اسکرپ‌شده در دو حالت API و دستی ۵۰۰تایی).
type CatalogCleanerService struct {
	productRepo product.Repository
	aiSvc       *AIService
	exportsDir  string
	log         *logger.Logger

	mu         sync.Mutex
	scanCancel context.CancelFunc
	progress   APIRelevanceScanProgress
}

// NewCatalogCleanerService نمونه جدید سرویس پالایش هوشمند کاتالوگ را می‌سازد.
func NewCatalogCleanerService(
	productRepo product.Repository,
	aiSvc *AIService,
	exportsDir string,
	log *logger.Logger,
) *CatalogCleanerService {
	return &CatalogCleanerService{
		productRepo: productRepo,
		aiSvc:       aiSvc,
		exportsDir:  exportsDir,
		log:         log,
	}
}

// BuildManualRelevanceBatch بسته ۵۰۰تایی (یا اندازه دلخواه) را همراه با پرامپت کامل و قوی جهت کپی دستی می‌سازد.
func (s *CatalogCleanerService) BuildManualRelevanceBatch(
	ctx context.Context,
	req ManualRelevanceBatchRequest,
) (ManualRelevanceBatchResult, error) {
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

	sel, err := s.productRepo.ListRelevanceBatchBriefs(ctx, batchNum, batchSize, req.IncludeReviewed)
	if err != nil {
		return ManualRelevanceBatchResult{}, err
	}

	total := sel.Stats.TotalActive
	batchNum = sel.BatchNumber
	totalBatches := sel.TotalBatches
	if totalBatches <= 0 {
		totalBatches = 1
	}
	offset := (batchNum - 1) * batchSize

	items := sel.Items
	promptInputs := make([]aiclient.RelevanceProductInput, 0, len(items))
	promptProductIDs := make([]int64, 0, len(items))
	for _, it := range items {
		promptProductIDs = append(promptProductIDs, it.ID)
		promptInputs = append(promptInputs, aiclient.RelevanceProductInput{
			ID:           it.ID,
			Name:         it.Name,
			Brand:        it.Brand,
			CategoryName: it.CategoryName,
		})
	}

	promptText := ""
	if len(promptInputs) > 0 {
		promptText = aiclient.BuildManualRelevancePromptPacket(batchNum, totalBatches, promptInputs)
	}

	rangeStart := 0
	rangeEnd := 0
	if sel.PageTotal > 0 {
		rangeStart = offset + 1
		rangeEnd = offset + sel.PageTotal
	}

	msg := ""
	switch {
	case total == 0:
		msg = "محصول فعالی در دیتابیس وجود ندارد."
	case sel.PageEmptyDeleted:
		msg = "تمام محصولات این صفحه قبلاً حذف شده‌اند و محصولی از صفحه‌های بعدی جایگزین آن‌ها نمی‌شود؛ لطفاً به صفحه بعدی بروید."
	case sel.AllPageReviewed && !req.IncludeReviewed:
		msg = fmt.Sprintf("همه %d محصول این صفحه قبلاً توسط هوش مصنوعی بررسی شده‌اند و محصول بررسی‌نشده‌ای در این صفحه وجود ندارد.", sel.PageTotal)
	case sel.PageAlreadyReviewed > 0 && !req.IncludeReviewed:
		msg = fmt.Sprintf("%d محصول بررسی‌نشده از %d محصول این صفحه وارد پرامپت شد (%d محصول قبلاً بررسی شده و کنار گذاشته شد).", len(items), sel.PageTotal, sel.PageAlreadyReviewed)
	default:
		msg = fmt.Sprintf("پرامپت برای %d محصول این صفحه آماده شد.", len(items))
	}

	return ManualRelevanceBatchResult{
		BatchNumber:         batchNum,
		BatchSize:           batchSize,
		TotalProducts:       total,
		TotalBatches:        totalBatches,
		ItemsInBatch:        len(items),
		RangeStart:          rangeStart,
		RangeEnd:            rangeEnd,
		PageTotal:           sel.PageTotal,
		PageUnreviewedCount: sel.PageUnreviewedCount,
		PageAlreadyReviewed: sel.PageAlreadyReviewed,
		AllPageReviewed:     sel.AllPageReviewed,
		PageEmptyDeleted:    sel.PageEmptyDeleted,
		Message:             msg,
		PromptText:          promptText,
		EstimatedChars:      len([]rune(promptText)),
		PromptProductIDs:    promptProductIDs,
		Stats:               sel.Stats,
		Items:               items,
	}, nil
}

// RebuildCleanerBatches صفحه‌بندی ثابت اندازه بسته مشخص را به‌صورت دستی برای محصولات فعال باقی‌مانده از نو می‌سازد.
func (s *CatalogCleanerService) RebuildCleanerBatches(ctx context.Context, batchSize int) (ManualRelevanceBatchResult, error) {
	if _, err := s.productRepo.ResetCleanerBatches(ctx, batchSize); err != nil {
		return ManualRelevanceBatchResult{}, err
	}
	return s.BuildManualRelevanceBatch(ctx, ManualRelevanceBatchRequest{
		BatchNumber:     1,
		BatchSize:       batchSize,
		IncludeReviewed: false,
	})
}

// SavePromptToFile متن پرامپت بسته ۵۰۰تایی را به‌صورت فایل متنی UTF-8 با BOM در مسیر دلخواه ذخیره می‌کند.
func (s *CatalogCleanerService) SavePromptToFile(content string, outputPath string, defaultPrefix string, batchNumber int) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("محتوای پرامپت برای ذخیره خالی است")
	}
	outPath := strings.TrimSpace(outputPath)
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		outPath = filepath.Join(s.exportsDir, fmt.Sprintf("%s_batch%d_%s.txt", defaultPrefix, batchNumber, ts))
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o750); err != nil {
		return "", err
	}
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(content)...)
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return "", fmt.Errorf("خطا در ذخیره فایل پرامپت: %w", err)
	}
	return outPath, nil
}

// PreviewManualRelevanceResponse پاسخ کپی‌شده از هوش مصنوعی خارجی را پارس و با محصولات واقعی دیتابیس تطبیق می‌دهد.
func (s *CatalogCleanerService) PreviewManualRelevanceResponse(
	ctx context.Context,
	rawAIResponse string,
) (RelevanceScanResult, error) {
	return s.ImportManualRelevanceResponse(ctx, ManualRelevanceImportRequest{
		RawAIResponse: rawAIResponse,
	})
}

// ImportManualRelevanceResponse پاسخ هوش مصنوعی خارجی را پارس کرده و وضعیت بررسی‌شده تمام محصولات صفحه را در دیتابیس ثبت می‌کند.
func (s *CatalogCleanerService) ImportManualRelevanceResponse(
	ctx context.Context,
	req ManualRelevanceImportRequest,
) (RelevanceScanResult, error) {
	started := time.Now()
	decisions, err := aiclient.ParseRelevanceResponse(req.RawAIResponse)
	if err != nil {
		return RelevanceScanResult{}, err
	}

	scannedCount := len(req.ReviewedProductIDs)
	res, err := s.enrichDecisions(ctx, "manual", scannedCount, decisions)
	if err != nil {
		return RelevanceScanResult{}, err
	}

	marked, markErr := s.persistRelevanceScanReviews(ctx, "manual", req.ReviewedProductIDs, res.Candidates)
	if markErr != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("هشدار در ثبت وضعیت بررسی در دیتابیس: %s", markErr.Error()))
	} else {
		res.MarkedReviewedCount = marked
	}

	if stats, sErr := s.productRepo.GetRelevanceReviewStats(ctx); sErr == nil {
		res.Stats = &stats
	}

	res.DurationMs = time.Since(started).Milliseconds()
	return res, nil
}

// GetAPIScanProgress آخرین وضعیت پیشرفت اسکن در حال اجرای API را برمی‌گرداند.
func (s *CatalogCleanerService) GetAPIScanProgress() APIRelevanceScanProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

// CancelAPIScan درخواست توقف امن اسکن در حال اجرای API را صادر می‌کند (تمام تکه‌های قبلی در دیتابیس محفوظ می‌مانند).
func (s *CatalogCleanerService) CancelAPIScan() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.progress.Running || s.scanCancel == nil {
		return false
	}
	s.progress.CancelRequested = true
	s.scanCancel()
	return true
}

// RunAPIRelevanceScan محصولات بررسی‌نشده بعدی (یا بسته انتخابی در حالت بررسی مجدد) را در تکه‌های دقیق به API هوش مصنوعی ارسال کرده و پس از هر تکه در دیتابیس ذخیره می‌کند.
func (s *CatalogCleanerService) RunAPIRelevanceScan(
	ctx context.Context,
	req APIRelevanceScanRequest,
) (RelevanceScanResult, error) {
	started := time.Now()
	if s.aiSvc == nil {
		return RelevanceScanResult{}, fmt.Errorf("سرویس هوش مصنوعی مقداردهی نشده است")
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

	var (
		items           []product.ProductBrief
		initialStats    product.RelevanceReviewStats
		allDone         bool
		emptyWarningMsg string
	)

	if !req.IncludeReviewed {
		limit := req.BatchSize
		if req.ScanAllUnreviewed {
			limit = 0 // واکشی تمام محصولات بررسی‌نشده باقی‌مانده
		} else if limit <= 0 {
			limit = 200
		} else if limit > 100000 {
			limit = 100000
		}
		var err error
		items, initialStats, err = s.productRepo.ListUnreviewedRelevanceBriefs(ctx, limit)
		if err != nil {
			return RelevanceScanResult{}, err
		}
		if len(items) == 0 {
			allDone = true
			if initialStats.TotalActive == 0 {
				emptyWarningMsg = "محصول فعالی در دیتابیس وجود ندارد."
			} else {
				emptyWarningMsg = fmt.Sprintf("تمام %d محصول فعال کاتالوگ قبلاً بررسی شده‌اند و محصول بررسی‌نشده‌ای باقی نمانده است.", initialStats.TotalActive)
			}
		}
	} else {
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
		sel, err := s.productRepo.ListRelevanceBatchBriefs(ctx, batchNum, batchSize, true)
		if err != nil {
			return RelevanceScanResult{}, err
		}
		items = sel.Items
		initialStats = sel.Stats
		if len(items) == 0 {
			allDone = true
			if sel.PageEmptyDeleted {
				emptyWarningMsg = "تمام محصولات این بسته قبلاً حذف شده‌اند؛ لطفاً شماره بسته بعدی را انتخاب کنید."
			} else {
				emptyWarningMsg = "در این بسته محصول فعالی برای بررسی وجود ندارد."
			}
		}
	}

	if allDone {
		pendingCandidates := s.loadPendingFlaggedCandidates(ctx)
		statsCopy := initialStats
		return RelevanceScanResult{
			Mode:            "api",
			AllPageReviewed: true,
			Warnings:        []string{emptyWarningMsg},
			Stats:           &statsCopy,
			Candidates:      pendingCandidates,
			DurationMs:      time.Since(started).Milliseconds(),
		}, nil
	}

	totalChunks := (len(items) + chunkSize - 1) / chunkSize
	scanCtx, cancelFn := context.WithCancel(ctx)
	defer cancelFn()

	s.mu.Lock()
	if s.progress.Running {
		s.mu.Unlock()
		return RelevanceScanResult{}, fmt.Errorf("یک عملیات پالایش هوشمند API هم‌اکنون در حال اجرا است")
	}
	s.scanCancel = cancelFn
	s.progress = APIRelevanceScanProgress{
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

	batchID := fmt.Sprintf("relevance-scan-%d", started.UnixNano())
	warnings := make([]string, 0)
	totalTokens := 0
	totalCost := 0.0
	chunksDone := 0
	scannedTotal := 0
	newlyFlaggedCount := 0
	unknownIDsTotal := 0
	var markedTotal int64
	var autoDeletedTotal int64

	for start := 0; start < len(items); start += chunkSize {
		if scanCtx.Err() != nil {
			warnings = append(warnings, "عملیات متوقف شد؛ تمام محصولات بررسی‌شده تا این تکه در دیتابیس ذخیره شده‌اند.")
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

		promptInputs := make([]aiclient.RelevanceProductInput, 0, len(chunk))
		chunkIDs := make([]int64, 0, len(chunk))
		for _, it := range chunk {
			chunkIDs = append(chunkIDs, it.ID)
			promptInputs = append(promptInputs, aiclient.RelevanceProductInput{
				ID:           it.ID,
				Name:         it.Name,
				Brand:        it.Brand,
				CategoryName: it.CategoryName,
			})
		}

		userPrompt := aiclient.BuildRelevanceUserPrompt(promptInputs)
		rawRes, callErr := s.aiSvc.RunRawJSONPrompt(
			scanCtx,
			batchID,
			aiclient.MedicalRelevanceSystemPrompt,
			userPrompt,
			2500,
		)
		if callErr != nil {
			s.mu.Lock()
			wasCancelled := s.progress.CancelRequested
			s.mu.Unlock()
			if wasCancelled || scanCtx.Err() != nil {
				warnings = append(warnings, fmt.Sprintf("عملیات در تکه %d به درخواست شما متوقف شد؛ %d محصول قبلی در دیتابیس ذخیره شده‌اند.", chunkIndex, scannedTotal))
				break
			}
			if chunksDone == 0 {
				return RelevanceScanResult{}, callErr
			}
			warnings = append(warnings, fmt.Sprintf("تکه %d به علت خطا متوقف شد (%d محصول قبلی ذخیره شده‌اند): %s", chunkIndex, scannedTotal, callErr.Error()))
			break
		}

		totalTokens += rawRes.TotalTokens
		totalCost = round6(totalCost + rawRes.EstimatedCostUSD)
		chunksDone++

		parsed, parseErr := aiclient.ParseRelevanceResponse(rawRes.RawText)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("خطا در خواندن JSON تکه %d (این تکه برای بررسی بعدی دست‌نخورده ماند): %s", chunkIndex, parseErr.Error()))
			s.mu.Lock()
			s.progress.TotalTokens = totalTokens
			s.progress.TotalCostUSD = totalCost
			s.mu.Unlock()
			continue
		}

		scannedTotal += len(chunk)

		// ذخیره‌سازی فوری وضعیت بررسی این تکه در دیتابیس (مستقل از cancel احتمالی لحظه آخر)
		dbCtx, dbCancel := context.WithTimeout(context.Background(), 15*time.Second)
		chunkEnriched, enrichErr := s.enrichDecisions(dbCtx, "api", len(chunk), parsed)
		if enrichErr != nil {
			dbCancel()
			warnings = append(warnings, fmt.Sprintf("خطا در تطبیق شناسه‌های تکه %d: %s", chunkIndex, enrichErr.Error()))
			continue
		}
		newlyFlaggedCount += chunkEnriched.IrrelevantCount
		unknownIDsTotal += chunkEnriched.UnknownIDsCount
		warnings = append(warnings, chunkEnriched.Warnings...)

		if marked, markErr := s.persistRelevanceScanReviews(dbCtx, "api", chunkIDs, chunkEnriched.Candidates); markErr != nil {
			warnings = append(warnings, fmt.Sprintf("هشدار در ثبت وضعیت تکه %d در دیتابیس: %s", chunkIndex, markErr.Error()))
		} else {
			markedTotal += marked
		}

		if req.AutoDelete && len(chunkEnriched.Candidates) > 0 {
			idsToDelete := make([]int64, 0, len(chunkEnriched.Candidates))
			for _, c := range chunkEnriched.Candidates {
				idsToDelete = append(idsToDelete, c.ProductID)
			}
			delRes, delErr := s.DeleteIrrelevantProducts(dbCtx, idsToDelete)
			if delErr != nil {
				warnings = append(warnings, fmt.Sprintf("خطا در حذف خودکار تکه %d: %s", chunkIndex, delErr.Error()))
			} else {
				autoDeletedTotal += delRes.DeletedCount
			}
		}
		dbCancel()

		s.mu.Lock()
		s.progress.ScannedSoFar = scannedTotal
		s.progress.FlaggedSoFar = newlyFlaggedCount
		s.progress.AutoDeletedSoFar = autoDeletedTotal
		s.progress.TotalTokens = totalTokens
		s.progress.TotalCostUSD = totalCost
		s.mu.Unlock()
	}

	finalCandidates := []RelevanceCandidateItem{}
	if !req.AutoDelete {
		finalCandidates = s.loadPendingFlaggedCandidates(context.Background())
	}

	res := RelevanceScanResult{
		Mode:                "api",
		ScannedCount:        scannedTotal,
		IrrelevantCount:     newlyFlaggedCount,
		AutoDeletedCount:    autoDeletedTotal,
		MarkedReviewedCount: markedTotal,
		UnknownIDsCount:     unknownIDsTotal,
		ChunksProcessed:     chunksDone,
		TotalTokens:         totalTokens,
		TotalCostUSD:        totalCost,
		DurationMs:          time.Since(started).Milliseconds(),
		Warnings:            warnings,
		Candidates:          finalCandidates,
	}

	if stats, sErr := s.productRepo.GetRelevanceReviewStats(context.Background()); sErr == nil {
		res.Stats = &stats
	}

	if s.log != nil {
		s.log.Info(ctx, "catalog_cleaner", fmt.Sprintf("پالایش هوشمند API پایان یافت (%d محصول بررسی و %d محصول نامرتبط شناسایی شد).", res.ScannedCount, res.IrrelevantCount), map[string]any{
			"batchId":          batchID,
			"scannedCount":     res.ScannedCount,
			"irrelevantCount":  res.IrrelevantCount,
			"autoDeletedCount": res.AutoDeletedCount,
			"totalCostUsd":     res.TotalCostUSD,
		})
	}

	return res, nil
}

func (s *CatalogCleanerService) loadPendingFlaggedCandidates(ctx context.Context) []RelevanceCandidateItem {
	flagged, err := s.productRepo.ListFlaggedIrrelevant(ctx, 10000)
	if err != nil {
		return []RelevanceCandidateItem{}
	}
	out := make([]RelevanceCandidateItem, 0, len(flagged))
	for _, item := range flagged {
		out = append(out, RelevanceCandidateItem{
			ProductID:    item.ProductID,
			ProductName:  item.ProductName,
			Brand:        item.Brand,
			CategoryName: item.CategoryName,
			Reason:       item.Reason,
			Mode:         item.Mode,
			ReviewedAt:   item.ReviewedAt,
		})
	}
	return out
}

// DeleteIrrelevantProducts محصولات تأییدشده به‌عنوان نامرتبط را به‌صورت ایمن و اتمیک از دیتابیس حذف می‌کند.
func (s *CatalogCleanerService) DeleteIrrelevantProducts(
	ctx context.Context,
	productIDs []int64,
) (DeleteProductsResult, error) {
	if len(productIDs) == 0 {
		return DeleteProductsResult{}, fmt.Errorf("هیچ محصولی برای حذف انتخاب نشده است")
	}

	deleted, err := s.productRepo.DeleteProductsByIDs(ctx, productIDs)
	if err != nil {
		return DeleteProductsResult{}, err
	}

	msg := fmt.Sprintf("%d محصول نامرتبط با موفقیت از کاتالوگ حذف شد.", deleted)
	if s.log != nil {
		s.log.Warn(ctx, "catalog_cleaner", msg, map[string]any{
			"requestedCount": len(productIDs),
			"deletedCount":   deleted,
		})
	}

	return DeleteProductsResult{
		RequestedCount: len(productIDs),
		DeletedCount:   deleted,
		Message:        msg,
	}, nil
}

// KeepIrrelevantProducts تصمیم «عدم حذف» کاربر را روی محصولات انتخاب‌شده ثبت می‌کند تا از لیست نامرتبط‌ها خارج شوند.
func (s *CatalogCleanerService) KeepIrrelevantProducts(
	ctx context.Context,
	productIDs []int64,
) (KeepProductsResult, error) {
	if len(productIDs) == 0 {
		return KeepProductsResult{}, fmt.Errorf("هیچ محصولی برای ثبت عدم حذف انتخاب نشده است")
	}

	records := make([]product.RelevanceReviewRecord, 0, len(productIDs))
	seen := make(map[int64]struct{}, len(productIDs))
	for _, id := range productIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		records = append(records, product.RelevanceReviewRecord{
			ProductID: id,
			Status:    "kept_by_user",
			Reason:    "",
			Mode:      "user",
		})
	}

	kept, err := s.productRepo.SaveRelevanceReviews(ctx, records)
	if err != nil {
		return KeepProductsResult{}, err
	}

	msg := fmt.Sprintf("وضعیت «عدم حذف» برای %d محصول ثبت شد و این محصولات حفظ شدند.", kept)
	if s.log != nil {
		s.log.Info(ctx, "catalog_cleaner", msg, map[string]any{
			"requestedCount": len(records),
			"keptCount":      kept,
		})
	}

	return KeepProductsResult{
		RequestedCount: len(records),
		KeptCount:      kept,
		Message:        msg,
	}, nil
}

// GetCatalogCleanerState آمار کل بررسی‌های انجام‌شده و لیست محصولات علامت‌گذاری‌شده در انتظار تصمیم را برمی‌گرداند.
func (s *CatalogCleanerService) GetCatalogCleanerState(ctx context.Context) (CatalogCleanerState, error) {
	stats, err := s.productRepo.GetRelevanceReviewStats(ctx)
	if err != nil {
		return CatalogCleanerState{}, err
	}
	return CatalogCleanerState{
		Stats:             stats,
		FlaggedCandidates: s.loadPendingFlaggedCandidates(ctx),
	}, nil
}

func (s *CatalogCleanerService) persistRelevanceScanReviews(
	ctx context.Context,
	mode string,
	reviewedIDs []int64,
	candidates []RelevanceCandidateItem,
) (int64, error) {
	records := make([]product.RelevanceReviewRecord, 0, len(reviewedIDs)+len(candidates))
	seen := make(map[int64]struct{}, len(reviewedIDs)+len(candidates))

	for _, c := range candidates {
		if c.ProductID <= 0 {
			continue
		}
		if _, dup := seen[c.ProductID]; dup {
			continue
		}
		seen[c.ProductID] = struct{}{}
		records = append(records, product.RelevanceReviewRecord{
			ProductID: c.ProductID,
			Status:    "flagged_irrelevant",
			Reason:    c.Reason,
			Mode:      mode,
		})
	}

	for _, id := range reviewedIDs {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		records = append(records, product.RelevanceReviewRecord{
			ProductID: id,
			Status:    "kept_relevant",
			Reason:    "",
			Mode:      mode,
		})
	}

	if len(records) == 0 {
		return 0, nil
	}
	return s.productRepo.SaveRelevanceReviews(ctx, records)
}

func (s *CatalogCleanerService) enrichDecisions(
	ctx context.Context,
	mode string,
	scannedCount int,
	decisions []aiclient.RelevanceDeleteDecision,
) (RelevanceScanResult, error) {
	res := RelevanceScanResult{
		Mode:         mode,
		ScannedCount: scannedCount,
		Warnings:     make([]string, 0),
		Candidates:   make([]RelevanceCandidateItem, 0, len(decisions)),
	}

	if len(decisions) == 0 {
		return res, nil
	}

	ids := make([]int64, 0, len(decisions))
	reasonByID := make(map[int64]string, len(decisions))
	for _, d := range decisions {
		if d.ID <= 0 {
			continue
		}
		if _, exists := reasonByID[d.ID]; exists {
			continue
		}
		ids = append(ids, d.ID)
		reasonByID[d.ID] = d.Reason
	}

	briefs, err := s.productRepo.ListActiveBriefsByIDs(ctx, ids)
	if err != nil {
		return res, err
	}

	foundSet := make(map[int64]struct{}, len(briefs))
	for _, b := range briefs {
		foundSet[b.ID] = struct{}{}
		res.Candidates = append(res.Candidates, RelevanceCandidateItem{
			ProductID:    b.ID,
			ProductName:  b.Name,
			Brand:        b.Brand,
			CategoryName: b.CategoryName,
			Reason:       reasonByID[b.ID],
		})
	}

	unknownCount := 0
	for _, id := range ids {
		if _, ok := foundSet[id]; !ok {
			unknownCount++
		}
	}
	res.UnknownIDsCount = unknownCount
	res.IrrelevantCount = len(res.Candidates)
	if unknownCount > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d شناسه در پاسخ هوش مصنوعی در میان محصولات فعال فعلی یافت نشد (ممکن است قبلاً حذف یا ادغام شده باشند).", unknownCount))
	}

	return res, nil
}