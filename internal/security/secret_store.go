package security

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// ErrSecretNotFound زمانی برمی‌گردد که کلید درخواستی هنوز توسط کاربر ذخیره نشده باشد.
var ErrSecretNotFound = errors.New("secret not found")

// کلیدهای استاندارد و مجاز برای ذخیره در SecretStore (Whitelist جهت جلوگیری از کلیدهای دلخواه).
const (
	KeyGoogleAdsDeveloperToken  = "google_ads_developer_token"
	KeyGoogleAdsClientID        = "google_ads_client_id"
	KeyGoogleAdsClientSecret    = "google_ads_client_secret"
	KeyGoogleAdsRefreshToken    = "google_ads_refresh_token"
	KeyGoogleAdsCustomerID      = "google_ads_customer_id"
	KeyGoogleAdsLoginCustomerID = "google_ads_login_customer_id"
	KeyTrendsAPIKey             = "trends_provider_api_key"
	KeyOpenAIAPIKey             = "openai_api_key"
	KeyGeminiAPIKey             = "gemini_api_key"
	KeySerpAPIKey               = "serp_api_key"
)

// CredentialSpec مشخصات نمایشی و مدیریتی هر کلید امنیتی (بدون نگهداری مقدار واقعی).
type CredentialSpec struct {
	Key          string `json:"key"`
	ProviderID   string `json:"providerId"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	Required     bool   `json:"required"`
	IsSecret     bool   `json:"isSecret"`
	IsConfigured bool   `json:"isConfigured"`
}

var allowedCredentialCatalog = []CredentialSpec{
	{
		Key:         KeyGoogleAdsDeveloperToken,
		ProviderID:  "google_ads",
		Label:       "Developer Token",
		Description: "توکن توسعه‌دهنده دریافت‌شده از حساب Manager (MCC) در Google Ads API",
		Required:    true,
		IsSecret:    true,
	},
	{
		Key:         KeyGoogleAdsClientID,
		ProviderID:  "google_ads",
		Label:       "OAuth2 Client ID",
		Description: "شناسه کلاینت OAuth2 ساخته شده در Google Cloud Console",
		Required:    true,
		IsSecret:    false,
	},
	{
		Key:         KeyGoogleAdsClientSecret,
		ProviderID:  "google_ads",
		Label:       "OAuth2 Client Secret",
		Description: "کلید محرمانه OAuth2 مربوط به پروژه Google Cloud",
		Required:    true,
		IsSecret:    true,
	},
	{
		Key:         KeyGoogleAdsRefreshToken,
		ProviderID:  "google_ads",
		Label:       "OAuth2 Refresh Token",
		Description: "توکن بازنشانی مجوز دسترسی حساب Google Ads",
		Required:    true,
		IsSecret:    true,
	},
	{
		Key:         KeyGoogleAdsCustomerID,
		ProviderID:  "google_ads",
		Label:       "Customer ID (۱۰ رقمی)",
		Description: "شناسه عددی حساب Google Ads (بدون خط تیره)",
		Required:    true,
		IsSecret:    false,
	},
	{
		Key:         KeyGoogleAdsLoginCustomerID,
		ProviderID:  "google_ads",
		Label:       "Login Customer ID / MCC (اختیاری)",
		Description: "شناسه حساب مدیر (MCC) در صورت دسترسی از طریق حساب مدیر",
		Required:    false,
		IsSecret:    false,
	},
	{
		Key:         KeyTrendsAPIKey,
		ProviderID:  "google_trends",
		Label:       "کلید API منبع مجاز Trends (اختیاری)",
		Description: "صرفاً پس از تأیید منبع مجاز و رسمی Trends توسط کاربر استفاده می‌شود",
		Required:    false,
		IsSecret:    true,
	},
	{
		Key:         KeyOpenAIAPIKey,
		ProviderID:  "openai",
		Label:       "OpenAI API Key",
		Description: "کلید دسترسی برای ماژول AI Product Intelligence (مرحله سوم)",
		Required:    false,
		IsSecret:    true,
	},
	{
		Key:         KeyGeminiAPIKey,
		ProviderID:  "gemini",
		Label:       "Gemini API Key",
		Description: "کلید دسترسی Google Gemini برای ماژول AI Product Intelligence (مرحله سوم)",
		Required:    false,
		IsSecret:    true,
	},
	{
		Key:         KeySerpAPIKey,
		ProviderID:  "serp_api",
		Label:       "کلید SERP API (اختیاری — Serper.dev)",
		Description: "اختیاری برای تحلیل خودکار نتایج صفحه اول گوگل در تحلیل سئوی دسته‌بندی‌ها؛ بدون این کلید می‌توانید فایل SERP (CSV/JSON) را دستی وارد کنید",
		Required:    false,
		IsSecret:    true,
	},
}

// SecretStore قرارداد مستقل و کراس‌پلتفرم برای نگهداری امن اطلاعات حساس.
type SecretStore interface {
	Set(key string, value string) error
	Get(key string) (string, error)
	Delete(key string) error
	Has(key string) bool
	BackendName() string
}

// IsAllowedCredentialKey بررسی می‌کند آیا کلید ورودی جزو کلیدهای رسمی سامانه است.
func IsAllowedCredentialKey(key string) bool {
	trimmed := strings.TrimSpace(key)
	for _, spec := range allowedCredentialCatalog {
		if spec.Key == trimmed {
			return true
		}
	}
	return false
}

// ListAllowedCredentialSpecs کپی کاملی از فهرست تمام کلیدهای مجاز سامانه را برمی‌گرداند.
func ListAllowedCredentialSpecs() []CredentialSpec {
	out := make([]CredentialSpec, len(allowedCredentialCatalog))
	copy(out, allowedCredentialCatalog)
	return out
}

// ListCredentialsStatus فهرست تمام کلیدها و صرفاً وضعیت «ثبت‌شده / ثبت‌نشده» آن‌ها را برمی‌گرداند (هرگز مقدار کلید برگردانده نمی‌شود).
func ListCredentialsStatus(store SecretStore, providerID string) []CredentialSpec {
	out := make([]CredentialSpec, 0, len(allowedCredentialCatalog))
	for _, spec := range allowedCredentialCatalog {
		if providerID != "" && spec.ProviderID != providerID {
			continue
		}
		item := spec
		if store != nil {
			item.IsConfigured = store.Has(spec.Key)
		}
		out = append(out, item)
	}
	return out
}

// MemorySecretStore پیاده‌سازی درون‌حافظه‌ای جهت تست‌های خودکار بدون دستکاری سیستم‌عامل.
type MemorySecretStore struct {
	mu   sync.RWMutex
	data map[string]string
}

// NewMemorySecretStore نمونه جدید مخزن امن تستی می‌سازد.
func NewMemorySecretStore() *MemorySecretStore {
	return &MemorySecretStore{
		data: make(map[string]string),
	}
}

func (m *MemorySecretStore) Set(key string, value string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("نام کلید نمی‌تواند خالی باشد")
	}
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("مقدار کلید نمی‌تواند خالی باشد")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = strings.TrimSpace(value)
	return nil
}

func (m *MemorySecretStore) Get(key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.data[key]
	if !ok {
		return "", ErrSecretNotFound
	}
	return v, nil
}

func (m *MemorySecretStore) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

func (m *MemorySecretStore) Has(key string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.data[key]
	return ok && strings.TrimSpace(v) != ""
}

func (m *MemorySecretStore) BackendName() string {
	return "In-Memory SecretStore (Test)"
}