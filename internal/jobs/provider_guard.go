package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/providers"
)

// ProviderGuardStats آمار زنده مصرف، موفقیت، خطا، صرفه‌جویی Deduplication و وضعیت Circuit Breaker هر Provider.
type ProviderGuardStats struct {
	ProviderID           string `json:"providerId"`
	ConfiguredQPS        float64 `json:"configuredQps"`
	TotalAPICalls        int64  `json:"totalApiCalls"`
	SuccessfulCalls      int64  `json:"successfulCalls"`
	FailedCalls          int64  `json:"failedCalls"`
	RateLimitHits        int64  `json:"rateLimitHits"`
	DeduplicatedSkipped  int64  `json:"deduplicatedSkipped"`
	CircuitOpen          bool   `json:"circuitOpen"`
	CircuitCategory      string `json:"circuitCategory"`
	CircuitReason        string `json:"circuitReason"`
	CooldownUntil        string `json:"cooldownUntil"`
}

type providerState struct {
	providerID       string
	qps              float64
	limiter          *rateLimiter
	baseCooldown     time.Duration
	maxCooldown      time.Duration
	consecutive429   int
	cooldownUntil    time.Time
	circuitOpen      bool
	circuitCategory  common.ErrorCategory
	circuitReason    string
	totalCalls       int64
	successfulCalls  int64
	failedCalls      int64
	rateLimitHits    int64
	dedupSkipped     int64
}

// ProviderGuard کنترل نرخ اختصاصی (Per-Provider Rate Limiter)، Backoff تطبیقی و ایزوله‌سازی خطای منابع خارجی است.
// قانون معماری: باز شدن Circuit Breaker یک Provider فقط درخواست‌های همان Provider را متوقف می‌کند و مراحل محلی سایر محصولات را متوقف نمی‌نماید.
type ProviderGuard struct {
	mu           sync.Mutex
	defaultQPS   float64
	baseCooldown time.Duration
	maxCooldown  time.Duration
	states       map[string]*providerState
}

// NewProviderGuard نمونه جدیدی از نگهبان نرخ و پایداری منابع خارجی می‌سازد.
func NewProviderGuard(defaultQPS float64) *ProviderGuard {
	if defaultQPS < 0 {
		defaultQPS = 2.0
	}
	return &ProviderGuard{
		defaultQPS:   defaultQPS,
		baseCooldown: 2 * time.Second,
		maxCooldown:  60 * time.Second,
		states:       make(map[string]*providerState),
	}
}

// ConfigureProvider تنظیمات اختصاصی نرخ و بازه Cooldown را برای یک Provider مشخص می‌کند.
func (g *ProviderGuard) ConfigureProvider(providerID string, qps float64, baseCooldown time.Duration, maxCooldown time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if baseCooldown <= 0 {
		baseCooldown = g.baseCooldown
	}
	if maxCooldown < baseCooldown {
		maxCooldown = baseCooldown * 8
	}

	st := g.getOrCreateLocked(providerID)
	st.qps = qps
	st.limiter = newRateLimiter(qps)
	st.baseCooldown = baseCooldown
	st.maxCooldown = maxCooldown
}

// ResetCircuit وضعیت Circuit Breaker یک Provider را پس از رفع مشکل (مثلاً اصلاح API Key) بازنشانی می‌کند.
func (g *ProviderGuard) ResetCircuit(providerID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.getOrCreateLocked(providerID)
	st.circuitOpen = false
	st.circuitCategory = ""
	st.circuitReason = ""
	st.consecutive429 = 0
	st.cooldownUntil = time.Time{}
}

// Acquire پیش از هر فراخوانی API، وضعیت Circuit Breaker، Cooldown تطبیقی و Rate Limit اختصاصی همان Provider را اعمال می‌کند.
func (g *ProviderGuard) Acquire(ctx context.Context, providerID string) error {
	g.mu.Lock()
	st := g.getOrCreateLocked(providerID)
	if st.circuitOpen {
		cat := st.circuitCategory
		reason := st.circuitReason
		g.mu.Unlock()
		return &StageError{
			Category:  cat,
			Code:      "PROVIDER_CIRCUIT_OPEN",
			Message:   fmt.Sprintf("منبع %s موقتاً به دلیل خطای سیستمی متوقف شده است: %s", providerID, reason),
			Retryable: false,
		}
	}
	cooldownWait := time.Until(st.cooldownUntil)
	limiter := st.limiter
	g.mu.Unlock()

	if cooldownWait > 0 {
		timer := time.NewTimer(cooldownWait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}

	if err := limiter.Wait(ctx); err != nil {
		return err
	}

	// بررسی مجدد پس از انتظار در صورت باز شدن Circuit Breaker توسط Worker هم‌زمان دیگر
	g.mu.Lock()
	defer g.mu.Unlock()
	if st.circuitOpen {
		return &StageError{
			Category:  st.circuitCategory,
			Code:      "PROVIDER_CIRCUIT_OPEN",
			Message:   fmt.Sprintf("منبع %s موقتاً به دلیل خطای سیستمی متوقف شده است: %s", providerID, st.circuitReason),
			Retryable: false,
		}
	}
	st.totalCalls++
	return nil
}

// RecordSuccess ثبت فراخوانی موفق و کاهش تدریجی فشار Backoff.
func (g *ProviderGuard) RecordSuccess(providerID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.getOrCreateLocked(providerID)
	st.successfulCalls++
	st.consecutive429 = 0
}

// RecordDeduplicated ثبت صرفه‌جویی یک درخواست به دلیل موجود بودن داده معتبر در کش/تاریخچه.
func (g *ProviderGuard) RecordDeduplicated(providerID string, count int64) {
	if count <= 0 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.getOrCreateLocked(providerID)
	st.dedupSkipped += count
}

// RecordError خطای دریافت‌شده از Provider را تحلیل می‌کند:
// - Auth یا Quota Error -> باز شدن فوری Circuit Breaker برای همان Provider (جلوگیری از ارسال هزاران درخواست بی‌نتیجه).
// - Rate Limit -> اعمال Adaptive Exponential Cooldown برای کاهش خودکار فشار روی API.
func (g *ProviderGuard) RecordError(providerID string, err error) {
	if err == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.getOrCreateLocked(providerID)
	st.failedCalls++

	var pErr *providers.ProviderError
	if !errors.As(err, &pErr) {
		return
	}

	switch pErr.Category {
	case common.ErrCategoryAPIAuth, common.ErrCategoryAPIQuota:
		st.circuitOpen = true
		st.circuitCategory = pErr.Category
		st.circuitReason = pErr.Message

	case common.ErrCategoryAPIRateLimit:
		st.rateLimitHits++
		st.consecutive429++
		shift := st.consecutive429 - 1
		if shift > 6 {
			shift = 6
		}
		cooldown := st.baseCooldown * time.Duration(1<<uint(shift))
		if cooldown > st.maxCooldown {
			cooldown = st.maxCooldown
		}
		until := time.Now().Add(cooldown)
		if until.After(st.cooldownUntil) {
			st.cooldownUntil = until
		}
	}
}

// Stats گزارش زنده آمار تمام Providerهای تحت نظارت را برمی‌گرداند.
func (g *ProviderGuard) Stats() []ProviderGuardStats {
	g.mu.Lock()
	defer g.mu.Unlock()

	out := make([]ProviderGuardStats, 0, len(g.states))
	for _, st := range g.states {
		cdStr := ""
		if time.Until(st.cooldownUntil) > 0 {
			cdStr = st.cooldownUntil.UTC().Format(time.RFC3339)
		}
		out = append(out, ProviderGuardStats{
			ProviderID:          st.providerID,
			ConfiguredQPS:       st.qps,
			TotalAPICalls:       st.totalCalls,
			SuccessfulCalls:     st.successfulCalls,
			FailedCalls:         st.failedCalls,
			RateLimitHits:       st.rateLimitHits,
			DeduplicatedSkipped: st.dedupSkipped,
			CircuitOpen:         st.circuitOpen,
			CircuitCategory:     string(st.circuitCategory),
			CircuitReason:       st.circuitReason,
			CooldownUntil:       cdStr,
		})
	}
	return out
}

func (g *ProviderGuard) getOrCreateLocked(providerID string) *providerState {
	if st, ok := g.states[providerID]; ok {
		return st
	}
	st := &providerState{
		providerID:   providerID,
		qps:          g.defaultQPS,
		limiter:      newRateLimiter(g.defaultQPS),
		baseCooldown: g.baseCooldown,
		maxCooldown:  g.maxCooldown,
	}
	g.states[providerID] = st
	return st
}