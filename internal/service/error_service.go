package service

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/logger"
)

// ErrorExportRequest درخواست خروجی گرفتن از محصولات ناموفق در مرکز خطاها.
type ErrorExportRequest struct {
	Format     string         `json:"format"` // "xlsx" | "csv"
	Query      ops.ErrorQuery `json:"query"`
	OutputPath string         `json:"outputPath"`
}

// ErrorExportResult گزارش نهایی فایل خروجی خطاها.
type ErrorExportResult struct {
	FilePath     string `json:"filePath"`
	Format       string `json:"format"`
	ExportedRows int    `json:"exportedRows"`
	DurationMs   int64  `json:"durationMs"`
}

// ErrorService سرویس مدیریت مرکز خطاها (Failed Products & Error Center) است.
type ErrorService struct {
	repo       ops.ErrorRepository
	log        *logger.Logger
	exportsDir string
}

// NewErrorService نمونه جدید سرویس مرکز خطاها را می‌سازد.
func NewErrorService(repo ops.ErrorRepository, log *logger.Logger, exportsDir string) *ErrorService {
	return &ErrorService{
		repo:       repo,
		log:        log,
		exportsDir: exportsDir,
	}
}

// RecordError خطای واقعی را پالایش (Redact) کرده و در مرکز خطاها ثبت می‌کند.
// قانون پروژه: وضعیت No Data هرگز به‌عنوان Failed ثبت نمی‌شود.
func (s *ErrorService) RecordError(ctx context.Context, input ops.RecordErrorInput) (ops.ErrorRecord, error) {
	if string(input.ErrorCategory) == "no_data" {
		if s.log != nil {
			s.log.Log(ctx, logger.Entry{
				Level:         common.LogLevelInfo,
				ProductID:     input.ProductID,
				ProductName:   input.ProductName,
				Module:        "error_center",
				RequestType:   input.Stage,
				RequestStatus: "no_data",
				Message:       "وضعیت No Data دریافت شد و مطابق قانون پروژه به‌عنوان خطای Failed ثبت نگردید.",
			})
		}
		return ops.ErrorRecord{}, fmt.Errorf("وضعیت No Data خطا محسوب نمی‌شود و در مرکز خطاها ثبت نمی‌گردد")
	}

	input.ErrorMessage = logger.RedactText(input.ErrorMessage)
	input.TechnicalDetails = logger.RedactText(input.TechnicalDetails)

	rec, err := s.repo.Record(ctx, input)
	if err != nil {
		return ops.ErrorRecord{}, err
	}

	if s.log != nil {
		s.log.Log(ctx, logger.Entry{
			Level:         common.LogLevelError,
			OperationID:   fmt.Sprintf("err-%d", rec.ID),
			ProductID:     rec.ProductID,
			ProductName:   rec.ProductName,
			Module:        "error_center",
			RequestType:   rec.Stage,
			RequestStatus: "failed",
			RetryCount:    rec.RetryCount,
			ErrorCode:     rec.ErrorCode,
			Message:       rec.ErrorMessage,
			Details: map[string]any{
				"errorId":       rec.ID,
				"errorCategory": rec.ErrorCategory,
				"stage":         rec.Stage,
				"technical":     rec.TechnicalDetails,
			},
		})
	}

	return rec, nil
}

// List لیست فیلترشده خطاها را برمی‌گرداند.
func (s *ErrorService) List(ctx context.Context, query ops.ErrorQuery) (ops.ErrorListResult, error) {
	return s.repo.List(ctx, query)
}

// Summary آمار خلاصه مرکز خطاها را برمی‌گرداند.
func (s *ErrorService) Summary(ctx context.Context) (ops.ErrorSummary, error) {
	return s.repo.Summary(ctx)
}

// RetryItems یک یا چند خطای انتخاب‌شده را برای تلاش مجدد زمان‌بندی می‌کند.
func (s *ErrorService) RetryItems(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	res, err := s.repo.ScheduleRetry(ctx, errorIDs, false)
	if err != nil {
		return res, err
	}
	if s.log != nil {
		s.log.Info(ctx, "error_center", res.Message, map[string]any{
			"action":           "retry_selected",
			"errorIdsCount":    len(errorIDs),
			"affectedErrors":   res.AffectedErrors,
			"affectedProducts": res.AffectedProducts,
		})
	}
	return res, nil
}

// RetryAllOpen تمام خطاهای باز را برای تلاش مجدد زمان‌بندی می‌کند.
func (s *ErrorService) RetryAllOpen(ctx context.Context) (ops.ErrorActionResult, error) {
	res, err := s.repo.ScheduleRetry(ctx, nil, true)
	if err != nil {
		return res, err
	}
	if s.log != nil {
		s.log.Info(ctx, "error_center", res.Message, map[string]any{
			"action":           "retry_all_open",
			"affectedErrors":   res.AffectedErrors,
			"affectedProducts": res.AffectedProducts,
		})
	}
	return res, nil
}

// RemoveFromQueue محصولات ناموفق انتخاب‌شده را بدون حذف از بانک اصلی، از صف پردازش خارج می‌کند.
func (s *ErrorService) RemoveFromQueue(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	res, err := s.repo.RemoveFromQueue(ctx, errorIDs)
	if err != nil {
		return res, err
	}
	if s.log != nil {
		s.log.Warn(ctx, "error_center", res.Message, map[string]any{
			"action":           "remove_from_queue",
			"affectedErrors":   res.AffectedErrors,
			"affectedProducts": res.AffectedProducts,
		})
	}
	return res, nil
}

// Resolve خطاهای انتخاب‌شده را برطرف‌شده علامت می‌زند.
func (s *ErrorService) Resolve(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	res, err := s.repo.Resolve(ctx, errorIDs)
	if err != nil {
		return res, err
	}
	if s.log != nil {
		s.log.Info(ctx, "error_center", res.Message, map[string]any{
			"action":         "resolve",
			"affectedErrors": res.AffectedErrors,
		})
	}
	return res, nil
}

// DeleteErrors خطاهای انتخاب‌شده را به‌طور کامل از لیست پاک کرده و تلاش مجدد آن‌ها را متوقف می‌کند.
func (s *ErrorService) DeleteErrors(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	res, err := s.repo.DeleteErrors(ctx, errorIDs)
	if err != nil {
		return res, err
	}
	if s.log != nil {
		s.log.Warn(ctx, "error_center", res.Message, map[string]any{
			"action":           "delete_errors",
			"errorIdsCount":    len(errorIDs),
			"affectedErrors":   res.AffectedErrors,
			"affectedProducts": res.AffectedProducts,
		})
	}
	return res, nil
}

// ClearAll کل لیست مرکز خطاها را خالی کرده و محصولات مرتبط را از صف تلاش مجدد خارج می‌کند.
func (s *ErrorService) ClearAll(ctx context.Context) (ops.ErrorActionResult, error) {
	res, err := s.repo.ClearAll(ctx)
	if err != nil {
		return res, err
	}
	if s.log != nil {
		s.log.Warn(ctx, "error_center", res.Message, map[string]any{
			"action":           "clear_all_errors",
			"affectedErrors":   res.AffectedErrors,
			"affectedProducts": res.AffectedProducts,
		})
	}
	return res, nil
}

// ExportErrors فهرست خطاهای فیلترشده را در قالب Excel (`.xlsx`) یا CSV (`.csv`) ذخیره می‌کند.
func (s *ErrorService) ExportErrors(ctx context.Context, req ErrorExportRequest) (ErrorExportResult, error) {
	started := time.Now()
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "xlsx" && format != "csv" {
		return ErrorExportResult{}, fmt.Errorf("فرمت خروجی %q پشتیبانی نمی‌شود (فقط xlsx و csv)", req.Format)
	}

	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		outPath = filepath.Join(s.exportsDir, fmt.Sprintf("medmarket_errors_%s.%s", ts, format))
	}
	if !strings.HasSuffix(strings.ToLower(outPath), "."+format) {
		outPath += "." + format
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o750); err != nil {
		return ErrorExportResult{}, err
	}

	rows, err := s.repo.ListForExport(ctx, req.Query)
	if err != nil {
		return ErrorExportResult{}, err
	}

	switch format {
	case "csv":
		if err := writeErrorsCSV(outPath, rows); err != nil {
			return ErrorExportResult{}, err
		}
	case "xlsx":
		if err := writeErrorsExcel(outPath, rows); err != nil {
			return ErrorExportResult{}, err
		}
	}

	if s.log != nil {
		s.log.Info(ctx, "error_center", "خروجی مرکز خطاها ذخیره شد", map[string]any{
			"filePath":     outPath,
			"format":       format,
			"exportedRows": len(rows),
		})
	}

	return ErrorExportResult{
		FilePath:     outPath,
		Format:       format,
		ExportedRows: len(rows),
		DurationMs:   time.Since(started).Milliseconds(),
	}, nil
}

func translateErrorCategory(cat common.ErrorCategory) string {
	switch cat {
	case common.ErrCategoryNetwork:
		return "خطای شبکه (Network Error)"
	case common.ErrCategoryAPIAuth:
		return "خطای احراز هویت API (Authentication Error)"
	case common.ErrCategoryAPIQuota:
		return "اتمام سهمیه API (Quota Error)"
	case common.ErrCategoryAPIRateLimit:
		return "محدودیت نرخ درخواست (Rate Limit)"
	case common.ErrCategoryInvalidKeyword:
		return "کلمه کلیدی نامعتبر (Invalid Keyword)"
	case common.ErrCategoryDatabase:
		return "خطای دیتابیس (Database Error)"
	case common.ErrCategoryParsing:
		return "خطای تحلیل داده (Parsing Error)"
	case common.ErrCategoryInternalProcessing:
		return "خطای پردازش داخلی (Internal Error)"
	default:
		return string(cat)
	}
}

func translateErrorStatus(status string) string {
	switch status {
	case "open":
		return "باز (ناموفق)"
	case "retrying":
		return "در صف تلاش مجدد"
	case "resolved":
		return "برطرف‌شده"
	case "dismissed":
		return "حذف‌شده از صف"
	default:
		return status
	}
}

func writeErrorsCSV(outPath string, rows []ops.ErrorRecord) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}

	w := csv.NewWriter(f)
	headers := []string{
		"شناسه خطا", "شناسه محصول", "نام محصول", "مرحله شکست",
		"نوع خطا", "کد خطا", "علت خطا", "تعداد تلاش‌ها",
		"وضعیت فعلی", "تاریخ شکست (UTC)", "جزئیات فنی",
	}
	if err := w.Write(headers); err != nil {
		return err
	}

	for _, r := range rows {
		prodIDStr := ""
		if r.ProductID != nil {
			prodIDStr = strconv.FormatInt(*r.ProductID, 10)
		}
		record := []string{
			strconv.FormatInt(r.ID, 10),
			prodIDStr,
			sanitizeFormulaText(r.ProductName),
			sanitizeFormulaText(r.Stage),
			translateErrorCategory(r.ErrorCategory),
			sanitizeFormulaText(r.ErrorCode),
			sanitizeFormulaText(r.ErrorMessage),
			strconv.Itoa(r.RetryCount),
			translateErrorStatus(r.Status),
			r.OccurredAt.UTC().Format(time.RFC3339),
			sanitizeFormulaText(r.TechnicalDetails),
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}

	w.Flush()
	return w.Error()
}

func writeErrorsExcel(outPath string, rows []ops.ErrorRecord) error {
	f := excelize.NewFile()
	defer f.Close()

	const sheetName = "مرکز خطاها"
	idx, err := f.NewSheet(sheetName)
	if err != nil {
		return err
	}
	f.SetActiveSheet(idx)
	_ = f.DeleteSheet("Sheet1")

	rtl := true
	_ = f.SetSheetView(sheetName, 0, &excelize.ViewOptions{RightToLeft: &rtl})

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#BE123C"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	if err != nil {
		return err
	}

	sw, err := f.NewStreamWriter(sheetName)
	if err != nil {
		return err
	}

	headers := []string{
		"شناسه خطا", "شناسه محصول", "نام محصول", "مرحله شکست",
		"نوع خطا", "کد خطا", "علت خطا", "تعداد تلاش‌ها",
		"وضعیت فعلی", "تاریخ شکست (UTC)", "جزئیات فنی",
	}
	headerCells := make([]any, len(headers))
	for i, h := range headers {
		headerCells[i] = excelize.Cell{StyleID: headerStyle, Value: h}
	}
	if err := sw.SetRow("A1", headerCells); err != nil {
		return err
	}

	for i, r := range rows {
		var prodIDVal any
		if r.ProductID != nil {
			prodIDVal = *r.ProductID
		}
		rowCells := []any{
			r.ID,
			prodIDVal,
			sanitizeFormulaText(r.ProductName),
			sanitizeFormulaText(r.Stage),
			translateErrorCategory(r.ErrorCategory),
			sanitizeFormulaText(r.ErrorCode),
			sanitizeFormulaText(r.ErrorMessage),
			r.RetryCount,
			translateErrorStatus(r.Status),
			r.OccurredAt.UTC().Format(time.RFC3339),
			sanitizeFormulaText(r.TechnicalDetails),
		}
		addr, addrErr := excelize.CoordinatesToCellName(1, i+2)
		if addrErr != nil {
			return addrErr
		}
		if err := sw.SetRow(addr, rowCells); err != nil {
			return err
		}
	}

	if err := sw.Flush(); err != nil {
		return err
	}

	return f.SaveAs(outPath)
}