package analytics

import "context"

// 7 نوع صفحه استاندارد پیشنهادی برای ساختار سئوی دسته‌بندی فروشگاه تجهیزات پزشکی.
const (
	SEOPageTypeCategoryHub        = "category_hub"        // صفحه دسته‌بندی اصلی
	SEOPageTypeSubcategory        = "subcategory"         // صفحه زیردسته تخصصی
	SEOPageTypeCommercialLanding  = "commercial_landing"  // صفحه لندینگ تجاری/فیلتردار
	SEOPageTypeBrandInCategory    = "brand_in_category"   // صفحه برند در دسته‌بندی
	SEOPageTypeBuyingGuide        = "buying_guide"        // راهنمای خرید جامع
	SEOPageTypeComparisonReview   = "comparison_review"   // مقاله مقایسه / بهترین‌ها
	SEOPageTypeEducationalFAQ     = "educational_faq"     // مقاله آموزشی / سؤالات متداول
)

// CategoryKeywordItem کلیدواژه متصل به یک دسته‌بندی همراه با آخرین متریک واقعی از جدول مشترک keyword_metrics_history.
type CategoryKeywordItem struct {
	CategoryID         int64    `json:"categoryId"`
	KeywordID          int64    `json:"keywordId"`
	Term               string   `json:"term"`
	NormalizedTerm     string   `json:"normalizedTerm"`
	Language           string   `json:"language"`
	IntentType         string   `json:"intentType"`
	KeywordType        string   `json:"keywordType"`
	IsBrandKeyword     bool     `json:"isBrandKeyword"`
	Role               string   `json:"role"`
	ClusterName        string   `json:"clusterName"`
	SourceType         string   `json:"sourceType"`
	IsExcluded         bool     `json:"isExcluded"`
	DataStatus         string   `json:"dataStatus"`
	AvgMonthlySearches *int64   `json:"avgMonthlySearches"`
	Competition        string   `json:"competition"`
	CompetitionIndex   *float64 `json:"competitionIndex"`
	CPC                *float64 `json:"cpc"`
	ProviderName       string   `json:"providerName"`
	GeoScope           string   `json:"geoScope"`
}

// SERPResultRecord یک نتیجه صفحه اول گوگل (واردشده از فایل یا استعلام SERP API).
type SERPResultRecord struct {
	ID             int64  `json:"id"`
	KeywordID      *int64 `json:"keywordId"`
	QueryTerm      string `json:"queryTerm"`
	NormalizedTerm string `json:"normalizedTerm"`
	Position       int    `json:"position"`
	Domain         string `json:"domain"`
	URL            string `json:"url"`
	Title          string `json:"title"`
	Snippet        string `json:"snippet"`
	PageType       string `json:"pageType"`
	SourceType     string `json:"sourceType"`
	FetchedAt      string `json:"fetchedAt"`
}

// StoreSiteURLRecord یک URL ثبت‌شده از صفحات فعلی سایت فروشگاه جهت تطبیق با کلاسترها.
type StoreSiteURLRecord struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	NormalizedURL string `json:"normalizedUrl"`
	PathSlug      string `json:"pathSlug"`
	Title         string `json:"title"`
	PageType      string `json:"pageType"`
	ImportSource  string `json:"importSource"`
	ImportedAt    string `json:"importedAt"`
}

// CategorySEOWeightsConfig تنظیمات مستقل وزن‌های ۶گانه امتیازدهی سئوی دسته‌بندی (کاملاً جدا از امتیازدهی محصولات).
type CategorySEOWeightsConfig struct {
	SearchVolume        float64 `json:"searchVolume"`
	DemandTrend         float64 `json:"demandTrend"`
	CommercialValue     float64 `json:"commercialValue"`
	ClusterDepth        float64 `json:"clusterDepth"`
	AdCompetition       float64 `json:"adCompetition"`
	OrganicSERP         float64 `json:"organicSerp"`
	MinCoverageForScore float64 `json:"minCoverageForScore"`
}

// DefaultCategorySEOWeights مقادیر استاندارد پیش‌فرض وزن‌های سئوی دسته‌بندی را برمی‌گرداند.
func DefaultCategorySEOWeights() CategorySEOWeightsConfig {
	return CategorySEOWeightsConfig{
		SearchVolume:        25,
		DemandTrend:         20,
		CommercialValue:     20,
		ClusterDepth:        15,
		AdCompetition:       10,
		OrganicSERP:         10,
		MinCoverageForScore: 40,
	}
}

// TotalWeight مجموع ۶ وزن پایه را محاسبه می‌کند.
func (w CategorySEOWeightsConfig) TotalWeight() float64 {
	return w.SearchVolume + w.DemandTrend + w.CommercialValue + w.ClusterDepth + w.AdCompetition + w.OrganicSERP
}

// CategorySEOFetchOptions تنظیمات دریافت خودکار متریک از Google Ads هنگام تحلیل سئوی دسته‌بندی‌ها.
type CategorySEOFetchOptions struct {
	FetchFromGoogleAds bool   `json:"fetchFromGoogleAds"`
	GeoScope           string `json:"geoScope"`      // "Global-All" | "Global-FA"
	CacheTTLHours      int    `json:"cacheTtlHours"` // پیش‌فرض ۱۶۸ ساعت (۷ روز)
}

// تصمیم‌های سطح اول معماری دسته‌بندی برای راه‌اندازی اولیه سایت (Taxonomy Decision).
const (
	TaxonomyDecisionCoreLaunch        = "core_launch"
	TaxonomyDecisionSubcategoryLaunch = "subcategory_launch"
	TaxonomyDecisionMergeCandidate    = "merge_candidate"
	TaxonomyDecisionFilterOrTag       = "filter_or_tag"
	TaxonomyDecisionNeedsData         = "needs_data"
)

// CategorySEORankingItem یک ردیف در جدول رتبه‌بندی و اولویت‌بندی کلیه دسته‌بندی‌های فروشگاه.
type CategorySEORankingItem struct {
	Rank                     int      `json:"rank"`
	CategoryID               int64    `json:"categoryId"`
	CategoryName             string   `json:"categoryName"`
	ParentName               string   `json:"parentName"`
	Status                   string   `json:"status"`
	ActiveProductsCount      int64    `json:"activeProductsCount"`
	SEOScore                 *float64 `json:"seoScore"`
	DataLevel                string   `json:"dataLevel"`
	CoveragePct              float64  `json:"coveragePct"`
	TotalKeywords            int      `json:"totalKeywords"`
	KeywordsWithData         int      `json:"keywordsWithData"`
	TotalMonthlyVolume       *int64   `json:"totalMonthlyVolume"`
	GrowthPct                *float64 `json:"growthPct"`
	AvgAdCompetitionIndex    *float64 `json:"avgAdCompetitionIndex"`
	OrganicDifficultyScore   *float64 `json:"organicDifficultyScore"`
	ClustersCount            int      `json:"clustersCount"`
	MatchedStoreURLsCount    int      `json:"matchedStoreUrlsCount"`
	TaxonomyDecision         string   `json:"taxonomyDecision"`
	TaxonomyDecisionLabelFa  string   `json:"taxonomyDecisionLabelFa"`
	DecisionReason           string   `json:"decisionReason"`
	SuggestedMergeTargetID   *int64   `json:"suggestedMergeTargetId"`
	SuggestedMergeTargetName string   `json:"suggestedMergeTargetName"`
}

// AllCategoriesSEOResult نتیجه تحلیل دسته‌جمعی کلیه دسته‌بندی‌ها همراه با استعلام Google Ads و پیشنهاد چیدمان اولیه سایت.
type AllCategoriesSEOResult struct {
	AnalyzedCategories       int                      `json:"analyzedCategories"`
	ScoredCategories         int                      `json:"scoredCategories"`
	InsufficientCategories   int                      `json:"insufficientCategories"`
	GoogleAdsFetchedKeywords int                      `json:"googleAdsFetchedKeywords"`
	GoogleAdsCachedKeywords  int                      `json:"googleAdsCachedKeywords"`
	GoogleAdsAvailable       bool                     `json:"googleAdsAvailable"`
	GoogleAdsWarning         string                   `json:"googleAdsWarning"`
	CoreLaunchCount          int                      `json:"coreLaunchCount"`
	MergeCandidatesCount     int                      `json:"mergeCandidatesCount"`
	SummaryText              string                   `json:"summaryText"`
	Items                    []CategorySEORankingItem `json:"items"`
	AnalyzedAt               string                   `json:"analyzedAt"`
}

// AITaxonomySuggestionItem پیشنهاد هوش مصنوعی برای نگهداشت، زیردسته‌کردن یا ادغام هر دسته‌بندی در ساختار اولیه سایت.
type AITaxonomySuggestionItem struct {
	CategoryID     int64  `json:"categoryId"`
	CategoryName   string `json:"categoryName"`
	Action         string `json:"action"` // "keep_main" | "make_subcategory" | "merge_into"
	TargetCategory string `json:"targetCategory"`
	TargetID       *int64 `json:"targetId"`
	Reason         string `json:"reason"`
	Applied        bool   `json:"applied"`
	StatusNote     string `json:"statusNote"`
}

// AITaxonomyPlanResult خروجی پرامپت یا پاسخ هوش مصنوعی برای بهینه‌سازی چیدمان اولیه دسته‌بندی سایت.
type AITaxonomyPlanResult struct {
	PromptText  string                     `json:"promptText"`
	Summary     string                     `json:"summary"`
	SavedAt     string                     `json:"savedAt"`
	Suggestions []AITaxonomySuggestionItem `json:"suggestions"`
}

// AITaxonomyApplyAction یک عملیات انتخاب‌شده برای اعمال تکی یا گروهی پیشنهاد چیدمان هوش مصنوعی.
type AITaxonomyApplyAction struct {
	CategoryID int64  `json:"categoryId"`
	Action     string `json:"action"` // "keep_main" | "make_subcategory" | "merge_into"
	TargetID   *int64 `json:"targetId"`
}

// AITaxonomyApplyResult نتیجه اجرای گروهی پیشنهادهای چیدمان اولیه دسته‌بندی‌های سایت.
type AITaxonomyApplyResult struct {
	MergedCount       int                   `json:"mergedCount"`
	SubcategorizedCnt int                   `json:"subcategorizedCount"`
	ConfirmedMainCnt  int                   `json:"confirmedMainCount"`
	MovedProductsCnt  int64                 `json:"movedProductsCount"`
	SkippedCount      int                   `json:"skippedCount"`
	Errors            []string              `json:"errors"`
	Message           string                `json:"message"`
	UpdatedPlan       *AITaxonomyPlanResult `json:"updatedPlan"`
}

// CategorySEOFactorBreakdown شفافیت هر یک از ۶ معیار امتیازدهی سئوی دسته‌بندی.
type CategorySEOFactorBreakdown struct {
	Key             string   `json:"key"`
	Label           string   `json:"label"`
	Available       bool     `json:"available"`
	BaseWeight      float64  `json:"baseWeight"`
	EffectiveWeight float64  `json:"effectiveWeight"`
	RawScore        *float64 `json:"rawScore"`
	WeightedScore   *float64 `json:"weightedScore"`
	ObservedText    string   `json:"observedText"`
	Note            string   `json:"note"`
}

// CategorySEOCluster یک خوشه کلیدواژه مبتنی بر قصد کاربر همراه با تطبیق صفحه فعلی سایت و نوع صفحه پیشنهادی.
type CategorySEOCluster struct {
	ClusterName            string   `json:"clusterName"`
	PrimaryKeyword         string   `json:"primaryKeyword"`
	IntentType             string   `json:"intentType"`
	RecommendedPageType    string   `json:"recommendedPageType"`
	RecommendedPageLabelFa string   `json:"recommendedPageLabelFa"`
	KeywordCount           int      `json:"keywordCount"`
	KeywordsWithData       int      `json:"keywordsWithData"`
	TotalMonthlyVolume     *int64   `json:"totalMonthlyVolume"`
	AvgCompetitionIndex    *float64 `json:"avgCompetitionIndex"`
	AvgCPC                 *float64 `json:"avgCpc"`
	OrganicDifficulty      *float64 `json:"organicDifficulty"`
	ExistingSiteURL        string   `json:"existingSiteUrl"`
	ExistingSiteTitle      string   `json:"existingSiteTitle"`
	ActionRecommendation   string   `json:"actionRecommendation"` // "optimize_existing" | "create_new_page"
	Keywords               []string `json:"keywords"`
}

// CategorySEOIntentStat آمار تجمعی هر قصد جستجو برای نمودار توزیع Intent.
type CategorySEOIntentStat struct {
	IntentType   string `json:"intentType"`
	LabelFa      string `json:"labelFa"`
	KeywordCount int    `json:"keywordCount"`
	TotalVolume  int64  `json:"totalVolume"`
}

// CategorySEOTrendPoint نقطه ماهانه تجمیع‌شده تقاضای دسته‌بندی (از keyword_monthly_volumes).
type CategorySEOTrendPoint struct {
	YearMonth   string `json:"yearMonth"`
	TotalVolume int64  `json:"totalVolume"`
	KwCount     int    `json:"kwCount"`
}

// CategorySEOScatterPoint نقطه نمودار ماتریس فرصت سئو (حجم جستجو در برابر رقابت/سختی).
type CategorySEOScatterPoint struct {
	Term             string  `json:"term"`
	ClusterName      string  `json:"clusterName"`
	IntentType       string  `json:"intentType"`
	MonthlyVolume    int64   `json:"monthlyVolume"`
	CompetitionValue float64 `json:"competitionValue"`
	MetricAxisLabel  string  `json:"metricAxisLabel"`
}

// CategorySERPSummary خلاصه تحلیل نتایج صفحه اول گوگل برای کلیدواژه‌های این دسته‌بندی.
type CategorySERPSummary struct {
	HasData             bool               `json:"hasData"`
	CoveredKeywords     int                `json:"coveredKeywords"`
	TotalResults        int                `json:"totalResults"`
	DominantPageType    string             `json:"dominantPageType"`
	OrganicDifficulty   *float64           `json:"organicDifficulty"`
	MarketplaceSharePct float64            `json:"marketplaceSharePct"`
	TopDomains          []SERPDomainStat   `json:"topDomains"`
	SampleResults       []SERPResultRecord `json:"sampleResults"`
}

// SERPDomainStat سهم دامنه‌های رقیب در صفحه اول گوگل.
type SERPDomainStat struct {
	Domain      string  `json:"domain"`
	Appearances int     `json:"appearances"`
	AvgPosition float64 `json:"avgPosition"`
}

// CategorySEOAnalysisResult خروجی کامل تحلیل سئوی یک دسته‌بندی.
type CategorySEOAnalysisResult struct {
	CategoryID             int64                        `json:"categoryId"`
	CategoryName           string                       `json:"categoryName"`
	ActiveProductsCount    int64                        `json:"activeProductsCount"`
	SEOScore               *float64                     `json:"seoScore"`
	DataLevel              string                       `json:"dataLevel"` // "sufficient" | "partial" | "insufficient"
	CoveragePct            float64                      `json:"coveragePct"`
	TotalKeywords          int                          `json:"totalKeywords"`
	KeywordsWithData       int                          `json:"keywordsWithData"`
	TotalMonthlyVolume     *int64                       `json:"totalMonthlyVolume"`
	AvgAdCompetitionIndex  *float64                     `json:"avgAdCompetitionIndex"`
	AvgCPC                 *float64                     `json:"avgCpc"`
	OrganicDifficultyScore *float64                     `json:"organicDifficultyScore"`
	GrowthPct              *float64                     `json:"growthPct"`
	HasSERPData            bool                         `json:"hasSerpData"`
	MatchedStoreURLsCount  int                          `json:"matchedStoreUrlsCount"`
	SummaryText            string                       `json:"summaryText"`
	PositiveSignals        []string                     `json:"positiveSignals"`
	RiskSignals            []string                     `json:"riskSignals"`
	Factors                []CategorySEOFactorBreakdown `json:"factors"`
	Clusters               []CategorySEOCluster         `json:"clusters"`
	IntentBreakdown        []CategorySEOIntentStat      `json:"intentBreakdown"`
	MonthlyTrend           []CategorySEOTrendPoint      `json:"monthlyTrend"`
	OpportunityScatter     []CategorySEOScatterPoint    `json:"opportunityScatter"`
	SERPSummary            CategorySERPSummary          `json:"serpSummary"`
	Keywords               []CategoryKeywordItem        `json:"keywords"`
	AnalyzedAt             string                       `json:"analyzedAt"`
}

// CategoryContentBrief بریف محتوای تولیدشده برای یک دسته‌بندی یا خوشه مشخص.
type CategoryContentBrief struct {
	ID            int64    `json:"id"`
	CategoryID    int64    `json:"categoryId"`
	ClusterName   string   `json:"clusterName"`
	PageType      string   `json:"pageType"`
	PageTypeLabel string   `json:"pageTypeLabel"`
	TargetKeyword string   `json:"targetKeyword"`
	ExistingURL   string   `json:"existingUrl"`
	TitleTag      string   `json:"titleTag"`
	H1            string   `json:"h1"`
	OutlineH2     []string `json:"outlineH2"`
	SecondaryKws  []string `json:"secondaryKeywords"`
	FAQQuestions  []string `json:"faqQuestions"`
	InternalLinks []string `json:"internalLinks"`
	BriefMarkdown string   `json:"briefMarkdown"`
	GeneratedBy   string   `json:"generatedBy"`
	CreatedAt     string   `json:"createdAt"`
}

// StoreURLImportResult گزارش ورود/به‌روزرسانی URLهای فعلی سایت فروشگاه.
type StoreURLImportResult struct {
	ImportedCount int    `json:"importedCount"`
	UpdatedCount  int    `json:"updatedCount"`
	TotalStored   int64  `json:"totalStored"`
	Message       string `json:"message"`
}

// SERPImportResult گزارش ورود فایل دستی یا استعلام SERP API.
type SERPImportResult struct {
	SourceType     string `json:"sourceType"`
	KeywordsCount  int    `json:"keywordsCount"`
	SavedResults   int    `json:"savedResults"`
	Message        string `json:"message"`
}

// CategorySEORepository قرارداد دسترسی به داده‌های سئوی دسته‌بندی، SERP، URLهای سایت و بریف‌ها.
type CategorySEORepository interface {
	GetCategoryMeta(ctx context.Context, categoryID int64) (name string, parentName string, childNames []string, productCount int64, err error)
	ListCategoryProductKeywords(ctx context.Context, categoryID int64, limit int) ([]CategoryKeywordItem, error)
	UpsertCategoryKeywords(ctx context.Context, categoryID int64, items []ExtractedKeyword, role string, sourceType string) (int, error)
	ListCategoryKeywordsWithMetrics(ctx context.Context, categoryID int64) ([]CategoryKeywordItem, error)
	LoadCategoryMonthlyTrend(ctx context.Context, categoryID int64) ([]CategorySEOTrendPoint, error)
	SetCategoryKeywordExcluded(ctx context.Context, categoryID int64, keywordID int64, excluded bool) error
	SaveSEOSnapshot(ctx context.Context, res CategorySEOAnalysisResult) error
	GetLatestSEOSnapshot(ctx context.Context, categoryID int64) (*CategorySEOAnalysisResult, error)
	SaveSERPResults(ctx context.Context, records []SERPResultRecord) (int, error)
	ListSERPResultsForTerms(ctx context.Context, normalizedTerms []string) ([]SERPResultRecord, error)
	UpsertStoreSiteURLs(ctx context.Context, urls []StoreSiteURLRecord, replaceAll bool) (StoreURLImportResult, error)
	ListStoreSiteURLs(ctx context.Context, limit int) ([]StoreSiteURLRecord, int64, error)
	ClearStoreSiteURLs(ctx context.Context) (int64, error)
	SaveContentBrief(ctx context.Context, brief CategoryContentBrief) (CategoryContentBrief, error)
	ListContentBriefs(ctx context.Context, categoryID int64, limit int) ([]CategoryContentBrief, error)
	GetCategorySEOWeights(ctx context.Context) (CategorySEOWeightsConfig, error)
	SaveCategorySEOWeights(ctx context.Context, cfg CategorySEOWeightsConfig) error
	GetAITaxonomyPlan(ctx context.Context) (*AITaxonomyPlanResult, error)
	SaveAITaxonomyPlan(ctx context.Context, plan AITaxonomyPlanResult) error
	ClearAITaxonomyPlan(ctx context.Context) error
}
