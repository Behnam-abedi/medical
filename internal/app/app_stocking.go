package app

import (
	"fmt"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/domain/stocking"
)

func (a *App) ListStockingItems(query stocking.ListQuery) (stocking.ListResult, error) {
	return a.stockingService.List(a.runtimeCtx(), query)
}

func (a *App) ListStockingProductIDs() ([]int64, error) {
	return a.stockingService.ListProductIDs(a.runtimeCtx())
}

func (a *App) AddProductsToStockingList(req stocking.AddProductsRequest) (stocking.AddProductsResult, error) {
	return a.stockingService.AddProducts(a.runtimeCtx(), req)
}

func (a *App) UpdateStockingItem(req stocking.UpdateItemRequest) (stocking.StockingItem, error) {
	return a.stockingService.UpdateItem(a.runtimeCtx(), req)
}

func (a *App) RemoveProductsFromStockingList(productIDs []int64) (int64, error) {
	return a.stockingService.RemoveProducts(a.runtimeCtx(), productIDs)
}

func (a *App) ClearStockingList() (int64, error) {
	return a.stockingService.ClearAll(a.runtimeCtx())
}

func (a *App) SelectStockingExportPath(format string) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}

	ext := strings.ToLower(strings.TrimSpace(format))
	if ext != "pdf" {
		ext = "html"
	}

	ts := time.Now().Format("20060102_150405")
	defaultFile := fmt.Sprintf("medmarket_stocking_list_%s.%s", ts, ext)

	title := "ذخیره خروجی HTML لیست موجودکردن در سایت"
	filter := wailsruntime.FileFilter{DisplayName: "فایل گزارش HTML (*.html)", Pattern: "*.html"}
	if ext == "pdf" {
		title = "ذخیره خروجی PDF لیست موجودکردن در سایت"
		filter = wailsruntime.FileFilter{DisplayName: "فایل سند PDF (*.pdf)", Pattern: "*.pdf"}
	}

	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            title,
		DefaultDirectory: a.paths.ExportsDir,
		DefaultFilename:  defaultFile,
		Filters:          []wailsruntime.FileFilter{filter},
	})
}

func (a *App) ExportStockingList(req stocking.ExportRequest) (stocking.ExportResult, error) {
	return a.stockingService.Export(a.runtimeCtx(), req)
}
