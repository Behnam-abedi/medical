package category_seo

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/utils/textutil"
)

// PageTypeLabelFa برچسب فارسی استاندارد هر یک از ۷ نوع صفحه سئو را برمی‌گرداند.
func PageTypeLabelFa(pageType string) string {
	switch pageType {
	case analytics.SEOPageTypeCategoryHub:
		return "صفحه دسته‌بندی اصلی"
	case analytics.SEOPageTypeSubcategory:
		return "صفحه زیردسته تخصصی"
	case analytics.SEOPageTypeCommercialLanding:
		return "صفحه لندینگ تجاری / فیلتردار"
	case analytics.SEOPageTypeBrandInCategory:
		return "صفحه برند در دسته‌بندی"
	case analytics.SEOPageTypeBuyingGuide:
		return "راهنمای خرید جامع"
	case analytics.SEOPageTypeComparisonReview:
		return "مقاله مقایسه و بهترین‌ها"
	case analytics.SEOPageTypeEducationalFAQ:
		return "مقاله آموزشی و سؤالات متداول"
	default:
		return "صفحه دسته‌بندی اصلی"
	}
}

func IntentLabelFa(intent string) string {
	switch strings.ToLower(strings.TrimSpace(intent)) {
	case "commercial", "transactional":
		return "تجاری / خرید"
	case "comparison":
		return "مقایسه‌ای / بهترین‌ها"
	case "informational":
		return "آموزشی / اطلاعاتی"
	case "branded":
		return "برندی"
	default:
		return "عمومی / نامشخص"
	}
}

// BuildCategorySeedKeywords از نام دسته‌بندی و زیردسته‌های آن کلمات کلیدی پایه استاندارد سئو می‌سازد.
func BuildCategorySeedKeywords(categoryName string, childNames []string) []analytics.ExtractedKeyword {
	cleanName := strings.Join(strings.Fields(strings.TrimSpace(categoryName)), " ")
	if cleanName == "" {
		return nil
	}

	type seedSpec struct {
		term    string
		kwType  string
		intent  string
		isBrand bool
		score   float64
	}
	seeds := []seedSpec{
		{term: cleanName, kwType: "primary", intent: "commercial", score: 100},
		{term: "خرید " + cleanName, kwType: "commercial", intent: "transactional", score: 96},
		{term: "قیمت " + cleanName, kwType: "commercial", intent: "commercial", score: 95},
		{term: "بهترین " + cleanName, kwType: "long_tail", intent: "comparison", score: 88},
		{term: "راهنمای خرید " + cleanName, kwType: "long_tail", intent: "informational", score: 84},
		{term: "انواع " + cleanName, kwType: "long_tail", intent: "informational", score: 80},
		{term: "مقایسه " + cleanName, kwType: "long_tail", intent: "comparison", score: 78},
	}

	for _, ch := range childNames {
		c := strings.Join(strings.Fields(strings.TrimSpace(ch)), " ")
		if c == "" {
			continue
		}
		seeds = append(seeds,
			seedSpec{term: c, kwType: "secondary", intent: "commercial", score: 90},
			seedSpec{term: "خرید " + c, kwType: "commercial", intent: "transactional", score: 86},
			seedSpec{term: "قیمت " + c, kwType: "commercial", intent: "commercial", score: 85},
		)
	}

	seen := make(map[string]struct{}, len(seeds))
	out := make([]analytics.ExtractedKeyword, 0, len(seeds))
	for _, s := range seeds {
		norm := textutil.NormalizePersian(s.term)
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, analytics.ExtractedKeyword{
			Term:           s.term,
			NormalizedTerm: norm,
			Language:       "fa",
			KeywordType:    s.kwType,
			IntentType:     s.intent,
			IsBrandKeyword: s.isBrand,
			RelevanceScore: s.score,
			SourceType:     "extracted",
		})
	}
	return out
}

// ClassifySERPPageType نوع صفحه یک نتیجه گوگل را بر اساس دامنه، آدرس و عنوان تشخیص می‌دهد.
func ClassifySERPPageType(domain string, rawURL string, title string) string {
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" && rawURL != "" {
		if parsed, err := url.Parse(rawURL); err == nil {
			d = strings.ToLower(parsed.Hostname())
		}
	}
	d = strings.TrimPrefix(d, "www.")
	u := strings.ToLower(rawURL)
	t := textutil.NormalizePersian(title)

	marketplaces := []string{"digikala.com", "torob.com", "emalls.ir", "basalam.com", "technolife.ir", "amazon.", "snapp.market"}
	for _, mp := range marketplaces {
		if strings.Contains(d, mp) {
			return "marketplace"
		}
	}
	if strings.Contains(u, "/blog") || strings.Contains(u, "/mag") || strings.Contains(u, "/article") ||
		strings.Contains(t, "راهنما") || strings.Contains(t, "چیست") || strings.Contains(t, "آموزش") || strings.Contains(t, "مقایسه") || strings.Contains(t, "بهترین") {
		return "blog"
	}
	if strings.Contains(u, "/product") || strings.Contains(u, "/dkp-") || strings.Contains(u, "/item/") {
		return "product"
	}
	if strings.Contains(u, "/category") || strings.Contains(u, "/product-category") || strings.Contains(u, "/cat/") || strings.Contains(u, "/search") ||
		strings.Contains(t, "خرید و قیمت") || strings.Contains(t, "قیمت انواع") {
		return "category"
	}
	if strings.Contains(d, "wikipedia.org") || strings.Contains(d, "namnak") || strings.Contains(d, "doctoreto") || strings.Contains(d, "pezeshk") {
		return "informational"
	}
	return "unknown"
}

// AnalyzerInput ورودی کامل و بدون وابستگی دیتابیس برای اجرای موتور تحلیل سئوی دسته‌بندی.
type AnalyzerInput struct {
	CategoryID          int64
	CategoryName        string
	ParentName          string
	ChildNames          []string
	ActiveProductsCount int64
	Keywords            []analytics.CategoryKeywordItem
	MonthlyTrend        []analytics.CategorySEOTrendPoint
	SERPResults         []analytics.SERPResultRecord
	StoreURLs           []analytics.StoreSiteURLRecord
	Weights             *analytics.CategorySEOWeightsConfig
}

// Analyze اجرای کامل کلاسترینگ، تحلیل SERP، تطبیق URLهای فعلی سایت و امتیازدهی ۶معیاره سئوی دسته‌بندی.
func Analyze(in AnalyzerInput) analytics.CategorySEOAnalysisResult {
	activeKws := make([]analytics.CategoryKeywordItem, 0, len(in.Keywords))
	for _, kw := range in.Keywords {
		if !kw.IsExcluded {
			activeKws = append(activeKws, kw)
		}
	}

	serpSummary, serpDifficultyByTerm := analyzeSERP(in.SERPResults)
	clusters := buildClusters(in.CategoryName, in.ChildNames, activeKws, serpDifficultyByTerm, in.StoreURLs)
	intentBreakdown := buildIntentBreakdown(activeKws)
	scatter := buildScatterPoints(activeKws, serpDifficultyByTerm)

	// آمار کلیدی کلیدواژه‌ها
	totalKws := len(activeKws)
	kwsWithData := 0
	var totalVol int64
	hasAnyVol := false

	var compSum float64
	compCount := 0
	var cpcSum float64
	cpcCount := 0
	commercialKws := 0

	for _, kw := range activeKws {
		intent := normalizeIntent(kw.Term, kw.IntentType, kw.IsBrandKeyword)
		if intent == "commercial" || intent == "transactional" {
			commercialKws++
		}
		if kw.DataStatus == "data_available" && kw.AvgMonthlySearches != nil {
			kwsWithData++
			totalVol += *kw.AvgMonthlySearches
			hasAnyVol = true
		}
		if kw.CompetitionIndex != nil {
			compSum += *kw.CompetitionIndex
			compCount++
		}
		if kw.CPC != nil && *kw.CPC > 0 {
			cpcSum += *kw.CPC
			cpcCount++
		}
	}

	var totalVolPtr *int64
	if hasAnyVol {
		v := totalVol
		totalVolPtr = &v
	}
	var avgCompPtr *float64
	if compCount > 0 {
		v := round1(compSum / float64(compCount))
		avgCompPtr = &v
	}
	var avgCPCPtr *float64
	if cpcCount > 0 {
		v := round2(cpcSum / float64(cpcCount))
		avgCPCPtr = &v
	}

	growthPctPtr := computeTrendGrowthPct(in.MonthlyTrend)

	matchedStoreURLs := 0
	for _, c := range clusters {
		if c.ExistingSiteURL != "" {
			matchedStoreURLs++
		}
	}

	weights := analytics.DefaultCategorySEOWeights()
	if in.Weights != nil && in.Weights.TotalWeight() > 0 {
		weights = *in.Weights
	}

	// ۶ معیار امتیازدهی شفاف سئوی دسته‌بندی (با وزن‌های مستقل قابل تنظیم)
	factors, finalScore, coveragePct := scoreCategorySEO(
		weights,
		totalKws,
		kwsWithData,
		totalVolPtr,
		growthPctPtr,
		commercialKws,
		avgCPCPtr,
		len(clusters),
		avgCompPtr,
		serpSummary.OrganicDifficulty,
	)

	dataLevel := "insufficient"
	if finalScore != nil {
		if coveragePct >= 75 {
			dataLevel = "sufficient"
		} else {
			dataLevel = "partial"
		}
	}

	pos, risks, summary := buildNarrative(
		in.CategoryName,
		finalScore,
		dataLevel,
		coveragePct,
		totalKws,
		kwsWithData,
		totalVolPtr,
		growthPctPtr,
		avgCompPtr,
		serpSummary,
		len(clusters),
		matchedStoreURLs,
	)

	return analytics.CategorySEOAnalysisResult{
		CategoryID:             in.CategoryID,
		CategoryName:           in.CategoryName,
		ActiveProductsCount:    in.ActiveProductsCount,
		SEOScore:               finalScore,
		DataLevel:              dataLevel,
		CoveragePct:            coveragePct,
		TotalKeywords:          totalKws,
		KeywordsWithData:       kwsWithData,
		TotalMonthlyVolume:     totalVolPtr,
		AvgAdCompetitionIndex:  avgCompPtr,
		AvgCPC:                 avgCPCPtr,
		OrganicDifficultyScore: serpSummary.OrganicDifficulty,
		GrowthPct:              growthPctPtr,
		HasSERPData:            serpSummary.HasData,
		MatchedStoreURLsCount:  matchedStoreURLs,
		SummaryText:            summary,
		PositiveSignals:        pos,
		RiskSignals:            risks,
		Factors:                factors,
		Clusters:               clusters,
		IntentBreakdown:        intentBreakdown,
		MonthlyTrend:           in.MonthlyTrend,
		OpportunityScatter:     scatter,
		SERPSummary:            serpSummary,
		Keywords:               activeKws,
		AnalyzedAt:             time.Now().UTC().Format(time.RFC3339),
	}
}

func normalizeIntent(term string, existingIntent string, isBrand bool) string {
	norm := textutil.NormalizePersian(term)
	if strings.Contains(norm, "مقایسه") || strings.Contains(norm, "بهترین") || strings.Contains(norm, "تفاوت") || strings.Contains(norm, "یا ") {
		return "comparison"
	}
	if strings.Contains(norm, "راهنما") || strings.Contains(norm, "چیست") || strings.Contains(norm, "چگونه") || strings.Contains(norm, "آموزش") || strings.Contains(norm, "نحوه") || strings.Contains(norm, "کاربرد") {
		return "informational"
	}
	if isBrand || strings.ToLower(existingIntent) == "branded" {
		return "branded"
	}
	if strings.Contains(norm, "خرید") || strings.Contains(norm, "قیمت") || strings.Contains(norm, "فروش") || strings.Contains(norm, "سفارش") || strings.Contains(norm, "ارزان") {
		return "commercial"
	}
	switch strings.ToLower(strings.TrimSpace(existingIntent)) {
	case "transactional", "commercial":
		return "commercial"
	case "comparison":
		return "comparison"
	case "informational":
		return "informational"
	case "branded":
		return "branded"
	default:
		return "commercial"
	}
}

func buildClusters(
	categoryName string,
	childNames []string,
	kws []analytics.CategoryKeywordItem,
	serpDiffByTerm map[string]float64,
	storeURLs []analytics.StoreSiteURLRecord,
) []analytics.CategorySEOCluster {
	if len(kws) == 0 {
		return []analytics.CategorySEOCluster{}
	}

	childNorms := make([]struct {
		raw  string
		norm string
	}, 0, len(childNames))
	for _, ch := range childNames {
		n := textutil.NormalizePersian(ch)
		if n != "" {
			childNorms = append(childNorms, struct {
				raw  string
				norm string
			}{raw: ch, norm: n})
		}
	}

	type bucket struct {
		name     string
		intent   string
		pageType string
		items    []analytics.CategoryKeywordItem
	}
	buckets := make(map[string]*bucket)

	catNorm := textutil.NormalizePersian(categoryName)

	for _, kw := range kws {
		intent := normalizeIntent(kw.Term, kw.IntentType, kw.IsBrandKeyword)
		kwNorm := textutil.NormalizePersian(kw.Term)

		clusterName := ""
		pageType := analytics.SEOPageTypeCategoryHub

		// بررسی تعلق به زیردسته تخصصی
		matchedChild := ""
		for _, ch := range childNorms {
			if strings.Contains(kwNorm, ch.norm) {
				matchedChild = ch.raw
				break
			}
		}

		switch {
		case intent == "branded":
			clusterName = "برندهای " + categoryName
			pageType = analytics.SEOPageTypeBrandInCategory
		case intent == "comparison":
			clusterName = "مقایسه و بهترین‌های " + categoryName
			pageType = analytics.SEOPageTypeComparisonReview
		case intent == "informational" && strings.Contains(kwNorm, "راهنما"):
			clusterName = "راهنمای خرید " + categoryName
			pageType = analytics.SEOPageTypeBuyingGuide
		case intent == "informational":
			clusterName = "آموزش و سؤالات متداول " + categoryName
			pageType = analytics.SEOPageTypeEducationalFAQ
		case matchedChild != "":
			clusterName = "زیردسته: " + matchedChild
			pageType = analytics.SEOPageTypeSubcategory
		case kwNorm == catNorm || kwNorm == textutil.NormalizePersian("خرید "+categoryName) || kwNorm == textutil.NormalizePersian("قیمت "+categoryName):
			clusterName = "هسته اصلی " + categoryName
			pageType = analytics.SEOPageTypeCategoryHub
		default:
			clusterName = "لندینگ‌های تجاری و فیلتردار " + categoryName
			pageType = analytics.SEOPageTypeCommercialLanding
		}

		if strings.TrimSpace(kw.ClusterName) != "" {
			clusterName = strings.TrimSpace(kw.ClusterName)
		}

		b, ok := buckets[clusterName]
		if !ok {
			b = &bucket{
				name:     clusterName,
				intent:   intent,
				pageType: pageType,
			}
			buckets[clusterName] = b
		}
		b.items = append(b.items, kw)
	}

	out := make([]analytics.CategorySEOCluster, 0, len(buckets))
	for _, b := range buckets {
		// مرتب‌سازی کلیدواژه‌های خوشه بر اساس بیشترین حجم جستجو برای انتخاب PrimaryKeyword
		sort.Slice(b.items, func(i, j int) bool {
			vi := int64(-1)
			vj := int64(-1)
			if b.items[i].AvgMonthlySearches != nil {
				vi = *b.items[i].AvgMonthlySearches
			}
			if b.items[j].AvgMonthlySearches != nil {
				vj = *b.items[j].AvgMonthlySearches
			}
			if vi != vj {
				return vi > vj
			}
			return b.items[i].Term < b.items[j].Term
		})

		var (
			volSum    int64
			withData  int
			compSum   float64
			compCnt   int
			cpcSum    float64
			cpcCnt    int
			diffSum   float64
			diffCnt   int
			kwStrings = make([]string, 0, len(b.items))
		)

		for _, it := range b.items {
			kwStrings = append(kwStrings, it.Term)
			if it.DataStatus == "data_available" && it.AvgMonthlySearches != nil {
				withData++
				volSum += *it.AvgMonthlySearches
			}
			if it.CompetitionIndex != nil {
				compSum += *it.CompetitionIndex
				compCnt++
			}
			if it.CPC != nil && *it.CPC > 0 {
				cpcSum += *it.CPC
				cpcCnt++
			}
			if d, ok := serpDiffByTerm[textutil.NormalizePersian(it.Term)]; ok {
				diffSum += d
				diffCnt++
			}
		}

		var totalVolPtr *int64
		if withData > 0 {
			v := volSum
			totalVolPtr = &v
		}
		var avgCompPtr *float64
		if compCnt > 0 {
			v := round1(compSum / float64(compCnt))
			avgCompPtr = &v
		}
		var avgCPCPtr *float64
		if cpcCnt > 0 {
			v := round2(cpcSum / float64(cpcCnt))
			avgCPCPtr = &v
		}
		var orgDiffPtr *float64
		if diffCnt > 0 {
			v := round1(diffSum / float64(diffCnt))
			orgDiffPtr = &v
		}

		primaryKw := b.items[0].Term
		matchedURL, matchedTitle := matchStoreURL(primaryKw, b.name, storeURLs)
		action := "create_new_page"
		if matchedURL != "" {
			action = "optimize_existing"
		}

		out = append(out, analytics.CategorySEOCluster{
			ClusterName:            b.name,
			PrimaryKeyword:         primaryKw,
			IntentType:             b.intent,
			RecommendedPageType:    b.pageType,
			RecommendedPageLabelFa: PageTypeLabelFa(b.pageType),
			KeywordCount:           len(b.items),
			KeywordsWithData:       withData,
			TotalMonthlyVolume:     totalVolPtr,
			AvgCompetitionIndex:    avgCompPtr,
			AvgCPC:                 avgCPCPtr,
			OrganicDifficulty:      orgDiffPtr,
			ExistingSiteURL:        matchedURL,
			ExistingSiteTitle:      matchedTitle,
			ActionRecommendation:   action,
			Keywords:               kwStrings,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		vi := int64(-1)
		vj := int64(-1)
		if out[i].TotalMonthlyVolume != nil {
			vi = *out[i].TotalMonthlyVolume
		}
		if out[j].TotalMonthlyVolume != nil {
			vj = *out[j].TotalMonthlyVolume
		}
		if vi != vj {
			return vi > vj
		}
		return out[i].KeywordCount > out[j].KeywordCount
	})

	return out
}

func matchStoreURL(primaryKw string, clusterName string, storeURLs []analytics.StoreSiteURLRecord) (string, string) {
	if len(storeURLs) == 0 {
		return "", ""
	}
	stopWords := map[string]struct{}{
		"خرید": {}, "قیمت": {}, "بهترین": {}, "انواع": {}, "مقایسه": {}, "راهنمای": {}, "هسته": {}, "اصلی": {},
		"زیردسته": {}, "لندینگ": {}, "های": {}, "تجاری": {}, "و": {}, "در": {}, "با": {}, "از": {}, "برای": {},
	}
	extractTokens := func(s string) []string {
		norm := textutil.NormalizePersian(s)
		fields := strings.FieldsFunc(norm, func(r rune) bool {
			return r == ' ' || r == '-' || r == '_' || r == '/' || r == ':' || r == '،'
		})
		out := make([]string, 0, len(fields))
		for _, f := range fields {
			if len([]rune(f)) < 2 {
				continue
			}
			if _, skip := stopWords[f]; skip {
				continue
			}
			out = append(out, f)
		}
		return out
	}

	targetTokens := extractTokens(primaryKw)
	if len(targetTokens) == 0 {
		targetTokens = extractTokens(clusterName)
	}
	if len(targetTokens) == 0 {
		return "", ""
	}

	bestScore := 0.0
	var bestURL, bestTitle string

	for _, u := range storeURLs {
		haystack := textutil.NormalizePersian(u.Title + " " + u.PathSlug + " " + u.URL)
		if haystack == "" {
			continue
		}
		matched := 0
		for _, tok := range targetTokens {
			if strings.Contains(haystack, tok) {
				matched++
			}
		}
		ratio := float64(matched) / float64(len(targetTokens))
		if ratio >= 0.65 && ratio > bestScore {
			bestScore = ratio
			bestURL = u.URL
			bestTitle = u.Title
		}
	}
	return bestURL, bestTitle
}

func analyzeSERP(records []analytics.SERPResultRecord) (analytics.CategorySERPSummary, map[string]float64) {
	diffByTerm := make(map[string]float64)
	if len(records) == 0 {
		return analytics.CategorySERPSummary{
			HasData:       false,
			TopDomains:    []analytics.SERPDomainStat{},
			SampleResults: []analytics.SERPResultRecord{},
		}, diffByTerm
	}

	byTerm := make(map[string][]analytics.SERPResultRecord)
	type domAgg struct {
		count  int
		posSum int
	}
	domains := make(map[string]*domAgg)
	pageTypeCounts := make(map[string]int)
	marketplaceCount := 0

	for _, r := range records {
		nt := textutil.NormalizePersian(r.QueryTerm)
		if nt == "" {
			nt = r.NormalizedTerm
		}
		byTerm[nt] = append(byTerm[nt], r)

		pt := r.PageType
		if pt == "" || pt == "unknown" {
			pt = ClassifySERPPageType(r.Domain, r.URL, r.Title)
		}
		pageTypeCounts[pt]++
		if pt == "marketplace" {
			marketplaceCount++
		}

		dom := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(r.Domain)), "www.")
		if dom != "" {
			d, ok := domains[dom]
			if !ok {
				d = &domAgg{}
				domains[dom] = d
			}
			d.count++
			d.posSum += r.Position
		}
	}

	// محاسبه سختی سئوی ارگانیک هر کلیدواژه بر پایه سیگنال‌های واقعی SERP (نه رقابت تبلیغاتی Google Ads!)
	var diffSum float64
	for term, list := range byTerm {
		top10 := 0
		mpInTop10 := 0
		exactTitleMatches := 0
		for _, r := range list {
			if r.Position <= 10 {
				top10++
				pt := r.PageType
				if pt == "" || pt == "unknown" {
					pt = ClassifySERPPageType(r.Domain, r.URL, r.Title)
				}
				if pt == "marketplace" {
					mpInTop10++
				}
				if term != "" && strings.Contains(textutil.NormalizePersian(r.Title), term) {
					exactTitleMatches++
				}
			}
		}
		if top10 == 0 {
			top10 = len(list)
		}
		mpRatio := float64(mpInTop10) / float64(top10)
		exactRatio := float64(exactTitleMatches) / float64(top10)
		// امتیاز سختی ارگانیک بین ۲۰ تا ۹۵ بر اساس تمرکز مارکت‌پلیس‌ها و تطابق دقیق عنوان در صفحه اول
		diff := clamp(20+(mpRatio*45)+(exactRatio*30), 15, 95)
		diffByTerm[term] = round1(diff)
		diffSum += diff
	}

	avgDiff := round1(diffSum / float64(len(byTerm)))
	mpSharePct := round1((float64(marketplaceCount) / float64(len(records))) * 100)

	dominantType := "unknown"
	maxPT := 0
	for pt, c := range pageTypeCounts {
		if c > maxPT {
			maxPT = c
			dominantType = pt
		}
	}

	topDomains := make([]analytics.SERPDomainStat, 0, len(domains))
	for dom, agg := range domains {
		topDomains = append(topDomains, analytics.SERPDomainStat{
			Domain:      dom,
			Appearances: agg.count,
			AvgPosition: round1(float64(agg.posSum) / float64(agg.count)),
		})
	}
	sort.Slice(topDomains, func(i, j int) bool {
		if topDomains[i].Appearances != topDomains[j].Appearances {
			return topDomains[i].Appearances > topDomains[j].Appearances
		}
		return topDomains[i].AvgPosition < topDomains[j].AvgPosition
	})
	if len(topDomains) > 10 {
		topDomains = topDomains[:10]
	}

	sample := records
	if len(sample) > 25 {
		sample = sample[:25]
	}

	return analytics.CategorySERPSummary{
		HasData:             true,
		CoveredKeywords:     len(byTerm),
		TotalResults:        len(records),
		DominantPageType:    dominantType,
		OrganicDifficulty:   &avgDiff,
		MarketplaceSharePct: mpSharePct,
		TopDomains:          topDomains,
		SampleResults:       sample,
	}, diffByTerm
}

func buildIntentBreakdown(kws []analytics.CategoryKeywordItem) []analytics.CategorySEOIntentStat {
	byIntent := make(map[string]*analytics.CategorySEOIntentStat)
	for _, kw := range kws {
		intent := normalizeIntent(kw.Term, kw.IntentType, kw.IsBrandKeyword)
		st, ok := byIntent[intent]
		if !ok {
			st = &analytics.CategorySEOIntentStat{
				IntentType: intent,
				LabelFa:    IntentLabelFa(intent),
			}
			byIntent[intent] = st
		}
		st.KeywordCount++
		if kw.DataStatus == "data_available" && kw.AvgMonthlySearches != nil {
			st.TotalVolume += *kw.AvgMonthlySearches
		}
	}
	out := make([]analytics.CategorySEOIntentStat, 0, len(byIntent))
	for _, v := range byIntent {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalVolume != out[j].TotalVolume {
			return out[i].TotalVolume > out[j].TotalVolume
		}
		return out[i].KeywordCount > out[j].KeywordCount
	})
	return out
}

func buildScatterPoints(kws []analytics.CategoryKeywordItem, serpDiffByTerm map[string]float64) []analytics.CategorySEOScatterPoint {
	out := make([]analytics.CategorySEOScatterPoint, 0)
	for _, kw := range kws {
		if kw.DataStatus != "data_available" || kw.AvgMonthlySearches == nil || *kw.AvgMonthlySearches <= 0 {
			continue
		}
		var compVal float64
		axisLabel := ""
		if d, ok := serpDiffByTerm[textutil.NormalizePersian(kw.Term)]; ok {
			compVal = d
			axisLabel = "سختی سئوی ارگانیک (SERP)"
		} else if kw.CompetitionIndex != nil {
			compVal = *kw.CompetitionIndex
			axisLabel = "رقابت تبلیغاتی Google Ads"
		} else {
			continue
		}
		out = append(out, analytics.CategorySEOScatterPoint{
			Term:             kw.Term,
			ClusterName:      kw.ClusterName,
			IntentType:       normalizeIntent(kw.Term, kw.IntentType, kw.IsBrandKeyword),
			MonthlyVolume:    *kw.AvgMonthlySearches,
			CompetitionValue: round1(compVal),
			MetricAxisLabel:  axisLabel,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].MonthlyVolume > out[j].MonthlyVolume
	})
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}

func computeTrendGrowthPct(points []analytics.CategorySEOTrendPoint) *float64 {
	if len(points) < 4 {
		return nil
	}
	half := len(points) / 2
	var earlySum, lateSum float64
	for i := 0; i < half; i++ {
		earlySum += float64(points[i].TotalVolume)
	}
	for i := half; i < len(points); i++ {
		lateSum += float64(points[i].TotalVolume)
	}
	earlyAvg := earlySum / float64(half)
	lateAvg := lateSum / float64(len(points)-half)
	if earlyAvg <= 0 {
		return nil
	}
	g := round1(((lateAvg - earlyAvg) / earlyAvg) * 100)
	return &g
}

func scoreCategorySEO(
	weights analytics.CategorySEOWeightsConfig,
	totalKws int,
	kwsWithData int,
	totalVol *int64,
	growthPct *float64,
	commercialKws int,
	avgCPC *float64,
	clusterCount int,
	avgAdComp *float64,
	organicDiff *float64,
) ([]analytics.CategorySEOFactorBreakdown, *float64, float64) {
	type factorDef struct {
		key      string
		label    string
		weight   float64
		avail    bool
		rawScore float64
		observed string
		note     string
	}

	defs := make([]factorDef, 0, 6)

	// ۱. حجم جستجوی واقعی خوشه‌ها
	if totalVol != nil && kwsWithData > 0 {
		raw := clamp((math.Log10(float64(*totalVol)+1)/4.6)*100, 5, 100)
		defs = append(defs, factorDef{
			key: "search_volume", label: "حجم جستجوی واقعی خوشه‌ها", weight: weights.SearchVolume,
			avail: true, rawScore: round1(raw),
			observed: fmt.Sprintf("%d جستجو/ماه (%d کلیدواژه)", *totalVol, kwsWithData),
			note:     "مقیاس لگاریتمی بر پایه حجم واقعی ماهانه کلیدواژه‌های دسته‌بندی",
		})
	} else {
		defs = append(defs, factorDef{
			key: "search_volume", label: "حجم جستجوی واقعی خوشه‌ها", weight: weights.SearchVolume,
			avail: false, observed: "داده ناموجود",
			note: "متریک حجم جستجو برای کلیدواژه‌های این دسته ثبت نشده است",
		})
	}

	// ۲. روند رشد تقاضا
	if growthPct != nil {
		raw := clamp(55+(*growthPct*0.9), 5, 100)
		defs = append(defs, factorDef{
			key: "demand_trend", label: "روند رشد تقاضا (سری ماهانه)", weight: weights.DemandTrend,
			avail: true, rawScore: round1(raw),
			observed: fmt.Sprintf("%+.1f٪", *growthPct),
			note:     "مقایسه نیمه دوم با نیمه اول بازه ماهانه موجود در دیتابیس",
		})
	} else {
		defs = append(defs, factorDef{
			key: "demand_trend", label: "روند رشد تقاضا (سری ماهانه)", weight: weights.DemandTrend,
			avail: false, observed: "کمتر از ۴ ماه داده",
			note: "برای محاسبه روند حداقل ۴ نقطه ماهانه واقعی لازم است",
		})
	}

	// ۳. قصد خرید و ارزش تجاری
	if totalKws > 0 && kwsWithData > 0 {
		commRatio := float64(commercialKws) / float64(totalKws)
		raw := clamp(35+(commRatio*55), 20, 95)
		obs := fmt.Sprintf("%.0f٪ کلیدواژه تجاری", commRatio*100)
		if avgCPC != nil && *avgCPC > 0 {
			raw = clamp(raw+10, 20, 100)
			obs += fmt.Sprintf(" • CPC میانگین %.2f", *avgCPC)
		}
		defs = append(defs, factorDef{
			key: "commercial_value", label: "قصد خرید و ارزش تجاری", weight: weights.CommercialValue,
			avail: true, rawScore: round1(raw),
			observed: obs,
			note:     "ترکیب سهم کلیدواژه‌های خرید/قیمت و CPC واقعی (در صورت موجود بودن)",
		})
	} else {
		defs = append(defs, factorDef{
			key: "commercial_value", label: "قصد خرید و ارزش تجاری", weight: weights.CommercialValue,
			avail: false, observed: "داده ناموجود",
			note: "نیازمند حداقل یک کلیدواژه با متریک واقعی",
		})
	}

	// ۴. عمق و تنوع خوشه‌های کلیدواژه
	if kwsWithData > 0 && clusterCount > 0 {
		raw := clamp(float64(clusterCount)*16+math.Min(float64(kwsWithData)*2.5, 35), 15, 100)
		defs = append(defs, factorDef{
			key: "cluster_depth", label: "پوشش و تنوع خوشه‌های محتوایی", weight: weights.ClusterDepth,
			avail: true, rawScore: round1(raw),
			observed: fmt.Sprintf("%d خوشه / %d کلیدواژه داده‌دار", clusterCount, kwsWithData),
			note:     "تنوع خوشه‌های تجاری، مقایسه‌ای، برندی و آموزشی برای ساختار Hub & Spoke",
		})
	} else {
		defs = append(defs, factorDef{
			key: "cluster_depth", label: "پوشش و تنوع خوشه‌های محتوایی", weight: weights.ClusterDepth,
			avail: false, observed: "داده ناموجود",
			note: "هنوز کلیدواژه داده‌داری در خوشه‌ها ثبت نشده است",
		})
	}

	// ۵. رقابت تبلیغاتی Google Ads (کاملاً جدا از سختی سئوی ارگانیک)
	if avgAdComp != nil {
		raw := clamp(100-(*avgAdComp*0.6), 25, 95)
		defs = append(defs, factorDef{
			key: "ad_competition", label: "رقابت تبلیغاتی Google Ads (جدا از سئو)", weight: weights.AdCompetition,
			avail: true, rawScore: round1(raw),
			observed: fmt.Sprintf("شاخص %.1f / 100", *avgAdComp),
			note:     "شاخص رقابت تبلیغاتی Ads است و معادل سختی سئوی ارگانیک محسوب نمی‌شود",
		})
	} else {
		defs = append(defs, factorDef{
			key: "ad_competition", label: "رقابت تبلیغاتی Google Ads (جدا از سئو)", weight: weights.AdCompetition,
			avail: false, observed: "داده ناموجود",
			note: "شاخص رقابت تبلیغاتی در متریک‌های ورودی موجود نیست",
		})
	}

	// ۶. فرصت/سختی سئوی ارگانیک مبتنی بر SERP (فقط در صورت وجود داده واقعی SERP)
	if organicDiff != nil {
		raw := clamp(100-*organicDiff, 10, 95)
		defs = append(defs, factorDef{
			key: "organic_serp", label: "فرصت سئوی ارگانیک (بر پایه SERP)", weight: weights.OrganicSERP,
			avail: true, rawScore: round1(raw),
			observed: fmt.Sprintf("سختی ارگانیک %.1f / 100", *organicDiff),
			note:     "محاسبه‌شده صرفاً از نتایج واقعی صفحه اول گوگل (مارکت‌پلیس‌ها و تطابق عنوان)",
		})
	} else {
		defs = append(defs, factorDef{
			key: "organic_serp", label: "فرصت سئوی ارگانیک (بر پایه SERP)", weight: weights.OrganicSERP,
			avail: false, observed: "بدون داده SERP",
			note: "داده SERP وارد نشده است؛ این وزن بدون عددسازی جعلی از فرمول کنار گذاشته شد",
		})
	}

	totalBaseWeight := weights.TotalWeight()
	if totalBaseWeight <= 0 {
		totalBaseWeight = 100
	}

	availableWeight := 0.0
	for _, d := range defs {
		if d.avail && d.weight > 0 {
			availableWeight += d.weight
		}
	}

	factors := make([]analytics.CategorySEOFactorBreakdown, 0, len(defs))
	weightedTotal := 0.0
	for _, d := range defs {
		fb := analytics.CategorySEOFactorBreakdown{
			Key:          d.key,
			Label:        d.label,
			Available:    d.avail && d.weight > 0,
			BaseWeight:   d.weight,
			ObservedText: d.observed,
			Note:         d.note,
		}
		if d.avail && d.weight > 0 && availableWeight > 0 {
			eff := round1((d.weight / availableWeight) * 100)
			raw := d.rawScore
			ws := round1((raw * eff) / 100)
			fb.EffectiveWeight = eff
			fb.RawScore = &raw
			fb.WeightedScore = &ws
			weightedTotal += (raw * d.weight) / availableWeight
		}
		factors = append(factors, fb)
	}

	coveragePct := round1((availableWeight / totalBaseWeight) * 100)
	minCov := weights.MinCoverageForScore
	if minCov <= 0 {
		minCov = 40
	}
	if kwsWithData == 0 || coveragePct < minCov {
		return factors, nil, coveragePct
	}
	final := round1(clamp(weightedTotal, 0, 100))
	return factors, &final, coveragePct
}

func buildNarrative(
	catName string,
	score *float64,
	dataLevel string,
	coveragePct float64,
	totalKws int,
	kwsWithData int,
	totalVol *int64,
	growthPct *float64,
	avgComp *float64,
	serp analytics.CategorySERPSummary,
	clusterCount int,
	matchedStoreURLs int,
) ([]string, []string, string) {
	pos := make([]string, 0)
	risks := make([]string, 0)

	if score == nil {
		risks = append(risks, "متریک حجم جستجوی واقعی برای کلیدواژه‌های این دسته‌بندی کافی نیست؛ ابتدا متریک کلیدواژه‌ها را از فایل Keyword Planner یا Google Ads API وارد کنید.")
		return pos, risks, fmt.Sprintf("داده واقعی کافی برای صدور امتیاز سئوی دسته‌بندی «%s» موجود نیست (پوشش معیارها: %.0f٪ — %d کلیدواژه بدون متریک).", catName, coveragePct, totalKws-kwsWithData)
	}

	if totalVol != nil && *totalVol >= 2000 {
		pos = append(pos, fmt.Sprintf("پتانسیل تقاضای جستجوی قابل توجه: مجموعاً %d جستجوی ماهانه در %d کلیدواژه داده‌دار.", *totalVol, kwsWithData))
	}
	if growthPct != nil && *growthPct > 10 {
		pos = append(pos, fmt.Sprintf("روند تقاضای دسته‌بندی رو به رشد است (%+.1f٪).", *growthPct))
	} else if growthPct != nil && *growthPct < -10 {
		risks = append(risks, fmt.Sprintf("روند تقاضای دسته‌بندی کاهشی است (%+.1f٪).", *growthPct))
	}
	if clusterCount >= 3 {
		pos = append(pos, fmt.Sprintf("قابلیت ساخت ساختار محتوایی چندصفحه‌ای با %d خوشه مستقل.", clusterCount))
	}
	if matchedStoreURLs > 0 {
		pos = append(pos, fmt.Sprintf("%d خوشه با صفحات فعلی سایت شما تطبیق یافتند (قابل بهینه‌سازی سریع بدون نیاز به ساخت صفحه از صفر).", matchedStoreURLs))
	}
	if !serp.HasData {
		risks = append(risks, "داده SERP (نتایج صفحه اول گوگل) وارد نشده است؛ برای ارزیابی دقیق سختی ارگانیک می‌توانید فایل SERP وارد کنید یا کلید اختیاری SERP API را تنظیم نمایید.")
	} else if serp.OrganicDifficulty != nil && *serp.OrganicDifficulty >= 70 {
		risks = append(risks, fmt.Sprintf("سختی سئوی ارگانیک بالا (%.1f از ۱۰۰) به دلیل حضور پررنگ مارکت‌پلیس‌ها (%.0f٪).", *serp.OrganicDifficulty, serp.MarketplaceSharePct))
	} else if serp.OrganicDifficulty != nil && *serp.OrganicDifficulty <= 45 {
		pos = append(pos, fmt.Sprintf("فرصت ارگانیک مطلوب در صفحه اول گوگل (سختی ارگانیک %.1f از ۱۰۰).", *serp.OrganicDifficulty))
	}
	if avgComp != nil {
		pos = append(pos, fmt.Sprintf("رقابت تبلیغاتی Google Ads به‌صورت مستقل ثبت شده است (شاخص %.1f).", *avgComp))
	}

	levelFa := "کامل"
	if dataLevel == "partial" {
		levelFa = "جزئی"
	}
	summary := fmt.Sprintf(
		"امتیاز فرصت سئوی دسته‌بندی «%s»: %.1f از ۱۰۰ (سطح پوشش داده: %s — %.0f٪ | %d خوشه کلیدواژه).",
		catName, *score, levelFa, coveragePct, clusterCount,
	)
	return pos, risks, summary
}

// BuildStructuredContentBrief بریف محتوای ساختاریافته (H1/H2، کلیدواژه‌ها، FAQ و لینک‌سازی داخلی) را بر اساس داده‌های واقعی خوشه تولید می‌کند.
func BuildStructuredContentBrief(
	categoryID int64,
	categoryName string,
	cluster analytics.CategorySEOCluster,
	relatedCategories []string,
) analytics.CategoryContentBrief {
	targetKw := cluster.PrimaryKeyword
	if targetKw == "" {
		targetKw = categoryName
	}
	pageLabel := PageTypeLabelFa(cluster.RecommendedPageType)

	secondary := make([]string, 0)
	for _, kw := range cluster.Keywords {
		if kw != targetKw {
			secondary = append(secondary, kw)
		}
		if len(secondary) >= 12 {
			break
		}
	}

	titleTag := fmt.Sprintf("خرید و قیمت %s | بررسی، مقایسه و ارسال سریع", targetKw)
	h1 := targetKw
	outline := make([]string, 0, 6)

	switch cluster.RecommendedPageType {
	case analytics.SEOPageTypeBuyingGuide:
		titleTag = fmt.Sprintf("راهنمای جامع خرید %s (نکات کلیدی و انتخاب دقیق)", categoryName)
		h1 = "راهنمای کامل خرید " + categoryName
		outline = []string{
			"معرفی کوتاه و کاربرد " + categoryName,
			"مهم‌ترین معیارهای فنی پیش از خرید " + categoryName,
			"مقایسه انواع مدل‌های موجود در بازار ایران",
			"اشتباهات رایج هنگام خرید و نکات نگهداری",
			"جمع‌بندی و پیشنهاد بر اساس بودجه و نیاز",
		}
	case analytics.SEOPageTypeComparisonReview:
		titleTag = fmt.Sprintf("بهترین %s بازار ایران | مقایسه کامل مدل‌ها و برندها", categoryName)
		h1 = "مقایسه و معرفی بهترین " + categoryName
		outline = []string{
			"معیارهای ارزیابی و مقایسه در این راهنما",
			"جدول مقایسه سریع مدل‌ها و برندهای برتر",
			"بررسی تخصصی مزایا و معایب هر گزینه",
			"کدام مدل برای مصرف خانگی یا کلینیکی مناسب‌تر است؟",
		}
	case analytics.SEOPageTypeEducationalFAQ:
		titleTag = fmt.Sprintf("همه چیز درباره %s | کاربرد، نحوه استفاده و سؤالات متداول", categoryName)
		h1 = "آموزش کامل و پاسخ به سؤالات متداول " + categoryName
		outline = []string{
			categoryName + " چیست و چه کاربردی دارد؟",
			"نحوه استفاده صحیح و نکات ایمنی پزشکی",
			"علائم خرابی، کالیبراسیون و نگهداری استاندارد",
			"پاسخ به پرتکرارترین پرسش‌های کاربران",
		}
	case analytics.SEOPageTypeBrandInCategory:
		titleTag = fmt.Sprintf("خرید و قیمت %s | اصالت کالا و گارانتی معتبر", targetKw)
		h1 = targetKw
		outline = []string{
			"چرا انتخاب این برند در دسته " + categoryName + " اهمیت دارد؟",
			"مدل‌های پرفروش و تفاوت‌های اصلی آن‌ها",
			"تشخیص اصالت کالا، گارانتی و خدمات پس از فروش",
			"راهنمای سریع انتخاب مدل متناسب با نیاز",
		}
	default:
		outline = []string{
			"معرفی تخصصی دسته " + targetKw,
			"انواع " + categoryName + " و کاربرد هر زیرگروه",
			"عوامل مؤثر بر قیمت " + targetKw + " در بازار ایران",
			"نکات مهم هنگام خرید اینترنتی و بررسی گارانتی",
			"پرسش‌های متداول خریداران",
		}
	}

	faqs := []string{
		fmt.Sprintf("مهم‌ترین معیار در انتخاب و خرید %s چیست؟", targetKw),
		fmt.Sprintf("قیمت %s به چه عواملی بستگی دارد؟", targetKw),
		fmt.Sprintf("تفاوت مدل‌های خانگی و تخصصی در دسته %s چیست؟", categoryName),
		fmt.Sprintf("چگونه از اصالت و گارانتی معتبر %s مطمئن شویم؟", targetKw),
	}

	internalLinks := make([]string, 0, len(relatedCategories)+2)
	internalLinks = append(internalLinks, "لینک به صفحه دسته‌بندی اصلی: "+categoryName)
	for _, rc := range relatedCategories {
		if rc != "" && rc != categoryName {
			internalLinks = append(internalLinks, "لینک به دسته مرتبط: "+rc)
		}
		if len(internalLinks) >= 6 {
			break
		}
	}

	var md strings.Builder
	md.WriteString(fmt.Sprintf("# بریف سئو و محتوا — %s\n\n", cluster.ClusterName))
	md.WriteString(fmt.Sprintf("- **نوع صفحه پیشنهادی:** %s\n", pageLabel))
	md.WriteString(fmt.Sprintf("- **کلمه کلیدی اصلی (Target Keyword):** %s\n", targetKw))
	if cluster.ExistingSiteURL != "" {
		md.WriteString(fmt.Sprintf("- **اقدام پیشنهادی:** بهینه‌سازی صفحه موجود (`%s`)\n", cluster.ExistingSiteURL))
	} else {
		md.WriteString("- **اقدام پیشنهادی:** ایجاد صفحه جدید اختصاصی برای این خوشه\n")
	}
	if cluster.TotalMonthlyVolume != nil {
		md.WriteString(fmt.Sprintf("- **حجم جستجوی تجمیعی خوشه:** %d جستجو/ماه\n", *cluster.TotalMonthlyVolume))
	}
	md.WriteString(fmt.Sprintf("- **Title پیشنهادی:** %s\n", titleTag))
	md.WriteString(fmt.Sprintf("- **H1 پیشنهادی:** %s\n\n", h1))

	md.WriteString("## ساختار سرفصل‌ها (H2)\n")
	for i, h := range outline {
		md.WriteString(fmt.Sprintf("%d. %s\n", i+1, h))
	}

	if len(secondary) > 0 {
		md.WriteString("\n## کلمات کلیدی فرعی و LSI خوشه\n")
		md.WriteString(strings.Join(secondary, " ، ") + "\n")
	}

	md.WriteString("\n## سؤالات متداول پیشنهادی (FAQ Schema)\n")
	for _, q := range faqs {
		md.WriteString("- " + q + "\n")
	}

	md.WriteString("\n## لینک‌سازی داخلی پیشنهادی\n")
	for _, l := range internalLinks {
		md.WriteString("- " + l + "\n")
	}

	return analytics.CategoryContentBrief{
		CategoryID:    categoryID,
		ClusterName:   cluster.ClusterName,
		PageType:      cluster.RecommendedPageType,
		PageTypeLabel: pageLabel,
		TargetKeyword: targetKw,
		ExistingURL:   cluster.ExistingSiteURL,
		TitleTag:      titleTag,
		H1:            h1,
		OutlineH2:     outline,
		SecondaryKws:  secondary,
		FAQQuestions:  faqs,
		InternalLinks: internalLinks,
		BriefMarkdown: md.String(),
		GeneratedBy:   "local_structured",
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// TaxonomyDecisionLabelFa برچسب فارسی تصمیم معماری هر دسته در چیدمان اولیه سایت.
func TaxonomyDecisionLabelFa(decision string) string {
	switch decision {
	case analytics.TaxonomyDecisionCoreLaunch:
		return "دسته اصلی راه‌اندازی فوری"
	case analytics.TaxonomyDecisionSubcategoryLaunch:
		return "زیردسته تخصصی"
	case analytics.TaxonomyDecisionMergeCandidate:
		return "کم‌تقاضا — پیشنهاد ادغام"
	case analytics.TaxonomyDecisionFilterOrTag:
		return "فیلتر / تگ (بدون صفحه دسته)"
	default:
		return "نیازمند دریافت متریک"
	}
}

// CategoryMetaForRanking متادیتای کمکی هر دسته‌بندی برای اولویت‌بندی و پیشنهاد ادغام.
type CategoryMetaForRanking struct {
	ParentID   *int64
	ParentName string
	Status     string
}

// BuildAllCategoriesRanking تمام دسته‌بندی‌های تحلیل‌شده را رتبه‌بندی کرده و برای دسته‌های کم‌امتیاز، نزدیک‌ترین دسته قوی‌تر را پیشنهاد می‌دهد.
func BuildAllCategoriesRanking(
	analyses []analytics.CategorySEOAnalysisResult,
	metaByID map[int64]CategoryMetaForRanking,
	googleAdsChecked bool,
) []analytics.CategorySEORankingItem {
	items := make([]analytics.CategorySEORankingItem, 0, len(analyses))

	for _, a := range analyses {
		meta := metaByID[a.CategoryID]
		st := meta.Status
		if st == "" {
			st = "confirmed"
		}

		decision := analytics.TaxonomyDecisionNeedsData
		reason := ""

		hasMetricsChecked := a.KeywordsWithData > 0 || googleAdsChecked
		vol := int64(0)
		if a.TotalMonthlyVolume != nil {
			vol = *a.TotalMonthlyVolume
		}
		score := 0.0
		if a.SEOScore != nil {
			score = *a.SEOScore
		}

		switch {
		case a.SEOScore == nil && !hasMetricsChecked:
			decision = analytics.TaxonomyDecisionNeedsData
			reason = "متریک حجم جستجو هنوز برای کلیدواژه‌های این دسته دریافت نشده است."
		case a.SEOScore == nil && hasMetricsChecked:
			decision = analytics.TaxonomyDecisionMergeCandidate
			reason = "جستجوی ماهانه معناداری در گوگل برای این عنوان ثبت نشده است؛ ادغام محصولات آن در یک دسته اصلی قوی‌تر توصیه می‌شود."
		case vol < 80 && score < 45:
			decision = analytics.TaxonomyDecisionMergeCandidate
			reason = fmt.Sprintf("تقاضای جستجوی پایین (%d جستجو/ماه) و امتیاز سئوی محدود (%.1f)؛ برای جلوگیری از صفحات ضعیف در شروع سایت، ادغام در دسته مرتبط قوی‌تر بهتر است.", vol, score)
		case a.ActiveProductsCount == 0:
			decision = analytics.TaxonomyDecisionFilterOrTag
			reason = "پتانسیل جستجو دارد اما هنوز محصول فعالی به آن متصل نشده است."
		case a.ActiveProductsCount <= 2 && vol < 300:
			decision = analytics.TaxonomyDecisionFilterOrTag
			reason = fmt.Sprintf("فقط %d محصول دارد؛ در شروع سایت بهتر است به‌عنوان فیلتر/تگ داخل دسته بالاتر باشد تا صفحه خلوت ایجاد نشود.", a.ActiveProductsCount)
		case meta.ParentName != "":
			decision = analytics.TaxonomyDecisionSubcategoryLaunch
			reason = fmt.Sprintf("دارای تقاضای جستجوی معتبر (%d/ماه) زیرمجموعه «%s».", vol, meta.ParentName)
		default:
			decision = analytics.TaxonomyDecisionCoreLaunch
			reason = fmt.Sprintf("کاندید عالی برای منوی اصلی سایت (امتیاز %.1f • حجم جستجو %d/ماه • %d محصول).", score, vol, a.ActiveProductsCount)
		}

		items = append(items, analytics.CategorySEORankingItem{
			CategoryID:              a.CategoryID,
			CategoryName:            a.CategoryName,
			ParentName:              meta.ParentName,
			Status:                  st,
			ActiveProductsCount:     a.ActiveProductsCount,
			SEOScore:                a.SEOScore,
			DataLevel:               a.DataLevel,
			CoveragePct:             a.CoveragePct,
			TotalKeywords:           a.TotalKeywords,
			KeywordsWithData:        a.KeywordsWithData,
			TotalMonthlyVolume:      a.TotalMonthlyVolume,
			GrowthPct:               a.GrowthPct,
			AvgAdCompetitionIndex:   a.AvgAdCompetitionIndex,
			OrganicDifficultyScore:  a.OrganicDifficultyScore,
			ClustersCount:           len(a.Clusters),
			MatchedStoreURLsCount:   a.MatchedStoreURLsCount,
			TaxonomyDecision:        decision,
			TaxonomyDecisionLabelFa: TaxonomyDecisionLabelFa(decision),
			DecisionReason:          reason,
		})
	}

	// مرتب‌سازی بر اساس: ۱) دسته‌های دارای امتیاز بالاتر ۲) حجم جستجو ۳) تعداد محصولات
	sort.Slice(items, func(i, j int) bool {
		si, sj := -1.0, -1.0
		if items[i].SEOScore != nil {
			si = *items[i].SEOScore
		}
		if items[j].SEOScore != nil {
			sj = *items[j].SEOScore
		}
		if si != sj {
			return si > sj
		}
		vi, vj := int64(-1), int64(-1)
		if items[i].TotalMonthlyVolume != nil {
			vi = *items[i].TotalMonthlyVolume
		}
		if items[j].TotalMonthlyVolume != nil {
			vj = *items[j].TotalMonthlyVolume
		}
		if vi != vj {
			return vi > vj
		}
		if items[i].ActiveProductsCount != items[j].ActiveProductsCount {
			return items[i].ActiveProductsCount > items[j].ActiveProductsCount
		}
		return items[i].CategoryName < items[j].CategoryName
	})

	for idx := range items {
		items[idx].Rank = idx + 1
	}

	// انتخاب بهترین دسته مقصد پیشنهادی برای دسته‌های کاندید ادغام یا کم‌تعداد
	strongTargets := make([]analytics.CategorySEORankingItem, 0)
	for _, it := range items {
		if it.TaxonomyDecision == analytics.TaxonomyDecisionCoreLaunch || it.TaxonomyDecision == analytics.TaxonomyDecisionSubcategoryLaunch {
			strongTargets = append(strongTargets, it)
		}
	}
	// اگر هنوز هیچ دسته‌ای متریک نگرفته بود، دسته‌های پرتعدادتر کاتالوگ را به‌عنوان کاندید مقصد در نظر بگیر
	if len(strongTargets) == 0 {
		for _, it := range items {
			if it.ActiveProductsCount >= 5 {
				strongTargets = append(strongTargets, it)
			}
		}
	}

	for idx := range items {
		it := &items[idx]
		if it.TaxonomyDecision != analytics.TaxonomyDecisionMergeCandidate && it.TaxonomyDecision != analytics.TaxonomyDecisionFilterOrTag {
			continue
		}
		bestID, bestName := suggestBestMergeTarget(*it, metaByID[it.CategoryID], strongTargets)
		if bestID > 0 {
			tid := bestID
			it.SuggestedMergeTargetID = &tid
			it.SuggestedMergeTargetName = bestName
		}
	}

	return items
}

func suggestBestMergeTarget(
	src analytics.CategorySEORankingItem,
	srcMeta CategoryMetaForRanking,
	candidates []analytics.CategorySEORankingItem,
) (int64, string) {
	if len(candidates) == 0 {
		return 0, ""
	}
	// اولویت ۱: اگر دسته والد فعالی در بین دسته‌های قوی دارد
	if srcMeta.ParentID != nil && *srcMeta.ParentID > 0 && *srcMeta.ParentID != src.CategoryID {
		for _, c := range candidates {
			if c.CategoryID == *srcMeta.ParentID {
				return c.CategoryID, c.CategoryName
			}
		}
	}

	tokenize := func(s string) map[string]struct{} {
		norm := textutil.NormalizePersian(s)
		words := strings.Fields(norm)
		m := make(map[string]struct{}, len(words))
		stop := map[string]struct{}{"تجهیزات": {}, "لوازم": {}, "پزشکی": {}, "و": {}, "های": {}, "انواع": {}}
		for _, w := range words {
			if len([]rune(w)) < 2 {
				continue
			}
			if _, isStop := stop[w]; isStop {
				continue
			}
			m[w] = struct{}{}
		}
		return m
	}

	srcTokens := tokenize(src.CategoryName)
	bestScore := -1.0
	var bestID int64
	var bestName string

	for _, c := range candidates {
		if c.CategoryID == src.CategoryID {
			continue
		}
		candTokens := tokenize(c.CategoryName)
		shared := 0
		for tok := range srcTokens {
			if _, ok := candTokens[tok]; ok {
				shared++
			}
			for cTok := range candTokens {
				if cTok != tok && (strings.Contains(cTok, tok) || strings.Contains(tok, cTok)) {
					shared++
				}
			}
		}
		seoBonus := 0.0
		if c.SEOScore != nil {
			seoBonus = *c.SEOScore / 200.0 // ۰ تا ۰.۵ امتیاز کمکی برای انتخاب دسته قوی‌تر در حالت تساوی
		}
		total := float64(shared*10) + seoBonus
		if total > bestScore {
			bestScore = total
			bestID = c.CategoryID
			bestName = c.CategoryName
		}
	}
	return bestID, bestName
}
