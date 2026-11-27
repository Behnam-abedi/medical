package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/service"
)

// ProgressEmitter تابع ارسال لحظه‌ای پیشرفت پردازش به رابط کاربری.
type ProgressEmitter func(evt ops.JobProgressEvent)

// jobRunConfig تنظیمات ذخیره‌شده درون jobs.config_json جهت بازیابی دقیق پس از Resume.
type jobRunConfig struct {
	Stages                []string `json:"stages"`
	RateLimitPerSec       float64  `json:"rateLimitPerSec"`
	MaxRetries            int      `json:"maxRetries"`
	ScopeType             string   `json:"scopeType"`
	ScopeSummary          string   `json:"scopeSummary"`
	SnapshotID            int64    `json:"snapshotId,omitempty"`
	ProviderID            string   `json:"providerId,omitempty"`
	GeoScope              string   `json:"geoScope,omitempty"`
	Language              string   `json:"language,omitempty"`
	CacheTTLHours         int      `json:"cacheTtlHours,omitempty"`
	MaxKeywordsPerProduct int      `json:"maxKeywordsPerProduct,omitempty"`
}

type activeRun struct {
	cancel      context.CancelFunc
	stopReason  atomic.Int32 // 0=none, 1=pause, 2=cancel, 3=shutdown
	done        chan struct{}
	workerCount int
}

const (
	stopReasonNone     int32 = 0
	stopReasonPause    int32 = 1
	stopReasonCancel   int32 = 2
	stopReasonShutdown int32 = 3
)

// rateLimiter کنترل‌کننده ساده و دقیق نرخ درخواست (Token Interval) بدون وابستگی خارجی.
type rateLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	nextTime time.Time
}

func newRateLimiter(perSec float64) *rateLimiter {
	if perSec <= 0 {
		return &rateLimiter{}
	}
	interval := time.Duration(float64(time.Second) / perSec)
	if interval < time.Millisecond {
		interval = time.Millisecond
	}
	return &rateLimiter{interval: interval}
}

func (rl *rateLimiter) Wait(ctx context.Context) error {
	if rl == nil || rl.interval <= 0 {
		return nil
	}

	rl.mu.Lock()
	now := time.Now()
	if rl.nextTime.Before(now) {
		rl.nextTime = now
	}
	waitDuration := time.Until(rl.nextTime)
	rl.nextTime = rl.nextTime.Add(rl.interval)
	rl.mu.Unlock()

	if waitDuration <= 0 {
		return nil
	}

	timer := time.NewTimer(waitDuration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Manager موتور هماهنگ‌کننده صف‌های پایدار، Worker Pool، Rate Limiter، ProviderGuard، توقف/ادامه و بازیابی کرش است.
type Manager struct {
	mu              sync.RWMutex
	jobRepo         ops.JobRepository
	settingsRepo    ops.SettingsRepository
	historyRepo     analytics.HistoryRepository
	errorService    *service.ErrorService
	log             *logger.Logger
	providerGuard   *ProviderGuard
	stages          map[string]StageHandler
	activeRuns      map[int64]*activeRun
	progressEmitter ProgressEmitter
	retryBaseDelay  time.Duration
	lastRecovery    ops.RecoveryReport
}

// NewManager نمونه جدیدی از Job Manager را ایجاد می‌کند.
func NewManager(
	jobRepo ops.JobRepository,
	settingsRepo ops.SettingsRepository,
	errorService *service.ErrorService,
	log *logger.Logger,
) *Manager {
	return &Manager{
		jobRepo:        jobRepo,
		settingsRepo:   settingsRepo,
		errorService:   errorService,
		log:            log,
		providerGuard:  NewProviderGuard(2.0),
		stages:         make(map[string]StageHandler),
		activeRuns:     make(map[int64]*activeRun),
		retryBaseDelay: 2 * time.Second,
	}
}

func (m *Manager) SetHistoryRepository(repo analytics.HistoryRepository) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.historyRepo = repo
}

func (m *Manager) SetProviderGuard(guard *ProviderGuard) {
	if guard == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.providerGuard = guard
}

func (m *Manager) ProviderGuard() *ProviderGuard {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.providerGuard
}

func (m *Manager) ProviderGuardStats() []ProviderGuardStats {
	m.mu.RLock()
	guard := m.providerGuard
	m.mu.RUnlock()
	if guard == nil {
		return []ProviderGuardStats{}
	}
	return guard.Stats()
}

func (m *Manager) ResetProviderCircuit(providerID string) {
	m.mu.RLock()
	guard := m.providerGuard
	m.mu.RUnlock()
	if guard != nil {
		guard.ResetCircuit(providerID)
	}
}

func (m *Manager) SetRetryBaseDelay(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retryBaseDelay = d
}

func (m *Manager) SetProgressEmitter(emitter ProgressEmitter) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.progressEmitter = emitter
}

func (m *Manager) RegisterStage(handler StageHandler) {
	if handler == nil || strings.TrimSpace(handler.Name()) == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stages[handler.Name()] = handler
}

func (m *Manager) RecoverOnStartup(ctx context.Context) (ops.RecoveryReport, error) {
	report, err := m.jobRepo.RecoverInterruptedJobs(ctx)
	if err != nil {
		return report, err
	}

	m.mu.Lock()
	m.lastRecovery = report
	m.mu.Unlock()

	if m.log != nil && (report.RecoveredJobs > 0 || report.ResetItems > 0) {
		m.log.Warn(ctx, "job_manager", "صف‌های پردازش ناتمام از اجرای قبلی بازیابی و آماده ادامه دستی شدند.", map[string]any{
			"recoveredJobs":  report.RecoveredJobs,
			"resetItems":     report.ResetItems,
			"recoverableIds": report.RecoverableIDs,
		})
	}

	return report, nil
}

func (m *Manager) LastRecoveryReport() ops.RecoveryReport {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastRecovery
}

func (m *Manager) PreviewJob(ctx context.Context, req ops.CreateJobRequest) (ops.JobPreview, error) {
	ids, summary, err := m.jobRepo.ResolveProductIDsByScope(ctx, req)
	if err != nil {
		return ops.JobPreview{}, err
	}

	cfg := m.resolveRunConfig(ctx, req, summary)
	workerCount := req.WorkerCount
	if workerCount < 1 {
		workerCount = m.loadDefaultSettings(ctx).WorkerCount
	}
	if workerCount > 32 {
		workerCount = 32
	}

	jobType := strings.TrimSpace(req.JobType)
	if jobType == "" {
		jobType = ops.JobTypeLocalCatalogPrep
	}

	return ops.JobPreview{
		ScopeType:             cfg.ScopeType,
		ScopeSummary:          summary,
		JobType:               jobType,
		TargetCount:           len(ids),
		Stages:                cfg.Stages,
		WorkerCount:           workerCount,
		RateLimitPerSec:       cfg.RateLimitPerSec,
		MaxRetries:            cfg.MaxRetries,
		ProviderID:            cfg.ProviderID,
		GeoScope:              cfg.GeoScope,
		Language:              cfg.Language,
		CacheTTLHours:         cfg.CacheTTLHours,
		MaxKeywordsPerProduct: cfg.MaxKeywordsPerProduct,
	}, nil
}

func (m *Manager) CreateAndStartJob(ctx context.Context, req ops.CreateJobRequest) (ops.Job, error) {
	ids, summary, err := m.jobRepo.ResolveProductIDsByScope(ctx, req)
	if err != nil {
		return ops.Job{}, err
	}
	if len(ids) == 0 {
		return ops.Job{}, fmt.Errorf("هیچ محصولی مطابق محدوده «%s» برای پردازش یافت نشد", summary)
	}

	runCfg := m.resolveRunConfig(ctx, req, summary)
	if len(runCfg.Stages) == 0 {
		return ops.Job{}, fmt.Errorf("هیچ مرحله پردازشی برای اجرا تعریف نشده است")
	}

	m.mu.RLock()
	for _, st := range runCfg.Stages {
		if _, exists := m.stages[st]; !exists {
			m.mu.RUnlock()
			return ops.Job{}, fmt.Errorf("مرحله پردازش %q در موتور ثبت نشده است", st)
		}
	}
	histRepo := m.historyRepo
	guard := m.providerGuard
	m.mu.RUnlock()

	workerCount := req.WorkerCount
	if workerCount < 1 {
		workerCount = m.loadDefaultSettings(ctx).WorkerCount
	}
	if workerCount > 32 {
		workerCount = 32
	}

	jobType := strings.TrimSpace(req.JobType)
	if jobType == "" {
		jobType = ops.JobTypeLocalCatalogPrep
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		switch jobType {
		case ops.JobTypeMarketDataFetch:
			title = fmt.Sprintf("دریافت داده‌های بازار (%s / %s) — %s (%d محصول)", runCfg.ProviderID, runCfg.GeoScope, summary, len(ids))
		case ops.JobTypeDemandScoring:
			title = fmt.Sprintf("محاسبه امتیاز تقاضا (Demand Score) — %s (%d محصول)", summary, len(ids))
		default:
			title = fmt.Sprintf("آماده‌سازی کاتالوگ — %s (%d محصول)", summary, len(ids))
		}
	}

	if containsStage(runCfg.Stages, StageKeywordMetricsFetch) && histRepo != nil {
		snap, snapErr := histRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
			RunType:      jobType,
			ScopeSummary: title,
			TargetCount:  len(ids),
		})
		if snapErr != nil {
			return ops.Job{}, fmt.Errorf("خطا در ایجاد Snapshot پردازش گروهی: %w", snapErr)
		}
		runCfg.SnapshotID = snap.ID
		if guard != nil && runCfg.ProviderID != "" {
			guard.ResetCircuit(runCfg.ProviderID)
		}
	}

	cfgBytes, _ := json.Marshal(runCfg)
	created, err := m.jobRepo.CreateJobWithItems(ctx, ops.Job{
		JobType:     jobType,
		Title:       title,
		WorkerCount: workerCount,
		ConfigJSON:  string(cfgBytes),
	}, ids, runCfg.Stages[0], runCfg.MaxRetries)
	if err != nil {
		return ops.Job{}, err
	}

	if m.log != nil {
		m.log.Info(ctx, "job_manager", fmt.Sprintf("صف پردازش #%d با %d محصول ایجاد و آغاز شد.", created.ID, created.TotalItems), map[string]any{
			"jobId":       created.ID,
			"jobType":     jobType,
			"snapshotId":  runCfg.SnapshotID,
			"scope":       runCfg.ScopeType,
			"workerCount": created.WorkerCount,
			"stages":      runCfg.Stages,
		})
	}

	if err := m.startWorkerPool(created, runCfg); err != nil {
		return created, err
	}

	return m.jobRepo.GetJob(ctx, created.ID)
}

func (m *Manager) ResumeJob(ctx context.Context, jobID int64) (ops.Job, error) {
	job, err := m.jobRepo.GetJob(ctx, jobID)
	if err != nil {
		return ops.Job{}, err
	}

	m.mu.RLock()
	_, alreadyRunning := m.activeRuns[jobID]
	guard := m.providerGuard
	m.mu.RUnlock()
	if alreadyRunning {
		return job, nil
	}

	if job.Status == common.StatusCompleted || job.Status == common.StatusCancelled {
		return job, fmt.Errorf("پردازش #%d در وضعیت %q است و قابل ادامه نیست", jobID, job.Status)
	}

	var runCfg jobRunConfig
	if err := json.Unmarshal([]byte(job.ConfigJSON), &runCfg); err != nil || len(runCfg.Stages) == 0 {
		runCfg.Stages = m.defaultStagesForType(job.JobType)
		defaults := m.loadDefaultSettings(ctx)
		runCfg.RateLimitPerSec = defaults.RateLimitPerSec
		runCfg.MaxRetries = defaults.MaxRetries
	}

	if guard != nil && runCfg.ProviderID != "" {
		guard.ResetCircuit(runCfg.ProviderID)
	}

	if m.log != nil {
		m.log.Info(ctx, "job_manager", fmt.Sprintf("ادامه پردازش #%d از وضعیت باقی‌مانده آغاز شد.", jobID), map[string]any{
			"jobId":          jobID,
			"completedItems": job.CompletedItems,
			"totalItems":     job.TotalItems,
		})
	}

	if err := m.startWorkerPool(job, runCfg); err != nil {
		return job, err
	}

	return m.jobRepo.GetJob(ctx, jobID)
}

func (m *Manager) PauseJob(ctx context.Context, jobID int64) (ops.Job, error) {
	m.mu.RLock()
	run, active := m.activeRuns[jobID]
	m.mu.RUnlock()

	if active {
		run.stopReason.Store(stopReasonPause)
		run.cancel()
		<-run.done
	} else {
		_ = m.jobRepo.UpdateJobStatus(ctx, jobID, common.StatusPaused)
	}

	job, err := m.jobRepo.SyncJobCounters(ctx, jobID)
	if err == nil && m.log != nil {
		m.log.Info(ctx, "job_manager", fmt.Sprintf("پردازش #%d به درخواست کاربر متوقف (Paused) شد.", jobID), map[string]any{
			"jobId":          jobID,
			"completedItems": job.CompletedItems,
			"totalItems":     job.TotalItems,
		})
	}
	if err == nil {
		m.emitProgress(job, 0)
	}
	return job, err
}

func (m *Manager) CancelJob(ctx context.Context, jobID int64) (ops.Job, error) {
	m.mu.RLock()
	run, active := m.activeRuns[jobID]
	m.mu.RUnlock()

	if active {
		run.stopReason.Store(stopReasonCancel)
		run.cancel()
		<-run.done
	}

	if err := m.jobRepo.CancelRemainingItems(ctx, jobID); err != nil {
		return ops.Job{}, err
	}
	if err := m.jobRepo.UpdateJobStatus(ctx, jobID, common.StatusCancelled); err != nil {
		return ops.Job{}, err
	}

	job, err := m.jobRepo.SyncJobCounters(ctx, jobID)
	if err == nil && m.log != nil {
		m.log.Warn(ctx, "job_manager", fmt.Sprintf("پردازش #%d لغو شد؛ %d محصول تکمیل‌شده قبلی حفظ گردید.", jobID, job.CompletedItems), map[string]any{
			"jobId": jobID,
		})
	}
	if err == nil {
		m.emitProgress(job, 0)
	}
	return job, err
}

func (m *Manager) RetryFailedJobItems(ctx context.Context, jobID int64) (ops.Job, error) {
	requeued, err := m.jobRepo.RequeueFailedItems(ctx, jobID)
	if err != nil {
		return ops.Job{}, err
	}
	if requeued == 0 {
		return m.jobRepo.GetJob(ctx, jobID)
	}
	return m.ResumeJob(ctx, jobID)
}

func (m *Manager) WaitJob(ctx context.Context, jobID int64) error {
	m.mu.RLock()
	run, active := m.activeRuns[jobID]
	m.mu.RUnlock()
	if !active {
		return nil
	}
	select {
	case <-run.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) StopAllForShutdown() {
	m.mu.RLock()
	runs := make([]*activeRun, 0, len(m.activeRuns))
	for _, r := range m.activeRuns {
		runs = append(runs, r)
	}
	m.mu.RUnlock()

	for _, r := range runs {
		r.stopReason.Store(stopReasonShutdown)
		r.cancel()
	}
	for _, r := range runs {
		<-r.done
	}
}

func (m *Manager) ListJobs(ctx context.Context, limit int) ([]ops.Job, error) {
	return m.jobRepo.ListJobs(ctx, limit)
}

func (m *Manager) ListJobItems(ctx context.Context, jobID int64, status string, page int, pageSize int) (ops.JobItemListResult, error) {
	return m.jobRepo.ListJobItems(ctx, jobID, status, page, pageSize)
}

func (m *Manager) startWorkerPool(job ops.Job, runCfg jobRunConfig) error {
	m.mu.Lock()
	if _, exists := m.activeRuns[job.ID]; exists {
		m.mu.Unlock()
		return nil
	}

	baseCtx := WithJobRunOptions(context.Background(), JobRunOptions{
		JobID:                 job.ID,
		SnapshotID:            runCfg.SnapshotID,
		ProviderID:            runCfg.ProviderID,
		GeoScope:              runCfg.GeoScope,
		Language:              runCfg.Language,
		CacheTTLHours:         runCfg.CacheTTLHours,
		MaxKeywordsPerProduct: runCfg.MaxKeywordsPerProduct,
	})
	runCtx, cancel := context.WithCancel(baseCtx)
	run := &activeRun{
		cancel:      cancel,
		done:        make(chan struct{}),
		workerCount: job.WorkerCount,
	}
	m.activeRuns[job.ID] = run
	m.mu.Unlock()

	if err := m.jobRepo.UpdateJobStatus(context.Background(), job.ID, common.StatusRunning); err != nil {
		m.mu.Lock()
		delete(m.activeRuns, job.ID)
		m.mu.Unlock()
		cancel()
		close(run.done)
		return err
	}

	go m.executeJobLoop(runCtx, run, job, runCfg)
	return nil
}

func (m *Manager) executeJobLoop(runCtx context.Context, run *activeRun, job ops.Job, runCfg jobRunConfig) {
	defer func() {
		m.mu.Lock()
		delete(m.activeRuns, job.ID)
		m.mu.Unlock()
		close(run.done)
	}()

	workerCount := job.WorkerCount
	if workerCount < 1 {
		workerCount = 1
	}

	limiter := newRateLimiter(runCfg.RateLimitPerSec)
	workCh := make(chan ops.JobItemView, workerCount*4)
	itemDoneCh := make(chan struct{}, 1)

	notifyItemDone := func() {
		select {
		case itemDoneCh <- struct{}{}:
		default:
		}
	}

	var (
		inFlight           atomic.Int64
		processedSinceSync atomic.Int64
		lastEmitMu         sync.Mutex
		lastEmit           time.Time
	)

	emitThrottled := func(force bool) {
		lastEmitMu.Lock()
		now := time.Now()
		if !force && now.Sub(lastEmit) < 200*time.Millisecond {
			lastEmitMu.Unlock()
			return
		}
		lastEmit = now
		lastEmitMu.Unlock()

		updated, err := m.jobRepo.SyncJobCounters(context.Background(), job.ID)
		if err == nil {
			m.emitProgress(updated, workerCount)
		}
	}

	var wg sync.WaitGroup
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range workCh {
				if runCtx.Err() != nil {
					_ = m.revertClaimedItem(item)
				} else {
					m.processSingleItem(runCtx, job, item, runCfg, limiter)
					if processedSinceSync.Add(1)%10 == 0 {
						emitThrottled(false)
					}
				}
				inFlight.Add(-1)
				notifyItemDone()
			}
		}()
	}

	batchSize := workerCount * 4
	if batchSize < 20 {
		batchSize = 20
	}
	if batchSize > 100 {
		batchSize = 100
	}

	for {
		if runCtx.Err() != nil {
			break
		}

		batch, err := m.jobRepo.ClaimNextBatch(context.Background(), job.ID, batchSize)
		if err != nil {
			if m.log != nil {
				m.log.Error(context.Background(), "job_manager", "CLAIM_BATCH_ERROR", err.Error(), map[string]any{"jobId": job.ID})
			}
			break
		}

		if len(batch) == 0 {
			if inFlight.Load() > 0 {
				select {
				case <-runCtx.Done():
					goto finishWorkers
				case <-itemDoneCh:
					continue
				case <-time.After(100 * time.Millisecond):
					continue
				}
			}

			retryList, _ := m.jobRepo.ListJobItems(context.Background(), job.ID, string(common.StatusRetryScheduled), 1, 1)
			if retryList.Total > 0 {
				waitDur := 100 * time.Millisecond
				if retryList.Items[0].NextRetryAt != nil {
					until := time.Until(*retryList.Items[0].NextRetryAt)
					if until <= 0 {
						waitDur = 10 * time.Millisecond
					} else if until < 500*time.Millisecond {
						waitDur = until + 15*time.Millisecond
					} else {
						waitDur = 500 * time.Millisecond
					}
				}
				select {
				case <-runCtx.Done():
					goto finishWorkers
				case <-time.After(waitDur):
					continue
				}
			}
			break
		}

		for _, item := range batch {
			if runCtx.Err() != nil {
				_ = m.revertClaimedItem(item)
				continue
			}
			inFlight.Add(1)
			select {
			case <-runCtx.Done():
				inFlight.Add(-1)
				_ = m.revertClaimedItem(item)
			case workCh <- item:
			}
		}
	}

finishWorkers:
	close(workCh)
	wg.Wait()

	reason := run.stopReason.Load()
	finalJob, _ := m.jobRepo.SyncJobCounters(context.Background(), job.ID)

	var finalStatus common.ProcessingStatus
	switch reason {
	case stopReasonPause, stopReasonShutdown:
		finalStatus = common.StatusPaused
	case stopReasonCancel:
		finalStatus = common.StatusCancelled
	default:
		if finalJob.FailedItems > 0 && finalJob.CompletedItems == 0 {
			finalStatus = common.StatusFailed
		} else if finalJob.FailedItems > 0 || finalJob.PartialItems > 0 {
			finalStatus = common.StatusPartiallyCompleted
		} else {
			finalStatus = common.StatusCompleted
		}
	}

	_ = m.jobRepo.UpdateJobStatus(context.Background(), job.ID, finalStatus)
	finalJob, _ = m.jobRepo.SyncJobCounters(context.Background(), job.ID)

	m.mu.RLock()
	histRepo := m.historyRepo
	m.mu.RUnlock()
	if runCfg.SnapshotID > 0 && histRepo != nil {
		_, _ = histRepo.FinishSnapshot(context.Background(), analytics.FinishSnapshotInput{
			SnapshotID:     runCfg.SnapshotID,
			CompletedCount: finalJob.CompletedItems,
			NoDataCount:    finalJob.NoDataItems,
			FailedCount:    finalJob.FailedItems + finalJob.PartialItems,
			Status:         finalStatus,
		})
	}

	m.emitProgress(finalJob, 0)

	if m.log != nil && reason == stopReasonNone {
		m.log.Info(context.Background(), "job_manager", fmt.Sprintf("پردازش #%d با وضعیت %s پایان یافت.", job.ID, finalStatus), map[string]any{
			"jobId":          job.ID,
			"snapshotId":     runCfg.SnapshotID,
			"completedItems": finalJob.CompletedItems,
			"partialItems":   finalJob.PartialItems,
			"failedItems":    finalJob.FailedItems,
			"noDataItems":    finalJob.NoDataItems,
			"totalItems":     finalJob.TotalItems,
		})
	}
}

func (m *Manager) processSingleItem(
	runCtx context.Context,
	job ops.Job,
	item ops.JobItemView,
	runCfg jobRunConfig,
	limiter *rateLimiter,
) {
	completedStages := parseStageList(item.CompletedStagesJSON)
	completedSet := make(map[string]struct{}, len(completedStages))
	for _, st := range completedStages {
		completedSet[st] = struct{}{}
	}

	hadNoData := false

	for _, stageName := range runCfg.Stages {
		if _, alreadyDone := completedSet[stageName]; alreadyDone {
			continue
		}

		if runCtx.Err() != nil {
			_ = m.revertClaimedItemWithStages(item, completedStages)
			return
		}

		if err := limiter.Wait(runCtx); err != nil {
			_ = m.revertClaimedItemWithStages(item, completedStages)
			return
		}

		m.mu.RLock()
		handler := m.stages[stageName]
		retryBase := m.retryBaseDelay
		m.mu.RUnlock()

		if handler == nil {
			continue
		}

		err := handler.Execute(runCtx, item)
		if err != nil {
			if errors.Is(err, context.Canceled) || (errors.Is(err, context.DeadlineExceeded) && runCtx.Err() != nil) {
				_ = m.revertClaimedItemWithStages(item, completedStages)
				return
			}

			if errors.Is(err, ErrNoData) {
				hadNoData = true
				completedSet[stageName] = struct{}{}
				completedStages = append(completedStages, stageName)
				stagesJSON := encodeStageList(completedStages)
				_ = m.jobRepo.SaveItemStageCheckpoint(context.Background(), item.ID, stageName, stagesJSON)
				continue
			}

			var stErr *StageError
			category := common.ErrCategoryInternalProcessing
			errCode := "STAGE_ERROR"
			errMsg := err.Error()
			techDetails := ""
			retryable := true

			if errors.As(err, &stErr) {
				category = stErr.Category
				errCode = stErr.Code
				errMsg = stErr.Message
				techDetails = stErr.Technical
				retryable = stErr.Retryable
			}

			stagesJSON := encodeStageList(completedStages)
			nextRetryCount := item.RetryCount + 1

			if retryable && nextRetryCount <= item.MaxRetries {
				backoff := retryBase * time.Duration(1<<uint(nextRetryCount-1))
				nextAt := time.Now().UTC().Add(backoff)
				_ = m.jobRepo.MarkItemFailed(
					context.Background(),
					item.ID,
					item.ProductID,
					common.StatusRetryScheduled,
					nextRetryCount,
					&nextAt,
					stagesJSON,
					errCode,
					errMsg,
				)
				if m.log != nil {
					pid := item.ProductID
					m.log.Log(context.Background(), logger.Entry{
						Level:         common.LogLevelWarn,
						OperationID:   fmt.Sprintf("job-%d", job.ID),
						ProductID:     &pid,
						ProductName:   item.ProductName,
						Module:        "job_manager",
						RequestType:   stageName,
						RequestStatus: "retry_scheduled",
						RetryCount:    nextRetryCount,
						ErrorCode:     errCode,
						Message:       fmt.Sprintf("تلاش مجدد #%d برای مرحله %s زمان‌بندی شد: %s", nextRetryCount, stageName, errMsg),
					})
				}
				return
			}

			finalItemStatus := common.StatusFailed
			if len(completedStages) > 0 {
				finalItemStatus = common.StatusPartiallyCompleted
			}

			_ = m.jobRepo.MarkItemFailed(
				context.Background(),
				item.ID,
				item.ProductID,
				finalItemStatus,
				nextRetryCount,
				nil,
				stagesJSON,
				errCode,
				errMsg,
			)

			if m.errorService != nil {
				jid := job.ID
				jiID := item.ID
				pid := item.ProductID
				_, _ = m.errorService.RecordError(context.Background(), ops.RecordErrorInput{
					JobID:            &jid,
					JobItemID:        &jiID,
					ProductID:        &pid,
					ProductName:      item.ProductName,
					Stage:            stageName,
					ErrorCategory:    category,
					ErrorCode:        errCode,
					ErrorMessage:     errMsg,
					TechnicalDetails: techDetails,
					RetryCount:       nextRetryCount,
				})
			}
			return
		}

		completedSet[stageName] = struct{}{}
		completedStages = append(completedStages, stageName)
		stagesJSON := encodeStageList(completedStages)
		_ = m.jobRepo.SaveItemStageCheckpoint(context.Background(), item.ID, stageName, stagesJSON)
	}

	stagesJSON := encodeStageList(completedStages)
	_ = m.jobRepo.MarkItemCompleted(context.Background(), item.ID, item.ProductID, hadNoData, stagesJSON, true)
}

func (m *Manager) revertClaimedItem(item ops.JobItemView) error {
	return m.revertClaimedItemWithStages(item, parseStageList(item.CompletedStagesJSON))
}

func (m *Manager) revertClaimedItemWithStages(item ops.JobItemView, completedStages []string) error {
	status := common.StatusPending
	if len(completedStages) > 0 {
		status = common.StatusPartiallyCompleted
	}
	return m.jobRepo.MarkItemFailed(
		context.Background(),
		item.ID,
		item.ProductID,
		status,
		item.RetryCount,
		nil,
		encodeStageList(completedStages),
		"",
		"",
	)
}

func (m *Manager) emitProgress(job ops.Job, activeWorkers int) {
	m.mu.RLock()
	emitter := m.progressEmitter
	m.mu.RUnlock()
	if emitter == nil {
		return
	}

	doneCount := job.CompletedItems + job.FailedItems + job.PartialItems
	remaining := job.TotalItems - doneCount
	if remaining < 0 {
		remaining = 0
	}
	pct := 0.0
	if job.TotalItems > 0 {
		pct = math.Round((float64(doneCount)/float64(job.TotalItems))*1000) / 10
		if pct > 100 {
			pct = 100
		}
	}

	emitter(ops.JobProgressEvent{
		Job:             job,
		ProgressPercent: pct,
		RemainingItems:  remaining,
		ActiveWorkers:   activeWorkers,
	})
}

func (m *Manager) loadDefaultSettings(ctx context.Context) ops.ProcessingSettings {
	if m.settingsRepo != nil {
		if cfg, err := m.settingsRepo.GetProcessingSettings(ctx); err == nil {
			return cfg
		}
	}
	return ops.ProcessingSettings{
		WorkerCount:       4,
		RequestTimeoutSec: 30,
		MaxRetries:        3,
		RateLimitPerSec:   20,
	}
}

func (m *Manager) resolveRunConfig(ctx context.Context, req ops.CreateJobRequest, summary string) jobRunConfig {
	defaults := m.loadDefaultSettings(ctx)
	stages := req.Stages
	if len(stages) == 0 {
		stages = m.defaultStagesForType(req.JobType)
	}

	rateLimit := req.RateLimitPerSec
	if rateLimit < 0 {
		rateLimit = defaults.RateLimitPerSec
	}
	maxRetries := req.MaxRetries
	if maxRetries <= 0 {
		maxRetries = defaults.MaxRetries
	}

	scopeType := strings.TrimSpace(req.ScopeType)
	if scopeType == "" {
		scopeType = ops.ScopeUnprocessed
	}

	providerID := strings.TrimSpace(req.ProviderID)
	language := strings.ToLower(strings.TrimSpace(req.Language))
	geoScope := strings.TrimSpace(req.GeoScope)
	cacheTTL := req.CacheTTLHours
	maxKw := req.MaxKeywordsPerProduct

	if containsStage(stages, StageKeywordMetricsFetch) {
		if providerID == "" {
			providerID = "google_ads"
		}
		if language == "" {
			language = "all"
		}
		if geoScope == "" {
			if language == "all" {
				geoScope = "Global-All"
			} else {
				geoScope = "Global-FA"
			}
		}
		if cacheTTL <= 0 {
			cacheTTL = 720
		}
		if maxKw <= 0 {
			maxKw = 8
		}
	}

	return jobRunConfig{
		Stages:                stages,
		RateLimitPerSec:       rateLimit,
		MaxRetries:            maxRetries,
		ScopeType:             scopeType,
		ScopeSummary:          summary,
		ProviderID:            providerID,
		GeoScope:              geoScope,
		Language:              language,
		CacheTTLHours:         cacheTTL,
		MaxKeywordsPerProduct: maxKw,
	}
}

func (m *Manager) defaultStagesForType(jobType string) []string {
	switch jobType {
	case ops.JobTypeMarketDataFetch:
		return []string{"catalog_validate", "keyword_extract", StageKeywordMetricsFetch}
	case ops.JobTypeDemandScoring:
		return []string{StageDemandScoreCalc}
	default:
		return []string{"catalog_validate", "local_keyword_seed"}
	}
}

func containsStage(stages []string, target string) bool {
	for _, st := range stages {
		if st == target {
			return true
		}
	}
	return false
}

func parseStageList(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func encodeStageList(stages []string) string {
	if len(stages) == 0 {
		return "[]"
	}
	b, err := json.Marshal(stages)
	if err != nil {
		return "[]"
	}
	return string(b)
}