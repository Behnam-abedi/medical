package security

import (
	"errors"
	"fmt"
	"runtime"
	"testing"
	"time"
)

func TestMemorySecretStore_AndAllowedCatalog(t *testing.T) {
	store := NewMemorySecretStore()

	if !IsAllowedCredentialKey(KeyGoogleAdsDeveloperToken) {
		t.Fatal("کلید رسمی google_ads_developer_token باید مجاز باشد")
	}
	if IsAllowedCredentialKey("arbitrary_unlisted_key") {
		t.Fatal("کلید نامشخص نباید در Whitelist مجاز باشد")
	}

	if err := store.Set(KeyGoogleAdsDeveloperToken, "dev-token-sample"); err != nil {
		t.Fatalf("خطا در Set: %v", err)
	}
	if !store.Has(KeyGoogleAdsDeveloperToken) {
		t.Error("Has باید true برگرداند")
	}
	got, err := store.Get(KeyGoogleAdsDeveloperToken)
	if err != nil || got != "dev-token-sample" {
		t.Fatalf("خطا در Get: got=%q err=%v", got, err)
	}

	statusList := ListCredentialsStatus(store, "google_ads")
	foundConfigured := false
	for _, item := range statusList {
		if item.Key == KeyGoogleAdsDeveloperToken && item.IsConfigured {
			foundConfigured = true
		}
	}
	if !foundConfigured {
		t.Error("وضعیت کلید ثبت‌شده باید IsConfigured=true باشد")
	}

	if err := store.Delete(KeyGoogleAdsDeveloperToken); err != nil {
		t.Fatalf("خطا در Delete: %v", err)
	}
	if _, err := store.Get(KeyGoogleAdsDeveloperToken); !errors.Is(err, ErrSecretNotFound) {
		t.Errorf("پس از Delete باید ErrSecretNotFound برگردد ولی %v دریافت شد", err)
	}
}

func TestDefaultSecretStore_OSIntegration(t *testing.T) {
	var (
		store SecretStore
		err   error
	)

	if runtime.GOOS == "windows" {
		// استفاده از پیشوند ایزوله تست برای عدم تداخل با کلیدهای واقعی کاربر در Windows Credential Manager
		store = NewWindowsCredentialStore(fmt.Sprintf("MedMarketUnitTest_%d:", time.Now().UnixNano()))
	} else {
		store, err = NewDefaultSecretStore(t.TempDir())
		if err != nil {
			t.Fatalf("خطا در ساخت DefaultSecretStore: %v", err)
		}
	}

	testKey := "test_api_secret"
	testVal := "secret-value-12345"
	t.Cleanup(func() {
		_ = store.Delete(testKey)
	})

	if err := store.Set(testKey, testVal); err != nil {
		t.Fatalf("خطا در ذخیره در %s: %v", store.BackendName(), err)
	}
	if !store.Has(testKey) {
		t.Fatalf("Has در %s باید true باشد", store.BackendName())
	}

	got, err := store.Get(testKey)
	if err != nil || got != testVal {
		t.Fatalf("خواندن از %s ناموفق بود: got=%q err=%v", store.BackendName(), got, err)
	}

	if err := store.Delete(testKey); err != nil {
		t.Fatalf("حذف از %s ناموفق بود: %v", store.BackendName(), err)
	}
	if store.Has(testKey) {
		t.Fatalf("پس از حذف، کلید نباید در %s باقی مانده باشد", store.BackendName())
	}
}