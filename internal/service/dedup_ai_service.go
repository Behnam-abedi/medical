package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
)

// AIDedupReviewRequest ورودی بررسی هوشمند صف ادغام توسط API هوش مصنوعی.
type AIDedupReviewRequest struct {
	MaxCandidates  int  `json:"maxCandidates"`  // حداکثر جفت‌های بررسی‌شده در این اجرا (پیش‌فرض ۵۰، حداکثر ۲۰۰)
	ChunkSize      int  `json:"chunkSize"`      // تعداد جفت در هر درخواست API (پیش‌فرض ۱۵ برای دقت بسیار بالا)
	MinConfidence  int  `json:"minConfidence"`  // حداقل درصد اطمینان برای اجرای خودکار (پیش‌فرض ۸۵٪)
	AutoExecute    bool `json:"autoExecute"`    // اگر true باشد تصمیم‌های بالای آستانه را بلافاصله اجرا می‌کند
	ExecuteRejects bool `json:"executeRejects"` // در حالت AutoExecute، آیا رد کردن‌ها هم خودکار اعمال شوند؟
}

// AIDedupDecisionItem خروجی بررسی یک جفت محصول آماده نمایش یا اجرا.
type AIDedupDecisionItem struct {
	CandidateID      int64   `json:"candidateId"`
	SimilarityScore  float64 `json:"similarityScore"`
	ProductAID       int64   `json:"productAId"`
	ProductAName     string  `json:"productAName"`
	ProductABrand    string  `json:"productABrand"`
	ProductBID       int64   `json:"productBId"`
	ProductBName     string  `json:"productBName"`
	ProductBBrand    string  `json:"productBBrand"`
	Action           string  `json:"action"` // "merge" | "reject" | "uncertain"
	Keep             string  `json:"keep"`   // "A" | "B"
	PrimaryProductID int64   `json:"primaryProductId"`
	MergedProductID  int64   `json:"mergedProductId"`
	Confidence       int     `json:"confidence"`
	Reason           string  `json:"reason"`
	ExecutionStatus  string  `json:"executionStatus"` // "preview" | "merged" | "rejected" | "skipped_low_confidence" | "failed"
	ExecutionError   string  `json:"executionError"`
	MergeHistoryID   *int64  `json:"mergeHistoryId"`
}

// AIDedupReviewResult گزارش کامل بررسی هوشمند صف ادغام.
type AIDedupReviewResult struct {
	ReviewedCount        int                   `json:"reviewedCount"`
	SuggestedMergeCount  int                   `json:"suggestedMergeCount"`
	SuggestedRejectCount int                   `json:"suggestedRejectCount"`
	UncertainCount       int                   `json:"uncertainCount"`
	ExecutedMergeCount   int                   `json:"executedMergeCount"`
	ExecutedRejectCount  int                   `json:"executedRejectCount"`
	SkippedCount         int                   `json:"skippedCount"`
	FailedCount          int                   `json:"failedCount"`
	ChunksProcessed      int                   `json:"chunksProcessed"`
	TotalTokens          int                   `json:"totalTokens"`
	TotalCostUSD         float64               `json:"totalCostUsd"`
	DurationMs           int64                 `json:"durationMs"`
	Warnings             []string              `json:"warnings"`
	Items                []AIDedupDecisionItem `json:"items"`
}

// AIDedupApplyItem یک تصمیم تاییدشده توسط کاربر برای اجرای گروهی (تأیید ادغام با تاریخچه Undo یا رد کاندیدا).
type AIDedupApplyItem struct {
	CandidateID      int64  `json:"candidateId"`
	Action           string `json:"action"` // "merge" | "reject"
	PrimaryProductID int64  `json:"primaryProductId"`
	MergedProductID  int64  `json:"mergedProductId"`
	Reason           string `json:"reason"`
}

// AIDedupApplyResult گزارش نهایی اعمال گروهی تصمیم‌های ادغام/رد.
type AIDedupApplyResult struct {
	RequestedCount int      `json:"requestedCount"`
	MergedCount    int      `json:"mergedCount"`
	RejectedCount  int      `json:"rejectedCount"`
	FailedCount    int      `json:"failedCount"`
	Warnings       []string `json:"warnings"`
	Message        string   `json:"message"`
}

// DedupAIService سرویس بررسی و داوری هوشمند صف محصولات مشابه با API هوش مصنوعی (با حفظ کامل تاریخچه Undo).
type DedupAIService struct {
	dedupRepo product.DedupRepository
	aiSvc     *AIService
	log       *logger.Logger
}

// NewDedupAIService نمونه جدید سرویس ادغام هوشمند را می‌سازد.
func NewDedupAIService(
	dedupRepo product.DedupRepository,
	aiSvc *AIService,
	log *logger.Logger,
) *DedupAIService {
	return &DedupAIService{
		dedupRepo: dedupRepo,
		aiSvc:     aiSvc,
		log:       log,
	}
}

// RunAIDedupReview صف کاندیداهای در انتظار بررسی را در تکه‌های دقیق به API ارسال کرده و در صورت درخواست خودکار اعمال می‌کند.
func (s *DedupAIService) RunAIDedupReview(
	ctx context.Context,
	req AIDedupReviewRequest,
) (AIDedupReviewResult, error) {
	started := time.Now()
	if s.aiSvc == nil {
		return AIDedupReviewResult{}, fmt.Errorf("سرویس هوش مصنوعی مقداردهی نشده است")
	}

	maxCand := req.MaxCandidates
	if maxCand <= 0 {
		maxCand = 50
	}
	if maxCand > 200 {
		maxCand = 200
	}
	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = 15
	}
	if chunkSize < 5 {
		chunkSize = 5
	}
	if chunkSize > 30 {
		chunkSize = 30
	}
	minConf := req.MinConfidence
	if minConf <= 0 || minConf > 100 {
		minConf = 85
	}

	// جمع‌آوری کاندیداهای در انتظار با صفحه‌بندی ایمن
	candidates, err := s.loadPendingCandidatesUpTo(ctx, maxCand)
	if err != nil {
		return AIDedupReviewResult{}, err
	}

	out := AIDedupReviewResult{
		Warnings: make([]string, 0),
		Items:    make([]AIDedupDecisionItem, 0, len(candidates)),
	}
	if len(candidates) == 0 {
		out.Warnings = append(out.Warnings, "هیچ پیشنهاد ادغامی در وضعیت انتظار (Pending) وجود ندارد. ابتدا «اسکن محصولات مشابه» را اجرا کنید.")
		out.DurationMs = time.Since(started).Milliseconds()
		return out, nil
	}

	batchID := fmt.Sprintf("dedup-ai-%d", started.UnixNano())
	candMap := make(map[int64]product.MergeCandidateView, len(candidates))
	for _, c := range candidates {
		candMap[c.ID] = c
	}

	for start := 0; start < len(candidates); start += chunkSize {
		if ctx.Err() != nil {
			out.Warnings = append(out.Warnings, "عملیات توسط کاربر یا سیستم متوقف شد.")
			break
		}
		end := start + chunkSize
		if end > len(candidates) {
			end = len(candidates)
		}
		chunk := candidates[start:end]

		promptInputs := make([]aiclient.DedupCandidatePromptInput, 0, len(chunk))
		for _, c := range chunk {
			promptInputs = append(promptInputs, aiclient.DedupCandidatePromptInput{
				CandidateID:     c.ID,
				SimilarityScore: c.SimilarityScore,
				MatchReason:     c.MatchReason,
				ProductA: aiclient.DedupProductSnapshot{
					ID:           c.ProductA.ID,
					ExternalCode: c.ProductA.ExternalCode,
					Name:         c.ProductA.Name,
					Brand:        c.ProductA.Brand,
					CategoryName: c.ProductA.CategoryName,
					Description:  c.ProductA.Description,
					SourcesCount: len(c.ProductA.Sources),
				},
				ProductB: aiclient.DedupProductSnapshot{
					ID:           c.ProductB.ID,
					ExternalCode: c.ProductB.ExternalCode,
					Name:         c.ProductB.Name,
					Brand:        c.ProductB.Brand,
					CategoryName: c.ProductB.CategoryName,
					Description:  c.ProductB.Description,
					SourcesCount: len(c.ProductB.Sources),
				},
			})
		}

		userPrompt := aiclient.BuildDedupUserPrompt(promptInputs)
		rawRes, callErr := s.aiSvc.RunRawJSONPrompt(
			ctx,
			batchID,
			aiclient.MedicalDedupSystemPrompt,
			userPrompt,
			2500,
		)
		if callErr != nil {
			if out.ChunksProcessed == 0 {
				return AIDedupReviewResult{}, callErr
			}
			out.Warnings = append(out.Warnings, fmt.Sprintf("بخش %d به علت خطا متوقف شد: %s", out.ChunksProcessed+1, callErr.Error()))
			break
		}

		out.ChunksProcessed++
		out.TotalTokens += rawRes.TotalTokens
		out.TotalCostUSD = round6(out.TotalCostUSD + rawRes.EstimatedCostUSD)

		decisions, parseErr := aiclient.ParseDedupResponse(rawRes.RawText)
		if parseErr != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("خطا در خواندن JSON بخش %d: %s", out.ChunksProcessed, parseErr.Error()))
			continue
		}

		for _, dec := range decisions {
			cand, ok := candMap[dec.CandidateID]
			if !ok {
				continue
			}

			primaryID := cand.ProductA.ID
			mergedID := cand.ProductB.ID
			keep := dec.Keep
			if keep == "B" {
				primaryID = cand.ProductB.ID
				mergedID = cand.ProductA.ID
			} else {
				keep = "A"
			}

			item := AIDedupDecisionItem{
				CandidateID:      cand.ID,
				SimilarityScore:  cand.SimilarityScore,
				ProductAID:       cand.ProductA.ID,
				ProductAName:     cand.ProductA.Name,
				ProductABrand:    cand.ProductA.Brand,
				ProductBID:       cand.ProductB.ID,
				ProductBName:     cand.ProductB.Name,
				ProductBBrand:    cand.ProductB.Brand,
				Action:           dec.Action,
				Keep:             keep,
				PrimaryProductID: primaryID,
				MergedProductID:  mergedID,
				Confidence:       dec.Confidence,
				Reason:           dec.Reason,
				ExecutionStatus:  "preview",
			}

			out.ReviewedCount++
			switch dec.Action {
			case "merge":
				out.SuggestedMergeCount++
			case "reject":
				out.SuggestedRejectCount++
			default:
				out.UncertainCount++
			}

			if req.AutoExecute {
				s.executeSingleDecision(ctx, &item, minConf, req.ExecuteRejects, &out)
			}

			out.Items = append(out.Items, item)
		}
	}

	out.DurationMs = time.Since(started).Milliseconds()

	if s.log != nil {
		s.log.Info(ctx, "dedup_ai", fmt.Sprintf("بررسی هوشمند صف ادغام پایان یافت (%d جفت بررسی، %d ادغام اجراشده، %d ردشده، %d نامطمئن/ردازاجرا).", out.ReviewedCount, out.ExecutedMergeCount, out.ExecutedRejectCount, out.SkippedCount+out.UncertainCount), map[string]any{
			"batchId":             batchID,
			"reviewedCount":       out.ReviewedCount,
			"executedMergeCount":  out.ExecutedMergeCount,
			"executedRejectCount": out.ExecutedRejectCount,
			"totalCostUsd":        out.TotalCostUSD,
		})
	}

	return out, nil
}

// ApplyAIDedupDecisions فهرست تصمیم‌های تأییدشده توسط کاربر در پیش‌نمایش را به‌صورت ایمن و با ثبت کامل تاریخچه Undo اعمال می‌کند.
func (s *DedupAIService) ApplyAIDedupDecisions(
	ctx context.Context,
	items []AIDedupApplyItem,
) (AIDedupApplyResult, error) {
	if len(items) == 0 {
		return AIDedupApplyResult{}, fmt.Errorf("هیچ موردی برای اعمال انتخاب نشده است")
	}

	res := AIDedupApplyResult{
		RequestedCount: len(items),
		Warnings:       make([]string, 0),
	}

	for _, it := range items {
		act := strings.ToLower(strings.TrimSpace(it.Action))
		switch act {
		case "merge":
			if it.PrimaryProductID <= 0 || it.MergedProductID <= 0 || it.PrimaryProductID == it.MergedProductID {
				res.FailedCount++
				res.Warnings = append(res.Warnings, fmt.Sprintf("کاندیدای #%d شناسه محصول معتبر برای ادغام ندارد.", it.CandidateID))
				continue
			}
			cid := it.CandidateID
			var cidPtr *int64
			if cid > 0 {
				cidPtr = &cid
			}
			note := "ادغام هوشمند AI"
			if r := strings.TrimSpace(it.Reason); r != "" {
				note += " — " + r
			}
			_, err := s.dedupRepo.ApproveMerge(ctx, product.ApproveMergeRequest{
				CandidateID:      cidPtr,
				PrimaryProductID: it.PrimaryProductID,
				MergedProductID:  it.MergedProductID,
				Note:             note,
			})
			if err != nil {
				res.FailedCount++
				res.Warnings = append(res.Warnings, fmt.Sprintf("ادغام کاندیدای #%d ناموفق بود: %s", it.CandidateID, err.Error()))
				continue
			}
			res.MergedCount++

		case "reject":
			if it.CandidateID <= 0 {
				res.FailedCount++
				continue
			}
			if err := s.dedupRepo.RejectCandidate(ctx, it.CandidateID); err != nil {
				res.FailedCount++
				res.Warnings = append(res.Warnings, fmt.Sprintf("رد کردن کاندیدای #%d ناموفق بود: %s", it.CandidateID, err.Error()))
				continue
			}
			res.RejectedCount++
		}
	}

	res.Message = fmt.Sprintf(
		"عملیات پایان یافت: %d ادغام انجام شد (قابل بازگشت با Undo) و %d مورد رد گردید.",
		res.MergedCount,
		res.RejectedCount,
	)

	if s.log != nil {
		s.log.Info(ctx, "dedup_ai", res.Message, map[string]any{
			"mergedCount":   res.MergedCount,
			"rejectedCount": res.RejectedCount,
			"failedCount":   res.FailedCount,
		})
	}

	return res, nil
}

func (s *DedupAIService) executeSingleDecision(
	ctx context.Context,
	item *AIDedupDecisionItem,
	minConfidence int,
	executeRejects bool,
	summary *AIDedupReviewResult,
) {
	if item.Action == "uncertain" || item.Confidence < minConfidence {
		item.ExecutionStatus = "skipped_low_confidence"
		summary.SkippedCount++
		return
	}

	switch item.Action {
	case "merge":
		cid := item.CandidateID
		note := fmt.Sprintf("ادغام خودکار AI (اطمینان %d%%) — %s", item.Confidence, item.Reason)
		hist, err := s.dedupRepo.ApproveMerge(ctx, product.ApproveMergeRequest{
			CandidateID:      &cid,
			PrimaryProductID: item.PrimaryProductID,
			MergedProductID:  item.MergedProductID,
			Note:             note,
		})
		if err != nil {
			item.ExecutionStatus = "failed"
			item.ExecutionError = err.Error()
			summary.FailedCount++
			summary.Warnings = append(summary.Warnings, fmt.Sprintf("ادغام کاندیدای #%d اجرا نشد: %s", item.CandidateID, err.Error()))
			return
		}
		hid := hist.ID
		item.MergeHistoryID = &hid
		item.ExecutionStatus = "merged"
		summary.ExecutedMergeCount++

	case "reject":
		if !executeRejects {
			item.ExecutionStatus = "skipped_low_confidence"
			summary.SkippedCount++
			return
		}
		if err := s.dedupRepo.RejectCandidate(ctx, item.CandidateID); err != nil {
			item.ExecutionStatus = "failed"
			item.ExecutionError = err.Error()
			summary.FailedCount++
			return
		}
		item.ExecutionStatus = "rejected"
		summary.ExecutedRejectCount++
	}
}

func (s *DedupAIService) loadPendingCandidatesUpTo(ctx context.Context, limit int) ([]product.MergeCandidateView, error) {
	out := make([]product.MergeCandidateView, 0, limit)
	const pageSize = 50
	page := 1

	for len(out) < limit {
		res, err := s.dedupRepo.ListPendingCandidates(ctx, page, pageSize)
		if err != nil {
			return nil, err
		}
		if len(res.Items) == 0 {
			break
		}
		for _, it := range res.Items {
			out = append(out, it)
			if len(out) >= limit {
				break
			}
		}
		if page >= res.TotalPages {
			break
		}
		page++
	}

	return out, nil
}