package jobs

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/providers"
	"medmarket-intelligence/internal/utils/textutil"
)

const StageKeywordMetricsFetch = "keyword_metrics_fetch"

// JobRunOptions تنظیمات اجرایی هر صف که از طریق Context در اختیار مراحل پردازش قرار می‌گیرد.
type JobRunOptions struct {
	JobID                 int64
	SnapshotID            int64
	ProviderID            string
	GeoScope              string
	Language              string
	CacheTTLHours         int
	MaxKeywordsPerProduct int
}

type jobRunOptionsCtxKey struct{}

// WithJobRunOptions تنظیمات اجرایی Job را به Context متصل می‌کند.
func WithJobRunOptions(ctx context.Context, opts JobRunOptions) context.Context {
	return context.WithValue(ctx, jobRunOptionsCtxKey{}, opts)
}

// JobRunOptionsFromContext تنظیمات اجرایی Job را از Context استخراج می‌کند.
func JobRunOptionsFromContext(ctx context.Context) JobRunOptions {
	if v, ok := ctx.Value(jobRunOptionsCtxKey{}).(JobRunOptions); ok {
		return v
	}
	return JobRunOptions{}
}

type keyLockEntry struct {
	mu   sync.Mutex
	refs int
}

// keywordFlightLocker از ارسال هم‌زمان درخواست تکراری برای یک کلیدواژه مشترک میان Workerها جلوگیری می‌کند.
// با مرتب‌سازی صعودی کلیدها پیش از قفل کردن، امکان Deadlock به‌طور ریاضی صفر است.
type keywordFlightLocker struct {
	mapMu sync.Mutex
	locks map[string]*keyLockEntry
}

func newKeywordFlightLocker() *keywordFlightLocker {
	return &keywordFlightLocker{
		locks: make(map[string]*keyLockEntry),
	}
}

func (l *keywordFlightLocker) LockAll(keys []string) func() {
	if len(keys) == 0 {
		return func() {}
	}

	unique := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			unique = append(unique, k)
		}
	}
	sort.Strings(unique)

	entries := make([]*keyLockEntry, len(unique))
	for i, k := range unique {
		l.mapMu.Lock()
		ent, ok := l.locks[k]
		if !ok {
			ent = &keyLockEntry{}
			l.locks[k] = ent
		}
		ent.refs++
		l.mapMu.Unlock()

		ent.mu.Lock()
		entries[i] = ent
	}

	return func() {
		for i := len(unique) - 1; i >= 0; i-- {
			ent := entries[i]
			k := unique[i]
			ent.mu.Unlock()

			l.mapMu.Lock()
			ent.refs--
			if ent.refs == 0 {
				delete(l.locks, k)
			}
			l.mapMu.Unlock()
		}
	}
}

// MetricsFetchStage مرحله دریافت گروهی متریک‌های کلمات کلیدی با Deduplication مشترک، Rate Limit و Circuit Breaker است.
type MetricsFetchStage struct {
	registry    *providers.Registry
	keywordRepo analytics.KeywordRepository
	historyRepo analytics.HistoryRepository
	guard       *ProviderGuard
	flightLock  *keywordFlightLocker
}

// NewMetricsFetchStage نمونه جدید مرحله دریافت متریک کلمات کلیدی را می‌سازد.
func NewMetricsFetchStage(
	registry *providers.Registry,
	keywordRepo analytics.KeywordRepository,
	historyRepo analytics.HistoryRepository,
	guard *ProviderGuard,
) *MetricsFetchStage {
	if guard == nil {
		guard = NewProviderGuard(2.0)
	}
	return &MetricsFetchStage{
		registry:    registry,
		keywordRepo: keywordRepo,
		historyRepo: historyRepo,
		guard:       guard,
		flightLock:  newKeywordFlightLocker(),
	}
}

func (s *MetricsFetchStage) Name() string {
	return StageKeywordMetricsFetch
}

func (s *MetricsFetchStage) Execute(ctx context.Context, item ops.JobItemView) error {
	opts := JobRunOptionsFromContext(ctx)

	providerID := strings.TrimSpace(opts.ProviderID)
	if providerID == "" {
		providerID = "google_ads"
	}
	language := strings.ToLower(strings.TrimSpace(opts.Language))
	if language == "" {
		language = "all"
	}
	geoScope := strings.TrimSpace(opts.GeoScope)
	if geoScope == "" {
		if language == "all" {
			geoScope = "Global-All"
		} else {
			geoScope = "Global-FA"
		}
	}
	maxKw := opts.MaxKeywordsPerProduct
	if maxKw <= 0 || maxKw > 25 {
		maxKw = 8
	}
	cacheTTL := opts.CacheTTLHours
	if cacheTTL < 0 {
		cacheTTL = 0
	}

	prov, ok := s.registry.Get(providerID)
	if !ok {
		return &StageError{
			Category:  common.ErrCategoryInternalProcessing,
			Code:      "PROVIDER_NOT_FOUND",
			Message:   fmt.Sprintf("منبع داده %q در رجیستری ثبت نشده است.", providerID),
			Retryable: false,
		}
	}
	kwProvider, ok := prov.(providers.KeywordMetricsProvider)
	if !ok {
		return &StageError{
			Category:  common.ErrCategoryInternalProcessing,
			Code:      "PROVIDER_UNSUPPORTED",
			Message:   fmt.Sprintf("منبع داده %q از دریافت متریک کلمات کلیدی پشتیبانی نمی‌کند.", providerID),
			Retryable: false,
		}
	}

	// ۱. خواندن کلمات کلیدی فعال این محصول و انتخاب برترین‌ها بر اساس امتیاز مرتبط بودن
	productKeywords, err := s.keywordRepo.ListByProduct(ctx, item.ProductID, false)
	if err != nil {
		return &StageError{
			Category:  common.ErrCategoryDatabase,
			Code:      "KEYWORD_READ_ERROR",
			Message:   "خطا در خواندن کلمات کلیدی محصول.",
			Technical: err.Error(),
			Retryable: true,
		}
	}
	if len(productKeywords) == 0 {
		return ErrNoData
	}

	sort.Slice(productKeywords, func(i, j int) bool {
		if productKeywords[i].RelevanceScore == productKeywords[j].RelevanceScore {
			return productKeywords[i].KeywordID < productKeywords[j].KeywordID
		}
		return productKeywords[i].RelevanceScore > productKeywords[j].RelevanceScore
	})
	if len(productKeywords) > maxKw {
		productKeywords = productKeywords[:maxKw]
	}

	kwIDs := make([]int64, len(productKeywords))
	lockKeys := make([]string, len(productKeywords))
	for i, kw := range productKeywords {
		kwIDs[i] = kw.KeywordID
		lockKeys[i] = fmt.Sprintf("%s|%s|%d", providerID, geoScope, kw.KeywordID)
	}

	// ۲. قفل هم‌زمانی مرتب‌شده روی کلمات کلیدی همین محصول برای جلوگیری از فراخوانی هم‌زمان تکراری میان Workerها
	unlock := s.flightLock.LockAll(lockKeys)
	defer unlock()

	// ۳. بررسی کش/تاریخچه تازه (در همان Snapshot یا بازه CacheTTLHours)
	freshStatuses, err := s.historyRepo.FindFreshKeywordMetricStatuses(
		ctx,
		kwIDs,
		providerID,
		geoScope,
		cacheTTL,
		opts.SnapshotID,
	)
	if err != nil {
		return &StageError{
			Category:  common.ErrCategoryDatabase,
			Code:      "CACHE_LOOKUP_ERROR",
			Message:   "خطا در بررسی تاریخچه کلمات کلیدی مشترک.",
			Technical: err.Error(),
			Retryable: true,
		}
	}

	missingKeywords := make([]analytics.ProductKeywordView, 0, len(productKeywords))
	missingByNorm := make(map[string]analytics.ProductKeywordView, len(productKeywords))
	missingTerms := make([]string, 0, len(productKeywords))
	availableCount := 0

	for _, kw := range productKeywords {
		if st, isFresh := freshStatuses[kw.KeywordID]; isFresh {
			if st == common.DataStatusAvailable {
				availableCount++
			}
			continue
		}
		missingKeywords = append(missingKeywords, kw)
		missingByNorm[textutil.NormalizePersian(kw.Term)] = kw
		missingTerms = append(missingTerms, kw.Term)
	}

	dedupCount := int64(len(productKeywords) - len(missingKeywords))
	if dedupCount > 0 {
		s.guard.RecordDeduplicated(providerID, dedupCount)
	}

	// اگر تمام کلمات کلیدی این محصول قبلاً در همین صف یا بازه معتبر دریافت شده بودند، صفر درخواست API!
	if len(missingKeywords) == 0 {
		if availableCount == 0 {
			return ErrNoData
		}
		return nil
	}

	// ۴. عبور از Rate Limiter و Circuit Breaker اختصاصی همین Provider
	if err := s.guard.Acquire(ctx, providerID); err != nil {
		return err
	}

	records, fetchErr := kwProvider.FetchKeywordMetrics(ctx, providers.KeywordMetricsRequest{
		Keywords:       missingTerms,
		Language:       language,
		GeoScope:       geoScope,
		IncludeHistory: true,
	})
	if fetchErr != nil {
		s.guard.RecordError(providerID, fetchErr)

		var pErr *providers.ProviderError
		if errors.As(fetchErr, &pErr) {
			return &StageError{
				Category:  pErr.Category,
				Code:      pErr.Code,
				Message:   pErr.Message,
				Technical: pErr.Technical,
				Retryable: pErr.Retryable,
			}
		}
		return &StageError{
			Category:  common.ErrCategoryNetwork,
			Code:      "PROVIDER_FETCH_ERROR",
			Message:   fetchErr.Error(),
			Retryable: true,
		}
	}

	s.guard.RecordSuccess(providerID)

	// ۵. ثبت Append-Only در تاریخچه دیتابیس متصل به SnapshotID همین Job
	var snapPtr *int64
	if opts.SnapshotID > 0 {
		sid := opts.SnapshotID
		snapPtr = &sid
	}

	toSave := make([]analytics.SaveKeywordMetricInput, 0, len(records))
	for _, rec := range records {
		norm := textutil.NormalizePersian(rec.Keyword)
		kwLink, ok := missingByNorm[norm]

		var kwID int64
		kwLang := language
		if ok {
			kwID = kwLink.KeywordID
			kwLang = kwLink.Language
		}

		monthly := make([]analytics.MonthlyVolumeInput, 0, len(rec.MonthlyVolumes))
		for _, mv := range rec.MonthlyVolumes {
			monthly = append(monthly, analytics.MonthlyVolumeInput{
				YearMonth:    mv.YearMonth,
				SearchVolume: mv.SearchVolume,
				DataStatus:   mv.DataStatus,
			})
		}

		if rec.DataStatus == common.DataStatusAvailable {
			availableCount++
		}

		toSave = append(toSave, analytics.SaveKeywordMetricInput{
			KeywordID:          kwID,
			Term:               rec.Keyword,
			Language:           kwLang,
			SnapshotID:         snapPtr,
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

	if _, saveErr := s.historyRepo.SaveKeywordMetricsBatch(ctx, toSave); saveErr != nil {
		return &StageError{
			Category:  common.ErrCategoryDatabase,
			Code:      "METRIC_SAVE_ERROR",
			Message:   "خطا در ذخیره تاریخی متریک‌های دریافت‌شده.",
			Technical: saveErr.Error(),
			Retryable: true,
		}
	}

	if availableCount == 0 {
		return ErrNoData
	}
	return nil
}