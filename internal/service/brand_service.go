package service

import (
	"context"
	"fmt"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/engine/brand_analyzer"
	"medmarket-intelligence/internal/logger"
)

// BrandService سرویس هماهنگ‌کننده تحلیل برندها و تحلیل کلمات کلیدی است.
type BrandService struct {
	repo     analytics.BrandRepository
	analyzer *brand_analyzer.Analyzer
	log      *logger.Logger
}

// NewBrandService نمونه جدید سرویس تحلیل برندها را می‌سازد.
func NewBrandService(repo analytics.BrandRepository, log *logger.Logger) *BrandService {
	return &BrandService{
		repo:     repo,
		analyzer: brand_analyzer.New(),
		log:      log,
	}
}

// AnalyzeProductBrands برندهای مرتبط با یک محصول مشخص را تحلیل، در تاریخچه ذخیره و مقایسه برمی‌گرداند.
func (s *BrandService) AnalyzeProductBrands(ctx context.Context, productID int64) (analytics.BrandComparisonResult, error) {
	in, err := s.repo.LoadProductBrandInput(ctx, productID)
	if err != nil {
		return analytics.BrandComparisonResult{}, err
	}

	histRecords, comp := s.analyzer.AnalyzeProduct(in, time.Now().UTC())
	if len(histRecords) > 0 {
		if _, saveErr := s.repo.SaveBrandMetricsBatch(ctx, histRecords); saveErr != nil {
			return analytics.BrandComparisonResult{}, saveErr
		}
	}

	if s.log != nil {
		s.log.Info(ctx, "brand_analyzer", fmt.Sprintf("تحلیل برندهای محصول #%d انجام شد (%d برند، %d با داده معتبر).", productID, comp.TotalBrands, comp.KnownBrandsCount), map[string]any{
			"productId":  productID,
			"comparable": comp.Comparable,
		})
	}

	return comp, nil
}

// AnalyzeBrandsBatch تحلیل برندها را به‌صورت گروهی روی محصولات فعال اجرا و در brand_metrics_history ذخیره می‌کند.
func (s *BrandService) AnalyzeBrandsBatch(ctx context.Context, limit int) (analytics.BrandAnalysisRunResult, error) {
	started := time.Now()
	ids, err := s.repo.ListProductIDsForBrandAnalysis(ctx, limit)
	if err != nil {
		return analytics.BrandAnalysisRunResult{}, err
	}

	now := time.Now().UTC()
	allHist := make([]analytics.BrandMetricHistory, 0, len(ids)*4)
	knownBrands := 0
	unknownBrands := 0
	totalBrands := 0

	for _, pid := range ids {
		in, loadErr := s.repo.LoadProductBrandInput(ctx, pid)
		if loadErr != nil {
			continue
		}
		histRecords, comp := s.analyzer.AnalyzeProduct(in, now)
		allHist = append(allHist, histRecords...)
		totalBrands += comp.TotalBrands
		knownBrands += comp.KnownBrandsCount
		unknownBrands += comp.UnknownBrandsCount
	}

	saved, err := s.repo.SaveBrandMetricsBatch(ctx, allHist)
	if err != nil {
		return analytics.BrandAnalysisRunResult{}, err
	}

	res := analytics.BrandAnalysisRunResult{
		AnalyzedProducts:   len(ids),
		AnalyzedBrands:     totalBrands,
		SavedRecords:       saved,
		KnownBrandsCount:   knownBrands,
		UnknownBrandsCount: unknownBrands,
		DurationMs:         time.Since(started).Milliseconds(),
	}

	if s.log != nil {
		s.log.Info(ctx, "brand_analyzer", fmt.Sprintf("تحلیل گروهی برندها برای %d محصول (%d رکورد تاریخی) تکمیل شد.", res.AnalyzedProducts, res.SavedRecords), map[string]any{
			"knownBrands":   res.KnownBrandsCount,
			"unknownBrands": res.UnknownBrandsCount,
			"durationMs":    res.DurationMs,
		})
	}

	return res, nil
}

// CompareProductBrands آخرین مقایسه برندهای مرتبط با یک محصول را برمی‌گرداند.
func (s *BrandService) CompareProductBrands(ctx context.Context, productID int64) (analytics.BrandComparisonResult, error) {
	in, err := s.repo.LoadProductBrandInput(ctx, productID)
	if err != nil {
		return analytics.BrandComparisonResult{}, err
	}
	_, comp := s.analyzer.AnalyzeProduct(in, time.Now().UTC())
	return comp, nil
}

// ListBrandAnalytics نمای تجمعی برندهای بازار را با فیلتر و کنترل قابلیت مقایسه برمی‌گرداند.
func (s *BrandService) ListBrandAnalytics(ctx context.Context, query analytics.BrandListQuery) (analytics.BrandComparisonResult, error) {
	return s.repo.ListAggregatedBrands(ctx, query)
}

// GetKeywordAnalyticsSummary گزارش تحلیلی جامع کلمات کلیدی را برمی‌گرداند.
func (s *BrandService) GetKeywordAnalyticsSummary(ctx context.Context, topLimit int) (analytics.KeywordAnalyticsSummary, error) {
	return s.repo.GetKeywordAnalyticsSummary(ctx, topLimit)
}