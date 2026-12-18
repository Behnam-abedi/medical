package netproxy

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"medmarket-intelligence/internal/domain/ops"
)

const defaultTestTargetURL = "https://www.gstatic.com/generate_204"

// Manager مدیر متمرکز و Thread-Safe برای عبور پویا (Live) تمام درخواست‌های HTTP/HTTPS از پروکسی HTTP یا SOCKS5.
// با هر بار تغییر تنظیمات (روشن/خاموش کردن یا تغییر پورت)، بدون نیاز به ری‌استارت نرم‌افزار روی همه کلاینت‌ها اعمال می‌شود.
type Manager struct {
	mu        sync.RWMutex
	cfg       ops.ProxyConfig
	transport *http.Transport
	dialer    *net.Dialer
}

// NewManager نمونه جدیدی از مدیر پروکسی می‌سازد.
func NewManager(initial ops.ProxyConfig) *Manager {
	normalized := normalizeConfig(initial)
	m := &Manager{
		cfg: normalized,
		dialer: &net.Dialer{
			Timeout:   20 * time.Second,
			KeepAlive: 30 * time.Second,
		},
	}

	m.transport = &http.Transport{
		Proxy:                 m.resolveProxyURL,
		DialContext:           m.dialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   20 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
	}

	return m
}

// ValidateConfig صحت مقادیر تنظیمات پروکسی را پیش از ذخیره یا اعمال بررسی می‌کند.
func ValidateConfig(cfg ops.ProxyConfig) (ops.ProxyConfig, error) {
	c := normalizeConfig(cfg)
	if c.Protocol != ops.ProxyProtocolHTTP && c.Protocol != ops.ProxyProtocolSOCKS5 {
		return c, fmt.Errorf("پروتکل پروکسی %q نامعتبر است (فقط http یا socks5 مجاز است)", cfg.Protocol)
	}
	if c.Enabled {
		if c.Host == "" {
			return c, errors.New("آدرس هاست پروکسی (مثلاً 127.0.0.1) نمی‌تواند خالی باشد")
		}
		if c.Port < 1 || c.Port > 65535 {
			return c, fmt.Errorf("پورت پروکسی (%d) باید بین ۱ تا ۶۵۵۳۵ باشد", c.Port)
		}
		if len(c.Username) > 255 || len(c.Password) > 255 {
			return c, errors.New("طول نام کاربری یا رمز پروکسی بیش از ۲۵۵ کاراکتر است")
		}
	}
	return c, nil
}

// Apply تنظیمات جدید پروکسی را به‌صورت زنده اعمال کرده و اتصالات Idle قبلی را می‌بندد.
func (m *Manager) Apply(cfg ops.ProxyConfig) error {
	valid, err := ValidateConfig(cfg)
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.cfg = valid
	tr := m.transport
	m.mu.Unlock()

	if tr != nil {
		tr.CloseIdleConnections()
	}
	return nil
}

// Config کپی ایمنی از تنظیمات فعلی پروکسی را برمی‌گرداند.
func (m *Manager) Config() ops.ProxyConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// RouteLabel رشته خوانای مسیر فعلی را بدون نمایش رمز عبور برمی‌گرداند.
func (m *Manager) RouteLabel() string {
	cfg := m.Config()
	if !cfg.Enabled {
		return "direct"
	}
	return fmt.Sprintf("%s://%s:%d", cfg.Protocol, cfg.Host, cfg.Port)
}

// Transport ترنسپورت مشترک و پویا برای استفاده در کلاینت‌های HTTP.
func (m *Manager) Transport() *http.Transport {
	return m.transport
}

// NewHTTPClient یک http.Client متصل به ترنسپورت پویا با مهلت زمانی مشخص می‌سازد.
func (m *Manager) NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	return &http.Client{
		Transport: m.transport,
		Timeout:   timeout,
	}
}

// TestConnection اتصال زنده به آدرس هدف را از مسیر فعلی (پروکسی یا مستقیم) آزمایش می‌کند.
func (m *Manager) TestConnection(ctx context.Context, targetURL string) ops.ProxyTestResult {
	target := strings.TrimSpace(targetURL)
	if target == "" {
		target = defaultTestTargetURL
	}
	routeMode := m.RouteLabel()

	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return ops.ProxyTestResult{
			Success:   false,
			TargetURL: target,
			RouteMode: routeMode,
			Message:   "آدرس هدف تست باید با http:// یا https:// شروع شود.",
		}
	}

	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, target, nil)
	if err != nil {
		return ops.ProxyTestResult{
			Success:   false,
			TargetURL: target,
			RouteMode: routeMode,
			Message:   fmt.Sprintf("آدرس نامعتبر است: %v", err),
		}
	}

	client := m.NewHTTPClient(15 * time.Second)
	started := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(started).Milliseconds()
	if err != nil {
		return ops.ProxyTestResult{
			Success:   false,
			LatencyMs: latency,
			TargetURL: target,
			RouteMode: routeMode,
			Message:   fmt.Sprintf("اتصال از مسیر %s ناموفق بود: %v", routeMode, err),
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	return ops.ProxyTestResult{
		Success:    resp.StatusCode >= 200 && resp.StatusCode < 500,
		StatusCode: resp.StatusCode,
		LatencyMs:  latency,
		TargetURL:  target,
		RouteMode:  routeMode,
		Message:    fmt.Sprintf("اتصال از مسیر %s با موفقیت برقرار شد (HTTP %d در %d میلی‌ثانیه).", routeMode, resp.StatusCode, latency),
	}
}

func (m *Manager) resolveProxyURL(_ *http.Request) (*url.URL, error) {
	cfg := m.Config()
	if !cfg.Enabled || cfg.Protocol != ops.ProxyProtocolHTTP {
		return nil, nil
	}

	u := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
	}
	if cfg.Username != "" {
		u.User = url.UserPassword(cfg.Username, cfg.Password)
	}
	return u, nil
}

func (m *Manager) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	cfg := m.Config()
	if !cfg.Enabled || cfg.Protocol != ops.ProxyProtocolSOCKS5 {
		return m.dialer.DialContext(ctx, network, addr)
	}
	return m.dialSOCKS5(ctx, cfg, addr)
}

// dialSOCKS5 پیاده‌سازی استاندارد RFC 1928 + RFC 1929 (با ارسال نام دامنه برای رزولوشن DNS از سمت VPN/پروکسی).
func (m *Manager) dialSOCKS5(ctx context.Context, cfg ops.ProxyConfig, targetAddr string) (net.Conn, error) {
	proxyAddr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	conn, err := m.dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("اتصال به سرور پروکسی SOCKS5 (%s) ناموفق بود: %w", proxyAddr, err)
	}

	closeOnErr := true
	defer func() {
		if closeOnErr {
			_ = conn.Close()
		}
	}()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}

	// ۱. مذاکره نسخه و روش احراز هویت (Greeting)
	var greeting []byte
	if cfg.Username != "" {
		greeting = []byte{0x05, 0x02, 0x00, 0x02}
	} else {
		greeting = []byte{0x05, 0x01, 0x00}
	}
	if _, err := conn.Write(greeting); err != nil {
		return nil, fmt.Errorf("خطا در ارسال Greeting به SOCKS5: %w", err)
	}

	var methodResp [2]byte
	if _, err := io.ReadFull(conn, methodResp[:]); err != nil {
		return nil, fmt.Errorf("خطا در خواندن پاسخ Greeting از SOCKS5: %w", err)
	}
	if methodResp[0] != 0x05 {
		return nil, fmt.Errorf("پاسخ نامعتبر از سرور SOCKS5 (نسخه: %d)", methodResp[0])
	}

	switch methodResp[1] {
	case 0x00:
		// بدون نیاز به احراز هویت
	case 0x02:
		if cfg.Username == "" {
			return nil, errors.New("سرور SOCKS5 نیازمند نام کاربری و رمز عبور است")
		}
		authBuf := make([]byte, 0, 3+len(cfg.Username)+len(cfg.Password))
		authBuf = append(authBuf, 0x01, byte(len(cfg.Username)))
		authBuf = append(authBuf, cfg.Username...)
		authBuf = append(authBuf, byte(len(cfg.Password)))
		authBuf = append(authBuf, cfg.Password...)
		if _, err := conn.Write(authBuf); err != nil {
			return nil, fmt.Errorf("خطا در ارسال اطلاعات احراز هویت SOCKS5: %w", err)
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			return nil, fmt.Errorf("خطا در خواندن پاسخ احراز هویت SOCKS5: %w", err)
		}
		if authResp[1] != 0x00 {
			return nil, errors.New("نام کاربری یا رمز عبور پروکسی SOCKS5 رد شد")
		}
	case 0xFF:
		return nil, errors.New("سرور SOCKS5 هیچ‌یک از روش‌های احراز هویت را نپذیرفت")
	default:
		return nil, fmt.Errorf("روش احراز هویت SOCKS5 (%d) پشتیبانی نمی‌شود", methodResp[1])
	}

	// ۲. ارسال دستور CONNECT به مقصد (با ATYP=0x03 برای دامنه‌ها جهت جلوگیری از مسمومیت DNS محلی)
	host, portStr, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, fmt.Errorf("آدرس مقصد نامعتبر است (%s): %w", targetAddr, err)
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 1 || portNum > 65535 {
		return nil, fmt.Errorf("پورت مقصد نامعتبر است (%s)", portStr)
	}

	req := make([]byte, 0, 16+len(host))
	req = append(req, 0x05, 0x01, 0x00) // VER=5, CMD=CONNECT, RSV=0
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = append(req, 0x01)
			req = append(req, ip4...)
		} else {
			req = append(req, 0x04)
			req = append(req, ip.To16()...)
		}
	} else {
		if len(host) > 255 {
			return nil, fmt.Errorf("نام دامنه مقصد بیش از ۲۵۵ کاراکتر است: %s", host)
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	req = binary.BigEndian.AppendUint16(req, uint16(portNum))

	if _, err := conn.Write(req); err != nil {
		return nil, fmt.Errorf("خطا در ارسال درخواست CONNECT به SOCKS5: %w", err)
	}

	// ۳. خواندن پاسخ CONNECT
	var replyHdr [4]byte
	if _, err := io.ReadFull(conn, replyHdr[:]); err != nil {
		return nil, fmt.Errorf("خطا در خواندن پاسخ CONNECT از SOCKS5: %w", err)
	}
	if replyHdr[0] != 0x05 {
		return nil, fmt.Errorf("نسخه پاسخ SOCKS5 نامعتبر است: %d", replyHdr[0])
	}
	if replyHdr[1] != 0x00 {
		return nil, fmt.Errorf("پروکسی SOCKS5 اتصال به %s را رد کرد (کد خطا: 0x%02x)", targetAddr, replyHdr[1])
	}

	var discardLen int
	switch replyHdr[3] {
	case 0x01: // IPv4 + port
		discardLen = 4 + 2
	case 0x04: // IPv6 + port
		discardLen = 16 + 2
	case 0x03: // Domain length + domain + port
		var lenByte [1]byte
		if _, err := io.ReadFull(conn, lenByte[:]); err != nil {
			return nil, fmt.Errorf("خطا در خواندن طول دامنه پاسخ SOCKS5: %w", err)
		}
		discardLen = int(lenByte[0]) + 2
	default:
		return nil, fmt.Errorf("نوع آدرس بازگشتی SOCKS5 نامعتبر است: 0x%02x", replyHdr[3])
	}

	if discardLen > 0 {
		if _, err := io.CopyN(io.Discard, conn, int64(discardLen)); err != nil {
			return nil, fmt.Errorf("خطا در تکمیل خواندن هدر پاسخ SOCKS5: %w", err)
		}
	}

	_ = conn.SetDeadline(time.Time{})
	closeOnErr = false
	return conn, nil
}

func normalizeConfig(cfg ops.ProxyConfig) ops.ProxyConfig {
	out := cfg
	out.Protocol = strings.ToLower(strings.TrimSpace(out.Protocol))
	if out.Protocol == "" {
		out.Protocol = ops.ProxyProtocolHTTP
	}
	out.Host = strings.TrimSpace(out.Host)
	if out.Host == "" {
		out.Host = "127.0.0.1"
	}
	out.Username = strings.TrimSpace(out.Username)
	return out
}