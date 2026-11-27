package common

// DataStatus وضعیت اعتبار هر داده خارجی را به‌صورت قطعی تفکیک می‌کند.
type DataStatus string

const (
	DataStatusAvailable  DataStatus = "data_available"
	DataStatusNoData     DataStatus = "no_data"
	DataStatusFetchError DataStatus = "fetch_error"
)

// DataNature ماهیت واقعی عدد دریافت‌شده از منبع را مشخص می‌کند.
type DataNature string

const (
	DataNatureActual          DataNature = "actual"
	DataNatureSourceEstimated DataNature = "source_estimated"
	DataNatureRelativeIndex   DataNature = "relative_index"
)

// ProcessingStatus وضعیت‌های ۸گانه پردازش محصولات و صف‌ها.
type ProcessingStatus string

const (
	StatusPending            ProcessingStatus = "pending"
	StatusRunning            ProcessingStatus = "running"
	StatusCompleted          ProcessingStatus = "completed"
	StatusPartiallyCompleted ProcessingStatus = "partially_completed"
	StatusFailed             ProcessingStatus = "failed"
	StatusPaused             ProcessingStatus = "paused"
	StatusCancelled          ProcessingStatus = "cancelled"
	StatusRetryScheduled     ProcessingStatus = "retry_scheduled"
)

// ErrorCategory طبقه‌بندی استاندارد خطاها در مرکز خطاها (No Data هرگز خطا ثبت نمی‌شود).
type ErrorCategory string

const (
	ErrCategoryNetwork            ErrorCategory = "network_error"
	ErrCategoryAPIAuth            ErrorCategory = "api_authentication_error"
	ErrCategoryAPIQuota           ErrorCategory = "api_quota_error"
	ErrCategoryAPIRateLimit       ErrorCategory = "api_rate_limit"
	ErrCategoryInvalidKeyword     ErrorCategory = "invalid_keyword"
	ErrCategoryDatabase           ErrorCategory = "database_error"
	ErrCategoryParsing            ErrorCategory = "parsing_error"
	ErrCategoryInternalProcessing ErrorCategory = "internal_processing_error"
)

// LogLevel سطوح استاندارد سیستم لاگ ساختاریافته.
type LogLevel string

const (
	LogLevelDebug LogLevel = "DEBUG"
	LogLevelInfo  LogLevel = "INFO"
	LogLevelWarn  LogLevel = "WARN"
	LogLevelError LogLevel = "ERROR"
	LogLevelFatal LogLevel = "FATAL"
)