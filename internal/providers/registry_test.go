package providers

import (
	"context"
	"strings"
	"testing"

	"medmarket-intelligence/internal/security"
)

func TestRegistry_HonestIranAccessDiagnosticsAndOfflineReadiness(t *testing.T) {
	ctx := context.Background()
	secrets := security.NewMemorySecretStore()
	reg := NewRegistry(secrets)

	overview := reg.BuildOverview(ctx)
	if len(overview.Providers) != 3 {
		t.Fatalf("انتظار ۳ Provider پایه بود ولی %d ثبت شده است", len(overview.Providers))
	}

	// ۱. Google Ads بدون کلید باید missing_credentials باشد و IranGeoSupported=false اعلام کند
	adsRes, err := reg.CheckAccess(ctx, "google_ads")
	if err != nil {
		t.Fatalf("خطا در CheckAccess برای google_ads: %v", err)
	}
	if adsRes.Status != AccessStatusMissingCredentials {
		t.Errorf("وضعیت Google Ads بدون کلید باید missing_credentials باشد ولی %s شد", adsRes.Status)
	}
	if adsRes.IranGeoSupported {
		t.Error("Google Ads نباید به‌اشتباه IranGeoSupported=true گزارش دهد")
	}
	if !adsRes.CanOperateOffline {
		t.Error("سیستم باید در نبود دسترسی Google Ads در حالت Offline قابل استفاده بماند")
	}

	// ۲. ثبت تمام کلیدهای الزامی Google Ads و بررسی تغییر وضعیت به geo_restricted (صداقت کامل)
	_ = secrets.Set(security.KeyGoogleAdsDeveloperToken, "dev-tok")
	_ = secrets.Set(security.KeyGoogleAdsClientID, "cid")
	_ = secrets.Set(security.KeyGoogleAdsClientSecret, "csec")
	_ = secrets.Set(security.KeyGoogleAdsRefreshToken, "rtok")
	_ = secrets.Set(security.KeyGoogleAdsCustomerID, "1234567890")

	adsResConfigured, _ := reg.CheckAccess(ctx, "google_ads")
	if !adsResConfigured.CredentialsComplete || adsResConfigured.Status != AccessStatusGeoRestricted {
		t.Errorf("با تکمیل کلیدها وضعیت باید geo_restricted باشد: %+v", adsResConfigured)
	}

	// ۳. درخواست صریح geo=IR به GoogleAdsProvider باید با خطای شفاف رد شود (عدم جعل داده ایران)
	adsProvider, _ := reg.Get("google_ads")
	kwProvider := adsProvider.(KeywordMetricsProvider)
	if _, fetchErr := kwProvider.FetchKeywordMetrics(ctx, KeywordMetricsRequest{
		Keywords: []string{"فشارسنج دیجیتال"},
		Language: "fa",
		GeoScope: "IR",
	}); fetchErr == nil || !strings.Contains(fetchErr.Error(), "ایران") {
		t.Errorf("درخواست geo=IR به Google Ads باید صریحاً خطای عدم پشتیبانی ایران بدهد: %v", fetchErr)
	}

	// ۴. Google Trends بدون منبع مجاز نباید خود را متصل رسمی معرفی کند
	trendsRes, _ := reg.CheckAccess(ctx, "google_trends")
	if trendsRes.Status != AccessStatusOfficialAPIBlocked {
		t.Errorf("وضعیت Google Trends باید no_public_official_api باشد ولی %s شد", trendsRes.Status)
	}

	// ۵. منبع ایمپورت فایل‌های مجاز (Offline-First) همیشه باید ready باشد
	manualRes, _ := reg.CheckAccess(ctx, "manual_file_import")
	if manualRes.Status != AccessStatusReady || !manualRes.IranGeoSupported {
		t.Errorf("منبع manual_file_import باید همیشه آماده باشد: %+v", manualRes)
	}
}