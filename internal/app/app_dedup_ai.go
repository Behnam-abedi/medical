package app

import "medmarket-intelligence/internal/service"

func (a *App) RunAIDedupReview(req service.AIDedupReviewRequest) (service.AIDedupReviewResult, error) {
	return a.dedupAISvc.RunAIDedupReview(a.runtimeCtx(), req)
}

func (a *App) ApplyAIDedupDecisions(items []service.AIDedupApplyItem) (service.AIDedupApplyResult, error) {
	return a.dedupAISvc.ApplyAIDedupDecisions(a.runtimeCtx(), items)
}