package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"medmarket-intelligence/internal/app"
	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/service"
)

// TestPhase2_DataIntegrityAndAntiFabricationRules تمام اصول حیاتی اعتبار داده مرحله دوم را یکجا بررسی می‌کند:
// ۱. عدم جعل عدد برای بازه‌های گردشده (100 - 1K) و No Data (NULL به‌جای 0) و حفظ شکاف ماه‌های خالی
// ۲. ذخیره Append-Only تاریخچه و مقایسه دو دوره بدون بازنویسی
// ۳. جلوگیری از مقایسه سهم برند میان منابع نامتجانس (Global-All در برابر GSC IR)
// ۴. اعمال Volume-Damped Growth و آستانه DataConfidence برای جلوگیری از امتیازدهی کاذب
// ۵. حفظ comparison_group_id در Google Trends و عدم نشت کلیدهای API به لاگ‌ها و فایل JSONL
func TestPhase2_DataIntegrityAndAntiFabricationRules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	root := t.TempDir()
	paths, err := config.ResolvePathsFromBase(root, "MedMarketPhase2Integrity")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیرها: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}

	application := app.NewApp(paths, db)
	application.SetSecretStore(security.NewMemorySecretStore())
	application.Startup(ctx)
	defer application.Shutdown(context.Background())

	// ۱. ورود ۳ محصول (۱: دارای داده کامل با شکاف ماهانه، ۲: داده بسیار کم/منبع متفاوت، ۳: کاملاً بدون داده گوگل)
	prodCSV := filepath.Join(root, "catalog.csv")
	_ = os.WriteFile(prodCSV, []byte(
		"\ufeffنام محصول,برند,دسته‌بندی,قیمت فروش,موجودی,سایت منبع\n"+
			"دستگاه فشارسنج بازویی امرن M3,Omron,تجهیزات خانگی,3200000,موجود,site1.ir\n"+
			"فشارسنج بازویی بیورر BM28,Beurer,تجهیزات خانگی,2900000,موجود,site2.ir\n"+
			"تجهیز آزمایشگاهی بسیار تخصصی بدون جستجو,UnknownBrand,تجهیزات تخصصی,,ناموجود,site3.ir\n",
	), 0o644)

	insp, err := application.InspectImportFile(prodCSV, "")
	if err != nil {
		t.Fatalf("خطا در Inspect فایل محصولات: %v", err)
	}
	if _, err := application.ImportProductsFile(service.ImportRequest{
		FilePath: prodCSV,
		Mapping:  insp.SuggestedMapping,
	}); err != nil {
		t.Fatalf("خطا در Import محصولات: %v", err)
	}
	if _, err := application.ExtractBatchKeywords(true, 100); err != nil {
		t.Fatalf("خطا در استخراج ۱۲گانه کلمات کلیدی: %v", err)
	}

	// ۲. ورود دوره اول Keyword Planner شامل:
	// - داده کامل با ۱ ماه خالی (2026-05 خالی)
	// - مقدار بازه‌ای (100 - 1K) که هرگز نباید به عدد میانی تبدیل شود
	// - وضعیت No Data (-) که هرگز نباید صفر ذخیره شود یا خطا ثبت کند
	period1CSV := filepath.Join(root, "kp_period1.csv")
	_ = os.WriteFile(period1CSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),"+
			"2025-11,2025-12,2026-01,2026-02,2026-03,2026-04,2026-05,2026-06,2026-07,2026-08,2026-09,2026-10\n"+
			"دستگاه فشارسنج بازویی امرن M3,2200,Low,30,1400,1500,1600,1700,1800,1900,,2300,2500,2700,2900,3200\n"+
			"امرن,3500,Medium,45,3000,3100,3200,3300,3400,3500,,3700,3800,3900,4000,4200\n"+
			"فشارسنج دیجیتال,100 - 1K,Low,20,,,,,,,,,,,,\n"+
			"تجهیز آزمایشگاهی بسیار تخصصی بدون جستجو,-,,,,,,,,,,,,\n",
	), 0o644)

	imp1, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath:     period1CSV,
		ProviderName: "keyword_planner_csv",
		GeoScope:     "Global-All",
		DataNature:   string(common.DataNatureSourceEstimated),
		ScopeSummary: "دوره اول (آبان)",
	})
	if err != nil {
		t.Fatalf("خطا در ورود دوره اول متریک‌ها: %v", err)
	}
	if imp1.NoDataCount != 1 {
		t.Errorf("انتظار ۱ رکورد No Data بود ولی %d ثبت شد", imp1.NoDataCount)
	}

	// ورود دوره دوم برای تست Append-Only و مقایسه دو اسنپ‌شات
	period2CSV := filepath.Join(root, "kp_period2.csv")
	_ = os.WriteFile(period2CSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value)\n"+
			"دستگاه فشارسنج بازویی امرن M3,2800,Low,28\n",
	), 0o644)
	imp2, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath:     period2CSV,
		ProviderName: "keyword_planner_csv",
		GeoScope:     "Global-All",
		DataNature:   string(common.DataNatureSourceEstimated),
		ScopeSummary: "دوره دوم (آذر)",
	})
	if err != nil {
		t.Fatalf("خطا در ورود دوره دوم: %v", err)
	}

	comp, err := application.CompareDataSnapshots(imp1.SnapshotID, imp2.SnapshotID, 50)
	if err != nil || comp.TotalCompared != 1 || comp.ImprovedCount != 1 {
		t.Fatalf("مقایسه دو اسنپ‌شات نادرست است: %+v err=%v", comp, err)
	}
	if comp.Items[0].DeltaAbs == nil || *comp.Items[0].DeltaAbs != 600 {
		t.Errorf("اختلاف دو دوره باید +600 باشد: %+v", comp.Items[0])
	}

	// بررسی عدم جعل عدد برای بازه 100 - 1K
	rangeList, err := application.ListKeywords(analytics.KeywordListQuery{Search: "فشارسنج دیجیتال", Page: 1, PageSize: 10})
	if err != nil || len(rangeList.Items) == 0 {
		t.Fatalf("کلیدواژه بازه‌ای یافت نشد: err=%v", err)
	}
	var rangeKwID int64
	for _, it := range rangeList.Items {
		if it.Term == "فشارسنج دیجیتال" {
			rangeKwID = it.KeywordID
			break
		}
	}
	rangeHist, _ := application.GetKeywordMetricHistory(rangeKwID, 5)
	if len(rangeHist) == 0 || rangeHist[0].AvgMonthlySearches != nil || rangeHist[0].ValidityStatus != "range_only_no_point_estimate" {
		t.Errorf("مقدار بازه‌ای 100 - 1K نباید عدد میانی ساختگی بگیرد: %+v", rangeHist)
	}

	// ۳. ورود داده برند دوم (بیورر) از منبع نامتجانس (Google Search Console / IR) ->
	// سیستم نباید سهم تقاضای مقایسه‌ای بین Global-All و IR بسازد!
	gscCSV := filepath.Join(root, "gsc_beurer.csv")
	_ = os.WriteFile(gscCSV, []byte("Top queries,Clicks,Impressions,CTR,Position\nبیورر,120,1800,6.6%,3.2\n"), 0o644)
	if _, err := application.ImportSearchConsoleFile(service.SearchConsoleImportRequest{
		FilePath: gscCSV,
		GeoScope: "IR",
	}); err != nil {
		t.Fatalf("خطا در ورود فایل GSC: %v", err)
	}

	if _, err := application.AnalyzeBrandsBatch(50); err != nil {
		t.Fatalf("خطا در AnalyzeBrandsBatch: %v", err)
	}
	brandComp, err := application.ListBrandAnalytics(analytics.BrandListQuery{Limit: 50})
	if err != nil {
		t.Fatalf("خطا در ListBrandAnalytics: %v", err)
	}
	if brandComp.Comparable {
		t.Fatal("مقایسه سهم برند میان keyword_planner_csv (Global-All) و google_search_console (IR) باید غیرمجاز (Comparable=false) اعلام شود")
	}
	for _, b := range brandComp.Brands {
		if b.DemandSharePct != nil {
			t.Errorf("وقتی منابع برندها نامتجانس هستند، DemandSharePct برای %s باید nil باشد", b.BrandName)
		}
	}

	// ۴. ورود فایل رسمی Google Trends با حفظ comparison_group_id و یک نقطه خالی
	trendsCSV := filepath.Join(root, "trends_ir.csv")
	_ = os.WriteFile(trendsCSV, []byte(
		"Category: All categories\n\nMonth,فشارسنج امرن: (Iran)\n2026-08,70\n2026-09,\n2026-10,95\n",
	), 0o644)
	if _, err := application.ImportGoogleTrendsCSV(service.TrendsCSVImportRequest{
		FilePath:          trendsCSV,
		ComparisonGroupID: "ir-integrity-grp",
		GeoScope:          "IR",
	}); err != nil {
		t.Fatalf("خطا در ورود Google Trends CSV: %v", err)
	}
	trendsList, _ := application.ListTrendsHistory(nil, nil, 10)
	if len(trendsList) != 1 || trendsList[0].ComparisonGroupID != "ir-integrity-grp" || trendsList[0].Points[1].Value != nil {
		t.Fatalf("حفظ گروه نرمال‌سازی یا نقطه خالی Trends نادرست است: %+v", trendsList)
	}

	// ۵. بررسی تحلیل روند ۲۴ ماهه (حفظ ماه خالی بدون صفر) و امتیازدهی با آستانه DataConfidence
	// توجه: محصول ۱ باید در دوره دوم (که فقط میانگین داشت) یا دوره اول بررسی شود؛
	// برای بررسی حفظ شکاف ماهانه، مستقیماً از داده دوره اول که ۱۲ ماه داشت بررسی می‌کنیم:
	// ابتدا محصول ۳ (کاملاً بدون داده): نباید امتیاز بگیرد (DemandScore == nil)
	score3, err := application.ScoreProduct(3)
	if err != nil {
		t.Fatalf("خطا در امتیازدهی محصول ۳: %v", err)
	}
	if score3.DemandScore != nil || score3.ScoreStatus != "insufficient_data" || score3.DataConfidence != 0 {
		t.Errorf("محصول بدون داده هرگز نباید DemandScore بگیرد: %+v", score3)
	}

	// محصول ۱: دارای تاریخچه واقعی (امتیاز معتبر)
	// برای اطمینان از اینکه آخرین رکورد کلیدواژه اصلی دارای ۱۲ ماه تاریخچه باشد، دوره اول را چک می‌کنیم؛
	// در اینجا چون دوره دوم پس از دوره اول وارد شد، برای تست دقیق شکاف ۲۴ ماهه یک دوره سوم با ۱۲ ماه و ۱ شکاف وارد می‌کنیم:
	period3CSV := filepath.Join(root, "kp_period3_with_gap.csv")
	_ = os.WriteFile(period3CSV, []byte(
		"\ufeffKeyword,Avg. monthly searches,Competition,Competition (indexed value),"+
			"2025-11,2025-12,2026-01,2026-02,2026-03,2026-04,2026-05,2026-06,2026-07,2026-08,2026-09,2026-10\n"+
			"دستگاه فشارسنج بازویی امرن M3,2500,Low,28,1500,1600,1700,1800,1900,2000,,2400,2600,2800,3000,3300\n",
	), 0o644)
	if _, err := application.ImportKeywordMetricsFile(service.KeywordMetricsImportRequest{
		FilePath:     period3CSV,
		ProviderName: "keyword_planner_csv",
		GeoScope:     "Global-All",
	}); err != nil {
		t.Fatalf("خطا در ورود دوره سوم: %v", err)
	}

	trend1, err := application.AnalyzeProductTrend(1)
	if err != nil {
		t.Fatalf("خطا در تحلیل روند محصول ۱: %v", err)
	}
	if trend1.TrendDirection != common.TrendRising || trend1.ValidMonthsCount != 11 {
		t.Fatalf("روند محصول ۱ باید rising با ۱۱ ماه معتبر (۱ شکاف واقعی) باشد: dir=%s valid=%d", trend1.TrendDirection, trend1.ValidMonthsCount)
	}
	gapPreserved := false
	for _, pt := range trend1.Series24M {
		if pt.YearMonth == "2026-05" && pt.Value == nil && pt.DataStatus == common.DataStatusNoData {
			gapPreserved = true
		}
	}
	if !gapPreserved {
		t.Error("شکاف ماه 2026-05 در تایم‌لاین ۲۴ ماهه حفظ نشده است")
	}

	score1, err := application.ScoreProduct(1)
	if err != nil || score1.DemandScore == nil || score1.ScoreStatus != "scored" {
		t.Fatalf("محصول ۱ با داده معتبر باید DemandScore معتبر بگیرد: %+v err=%v", score1, err)
	}

	// ۶. تضمین عدم نشت کلیدهای امنیتی به دیتابیس لاگ و فایل JSONL + صفر بودن خطاها برای No Data
	secretVal := "sk-super-secret-integrity-check-987654321"
	if err := application.SaveCredential(security.KeyOpenAIAPIKey, secretVal); err != nil {
		t.Fatalf("خطا در ذخیره کلید امنیتی: %v", err)
	}

	logsRes, _ := application.ListLogs(ops.LogQuery{Page: 1, PageSize: 200})
	for _, lg := range logsRes.Items {
		if strings.Contains(lg.Message, secretVal) || strings.Contains(lg.DetailsJSON, secretVal) {
			t.Fatal("نشت کلید امنیتی در جدول system_logs شناسایی شد!")
		}
	}
	rawLogFile, _ := os.ReadFile(filepath.Join(paths.LogsDir, "medmarket.jsonl"))
	if strings.Contains(string(rawLogFile), secretVal) {
		t.Fatal("نشت کلید امنیتی در فایل لاگ JSONL شناسایی شد!")
	}

	errSum, err := application.GetErrorSummary()
	if err != nil || errSum.OpenCount != 0 {
		t.Fatalf("وضعیت No Data نباید هیچ رکوردی در مرکز خطاها ایجاد کرده باشد: %+v err=%v", errSum, err)
	}
}