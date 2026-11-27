package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/jobs"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/providers"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

type countingStageWrapper struct {
	inner     jobs.StageHandler
	onExecute func()
}

func (c *countingStageWrapper) Name() string { return c.inner.Name() }
func (c *countingStageWrapper) Execute(ctx context.Context, item ops.JobItemView) error {
	err := c.inner.Execute(ctx, item)
	if c.onExecute != nil {
		c.onExecute()
	}
	return err
}

func newMockGoogleAdsServers(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *httptest.Server, *security.MemorySecretStore) {
	t.Helper()
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"mock-scale-token","expires_in":3600}`))
	}))
	t.Cleanup(oauthSrv.Close)

	adsSrv := httptest.NewServer(handler)
	t.Cleanup(adsSrv.Close)

	secrets := security.NewMemorySecretStore()
	_ = secrets.Set(security.KeyGoogleAdsDeveloperToken, "dev-scale-tok")
	_ = secrets.Set(security.KeyGoogleAdsClientID, "cid-scale")
	_ = secrets.Set(security.KeyGoogleAdsClientSecret, "csec-scale")
	_ = secrets.Set(security.KeyGoogleAdsRefreshToken, "rtok-scale")
	_ = secrets.Set(security.KeyGoogleAdsCustomerID, "1234567890")
	return oauthSrv, adsSrv, secrets
}

// TestPhase2_Full4StagePipeline_ExtractMetricsScoreAndTrends کل خط لوله ۴مرحله‌ای مرحله دوم را
// (catalog_validate -> keyword_extract -> keyword_metrics_fetch -> demand_score_calc) روی ۳۰ محصول تست می‌کند.
func TestPhase2_Full4StagePipeline_ExtractMetricsScoreAndTrends(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "data", "full4stage.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	adsHandler := func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var reqBody struct {
			Keywords []string `json:"keywords"`
		}
		_ = json.Unmarshal(raw, &reqBody)

		months := []string{"JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER", "OCTOBER", "NOVEMBER", "DECEMBER"}
		results := make([]map[string]any, 0, len(reqBody.Keywords))
		for _, kw := range reqBody.Keywords {
			mv := make([]map[string]any, 12)
			for i, m := range months {
				mv[i] = map[string]any{
					"year":            "2026",
					"month":           m,
					"monthlySearches": fmt.Sprintf("%d", 1200+i*150),
				}
			}
			results = append(results, map[string]any{
				"text": kw,
				"keywordMetrics": map[string]any{
					"avgMonthlySearches":   "2025",
					"competition":          "LOW",
					"competitionIndex":     "32",
					"monthlySearchVolumes": mv,
				},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}

	oauthSrv, adsSrv, secrets := newMockGoogleAdsServers(t, adsHandler)
	reg := providers.NewRegistry(secrets)
	reg.Register(providers.NewGoogleAdsProviderWithEndpoints(secrets, adsSrv.Client(), oauthSrv.URL, adsSrv.URL))

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	jobRepo := sqlite.NewJobRepository(db)
	settingsRepo := sqlite.NewSettingsRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	errRepo := sqlite.NewErrorRepository(db)

	appLog, _ := logger.New(logger.Options{LogsDir: filepath.Join(root, "logs"), Store: logRepo})
	defer appLog.Close()

	errSvc := service.NewErrorService(errRepo, appLog, filepath.Join(root, "exports"))
	kwSvc := service.NewKeywordService(kwRepo, appLog)
	brandSvc := service.NewBrandService(brandRepo, appLog)
	trendSvc := service.NewTrendService(trendRepo)
	scoringSvc := service.NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, appLog)
	dashSvc := service.NewDashboardService(db, jobRepo, errRepo, logRepo)

	guard := jobs.NewProviderGuard(0)
	mgr := jobs.NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr.SetHistoryRepository(histRepo)
	mgr.SetProviderGuard(guard)
	mgr.RegisterStage(jobs.NewCatalogValidationStage(db))
	mgr.RegisterStage(jobs.NewAdvancedKeywordExtractStage(kwSvc))
	mgr.RegisterStage(jobs.NewMetricsFetchStage(reg, kwRepo, histRepo, guard))
	mgr.RegisterStage(jobs.NewDemandScoreStage(scoringSvc))

	rows := make([]product.ImportRowInput, 30)
	for i := 0; i < 30; i++ {
		rows[i] = product.ImportRowInput{
			Name:         fmt.Sprintf("دستگاه فشارسنج بازویی دیجیتال امرن مدل %d", i+1),
			Brand:        "Omron",
			CategoryName: "تجهیزات پزشکی خانگی",
		}
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۳۰ محصول: %v", err)
	}

	job, err := mgr.CreateAndStartJob(ctx, ops.CreateJobRequest{
		JobType:               ops.JobTypeMarketDataFetch,
		ScopeType:             ops.ScopeAll,
		WorkerCount:           4,
		RateLimitPerSec:       0,
		MaxRetries:            1,
		Stages:                []string{"catalog_validate", "keyword_extract", jobs.StageKeywordMetricsFetch, jobs.StageDemandScoreCalc},
		ProviderID:            "google_ads",
		GeoScope:              "Global-All",
		Language:              "all",
		CacheTTLHours:         720,
		MaxKeywordsPerProduct: 4,
	})
	if err != nil {
		t.Fatalf("خطا در شروع Job کامل ۴مرحله‌ای: %v", err)
	}
	if err := mgr.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در انتظار پایان Job: %v", err)
	}

	finished, _ := jobRepo.GetJob(ctx, job.ID)
	if finished.Status != common.StatusCompleted || finished.CompletedItems != 30 {
		t.Fatalf("تمام ۳۰ محصول باید تکمیل شده باشند: %+v", finished)
	}

	dash, err := dashSvc.GetOverview(ctx)
	if err != nil || !dash.HasAnalyticsData || dash.RisingProducts != 30 {
		t.Fatalf("داشبورد پس از خط لوله ۴مرحله‌ای باید ۳۰ محصول صعودی و امتیازدار نشان دهد: %+v err=%v", dash, err)
	}
}

// TestPhase2_Scale11000Products_DedupCrashResumeAndAnalytics تست نهایی مقیاس مرحله دوم (زیرمرحله ۲۲):
// ورود ۱۱٬۰۰۰ محصول واقعی -> شروع پردازش مرحله ۲ با Deduplication مشترک -> قطع ناگهانی پس از ۳٬۰۰۰ محصول ->
// بازیابی پس از کرش (بدون شروع خودکار) -> ادامه دستی تا ۱۱٬۰۰۰ محصول -> اثبات صفر درخواست تکراری،
// جداسازی No Data از خطا، امتیازدهی و پایداری حافظه.
func TestPhase2_Scale11000Products_DedupCrashResumeAndAnalytics(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	const (
		totalProducts  = 11000
		crashThreshold = 3000
	)

	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "data", "scale11000_phase2.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس مقیاس ۱۱۰۰۰: %v", err)
	}
	defer db.Close()

	// Mock Google Ads API با شمارش دقیق هر کلیدواژه برای اثبات Deduplication صددرصدی حتی پس از Crash & Resume
	var (
		reqMu           sync.Mutex
		requestedCounts = make(map[string]int)
		totalHTTPBatches atomic.Int64
	)

	adsHandler := func(w http.ResponseWriter, r *http.Request) {
		totalHTTPBatches.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var reqBody struct {
			Keywords []string `json:"keywords"`
		}
		_ = json.Unmarshal(raw, &reqBody)

		months := []string{"MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER", "OCTOBER"}
		results := make([]map[string]any, 0, len(reqBody.Keywords))

		reqMu.Lock()
		for _, kw := range reqBody.Keywords {
			requestedCounts[kw]++

			// دسته محصولات بدون جستجو -> No Data واقعی (نباید در مرکز خطاها ثبت شود)
			if kw == "تجهیز فوق تخصصی بدون جستجو" {
				continue
			}

			mv := make([]map[string]any, len(months))
			for i, m := range months {
				mv[i] = map[string]any{
					"year":            "2026",
					"month":           m,
					"monthlySearches": fmt.Sprintf("%d", 1000+i*120),
				}
			}
			results = append(results, map[string]any{
				"text": kw,
				"keywordMetrics": map[string]any{
					"avgMonthlySearches":   "1300",
					"competition":          "MEDIUM",
					"competitionIndex":     "48",
					"monthlySearchVolumes": mv,
				},
			})
		}
		reqMu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}

	oauthSrv, adsSrv, secrets := newMockGoogleAdsServers(t, adsHandler)
	reg := providers.NewRegistry(secrets)
	reg.Register(providers.NewGoogleAdsProviderWithEndpoints(secrets, adsSrv.Client(), oauthSrv.URL, adsSrv.URL))

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	jobRepo := sqlite.NewJobRepository(db)
	settingsRepo := sqlite.NewSettingsRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	errRepo := sqlite.NewErrorRepository(db)

	appLog, _ := logger.New(logger.Options{LogsDir: filepath.Join(root, "logs"), Store: logRepo})
	defer appLog.Close()

	errSvc := service.NewErrorService(errRepo, appLog, filepath.Join(root, "exports"))
	brandSvc := service.NewBrandService(brandRepo, appLog)
	trendSvc := service.NewTrendService(trendRepo)
	scoringSvc := service.NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, appLog)
	dashSvc := service.NewDashboardService(db, jobRepo, errRepo, logRepo)

	// ۱. ساخت و ورود ۱۱٬۰۰۰ محصول تجهیزات پزشکی (۲۲۰ عنوان واقعی در ۵۰ منبع/تامین‌کننده مختلف + ۵۰۰ محصول No Data)
	startedImport := time.Now()
	brands := []string{"Omron", "Beurer", "Yuwell", "Microlife", "Rossmax"}
	categories := []string{"تجهیزات خانگی", "تجهیزات تنفسی", "تجهیزات تشخیصی", "تجهیزات بیمارستانی"}

	rows := make([]product.ImportRowInput, totalProducts)
	for i := 0; i < totalProducts; i++ {
		if i < 500 {
			rows[i] = product.ImportRowInput{
				Name:         "تجهیز فوق تخصصی بدون جستجو",
				Brand:        "",
				CategoryName: "تجهیزات تخصصی",
				SourceSite:   fmt.Sprintf("supplier%d.ir", (i%20)+1),
			}
			continue
		}
		templateIdx := (i - 500) % 210
		b := brands[templateIdx%len(brands)]
		c := categories[templateIdx%len(categories)]
		rows[i] = product.ImportRowInput{
			Name:         fmt.Sprintf("دستگاه فشارسنج بازویی %s سری %d", b, templateIdx+1),
			Brand:        b,
			CategoryName: c,
			SourceSite:   fmt.Sprintf("medsite%d.ir", (i%25)+1),
		}
	}
	impRes, err := prodRepo.ImportBatch(ctx, rows)
	if err != nil || impRes.ImportedCount != totalProducts {
		t.Fatalf("خطا در ورود ۱۱٬۰۰۰ محصول: res=%+v err=%v", impRes, err)
	}
	importElapsed := time.Since(startedImport)

	// ۲. اجرای اول تا مرز ۳٬۰۰۰ محصول و شبیه‌سازی قطع ناگهانی
	startedRun1 := time.Now()
	guard1 := jobs.NewProviderGuard(0)
	mgr1 := jobs.NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr1.SetHistoryRepository(histRepo)
	mgr1.SetProviderGuard(guard1)
	mgr1.SetRetryBaseDelay(10 * time.Millisecond)

	var processedCounter atomic.Int32
	var crashOnce sync.Once

	mgr1.RegisterStage(&countingStageWrapper{
		inner: jobs.NewCatalogValidationStage(db),
		onExecute: func() {
			if processedCounter.Add(1) >= crashThreshold {
				crashOnce.Do(func() {
					go mgr1.StopAllForShutdown()
				})
			}
		},
	})
	mgr1.RegisterStage(jobs.NewLocalKeywordSeedStage(db))
	mgr1.RegisterStage(jobs.NewMetricsFetchStage(reg, kwRepo, histRepo, guard1))

	job, err := mgr1.CreateAndStartJob(ctx, ops.CreateJobRequest{
		Title:                 "تست مقیاس ۱۱٬۰۰۰ محصول مرحله دوم",
		JobType:               ops.JobTypeMarketDataFetch,
		ScopeType:             ops.ScopeAll,
		WorkerCount:           8,
		RateLimitPerSec:       0,
		MaxRetries:            1,
		Stages:                []string{"catalog_validate", "local_keyword_seed", jobs.StageKeywordMetricsFetch},
		ProviderID:            "google_ads",
		GeoScope:              "Global-All",
		Language:              "all",
		CacheTTLHours:         720,
		MaxKeywordsPerProduct: 2,
	})
	if err != nil {
		t.Fatalf("خطا در شروع Job مقیاس ۱۱۰۰۰: %v", err)
	}
	if err := mgr1.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در انتظار توقف بخش اول: %v", err)
	}

	pausedState, _ := jobRepo.GetJob(ctx, job.ID)
	if pausedState.CompletedItems < crashThreshold-100 || pausedState.CompletedItems >= totalProducts {
		t.Fatalf("توقف باید حوالی %d محصول انجام شده باشد؛ completed=%d", crashThreshold, pausedState.CompletedItems)
	}

	// شبیه‌سازی کرش واقعی (ماندن Job و ۱۵ آیتم در وضعیت running)
	_, _ = db.DB().ExecContext(ctx, "UPDATE jobs SET status = 'running' WHERE id = ?;", job.ID)
	_, _ = db.DB().ExecContext(ctx, `
		UPDATE job_items SET status = 'running'
		WHERE id IN (SELECT id FROM job_items WHERE job_id = ? AND status = 'pending' LIMIT 15);
	`, job.ID)

	// ۳. راه‌اندازی مجدد با Manager جدید، بازیابی کرش و ادامه دستی تا ۱۱٬۰۰۰ محصول
	guard2 := jobs.NewProviderGuard(0)
	mgr2 := jobs.NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr2.SetHistoryRepository(histRepo)
	mgr2.SetProviderGuard(guard2)
	mgr2.RegisterStage(jobs.NewCatalogValidationStage(db))
	mgr2.RegisterStage(jobs.NewLocalKeywordSeedStage(db))
	mgr2.RegisterStage(jobs.NewMetricsFetchStage(reg, kwRepo, histRepo, guard2))

	recReport, err := mgr2.RecoverOnStartup(ctx)
	if err != nil || recReport.RecoveredJobs != 1 || recReport.ResetItems != 15 {
		t.Fatalf("گزارش بازیابی پس از کرش نادرست است: %+v err=%v", recReport, err)
	}

	afterRecJob, _ := jobRepo.GetJob(ctx, job.ID)
	if afterRecJob.Status != common.StatusPaused {
		t.Fatalf("پس از کرش نباید اجرای خودکار شروع شود؛ وضعیت باید paused باشد ولی %s است", afterRecJob.Status)
	}

	if _, err := mgr2.ResumeJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در ResumeJob: %v", err)
	}
	if err := mgr2.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در WaitJob پس از Resume: %v", err)
	}
	pipelineElapsed := time.Since(startedRun1)

	// ۴. راستی‌آزمایی نهایی مقیاس، Deduplication، No Data و خطاها
	finalJob, err := jobRepo.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("خطا در خواندن Job نهایی: %v", err)
	}
	if finalJob.Status != common.StatusCompleted || finalJob.CompletedItems != totalProducts {
		t.Fatalf("باید تمام ۱۱٬۰۰۰ محصول تکمیل شده باشند: %+v", finalJob)
	}
	if finalJob.NoDataItems != 500 || finalJob.FailedItems != 0 {
		t.Fatalf("انتظار ۵۰۰ محصول No Data و ۰ خطا بود: noData=%d failed=%d", finalJob.NoDataItems, finalJob.FailedItems)
	}

	// اثبات Deduplication صددرصدی حتی در مرز Crash & Resume
	duplicateKeywords := 0
	reqMu.Lock()
	uniqueRequested := len(requestedCounts)
	for kw, cnt := range requestedCounts {
		if cnt > 1 {
			duplicateKeywords++
			t.Errorf("کلیدواژه %q به جای ۱ بار، %d بار به API ارسال شده است", kw, cnt)
		}
	}
	reqMu.Unlock()
	if duplicateKeywords > 0 {
		t.Fatalf("تعداد %d کلیدواژه بیش از یک بار استعلام شده‌اند", duplicateKeywords)
	}

	totalDedupSkipped := int64(0)
	for _, st := range guard1.Stats() {
		totalDedupSkipped += st.DeduplicatedSkipped
	}
	for _, st := range guard2.Stats() {
		totalDedupSkipped += st.DeduplicatedSkipped
	}
	if totalDedupSkipped < 10000 {
		t.Errorf("انتظار صرفه‌جویی بالای ۱۰٬۰۰۰ درخواست توسط Deduplication بود ولی %d شد", totalDedupSkipped)
	}

	// ۵. اجرای نمونه امتیازدهی پایه و داشبورد روی بانک ۱۱٬۰۰۰ محصولی
	scoreRes, err := scoringSvc.ScoreProductsBatch(ctx, true, 100)
	if err != nil || scoreRes.ScoredCount == 0 {
		t.Fatalf("امتیازدهی پایه روی بانک ۱۱٬۰۰۰ محصولی ناموفق بود: %+v err=%v", scoreRes, err)
	}

	dash, err := dashSvc.GetOverview(ctx)
	if err != nil || dash.TotalProducts != totalProducts || dash.ProcessedProducts != totalProducts {
		t.Fatalf("آمار داشبورد روی ۱۱٬۰۰۰ محصول تطابق ندارد: %+v err=%v", dash, err)
	}

	errSum, err := errSvc.Summary(ctx)
	if err != nil || errSum.OpenCount != 0 {
		t.Fatalf("نباید هیچ خطای بازی ثبت شده باشد: %+v err=%v", errSum, err)
	}

	// ۶. ثبت گزارش شفاف سرعت و مصرف حافظه
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	heapMB := float64(mem.HeapAlloc) / (1024 * 1024)
	t.Logf(
		"گزارش مقیاس ۱۱٬۰۰۰ محصول | ورود: %v | کل خط لوله (شامل کرش در ۳۰۰۰ + Resume): %v | کلیدواژه‌های یکتای ارسالی به API: %d | تماس‌های HTTP: %d | صرفه‌جویی Deduplication: %d | حافظه Heap فعلی: %.1f MB",
		importElapsed.Round(time.Millisecond),
		pipelineElapsed.Round(time.Millisecond),
		uniqueRequested,
		totalHTTPBatches.Load(),
		totalDedupSkipped,
		heapMB,
	)

	// بررسی سلامت مصرف حافظه (کمتر از ۵۱۲ مگابایت برای ۱۱٬۰۰۰ محصول)
	if heapMB > 512 {
		t.Errorf("مصرف حافظه بیش از حد انتظار است: %.1f MB", heapMB)
	}

	// بررسی سلامت Snapshot متصل به Job
	snaps, _ := histRepo.ListSnapshots(ctx, 5)
	if len(snaps) != 1 || snaps[0].Status != common.StatusCompleted {
		t.Errorf("اسنپ‌شات Job مقیاس ۱۱۰۰۰ باید در وضعیت completed ثبت شده باشد: %+v", snaps)
	}

	// بررسی یکپارچگی آمار برندها
	brandRes, err := brandSvc.ListBrandAnalytics(ctx, analytics.BrandListQuery{Limit: 20})
	if err != nil || brandRes.TotalBrands < 5 {
		t.Errorf("لیست برندهای کاتالوگ ۱۱۰۰۰ محصولی ناقص است: total=%d err=%v", brandRes.TotalBrands, err)
	}
}