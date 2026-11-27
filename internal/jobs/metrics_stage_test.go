package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/providers"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

func setupMetricsStageTestEnv(t *testing.T, adsHandler http.HandlerFunc) (
	*sqlite.Database,
	*sqlite.ProductRepository,
	*sqlite.KeywordRepository,
	*sqlite.HistoryRepository,
	*service.ErrorService,
	*Manager,
) {
	t.Helper()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "data", "metrics_job_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"mock-token","expires_in":3600}`))
	}))
	t.Cleanup(oauthSrv.Close)

	adsSrv := httptest.NewServer(adsHandler)
	t.Cleanup(adsSrv.Close)

	secrets := security.NewMemorySecretStore()
	_ = secrets.Set(security.KeyGoogleAdsDeveloperToken, "dev-tok")
	_ = secrets.Set(security.KeyGoogleAdsClientID, "cid")
	_ = secrets.Set(security.KeyGoogleAdsClientSecret, "csec")
	_ = secrets.Set(security.KeyGoogleAdsRefreshToken, "rtok")
	_ = secrets.Set(security.KeyGoogleAdsCustomerID, "1234567890")

	reg := providers.NewRegistry(secrets)
	reg.Register(providers.NewGoogleAdsProviderWithEndpoints(secrets, adsSrv.Client(), oauthSrv.URL, adsSrv.URL))

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	jobRepo := sqlite.NewJobRepository(db)
	settingsRepo := sqlite.NewSettingsRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	errRepo := sqlite.NewErrorRepository(db)

	appLog, _ := logger.New(logger.Options{LogsDir: filepath.Join(root, "logs"), Store: logRepo})
	t.Cleanup(func() { _ = appLog.Close() })

	errSvc := service.NewErrorService(errRepo, appLog, filepath.Join(root, "exports"))
	kwSvc := service.NewKeywordService(kwRepo, appLog)

	guard := NewProviderGuard(0) // بدون تأخیر مصنوعی در تست
	mgr := NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr.SetHistoryRepository(histRepo)
	mgr.SetProviderGuard(guard)
	mgr.SetRetryBaseDelay(10 * time.Millisecond)

	mgr.RegisterStage(NewCatalogValidationStage(db))
	mgr.RegisterStage(NewAdvancedKeywordExtractStage(kwSvc))
	mgr.RegisterStage(NewMetricsFetchStage(reg, kwRepo, histRepo, guard))

	return db, prodRepo, kwRepo, histRepo, errSvc, mgr
}

// TestMetricsFetchStage_DeduplicatesSharedKeywordsAcross20ConcurrentProducts اثبات می‌کند وقتی ۲۰ محصول
// کلمات کلیدی مشترک دارند، با ۶ Worker هم‌زمان هر کلیدواژه مشترک دقیقاً ۱ بار به API ارسال می‌شود.
func TestMetricsFetchStage_DeduplicatesSharedKeywordsAcross20ConcurrentProducts(t *testing.T) {
	ctx := context.Background()

	var (
		mu              sync.Mutex
		requestedCounts = make(map[string]int)
	)

	adsHandler := func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var reqBody struct {
			Keywords []string `json:"keywords"`
		}
		_ = json.Unmarshal(raw, &reqBody)

		results := make([]map[string]any, 0, len(reqBody.Keywords))
		mu.Lock()
		for _, kw := range reqBody.Keywords {
			requestedCounts[kw]++
			results = append(results, map[string]any{
				"text": kw,
				"keywordMetrics": map[string]any{
					"avgMonthlySearches": "1500",
					"competition":        "LOW",
				},
			})
		}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}

	_, prodRepo, _, histRepo, errSvc, mgr := setupMetricsStageTestEnv(t, adsHandler)

	// درج ۲۰ محصول از یک خانواده (فشارسنج بازویی امرن مدل ۱ تا ۲۰) که کلیدواژه‌های مشترک زیادی دارند
	rows := make([]product.ImportRowInput, 20)
	for i := 0; i < 20; i++ {
		rows[i] = product.ImportRowInput{
			Name:  fmt.Sprintf("دستگاه فشارسنج بازویی امرن مدل M%d", i+1),
			Brand: "Omron",
		}
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۲۰ محصول تست: %v", err)
	}

	job, err := mgr.CreateAndStartJob(ctx, ops.CreateJobRequest{
		JobType:               ops.JobTypeMarketDataFetch,
		ScopeType:             ops.ScopeAll,
		WorkerCount:           6,
		RateLimitPerSec:       0,
		MaxRetries:            1,
		ProviderID:            "google_ads",
		GeoScope:              "Global-All",
		Language:              "all",
		CacheTTLHours:         720,
		MaxKeywordsPerProduct: 6,
	})
	if err != nil {
		t.Fatalf("خطا در شروع Job دریافت متریک‌ها: %v", err)
	}

	if err := mgr.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در انتظار پایان Job: %v", err)
	}

	jobsList, _ := mgr.ListJobs(ctx, 5)
	if len(jobsList) != 1 || jobsList[0].Status != common.StatusCompleted || jobsList[0].CompletedItems != 20 {
		t.Fatalf("تمام ۲۰ محصول باید تکمیل شده باشند: %+v", jobsList)
	}

	// اثبات Deduplication: هیچ کلیدواژه‌ای نباید بیش از ۱ بار به API ارسال شده باشد!
	duplicates := 0
	mu.Lock()
	for kw, count := range requestedCounts {
		if count > 1 {
			duplicates++
			t.Errorf("کلیدواژه مشترک %q به‌جای ۱ بار، %d بار به API ارسال شده است", kw, count)
		}
	}
	mu.Unlock()
	if duplicates > 0 {
		t.Fatalf("تعداد %d کلیدواژه تکراری به API ارسال شد", duplicates)
	}

	stats := mgr.ProviderGuardStats()
	if len(stats) == 0 || stats[0].DeduplicatedSkipped == 0 {
		t.Errorf("باید تعداد چشمگیری درخواست از طریق Deduplication صرفه‌جویی شده باشد: %+v", stats)
	}

	snaps, _ := histRepo.ListSnapshots(ctx, 5)
	if len(snaps) != 1 || snaps[0].Status != common.StatusCompleted {
		t.Errorf("باید دقیقاً ۱ Snapshot تکمیل‌شده برای کل Job ثبت شده باشد: %+v", snaps)
	}

	errSum, _ := errSvc.Summary(ctx)
	if errSum.OpenCount != 0 {
		t.Errorf("نباید هیچ خطایی ثبت شده باشد: %+v", errSum)
	}
}

// TestMetricsFetchStage_QuotaErrorOpensCircuitWithoutLosingLocalCheckpoints اثبات می‌کند در صورت خطای سهمیه API،
// Circuit Breaker مانع هزاران درخواست بی‌نتیجه شده و مراحل محلی استخراج کلمات کلیدی برای همه محصولات حفظ می‌شوند.
func TestMetricsFetchStage_QuotaErrorOpensCircuitWithoutLosingLocalCheckpoints(t *testing.T) {
	ctx := context.Background()
	var httpCalls atomic.Int32

	adsHandler := func(w http.ResponseWriter, r *http.Request) {
		httpCalls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"DAILY_QUOTA_EXCEEDED"}`))
	}

	_, prodRepo, kwRepo, _, errSvc, mgr := setupMetricsStageTestEnv(t, adsHandler)

	rows := make([]product.ImportRowInput, 5)
	for i := 0; i < 5; i++ {
		rows[i] = product.ImportRowInput{
			Name: fmt.Sprintf("پالس اکسیمتر انگشتی شماره %d", i+1),
		}
	}
	_, _ = prodRepo.ImportBatch(ctx, rows)

	job, err := mgr.CreateAndStartJob(ctx, ops.CreateJobRequest{
		JobType:               ops.JobTypeMarketDataFetch,
		ScopeType:             ops.ScopeAll,
		WorkerCount:           1, // یک Worker برای اثبات قطعی باز شدن Circuit Breaker دقیقاً پس از ۱ تماس
		RateLimitPerSec:       0,
		MaxRetries:            1,
		ProviderID:            "google_ads",
		GeoScope:              "Global-All",
		Language:              "all",
		MaxKeywordsPerProduct: 4,
	})
	if err != nil {
		t.Fatalf("خطا در شروع Job: %v", err)
	}
	_ = mgr.WaitJob(ctx, job.ID)

	// فقط ۱ تماس واقعی HTTP باید ارسال شده باشد؛ ۴ محصول بعدی توسط Circuit Breaker بدون تماس HTTP متوقف می‌شوند
	if got := httpCalls.Load(); got != 1 {
		t.Errorf("به دلیل Circuit Breaker باید دقیقاً ۱ تماس HTTP ارسال شده باشد ولی %d تماس ارسال شد", got)
	}

	// اثبات ایزوله‌سازی مراحل محلی: تمام ۵ محصول باید کلمات کلیدی استخراج‌شده خود را حفظ کرده باشند!
	kwStats, _ := kwRepo.GetStats(ctx)
	if kwStats.ProductsWithKeywords != 5 {
		t.Errorf("خطای API خارجی نباید مانع ذخیره مراحل محلی ۵ محصول می‌شد؛ productsWithKeywords=%d", kwStats.ProductsWithKeywords)
	}

	// بررسی وضعیت partially_completed (یعنی مراحل ۱ و ۲ کامل شده و فقط مرحله ۳ مانده است)
	jobsList, _ := mgr.ListJobs(ctx, 5)
	if jobsList[0].PartialItems != 5 {
		t.Errorf("تمام ۵ محصول باید در وضعیت partially_completed باشند: %+v", jobsList[0])
	}

	errSum, _ := errSvc.Summary(ctx)
	if errSum.OpenCount != 5 {
		t.Errorf("خطاها باید در مرکز خطاها ثبت شده باشند: %+v", errSum)
	}
}

// TestMetricsFetchStage_NoDataIsNeverRecordedAsError اثبات می‌کند No Data خطا محسوب نمی‌شود.
func TestMetricsFetchStage_NoDataIsNeverRecordedAsError(t *testing.T) {
	ctx := context.Background()

	adsHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	}

	_, prodRepo, _, _, errSvc, mgr := setupMetricsStageTestEnv(t, adsHandler)
	_, _ = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "محصول بسیار تخصصی بدون جستجو در گوگل"},
	})

	job, err := mgr.CreateAndStartJob(ctx, ops.CreateJobRequest{
		JobType:               ops.JobTypeMarketDataFetch,
		ScopeType:             ops.ScopeAll,
		WorkerCount:           2,
		RateLimitPerSec:       0,
		ProviderID:            "google_ads",
		GeoScope:              "Global-All",
		Language:              "all",
		MaxKeywordsPerProduct: 3,
	})
	if err != nil {
		t.Fatalf("خطا در شروع Job: %v", err)
	}
	_ = mgr.WaitJob(ctx, job.ID)

	jobsList, _ := mgr.ListJobs(ctx, 5)
	if jobsList[0].Status != common.StatusCompleted || jobsList[0].NoDataItems != 1 || jobsList[0].FailedItems != 0 {
		t.Fatalf("وضعیت No Data نادرست ثبت شده است: %+v", jobsList[0])
	}

	errSum, _ := errSvc.Summary(ctx)
	if errSum.OpenCount != 0 {
		t.Errorf("No Data هرگز نباید در مرکز خطاها ثبت شود: %+v", errSum)
	}
}