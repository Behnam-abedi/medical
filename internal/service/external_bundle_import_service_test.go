package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"medmarket-intelligence/internal/repository/sqlite"
)

func setupBundleTestEnv(t *testing.T) (*sqlite.Database, *ExternalBundleImportService, *sqlite.KeywordRepository, *sqlite.HistoryRepository, *TrendService) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "bundle_test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	historyRepo := sqlite.NewHistoryRepository(db)
	keywordRepo := sqlite.NewKeywordRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)

	trendSvc := NewTrendService(trendRepo)
	brandSvc := NewBrandService(brandRepo, nil)
	scoringSvc := NewScoringService(scoringRepo, keywordRepo, trendSvc, brandSvc, nil)

	svc := NewExternalBundleImportService(db, historyRepo, scoringSvc, nil)
	return db, svc, keywordRepo, historyRepo, trendSvc
}

func writeTempCSV(t *testing.T, name string, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("\xef\xbb\xbf"+content), 0o644); err != nil {
		t.Fatalf("write temp csv %s: %v", name, err)
	}
	return p
}

func TestExternalBundleImport_Full4FilesAndDeduplication(t *testing.T) {
	db, svc, kwRepo, histRepo, trendSvc := setupBundleTestEnv(t)
	ctx := context.Background()

	productsCSV := `product_id,product_name,brand,category,price,stock,description,source_website,extracted_at,product_url,seed_keywords,approved_keyword_ids,approved_keywords,keyword_count,keywords_with_search_volume,highest_search_volume,total_unique_keyword_count,processing_status
2,تب سنج دیجیتالی امرن Eco Temp Smart,Omron,فروش ویژه,"274,000",Out of Stock,"ویژگی های تب سنج",Darmankala (darmankala.com),2026-12-08 20:09:43,https://darmankala.com/omron-eco-temp-smart-thermometer/,تب سنج امرن,11,قیمت تب سنج omron,1,1,10,1,completed
4,دستگاه فشارخون بازویی بیورر مدل BM47,Beurer,تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی,"4,000,000 تومان",ناموجود,"ویژگی دستگاه فشار خون",طب تولید (tebtolid.com),"1405/09/17",https://tebtolid.com/bm47.html,فشارخون بیورر,31 | 32 | 30,قیمت دستگاه فشار خون beurer | دستگاه فشار خون beurer | دستگاه فشارخون بیورر,3,3,50,3,completed
11,دستگاه فشارخون بازویی Beurer مدل BM27,Beurer,تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی,"8,490,000 تومان",موجود,"بررسی مشخصات BM27",طب تولید (tebtolid.com),"1405/09/17",https://tebtolid.com/bm27.html,فشارخون بیورر BM27,31,قیمت دستگاه فشار خون beurer,1,1,10,1,completed
12,کرم مرطوب کننده دست و بدن سی گل,Seagull,لوازم بهداشتی > مراقبت از پوست > کرم مرطوب کننده,Call for Price,In Stock,"توضیحات کرم",Darmankala (darmankala.com),2026-12-08,https://darmankala.com/seagull-cream/,کرم سی گل,187,کرم سی گل,1,1,140,1,completed`

	productKeywordsCSV := `product_id,product_name,brand,category,keyword_id,keyword,keyword_type,relevance_score,average_monthly_searches,competition,competition_index,low_top_of_page_bid,high_top_of_page_bid,average_cpc,approval_status,keyword_source
2,تب سنج دیجیتالی امرن Eco Temp Smart,Omron,فروش ویژه,11,قیمت تب سنج omron,transactional,90,10,LOW,0,,,,approved,google_ads
4,دستگاه فشارخون بازویی بیورر مدل BM47,Beurer,تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی,31,قیمت دستگاه فشار خون beurer,transactional,92,10,LOW,0,,,,approved,google_ads
4,دستگاه فشارخون بازویی بیورر مدل BM47,Beurer,تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی,32,دستگاه فشار خون beurer,transactional,90,50,LOW,22,,,0.03,approved,google_ads
4,دستگاه فشارخون بازویی بیورر مدل BM47,Beurer,تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی,30,دستگاه فشارخون بیورر,transactional,90,20,LOW,0,,,,approved,google_ads
11,دستگاه فشارخون بازویی Beurer مدل BM27,Beurer,تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی,31,قیمت دستگاه فشار خون beurer,transactional,90,10,LOW,0,,,,approved,google_ads
12,کرم مرطوب کننده دست و بدن سی گل,Seagull,لوازم بهداشتی > مراقبت از پوست > کرم مرطوب کننده,187,کرم سی گل,brand_model,95,140,LOW,12,0.18,0.99,0.26,approved,google_ads`

	centralKeywordsCSV := `keyword_id,keyword,average_monthly_searches,competition,competition_index,low_bid,high_bid,average_cpc,number_of_connected_products,connected_product_ids,close_variants,monthly_search_volumes_json,metrics_status
32,دستگاه فشار خون beurer,50,LOW,22,0.12,0.45,0.03,1,4,,"[{""year"": 2024, ""month"": ""NOVEMBER"", ""monthly_searches"": 260}, {""year"": 2024, ""month"": ""DECEMBER"", ""monthly_searches"": 320}, {""year"": 2025, ""month"": ""JANUARY"", ""monthly_searches"": 260}, {""year"": 2025, ""month"": ""FEBRUARY"", ""monthly_searches"": 210}, {""year"": 2025, ""month"": ""MARCH"", ""monthly_searches"": 170}, {""year"": 2025, ""month"": ""APRIL"", ""monthly_searches"": 210}]",available
187,کرم سی گل,140,LOW,12,0.18,0.99,0.26,1,12,,"[{""year"": 2024, ""month"": ""NOVEMBER"", ""monthly_searches"": 100}, {""year"": 2024, ""month"": ""DECEMBER"", ""monthly_searches"": 120}, {""year"": 2025, ""month"": ""JANUARY"", ""monthly_searches"": 140}, {""year"": 2025, ""month"": ""FEBRUARY"", ""monthly_searches"": 150}, {""year"": 2025, ""month"": ""MARCH"", ""monthly_searches"": 160}, {""year"": 2025, ""month"": ""APRIL"", ""monthly_searches"": 180}]",available
223034,عطر آرمانی,9900,HIGH,100,0.22,1.88,0.87,0,,,"[{""year"": 2024, ""month"": ""NOVEMBER"", ""monthly_searches"": 14800}]",available`

	// Monthly Metrics شامل ماه‌های مشترک با Central (که نباید تکراری شوند) + ماه‌های تکمیلی برای کلیدواژه‌های دیگر
	monthlyMetricsCSV := `keyword_id,keyword,year,month,monthly_searches,average_monthly_searches,competition
11,قیمت تب سنج omron,2024,NOVEMBER,0,10,LOW
11,قیمت تب سنج omron,2025,SEPTEMBER,20,10,LOW
30,دستگاه فشارخون بیورر,2024,NOVEMBER,90,20,LOW
30,دستگاه فشارخون بیورر,2024,DECEMBER,110,20,LOW
31,قیمت دستگاه فشار خون beurer,2024,NOVEMBER,50,10,LOW
31,قیمت دستگاه فشار خون beurer,2024,DECEMBER,70,10,LOW
32,دستگاه فشار خون beurer,2024,NOVEMBER,260,50,LOW
32,دستگاه فشار خون beurer,2025,MAY,230,50,LOW`

	pFile := writeTempCSV(t, "products.csv", productsCSV)
	pkFile := writeTempCSV(t, "product_keywords.csv", productKeywordsCSV)
	ckFile := writeTempCSV(t, "central_keywords.csv", centralKeywordsCSV)
	mmFile := writeTempCSV(t, "monthly_metrics.csv", monthlyMetricsCSV)

	// ۱) بررسی تشخیص خودکار نوع فایل‌ها
	for expectedType, path := range map[string]string{
		"products":         pFile,
		"product_keywords": pkFile,
		"central_keywords": ckFile,
		"monthly_metrics":  mmFile,
	} {
		chk, err := svc.CheckExternalBundleFile(path)
		if err != nil {
			t.Fatalf("CheckExternalBundleFile(%s) failed: %v", expectedType, err)
		}
		if chk.DetectedType != expectedType {
			t.Fatalf("expected detectedType=%q for %s, got %q", expectedType, path, chk.DetectedType)
		}
	}

	// ۲) اجرای ورود یکپارچه (بدون کلمات بی‌محصول در Central Keywords)
	res, err := svc.ImportBundle(ctx, ExternalBundleImportRequest{
		ProductsFilePath:                  pFile,
		ProductKeywordsFilePath:           pkFile,
		CentralKeywordsFilePath:           ckFile,
		MonthlyMetricsFilePath:            mmFile,
		ProviderName:                      "google_ads",
		GeoScope:                          "Global-FA",
		ProductMatchMode:                  "match_or_create",
		IncludeUnconnectedCentralKeywords: false,
		AutoCalculateScores:               true,
	})
	if err != nil {
		t.Fatalf("ImportBundle failed: %v", err)
	}

	if res.CreatedProducts != 4 {
		t.Fatalf("expected 4 created products, got %d", res.CreatedProducts)
	}
	if res.CreatedCategories != 7 {
		// فروش ویژه (1) + تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی (3) + لوازم بهداشتی > مراقبت از پوست > کرم مرطوب کننده (3) = 7
		t.Fatalf("expected 7 hierarchical categories, got %d", res.CreatedCategories)
	}
	if res.TotalKeywordsUpserted != 5 {
		// 11, 31, 32, 30, 187 (عطر آرمانی چون unconnected است باید رد شده باشد)
		t.Fatalf("expected 5 connected keywords upserted, got %d", res.TotalKeywordsUpserted)
	}
	if res.ProductKeywordLinksSaved != 6 {
		// (2,11), (4,31), (4,32), (4,30), (11,31), (12,187)
		t.Fatalf("expected 6 product-keyword links, got %d", res.ProductKeywordLinksSaved)
	}

	// ۳) بررسی سلسله‌مراتب دسته‌بندی و وضعیت موجودی و قیمت
	var bm47ID int64
	var rawCat, procStatus string
	var sellPrice int64
	var stockStatus string
	err = db.DB().QueryRowContext(ctx, `
		SELECT p.id, p.raw_import_category, p.processing_status, ps.sell_price, ps.stock_status
		FROM products p
		JOIN product_sources ps ON ps.product_id = p.id
		WHERE p.external_code = '4'
	`).Scan(&bm47ID, &rawCat, &procStatus, &sellPrice, &stockStatus)
	if err != nil {
		t.Fatalf("query BM47 failed: %v", err)
	}
	if rawCat != "تجهیزات تخصصی پزشکی > فشارسنج > فشارسنج بازویی" {
		t.Fatalf("unexpected raw_import_category: %q", rawCat)
	}
	if procStatus != "completed" || sellPrice != 4000000 || stockStatus != "out_of_stock" {
		t.Fatalf("unexpected BM47 fields: status=%q price=%d stock=%q", procStatus, sellPrice, stockStatus)
	}

	// بررسی موجودی انگلیسی "In Stock" روی محصول 12
	var stock12 string
	if err := db.DB().QueryRowContext(ctx, `
		SELECT ps.stock_status FROM products p JOIN product_sources ps ON ps.product_id = p.id WHERE p.external_code = '12'
	`).Scan(&stock12); err != nil {
		t.Fatalf("query product 12 stock failed: %v", err)
	}
	if stock12 != "in_stock" {
		t.Fatalf("expected product 12 stock_status='in_stock', got %q", stock12)
	}

	// ۴) بررسی ارتباط دقیق کلیدواژه‌های محصول BM47 و تبدیل relevance و micros
	bm47Kws, err := kwRepo.ListByProduct(ctx, bm47ID, false)
	if err != nil {
		t.Fatalf("ListByProduct(BM47) failed: %v", err)
	}
	if len(bm47Kws) != 3 {
		t.Fatalf("expected 3 keywords for BM47, got %d", len(bm47Kws))
	}

	var kw32ID int64
	for _, kw := range bm47Kws {
		if kw.RelevanceScore > 1.0 || kw.RelevanceScore < 0.89 {
			t.Fatalf("expected normalized relevance in [0.89, 1.0], got %v for %q", kw.RelevanceScore, kw.Term)
		}
		if kw.IntentType != "transactional" {
			t.Fatalf("expected intent_type='transactional', got %q for %q", kw.IntentType, kw.Term)
		}
		if strings.Contains(kw.Term, "دستگاه فشار خون beurer") && !strings.Contains(kw.Term, "قیمت") {
			kw32ID = kw.KeywordID
		}
	}
	if kw32ID == 0 {
		t.Fatalf("keyword 32 not found on BM47")
	}

	// ۵) بررسی تاریخچه متریک کلیدواژه ۳۲ (ادغام Central JSON + Monthly CSV بدون تکرار و تبدیل Bid به micros)
	hist, err := histRepo.ListKeywordMetricHistory(ctx, kw32ID, 10)
	if err != nil {
		t.Fatalf("GetKeywordMetricHistory failed: %v", err)
	}
	if len(hist) != 1 {
		t.Fatalf("expected 1 metric history row, got %d", len(hist))
	}
	if hist[0].TopBidLow == nil || *hist[0].TopBidLow != 120000 {
		t.Fatalf("expected top_bid_low=120000 micros, got %v", hist[0].TopBidLow)
	}
	if hist[0].TopBidHigh == nil || *hist[0].TopBidHigh != 450000 {
		t.Fatalf("expected top_bid_high=450000 micros, got %v", hist[0].TopBidHigh)
	}
	if !strings.Contains(hist[0].RawMetaJSON, `"average_cpc_usd":0.03`) {
		t.Fatalf("expected average_cpc_usd in raw_meta_json, got %s", hist[0].RawMetaJSON)
	}
	// Central had 6 months (2024-11..2025-04), Monthly had 2024-11 (dup) + 2025-05 (new) => total 7 unique months!
	if len(hist[0].MonthlyVolumes) != 7 {
		t.Fatalf("expected 7 deduplicated monthly volumes for kw 32, got %d", len(hist[0].MonthlyVolumes))
	}

	// ۶) بررسی کارکرد تحلیل روند روی محصول واردشده
	trendRes, err := trendSvc.AnalyzeProductTrend(ctx, bm47ID)
	if err != nil {
		t.Fatalf("AnalyzeProductTrend(BM47) failed: %v", err)
	}
	if len(trendRes.Series24M) == 0 {
		t.Fatalf("expected non-empty monthly trend series for BM47")
	}

	// ۷) ورود مجدد با حالت match_or_create باید محصولات موجود را تطبیق دهد و محصول تکراری نسازد
	res2, err := svc.ImportBundle(ctx, ExternalBundleImportRequest{
		ProductsFilePath:                  pFile,
		ProductKeywordsFilePath:           pkFile,
		CentralKeywordsFilePath:           ckFile,
		ProviderName:                      "google_ads",
		GeoScope:                          "Global-FA",
		ProductMatchMode:                  "match_or_create",
		IncludeUnconnectedCentralKeywords: true, // این بار عطر آرمانی هم وارد شود
		AutoCalculateScores:               false,
	})
	if err != nil {
		t.Fatalf("second ImportBundle failed: %v", err)
	}
	if res2.CreatedProducts != 0 || res2.MatchedExistingProducts != 4 {
		t.Fatalf("expected 0 created & 4 matched on re-import, got created=%d matched=%d", res2.CreatedProducts, res2.MatchedExistingProducts)
	}
	if res2.CreatedNewKeywords != 1 {
		// فقط «عطر آرمانی» جدید است
		t.Fatalf("expected 1 new unconnected keyword on re-import, got %d", res2.CreatedNewKeywords)
	}
}
