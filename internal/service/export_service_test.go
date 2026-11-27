package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/repository/sqlite"
)

func setupFilterAndExportTest(t *testing.T) (*sqlite.Database, *sqlite.ProductRepository, *ExportService) {
	t.Helper()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "export_test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	repo := sqlite.NewProductRepository(db)
	exportSvc := NewExportService(repo, filepath.Join(tempDir, "exports"))
	return db, repo, exportSvc
}

// TestExportService_Scenario3_Exact200FilteredProducts سناریوی سوم معیار پذیرش پروژه را تست می‌کند:
// فیلتر کردن دقیق ۲۰۰ محصول از میان ۲۶۰ محصول با ترکیب چندین شرط و اطمینان از عدم ورود حتی ۱ محصول اضافه به Excel و CSV.
func TestExportService_Scenario3_Exact200FilteredProducts(t *testing.T) {
	ctx := context.Background()
	db, repo, exportSvc := setupFilterAndExportTest(t)

	// ایجاد ۲۶۰ محصول (۲۰۰ محصول واجد تمام شروط فیلتر ترکیبی + ۶۰ محصول نامنطبق)
	rows := make([]product.ImportRowInput, 0, 260)
	for i := 1; i <= 260; i++ {
		brand := "Omron"
		if i > 240 {
			brand = "Beurer"
		}
		price := int64(2000000 + i*1000)
		var sellPrice *int64 = &price
		if i == 1 {
			// محصول شماره ۱ بدون قیمت (برای تست خالی ماندن سلول NULL نه 0)
			sellPrice = nil
		}
		rows = append(rows, product.ImportRowInput{
			Name:         fmt.Sprintf("محصول تست فیلتر شماره %d", i),
			Brand:        brand,
			CategoryName: "تجهیزات تشخیصی",
			SellPrice:    sellPrice,
			StockStatus:  "in_stock",
			SourceSite:   "medtest.ir",
		})
	}

	importRes, err := repo.ImportBatch(ctx, rows)
	if err != nil || importRes.ImportedCount != 260 {
		t.Fatalf("خطا در درج ۲۶۰ محصول تست: res=%+v err=%v", importRes, err)
	}

	// ثبت امتیازها و متریک‌های واقعی تست:
	// محصولات ۱..۲۰۰ => volume=1500 (>1000), yoy=25% (>20%), demand=78 (>70), competition='low', trend='rising'
	// محصولات ۲۰۱..۲۲۰ => volume=500 (رد شدن شرط حجم)
	// محصولات ۲۲۱..۲۴۰ => yoy=10% (رد شدن شرط رشد سالانه)
	// محصولات ۲۴۱..۲۶۰ => demand=60 و competition='high' (رد شدن شرط امتیاز و رقابت)
	tx, err := db.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("خطا در شروع تراکنش تست: %v", err)
	}
	for i := 1; i <= 260; i++ {
		vol := 1500
		yoy := 25.0
		demand := 78.0
		comp := "low"
		trend := "rising"

		if i > 200 && i <= 220 {
			vol = 500
		} else if i > 220 && i <= 240 {
			yoy = 10.0
		} else if i > 240 {
			demand = 60.0
			comp = "high"
			trend = "falling"
		}

		if _, err := tx.Exec(`
			INSERT INTO product_scores_history (
				product_id, scoring_version_id, demand_score, business_opportunity_score,
				data_confidence_score, avg_monthly_searches, qoq_growth_pct, yoy_growth_pct, trend_direction
			) VALUES (?, 1, ?, NULL, 85.0, ?, 12.5, ?, ?)
		`, i, demand, vol, yoy, trend); err != nil {
			_ = tx.Rollback()
			t.Fatalf("خطا در درج امتیاز تست: %v", err)
		}

		kwTerm := fmt.Sprintf("کلیدواژه %d", i)
		kwRes, err := tx.Exec("INSERT INTO keywords (term, normalized_term, language) VALUES (?, ?, 'fa')", kwTerm, kwTerm)
		if err != nil {
			_ = tx.Rollback()
			t.Fatalf("خطا در درج کلیدواژه تست: %v", err)
		}
		kwID, _ := kwRes.LastInsertId()

		if _, err := tx.Exec("INSERT INTO product_keywords (product_id, keyword_id, relevance_score) VALUES (?, ?, 0.9)", i, kwID); err != nil {
			_ = tx.Rollback()
			t.Fatalf("خطا در پیوند کلیدواژه: %v", err)
		}

		if _, err := tx.Exec(`
			INSERT INTO keyword_metrics_history (
				keyword_id, provider_name, data_nature, data_status, competition
			) VALUES (?, 'test_provider', 'source_estimated', 'data_available', ?)
		`, kwID, comp); err != nil {
			_ = tx.Rollback()
			t.Fatalf("خطا در درج متریک کلیدواژه: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("خطا در Commit داده‌های تست: %v", err)
	}

	minVol := int64(1001)
	minYoY := 20.1
	minDemand := 70.1
	filterQuery := product.ProductListQuery{
		MinSearchVolume: &minVol,
		MinYoYGrowth:    &minYoY,
		MinDemandScore:  &minDemand,
		Competition:     "low",
		SortBy:          "id",
		SortDir:         "asc",
		Page:            1,
		PageSize:        50,
	}

	// ۱. بررسی دقیق تعداد لیست فیلترشده
	listRes, err := repo.List(ctx, filterQuery)
	if err != nil {
		t.Fatalf("خطا در List فیلترشده: %v", err)
	}
	if listRes.Total != 200 {
		t.Fatalf("انتظار دقیق ۲۰۰ محصول فیلترشده بود ولی %d یافت شد", listRes.Total)
	}

	selectedCols := []string{"id", "name", "brand", "sell_price", "demand_score", "business_opportunity_score", "avg_monthly_searches", "yoy_growth_pct", "competition"}

	// ۲. خروجی Excel و خواندن مجدد آن برای راستی‌آزمایی
	xlsxPath := filepath.Join(t.TempDir(), "filtered_200.xlsx")
	xlsxRes, err := exportSvc.ExportProducts(ctx, ExportRequest{
		Format:     "xlsx",
		Mode:       "combined",
		Columns:    selectedCols,
		Query:      filterQuery,
		OutputPath: xlsxPath,
	})
	if err != nil {
		t.Fatalf("خطا در Export Excel: %v", err)
	}
	if xlsxRes.ExportedRows != 200 || xlsxRes.ColumnCount != len(selectedCols) {
		t.Fatalf("نتیجه Export Excel نادرست است: %+v", xlsxRes)
	}

	xf, err := excelize.OpenFile(xlsxPath)
	if err != nil {
		t.Fatalf("خطا در باز کردن فایل Excel خروجی: %v", err)
	}
	defer xf.Close()

	excelRows, err := xf.GetRows(xlsxRes.Sheets[0])
	if err != nil {
		t.Fatalf("خطا در خواندن ردیف‌های Excel خروجی: %v", err)
	}
	if len(excelRows) != 201 {
		t.Fatalf("فایل Excel باید ۱ سرستون + ۲۰۰ ردیف داده (۲۰۱) داشته باشد ولی %d دارد", len(excelRows))
	}
	// ردیف اول داده (محصول #1) باید قیمت فروش خالی و Business Opportunity خالی داشته باشد (هرگز 0 نباشد)
	if excelRows[1][0] != "1" || excelRows[1][3] != "" || excelRows[1][5] != "" {
		t.Errorf("مقادیر NULL در Excel باید خالی باشند نه صفر: %#v", excelRows[1])
	}
	// ردیف آخر باید دقیقاً محصول #200 باشد
	if excelRows[200][0] != "200" {
		t.Errorf("آخرین ردیف باید محصول 200 باشد ولی %q شد", excelRows[200][0])
	}

	// ۳. خروجی Excel با دو شیت مجزا (اطلاعات پایه و اطلاعات تحلیلی)
	sepPath := filepath.Join(t.TempDir(), "separate_sheets.xlsx")
	sepRes, err := exportSvc.ExportProducts(ctx, ExportRequest{
		Format:     "xlsx",
		Mode:       "separate_sheets",
		Columns:    selectedCols,
		Query:      filterQuery,
		OutputPath: sepPath,
	})
	if err != nil {
		t.Fatalf("خطا در Export دو شیت مجزا: %v", err)
	}
	if len(sepRes.Sheets) != 2 {
		t.Fatalf("انتظار ۲ شیت مجزا بود ولی %v ایجاد شد", sepRes.Sheets)
	}

	// ۴. خروجی CSV و بررسی UTF-8 BOM + تعداد دقیق ۲۰۰ ردیف
	csvPath := filepath.Join(t.TempDir(), "filtered_200.csv")
	csvRes, err := exportSvc.ExportProducts(ctx, ExportRequest{
		Format:     "csv",
		Mode:       "combined",
		Columns:    selectedCols,
		Query:      filterQuery,
		OutputPath: csvPath,
	})
	if err != nil {
		t.Fatalf("خطا در Export CSV: %v", err)
	}
	if csvRes.ExportedRows != 200 {
		t.Fatalf("انتظار ۲۰۰ ردیف در CSV بود ولی %d شد", csvRes.ExportedRows)
	}

	rawCSV, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("خطا در خواندن فایل CSV خروجی: %v", err)
	}
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Error("فایل CSV فارسی باید دارای UTF-8 BOM باشد")
	}

	csvReader := csv.NewReader(bytes.NewReader(rawCSV[3:]))
	csvRecords, err := csvReader.ReadAll()
	if err != nil {
		t.Fatalf("خطا در پارس CSV خروجی: %v", err)
	}
	if len(csvRecords) != 201 {
		t.Fatalf("فایل CSV باید ۲۰۱ ردیف (۱ هدر + ۲۰۰ محصول) داشته باشد ولی %d دارد", len(csvRecords))
	}
	if csvRecords[1][3] != "" || csvRecords[1][5] != "" {
		t.Errorf("فیلدهای NULL در CSV باید خالی باشند نه صفر: %#v", csvRecords[1])
	}
}

func TestProductRepository_SQLInjectionProtectionInFiltersAndSort(t *testing.T) {
	ctx := context.Background()
	_, repo, _ := setupFilterAndExportTest(t)

	_, err := repo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "دستگاه ساکشن جراحی", Brand: "Yuwell"},
	})
	if err != nil {
		t.Fatalf("خطا در درج محصول تست: %v", err)
	}

	res, err := repo.List(ctx, product.ProductListQuery{
		Search:  "' OR 1=1; DROP TABLE products; --",
		Brand:   "'; DELETE FROM products; --",
		SortBy:  "id; DROP TABLE products; --",
		SortDir: "DESC; DROP TABLE products;",
		Page:    1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("فیلتر دارای ورودی مخرب نباید باعث خطای SQL شود: %v", err)
	}
	if res.Total != 0 {
		t.Errorf("جستجوی مخرب نباید نتیجه‌ای برگرداند: total=%d", res.Total)
	}

	active, err := repo.CountActive(ctx)
	if err != nil || active != 1 {
		t.Fatalf("جدول products باید کاملاً سالم بماند: active=%d err=%v", active, err)
	}
}