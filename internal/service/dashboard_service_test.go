package service

import (
	"context"
	"path/filepath"
	"testing"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func TestDashboardService_GetOverviewReflectsRealDatabaseState(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "dashboard_test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	defer db.Close()

	prodRepo := sqlite.NewProductRepository(db)
	jobRepo := sqlite.NewJobRepository(db)
	errRepo := sqlite.NewErrorRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	dashSvc := NewDashboardService(db, jobRepo, errRepo, logRepo)

	// ۱. حالت خالی: هیچ عدد ساختگی نباید برگردد
	emptyOv, err := dashSvc.GetOverview(ctx)
	if err != nil {
		t.Fatalf("خطا در GetOverview حالت خالی: %v", err)
	}
	if emptyOv.TotalProducts != 0 || emptyOv.HasAnalyticsData {
		t.Fatalf("دیتابیس خالی باید TotalProducts=0 و HasAnalyticsData=false باشد: %+v", emptyOv)
	}

	// ۲. ورود ۳ محصول با وضعیت‌های مختلف
	_, err = prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "فشارسنج بازویی امرن", Brand: "Omron", CategoryName: "تجهیزات خانگی"},
		{Name: "پالس اکسیمتر بیورر", Brand: "Beurer", CategoryName: "تجهیزات خانگی"},
		{Name: "تب‌سنج دیجیتال", Brand: "Omron"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصولات تست: %v", err)
	}

	_, _ = db.DB().ExecContext(ctx, "UPDATE products SET processing_status = 'completed' WHERE id = 1;")
	_, _ = db.DB().ExecContext(ctx, "UPDATE products SET processing_status = 'failed' WHERE id = 2;")
	_, _ = db.DB().ExecContext(ctx, `
		INSERT INTO product_scores_history (product_id, scoring_version_id, demand_score, data_confidence_score, trend_direction)
		VALUES (1, 1, 84.5, 88.0, 'rising');
	`)

	ov, err := dashSvc.GetOverview(ctx)
	if err != nil {
		t.Fatalf("خطا در GetOverview پس از درج داده: %v", err)
	}
	if ov.TotalProducts != 3 || ov.ProcessedProducts != 1 || ov.UnprocessedProducts != 1 || ov.ErrorProducts != 1 {
		t.Errorf("آمار وضعیت محصولات نادرست است: %+v", ov)
	}
	if ov.UncategorizedProducts != 1 || ov.TotalCategories != 1 {
		t.Errorf("آمار دسته‌بندی نادرست است: uncat=%d cats=%d", ov.UncategorizedProducts, ov.TotalCategories)
	}
	if !ov.HasAnalyticsData || ov.RisingProducts != 1 || ov.IncompleteDataProducts != 2 {
		t.Errorf("آمار تحلیلی و داده ناقص نادرست است: %+v", ov)
	}
	if len(ov.TopBrands) == 0 || ov.TopBrands[0].Name != "Omron" || ov.TopBrands[0].Count != 2 {
		t.Errorf("برترین برند باید Omron با ۲ محصول باشد: %+v", ov.TopBrands)
	}
}