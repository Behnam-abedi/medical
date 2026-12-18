package service

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/analytics"
	domainreport "medmarket-intelligence/internal/domain/report"
	"medmarket-intelligence/internal/logger"
)

// ReportService سرویس تولید، مقایسه دوره‌ای، آرشیو و خروجی گزارش‌های ماهانه مدیریتی است.
type ReportService struct {
	repo       domainreport.Repository
	intelSvc   *MarketIntelligenceService
	aiSvc      *AIService
	exportsDir string
	log        *logger.Logger
}

// NewReportService نمونه جدید سرویس گزارش‌های ماهانه را می‌سازد.
func NewReportService(
	repo domainreport.Repository,
	intelSvc *MarketIntelligenceService,
	aiSvc *AIService,
	exportsDir string,
	log *logger.Logger,
) *ReportService {
	return &ReportService{
		repo:       repo,
		intelSvc:   intelSvc,
		aiSvc:      aiSvc,
		exportsDir: exportsDir,
		log:        log,
	}
}

// GenerateMonthlyReport یک اسنپ‌شات گزارش مدیریتی جدید از وضعیت واقعی کل سامانه تولید و به‌صورت Append-Only ذخیره می‌کند.
func (s *ReportService) GenerateMonthlyReport(
	ctx context.Context,
	req domainreport.GenerateMonthlyReportRequest,
) (domainreport.MonthlyReportRecord, error) {
	now := time.Now().UTC()
	reportMonth := strings.TrimSpace(req.ReportMonth)
	if reportMonth == "" {
		reportMonth = now.Format("2006-01")
	}

	minConf := req.MinConfidence
	if minConf <= 0 || minConf > 95 {
		minConf = 40
	}

	topLimit := req.TopLimit
	if topLimit <= 0 {
		topLimit = 20
	}
	if topLimit > 100 {
		topLimit = 100
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("گزارش ماهانه مدیریتی بازار تجهیزات پزشکی (%s)", reportMonth)
	}

	kpis, categories, activeVer, err := s.repo.ComputeCatalogMetrics(ctx, minConf)
	if err != nil {
		return domainreport.MonthlyReportRecord{}, err
	}

	topRes, err := s.intelSvc.GetTopProducts(ctx, analytics.TopProductsQuery{
		SortBy:        "business_opportunity",
		MinConfidence: minConf,
		Limit:         topLimit,
	})
	if err != nil {
		return domainreport.MonthlyReportRecord{}, err
	}

	oppRes, err := s.intelSvc.DetectMarketOpportunities(ctx, analytics.OpportunityQuery{
		OpportunityType: "all",
		MinConfidence:   minConf,
		Limit:           topLimit,
	})
	if err != nil {
		return domainreport.MonthlyReportRecord{}, err
	}
	kpis.TotalOpportunities = oppRes.TotalOpportunities

	aiHighlights := make([]domainai.AnalysisRecord, 0)
	if s.aiSvc != nil {
		if usage, uErr := s.aiSvc.GetUsageSummary(ctx); uErr == nil {
			kpis.MonthAIAnalysesCount = usage.MonthCallsCount - usage.MonthFailedCalls
			if kpis.MonthAIAnalysesCount < 0 {
				kpis.MonthAIAnalysesCount = 0
			}
			kpis.MonthAICostUSD = usage.MonthSpentUSD
		}
		if recentAI, aErr := s.aiSvc.ListRecentAnalyses(ctx, 25); aErr == nil {
			for _, rec := range recentAI {
				if rec.Status == "completed" {
					aiHighlights = append(aiHighlights, rec)
					if len(aiHighlights) >= 10 {
						break
					}
				}
			}
		}
	}

	prev, _ := s.repo.GetLatestBefore(ctx, 0)
	comparison := buildReportDelta(prev, kpis)

	record := domainreport.MonthlyReportRecord{
		ReportMonth:       reportMonth,
		Title:             title,
		ScoringVersionTag: activeVer,
		MinConfidence:     minConf,
		Notes:             strings.TrimSpace(req.Notes),
		KPIs:              kpis,
		Comparison:        comparison,
		TopProducts:       topRes.Items,
		Opportunities:     oppRes.Items,
		TopCategories:     categories,
		AIHighlights:      aiHighlights,
		GeneratedAt:       now.Format("2006-01-02T15:04:05.000Z"),
	}

	saved, err := s.repo.SaveReport(ctx, record)
	if err != nil {
		return domainreport.MonthlyReportRecord{}, err
	}

	if s.log != nil {
		s.log.Info(ctx, "monthly_reports", fmt.Sprintf("گزارش ماهانه #%d (%s) تولید و آرشیو شد (%d محصول امتیازدار، %d فرصت).", saved.ID, saved.ReportMonth, saved.KPIs.ScoredProductsCount, saved.KPIs.TotalOpportunities), map[string]any{
			"reportId":    saved.ID,
			"reportMonth": saved.ReportMonth,
			"scoredCount": saved.KPIs.ScoredProductsCount,
		})
	}

	return saved, nil
}

func (s *ReportService) ListReports(ctx context.Context, limit int) ([]domainreport.MonthlyReportSummary, error) {
	return s.repo.ListReports(ctx, limit)
}

func (s *ReportService) GetReport(ctx context.Context, reportID int64) (*domainreport.MonthlyReportRecord, error) {
	return s.repo.GetReportByID(ctx, reportID)
}

func (s *ReportService) DeleteReport(ctx context.Context, reportID int64) error {
	return s.repo.DeleteReport(ctx, reportID)
}

func (s *ReportService) ExportReport(ctx context.Context, req domainreport.ExportReportRequest) (domainreport.ExportReportResult, error) {
	rec, err := s.repo.GetReportByID(ctx, req.ReportID)
	if err != nil {
		return domainreport.ExportReportResult{}, err
	}
	if rec == nil {
		return domainreport.ExportReportResult{}, fmt.Errorf("گزارش ماهانه با شناسه %d یافت نشد", req.ReportID)
	}

	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format != "html" {
		format = "xlsx"
	}

	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ts := time.Now().Format("20060102_150405")
		outPath = filepath.Join(s.exportsDir, fmt.Sprintf("medmarket_monthly_report_%s_%s.%s", rec.ReportMonth, ts, format))
	}

	calendarMode := NormalizeCalendarMode(req.CalendarMode)
	formattedRec := prepareReportForExportCalendar(*rec, calendarMode)

	var res domainreport.ExportReportResult
	if format == "html" {
		res, err = exportReportToPrintableHTML(formattedRec, outPath)
	} else {
		res, err = exportReportToExcel(formattedRec, outPath)
	}
	if err != nil {
		return domainreport.ExportReportResult{}, err
	}

	if s.log != nil {
		s.log.Info(ctx, "monthly_reports", fmt.Sprintf("خروجی %s گزارش ماهانه #%d ذخیره شد.", strings.ToUpper(res.Format), rec.ID), map[string]any{
			"reportId": rec.ID,
			"format":   res.Format,
			"filePath": res.FilePath,
		})
	}

	return res, nil
}

func buildReportDelta(prev *domainreport.MonthlyReportSummary, cur domainreport.MonthlyReportKPIs) domainreport.MonthlyComparisonDelta {
	if prev == nil {
		return domainreport.MonthlyComparisonDelta{
			Comparable: false,
			Note:       "این اولین گزارش ذخیره‌شده در سامانه است؛ گزارش بعدی به‌صورت خودکار با این دوره مقایسه خواهد شد.",
		}
	}

	prevID := prev.ID
	scoredDelta := cur.ScoredProductsCount - prev.KPIs.ScoredProductsCount
	risingDelta := cur.RisingCount - prev.KPIs.RisingCount
	oppDelta := cur.TotalOpportunities - prev.KPIs.TotalOpportunities

	delta := domainreport.MonthlyComparisonDelta{
		PreviousReportID:    &prevID,
		PreviousReportMonth: prev.ReportMonth,
		Comparable:          true,
		ScoredDelta:         &scoredDelta,
		RisingDelta:         &risingDelta,
		OpportunitiesDelta:  &oppDelta,
	}

	if cur.AvgDemandScore != nil && prev.KPIs.AvgDemandScore != nil {
		d := math.Round((*cur.AvgDemandScore-*prev.KPIs.AvgDemandScore)*10) / 10
		delta.AvgDemandDelta = &d
	}
	if cur.AvgBusinessOpportunityScore != nil && prev.KPIs.AvgBusinessOpportunityScore != nil {
		d := math.Round((*cur.AvgBusinessOpportunityScore-*prev.KPIs.AvgBusinessOpportunityScore)*10) / 10
		delta.AvgBusinessDelta = &d
	}

	delta.Note = fmt.Sprintf(
		"مقایسه با گزارش قبلی (#%d — دوره %s): تغییر محصولات امتیازدار %+d، صعودی %+d و فرصت‌های بازار %+d.",
		prev.ID, prev.ReportMonth, scoredDelta, risingDelta, oppDelta,
	)
	return delta
}

// prepareReportForExportCalendar رونوشتی از رکورد گزارش با فرمت تاریخ/ماه مطابق تقویم انتخاب‌شده می‌سازد (بدون تغییر در دیتابیس).
func prepareReportForExportCalendar(rec domainreport.MonthlyReportRecord, calendarMode string) domainreport.MonthlyReportRecord {
	mode := NormalizeCalendarMode(calendarMode)
	rawReportMonth := rec.ReportMonth
	formattedReportMonth := FormatYearMonthForCalendar(rawReportMonth, mode)
	rec.ReportMonth = formattedReportMonth
	if rawReportMonth != "" && formattedReportMonth != "" && strings.Contains(rec.Title, rawReportMonth) {
		rec.Title = strings.ReplaceAll(rec.Title, rawReportMonth, formattedReportMonth)
	}
	rec.GeneratedAt = FormatDateTimeForCalendar(rec.GeneratedAt, mode)

	if rec.Comparison.PreviousReportMonth != "" {
		rawPrev := rec.Comparison.PreviousReportMonth
		formattedPrev := FormatYearMonthForCalendar(rawPrev, mode)
		rec.Comparison.PreviousReportMonth = formattedPrev
		if strings.Contains(rec.Comparison.Note, rawPrev) {
			rec.Comparison.Note = strings.ReplaceAll(rec.Comparison.Note, rawPrev, formattedPrev)
		}
	}

	if len(rec.AIHighlights) > 0 {
		highlights := make([]domainai.AnalysisRecord, len(rec.AIHighlights))
		copy(highlights, rec.AIHighlights)
		for i := range highlights {
			highlights[i].CreatedAt = FormatDateTimeForCalendar(highlights[i].CreatedAt, mode)
		}
		rec.AIHighlights = highlights
	}
	return rec
}