package netproxy

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/ops"
)

func TestManager_ValidationAndHTTPProxyLiveToggle(t *testing.T) {
	// ۱. بررسی اعتبارسنجی پورت نامعتبر هنگام روشن بودن پروکسی
	mgr := NewManager(ops.DefaultProxyConfig())
	if err := mgr.Apply(ops.ProxyConfig{Enabled: true, Protocol: ops.ProxyProtocolHTTP, Host: "127.0.0.1", Port: 70000}); err == nil {
		t.Fatal("پورت ۷۰۰۰۰ باید رد شود")
	}

	// ۲. سرور هدف واقعی و سرور پروکسی HTTP شبیه‌سازی‌شده
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("DIRECT_TARGET"))
	}))
	defer targetSrv.Close()

	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		_, _ = w.Write([]byte("VIA_HTTP_PROXY"))
	}))
	defer proxySrv.Close()

	proxyURL, _ := url.Parse(proxySrv.URL)
	pHost, pPortStr, _ := net.SplitHostPort(proxyURL.Host)
	pPort, _ := strconv.Atoi(pPortStr)

	client := mgr.NewHTTPClient(5 * time.Second)

	// الف) پروکسی خاموش -> باید مستقیم به هدف برسد
	resp1, err := client.Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("خطا در اتصال مستقیم: %v", err)
	}
	body1, _ := io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()
	if string(body1) != "DIRECT_TARGET" || proxyHits.Load() != 0 {
		t.Fatalf("در حالت خاموش نباید از پروکسی عبور کند: body=%q hits=%d", string(body1), proxyHits.Load())
	}

	// ب) روشن کردن زنده پروکسی HTTP بدون ساخت مجدد client
	if err := mgr.Apply(ops.ProxyConfig{
		Enabled:  true,
		Protocol: ops.ProxyProtocolHTTP,
		Host:     pHost,
		Port:     pPort,
	}); err != nil {
		t.Fatalf("خطا در فعال‌سازی پروکسی HTTP: %v", err)
	}

	resp2, err := client.Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("خطا در اتصال از طریق پروکسی HTTP: %v", err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	if string(body2) != "VIA_HTTP_PROXY" || proxyHits.Load() != 1 {
		t.Fatalf("درخواست باید از پروکسی HTTP عبور می‌کرد: body=%q hits=%d", string(body2), proxyHits.Load())
	}

	// ج) خاموش کردن مجدد پروکسی -> باید دوباره مستقیم شود
	if err := mgr.Apply(ops.ProxyConfig{
		Enabled:  false,
		Protocol: ops.ProxyProtocolHTTP,
		Host:     pHost,
		Port:     pPort,
	}); err != nil {
		t.Fatalf("خطا در خاموش کردن پروکسی: %v", err)
	}

	resp3, err := client.Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("خطا در بازگشت به اتصال مستقیم: %v", err)
	}
	body3, _ := io.ReadAll(resp3.Body)
	_ = resp3.Body.Close()
	if string(body3) != "DIRECT_TARGET" || proxyHits.Load() != 1 {
		t.Fatalf("پس از خاموش کردن پروکسی باید دوباره مستقیم شود: body=%q hits=%d", string(body3), proxyHits.Load())
	}
}

func TestManager_SOCKS5ProxyWithAuthAndTestConnection(t *testing.T) {
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK_THROUGH_SOCKS5"))
	}))
	defer targetSrv.Close()

	// راه‌اندازی سرور محلی SOCKS5 استاندارد (RFC 1928 + RFC 1929)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("خطا در ساخت لیسنر تست SOCKS5: %v", err)
	}
	defer ln.Close()

	var socksHits atomic.Int32
	go func() {
		for {
			c, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go handleMockSOCKS5(c, "behnam", "secret123", &socksHits)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	mgr := NewManager(ops.ProxyConfig{
		Enabled:  true,
		Protocol: ops.ProxyProtocolSOCKS5,
		Host:     host,
		Port:     port,
		Username: "behnam",
		Password: "secret123",
	})

	testRes := mgr.TestConnection(context.Background(), targetSrv.URL)
	if !testRes.Success || testRes.StatusCode != http.StatusOK || socksHits.Load() < 1 {
		t.Fatalf("تست اتصال از طریق SOCKS5 ناموفق بود: %+v hits=%d", testRes, socksHits.Load())
	}

	// بررسی رد شدن رمز عبور اشتباه
	_ = mgr.Apply(ops.ProxyConfig{
		Enabled:  true,
		Protocol: ops.ProxyProtocolSOCKS5,
		Host:     host,
		Port:     port,
		Username: "behnam",
		Password: "wrong-password",
	})
	badRes := mgr.TestConnection(context.Background(), targetSrv.URL)
	if badRes.Success {
		t.Fatalf("اتصال با رمز عبور اشتباه SOCKS5 نباید موفق می‌شد: %+v", badRes)
	}
}

func handleMockSOCKS5(client net.Conn, expectUser, expectPass string, hits *atomic.Int32) {
	defer client.Close()

	var hdr [2]byte
	if _, err := io.ReadFull(client, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(client, methods); err != nil {
		return
	}

	// انتخاب احراز هویت username/password (0x02)
	_, _ = client.Write([]byte{0x05, 0x02})

	var authVer [2]byte
	if _, err := io.ReadFull(client, authVer[:]); err != nil {
		return
	}
	uBuf := make([]byte, authVer[1])
	if _, err := io.ReadFull(client, uBuf); err != nil {
		return
	}
	var pLen [1]byte
	if _, err := io.ReadFull(client, pLen[:]); err != nil {
		return
	}
	pBuf := make([]byte, pLen[0])
	if _, err := io.ReadFull(client, pBuf); err != nil {
		return
	}

	if string(uBuf) != expectUser || string(pBuf) != expectPass {
		_, _ = client.Write([]byte{0x01, 0x01})
		return
	}
	_, _ = client.Write([]byte{0x01, 0x00})

	// خواندن درخواست CONNECT
	var reqHdr [4]byte
	if _, err := io.ReadFull(client, reqHdr[:]); err != nil || reqHdr[1] != 0x01 {
		return
	}
	var dstHost string
	switch reqHdr[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(client, ip[:]); err != nil {
			return
		}
		dstHost = net.IP(ip[:]).String()
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(client, l[:]); err != nil {
			return
		}
		d := make([]byte, l[0])
		if _, err := io.ReadFull(client, d); err != nil {
			return
		}
		dstHost = string(d)
	case 0x04:
		var ip [16]byte
		if _, err := io.ReadFull(client, ip[:]); err != nil {
			return
		}
		dstHost = net.IP(ip[:]).String()
	default:
		return
	}
	var portBytes [2]byte
	if _, err := io.ReadFull(client, portBytes[:]); err != nil {
		return
	}
	dstPort := binary.BigEndian.Uint16(portBytes[:])

	upstream, err := net.DialTimeout("tcp", net.JoinHostPort(dstHost, strconv.Itoa(int(dstPort))), 5*time.Second)
	if err != nil {
		_, _ = client.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()

	hits.Add(1)
	_, _ = client.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})

	go func() { _, _ = io.Copy(upstream, client) }()
	_, _ = io.Copy(client, upstream)
}