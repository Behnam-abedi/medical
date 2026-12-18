package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	aiclient "medmarket-intelligence/internal/ai"
	domainai "medmarket-intelligence/internal/domain/ai"
	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/logger"
)

// RawPromptResult خروجی خام و آمار واقعی مصرف توکن و هزینه یک فراخوانی عمومی AI.
type RawPromptResult struct {
	RawText          string
	Provider         string
	ModelName        string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	EstimatedCostUSD float64
	DurationMs       int64
}

// RunRawJSONPrompt پرامپت ساختاریافته JSON را با رعایت کامل کلیدهای مخزن امن، پروکسی، سقف بودجه و ثبت دفتر کل اجرا می‌کند.
func (s *AIService) RunRawJSONPrompt(
	ctx context.Context,
	batchID string,
	systemPrompt string,
	userPrompt string,
	maxOutputTokens int,
) (RawPromptResult, error) {
	cfg, err := s.aiRepo.GetSettings(ctx)
	if err != nil {
		return RawPromptResult{}, err
	}
	if !cfg.Enabled {
		return RawPromptResult{}, fmt.Errorf("ماژول هوش مصنوعی غیرفعال است؛ ابتدا آن را در بخش تنظیمات AI فعال کنید")
	}
	if cfg.ActiveProvider == domainai.ProviderOpenAICompatible && strings.TrimSpace(cfg.CustomBaseURL) == "" {
		return RawPromptResult{}, fmt.Errorf("برای حالت OpenAI-Compatible وارد کردن آدرس سرور (Base URL) الزامی است")
	}
	apiKey := s.resolveAPIKey(cfg.ActiveProvider)
	if apiKey == "" {
		return RawPromptResult{}, fmt.Errorf("کلید API ارائه‌دهنده %s در مخزن امن ثبت نشده است", cfg.ActiveProvider)
	}

	usage, err := s.GetUsageSummary(ctx)
	if err != nil {
		return RawPromptResult{}, err
	}
	if cfg.MonthlyBudgetUSD > 0 && usage.MonthSpentUSD >= cfg.MonthlyBudgetUSD {
		return RawPromptResult{}, fmt.Errorf("سقف بودجه ماهانه AI ($%.2f) تکمیل شده است", cfg.MonthlyBudgetUSD)
	}

	outTokens := maxOutputTokens
	if outTokens <= 0 {
		outTokens = cfg.MaxOutputTokens
	}
	if outTokens < 800 {
		outTokens = 800
	}
	if outTokens > 16384 {
		outTokens = 16384
	}

	s.mu.RLock()
	client := s.client
	s.mu.RUnlock()

	timeoutSec := cfg.TimeoutSec
	if timeoutSec < 60 {
		timeoutSec = 60
	}

	compRes, callErr := client.Complete(ctx, aiclient.CompletionRequest{
		Provider:        cfg.ActiveProvider,
		ModelName:       cfg.ModelName,
		APIKey:          apiKey,
		CustomBaseURL:   cfg.CustomBaseURL,
		SystemPrompt:    systemPrompt,
		UserPrompt:      userPrompt,
		Temperature:     0.1,
		MaxOutputTokens: outTokens,
		Timeout:         time.Duration(timeoutSec) * time.Second,
	})

	inPrice, outPrice := aiclient.ResolveEffectivePrices(cfg)
	costUSD := aiclient.CalculateCostUSD(compRes.PromptTokens, compRes.CompletionTokens, inPrice, outPrice)

	if callErr != nil {
		safeErr := strings.ReplaceAll(callErr.Error(), apiKey, "[REDACTED]")
		_ = s.aiRepo.RecordUsage(ctx, domainai.UsageLedgerEntry{
			BatchID:   batchID,
			Provider:  cfg.ActiveProvider,
			ModelName: cfg.ModelName,
			Status:    "failed",
		})
		if s.log != nil {
			s.log.Log(ctx, logger.Entry{
				Level:         common.LogLevelError,
				OperationID:   batchID,
				Module:        "ai_batch",
				APIName:       cfg.ActiveProvider,
				RequestType:   "json_prompt",
				DurationMs:    compRes.DurationMs,
				RequestStatus: "failed",
				ErrorCode:     "AI_BATCH_CALL_FAILED",
				Message:       fmt.Sprintf("خطا در فراخوانی هوش مصنوعی (%s): %s", cfg.ModelName, safeErr),
				Details: map[string]any{
					"batchId":  batchID,
					"provider": cfg.ActiveProvider,
					"model":    cfg.ModelName,
				},
			})
		}
		return RawPromptResult{}, fmt.Errorf("%s", safeErr)
	}

	_ = s.aiRepo.RecordUsage(ctx, domainai.UsageLedgerEntry{
		BatchID:          batchID,
		Provider:         cfg.ActiveProvider,
		ModelName:        cfg.ModelName,
		PromptTokens:     compRes.PromptTokens,
		CompletionTokens: compRes.CompletionTokens,
		TotalTokens:      compRes.TotalTokens,
		EstimatedCostUSD: costUSD,
		Status:           "success",
	})

	if s.log != nil {
		s.log.Log(ctx, logger.Entry{
			Level:         common.LogLevelInfo,
			OperationID:   batchID,
			Module:        "ai_batch",
			APIName:       cfg.ActiveProvider,
			RequestType:   "json_prompt",
			DurationMs:    compRes.DurationMs,
			RequestStatus: "success",
			Message: fmt.Sprintf(
				"پاسخ هوش مصنوعی دریافت شد (%s • ورودی: %d، خروجی: %d توکن • زمان: %dms • هزینه: $%.5f)",
				cfg.ModelName, compRes.PromptTokens, compRes.CompletionTokens, compRes.DurationMs, costUSD,
			),
			Details: map[string]any{
				"batchId":          batchID,
				"provider":         cfg.ActiveProvider,
				"model":            cfg.ModelName,
				"promptTokens":     compRes.PromptTokens,
				"completionTokens": compRes.CompletionTokens,
				"totalTokens":      compRes.TotalTokens,
				"costUsd":          costUSD,
			},
		})
	}

	return RawPromptResult{
		RawText:          compRes.RawText,
		Provider:         cfg.ActiveProvider,
		ModelName:        cfg.ModelName,
		PromptTokens:     compRes.PromptTokens,
		CompletionTokens: compRes.CompletionTokens,
		TotalTokens:      compRes.TotalTokens,
		EstimatedCostUSD: costUSD,
		DurationMs:       compRes.DurationMs,
	}, nil
}