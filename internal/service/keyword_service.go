package service

import (
	"context"
	"fmt"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/engine/keyword_extractor"
	"medmarket-intelligence/internal/logger"
)

// KeywordExtractionSummary گزارش استخراج کلمات کلیدی یک محصول.
type KeywordExtractionSummary struct {
	ProductID      int64 `json:"productId"`
	ExtractedCount int   `json:"extractedCount"`
	DurationMs     int64 `json:"durationMs"`
}

// BatchKeywordExtractionResult گزارش استخراج دسته‌ای کلمات کلیدی روی مجموعه‌ای از محصولات.
type BatchKeywordExtractionResult struct {
	ProcessedProducts int   `json:"processedProducts"`
	TotalKeywords     int   `json:"totalKeywords"`
	DurationMs        int64 `json:"durationMs"`
}

// KeywordService سرویس مدیریت استخراج، مقایسه، افزودن دستی و حذف ایمن کلمات کلیدی است.
type KeywordService struct {
	repo      analytics.KeywordRepository
	extractor *keyword_extractor.Extractor
	log       *logger.Logger
}

// NewKeywordService نمونه جدید سرویس کلمات کلیدی می‌سازد.
func NewKeywordService(repo analytics.KeywordRepository, log *logger.Logger) *KeywordService {
	return &KeywordService{
		repo:      repo,
		extractor: keyword_extractor.New(),
		log:       log,
	}
}

// ExtractForProduct کلمات کلیدی ۱۲گانه یک محصول مشخص را استخراج و ذخیره می‌کند.
func (s *KeywordService) ExtractForProduct(ctx context.Context, productID int64) (KeywordExtractionSummary, error) {
	started := time.Now()
	in, err := s.repo.GetProductForExtraction(ctx, productID)
	if err != nil {
		return KeywordExtractionSummary{}, err
	}

	extracted := s.extractor.Extract(in)
	saved, err := s.repo.UpsertProductKeywords(ctx, productID, extracted)
	if err != nil {
		return KeywordExtractionSummary{}, err
	}

	res := KeywordExtractionSummary{
		ProductID:      productID,
		ExtractedCount: saved,
		DurationMs:     time.Since(started).Milliseconds(),
	}

	if s.log != nil {
		s.log.Info(ctx, "keyword_engine", fmt.Sprintf("%d کلمه کلیدی برای محصول #%d استخراج شد.", saved, productID), map[string]any{
			"productId":  productID,
			"durationMs": res.DurationMs,
		})
	}
	return res, nil
}

// ExtractBatch کلمات کلیدی محصولات انتخابی (فقط بدون کلیدواژه یا همه تا سقف مشخص) را استخراج و ذخیره می‌کند.
func (s *KeywordService) ExtractBatch(ctx context.Context, onlyWithoutKeywords bool, limit int) (BatchKeywordExtractionResult, error) {
	started := time.Now()
	products, err := s.repo.ListProductsForBatchExtraction(ctx, onlyWithoutKeywords, limit)
	if err != nil {
		return BatchKeywordExtractionResult{}, err
	}

	totalKw := 0
	for _, p := range products {
		extracted := s.extractor.Extract(p)
		saved, upsertErr := s.repo.UpsertProductKeywords(ctx, p.ProductID, extracted)
		if upsertErr != nil {
			return BatchKeywordExtractionResult{}, upsertErr
		}
		totalKw += saved
	}

	res := BatchKeywordExtractionResult{
		ProcessedProducts: len(products),
		TotalKeywords:     totalKw,
		DurationMs:        time.Since(started).Milliseconds(),
	}

	if s.log != nil {
		s.log.Info(ctx, "keyword_engine", fmt.Sprintf("استخراج کلمات کلیدی برای %d محصول (%d پیوند کلیدواژه) انجام شد.", res.ProcessedProducts, res.TotalKeywords), map[string]any{
			"onlyWithoutKeywords": onlyWithoutKeywords,
			"durationMs":          res.DurationMs,
		})
	}

	return res, nil
}

func (s *KeywordService) List(ctx context.Context, query analytics.KeywordListQuery) (analytics.KeywordListResult, error) {
	return s.repo.List(ctx, query)
}

func (s *KeywordService) ListByProduct(ctx context.Context, productID int64, includeExcluded bool) ([]analytics.ProductKeywordView, error) {
	return s.repo.ListByProduct(ctx, productID, includeExcluded)
}

func (s *KeywordService) AddManualKeyword(ctx context.Context, req analytics.AddManualKeywordRequest) (analytics.ProductKeywordView, error) {
	view, err := s.repo.AddManualProductKeyword(ctx, req)
	if err == nil && s.log != nil {
		s.log.Info(ctx, "keyword_engine", fmt.Sprintf("کلیدواژه دستی «%s» به محصول #%d اضافه شد.", view.Term, req.ProductID), nil)
	}
	return view, err
}

func (s *KeywordService) SetExcluded(ctx context.Context, productID int64, keywordID int64, excluded bool) error {
	if err := s.repo.SetProductKeywordExcluded(ctx, productID, keywordID, excluded); err != nil {
		return err
	}
	if s.log != nil {
		action := "حذف (Exclude)"
		if !excluded {
			action = "بازگردانی"
		}
		s.log.Info(ctx, "keyword_engine", fmt.Sprintf("کلیدواژه #%d برای محصول #%d با موفقیت %s شد (بدون حذف محصول).", keywordID, productID, action), nil)
	}
	return nil
}

func (s *KeywordService) GetStats(ctx context.Context) (analytics.KeywordOverviewStats, error) {
	return s.repo.GetStats(ctx)
}