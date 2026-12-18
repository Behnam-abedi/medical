package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/engine/market_intelligence"
)

// MarketIntelligenceService سرویس هماهنگ‌کننده «۱۰۰ محصول برتر»، «فرصت‌های جدید بازار» و «مقایسه گروهی ۲ تا ۱۰ محصول» است.
type MarketIntelligenceService struct {
	repo     analytics.IntelligenceRepository
	trendSvc *TrendService
	analyzer *market_intelligence.Analyzer
}

// NewMarketIntelligenceService نمونه جدید سرویس هوش بازار می‌سازد.
func NewMarketIntelligenceService(
	repo analytics.IntelligenceRepository,
	trendSvc *TrendService,
) *MarketIntelligenceService {
	return &MarketIntelligenceService{
		repo:     repo,
		trendSvc: trendSvc,
		analyzer: market_intelligence.New(),
	}
}

// GetTopProducts فهرست واقعی «۱۰۰ محصول برتر» را بر پایه امتیازهای ثبت‌شده و آستانه اطمینان داده برمی‌گرداند.
func (s *MarketIntelligenceService) GetTopProducts(
	ctx context.Context,
	query analytics.TopProductsQuery,
) (analytics.TopProductsResult, error) {
	if query.MinConfidence <= 0 {
		query.MinConfidence = 40
	}
	if query.Limit <= 0 || query.Limit > 100 {
		query.Limit = 100
	}
	if strings.TrimSpace(query.SortBy) == "" {
		query.SortBy = "business_opportunity"
	}

	items, excludedCount, err := s.repo.ListScoredProducts(ctx, query)
	if err != nil {
		return analytics.TopProductsResult{}, err
	}

	// تکمیل رتبه‌بندی دقیق و بازخوانی شاخص‌های روند در صورت خالی بودن ستون‌های اختیاری
	for i := range items {
		items[i].Rank = i + 1
		s.hydrateMissingTrendMetrics(ctx, &items[i])
	}

	return analytics.TopProductsResult{
		TotalEligible:   len(items),
		ExcludedNoScore: excludedCount,
		MinConfidence:   query.MinConfidence,
		SortBy:          query.SortBy,
		Items:           items,
	}, nil
}

// DetectMarketOpportunities فرصت‌های واقعی بازار را از میان محصولات امتیازدهی‌شده استخراج و دسته‌بندی می‌کند.
func (s *MarketIntelligenceService) DetectMarketOpportunities(
	ctx context.Context,
	query analytics.OpportunityQuery,
) (analytics.OpportunityResult, error) {
	minConf := query.MinConfidence
	if minConf <= 0 {
		minConf = 40
	}
	limit := query.Limit
	if limit <= 0 || limit > 300 {
		limit = 150
	}

	scoredItems, _, err := s.repo.ListScoredProducts(ctx, analytics.TopProductsQuery{
		Search:         query.Search,
		Brand:          query.Brand,
		CategoryID:     query.CategoryID,
		MinConfidence:  minConf,
		SortBy:         "business_opportunity",
		Limit:          600,
		AdvancedFilter: query.AdvancedFilter,
	})
	if err != nil {
		return analytics.OpportunityResult{}, err
	}

	for i := range scoredItems {
		s.hydrateMissingTrendMetrics(ctx, &scoredItems[i])
	}

	allOpps := s.analyzer.DetectOpportunities(scoredItems, minConf, time.Now().UTC())

	typeCounts := map[string]int{
		analytics.OpportunityHighDemandLowComp: 0,
		analytics.OpportunityFastRising:        0,
		analytics.OpportunitySupplyGap:         0,
		analytics.OpportunityHighMarginGrowth:  0,
		analytics.OpportunitySeasonalUpcoming:  0,
	}
	filtered := make([]analytics.MarketOpportunityItem, 0, len(allOpps))
	reqType := strings.TrimSpace(query.OpportunityType)

	for _, opp := range allOpps {
		typeCounts[opp.OpportunityType]++
		if reqType != "" && reqType != "all" && opp.OpportunityType != reqType {
			continue
		}
		filtered = append(filtered, opp)
	}

	totalFiltered := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	return analytics.OpportunityResult{
		TotalOpportunities: totalFiltered,
		TypeCounts:         typeCounts,
		Items:              filtered,
	}, nil
}

// CompareProducts مقایسه هم‌زمان ۲ تا ۱۰ محصول را همراه با سری ۲۴ ماهه و بررسی همسانی منبع اجرا می‌کند.
func (s *MarketIntelligenceService) CompareProducts(
	ctx context.Context,
	productIDs []int64,
) (analytics.ProductComparisonResult, error) {
	uniqueIDs := make([]int64, 0, len(productIDs))
	seen := make(map[int64]struct{}, len(productIDs))
	for _, id := range productIDs {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	if len(uniqueIDs) < 2 {
		return analytics.ProductComparisonResult{}, fmt.Errorf("برای مقایسه گروهی حداقل ۲ محصول یکتا انتخاب کنید")
	}
	if len(uniqueIDs) > 50 {
		return analytics.ProductComparisonResult{}, fmt.Errorf("حداکثر ۵۰ محصول به‌صورت هم‌زمان در هر دسته قابل مقایسه هستند")
	}

	snapshots, err := s.repo.LoadProductsSnapshotByIDs(ctx, uniqueIDs)
	if err != nil {
		return analytics.ProductComparisonResult{}, err
	}
	if len(snapshots) < 2 {
		return analytics.ProductComparisonResult{}, fmt.Errorf("حداقل ۲ محصول فعال از شناسه‌های انتخاب‌شده در دیتابیس یافت نشد")
	}

	compared := make([]analytics.ComparedProductItem, 0, len(snapshots))
	for _, snap := range snapshots {
		trend, trErr := s.trendSvc.AnalyzeProductTrend(ctx, snap.ProductID)
		if trErr != nil {
			trend = analytics.ProductTrendAnalysis{
				ProductID:   snap.ProductID,
				ProductName: snap.ProductName,
			}
		}

		// همگام‌سازی شاخص‌های نمایشی از تحلیل روند در صورت خالی بودن در ردیف اسنپ‌شات
		if snap.AvgMonthlySearches == nil && trend.AvgMonthlySearches != nil {
			v := int64(math.Round(*trend.AvgMonthlySearches))
			snap.AvgMonthlySearches = &v
		}
		if snap.QoQGrowthPct == nil && trend.AdjustedQoQGrowthPct != nil {
			snap.QoQGrowthPct = trend.AdjustedQoQGrowthPct
		}
		if snap.YoYGrowthPct == nil && trend.AdjustedYoYGrowthPct != nil {
			snap.YoYGrowthPct = trend.AdjustedYoYGrowthPct
		}
		if snap.PeakMonth == "" {
			snap.PeakMonth = trend.PeakMonth
		}

		compared = append(compared, analytics.ComparedProductItem{
			Product: snap,
			Trend:   trend,
		})
	}

	return s.analyzer.BuildComparisonResult(compared), nil
}

func (s *MarketIntelligenceService) hydrateMissingTrendMetrics(ctx context.Context, item *analytics.RankedProductItem) {
	if s.trendSvc == nil {
		return
	}
	if item.AvgMonthlySearches != nil && item.QoQGrowthPct != nil {
		return
	}
	trend, err := s.trendSvc.AnalyzeProductTrend(ctx, item.ProductID)
	if err != nil {
		return
	}
	if item.AvgMonthlySearches == nil && trend.AvgMonthlySearches != nil {
		v := int64(math.Round(*trend.AvgMonthlySearches))
		item.AvgMonthlySearches = &v
	}
	if item.QoQGrowthPct == nil && trend.AdjustedQoQGrowthPct != nil {
		item.QoQGrowthPct = trend.AdjustedQoQGrowthPct
	}
	if item.YoYGrowthPct == nil && trend.AdjustedYoYGrowthPct != nil {
		item.YoYGrowthPct = trend.AdjustedYoYGrowthPct
	}
	if item.PeakMonth == "" {
		item.PeakMonth = trend.PeakMonth
	}
}