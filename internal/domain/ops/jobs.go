package ops

import (
	"context"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
)

const (
	JobTypeLocalCatalogPrep = "local_catalog_prep"
	JobTypeMarketDataFetch  = "market_data_fetch"
	JobTypeDemandScoring    = "demand_scoring"
)

const (
	ScopeAll         = "all"
	ScopeUnprocessed = "unprocessed"
	ScopeSelected    = "selected"
	ScopeFiltered    = "filtered"
	ScopeCategories  = "categories"
	ScopeRetryFailed = "retry_failed"
)

// CreateJobRequest ورودی ساخت یک عملیات پردازش دستی توسط کاربر.
type CreateJobRequest struct {
	Title                 string                   `json:"title"`
	JobType               string                   `json:"jobType"`
	ScopeType             string                   `json:"scopeType"` // all | unprocessed | selected | filtered | categories | retry_failed
	ProductIDs            []int64                  `json:"productIds"`
	CategoryIDs           []int64                  `json:"categoryIds"`
	FilterQuery           product.ProductListQuery `json:"filterQuery"`
	WorkerCount           int                      `json:"workerCount"`
	RateLimitPerSec       float64                  `json:"rateLimitPerSec"`
	MaxRetries            int                      `json:"maxRetries"`
	Stages                []string                 `json:"stages"`
	ProviderID            string                   `json:"providerId"`
	GeoScope              string                   `json:"geoScope"`
	Language              string                   `json:"language"`
	CacheTTLHours         int                      `json:"cacheTtlHours"`
	MaxKeywordsPerProduct int                      `json:"maxKeywordsPerProduct"`
}

// JobPreview پیش‌نمایش شفاف تعداد محصولات و نوع عملیات پیش از تأیید شروع توسط کاربر.
type JobPreview struct {
	ScopeType             string   `json:"scopeType"`
	ScopeSummary          string   `json:"scopeSummary"`
	JobType               string   `json:"jobType"`
	TargetCount           int      `json:"targetCount"`
	Stages                []string `json:"stages"`
	WorkerCount           int      `json:"workerCount"`
	RateLimitPerSec       float64  `json:"rateLimitPerSec"`
	MaxRetries            int      `json:"maxRetries"`
	ProviderID            string   `json:"providerId,omitempty"`
	GeoScope              string   `json:"geoScope,omitempty"`
	Language              string   `json:"language,omitempty"`
	CacheTTLHours         int      `json:"cacheTtlHours,omitempty"`
	MaxKeywordsPerProduct int      `json:"maxKeywordsPerProduct,omitempty"`
}

// JobItemView نمای هر آیتم صف همراه با نام محصول برای نمایش در UI.
type JobItemView struct {
	JobItem
	ProductName string `json:"productName"`
}

// JobItemListResult لیست صفحه‌بندی‌شده اقلام یک Job.
type JobItemListResult struct {
	Items      []JobItemView `json:"items"`
	Total      int64         `json:"total"`
	Page       int           `json:"page"`
	PageSize   int           `json:"pageSize"`
	TotalPages int           `json:"totalPages"`
}

// JobProgressEvent رویداد زنده پیشرفت پردازش برای ارسال به رابط کاربری.
type JobProgressEvent struct {
	Job             Job     `json:"job"`
	ProgressPercent float64 `json:"progressPercent"`
	RemainingItems  int     `json:"remainingItems"`
	ActiveWorkers   int     `json:"activeWorkers"`
}

// RecoveryReport گزارش بازیابی خودکار صف‌های ناتمام پس از کرش یا بسته شدن ناگهانی.
type RecoveryReport struct {
	RecoveredJobs  int     `json:"recoveredJobs"`
	ResetItems     int64   `json:"resetItems"`
	RecoverableIDs []int64 `json:"recoverableIds"`
}

// ProcessingSettings تنظیمات پایدار Worker Pool و کنترل درخواست‌ها در app_settings.
type ProcessingSettings struct {
	WorkerCount       int     `json:"workerCount"`
	RequestTimeoutSec int     `json:"requestTimeoutSec"`
	MaxRetries        int     `json:"maxRetries"`
	RateLimitPerSec   float64 `json:"rateLimitPerSec"`
}

// JobRepository قرارداد مستقل دسترسی به صف‌های پردازش و Checkpointها.
type JobRepository interface {
	ResolveProductIDsByScope(ctx context.Context, req CreateJobRequest) ([]int64, string, error)
	CreateJobWithItems(ctx context.Context, job Job, productIDs []int64, initialStage string, maxRetries int) (Job, error)
	GetJob(ctx context.Context, jobID int64) (Job, error)
	ListJobs(ctx context.Context, limit int) ([]Job, error)
	ListJobItems(ctx context.Context, jobID int64, status string, page int, pageSize int) (JobItemListResult, error)
	ClaimNextBatch(ctx context.Context, jobID int64, limit int) ([]JobItemView, error)
	SaveItemStageCheckpoint(ctx context.Context, itemID int64, currentStage string, completedStagesJSON string) error
	MarkItemCompleted(ctx context.Context, itemID int64, productID int64, isNoData bool, completedStagesJSON string, markProductCompleted bool) error
	MarkItemFailed(ctx context.Context, itemID int64, productID int64, status common.ProcessingStatus, retryCount int, nextRetryAt *time.Time, completedStagesJSON string, errCode string, errMsg string) error
	UpdateJobStatus(ctx context.Context, jobID int64, status common.ProcessingStatus) error
	SyncJobCounters(ctx context.Context, jobID int64) (Job, error)
	CancelRemainingItems(ctx context.Context, jobID int64) error
	RequeueFailedItems(ctx context.Context, jobID int64) (int64, error)
	RecoverInterruptedJobs(ctx context.Context) (RecoveryReport, error)
}

// SettingsRepository قرارداد خواندن و ذخیره تنظیمات غیرحساس هسته.
type SettingsRepository interface {
	GetProcessingSettings(ctx context.Context) (ProcessingSettings, error)
	SaveProcessingSettings(ctx context.Context, cfg ProcessingSettings) error
}