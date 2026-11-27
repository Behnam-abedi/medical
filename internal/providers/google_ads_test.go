package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/security"
)

func setupMockGoogleAdsSecrets() *security.MemorySecretStore {
	s := security.NewMemorySecretStore()
	_ = s.Set(security.KeyGoogleAdsDeveloperToken, "dev-tok-123")
	_ = s.Set(security.KeyGoogleAdsClientID, "client-id-123")
	_ = s.Set(security.KeyGoogleAdsClientSecret, "client-sec-123")
	_ = s.Set(security.KeyGoogleAdsRefreshToken, "refresh-tok-123")
	_ = s.Set(security.KeyGoogleAdsCustomerID, "123-456-7890")
	return s
}

func TestGoogleAdsProvider_FetchMetricsMockSuccessAndNoDataSeparation(t *testing.T) {
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"mock-access-token","expires_in":3600}`))
	}))
	defer oauthSrv.Close()

	adsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("developer-token") != "dev-tok-123" || r.Header.Get("Authorization") != "Bearer mock-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("request-id", "req-google-ads-9988")
		_, _ = w.Write([]byte(`{
			"results": [
				{
					"text": "فشارسنج بازویی",
					"keywordMetrics": {
						"avgMonthlySearches": "2400",
						"competition": "MEDIUM",
						"competitionIndex": "54",
						"lowTopOfPageBidMicros": "120000",
						"highTopOfPageBidMicros": "450000",
						"monthlySearchVolumes": [
							{"year": "2026", "month": "AUGUST", "monthlySearches": "2100"},
							{"year": "2026", "month": "SEPTEMBER"},
							{"year": "2026", "month": "OCTOBER", "monthlySearches": "2700"}
						]
					}
				},
				{
					"text": "کلمه بدون حجم گوگل"
				}
			]
		}`))
	}))
	defer adsSrv.Close()

	provider := NewGoogleAdsProviderWithEndpoints(
		setupMockGoogleAdsSecrets(),
		adsSrv.Client(),
		oauthSrv.URL,
		adsSrv.URL,
	)

	records, err := provider.FetchKeywordMetrics(context.Background(), KeywordMetricsRequest{
		Keywords:       []string{"فشارسنج بازویی", "کلمه بدون حجم گوگل", "کلمه برنگشته از API"},
		Language:       "fa",
		GeoScope:       "Global-FA",
		IncludeHistory: true,
	})
	if err != nil {
		t.Fatalf("خطا در FetchKeywordMetrics: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("باید ۳ رکورد برگردد ولی %d برگشت", len(records))
	}

	r0 := records[0]
	if r0.DataStatus != common.DataStatusAvailable || r0.GeoScope != "Global-FA" || r0.DataNature != common.DataNatureSourceEstimated {
		t.Errorf("متادیتای رکورد اول نادرست است: %+v", r0)
	}
	if r0.AvgMonthlySearches == nil || *r0.AvgMonthlySearches != 2400 || r0.Competition != "medium" {
		t.Errorf("مقادیر عددی رکورد اول نادرست است: %+v", r0)
	}
	if r0.MonthlyVolumes[1].SearchVolume != nil || r0.MonthlyVolumes[1].DataStatus != common.DataStatusNoData {
		t.Errorf("ماه خالی باید SearchVolume=nil و DataStatus=no_data باشد: %+v", r0.MonthlyVolumes[1])
	}

	for idx := 1; idx <= 2; idx++ {
		if records[idx].DataStatus != common.DataStatusNoData || records[idx].AvgMonthlySearches != nil {
			t.Errorf("رکورد %d باید No Data و AvgMonthlySearches=nil باشد: %+v", idx, records[idx])
		}
	}
}

func TestGoogleAdsProvider_AllLocationsAllLanguagesOmitsGeoAndLanguage(t *testing.T) {
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"mock-token"}`))
	}))
	defer oauthSrv.Close()

	var capturedBody map[string]any
	adsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &capturedBody)
		_, _ = w.Write([]byte(`{
			"results": [
				{
					"text": "فشارسنج بازویی امرن",
					"keywordMetrics": {"avgMonthlySearches": "1900", "competition": "LOW"}
				}
			]
		}`))
	}))
	defer adsSrv.Close()

	provider := NewGoogleAdsProviderWithEndpoints(
		setupMockGoogleAdsSecrets(),
		adsSrv.Client(),
		oauthSrv.URL,
		adsSrv.URL,
	)

	records, err := provider.FetchKeywordMetrics(context.Background(), KeywordMetricsRequest{
		Keywords: []string{"فشارسنج بازویی امرن"},
		Language: "all",
		GeoScope: "Global-All",
	})
	if err != nil {
		t.Fatalf("خطا در Fetch حالت Global-All: %v", err)
	}

	if _, hasGeo := capturedBody["geoTargetConstants"]; hasGeo {
		t.Error("در حالت All Locations نباید فیلد geoTargetConstants ارسال شود")
	}
	if _, hasLang := capturedBody["language"]; hasLang {
		t.Error("در حالت All Languages نباید فیلد language ارسال شود")
	}
	if len(records) != 1 || records[0].GeoScope != "Global-All" || *records[0].AvgMonthlySearches != 1900 {
		t.Errorf("خروجی حالت Global-All نادرست است: %+v", records)
	}
}

func TestGoogleAdsProvider_ClassifiesAuthRateLimitAndQuotaErrors(t *testing.T) {
	oauthOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"tok"}`))
	}))
	defer oauthOK.Close()

	tests := []struct {
		name         string
		httpStatus   int
		body         string
		wantCategory common.ErrorCategory
		wantRetry    bool
	}{
		{
			name:         "AuthError401",
			httpStatus:   http.StatusUnauthorized,
			body:         `{"error":"invalid developer token"}`,
			wantCategory: common.ErrCategoryAPIAuth,
			wantRetry:    false,
		},
		{
			name:         "RateLimit429",
			httpStatus:   http.StatusTooManyRequests,
			body:         `{"error":"RESOURCE_EXHAUSTED: too many requests per second"}`,
			wantCategory: common.ErrCategoryAPIRateLimit,
			wantRetry:    true,
		},
		{
			name:         "DailyQuota429",
			httpStatus:   http.StatusTooManyRequests,
			body:         `{"error":"DAILY_QUOTA_EXCEEDED"}`,
			wantCategory: common.ErrCategoryAPIQuota,
			wantRetry:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adsErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.httpStatus)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer adsErrSrv.Close()

			provider := NewGoogleAdsProviderWithEndpoints(
				setupMockGoogleAdsSecrets(),
				adsErrSrv.Client(),
				oauthOK.URL,
				adsErrSrv.URL,
			)

			_, err := provider.FetchKeywordMetrics(context.Background(), KeywordMetricsRequest{
				Keywords: []string{"فشارسنج"},
				GeoScope: "Global-FA",
			})
			if err == nil {
				t.Fatal("انتظار دریافت خطا بود")
			}

			var pErr *ProviderError
			if !errors.As(err, &pErr) {
				t.Fatalf("خطا باید از نوع ProviderError باشد: %T", err)
			}
			if pErr.Category != tc.wantCategory || pErr.Retryable != tc.wantRetry {
				t.Errorf("طبقه‌بندی خطا نادرست است: got=(%s, retry=%v) want=(%s, retry=%v)",
					pErr.Category, pErr.Retryable, tc.wantCategory, tc.wantRetry)
			}
		})
	}
}