package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

func setupHistoryRepoTest(t *testing.T) (*Database, *HistoryRepository) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "history_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, NewHistoryRepository(db)
}

func TestHistoryRepository_AppendOnlySnapshotsAndComparison(t *testing.T) {
	ctx := context.Background()
	_, repo := setupHistoryRepoTest(t)

	// ایجاد دو دوره مجزا (مثلاً آبان و آذر)
	snap1, err := repo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "manual_import",
		ScopeSummary: "دوره اول (آبان)",
		TargetCount:  2,
	})
	if err != nil {
		t.Fatalf("خطا در CreateSnapshot اول: %v", err)
	}

	v1 := int64(1000)
	v2 := int64(500)
	res1, err := repo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term:               "فشارسنج بازویی",
			SnapshotID:         &snap1.ID,
			ProviderName:       "manual_keyword_import",
			FetchedAt:          time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
			PeriodStart:        "2026-09",
			PeriodEnd:          "2026-10",
			GeoScope:           "IR",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &v1,
			Competition:        "low",
		},
		{
			Term:               "پالس اکسیمتر انگشتی",
			SnapshotID:         &snap1.ID,
			ProviderName:       "manual_keyword_import",
			FetchedAt:          time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
			GeoScope:           "IR",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &v2,
			Competition:        "medium",
		},
	})
	if err != nil || res1.SavedRecords != 2 || res1.CreatedNewKeywords != 2 {
		t.Fatalf("خطا در ذخیره دوره اول: res=%+v err=%v", res1, err)
	}
	_, _ = repo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
		SnapshotID:     snap1.ID,
		CompletedCount: 2,
		Status:         common.StatusCompleted,
	})

	// دوره دوم: افزایش حجم کلیدواژه اول از 1000 به 1500 و افت دوم از 500 به 400
	snap2, err := repo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "manual_import",
		ScopeSummary: "دوره دوم (آذر)",
		TargetCount:  2,
	})
	if err != nil {
		t.Fatalf("خطا در CreateSnapshot دوم: %v", err)
	}

	v1New := int64(1500)
	v2New := int64(400)
	res2, err := repo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term:               "فشارسنج بازویی",
			SnapshotID:         &snap2.ID,
			ProviderName:       "manual_keyword_import",
			FetchedAt:          time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC),
			GeoScope:           "IR",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &v1New,
			Competition:        "low",
		},
		{
			Term:               "پالس اکسیمتر انگشتی",
			SnapshotID:         &snap2.ID,
			ProviderName:       "manual_keyword_import",
			FetchedAt:          time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC),
			GeoScope:           "IR",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &v2New,
			Competition:        "medium",
		},
	})
	if err != nil || res2.MatchedExistingKeywords != 2 || res2.CreatedNewKeywords != 0 {
		t.Fatalf("دوره دوم باید دقیقاً روی ۲ کلیدواژه موجود نگاشت شود: res=%+v err=%v", res2, err)
	}

	// اثبات Append-Only: کلیدواژه اول باید هر ۲ رکورد تاریخی (آبان و آذر) را بدون بازنویسی حفظ کرده باشد
	hist, err := repo.ListKeywordMetricHistory(ctx, 1, 10)
	if err != nil || len(hist) != 2 {
		t.Fatalf("باید هر ۲ رکورد تاریخی حفظ شده باشند؛ len=%d err=%v", len(hist), err)
	}
	if *hist[0].AvgMonthlySearches != 1500 || *hist[1].AvgMonthlySearches != 1000 {
		t.Errorf("ترتیب یا مقادیر تاریخچه نادرست است: new=%v old=%v", *hist[0].AvgMonthlySearches, *hist[1].AvgMonthlySearches)
	}

	// مقایسه دو اسنپ‌شات
	comp, err := repo.CompareSnapshots(ctx, snap1.ID, snap2.ID, 50)
	if err != nil {
		t.Fatalf("خطا در CompareSnapshots: %v", err)
	}
	if comp.TotalCompared != 2 || comp.ImprovedCount != 1 || comp.DeclinedCount != 1 {
		t.Fatalf("آمار مقایسه اسنپ‌شات‌ها نادرست است: %+v", comp)
	}
	if comp.Items[0].DeltaAbs == nil || *comp.Items[0].DeltaAbs != 500 || comp.Items[0].DeltaPct == nil || *comp.Items[0].DeltaPct != 50.0 {
		t.Errorf("محاسبه تغییر مطلق و درصدی نادرست است: %+v", comp.Items[0])
	}
}

func TestHistoryRepository_EnforcesNoDataNullAndMonthlyGaps(t *testing.T) {
	ctx := context.Background()
	_, repo := setupHistoryRepoTest(t)

	// ارسال عمدی عدد 0 همراه با وضعیت No Data -> مخزن باید آن را NULL ذخیره کند (جلوگیری از جعل صفر)
	fakeZero := int64(0)
	mVol := int64(820)
	res, err := repo.SaveKeywordMetricsBatch(ctx, []analytics.SaveKeywordMetricInput{
		{
			Term:               "کلمه بدون داده گوگل",
			ProviderName:       "google_ads",
			GeoScope:           "Global-FA",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusNoData,
			AvgMonthlySearches: &fakeZero,
		},
		{
			Term:               "دستگاه اکسیژن ساز ۵ لیتری",
			ProviderName:       "manual_keyword_import",
			GeoScope:           "IR",
			DataNature:         common.DataNatureSourceEstimated,
			DataStatus:         common.DataStatusAvailable,
			AvgMonthlySearches: &mVol,
			MonthlyVolumes: []analytics.MonthlyVolumeInput{
				{YearMonth: "2026-08", SearchVolume: &mVol, DataStatus: common.DataStatusAvailable},
				{YearMonth: "2026-09", SearchVolume: nil, DataStatus: common.DataStatusNoData}, // ماه فاقد داده
				{YearMonth: "2026-10", SearchVolume: &mVol, DataStatus: common.DataStatusAvailable},
			},
		},
	})
	if err != nil || res.NoDataCount != 1 || res.SavedMonthlyPoints != 3 {
		t.Fatalf("خطا در ثبت No Data و نقاط ماهانه: res=%+v err=%v", res, err)
	}

	noDataHist, err := repo.ListKeywordMetricHistory(ctx, 1, 5)
	if err != nil || len(noDataHist) != 1 {
		t.Fatalf("خطا در خواندن تاریخچه No Data: %v", err)
	}
	if noDataHist[0].DataStatus != common.DataStatusNoData || noDataHist[0].AvgMonthlySearches != nil {
		t.Errorf("رکورد No Data هرگز نباید عدد غیر nil داشته باشد: %+v", noDataHist[0])
	}

	monthlyHist, err := repo.ListKeywordMetricHistory(ctx, 2, 5)
	if err != nil || len(monthlyHist) != 1 || len(monthlyHist[0].MonthlyVolumes) != 3 {
		t.Fatalf("باید ۳ نقطه ماهانه ذخیره شده باشد: %+v err=%v", monthlyHist, err)
	}
	if monthlyHist[0].MonthlyVolumes[1].SearchVolume != nil || monthlyHist[0].MonthlyVolumes[1].DataStatus != common.DataStatusNoData {
		t.Errorf("ماه فاقد داده باید با SearchVolume=nil و status=no_data حفظ شود: %+v", monthlyHist[0].MonthlyVolumes[1])
	}
}

func TestHistoryRepository_TrendsSeriesRequiresComparisonGroupAndPreservesNulls(t *testing.T) {
	ctx := context.Background()
	_, repo := setupHistoryRepoTest(t)

	// رد کردن ثبت Trends بدون comparison_group_id
	if _, err := repo.SaveTrendsSeriesBatch(ctx, []analytics.SaveTrendsSeriesInput{
		{
			Term:         "فشارسنج",
			ProviderName: "google_trends_csv",
			GeoScope:     "IR",
			DataStatus:   common.DataStatusAvailable,
		},
	}); err == nil {
		t.Fatal("ثبت داده Trends بدون comparison_group_id باید رد شود")
	}

	v1 := 45.0
	v3 := 78.0
	saved, err := repo.SaveTrendsSeriesBatch(ctx, []analytics.SaveTrendsSeriesInput{
		{
			Term:              "فشارسنج بازویی",
			ProviderName:      "google_trends_csv",
			ComparisonGroupID: "grp-2026-11-batch1",
			AnchorTerm:        "فشارسنج",
			GeoScope:          "IR",
			PeriodStart:       "2024-11",
			PeriodEnd:         "2026-11",
			DataNature:        common.DataNatureRelativeIndex,
			DataStatus:        common.DataStatusAvailable,
			Points: []analytics.TrendsPointValue{
				{DateLabel: "2026-08", Value: &v1},
				{DateLabel: "2026-09", Value: nil}, // ماه فاقد داده بدون عدد ساختگی
				{DateLabel: "2026-10", Value: &v3},
			},
		},
	})
	if err != nil || saved != 1 {
		t.Fatalf("خطا در ذخیره سری زمانی Trends: saved=%d err=%v", saved, err)
	}

	list, err := repo.ListTrendsHistory(ctx, nil, nil, 10)
	if err != nil || len(list) != 1 || len(list[0].Points) != 3 {
		t.Fatalf("خطا در خواندن تاریخچه Trends: %+v err=%v", list, err)
	}
	if list[0].ComparisonGroupID != "grp-2026-11-batch1" || list[0].Points[1].Value != nil {
		t.Errorf("شناسه گروه نرمال‌سازی یا مقدار null ماه خالی حفظ نشده است: %+v", list[0])
	}
}