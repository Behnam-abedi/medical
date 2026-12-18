package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/providers"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestCategorySEOService_Phase5_EndToEndSharedKeywordsSERPStoreURLsAndBrief(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	db, err := sqlite.Open(filepath.Join(tmpDir, "phase5_cat_seo_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	catRepo := sqlite.NewCategoryRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	seoRepo := sqlite.NewCategorySEORepository(db)
	seoSvc := NewCategorySEOService(seoRepo, catRepo, nil, nil, nil, nil)

	cat, err := catRepo.Create(ctx, product.CreateCategoryInput{Name: "فشارسنج", Status: "confirmed"})
	if err != nil {
		t.Fatalf("خطا در ساخت دسته: %v", err)
	}
	_, _ = catRepo.Create(ctx, product.CreateCategoryInput{Name: "فشارسنج بازویی", ParentID: &cat.ID, Status: "confirmed"})

	// ۱. اجرا قبل از وجود متریک واقعی: نباید امتیاز جعلی صادر شود
	initialRes, err := seoSvc.SyncAndAnalyzeCategory(ctx, cat.ID)
	if err != nil {
		t.Fatalf("خطا در اولین تحلیل سئو: %v", err)
	}
	if initialRes.SEOScore != nil || initialRes.DataLevel != "insufficient" || initialRes.TotalKeywords == 0 {
		t.Fatalf("قبل از ورود متریک، امتیاز باید nil و سطح insufficient باشد: score=%v level=%s totalKws=%d", initialRes.SEOScore, initialRes.DataLevel, initialRes.TotalKeywords)
	}

	// ۲. ورود متریک واقعی در جدول مشترک keyword_metrics_history + روند ۶ ماهه
	v1, v2, v3 := int64(5400), int64(2100), int64(950)
	c1, c2 := 48.0, 62.0
	bidL, bidH := int64(250000), int64(550000)
	mEarly, mLate := int64(4200), int64(6000)
	_, err = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "فشارسنج", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-FA",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &v1, Competition: "medium", CompetitionIndex: &c1,
			TopBidLow: &bidL, TopBidHigh: &bidH,
			MonthlyVolumes: []analytics.MonthlyVolumeInput{
				{YearMonth: "2026-01", SearchVolume: &mEarly, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-02", SearchVolume: &mEarly, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-03", SearchVolume: &mLate, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-04", SearchVolume: &mLate, DataStatus: common.DataStatusAvailable},
			},
		},
		{
			Term: "خرید فشارسنج", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-FA",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &v2, Competition: "high", CompetitionIndex: &c2,
		},
		{
			Term: "راهنمای خرید فشارسنج", Language: "fa", ProviderName: "google_ads", GeoScope: "Global-FA",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &v3,
		},
	})
	if err != nil {
		t.Fatalf("خطا در ذخیره متریک کلیدواژه‌ها: %v", err)
	}

	// ۳. ورود فایل URLهای فعلی سایت (CSV)
	urlsCSV := filepath.Join(tmpDir, "store_urls.csv")
	_ = os.WriteFile(urlsCSV, []byte(
		"\ufeffurl,title\n"+
			"https://myshop.ir/product-category/فشارسنج,خرید و قیمت انواع فشارسنج بازویی و مچی\n"+
			"https://myshop.ir/blog/راهنمای-خرید-فشارسنج,راهنمای کامل خرید فشارسنج خانگی\n",
	), 0o644)
	urlRes, err := seoSvc.ImportStoreURLsFile(ctx, urlsCSV, true)
	if err != nil || urlRes.ImportedCount != 2 {
		t.Fatalf("خطا در ایمپورت URLهای سایت: %+v err=%v", urlRes, err)
	}

	// ۴. ورود فایل دستی SERP (JSON)
	serpJSON := filepath.Join(tmpDir, "serp.json")
	_ = os.WriteFile(serpJSON, []byte(`[
		{"keyword":"فشارسنج","position":1,"url":"https://digikala.com/search/category-blood-pressure/","title":"قیمت و خرید فشارسنج"},
		{"keyword":"فشارسنج","position":2,"url":"https://medkala.ir/category/blood-pressure","title":"فشارسنج پزشکی خانگی"},
		{"keyword":"راهنمای خرید فشارسنج","position":1,"url":"https://medmag.ir/blog/blood-pressure-guide","title":"راهنمای خرید فشارسنج"}
	]`), 0o644)
	serpRes, err := seoSvc.ImportSERPFile(ctx, serpJSON)
	if err != nil || serpRes.SavedResults != 3 {
		t.Fatalf("خطا در ایمپورت دستی SERP: %+v err=%v", serpRes, err)
	}

	// ۵. اجرای مجدد تحلیل سئو با تمام داده‌های واقعی
	fullRes, err := seoSvc.SyncAndAnalyzeCategory(ctx, cat.ID)
	if err != nil {
		t.Fatalf("خطا در تحلیل کامل سئو: %v", err)
	}
	if fullRes.SEOScore == nil || *fullRes.SEOScore <= 0 || fullRes.DataLevel != "sufficient" {
		t.Fatalf("امتیاز سئو باید معتبر و سطح sufficient باشد: score=%v level=%s cov=%.1f", fullRes.SEOScore, fullRes.DataLevel, fullRes.CoveragePct)
	}
	if !fullRes.HasSERPData || fullRes.OrganicDifficultyScore == nil || fullRes.AvgCPC == nil {
		t.Fatalf("SERP، سختی ارگانیک و CPC باید محاسبه شده باشند: hasSerp=%v orgDiff=%v cpc=%v", fullRes.HasSERPData, fullRes.OrganicDifficultyScore, fullRes.AvgCPC)
	}
	if fullRes.MatchedStoreURLsCount < 2 || len(fullRes.MonthlyTrend) != 4 {
		t.Fatalf("تطبیق URLهای فروشگاه یا روند ماهانه کامل نیست: matched=%d trend=%d", fullRes.MatchedStoreURLsCount, len(fullRes.MonthlyTrend))
	}

	// ۶. تولید و ذخیره بریف محتوا برای خوشه اول
	brief, err := seoSvc.GenerateContentBrief(ctx, cat.ID, fullRes.Clusters[0].ClusterName, false)
	if err != nil || brief.ID <= 0 || brief.BriefMarkdown == "" {
		t.Fatalf("تولید بریف محتوا ناموفق بود: %+v err=%v", brief, err)
	}
	briefs, err := seoSvc.ListContentBriefs(ctx, cat.ID, 10)
	if err != nil || len(briefs) != 1 {
		t.Fatalf("بریف ذخیره‌شده در لیست برنگشت: len=%d err=%v", len(briefs), err)
	}
}

type fakeGoogleAdsSEOProvider struct {
	calls int
}

func (f *fakeGoogleAdsSEOProvider) ID() string                   { return "google_ads" }
func (f *fakeGoogleAdsSEOProvider) DisplayName() string          { return "Fake Google Ads" }
func (f *fakeGoogleAdsSEOProvider) Kind() providers.ProviderKind { return providers.KindKeywordMetrics }
func (f *fakeGoogleAdsSEOProvider) Description() string          { return "Fake Google Ads" }
func (f *fakeGoogleAdsSEOProvider) Capabilities() providers.ProviderCapabilities {
	return providers.ProviderCapabilities{OfficialAPI: true}
}
func (f *fakeGoogleAdsSEOProvider) CheckAccess(_ context.Context) providers.AccessCheckResult {
	return providers.AccessCheckResult{
		ProviderID:          "google_ads",
		CredentialsComplete: true,
		Status:              providers.AccessStatusReady,
	}
}
func (f *fakeGoogleAdsSEOProvider) FetchKeywordMetrics(_ context.Context, req providers.KeywordMetricsRequest) ([]providers.KeywordMetricRecord, error) {
	f.calls++
	now := time.Now().UTC()
	out := make([]providers.KeywordMetricRecord, 0, len(req.Keywords))
	for _, kw := range req.Keywords {
		rec := providers.KeywordMetricRecord{
			Keyword:        kw,
			ProviderName:   "google_ads",
			FetchedAt:      now,
			GeoScope:       req.GeoScope,
			DataType:       "search_volume",
			Unit:           "searches_per_month",
			DataNature:     common.DataNatureSourceEstimated,
			ValidityStatus: "valid",
		}
		if strings.Contains(kw, "فشارسنج") {
			v := int64(3600)
			comp := 40.0
			rec.DataStatus = common.DataStatusAvailable
			rec.AvgMonthlySearches = &v
			rec.Competition = "medium"
			rec.CompetitionIndex = &comp
		} else {
			rec.DataStatus = common.DataStatusNoData
		}
		out = append(out, rec)
	}
	return out, nil
}

func TestCategorySEOService_AllCategoriesGoogleAdsFetchWeightsAndCategoryMerge(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "all_cats_seo_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	catRepo := sqlite.NewCategoryRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	seoRepo := sqlite.NewCategorySEORepository(db)

	vault := security.NewMemorySecretStore()
	reg := providers.NewRegistry(vault)
	fakeAds := &fakeGoogleAdsSEOProvider{}
	reg.Register(fakeAds)

	seoSvc := NewCategorySEOService(seoRepo, catRepo, vault, nil, nil, nil)
	seoSvc.SetMarketDataPipeline(reg, histRepo, nil)

	catStrong, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "فشارسنج", Status: "confirmed"})
	catWeak, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "زیرگروه آزمایشی بدون سرچ", Status: "confirmed"})

	_, _ = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج بازویی امرن M3"},
		{Name: "کالای متصل به دسته ضعیف ۱"},
		{Name: "کالای متصل به دسته ضعیف ۲"},
	})
	_, _ = catRepo.AssignProductsCategory(ctx, product.AssignCategoryRequest{ProductIDs: []int64{1}, CategoryID: &catStrong.ID})
	_, _ = catRepo.AssignProductsCategory(ctx, product.AssignCategoryRequest{ProductIDs: []int64{2, 3}, CategoryID: &catWeak.ID})

	// ۱. ذخیره وزن‌های مستقل سئوی دسته‌بندی
	customWeights := analytics.CategorySEOWeightsConfig{
		SearchVolume:        35,
		DemandTrend:         15,
		CommercialValue:     20,
		ClusterDepth:        15,
		AdCompetition:       10,
		OrganicSERP:         5,
		MinCoverageForScore: 40,
	}
	if err := seoSvc.SaveCategorySEOWeights(ctx, customWeights); err != nil {
		t.Fatalf("خطا در ذخیره وزن‌های سئوی دسته‌بندی: %v", err)
	}
	loadedW, err := seoSvc.GetCategorySEOWeights(ctx)
	if err != nil || loadedW.SearchVolume != 35 {
		t.Fatalf("وزن ذخیره‌شده سئوی دسته‌بندی درست خوانده نشد: %+v err=%v", loadedW, err)
	}

	// ۲. تحلیل کلیه دسته‌بندی‌ها با دریافت مستقیم از Google Ads
	allRes1, err := seoSvc.AnalyzeAllCategories(ctx, analytics.CategorySEOFetchOptions{
		FetchFromGoogleAds: true,
		GeoScope:           "Global-All",
		CacheTTLHours:      168,
	})
	if err != nil {
		t.Fatalf("خطا در AnalyzeAllCategories: %v", err)
	}
	if fakeAds.calls == 0 || allRes1.GoogleAdsFetchedKeywords == 0 {
		t.Fatalf("باید متریک‌ها از Google Ads دریافت می‌شدند: calls=%d fetched=%d", fakeAds.calls, allRes1.GoogleAdsFetchedKeywords)
	}
	if allRes1.ScoredCategories != 1 || allRes1.MergeCandidatesCount != 1 {
		t.Fatalf("باید ۱ دسته دارای امتیاز و ۱ دسته کاندید ادغام تشخیص داده شود: %+v", allRes1)
	}
	if allRes1.Items[0].CategoryID != catStrong.ID || allRes1.Items[0].TaxonomyDecision != analytics.TaxonomyDecisionCoreLaunch {
		t.Fatalf("دسته اول باید فشارسنج با تصمیم core_launch باشد: %+v", allRes1.Items[0])
	}
	if allRes1.Items[1].CategoryID != catWeak.ID || allRes1.Items[1].TaxonomyDecision != analytics.TaxonomyDecisionMergeCandidate ||
		allRes1.Items[1].SuggestedMergeTargetID == nil || *allRes1.Items[1].SuggestedMergeTargetID != catStrong.ID {
		t.Fatalf("دسته ضعیف باید کاندید ادغام در فشارسنج شود: %+v", allRes1.Items[1])
	}

	// ۳. اجرای مجدد بلافاصله باید ۱۰۰٪ از کش بخواند و به Google Ads درخواست جدید نزند
	callsBeforeSecond := fakeAds.calls
	allRes2, err := seoSvc.AnalyzeAllCategories(ctx, analytics.CategorySEOFetchOptions{
		FetchFromGoogleAds: true,
		GeoScope:           "Global-All",
		CacheTTLHours:      168,
	})
	if err != nil {
		t.Fatalf("خطا در اجرای دوم AnalyzeAllCategories: %v", err)
	}
	if fakeAds.calls != callsBeforeSecond || allRes2.GoogleAdsFetchedKeywords != 0 || allRes2.GoogleAdsCachedKeywords == 0 {
		t.Fatalf("اجرای دوم باید از کش استفاده کند: calls=%d->%d fetched=%d cached=%d",
			callsBeforeSecond, fakeAds.calls, allRes2.GoogleAdsFetchedKeywords, allRes2.GoogleAdsCachedKeywords)
	}

	// ۴. پرامپت و پارسر مشاور چیدمان اولیه سایت با AI
	prompt, err := seoSvc.BuildAITaxonomyAdvisorPrompt(ctx)
	if err != nil || !strings.Contains(prompt, "فشارسنج") {
		t.Fatalf("پرامپت مشاور چیدمان نامعتبر است: err=%v", err)
	}
	plan, err := seoSvc.ParseAITaxonomyAdvisorResponse(ctx, `{
		"summary": "ادغام دسته بدون جستجو در دسته فشارسنج",
		"suggestions": [
			{"category_id": 1, "action": "keep_main", "target_category": "", "reason": "تقاضای بالا"},
			{"category_id": 2, "action": "merge_into", "target_category": "فشارسنج", "reason": "بدون سرچ"}
		]
	}`)
	if err != nil || len(plan.Suggestions) != 2 || plan.Suggestions[1].TargetID == nil || *plan.Suggestions[1].TargetID != catStrong.ID {
		t.Fatalf("پارس پاسخ چیدمان AI نادرست است: %+v err=%v", plan, err)
	}

	// ۵. ادغام دسته ضعیف در دسته قوی با حفظ و انتقال تمام محصولات
	mergeRes, err := catRepo.MergeCategoryInto(ctx, product.MergeCategoriesRequest{
		SourceCategoryID: catWeak.ID,
		TargetCategoryID: catStrong.ID,
		DeleteSource:     true,
	})
	if err != nil || mergeRes.MovedProductsCount != 2 {
		t.Fatalf("ادغام دسته ضعیف در قوی ناموفق بود: %+v err=%v", mergeRes, err)
	}
	catsAfterMerge, _ := catRepo.ListWithCounts(ctx)
	if len(catsAfterMerge) != 1 || catsAfterMerge[0].ID != catStrong.ID || catsAfterMerge[0].ProductCount != 3 {
		t.Fatalf("پس از ادغام باید هر ۳ محصول در دسته فشارسنج باشند: %+v", catsAfterMerge)
	}
}

func TestCategorySEOService_AITaxonomyPlanPersistenceAndBatchApply(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "ai_taxonomy_batch_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	catRepo := sqlite.NewCategoryRepository(db)
	seoRepo := sqlite.NewCategorySEORepository(db)
	seoSvc := NewCategorySEOService(seoRepo, catRepo, nil, nil, nil, nil)

	catMain, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "تجهیزات تشخیصی", Status: "suggested"})
	catSub, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "فشارسنج دیجیتال", Status: "confirmed"})
	catWeak1, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "دستگاه فشار خون بازویی", Status: "confirmed"})
	catWeak2, _ := catRepo.Create(ctx, product.CreateCategoryInput{Name: "متفرقه کم‌تقاضا", Status: "confirmed"})

	_, _ = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج امرن ۱"},
		{Name: "فشارسنج امرن ۲"},
		{Name: "محصول متفرقه"},
	})
	_, _ = catRepo.AssignProductsCategory(ctx, product.AssignCategoryRequest{ProductIDs: []int64{1}, CategoryID: &catSub.ID})
	_, _ = catRepo.AssignProductsCategory(ctx, product.AssignCategoryRequest{ProductIDs: []int64{2}, CategoryID: &catWeak1.ID})
	_, _ = catRepo.AssignProductsCategory(ctx, product.AssignCategoryRequest{ProductIDs: []int64{3}, CategoryID: &catWeak2.ID})

	rawJSON := fmt.Sprintf(`{
		"summary": "ساده‌سازی منوی اولیه به ۱ دسته مادر و ۱ زیردسته",
		"suggestions": [
			{"category_id": %d, "action": "keep_main", "target_category": "", "reason": "دسته مادر اصلی"},
			{"category_id": %d, "action": "make_subcategory", "target_category": "تجهیزات تشخیصی", "reason": "زیردسته تخصصی"},
			{"category_id": %d, "action": "merge_into", "target_category": "فشارسنج دیجیتال", "reason": "هم‌پوشانی معنایی"},
			{"category_id": %d, "action": "merge_into", "target_category": "تجهیزات تشخیصی", "reason": "تقاضای کم"}
		]
	}`, catMain.ID, catSub.ID, catWeak1.ID, catWeak2.ID)

	parsed, err := seoSvc.ParseAITaxonomyAdvisorResponse(ctx, rawJSON)
	if err != nil || len(parsed.Suggestions) != 4 {
		t.Fatalf("خطا در پارس برنامه چیدمان: %+v err=%v", parsed, err)
	}

	// ۱. بازیابی از دیتابیس (شبیه‌سازی بستن/رفت‌وآمد بین صفحات)
	persistedBefore, err := seoSvc.GetLatestAITaxonomyPlan(ctx)
	if err != nil || persistedBefore == nil || len(persistedBefore.Suggestions) != 4 {
		t.Fatalf("برنامه چیدمان AI باید در SQLite ذخیره و بازیابی شود: %+v err=%v", persistedBefore, err)
	}

	// ۲. اعمال گروهی فقط ۳ مورد اول (و نگه داشتن مورد چهارم برای بررسی عدم پریدن پیشنهادهای باقی‌مانده)
	batchRes, err := seoSvc.ApplyAITaxonomyActions(ctx, []analytics.AITaxonomyApplyAction{
		{CategoryID: catMain.ID, Action: "keep_main"},
		{CategoryID: catSub.ID, Action: "make_subcategory", TargetID: &catMain.ID},
		{CategoryID: catWeak1.ID, Action: "merge_into", TargetID: &catSub.ID},
	})
	if err != nil {
		t.Fatalf("خطا در اجرای گروهی چیدمان: %v", err)
	}
	if batchRes.ConfirmedMainCnt != 1 || batchRes.SubcategorizedCnt != 1 || batchRes.MergedCount != 1 || batchRes.MovedProductsCnt != 1 {
		t.Fatalf("آمار اجرای گروهی نادرست است: %+v", batchRes)
	}

	// ۳. بازیابی مجدد از دیتابیس: ۳ مورد اول باید Applied=true باشند و مورد چهارم همچنان در انتظار (Applied=false) باقی مانده باشد
	persistedAfter, err := seoSvc.GetLatestAITaxonomyPlan(ctx)
	if err != nil || persistedAfter == nil || len(persistedAfter.Suggestions) != 4 {
		t.Fatalf("برنامه چیدمان پس از اعمال گروهی نباید بپرد: %+v err=%v", persistedAfter, err)
	}
	if !persistedAfter.Suggestions[0].Applied || !persistedAfter.Suggestions[1].Applied || !persistedAfter.Suggestions[2].Applied {
		t.Fatalf("سه پیشنهاد اول باید Applied=true علامت خورده باشند: %+v", persistedAfter.Suggestions)
	}
	if persistedAfter.Suggestions[3].Applied {
		t.Fatalf("پیشنهاد چهارم که انتخاب نشده بود باید همچنان Applied=false باقی بماند: %+v", persistedAfter.Suggestions[3])
	}

	// ۴. پاک‌سازی دستی برنامه چیدمان
	if err := seoSvc.ClearAITaxonomyPlan(ctx); err != nil {
		t.Fatalf("خطا در پاک‌سازی برنامه چیدمان: %v", err)
	}
	afterClear, err := seoSvc.GetLatestAITaxonomyPlan(ctx)
	if err != nil || afterClear != nil {
		t.Fatalf("پس از ClearAITaxonomyPlan باید خروجی nil باشد: %+v err=%v", afterClear, err)
	}
}
