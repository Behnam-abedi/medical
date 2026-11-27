package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/engine/trend_analyzer"
	"medmarket-intelligence/internal/utils/textutil"
)

// TrendService سرویس تحلیل تقاضا، روند ۲۴ ماهه، رشد تعدیل‌شده و فصلی بودن محصولات است.
type TrendService struct {
	repo     analytics.TrendRepository
	analyzer *trend_analyzer.Analyzer
}

// NewTrendService نمونه جدید سرویس تحلیل روند تقاضا را می‌سازد.
func NewTrendService(repo analytics.TrendRepository) *TrendService {
	return &TrendService{
		repo:     repo,
		analyzer: trend_analyzer.New(),
	}
}

// AnalyzeProductTrend تحلیل کامل ۲۴ ماهه یک محصول را بر پایه داده‌های واقعی ثبت‌شده محاسبه می‌کند.
func (s *TrendService) AnalyzeProductTrend(ctx context.Context, productID int64) (analytics.ProductTrendAnalysis, error) {
	in, err := s.repo.LoadProductTrendInput(ctx, productID)
	if err != nil {
		return analytics.ProductTrendAnalysis{}, err
	}
	return s.analyzer.Analyze(in, time.Now().UTC()), nil
}

// ListTrendOverview لیست محصولات را بر اساس جهت روند (صعودی، نزولی، پایدار)، فصلی بودن و فیلترها برمی‌گرداند.
func (s *TrendService) ListTrendOverview(ctx context.Context, query analytics.TrendOverviewQuery) (analytics.TrendOverviewResult, error) {
	limit := query.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}

	onlyWithMetrics := query.OnlyWithData ||
		(query.TrendDirection != "" && query.TrendDirection != "all" && query.TrendDirection != string(common.TrendInsufficientData))

	inputs, err := s.repo.LoadBatchTrendInputs(ctx, onlyWithMetrics, 1000)
	if err != nil {
		return analytics.TrendOverviewResult{}, err
	}

	now := time.Now().UTC()
	searchNorm := textutil.NormalizePersian(query.Search)
	catNorm := textutil.NormalizePersian(query.CategoryName)
	brandNorm := textutil.NormalizePersian(query.Brand)

	res := analytics.TrendOverviewResult{
		Items: make([]analytics.ProductTrendAnalysis, 0),
	}

	for _, in := range inputs {
		if searchNorm != "" {
			if !strings.Contains(textutil.NormalizePersian(in.ProductName), searchNorm) &&
				!strings.Contains(textutil.NormalizePersian(in.Brand), searchNorm) {
				continue
			}
		}
		if catNorm != "" && catNorm != "all" && textutil.NormalizePersian(in.CategoryName) != catNorm {
			continue
		}
		if brandNorm != "" && brandNorm != "all" && textutil.NormalizePersian(in.Brand) != brandNorm {
			continue
		}

		analysis := s.analyzer.Analyze(in, now)
		res.TotalEvaluated++

		switch analysis.TrendDirection {
		case string(common.TrendRising):
			res.RisingCount++
		case string(common.TrendFalling):
			res.FallingCount++
		case string(common.TrendStable):
			res.StableCount++
		default:
			res.InsufficientCount++
		}
		if analysis.SeasonalityStatus == string(common.SeasonalitySeasonal) {
			res.SeasonalCount++
		}

		if query.TrendDirection != "" && query.TrendDirection != "all" && analysis.TrendDirection != query.TrendDirection {
			continue
		}
		if query.SeasonalityStatus != "" && query.SeasonalityStatus != "all" && analysis.SeasonalityStatus != query.SeasonalityStatus {
			continue
		}

		res.Items = append(res.Items, analysis)
	}

	sortTrendItems(res.Items, query.SortBy)
	if len(res.Items) > limit {
		res.Items = res.Items[:limit]
	}
	return res, nil
}

func sortTrendItems(items []analytics.ProductTrendAnalysis, sortBy string) {
	valOrNegInf := func(p *float64) float64 {
		if p == nil {
			return -1e18
		}
		return *p
	}

	sort.Slice(items, func(i, j int) bool {
		switch strings.TrimSpace(sortBy) {
		case "adjusted_yoy":
			return valOrNegInf(items[i].AdjustedYoYGrowthPct) > valOrNegInf(items[j].AdjustedYoYGrowthPct)
		case "volume":
			return valOrNegInf(items[i].AvgMonthlySearches) > valOrNegInf(items[j].AvgMonthlySearches)
		case "stability":
			return valOrNegInf(items[i].StabilityScore) > valOrNegInf(items[j].StabilityScore)
		case "confidence":
			return items[i].TrendConfidence > items[j].TrendConfidence
		default:
			// پیش‌فرض: رشد فصلی تعدیل‌شده (Volume-Damped QoQ) و سپس حجم ماهانه
			ai := valOrNegInf(items[i].AdjustedQoQGrowthPct)
			aj := valOrNegInf(items[j].AdjustedQoQGrowthPct)
			if ai != aj {
				return ai > aj
			}
			return valOrNegInf(items[i].AvgMonthlySearches) > valOrNegInf(items[j].AvgMonthlySearches)
		}
	})
}