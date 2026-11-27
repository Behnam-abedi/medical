package jobs

import (
	"context"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/service"
)

const StageDemandScoreCalc = "demand_score_calc"

// DemandScoreStage مرحله محاسبه و ثبت تاریخی Demand Score و Data Confidence در خط لوله Worker Pool.
type DemandScoreStage struct {
	scoringSvc *service.ScoringService
}

// NewDemandScoreStage نمونه جدید مرحله امتیازدهی پایه را می‌سازد.
func NewDemandScoreStage(scoringSvc *service.ScoringService) *DemandScoreStage {
	return &DemandScoreStage{scoringSvc: scoringSvc}
}

func (s *DemandScoreStage) Name() string {
	return StageDemandScoreCalc
}

func (s *DemandScoreStage) Execute(ctx context.Context, item ops.JobItemView) error {
	opts := JobRunOptionsFromContext(ctx)
	var snapPtr *int64
	if opts.SnapshotID > 0 {
		sid := opts.SnapshotID
		snapPtr = &sid
	}

	if _, err := s.scoringSvc.ScoreProduct(ctx, item.ProductID, snapPtr); err != nil {
		return &StageError{
			Category:  common.ErrCategoryInternalProcessing,
			Code:      "DEMAND_SCORE_ERROR",
			Message:   "خطا در محاسبه و ثبت امتیاز تقاضای محصول.",
			Technical: err.Error(),
			Retryable: true,
		}
	}
	return nil
}