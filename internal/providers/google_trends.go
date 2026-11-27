package providers

import (
	"context"
	"fmt"
	"time"

	"medmarket-intelligence/internal/security"
)

// GoogleTrendsProvider آداپتور شفاف Google Trends با رعایت کامل قانون عدم معرفی Scraping به‌عنوان اتصال رسمی.
type GoogleTrendsProvider struct {
	secrets security.SecretStore
}

// NewGoogleTrendsProvider نمونه جدید آداپتور Google Trends را می‌سازد.
func NewGoogleTrendsProvider(secrets security.SecretStore) *GoogleTrendsProvider {
	return &GoogleTrendsProvider{secrets: secrets}
}

func (p *GoogleTrendsProvider) ID() string          { return "google_trends" }
func (p *GoogleTrendsProvider) DisplayName() string { return "Google Trends (روند نسبی ۲۴ ماهه)" }
func (p *GoogleTrendsProvider) Kind() ProviderKind  { return KindTrends }
func (p *GoogleTrendsProvider) Description() string {
	return "تحلیل روند نسبی محبوبیت جستجو (۰ تا ۱۰۰)، تشخیص فصلی بودن و نقاط اوج در بازه ۲۴ ماهه با حفظ گروه نرمال‌سازی یکسان."
}

func (p *GoogleTrendsProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsIranGeo:         true,
		SupportsPersianLanguage: true,
		SupportsMonthlyHistory:  true,
		SupportsCompetition:     false,
		SupportsBids:            false,
		RequiresCredentials:     false,
		OfficialAPI:             false,
		SupportedGeoScopes:      []string{"IR (از طریق فایل خروجی CSV رسمی Trends یا API تجاری مجاز تأییدشده)"},
		LimitationsNote:         "گوگل API عمومی و بدون محدودیت برای استخراج انبوه ۱۱ هزار محصول از Google Trends ارائه نمی‌کند. روش‌های Scraping غیررسمی ناپایدارند و هرگز به‌عنوان اتصال رسمی معرفی نمی‌شوند.",
	}
}

func (p *GoogleTrendsProvider) CheckAccess(_ context.Context) AccessCheckResult {
	hasAuthorizedKey := p.secrets != nil && p.secrets.Has(security.KeyTrendsAPIKey)

	res := AccessCheckResult{
		ProviderID:             p.ID(),
		ProviderName:           p.DisplayName(),
		IranGeoSupported:       true,
		PersianGlobalSupported: true,
		CredentialsComplete:    hasAuthorizedKey,
		MissingCredentials:     []string{},
		RequiredSteps: []string{
			"۱. گوگل برای استخراج انبوه Google Trends یک API رسمی عمومی در اختیار عموم قرار نداده است.",
			"۲. استفاده از کتابخانه‌های Scraping غیررسمی به دلیل خطای 429 و محدودیت شرایط استفاده، به‌صورت خودکار غیرفعال است.",
			"۳. امکان ورود مستقیم فایل‌های CSV خروجی رسمی Google Trends (با حفظ گروه مقایسه comparison_group_id) در سیستم فراهم است.",
		},
		OfficialPolicyNote: "داده‌های Google Trends شاخص نسبی ۰ تا ۱۰۰ هستند و هرگز به‌عنوان حجم جستجوی مطلق ثبت نمی‌شوند. مقایسه چند محصول تنها در یک گروه نرمال‌سازی یکسان مجاز است.",
		CanOperateOffline:  true,
		CheckedAt:          time.Now().UTC().Format(time.RFC3339),
	}

	if hasAuthorizedKey {
		res.Status = AccessStatusReady
		res.Summary = "کلید منبع مجاز Trends در مخزن امن ثبت شده است."
		return res
	}

	res.Status = AccessStatusOfficialAPIBlocked
	res.Summary = "API رسمی عمومی برای استخراج انبوه Google Trends وجود ندارد. سیستم در حالت ایمن و بدون Scraping باقی می‌ماند و از طریق ایمپورت CSV رسمی Google Trends قابل استفاده است."
	return res
}

func (p *GoogleTrendsProvider) FetchTrends(_ context.Context, _ TrendsRequest) ([]TrendsSeriesRecord, error) {
	return nil, fmt.Errorf("اتصال خودکار Google Trends بدون منبع رسمی تأییدشده غیرفعال است؛ لطفاً از مسیر ایمپورت CSV رسمی استفاده کنید")
}