package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/utils/textutil"
)

// ExternalBundleImportRequest درخواست ورود یکپارچه بسته ۴ فایلی خروجی نرم‌افزار تحقیق کلمات کلیدی.
type ExternalBundleImportRequest struct {
	ProductsFilePath                  string `json:"productsFilePath"`
	ProductKeywordsFilePath           string `json:"productKeywordsFilePath"`
	CentralKeywordsFilePath           string `json:"centralKeywordsFilePath"`
	MonthlyMetricsFilePath            string `json:"monthlyMetricsFilePath"`
	ProviderName                      string `json:"providerName"`                      // پیش‌فرض: "google_ads"
	GeoScope                          string `json:"geoScope"`                          // پیش‌فرض: "Global-FA"
	ProductMatchMode                  string `json:"productMatchMode"`                  // "match_or_create" | "always_create" | "match_only"
	IncludeUnconnectedCentralKeywords bool   `json:"includeUnconnectedCentralKeywords"` // ورود کلمات بدون محصول متصل در Central Keywords
	AutoCalculateScores               bool   `json:"autoCalculateScores"`               // محاسبه خودکار امتیاز تقاضا و فرصت تجاری پس از ورود
	ScopeSummary                      string `json:"scopeSummary"`
}

// ExternalBundleFileCheck نتیجه بررسی سریع نوع و سرستون یک فایل پیش از ورود.
type ExternalBundleFileCheck struct {
	FilePath     string   `json:"filePath"`
	FileName     string   `json:"fileName"`
	DetectedType string   `json:"detectedType"` // "products" | "product_keywords" | "central_keywords" | "monthly_metrics" | "unknown"
	Headers      []string `json:"headers"`
	RowCount     int      `json:"rowCount"`
}

// ExternalBundleImportResult گزارش کامل و شفاف نتیجه ورود یکپارچه بسته ۴ فایلی.
type ExternalBundleImportResult struct {
	SnapshotID                int64    `json:"snapshotId"`
	ImportBatchID             int64    `json:"importBatchId,omitempty"`
	ProviderName              string   `json:"providerName"`
	GeoScope                  string   `json:"geoScope"`
	ProductMatchMode          string   `json:"productMatchMode"`
	CreatedProducts           int      `json:"createdProducts"`
	MatchedExistingProducts   int      `json:"matchedExistingProducts"`
	SkippedProducts           int      `json:"skippedProducts"`
	CreatedCategories         int      `json:"createdCategories"`
	TotalKeywordsUpserted     int      `json:"totalKeywordsUpserted"`
	CreatedNewKeywords        int      `json:"createdNewKeywords"`
	MatchedExistingKeywords   int      `json:"matchedExistingKeywords"`
	ProductKeywordLinksSaved  int      `json:"productKeywordLinksSaved"`
	UnmatchedLinkRows         int      `json:"unmatchedLinkRows"`
	KeywordMetricsSaved       int      `json:"keywordMetricsSaved"`
	DataAvailableMetrics      int      `json:"dataAvailableMetrics"`
	NoDataMetrics             int      `json:"noDataMetrics"`
	MonthlyVolumePointsSaved  int      `json:"monthlyVolumePointsSaved"`
	ScoredProducts            int      `json:"scoredProducts"`
	InsufficientScoreProducts int      `json:"insufficientScoreProducts"`
	Warnings                  []string `json:"warnings"`
	DurationMs                int64    `json:"durationMs"`
}

// ExternalBundleImportService سرویس ورود دقیق بسته ۴ فایلی (Products، Product Keywords، Central Keywords، Monthly Metrics).
type ExternalBundleImportService struct {
	db          *sqlite.Database
	historyRepo analytics.HistoryRepository
	scoringSvc  *ScoringService
	log         *logger.Logger
}

// NewExternalBundleImportService نمونه جدید سرویس ورود بسته یکپارچه را می‌سازد.
func NewExternalBundleImportService(
	db *sqlite.Database,
	historyRepo analytics.HistoryRepository,
	scoringSvc *ScoringService,
	log *logger.Logger,
) *ExternalBundleImportService {
	return &ExternalBundleImportService{
		db:          db,
		historyRepo: historyRepo,
		scoringSvc:  scoringSvc,
		log:         log,
	}
}

// CheckExternalBundleFile سرستون‌ها و نوع فایل انتخاب‌شده را به‌صورت خودکار تشخیص می‌دهد.
func (s *ExternalBundleImportService) CheckExternalBundleFile(filePath string) (ExternalBundleFileCheck, error) {
	headers, rows, err := readTabularFile(filePath, "")
	if err != nil {
		return ExternalBundleFileCheck{}, err
	}
	return ExternalBundleFileCheck{
		FilePath:     strings.TrimSpace(filePath),
		FileName:     filepath.Base(strings.TrimSpace(filePath)),
		DetectedType: detectExternalBundleFileType(headers),
		Headers:      headers,
		RowCount:     len(rows),
	}, nil
}

func detectExternalBundleFileType(headers []string) string {
	has := func(aliases ...string) bool {
		return findExactHeaderIndex(headers, aliases) >= 0
	}
	if has("year") && has("month") && has("monthly_searches") {
		return "monthly_metrics"
	}
	if has("monthly_search_volumes_json") || has("connected_product_ids") || has("number_of_connected_products") {
		return "central_keywords"
	}
	if has("product_id") && has("keyword_id") && (has("relevance_score") || has("approval_status") || has("keyword_type")) {
		return "product_keywords"
	}
	if has("product_name", "name") && (has("product_id") || has("approved_keyword_ids") || has("seed_keywords") || has("source_website")) {
		return "products"
	}
	return "unknown"
}

type bundleKwKey struct {
	norm string
	lang string
}

type bundleKwMeta struct {
	term           string
	norm           string
	lang           string
	keywordType    string
	intentType     string
	isBrandKeyword bool
}

type bundleLinkAcc struct {
	productID      int64
	kwKey          bundleKwKey
	relevanceScore float64
	sourceType     string
	isExcluded     bool
}

type bundleMetricAcc struct {
	kwKey              bundleKwKey
	extKeywordID       string
	avgMonthlySearches *int64
	competition        string
	competitionIndex   *float64
	topBidLowMicros    *int64
	topBidHighMicros   *int64
	avgCpcUSD          *float64
	lowBidUSD          *float64
	highBidUSD         *float64
	closeVariants      string
	metricsStatus      string
	monthly            map[string]*int64 // year_month ("YYYY-MM") -> volume
}

type rawMonthlyJSONItem struct {
	Year            json.RawMessage `json:"year"`
	Month           json.RawMessage `json:"month"`
	MonthlySearches json.RawMessage `json:"monthly_searches"`
}

// ImportBundle فایل‌های بسته خروجی را به‌صورت اتمیک، بدون افت داده و با حفظ دقیق روابط Many-to-Many وارد دیتابیس می‌کند.
func (s *ExternalBundleImportService) ImportBundle(ctx context.Context, req ExternalBundleImportRequest) (ExternalBundleImportResult, error) {
	started := time.Now()

	prodPath := strings.TrimSpace(req.ProductsFilePath)
	pkPath := strings.TrimSpace(req.ProductKeywordsFilePath)
	ckPath := strings.TrimSpace(req.CentralKeywordsFilePath)
	mmPath := strings.TrimSpace(req.MonthlyMetricsFilePath)

	if prodPath == "" && pkPath == "" && ckPath == "" && mmPath == "" {
		return ExternalBundleImportResult{}, fmt.Errorf("حداقل یک فایل از بسته خروجی باید انتخاب شود")
	}

	for label, p := range map[string]string{
		"Products":         prodPath,
		"Product Keywords": pkPath,
		"Central Keywords": ckPath,
		"Monthly Metrics":  mmPath,
	} {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err != nil || info.IsDir() {
			return ExternalBundleImportResult{}, fmt.Errorf("فایل %s معتبر و قابل دسترسی نیست", label)
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".csv" && ext != ".xlsx" {
			return ExternalBundleImportResult{}, fmt.Errorf("فرمت فایل %s (%q) پشتیبانی نمی‌شود؛ فقط CSV و Excel (.xlsx) مجاز است", label, ext)
		}
	}

	providerName := strings.TrimSpace(req.ProviderName)
	if providerName == "" {
		providerName = "google_ads"
	}
	geoScope := strings.TrimSpace(req.GeoScope)
	if geoScope == "" {
		geoScope = "Global-FA"
	}
	matchMode := strings.TrimSpace(strings.ToLower(req.ProductMatchMode))
	switch matchMode {
	case "", "match_or_create":
		matchMode = "match_or_create"
	case "always_create", "match_only":
	default:
		matchMode = "match_or_create"
	}

	res := ExternalBundleImportResult{
		ProviderName:     providerName,
		GeoScope:         geoScope,
		ProductMatchMode: matchMode,
		Warnings:         make([]string, 0),
	}
	addWarning := func(msg string) {
		if len(res.Warnings) < 25 {
			res.Warnings = append(res.Warnings, msg)
		}
	}

	// نگاشت‌های میانی برای اتصال دقیق بین ۴ فایل
	extProdToInternalID := make(map[string]int64)
	extProdBrand := make(map[string]string)
	fallbackProdExtKwIDs := make(map[int64][]string)
	affectedProductIDs := make(map[int64]struct{})

	existingByURL := make(map[string]int64)
	existingByExtCode := make(map[string]int64)
	existingByNormName := make(map[string]int64)

	if err := s.loadExistingProductLookups(ctx, existingByURL, existingByExtCode, existingByNormName); err != nil {
		return res, err
	}

	// -------------------------------------------------------------------------
	// مرحله ۱: ورود یا تطبیق فایل Products
	// -------------------------------------------------------------------------
	if prodPath != "" {
		headers, rows, err := readTabularFile(prodPath, "")
		if err != nil {
			return res, fmt.Errorf("خطا در خواندن فایل Products: %w", err)
		}
		if err := s.importProductsPhase(
			ctx,
			prodPath,
			headers,
			rows,
			matchMode,
			existingByURL,
			existingByExtCode,
			existingByNormName,
			extProdToInternalID,
			extProdBrand,
			fallbackProdExtKwIDs,
			affectedProductIDs,
			&res,
			addWarning,
		); err != nil {
			return res, err
		}
	}

	// -------------------------------------------------------------------------
	// مرحله ۲: پارس و تجمیع فایل‌های Product Keywords، Central Keywords و Monthly Metrics
	// -------------------------------------------------------------------------
	kwMetaMap := make(map[bundleKwKey]*bundleKwMeta)
	metricMap := make(map[bundleKwKey]*bundleMetricAcc)
	extKwIDToKey := make(map[string]bundleKwKey)
	linkMap := make(map[string]*bundleLinkAcc) // key: "<productID>|<norm>|<lang>"

	ensureKwMeta := func(term string) (bundleKwKey, *bundleKwMeta, bool) {
		cleanTerm := strings.TrimSpace(term)
		norm := textutil.NormalizePersian(cleanTerm)
		if norm == "" {
			return bundleKwKey{}, nil, false
		}
		lang := detectKeywordLanguage(norm)
		k := bundleKwKey{norm: norm, lang: lang}
		m, ok := kwMetaMap[k]
		if !ok {
			m = &bundleKwMeta{
				term:        cleanTerm,
				norm:        norm,
				lang:        lang,
				keywordType: "related",
				intentType:  "unknown",
			}
			kwMetaMap[k] = m
		}
		return k, m, true
	}

	ensureMetric := func(k bundleKwKey) *bundleMetricAcc {
		m, ok := metricMap[k]
		if !ok {
			m = &bundleMetricAcc{
				kwKey:   k,
				monthly: make(map[string]*int64),
			}
			metricMap[k] = m
		}
		return m
	}

	resolveInternalProduct := func(extProdID string, prodName string) int64 {
		idStr := strings.TrimSpace(extProdID)
		if idStr != "" {
			if pid, ok := extProdToInternalID[idStr]; ok {
				return pid
			}
			if pid, ok := existingByExtCode[idStr]; ok {
				extProdToInternalID[idStr] = pid
				return pid
			}
		}
		normName := textutil.NormalizePersian(prodName)
		if normName != "" {
			if pid, ok := existingByNormName[normName]; ok {
				if idStr != "" {
					extProdToInternalID[idStr] = pid
				}
				return pid
			}
		}
		return 0
	}

	addLink := func(productID int64, k bundleKwKey, relevance float64, sourceType string, excluded bool) {
		lk := fmt.Sprintf("%d|%s|%s", productID, k.norm, k.lang)
		if existing, ok := linkMap[lk]; ok {
			if relevance > existing.relevanceScore {
				existing.relevanceScore = relevance
			}
			if !excluded {
				existing.isExcluded = false
			}
			return
		}
		linkMap[lk] = &bundleLinkAcc{
			productID:      productID,
			kwKey:          k,
			relevanceScore: relevance,
			sourceType:     sourceType,
			isExcluded:     excluded,
		}
		affectedProductIDs[productID] = struct{}{}
	}

	// ۲-الف: فایل Product Keywords (رابط دقیق Many-to-Many)
	if pkPath != "" {
		headers, rows, err := readTabularFile(pkPath, "")
		if err != nil {
			return res, fmt.Errorf("خطا در خواندن فایل Product Keywords: %w", err)
		}

		prodIDCol := findExactHeaderIndex(headers, []string{"product_id", "product id"})
		prodNameCol := findExactHeaderIndex(headers, []string{"product_name", "product name", "name"})
		brandCol := findExactHeaderIndex(headers, []string{"brand"})
		kwIDCol := findExactHeaderIndex(headers, []string{"keyword_id", "keyword id"})
		kwCol := findExactHeaderIndex(headers, []string{"keyword", "term", "query"})
		kwTypeCol := findExactHeaderIndex(headers, []string{"keyword_type", "keyword type", "type"})
		relCol := findExactHeaderIndex(headers, []string{"relevance_score", "relevance score", "relevance"})
		avgCol := findExactHeaderIndex(headers, []string{"average_monthly_searches", "avg_monthly_searches", "avg monthly searches", "search_volume"})
		compCol := findExactHeaderIndex(headers, []string{"competition"})
		compIdxCol := findExactHeaderIndex(headers, []string{"competition_index", "competition index"})
		lowBidCol := findExactHeaderIndex(headers, []string{"low_top_of_page_bid", "low_bid", "top_bid_low"})
		highBidCol := findExactHeaderIndex(headers, []string{"high_top_of_page_bid", "high_bid", "top_bid_high"})
		cpcCol := findExactHeaderIndex(headers, []string{"average_cpc", "avg_cpc", "cpc"})
		approvalCol := findExactHeaderIndex(headers, []string{"approval_status", "status"})

		if kwCol < 0 {
			return res, fmt.Errorf("ستون keyword در فایل Product Keywords یافت نشد")
		}
		if prodIDCol < 0 && prodNameCol < 0 {
			return res, fmt.Errorf("ستون product_id یا product_name در فایل Product Keywords یافت نشد")
		}

		for _, cols := range rows {
			term := strings.TrimSpace(cellAt(cols, kwCol))
			k, meta, ok := ensureKwMeta(term)
			if !ok {
				continue
			}

			extKwID := strings.TrimSpace(cellAt(cols, kwIDCol))
			if extKwID != "" {
				extKwIDToKey[extKwID] = k
			}

			extProdID := strings.TrimSpace(cellAt(cols, prodIDCol))
			prodName := strings.TrimSpace(cellAt(cols, prodNameCol))
			brand := strings.TrimSpace(cellAt(cols, brandCol))
			if brand == "" && extProdID != "" {
				brand = extProdBrand[extProdID]
			}

			kwType, intentType, isBrand := mapExternalKeywordType(cellAt(cols, kwTypeCol), k.norm, brand)
			mergeKwMeta(meta, kwType, intentType, isBrand)

			internalProdID := resolveInternalProduct(extProdID, prodName)
			if internalProdID <= 0 {
				res.UnmatchedLinkRows++
			} else {
				rel := normalizeExternalRelevance(cellAt(cols, relCol))
				excluded := isExternalApprovalExcluded(cellAt(cols, approvalCol))
				addLink(internalProdID, k, rel, "extracted", excluded)
			}

			// ذخیره آمار موجود در ردیف Product Keywords (در صورت نبودن Central Keywords باز هم آمار ذخیره می‌شود)
			acc := ensureMetric(k)
			if extKwID != "" && acc.extKeywordID == "" {
				acc.extKeywordID = extKwID
			}
			applyMetricFields(
				acc,
				cellAt(cols, avgCol),
				cellAt(cols, compCol),
				cellAt(cols, compIdxCol),
				cellAt(cols, lowBidCol),
				cellAt(cols, highBidCol),
				cellAt(cols, cpcCol),
				"",
				"",
				false,
			)
		}
	}

	// ۲-ب: فایل Central Keywords (بانک مرکزی کلمات یکتا + JSON آمار ۱۲/۲۴ ماهه)
	if ckPath != "" {
		headers, rows, err := readTabularFile(ckPath, "")
		if err != nil {
			return res, fmt.Errorf("خطا در خواندن فایل Central Keywords: %w", err)
		}

		kwIDCol := findExactHeaderIndex(headers, []string{"keyword_id", "keyword id"})
		kwCol := findExactHeaderIndex(headers, []string{"keyword", "term", "query"})
		avgCol := findExactHeaderIndex(headers, []string{"average_monthly_searches", "avg_monthly_searches", "avg monthly searches", "search_volume"})
		compCol := findExactHeaderIndex(headers, []string{"competition"})
		compIdxCol := findExactHeaderIndex(headers, []string{"competition_index", "competition index"})
		lowBidCol := findExactHeaderIndex(headers, []string{"low_bid", "low_top_of_page_bid", "top_bid_low"})
		highBidCol := findExactHeaderIndex(headers, []string{"high_bid", "high_top_of_page_bid", "top_bid_high"})
		cpcCol := findExactHeaderIndex(headers, []string{"average_cpc", "avg_cpc", "cpc"})
		connProdIDsCol := findExactHeaderIndex(headers, []string{"connected_product_ids", "connected product ids"})
		closeVarCol := findExactHeaderIndex(headers, []string{"close_variants", "close variants"})
		monthlyJSONCol := findExactHeaderIndex(headers, []string{"monthly_search_volumes_json", "monthly_volumes_json", "monthly_json"})
		statusCol := findExactHeaderIndex(headers, []string{"metrics_status", "status"})

		if kwCol < 0 {
			return res, fmt.Errorf("ستون keyword در فایل Central Keywords یافت نشد")
		}

		for rIdx, cols := range rows {
			term := strings.TrimSpace(cellAt(cols, kwCol))
			norm := textutil.NormalizePersian(term)
			if norm == "" {
				continue
			}
			lang := detectKeywordLanguage(norm)
			k := bundleKwKey{norm: norm, lang: lang}

			connIDs := splitPipeList(cellAt(cols, connProdIDsCol))
			resolvedConnProds := make([]int64, 0, len(connIDs))
			for _, cid := range connIDs {
				if pid := resolveInternalProduct(cid, ""); pid > 0 {
					resolvedConnProds = append(resolvedConnProds, pid)
				}
			}

			_, alreadyLinkedInPK := kwMetaMap[k]
			if !req.IncludeUnconnectedCentralKeywords && !alreadyLinkedInPK && len(resolvedConnProds) == 0 {
				continue
			}

			k, _, ok := ensureKwMeta(term)
			if !ok {
				continue
			}
			extKwID := strings.TrimSpace(cellAt(cols, kwIDCol))
			if extKwID != "" {
				extKwIDToKey[extKwID] = k
			}

			// اگر فایل Product Keywords داده نشده بود یا برخی ارتباط‌ها در آن نبود، از connected_product_ids تکمیل کن
			for _, pid := range resolvedConnProds {
				addLink(pid, k, 0.85, "extracted", false)
			}

			acc := ensureMetric(k)
			if extKwID != "" {
				acc.extKeywordID = extKwID
			}
			applyMetricFields(
				acc,
				cellAt(cols, avgCol),
				cellAt(cols, compCol),
				cellAt(cols, compIdxCol),
				cellAt(cols, lowBidCol),
				cellAt(cols, highBidCol),
				cellAt(cols, cpcCol),
				cellAt(cols, closeVarCol),
				cellAt(cols, statusCol),
				true, // Central Keywords اولویت بالاتری برای متریک کلیدواژه دارد
			)

			rawJSON := strings.TrimSpace(cellAt(cols, monthlyJSONCol))
			if rawJSON != "" {
				points, parseErr := parseMonthlyVolumesJSON(rawJSON)
				if parseErr != nil {
					addWarning(fmt.Sprintf("ردیف %d فایل Central Keywords (%s): خطا در خواندن JSON ماهانه (%v)", rIdx+2, term, parseErr))
				} else {
					for ym, vol := range points {
						acc.monthly[ym] = vol
					}
				}
			}
		}
	}

	// تکمیل ارتباط‌های احتمالی از ستون approved_keyword_ids در فایل Products (اگر Product Keywords نداده شده باشد)
	if len(fallbackProdExtKwIDs) > 0 {
		for pid, extKwIDs := range fallbackProdExtKwIDs {
			for _, ekid := range extKwIDs {
				if k, ok := extKwIDToKey[ekid]; ok {
					addLink(pid, k, 0.85, "extracted", false)
				}
			}
		}
	}

	// ۲-ج: فایل Monthly Metrics (سری زمانی ماهانه ردیفی — اختیاری و ادغام‌شونده بدون تکرار)
	if mmPath != "" {
		headers, rows, err := readTabularFile(mmPath, "")
		if err != nil {
			return res, fmt.Errorf("خطا در خواندن فایل Monthly Metrics: %w", err)
		}

		kwIDCol := findExactHeaderIndex(headers, []string{"keyword_id", "keyword id"})
		kwCol := findExactHeaderIndex(headers, []string{"keyword", "term", "query"})
		yearCol := findExactHeaderIndex(headers, []string{"year"})
		monthCol := findExactHeaderIndex(headers, []string{"month"})
		monthlyValCol := findExactHeaderIndex(headers, []string{"monthly_searches", "monthly searches", "search_volume", "volume"})
		avgCol := findExactHeaderIndex(headers, []string{"average_monthly_searches", "avg_monthly_searches"})
		compCol := findExactHeaderIndex(headers, []string{"competition"})

		if yearCol < 0 || monthCol < 0 || monthlyValCol < 0 {
			return res, fmt.Errorf("ستون‌های الزامی year، month و monthly_searches در فایل Monthly Metrics یافت نشدند")
		}
		if kwCol < 0 && kwIDCol < 0 {
			return res, fmt.Errorf("ستون keyword یا keyword_id در فایل Monthly Metrics یافت نشد")
		}

		for _, cols := range rows {
			extKwID := strings.TrimSpace(cellAt(cols, kwIDCol))
			term := strings.TrimSpace(cellAt(cols, kwCol))

			var k bundleKwKey
			var found bool
			if extKwID != "" {
				if mapped, ok := extKwIDToKey[extKwID]; ok {
					k = mapped
					found = true
				}
			}
			if !found && term != "" {
				norm := textutil.NormalizePersian(term)
				if norm != "" {
					cand := bundleKwKey{norm: norm, lang: detectKeywordLanguage(norm)}
					if _, exists := kwMetaMap[cand]; exists {
						k = cand
						found = true
					} else if req.IncludeUnconnectedCentralKeywords || (pkPath == "" && ckPath == "") {
						k, _, found = ensureKwMeta(term)
					}
				}
			}
			if !found {
				continue
			}

			ym := formatExternalYearMonth(cellAt(cols, yearCol), cellAt(cols, monthCol))
			if ym == "" {
				continue
			}

			acc := ensureMetric(k)
			if extKwID != "" && acc.extKeywordID == "" {
				acc.extKeywordID = extKwID
			}
			mvVal, _, _ := parseKeywordVolumeCell(cellAt(cols, monthlyValCol))
			if mvVal != nil {
				acc.monthly[ym] = mvVal
			} else if _, already := acc.monthly[ym]; !already {
				acc.monthly[ym] = nil
			}
			applyMetricFields(acc, cellAt(cols, avgCol), cellAt(cols, compCol), "", "", "", "", "", "", false)
		}
	}

	// -------------------------------------------------------------------------
	// مرحله ۳: ذخیره اتمیک کلیدواژه‌ها، ارتباط محصولات، Snapshot و متریک‌های ماهانه
	// -------------------------------------------------------------------------
	summary := strings.TrimSpace(req.ScopeSummary)
	if summary == "" {
		parts := make([]string, 0, 4)
		if prodPath != "" {
			parts = append(parts, filepath.Base(prodPath))
		}
		if pkPath != "" {
			parts = append(parts, filepath.Base(pkPath))
		}
		if ckPath != "" {
			parts = append(parts, filepath.Base(ckPath))
		}
		if mmPath != "" {
			parts = append(parts, filepath.Base(mmPath))
		}
		summary = fmt.Sprintf("ورود بسته کامل کلیدواژه و محصولات (%s)", strings.Join(parts, " + "))
	}

	snap, err := s.historyRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "external_bundle_import",
		ScopeSummary: summary,
		TargetCount:  len(metricMap),
	})
	if err != nil {
		return res, err
	}
	res.SnapshotID = snap.ID

	if err := s.persistKeywordsLinksAndMetrics(
		ctx,
		snap.ID,
		providerName,
		geoScope,
		kwMetaMap,
		linkMap,
		metricMap,
		&res,
	); err != nil {
		_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:  snap.ID,
			FailedCount: len(metricMap),
			Status:      common.StatusFailed,
		})
		return res, err
	}

	_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
		SnapshotID:     snap.ID,
		CompletedCount: res.DataAvailableMetrics,
		NoDataCount:    res.NoDataMetrics,
		Status:         common.StatusCompleted,
	})

	// -------------------------------------------------------------------------
	// مرحله ۴: محاسبه خودکار امتیاز تقاضا و فرصت تجاری (در صورت فعال بودن گزینه)
	// -------------------------------------------------------------------------
	if req.AutoCalculateScores && s.scoringSvc != nil && len(affectedProductIDs) > 0 {
		snapID := snap.ID
		pids := make([]int64, 0, len(affectedProductIDs))
		for pid := range affectedProductIDs {
			pids = append(pids, pid)
		}
		sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })

		for _, pid := range pids {
			scored, scoreErr := s.scoringSvc.ScoreProduct(ctx, pid, &snapID)
			if scoreErr != nil {
				continue
			}
			if scored.DemandScore != nil {
				res.ScoredProducts++
			} else {
				res.InsufficientScoreProducts++
			}
		}
	}

	res.DurationMs = time.Since(started).Milliseconds()

	if s.log != nil {
		s.log.Info(ctx, "external_bundle_import", fmt.Sprintf(
			"ورود بسته یکپارچه تکمیل شد (Snapshot #%d — %d محصول جدید، %d محصول منطبق، %d اتصال، %d متریک، %d نقطه ماهانه).",
			res.SnapshotID, res.CreatedProducts, res.MatchedExistingProducts, res.ProductKeywordLinksSaved, res.KeywordMetricsSaved, res.MonthlyVolumePointsSaved,
		), map[string]any{
			"snapshotId":               res.SnapshotID,
			"importBatchId":            res.ImportBatchID,
			"createdProducts":          res.CreatedProducts,
			"matchedExistingProducts":  res.MatchedExistingProducts,
			"productKeywordLinksSaved": res.ProductKeywordLinksSaved,
			"keywordMetricsSaved":      res.KeywordMetricsSaved,
			"monthlyVolumePointsSaved": res.MonthlyVolumePointsSaved,
			"scoredProducts":           res.ScoredProducts,
			"durationMs":               res.DurationMs,
		})
	}

	return res, nil
}

func (s *ExternalBundleImportService) loadExistingProductLookups(
	ctx context.Context,
	byURL map[string]int64,
	byExtCode map[string]int64,
	byNormName map[string]int64,
) error {
	rows, err := s.db.DB().QueryContext(ctx, `
		SELECT id, external_code, normalized_name
		FROM products
		WHERE is_merged = 0
		ORDER BY id ASC;
	`)
	if err != nil {
		return fmt.Errorf("خطا در بارگذاری فهرست محصولات موجود: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var extCode, normName string
		if err := rows.Scan(&id, &extCode, &normName); err != nil {
			return err
		}
		if ec := strings.TrimSpace(extCode); ec != "" {
			if _, ok := byExtCode[ec]; !ok {
				byExtCode[ec] = id
			}
		}
		if nn := strings.TrimSpace(normName); nn != "" {
			if _, ok := byNormName[nn]; !ok {
				byNormName[nn] = id
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	srcRows, err := s.db.DB().QueryContext(ctx, `
		SELECT ps.product_id, ps.source_url, ps.source_product_id
		FROM product_sources ps
		INNER JOIN products p ON p.id = ps.product_id
		WHERE p.is_merged = 0
		ORDER BY ps.id ASC;
	`)
	if err != nil {
		return fmt.Errorf("خطا در بارگذاری آدرس‌های محصولات موجود: %w", err)
	}
	defer srcRows.Close()

	for srcRows.Next() {
		var pid int64
		var srcURL, srcProdID string
		if err := srcRows.Scan(&pid, &srcURL, &srcProdID); err != nil {
			return err
		}
		if u := normalizeURLKey(srcURL); u != "" {
			if _, ok := byURL[u]; !ok {
				byURL[u] = pid
			}
		}
		if sp := strings.TrimSpace(srcProdID); sp != "" {
			if _, ok := byExtCode[sp]; !ok {
				byExtCode[sp] = pid
			}
		}
	}
	return srcRows.Err()
}

func (s *ExternalBundleImportService) importProductsPhase(
	ctx context.Context,
	prodPath string,
	headers []string,
	rows [][]string,
	matchMode string,
	existingByURL map[string]int64,
	existingByExtCode map[string]int64,
	existingByNormName map[string]int64,
	extProdToInternalID map[string]int64,
	extProdBrand map[string]string,
	fallbackProdExtKwIDs map[int64][]string,
	affectedProductIDs map[int64]struct{},
	res *ExternalBundleImportResult,
	addWarning func(string),
) error {
	idCol := findExactHeaderIndex(headers, []string{"product_id", "product id", "id"})
	nameCol := findExactHeaderIndex(headers, []string{"product_name", "product name", "name", "title", "نام محصول"})
	brandCol := findExactHeaderIndex(headers, []string{"brand", "برند"})
	catCol := findExactHeaderIndex(headers, []string{"category", "دسته بندی", "دسته‌بندی"})
	priceCol := findExactHeaderIndex(headers, []string{"price", "sell_price", "قیمت"})
	stockCol := findExactHeaderIndex(headers, []string{"stock", "stock_status", "موجودی"})
	descCol := findExactHeaderIndex(headers, []string{"description", "توضیحات"})
	siteCol := findExactHeaderIndex(headers, []string{"source_website", "source_site", "website", "سایت منبع"})
	urlCol := findExactHeaderIndex(headers, []string{"product_url", "source_url", "url", "لینک محصول"})
	seedKwCol := findExactHeaderIndex(headers, []string{"seed_keywords", "raw_keywords"})
	appKwIDsCol := findExactHeaderIndex(headers, []string{"approved_keyword_ids"})
	appKwCol := findExactHeaderIndex(headers, []string{"approved_keywords"})

	if nameCol < 0 {
		return fmt.Errorf("ستون product_name (یا name) در فایل Products یافت نشد")
	}

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var batchIDNull sql.NullInt64
		if matchMode != "match_only" {
			batchRes, err := tx.ExecContext(ctx, `
				INSERT INTO import_batches (file_name, sheet_name, default_source_site, total_rows)
				VALUES (?, '', 'external_bundle', ?)
			`, filepath.Base(prodPath), len(rows))
			if err != nil {
				return fmt.Errorf("خطا در ایجاد بسته ورود محصولات: %w", err)
			}
			bid, err := batchRes.LastInsertId()
			if err != nil {
				return err
			}
			batchIDNull = sql.NullInt64{Int64: bid, Valid: true}
		}

		// کش دسته‌بندی‌های موجود (slug -> {id, parentID})
		type catInfo struct {
			id       int64
			parentID sql.NullInt64
		}
		catBySlug := make(map[string]catInfo)
		catRows, err := tx.QueryContext(ctx, "SELECT id, slug, parent_id FROM categories;")
		if err != nil {
			return err
		}
		for catRows.Next() {
			var cid int64
			var slug string
			var pid sql.NullInt64
			if scanErr := catRows.Scan(&cid, &slug, &pid); scanErr != nil {
				_ = catRows.Close()
				return scanErr
			}
			catBySlug[slug] = catInfo{id: cid, parentID: pid}
		}
		if err := catRows.Close(); err != nil {
			return err
		}

		insertCatStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO categories (name, slug, parent_id, source_type, status, is_confirmed, import_batch_id)
			VALUES (?, ?, ?, 'import', 'confirmed', 1, ?)
		`)
		if err != nil {
			return err
		}
		defer insertCatStmt.Close()

		insertProdStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO products (
				external_code, name, normalized_name, brand, category_id, raw_import_category, description, processing_status, import_batch_id
			) VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?)
		`)
		if err != nil {
			return err
		}
		defer insertProdStmt.Close()

		insertProdCatStmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO product_categories (product_id, category_id, is_primary, source_type)
			VALUES (?, ?, 1, 'import')
		`)
		if err != nil {
			return err
		}
		defer insertProdCatStmt.Close()

		insertSourceStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_sources (
				product_id, original_product_id, source_site, source_url, source_product_id,
				buy_price, sell_price, stock_status, raw_keywords
			) VALUES (?, ?, ?, ?, ?, NULL, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer insertSourceStmt.Close()

		updateExtCodeStmt, err := tx.PrepareContext(ctx, `
			UPDATE products
			SET external_code = CASE WHEN TRIM(external_code) = '' THEN ? ELSE external_code END,
			    brand = CASE WHEN TRIM(brand) = '' THEN ? ELSE brand END,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`)
		if err != nil {
			return err
		}
		defer updateExtCodeStmt.Close()

		resolveCategoryHierarchy := func(rawCat string) (sql.NullInt64, error) {
			trimmed := strings.TrimSpace(rawCat)
			if trimmed == "" {
				return sql.NullInt64{}, nil
			}
			segments := splitCategoryPath(trimmed)
			if len(segments) == 0 {
				return sql.NullInt64{}, nil
			}

			var parentID sql.NullInt64
			var parentSlug string
			for _, seg := range segments {
				baseSlug := textutil.MakeSlug(seg)
				chosenSlug := baseSlug

				if existing, ok := catBySlug[chosenSlug]; ok {
					// اگر slug موجود با همان والد است، از همان استفاده کن
					if sameNullInt64(existing.parentID, parentID) {
						parentID = sql.NullInt64{Int64: existing.id, Valid: true}
						parentSlug = chosenSlug
						continue
					}
					// اگر والد متفاوت است، با ترکیب slug والد متمایز کن
					if parentSlug != "" {
						chosenSlug = parentSlug + "-" + baseSlug
						if existing2, ok2 := catBySlug[chosenSlug]; ok2 {
							parentID = sql.NullInt64{Int64: existing2.id, Valid: true}
							parentSlug = chosenSlug
							continue
						}
					} else {
						// ریشه با slug یکسان
						parentID = sql.NullInt64{Int64: existing.id, Valid: true}
						parentSlug = chosenSlug
						continue
					}
				}

				cRes, execErr := insertCatStmt.ExecContext(ctx, seg, chosenSlug, parentID, batchIDNull)
				if execErr != nil {
					return sql.NullInt64{}, fmt.Errorf("خطا در ایجاد دسته‌بندی %q: %w", seg, execErr)
				}
				newID, idErr := cRes.LastInsertId()
				if idErr != nil {
					return sql.NullInt64{}, idErr
				}
				catBySlug[chosenSlug] = catInfo{id: newID, parentID: parentID}
				res.CreatedCategories++
				parentID = sql.NullInt64{Int64: newID, Valid: true}
				parentSlug = chosenSlug
			}

			return parentID, nil
		}

		for rIdx, cols := range rows {
			name := strings.TrimSpace(cellAt(cols, nameCol))
			if name == "" {
				res.SkippedProducts++
				continue
			}

			extID := strings.TrimSpace(cellAt(cols, idCol))
			brand := strings.TrimSpace(cellAt(cols, brandCol))
			rawCat := strings.TrimSpace(cellAt(cols, catCol))
			rawPrice := strings.TrimSpace(cellAt(cols, priceCol))
			stock := textutil.NormalizeStockStatus(cellAt(cols, stockCol))
			desc := strings.TrimSpace(cellAt(cols, descCol))
			site := strings.TrimSpace(cellAt(cols, siteCol))
			prodURL := strings.TrimSpace(cellAt(cols, urlCol))
			normName := textutil.NormalizePersian(name)

			if extID != "" && brand != "" {
				extProdBrand[extID] = brand
			}

			var matchedID int64
			if matchMode != "always_create" {
				if uKey := normalizeURLKey(prodURL); uKey != "" {
					matchedID = existingByURL[uKey]
				}
				if matchedID == 0 && extID != "" {
					matchedID = existingByExtCode[extID]
				}
				if matchedID == 0 && normName != "" {
					matchedID = existingByNormName[normName]
				}
			}

			if matchedID > 0 {
				if extID != "" {
					extProdToInternalID[extID] = matchedID
				}
				if _, err := updateExtCodeStmt.ExecContext(ctx, extID, brand, matchedID); err != nil {
					return err
				}
				res.MatchedExistingProducts++
				affectedProductIDs[matchedID] = struct{}{}
				if appIDs := splitPipeList(cellAt(cols, appKwIDsCol)); len(appIDs) > 0 {
					fallbackProdExtKwIDs[matchedID] = appIDs
				}
				continue
			}

			if matchMode == "match_only" {
				res.SkippedProducts++
				continue
			}

			sellPrice, _ := textutil.ParseOptionalPrice(rawPrice)
			var sellPriceNull sql.NullInt64
			if sellPrice != nil {
				sellPriceNull = sql.NullInt64{Int64: *sellPrice, Valid: true}
			}

			catID, catErr := resolveCategoryHierarchy(rawCat)
			if catErr != nil {
				addWarning(fmt.Sprintf("ردیف %d محصول (%s): %v", rIdx+2, name, catErr))
			}

			pRes, err := insertProdStmt.ExecContext(
				ctx,
				extID,
				name,
				normName,
				brand,
				catID,
				rawCat,
				desc,
				batchIDNull,
			)
			if err != nil {
				return fmt.Errorf("خطا در درج محصول ردیف %d (%s): %w", rIdx+2, name, err)
			}
			productID, err := pRes.LastInsertId()
			if err != nil {
				return err
			}

			if catID.Valid {
				if _, err := insertProdCatStmt.ExecContext(ctx, productID, catID.Int64); err != nil {
					return err
				}
			}

			rawKw := strings.TrimSpace(cellAt(cols, appKwCol))
			if rawKw == "" {
				rawKw = strings.TrimSpace(cellAt(cols, seedKwCol))
			}

			if _, err := insertSourceStmt.ExecContext(
				ctx,
				productID,
				productID,
				site,
				prodURL,
				extID,
				sellPriceNull,
				stock,
				rawKw,
			); err != nil {
				return fmt.Errorf("خطا در درج منبع محصول ردیف %d: %w", rIdx+2, err)
			}

			res.CreatedProducts++
			affectedProductIDs[productID] = struct{}{}
			if extID != "" {
				extProdToInternalID[extID] = productID
				existingByExtCode[extID] = productID
			}
			if uKey := normalizeURLKey(prodURL); uKey != "" {
				existingByURL[uKey] = productID
			}
			if normName != "" {
				existingByNormName[normName] = productID
			}
			if appIDs := splitPipeList(cellAt(cols, appKwIDsCol)); len(appIDs) > 0 {
				fallbackProdExtKwIDs[productID] = appIDs
			}
		}

		if batchIDNull.Valid {
			if res.CreatedProducts == 0 {
				_, _ = tx.ExecContext(ctx, "DELETE FROM import_batches WHERE id = ?;", batchIDNull.Int64)
			} else {
				res.ImportBatchID = batchIDNull.Int64
				if _, err := tx.ExecContext(ctx, `
					UPDATE import_batches
					SET imported_count = ?,
					    skipped_empty_name_count = ?,
					    created_categories_count = ?
					WHERE id = ?
				`, res.CreatedProducts, res.SkippedProducts, res.CreatedCategories, batchIDNull.Int64); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

func (s *ExternalBundleImportService) persistKeywordsLinksAndMetrics(
	ctx context.Context,
	snapshotID int64,
	providerName string,
	geoScope string,
	kwMetaMap map[bundleKwKey]*bundleKwMeta,
	linkMap map[string]*bundleLinkAcc,
	metricMap map[bundleKwKey]*bundleMetricAcc,
	res *ExternalBundleImportResult,
) error {
	nowStr := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		// ۱) بارگذاری کلمات کلیدی موجود در دیتابیس برای سرعت بالا
		existingKwIDs := make(map[bundleKwKey]int64)
		kwRows, err := tx.QueryContext(ctx, "SELECT id, normalized_term, language FROM keywords;")
		if err != nil {
			return fmt.Errorf("خطا در بارگذاری کلمات کلیدی موجود: %w", err)
		}
		for kwRows.Next() {
			var id int64
			var norm, lang string
			if scanErr := kwRows.Scan(&id, &norm, &lang); scanErr != nil {
				_ = kwRows.Close()
				return scanErr
			}
			existingKwIDs[bundleKwKey{norm: norm, lang: lang}] = id
		}
		if err := kwRows.Close(); err != nil {
			return err
		}

		insertKwStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keywords (term, normalized_term, language, keyword_type, intent_type, is_brand_keyword)
			VALUES (?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer insertKwStmt.Close()

		updateKwStmt, err := tx.PrepareContext(ctx, `
			UPDATE keywords
			SET keyword_type = CASE WHEN keyword_type IN ('', 'imported_metric', 'related') THEN ? ELSE keyword_type END,
			    intent_type = CASE WHEN intent_type IN ('', 'unknown') THEN ? ELSE intent_type END,
			    is_brand_keyword = MAX(is_brand_keyword, ?)
			WHERE id = ?
		`)
		if err != nil {
			return err
		}
		defer updateKwStmt.Close()

		kwKeyToID := make(map[bundleKwKey]int64, len(kwMetaMap))
		for k, meta := range kwMetaMap {
			brandInt := 0
			if meta.isBrandKeyword {
				brandInt = 1
			}
			if existID, ok := existingKwIDs[k]; ok {
				if _, err := updateKwStmt.ExecContext(ctx, meta.keywordType, meta.intentType, brandInt, existID); err != nil {
					return err
				}
				kwKeyToID[k] = existID
				res.MatchedExistingKeywords++
			} else {
				kRes, err := insertKwStmt.ExecContext(ctx, meta.term, meta.norm, meta.lang, meta.keywordType, meta.intentType, brandInt)
				if err != nil {
					return fmt.Errorf("خطا در ثبت کلیدواژه %q: %w", meta.term, err)
				}
				newID, err := kRes.LastInsertId()
				if err != nil {
					return err
				}
				kwKeyToID[k] = newID
				existingKwIDs[k] = newID
				res.CreatedNewKeywords++
			}
			res.TotalKeywordsUpserted++
		}

		// ۲) ثبت جدول رابط product_keywords
		upsertLinkStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_keywords (product_id, keyword_id, relevance_score, source_type, is_excluded)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(product_id, keyword_id) DO UPDATE SET
				relevance_score = MAX(product_keywords.relevance_score, excluded.relevance_score),
				source_type = CASE WHEN product_keywords.source_type = 'manual' THEN 'manual' ELSE excluded.source_type END,
				is_excluded = CASE WHEN product_keywords.source_type = 'manual' THEN product_keywords.is_excluded ELSE excluded.is_excluded END
		`)
		if err != nil {
			return err
		}
		defer upsertLinkStmt.Close()

		linkedProducts := make(map[int64]struct{})
		for _, link := range linkMap {
			kwID, ok := kwKeyToID[link.kwKey]
			if !ok || link.productID <= 0 {
				continue
			}
			exclInt := 0
			if link.isExcluded {
				exclInt = 1
			}
			if _, err := upsertLinkStmt.ExecContext(ctx, link.productID, kwID, link.relevanceScore, link.sourceType, exclInt); err != nil {
				return fmt.Errorf("خطا در ثبت ارتباط محصول #%d و کلیدواژه #%d: %w", link.productID, kwID, err)
			}
			res.ProductKeywordLinksSaved++
			if !link.isExcluded {
				linkedProducts[link.productID] = struct{}{}
			}
		}

		// ۳) ثبت تاریخچه متریک‌های کلیدواژه‌ها و سری‌های ماهانه
		insertMetricStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keyword_metrics_history (
				keyword_id, snapshot_id, provider_name, provider_request_id, fetched_at,
				period_start, period_end, geo_scope, data_type, unit,
				data_nature, data_status, validity_status,
				avg_monthly_searches, competition, competition_index,
				top_bid_low, top_bid_high, raw_meta_json
			) VALUES (?, ?, ?, '', ?, ?, ?, ?, 'search_volume', 'searches_per_month', 'source_estimated', ?, 'valid', ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer insertMetricStmt.Close()

		insertMonthlyStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO keyword_monthly_volumes (
				metric_history_id, keyword_id, year_month, search_volume, data_status
			) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(metric_history_id, year_month) DO NOTHING
		`)
		if err != nil {
			return err
		}
		defer insertMonthlyStmt.Close()

		for k, acc := range metricMap {
			kwID, ok := kwKeyToID[k]
			if !ok {
				continue
			}

			// مرتب‌سازی ماه‌ها برای محاسبه period_start و period_end
			months := make([]string, 0, len(acc.monthly))
			hasAnyMonthlyVal := false
			for ym, val := range acc.monthly {
				months = append(months, ym)
				if val != nil {
					hasAnyMonthlyVal = true
				}
			}
			sort.Strings(months)

			periodStart := ""
			periodEnd := ""
			if len(months) > 0 {
				periodStart = months[0]
				periodEnd = months[len(months)-1]
			}

			dataStatus := common.DataStatusNoData
			if acc.avgMonthlySearches != nil || hasAnyMonthlyVal || strings.EqualFold(acc.metricsStatus, "available") {
				if acc.avgMonthlySearches != nil || hasAnyMonthlyVal {
					dataStatus = common.DataStatusAvailable
				}
			}

			metaObj := map[string]any{
				"source": "external_bundle_import",
			}
			if acc.extKeywordID != "" {
				metaObj["external_keyword_id"] = acc.extKeywordID
			}
			if acc.avgCpcUSD != nil {
				metaObj["average_cpc_usd"] = *acc.avgCpcUSD
			}
			if acc.lowBidUSD != nil {
				metaObj["low_bid_usd"] = *acc.lowBidUSD
			}
			if acc.highBidUSD != nil {
				metaObj["high_bid_usd"] = *acc.highBidUSD
			}
			if acc.closeVariants != "" {
				metaObj["close_variants"] = acc.closeVariants
			}
			metaBytes, _ := json.Marshal(metaObj)

			var avgNull sql.NullInt64
			if acc.avgMonthlySearches != nil {
				avgNull = sql.NullInt64{Int64: *acc.avgMonthlySearches, Valid: true}
			}
			var compIdxNull sql.NullFloat64
			if acc.competitionIndex != nil {
				compIdxNull = sql.NullFloat64{Float64: *acc.competitionIndex, Valid: true}
			}
			var bidLowNull sql.NullInt64
			if acc.topBidLowMicros != nil {
				bidLowNull = sql.NullInt64{Int64: *acc.topBidLowMicros, Valid: true}
			}
			var bidHighNull sql.NullInt64
			if acc.topBidHighMicros != nil {
				bidHighNull = sql.NullInt64{Int64: *acc.topBidHighMicros, Valid: true}
			}

			mRes, err := insertMetricStmt.ExecContext(
				ctx,
				kwID,
				snapshotID,
				providerName,
				nowStr,
				periodStart,
				periodEnd,
				geoScope,
				string(dataStatus),
				avgNull,
				acc.competition,
				compIdxNull,
				bidLowNull,
				bidHighNull,
				string(metaBytes),
			)
			if err != nil {
				return fmt.Errorf("خطا در ثبت متریک کلیدواژه #%d: %w", kwID, err)
			}
			metricID, err := mRes.LastInsertId()
			if err != nil {
				return err
			}

			res.KeywordMetricsSaved++
			if dataStatus == common.DataStatusAvailable {
				res.DataAvailableMetrics++
			} else {
				res.NoDataMetrics++
			}

			for _, ym := range months {
				val := acc.monthly[ym]
				var volNull sql.NullInt64
				ptStatus := common.DataStatusNoData
				if val != nil {
					volNull = sql.NullInt64{Int64: *val, Valid: true}
					ptStatus = common.DataStatusAvailable
				}
				if _, err := insertMonthlyStmt.ExecContext(ctx, metricID, kwID, ym, volNull, string(ptStatus)); err != nil {
					return fmt.Errorf("خطا در ثبت آمار ماهانه کلیدواژه #%d (%s): %w", kwID, ym, err)
				}
				res.MonthlyVolumePointsSaved++
			}
		}

		// ۴) به‌روزرسانی وضعیت پردازش محصولاتی که کلیدواژه متصل دریافت کردند
		if len(linkedProducts) > 0 {
			updProdStmt, err := tx.PrepareContext(ctx, `
				UPDATE products
				SET processing_status = 'completed',
				    last_processed_at = ?,
				    updated_at = ?
				WHERE id = ?
			`)
			if err != nil {
				return err
			}
			defer updProdStmt.Close()

			for pid := range linkedProducts {
				if _, err := updProdStmt.ExecContext(ctx, nowStr, nowStr, pid); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

// --- توابع کمکی دقیق برای پارس و نگاشت داده‌های بسته ۴ فایلی ---

func findExactHeaderIndex(headers []string, aliases []string) int {
	normHeader := func(s string) string {
		n := textutil.NormalizePersian(s)
		n = strings.NewReplacer("_", " ", "-", " ").Replace(n)
		return strings.Join(strings.Fields(n), " ")
	}
	for idx, h := range headers {
		nh := normHeader(h)
		for _, a := range aliases {
			if nh == normHeader(a) {
				return idx
			}
		}
	}
	return -1
}

func detectKeywordLanguage(norm string) string {
	hasASCII := false
	for _, r := range norm {
		if r > 127 {
			return "fa"
		}
		if unicode.IsLetter(r) {
			hasASCII = true
		}
	}
	if hasASCII {
		return "en"
	}
	return "fa"
}

func mapExternalKeywordType(rawType string, normTerm string, brand string) (keywordType string, intentType string, isBrand bool) {
	t := strings.ToLower(strings.TrimSpace(rawType))
	switch t {
	case "transactional":
		keywordType = "purchase_intent"
		intentType = "transactional"
	case "commercial":
		keywordType = "commercial"
		intentType = "commercial"
	case "informational":
		keywordType = "informational"
		intentType = "informational"
	case "navigational":
		keywordType = "brand"
		intentType = "navigational"
	case "brand_model", "brand", "branded":
		keywordType = "brand"
		intentType = "navigational"
		isBrand = true
	case "primary":
		keywordType = "primary"
		intentType = "commercial"
	case "long_tail":
		keywordType = "long_tail"
		intentType = "commercial"
	default:
		keywordType = "related"
		intentType = "unknown"
	}

	// اگر نام برند در کلمه کلیدی وجود دارد، برچسب برند را نیز روشن کن
	normBrand := textutil.NormalizePersian(brand)
	if len([]rune(normBrand)) >= 2 && strings.Contains(normTerm, normBrand) {
		isBrand = true
	}
	return keywordType, intentType, isBrand
}

func mergeKwMeta(meta *bundleKwMeta, kwType string, intentType string, isBrand bool) {
	if meta.keywordType == "" || meta.keywordType == "related" {
		if kwType != "" && kwType != "related" {
			meta.keywordType = kwType
		}
	}
	if meta.intentType == "" || meta.intentType == "unknown" {
		if intentType != "" && intentType != "unknown" {
			meta.intentType = intentType
		}
	}
	if isBrand {
		meta.isBrandKeyword = true
	}
}

func normalizeExternalRelevance(raw string) float64 {
	v := parseOptionalFloat(raw)
	if v == nil || *v <= 0 {
		return 0.85
	}
	val := *v
	if val > 1.0 {
		val = val / 100.0
	}
	if val > 1.0 {
		val = 1.0
	}
	if val < 0.0 {
		val = 0.0
	}
	return math.Round(val*10000) / 10000
}

func isExternalApprovalExcluded(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	return s == "rejected" || s == "excluded" || s == "denied" || s == "false" || s == "0"
}

func parseBidUSDToMicros(raw string) (*int64, *float64) {
	f := parseOptionalFloat(raw)
	if f == nil || *f < 0 {
		return nil, nil
	}
	micros := int64(math.Round(*f * 1_000_000.0))
	usd := *f
	return &micros, &usd
}

func applyMetricFields(
	acc *bundleMetricAcc,
	rawAvg string,
	rawComp string,
	rawCompIdx string,
	rawLowBid string,
	rawHighBid string,
	rawCpc string,
	rawCloseVariants string,
	rawStatus string,
	overwrite bool,
) {
	if avg, _, _ := parseKeywordVolumeCell(rawAvg); avg != nil {
		if overwrite || acc.avgMonthlySearches == nil {
			acc.avgMonthlySearches = avg
		}
	}
	if comp := normalizeExternalCompetition(rawComp); comp != "" {
		if overwrite || acc.competition == "" {
			acc.competition = comp
		}
	}
	if compIdx := parseOptionalFloat(rawCompIdx); compIdx != nil {
		if overwrite || acc.competitionIndex == nil {
			acc.competitionIndex = compIdx
		}
	}
	if lowMicros, lowUSD := parseBidUSDToMicros(rawLowBid); lowMicros != nil {
		if overwrite || acc.topBidLowMicros == nil {
			acc.topBidLowMicros = lowMicros
			acc.lowBidUSD = lowUSD
		}
	}
	if highMicros, highUSD := parseBidUSDToMicros(rawHighBid); highMicros != nil {
		if overwrite || acc.topBidHighMicros == nil {
			acc.topBidHighMicros = highMicros
			acc.highBidUSD = highUSD
		}
	}
	if cpc := parseOptionalFloat(rawCpc); cpc != nil && *cpc >= 0 {
		if overwrite || acc.avgCpcUSD == nil {
			acc.avgCpcUSD = cpc
		}
	}
	if cv := strings.TrimSpace(rawCloseVariants); cv != "" {
		if overwrite || acc.closeVariants == "" {
			acc.closeVariants = cv
		}
	}
	if st := strings.TrimSpace(rawStatus); st != "" {
		if overwrite || acc.metricsStatus == "" {
			acc.metricsStatus = st
		}
	}
}

func normalizeExternalCompetition(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "unspecified", "unknown", "-", "—":
		return ""
	case "low", "کم", "پایین":
		return "low"
	case "medium", "med", "متوسط":
		return "medium"
	case "high", "بالا", "زیاد":
		return "high"
	default:
		return normalizeImportedCompetition(raw)
	}
}

func parseMonthlyVolumesJSON(raw string) (map[string]*int64, error) {
	var arr []rawMonthlyJSONItem
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return nil, err
	}
	out := make(map[string]*int64, len(arr))
	for _, item := range arr {
		yearStr := cleanJSONScalar(item.Year)
		monthStr := cleanJSONScalar(item.Month)
		ym := formatExternalYearMonth(yearStr, monthStr)
		if ym == "" {
			continue
		}
		volStr := cleanJSONScalar(item.MonthlySearches)
		val, _, _ := parseKeywordVolumeCell(volStr)
		out[ym] = val
	}
	return out, nil
}

func cleanJSONScalar(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var unq string
		if err := json.Unmarshal(raw, &unq); err == nil {
			return strings.TrimSpace(unq)
		}
	}
	return s
}

func formatExternalYearMonth(rawYear string, rawMonth string) string {
	yStr := strings.TrimSpace(textutil.NormalizePersian(rawYear))
	y, err := strconv.Atoi(yStr)
	if err != nil || y < 1990 || y > 2100 {
		return ""
	}

	mRaw := strings.ToLower(strings.TrimSpace(textutil.NormalizePersian(rawMonth)))
	if mRaw == "" {
		return ""
	}
	if mm, ok := shortMonthMap[mRaw]; ok {
		return fmt.Sprintf("%04d-%s", y, mm)
	}
	if mNum, err := strconv.Atoi(mRaw); err == nil && mNum >= 1 && mNum <= 12 {
		return fmt.Sprintf("%04d-%02d", y, mNum)
	}
	return ""
}

func splitPipeList(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func splitCategoryPath(raw string) []string {
	parts := strings.Split(raw, ">")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func normalizeURLKey(raw string) string {
	u := strings.ToLower(strings.TrimSpace(raw))
	u = strings.TrimRight(u, "/")
	return u
}

func sameNullInt64(a, b sql.NullInt64) bool {
	if !a.Valid && !b.Valid {
		return true
	}
	if a.Valid != b.Valid {
		return false
	}
	return a.Int64 == b.Int64
}
