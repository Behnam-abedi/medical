package market_intelligence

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

// Analyzer موتور تشخیص فرصت‌های واقعی بازار و تحلیل مقایسه‌ای ۲ تا ۱۰ محصول است.
type Analyzer struct{}

// New نمونه جدیدی از موتور هوش بازار می‌سازد.
func New() *Analyzer {
	return &Analyzer{}
}

// DetectOpportunities محصولات امتیازدهی‌شده با اطمینان داده معتبر را بررسی و فرصت‌های واقعی را استخراج می‌کند.
// قانون سخت‌گیرانه: محصولات فاقد DemandScore یا با DataConfidence زیر minConfidence هرگز وارد فهرست فرصت‌ها نمی‌شوند.
func (a *Analyzer) DetectOpportunities(
	items []analytics.RankedProductItem,
	minConfidence float64,
	now time.Time,
) []analytics.MarketOpportunityItem {
	if minConfidence <= 0 {
		minConfidence = 40
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	opportunities := make([]analytics.MarketOpportunityItem, 0)

	for _, item := range items {
		if item.DemandScore == nil || item.DataConfidence < minConfidence {
			continue
		}

		demand := *item.DemandScore
		bizScore := demand
		if item.BusinessOpportunityScore != nil {
			bizScore = *item.BusinessOpportunityScore
		}
		vol := int64(0)
		if item.AvgMonthlySearches != nil {
			vol = *item.AvgMonthlySearches
		}
		comp := strings.ToLower(strings.TrimSpace(item.Competition))
		bestGrowth := pickPrimaryGrowth(item.QoQGrowthPct, item.YoYGrowthPct)

		// ۱. شکاف عرضه: تقاضای قابل توجه در بازار اما محصول در منابع فعلی ناموجود است
		if item.StockStatus == "out_of_stock" && demand >= 55 && vol >= 200 {
			score := clamp100(0.45*bizScore + 0.35*demand + 20.0)
			signals := []string{
				fmt.Sprintf("امتیاز تقاضا %.1f از ۱۰۰ با میانگین %d جستجوی ماهانه", demand, vol),
				"وضعیت فعلی در منبع: ناموجود (شکاف عرضه و فرصت تأمین)",
			}
			if bestGrowth != nil && *bestGrowth > 0 {
				signals = append(signals, fmt.Sprintf("رشد تعدیل‌شده مثبت: %+.1f٪", *bestGrowth))
			}
			opportunities = append(opportunities, analytics.MarketOpportunityItem{
				Product:              item,
				OpportunityType:      analytics.OpportunitySupplyGap,
				OpportunityTypeLabel: OpportunityTypeLabelFA(analytics.OpportunitySupplyGap),
				OpportunityScore:     round1(score),
				PriorityLevel:        classifyPriority(score),
				MatchedSignals:       signals,
				ActionHint:           "تأمین فوری موجودی و بررسی تأمین‌کننده جایگزین برای جذب تقاضای بی‌پاسخ بازار.",
			})
		}

		// ۲. تقاضای بالا با رقابت تبلیغاتی پایین
		if demand >= 65 && comp == "low" && vol >= 300 {
			score := clamp100(0.50*bizScore + 0.35*demand + 15.0)
			signals := []string{
				fmt.Sprintf("تقاضای قوی (نمره %.1f و %d جستجو/ماه)", demand, vol),
				"رقابت تبلیغاتی پایین (هزینه جذب مشتری کمتر)",
			}
			if item.SeasonalityStatus == common.SeasonalityNonSeasonal {
				signals = append(signals, "تقاضای مستمر و غیرفصلی در طول سال")
			}
			opportunities = append(opportunities, analytics.MarketOpportunityItem{
				Product:              item,
				OpportunityType:      analytics.OpportunityHighDemandLowComp,
				OpportunityTypeLabel: OpportunityTypeLabelFA(analytics.OpportunityHighDemandLowComp),
				OpportunityScore:     round1(score),
				PriorityLevel:        classifyPriority(score),
				MatchedSignals:       signals,
				ActionHint:           "اولویت بالا برای سرمایه‌گذاری محتوایی، سئو و تبلیغات جستجو به دلیل رقابت کم.",
			})
		}

		// ۳. رشد سریع و معنادار (تعدیل‌شده بر پایه حجم پایه)
		if item.TrendDirection == common.TrendRising && bestGrowth != nil && *bestGrowth >= 15.0 && vol >= 200 {
			growthBoost := math.Min(25.0, *bestGrowth*0.6)
			score := clamp100(0.45*bizScore + 0.35*demand + growthBoost)
			signals := []string{
				fmt.Sprintf("روند صعودی تاییدشده با رشد تعدیل‌شده %+.1f٪", *bestGrowth),
				fmt.Sprintf("حجم پایه قابل اتکا (%d جستجوی ماهانه) و اطمینان داده %.0f٪", vol, item.DataConfidence),
			}
			opportunities = append(opportunities, analytics.MarketOpportunityItem{
				Product:              item,
				OpportunityType:      analytics.OpportunityFastRising,
				OpportunityTypeLabel: OpportunityTypeLabelFA(analytics.OpportunityFastRising),
				OpportunityScore:     round1(score),
				PriorityLevel:        classifyPriority(score),
				MatchedSignals:       signals,
				ActionHint:           "افزایش تدریجی موجودی و رصد ماهانه برای بهره‌برداری پیش از اشباع بازار.",
			})
		}

		// ۴. حاشیه سود واقعی بالا همراه با تقاضای سالم
		if item.ProfitMarginPct != nil && *item.ProfitMarginPct >= 25.0 && demand >= 55 &&
			item.TrendDirection != common.TrendFalling {
			marginBoost := math.Min(22.0, (*item.ProfitMarginPct-20.0)*0.8)
			score := clamp100(0.50*bizScore + 0.30*demand + marginBoost)
			signals := []string{
				fmt.Sprintf("حاشیه سود واقعی ثبت‌شده: %.1f٪", *item.ProfitMarginPct),
				fmt.Sprintf("امتیاز تقاضا %.1f و امتیاز فرصت تجاری %.1f از ۱۰۰", demand, bizScore),
			}
			opportunities = append(opportunities, analytics.MarketOpportunityItem{
				Product:              item,
				OpportunityType:      analytics.OpportunityHighMarginGrowth,
				OpportunityTypeLabel: OpportunityTypeLabelFA(analytics.OpportunityHighMarginGrowth),
				OpportunityScore:     round1(score),
				PriorityLevel:        classifyPriority(score),
				MatchedSignals:       signals,
				ActionHint:           "تمرکز بر فروش مستقیم و کمپین‌های هدفمند به دلیل بازگشت سرمایه جذاب.",
			})
		}

		// ۵. فرصت فصلی با ماه اوج نزدیک (۱ تا ۳ ماه آینده)
		if item.SeasonalityStatus == common.SeasonalitySeasonal && item.PeakMonth != "" && demand >= 50 {
			monthsUntil := monthsUntilCalendarPeak(item.PeakMonth, now)
			if monthsUntil >= 1 && monthsUntil <= 3 {
				score := clamp100(0.45*bizScore + 0.35*demand + 14.0)
				signals := []string{
					fmt.Sprintf("محصول فصلی با ماه اوج %s (حدود %d ماه تا فصل اوج)", item.PeakMonth, monthsUntil),
					fmt.Sprintf("امتیاز تقاضا %.1f از ۱۰۰ (اطمینان %.0f٪)", demand, item.DataConfidence),
				}
				opportunities = append(opportunities, analytics.MarketOpportunityItem{
					Product:              item,
					OpportunityType:      analytics.OpportunitySeasonalUpcoming,
					OpportunityTypeLabel: OpportunityTypeLabelFA(analytics.OpportunitySeasonalUpcoming),
					OpportunityScore:     round1(score),
					PriorityLevel:        classifyPriority(score),
					MatchedSignals:       signals,
					ActionHint:           "زمان مناسب برای پیش‌خرید و تکمیل انبار پیش از شروع موج فصلی.",
				})
			}
		}
	}

	sort.Slice(opportunities, func(i, j int) bool {
		if opportunities[i].OpportunityScore != opportunities[j].OpportunityScore {
			return opportunities[i].OpportunityScore > opportunities[j].OpportunityScore
		}
		if opportunities[i].Product.DataConfidence != opportunities[j].Product.DataConfidence {
			return opportunities[i].Product.DataConfidence > opportunities[j].Product.DataConfidence
		}
		return opportunities[i].Product.ProductID < opportunities[j].Product.ProductID
	})

	return opportunities
}

// BuildComparisonResult خروجی مقایسه گروهی ۲ تا ۱۰ محصول را با کنترل همسانی منابع و محور زمانی واحد می‌سازد.
func (a *Analyzer) BuildComparisonResult(items []analytics.ComparedProductItem) analytics.ProductComparisonResult {
	res := analytics.ProductComparisonResult{
		ProductCount:  len(items),
		UnifiedMonths: make([]string, 0),
		Items:         items,
	}

	var (
		refProvider   string
		refGeo        string
		refNature     string
		withTrendCnt  int
		comparableOK  = true
		mismatchNote  string
		monthSet      = make(map[string]struct{})
		bestDemandVal = -1.0
		bestBizVal    = -1.0
		bestGrowVal   = -1e9
		bestMarginVal = -1e9
		bestVolVal    = int64(-1)
	)

	for _, it := range items {
		pid := it.Product.ProductID

		if it.Product.DemandScore != nil && *it.Product.DemandScore > bestDemandVal {
			bestDemandVal = *it.Product.DemandScore
			v := pid
			res.Highlights.BestDemandProductID = &v
		}
		if it.Product.BusinessOpportunityScore != nil && *it.Product.BusinessOpportunityScore > bestBizVal {
			bestBizVal = *it.Product.BusinessOpportunityScore
			v := pid
			res.Highlights.BestOpportunityProductID = &v
		}
		if g := pickPrimaryGrowth(it.Product.QoQGrowthPct, it.Product.YoYGrowthPct); g != nil && *g > bestGrowVal {
			bestGrowVal = *g
			v := pid
			res.Highlights.FastestGrowingProductID = &v
		}
		if it.Product.ProfitMarginPct != nil && *it.Product.ProfitMarginPct > bestMarginVal {
			bestMarginVal = *it.Product.ProfitMarginPct
			v := pid
			res.Highlights.BestMarginProductID = &v
		}
		if it.Product.AvgMonthlySearches != nil && *it.Product.AvgMonthlySearches > bestVolVal {
			bestVolVal = *it.Product.AvgMonthlySearches
			v := pid
			res.Highlights.HighestVolumeProductID = &v
		}

		if it.Trend.DataStatus == string(common.DataStatusAvailable) && len(it.Trend.Series24M) > 0 {
			withTrendCnt++
			for _, pt := range it.Trend.Series24M {
				monthSet[pt.YearMonth] = struct{}{}
			}

			if refProvider == "" {
				refProvider = it.Trend.ProviderName
				refGeo = it.Trend.GeoScope
				refNature = it.Trend.DataNature
			} else if it.Trend.ProviderName != refProvider || it.Trend.GeoScope != refGeo || it.Trend.DataNature != refNature {
				comparableOK = false
				mismatchNote = fmt.Sprintf(
					"منبع یا محدوده جغرافیایی داده‌های سری زمانی یکسان نیست (%s/%s در برابر %s/%s)؛ مقایسه مستقیم روی یک محور عمودی واحد مجاز نیست.",
					refProvider, refGeo, it.Trend.ProviderName, it.Trend.GeoScope,
				)
			}
		}
	}

	months := make([]string, 0, len(monthSet))
	for ym := range monthSet {
		months = append(months, ym)
	}
	sort.Strings(months)
	res.UnifiedMonths = months

	switch {
	case withTrendCnt == 0:
		res.TrendChartComparable = false
		res.ComparabilityNote = "هیچ‌یک از محصولات انتخاب‌شده هنوز سری ماهانه ثبت‌شده برای نمودار مقایسه‌ای ندارند."
	case withTrendCnt == 1:
		res.TrendChartComparable = true
		res.ComparabilityNote = fmt.Sprintf("فقط ۱ محصول دارای سری ماهانه از منبع %s (%s) است؛ سایر محصولات بدون داده‌سازی خالی نمایش داده می‌شوند.", refProvider, refGeo)
	case !comparableOK:
		res.TrendChartComparable = false
		res.ComparabilityNote = mismatchNote
	default:
		res.TrendChartComparable = true
		res.ComparabilityNote = fmt.Sprintf("تمام %d محصول دارای داده از منبع واحد %s (%s) هستند؛ مقایسه نمودار ۲۴ ماهه معتبر است.", withTrendCnt, refProvider, refGeo)
	}

	return res
}

// OpportunityTypeLabelFA عنوان فارسی هر نوع فرصت بازار را برمی‌گرداند.
func OpportunityTypeLabelFA(t string) string {
	switch t {
	case analytics.OpportunityHighDemandLowComp:
		return "تقاضای بالا با رقابت کم"
	case analytics.OpportunityFastRising:
		return "رشد سریع تقاضا"
	case analytics.OpportunitySupplyGap:
		return "شکاف عرضه (ناموجود پرتقاضا)"
	case analytics.OpportunityHighMarginGrowth:
		return "حاشیه سود جذاب"
	case analytics.OpportunitySeasonalUpcoming:
		return "فرصت فصلی نزدیک"
	default:
		return t
	}
}

func pickPrimaryGrowth(qoq *float64, yoy *float64) *float64 {
	if qoq != nil {
		return qoq
	}
	return yoy
}

func monthsUntilCalendarPeak(peakYM string, now time.Time) int {
	parts := strings.Split(strings.TrimSpace(peakYM), "-")
	if len(parts) != 2 {
		return -1
	}
	peakMonth, err := strconv.Atoi(parts[1])
	if err != nil || peakMonth < 1 || peakMonth > 12 {
		return -1
	}
	curMonth := int(now.Month())
	diff := peakMonth - curMonth
	if diff < 0 {
		diff += 12
	}
	return diff
}

func classifyPriority(score float64) string {
	switch {
	case score >= 75:
		return "high"
	case score >= 58:
		return "medium"
	default:
		return "watch"
	}
}

func clamp100(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}