package ops

import (
	"context"

	"medmarket-intelligence/internal/domain/common"
)

// LogQuery پارامترهای جستجو، فیلتر و صفحه‌بندی سیستم لاگ.
type LogQuery struct {
	Search        string `json:"search"`
	Level         string `json:"level"`
	Module        string `json:"module"`
	APIName       string `json:"apiName"`
	OperationID   string `json:"operationId"`
	ProductQuery  string `json:"productQuery"`
	ProductID     *int64 `json:"productId"`
	ErrorCode     string `json:"errorCode"`
	RequestStatus string `json:"requestStatus"`
	DateFrom      string `json:"dateFrom"`
	DateTo        string `json:"dateTo"`
	Page          int    `json:"page"`
	PageSize      int    `json:"pageSize"`
}

// LogListResult خروجی صفحه‌بندی‌شده لاگ‌ها.
type LogListResult struct {
	Items      []SystemLog `json:"items"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"pageSize"`
	TotalPages int         `json:"totalPages"`
}

// LogFilterOptions گزینه‌های واقعی موجود در دیتابیس برای فیلترهای لاگ.
type LogFilterOptions struct {
	Modules    []string `json:"modules"`
	APINames   []string `json:"apiNames"`
	ErrorCodes []string `json:"errorCodes"`
}

// LogRepository قرارداد مستقل ذخیره‌سازی و خواندن لاگ‌ها.
type LogRepository interface {
	Insert(ctx context.Context, entry SystemLog) (int64, error)
	List(ctx context.Context, query LogQuery) (LogListResult, error)
	ListForExport(ctx context.Context, query LogQuery) ([]SystemLog, error)
	GetFilterOptions(ctx context.Context) (LogFilterOptions, error)
	ListProductRetryHistory(ctx context.Context, productID int64, limit int) ([]SystemLog, error)
}

// RecordErrorInput ورودی ثبت خطای واقعی در مرکز خطاها (No Data مجاز نیست).
type RecordErrorInput struct {
	JobID            *int64
	JobItemID        *int64
	ProductID        *int64
	ProductName      string
	Stage            string
	ErrorCategory    common.ErrorCategory
	ErrorCode        string
	ErrorMessage     string
	TechnicalDetails string
	RetryCount       int
}

// ErrorQuery پارامترهای فیلتر و صفحه‌بندی مرکز خطاها.
type ErrorQuery struct {
	Search        string `json:"search"`
	ErrorCategory string `json:"errorCategory"`
	Status        string `json:"status"`
	Stage         string `json:"stage"`
	DateFrom      string `json:"dateFrom"`
	DateTo        string `json:"dateTo"`
	Page          int    `json:"page"`
	PageSize      int    `json:"pageSize"`
}

// ErrorListResult خروجی صفحه‌بندی‌شده محصولات ناموفق.
type ErrorListResult struct {
	Items      []ErrorRecord `json:"items"`
	Total      int64         `json:"total"`
	Page       int           `json:"page"`
	PageSize   int           `json:"pageSize"`
	TotalPages int           `json:"totalPages"`
}

// ErrorSummary آمار خلاصه مرکز خطاها به تفکیک وضعیت و دسته خطا.
type ErrorSummary struct {
	TotalErrors     int64            `json:"totalErrors"`
	OpenCount       int64            `json:"openCount"`
	RetryingCount   int64            `json:"retryingCount"`
	ResolvedCount   int64            `json:"resolvedCount"`
	DismissedCount  int64            `json:"dismissedCount"`
	CategoryCounts  map[string]int64 `json:"categoryCounts"`
	AvailableStages []string         `json:"availableStages"`
}

// ErrorActionResult گزارش نتیجه عملیات گروهی یا تکی روی خطاها (Retry / Remove / Resolve / Delete / Clear).
type ErrorActionResult struct {
	AffectedErrors   int64  `json:"affectedErrors"`
	AffectedProducts int64  `json:"affectedProducts"`
	Message          string `json:"message"`
}

// ErrorRepository قرارداد مستقل دسترسی به مرکز خطاها.
type ErrorRepository interface {
	Record(ctx context.Context, input RecordErrorInput) (ErrorRecord, error)
	List(ctx context.Context, query ErrorQuery) (ErrorListResult, error)
	ListForExport(ctx context.Context, query ErrorQuery) ([]ErrorRecord, error)
	Summary(ctx context.Context) (ErrorSummary, error)
	ScheduleRetry(ctx context.Context, errorIDs []int64, allOpen bool) (ErrorActionResult, error)
	RemoveFromQueue(ctx context.Context, errorIDs []int64) (ErrorActionResult, error)
	Resolve(ctx context.Context, errorIDs []int64) (ErrorActionResult, error)
	DeleteErrors(ctx context.Context, errorIDs []int64) (ErrorActionResult, error)
	ClearAll(ctx context.Context) (ErrorActionResult, error)
}