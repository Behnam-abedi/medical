package common

// ثابت‌های استاندارد جهت روند تقاضا (هماهنگ با قید CHECK جدول product_scores_history).
const (
	TrendRising           = "rising"
	TrendFalling          = "falling"
	TrendStable           = "stable"
	TrendInsufficientData = "insufficient_data"
)

// ثابت‌های استاندارد وضعیت فصلی بودن تقاضا (هماهنگ با قید CHECK جدول product_scores_history).
const (
	SeasonalitySeasonal     = "seasonal"
	SeasonalityNonSeasonal  = "non_seasonal"
	SeasonalityInsufficient = "insufficient_data"
)