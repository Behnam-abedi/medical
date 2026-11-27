package providers

import (
	"context"
	"time"
)

// ManualImportProvider منبع تضمینی و کاملاً قانونی Offline-First برای ورود داده‌های رسمی از فایل‌های CSV/Excel.
type ManualImportProvider struct{}

// NewManualImportProvider نمونه جدید Provider ایمپورت داده‌های مجاز را می‌سازد.
func NewManualImportProvider() *ManualImportProvider {
	return &ManualImportProvider{}
}

func (p *ManualImportProvider) ID() string          { return "manual_file_import" }
func (p *ManualImportProvider) DisplayName() string { return "ورود فایل گزارش‌های رسمی و ابزارهای SEO (Offline-First)" }
func (p *ManualImportProvider) Kind() ProviderKind  { return KindManualImport }
func (p *ManualImportProvider) Description() string {
	return "ورود ساختاریافته گزارش‌های Google Search Console، خروجی CSV رسمی Google Trends و فایل‌های ابزارهای تحقیق کلمه کلیدی همراه با ثبت کامل متادیتای منبع و تاریخ."
}

func (p *ManualImportProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsIranGeo:         true,
		SupportsPersianLanguage: true,
		SupportsMonthlyHistory:  true,
		SupportsCompetition:     true,
		SupportsBids:            true,
		RequiresCredentials:     false,
		OfficialAPI:             true,
		SupportedGeoScopes:      []string{"IR", "Global-FA"},
		LimitationsNote:         "کیفیت و ماهیت داده (واقعی، تخمینی یا نسبی) دقیقاً بر اساس فایل منبع انتخاب‌شده توسط شما ثبت و برچسب‌گذاری می‌شود.",
	}
}

func (p *ManualImportProvider) CheckAccess(_ context.Context) AccessCheckResult {
	return AccessCheckResult{
		ProviderID:             p.ID(),
		ProviderName:           p.DisplayName(),
		Status:                 AccessStatusReady,
		IranGeoSupported:       true,
		PersianGlobalSupported: true,
		CredentialsComplete:    true,
		MissingCredentials:     []string{},
		Summary:                "آماده به کار (بدون وابستگی به تحریم یا محدودیت نرخ). در صورت عدم دسترسی به APIهای خارجی، تمام تحلیل‌ها و تاریخچه با این مسیر بدون وقفه کار می‌کنند.",
		RequiredSteps: []string{
			"۱. خروجی فایل CSV یا Excel خود را از Google Search Console، Google Trends یا ابزار تحقیق کلمه کلیدی تهیه کنید.",
			"۲. هنگام ورود فایل، نام منبع، محدوده جغرافیایی (IR یا Global-FA) و ماهیت عدد (واقعی/تخمینی/نسبی) شفاف ثبت می‌شود.",
		},
		OfficialPolicyNote: "تمامی داده‌های واردشده بدون بازنویسی تاریخچه قبلی در جداول تاریخی ذخیره می‌شوند.",
		CanOperateOffline:  true,
		CheckedAt:          time.Now().UTC().Format(time.RFC3339),
	}
}