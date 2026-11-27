package brand_analyzer

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/utils/textutil"
)

// BrandProfile مشخصات استاندارد یک برند تجهیزات پزشکی.
type BrandProfile struct {
	CanonicalEN string
	CanonicalFA string
	Aliases     []string
}

var knownMedicalBrands = []BrandProfile{
	{CanonicalEN: "Omron", CanonicalFA: "امرن", Aliases: []string{"omron", "امرن", "عمرون", "امران"}},
	{CanonicalEN: "Beurer", CanonicalFA: "بیورر", Aliases: []string{"beurer", "بیورر", "بورر"}},
	{CanonicalEN: "Microlife", CanonicalFA: "میکرولایف", Aliases: []string{"microlife", "میکرولایف", "مایکرولایف"}},
	{CanonicalEN: "Rossmax", CanonicalFA: "روسماکس", Aliases: []string{"rossmax", "روسماکس", "روسمکس"}},
	{CanonicalEN: "Yuwell", CanonicalFA: "یوول", Aliases: []string{"yuwell", "یوول", "یو ول"}},
	{CanonicalEN: "ZenithMed", CanonicalFA: "زنیت مد", Aliases: []string{"zenithmed", "zenith med", "زنیت مد", "زنیتمد"}},
	{CanonicalEN: "Littmann", CanonicalFA: "لیتمن", Aliases: []string{"littmann", "لیتمن", "لیت مان"}},
	{CanonicalEN: "Riester", CanonicalFA: "ریستر", Aliases: []string{"riester", "ریستر"}},
	{CanonicalEN: "Accu-Chek", CanonicalFA: "آکیوچک", Aliases: []string{"accu-chek", "accuchek", "accu chek", "اکیوچک", "آکیوچک"}},
	{CanonicalEN: "GlucoCard", CanonicalFA: "گلوکوکارت", Aliases: []string{"glucocard", "گلوکوکارت", "گلوکوکارد"}},
	{CanonicalEN: "EasyGluco", CanonicalFA: "ایزی گلوکو", Aliases: []string{"easygluco", "ایزی گلوکو"}},
	{CanonicalEN: "Citizen", CanonicalFA: "سیتیزن", Aliases: []string{"citizen", "سیتیزن"}},
	{CanonicalEN: "B.Well", CanonicalFA: "بی ول", Aliases: []string{"b.well", "bwell", "بی ول"}},
	{CanonicalEN: "Welch Allyn", CanonicalFA: "ولش آلن", Aliases: []string{"welch allyn", "ولش الن", "ولش آلن"}},
	{CanonicalEN: "Longfian", CanonicalFA: "لانگفیان", Aliases: []string{"longfian", "لانگفیان"}},
	{CanonicalEN: "Nidek", CanonicalFA: "نایدک", Aliases: []string{"nidek", "نایدک"}},
	{CanonicalEN: "ChoiceMMed", CanonicalFA: "چویس مد", Aliases: []string{"choicemmed", "چویس مد", "چویسمد"}},
	{CanonicalEN: "Jumper", CanonicalFA: "جامپر", Aliases: []string{"jumper", "جامپر"}},
	{CanonicalEN: "Apex", CanonicalFA: "اپکس", Aliases: []string{"apex", "اپکس"}},
	{CanonicalEN: "Empex", CanonicalFA: "امپکس", Aliases: []string{"empex", "امپکس"}},
	{CanonicalEN: "Saadat", CanonicalFA: "سعادت", Aliases: []string{"saadat", "سعادت"}},
	{CanonicalEN: "Soha", CanonicalFA: "سها", Aliases: []string{"soha", "سها"}},
}

type familyBrandsRule struct {
	triggers []string
	brands   []string
}

// نگاشت خانواده‌های اصلی تجهیزات پزشکی به برندهای شناخته‌شده بازار ایران.
var productFamilyBrands = []familyBrandsRule{
	{
		triggers: []string{"فشارسنج", "فشار سنج", "فشار خون", "فشارخون"},
		brands:   []string{"Omron", "Beurer", "Microlife", "Rossmax", "Citizen", "B.Well"},
	},
	{
		triggers: []string{"اکسیمتر", "اکسی متر", "پالس اکسیمتر"},
		brands:   []string{"Beurer", "ChoiceMMed", "Jumper", "Rossmax", "Yuwell"},
	},
	{
		triggers: []string{"تب سنج", "تبسنج", "دماسنج", "ترمومتر"},
		brands:   []string{"Beurer", "Microlife", "Rossmax", "B.Well", "Jumper"},
	},
	{
		triggers: []string{"قند خون", "قندخون", "گلوکومتر"},
		brands:   []string{"Accu-Chek", "GlucoCard", "EasyGluco", "Empex", "Beurer"},
	},
	{
		triggers: []string{"اکسیژن ساز", "اکسیژنساز"},
		brands:   []string{"Yuwell", "Longfian", "Nidek", "ZenithMed", "Apex"},
	},
	{
		triggers: []string{"نبولایزر", "نبیولایزر"},
		brands:   []string{"Omron", "Beurer", "Microlife", "Rossmax", "Yuwell"},
	},
	{
		triggers: []string{"گوشی پزشکی", "استتوسکوپ", "گوشی معاینه"},
		brands:   []string{"Littmann", "Riester", "Welch Allyn"},
	},
	{
		triggers: []string{"تشک مواج", "تشکمواج"},
		brands:   []string{"ZenithMed", "Apex", "Yuwell", "Rossmax"},
	},
	{
		triggers: []string{"ساکشن"},
		brands:   []string{"Yuwell", "ZenithMed", "Apex", "Saadat"},
	},
	{
		triggers: []string{"بخور سرد", "بخور گرم", "رطوبت ساز"},
		brands:   []string{"Beurer", "ZenithMed", "Empex", "B.Well"},
	},
}

// Analyzer موتور محاسباتی تحلیل برندها، سنجش رشد، قابلیت مقایسه سهم تقاضا و پیشنهاد مبتنی بر داده است.
type Analyzer struct{}

// New نمونه جدید موتور تحلیل برندها را می‌سازد.
func New() *Analyzer {
	return &Analyzer{}
}

// LookupPersianName نام فارسی استاندارد برند را در صورت وجود برمی‌گرداند.
func LookupPersianName(brandName string) string {
	norm := textutil.NormalizePersian(brandName)
	for _, bp := range knownMedicalBrands {
		if textutil.NormalizePersian(bp.CanonicalEN) == norm || textutil.NormalizePersian(bp.CanonicalFA) == norm {
			return bp.CanonicalFA
		}
		for _, a := range bp.Aliases {
			if textutil.NormalizePersian(a) == norm {
				return bp.CanonicalFA
			}
		}
	}
	return ""
}

// CanonicalizeBrand نام برند ورودی (فارسی یا انگلیسی) را به نام استاندارد تبدیل می‌کند.
func CanonicalizeBrand(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	norm := textutil.NormalizePersian(trimmed)
	for _, bp := range knownMedicalBrands {
		if textutil.NormalizePersian(bp.CanonicalEN) == norm || textutil.NormalizePersian(bp.CanonicalFA) == norm {
			return bp.CanonicalEN
		}
		for _, a := range bp.Aliases {
			if textutil.NormalizePersian(a) == norm {
				return bp.CanonicalEN
			}
		}
	}
	return trimmed
}

// IdentifyRelatedBrands برندهای مرتبط با یک محصول را از سه منبع (برند محصول، نام محصول، خانواده محصول و برندهای هم‌دسته در کاتالوگ) استخراج می‌کند.
func (a *Analyzer) IdentifyRelatedBrands(in analytics.ProductBrandInput) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)

	addBrand := func(raw string) {
		canonical := CanonicalizeBrand(raw)
		if canonical == "" {
			return
		}
		key := strings.ToLower(textutil.NormalizePersian(canonical))
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		out = append(out, canonical)
	}

	// ۱. برند ثبت‌شده خود محصول
	addBrand(in.ProductBrand)

	// ۲. تشخیص برند از متن نام محصول
	normName := textutil.NormalizePersian(in.ProductName)
	padded := " " + normName + " "
	for _, bp := range knownMedicalBrands {
		for _, alias := range bp.Aliases {
			na := textutil.NormalizePersian(alias)
			if na != "" && strings.Contains(padded, " "+na+" ") {
				addBrand(bp.CanonicalEN)
				break
			}
		}
	}

	// ۳. برندهای مرتبط با خانواده تجهیزات پزشکی (مثلاً فشارسنج -> Omron, Beurer, Microlife, Rossmax)
	for _, rule := range productFamilyBrands {
		for _, trig := range rule.triggers {
			if strings.Contains(normName, textutil.NormalizePersian(trig)) {
				for _, b := range rule.brands {
					addBrand(b)
				}
				break
			}
		}
	}

	// ۴. برندهای موجود در همان دسته‌بندی درون کاتالوگ واقعی کاربر
	for _, cb := range in.CatalogBrands {
		addBrand(cb)
	}

	// ۵. برندهایی که کلیدواژه برندی متصل به این محصول دارند
	for k := range in.BrandKeywordMap {
		addBrand(k)
	}

	return out
}

// AnalyzeProduct برای تمام برندهای مرتبط با یک محصول، رکوردهای قابل ذخیره در brand_metrics_history و نمای مقایسه تولید می‌کند.
func (a *Analyzer) AnalyzeProduct(in analytics.ProductBrandInput, now time.Time) ([]analytics.BrandMetricHistory, analytics.BrandComparisonResult) {
	if now.IsZero() {
		now = time.Now().UTC()
	}

	brands := a.IdentifyRelatedBrands(in)
	items := make([]analytics.BrandAnalysisItem, 0, len(brands))
	historyRecords := make([]analytics.BrandMetricHistory, 0, len(brands))

	for _, brandName := range brands {
		normKey := strings.ToLower(textutil.NormalizePersian(brandName))
		kwMetrics := in.BrandKeywordMap[normKey]

		item, histRec := evaluateSingleBrand(in.ProductID, brandName, kwMetrics, now)
		items = append(items, item)
		historyRecords = append(historyRecords, histRec)
	}

	comp := BuildBrandComparison(
		fmt.Sprintf("مقایسه برندهای مرتبط با «%s»", in.ProductName),
		&in.ProductID,
		items,
	)

	// همگام‌سازی comparison_group_id در رکوردهای تاریخی در صورت قابل مقایسه بودن
	if comp.Comparable && comp.ProviderName != "" {
		groupID := fmt.Sprintf("prod-%d-%s-%s-%s", in.ProductID, comp.ProviderName, comp.GeoScope, now.Format("20060102"))
		for i := range historyRecords {
			if historyRecords[i].DataStatus == common.DataStatusAvailable {
				historyRecords[i].ComparisonGroupID = groupID
			}
		}
	}

	return historyRecords, comp
}

// BuildBrandComparison فهرست برندها را مرتب کرده و سهم تقاضای برندها را صرفاً در صورت یکسان بودن منبع، محدوده و دوره محاسبه می‌کند.
func BuildBrandComparison(scopeTitle string, productID *int64, items []analytics.BrandAnalysisItem) analytics.BrandComparisonResult {
	res := analytics.BrandComparisonResult{
		ScopeTitle:  scopeTitle,
		ProductID:   productID,
		TotalBrands: len(items),
		Brands:      make([]analytics.BrandAnalysisItem, len(items)),
	}
	copy(res.Brands, items)

	var (
		refProvider  string
		refGeo       string
		refPeriodKey string
		comparableOK = true
		incompReason string
		totalDemand  float64
	)

	for i := range res.Brands {
		b := &res.Brands[i]
		b.DemandSharePct = nil // همیشه از ابتدا پاک می‌شود تا در صورت عدم قابلیت مقایسه مقدار جعلی نماند

		if b.DataStatus == string(common.DataStatusAvailable) && b.DemandMetric != nil && b.DataConfidence >= 40 {
			res.KnownBrandsCount++
			if b.IsGrowing {
				res.GrowingBrandsCount++
			}
			totalDemand += *b.DemandMetric

			periodKey := b.PeriodStart + ".." + b.PeriodEnd
			if refProvider == "" {
				refProvider = b.ProviderName
				refGeo = b.GeoScope
				refPeriodKey = periodKey
				res.ProviderName = b.ProviderName
				res.GeoScope = b.GeoScope
				res.PeriodStart = b.PeriodStart
				res.PeriodEnd = b.PeriodEnd
			} else {
				if b.ProviderName != refProvider {
					comparableOK = false
					incompReason = fmt.Sprintf("منابع داده برندها متفاوت هستند (%s در برابر %s)؛ مقایسه سهم تقاضا مجاز نیست.", refProvider, b.ProviderName)
				} else if b.GeoScope != refGeo {
					comparableOK = false
					incompReason = fmt.Sprintf("محدوده جغرافیایی داده‌ها یکسان نیست (%s در برابر %s)؛ مقایسه سهم تقاضا مجاز نیست.", refGeo, b.GeoScope)
				} else if periodKey != refPeriodKey && periodKey != ".." && refPeriodKey != ".." {
					comparableOK = false
					incompReason = "دوره زمانی داده‌های برندها یکسان نیست؛ سهم تقاضا محاسبه نمی‌شود."
				}
			}
		} else {
			res.UnknownBrandsCount++
		}
	}

	if res.KnownBrandsCount < 2 {
		res.Comparable = false
		if res.KnownBrandsCount == 0 {
			res.ComparabilityReason = "هنوز داده معتبری برای هیچ‌یک از برندها ثبت نشده است؛ وضعیت تمام برندها نامشخص است."
		} else {
			res.ComparabilityReason = "برای محاسبه سهم تقاضای مقایسه‌ای، حداقل ۲ برند با داده معتبر و هم‌منبع لازم است."
		}
	} else if !comparableOK {
		res.Comparable = false
		res.ComparabilityReason = incompReason
	} else if totalDemand > 0 {
		res.Comparable = true
		res.ComparabilityReason = fmt.Sprintf("تمام %d برند دارای داده از منبع واحد (%s / %s) و دوره یکسان هستند؛ سهم تقاضا معتبر است.", res.KnownBrandsCount, refProvider, refGeo)
		for i := range res.Brands {
			b := &res.Brands[i]
			if b.DataStatus == string(common.DataStatusAvailable) && b.DemandMetric != nil && b.DataConfidence >= 40 {
				share := math.Round((*b.DemandMetric/totalDemand)*1000) / 10
				b.DemandSharePct = &share
			}
		}
	}

	sort.Slice(res.Brands, func(i, j int) bool {
		aKnown := res.Brands[i].DemandMetric != nil && res.Brands[i].DataConfidence >= 40
		bKnown := res.Brands[j].DemandMetric != nil && res.Brands[j].DataConfidence >= 40
		if aKnown != bKnown {
			return aKnown
		}
		if aKnown && bKnown && *res.Brands[i].DemandMetric != *res.Brands[j].DemandMetric {
			return *res.Brands[i].DemandMetric > *res.Brands[j].DemandMetric
		}
		if res.Brands[i].ProductCount != res.Brands[j].ProductCount {
			return res.Brands[i].ProductCount > res.Brands[j].ProductCount
		}
		return res.Brands[i].BrandName < res.Brands[j].BrandName
	})

	return res
}

// ClassifyRecommendation وضعیت پیشنهادی یک برند را صرفاً بر پایه داده واقعی و قابل مشاهده تعیین می‌کند.
func ClassifyRecommendation(demand *float64, growth *float64, confidence float64) (bool, string, string) {
	if demand == nil || confidence < 40 {
		return false, "unknown_data", "اطلاعات کافی برای ارزیابی این برند موجود نیست (وضعیت نامشخص)."
	}

	d := *demand
	isGrowing := growth != nil && *growth >= 10.0 && d >= 100

	switch {
	case isGrowing && d >= 500:
		return true, "recommended", fmt.Sprintf("پیشنهاد قابل بررسی: تقاضای قابل مشاهده بالا (%.0f) همراه با رشد مثبت %.1f٪ و اطمینان داده %.0f٪.", d, *growth, confidence)
	case d >= 1000 && (growth == nil || *growth >= -5.0):
		return isGrowing, "recommended", fmt.Sprintf("پیشنهاد قابل بررسی: تقاضای پایه قوی (%.0f جستجوی ماهانه) با اطمینان داده %.0f٪.", d, confidence)
	case isGrowing:
		return true, "watch", fmt.Sprintf("در حال رشد (+%.1f٪) با حجم پایه متوسط (%.0f)؛ مناسب پایش دوره‌ای.", *growth, d)
	case d >= 200:
		if growth != nil && *growth < -10.0 {
			return false, "watch", fmt.Sprintf("تقاضای موجود (%.0f) اما دارای افت %.1f٪؛ نیازمند بررسی علت افت پیش از خرید.", d, *growth)
		}
		return false, "watch", fmt.Sprintf("تقاضای متوسط قابل مشاهده (%.0f)؛ مناسب مقایسه با برندهای رقیب.", d)
	default:
		return false, "low_demand", fmt.Sprintf("حجم جستجوی ثبت‌شده پایین است (%.0f)؛ اولویت پایین‌تر نسبت به برندهای پرتقاضا.", d)
	}
}

func evaluateSingleBrand(
	productID int64,
	brandName string,
	kwMetrics []analytics.BrandKeywordMetricData,
	now time.Time,
) (analytics.BrandAnalysisItem, analytics.BrandMetricHistory) {
	brandFA := LookupPersianName(brandName)

	item := analytics.BrandAnalysisItem{
		BrandName:    brandName,
		BrandFA:      brandFA,
		ProductCount: 1,
		KeywordCount: len(kwMetrics),
		DataStatus:   string(common.DataStatusNoData),
		FetchedAt:    now.UTC().Format(time.RFC3339),
	}

	hist := analytics.BrandMetricHistory{
		ProductID:    productID,
		BrandName:    brandName,
		ProviderName: "brand_analyzer",
		GeoScope:     "IR",
		DataStatus:   common.DataStatusNoData,
		FetchedAt:    now,
	}

	// انتخاب کلیدواژه‌های دارای داده واقعی و هم‌منبع (اولویت با منبعی که بیشترین کلیدواژه معتبر را دارد)
	validBySource := make(map[string][]analytics.BrandKeywordMetricData)
	for _, km := range kwMetrics {
		if km.DataStatus != common.DataStatusAvailable || km.AvgMonthlySearches == nil {
			continue
		}
		sourceKey := km.ProviderName + "||" + km.GeoScope
		validBySource[sourceKey] = append(validBySource[sourceKey], km)
	}

	var bestList []analytics.BrandKeywordMetricData
	for _, list := range validBySource {
		if len(list) > len(bestList) {
			bestList = list
		}
	}

	if len(bestList) == 0 {
		item.DataConfidence = 0
		item.IsGrowing, item.RecommendationStatus, item.RecommendationReason = ClassifyRecommendation(nil, nil, 0)
		return item, hist
	}

	providerName := bestList[0].ProviderName
	geoScope := bestList[0].GeoScope
	periodStart := bestList[0].PeriodStart
	periodEnd := bestList[0].PeriodEnd

	var totalDemand float64
	monthlyAgg := make(map[string]int64)
	monthlyValidMonths := 0

	for _, km := range bestList {
		totalDemand += float64(*km.AvgMonthlySearches)
		if km.PeriodStart != "" && (periodStart == "" || km.PeriodStart < periodStart) {
			periodStart = km.PeriodStart
		}
		if km.PeriodEnd != "" && (periodEnd == "" || km.PeriodEnd > periodEnd) {
			periodEnd = km.PeriodEnd
		}
		for _, mv := range km.MonthlyVolumes {
			if mv.DataStatus == common.DataStatusAvailable && mv.SearchVolume != nil {
				monthlyAgg[mv.YearMonth] += *mv.SearchVolume
			}
		}
	}
	monthlyValidMonths = len(monthlyAgg)

	growthPct := computeGrowthFromMonthlyMap(monthlyAgg)

	// محاسبه Data Confidence واقعی از ۰ تا ۱۰۰
	confidence := 40.0 // وجود داده معتبر
	confidence += math.Min(20.0, float64(len(bestList))*10.0)
	if monthlyValidMonths >= 12 {
		confidence += 25.0
	} else if monthlyValidMonths >= 6 {
		confidence += 18.0
	} else if monthlyValidMonths >= 3 {
		confidence += 10.0
	}
	if len(validBySource) == 1 {
		confidence += 15.0
	} else {
		confidence += 8.0
	}
	confidence = math.Min(100.0, math.Round(confidence*10)/10)

	demandVal := math.Round(totalDemand*10) / 10
	isGrowing, recStatus, recReason := ClassifyRecommendation(&demandVal, growthPct, confidence)

	item.ProviderName = providerName
	item.GeoScope = geoScope
	item.PeriodStart = periodStart
	item.PeriodEnd = periodEnd
	item.DataStatus = string(common.DataStatusAvailable)
	item.DemandMetric = &demandVal
	item.GrowthPct = growthPct
	item.DataConfidence = confidence
	item.IsGrowing = isGrowing
	item.RecommendationStatus = recStatus
	item.RecommendationReason = recReason

	hist.ProviderName = providerName
	hist.GeoScope = geoScope
	hist.PeriodStart = periodStart
	hist.PeriodEnd = periodEnd
	hist.DataStatus = common.DataStatusAvailable
	hist.DemandMetric = &demandVal
	hist.GrowthPct = growthPct
	hist.DataConfidence = confidence

	return item, hist
}

// computeGrowthFromMonthlyMap درصد رشد واقعی ۳ ماه اخیر نسبت به ۳ ماه پیش از آن را (صرفاً در صورت وجود حداقل ۶ ماه داده واقعی) محاسبه می‌کند.
func computeGrowthFromMonthlyMap(monthly map[string]int64) *float64 {
	if len(monthly) < 6 {
		return nil
	}
	months := make([]string, 0, len(monthly))
	for ym := range monthly {
		months = append(months, ym)
	}
	sort.Strings(months)

	n := len(months)
	var prevSum, recentSum float64
	for i := n - 6; i < n-3; i++ {
		prevSum += float64(monthly[months[i]])
	}
	for i := n - 3; i < n; i++ {
		recentSum += float64(monthly[months[i]])
	}

	if prevSum <= 0 {
		return nil
	}
	pct := math.Round(((recentSum-prevSum)/prevSum)*1000) / 10
	return &pct
}