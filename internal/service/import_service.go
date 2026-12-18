package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/utils/textutil"
)

// ColumnMapping شماره ستون (بر پایه ۰) برای هر فیلد محصول را نگهداری می‌کند. مقدار -1 یعنی نگاشت نشده.
type ColumnMapping struct {
	Name            int `json:"name"`
	Brand           int `json:"brand"`
	Category        int `json:"category"`
	Description     int `json:"description"`
	BuyPrice        int `json:"buyPrice"`
	SellPrice       int `json:"sellPrice"`
	StockStatus     int `json:"stockStatus"`
	SourceSite      int `json:"sourceSite"`
	SourceURL       int `json:"sourceUrl"`
	ExternalCode    int `json:"externalCode"`
	SourceProductID int `json:"sourceProductId"`
	RawKeywords     int `json:"rawKeywords"`
}

// DefaultUnmappedColumns نگاشت اولیه خالی (-1 برای همه ستون‌ها) را برمی‌گرداند.
func DefaultUnmappedColumns() ColumnMapping {
	return ColumnMapping{
		Name:            -1,
		Brand:           -1,
		Category:        -1,
		Description:     -1,
		BuyPrice:        -1,
		SellPrice:       -1,
		StockStatus:     -1,
		SourceSite:      -1,
		SourceURL:       -1,
		ExternalCode:    -1,
		SourceProductID: -1,
		RawKeywords:     -1,
	}
}

// FileInspectResult خروجی بررسی ساختار فایل پیش از ورود قطعی داده‌ها.
type FileInspectResult struct {
	FilePath         string        `json:"filePath"`
	FileName         string        `json:"fileName"`
	FileType         string        `json:"fileType"`
	Sheets           []string      `json:"sheets"`
	SelectedSheet    string        `json:"selectedSheet"`
	Headers          []string      `json:"headers"`
	SampleRows       [][]string    `json:"sampleRows"`
	EstimatedRows    int           `json:"estimatedRows"`
	SuggestedMapping ColumnMapping `json:"suggestedMapping"`
}

// ImportRequest پارامترهای نهایی تأییدشده توسط کاربر برای شروع ورود فایل.
type ImportRequest struct {
	FilePath          string        `json:"filePath"`
	SheetName         string        `json:"sheetName"`
	Mapping           ColumnMapping `json:"mapping"`
	DefaultSourceSite string        `json:"defaultSourceSite"`
}

// ImportService موتور بررسی و ورود فایل‌های Excel و CSV است.
type ImportService struct {
	repo product.Repository
}

// NewImportService نمونه جدید موتور ایمپورت می‌سازد.
func NewImportService(repo product.Repository) *ImportService {
	return &ImportService{repo: repo}
}

// InspectFile ساختار ستون‌ها، شیت‌ها، ردیف‌های نمونه و نگاشت پیشنهادی فایل را استخراج می‌کند.
func (s *ImportService) InspectFile(filePath string, sheetName string) (FileInspectResult, error) {
	cleanPath, fileType, err := validateImportFilePath(filePath)
	if err != nil {
		return FileInspectResult{}, err
	}

	res := FileInspectResult{
		FilePath:   cleanPath,
		FileName:   filepath.Base(cleanPath),
		FileType:   fileType,
		Sheets:     make([]string, 0),
		Headers:    make([]string, 0),
		SampleRows: make([][]string, 0),
	}

	const maxSampleRows = 8

	switch fileType {
	case "xlsx":
		f, err := excelize.OpenFile(cleanPath)
		if err != nil {
			return res, fmt.Errorf("خطا در باز کردن فایل Excel: %w", err)
		}
		defer f.Close()

		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return res, fmt.Errorf("فایل Excel هیچ شیت معتبری ندارد")
		}
		res.Sheets = sheets

		selected := strings.TrimSpace(sheetName)
		if selected == "" || !containsString(sheets, selected) {
			selected = sheets[0]
		}
		res.SelectedSheet = selected

		rowsIter, err := f.Rows(selected)
		if err != nil {
			return res, fmt.Errorf("خطا در خواندن شیت %q: %w", selected, err)
		}
		defer rowsIter.Close()

		rowIndex := 0
		for rowsIter.Next() {
			cols, colErr := rowsIter.Columns()
			if colErr != nil {
				return res, fmt.Errorf("خطا در خواندن ردیف %d فایل Excel: %w", rowIndex+1, colErr)
			}
			if rowIndex == 0 {
				res.Headers = sanitizeHeaders(cols)
			} else {
				res.EstimatedRows++
				if len(res.SampleRows) < maxSampleRows {
					res.SampleRows = append(res.SampleRows, padRow(cols, len(res.Headers)))
				}
			}
			rowIndex++
		}

	case "csv":
		reader, closer, err := openCSVReader(cleanPath)
		if err != nil {
			return res, err
		}
		defer closer.Close()

		rowIndex := 0
		for {
			record, readErr := reader.Read()
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return res, fmt.Errorf("خطا در خواندن ردیف %d فایل CSV: %w", rowIndex+1, readErr)
			}
			if rowIndex == 0 {
				res.Headers = sanitizeHeaders(record)
			} else {
				res.EstimatedRows++
				if len(res.SampleRows) < maxSampleRows {
					res.SampleRows = append(res.SampleRows, padRow(record, len(res.Headers)))
				}
			}
			rowIndex++
		}
	}

	if len(res.Headers) == 0 {
		return res, fmt.Errorf("فایل انتخاب‌شده فاقد ردیف سرستون (Header) معتبر است")
	}

	res.SuggestedMapping = SuggestColumnMapping(res.Headers)
	return res, nil
}

// ImportFile فایل Excel یا CSV را بر اساس نگاشت تأییدشده خوانده و درون دیتابیس ثبت می‌کند.
func (s *ImportService) ImportFile(ctx context.Context, req ImportRequest) (product.ImportBatchResult, error) {
	if req.Mapping.Name < 0 {
		return product.ImportBatchResult{}, fmt.Errorf("ستون «نام محصول» الزامی است و باید پیش از شروع نگاشت شود")
	}

	cleanPath, fileType, err := validateImportFilePath(req.FilePath)
	if err != nil {
		return product.ImportBatchResult{}, err
	}

	rowsInput := make([]product.ImportRowInput, 0, 1024)
	unparsedPriceCount := 0
	warnings := make([]string, 0)

	appendRow := func(cols []string, rowNum int) {
		name := strings.TrimSpace(cellAt(cols, req.Mapping.Name))
		if name == "" {
			rowsInput = append(rowsInput, product.ImportRowInput{Name: ""})
			return
		}

		buyPrice, buyWarn := textutil.ParseOptionalPrice(cellAt(cols, req.Mapping.BuyPrice))
		if buyWarn {
			unparsedPriceCount++
			if len(warnings) < 10 {
				warnings = append(warnings, fmt.Sprintf("ردیف %d: مقدار قیمت خرید قابل تبدیل به عدد نبود و خالی ثبت شد.", rowNum))
			}
		}

		sellPrice, sellWarn := textutil.ParseOptionalPrice(cellAt(cols, req.Mapping.SellPrice))
		if sellWarn {
			unparsedPriceCount++
			if len(warnings) < 10 {
				warnings = append(warnings, fmt.Sprintf("ردیف %d: مقدار قیمت فروش قابل تبدیل به عدد نبود و خالی ثبت شد.", rowNum))
			}
		}

		sourceSite := strings.TrimSpace(cellAt(cols, req.Mapping.SourceSite))
		if sourceSite == "" {
			sourceSite = strings.TrimSpace(req.DefaultSourceSite)
		}

		extCode := strings.TrimSpace(cellAt(cols, req.Mapping.ExternalCode))
		srcProdID := strings.TrimSpace(cellAt(cols, req.Mapping.SourceProductID))
		if srcProdID == "" {
			srcProdID = extCode
		}

		rowsInput = append(rowsInput, product.ImportRowInput{
			ExternalCode:    extCode,
			Name:            name,
			NormalizedName:  textutil.NormalizePersian(name),
			Brand:           strings.TrimSpace(cellAt(cols, req.Mapping.Brand)),
			CategoryName:    strings.TrimSpace(cellAt(cols, req.Mapping.Category)),
			Description:     strings.TrimSpace(cellAt(cols, req.Mapping.Description)),
			BuyPrice:        buyPrice,
			SellPrice:       sellPrice,
			StockStatus:     textutil.NormalizeStockStatus(cellAt(cols, req.Mapping.StockStatus)),
			SourceSite:      sourceSite,
			SourceURL:       strings.TrimSpace(cellAt(cols, req.Mapping.SourceURL)),
			SourceProductID: srcProdID,
			RawKeywords:     strings.TrimSpace(cellAt(cols, req.Mapping.RawKeywords)),
		})
	}

	selectedSheet := strings.TrimSpace(req.SheetName)

	switch fileType {
	case "xlsx":
		f, err := excelize.OpenFile(cleanPath)
		if err != nil {
			return product.ImportBatchResult{}, fmt.Errorf("خطا در باز کردن فایل Excel: %w", err)
		}
		defer f.Close()

		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return product.ImportBatchResult{}, fmt.Errorf("فایل Excel هیچ شیت معتبری ندارد")
		}
		if selectedSheet == "" || !containsString(sheets, selectedSheet) {
			selectedSheet = sheets[0]
		}

		rowsIter, err := f.Rows(selectedSheet)
		if err != nil {
			return product.ImportBatchResult{}, fmt.Errorf("خطا در خواندن شیت %q: %w", selectedSheet, err)
		}
		defer rowsIter.Close()

		rowIndex := 0
		for rowsIter.Next() {
			cols, colErr := rowsIter.Columns()
			if colErr != nil {
				return product.ImportBatchResult{}, fmt.Errorf("خطا در خواندن ردیف %d: %w", rowIndex+1, colErr)
			}
			if rowIndex > 0 {
				appendRow(cols, rowIndex+1)
			}
			rowIndex++
		}

	case "csv":
		selectedSheet = ""
		reader, closer, err := openCSVReader(cleanPath)
		if err != nil {
			return product.ImportBatchResult{}, err
		}
		defer closer.Close()

		rowIndex := 0
		for {
			record, readErr := reader.Read()
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return product.ImportBatchResult{}, fmt.Errorf("خطا در خواندن ردیف %d فایل CSV: %w", rowIndex+1, readErr)
			}
			if rowIndex > 0 {
				appendRow(record, rowIndex+1)
			}
			rowIndex++
		}
	}

	meta := product.ImportBatchMeta{
		FileName:                 filepath.Base(cleanPath),
		SheetName:                selectedSheet,
		DefaultSourceSite:        strings.TrimSpace(req.DefaultSourceSite),
		SkipAutoCreateCategories: true,
	}
	batchResult, err := s.repo.ImportBatchWithMeta(ctx, meta, rowsInput)
	if err != nil {
		return batchResult, err
	}

	batchResult.UnparsedPriceCount = unparsedPriceCount
	batchResult.Warnings = append(batchResult.Warnings, warnings...)
	return batchResult, nil
}

// ListImportBatches فهرست بسته‌های فایل محصولات واردشده را برمی‌گرداند.
func (s *ImportService) ListImportBatches(ctx context.Context, limit int) ([]product.ImportBatchRecord, error) {
	return s.repo.ListImportBatches(ctx, limit)
}

// DeleteImportBatch یک بسته/لیست واردشده را همراه با تمام داده‌های مرتبط به‌صورت اتمیک حذف می‌کند.
func (s *ImportService) DeleteImportBatch(ctx context.Context, batchID int64) (product.DeleteImportBatchResult, error) {
	return s.repo.DeleteImportBatch(ctx, batchID)
}

// SuggestColumnMapping بر اساس نام سرستون‌های فارسی و انگلیسی، نگاشت اولیه را پیشنهاد می‌دهد.
func SuggestColumnMapping(headers []string) ColumnMapping {
	m := DefaultUnmappedColumns()

	for idx, raw := range headers {
		h := textutil.NormalizePersian(raw)
		if h == "" {
			continue
		}

		switch {
		case m.Name == -1 && matchesAny(h, []string{"نام محصول", "عنوان محصول", "نام کالا", "عنوان کالا", "product name", "product_name", "title", "name", "نام", "عنوان"}):
			m.Name = idx
		case m.Brand == -1 && matchesAny(h, []string{"برند", "مارک", "سازنده", "brand", "manufacturer"}):
			m.Brand = idx
		case m.Category == -1 && matchesAny(h, []string{"دسته بندی", "دسته‌بندی", "گروه", "دسته", "category", "cat"}):
			m.Category = idx
		case m.Description == -1 && matchesAny(h, []string{"توضیحات", "شرح", "description", "desc", "details"}):
			m.Description = idx
		case m.BuyPrice == -1 && matchesAny(h, []string{"قیمت خرید", "بهای تمام شده", "buy price", "buy_price", "purchase price", "cost"}):
			m.BuyPrice = idx
		case m.SellPrice == -1 && matchesAny(h, []string{"قیمت فروش", "قیمت", "مبلغ", "sell price", "sell_price", "sale price", "price"}):
			m.SellPrice = idx
		case m.StockStatus == -1 && matchesAny(h, []string{"وضعیت موجودی", "موجودی", "انبار", "stock", "availability", "in_stock"}):
			m.StockStatus = idx
		case m.SourceSite == -1 && matchesAny(h, []string{"نام سایت", "سایت منبع", "سایت", "منبع", "فروشگاه", "source site", "source_site", "website", "domain", "site"}):
			m.SourceSite = idx
		case m.SourceURL == -1 && matchesAny(h, []string{"ادرس محصول", "لینک", "نشانی", "url", "link", "href"}):
			m.SourceURL = idx
		case m.ExternalCode == -1 && matchesAny(h, []string{"شناسه محصول", "کد محصول", "کد کالا", "sku", "code", "product_id", "id", "شناسه"}):
			m.ExternalCode = idx
		case m.RawKeywords == -1 && matchesAny(h, []string{"کلمات کلیدی", "کلیدواژه", "برچسب", "keywords", "tags", "keyword"}):
			m.RawKeywords = idx
		}
	}

	return m
}

func validateImportFilePath(filePath string) (string, string, error) {
	cleaned := strings.TrimSpace(filePath)
	if cleaned == "" {
		return "", "", fmt.Errorf("مسیر فایل ورودی انتخاب نشده است")
	}

	info, err := os.Stat(cleaned)
	if err != nil {
		return "", "", fmt.Errorf("فایل انتخاب‌شده قابل دسترسی نیست: %w", err)
	}
	if info.IsDir() {
		return "", "", fmt.Errorf("مسیر انتخاب‌شده یک پوشه است، نه فایل")
	}

	ext := strings.ToLower(filepath.Ext(cleaned))
	switch ext {
	case ".xlsx":
		return cleaned, "xlsx", nil
	case ".csv":
		return cleaned, "csv", nil
	default:
		return "", "", fmt.Errorf("فرمت %q پشتیبانی نمی‌شود؛ فقط فایل‌های Excel (.xlsx) و CSV (.csv) مجاز هستند", ext)
	}
}

func openCSVReader(filePath string) (*csv.Reader, io.Closer, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("خطا در باز کردن فایل CSV: %w", err)
	}

	br := bufio.NewReader(f)
	// حذف UTF-8 BOM در صورت وجود (رایج در خروجی‌های اکسل فارسی)
	if bom, peekErr := br.Peek(3); peekErr == nil && bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}

	// تشخیص خودکار جداکننده ستون‌ها از خط اول
	firstLine, _ := br.Peek(4096)
	comma := detectCSVDelimiter(string(firstLine))

	reader := csv.NewReader(br)
	reader.Comma = comma
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	return reader, f, nil
}

func detectCSVDelimiter(sample string) rune {
	if nl := strings.IndexAny(sample, "\r\n"); nl >= 0 {
		sample = sample[:nl]
	}
	commas := strings.Count(sample, ",")
	semis := strings.Count(sample, ";")
	tabs := strings.Count(sample, "\t")

	if tabs > commas && tabs > semis {
		return '\t'
	}
	if semis > commas {
		return ';'
	}
	return ','
}

func sanitizeHeaders(raw []string) []string {
	out := make([]string, len(raw))
	for i, h := range raw {
		trimmed := strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))
		if trimmed == "" {
			trimmed = fmt.Sprintf("ستون %d", i+1)
		}
		out[i] = trimmed
	}
	return out
}

func padRow(cols []string, width int) []string {
	out := make([]string, width)
	for i := 0; i < width && i < len(cols); i++ {
		out[i] = strings.TrimSpace(cols[i])
	}
	return out
}

func cellAt(cols []string, idx int) string {
	if idx < 0 || idx >= len(cols) {
		return ""
	}
	return cols[idx]
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func matchesAny(normalizedHeader string, candidates []string) bool {
	for _, c := range candidates {
		normCand := textutil.NormalizePersian(c)
		if normalizedHeader == normCand || strings.Contains(normalizedHeader, normCand) {
			return true
		}
	}
	return false
}