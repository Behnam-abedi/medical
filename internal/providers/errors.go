package providers

import (
	"fmt"

	"medmarket-intelligence/internal/domain/common"
)

// ProviderError خطای ساختاریافته منابع خارجی جهت طبقه‌بندی دقیق در مرکز خطاها و تصمیم‌گیری Retry.
type ProviderError struct {
	ProviderID string
	Category   common.ErrorCategory
	HTTPStatus int
	Code       string
	Message    string
	Technical  string
	Retryable  bool
}

func (e *ProviderError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("[%s] %s", e.Code, e.Message)
	}
	return e.Message
}