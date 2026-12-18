package app

import (
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/service"
)

func (a *App) GetManualCategorizationBatch(req service.ManualCategorizationBatchRequest) (service.ManualCategorizationBatchResult, error) {
	return a.catalogCategorizerSvc.BuildManualCategorizationBatch(a.runtimeCtx(), req)
}

func (a *App) PreviewManualCategorizationResponse(rawAIResponse string) (service.CategorizationPreviewResult, error) {
	return a.catalogCategorizerSvc.PreviewManualCategorizationResponse(a.runtimeCtx(), rawAIResponse)
}

func (a *App) RunAPICategorization(req service.APICategorizationRequest) (service.CategorizationPreviewResult, error) {
	return a.catalogCategorizerSvc.RunAPICategorization(a.runtimeCtx(), req)
}

func (a *App) StartAPICategorization(req service.APICategorizationRequest) (service.APICategorizationProgress, error) {
	return a.catalogCategorizerSvc.StartAPICategorization(req)
}

func (a *App) GetAPICategorizationProgress() service.APICategorizationProgress {
	return a.catalogCategorizerSvc.GetAPICategorizationProgress()
}

func (a *App) CancelAPICategorization() bool {
	return a.catalogCategorizerSvc.CancelAPICategorization()
}

func (a *App) ApplyCategorization(items []service.CategorizationApplyItem) (service.CategorizationApplyResult, error) {
	return a.catalogCategorizerSvc.ApplyCategorization(a.runtimeCtx(), items)
}

func (a *App) GetCategorizerReviewStats() (product.CatBrandReviewStats, error) {
	return a.catalogCategorizerSvc.GetReviewStats(a.runtimeCtx())
}

func (a *App) QueueCategorizerManualReview(mode string, items []service.CategorizationPreviewItem) (int, error) {
	return a.catalogCategorizerSvc.QueueManualReviewItems(a.runtimeCtx(), mode, items)
}

func (a *App) ListCategorizerProposals(limit int) ([]product.AICatBrandProposal, error) {
	return a.catalogCategorizerSvc.ListPendingProposals(a.runtimeCtx(), limit)
}

func (a *App) ApproveCategorizerProposals(proposalIDs []int64) (service.CategorizationApplyResult, error) {
	return a.catalogCategorizerSvc.ApproveProposals(a.runtimeCtx(), proposalIDs)
}

func (a *App) RejectCategorizerProposals(proposalIDs []int64) (int64, error) {
	return a.catalogCategorizerSvc.RejectProposals(a.runtimeCtx(), proposalIDs)
}

func (a *App) ListCategorizationHistory(limit int) ([]product.CategorizationChangeRecord, error) {
	return a.catalogCategorizerSvc.ListChangeHistory(a.runtimeCtx(), limit)
}

func (a *App) UndoCategorizationChange(historyID int64) error {
	return a.catalogCategorizerSvc.UndoChange(a.runtimeCtx(), historyID)
}
