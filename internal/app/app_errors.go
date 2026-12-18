package app

import "medmarket-intelligence/internal/domain/ops"

// DeleteErrorItems خطاهای انتخاب‌شده را به‌طور کامل از مرکز خطاها پاک کرده و تلاش مجدد برای محصولات مرتبط را متوقف می‌کند.
func (a *App) DeleteErrorItems(errorIDs []int64) (ops.ErrorActionResult, error) {
	return a.errorService.DeleteErrors(a.runtimeCtx(), errorIDs)
}

// ClearAllErrors کل لیست مرکز خطاها را خالی کرده و محصولات ناموفق/در صف Retry را از تلاش مجدد خارج می‌کند.
func (a *App) ClearAllErrors() (ops.ErrorActionResult, error) {
	return a.errorService.ClearAll(a.runtimeCtx())
}