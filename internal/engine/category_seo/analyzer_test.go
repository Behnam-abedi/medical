package category_seo

import (
	"testing"

	"medmarket-intelligence/internal/domain/analytics"
)

func TestAnalyze_InsufficientDataNeverProducesFakeScore(t *testing.T) {
	res := Analyze(AnalyzerInput{
		CategoryID:   1,
		CategoryName: "فشارسنج",
		Keywords: []analytics.CategoryKeywordItem{
			{Term: "فشارسنج", DataStatus: "no_data"},
			{Term: "خرید فشارسنج", DataStatus: "no_data"},
		},
	})
	if res.SEOScore != nil || res.DataLevel != "insufficient" {
		t.Fatalf("در نبود داده واقعی نباید امتیاز جعلی تولید شود: score=%v level=%s", res.SEOScore, res.DataLevel)
	}
}

func TestAnalyze_FullPipelineClusteringSERPStoreURLsAndBrief(t *testing.T) {
	v1, v2, v3, v4 := int64(4200), int64(1800), int64(900), int64(600)
	comp1, comp2 := 42.0, 55.0
	cpc1 := 0.45

	res := Analyze(AnalyzerInput{
		CategoryID:          10,
		CategoryName:        "فشارسنج",
		ChildNames:          []string{"فشارسنج بازویی"},
		ActiveProductsCount: 24,
		Keywords: []analytics.CategoryKeywordItem{
			{Term: "فشارسنج", IntentType: "commercial", DataStatus: "data_available", AvgMonthlySearches: &v1, CompetitionIndex: &comp1, CPC: &cpc1},
			{Term: "خرید فشارسنج بازویی", IntentType: "transactional", DataStatus: "data_available", AvgMonthlySearches: &v2, CompetitionIndex: &comp2},
			{Term: "راهنمای خرید فشارسنج", IntentType: "informational", DataStatus: "data_available", AvgMonthlySearches: &v3},
			{Term: "بهترین فشارسنج خانگی", IntentType: "comparison", DataStatus: "data_available", AvgMonthlySearches: &v4},
		},
		MonthlyTrend: []analytics.CategorySEOTrendPoint{
			{YearMonth: "2026-01", TotalVolume: 5000, KwCount: 4},
			{YearMonth: "2026-02", TotalVolume: 5200, KwCount: 4},
			{YearMonth: "2026-03", TotalVolume: 6100, KwCount: 4},
			{YearMonth: "2026-04", TotalVolume: 6800, KwCount: 4},
		},
		SERPResults: []analytics.SERPResultRecord{
			{QueryTerm: "فشارسنج", Position: 1, Domain: "digikala.com", URL: "https://digikala.com/search/blood-pressure", Title: "خرید و قیمت فشارسنج", PageType: "marketplace"},
			{QueryTerm: "فشارسنج", Position: 2, Domain: "medshop.ir", URL: "https://medshop.ir/category/blood-pressure", Title: "فشارسنج پزشکی", PageType: "category"},
		},
		StoreURLs: []analytics.StoreSiteURLRecord{
			{URL: "https://mystore.ir/category/feshar-sanj", PathSlug: "category/فشارسنج", Title: "خرید و قیمت فشارسنج بازویی و مچی"},
		},
	})

	if res.SEOScore == nil || *res.SEOScore <= 0 || res.DataLevel != "sufficient" {
		t.Fatalf("با داده کامل باید امتیاز معتبر و سطح sufficient صادر شود: score=%v level=%s cov=%.1f", res.SEOScore, res.DataLevel, res.CoveragePct)
	}
	if !res.HasSERPData || res.OrganicDifficultyScore == nil {
		t.Fatalf("با وجود داده SERP باید سختی سئوی ارگانیک محاسبه شود: %+v", res.SERPSummary)
	}
	if len(res.Clusters) < 4 {
		t.Fatalf("انتظار حداقل ۴ خوشه مجزا (هسته، زیردسته، راهنمای خرید، مقایسه) بود: %+v", res.Clusters)
	}
	if res.MatchedStoreURLsCount == 0 {
		t.Fatalf("صفحه موجود فروشگاه باید با حداقل یک خوشه تطبیق یابد: %+v", res.Clusters)
	}

	brief := BuildStructuredContentBrief(10, "فشارسنج", res.Clusters[0], []string{"پالس اکسیمتر"})
	if brief.H1 == "" || len(brief.OutlineH2) == 0 || brief.BriefMarkdown == "" {
		t.Fatalf("بریف محتوا کامل نیست: %+v", brief)
	}
}
