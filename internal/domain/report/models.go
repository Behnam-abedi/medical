package report

import (
	"context"

	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
)

// MonthlyReportKPIs شاخص‌های کلیدی کاملاً واقعی در لحظه تولید گزارش (بدون هیچ عدد ساختگی).
type MonthlyReportKPIs struct {
	TotalActiveProducts         int      `json:"totalActiveProducts"`
	ScoredProductsCount         int      `json:"scoredProductsCount"`
	UnscoredProductsCount       int      `json:"unscoredProductsCount"`
	RisingCount                 int      `json:"risingCount"`
	FallingCount                int      `json:"fallingCount"`
	StableCount                 int      `json:"stableCount"`
	SeasonalCount               int      `json:"seasonalCount"`
	HighPriorityCount           int      `json:"highPriorityCount"`
	AvgDemandScore              *float64 `json:"avgDemandScore"`
	AvgBusinessOpportunityScore *float64 `json:"avgBusinessOpportunityScore"`
	TotalOpportunities          int      `json:"totalOpportunities"`
	OpenErrorsCount             int      `json:"openErrorsCount"`
	MonthAIAnalysesCount        int      `json:"monthAiAnalysesCount"`
	MonthAICostUSD              float64  `json:"monthAiCostUsd"`
}

// MonthlyComparisonDelta مقایسه تغییرات شاخص‌ها نسبت به آخرین گزارش ذخیره‌شده قبلی.
type MonthlyComparisonDelta struct {
	PreviousReportID    *int64   `json:"previousReportId"`
	PreviousReportMonth string   `json:"previousReportMonth"`
	Comparable          bool     `json:"comparable"`
	Note                string   `json:"note"`
	ScoredDelta         *int     `json:"scoredDelta"`
	RisingDelta         *int     `json:"risingDelta"`
	OpportunitiesDelta  *int     `json:"opportunitiesDelta"`
	AvgDemandDelta      *float64 `json:"avgDemandDelta"`
	AvgBusinessDelta    *float64 `json:"avgBusinessDelta"`
}

// CategoryReportStat آمار واقعی هر دسته‌بندی پزشکی در گزارش ماهانه.
type CategoryReportStat struct {
	CategoryName     string   `json:"categoryName"`
	ProductCount     int      `json:"productCount"`
	ScoredCount      int      `json:"scoredCount"`
	AvgDemandScore   *float64 `json:"avgDemandScore"`
	AvgBusinessScore *float64 `json:"avgBusinessScore"`
}

// MonthlyReportSummary نمای خلاصه یک گزارش برای لیست آرشیو.
type MonthlyReportSummary struct {
	ID                int64             `json:"id"`
	ReportMonth       string            `json:"reportMonth"`
	Title             string            `json:"title"`
	ScoringVersionTag string            `json:"scoringVersionTag"`
	MinConfidence     float64           `json:"minConfidence"`
	Notes             string            `json:"notes"`
	KPIs              MonthlyReportKPIs `json:"kpis"`
	GeneratedAt       string            `json:"generatedAt"`
}

// MonthlyReportRecord گزارش کامل ماهانه مدیریتی (Append-Only و قابل خروجی به Excel و HTML/PDF).
type MonthlyReportRecord struct {
	ID                int64                             `json:"id"`
	ReportMonth       string                            `json:"reportMonth"`
	Title             string                            `json:"title"`
	ScoringVersionTag string                            `json:"scoringVersionTag"`
	MinConfidence     float64                           `json:"minConfidence"`
	Notes             string                            `json:"notes"`
	KPIs              MonthlyReportKPIs                 `json:"kpis"`
	Comparison        MonthlyComparisonDelta            `json:"comparison"`
	TopProducts       []analytics.RankedProductItem     `json:"topProducts"`
	Opportunities     []analytics.MarketOpportunityItem `json:"opportunities"`
	TopCategories     []CategoryReportStat              `json:"topCategories"`
	AIHighlights      []domainai.AnalysisRecord         `json:"aiHighlights"`
	GeneratedAt       string                            `json:"generatedAt"`
}

// GenerateMonthlyReportRequest ورودی تولید دستی یک گزارش ماهانه مدیریتی جدید.
type GenerateMonthlyReportRequest struct {
	ReportMonth   string  `json:"reportMonth"` // YYYY-MM (خالی -> ماه جاری UTC)
	Title         string  `json:"title"`
	MinConfidence float64 `json:"minConfidence"` // پیش‌فرض ۴۰
	TopLimit      int     `json:"topLimit"`      // پیش‌فرض ۲۰، حداکثر ۱۰۰
	Notes         string  `json:"notes"`
}

// ExportReportRequest ورودی خروجی گرفتن از یک گزارش ماهانه به Excel یا گزارش چاپی HTML/PDF.
type ExportReportRequest struct {
	ReportID     int64  `json:"reportId"`
	Format       string `json:"format"` // xlsx | html
	OutputPath   string `json:"outputPath"`
	CalendarMode string `json:"calendarMode"` // jalali | gregorian
}

// ExportReportResult نتیجه خروجی فایل گزارش ماهانه.
type ExportReportResult struct {
	ReportID   int64    `json:"reportId"`
	Format     string   `json:"format"`
	FilePath   string   `json:"filePath"`
	Sheets     []string `json:"sheets"`
	SizeBytes  int64    `json:"sizeBytes"`
	DurationMs int64    `json:"durationMs"`
}

// Repository قرارداد مستقل لایه دیتابیس برای گزارش‌های ماهانه مدیریتی.
type Repository interface {
	ComputeCatalogMetrics(ctx context.Context, minConfidence float64) (MonthlyReportKPIs, []CategoryReportStat, string, error)
	SaveReport(ctx context.Context, rec MonthlyReportRecord) (MonthlyReportRecord, error)
	GetReportByID(ctx context.Context, id int64) (*MonthlyReportRecord, error)
	GetLatestBefore(ctx context.Context, excludeID int64) (*MonthlyReportSummary, error)
	ListReports(ctx context.Context, limit int) ([]MonthlyReportSummary, error)
	DeleteReport(ctx context.Context, id int64) error
}