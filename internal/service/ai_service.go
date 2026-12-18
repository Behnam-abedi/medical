package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/security"
)

// AIService سرویس هماهنگ‌کننده تحلیل هوشمند محصولات، برآورد هزینه و کنترل بودجه ماهانه است.
type AIService struct {
	mu            sync.RWMutex
	aiRepo        domainai.Repository
	productRepo   product.Repository
	scoringRepo   analytics.ScoringRepository
	keywordRepo   analytics.KeywordRepository
	trendSvc      *TrendService
	brandSvc      *BrandService
	secretStore   security.SecretStore
	client        *aiclient.Client
	log           *logger.Logger
	batchMu       sync.Mutex
	batchProgress domainai.BatchAnalysisProgress
	batchCancel   context.CancelFunc
}

// NewAIService نمونه جدید سرویس AI Product Intelligence را می‌سازد.
func NewAIService(
	aiRepo domainai.Repository,
	productRepo product.Repository,
	scoringRepo analytics.ScoringRepository,
	keywordRepo analytics.KeywordRepository,
	trendSvc *TrendService,
	brandSvc *BrandService,
	secretStore security.SecretStore,
	log *logger.Logger,
) *AIService {
	return &AIService{
		aiRepo:      aiRepo,
		productRepo: productRepo,
		scoringRepo: scoringRepo,
		keywordRepo: keywordRepo,
		trendSvc:    trendSvc,
		brandSvc:    brandSvc,
		secretStore: secretStore,
		client:      aiclient.NewClient(),
		log:         log,
	}
}

func (s *AIService) SetClient(c *aiclient.Client) {
	if c == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client = c
}

func (s *AIService) SetSecretStore(store security.SecretStore) {
	if store == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secretStore = store
}

func (s *AIService) GetSettings(ctx context.Context) (domainai.Settings, error) {
	return s.aiRepo.GetSettings(ctx)
}

func (s *AIService) SaveSettings(ctx context.Context, cfg domainai.Settings) (domainai.Settings, error) {
	saved, err := s.aiRepo.SaveSettings(ctx, cfg)
	if err == nil && s.log != nil {
		s.log.Info(ctx, "ai_intelligence", fmt.Sprintf("تنظیمات AI ذخیره شد (ارائه‌دهنده: %s، مدل: %s، فعال: %v).", saved.ActiveProvider, saved.ModelName, saved.Enabled), map[string]any{
			"provider":         saved.ActiveProvider,
			"model":            saved.ModelName,
			"enabled":          saved.Enabled,
			"monthlyBudgetUsd": saved.MonthlyBudgetUSD,
		})
	}
	return saved, err
}

func (s *AIService) GetModelPresets() []aiclient.ModelPricingPreset {
	out := make([]aiclient.ModelPricingPreset, len(aiclient.KnownModelPresets))
	copy(out, aiclient.KnownModelPresets)
	return out
}

func (s *AIService) GetUsageSummary(ctx context.Context) (domainai.UsageSummary, error) {
	cfg, err := s.aiRepo.GetSettings(ctx)
	if err != nil {
		return domainai.UsageSummary{}, err
	}

	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	spentUSD, calls, failed, tokens, allTime, err := s.aiRepo.GetUsageSince(ctx, monthStart)
	if err != nil {
		return domainai.UsageSummary{}, err
	}

	spentRounded := round6(spentUSD)
	remaining := 0.0
	usedPct := 0.0
	if cfg.MonthlyBudgetUSD > 0 {
		remaining = round6(math.Max(0, cfg.MonthlyBudgetUSD-spentRounded))
		usedPct = math.Min(100, math.Round((spentRounded/cfg.MonthlyBudgetUSD)*1000)/10)
	}

	return domainai.UsageSummary{
		MonthStart:         monthStart.Format("2006-01-02"),
		MonthlyBudgetUSD:   cfg.MonthlyBudgetUSD,
		MonthSpentUSD:      spentRounded,
		RemainingBudgetUSD: remaining,
		BudgetUsedPct:      usedPct,
		MonthCallsCount:    calls,
		MonthFailedCalls:   failed,
		MonthTotalTokens:   tokens,
		AllTimeAnalyses:    allTime,
		ActiveProvider:     cfg.ActiveProvider,
		ActiveModel:        cfg.ModelName,
		APIKeyConfigured:   s.resolveAPIKey(cfg.ActiveProvider) != "",
		Enabled:            cfg.Enabled,
	}, nil
}

// BuildProductContext بسته داده‌های کاملاً واقعی یک محصول را از تمام مخازن گردآوری می‌کند (بدون داده‌سازی).
func (s *AIService) BuildProductContext(ctx context.Context, productID int64) (domainai.ProductContextPayload, error) {
	det, err := s.productRepo.GetByID(ctx, productID)
	if err != nil {
		return domainai.ProductContextPayload{}, err
	}
	if det == nil {
		return domainai.ProductContextPayload{}, fmt.Errorf("محصول با شناسه %d یافت نشد", productID)
	}

	commercial, _ := s.scoringRepo.LoadProductCommercialSnapshot(ctx, productID)
	latestScore, _ := s.scoringRepo.GetLatestProductScore(ctx, productID)
	trend, _ := s.trendSvc.AnalyzeProductTrend(ctx, productID)
	keywords, _ := s.keywordRepo.ListByProduct(ctx, productID, false)
	brands, _ := s.brandSvc.CompareProductBrands(ctx, productID)

	payload := domainai.ProductContextPayload{
		ProductID:          det.Product.ID,
		ProductName:        det.Product.Name,
		Brand:              det.Product.Brand,
		CategoryName:       det.CategoryName,
		Description:        truncateText(det.Product.Description, 450),
		BuyPrice:           commercial.BuyPrice,
		SellPrice:          commercial.SellPrice,
		StockStatus:        commercial.StockStatus,
		SourcesCount:       commercial.SourcesCount,
		TrendDirection:     trend.TrendDirection,
		SeasonalityStatus:  trend.SeasonalityStatus,
		PeakMonth:          trend.PeakMonth,
		ValidMonthsCount:   trend.ValidMonthsCount,
		MissingMonthsCount: trend.MissingMonthsCount,
		ProviderName:       trend.ProviderName,
		GeoScope:           trend.GeoScope,
		AdjustedQoQGrowthPct: trend.AdjustedQoQGrowthPct,
		AdjustedYoYGrowthPct: trend.AdjustedYoYGrowthPct,
		TopKeywords:        make([]domainai.KeywordFact, 0, 8),
		RelatedBrands:      make([]domainai.BrandFact, 0, 5),
		MissingDataFlags:   make([]string, 0),
	}

	if commercial.BuyPrice != nil && commercial.SellPrice != nil && *commercial.BuyPrice > 0 && *commercial.SellPrice > 0 {
		m := math.Round((float64(*commercial.SellPrice-*commercial.BuyPrice)/float64(*commercial.SellPrice))*1000) / 10
		payload.ProfitMarginPct = &m
	} else {
		payload.MissingDataFlags = append(payload.MissingDataFlags, "قیمت خرید یا فروش محصول کامل ثبت نشده و حاشیه سود نامشخص است.")
	}

	if latestScore != nil {
		payload.DemandScore = latestScore.DemandScore
		payload.BusinessOpportunityScore = latestScore.BusinessOpportunityScore
		payload.DataConfidence = latestScore.DataConfidence
		payload.Competition = latestScore.Competition
		if latestScore.AvgMonthlySearches != nil {
			payload.AvgMonthlySearches = latestScore.AvgMonthlySearches
		}
		if payload.ProviderName == "" {
			payload.ProviderName = latestScore.ProviderName
			payload.GeoScope = latestScore.GeoScope
		}
	}

	if payload.AvgMonthlySearches == nil && trend.AvgMonthlySearches != nil {
		v := int64(math.Round(*trend.AvgMonthlySearches))
		payload.AvgMonthlySearches = &v
	}

	if payload.DemandScore == nil {
		payload.MissingDataFlags = append(payload.MissingDataFlags, "امتیاز تقاضا (Demand Score) به دلیل داده ناکافی هنوز صادر نشده است.")
	}
	if payload.DataConfidence < 40 {
		payload.MissingDataFlags = append(payload.MissingDataFlags, fmt.Sprintf("میزان اطمینان داده فعلی (%.0f٪) کمتر از آستانه ۴۰٪ است.", payload.DataConfidence))
	}
	if payload.ValidMonthsCount < 6 {
		payload.MissingDataFlags = append(payload.MissingDataFlags, fmt.Sprintf("تنها %d ماه داده معتبر در بازه ۲۴ ماهه ثبت شده است.", payload.ValidMonthsCount))
	}

	for i, kw := range keywords {
		if i >= 8 {
			break
		}
		payload.TopKeywords = append(payload.TopKeywords, domainai.KeywordFact{
			Term:               kw.Term,
			IntentType:         kw.IntentType,
			AvgMonthlySearches: kw.AvgMonthlySearches,
			Competition:        kw.Competition,
			DataStatus:         kw.DataStatus,
		})
	}
	if len(payload.TopKeywords) == 0 {
		payload.MissingDataFlags = append(payload.MissingDataFlags, "هیچ کلمه کلیدی فعالی برای این محصول استخراج نشده است.")
	}

	for i, br := range brands.Brands {
		if i >= 5 {
			break
		}
		payload.RelatedBrands = append(payload.RelatedBrands, domainai.BrandFact{
			BrandName:      br.BrandName,
			DemandMetric:   br.DemandMetric,
			DemandSharePct: br.DemandSharePct,
			GrowthPct:      br.GrowthPct,
			Status:         br.DataStatus,
		})
	}

	return payload, nil
}

// EstimateCost پیش‌نمایش دقیق تعداد توکن، هزینه دلاری و انطباق با سقف بودجه را پیش از اجرا محاسبه می‌کند.
func (s *AIService) EstimateCost(ctx context.Context, productIDs []int64) (domainai.CostEstimate, error) {
	cfg, err := s.aiRepo.GetSettings(ctx)
	if err != nil {
		return domainai.CostEstimate{}, err
	}

	uniqueIDs := dedupIDs(productIDs)
	usage, err := s.GetUsageSummary(ctx)
	if err != nil {
		return domainai.CostEstimate{}, err
	}

	est := domainai.CostEstimate{
		Provider:           cfg.ActiveProvider,
		ModelName:          cfg.ModelName,
		TargetProducts:     len(uniqueIDs),
		MonthlyBudgetUSD:   cfg.MonthlyBudgetUSD,
		MonthSpentUSD:      usage.MonthSpentUSD,
		RemainingBudgetUSD: usage.RemainingBudgetUSD,
		MaxRunCostUSD:      cfg.MaxRunCostUSD,
		APIKeyConfigured:   usage.APIKeyConfigured,
	}

	if len(uniqueIDs) == 0 {
		est.BlockingReason = "حداقل یک محصول برای تحلیل انتخاب کنید."
		return est, nil
	}

	// نمونه‌برداری حداکثر ۵ محصول برای محاسبه دقیق توکن پرامپت بدون فشار روی دیتابیس
	sampleCount := len(uniqueIDs)
	if sampleCount > 5 {
		sampleCount = 5
	}
	sysTokens := aiclient.EstimateTextTokens(aiclient.SystemPrompt)
	samplePromptTotal := 0
	validSamples := 0
	for i := 0; i < sampleCount; i++ {
		payload, pErr := s.BuildProductContext(ctx, uniqueIDs[i])
		if pErr != nil {
			continue
		}
		userPrompt, _, bErr := aiclient.BuildProductUserPrompt(payload)
		if bErr != nil {
			continue
		}
		samplePromptTotal += sysTokens + aiclient.EstimateTextTokens(userPrompt)
		validSamples++
	}

	avgPromptTokens := sysTokens + 450
	if validSamples > 0 {
		avgPromptTokens = int(math.Ceil(float64(samplePromptTotal) / float64(validSamples)))
	}

	perProductOut := cfg.MaxOutputTokens
	if perProductOut > 650 {
		perProductOut = 650
	}

	est.EstimatedPromptTokens = avgPromptTokens * len(uniqueIDs)
	est.EstimatedOutputTokens = perProductOut * len(uniqueIDs)
	est.EstimatedTotalTokens = est.EstimatedPromptTokens + est.EstimatedOutputTokens

	inPrice, outPrice := aiclient.ResolveEffectivePrices(cfg)
	est.EstimatedCostUSD = aiclient.CalculateCostUSD(est.EstimatedPromptTokens, est.EstimatedOutputTokens, inPrice, outPrice)

	budgetOK := true
	if cfg.MaxRunCostUSD > 0 && est.EstimatedCostUSD > cfg.MaxRunCostUSD {
		budgetOK = false
	}
	if cfg.MonthlyBudgetUSD > 0 && usage.MonthSpentUSD+est.EstimatedCostUSD > cfg.MonthlyBudgetUSD {
		budgetOK = false
	}
	est.WithinBudget = budgetOK

	switch {
	case !cfg.Enabled:
		est.BlockingReason = "ماژول هوش مصنوعی غیرفعال است؛ ابتدا آن را در بخش تنظیمات AI فعال کنید."
	case cfg.ActiveProvider == domainai.ProviderOpenAICompatible && strings.TrimSpace(cfg.CustomBaseURL) == "":
		est.BlockingReason = "برای حالت OpenAI-Compatible وارد کردن آدرس سرور (Base URL) الزامی است."
	case !usage.APIKeyConfigured:
		est.BlockingReason = "کلید API ارائه‌دهنده فعال هنوز در مخزن امن سیستم‌عامل ثبت نشده است."
	case cfg.MaxRunCostUSD > 0 && est.EstimatedCostUSD > cfg.MaxRunCostUSD:
		est.BlockingReason = fmt.Sprintf("هزینه برآوردی ($%.4f) از سقف مجاز هر اجرا ($%.2f) بیشتر است.", est.EstimatedCostUSD, cfg.MaxRunCostUSD)
	case cfg.MonthlyBudgetUSD > 0 && usage.MonthSpentUSD+est.EstimatedCostUSD > cfg.MonthlyBudgetUSD:
		est.BlockingReason = fmt.Sprintf("هزینه برآوردی ($%.4f) از باقی‌مانده بودجه ماهانه ($%.4f) بیشتر است.", est.EstimatedCostUSD, usage.RemainingBudgetUSD)
	}

	return est, nil
}

// AnalyzeProduct تحلیل هوش مصنوعی یک محصول را با کنترل کامل بودجه اجرا کرده و به‌صورت Append-Only ذخیره می‌کند.
func (s *AIService) AnalyzeProduct(ctx context.Context, productID int64) (domainai.AnalysisRecord, error) {
	est, err := s.EstimateCost(ctx, []int64{productID})
	if err != nil {
		return domainai.AnalysisRecord{}, err
	}
	if est.BlockingReason != "" {
		return domainai.AnalysisRecord{}, fmt.Errorf("%s", est.BlockingReason)
	}

	cfg, err := s.aiRepo.GetSettings(ctx)
	if err != nil {
		return domainai.AnalysisRecord{}, err
	}
	apiKey := s.resolveAPIKey(cfg.ActiveProvider)
	inPrice, outPrice := aiclient.ResolveEffectivePrices(cfg)

	return s.analyzeSingleInternal(ctx, productID, "", cfg, apiKey, inPrice, outPrice)
}

// AnalyzeProductsBatch تحلیل گروهی هوش مصنوعی را با پایش لحظه‌ای بودجه و قابلیت رد کردن محصولات تحلیل‌شده اجرا می‌کند.
func (s *AIService) AnalyzeProductsBatch(ctx context.Context, req domainai.BatchAnalysisRequest) (domainai.BatchAnalysisResult, error) {
	started := time.Now()
	batchID := fmt.Sprintf("ai-batch-%d", started.UnixNano())

	uniqueIDs := dedupIDs(req.ProductIDs)
	if len(uniqueIDs) == 0 {
		return domainai.BatchAnalysisResult{}, fmt.Errorf("حداقل یک محصول برای تحلیل گروهی انتخاب کنید")
	}

	maxLimit := req.MaxProductsLimit
	if maxLimit <= 0 || maxLimit > 100 {
		maxLimit = 25
	}
	if len(uniqueIDs) > maxLimit {
		uniqueIDs = uniqueIDs[:maxLimit]
	}

	cfg, err := s.aiRepo.GetSettings(ctx)
	if err != nil {
		return domainai.BatchAnalysisResult{}, err
	}
	if !cfg.Enabled {
		return domainai.BatchAnalysisResult{}, fmt.Errorf("ماژول هوش مصنوعی غیرفعال است؛ ابتدا آن را فعال کنید")
	}
	if cfg.ActiveProvider == domainai.ProviderOpenAICompatible && strings.TrimSpace(cfg.CustomBaseURL) == "" {
		return domainai.BatchAnalysisResult{}, fmt.Errorf("آدرس Base URL برای حالت OpenAI-Compatible تنظیم نشده است")
	}
	apiKey := s.resolveAPIKey(cfg.ActiveProvider)
	if apiKey == "" {
		return domainai.BatchAnalysisResult{}, fmt.Errorf("کلید API ارائه‌دهنده %s در مخزن امن ثبت نشده است", cfg.ActiveProvider)
	}

	usage, err := s.GetUsageSummary(ctx)
	if err != nil {
		return domainai.BatchAnalysisResult{}, err
	}
	inPrice, outPrice := aiclient.ResolveEffectivePrices(cfg)

	out := domainai.BatchAnalysisResult{
		BatchID:        batchID,
		RequestedCount: len(uniqueIDs),
		Results:        make([]domainai.AnalysisRecord, 0, len(uniqueIDs)),
	}

	monthSpent := usage.MonthSpentUSD
	batchSpent := 0.0

	for _, pid := range uniqueIDs {
		if ctx.Err() != nil {
			out.StopReason = "عملیات توسط کاربر یا سیستم متوقف شد."
			break
		}

		if req.SkipIfAnalyzed {
			latest, _ := s.aiRepo.GetLatestAnalysis(ctx, pid)
			if latest != nil && latest.Status == "completed" {
				out.SkippedCount++
				continue
			}
		}

		// کنترل لحظه‌ای بودجه پیش از هر محصول (برای جلوگیری از عبور از سقف بودجه در میانه دسته)
		if cfg.MonthlyBudgetUSD > 0 && monthSpent >= cfg.MonthlyBudgetUSD {
			out.StoppedByBudget = true
			out.StopReason = fmt.Sprintf("سقف بودجه ماهانه ($%.2f) تکمیل شد و ادامه دسته متوقف گردید.", cfg.MonthlyBudgetUSD)
			break
		}
		if cfg.MaxRunCostUSD > 0 && batchSpent >= cfg.MaxRunCostUSD {
			out.StoppedByBudget = true
			out.StopReason = fmt.Sprintf("سقف هزینه این اجرا ($%.2f) تکمیل شد و ادامه دسته متوقف گردید.", cfg.MaxRunCostUSD)
			break
		}

		rec, runErr := s.analyzeSingleInternal(ctx, pid, batchID, cfg, apiKey, inPrice, outPrice)
		out.TotalTokens += rec.TotalTokens
		out.TotalCostUSD = round6(out.TotalCostUSD + rec.EstimatedCostUSD)
		monthSpent = round6(monthSpent + rec.EstimatedCostUSD)
		batchSpent = round6(batchSpent + rec.EstimatedCostUSD)

		if runErr != nil {
			out.FailedCount++
		} else {
			out.CompletedCount++
		}
		if rec.ID > 0 {
			out.Results = append(out.Results, rec)
		}
	}

	out.DurationMs = time.Since(started).Milliseconds()

	if s.log != nil {
		s.log.Info(ctx, "ai_intelligence", fmt.Sprintf("تحلیل گروهی AI پایان یافت (%d موفق، %d ردشده، %d ناموفق | هزینه: $%.5f).", out.CompletedCount, out.SkippedCount, out.FailedCount, out.TotalCostUSD), map[string]any{
			"batchId":         batchID,
			"completedCount":  out.CompletedCount,
			"skippedCount":    out.SkippedCount,
			"failedCount":     out.FailedCount,
			"stoppedByBudget": out.StoppedByBudget,
			"totalCostUsd":    out.TotalCostUSD,
		})
	}

	return out, nil
}

// GetBatchAnalysisProgress وضعیت زنده و ماندگار تحلیل گروهی پس‌زمینه AI را برمی‌گرداند.
func (s *AIService) GetBatchAnalysisProgress() domainai.BatchAnalysisProgress {
	s.batchMu.Lock()
	defer s.batchMu.Unlock()
	p := s.batchProgress
	if p.Status == "" {
		p.Status = "idle"
	}
	if len(p.RemainingIDs) > 0 {
		rem := make([]int64, len(p.RemainingIDs))
		copy(rem, p.RemainingIDs)
		p.RemainingIDs = rem
	} else {
		p.RemainingIDs = []int64{}
	}
	return p
}

// CancelBatchAnalysis عملیات پس‌زمینه تحلیل هوشمند AI را به‌صورت ایمن متوقف می‌کند (نتایج قبلی ذخیره می‌مانند).
func (s *AIService) CancelBatchAnalysis() bool {
	s.batchMu.Lock()
	cancel := s.batchCancel
	running := s.batchProgress.Running
	s.batchMu.Unlock()
	if running && cancel != nil {
		cancel()
		return true
	}
	return false
}

// StartBatchAnalysis تحلیل گروهی محصولات انتخاب‌شده را به‌صورت پس‌زمینه و تکه‌بندی‌شده (مثلاً ۱۰ تا ۱۰ تا) با لاگ زنده اجرا می‌کند.
func (s *AIService) StartBatchAnalysis(ctx context.Context, req domainai.StartBatchAnalysisRequest) (domainai.BatchAnalysisProgress, error) {
	uniqueIDs := dedupIDs(req.ProductIDs)
	if len(uniqueIDs) == 0 {
		return domainai.BatchAnalysisProgress{}, fmt.Errorf("حداقل یک محصول برای تحلیل انتخاب کنید")
	}

	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = 10
	}
	if chunkSize > 100 {
		chunkSize = 100
	}

	cfg, err := s.aiRepo.GetSettings(ctx)
	if err != nil {
		return domainai.BatchAnalysisProgress{}, err
	}
	if !cfg.Enabled {
		return domainai.BatchAnalysisProgress{}, fmt.Errorf("ماژول هوش مصنوعی غیرفعال است؛ ابتدا آن را در بخش تنظیمات فعال کنید")
	}
	if cfg.ActiveProvider == domainai.ProviderOpenAICompatible && strings.TrimSpace(cfg.CustomBaseURL) == "" {
		return domainai.BatchAnalysisProgress{}, fmt.Errorf("آدرس Base URL برای حالت OpenAI-Compatible تنظیم نشده است")
	}
	apiKey := s.resolveAPIKey(cfg.ActiveProvider)
	if apiKey == "" {
		return domainai.BatchAnalysisProgress{}, fmt.Errorf("کلید API ارائه‌دهنده %s در مخزن امن ثبت نشده است", cfg.ActiveProvider)
	}

	usage, err := s.GetUsageSummary(ctx)
	if err != nil {
		return domainai.BatchAnalysisProgress{}, err
	}

	s.batchMu.Lock()
	if s.batchProgress.Running {
		cur := s.batchProgress
		s.batchMu.Unlock()
		return cur, fmt.Errorf("یک عملیات تحلیل گروهی هوش مصنوعی هم‌اکنون در حال اجرا است")
	}

	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	batchID := fmt.Sprintf("ai-bg-%d", time.Now().UnixNano())
	totalChunks := int(math.Ceil(float64(len(uniqueIDs)) / float64(chunkSize)))
	if totalChunks < 1 {
		totalChunks = 1
	}

	remCopy := make([]int64, len(uniqueIDs))
	copy(remCopy, uniqueIDs)

	bgCtx, cancel := context.WithCancel(context.Background())
	s.batchCancel = cancel
	s.batchProgress = domainai.BatchAnalysisProgress{
		Running:       true,
		Status:        "running",
		BatchID:       batchID,
		ChunkSize:     chunkSize,
		TotalProducts: len(uniqueIDs),
		TotalChunks:   totalChunks,
		CurrentChunk:  1,
		RemainingIDs:  remCopy,
		StartedAt:     nowStr,
		UpdatedAt:     nowStr,
	}
	initial := s.batchProgress
	s.batchMu.Unlock()

	if s.log != nil {
		s.log.Info(bgCtx, "ai_intelligence", fmt.Sprintf("شروع تحلیل هوشمند گروهی پس‌زمینه برای %d محصول در %d دسته %dتایی (مدل: %s).", len(uniqueIDs), totalChunks, chunkSize, cfg.ModelName), map[string]any{
			"batchId":       batchID,
			"totalProducts": len(uniqueIDs),
			"chunkSize":     chunkSize,
			"totalChunks":   totalChunks,
		})
	}

	inPrice, outPrice := aiclient.ResolveEffectivePrices(cfg)

	go func() {
		defer cancel()
		monthSpent := usage.MonthSpentUSD
		batchSpent := 0.0

		for idx, pid := range uniqueIDs {
			chunkIdx := (idx / chunkSize) + 1
			isChunkStart := idx%chunkSize == 0

			if bgCtx.Err() != nil {
				s.batchMu.Lock()
				s.batchProgress.Running = false
				s.batchProgress.Status = "paused"
				s.batchProgress.StopReason = "عملیات توسط کاربر متوقف شد؛ می‌توانید ادامه محصولات باقی‌مانده را ازسر بگیرید."
				s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
				s.batchCancel = nil
				s.batchMu.Unlock()
				if s.log != nil {
					s.log.Warn(context.Background(), "ai_intelligence", fmt.Sprintf("تحلیل هوشمند گروهی متوقف شد (%d از %d انجام شده).", idx, len(uniqueIDs)), map[string]any{"batchId": batchID})
				}
				return
			}

			if isChunkStart && s.log != nil {
				chunkEnd := idx + chunkSize
				if chunkEnd > len(uniqueIDs) {
					chunkEnd = len(uniqueIDs)
				}
				s.log.Info(bgCtx, "ai_intelligence", fmt.Sprintf("شروع دسته %d از %d (محصولات %d تا %d از %d)...", chunkIdx, totalChunks, idx+1, chunkEnd, len(uniqueIDs)), map[string]any{
					"batchId":      batchID,
					"currentChunk": chunkIdx,
					"totalChunks":  totalChunks,
				})
			}

			if req.SkipIfAnalyzed {
				latest, _ := s.aiRepo.GetLatestAnalysis(bgCtx, pid)
				if latest != nil && latest.Status == "completed" {
					s.batchMu.Lock()
					s.batchProgress.CurrentChunk = chunkIdx
					s.batchProgress.ProcessedProducts++
					s.batchProgress.SkippedCount++
					s.batchProgress.RemainingIDs = append([]int64(nil), uniqueIDs[idx+1:]...)
					s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
					s.batchMu.Unlock()
					continue
				}
			}

			if cfg.MonthlyBudgetUSD > 0 && monthSpent >= cfg.MonthlyBudgetUSD {
				reason := fmt.Sprintf("سقف بودجه ماهانه ($%.2f) تکمیل شد و ادامه تحلیل متوقف گردید.", cfg.MonthlyBudgetUSD)
				s.finishBatchWithStop(batchID, "paused", true, reason)
				return
			}
			if cfg.MaxRunCostUSD > 0 && batchSpent >= cfg.MaxRunCostUSD {
				reason := fmt.Sprintf("سقف هزینه این اجرا ($%.2f) تکمیل شد و ادامه تحلیل متوقف گردید.", cfg.MaxRunCostUSD)
				s.finishBatchWithStop(batchID, "paused", true, reason)
				return
			}

			prodName := fmt.Sprintf("#%d", pid)
			if det, dErr := s.productRepo.GetByID(bgCtx, pid); dErr == nil && det != nil {
				prodName = det.Product.Name
			}
			s.batchMu.Lock()
			s.batchProgress.CurrentChunk = chunkIdx
			s.batchProgress.CurrentProductName = prodName
			s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
			s.batchMu.Unlock()

			rec, runErr := s.analyzeSingleInternal(bgCtx, pid, batchID, cfg, apiKey, inPrice, outPrice)

			if bgCtx.Err() != nil {
				s.batchMu.Lock()
				s.batchProgress.Running = false
				s.batchProgress.Status = "paused"
				s.batchProgress.StopReason = "عملیات توسط کاربر متوقف شد؛ می‌توانید ادامه محصولات باقی‌مانده را ازسر بگیرید."
				s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
				s.batchCancel = nil
				s.batchMu.Unlock()
				return
			}

			monthSpent = round6(monthSpent + rec.EstimatedCostUSD)
			batchSpent = round6(batchSpent + rec.EstimatedCostUSD)

			s.batchMu.Lock()
			s.batchProgress.CurrentChunk = chunkIdx
			s.batchProgress.ProcessedProducts++
			s.batchProgress.TotalTokens += rec.TotalTokens
			s.batchProgress.TotalCostUSD = round6(s.batchProgress.TotalCostUSD + rec.EstimatedCostUSD)
			if runErr != nil {
				s.batchProgress.FailedCount++
				s.batchProgress.ErrorMessage = runErr.Error()
			} else {
				s.batchProgress.CompletedCount++
			}
			s.batchProgress.RemainingIDs = append([]int64(nil), uniqueIDs[idx+1:]...)
			s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
			s.batchMu.Unlock()

			if s.log != nil {
				if runErr != nil {
					s.log.Warn(bgCtx, "ai_intelligence", fmt.Sprintf("خطا در تحلیل محصول «%s»: %v", prodName, runErr), map[string]any{"productId": pid, "batchId": batchID})
				} else {
					s.log.Info(bgCtx, "ai_intelligence", fmt.Sprintf("تحلیل AI محصول «%s» ذخیره شد (حکم: %s | توکن: %d).", prodName, rec.MarketVerdict, rec.TotalTokens), map[string]any{"productId": pid, "batchId": batchID})
				}
			}
		}

		s.batchMu.Lock()
		s.batchProgress.Running = false
		s.batchProgress.Status = "completed"
		s.batchProgress.CurrentProductName = ""
		s.batchProgress.RemainingIDs = []int64{}
		s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
		doneSnapshot := s.batchProgress
		s.batchCancel = nil
		s.batchMu.Unlock()

		if s.log != nil {
			s.log.Info(context.Background(), "ai_intelligence", fmt.Sprintf("تحلیل هوشمند گروهی پایان یافت (%d موفق، %d ردشده، %d ناموفق | هزینه کل: $%.5f).", doneSnapshot.CompletedCount, doneSnapshot.SkippedCount, doneSnapshot.FailedCount, doneSnapshot.TotalCostUSD), map[string]any{
				"batchId":        batchID,
				"completedCount": doneSnapshot.CompletedCount,
				"skippedCount":   doneSnapshot.SkippedCount,
				"failedCount":    doneSnapshot.FailedCount,
				"totalCostUsd":   doneSnapshot.TotalCostUSD,
			})
		}
	}()

	return initial, nil
}

func (s *AIService) finishBatchWithStop(batchID string, status string, byBudget bool, reason string) {
	s.batchMu.Lock()
	s.batchProgress.Running = false
	s.batchProgress.Status = status
	s.batchProgress.StoppedByBudget = byBudget
	s.batchProgress.StopReason = reason
	s.batchProgress.UpdatedAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	s.batchCancel = nil
	s.batchMu.Unlock()
	if s.log != nil {
		s.log.Warn(context.Background(), "ai_intelligence", reason, map[string]any{"batchId": batchID, "stoppedByBudget": byBudget})
	}
}

func (s *AIService) analyzeSingleInternal(
	ctx context.Context,
	productID int64,
	batchID string,
	cfg domainai.Settings,
	apiKey string,
	inPrice float64,
	outPrice float64,
) (domainai.AnalysisRecord, error) {
	started := time.Now()
	payload, err := s.BuildProductContext(ctx, productID)
	if err != nil {
		return domainai.AnalysisRecord{}, err
	}

	userPrompt, snapshotJSON, err := aiclient.BuildProductUserPrompt(payload)
	if err != nil {
		return domainai.AnalysisRecord{}, err
	}

	s.mu.RLock()
	client := s.client
	s.mu.RUnlock()

	compRes, callErr := client.Complete(ctx, aiclient.CompletionRequest{
		Provider:        cfg.ActiveProvider,
		ModelName:       cfg.ModelName,
		APIKey:          apiKey,
		CustomBaseURL:   cfg.CustomBaseURL,
		SystemPrompt:    aiclient.SystemPrompt,
		UserPrompt:      userPrompt,
		Temperature:     cfg.Temperature,
		MaxOutputTokens: cfg.MaxOutputTokens,
		Timeout:         time.Duration(cfg.TimeoutSec) * time.Second,
	})

	costUSD := aiclient.CalculateCostUSD(compRes.PromptTokens, compRes.CompletionTokens, inPrice, outPrice)
	pidCopy := productID

	if callErr != nil {
		safeErrMsg := strings.ReplaceAll(callErr.Error(), apiKey, "[REDACTED]")
		failedRec, _ := s.aiRepo.SaveAnalysis(ctx, domainai.AnalysisRecord{
			ProductID:           productID,
			ProductName:         payload.ProductName,
			Provider:            cfg.ActiveProvider,
			ModelName:           cfg.ModelName,
			PromptVersion:       domainai.PromptVersionV1,
			DataConfidenceAtRun: payload.DataConfidence,
			InputSnapshotJSON:   snapshotJSON,
			Status:              "failed",
			MarketVerdict:       domainai.VerdictInsufficientData,
			DurationMs:          time.Since(started).Milliseconds(),
			ErrorMessage:        safeErrMsg,
		})
		_ = s.aiRepo.RecordUsage(ctx, domainai.UsageLedgerEntry{
			ProductID: &pidCopy,
			BatchID:   batchID,
			Provider:  cfg.ActiveProvider,
			ModelName: cfg.ModelName,
			Status:    "failed",
		})
		if s.log != nil {
			s.log.Error(ctx, "ai_intelligence", "AI_CALL_FAILED", safeErrMsg, map[string]any{
				"productId": productID,
				"provider":  cfg.ActiveProvider,
				"model":     cfg.ModelName,
			})
		}
		return failedRec, fmt.Errorf("%s", safeErrMsg)
	}

	parsed, parseErr := aiclient.ParseStructuredResponse(compRes.RawText, payload)
	if parseErr != nil {
		safeErrMsg := strings.ReplaceAll(parseErr.Error(), apiKey, "[REDACTED]")
		failedRec, _ := s.aiRepo.SaveAnalysis(ctx, domainai.AnalysisRecord{
			ProductID:           productID,
			ProductName:         payload.ProductName,
			Provider:            cfg.ActiveProvider,
			ModelName:           cfg.ModelName,
			PromptVersion:       domainai.PromptVersionV1,
			DataConfidenceAtRun: payload.DataConfidence,
			InputSnapshotJSON:   snapshotJSON,
			Status:              "failed",
			MarketVerdict:       domainai.VerdictInsufficientData,
			PromptTokens:        compRes.PromptTokens,
			CompletionTokens:    compRes.CompletionTokens,
			TotalTokens:         compRes.TotalTokens,
			EstimatedCostUSD:    costUSD,
			DurationMs:          compRes.DurationMs,
			ErrorMessage:        safeErrMsg,
		})
		_ = s.aiRepo.RecordUsage(ctx, domainai.UsageLedgerEntry{
			ProductID:        &pidCopy,
			BatchID:          batchID,
			Provider:         cfg.ActiveProvider,
			ModelName:        cfg.ModelName,
			PromptTokens:     compRes.PromptTokens,
			CompletionTokens: compRes.CompletionTokens,
			TotalTokens:      compRes.TotalTokens,
			EstimatedCostUSD: costUSD,
			Status:           "failed",
		})
		return failedRec, parseErr
	}

	saved, saveErr := s.aiRepo.SaveAnalysis(ctx, domainai.AnalysisRecord{
		ProductID:           productID,
		ProductName:         payload.ProductName,
		Provider:            cfg.ActiveProvider,
		ModelName:           cfg.ModelName,
		PromptVersion:       domainai.PromptVersionV1,
		DataConfidenceAtRun: payload.DataConfidence,
		InputSnapshotJSON:   snapshotJSON,
		Status:              "completed",
		MarketVerdict:       parsed.MarketVerdict,
		ExecutiveSummary:    parsed.ExecutiveSummary,
		TargetBuyers:        parsed.TargetBuyers,
		Strengths:           parsed.Strengths,
		Risks:               parsed.Risks,
		RecommendedActions:  parsed.RecommendedActions,
		MissingDataNotes:    parsed.MissingDataNotes,
		PromptTokens:        compRes.PromptTokens,
		CompletionTokens:    compRes.CompletionTokens,
		TotalTokens:         compRes.TotalTokens,
		EstimatedCostUSD:    costUSD,
		DurationMs:          compRes.DurationMs,
	})
	if saveErr != nil {
		return domainai.AnalysisRecord{}, saveErr
	}

	_ = s.aiRepo.RecordUsage(ctx, domainai.UsageLedgerEntry{
		ProductID:        &pidCopy,
		BatchID:          batchID,
		Provider:         cfg.ActiveProvider,
		ModelName:        cfg.ModelName,
		PromptTokens:     compRes.PromptTokens,
		CompletionTokens: compRes.CompletionTokens,
		TotalTokens:      compRes.TotalTokens,
		EstimatedCostUSD: costUSD,
		Status:           "success",
	})

	if s.log != nil {
		s.log.Info(ctx, "ai_intelligence", fmt.Sprintf("تحلیل هوشمند محصول #%d با %s/%s ثبت شد (حکم: %s، توکن: %d، هزینه: $%.5f).", productID, cfg.ActiveProvider, cfg.ModelName, saved.MarketVerdict, saved.TotalTokens, saved.EstimatedCostUSD), map[string]any{
			"productId":     productID,
			"provider":      cfg.ActiveProvider,
			"model":         cfg.ModelName,
			"marketVerdict": saved.MarketVerdict,
			"totalTokens":   saved.TotalTokens,
			"costUsd":       saved.EstimatedCostUSD,
		})
	}

	return saved, nil
}

func (s *AIService) GetLatestAnalysis(ctx context.Context, productID int64) (*domainai.AnalysisRecord, error) {
	return s.aiRepo.GetLatestAnalysis(ctx, productID)
}

func (s *AIService) ListProductAnalyses(ctx context.Context, productID int64, limit int) ([]domainai.AnalysisRecord, error) {
	return s.aiRepo.ListProductAnalyses(ctx, productID, limit)
}

func (s *AIService) ListRecentAnalyses(ctx context.Context, limit int) ([]domainai.AnalysisRecord, error) {
	return s.aiRepo.ListRecentAnalyses(ctx, limit)
}

func (s *AIService) resolveAPIKey(provider string) string {
	s.mu.RLock()
	store := s.secretStore
	s.mu.RUnlock()
	if store == nil {
		return ""
	}

	tryKeys := func(keys ...string) string {
		for _, k := range keys {
			if val, err := store.Get(k); err == nil && strings.TrimSpace(val) != "" {
				return strings.TrimSpace(val)
			}
		}
		return ""
	}

	switch strings.ToLower(strings.TrimSpace(provider)) {
	case domainai.ProviderOpenAI:
		return tryKeys(security.KeyOpenAIAPIKey)
	case domainai.ProviderGemini:
		return tryKeys("gemini_api_key", "google_gemini_api_key")
	case domainai.ProviderOpenAICompatible:
		return tryKeys("openai_compatible_api_key", "custom_ai_api_key", security.KeyOpenAIAPIKey)
	default:
		return ""
	}
}

func dedupIDs(in []int64) []int64 {
	seen := make(map[int64]struct{}, len(in))
	out := make([]int64, 0, len(in))
	for _, id := range in {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func truncateText(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes]) + "..."
}

func round6(v float64) float64 {
	return math.Round(v*1_000_000.0) / 1_000_000.0
}