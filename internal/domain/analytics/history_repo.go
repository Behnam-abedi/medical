package analytics

import (
	"context"
	"time"

	"medmarket-intelligence/internal/domain/common"
)

// CreateSnapshotInput ورودی ایجاد شناسه مستقل برای هر نوبت بروزرسانی دستی.
type CreateSnapshotInput struct {
	RunType      string `json:"runType"`
	ScopeSummary string `json:"scopeSummary"`
	TargetCount  int    `json:"targetCount"`
}

// FinishSnapshotInput ورودی ثبت آمار نهایی هر نوبت بروزرسانی.
type FinishSnapshotInput struct {
	SnapshotID     int64                   `json:"snapshotId"`
	CompletedCount int                     `json:"completedCount"`
	NoDataCount    int                     `json:"noDataCount"`
	FailedCount    int                     `json:"failedCount"`
	Status         common.ProcessingStatus `json:"status"`
}

// MonthlyVolumeInput یک نقطه ماهانه واقعی برای ذخیره در keyword_monthly_volumes.
type MonthlyVolumeInput struct {
	YearMonth    string            `json:"yearMonth"`    // قالب YYYY-MM
	SearchVolume *int64            `json:"searchVolume"` // nil برای ماه فاقد داده
	DataStatus   common.DataStatus `json:"dataStatus"`
}

// SaveKeywordMetricInput ورودی استاندارد ثبت یک رکورد تاریخی متریک کلمه کلیدی (Append-Only).
type SaveKeywordMetricInput struct {
	KeywordID          int64                `json:"keywordId"`
	Term               string               `json:"term"`
	Language           string               `json:"language"`
	SnapshotID         *int64               `json:"snapshotId"`
	ProviderName       string               `json:"providerName"`
	ProviderRequestID  string               `json:"providerRequestId"`
	FetchedAt          time.Time            `json:"fetchedAt"`
	PeriodStart        string               `json:"periodStart"`
	PeriodEnd          string               `json:"periodEnd"`
	GeoScope           string               `json:"geoScope"`
	DataType           string               `json:"dataType"`
	Unit               string               `json:"unit"`
	DataNature         common.DataNature    `json:"dataNature"`
	DataStatus         common.DataStatus    `json:"dataStatus"`
	ValidityStatus     string               `json:"validityStatus"`
	AvgMonthlySearches *int64               `json:"avgMonthlySearches"`
	Competition        string               `json:"competition"`
	CompetitionIndex   *float64             `json:"competitionIndex"`
	TopBidLow          *int64               `json:"topBidLow"`
	TopBidHigh         *int64               `json:"topBidHigh"`
	RawMetaJSON        string               `json:"rawMetaJson"`
	MonthlyVolumes     []MonthlyVolumeInput `json:"monthlyVolumes"`
}

// SaveMetricsBatchResult گزارش دقیق نتیجه ذخیره دسته‌ای متریک‌های تاریخی.
type SaveMetricsBatchResult struct {
	SavedRecords            int `json:"savedRecords"`
	SavedMonthlyPoints      int `json:"savedMonthlyPoints"`
	MatchedExistingKeywords int `json:"matchedExistingKeywords"`
	CreatedNewKeywords      int `json:"createdNewKeywords"`
	DataAvailableCount      int `json:"dataAvailableCount"`
	NoDataCount             int `json:"noDataCount"`
	FetchErrorCount         int `json:"fetchErrorCount"`
}

// TrendsPointValue یک نقطه نسبی در سری زمانی Google Trends (nil یعنی فاقد داده در آن تاریخ).
type TrendsPointValue struct {
	DateLabel string   `json:"dateLabel"`
	Value     *float64 `json:"value"`
}

// SaveTrendsSeriesInput ورودی ثبت تاریخی یک سری زمانی نسبی Google Trends با شناسه گروه نرمال‌سازی.
type SaveTrendsSeriesInput struct {
	ProductID         *int64             `json:"productId"`
	KeywordID         *int64             `json:"keywordId"`
	Term              string             `json:"term"`
	Language          string             `json:"language"`
	SnapshotID        *int64             `json:"snapshotId"`
	ProviderName      string             `json:"providerName"`
	ComparisonGroupID string             `json:"comparisonGroupId"`
	AnchorTerm        string             `json:"anchorTerm"`
	GeoScope          string             `json:"geoScope"`
	PeriodStart       string             `json:"periodStart"`
	PeriodEnd         string             `json:"periodEnd"`
	DataNature        common.DataNature  `json:"dataNature"`
	DataStatus        common.DataStatus  `json:"dataStatus"`
	Points            []TrendsPointValue `json:"points"`
	FetchedAt         time.Time          `json:"fetchedAt"`
}

// KeywordMetricHistoryView نمای کامل یک رکورد تاریخی متریک همراه با سری ماهانه ۲۴ماهه آن.
type KeywordMetricHistoryView struct {
	KeywordMetricHistory
	Term           string                 `json:"term"`
	MonthlyVolumes []KeywordMonthlyVolume `json:"monthlyVolumes"`
}

// TrendsSeriesView نمای خوانای یک سری زمانی Google Trends با نقاط پارس‌شده.
type TrendsSeriesView struct {
	ID                int64              `json:"id"`
	ProductID         *int64             `json:"productId"`
	KeywordID         *int64             `json:"keywordId"`
	Term              string             `json:"term"`
	SnapshotID        *int64             `json:"snapshotId"`
	ProviderName      string             `json:"providerName"`
	ComparisonGroupID string             `json:"comparisonGroupId"`
	AnchorTerm        string             `json:"anchorTerm"`
	GeoScope          string             `json:"geoScope"`
	PeriodStart       string             `json:"periodStart"`
	PeriodEnd         string             `json:"periodEnd"`
	DataNature        common.DataNature  `json:"dataNature"`
	DataStatus        common.DataStatus  `json:"dataStatus"`
	Points            []TrendsPointValue `json:"points"`
	FetchedAt         time.Time          `json:"fetchedAt"`
}

// SnapshotCompareItem نتیجه مقایسه یک کلمه کلیدی میان دو اسنپ‌شات (دو تاریخ مختلف).
type SnapshotCompareItem struct {
	KeywordID    int64    `json:"keywordId"`
	Term         string   `json:"term"`
	ProviderName string   `json:"providerName"`
	GeoScope     string   `json:"geoScope"`
	OldStatus    string   `json:"oldStatus"`
	NewStatus    string   `json:"newStatus"`
	OldVolume    *int64   `json:"oldVolume"`
	NewVolume    *int64   `json:"newVolume"`
	DeltaAbs     *int64   `json:"deltaAbs"`
	DeltaPct     *float64 `json:"deltaPct"`
	ChangeType   string   `json:"changeType"`
}

// SnapshotComparisonResult خروجی کامل مقایسه دو دوره/تاریخ مستقل.
type SnapshotComparisonResult struct {
	OldSnapshot    DataSnapshot          `json:"oldSnapshot"`
	NewSnapshot    DataSnapshot          `json:"newSnapshot"`
	TotalCompared  int                   `json:"totalCompared"`
	ImprovedCount  int                   `json:"improvedCount"`
	DeclinedCount  int                   `json:"declinedCount"`
	UnchangedCount int                   `json:"unchangedCount"`
	Items          []SnapshotCompareItem `json:"items"`
}

// HistoryRepository قرارداد مستقل مدیریت تاریخچه Append-Only داده‌های گوگل و مقایسه دوره‌ها.
type HistoryRepository interface {
	CreateSnapshot(ctx context.Context, input CreateSnapshotInput) (DataSnapshot, error)
	FinishSnapshot(ctx context.Context, input FinishSnapshotInput) (DataSnapshot, error)
	GetSnapshot(ctx context.Context, snapshotID int64) (DataSnapshot, error)
	ListSnapshots(ctx context.Context, limit int) ([]DataSnapshot, error)
	SaveKeywordMetricsBatch(ctx context.Context, items []SaveKeywordMetricInput) (SaveMetricsBatchResult, error)
	FindFreshKeywordMetricStatuses(ctx context.Context, keywordIDs []int64, providerName string, geoScope string, maxAgeHours int, snapshotID int64) (map[int64]common.DataStatus, error)
	ListKeywordMetricHistory(ctx context.Context, keywordID int64, limit int) ([]KeywordMetricHistoryView, error)
	SaveTrendsSeriesBatch(ctx context.Context, items []SaveTrendsSeriesInput) (int, error)
	ListTrendsHistory(ctx context.Context, productID *int64, keywordID *int64, limit int) ([]TrendsSeriesView, error)
	CompareSnapshots(ctx context.Context, oldSnapshotID int64, newSnapshotID int64, limit int) (SnapshotComparisonResult, error)
}