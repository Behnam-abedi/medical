package providers

import (
	"context"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/security"
)

// ProviderKind نوع منبع داده را مشخص می‌کند.
type ProviderKind string

const (
	KindKeywordMetrics ProviderKind = "keyword_metrics"
	KindTrends         ProviderKind = "trends"
	KindManualImport   ProviderKind = "manual_import"
)

// AccessStatus وضعیت شفاف و واقعی امکان اتصال هر منبع داده.
type AccessStatus string

const (
	AccessStatusReady              AccessStatus = "ready"
	AccessStatusMissingCredentials AccessStatus = "missing_credentials"
	AccessStatusGeoRestricted      AccessStatus = "geo_restricted"
	AccessStatusOfficialAPIBlocked AccessStatus = "no_public_official_api"
	AccessStatusConnectionError    AccessStatus = "connection_error"
)

// ProviderCapabilities قابلیت‌ها و محدودیت‌های واقعی هر Provider را بدون اغراق اعلام می‌کند.
type ProviderCapabilities struct {
	SupportsIranGeo         bool     `json:"supportsIranGeo"`
	SupportsPersianLanguage bool     `json:"supportsPersianLanguage"`
	SupportsMonthlyHistory  bool     `json:"supportsMonthlyHistory"`
	SupportsCompetition     bool     `json:"supportsCompetition"`
	SupportsBids            bool     `json:"supportsBids"`
	RequiresCredentials     bool     `json:"requiresCredentials"`
	OfficialAPI             bool     `json:"officialApi"`
	SupportedGeoScopes      []string `json:"supportedGeoScopes"`
	LimitationsNote         string   `json:"limitationsNote"`
}

// AccessCheckResult نتیجه بررسی واقعی وضعیت دسترسی، کلیدها و محدودیت‌های جغرافیایی یک Provider.
type AccessCheckResult struct {
	ProviderID             string       `json:"providerId"`
	ProviderName           string       `json:"providerName"`
	Status                 AccessStatus `json:"status"`
	IranGeoSupported       bool         `json:"iranGeoSupported"`
	PersianGlobalSupported bool         `json:"persianGlobalSupported"`
	CredentialsComplete    bool         `json:"credentialsComplete"`
	MissingCredentials     []string     `json:"missingCredentials"`
	Summary                string       `json:"summary"`
	RequiredSteps          []string     `json:"requiredSteps"`
	OfficialPolicyNote     string       `json:"officialPolicyNote"`
	CanOperateOffline      bool         `json:"canOperateOffline"`
	CheckedAt              string       `json:"checkedAt"`
}

// KeywordMetricsRequest ورودی استاندارد استعلام متریک کلمات کلیدی از هر Provider.
type KeywordMetricsRequest struct {
	Keywords       []string `json:"keywords"`
	Language       string   `json:"language"`
	GeoScope       string   `json:"geoScope"` // "IR" | "Global-FA"
	IncludeHistory bool     `json:"includeHistory"`
}

// MonthlyVolumePoint یک نقطه ماهانه واقعی (مقدار nil یعنی ماه فاقد داده؛ هرگز عدد ساختگی تولید نمی‌شود).
type MonthlyVolumePoint struct {
	YearMonth    string            `json:"yearMonth"`
	SearchVolume *int64            `json:"searchVolume"`
	DataStatus   common.DataStatus `json:"dataStatus"`
}

// KeywordMetricRecord قرارداد یکپارچه داده با رعایت کامل قانون عدم جعل اطلاعات (بخش ۶ مسترپرامپت).
type KeywordMetricRecord struct {
	Keyword            string               `json:"keyword"`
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
	CPC                *float64             `json:"cpc"`
	TopBidLow          *int64               `json:"topBidLow"`
	TopBidHigh         *int64               `json:"topBidHigh"`
	MonthlyVolumes     []MonthlyVolumePoint `json:"monthlyVolumes"`
}

// TrendsRequest ورودی استاندارد دریافت روند نسبی جستجو با گروه نرمال‌سازی یکسان.
type TrendsRequest struct {
	Terms             []string `json:"terms"`
	ComparisonGroupID string   `json:"comparisonGroupId"`
	AnchorTerm        string   `json:"anchorTerm"`
	GeoScope          string   `json:"geoScope"`
	Months            int      `json:"months"`
}

// TrendsPoint یک نقطه نسبی در سری زمانی Google Trends (شاخص نسبی ۰ تا ۱۰۰؛ nil یعنی ناموجود).
type TrendsPoint struct {
	DateLabel string   `json:"dateLabel"`
	Value     *float64 `json:"value"`
}

// TrendsSeriesRecord قرارداد یکپارچه داده نسبی روند جستجو.
type TrendsSeriesRecord struct {
	Term              string            `json:"term"`
	ProviderName      string            `json:"providerName"`
	ComparisonGroupID string            `json:"comparisonGroupId"`
	AnchorTerm        string            `json:"anchorTerm"`
	GeoScope          string            `json:"geoScope"`
	PeriodStart       string            `json:"periodStart"`
	PeriodEnd         string            `json:"periodEnd"`
	DataNature        common.DataNature `json:"dataNature"`
	DataStatus        common.DataStatus `json:"dataStatus"`
	Points            []TrendsPoint     `json:"points"`
	FetchedAt         time.Time         `json:"fetchedAt"`
}

// DataProvider قرارداد پایه تمام منابع داده (Google Ads، Google Trends، ایمپورت فایل، Search Console و...).
type DataProvider interface {
	ID() string
	DisplayName() string
	Kind() ProviderKind
	Description() string
	Capabilities() ProviderCapabilities
	CheckAccess(ctx context.Context) AccessCheckResult
}

// KeywordMetricsProvider قرارداد منابع ارائه‌دهنده حجم جستجو و رقابت کلمات کلیدی.
type KeywordMetricsProvider interface {
	DataProvider
	FetchKeywordMetrics(ctx context.Context, req KeywordMetricsRequest) ([]KeywordMetricRecord, error)
}

// TrendsProvider قرارداد منابع ارائه‌دهنده روندهای نسبی ۲۴ ماهه.
type TrendsProvider interface {
	DataProvider
	FetchTrends(ctx context.Context, req TrendsRequest) ([]TrendsSeriesRecord, error)
}

// ProviderSummaryView نمای کامل هر Provider برای نمایش در صفحه تنظیمات و مدیریت منابع.
type ProviderSummaryView struct {
	ID           string                    `json:"id"`
	DisplayName  string                    `json:"displayName"`
	Kind         ProviderKind              `json:"kind"`
	Description  string                    `json:"description"`
	Capabilities ProviderCapabilities      `json:"capabilities"`
	Access       AccessCheckResult         `json:"access"`
	Credentials  []security.CredentialSpec `json:"credentials"`
}

// IranAccessFeasibilityReport گزارش شفاف وضعیت دسترسی منابع گوگل برای بازار ایران.
type IranAccessFeasibilityReport struct {
	TargetMarket             string   `json:"targetMarket"`
	PrimaryLanguage          string   `json:"primaryLanguage"`
	GoogleAdsIranGeoStatus   string   `json:"googleAdsIranGeoStatus"`
	GoogleTrendsOfficialNote string   `json:"googleTrendsOfficialNote"`
	CompliancePolicy         string   `json:"compliancePolicy"`
	RecommendedLegalSources  []string `json:"recommendedLegalSources"`
}

// ProvidersOverview خروجی کامل وضعیت مخزن امن کلیدها، گزارش ایران و تمام Providerهای ثبت‌شده.
type ProvidersOverview struct {
	VaultBackendName string                      `json:"vaultBackendName"`
	Feasibility      IranAccessFeasibilityReport `json:"feasibility"`
	Providers        []ProviderSummaryView       `json:"providers"`
	AICredentials    []security.CredentialSpec   `json:"aiCredentials"`
}