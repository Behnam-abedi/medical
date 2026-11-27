package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/utils/textutil"
)

// KeywordMetricsImportRequest درخواست ورود فایل گزارش کلمات کلیدی (Keyword Planner / ابزارهای SEO).
type KeywordMetricsImportRequest struct {
	FilePath     string `json:"filePath"`
	SheetName    string `json:"sheetName"`
	ProviderName string `json:"providerName"` // مثلاً: keyword_planner_csv | ahrefs_csv | mizfa_csv
	GeoScope     string `json:"geoScope"`     // "IR" | "Global-FA"
	DataNature   string `json:"dataNature"`   // "source_estimated" | "actual"
	PeriodStart  string `json:"periodStart"`
	PeriodEnd    string `json:"periodEnd"`
	ScopeSummary string `json:"scopeSummary"`
}

// TrendsCSVImportRequest درخواست ورود فایل CSV رسمی خروجی Google Trends (multiTimeline.csv).
type TrendsCSVImportRequest struct {
	FilePath          string `json:"filePath"`
	ComparisonGroupID string `json:"comparisonGroupId"`
	AnchorTerm        string `json:"anchorTerm"`
	GeoScope          string `json:"geoScope"` // پیش‌فرض "IR"
	ScopeSummary      string `json:"scopeSummary"`
}

// SearchConsoleImportRequest درخواست ورود فایل گزارش رسمی Google Search Console (Queries CSV/Excel).
type SearchConsoleImportRequest struct {
	FilePath     string `json:"filePath"`
	SheetName    string `json:"sheetName"`
	GeoScope     string `json:"geoScope"` // پیش‌فرض "IR"
	PeriodStart  string `json:"periodStart"`
	PeriodEnd    string `json:"periodEnd"`
	ScopeSummary string `json:"scopeSummary"`
}

// MarketDataImportResult گزارش شفاف نتیجه ورود فایل داده‌های بازار همراه با شناسه Snapshot مستقل.
type MarketDataImportResult struct {
	SnapshotID              int64    `json:"snapshotId"`
	ImportType              string   `json:"importType"`
	ProviderName            string   `json:"providerName"`
	GeoScope                string   `json:"geoScope"`
	ComparisonGroupID       string   `json:"comparisonGroupId,omitempty"`
	SavedRecords            int      `json:"savedRecords"`
	SavedMonthlyPoints      int      `json:"savedMonthlyPoints"`
	MatchedExistingKeywords int      `json:"matchedExistingKeywords"`
	CreatedNewKeywords      int      `json:"createdNewKeywords"`
	DataAvailableCount      int      `json:"dataAvailableCount"`
	NoDataCount             int      `json:"noDataCount"`
	SkippedRows             int      `json:"skippedRows"`
	Warnings                []string `json:"warnings"`
	DurationMs              int64    `json:"durationMs"`
}

// MarketDataImportService موتور ورود ساختاریافته گزارش‌های رسمی گوگل و ابزارهای مجاز SEO با ذخیره Append-Only است.
type MarketDataImportService struct {
	historyRepo analytics.HistoryRepository
	log         *logger.Logger
}

// NewMarketDataImportService نمونه جدید سرویس ورود داده‌های بازار را می‌سازد.
func NewMarketDataImportService(historyRepo analytics.HistoryRepository, log *logger.Logger) *MarketDataImportService {
	return &MarketDataImportService{
		historyRepo: historyRepo,
		log:         log,
	}
}

// ImportKeywordMetricsFile فایل CSV یا Excel خروجی Keyword Planner یا ابزارهای SEO را خوانده و به‌صورت تاریخی ثبت می‌کند.
func (s *MarketDataImportService) ImportKeywordMetricsFile(ctx context.Context, req KeywordMetricsImportRequest) (MarketDataImportResult, error) {
	started := time.Now()
	headers, rows, err := readTabularFile(req.FilePath, req.SheetName)
	if err != nil {
		return MarketDataImportResult{}, err
	}

	kwCol := findHeaderIndex(headers, []string{"keyword", "term", "query", "کلمه کلیدی", "کلیدواژه", "عبارت"})
	if kwCol < 0 {
		return MarketDataImportResult{}, fmt.Errorf("ستون کلمه کلیدی (Keyword / کلمه کلیدی) در سرستون‌های فایل یافت نشد")
	}

	volCol := findHeaderIndex(headers, []string{
		"avg. monthly searches", "avg monthly searches", "search volume", "monthly searches", "volume",
		"میانگین جستجوی ماهانه", "حجم جستجو", "حجم جستجوی ماهانه",
	})
	compCol := findHeaderIndex(headers, []string{"competition", "رقابت", "رقابت تبلیغاتی"})
	compIdxCol := findHeaderIndex(headers, []string{"competition (indexed value)", "competition index", "شاخص رقابت", "kd", "keyword difficulty"})
	bidLowCol := findHeaderIndex(headers, []string{"top of page bid (low range)", "top bid low", "حداقل بید", "cpc"})
	bidHighCol := findHeaderIndex(headers, []string{"top of page bid (high range)", "top bid high", "حداکثر بید"})

	// تشخیص خودکار ستون‌های ماهانه (مانند "Searches: Jan 2025" یا "2025-01")
	type monthlyColDef struct {
		colIdx    int
		yearMonth string
	}
	monthlyCols := make([]monthlyColDef, 0)
	for idx, h := range headers {
		if idx == kwCol || idx == volCol || idx == compCol || idx == compIdxCol || idx == bidLowCol || idx == bidHighCol {
			continue
		}
		if ym := detectYearMonthHeader(h); ym != "" {
			monthlyCols = append(monthlyCols, monthlyColDef{colIdx: idx, yearMonth: ym})
		}
	}

	providerName := strings.TrimSpace(req.ProviderName)
	if providerName == "" {
		providerName = "manual_keyword_import"
	}
	geoScope := strings.TrimSpace(req.GeoScope)
	if geoScope == "" {
		geoScope = "IR"
	}
	dataNature := common.DataNature(strings.TrimSpace(req.DataNature))
	if dataNature == "" {
		dataNature = common.DataNatureSourceEstimated
	}

	periodStart := strings.TrimSpace(req.PeriodStart)
	periodEnd := strings.TrimSpace(req.PeriodEnd)
	if periodStart == "" && len(monthlyCols) > 0 {
		periodStart = monthlyCols[0].yearMonth
		periodEnd = monthlyCols[len(monthlyCols)-1].yearMonth
	}

	summary := strings.TrimSpace(req.ScopeSummary)
	if summary == "" {
		summary = fmt.Sprintf("ورود فایل متریک کلمات کلیدی (%s)", filepath.Base(req.FilePath))
	}

	snap, err := s.historyRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "keyword_metrics_import",
		ScopeSummary: summary,
		TargetCount:  len(rows),
	})
	if err != nil {
		return MarketDataImportResult{}, err
	}

	now := time.Now().UTC()
	items := make([]analytics.SaveKeywordMetricInput, 0, len(rows))
	skipped := 0
	warnings := make([]string, 0)

	for rIdx, cols := range rows {
		term := strings.TrimSpace(cellAt(cols, kwCol))
		if term == "" {
			skipped++
			continue
		}

		rawVol := strings.TrimSpace(cellAt(cols, volCol))
		parsedVol, rangeMeta, isRange := parseKeywordVolumeCell(rawVol)

		meta := map[string]any{
			"source_file": filepath.Base(req.FilePath),
		}
		if rawVol != "" {
			meta["raw_volume"] = rawVol
		}
		validity := "valid"
		if isRange {
			validity = "range_only_no_point_estimate"
			for k, v := range rangeMeta {
				meta[k] = v
			}
			if len(warnings) < 8 {
				warnings = append(warnings, fmt.Sprintf("ردیف %d (%s): مقدار بازه‌ای %q بدون ساخت عدد میانی جعلی ثبت شد.", rIdx+2, term, rawVol))
			}
		}

		monthlyVals := make([]analytics.MonthlyVolumeInput, 0, len(monthlyCols))
		hasAnyMonthly := false
		for _, mc := range monthlyCols {
			cellVal := strings.TrimSpace(cellAt(cols, mc.colIdx))
			mvNum, _, _ := parseKeywordVolumeCell(cellVal)
			mvStatus := common.DataStatusNoData
			if mvNum != nil {
				mvStatus = common.DataStatusAvailable
				hasAnyMonthly = true
			}
			monthlyVals = append(monthlyVals, analytics.MonthlyVolumeInput{
				YearMonth:    mc.yearMonth,
				SearchVolume: mvNum,
				DataStatus:   mvStatus,
			})
		}

		dataStatus := common.DataStatusNoData
		if parsedVol != nil || isRange || hasAnyMonthly {
			dataStatus = common.DataStatusAvailable
		}

		compStr := normalizeImportedCompetition(cellAt(cols, compCol))
		compIdx := parseOptionalFloat(cellAt(cols, compIdxCol))
		bidLow := parseOptionalInt64Simple(cellAt(cols, bidLowCol))
		bidHigh := parseOptionalInt64Simple(cellAt(cols, bidHighCol))

		metaBytes, _ := json.Marshal(meta)
		snapID := snap.ID

		items = append(items, analytics.SaveKeywordMetricInput{
			Term:               term,
			SnapshotID:         &snapID,
			ProviderName:       providerName,
			FetchedAt:          now,
			PeriodStart:        periodStart,
			PeriodEnd:          periodEnd,
			GeoScope:           geoScope,
			DataType:           "search_volume",
			Unit:               "searches_per_month",
			DataNature:         dataNature,
			DataStatus:         dataStatus,
			ValidityStatus:     validity,
			AvgMonthlySearches: parsedVol,
			Competition:        compStr,
			CompetitionIndex:   compIdx,
			TopBidLow:          bidLow,
			TopBidHigh:         bidHigh,
			RawMetaJSON:        string(metaBytes),
			MonthlyVolumes:     monthlyVals,
		})
	}

	batchRes, err := s.historyRepo.SaveKeywordMetricsBatch(ctx, items)
	if err != nil {
		_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:  snap.ID,
			FailedCount: len(items),
			Status:      common.StatusFailed,
		})
		return MarketDataImportResult{}, err
	}

	_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
		SnapshotID:     snap.ID,
		CompletedCount: batchRes.DataAvailableCount,
		NoDataCount:    batchRes.NoDataCount,
		FailedCount:    batchRes.FetchErrorCount,
		Status:         common.StatusCompleted,
	})

	res := MarketDataImportResult{
		SnapshotID:              snap.ID,
		ImportType:              "keyword_metrics",
		ProviderName:            providerName,
		GeoScope:                geoScope,
		SavedRecords:            batchRes.SavedRecords,
		SavedMonthlyPoints:      batchRes.SavedMonthlyPoints,
		MatchedExistingKeywords: batchRes.MatchedExistingKeywords,
		CreatedNewKeywords:      batchRes.CreatedNewKeywords,
		DataAvailableCount:      batchRes.DataAvailableCount,
		NoDataCount:             batchRes.NoDataCount,
		SkippedRows:             skipped,
		Warnings:                warnings,
		DurationMs:              time.Since(started).Milliseconds(),
	}

	if s.log != nil {
		s.log.Info(ctx, "market_data_import", fmt.Sprintf("ورود فایل متریک کلمات کلیدی تکمیل شد (Snapshot #%d — %d رکورد).", snap.ID, res.SavedRecords), map[string]any{
			"snapshotId":   snap.ID,
			"providerName": providerName,
			"geoScope":     geoScope,
			"savedRecords": res.SavedRecords,
			"noDataCount":  res.NoDataCount,
		})
	}

	return res, nil
}

// ImportGoogleTrendsCSV فایل CSV خروجی رسمی Google Trends (multiTimeline.csv) را با حفظ گروه نرمال‌سازی یکسان ذخیره می‌کند.
func (s *MarketDataImportService) ImportGoogleTrendsCSV(ctx context.Context, req TrendsCSVImportRequest) (MarketDataImportResult, error) {
	started := time.Now()
	cleanPath := strings.TrimSpace(req.FilePath)
	if cleanPath == "" {
		return MarketDataImportResult{}, fmt.Errorf("مسیر فایل CSV مربوط به Google Trends انتخاب نشده است")
	}

	reader, closer, err := openCSVReader(cleanPath)
	if err != nil {
		return MarketDataImportResult{}, err
	}
	defer closer.Close()

	allRows := make([][]string, 0, 128)
	for {
		rec, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return MarketDataImportResult{}, fmt.Errorf("خطا در خواندن فایل CSV مربوط به Google Trends: %w", readErr)
		}
		allRows = append(allRows, rec)
	}

	headerIdx := -1
	for i, row := range allRows {
		if len(row) < 2 {
			continue
		}
		first := textutil.NormalizePersian(row[0])
		if first == "month" || first == "week" || first == "day" || first == "date" || first == "time" ||
			first == "ماه" || first == "هفته" || first == "روز" || first == "تاریخ" {
			headerIdx = i
			break
		}
	}
	if headerIdx < 0 {
		return MarketDataImportResult{}, fmt.Errorf("ردیف سرستون زمانی (Month / Week / Day / تاریخ) در فایل Google Trends یافت نشد")
	}

	headers := allRows[headerIdx]
	dataRows := allRows[headerIdx+1:]
	if len(dataRows) == 0 {
		return MarketDataImportResult{}, fmt.Errorf("فایل Google Trends هیچ ردیف داده‌ای ندارد")
	}

	groupID := strings.TrimSpace(req.ComparisonGroupID)
	if groupID == "" {
		groupID = fmt.Sprintf("trends-csv-%d", time.Now().UnixNano())
	}
	geoScope := strings.TrimSpace(req.GeoScope)
	if geoScope == "" {
		geoScope = "IR"
	}

	termNames := make([]string, 0, len(headers)-1)
	seriesByCol := make([][]analytics.TrendsPointValue, 0, len(headers)-1)
	for c := 1; c < len(headers); c++ {
		name := cleanTrendsHeaderTerm(headers[c])
		termNames = append(termNames, name)
		seriesByCol = append(seriesByCol, make([]analytics.TrendsPointValue, 0, len(dataRows)))
	}

	periodStart := ""
	periodEnd := ""
	skipped := 0

	for _, row := range dataRows {
		if len(row) == 0 {
			continue
		}
		dateLabel := strings.TrimSpace(row[0])
		if dateLabel == "" {
			skipped++
			continue
		}
		if periodStart == "" {
			periodStart = dateLabel
		}
		periodEnd = dateLabel

		for c := 1; c < len(headers); c++ {
			rawVal := ""
			if c < len(row) {
				rawVal = strings.TrimSpace(row[c])
			}
			valPtr := parseTrendsRelativeCell(rawVal)
			seriesByCol[c-1] = append(seriesByCol[c-1], analytics.TrendsPointValue{
				DateLabel: dateLabel,
				Value:     valPtr,
			})
		}
	}

	summary := strings.TrimSpace(req.ScopeSummary)
	if summary == "" {
		summary = fmt.Sprintf("ورود فایل رسمی Google Trends (%s)", filepath.Base(cleanPath))
	}

	snap, err := s.historyRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "google_trends_csv_import",
		ScopeSummary: summary,
		TargetCount:  len(termNames),
	})
	if err != nil {
		return MarketDataImportResult{}, err
	}

	now := time.Now().UTC()
	snapID := snap.ID
	toSave := make([]analytics.SaveTrendsSeriesInput, 0, len(termNames))
	availCnt := 0
	noDataCnt := 0
	totalPoints := 0

	for i, term := range termNames {
		if term == "" {
			continue
		}
		pts := seriesByCol[i]
		hasValue := false
		for _, pt := range pts {
			if pt.Value != nil {
				hasValue = true
				totalPoints++
			}
		}
		st := common.DataStatusNoData
		if hasValue {
			st = common.DataStatusAvailable
			availCnt++
		} else {
			noDataCnt++
		}

		toSave = append(toSave, analytics.SaveTrendsSeriesInput{
			Term:              term,
			SnapshotID:        &snapID,
			ProviderName:      "google_trends_csv",
			ComparisonGroupID: groupID,
			AnchorTerm:        strings.TrimSpace(req.AnchorTerm),
			GeoScope:          geoScope,
			PeriodStart:       periodStart,
			PeriodEnd:         periodEnd,
			DataNature:        common.DataNatureRelativeIndex,
			DataStatus:        st,
			Points:            pts,
			FetchedAt:         now,
		})
	}

	savedCount, err := s.historyRepo.SaveTrendsSeriesBatch(ctx, toSave)
	if err != nil {
		_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:  snap.ID,
			FailedCount: len(toSave),
			Status:      common.StatusFailed,
		})
		return MarketDataImportResult{}, err
	}

	_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
		SnapshotID:     snap.ID,
		CompletedCount: availCnt,
		NoDataCount:    noDataCnt,
		Status:         common.StatusCompleted,
	})

	res := MarketDataImportResult{
		SnapshotID:         snap.ID,
		ImportType:         "google_trends_csv",
		ProviderName:       "google_trends_csv",
		GeoScope:           geoScope,
		ComparisonGroupID:  groupID,
		SavedRecords:       savedCount,
		SavedMonthlyPoints: totalPoints,
		DataAvailableCount: availCnt,
		NoDataCount:        noDataCnt,
		SkippedRows:        skipped,
		Warnings:           []string{},
		DurationMs:         time.Since(started).Milliseconds(),
	}

	if s.log != nil {
		s.log.Info(ctx, "market_data_import", fmt.Sprintf("ورود فایل رسمی Google Trends تکمیل شد (Snapshot #%d — %d سری در گروه %s).", snap.ID, savedCount, groupID), map[string]any{
			"snapshotId":        snap.ID,
			"comparisonGroupId": groupID,
			"geoScope":          geoScope,
		})
	}

	return res, nil
}

// ImportSearchConsoleFile گزارش رسمی Google Search Console (داده‌های واقعی کلیک و ایمپرشن ایران) را ذخیره می‌کند.
func (s *MarketDataImportService) ImportSearchConsoleFile(ctx context.Context, req SearchConsoleImportRequest) (MarketDataImportResult, error) {
	started := time.Now()
	headers, rows, err := readTabularFile(req.FilePath, req.SheetName)
	if err != nil {
		return MarketDataImportResult{}, err
	}

	queryCol := findHeaderIndex(headers, []string{"top queries", "query", "queries", "پرس وجوهای برتر", "پرس وجو", "کلمه کلیدی"})
	impCol := findHeaderIndex(headers, []string{"impressions", "نمایش", "نمایش ها"})
	if queryCol < 0 || impCol < 0 {
		return MarketDataImportResult{}, fmt.Errorf("ستون‌های الزامی Google Search Console (Top queries و Impressions) در فایل یافت نشدند")
	}

	clicksCol := findHeaderIndex(headers, []string{"clicks", "کلیک", "کلیک ها"})
	ctrCol := findHeaderIndex(headers, []string{"ctr", "نرخ کلیک"})
	posCol := findHeaderIndex(headers, []string{"position", "رتبه", "جایگاه"})

	geoScope := strings.TrimSpace(req.GeoScope)
	if geoScope == "" {
		geoScope = "IR"
	}

	summary := strings.TrimSpace(req.ScopeSummary)
	if summary == "" {
		summary = fmt.Sprintf("ورود گزارش رسمی Google Search Console (%s)", filepath.Base(req.FilePath))
	}

	snap, err := s.historyRepo.CreateSnapshot(ctx, analytics.CreateSnapshotInput{
		RunType:      "gsc_import",
		ScopeSummary: summary,
		TargetCount:  len(rows),
	})
	if err != nil {
		return MarketDataImportResult{}, err
	}

	now := time.Now().UTC()
	snapID := snap.ID
	items := make([]analytics.SaveKeywordMetricInput, 0, len(rows))
	skipped := 0

	for _, cols := range rows {
		term := strings.TrimSpace(cellAt(cols, queryCol))
		if term == "" {
			skipped++
			continue
		}

		impVal := parseOptionalInt64Simple(cellAt(cols, impCol))
		clicksVal := parseOptionalInt64Simple(cellAt(cols, clicksCol))
		ctrStr := strings.TrimSpace(cellAt(cols, ctrCol))
		posVal := parseOptionalFloat(cellAt(cols, posCol))

		meta := map[string]any{
			"source_file": filepath.Base(req.FilePath),
			"clicks":      clicksVal,
			"ctr":         ctrStr,
			"position":    posVal,
		}
		metaBytes, _ := json.Marshal(meta)

		st := common.DataStatusNoData
		if impVal != nil {
			st = common.DataStatusAvailable
		}

		items = append(items, analytics.SaveKeywordMetricInput{
			Term:               term,
			SnapshotID:         &snapID,
			ProviderName:       "google_search_console",
			FetchedAt:          now,
			PeriodStart:        strings.TrimSpace(req.PeriodStart),
			PeriodEnd:          strings.TrimSpace(req.PeriodEnd),
			GeoScope:           geoScope,
			DataType:           "gsc_impressions",
			Unit:               "impressions",
			DataNature:         common.DataNatureActual,
			DataStatus:         st,
			ValidityStatus:     "valid",
			AvgMonthlySearches: impVal,
			RawMetaJSON:        string(metaBytes),
		})
	}

	batchRes, err := s.historyRepo.SaveKeywordMetricsBatch(ctx, items)
	if err != nil {
		_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
			SnapshotID:  snap.ID,
			FailedCount: len(items),
			Status:      common.StatusFailed,
		})
		return MarketDataImportResult{}, err
	}

	_, _ = s.historyRepo.FinishSnapshot(ctx, analytics.FinishSnapshotInput{
		SnapshotID:     snap.ID,
		CompletedCount: batchRes.DataAvailableCount,
		NoDataCount:    batchRes.NoDataCount,
		Status:         common.StatusCompleted,
	})

	res := MarketDataImportResult{
		SnapshotID:              snap.ID,
		ImportType:              "google_search_console",
		ProviderName:            "google_search_console",
		GeoScope:                geoScope,
		SavedRecords:            batchRes.SavedRecords,
		MatchedExistingKeywords: batchRes.MatchedExistingKeywords,
		CreatedNewKeywords:      batchRes.CreatedNewKeywords,
		DataAvailableCount:      batchRes.DataAvailableCount,
		NoDataCount:             batchRes.NoDataCount,
		SkippedRows:             skipped,
		Warnings:                []string{},
		DurationMs:              time.Since(started).Milliseconds(),
	}

	if s.log != nil {
		s.log.Info(ctx, "market_data_import", fmt.Sprintf("ورود گزارش Google Search Console تکمیل شد (Snapshot #%d — %d رکورد واقعی).", snap.ID, res.SavedRecords), map[string]any{
			"snapshotId": snap.ID,
			"geoScope":   geoScope,
		})
	}

	return res, nil
}

// --- توابع کمکی خواندن فایل و پارس دقیق بدون داده‌سازی ---

func readTabularFile(filePath string, sheetName string) ([]string, [][]string, error) {
	cleaned := strings.TrimSpace(filePath)
	if cleaned == "" {
		return nil, nil, fmt.Errorf("مسیر فایل انتخاب نشده است")
	}
	info, err := os.Stat(cleaned)
	if err != nil || info.IsDir() {
		return nil, nil, fmt.Errorf("فایل ورودی معتبر و قابل دسترسی نیست")
	}

	ext := strings.ToLower(filepath.Ext(cleaned))
	switch ext {
	case ".csv":
		reader, closer, err := openCSVReader(cleaned)
		if err != nil {
			return nil, nil, err
		}
		defer closer.Close()

		var headers []string
		rows := make([][]string, 0, 256)
		rowIdx := 0
		for {
			rec, readErr := reader.Read()
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return nil, nil, fmt.Errorf("خطا در خواندن ردیف %d فایل CSV: %w", rowIdx+1, readErr)
			}
			// رد کردن خطوط توضیحی تک‌ستونی ابتدای خروجی‌های Keyword Planner (مثل تاریخ گزارش)
			if len(headers) == 0 && len(rec) <= 1 {
				rowIdx++
				continue
			}
			if len(headers) == 0 {
				headers = sanitizeHeaders(rec)
			} else {
				rows = append(rows, rec)
			}
			rowIdx++
		}
		if len(headers) == 0 {
			return nil, nil, fmt.Errorf("فایل CSV فاقد ردیف سرستون معتبر است")
		}
		return headers, rows, nil

	case ".xlsx":
		f, err := excelize.OpenFile(cleaned)
		if err != nil {
			return nil, nil, fmt.Errorf("خطا در باز کردن فایل Excel: %w", err)
		}
		defer f.Close()

		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, nil, fmt.Errorf("فایل Excel هیچ شیتی ندارد")
		}
		selected := strings.TrimSpace(sheetName)
		if selected == "" || !containsString(sheets, selected) {
			selected = sheets[0]
		}
		iter, err := f.Rows(selected)
		if err != nil {
			return nil, nil, err
		}
		defer iter.Close()

		var headers []string
		rows := make([][]string, 0, 256)
		for iter.Next() {
			cols, cErr := iter.Columns()
			if cErr != nil {
				return nil, nil, cErr
			}
			if len(headers) == 0 {
				if len(cols) <= 1 {
					continue
				}
				headers = sanitizeHeaders(cols)
			} else {
				rows = append(rows, cols)
			}
		}
		if len(headers) == 0 {
			return nil, nil, fmt.Errorf("فایل Excel فاقد سرستون معتبر است")
		}
		return headers, rows, nil

	default:
		return nil, nil, fmt.Errorf("فرمت %q پشتیبانی نمی‌شود (فقط .csv و .xlsx)", ext)
	}
}

func findHeaderIndex(headers []string, candidates []string) int {
	for idx, h := range headers {
		nh := textutil.NormalizePersian(h)
		for _, c := range candidates {
			nc := textutil.NormalizePersian(c)
			if nh == nc {
				return idx
			}
		}
	}
	for idx, h := range headers {
		nh := textutil.NormalizePersian(h)
		for _, c := range candidates {
			nc := textutil.NormalizePersian(c)
			if strings.Contains(nh, nc) {
				return idx
			}
		}
	}
	return -1
}

var (
	reYYYYMM      = regexp.MustCompile(`\b(20\d{2})[-/](0?[1-9]|1[0-2])\b`)
	reMonthYearEN = regexp.MustCompile(`(?i)\b(jan|january|feb|february|mar|march|apr|april|may|jun|june|jul|july|aug|august|sep|sept|september|oct|october|nov|november|dec|december)\s+(20\d{2})\b`)
	reRangeParts  = regexp.MustCompile(`(?i)^\s*([0-9.,]+\s*[km]?)\s*[-–—]\s*([0-9.,]+\s*[km]?)\s*$`)
)

var shortMonthMap = map[string]string{
	"jan": "01", "january": "01",
	"feb": "02", "february": "02",
	"mar": "03", "march": "03",
	"apr": "04", "april": "04",
	"may": "05",
	"jun": "06", "june": "06",
	"jul": "07", "july": "07",
	"aug": "08", "august": "08",
	"sep": "09", "sept": "09", "september": "09",
	"oct": "10", "october": "10",
	"nov": "11", "november": "11",
	"dec": "12", "december": "12",
}

func detectYearMonthHeader(rawHeader string) string {
	norm := textutil.NormalizePersian(rawHeader)
	if m := reYYYYMM.FindStringSubmatch(norm); len(m) == 3 {
		monthNum, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%s-%02d", m[1], monthNum)
	}
	if m := reMonthYearEN.FindStringSubmatch(norm); len(m) == 3 {
		if mm, ok := shortMonthMap[strings.ToLower(m[1])]; ok {
			return fmt.Sprintf("%s-%s", m[2], mm)
		}
	}
	return ""
}

// parseKeywordVolumeCell عدد واقعی یا بازه Keyword Planner را بدون ساختن عدد میانی جعلی پارس می‌کند.
func parseKeywordVolumeCell(raw string) (*int64, map[string]any, bool) {
	norm := strings.TrimSpace(textutil.NormalizePersian(raw))
	if norm == "" || norm == "-" || norm == "—" || norm == "n/a" || norm == "null" {
		return nil, nil, false
	}

	if m := reRangeParts.FindStringSubmatch(norm); len(m) == 3 {
		minV := parseCompactNumber(m[1])
		maxV := parseCompactNumber(m[2])
		meta := map[string]any{
			"is_range":  true,
			"raw_range": strings.TrimSpace(raw),
		}
		if minV != nil {
			meta["range_min"] = *minV
		}
		if maxV != nil {
			meta["range_max"] = *maxV
		}
		return nil, meta, true
	}

	val := parseCompactNumber(norm)
	return val, nil, false
}

func parseCompactNumber(raw string) *int64 {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.NewReplacer(",", "", "،", "", " ", "").Replace(s)
	if s == "" {
		return nil
	}
	mult := 1.0
	if strings.HasSuffix(s, "k") {
		mult = 1000
		s = strings.TrimSuffix(s, "k")
	} else if strings.HasSuffix(s, "m") {
		mult = 1000000
		s = strings.TrimSuffix(s, "m")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return nil
	}
	v := int64(f * mult)
	return &v
}

func parseOptionalInt64Simple(raw string) *int64 {
	norm := strings.TrimSpace(textutil.NormalizePersian(raw))
	if norm == "" || norm == "-" || norm == "—" {
		return nil
	}
	norm = strings.NewReplacer(",", "", "،", "", " ", "", "$", "", "تومان", "", "ریال", "").Replace(norm)
	if dot := strings.IndexByte(norm, '.'); dot > 0 {
		norm = norm[:dot]
	}
	v, err := strconv.ParseInt(norm, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func parseOptionalFloat(raw string) *float64 {
	norm := strings.TrimSpace(textutil.NormalizePersian(raw))
	if norm == "" || norm == "-" || norm == "—" {
		return nil
	}
	norm = strings.NewReplacer(",", "", "،", "", "%", "", " ", "").Replace(norm)
	f, err := strconv.ParseFloat(norm, 64)
	if err != nil {
		return nil
	}
	return &f
}

func normalizeImportedCompetition(raw string) string {
	norm := textutil.NormalizePersian(raw)
	switch {
	case norm == "low" || norm == "کم" || norm == "پایین":
		return "low"
	case norm == "medium" || norm == "متوسط":
		return "medium"
	case norm == "high" || norm == "بالا" || norm == "زیاد":
		return "high"
	default:
		return ""
	}
}

func cleanTrendsHeaderTerm(raw string) string {
	s := strings.TrimSpace(raw)
	// حذف پسوند جغرافیایی استاندارد خروجی Google Trends مانند ": (Iran)" یا ": (ایران)"
	if idx := strings.LastIndex(s, ": ("); idx > 0 && strings.HasSuffix(s, ")") {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

func parseTrendsRelativeCell(raw string) *float64 {
	s := strings.TrimSpace(textutil.NormalizePersian(raw))
	if s == "" || s == "-" || s == "—" || s == "n/a" {
		return nil
	}
	if s == "<1" || s == "< 1" {
		v := 0.5
		return &v
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || f > 100 {
		return nil
	}
	return &f
}