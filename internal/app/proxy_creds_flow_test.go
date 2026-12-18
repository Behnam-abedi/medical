package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"medmarket-intelligence/internal/config"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/security"
)

func TestApp_ProxyToggleAndCredentialsViewExportImportFlow(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	paths, err := config.ResolvePathsFromBase(tempDir, "MedMarketProxyCredsTest")
	if err != nil {
		t.Fatalf("خطا در ساخت مسیر تست: %v", err)
	}

	db, err := sqlite.Open(filepath.Join(paths.DataDir, "medmarket.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس: %v", err)
	}

	application := NewApp(paths, db)
	memVault := security.NewMemorySecretStore()
	application.SetSecretStore(memVault)
	application.Startup(ctx)
	defer application.Shutdown(ctx)

	// ۱. تست ذخیره و اعمال زنده پروکسی HTTP
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer proxySrv.Close()

	pURL, _ := url.Parse(proxySrv.URL)
	pHost, pPortStr, _ := net.SplitHostPort(pURL.Host)
	pPort, _ := strconv.Atoi(pPortStr)

	// فعال‌سازی پروکسی
	savedProxy, err := application.SaveProxySettings(ops.ProxyConfig{
		Enabled:  true,
		Protocol: ops.ProxyProtocolHTTP,
		Host:     pHost,
		Port:     pPort,
	})
	if err != nil || !savedProxy.Enabled || savedProxy.Port != pPort {
		t.Fatalf("ذخیره تنظیمات پروکسی ناموفق بود: %+v err=%v", savedProxy, err)
	}

	testRes := application.TestProxyConnection(targetSrv.URL)
	if !testRes.Success || proxyHits.Load() < 1 {
		t.Fatalf("تست اتصال از طریق پروکسی باید از سرور پروکسی عبور می‌کرد: %+v hits=%d", testRes, proxyHits.Load())
	}

	// خاموش کردن پروکسی -> نباید دیگر به سرور پروکسی بخورد
	hitsBeforeDisable := proxyHits.Load()
	_, err = application.SaveProxySettings(ops.ProxyConfig{
		Enabled:  false,
		Protocol: ops.ProxyProtocolHTTP,
		Host:     pHost,
		Port:     pPort,
	})
	if err != nil {
		t.Fatalf("خطا در خاموش کردن پروکسی: %v", err)
	}
	directRes := application.TestProxyConnection(targetSrv.URL)
	if !directRes.Success || proxyHits.Load() != hitsBeforeDisable || directRes.RouteMode != "direct" {
		t.Fatalf("پس از خاموش کردن پروکسی باید اتصال مستقیم برقرار شود: %+v", directRes)
	}

	// ۲. تست ذخیره، مشاهده (GetCredentialValue)، خروجی و ورود مجدد کلیدها
	devToken := "dev-token-secret-445566"
	openAIKey := "sk-openai-export-test-778899"
	if err := application.SaveCredential(security.KeyGoogleAdsDeveloperToken, devToken); err != nil {
		t.Fatalf("خطا در ذخیره Developer Token: %v", err)
	}
	if err := application.SaveCredential(security.KeyOpenAIAPIKey, openAIKey); err != nil {
		t.Fatalf("خطا در ذخیره OpenAI Key: %v", err)
	}

	gotToken, err := application.GetCredentialValue(security.KeyGoogleAdsDeveloperToken)
	if err != nil || gotToken != devToken {
		t.Fatalf("GetCredentialValue مقدار صحیح را برنگرداند: got=%q err=%v", gotToken, err)
	}

	credsPath := filepath.Join(paths.BackupsDir, "creds_backup.json")
	expRes, err := application.ExportCredentialsFile(credsPath)
	if err != nil || expRes.Count != 2 {
		t.Fatalf("خروجی کلیدها ناموفق بود: %+v err=%v", expRes, err)
	}

	// پاک کردن مخزن و بازیابی مجدد از فایل
	_ = application.DeleteCredential(security.KeyGoogleAdsDeveloperToken)
	_ = application.DeleteCredential(security.KeyOpenAIAPIKey)

	impRes, err := application.ImportCredentialsFile(credsPath)
	if err != nil || impRes.Count != 2 {
		t.Fatalf("ورود کلیدها از فایل ناموفق بود: %+v err=%v", impRes, err)
	}

	restoredKey, err := application.GetCredentialValue(security.KeyOpenAIAPIKey)
	if err != nil || restoredKey != openAIKey {
		t.Fatalf("کلید OpenAI پس از Import بازیابی نشد: got=%q err=%v", restoredKey, err)
	}

	// ۳. تضمین عدم نشت کلیدها در فایل لاگ JSONL
	rawLog, _ := os.ReadFile(filepath.Join(paths.LogsDir, "medmarket.jsonl"))
	if strings.Contains(string(rawLog), devToken) || strings.Contains(string(rawLog), openAIKey) {
		t.Fatal("نشت کلیدهای امنیتی در فایل لاگ شناسایی شد!")
	}
}