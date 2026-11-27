package jobs

import (
	"context"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/service"
)

// AdvancedKeywordExtractStage مرحله استخراج ۱۲گانه کلمات کلیدی برای اجرا درون Worker Pool روی ۱۱ هزار محصول.
type AdvancedKeywordExtractStage struct {
	kwService *service.KeywordService
}

// NewAdvancedKeywordExtractStage نمونه مرحله استخراج پیشرفته کلمات کلیدی را می‌سازد.
func NewAdvancedKeywordExtractStage(kwService *service.KeywordService) *AdvancedKeywordExtractStage {
	return &AdvancedKeywordExtractStage{kwService: kwService}
}

func (s *AdvancedKeywordExtractStage) Name() string {
	return "keyword_extract"
}

func (s *AdvancedKeywordExtractStage) Execute(ctx context.Context, item ops.JobItemView) error {
	if _, err := s.kwService.ExtractForProduct(ctx, item.ProductID); err != nil {
		return &StageError{
			Category:  common.ErrCategoryInternalProcessing,
			Code:      "KEYWORD_EXTRACT_ERROR",
			Message:   "خطا در استخراج پیشرفته کلمات کلیدی محصول.",
			Technical: err.Error(),
			Retryable: true,
		}
	}
	return nil
}