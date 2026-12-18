package ops

import "context"

// ثابت‌های پروتکل پروکسی پشتیبانی‌شده (مناسب v2rayN، Hiddify، Clash، Nekoray و VPNهای سیستم).
const (
	ProxyProtocolHTTP   = "http"
	ProxyProtocolSOCKS5 = "socks5"
)

// ProxyConfig تنظیمات پروکسی شبکه برای عبور درخواست‌های بیرونی (Google Ads و هوش مصنوعی) از VPN/پروکسی سیستم.
type ProxyConfig struct {
	Enabled   bool   `json:"enabled"`
	Protocol  string `json:"protocol"` // "http" | "socks5"
	Host      string `json:"host"`     // پیش‌فرض 127.0.0.1
	Port      int    `json:"port"`     // مثال: 10809 (HTTP) یا 10808 (SOCKS5)
	Username  string `json:"username"`
	Password  string `json:"password"`
	UpdatedAt string `json:"updatedAt"`
}

// DefaultProxyConfig تنظیمات پیش‌فرض پروکسی (خاموش در حالت اولیه).
func DefaultProxyConfig() ProxyConfig {
	return ProxyConfig{
		Enabled:  false,
		Protocol: ProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     10809,
	}
}

// ProxyTestResult نتیجه تست زنده اتصال شبکه از طریق پروکسی فعلی یا اتصال مستقیم.
type ProxyTestResult struct {
	Success    bool   `json:"success"`
	StatusCode int    `json:"statusCode"`
	LatencyMs  int64  `json:"latencyMs"`
	TargetURL  string `json:"targetUrl"`
	RouteMode  string `json:"routeMode"` // "direct" یا "http://127.0.0.1:10809" یا "socks5://127.0.0.1:10808"
	Message    string `json:"message"`
}

// ProxyRepository قرارداد ذخیره و خواندن تنظیمات پروکسی در SQLite.
type ProxyRepository interface {
	GetProxyConfig(ctx context.Context) (ProxyConfig, error)
	SaveProxyConfig(ctx context.Context, cfg ProxyConfig) (ProxyConfig, error)
}