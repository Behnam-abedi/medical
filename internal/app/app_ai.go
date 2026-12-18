package app

import (
	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
)

// SetAIClient امکان تزریق کلاینت تست (httptest) را در تست‌های یکپارچه فراهم می‌کند.
func (a *App) SetAIClient(c *aiclient.Client) {
	if a.aiService != nil {
		a.aiService.SetClient(c)
	}
}

func (a *App) GetAISettings() (domainai.Settings, error) {
	return a.aiService.GetSettings(a.runtimeCtx())
}

func (a *App) SaveAISettings(cfg domainai.Settings) (domainai.Settings, error) {
	return a.aiService.SaveSettings(a.runtimeCtx(), cfg)
}

func (a *App) GetAIModelPresets() []aiclient.ModelPricingPreset {
	return a.aiService.GetModelPresets()
}

func (a *App) GetAIUsageSummary() (domainai.UsageSummary, error) {
	return a.aiService.GetUsageSummary(a.runtimeCtx())
}

func (a *App) EstimateAICost(productIDs []int64) (domainai.CostEstimate, error) {
	return a.aiService.EstimateCost(a.runtimeCtx(), productIDs)
}

func (a *App) AnalyzeProductWithAI(productID int64) (domainai.AnalysisRecord, error) {
	return a.aiService.AnalyzeProduct(a.runtimeCtx(), productID)
}

func (a *App) AnalyzeProductsBatchWithAI(req domainai.BatchAnalysisRequest) (domainai.BatchAnalysisResult, error) {
	return a.aiService.AnalyzeProductsBatch(a.runtimeCtx(), req)
}

func (a *App) StartBatchAIAnalysis(req domainai.StartBatchAnalysisRequest) (domainai.BatchAnalysisProgress, error) {
	return a.aiService.StartBatchAnalysis(a.runtimeCtx(), req)
}

func (a *App) GetBatchAIAnalysisProgress() domainai.BatchAnalysisProgress {
	return a.aiService.GetBatchAnalysisProgress()
}

func (a *App) CancelBatchAIAnalysis() bool {
	return a.aiService.CancelBatchAnalysis()
}

func (a *App) GetLatestAIAnalysis(productID int64) (*domainai.AnalysisRecord, error) {
	return a.aiService.GetLatestAnalysis(a.runtimeCtx(), productID)
}

func (a *App) ListProductAIAnalyses(productID int64, limit int) ([]domainai.AnalysisRecord, error) {
	return a.aiService.ListProductAnalyses(a.runtimeCtx(), productID, limit)
}

func (a *App) ListRecentAIAnalyses(limit int) ([]domainai.AnalysisRecord, error) {
	return a.aiService.ListRecentAnalyses(a.runtimeCtx(), limit)
}