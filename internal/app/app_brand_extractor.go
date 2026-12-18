package app

import (
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/service"
)

func (a *App) GetAIBrandExtractorState() (product.BrandScanStats, error) {
	return a.aiBrandExtractorSvc.GetState(a.runtimeCtx())
}

func (a *App) GetManualBrandBatch(req service.ManualBrandBatchRequest) (service.ManualBrandBatchResult, error) {
	return a.aiBrandExtractorSvc.BuildManualBatch(a.runtimeCtx(), req)
}

func (a *App) ImportManualBrandResponse(req service.ManualBrandImportRequest) (service.BrandScanResult, error) {
	return a.aiBrandExtractorSvc.ImportManualResponse(a.runtimeCtx(), req)
}

func (a *App) RunAPIBrandScan(req service.APIBrandScanRequest) (service.BrandScanResult, error) {
	return a.aiBrandExtractorSvc.RunAPIScan(a.runtimeCtx(), req)
}

func (a *App) GetAPIBrandScanProgress() service.APIBrandScanProgress {
	return a.aiBrandExtractorSvc.GetAPIScanProgress()
}

func (a *App) CancelAPIBrandScan() bool {
	return a.aiBrandExtractorSvc.CancelAPIScan()
}
