package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/providers"
)

func TestProviderGuard_IsolatesQuotaAndAuthCircuitBreakerPerProvider(t *testing.T) {
	ctx := context.Background()
	guard := NewProviderGuard(0)

	// ۱. خطای Quota در google_ads باید Circuit Breaker را فقط برای google_ads باز کند
	if err := guard.Acquire(ctx, "google_ads"); err != nil {
		t.Fatalf("درخواست اول google_ads باید مجاز باشد: %v", err)
	}
	guard.RecordError("google_ads", &providers.ProviderError{
		ProviderID: "google_ads",
		Category:   common.ErrCategoryAPIQuota,
		Code:       "HTTP_429_QUOTA",
		Message:    "سهمیه روزانه تمام شده است",
		Retryable:  false,
	})

	err := guard.Acquire(ctx, "google_ads")
	if err == nil {
		t.Fatal("پس از خطای Quota، درخواست بعدی google_ads باید توسط Circuit Breaker مسدود شود")
	}
	var stErr *StageError
	if !errors.As(err, &stErr) || stErr.Code != "PROVIDER_CIRCUIT_OPEN" || stErr.Category != common.ErrCategoryAPIQuota {
		t.Errorf("خطای Circuit Breaker نادرست است: %+v", err)
	}

	// ۲. ایزوله‌سازی کامل: Provider دوم باید بدون هیچ مانعی کار کند
	if err := guard.Acquire(ctx, "other_provider"); err != nil {
		t.Fatalf("باز شدن Circuit Breaker در google_ads نباید مانع اجرای other_provider شود: %v", err)
	}
	guard.RecordSuccess("other_provider")

	// ۳. بازنشانی Circuit Breaker پس از رفع خطا
	guard.ResetCircuit("google_ads")
	if err := guard.Acquire(ctx, "google_ads"); err != nil {
		t.Fatalf("پس از ResetCircuit درخواست باید مجدداً مجاز باشد: %v", err)
	}
}

func TestProviderGuard_AdaptiveRateLimitCooldownAndDedupMetrics(t *testing.T) {
	ctx := context.Background()
	guard := NewProviderGuard(0)
	guard.ConfigureProvider("google_ads", 0, 40*time.Millisecond, 200*time.Millisecond)

	_ = guard.Acquire(ctx, "google_ads")
	guard.RecordError("google_ads", &providers.ProviderError{
		ProviderID: "google_ads",
		Category:   common.ErrCategoryAPIRateLimit,
		Code:       "HTTP_429_RATE_LIMIT",
		Message:    "محدودیت نرخ",
		Retryable:  true,
	})

	started := time.Now()
	if err := guard.Acquire(ctx, "google_ads"); err != nil {
		t.Fatalf("در خطای Rate Limit، Circuit نباید دائمی قفل شود بلکه باید پس از Cooldown اجازه دهد: %v", err)
	}
	elapsed := time.Since(started)
	if elapsed < 30*time.Millisecond {
		t.Errorf("Cooldown تطبیقی پس از 429 اعمال نشده است: elapsed=%v", elapsed)
	}

	guard.RecordSuccess("google_ads")
	guard.RecordDeduplicated("google_ads", 49)

	stats := guard.Stats()
	if len(stats) != 1 || stats[0].RateLimitHits != 1 || stats[0].DeduplicatedSkipped != 49 || stats[0].SuccessfulCalls != 1 {
		t.Errorf("آمار ProviderGuard نادرست است: %+v", stats)
	}
}