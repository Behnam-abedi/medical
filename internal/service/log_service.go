package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/ops"
)

// LogExportRequest درخواست خروجی گرفتن از لاگ‌های فیلترشده.
type LogExportRequest struct {
	Format     string       `json:"format"` // "csv" | "jsonl"
	Query      ops.LogQuery `json:"query"`
	OutputPath string       `json:"outputPath"`
}

// LogExportResult گزارش نهایی فایل خروجی لاگ‌ها.
type LogExportResult struct {
	FilePath     string `json:"filePath"`
	Format       string `json:"format"`
	ExportedRows int    `json:"exportedRows"`
	DurationMs   int64  `json:"durationMs"`
}

// LogService مدیریت خواندن، فیلتر، سابقه تلاش مجدد و خروجی لاگ‌های ساختاریافته را بر عهده دارد.
type LogService struct {
	repo       ops.LogRepository
	exportsDir string
}

// NewLogService نمونه جدید سرویس لاگ می‌سازد.
func NewLogService(repo ops.LogRepository, exportsDir string) *LogService {
	return &LogService{
		repo:       repo,
		exportsDir: exportsDir,
	}
}

// List لاگ‌ها را با فیلتر و صفحه‌بندی برمی‌گرداند.
func (s *LogService) List(ctx context.Context, query ops.LogQuery) (ops.LogListResult, error) {
	return s.repo.List(ctx, query)
}

// GetFilterOptions گزینه‌های فیلتر لاگ‌ها را برمی‌گرداند.
func (s *LogService) GetFilterOptions(ctx context.Context) (ops.LogFilterOptions, error) {
	return s.repo.GetFilterOptions(ctx)
}

// ListProductRetryHistory تاریخچه لاگ‌ها و تلاش‌های مجدد یک محصول را برمی‌گرداند.
func (s *LogService) ListProductRetryHistory(ctx context.Context, productID int64, limit int) ([]ops.SystemLog, error) {
	return s.repo.ListProductRetryHistory(ctx, productID, limit)
}

// ExportLogs لاگ‌های منطبق با فیلتر فعال را در قالب CSV (UTF-8 BOM) یا JSONL ذخیره می‌کند.
func (s *LogService) ExportLogs(ctx context.Context, req LogExportRequest) (LogExportResult, error) {
	started := time.Now()
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "csv" && format != "jsonl" {
		return LogExportResult{}, fmt.Errorf("فرمت خروجی لاگ %q پشتیبانی نمی‌شود (فقط csv و jsonl)", req.Format)
	}

	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		outPath = filepath.Join(s.exportsDir, fmt.Sprintf("medmarket_logs_%s.%s", ts, format))
	}
	if !strings.HasSuffix(strings.ToLower(outPath), "."+format) {
		outPath += "." + format
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o750); err != nil {
		return LogExportResult{}, err
	}

	rows, err := s.repo.ListForExport(ctx, req.Query)
	if err != nil {
		return LogExportResult{}, err
	}

	switch format {
	case "csv":
		if err := writeLogsCSV(outPath, rows); err != nil {
			return LogExportResult{}, err
		}
	case "jsonl":
		if err := writeLogsJSONL(outPath, rows); err != nil {
			return LogExportResult{}, err
		}
	}

	return LogExportResult{
		FilePath:     outPath,
		Format:       format,
		ExportedRows: len(rows),
		DurationMs:   time.Since(started).Milliseconds(),
	}, nil
}

func writeLogsCSV(outPath string, rows []ops.SystemLog) error {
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
		"شناسه", "تاریخ و ساعت (UTC)", "سطح", "شناسه عملیات", "شناسه محصول",
		"نام محصول", "ماژول", "نام API", "نوع درخواست", "مدت اجرا (ms)",
		"وضعیت", "تعداد تلاش مجدد", "کد خطا", "پیام", "جزئیات فنی",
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
			r.CreatedAt.UTC().Format(time.RFC3339),
			string(r.Level),
			sanitizeFormulaText(r.OperationID),
			prodIDStr,
			sanitizeFormulaText(r.ProductName),
			sanitizeFormulaText(r.Module),
			sanitizeFormulaText(r.APIName),
			sanitizeFormulaText(r.RequestType),
			strconv.FormatInt(r.DurationMs, 10),
			sanitizeFormulaText(r.RequestStatus),
			strconv.Itoa(r.RetryCount),
			sanitizeFormulaText(r.ErrorCode),
			sanitizeFormulaText(r.Message),
			sanitizeFormulaText(r.DetailsJSON),
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}

	w.Flush()
	return w.Error()
}

func writeLogsJSONL(outPath string, rows []ops.SystemLog) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	for _, r := range rows {
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return nil
}