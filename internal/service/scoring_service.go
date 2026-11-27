package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/engine/scoring_engine"
	"medmarket-intelligence/internal/logger"
)

// ScoringService سرویس هماهنگ‌کننده محاسبه و ذخیره تاریخی Demand Score، Business Opportunity Score و مدیریت نسخه‌های الگوریتم است.
type ScoringService struct {
	scoringRepo analytics.ScoringRepository
	keywordRepo analytics.KeywordRepository
	trendSvc    *TrendService
	brandSvc    *BrandService
	scorer      *scoring_engine.Scorer
	log         *logger.Logger
}

// NewScoringService نمونه جدید سرویس امتیازدهی را می‌سازد.
func NewScoringService(
	scoringRepo analytics.ScoringRepository,
	keywordRepo analytics.KeywordRepository,
	trendSvc *TrendService,
	brandSvc *BrandService,
	log *logger.Logger,
) *ScoringService {
	return &ScoringService{
		scoringRepo: scoringRepo,
		keywordRepo: keywordRepo,
		trendSvc:    trendSvc,
		brandSvc:    brandSvc,
		scorer:      scoring_engine.New(),
		log:         log,
	}
}

func (s *ScoringService) buildProductScoreInput(
	ctx context.Context,
	productID int64,
	ver analytics.ScoringVersionConfig,
	snapshotID *int64,
) (analytics.ProductScoreInput, error) {
	trendAnalysis, err := s.trendSvc.AnalyzeProductTrend(ctx, productID)
	if err != nil {
		return analytics.ProductScoreInput{}, err
	}

	keywords, err := s.keywordRepo.ListByProduct(ctx, productID, false)
	if err != nil {
		return analytics.ProductScoreInput{}, err
	}

	brandComp, _ := s.brandSvc.CompareProductBrands(ctx, productID)
	commercial, _ := s.scoringRepo.LoadProductCommercialSnapshot(ctx, productID)

	return analytics.ProductScoreInput{
		ProductID:      productID,
		ProductName:    trendAnalysis.ProductName,
		TrendAnalysis:  trendAnalysis,
		Keywords:       keywords,
		BrandAnalysis:  brandComp,
		Commercial:     commercial,
		SnapshotID:     snapshotID,
		ScoringVersion: ver,
	}, nil
}

// ScoreProduct امتیاز تقاضا و امتیاز فرصت تجاری یک محصول را محاسبه کرده و به‌صورت Append-Only ذخیره می‌کند.
func (s *ScoringService) ScoreProduct(ctx context.Context, productID int64, snapshotID *int64) (analytics.ProductScoreResult, error) {
	ver, err := s.scoringRepo.GetActiveScoringVersion(ctx)
	if err != nil {
		return analytics.ProductScoreResult{}, err
	}

	input, err := s.buildProductScoreInput(ctx, productID, ver, snapshotID)
	if err != nil {
		return analytics.ProductScoreResult{}, err
	}

	computed := s.scorer.Calculate(input, time.Now().UTC())
	saved, err := s.scoringRepo.SaveProductScore(ctx, computed)
	if err != nil {
		return analytics.ProductScoreResult{}, err
	}
	return saved, nil
}

// ScoreProductsBatch امتیازهای محصولات دارای داده بازار (یا همه محصولات تا سقف مشخص) را به‌صورت گروهی محاسبه و ثبت می‌کند.
func (s *ScoringService) ScoreProductsBatch(ctx context.Context, onlyWithMarketData bool, limit int) (analytics.BatchScoringResult, error) {
	started := time.Now()
	ids, err := s.scoringRepo.ListProductIDsForScoring(ctx, onlyWithMarketData, limit)
	if err != nil {
		return analytics.BatchScoringResult{}, err
	}

	res := analytics.BatchScoringResult{}
	for _, pid := range ids {
		scored, scoreErr := s.ScoreProduct(ctx, pid, nil)
		if scoreErr != nil {
			continue
		}
		res.ProcessedProducts++
		if scored.DemandScore != nil {
			res.ScoredCount++
		} else {
			res.InsufficientCount++
		}
	}
	res.DurationMs = time.Since(started).Milliseconds()

	if s.log != nil {
		s.log.Info(ctx, "scoring_engine", fmt.Sprintf("محاسبه امتیاز تقاضا و فرصت تجاری برای %d محصول انجام شد (%d امتیازدار، %d داده ناکافی).", res.ProcessedProducts, res.ScoredCount, res.InsufficientCount), map[string]any{
			"processedProducts": res.ProcessedProducts,
			"scoredCount":       res.ScoredCount,
			"insufficientCount": res.InsufficientCount,
			"durationMs":        res.DurationMs,
		})
	}

	return res, nil
}

// CompareScoringVersions دو نسخه الگوریتم امتیازدهی را به‌صورت زنده و بدون تغییر در دیتابیس روی یک محصول مقایسه می‌کند.
func (s *ScoringService) CompareScoringVersions(
	ctx context.Context,
	productID int64,
	versionAID int64,
	versionBID int64,
) (analytics.ScoringVersionComparison, error) {
	verA, err := s.scoringRepo.GetScoringVersionByID(ctx, versionAID)
	if err != nil {
		return analytics.ScoringVersionComparison{}, err
	}
	verB, err := s.scoringRepo.GetScoringVersionByID(ctx, versionBID)
	if err != nil {
		return analytics.ScoringVersionComparison{}, err
	}

	baseInput, err := s.buildProductScoreInput(ctx, productID, verA, nil)
	if err != nil {
		return analytics.ScoringVersionComparison{}, err
	}

	now := time.Now().UTC()
	resA := s.scorer.Calculate(baseInput, now)

	inputB := baseInput
	inputB.ScoringVersion = verB
	resB := s.scorer.Calculate(inputB, now)

	comp := analytics.ScoringVersionComparison{
		ProductID:       productID,
		ProductName:     baseInput.ProductName,
		VersionA:        verA,
		VersionB:        verB,
		ResultA:         resA,
		ResultB:         resB,
		ConfidenceDelta: math.Round((resB.DataConfidence-resA.DataConfidence)*10) / 10,
	}
	if resA.DemandScore != nil && resB.DemandScore != nil {
		d := math.Round((*resB.DemandScore-*resA.DemandScore)*10) / 10
		comp.DemandScoreDelta = &d
	}
	if resA.BusinessOpportunityScore != nil && resB.BusinessOpportunityScore != nil {
		d := math.Round((*resB.BusinessOpportunityScore-*resA.BusinessOpportunityScore)*10) / 10
		comp.BusinessScoreDelta = &d
	}

	return comp, nil
}

func (s *ScoringService) GetLatestProductScore(ctx context.Context, productID int64) (*analytics.ProductScoreResult, error) {
	return s.scoringRepo.GetLatestProductScore(ctx, productID)
}

func (s *ScoringService) ListProductScoreHistory(ctx context.Context, productID int64, limit int) ([]analytics.ProductScoreResult, error) {
	return s.scoringRepo.ListProductScoreHistory(ctx, productID, limit)
}

func (s *ScoringService) GetActiveScoringVersion(ctx context.Context) (analytics.ScoringVersionConfig, error) {
	return s.scoringRepo.GetActiveScoringVersion(ctx)
}

func (s *ScoringService) ListScoringVersions(ctx context.Context) ([]analytics.ScoringVersionConfig, error) {
	return s.scoringRepo.ListScoringVersions(ctx)
}

func (s *ScoringService) CreateScoringVersion(ctx context.Context, req analytics.CreateScoringVersionRequest) (analytics.ScoringVersionConfig, error) {
	cfg, err := s.scoringRepo.CreateScoringVersion(ctx, req)
	if err == nil && s.log != nil {
		s.log.Info(ctx, "scoring_engine", fmt.Sprintf("نسخه جدید الگوریتم امتیازدهی «%s» ثبت شد (فعال: %v).", cfg.VersionTag, cfg.IsActive), map[string]any{
			"versionId":  cfg.ID,
			"versionTag": cfg.VersionTag,
			"isActive":   cfg.IsActive,
		})
	}
	return cfg, err
}

func (s *ScoringService) ActivateScoringVersion(ctx context.Context, versionID int64) (analytics.ScoringVersionConfig, error) {
	cfg, err := s.scoringRepo.ActivateScoringVersion(ctx, versionID)
	if err == nil && s.log != nil {
		s.log.Info(ctx, "scoring_engine", fmt.Sprintf("نسخه امتیازدهی «%s» (#%d) به عنوان نسخه فعال سامانه انتخاب شد.", cfg.VersionTag, cfg.ID), map[string]any{
			"versionId":  cfg.ID,
			"versionTag": cfg.VersionTag,
		})
	}
	return cfg, err
}