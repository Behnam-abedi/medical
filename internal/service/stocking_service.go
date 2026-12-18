package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/stocking"
	"medmarket-intelligence/internal/logger"
)

// StockingService سرویس مدیریت «لیست محصولات جهت موجود کردن در سایت» و خروجی HTML / PDF آن است.
type StockingService struct {
	repo       stocking.Repository
	exportsDir string
	log        *logger.Logger
}

// NewStockingService نمونه جدید سرویس لیست موجودی را می‌سازد.
func NewStockingService(repo stocking.Repository, exportsDir string, log *logger.Logger) *StockingService {
	return &StockingService{
		repo:       repo,
		exportsDir: exportsDir,
		log:        log,
	}
}

func (s *StockingService) List(ctx context.Context, query stocking.ListQuery) (stocking.ListResult, error) {
	return s.repo.List(ctx, query)
}

func (s *StockingService) ListProductIDs(ctx context.Context) ([]int64, error) {
	return s.repo.ListProductIDs(ctx)
}

func (s *StockingService) AddProducts(ctx context.Context, req stocking.AddProductsRequest) (stocking.AddProductsResult, error) {
	res, err := s.repo.AddProducts(ctx, req.ProductIDs, req.DefaultNote, req.Priority)
	if err == nil && s.log != nil && res.AddedCount > 0 {
		s.log.Info(ctx, "stocking_list", fmt.Sprintf("%d محصول جدید به لیست موجودکردن در سایت اضافه شد (کل لیست: %d).", res.AddedCount, res.TotalInList), map[string]any{
			"addedCount":  res.AddedCount,
			"totalInList": res.TotalInList,
		})
	}
	return res, err
}

func (s *StockingService) UpdateItem(ctx context.Context, req stocking.UpdateItemRequest) (stocking.StockingItem, error) {
	return s.repo.UpdateItem(ctx, req)
}

func (s *StockingService) RemoveProducts(ctx context.Context, productIDs []int64) (int64, error) {
	removed, err := s.repo.RemoveProducts(ctx, productIDs)
	if err == nil && s.log != nil && removed > 0 {
		s.log.Info(ctx, "stocking_list", fmt.Sprintf("%d محصول از لیست موجودکردن در سایت حذف شد.", removed), map[string]any{"removed": removed})
	}
	return removed, err
}

func (s *StockingService) ClearAll(ctx context.Context) (int64, error) {
	removed, err := s.repo.ClearAll(ctx)
	if err == nil && s.log != nil && removed > 0 {
		s.log.Info(ctx, "stocking_list", fmt.Sprintf("لیست موجودکردن در سایت پاک‌سازی شد (%d محصول).", removed), map[string]any{"removed": removed})
	}
	return removed, err
}

func (s *StockingService) Export(ctx context.Context, req stocking.ExportRequest) (stocking.ExportResult, error) {
	listRes, err := s.repo.List(ctx, req.Filter)
	if err != nil {
		return stocking.ExportResult{}, err
	}
	if len(listRes.Items) == 0 {
		return stocking.ExportResult{}, fmt.Errorf("لیست محصولات برای خروجی گرفتن خالی است")
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "pdf" {
		format = "html"
	}

	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		outPath = filepath.Join(s.exportsDir, fmt.Sprintf("medmarket_stocking_list_%s.%s", ts, format))
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "لیست محصولات جهت موجود کردن در سایت"
	}

	calendarMode := NormalizeCalendarMode(req.CalendarMode)
	generatedAt := FormatDateTimeForCalendar(time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), calendarMode)

	var res stocking.ExportResult
	if format == "pdf" {
		res, err = exportStockingListToPDF(ctx, title, generatedAt, listRes, outPath)
	} else {
		res, err = exportStockingListToHTML(title, generatedAt, listRes, outPath)
	}
	if err != nil {
		return stocking.ExportResult{}, err
	}

	if s.log != nil {
		s.log.Info(ctx, "stocking_list", fmt.Sprintf("خروجی %s لیست موجودکردن در سایت با %d محصول ذخیره شد.", strings.ToUpper(res.Format), res.ItemCount), map[string]any{
			"format":   res.Format,
			"filePath": res.FilePath,
			"count":    res.ItemCount,
		})
	}
	return res, nil
}
