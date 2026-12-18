package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/config"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	domainreport "medmarket-intelligence/internal/domain/report"
	"medmarket-intelligence/internal/domain/stocking"
	"medmarket-intelligence/internal/jobs"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/netproxy"
	"medmarket-intelligence/internal/providers"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

const (
	AppName    = "MedMarket Intelligence"
	AppVersion = "1.1.0"
	PhaseName  = "نسخه عملیاتی پیشرفته (پروکسی شبکه، مدیریت کلیدها و اتوماسیون هوشمند)"
	Substep    = "مرحله ۱ اصلاحات: پروکسی HTTP/SOCKS5، بازیابی حذف داده و مشاهده/خروجی کلیدها"
)

// EventEmitter قرارداد تزریق‌پذیر برای ارسال رویدادهای زنده به لایه UI (جداسازی از Wails در تست‌ها).
type EventEmitter func(ctx context.Context, eventName string, optionalData ...interface{})

// SystemInfo اطلاعات واقعی محیط اجرا و وضعیت فعلی نرم‌افزار را به رابط کاربری می‌دهد.
type SystemInfo struct {
	AppName    string `json:"appName"`
	Version    string `json:"version"`
	Phase      string `json:"phase"`
	Substep    string `json:"substep"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	GoVersion  string `json:"goVersion"`
	DataDir    string `json:"dataDir"`
	LogsDir    string `json:"logsDir"`
	BackupsDir string `json:"backupsDir"`
	StartedAt  string `json:"startedAt"`
}

// PingResponse پاسخ بررسی زنده بودن ارتباط میان React و هسته Go است.
type PingResponse struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

// GoogleAdsFetchRequest ورودی استعلام مستقیم اختیاری از Google Ads API (در محدوده‌های شفاف Global-All و Global-FA).
type GoogleAdsFetchRequest struct {
	Keywords       []string `json:"keywords"`
	Language       string   `json:"language"` // "all" | "fa" | "en"
	GeoScope       string   `json:"geoScope"` // "Global-All" | "Global-FA"
	IncludeHistory bool     `json:"includeHistory"`
	ScopeSummary   string   `json:"scopeSummary"`
}

// App پل ارتباطی اصلی میان رابط کاربری Wails و سرویس‌های هسته Go است.
type App struct {
	ctx                 context.Context
	paths               config.AppPaths
	db                  *sqlite.Database
	logger              *logger.Logger
	secretStore         security.SecretStore
	proxyRepo           ops.ProxyRepository
	proxyManager        *netproxy.Manager
	providerRegistry    *providers.Registry
	providerGuard       *jobs.ProviderGuard
	eventEmitter        EventEmitter
	productRepo         product.Repository
	categoryRepo        product.CategoryRepository
	brandMasterRepo     product.BrandMasterRepository
	dedupRepo           product.DedupRepository
	keywordRepo         analytics.KeywordRepository
	historyRepo         analytics.HistoryRepository
	brandRepo           analytics.BrandRepository
	trendRepo           analytics.TrendRepository
	scoringRepo         analytics.ScoringRepository
	intelligenceRepo    analytics.IntelligenceRepository
	aiRepo              domainai.Repository
	reportRepo          domainreport.Repository
	stockingRepo        stocking.Repository
	logRepo             ops.LogRepository
	errorRepo           ops.ErrorRepository
	jobRepo             ops.JobRepository
	settingsRepo        ops.SettingsRepository
	importService       *service.ImportService
	dedupService        *service.DedupService
	exportService       *service.ExportService
	backupService       *service.BackupService
	logService          *service.LogService
	errorService        *service.ErrorService
	dashboardService    *service.DashboardService
	keywordService      *service.KeywordService
	brandService        *service.BrandService
	trendService        *service.TrendService
	scoringService        *service.ScoringService
	intelligenceService   *service.MarketIntelligenceService
	categorySEOService    *service.CategorySEOService
	aiService             *service.AIService
	catalogCleanerSvc     *service.CatalogCleanerService
	catalogCategorizerSvc *service.CatalogCategorizerService
	aiBrandExtractorSvc   *service.AIBrandExtractorService
	dedupAISvc            *service.DedupAIService
	reportService       *service.ReportService
	stockingService     *service.StockingService
	marketDataImportSvc     *service.MarketDataImportService
	externalBundleImportSvc *service.ExternalBundleImportService
	jobManager              *jobs.Manager
	startedAt           time.Time
}

// NewApp نمونه جدیدی از اپلیکیشن را همراه با تمام مخازن، سرویس‌ها، ProxyManager، ProviderGuard و Worker Pool مقداردهی می‌کند.
func NewApp(paths config.AppPaths, db *sqlite.Database) *App {
	productRepo := sqlite.NewProductRepository(db)
	categoryRepo := sqlite.NewCategoryRepository(db)
	brandMasterRepo := sqlite.NewBrandMasterRepository(db)
	categorizerStateRepo := sqlite.NewCategorizerStateRepository(db)
	categorySEORepo := sqlite.NewCategorySEORepository(db)
	dedupRepo := sqlite.NewDedupRepository(db)
	keywordRepo := sqlite.NewKeywordRepository(db)
	historyRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)
	intelligenceRepo := sqlite.NewIntelligenceRepository(db)
	aiRepo := sqlite.NewAIRepository(db)
	reportRepo := sqlite.NewReportRepository(db)
	stockingRepo := sqlite.NewStockingRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	errorRepo := sqlite.NewErrorRepository(db)
	jobRepo := sqlite.NewJobRepository(db)
	settingsRepo := sqlite.NewSettingsRepository(db)
	proxyRepo := sqlite.NewProxyRepository(db)

	appLogger, _ := logger.New(logger.Options{
		LogsDir: paths.LogsDir,
		Store:   logRepo,
	})

	secretStore, err := security.NewDefaultSecretStore(paths.DataDir)
	if err != nil {
		secretStore = security.NewMemorySecretStore()
	}

	initialProxyCfg, pErr := proxyRepo.GetProxyConfig(context.Background())
	if pErr != nil {
		initialProxyCfg = ops.DefaultProxyConfig()
	}
	proxyMgr := netproxy.NewManager(initialProxyCfg)

	providerReg := providers.NewRegistry(secretStore)
	providerReg.SetHTTPClient(proxyMgr.NewHTTPClient(35 * time.Second))
	providerGuard := jobs.NewProviderGuard(2.0)

	importSvc := service.NewImportService(productRepo)
	dedupSvc := service.NewDedupService(dedupRepo)
	exportSvc := service.NewExportService(productRepo, paths.ExportsDir)
	backupSvc := service.NewBackupService(db, paths.BackupsDir, paths.TempDir, AppVersion)
	logSvc := service.NewLogService(logRepo, paths.ExportsDir)
	errorSvc := service.NewErrorService(errorRepo, appLogger, paths.ExportsDir)
	dashboardSvc := service.NewDashboardService(db, jobRepo, errorRepo, logRepo)
	keywordSvc := service.NewKeywordService(keywordRepo, appLogger)
	brandSvc := service.NewBrandService(brandRepo, appLogger)
	trendSvc := service.NewTrendService(trendRepo)
	scoringSvc := service.NewScoringService(scoringRepo, keywordRepo, trendSvc, brandSvc, appLogger)
	intelligenceSvc := service.NewMarketIntelligenceService(intelligenceRepo, trendSvc)
	aiSvc := service.NewAIService(aiRepo, productRepo, scoringRepo, keywordRepo, trendSvc, brandSvc, secretStore, appLogger)
	aiSvc.SetHTTPClient(proxyMgr.NewHTTPClient(65 * time.Second))
	catalogCleanerSvc := service.NewCatalogCleanerService(productRepo, aiSvc, paths.ExportsDir, appLogger)
	catalogCategorizerSvc := service.NewCatalogCategorizerService(productRepo, categoryRepo, aiSvc, appLogger)
	catalogCategorizerSvc.SetBrandAndStateRepos(brandMasterRepo, categorizerStateRepo)
	aiBrandExtractorSvc := service.NewAIBrandExtractorService(brandMasterRepo, aiSvc, appLogger)
	categorySEOSvc := service.NewCategorySEOService(categorySEORepo, categoryRepo, secretStore, proxyMgr, aiSvc, appLogger)
	categorySEOSvc.SetMarketDataPipeline(providerReg, historyRepo, providerGuard)
	dedupAISvc := service.NewDedupAIService(dedupRepo, aiSvc, appLogger)
	reportSvc := service.NewReportService(reportRepo, intelligenceSvc, aiSvc, paths.ExportsDir, appLogger)
	marketImportSvc := service.NewMarketDataImportService(historyRepo, appLogger)
	externalBundleSvc := service.NewExternalBundleImportService(db, historyRepo, scoringSvc, appLogger)

	jobMgr := jobs.NewManager(jobRepo, settingsRepo, errorSvc, appLogger)
	jobMgr.SetHistoryRepository(historyRepo)
	jobMgr.SetProviderGuard(providerGuard)
	jobMgr.RegisterStage(jobs.NewCatalogValidationStage(db))
	jobMgr.RegisterStage(jobs.NewLocalKeywordSeedStage(db))
	jobMgr.RegisterStage(jobs.NewAdvancedKeywordExtractStage(keywordSvc))
	jobMgr.RegisterStage(jobs.NewMetricsFetchStage(providerReg, keywordRepo, historyRepo, providerGuard))
	jobMgr.RegisterStage(jobs.NewDemandScoreStage(scoringSvc))
	stockingSvc := service.NewStockingService(stockingRepo, paths.ExportsDir, appLogger)

	return &App{
		paths:               paths,
		db:                  db,
		logger:              appLogger,
		secretStore:         secretStore,
		proxyRepo:           proxyRepo,
		proxyManager:        proxyMgr,
		providerRegistry:    providerReg,
		providerGuard:       providerGuard,
		productRepo:         productRepo,
		categoryRepo:        categoryRepo,
		dedupRepo:           dedupRepo,
		keywordRepo:         keywordRepo,
		historyRepo:         historyRepo,
		brandRepo:           brandRepo,
		brandMasterRepo:     brandMasterRepo,
		trendRepo:           trendRepo,
		scoringRepo:         scoringRepo,
		intelligenceRepo:    intelligenceRepo,
		aiRepo:              aiRepo,
		reportRepo:          reportRepo,
		stockingRepo:        stockingRepo,
		logRepo:             logRepo,
		errorRepo:           errorRepo,
		jobRepo:             jobRepo,
		settingsRepo:        settingsRepo,
		importService:       importSvc,
		dedupService:        dedupSvc,
		exportService:       exportSvc,
		backupService:       backupSvc,
		logService:          logSvc,
		errorService:        errorSvc,
		dashboardService:    dashboardSvc,
		keywordService:      keywordSvc,
		brandService:        brandSvc,
		trendService:        trendSvc,
		scoringService:      scoringSvc,
		intelligenceService: intelligenceSvc,
		categorySEOService:  categorySEOSvc,
		aiService:           aiSvc,
		catalogCleanerSvc:     catalogCleanerSvc,
		catalogCategorizerSvc: catalogCategorizerSvc,
		aiBrandExtractorSvc:   aiBrandExtractorSvc,
		dedupAISvc:            dedupAISvc,
		reportService:       reportSvc,
		stockingService:     stockingSvc,
		marketDataImportSvc:     marketImportSvc,
		externalBundleImportSvc: externalBundleSvc,
		jobManager:          jobMgr,
		startedAt:           time.Now().UTC(),
	}
}

func (a *App) SetSecretStore(store security.SecretStore) {
	if store == nil {
		return
	}
	a.secretStore = store
	a.providerRegistry = providers.NewRegistry(store)
	if a.proxyManager != nil {
		a.providerRegistry.SetHTTPClient(a.proxyManager.NewHTTPClient(35 * time.Second))
	}
	if a.aiService != nil {
		a.aiService.SetSecretStore(store)
	}
	if a.categorySEOService != nil {
		a.categorySEOService.SetSecretStore(store)
		a.categorySEOService.SetProviderRegistry(a.providerRegistry)
	}
	if a.jobManager != nil {
		a.jobManager.RegisterStage(jobs.NewMetricsFetchStage(a.providerRegistry, a.keywordRepo, a.historyRepo, a.providerGuard))
	}
}

func (a *App) SetEventEmitter(emitter EventEmitter) {
	a.eventEmitter = emitter
}

func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx

	if a.eventEmitter != nil {
		emitter := a.eventEmitter
		if a.logger != nil {
			a.logger.SetLiveEmitter(func(entry ops.SystemLog) {
				if a.ctx != nil {
					emitter(a.ctx, "system:log", entry)
				}
			})
		}
		if a.jobManager != nil {
			a.jobManager.SetProgressEmitter(func(evt ops.JobProgressEvent) {
				if a.ctx != nil {
					emitter(a.ctx, "jobs:progress", evt)
				}
			})
		}
	}

	if a.jobManager != nil {
		_, _ = a.jobManager.RecoverOnStartup(ctx)
	}

	if a.logger != nil {
		a.logger.Log(ctx, logger.Entry{
			Level:         common.LogLevelInfo,
			OperationID:   fmt.Sprintf("boot-%d", time.Now().Unix()),
			Module:        "app_lifecycle",
			RequestType:   "startup",
			RequestStatus: "success",
			Message:       "نرم‌افزار MedMarket Intelligence با موفقیت راه‌اندازی شد.",
			Details: map[string]any{
				"version":     AppVersion,
				"os":          runtime.GOOS,
				"arch":        runtime.GOARCH,
				"goVersion":   runtime.Version(),
				"secretVault": a.secretStore.BackendName(),
				"proxyRoute":  a.proxyManager.RouteLabel(),
			},
		})
	}
}

func (a *App) Shutdown(ctx context.Context) {
	if a.jobManager != nil {
		a.jobManager.SetProgressEmitter(nil)
		a.jobManager.StopAllForShutdown()
	}
	if a.logger != nil {
		a.logger.SetLiveEmitter(nil)
		a.logger.Info(ctx, "app_lifecycle", "بستن ایمن نرم‌افزار MedMarket Intelligence انجام شد.", nil)
		_ = a.logger.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

func (a *App) runtimeCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) GetSystemInfo() SystemInfo {
	return SystemInfo{
		AppName:    AppName,
		Version:    AppVersion,
		Phase:      PhaseName,
		Substep:    Substep,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		GoVersion:  runtime.Version(),
		DataDir:    a.paths.DataDir,
		LogsDir:    a.paths.LogsDir,
		BackupsDir: a.paths.BackupsDir,
		StartedAt:  a.startedAt.Format(time.RFC3339),
	}
}

func (a *App) GetDatabaseStatus() (sqlite.DatabaseStatus, error) {
	return a.db.Status(a.runtimeCtx())
}

func (a *App) GetDashboardOverview() (service.DashboardOverview, error) {
	return a.dashboardService.GetOverview(a.runtimeCtx())
}

func (a *App) Ping() PingResponse {
	res := PingResponse{
		Status:    "ok",
		Message:   "ارتباط با هسته Go و لایه دیتابیس برقرار است.",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	if a.logger != nil {
		a.logger.Log(a.runtimeCtx(), logger.Entry{
			Level:         common.LogLevelDebug,
			Module:        "health_check",
			RequestType:   "ping",
			RequestStatus: "success",
			Message:       "بررسی زنده سلامت ارتباط هسته Go و رابط کاربری موفق بود.",
		})
	}
	return res
}

// --- هوش بازار: ۱۰۰ محصول برتر، فرصت‌های جدید و مقایسه گروهی ۲ تا ۱۰ محصول ---

func (a *App) GetTopProducts(query analytics.TopProductsQuery) (analytics.TopProductsResult, error) {
	return a.intelligenceService.GetTopProducts(a.runtimeCtx(), query)
}

func (a *App) DetectMarketOpportunities(query analytics.OpportunityQuery) (analytics.OpportunityResult, error) {
	return a.intelligenceService.DetectMarketOpportunities(a.runtimeCtx(), query)
}

func (a *App) CompareProducts(productIDs []int64) (analytics.ProductComparisonResult, error) {
	return a.intelligenceService.CompareProducts(a.runtimeCtx(), productIDs)
}

// --- موتور امتیازدهی، Business Opportunity Score و مدیریت نسخه‌ها ---

func (a *App) ScoreProduct(productID int64) (analytics.ProductScoreResult, error) {
	return a.scoringService.ScoreProduct(a.runtimeCtx(), productID, nil)
}

func (a *App) ScoreProductsBatch(onlyWithMarketData bool, limit int) (analytics.BatchScoringResult, error) {
	return a.scoringService.ScoreProductsBatch(a.runtimeCtx(), onlyWithMarketData, limit)
}

func (a *App) GetLatestProductScore(productID int64) (*analytics.ProductScoreResult, error) {
	return a.scoringService.GetLatestProductScore(a.runtimeCtx(), productID)
}

func (a *App) ListProductScoreHistory(productID int64, limit int) ([]analytics.ProductScoreResult, error) {
	return a.scoringService.ListProductScoreHistory(a.runtimeCtx(), productID, limit)
}

func (a *App) GetActiveScoringVersion() (analytics.ScoringVersionConfig, error) {
	return a.scoringService.GetActiveScoringVersion(a.runtimeCtx())
}

func (a *App) ListScoringVersions() ([]analytics.ScoringVersionConfig, error) {
	return a.scoringService.ListScoringVersions(a.runtimeCtx())
}

func (a *App) CreateScoringVersion(req analytics.CreateScoringVersionRequest) (analytics.ScoringVersionConfig, error) {
	return a.scoringService.CreateScoringVersion(a.runtimeCtx(), req)
}

func (a *App) ActivateScoringVersion(versionID int64) (analytics.ScoringVersionConfig, error) {
	return a.scoringService.ActivateScoringVersion(a.runtimeCtx(), versionID)
}

func (a *App) CompareScoringVersions(productID int64, versionAID int64, versionBID int64) (analytics.ScoringVersionComparison, error) {
	return a.scoringService.CompareScoringVersions(a.runtimeCtx(), productID, versionAID, versionBID)
}

// --- تحلیل تقاضا، روند ۲۴ ماهه، رشد تعدیل‌شده و فصلی بودن ---

func (a *App) AnalyzeProductTrend(productID int64) (analytics.ProductTrendAnalysis, error) {
	return a.trendService.AnalyzeProductTrend(a.runtimeCtx(), productID)
}

func (a *App) ListTrendOverview(query analytics.TrendOverviewQuery) (analytics.TrendOverviewResult, error) {
	return a.trendService.ListTrendOverview(a.runtimeCtx(), query)
}

// --- تحلیل برندها و تحلیل کلمات کلیدی ---

func (a *App) AnalyzeProductBrands(productID int64) (analytics.BrandComparisonResult, error) {
	return a.brandService.AnalyzeProductBrands(a.runtimeCtx(), productID)
}

func (a *App) AnalyzeBrandsBatch(limit int) (analytics.BrandAnalysisRunResult, error) {
	return a.brandService.AnalyzeBrandsBatch(a.runtimeCtx(), limit)
}

func (a *App) CompareProductBrands(productID int64) (analytics.BrandComparisonResult, error) {
	return a.brandService.CompareProductBrands(a.runtimeCtx(), productID)
}

func (a *App) ListBrandAnalytics(query analytics.BrandListQuery) (analytics.BrandComparisonResult, error) {
	return a.brandService.ListBrandAnalytics(a.runtimeCtx(), query)
}

func (a *App) GetKeywordAnalyticsSummary(topLimit int) (analytics.KeywordAnalyticsSummary, error) {
	return a.brandService.GetKeywordAnalyticsSummary(a.runtimeCtx(), topLimit)
}

// --- ورود فایل‌های رسمی بازار، تاریخچه Append-Only، مقایسه دوره‌ها و استعلام Google Ads ---

func (a *App) SelectMarketDataFile(kind string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "trends":
		return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title: "انتخاب فایل CSV رسمی خروجی Google Trends",
			Filters: []wailsruntime.FileFilter{
				{DisplayName: "فایل CSV رسمی Google Trends (*.csv)", Pattern: "*.csv"},
			},
		})
	case "gsc":
		return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title: "انتخاب فایل گزارش Google Search Console (Queries)",
			Filters: []wailsruntime.FileFilter{
				{DisplayName: "فایل‌های CSV و Excel (*.csv;*.xlsx)", Pattern: "*.csv;*.xlsx"},
			},
		})
	default:
		return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
			Title: "انتخاب فایل متریک کلمات کلیدی (Keyword Planner / ابزار SEO)",
			Filters: []wailsruntime.FileFilter{
				{DisplayName: "فایل‌های CSV و Excel (*.csv;*.xlsx)", Pattern: "*.csv;*.xlsx"},
			},
		})
	}
}

func (a *App) ImportKeywordMetricsFile(req service.KeywordMetricsImportRequest) (service.MarketDataImportResult, error) {
	return a.marketDataImportSvc.ImportKeywordMetricsFile(a.runtimeCtx(), req)
}

func (a *App) ImportGoogleTrendsCSV(req service.TrendsCSVImportRequest) (service.MarketDataImportResult, error) {
	return a.marketDataImportSvc.ImportGoogleTrendsCSV(a.runtimeCtx(), req)
}

func (a *App) ImportSearchConsoleFile(req service.SearchConsoleImportRequest) (service.MarketDataImportResult, error) {
	return a.marketDataImportSvc.ImportSearchConsoleFile(a.runtimeCtx(), req)
}

func (a *App) FetchGoogleAdsKeywords(req GoogleAdsFetchRequest) (service.MarketDataImportResult, error) {
	started := time.Now()
	ctx := a.runtimeCtx()

	prov, ok := a.providerRegistry.Get("google_ads")
	if !ok {
		return service.MarketDataImportResult{}, fmt.Errorf("آداپتور Google Ads API ثبت نشده است")
	}
	kwProv, ok := prov.(providers.KeywordMetricsProvider)
	if !ok {
		return service.MarketDataImportResult{}, fmt.Errorf("آداپتور Google Ads از دریافت متریک کلمات کلیدی پشتیبانی نمی‌کند")
	}

	cleanKeywords := make([]string, 0, len(req.Keywords))
	for _, kw := range req.Keywords {
		if t := strings.TrimSpace(kw); t != "" {
			cleanKeywords = append(cleanKeywords, t)
		}
	}
	if len(cleanKeywords) == 0 {
		return service.MarketDataImportResult{}, fmt.Errorf("حداقل یک کلمه کلیدی باید وارد شود")
	}

	lang := strings.ToLower(strings.TrimSpace(req.Language))
	if lang == "" {
		lang = "all"
	}
	geoScope := strings.TrimSpace(req.GeoScope)
	if geoScope == "" {
		if lang == "all" {
			geoScope = "Global-All"
		} else {
			geoScope = "Global-FA"
		}
	}

	summary := strings.TrimSpace(req.ScopeSummary)
	if summary == "" {
		summary = fmt.Sprintf("استعلام مستقیم Google Ads API (%s) — %d کلمه کلیدی", geoScope, len(cleanKeywords))
	}

	snap, err := a.historyRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "google_ads_api_fetch",
		ScopeSummary: summary,
		TargetCount:  len(cleanKeywords),
	})
	if err != nil {
		return service.MarketDataImportResult{}, err
	}

	records, fetchErr := kwProv.FetchKeywordMetrics(ctx, providers.KeywordMetricsRequest{
		Keywords:       cleanKeywords,
		Language:       lang,
		GeoScope:       geoScope,
		IncludeHistory: req.IncludeHistory,
	})
	if fetchErr != nil {
		_, _ = a.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:  snap.ID,
			FailedCount: len(cleanKeywords),
			Status:      common.StatusFailed,
		})

		cat := common.ErrCategoryInternalProcessing
		code := "GOOGLE_ADS_ERROR"
		tech := fetchErr.Error()
		var pErr *providers.ProviderError
		if errors.As(fetchErr, &pErr) {
			cat = pErr.Category
			code = pErr.Code
			tech = pErr.Technical
		}
		_, _ = a.errorService.RecordError(ctx, ops.RecordErrorInput{
			Stage:            "google_ads_fetch",
			ErrorCategory:    cat,
			ErrorCode:        code,
			ErrorMessage:     fetchErr.Error(),
			TechnicalDetails: tech,
		})
		return service.MarketDataImportResult{}, fetchErr
	}

	snapID := snap.ID
	toSave := make([]analytics.SaveKeywordMetricInput, 0, len(records))
	for _, rec := range records {
		monthly := make([]analytics.MonthlyVolumeInput, 0, len(rec.MonthlyVolumes))
		for _, mv := range rec.MonthlyVolumes {
			monthly = append(monthly, analytics.MonthlyVolumeInput{
				YearMonth:    mv.YearMonth,
				SearchVolume: mv.SearchVolume,
				DataStatus:   mv.DataStatus,
			})
		}
		saveLang := lang
		if saveLang == "all" {
			saveLang = ""
		}
		toSave = append(toSave, analytics.SaveKeywordMetricInput{
			Term:               rec.Keyword,
			Language:           saveLang,
			SnapshotID:         &snapID,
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

	batchRes, err := a.historyRepo.SaveKeywordMetricsBatch(ctx, toSave)
	if err != nil {
		_, _ = a.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:  snap.ID,
			FailedCount: len(toSave),
			Status:      common.StatusFailed,
		})
		return service.MarketDataImportResult{}, err
	}

	_, _ = a.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
		SnapshotID:     snap.ID,
		CompletedCount: batchRes.DataAvailableCount,
		NoDataCount:    batchRes.NoDataCount,
		FailedCount:    batchRes.FetchErrorCount,
		Status:         common.StatusCompleted,
	})

	if a.logger != nil {
		a.logger.Info(ctx, "google_ads", fmt.Sprintf("استعلام Google Ads API (%s) انجام شد (Snapshot #%d — %d موجود، %d بدون داده).", geoScope, snap.ID, batchRes.DataAvailableCount, batchRes.NoDataCount), map[string]any{
			"snapshotId": snap.ID,
			"geoScope":   geoScope,
		})
	}

	return service.MarketDataImportResult{
		SnapshotID:              snap.ID,
		ImportType:              "google_ads_api",
		ProviderName:            "google_ads",
		GeoScope:                geoScope,
		SavedRecords:            batchRes.SavedRecords,
		SavedMonthlyPoints:      batchRes.SavedMonthlyPoints,
		MatchedExistingKeywords: batchRes.MatchedExistingKeywords,
		CreatedNewKeywords:      batchRes.CreatedNewKeywords,
		DataAvailableCount:      batchRes.DataAvailableCount,
		NoDataCount:             batchRes.NoDataCount,
		Warnings:                []string{},
		DurationMs:              time.Since(started).Milliseconds(),
	}, nil
}

func (a *App) ListDataSnapshots(limit int) ([]analytics.DataSnapshot, error) {
	return a.historyRepo.ListSnapshots(a.runtimeCtx(), limit)
}

func (a *App) CompareDataSnapshots(oldSnapshotID int64, newSnapshotID int64, limit int) (analytics.SnapshotComparisonResult, error) {
	return a.historyRepo.CompareSnapshots(a.runtimeCtx(), oldSnapshotID, newSnapshotID, limit)
}

func (a *App) GetKeywordMetricHistory(keywordID int64, limit int) ([]analytics.KeywordMetricHistoryView, error) {
	return a.historyRepo.ListKeywordMetricHistory(a.runtimeCtx(), keywordID, limit)
}

func (a *App) ListTrendsHistory(productID *int64, keywordID *int64, limit int) ([]analytics.TrendsSeriesView, error) {
	return a.historyRepo.ListTrendsHistory(a.runtimeCtx(), productID, keywordID, limit)
}

// --- موتور استخراج و مدیریت کلمات کلیدی ---

func (a *App) ExtractProductKeywords(productID int64) (service.KeywordExtractionSummary, error) {
	return a.keywordService.ExtractForProduct(a.runtimeCtx(), productID)
}

func (a *App) ExtractBatchKeywords(onlyWithoutKeywords bool, limit int) (service.BatchKeywordExtractionResult, error) {
	return a.keywordService.ExtractBatch(a.runtimeCtx(), onlyWithoutKeywords, limit)
}

func (a *App) ListKeywords(query analytics.KeywordListQuery) (analytics.KeywordListResult, error) {
	return a.keywordService.List(a.runtimeCtx(), query)
}

func (a *App) GetProductKeywords(productID int64, includeExcluded bool) ([]analytics.ProductKeywordView, error) {
	return a.keywordService.ListByProduct(a.runtimeCtx(), productID, includeExcluded)
}

func (a *App) AddManualProductKeyword(req analytics.AddManualKeywordRequest) (analytics.ProductKeywordView, error) {
	return a.keywordService.AddManualKeyword(a.runtimeCtx(), req)
}

func (a *App) SetProductKeywordExcluded(productID int64, keywordID int64, excluded bool) error {
	return a.keywordService.SetExcluded(a.runtimeCtx(), productID, keywordID, excluded)
}

func (a *App) GetKeywordStats() (analytics.KeywordOverviewStats, error) {
	return a.keywordService.GetStats(a.runtimeCtx())
}

// --- مدیریت Providerها، ProviderGuard و مخزن امن کلیدها ---

func (a *App) GetProvidersOverview() providers.ProvidersOverview {
	return a.providerRegistry.BuildOverview(a.runtimeCtx())
}

func (a *App) CheckProviderAccess(providerID string) (providers.AccessCheckResult, error) {
	res, err := a.providerRegistry.CheckAccess(a.runtimeCtx(), providerID)
	if a.logger != nil && err == nil {
		a.logger.Log(a.runtimeCtx(), logger.Entry{
			Level:         common.LogLevelInfo,
			Module:        "providers",
			APIName:       res.ProviderID,
			RequestType:   "check_access",
			RequestStatus: string(res.Status),
			Message:       res.Summary,
			Details: map[string]any{
				"iranGeoSupported":    res.IranGeoSupported,
				"credentialsComplete": res.CredentialsComplete,
			},
		})
	}
	return res, err
}

func (a *App) GetProviderGuardStats() []jobs.ProviderGuardStats {
	return a.jobManager.ProviderGuardStats()
}

func (a *App) ResetProviderCircuit(providerID string) {
	a.jobManager.ResetProviderCircuit(providerID)
	if a.logger != nil {
		a.logger.Info(a.runtimeCtx(), "job_manager", fmt.Sprintf("مدار Circuit Breaker منبع «%s» توسط کاربر بازنشانی شد.", providerID), map[string]any{
			"providerId": providerID,
		})
	}
}

func (a *App) SaveCredential(key string, value string) error {
	cleanedKey := strings.TrimSpace(key)
	if !security.IsAllowedCredentialKey(cleanedKey) {
		return fmt.Errorf("شناسه کلید %q در فهرست کلیدهای مجاز سامانه نیست", cleanedKey)
	}
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("مقدار کلید نمی‌تواند خالی باشد")
	}
	if err := a.secretStore.Set(cleanedKey, value); err != nil {
		return err
	}
	if a.logger != nil {
		a.logger.Info(a.runtimeCtx(), "security_vault", fmt.Sprintf("کلید امنیتی «%s» در %s ذخیره شد.", cleanedKey, a.secretStore.BackendName()), map[string]any{
			"credentialKey": cleanedKey,
			"vaultBackend":  a.secretStore.BackendName(),
		})
	}
	return nil
}

func (a *App) DeleteCredential(key string) error {
	cleanedKey := strings.TrimSpace(key)
	if !security.IsAllowedCredentialKey(cleanedKey) {
		return fmt.Errorf("شناسه کلید %q نامعتبر است", cleanedKey)
	}
	if err := a.secretStore.Delete(cleanedKey); err != nil {
		return err
	}
	if a.logger != nil {
		a.logger.Warn(a.runtimeCtx(), "security_vault", fmt.Sprintf("کلید امنیتی «%s» از مخزن امن حذف شد.", cleanedKey), map[string]any{
			"credentialKey": cleanedKey,
		})
	}
	return nil
}

// --- مدیریت محصولات، ورود/خروجی، دسته‌بندی، تشابه‌یابی، بکاپ، لاگ، خطا و Jobها ---

func (a *App) SelectImportFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "انتخاب فایل Excel یا CSV محصولات",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "فایل‌های Excel و CSV (*.xlsx;*.csv)", Pattern: "*.xlsx;*.csv"},
			{DisplayName: "فایل Excel (*.xlsx)", Pattern: "*.xlsx"},
			{DisplayName: "فایل CSV (*.csv)", Pattern: "*.csv"},
		},
	})
}

func (a *App) InspectImportFile(filePath string, sheetName string) (service.FileInspectResult, error) {
	return a.importService.InspectFile(filePath, sheetName)
}

func (a *App) ImportProductsFile(req service.ImportRequest) (product.ImportBatchResult, error) {
	started := time.Now()
	opID := fmt.Sprintf("import-%d", started.UnixNano())
	res, err := a.importService.ImportFile(a.runtimeCtx(), req)
	if a.logger != nil {
		if err != nil {
			a.logger.Log(a.runtimeCtx(), logger.Entry{
				Level:         common.LogLevelError,
				OperationID:   opID,
				Module:        "import_engine",
				RequestType:   "import_file",
				DurationMs:    time.Since(started).Milliseconds(),
				RequestStatus: "failed",
				ErrorCode:     "IMPORT_FAILED",
				Message:       err.Error(),
				Details:       map[string]any{"filePath": req.FilePath},
			})
		} else {
			a.logger.Log(a.runtimeCtx(), logger.Entry{
				Level:         common.LogLevelInfo,
				OperationID:   opID,
				Module:        "import_engine",
				RequestType:   "import_file",
				DurationMs:    res.DurationMs,
				RequestStatus: "success",
				Message:       fmt.Sprintf("%d محصول با موفقیت وارد دیتابیس شدند.", res.ImportedCount),
				Details: map[string]any{
					"filePath":          req.FilePath,
					"importBatchId":     res.ImportBatchID,
					"importedCount":     res.ImportedCount,
					"skippedEmptyNames": res.SkippedEmptyNameCount,
					"createdCategories": res.CreatedCategoriesCount,
				},
			})
		}
	}
	return res, err
}

func (a *App) ListImportBatches(limit int) ([]product.ImportBatchRecord, error) {
	return a.importService.ListImportBatches(a.runtimeCtx(), limit)
}

func (a *App) DeleteImportBatch(batchID int64) (product.DeleteImportBatchResult, error) {
	res, err := a.importService.DeleteImportBatch(a.runtimeCtx(), batchID)
	if a.logger != nil {
		if err != nil {
			a.logger.Error(a.runtimeCtx(), "import_engine", "DELETE_BATCH_FAILED", err.Error(), map[string]any{"batchId": batchID})
		} else {
			a.logger.Warn(a.runtimeCtx(), "import_engine", res.Message, map[string]any{
				"batchId":           res.BatchID,
				"fileName":          res.FileName,
				"deletedProducts":   res.DeletedProducts,
				"deletedCategories": res.DeletedCategories,
				"deletedKeywords":   res.DeletedKeywords,
				"deletedJobs":       res.DeletedJobs,
			})
		}
	}
	return res, err
}

func (a *App) DeleteProducts(productIDs []int64) (service.DeleteProductsResult, error) {
	if len(productIDs) == 0 {
		return service.DeleteProductsResult{}, fmt.Errorf("هیچ محصولی برای حذف انتخاب نشده است")
	}
	deleted, err := a.productRepo.DeleteProductsByIDs(a.runtimeCtx(), productIDs)
	if err != nil {
		if a.logger != nil {
			a.logger.Error(a.runtimeCtx(), "products", "DELETE_PRODUCTS_FAILED", err.Error(), map[string]any{"requestedCount": len(productIDs)})
		}
		return service.DeleteProductsResult{}, err
	}
	msg := fmt.Sprintf("%d محصول انتخاب‌شده با موفقیت از دیتابیس حذف شد.", deleted)
	if a.logger != nil {
		a.logger.Warn(a.runtimeCtx(), "products", msg, map[string]any{
			"requestedCount": len(productIDs),
			"deletedCount":   deleted,
		})
	}
	return service.DeleteProductsResult{
		RequestedCount: len(productIDs),
		DeletedCount:   deleted,
		Message:        msg,
	}, nil
}

// DeleteProductsByFilter تمام محصولات منطبق با فیلترهای فعال در همه صفحات را حذف می‌کند.
func (a *App) DeleteProductsByFilter(query product.ProductListQuery) (service.DeleteProductsResult, error) {
	ids, err := a.productRepo.ListIDsByQuery(a.runtimeCtx(), query)
	if err != nil {
		return service.DeleteProductsResult{}, err
	}
	if len(ids) == 0 {
		return service.DeleteProductsResult{}, fmt.Errorf("هیچ محصولی مطابق فیلترهای فعلی یافت نشد")
	}
	return a.DeleteProducts(ids)
}

func (a *App) ListProducts(query product.ProductListQuery) (product.ProductListResult, error) {
	return a.productRepo.List(a.runtimeCtx(), query)
}

func (a *App) ListProductIDsByQuery(query product.ProductListQuery) ([]int64, error) {
	return a.productRepo.ListIDsByQuery(a.runtimeCtx(), query)
}

func (a *App) GetProductFilterOptions() (product.FilterOptions, error) {
	return a.productRepo.GetFilterOptions(a.runtimeCtx())
}

func (a *App) GetProductDetail(id int64) (*product.ProductDetail, error) {
	return a.productRepo.GetByID(a.runtimeCtx(), id)
}

func (a *App) GetExportColumns() []service.ExportColumnSpec {
	return a.exportService.AvailableColumns()
}

func (a *App) SelectExportPath(format string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	ext := strings.ToLower(strings.TrimSpace(format))
	if ext != "csv" {
		ext = "xlsx"
	}

	ts := time.Now().Format("20060102_150405")
	defaultFile := fmt.Sprintf("medmarket_products_%s.%s", ts, ext)

	filter := wailsruntime.FileFilter{DisplayName: "فایل Excel (*.xlsx)", Pattern: "*.xlsx"}
	if ext == "csv" {
		filter = wailsruntime.FileFilter{DisplayName: "فایل CSV (*.csv)", Pattern: "*.csv"}
	}

	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "ذخیره فایل خروجی محصولات",
		DefaultDirectory: a.paths.ExportsDir,
		DefaultFilename:  defaultFile,
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) ExportProducts(req service.ExportRequest) (service.ExportResult, error) {
	opID := fmt.Sprintf("export-%d", time.Now().UnixNano())
	res, err := a.exportService.ExportProducts(a.runtimeCtx(), req)
	if a.logger != nil {
		if err != nil {
			a.logger.Error(a.runtimeCtx(), "export_engine", "EXPORT_FAILED", err.Error(), map[string]any{"format": req.Format})
		} else {
			a.logger.Log(a.runtimeCtx(), logger.Entry{
				Level:         common.LogLevelInfo,
				OperationID:   opID,
				Module:        "export_engine",
				RequestType:   "export_" + res.Format,
				DurationMs:    res.DurationMs,
				RequestStatus: "success",
				Message:       fmt.Sprintf("خروجی %s با %d محصول ذخیره شد.", strings.ToUpper(res.Format), res.ExportedRows),
				Details:       map[string]any{"filePath": res.FilePath, "mode": res.Mode, "columns": res.ColumnCount},
			})
		}
	}
	return res, err
}

func (a *App) ListCategories() ([]product.CategoryWithCount, error) {
	return a.categoryRepo.ListWithCounts(a.runtimeCtx())
}

func (a *App) CreateCategory(input product.CreateCategoryInput) (product.CategoryWithCount, error) {
	return a.categoryRepo.Create(a.runtimeCtx(), input)
}

func (a *App) UpdateCategory(input product.UpdateCategoryInput) (product.CategoryWithCount, error) {
	return a.categoryRepo.Update(a.runtimeCtx(), input)
}

func (a *App) DeleteCategory(id int64) error {
	return a.categoryRepo.Delete(a.runtimeCtx(), id)
}

func (a *App) DeleteCategoriesBatch(ids []int64) (product.BulkDeleteCategoriesResult, error) {
	res, err := a.categoryRepo.DeleteBatch(a.runtimeCtx(), ids)
	if a.logger != nil && err == nil {
		a.logger.Warn(a.runtimeCtx(), "categories", res.Message, map[string]any{
			"requestedCount": res.RequestedCount,
			"deletedCount":   res.DeletedCount,
		})
	}
	return res, err
}

func (a *App) UpdateCategoriesStatusBatch(req product.BulkUpdateCategoryStatusRequest) (int64, error) {
	return a.categoryRepo.UpdateStatusBatch(a.runtimeCtx(), req)
}

func (a *App) ExtractImportCategories(importBatchID *int64) (product.ExtractImportCategoriesResult, error) {
	res, err := a.categoryRepo.ExtractFromImportRaw(a.runtimeCtx(), importBatchID)
	if a.logger != nil && err == nil {
		a.logger.Info(a.runtimeCtx(), "categories", res.Message, map[string]any{
			"foundUniqueCount":      res.FoundUniqueCount,
			"createdSuggestedCount": res.CreatedSuggestedCount,
			"alreadyExistingCount":  res.AlreadyExistingCount,
		})
	}
	return res, err
}

func (a *App) SetProductCategories(req product.SetProductCategoriesRequest) error {
	return a.categoryRepo.SetProductCategories(a.runtimeCtx(), req)
}

// --- مدیریت فهرست رسمی برندها ---

func (a *App) ListBrands() ([]product.BrandRecord, error) {
	return a.brandMasterRepo.ListWithCounts(a.runtimeCtx())
}

func (a *App) CreateBrand(input product.CreateBrandInput) (product.BrandRecord, error) {
	return a.brandMasterRepo.Create(a.runtimeCtx(), input)
}

func (a *App) UpdateBrand(input product.UpdateBrandInput) (product.BrandRecord, error) {
	return a.brandMasterRepo.Update(a.runtimeCtx(), input)
}

func (a *App) DeleteBrand(id int64) error {
	return a.brandMasterRepo.Delete(a.runtimeCtx(), id)
}

func (a *App) DeleteBrandsBatch(ids []int64) (product.BulkDeleteBrandsResult, error) {
	res, err := a.brandMasterRepo.DeleteBatch(a.runtimeCtx(), ids)
	if a.logger != nil && err == nil {
		a.logger.Warn(a.runtimeCtx(), "brands", res.Message, map[string]any{
			"requestedCount": res.RequestedCount,
			"deletedCount":   res.DeletedCount,
		})
	}
	return res, err
}

func (a *App) UpdateBrandsStatusBatch(req product.BulkUpdateBrandStatusRequest) (int64, error) {
	return a.brandMasterRepo.UpdateStatusBatch(a.runtimeCtx(), req)
}

func (a *App) AssignProductsBrand(req product.AssignBrandRequest) (int64, error) {
	return a.brandMasterRepo.AssignProductsBrand(a.runtimeCtx(), req)
}

func (a *App) SeedStandardMedicalCategories() (int, error) {
	return a.categoryRepo.SeedStandardMedical(a.runtimeCtx())
}

func (a *App) AssignProductsCategory(req product.AssignCategoryRequest) (int64, error) {
	return a.categoryRepo.AssignProductsCategory(a.runtimeCtx(), req)
}

// AssignCategoryByFilterRequest ورودی تخصیص گروهی دسته‌بندی به همه محصولات فیلترشده در تمام صفحات.
type AssignCategoryByFilterRequest struct {
	Query      product.ProductListQuery `json:"query"`
	CategoryID *int64                   `json:"categoryId"`
}

// AssignProductsCategoryByFilter دسته‌بندی انتخاب‌شده (یا حذف دسته‌بندی) را روی همه محصولات منطبق با فیلتر در تمام صفحات اعمال می‌کند.
func (a *App) AssignProductsCategoryByFilter(req AssignCategoryByFilterRequest) (int64, error) {
	ids, err := a.productRepo.ListIDsByQuery(a.runtimeCtx(), req.Query)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, fmt.Errorf("هیچ محصولی مطابق فیلترهای فعلی یافت نشد")
	}
	return a.categoryRepo.AssignProductsCategory(a.runtimeCtx(), product.AssignCategoryRequest{
		ProductIDs: ids,
		CategoryID: req.CategoryID,
	})
}

func (a *App) ScanDuplicateCandidates(opts product.DedupScanOptions) (product.DedupScanResult, error) {
	res, err := a.dedupService.ScanDuplicates(a.runtimeCtx(), opts)
	if a.logger != nil && err == nil {
		a.logger.Log(a.runtimeCtx(), logger.Entry{
			Level:         common.LogLevelInfo,
			Module:        "dedup_engine",
			RequestType:   "scan_duplicates",
			DurationMs:    res.DurationMs,
			RequestStatus: "success",
			Message:       fmt.Sprintf("اسکن %d محصول پایان یافت؛ %d پیشنهاد در انتظار تأیید دستی است.", res.ScannedProducts, res.PendingTotal),
			Details:       map[string]any{"matchedPairs": res.MatchedPairs, "savedOrUpdated": res.SavedOrUpdated},
		})
	}
	return res, err
}

func (a *App) ListMergeCandidates(page int, pageSize int) (product.MergeCandidateListResult, error) {
	return a.dedupRepo.ListPendingCandidates(a.runtimeCtx(), page, pageSize)
}

func (a *App) ApproveMerge(req product.ApproveMergeRequest) (product.MergeHistoryView, error) {
	res, err := a.dedupRepo.ApproveMerge(a.runtimeCtx(), req)
	if a.logger != nil && err == nil {
		pid := res.PrimaryProductID
		a.logger.Log(a.runtimeCtx(), logger.Entry{
			Level:         common.LogLevelInfo,
			ProductID:     &pid,
			ProductName:   res.PrimaryProductName,
			Module:        "dedup_engine",
			RequestType:   "approve_merge",
			RequestStatus: "success",
			Message:       fmt.Sprintf("محصول #%d با تأیید دستی در محصول #%d ادغام شد.", res.MergedProductID, res.PrimaryProductID),
		})
	}
	return res, err
}

func (a *App) RejectMergeCandidate(candidateID int64) error {
	return a.dedupRepo.RejectCandidate(a.runtimeCtx(), candidateID)
}

func (a *App) ListMergeHistory(limit int) ([]product.MergeHistoryView, error) {
	return a.dedupRepo.ListMergeHistory(a.runtimeCtx(), limit)
}

func (a *App) RevertMerge(historyID int64) error {
	err := a.dedupRepo.RevertMerge(a.runtimeCtx(), historyID)
	if a.logger != nil && err == nil {
		a.logger.Warn(a.runtimeCtx(), "dedup_engine", fmt.Sprintf("ادغام با شناسه تاریخچه #%d بازگردانی (Undo) شد.", historyID), nil)
	}
	return err
}

func (a *App) ListLocalBackups() ([]service.BackupFileInfo, error) {
	return a.backupService.ListLocalBackups()
}

func (a *App) SelectBackupSavePath(kind string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	ts := time.Now().Format("20060102_150405")
	var title, defaultName string
	var filter wailsruntime.FileFilter

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "database":
		title = "ذخیره بکاپ دیتابیس SQLite"
		defaultName = fmt.Sprintf("medmarket_db_%s.db", ts)
		filter = wailsruntime.FileFilter{DisplayName: "دیتابیس SQLite (*.db)", Pattern: "*.db"}
	case "settings":
		title = "ذخیره فایل تنظیمات سامانه"
		defaultName = fmt.Sprintf("medmarket_settings_%s.json", ts)
		filter = wailsruntime.FileFilter{DisplayName: "فایل تنظیمات JSON (*.json)", Pattern: "*.json"}
	default:
		title = "ذخیره بکاپ کامل سامانه"
		defaultName = fmt.Sprintf("medmarket_full_backup_%s.zip", ts)
		filter = wailsruntime.FileFilter{DisplayName: "بکاپ کامل ZIP (*.zip)", Pattern: "*.zip"}
	}

	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            title,
		DefaultDirectory: a.paths.BackupsDir,
		DefaultFilename:  defaultName,
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) SelectBackupOpenPath(kind string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	var title string
	var filter wailsruntime.FileFilter

	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "database":
		title = "انتخاب فایل دیتابیس SQLite برای بازیابی"
		filter = wailsruntime.FileFilter{DisplayName: "دیتابیس SQLite (*.db)", Pattern: "*.db"}
	case "settings":
		title = "انتخاب فایل تنظیمات JSON برای ورود"
		filter = wailsruntime.FileFilter{DisplayName: "فایل تنظیمات JSON (*.json)", Pattern: "*.json"}
	default:
		title = "انتخاب فایل بکاپ کامل ZIP برای بازیابی"
		filter = wailsruntime.FileFilter{DisplayName: "بکاپ کامل ZIP (*.zip)", Pattern: "*.zip"}
	}

	return wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            title,
		DefaultDirectory: a.paths.BackupsDir,
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) ExportFullBackup(outputPath string) (service.BackupOperationResult, error) {
	return a.backupService.ExportFullBackup(a.runtimeCtx(), outputPath)
}

func (a *App) ImportFullBackup(zipPath string) (service.BackupOperationResult, error) {
	return a.backupService.ImportFullBackup(a.runtimeCtx(), zipPath)
}

func (a *App) BackupDatabase(outputPath string) (service.BackupOperationResult, error) {
	return a.backupService.BackupDatabase(a.runtimeCtx(), outputPath)
}

func (a *App) RestoreDatabase(sourcePath string) (service.BackupOperationResult, error) {
	return a.backupService.RestoreDatabase(a.runtimeCtx(), sourcePath)
}

func (a *App) ExportSettings(outputPath string) (service.BackupOperationResult, error) {
	return a.backupService.ExportSettings(a.runtimeCtx(), outputPath)
}

func (a *App) ImportSettings(sourcePath string) (service.BackupOperationResult, error) {
	return a.backupService.ImportSettings(a.runtimeCtx(), sourcePath)
}

func (a *App) DeleteAllData(req service.DeleteDataRequest) (service.DeleteDataResult, error) {
	return a.backupService.DeleteAllData(a.runtimeCtx(), req)
}

func (a *App) ListLogs(query ops.LogQuery) (ops.LogListResult, error) {
	return a.logService.List(a.runtimeCtx(), query)
}

func (a *App) GetLogFilterOptions() (ops.LogFilterOptions, error) {
	return a.logService.GetFilterOptions(a.runtimeCtx())
}

func (a *App) GetProductRetryHistory(productID int64, limit int) ([]ops.SystemLog, error) {
	return a.logService.ListProductRetryHistory(a.runtimeCtx(), productID, limit)
}

func (a *App) SelectLogExportPath(format string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	ext := strings.ToLower(strings.TrimSpace(format))
	if ext != "jsonl" {
		ext = "csv"
	}
	ts := time.Now().Format("20060102_150405")
	filter := wailsruntime.FileFilter{DisplayName: "فایل CSV (*.csv)", Pattern: "*.csv"}
	if ext == "jsonl" {
		filter = wailsruntime.FileFilter{DisplayName: "فایل JSON Lines (*.jsonl)", Pattern: "*.jsonl"}
	}

	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "ذخیره فایل خروجی لاگ‌ها",
		DefaultDirectory: a.paths.ExportsDir,
		DefaultFilename:  fmt.Sprintf("medmarket_logs_%s.%s", ts, ext),
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) ExportLogs(req service.LogExportRequest) (service.LogExportResult, error) {
	return a.logService.ExportLogs(a.runtimeCtx(), req)
}

func (a *App) ListErrors(query ops.ErrorQuery) (ops.ErrorListResult, error) {
	return a.errorService.List(a.runtimeCtx(), query)
}

func (a *App) GetErrorSummary() (ops.ErrorSummary, error) {
	return a.errorService.Summary(a.runtimeCtx())
}

func (a *App) RetryErrorItems(errorIDs []int64) (ops.ErrorActionResult, error) {
	return a.errorService.RetryItems(a.runtimeCtx(), errorIDs)
}

func (a *App) RetryAllOpenErrors() (ops.ErrorActionResult, error) {
	return a.errorService.RetryAllOpen(a.runtimeCtx())
}

func (a *App) RemoveErrorsFromQueue(errorIDs []int64) (ops.ErrorActionResult, error) {
	return a.errorService.RemoveFromQueue(a.runtimeCtx(), errorIDs)
}

func (a *App) ResolveErrorItems(errorIDs []int64) (ops.ErrorActionResult, error) {
	return a.errorService.Resolve(a.runtimeCtx(), errorIDs)
}

func (a *App) SelectErrorExportPath(format string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	ext := strings.ToLower(strings.TrimSpace(format))
	if ext != "csv" {
		ext = "xlsx"
	}
	ts := time.Now().Format("20060102_150405")
	filter := wailsruntime.FileFilter{DisplayName: "فایل Excel (*.xlsx)", Pattern: "*.xlsx"}
	if ext == "csv" {
		filter = wailsruntime.FileFilter{DisplayName: "فایل CSV (*.csv)", Pattern: "*.csv"}
	}

	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "ذخیره فایل خروجی مرکز خطاها",
		DefaultDirectory: a.paths.ExportsDir,
		DefaultFilename:  fmt.Sprintf("medmarket_errors_%s.%s", ts, ext),
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) ExportErrors(req service.ErrorExportRequest) (service.ErrorExportResult, error) {
	return a.errorService.ExportErrors(a.runtimeCtx(), req)
}

func (a *App) GetProcessingSettings() (ops.ProcessingSettings, error) {
	return a.settingsRepo.GetProcessingSettings(a.runtimeCtx())
}

func (a *App) SaveProcessingSettings(cfg ops.ProcessingSettings) error {
	if err := a.settingsRepo.SaveProcessingSettings(a.runtimeCtx(), cfg); err != nil {
		return err
	}
	if a.logger != nil {
		a.logger.Info(a.runtimeCtx(), "settings", "تنظیمات Worker Pool و مدیریت درخواست‌ها ذخیره شد.", map[string]any{
			"workerCount":       cfg.WorkerCount,
			"requestTimeoutSec": cfg.RequestTimeoutSec,
			"maxRetries":        cfg.MaxRetries,
			"rateLimitPerSec":   cfg.RateLimitPerSec,
		})
	}
	return nil
}

func (a *App) GetJobRecoveryReport() ops.RecoveryReport {
	return a.jobManager.LastRecoveryReport()
}

func (a *App) PreviewJob(req ops.CreateJobRequest) (ops.JobPreview, error) {
	return a.jobManager.PreviewJob(a.runtimeCtx(), req)
}

func (a *App) StartJob(req ops.CreateJobRequest) (ops.Job, error) {
	return a.jobManager.CreateAndStartJob(a.runtimeCtx(), req)
}

func (a *App) ListJobs(limit int) ([]ops.Job, error) {
	return a.jobManager.ListJobs(a.runtimeCtx(), limit)
}

func (a *App) ListJobItems(jobID int64, status string, page int, pageSize int) (ops.JobItemListResult, error) {
	return a.jobManager.ListJobItems(a.runtimeCtx(), jobID, status, page, pageSize)
}

func (a *App) PauseJob(jobID int64) (ops.Job, error) {
	return a.jobManager.PauseJob(a.runtimeCtx(), jobID)
}

func (a *App) ResumeJob(jobID int64) (ops.Job, error) {
	return a.jobManager.ResumeJob(a.runtimeCtx(), jobID)
}

func (a *App) CancelJob(jobID int64) (ops.Job, error) {
	return a.jobManager.CancelJob(a.runtimeCtx(), jobID)
}

func (a *App) RetryFailedJobItems(jobID int64) (ops.Job, error) {
	return a.jobManager.RetryFailedJobItems(a.runtimeCtx(), jobID)
}

func (a *App) WaitJobForTest(ctx context.Context, jobID int64) error {
	return a.jobManager.WaitJob(ctx, jobID)
}