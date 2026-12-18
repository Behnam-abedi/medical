package app

import (
	"fmt"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"medmarket-intelligence/internal/service"
)

func (a *App) GetManualRelevanceBatch(req service.ManualRelevanceBatchRequest) (service.ManualRelevanceBatchResult, error) {
	return a.catalogCleanerSvc.BuildManualRelevanceBatch(a.runtimeCtx(), req)
}

func (a *App) SelectPromptSavePath(prefix string, batchNumber int) (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("محیط پنجره Wails هنوز آماده نیست")
	}
	if prefix == "" {
		prefix = "medmarket_ai_prompt"
	}
	ts := time.Now().Format("20060102_150405")
	return wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:            "ذخیره فایل پرامپت و لیست محصولات",
		DefaultDirectory: a.paths.ExportsDir,
		DefaultFilename:  fmt.Sprintf("%s_batch%d_%s.txt", prefix, batchNumber, ts),
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "فایل متنی UTF-8 (*.txt)", Pattern: "*.txt"},
		},
	})
}

func (a *App) SaveManualPromptFile(content string, outputPath string, prefix string, batchNumber int) (string, error) {
	return a.catalogCleanerSvc.SavePromptToFile(content, outputPath, prefix, batchNumber)
}

func (a *App) PreviewManualRelevanceResponse(rawAIResponse string) (service.RelevanceScanResult, error) {
	return a.catalogCleanerSvc.PreviewManualRelevanceResponse(a.runtimeCtx(), rawAIResponse)
}

func (a *App) ImportManualRelevanceResponse(req service.ManualRelevanceImportRequest) (service.RelevanceScanResult, error) {
	return a.catalogCleanerSvc.ImportManualRelevanceResponse(a.runtimeCtx(), req)
}

func (a *App) RunAPIRelevanceScan(req service.APIRelevanceScanRequest) (service.RelevanceScanResult, error) {
	return a.catalogCleanerSvc.RunAPIRelevanceScan(a.runtimeCtx(), req)
}

func (a *App) GetAPIRelevanceScanProgress() service.APIRelevanceScanProgress {
	return a.catalogCleanerSvc.GetAPIScanProgress()
}

func (a *App) CancelAPIRelevanceScan() bool {
	return a.catalogCleanerSvc.CancelAPIScan()
}

func (a *App) DeleteIrrelevantProducts(productIDs []int64) (service.DeleteProductsResult, error) {
	return a.catalogCleanerSvc.DeleteIrrelevantProducts(a.runtimeCtx(), productIDs)
}

func (a *App) KeepIrrelevantProducts(productIDs []int64) (service.KeepProductsResult, error) {
	return a.catalogCleanerSvc.KeepIrrelevantProducts(a.runtimeCtx(), productIDs)
}

func (a *App) GetCatalogCleanerState() (service.CatalogCleanerState, error) {
	return a.catalogCleanerSvc.GetCatalogCleanerState(a.runtimeCtx())
}

func (a *App) RebuildCleanerBatches(batchSize int) (service.ManualRelevanceBatchResult, error) {
	return a.catalogCleanerSvc.RebuildCleanerBatches(a.runtimeCtx(), batchSize)
}