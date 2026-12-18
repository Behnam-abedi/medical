package providers

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"medmarket-intelligence/internal/security"
)

// httpClientAware قراردادی اختیاری برای آداپتورهایی که درخواست HTTP بیرونی ارسال می‌کنند (جهت تزریق پروکسی).
type httpClientAware interface {
	SetHTTPClient(client *http.Client)
}

// Registry مدیریت مرکزی و ماژولار تمامی منابع داده (Providers) بدون وابستگی هسته به یک منبع خاص.
type Registry struct {
	mu        sync.RWMutex
	secrets   security.SecretStore
	order     []string
	providers map[string]DataProvider
}

// NewRegistry رجیستری منابع داده را همراه با آداپتورهای پایه (Google Ads، Google Trends و Manual Import) ایجاد می‌کند.
func NewRegistry(secrets security.SecretStore) *Registry {
	reg := &Registry{
		secrets:   secrets,
		order:     make([]string, 0, 4),
		providers: make(map[string]DataProvider),
	}

	reg.Register(NewGoogleAdsProvider(secrets))
	reg.Register(NewGoogleTrendsProvider(secrets))
	reg.Register(NewManualImportProvider())
	return reg
}

// SetHTTPClient کلاینت HTTP متصل به مدیر پروکسی را روی تمام Providerهای پشتیبان تزریق می‌کند.
func (r *Registry) SetHTTPClient(client *http.Client) {
	if client == nil {
		return
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, p := range r.providers {
		if aware, ok := p.(httpClientAware); ok {
			aware.SetHTTPClient(client)
		}
	}
}

// Register یک Provider جدید را بدون نیاز به تغییر هسته نرم‌افزار اضافه می‌کند.
func (r *Registry) Register(p DataProvider) {
	if p == nil || p.ID() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.providers[p.ID()]; !exists {
		r.order = append(r.order, p.ID())
	}
	r.providers[p.ID()] = p
}

// Get یک Provider را بر اساس شناسه برمی‌گرداند.
func (r *Registry) Get(id string) (DataProvider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	return p, ok
}

// CheckAccess وضعیت دسترسی و کلیدهای یک Provider مشخص را به‌صورت لحظه‌ای بررسی می‌کند.
func (r *Registry) CheckAccess(ctx context.Context, providerID string) (AccessCheckResult, error) {
	p, ok := r.Get(providerID)
	if !ok {
		return AccessCheckResult{}, fmt.Errorf("منبع داده با شناسه %q یافت نشد", providerID)
	}
	return p.CheckAccess(ctx), nil
}

// BuildOverview گزارش کامل امکان‌سنجی بازار ایران، وضعیت مخزن امن و تمام Providerها را برمی‌گرداند.
func (r *Registry) BuildOverview(ctx context.Context) ProvidersOverview {
	r.mu.RLock()
	order := append([]string(nil), r.order...)
	providersCopy := make(map[string]DataProvider, len(r.providers))
	for k, v := range r.providers {
		providersCopy[k] = v
	}
	secrets := r.secrets
	r.mu.RUnlock()

	views := make([]ProviderSummaryView, 0, len(order))
	for _, id := range order {
		p := providersCopy[id]
		views = append(views, ProviderSummaryView{
			ID:           p.ID(),
			DisplayName:  p.DisplayName(),
			Kind:         p.Kind(),
			Description:  p.Description(),
			Capabilities: p.Capabilities(),
			Access:       p.CheckAccess(ctx),
			Credentials:  security.ListCredentialsStatus(secrets, p.ID()),
		})
	}

	aiCreds := append(
		security.ListCredentialsStatus(secrets, "openai"),
		security.ListCredentialsStatus(secrets, "gemini")...,
	)

	backendName := "نامشخص"
	if secrets != nil {
		backendName = secrets.BackendName()
	}

	return ProvidersOverview{
		VaultBackendName: backendName,
		Feasibility: IranAccessFeasibilityReport{
			TargetMarket:             "ایران (کل کشور — بدون تفکیک شهر)",
			PrimaryLanguage:          "فارسی (Persian / Farsi) + نام‌های انگلیسی برندها و مدل‌ها",
			GoogleAdsIranGeoStatus:   "عدم پشتیبانی رسمی geo=IR در Google Ads API به دلیل تحریم‌های تجاری؛ استعلام زبان فارسی فقط در سطح جهانی (Global-FA) با حساب مجاز قابل بررسی است.",
			GoogleTrendsOfficialNote: "عدم وجود API رسمی عمومی برای استخراج انبوه ۱۱ هزار محصول؛ Scraping غیررسمی به‌عنوان اتصال رسمی معرفی و فعال نمی‌شود.",
			CompliancePolicy:         "عدم استفاده از هرگونه روش دور زدن تحریم، جعل هویت یا تولید داده جعلی. تفکیک قطعی Data Available، No Data و Fetch Error در کل نرم‌افزار.",
			RecommendedLegalSources: []string{
				"۱. ورود ساختاریافته فایل‌های مجاز (Keyword Planner / Trends CSV / ابزارهای SEO) با حفظ کامل متادیتا و تاریخچه",
				"۲. اتصال رسمی و رایگان Google Search Console برای داده‌های واقعی کلیک و ایمپرشن کاربران ایران",
				"۳. بررسی و Pilot Test روی ۲۰ تا ۵۰ محصول با سرویس‌های API تجاری مجاز (در صورت تأیید هزینه و شرایط استفاده توسط شما)",
				"۴. اتصال اختیاری Google Ads API صرفاً در صورت داشتن حساب MCC و Developer Token مجاز با برچسب شفاف Global-FA",
			},
		},
		Providers:     views,
		AICredentials: aiCreds,
	}
}