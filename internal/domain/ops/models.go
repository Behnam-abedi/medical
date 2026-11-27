package ops

import (
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// Job رکورد اصلی هر عملیات پردازش گروهی با قابلیت توقف، ادامه و بازیابی.
type Job struct {
	ID             int64                   `json:"id"`
	JobType        string                  `json:"jobType"`
	Title          string                  `json:"title"`
	Status         common.ProcessingStatus `json:"status"`
	TotalItems     int                     `json:"totalItems"`
	CompletedItems int                     `json:"completedItems"`
	PartialItems   int                     `json:"partialItems"`
	FailedItems    int                     `json:"failedItems"`
	NoDataItems    int                     `json:"noDataItems"`
	WorkerCount    int                     `json:"workerCount"`
	ConfigJSON     string                  `json:"configJson"`
	StartedAt      *time.Time              `json:"startedAt"`
	PausedAt       *time.Time              `json:"pausedAt"`
	FinishedAt     *time.Time              `json:"finishedAt"`
	CreatedAt      time.Time               `json:"createdAt"`
	UpdatedAt      time.Time               `json:"updatedAt"`
}

// JobItem وضعیت مرحله‌به‌مرحله هر محصول درون صف پردازش (Checkpointing و Idempotency).
type JobItem struct {
	ID                  int64                   `json:"id"`
	JobID               int64                   `json:"jobId"`
	ProductID           int64                   `json:"productId"`
	Priority            int                     `json:"priority"`
	Status              common.ProcessingStatus `json:"status"`
	CurrentStage        string                  `json:"currentStage"`
	CompletedStagesJSON string                  `json:"completedStagesJson"`
	RetryCount          int                     `json:"retryCount"`
	MaxRetries          int                     `json:"maxRetries"`
	NextRetryAt         *time.Time              `json:"nextRetryAt"`
	IdempotencyKey      string                  `json:"idempotencyKey"`
	LastErrorCode       string                  `json:"lastErrorCode"`
	LastErrorMessage    string                  `json:"lastErrorMessage"`
	StartedAt           *time.Time              `json:"startedAt"`
	FinishedAt          *time.Time              `json:"finishedAt"`
	UpdatedAt           time.Time               `json:"updatedAt"`
}

// ErrorRecord رکورد مرکز خطاها (Failed Products & Error Center).
type ErrorRecord struct {
	ID               int64                `json:"id"`
	JobID            *int64               `json:"jobId"`
	JobItemID        *int64               `json:"jobItemId"`
	ProductID        *int64               `json:"productId"`
	ProductName      string               `json:"productName"`
	Stage            string               `json:"stage"`
	ErrorCategory    common.ErrorCategory `json:"errorCategory"`
	ErrorCode        string               `json:"errorCode"`
	ErrorMessage     string               `json:"errorMessage"`
	TechnicalDetails string               `json:"technicalDetails"`
	RetryCount       int                  `json:"retryCount"`
	Status           string               `json:"status"`
	OccurredAt       time.Time            `json:"occurredAt"`
	ResolvedAt       *time.Time           `json:"resolvedAt"`
}

// SystemLog رکورد ساختاریافته لاگ جهت جستجو و فیلتر در رابط کاربری.
type SystemLog struct {
	ID            int64           `json:"id"`
	CreatedAt     time.Time       `json:"createdAt"`
	Level         common.LogLevel `json:"level"`
	OperationID   string          `json:"operationId"`
	ProductID     *int64          `json:"productId"`
	ProductName   string          `json:"productName"`
	Module        string          `json:"module"`
	APIName       string          `json:"apiName"`
	RequestType   string          `json:"requestType"`
	DurationMs    int64           `json:"durationMs"`
	RequestStatus string          `json:"requestStatus"`
	RetryCount    int             `json:"retryCount"`
	ErrorCode     string          `json:"errorCode"`
	Message       string          `json:"message"`
	DetailsJSON   string          `json:"detailsJson"`
}

// AppSetting تنظیمات غیرحساس نرم‌افزار (کلیدهای API هرگز اینجا ذخیره نمی‌شوند).
type AppSetting struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	Category  string    `json:"category"`
	UpdatedAt time.Time `json:"updatedAt"`
}