package trend_analyzer

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
)

// Config پارامترهای قابل تنظیم الگوریتم تحلیل تقاضا و تعدیل رشد بر پایه حجم پایه.
type Config struct {
	WindowMonths              int     // پیش‌فرض: 24 ماه
	MinBaseVolumeForFullGrow  float64 // پیش‌فرض: 200 (هماهنگ با scoring_versions v1.0.0)
	MinBaseRelativeForFull    float64 // پیش‌فرض: 25 (برای شاخص نسبی 0..100)
	RisingThresholdPct        float64 // پیش‌فرض: +8%
	FallingThresholdPct       float64 // پیش‌فرض: -8%
	SeasonalPeakToMedianRatio float64 // پیش‌فرض: 1.55
	SeasonalMinCV             float64 // پیش‌فرض: 0.25
}

// DefaultConfig تنظیمات استاندارد و محافظه‌کارانه موتور تحلیل تقاضا را برمی‌گرداند.
func DefaultConfig() Config {
	return Config{
		WindowMonths:              24,
		MinBaseVolumeForFullGrow:  200.0,
		MinBaseRelativeForFull:    25.0,
		RisingThresholdPct:        8.0,
		FallingThresholdPct:       -8.0,
		SeasonalPeakToMedianRatio: 1.55,
		SeasonalMinCV:             0.25,
	}
}

// Analyzer موتور محاسباتی تحلیل تقاضا، QoQ، YoY، Volume-Damped Growth، پایداری و فصلی بودن است.
type Analyzer struct {
	cfg Config
}

// New نمونه جدیدی از Analyzer را با تنظیمات استاندارد می‌سازد.
func New() *Analyzer {
	return &Analyzer{cfg: DefaultConfig()}
}

// NewWithConfig نمونه جدیدی با پارامترهای سفارشی می‌سازد.
func NewWithConfig(cfg Config) *Analyzer {
	def := DefaultConfig()
	if cfg.WindowMonths <= 0 {
		cfg.WindowMonths = def.WindowMonths
	}
	if cfg.MinBaseVolumeForFullGrow <= 0 {
		cfg.MinBaseVolumeForFullGrow = def.MinBaseVolumeForFullGrow
	}
	if cfg.MinBaseRelativeForFull <= 0 {
		cfg.MinBaseRelativeForFull = def.MinBaseRelativeForFull
	}
	if cfg.RisingThresholdPct <= 0 {
		cfg.RisingThresholdPct = def.RisingThresholdPct
	}
	if cfg.FallingThresholdPct >= 0 {
		cfg.FallingThresholdPct = def.FallingThresholdPct
	}
	if cfg.SeasonalPeakToMedianRatio <= 1 {
		cfg.SeasonalPeakToMedianRatio = def.SeasonalPeakToMedianRatio
	}
	if cfg.SeasonalMinCV <= 0 {
		cfg.SeasonalMinCV = def.SeasonalMinCV
	}
	return &Analyzer{cfg: cfg}
}

// Analyze تحلیل جامع ۲۴ ماهه یک محصول را بدون هرگونه داده‌سازی و بدون ترکیب منابع نامتجانس اجرا می‌کند.
func (a *Analyzer) Analyze(in analytics.ProductTrendInput, now time.Time) analytics.ProductTrendAnalysis {
	if now.IsZero() {
		now = time.Now().UTC()
	}

	out := analytics.ProductTrendAnalysis{
		ProductID:         in.ProductID,
		ProductName:       in.ProductName,
		Brand:             in.Brand,
		CategoryName:      in.CategoryName,
		DataStatus:        string(common.DataStatusNoData),
		TotalWindowMonths: a.cfg.WindowMonths,
		TrendDirection:    string(common.TrendInsufficientData),
		SeasonalityStatus: string(common.SeasonalityInsufficient),
		PositiveSignals:   make([]string, 0),
		RiskSignals:       make([]string, 0),
		Series24M:         make([]analytics.TrendMonthPoint, 0, a.cfg.WindowMonths),
		RelativeTrends:    in.RelativeTrends,
		AnalyzedAt:        now.UTC().Format(time.RFC3339),
	}
	if out.RelativeTrends == nil {
		out.RelativeTrends = make([]analytics.TrendsSeriesView, 0)
	}

	// ۱. انتخاب غنی‌ترین گروه هم‌منبع و هم‌محدوده از کلیدواژه‌های محصول (هرگز دو منبع نامتجانس با هم جمع نمی‌شوند)
	chosenSeries, sourceMeta := selectBestConsistentKeywordSeries(in.KeywordSeries)

	monthlyMap := make(map[string]float64)
	monthlyKwCount := make(map[string]int)
	var fallbackAvgSum float64
	hasFallbackAvg := false

	if len(chosenSeries) > 0 {
		out.ProviderName = sourceMeta.providerName
		out.GeoScope = sourceMeta.geoScope
		out.DataNature = string(sourceMeta.dataNature)
		out.Unit = sourceMeta.unit

		for _, ks := range chosenSeries {
			if ks.AvgMonthlySearches != nil {
				fallbackAvgSum += float64(*ks.AvgMonthlySearches)
				hasFallbackAvg = true
			}
			for _, mv := range ks.MonthlyVolumes {
				if mv.DataStatus == common.DataStatusAvailable && mv.SearchVolume != nil {
					ym := normalizeYearMonth(mv.YearMonth)
					if ym != "" {
						monthlyMap[ym] += float64(*mv.SearchVolume)
						monthlyKwCount[ym]++
					}
				}
			}
		}
	} else if len(in.RelativeTrends) > 0 {
		// اگر متریک حجم ماهانه موجود نبود، اما سری رسمی Google Trends موجود بود، تحلیل روند صرفاً با برچسب شفاف relative_index انجام می‌شود.
		tr := selectBestRelativeTrend(in.RelativeTrends)
		if tr != nil {
			out.ProviderName = tr.ProviderName
			out.GeoScope = tr.GeoScope
			out.DataNature = string(common.DataNatureRelativeIndex)
			out.Unit = "relative_index_0_100"
			for _, pt := range tr.Points {
				if pt.Value != nil {
					ym := normalizeYearMonth(pt.DateLabel)
					if ym != "" {
						monthlyMap[ym] = *pt.Value
						monthlyKwCount[ym] = 1
					}
				}
			}
		}
	}

	// ۲. اگر هیچ نقطه ماهانه‌ای وجود نداشت
	if len(monthlyMap) == 0 {
		if hasFallbackAvg {
			val := round1(fallbackAvgSum)
			out.AvgMonthlySearches = &val
			out.DataStatus = string(common.DataStatusAvailable)
			out.MissingMonthsCount = a.cfg.WindowMonths
			out.TrendConfidence = 30.0
			out.RiskSignals = append(out.RiskSignals, "فقط میانگین کلی جستجو ثبت شده و سری ماهانه ۲۴ ماهه برای تشخیص روند و فصلی بودن موجود نیست.")
			out.SummaryText = "داده میانگین کلی موجود است، اما به دلیل نبود سری زمانی ماهانه، جهت روند و وضعیت فصلی قابل تشخیص نیست (Insufficient Data)."
		} else {
			out.MissingMonthsCount = a.cfg.WindowMonths
			out.RiskSignals = append(out.RiskSignals, "هیچ متریک جستجو یا سری زمانی معتبری برای این محصول ثبت نشده است.")
			out.SummaryText = "داده کافی برای تحلیل تقاضا و روند این محصول موجود نیست."
		}
		return out
	}

	// ۳. ساخت شبکه زمانی ۲۴ ماهه پیوسته (تا آخرین ماه موجود) بدون هیچ عدد مصنوعی برای ماه‌های خالی
	out.DataStatus = string(common.DataStatusAvailable)
	latestYM := findLatestYearMonth(monthlyMap)
	timelineMonths := buildMonthWindow(latestYM, a.cfg.WindowMonths)

	validValues := make([]float64, 0, len(timelineMonths))
	validIndices := make([]float64, 0, len(timelineMonths))
	var sumVal float64
	var latestVal *float64

	for idx, ym := range timelineMonths {
		pt := analytics.TrendMonthPoint{
			YearMonth: ym,
			LabelFA:   formatShortPersianMonthLabel(ym),
		}
		if v, ok := monthlyMap[ym]; ok {
			val := round1(v)
			pt.Value = &val
			pt.DataStatus = common.DataStatusAvailable
			pt.KeywordCount = monthlyKwCount[ym]
			validValues = append(validValues, val)
			validIndices = append(validIndices, float64(idx))
			sumVal += val
			vCopy := val
			latestVal = &vCopy
		} else {
			pt.Value = nil
			pt.DataStatus = common.DataStatusNoData
		}
		out.Series24M = append(out.Series24M, pt)
	}

	out.ValidMonthsCount = len(validValues)
	out.MissingMonthsCount = len(timelineMonths) - len(validValues)
	out.LatestMonthVolume = latestVal

	if out.ValidMonthsCount > 0 {
		avg := round1(sumVal / float64(out.ValidMonthsCount))
		out.AvgMonthlySearches = &avg
	}

	// ۴. محاسبه ضریب تعدیل حجم پایه (Volume-Damped Growth)
	// جلوگیری از رشدهای کاذب روی حجم‌های بسیار ناچیز (مثلاً 10 به 30 = +200%)
	baseRef := 0.0
	if out.AvgMonthlySearches != nil {
		baseRef = *out.AvgMonthlySearches
	}
	minBase := a.cfg.MinBaseVolumeForFullGrow
	if out.DataNature == string(common.DataNatureRelativeIndex) {
		minBase = a.cfg.MinBaseRelativeForFull
	}
	damping := computeVolumeDamping(baseRef, minBase)
	out.BaseVolumeDampingFactor = round2(damping)

	// ۵. محاسبه QoQ (۳ ماه اخیر در برابر ۳ ماه پیش از آن) با نیاز به حداقل ۲ ماه معتبر در هر فصل
	qoq, qoqBase := computeQoQ(out.Series24M)
	if qoq != nil {
		out.QoQGrowthPct = qoq
		qoqDamp := computeVolumeDamping(qoqBase, minBase)
		adj := round1(*qoq * qoqDamp)
		out.AdjustedQoQGrowthPct = &adj
	}

	// ۶. محاسبه YoY (سالانه یا ۳ ماهه اخیر در برابر ۳ ماهه مشابه سال قبل)
	yoy, yoyBase := computeYoY(out.Series24M)
	if yoy != nil {
		out.YoYGrowthPct = yoy
		yoyDamp := computeVolumeDamping(yoyBase, minBase)
		adj := round1(*yoy * yoyDamp)
		out.AdjustedYoYGrowthPct = &adj
	}

	// ۷. محاسبه شیب خطی نرمال‌شده (Linear Regression Slope % per month) و پایداری تقاضا (CV)
	if out.ValidMonthsCount >= 3 {
		mean := sumVal / float64(out.ValidMonthsCount)
		if mean > 0 {
			slopeAbs := computeLinearSlope(validIndices, validValues)
			slopePct := round2((slopeAbs / mean) * 100.0)
			out.SlopePerMonthPct = &slopePct

			cv := computeCV(validValues, mean)
			cvRounded := round2(cv)
			out.CoefficientOfVariation = &cvRounded

			stab := math.Max(0, math.Min(100, 100.0*(1.0-math.Min(cv, 1.5)/1.5)))
			stabRounded := round1(stab)
			out.StabilityScore = &stabRounded
		}
	}

	// ۸. تشخیص فصلی بودن و ماه اوج (نیازمند حداقل ۱۲ ماه داده معتبر)
	detectSeasonalityAndPeak(&out, a.cfg)

	// ۹. تعیین جهت روند تقاضا (صعودی / نزولی / پایدار / داده ناکافی)
	classifyTrendDirection(&out, a.cfg)

	// ۱۰. محاسبه امتیاز اطمینان تحلیل روند (TrendConfidence 0..100)
	out.TrendConfidence = computeTrendConfidence(out, len(chosenSeries))

	// ۱۱. تولید نکات مثبت، ریسک‌ها و خلاصه فارسی شفاف
	buildTrendInsights(&out, minBase)

	return out
}

type sourceMetaKey struct {
	providerName string
	geoScope     string
	dataNature   common.DataNature
	unit         string
}

func selectBestConsistentKeywordSeries(list []analytics.ProductKeywordMonthlySeries) ([]analytics.ProductKeywordMonthlySeries, sourceMetaKey) {
	if len(list) == 0 {
		return nil, sourceMetaKey{}
	}

	grouped := make(map[sourceMetaKey][]analytics.ProductKeywordMonthlySeries)
	scores := make(map[sourceMetaKey]int)

	for _, item := range list {
		if item.DataStatus != common.DataStatusAvailable {
			continue
		}
		validPts := 0
		for _, mv := range item.MonthlyVolumes {
			if mv.DataStatus == common.DataStatusAvailable && mv.SearchVolume != nil {
				validPts++
			}
		}
		if validPts == 0 && item.AvgMonthlySearches == nil {
			continue
		}

		key := sourceMetaKey{
			providerName: item.ProviderName,
			geoScope:     item.GeoScope,
			dataNature:   item.DataNature,
			unit:         item.Unit,
		}
		grouped[key] = append(grouped[key], item)
		// اولویت با منبعی است که نقاط ماهانه واقعی بیشتری دارد (و سپس تعداد کلیدواژه بیشتر)
		scores[key] += validPts*10 + 1
	}

	var bestKey sourceMetaKey
	bestScore := -1
	for k, sc := range scores {
		if sc > bestScore || (sc == bestScore && k.providerName < bestKey.providerName) {
			bestScore = sc
			bestKey = k
		}
	}
	if bestScore < 0 {
		return nil, sourceMetaKey{}
	}
	return grouped[bestKey], bestKey
}

func selectBestRelativeTrend(list []analytics.TrendsSeriesView) *analytics.TrendsSeriesView {
	var best *analytics.TrendsSeriesView
	bestValid := 0
	for i := range list {
		if list[i].DataStatus != common.DataStatusAvailable {
			continue
		}
		valid := 0
		for _, pt := range list[i].Points {
			if pt.Value != nil {
				valid++
			}
		}
		if valid > bestValid {
			bestValid = valid
			best = &list[i]
		}
	}
	return best
}

func computeVolumeDamping(baseMonthlyAvg float64, minBaseVolume float64) float64 {
	if baseMonthlyAvg <= 0 || minBaseVolume <= 0 {
		return 0
	}
	if baseMonthlyAvg >= minBaseVolume {
		return 1.0
	}
	num := math.Log10(baseMonthlyAvg + 1.0)
	den := math.Log10(minBaseVolume + 1.0)
	if den <= 0 {
		return 1.0
	}
	ratio := num / den
	return math.Max(0, math.Min(1.0, ratio))
}

func computeQoQ(series []analytics.TrendMonthPoint) (*float64, float64) {
	n := len(series)
	if n < 6 {
		return nil, 0
	}

	recentAvg, recentCnt := averageValidSlice(series[n-3 : n])
	prevAvg, prevCnt := averageValidSlice(series[n-6 : n-3])
	if recentCnt < 2 || prevCnt < 2 || prevAvg <= 0 {
		return nil, 0
	}
	pct := round1(((recentAvg - prevAvg) / prevAvg) * 100.0)
	return &pct, prevAvg
}

func computeYoY(series []analytics.TrendMonthPoint) (*float64, float64) {
	n := len(series)
	if n < 15 {
		return nil, 0
	}

	// اگر حداقل ۱۸ ماه داده در پنجره ۲۴ ماهه داریم، میانگین ۱۲ ماه اخیر در برابر ۱۲ ماه قبل مقایسه می‌شود
	if n >= 24 {
		recent12Avg, recent12Cnt := averageValidSlice(series[n-12 : n])
		prev12Avg, prev12Cnt := averageValidSlice(series[n-24 : n-12])
		if recent12Cnt >= 9 && prev12Cnt >= 9 && prev12Avg > 0 {
			pct := round1(((recent12Avg - prev12Avg) / prev12Avg) * 100.0)
			return &pct, prev12Avg
		}
	}

	// حالت جایگزین معتبر: مقایسه ۳ ماه اخیر با دقیقاً همان ۳ ماه در سال قبل (نیازمند حداقل ۱۵ ماه پنجره)
	recent3Avg, recent3Cnt := averageValidSlice(series[n-3 : n])
	prevYear3Avg, prevYear3Cnt := averageValidSlice(series[n-15 : n-12])
	if recent3Cnt >= 2 && prevYear3Cnt >= 2 && prevYear3Avg > 0 {
		pct := round1(((recent3Avg - prevYear3Avg) / prevYear3Avg) * 100.0)
		return &pct, prevYear3Avg
	}
	return nil, 0
}

func averageValidSlice(slice []analytics.TrendMonthPoint) (float64, int) {
	sum := 0.0
	cnt := 0
	for _, pt := range slice {
		if pt.Value != nil {
			sum += *pt.Value
			cnt++
		}
	}
	if cnt == 0 {
		return 0, 0
	}
	return sum / float64(cnt), cnt
}

func computeLinearSlope(xs []float64, ys []float64) float64 {
	n := float64(len(xs))
	if n < 2 {
		return 0
	}
	var sumX, sumY, sumXY, sumXX float64
	for i := range xs {
		sumX += xs[i]
		sumY += ys[i]
		sumXY += xs[i] * ys[i]
		sumXX += xs[i] * xs[i]
	}
	den := n*sumXX - sumX*sumX
	if den == 0 {
		return 0
	}
	return (n*sumXY - sumX*sumY) / den
}

func computeCV(values []float64, mean float64) float64 {
	if len(values) < 2 || mean <= 0 {
		return 0
	}
	sumSq := 0.0
	for _, v := range values {
		d := v - mean
		sumSq += d * d
	}
	stddev := math.Sqrt(sumSq / float64(len(values)))
	return stddev / mean
}

func detectSeasonalityAndPeak(out *analytics.ProductTrendAnalysis, cfg Config) {
	if out.ValidMonthsCount < 12 {
		out.SeasonalityStatus = string(common.SeasonalityInsufficient)
		// حتی اگر فصلی بودن قابل تشخیص نباشد، ماه بیشینه صرفاً به عنوان اوج مشاهده‌شده علامت‌گذاری می‌شود
		markMaxPoint(out)
		return
	}

	validVals := make([]float64, 0, out.ValidMonthsCount)
	maxIdx := -1
	maxVal := -1.0
	for i, pt := range out.Series24M {
		if pt.Value != nil {
			validVals = append(validVals, *pt.Value)
			if *pt.Value > maxVal {
				maxVal = *pt.Value
				maxIdx = i
			}
		}
	}
	if maxIdx < 0 || len(validVals) < 12 {
		out.SeasonalityStatus = string(common.SeasonalityInsufficient)
		return
	}

	out.Series24M[maxIdx].IsPeak = true
	out.PeakMonth = out.Series24M[maxIdx].YearMonth
	out.PeakMonthLabelFA = formatShortPersianMonthLabel(out.PeakMonth)

	med := computeMedian(validVals)
	if med > 0 {
		ratio := round2(maxVal / med)
		out.PeakToMedianRatio = &ratio

		cvVal := 0.0
		if out.CoefficientOfVariation != nil {
			cvVal = *out.CoefficientOfVariation
		}

		// بررسی تکرار ماه اوج در ۲ سال در صورت وجود حداقل ۲۰ ماه داده
		recurringPeak := false
		if out.ValidMonthsCount >= 20 {
			recurringPeak = hasRecurringCalendarPeak(out.Series24M)
		}

		if (ratio >= cfg.SeasonalPeakToMedianRatio && cvVal >= cfg.SeasonalMinCV) || (recurringPeak && ratio >= 1.35) {
			out.SeasonalityStatus = string(common.SeasonalitySeasonal)
		} else {
			out.SeasonalityStatus = string(common.SeasonalityNonSeasonal)
		}
	} else {
		out.SeasonalityStatus = string(common.SeasonalityInsufficient)
	}
}

func markMaxPoint(out *analytics.ProductTrendAnalysis) {
	maxIdx := -1
	maxVal := -1.0
	for i, pt := range out.Series24M {
		if pt.Value != nil && *pt.Value > maxVal {
			maxVal = *pt.Value
			maxIdx = i
		}
	}
	if maxIdx >= 0 {
		out.Series24M[maxIdx].IsPeak = true
		out.PeakMonth = out.Series24M[maxIdx].YearMonth
		out.PeakMonthLabelFA = formatShortPersianMonthLabel(out.PeakMonth)
	}
}

func hasRecurringCalendarPeak(series []analytics.TrendMonthPoint) bool {
	if len(series) < 20 {
		return false
	}
	firstHalf := series[:len(series)/2]
	secondHalf := series[len(series)/2:]

	m1 := maxCalendarMonth(firstHalf)
	m2 := maxCalendarMonth(secondHalf)
	if m1 == 0 || m2 == 0 {
		return false
	}
	diff := m1 - m2
	if diff < 0 {
		diff = -diff
	}
	// همسان بودن ماه اوج (یا اختلاف حداکثر ۱ ماه مثل آذر/دی) در دو سال پیاپی
	return diff <= 1 || diff == 11
}

func maxCalendarMonth(slice []analytics.TrendMonthPoint) int {
	bestVal := -1.0
	bestMonth := 0
	for _, pt := range slice {
		if pt.Value != nil && *pt.Value > bestVal {
			bestVal = *pt.Value
			parts := strings.Split(pt.YearMonth, "-")
			if len(parts) == 2 {
				bestMonth, _ = strconv.Atoi(parts[1])
			}
		}
	}
	return bestMonth
}

func classifyTrendDirection(out *analytics.ProductTrendAnalysis, cfg Config) {
	if out.ValidMonthsCount < 3 {
		out.TrendDirection = string(common.TrendInsufficientData)
		return
	}

	// ترکیب وزن‌دار رشد تعدیل‌شده (QoQ و YoY) + شیب خطی نرمال‌شده
	var signal float64
	hasSignal := false

	switch {
	case out.AdjustedQoQGrowthPct != nil && out.AdjustedYoYGrowthPct != nil:
		signal = 0.55*(*out.AdjustedQoQGrowthPct) + 0.45*(*out.AdjustedYoYGrowthPct)
		hasSignal = true
	case out.AdjustedQoQGrowthPct != nil:
		signal = *out.AdjustedQoQGrowthPct
		hasSignal = true
	case out.AdjustedYoYGrowthPct != nil:
		signal = *out.AdjustedYoYGrowthPct
		hasSignal = true
	case out.SlopePerMonthPct != nil:
		// تبدیل شیب ماهانه تعدیل‌شده به مقیاس فصلی (۳ ماهه)
		signal = (*out.SlopePerMonthPct) * 3.0 * out.BaseVolumeDampingFactor
		hasSignal = true
	}

	if !hasSignal {
		out.TrendDirection = string(common.TrendInsufficientData)
		return
	}

	switch {
	case signal >= cfg.RisingThresholdPct:
		out.TrendDirection = string(common.TrendRising)
	case signal <= cfg.FallingThresholdPct:
		out.TrendDirection = string(common.TrendFalling)
	default:
		out.TrendDirection = string(common.TrendStable)
	}
}

func computeTrendConfidence(out analytics.ProductTrendAnalysis, keywordCount int) float64 {
	if out.ValidMonthsCount == 0 {
		return 0
	}
	// ۶۰ امتیاز برای پوشش ۲۴ ماهه، ۲۰ امتیاز برای تعداد کلیدواژه هم‌منبع، ۲۰ امتیاز برای حجم پایه قابل اتکا
	coverageScore := (float64(out.ValidMonthsCount) / float64(out.TotalWindowMonths)) * 60.0
	kwScore := math.Min(20.0, float64(keywordCount)*5.0)
	baseScore := out.BaseVolumeDampingFactor * 20.0
	return round1(math.Min(100.0, coverageScore+kwScore+baseScore))
}

func buildTrendInsights(out *analytics.ProductTrendAnalysis, minBase float64) {
	switch out.TrendDirection {
	case string(common.TrendRising):
		out.PositiveSignals = append(out.PositiveSignals, "روند تقاضای محصول در بازه بررسی‌شده صعودی است.")
	case string(common.TrendStable):
		out.PositiveSignals = append(out.PositiveSignals, "تقاضای محصول پایدار و بدون افت شدید بوده است.")
	case string(common.TrendFalling):
		out.RiskSignals = append(out.RiskSignals, "روند تقاضا نزولی است؛ پیش از افزایش موجودی علت افت را بررسی کنید.")
	default:
		out.RiskSignals = append(out.RiskSignals, "تعداد ماه‌های دارای داده معتبر برای تشخیص قطعی جهت روند کافی نیست.")
	}

	if out.AdjustedQoQGrowthPct != nil {
		if *out.AdjustedQoQGrowthPct >= 10 {
			out.PositiveSignals = append(out.PositiveSignals, fmt.Sprintf("رشد فصلی تعدیل‌شده (QoQ): +%.1f٪ (خام: %.1f٪).", *out.AdjustedQoQGrowthPct, *out.QoQGrowthPct))
		} else if *out.AdjustedQoQGrowthPct <= -10 {
			out.RiskSignals = append(out.RiskSignals, fmt.Sprintf("افت فصلی تعدیل‌شده (QoQ): %.1f٪.", *out.AdjustedQoQGrowthPct))
		}
	}

	if out.AdjustedYoYGrowthPct != nil {
		if *out.AdjustedYoYGrowthPct >= 10 {
			out.PositiveSignals = append(out.PositiveSignals, fmt.Sprintf("رشد سالانه تعدیل‌شده (YoY): +%.1f٪ (خام: %.1f٪).", *out.AdjustedYoYGrowthPct, *out.YoYGrowthPct))
		} else if *out.AdjustedYoYGrowthPct <= -10 {
			out.RiskSignals = append(out.RiskSignals, fmt.Sprintf("افت سالانه تعدیل‌شده (YoY): %.1f٪.", *out.AdjustedYoYGrowthPct))
		}
	}

	if out.BaseVolumeDampingFactor < 0.75 && out.AvgMonthlySearches != nil {
		out.RiskSignals = append(out.RiskSignals, fmt.Sprintf("حجم پایه پایین است (%.0f کمتر از آستانه %.0f)؛ ضریب تعدیل %.2f برای جلوگیری از رشد کاذب اعمال شد.", *out.AvgMonthlySearches, minBase, out.BaseVolumeDampingFactor))
	}

	if out.SeasonalityStatus == string(common.SeasonalitySeasonal) {
		out.RiskSignals = append(out.RiskSignals, fmt.Sprintf("تقاضای این محصول فصلی است (اوج ثبت‌شده: %s)؛ تامین موجودی باید پیش از فصل اوج برنامه‌ریزی شود.", out.PeakMonthLabelFA))
	} else if out.SeasonalityStatus == string(common.SeasonalityNonSeasonal) {
		out.PositiveSignals = append(out.PositiveSignals, "محصول فصلی نیست و در طول سال تقاضای مستمر دارد.")
	}

	if out.MissingMonthsCount > 0 {
		out.RiskSignals = append(out.RiskSignals, fmt.Sprintf("%d ماه از بازه ۲۴ ماهه فاقد داده است و بدون ساخت عدد جعلی خالی نمایش داده می‌شود.", out.MissingMonthsCount))
	}

	if out.StabilityScore != nil && *out.StabilityScore >= 70 {
		out.PositiveSignals = append(out.PositiveSignals, fmt.Sprintf("پایداری تقاضا مطلوب است (امتیاز پایداری: %.0f از ۱۰۰).", *out.StabilityScore))
	}

	out.SummaryText = fmt.Sprintf(
		"تحلیل بر پایه %d ماه داده معتبر از منبع %s (%s) — جهت روند: %s | وضعیت فصلی: %s | اطمینان داده: %.0f٪.",
		out.ValidMonthsCount,
		out.ProviderName,
		out.GeoScope,
		translateTrendDirectionFA(out.TrendDirection),
		translateSeasonalityFA(out.SeasonalityStatus),
		out.TrendConfidence,
	)
}

func translateTrendDirectionFA(dir string) string {
	switch dir {
	case string(common.TrendRising):
		return "صعودی"
	case string(common.TrendFalling):
		return "نزولی"
	case string(common.TrendStable):
		return "پایدار"
	default:
		return "داده ناکافی"
	}
}

func translateSeasonalityFA(st string) string {
	switch st {
	case string(common.SeasonalitySeasonal):
		return "فصلی"
	case string(common.SeasonalityNonSeasonal):
		return "غیرفصلی (مستمر)"
	default:
		return "داده ناکافی"
	}
}

func computeMedian(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2.0
}

func normalizeYearMonth(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 7 && trimmed[4] == '-' {
		y, err1 := strconv.Atoi(trimmed[0:4])
		m, err2 := strconv.Atoi(trimmed[5:7])
		if err1 == nil && err2 == nil && y >= 2000 && y <= 2100 && m >= 1 && m <= 12 {
			return fmt.Sprintf("%04d-%02d", y, m)
		}
	}
	return ""
}

func findLatestYearMonth(m map[string]float64) string {
	latest := ""
	for ym := range m {
		if ym > latest {
			latest = ym
		}
	}
	return latest
}

func buildMonthWindow(endYM string, windowMonths int) []string {
	parts := strings.Split(endYM, "-")
	if len(parts) != 2 {
		return nil
	}
	y, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	endTime := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)

	out := make([]string, windowMonths)
	for i := 0; i < windowMonths; i++ {
		t := endTime.AddDate(0, -(windowMonths - 1 - i), 0)
		out[i] = t.Format("2006-01")
	}
	return out
}

var gregorianToShortFA = map[int]string{
	1:  "ژانویه",
	2:  "فوریه",
	3:  "مارس",
	4:  "آوریل",
	5:  "مه",
	6:  "ژوئن",
	7:  "ژوئیه",
	8:  "اوت",
	9:  "سپتامبر",
	10: "اکتبر",
	11: "نوامبر",
	12: "دسامبر",
}

func formatShortPersianMonthLabel(ym string) string {
	parts := strings.Split(ym, "-")
	if len(parts) != 2 {
		return ym
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return ym
	}
	name := gregorianToShortFA[m]
	if name == "" {
		return ym
	}
	return fmt.Sprintf("%s %s", name, parts[0])
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }