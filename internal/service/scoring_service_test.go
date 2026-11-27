package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/engine/scoring_engine"
	"medmarket-intelligence/internal/repository/sqlite"
)

func int64PtrVal(v int64) *int64 { return &v }

func TestScoringService_FullPipelineSQLiteHistoryAndDashboardSync(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "scoring_svc_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	kwRepo := sqlite.NewKeywordRepository(db)
	histRepo := sqlite.NewHistoryRepository(db)
	brandRepo := sqlite.NewBrandRepository(db)
	trendRepo := sqlite.NewTrendRepository(db)
	scoringRepo := sqlite.NewScoringRepository(db)

	kwSvc := NewKeywordService(kwRepo, nil)
	brandSvc := NewBrandService(brandRepo, nil)
	trendSvc := NewTrendService(trendRepo)
	scoringSvc := NewScoringService(scoringRepo, kwRepo, trendSvc, brandSvc, nil)
	dashSvc := NewDashboardService(db, nil, nil, nil)

	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{
			Name:         "دستگاه فشارسنج بازویی امرن M3",
			Brand:        "Omron",
			CategoryName: "تجهیزات خانگی",
			BuyPrice:     int64PtrVal(2000000),
			SellPrice:    int64PtrVal(3200000),
			StockStatus:  "in_stock",
			SourceSite:   "site1.ir",
		},
		{
			Name:         "محصول جدید بدون هیچ داده گوگل",
			Brand:        "Generic",
			CategoryName: "تجهیزات خانگی",
		},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	if _, err := kwSvc.ExtractBatch(ctx, true, 50); err != nil {
		t.Fatalf("خطا در استخراج کلمات کلیدی: %v", err)
	}

	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	months := make([]analytics.MonthlyVolumeInput, 12)
	for i := 0; i < 12; i++ {
		v := int64(1500 + i*150)
		months[i] = analytics.MonthlyVolumeInput{
			YearMonth:    start.AddDate(0, i, 0).Format("2006-01"),
			SearchVolume: &v,
			DataStatus:   common.DataStatusAvailable,
		}
	}
	avgV := int64(2325)
	compIdx := 35.0
	_, err = histRepo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term: "دستگاه فشارسنج بازویی امرن M3", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avgV, Competition: "low", CompetitionIndex: &compIdx,
			MonthlyVolumes: months,
		},
		{
			Term: "امرن", Language: "fa",
			ProviderName: "google_ads", GeoScope: "Global-All",
			DataNature: common.DataNatureSourceEstimated, DataStatus: common.DataStatusAvailable,
			AvgMonthlySearches: &avgV, Competition: "low",
		},
	})
	if err != nil {
		t.Fatalf("خطا در ثبت متریک‌های تست: %v", err)
	}

	batchRes, err := scoringSvc.ScoreProductsBatch(ctx, false, 100)
	if err != nil {
		t.Fatalf("خطا در ScoreProductsBatch: %v", err)
	}
	if batchRes.ProcessedProducts != 2 || batchRes.ScoredCount != 1 || batchRes.InsufficientCount != 1 {
		t.Fatalf("آمار امتیازدهی دسته‌ای نادرست است: %+v", batchRes)
	}

	latest1, err := scoringSvc.GetLatestProductScore(ctx, 1)
	if err != nil || latest1 == nil || latest1.DemandScore == nil || latest1.BusinessOpportunityScore == nil || latest1.BusinessOpportunity == nil {
		t.Fatalf("محصول ۱ باید هم DemandScore و هم BusinessOpportunityScore ثبت‌شده داشته باشد: latest=%+v err=%v", latest1, err)
	}
	if latest1.BusinessOpportunity.ProfitMarginPct == nil || *latest1.BusinessOpportunity.ProfitMarginPct != 37.5 {
		t.Errorf("حاشیه سود واقعی ثبت‌شده در BusinessOpportunity باید 37.5%% باشد: %+v", latest1.BusinessOpportunity)
	}

	latest2, err := scoringSvc.GetLatestProductScore(ctx, 2)
	if err != nil || latest2 == nil || latest2.DemandScore != nil || latest2.BusinessOpportunityScore != nil {
		t.Fatalf("محصول ۲ بدون داده نباید هیچ امتیازی داشته باشد: latest=%+v err=%v", latest2, err)
	}

	customWeights := scoring_engine.DefaultDemandWeights()
	customWeights[scoring_engine.FactorMonthlySearchVolume] = 35
	customWeights[scoring_engine.FactorQoQGrowth] = 25

	customBiz := scoring_engine.DefaultBusinessWeights()
	customBiz[scoring_engine.BizFactorProfitMargin] = 50
	customBiz[scoring_engine.BizFactorDemandStrength] = 20

	newVer, err := scoringSvc.CreateScoringVersion(ctx, analytics.CreateScoringVersionRequest{
		VersionTag:      "v1.1.0-profit-focus",
		FormulaSemver:   "1.1.0",
		Weights:         customWeights,
		BusinessWeights: customBiz,
		Thresholds: analytics.ScoringThresholds{
			MinConfidenceForScore:    40,
			MinBaseVolumeForFullGrow: 200,
			VolumeDampingLogBase:     10,
		},
		Description: "تمرکز بیشتر بر حاشیه سود واقعی",
		Activate:    true,
	})
	if err != nil || !newVer.IsActive {
		t.Fatalf("خطا در ساخت نسخه جدید امتیازدهی: ver=%+v err=%v", newVer, err)
	}

	versions, err := scoringSvc.ListScoringVersions(ctx)
	if err != nil || len(versions) != 2 {
		t.Fatalf("باید ۲ نسخه در scoring_versions وجود داشته باشد: len=%d err=%v", len(versions), err)
	}

	comp, err := scoringSvc.CompareScoringVersions(ctx, 1, 1, newVer.ID)
	if err != nil || comp.DemandScoreDelta == nil || comp.BusinessScoreDelta == nil {
		t.Fatalf("خطا در مقایسه زنده دو نسخه امتیازدهی: comp=%+v err=%v", comp, err)
	}

	if _, err := scoringSvc.ActivateScoringVersion(ctx, 1); err != nil {
		t.Fatalf("خطا در بازگردانی نسخه فعال به v1.0.0: %v", err)
	}

	dashOv, err := dashSvc.GetOverview(ctx)
	if err != nil || !dashOv.HasAnalyticsData || dashOv.RisingProducts != 1 {
		t.Errorf("داشبورد باید وضعیت تحلیلی محصول ۱ را نشان دهد: %+v err=%v", dashOv, err)
	}
}