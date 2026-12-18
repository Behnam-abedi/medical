package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/engine/category_seo"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/netproxy"
	"medmarket-intelligence/internal/providers"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/utils/textutil"
)

// ProviderRateGuard قرارداد سبک Rate Limiter / Circuit Breaker بدون ایجاد وابستگی چرخه‌ای به پکیج jobs.
type ProviderRateGuard interface {
	Acquire(ctx context.Context, providerID string) error
	RecordSuccess(providerID string)
	RecordError(providerID string, err error)
}

// CategorySEOService سرویس کامل تحلیل سئو، کلاسترینگ، SERP، تطبیق URLهای فروشگاه و بریف محتوا برای دسته‌بندی‌ها.
type CategorySEOService struct {
	repo             analytics.CategorySEORepository
	categoryRepo     product.CategoryRepository
	historyRepo      analytics.HistoryRepository
	providerRegistry *providers.Registry
	providerGuard    ProviderRateGuard
	secrets          security.SecretStore
	proxyMgr         *netproxy.Manager
	aiSvc            *AIService
	log              *logger.Logger
}

// NewCategorySEOService نمونه جدید سرویس تحلیل سئوی دسته‌بندی را می‌سازد.
func NewCategorySEOService(
	repo analytics.CategorySEORepository,
	categoryRepo product.CategoryRepository,
	secrets security.SecretStore,
	proxyMgr *netproxy.Manager,
	aiSvc *AIService,
	log *logger.Logger,
) *CategorySEOService {
	return &CategorySEOService{
		repo:         repo,
		categoryRepo: categoryRepo,
		secrets:      secrets,
		proxyMgr:     proxyMgr,
		aiSvc:        aiSvc,
		log:          log,
	}
}

func (s *CategorySEOService) SetSecretStore(store security.SecretStore) {
	if store != nil {
		s.secrets = store
	}
}

// SetMarketDataPipeline رجیستری منابع داده (Google Ads)، مخزن تاریخچه مشترک و Rate Limiter را متصل می‌کند.
func (s *CategorySEOService) SetMarketDataPipeline(
	registry *providers.Registry,
	historyRepo analytics.HistoryRepository,
	guard ProviderRateGuard,
) {
	s.providerRegistry = registry
	s.historyRepo = historyRepo
	s.providerGuard = guard
}

func (s *CategorySEOService) SetProviderRegistry(registry *providers.Registry) {
	if registry != nil {
		s.providerRegistry = registry
	}
}

func defaultFetchOptions() analytics.CategorySEOFetchOptions {
	return analytics.CategorySEOFetchOptions{
		FetchFromGoogleAds: true,
		GeoScope:           "Global-All",
		CacheTTLHours:      168,
	}
}

// GetCategorySEOWeights وزن‌های مستقل امتیازدهی سئوی دسته‌بندی را می‌خواند.
func (s *CategorySEOService) GetCategorySEOWeights(ctx context.Context) (analytics.CategorySEOWeightsConfig, error) {
	return s.repo.GetCategorySEOWeights(ctx)
}

// SaveCategorySEOWeights وزن‌های مستقل سئوی دسته‌بندی را ذخیره می‌کند.
func (s *CategorySEOService) SaveCategorySEOWeights(ctx context.Context, cfg analytics.CategorySEOWeightsConfig) error {
	return s.repo.SaveCategorySEOWeights(ctx, cfg)
}

// SyncAndAnalyzeCategory کلیدواژه‌های دسته را همگام کرده، در صورت فعال بودن Google Ads متریک‌های کمبود را دریافت و تحلیل سئو را ذخیره می‌کند.
func (s *CategorySEOService) SyncAndAnalyzeCategory(ctx context.Context, categoryID int64) (analytics.CategorySEOAnalysisResult, error) {
	return s.SyncAndAnalyzeCategoryWithOptions(ctx, categoryID, defaultFetchOptions())
}

// SyncAndAnalyzeCategoryWithOptions تحلیل سئوی یک دسته‌بندی را با تنظیمات دلخواه دریافت از Google Ads اجرا می‌کند.
func (s *CategorySEOService) SyncAndAnalyzeCategoryWithOptions(
	ctx context.Context,
	categoryID int64,
	opts analytics.CategorySEOFetchOptions,
) (analytics.CategorySEOAnalysisResult, error) {
	if categoryID <= 0 {
		return analytics.CategorySEOAnalysisResult{}, fmt.Errorf("شناسه دسته‌بندی نامعتبر است")
	}

	if err := s.syncCategoryKeywordsOnly(ctx, categoryID); err != nil {
		return analytics.CategorySEOAnalysisResult{}, err
	}

	if opts.FetchFromGoogleAds {
		kws, err := s.repo.ListCategoryKeywordsWithMetrics(ctx, categoryID)
		if err == nil && len(kws) > 0 {
			_, _, _, _ = s.fetchGoogleAdsForKeywords(ctx, kws, opts, fmt.Sprintf("تحلیل سئوی دسته‌بندی #%d", categoryID))
		}
	}

	weights, _ := s.repo.GetCategorySEOWeights(ctx)
	storeURLs, _, _ := s.repo.ListStoreSiteURLs(ctx, 20000)
	return s.computeAndSaveCategorySEO(ctx, categoryID, &weights, storeURLs)
}

func (s *CategorySEOService) syncCategoryKeywordsOnly(ctx context.Context, categoryID int64) error {
	catName, _, childNames, _, err := s.repo.GetCategoryMeta(ctx, categoryID)
	if err != nil {
		return err
	}

	// ۱. استخراج کلیدواژه‌های پایه از نام دسته و زیردسته‌ها
	seeds := category_seo.BuildCategorySeedKeywords(catName, childNames)
	if _, err := s.repo.UpsertCategoryKeywords(ctx, categoryID, seeds, "secondary", "extracted"); err != nil {
		return err
	}

	// ۲. تجمیع کلیدواژه‌های محصولات فعال متصل به این دسته‌بندی (در جدول مشترک keywords)
	prodKws, err := s.repo.ListCategoryProductKeywords(ctx, categoryID, 120)
	if err == nil && len(prodKws) > 0 {
		rollup := make([]analytics.ExtractedKeyword, 0, len(prodKws))
		for _, pk := range prodKws {
			rollup = append(rollup, analytics.ExtractedKeyword{
				Term:           pk.Term,
				NormalizedTerm: pk.NormalizedTerm,
				Language:       pk.Language,
				KeywordType:    pk.KeywordType,
				IntentType:     pk.IntentType,
				IsBrandKeyword: pk.IsBrandKeyword,
				SourceType:     "extracted",
			})
		}
		_, _ = s.repo.UpsertCategoryKeywords(ctx, categoryID, rollup, "secondary", "product_rollup")
	}
	return nil
}

func (s *CategorySEOService) computeAndSaveCategorySEO(
	ctx context.Context,
	categoryID int64,
	weights *analytics.CategorySEOWeightsConfig,
	storeURLs []analytics.StoreSiteURLRecord,
) (analytics.CategorySEOAnalysisResult, error) {
	catName, parentName, childNames, prodCount, err := s.repo.GetCategoryMeta(ctx, categoryID)
	if err != nil {
		return analytics.CategorySEOAnalysisResult{}, err
	}

	allKws, err := s.repo.ListCategoryKeywordsWithMetrics(ctx, categoryID)
	if err != nil {
		return analytics.CategorySEOAnalysisResult{}, err
	}
	monthlyTrend, _ := s.repo.LoadCategoryMonthlyTrend(ctx, categoryID)

	normTerms := make([]string, 0, len(allKws))
	for _, k := range allKws {
		if !k.IsExcluded {
			normTerms = append(normTerms, k.NormalizedTerm)
		}
	}
	serpRecords, _ := s.repo.ListSERPResultsForTerms(ctx, normTerms)

	result := category_seo.Analyze(category_seo.AnalyzerInput{
		CategoryID:          categoryID,
		CategoryName:        catName,
		ParentName:          parentName,
		ChildNames:          childNames,
		ActiveProductsCount: prodCount,
		Keywords:            allKws,
		MonthlyTrend:        monthlyTrend,
		SERPResults:         serpRecords,
		StoreURLs:           storeURLs,
		Weights:             weights,
	})

	if saveErr := s.repo.SaveSEOSnapshot(ctx, result); saveErr != nil {
		return result, fmt.Errorf("تحلیل انجام شد اما ذخیره اسنپ‌شات با خطا مواجه شد: %w", saveErr)
	}

	if s.log != nil {
		s.log.Info(ctx, "category_seo", result.SummaryText, map[string]any{
			"categoryId":   categoryID,
			"categoryName": catName,
			"seoScore":     result.SEOScore,
			"dataLevel":    result.DataLevel,
			"clusters":     len(result.Clusters),
			"hasSerpData":  result.HasSERPData,
		})
	}
	return result, nil
}

// AnalyzeAllCategories کلیدواژه‌های تمام دسته‌بندی‌های فعال را همگام کرده، متریک‌های بدون داده را یکجا از Google Ads می‌گیرد و جدول اولویت‌بندی و پیشنهاد ادغام را می‌سازد.
func (s *CategorySEOService) AnalyzeAllCategories(
	ctx context.Context,
	opts analytics.CategorySEOFetchOptions,
) (analytics.AllCategoriesSEOResult, error) {
	if s.categoryRepo == nil {
		return analytics.AllCategoriesSEOResult{}, fmt.Errorf("مخزن دسته‌بندی‌ها مقداردهی نشده است")
	}

	cats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return analytics.AllCategoriesSEOResult{}, err
	}

	activeCats := make([]product.CategoryWithCount, 0, len(cats))
	metaByID := make(map[int64]category_seo.CategoryMetaForRanking, len(cats))
	for _, c := range cats {
		if c.Status == "inactive" {
			continue
		}
		activeCats = append(activeCats, c)
		metaByID[c.ID] = category_seo.CategoryMetaForRanking{
			ParentID:   c.ParentID,
			ParentName: c.ParentName,
			Status:     c.Status,
		}
	}

	if len(activeCats) == 0 {
		return analytics.AllCategoriesSEOResult{
			SummaryText: "هیچ دسته‌بندی فعالی برای تحلیل یافت نشد.",
			Items:       []analytics.CategorySEORankingItem{},
			AnalyzedAt:  time.Now().UTC().Format(time.RFC3339),
		}, nil
	}

	// ۱. همگام‌سازی کلیدواژه‌های پایه و محصولات برای تمام دسته‌ها و جمع‌آوری یکتای کلیدواژه‌ها
	uniqueKwsByID := make(map[int64]analytics.CategoryKeywordItem)
	uniqueKws := make([]analytics.CategoryKeywordItem, 0)
	for _, c := range activeCats {
		if err := s.syncCategoryKeywordsOnly(ctx, c.ID); err != nil {
			continue
		}
		kws, kwErr := s.repo.ListCategoryKeywordsWithMetrics(ctx, c.ID)
		if kwErr != nil {
			continue
		}
		for _, kw := range kws {
			if kw.IsExcluded {
				continue
			}
			if _, seen := uniqueKwsByID[kw.KeywordID]; !seen {
				uniqueKwsByID[kw.KeywordID] = kw
				uniqueKws = append(uniqueKws, kw)
			}
		}
	}

	// ۲. استعلام دسته‌ای یکپارچه از Google Ads API (بدون تکرار کلیدواژه‌های مشترک و با کش هوشمند)
	var fetchedCount, cachedCount int
	var adsAvailable bool
	var adsWarning string
	if opts.FetchFromGoogleAds && len(uniqueKws) > 0 {
		fetchedCount, cachedCount, adsAvailable, adsWarning = s.fetchGoogleAdsForKeywords(
			ctx,
			uniqueKws,
			opts,
			fmt.Sprintf("تحلیل سئوی کلیه دسته‌بندی‌ها (%d دسته)", len(activeCats)),
		)
	}

	// ۳. محاسبه امتیاز و خوشه‌بندی تمام دسته‌ها
	weights, _ := s.repo.GetCategorySEOWeights(ctx)
	storeURLs, _, _ := s.repo.ListStoreSiteURLs(ctx, 20000)

	analyses := make([]analytics.CategorySEOAnalysisResult, 0, len(activeCats))
	scoredCount := 0
	insufficientCount := 0
	for _, c := range activeCats {
		res, cErr := s.computeAndSaveCategorySEO(ctx, c.ID, &weights, storeURLs)
		if cErr != nil {
			continue
		}
		if res.SEOScore != nil {
			scoredCount++
		} else {
			insufficientCount++
		}
		analyses = append(analyses, res)
	}

	ranked := category_seo.BuildAllCategoriesRanking(analyses, metaByID, adsAvailable && adsWarning == "")
	coreCount := 0
	mergeCount := 0
	for _, r := range ranked {
		if r.TaxonomyDecision == analytics.TaxonomyDecisionCoreLaunch || r.TaxonomyDecision == analytics.TaxonomyDecisionSubcategoryLaunch {
			coreCount++
		} else if r.TaxonomyDecision == analytics.TaxonomyDecisionMergeCandidate {
			mergeCount++
		}
	}

	summary := fmt.Sprintf(
		"%d دسته‌بندی تحلیل و اولویت‌بندی شد: %d دسته دارای تقاضای معتبر برای ساختار سایت • %d دسته کم‌تقاضا (پیشنهاد ادغام در دسته‌های قوی‌تر).",
		len(analyses), coreCount, mergeCount,
	)

	return analytics.AllCategoriesSEOResult{
		AnalyzedCategories:       len(analyses),
		ScoredCategories:         scoredCount,
		InsufficientCategories:   insufficientCount,
		GoogleAdsFetchedKeywords: fetchedCount,
		GoogleAdsCachedKeywords:  cachedCount,
		GoogleAdsAvailable:       adsAvailable,
		GoogleAdsWarning:         adsWarning,
		CoreLaunchCount:          coreCount,
		MergeCandidatesCount:     mergeCount,
		SummaryText:              summary,
		Items:                    ranked,
		AnalyzedAt:               time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// GetCachedAllCategoriesRanking آخرین نتایج ذخیره‌شده تحلیل سئوی کلیه دسته‌ها را بدون فراخوانی شبکه برمی‌گرداند.
func (s *CategorySEOService) GetCachedAllCategoriesRanking(ctx context.Context) (analytics.AllCategoriesSEOResult, error) {
	if s.categoryRepo == nil {
		return analytics.AllCategoriesSEOResult{Items: []analytics.CategorySEORankingItem{}}, nil
	}
	cats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return analytics.AllCategoriesSEOResult{}, err
	}

	metaByID := make(map[int64]category_seo.CategoryMetaForRanking, len(cats))
	analyses := make([]analytics.CategorySEOAnalysisResult, 0, len(cats))
	scoredCount := 0
	insufficientCount := 0

	for _, c := range cats {
		if c.Status == "inactive" {
			continue
		}
		metaByID[c.ID] = category_seo.CategoryMetaForRanking{
			ParentID:   c.ParentID,
			ParentName: c.ParentName,
			Status:     c.Status,
		}
		snap, sErr := s.repo.GetLatestSEOSnapshot(ctx, c.ID)
		if sErr == nil && snap != nil {
			snap.CategoryName = c.Name
			snap.ActiveProductsCount = c.ProductCount
			if snap.SEOScore != nil {
				scoredCount++
			} else {
				insufficientCount++
			}
			analyses = append(analyses, *snap)
		} else {
			insufficientCount++
			analyses = append(analyses, analytics.CategorySEOAnalysisResult{
				CategoryID:          c.ID,
				CategoryName:        c.Name,
				ActiveProductsCount: c.ProductCount,
				DataLevel:           "insufficient",
			})
		}
	}

	ranked := category_seo.BuildAllCategoriesRanking(analyses, metaByID, false)
	coreCount := 0
	mergeCount := 0
	for _, r := range ranked {
		if r.TaxonomyDecision == analytics.TaxonomyDecisionCoreLaunch || r.TaxonomyDecision == analytics.TaxonomyDecisionSubcategoryLaunch {
			coreCount++
		} else if r.TaxonomyDecision == analytics.TaxonomyDecisionMergeCandidate {
			mergeCount++
		}
	}

	return analytics.AllCategoriesSEOResult{
		AnalyzedCategories:     len(analyses),
		ScoredCategories:       scoredCount,
		InsufficientCategories: insufficientCount,
		CoreLaunchCount:        coreCount,
		MergeCandidatesCount:   mergeCount,
		Items:                  ranked,
		AnalyzedAt:             time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *CategorySEOService) fetchGoogleAdsForKeywords(
	ctx context.Context,
	kws []analytics.CategoryKeywordItem,
	opts analytics.CategorySEOFetchOptions,
	scopeSummary string,
) (fetchedCount int, cachedCount int, available bool, warningMsg string) {
	if s.providerRegistry == nil || s.historyRepo == nil || len(kws) == 0 {
		return 0, 0, false, "منبع Google Ads یا مخزن تاریخچه متصل نیست."
	}

	prov, ok := s.providerRegistry.Get("google_ads")
	if !ok {
		return 0, 0, false, "آداپتور Google Ads در سامانه ثبت نشده است."
	}
	access := prov.CheckAccess(ctx)
	if !access.CredentialsComplete {
		return 0, 0, false, "کلیدهای Google Ads API در تنظیمات کامل نیستند؛ تحلیل صرفاً با داده‌های قبلی دیتابیس انجام شد."
	}
	kwProv, ok := prov.(providers.KeywordMetricsProvider)
	if !ok {
		return 0, 0, false, "آداپتور Google Ads از دریافت متریک کلیدواژه پشتیبانی نمی‌کند."
	}
	available = true

	geoScope := strings.TrimSpace(opts.GeoScope)
	if geoScope != "Global-FA" {
		geoScope = "Global-All"
	}
	lang := "all"
	if geoScope == "Global-FA" {
		lang = "fa"
	}
	cacheTTL := opts.CacheTTLHours
	if cacheTTL < 0 {
		cacheTTL = 0
	}

	kwIDs := make([]int64, 0, len(kws))
	for _, k := range kws {
		if !k.IsExcluded && k.KeywordID > 0 {
			kwIDs = append(kwIDs, k.KeywordID)
		}
	}
	freshMap, err := s.historyRepo.FindFreshKeywordMetricStatuses(ctx, kwIDs, "google_ads", geoScope, cacheTTL, 0)
	if err != nil {
		freshMap = map[int64]common.DataStatus{}
	}

	missingTerms := make([]string, 0)
	seenNorm := make(map[string]struct{})
	for _, k := range kws {
		if k.IsExcluded || strings.TrimSpace(k.Term) == "" {
			continue
		}
		if _, isFresh := freshMap[k.KeywordID]; isFresh {
			cachedCount++
			continue
		}
		norm := textutil.NormalizePersian(k.Term)
		if _, dup := seenNorm[norm]; dup {
			continue
		}
		seenNorm[norm] = struct{}{}
		missingTerms = append(missingTerms, k.Term)
	}

	if len(missingTerms) == 0 {
		return 0, cachedCount, true, ""
	}

	snap, snapErr := s.historyRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "category_seo_google_ads",
		ScopeSummary: scopeSummary,
		TargetCount:  len(missingTerms),
	})
	var snapIDPtr *int64
	if snapErr == nil && snap.ID > 0 {
		sid := snap.ID
		snapIDPtr = &sid
	}

	const chunkSize = 50
	saveLang := lang
	if saveLang == "all" {
		saveLang = ""
	}
	successItems := 0
	noDataItems := 0
	failedItems := 0

	for start := 0; start < len(missingTerms); start += chunkSize {
		end := start + chunkSize
		if end > len(missingTerms) {
			end = len(missingTerms)
		}
		chunk := missingTerms[start:end]

		if s.providerGuard != nil {
			if gErr := s.providerGuard.Acquire(ctx, "google_ads"); gErr != nil {
				warningMsg = gErr.Error()
				failedItems += len(chunk)
				break
			}
		}

		records, fetchErr := kwProv.FetchKeywordMetrics(ctx, providers.KeywordMetricsRequest{
			Keywords:       chunk,
			Language:       lang,
			GeoScope:       geoScope,
			IncludeHistory: true,
		})
		if fetchErr != nil {
			if s.providerGuard != nil {
				s.providerGuard.RecordError("google_ads", fetchErr)
			}
			warningMsg = fmt.Sprintf("خطا هنگام دریافت متریک از Google Ads API: %s", fetchErr.Error())
			failedItems += len(chunk)
			break
		}
		if s.providerGuard != nil {
			s.providerGuard.RecordSuccess("google_ads")
		}

		toSave := make([]analytics.SaveKeywordMetricInput, 0, len(records))
		for _, rec := range records {
			if rec.DataStatus == common.DataStatusAvailable {
				successItems++
			} else {
				noDataItems++
			}
			monthly := make([]analytics.MonthlyVolumeInput, 0, len(rec.MonthlyVolumes))
			for _, mv := range rec.MonthlyVolumes {
				monthly = append(monthly, analytics.MonthlyVolumeInput{
					YearMonth:    mv.YearMonth,
					SearchVolume: mv.SearchVolume,
					DataStatus:   mv.DataStatus,
				})
			}
			toSave = append(toSave, analytics.SaveKeywordMetricInput{
				Term:               rec.Keyword,
				Language:           saveLang,
				SnapshotID:         snapIDPtr,
				ProviderName:       rec.ProviderName,
				ProviderRequestID:  rec.ProviderRequestID,
				FetchedAt:          rec.FetchedAt,
				PeriodStart:        rec.PeriodStart,
				PeriodEnd:          rec.PeriodEnd,
				GeoScope:           rec.GeoScope,
				DataType:           rec.DataType,
				Unit:               rec.Unit,
				DataNature:         rec.DataNature,
				DataStatus:         rec.DataStatus,
				ValidityStatus:     rec.ValidityStatus,
				AvgMonthlySearches: rec.AvgMonthlySearches,
				Competition:        rec.Competition,
				CompetitionIndex:   rec.CompetitionIndex,
				TopBidLow:          rec.TopBidLow,
				TopBidHigh:         rec.TopBidHigh,
				MonthlyVolumes:     monthly,
			})
		}
		if len(toSave) > 0 {
			_, _ = s.historyRepo.SaveKeywordMetricsBatch(ctx, toSave)
			fetchedCount += len(toSave)
		}
	}

	if snapIDPtr != nil {
		st := common.StatusCompleted
		if failedItems > 0 && successItems == 0 {
			st = common.StatusFailed
		} else if failedItems > 0 {
			st = common.StatusPartiallyCompleted
		}
		_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:     *snapIDPtr,
			CompletedCount: successItems,
			FailedCount:    failedItems,
			NoDataCount:    noDataItems,
			Status:         st,
		})
	}

	return fetchedCount, cachedCount, true, warningMsg
}

// BuildAITaxonomyAdvisorPrompt پرامپت تخصصی چیدمان اولیه دسته‌بندی سایت (بر پایه امتیاز سئو و حجم واقعی جستجو) را تولید می‌کند.
func (s *CategorySEOService) BuildAITaxonomyAdvisorPrompt(ctx context.Context) (string, error) {
	ranking, err := s.GetCachedAllCategoriesRanking(ctx)
	if err != nil {
		return "", err
	}
	if len(ranking.Items) == 0 {
		return "", fmt.Errorf("هیچ دسته‌بندی فعالی برای ساخت پرامپت وجود ندارد")
	}

	var sb strings.Builder
	sb.WriteString(`تو معمار ارشد سئوی فروشگاه‌های اینترنتی تجهیزات پزشکی در ایران هستی.
ما یک فروشگاه اینترنتی جدید راه‌اندازی کرده‌ایم و می‌خواهیم ساختار اولیه منو و دسته‌بندی‌های سایت تروتمیز، کم‌تعداد، منطقی و بر پایه تقاضای واقعی جستجوی گوگل باشد (از ایجاد دسته‌های ضعیف، تکراری یا بدون جستجو جلوگیری شود و دسته‌های ضعیف در دسته‌های قوی‌ترِ مرتبط ادغام شوند).

لیست دسته‌بندی‌های فعلی به همراه امتیاز سئو، حجم جستجوی ماهانه واقعی و تعداد محصولات در ادامه آمده است:
`)
	for _, it := range ranking.Items {
		vol := int64(0)
		if it.TotalMonthlyVolume != nil {
			vol = *it.TotalMonthlyVolume
		}
		scoreStr := "بدون امتیاز"
		if it.SEOScore != nil {
			scoreStr = fmt.Sprintf("%.1f", *it.SEOScore)
		}
		sb.WriteString(fmt.Sprintf(
			"- ID:%d | نام: %s | امتیاز سئو: %s | جستجوی ماهانه: %d | تعداد محصول: %d\n",
			it.CategoryID, it.CategoryName, scoreStr, vol, it.ActiveProductsCount,
		))
	}

	sb.WriteString(`
لطفاً ساختار بهینه اولیه سایت را فقط در قالب JSON زیر (بدون متن اضافه) برگردان:
{
  "summary": "توضیح کوتاه استراتژی چیدمان پیشنهادی",
  "suggestions": [
    {"category_id": 1, "action": "keep_main", "target_category": "", "reason": "تقاضای بالا و دسته مادر"},
    {"category_id": 2, "action": "make_subcategory", "target_category": "نام دقیق دسته مادر", "reason": "مناسب به عنوان زیردسته"},
    {"category_id": 3, "action": "merge_into", "target_category": "نام دقیق دسته مقصد قوی‌تر", "reason": "جستجوی ناچیز؛ ادغام برای جلوگیری از صفحه ضعیف"}
  ]
}`)
	return sb.String(), nil
}

// ParseAITaxonomyAdvisorResponse پاسخ JSON هوش مصنوعی (کپی دستی یا API) برای چیدمان دسته‌بندی‌ها را تحلیل می‌کند.
func (s *CategorySEOService) ParseAITaxonomyAdvisorResponse(ctx context.Context, rawText string) (analytics.AITaxonomyPlanResult, error) {
	clean := strings.TrimSpace(rawText)
	start := strings.Index(clean, "{")
	end := strings.LastIndex(clean, "}")
	if start < 0 || end <= start {
		return analytics.AITaxonomyPlanResult{}, fmt.Errorf("ساختار JSON معتبری در پاسخ یافت نشد")
	}

	var parsed struct {
		Summary     string `json:"summary"`
		Suggestions []struct {
			CategoryID     int64  `json:"category_id"`
			CategoryIDCml  int64  `json:"categoryId"`
			Action         string `json:"action"`
			TargetCategory string `json:"target_category"`
			TargetCatCml   string `json:"targetCategory"`
			Reason         string `json:"reason"`
		} `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(clean[start:end+1]), &parsed); err != nil {
		return analytics.AITaxonomyPlanResult{}, fmt.Errorf("خطا در خواندن JSON پاسخ چیدمان: %w", err)
	}

	cats, _ := s.categoryRepo.ListWithCounts(ctx)
	byID := make(map[int64]string, len(cats))
	idBySlug := make(map[string]int64, len(cats))
	for _, c := range cats {
		byID[c.ID] = c.Name
		idBySlug[c.Slug] = c.ID
		idBySlug[textutil.MakeSlug(c.Name)] = c.ID
	}

	out := analytics.AITaxonomyPlanResult{
		Summary:     strings.TrimSpace(parsed.Summary),
		Suggestions: make([]analytics.AITaxonomySuggestionItem, 0, len(parsed.Suggestions)),
	}
	for _, sItem := range parsed.Suggestions {
		cid := sItem.CategoryID
		if cid <= 0 {
			cid = sItem.CategoryIDCml
		}
		cName, exists := byID[cid]
		if !exists {
			continue
		}
		target := strings.TrimSpace(sItem.TargetCategory)
		if target == "" {
			target = strings.TrimSpace(sItem.TargetCatCml)
		}
		var targetIDPtr *int64
		if target != "" {
			if tid, ok := idBySlug[textutil.MakeSlug(target)]; ok && tid != cid {
				tCopy := tid
				targetIDPtr = &tCopy
				target = byID[tid]
			}
		}
		act := strings.ToLower(strings.TrimSpace(sItem.Action))
		if act != "keep_main" && act != "make_subcategory" && act != "merge_into" {
			act = "keep_main"
		}
		out.Suggestions = append(out.Suggestions, analytics.AITaxonomySuggestionItem{
			CategoryID:     cid,
			CategoryName:   cName,
			Action:         act,
			TargetCategory: target,
			TargetID:       targetIDPtr,
			Reason:         strings.TrimSpace(sItem.Reason),
		})
	}
	if len(out.Suggestions) == 0 {
		return out, fmt.Errorf("هیچ پیشنهاد معتبری منطبق با شناسه‌های دسته‌بندی فعلی در پاسخ یافت نشد")
	}
	out.SavedAt = time.Now().UTC().Format(time.RFC3339)
	s.reconcileAITaxonomyPlan(ctx, &out)
	if s.repo != nil {
		_ = s.repo.SaveAITaxonomyPlan(ctx, out)
	}
	return out, nil
}

// RunAITaxonomyAdvisor از طریق API مستقیم هوش مصنوعی پیشنهاد چیدمان اولیه دسته‌بندی‌های سایت را تولید می‌کند.
func (s *CategorySEOService) RunAITaxonomyAdvisor(ctx context.Context) (analytics.AITaxonomyPlanResult, error) {
	if s.aiSvc == nil {
		return analytics.AITaxonomyPlanResult{}, fmt.Errorf("سرویس هوش مصنوعی فعال نیست؛ می‌توانید از دکمه «کپی پرامپت مشاوره چیدمان» استفاده کنید")
	}
	prompt, err := s.BuildAITaxonomyAdvisorPrompt(ctx)
	if err != nil {
		return analytics.AITaxonomyPlanResult{}, err
	}
	rawRes, err := s.aiSvc.RunRawJSONPrompt(
		ctx,
		fmt.Sprintf("taxonomy-advisor-%d", time.Now().UnixNano()),
		"تو معمار ارشد سئوی فروشگاه تجهیزات پزشکی هستی. خروجی را صرفاً در قالب JSON معتبر برگردان.",
		prompt,
		2800,
	)
	if err != nil {
		return analytics.AITaxonomyPlanResult{}, err
	}
	res, err := s.ParseAITaxonomyAdvisorResponse(ctx, rawRes.RawText)
	if err != nil {
		return analytics.AITaxonomyPlanResult{}, err
	}
	res.PromptText = prompt
	if s.repo != nil {
		_ = s.repo.SaveAITaxonomyPlan(ctx, res)
	}
	return res, nil
}

// GetLatestAITaxonomyPlan آخرین برنامه چیدمان ذخیره‌شده هوش مصنوعی را همراه با تطبیق وضعیت اعمال‌شده با دیتابیس برمی‌گرداند.
func (s *CategorySEOService) GetLatestAITaxonomyPlan(ctx context.Context) (*analytics.AITaxonomyPlanResult, error) {
	if s.repo == nil {
		return nil, nil
	}
	plan, err := s.repo.GetAITaxonomyPlan(ctx)
	if err != nil || plan == nil {
		return plan, err
	}
	s.reconcileAITaxonomyPlan(ctx, plan)
	return plan, nil
}

// ClearAITaxonomyPlan پیشنهادهای ذخیره‌شده چیدمان هوش مصنوعی را پاک می‌کند.
func (s *CategorySEOService) ClearAITaxonomyPlan(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}
	return s.repo.ClearAITaxonomyPlan(ctx)
}

func (s *CategorySEOService) reconcileAITaxonomyPlan(ctx context.Context, plan *analytics.AITaxonomyPlanResult) {
	if plan == nil || s.categoryRepo == nil {
		return
	}
	cats, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return
	}
	byID := make(map[int64]product.CategoryWithCount, len(cats))
	idBySlug := make(map[string]int64, len(cats))
	for _, c := range cats {
		byID[c.ID] = c
		idBySlug[c.Slug] = c.ID
		idBySlug[textutil.MakeSlug(c.Name)] = c.ID
	}

	for i := range plan.Suggestions {
		sg := &plan.Suggestions[i]
		if sg.TargetID != nil {
			if targetCat, ok := byID[*sg.TargetID]; ok {
				sg.TargetCategory = targetCat.Name
			}
		} else if strings.TrimSpace(sg.TargetCategory) != "" {
			if tid, ok := idBySlug[textutil.MakeSlug(sg.TargetCategory)]; ok && tid != sg.CategoryID {
				tCopy := tid
				sg.TargetID = &tCopy
				sg.TargetCategory = byID[tid].Name
			}
		}

		cat, exists := byID[sg.CategoryID]
		switch sg.Action {
		case "merge_into":
			if !exists {
				sg.Applied = true
				sg.StatusNote = "ادغام و انتقال محصولات انجام شد"
			} else {
				sg.CategoryName = cat.Name
				sg.Applied = false
				sg.StatusNote = ""
			}
		case "make_subcategory":
			if !exists {
				sg.Applied = true
				sg.StatusNote = "دسته ادغام یا حذف شده است"
			} else {
				sg.CategoryName = cat.Name
				if sg.TargetID != nil && cat.ParentID != nil && *cat.ParentID == *sg.TargetID {
					sg.Applied = true
					sg.StatusNote = "به‌عنوان زیردسته تنظیم شد"
				} else {
					sg.Applied = false
					sg.StatusNote = ""
				}
			}
		default: // keep_main
			if !exists {
				sg.Applied = true
				sg.StatusNote = "دسته ادغام یا حذف شده است"
			} else {
				sg.CategoryName = cat.Name
				if cat.ParentID == nil && cat.Status == "confirmed" {
					sg.Applied = true
					sg.StatusNote = "دسته اصلی تأییدشده"
				} else {
					sg.Applied = false
					sg.StatusNote = ""
				}
			}
		}
	}
}

// ApplyAITaxonomyActions فهرست پیشنهادهای انتخاب‌شده چیدمان (ادغام، زیردسته‌کردن یا تثبیت دسته اصلی) را یکجا و امن اجرا می‌کند.
func (s *CategorySEOService) ApplyAITaxonomyActions(ctx context.Context, actions []analytics.AITaxonomyApplyAction) (analytics.AITaxonomyApplyResult, error) {
	var res analytics.AITaxonomyApplyResult
	if s.categoryRepo == nil {
		return res, fmt.Errorf("مخزن دسته‌بندی در دسترس نیست")
	}
	if len(actions) == 0 {
		return res, fmt.Errorf("هیچ موردی برای اعمال انتخاب نشده است")
	}

	// حذف تکراری‌ها بر اساس شناسه دسته (آخرین انتخاب کاربر ملاک است)
	orderedIDs := make([]int64, 0, len(actions))
	actionByCat := make(map[int64]analytics.AITaxonomyApplyAction, len(actions))
	for _, a := range actions {
		if a.CategoryID <= 0 {
			continue
		}
		act := strings.ToLower(strings.TrimSpace(a.Action))
		if act != "keep_main" && act != "make_subcategory" && act != "merge_into" {
			continue
		}
		a.Action = act
		if _, seen := actionByCat[a.CategoryID]; !seen {
			orderedIDs = append(orderedIDs, a.CategoryID)
		}
		actionByCat[a.CategoryID] = a
	}
	if len(orderedIDs) == 0 {
		return res, fmt.Errorf("هیچ عملیات معتبری برای اعمال ارسال نشده است")
	}

	// نگاشت زنجیره ادغام‌ها تا اگر A->B و B->C انتخاب شده باشد، مقصد نهایی C به درستی تشخیص داده شود
	mergeTargetMap := make(map[int64]int64)
	for _, cid := range orderedIDs {
		a := actionByCat[cid]
		if a.Action == "merge_into" && a.TargetID != nil && *a.TargetID > 0 && *a.TargetID != cid {
			mergeTargetMap[cid] = *a.TargetID
		}
	}

	resolveFinalTarget := func(targetID int64, sourceID int64) (int64, bool) {
		curr := targetID
		visited := map[int64]struct{}{sourceID: {}}
		for hops := 0; hops < 32; hops++ {
			if curr <= 0 {
				return 0, false
			}
			if _, seen := visited[curr]; seen {
				return 0, false
			}
			visited[curr] = struct{}{}
			next, willMerge := mergeTargetMap[curr]
			if !willMerge {
				return curr, true
			}
			curr = next
		}
		return 0, false
	}

	catsBefore, err := s.categoryRepo.ListWithCounts(ctx)
	if err != nil {
		return res, err
	}
	beforeByID := make(map[int64]product.CategoryWithCount, len(catsBefore))
	for _, c := range catsBefore {
		beforeByID[c.ID] = c
	}

	// مرحله ۱: تثبیت دسته‌های اصلی (keep_main) تا پیش از انتساب زیردسته‌ها، ریشه و تأییدشده باشند
	for _, cid := range orderedIDs {
		a := actionByCat[cid]
		if a.Action != "keep_main" {
			continue
		}
		cat, exists := beforeByID[cid]
		if !exists {
			res.SkippedCount++
			continue
		}
		if cat.ParentID == nil && cat.Status == "confirmed" {
			res.SkippedCount++
			continue
		}
		if _, uErr := s.categoryRepo.Update(ctx, product.UpdateCategoryInput{
			ID:       cid,
			Name:     cat.Name,
			ParentID: nil,
			Status:   "confirmed",
		}); uErr != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("خطا در تثبیت دسته اصلی «%s»: %v", cat.Name, uErr))
			res.SkippedCount++
		} else {
			res.ConfirmedMainCnt++
		}
	}

	// مرحله ۲: ادغام دسته‌های اضافی در دسته مقصد (merge_into) با حفظ کامل محصولات
	appliedTargets := make(map[int64]int64)
	for _, cid := range orderedIDs {
		a := actionByCat[cid]
		if a.Action != "merge_into" {
			continue
		}
		cat, exists := beforeByID[cid]
		if !exists {
			res.SkippedCount++
			continue
		}
		if a.TargetID == nil || *a.TargetID <= 0 {
			res.Errors = append(res.Errors, fmt.Sprintf("برای ادغام دسته «%s» دسته مقصدی انتخاب نشده است", cat.Name))
			res.SkippedCount++
			continue
		}
		finalTargetID, ok := resolveFinalTarget(*a.TargetID, cid)
		if !ok || finalTargetID == cid {
			res.Errors = append(res.Errors, fmt.Sprintf("چرخه یا مقصد نامعتبر برای ادغام دسته «%s»", cat.Name))
			res.SkippedCount++
			continue
		}
		mRes, mErr := s.categoryRepo.MergeCategoryInto(ctx, product.MergeCategoriesRequest{
			SourceCategoryID: cid,
			TargetCategoryID: finalTargetID,
			DeleteSource:     true,
		})
		if mErr != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("خطا در ادغام «%s»: %v", cat.Name, mErr))
			res.SkippedCount++
			continue
		}
		appliedTargets[cid] = finalTargetID
		res.MergedCount++
		res.MovedProductsCnt += mRes.MovedProductsCount
	}

	// مرحله ۳: تنظیم زیردسته‌ها (make_subcategory) روی دسته‌های مادر باقی‌مانده
	catsMid, _ := s.categoryRepo.ListWithCounts(ctx)
	midByID := make(map[int64]product.CategoryWithCount, len(catsMid))
	for _, c := range catsMid {
		midByID[c.ID] = c
	}
	for _, cid := range orderedIDs {
		a := actionByCat[cid]
		if a.Action != "make_subcategory" {
			continue
		}
		cat, exists := midByID[cid]
		if !exists {
			res.SkippedCount++
			continue
		}
		if a.TargetID == nil || *a.TargetID <= 0 {
			res.Errors = append(res.Errors, fmt.Sprintf("برای زیردسته‌کردن «%s» دسته مادر انتخاب نشده است", cat.Name))
			res.SkippedCount++
			continue
		}
		finalParentID, ok := resolveFinalTarget(*a.TargetID, cid)
		if !ok || finalParentID == cid {
			res.Errors = append(res.Errors, fmt.Sprintf("دسته مادر نامعتبر برای «%s»", cat.Name))
			res.SkippedCount++
			continue
		}
		if cat.ParentID != nil && *cat.ParentID == finalParentID && cat.Status == "confirmed" {
			res.SkippedCount++
			continue
		}
		if _, uErr := s.categoryRepo.Update(ctx, product.UpdateCategoryInput{
			ID:       cid,
			Name:     cat.Name,
			ParentID: &finalParentID,
			Status:   "confirmed",
		}); uErr != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("خطا در زیردسته‌کردن «%s»: %v", cat.Name, uErr))
			res.SkippedCount++
			continue
		}
		appliedTargets[cid] = finalParentID
		res.SubcategorizedCnt++
	}

	// به‌روزرسانی و ذخیره‌سازی مجدد برنامه چیدمان AI در دیتابیس تا با بازگشت به صفحه نپرد
	if s.repo != nil {
		if savedPlan, _ := s.repo.GetAITaxonomyPlan(ctx); savedPlan != nil {
			catsAfter, _ := s.categoryRepo.ListWithCounts(ctx)
			afterNameByID := make(map[int64]string, len(catsAfter))
			for _, c := range catsAfter {
				afterNameByID[c.ID] = c.Name
			}
			for i := range savedPlan.Suggestions {
				sg := &savedPlan.Suggestions[i]
				if tid, changed := appliedTargets[sg.CategoryID]; changed {
					tCopy := tid
					sg.TargetID = &tCopy
					if tName, ok := afterNameByID[tid]; ok {
						sg.TargetCategory = tName
					}
				} else if act, picked := actionByCat[sg.CategoryID]; picked && act.TargetID != nil && *act.TargetID > 0 {
					tCopy := *act.TargetID
					sg.TargetID = &tCopy
					if tName, ok := afterNameByID[tCopy]; ok {
						sg.TargetCategory = tName
					}
				}
			}
			s.reconcileAITaxonomyPlan(ctx, savedPlan)
			_ = s.repo.SaveAITaxonomyPlan(ctx, *savedPlan)
			res.UpdatedPlan = savedPlan
		}
	}

	parts := make([]string, 0, 4)
	if res.MergedCount > 0 {
		parts = append(parts, fmt.Sprintf("%d دسته ادغام شد (%d محصول منتقل شد)", res.MergedCount, res.MovedProductsCnt))
	}
	if res.SubcategorizedCnt > 0 {
		parts = append(parts, fmt.Sprintf("%d دسته به زیردسته تبدیل شد", res.SubcategorizedCnt))
	}
	if res.ConfirmedMainCnt > 0 {
		parts = append(parts, fmt.Sprintf("%d دسته اصلی تثبیت شد", res.ConfirmedMainCnt))
	}
	if len(res.Errors) > 0 {
		parts = append(parts, fmt.Sprintf("%d مورد دارای خطا", len(res.Errors)))
	}
	if len(parts) == 0 {
		res.Message = "تغییر جدیدی برای اعمال وجود نداشت (موارد انتخاب‌شده قبلاً اعمال شده بودند)."
	} else {
		res.Message = "اعمال پیشنهادهای چیدمان انجام شد: " + strings.Join(parts, " • ")
	}
	return res, nil
}

// GetLatestCategorySEO آخرین تحلیل ذخیره‌شده سئو برای یک دسته‌بندی را برمی‌گرداند.
func (s *CategorySEOService) GetLatestCategorySEO(ctx context.Context, categoryID int64) (*analytics.CategorySEOAnalysisResult, error) {
	return s.repo.GetLatestSEOSnapshot(ctx, categoryID)
}

// AddManualCategoryKeyword یک کلیدواژه دستی به دسته‌بندی (در جدول مشترک keywords) اضافه می‌کند.
func (s *CategorySEOService) AddManualCategoryKeyword(ctx context.Context, categoryID int64, term string, role string) error {
	clean := strings.TrimSpace(term)
	if clean == "" {
		return fmt.Errorf("عبارت کلیدواژه نمی‌تواند خالی باشد")
	}
	norm := textutil.NormalizePersian(clean)
	if norm == "" {
		return fmt.Errorf("عبارت کلیدواژه معتبر نیست")
	}
	_, err := s.repo.UpsertCategoryKeywords(ctx, categoryID, []analytics.ExtractedKeyword{
		{
			Term:           clean,
			NormalizedTerm: norm,
			Language:       "fa",
			KeywordType:    "secondary",
			IntentType:     "commercial",
			SourceType:     "manual",
		},
	}, role, "manual")
	return err
}

// SetCategoryKeywordExcluded کلیدواژه را از تحلیل این دسته‌بندی حذف/بازگردانی می‌کند.
func (s *CategorySEOService) SetCategoryKeywordExcluded(ctx context.Context, categoryID int64, keywordID int64, excluded bool) error {
	return s.repo.SetCategoryKeywordExcluded(ctx, categoryID, keywordID, excluded)
}

// ImportStoreURLsFile آدرس‌های فعلی سایت فروشگاه را از فایل CSV، Excel (.xlsx) یا Sitemap (.xml) وارد و به‌روزرسانی می‌کند.
func (s *CategorySEOService) ImportStoreURLsFile(ctx context.Context, filePath string, replaceAll bool) (analytics.StoreURLImportResult, error) {
	cleanPath := strings.TrimSpace(filePath)
	if cleanPath == "" {
		return analytics.StoreURLImportResult{}, fmt.Errorf("مسیر فایل URLهای سایت انتخاب نشده است")
	}
	ext := strings.ToLower(filepath.Ext(cleanPath))
	srcName := filepath.Base(cleanPath)

	var records []analytics.StoreSiteURLRecord
	var err error

	switch ext {
	case ".xml":
		records, err = parseSitemapXMLFile(cleanPath, srcName)
	case ".xlsx":
		records, err = parseStoreURLsXLSX(cleanPath, srcName)
	case ".csv", ".txt":
		records, err = parseStoreURLsCSV(cleanPath, srcName)
	default:
		return analytics.StoreURLImportResult{}, fmt.Errorf("فرمت %q پشتیبانی نمی‌شود؛ از فایل CSV، Excel (.xlsx) یا Sitemap (.xml) استفاده کنید", ext)
	}
	if err != nil {
		return analytics.StoreURLImportResult{}, err
	}
	if len(records) == 0 {
		return analytics.StoreURLImportResult{}, fmt.Errorf("هیچ URL معتبری در فایل انتخاب‌شده یافت نشد")
	}

	return s.repo.UpsertStoreSiteURLs(ctx, records, replaceAll)
}

func (s *CategorySEOService) ListStoreSiteURLs(ctx context.Context, limit int) ([]analytics.StoreSiteURLRecord, int64, error) {
	return s.repo.ListStoreSiteURLs(ctx, limit)
}

func (s *CategorySEOService) ClearStoreSiteURLs(ctx context.Context) (int64, error) {
	return s.repo.ClearStoreSiteURLs(ctx)
}

// ImportSERPFile نتایج صفحه اول گوگل را از فایل دستی CSV یا JSON وارد می‌کند.
func (s *CategorySEOService) ImportSERPFile(ctx context.Context, filePath string) (analytics.SERPImportResult, error) {
	cleanPath := strings.TrimSpace(filePath)
	if cleanPath == "" {
		return analytics.SERPImportResult{}, fmt.Errorf("مسیر فایل SERP انتخاب نشده است")
	}
	ext := strings.ToLower(filepath.Ext(cleanPath))

	var records []analytics.SERPResultRecord
	var err error

	switch ext {
	case ".json":
		records, err = parseSERPJSONFile(cleanPath)
	case ".csv":
		records, err = parseSERPCSVFile(cleanPath)
	default:
		return analytics.SERPImportResult{}, fmt.Errorf("فرمت %q برای ورود دستی SERP پشتیبانی نمی‌شود؛ از CSV یا JSON استفاده کنید", ext)
	}
	if err != nil {
		return analytics.SERPImportResult{}, err
	}
	if len(records) == 0 {
		return analytics.SERPImportResult{}, fmt.Errorf("هیچ رکورد SERP معتبری (کلیدواژه + رتبه/آدرس) در فایل یافت نشد")
	}

	saved, err := s.repo.SaveSERPResults(ctx, records)
	if err != nil {
		return analytics.SERPImportResult{}, err
	}
	kwSet := make(map[string]struct{})
	for _, r := range records {
		if r.NormalizedTerm != "" {
			kwSet[r.NormalizedTerm] = struct{}{}
		}
	}
	return analytics.SERPImportResult{
		SourceType:    "manual_import",
		KeywordsCount: len(kwSet),
		SavedResults:  saved,
		Message:       fmt.Sprintf("%d نتیجه SERP برای %d کلیدواژه با موفقیت از فایل وارد شد.", saved, len(kwSet)),
	}, nil
}

// FetchSERPFromAPI در صورت تنظیم کلید اختیاری serp_api_key در مخزن امن، نتایج صفحه اول گوگل (Serper.dev) را دریافت می‌کند.
func (s *CategorySEOService) FetchSERPFromAPI(ctx context.Context, categoryID int64, maxKeywords int) (analytics.SERPImportResult, error) {
	if s.secrets == nil || !s.secrets.Has(security.KeySerpAPIKey) {
		return analytics.SERPImportResult{}, fmt.Errorf("کلید SERP API در بخش «تنظیمات ← کلیدهای امنیتی» ثبت نشده است. می‌توانید کلید Serper.dev را ثبت کنید یا بدون API، فایل SERP (CSV/JSON) را به‌صورت دستی وارد نمایید")
	}
	apiKey, err := s.secrets.Get(security.KeySerpAPIKey)
	if err != nil || strings.TrimSpace(apiKey) == "" {
		return analytics.SERPImportResult{}, fmt.Errorf("خطا در خواندن کلید SERP API از مخزن امن")
	}

	if maxKeywords <= 0 || maxKeywords > 20 {
		maxKeywords = 5
	}

	kws, err := s.repo.ListCategoryKeywordsWithMetrics(ctx, categoryID)
	if err != nil {
		return analytics.SERPImportResult{}, err
	}
	targets := make([]string, 0, maxKeywords)
	for _, k := range kws {
		if k.IsExcluded {
			continue
		}
		targets = append(targets, k.Term)
		if len(targets) >= maxKeywords {
			break
		}
	}
	if len(targets) == 0 {
		return analytics.SERPImportResult{}, fmt.Errorf("ابتدا تحلیل سئو را اجرا کنید تا کلیدواژه‌های این دسته‌بندی استخراج شوند")
	}

	var client *http.Client
	if s.proxyMgr != nil {
		client = s.proxyMgr.NewHTTPClient(25 * time.Second)
	} else {
		client = &http.Client{Timeout: 25 * time.Second}
	}

	allRecords := make([]analytics.SERPResultRecord, 0, len(targets)*10)
	for _, term := range targets {
		bodyBytes, _ := json.Marshal(map[string]any{
			"q":   term,
			"gl":  "ir",
			"hl":  "fa",
			"num": 10,
		})
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, "https://google.serper.dev/search", bytes.NewReader(bodyBytes))
		if reqErr != nil {
			continue
		}
		req.Header.Set("X-API-KEY", strings.TrimSpace(apiKey))
		req.Header.Set("Content-Type", "application/json")

		resp, doErr := client.Do(req)
		if doErr != nil {
			return analytics.SERPImportResult{}, fmt.Errorf("خطای شبکه در ارتباط با SERP API: %w", doErr)
		}
		rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		_ = resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return analytics.SERPImportResult{}, fmt.Errorf("پاسخ ناموفق SERP API (کد %d)", resp.StatusCode)
		}

		var serper struct {
			Organic []struct {
				Title    string `json:"title"`
				Link     string `json:"link"`
				Snippet  string `json:"snippet"`
				Position int    `json:"position"`
			} `json:"organic"`
		}
		if json.Unmarshal(rawResp, &serper) != nil {
			continue
		}
		norm := textutil.NormalizePersian(term)
		for idx, item := range serper.Organic {
			pos := item.Position
			if pos <= 0 {
				pos = idx + 1
			}
			dom := extractDomain(item.Link)
			allRecords = append(allRecords, analytics.SERPResultRecord{
				QueryTerm:      term,
				NormalizedTerm: norm,
				Position:       pos,
				Domain:         dom,
				URL:            item.Link,
				Title:          item.Title,
				Snippet:        item.Snippet,
				PageType:       category_seo.ClassifySERPPageType(dom, item.Link, item.Title),
				SourceType:     "serp_api",
			})
		}
	}

	saved, err := s.repo.SaveSERPResults(ctx, allRecords)
	if err != nil {
		return analytics.SERPImportResult{}, err
	}
	return analytics.SERPImportResult{
		SourceType:    "serp_api",
		KeywordsCount: len(targets),
		SavedResults:  saved,
		Message:       fmt.Sprintf("%d نتیجه صفحه اول گوگل برای %d کلیدواژه از SERP API دریافت و ذخیره شد.", saved, len(targets)),
	}, nil
}

// GenerateContentBrief بریف محتوای استاندارد سئو برای یک خوشه از دسته‌بندی تولید و ذخیره می‌کند.
func (s *CategorySEOService) GenerateContentBrief(
	ctx context.Context,
	categoryID int64,
	clusterName string,
	useAI bool,
) (analytics.CategoryContentBrief, error) {
	latest, err := s.repo.GetLatestSEOSnapshot(ctx, categoryID)
	if err != nil {
		return analytics.CategoryContentBrief{}, err
	}
	if latest == nil {
		res, syncErr := s.SyncAndAnalyzeCategory(ctx, categoryID)
		if syncErr != nil {
			return analytics.CategoryContentBrief{}, syncErr
		}
		latest = &res
	}

	var chosen analytics.CategorySEOCluster
	found := false
	for _, c := range latest.Clusters {
		if strings.EqualFold(strings.TrimSpace(c.ClusterName), strings.TrimSpace(clusterName)) {
			chosen = c
			found = true
			break
		}
	}
	if !found {
		if len(latest.Clusters) > 0 {
			chosen = latest.Clusters[0]
		} else {
			chosen = analytics.CategorySEOCluster{
				ClusterName:         "هسته اصلی " + latest.CategoryName,
				PrimaryKeyword:      latest.CategoryName,
				RecommendedPageType: analytics.SEOPageTypeCategoryHub,
			}
		}
	}

	relatedNames := make([]string, 0)
	if s.categoryRepo != nil {
		if cats, cErr := s.categoryRepo.ListWithCounts(ctx); cErr == nil {
			for _, c := range cats {
				if c.ID != categoryID && c.Status == "confirmed" {
					relatedNames = append(relatedNames, c.Name)
				}
				if len(relatedNames) >= 6 {
					break
				}
			}
		}
	}

	brief := category_seo.BuildStructuredContentBrief(categoryID, latest.CategoryName, chosen, relatedNames)

	if useAI && s.aiSvc != nil {
		prompt := fmt.Sprintf(
			"برای یک فروشگاه تخصصی تجهیزات پزشکی در ایران، بر اساس داده‌های زیر بریف سئو را به فارسی بهبود بده و در قالب JSON با کلیدهای title_tag, h1, outline_h2 (آرایه), faq_questions (آرایه) برگردان.\nدسته: %s\nخوشه: %s\nنوع صفحه: %s\nکلیدواژه اصلی: %s\nکلیدواژه‌های فرعی: %s",
			latest.CategoryName, chosen.ClusterName, brief.PageTypeLabel, brief.TargetKeyword, strings.Join(brief.SecondaryKws, "، "),
		)
		if rawRes, aiErr := s.aiSvc.RunRawJSONPrompt(
			ctx,
			fmt.Sprintf("seo-brief-%d", time.Now().UnixNano()),
			"تو متخصص ارشد سئوی فروشگاه تجهیزات پزشکی ایران هستی. خروجی را صرفاً به‌صورت JSON معتبر برگردان.",
			prompt,
			1400,
		); aiErr == nil && strings.TrimSpace(rawRes.RawText) != "" {
			var aiOut struct {
				TitleTag     string   `json:"title_tag"`
				H1           string   `json:"h1"`
				OutlineH2    []string `json:"outline_h2"`
				FAQQuestions []string `json:"faq_questions"`
			}
			clean := strings.TrimSpace(rawRes.RawText)
			if start := strings.Index(clean, "{"); start >= 0 {
				if end := strings.LastIndex(clean, "}"); end > start {
					if json.Unmarshal([]byte(clean[start:end+1]), &aiOut) == nil {
						if strings.TrimSpace(aiOut.TitleTag) != "" {
							brief.TitleTag = strings.TrimSpace(aiOut.TitleTag)
						}
						if strings.TrimSpace(aiOut.H1) != "" {
							brief.H1 = strings.TrimSpace(aiOut.H1)
						}
						if len(aiOut.OutlineH2) > 0 {
							brief.OutlineH2 = aiOut.OutlineH2
						}
						if len(aiOut.FAQQuestions) > 0 {
							brief.FAQQuestions = aiOut.FAQQuestions
						}
						brief.GeneratedBy = "ai_assisted"
						brief.BriefMarkdown = rebuildBriefMarkdown(brief)
					}
				}
			}
		}
	}

	return s.repo.SaveContentBrief(ctx, brief)
}

func (s *CategorySEOService) ListContentBriefs(ctx context.Context, categoryID int64, limit int) ([]analytics.CategoryContentBrief, error) {
	return s.repo.ListContentBriefs(ctx, categoryID, limit)
}

func rebuildBriefMarkdown(b analytics.CategoryContentBrief) string {
	var md strings.Builder
	md.WriteString(fmt.Sprintf("# بریف سئو و محتوا — %s\n\n", b.ClusterName))
	md.WriteString(fmt.Sprintf("- **نوع صفحه:** %s\n", b.PageTypeLabel))
	md.WriteString(fmt.Sprintf("- **کلمه کلیدی اصلی:** %s\n", b.TargetKeyword))
	if b.ExistingURL != "" {
		md.WriteString(fmt.Sprintf("- **صفحه فعلی سایت (بهینه‌سازی):** `%s`\n", b.ExistingURL))
	}
	md.WriteString(fmt.Sprintf("- **Title پیشنهادی:** %s\n", b.TitleTag))
	md.WriteString(fmt.Sprintf("- **H1 پیشنهادی:** %s\n\n", b.H1))
	md.WriteString("## ساختار سرفصل‌ها (H2)\n")
	for i, h := range b.OutlineH2 {
		md.WriteString(fmt.Sprintf("%d. %s\n", i+1, h))
	}
	if len(b.SecondaryKws) > 0 {
		md.WriteString("\n## کلمات کلیدی فرعی\n")
		md.WriteString(strings.Join(b.SecondaryKws, " ، ") + "\n")
	}
	md.WriteString("\n## سؤالات متداول (FAQ)\n")
	for _, q := range b.FAQQuestions {
		md.WriteString("- " + q + "\n")
	}
	if len(b.InternalLinks) > 0 {
		md.WriteString("\n## لینک‌سازی داخلی پیشنهادی\n")
		for _, l := range b.InternalLinks {
			md.WriteString("- " + l + "\n")
		}
	}
	return md.String()
}

// --- پارسرهای فایل‌های URL سایت و SERP دستی ---

func normalizeStoreURLRecord(rawURL string, title string, srcName string) (analytics.StoreSiteURLRecord, bool) {
	uStr := strings.TrimSpace(rawURL)
	if uStr == "" {
		return analytics.StoreSiteURLRecord{}, false
	}
	if !strings.HasPrefix(strings.ToLower(uStr), "http://") && !strings.HasPrefix(strings.ToLower(uStr), "https://") {
		if strings.HasPrefix(uStr, "/") {
			uStr = "https://site.local" + uStr
		} else if strings.Contains(uStr, ".") {
			uStr = "https://" + uStr
		} else {
			return analytics.StoreSiteURLRecord{}, false
		}
	}
	parsed, err := url.Parse(uStr)
	if err != nil || parsed.Host == "" {
		return analytics.StoreSiteURLRecord{}, false
	}
	decodedPath, err := url.PathUnescape(parsed.Path)
	if err != nil {
		decodedPath = parsed.Path
	}
	cleanPath := strings.Trim(decodedPath, "/")
	normURL := strings.ToLower(strings.TrimPrefix(parsed.Host, "www.")) + "/" + strings.ToLower(cleanPath)
	pt := category_seo.ClassifySERPPageType(parsed.Host, uStr, title)
	return analytics.StoreSiteURLRecord{
		URL:           strings.TrimSpace(rawURL),
		NormalizedURL: normURL,
		PathSlug:      cleanPath,
		Title:         strings.TrimSpace(title),
		PageType:      pt,
		ImportSource:  srcName,
	}, true
}

func parseSitemapXMLFile(filePath string, srcName string) ([]analytics.StoreSiteURLRecord, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فایل Sitemap: %w", err)
	}
	var sitemap struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(raw, &sitemap); err != nil {
		return nil, fmt.Errorf("فایل XML ساختار معتبر Sitemap ندارد: %w", err)
	}
	out := make([]analytics.StoreSiteURLRecord, 0, len(sitemap.URLs))
	for _, u := range sitemap.URLs {
		if rec, ok := normalizeStoreURLRecord(u.Loc, "", srcName); ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

func parseStoreURLsCSV(filePath string, srcName string) ([]analytics.StoreSiteURLRecord, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("خطا در باز کردن فایل CSV آدرس‌ها: %w", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فایل CSV: %w", err)
	}
	return extractStoreURLsFromRows(rows, srcName), nil
}

func parseStoreURLsXLSX(filePath string, srcName string) ([]analytics.StoreSiteURLRecord, error) {
	f, err := excelize.OpenFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("خطا در باز کردن فایل Excel آدرس‌ها: %w", err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("فایل Excel شیت معتبری ندارد")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, err
	}
	return extractStoreURLsFromRows(rows, srcName), nil
}

func extractStoreURLsFromRows(rows [][]string, srcName string) []analytics.StoreSiteURLRecord {
	if len(rows) == 0 {
		return nil
	}
	urlCol := 0
	titleCol := -1
	startRow := 0

	// بررسی وجود سرستون
	header := rows[0]
	for i, h := range header {
		hl := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		if strings.Contains(hl, "url") || strings.Contains(hl, "address") || strings.Contains(hl, "link") || strings.Contains(hl, "آدرس") || strings.Contains(hl, "لینک") {
			urlCol = i
			startRow = 1
		} else if strings.Contains(hl, "title") || strings.Contains(hl, "عنوان") || strings.Contains(hl, "name") {
			titleCol = i
			startRow = 1
		}
	}

	out := make([]analytics.StoreSiteURLRecord, 0, len(rows))
	for i := startRow; i < len(rows); i++ {
		r := rows[i]
		if urlCol >= len(r) {
			continue
		}
		title := ""
		if titleCol >= 0 && titleCol < len(r) {
			title = r[titleCol]
		}
		if rec, ok := normalizeStoreURLRecord(r[urlCol], title, srcName); ok {
			out = append(out, rec)
		}
	}
	return out
}

func parseSERPCSVFile(filePath string) ([]analytics.SERPResultRecord, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("خطا در باز کردن فایل CSV نتایج SERP: %w", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فایل CSV نتایج SERP: %w", err)
	}
	if len(rows) < 2 {
		return nil, nil
	}

	kwCol, posCol, urlCol, domCol, titleCol, snipCol := 0, 1, 2, -1, 3, -1
	for i, h := range rows[0] {
		hl := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		switch {
		case strings.Contains(hl, "keyword") || strings.Contains(hl, "query") || strings.Contains(hl, "کلیدواژه"):
			kwCol = i
		case strings.Contains(hl, "pos") || strings.Contains(hl, "rank") || strings.Contains(hl, "رتبه"):
			posCol = i
		case strings.Contains(hl, "url") || strings.Contains(hl, "link") || strings.Contains(hl, "آدرس"):
			urlCol = i
		case strings.Contains(hl, "domain") || strings.Contains(hl, "دامنه"):
			domCol = i
		case strings.Contains(hl, "title") || strings.Contains(hl, "عنوان"):
			titleCol = i
		case strings.Contains(hl, "snippet") || strings.Contains(hl, "desc") || strings.Contains(hl, "توضیح"):
			snipCol = i
		}
	}

	getCell := func(row []string, idx int) string {
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	out := make([]analytics.SERPResultRecord, 0, len(rows)-1)
	autoPosByTerm := make(map[string]int)
	for i := 1; i < len(rows); i++ {
		term := getCell(rows[i], kwCol)
		norm := textutil.NormalizePersian(term)
		if norm == "" {
			continue
		}
		pos, _ := strconv.Atoi(getCell(rows[i], posCol))
		if pos <= 0 {
			autoPosByTerm[norm]++
			pos = autoPosByTerm[norm]
		}
		rawURL := getCell(rows[i], urlCol)
		dom := getCell(rows[i], domCol)
		if dom == "" {
			dom = extractDomain(rawURL)
		}
		title := getCell(rows[i], titleCol)
		snip := getCell(rows[i], snipCol)
		out = append(out, analytics.SERPResultRecord{
			QueryTerm:      term,
			NormalizedTerm: norm,
			Position:       pos,
			Domain:         dom,
			URL:            rawURL,
			Title:          title,
			Snippet:        snip,
			PageType:       category_seo.ClassifySERPPageType(dom, rawURL, title),
			SourceType:     "manual_import",
		})
	}
	return out, nil
}

func parseSERPJSONFile(filePath string) ([]analytics.SERPResultRecord, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن فایل JSON نتایج SERP: %w", err)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))

	type flatEntry struct {
		Keyword  string `json:"keyword"`
		Query    string `json:"query"`
		Position int    `json:"position"`
		Rank     int    `json:"rank"`
		Domain   string `json:"domain"`
		URL      string `json:"url"`
		Link     string `json:"link"`
		Title    string `json:"title"`
		Snippet  string `json:"snippet"`
	}

	out := make([]analytics.SERPResultRecord, 0)
	appendItem := func(term string, pos int, dom, link, title, snip string) {
		norm := textutil.NormalizePersian(term)
		if norm == "" {
			return
		}
		if pos <= 0 {
			pos = 1
		}
		if dom == "" {
			dom = extractDomain(link)
		}
		out = append(out, analytics.SERPResultRecord{
			QueryTerm:      strings.TrimSpace(term),
			NormalizedTerm: norm,
			Position:       pos,
			Domain:         dom,
			URL:            strings.TrimSpace(link),
			Title:          strings.TrimSpace(title),
			Snippet:        strings.TrimSpace(snip),
			PageType:       category_seo.ClassifySERPPageType(dom, link, title),
			SourceType:     "manual_import",
		})
	}

	// حالت ۱: آرایه تخت [{keyword, position, url, title}]
	if bytes.HasPrefix(trimmed, []byte("[")) {
		var flat []flatEntry
		if json.Unmarshal(trimmed, &flat) == nil {
			for i, e := range flat {
				term := e.Keyword
				if term == "" {
					term = e.Query
				}
				link := e.URL
				if link == "" {
					link = e.Link
				}
				pos := e.Position
				if pos <= 0 {
					pos = e.Rank
				}
				if pos <= 0 {
					pos = i + 1
				}
				appendItem(term, pos, e.Domain, link, e.Title, e.Snippet)
			}
		}
		if len(out) > 0 {
			return out, nil
		}
	}

	// حالت ۲: فرمت Serper / SerpAPI تک‌کوئری {"searchParameters":{"q":"..."}, "organic":[...]}
	var single struct {
		Query            string `json:"query"`
		Keyword          string `json:"keyword"`
		SearchParameters struct {
			Q string `json:"q"`
		} `json:"searchParameters"`
		Organic        []flatEntry `json:"organic"`
		OrganicResults []flatEntry `json:"organic_results"`
		Results        []flatEntry `json:"results"`
	}
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, fmt.Errorf("خطا در پارس JSON نتایج SERP: %w", err)
	}
	baseTerm := single.Query
	if baseTerm == "" {
		baseTerm = single.Keyword
	}
	if baseTerm == "" {
		baseTerm = single.SearchParameters.Q
	}
	entries := append(single.Organic, single.OrganicResults...)
	entries = append(entries, single.Results...)
	for i, e := range entries {
		term := e.Keyword
		if term == "" {
			term = e.Query
		}
		if term == "" {
			term = baseTerm
		}
		link := e.URL
		if link == "" {
			link = e.Link
		}
		pos := e.Position
		if pos <= 0 {
			pos = e.Rank
		}
		if pos <= 0 {
			pos = i + 1
		}
		appendItem(term, pos, e.Domain, link, e.Title, e.Snippet)
	}
	return out, nil
}

func extractDomain(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}
