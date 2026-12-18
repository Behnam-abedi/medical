package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/security"
	"medmarket-intelligence/internal/utils/textutil"
)

const (
	defaultGoogleOAuthTokenURL = "https://oauth2.googleapis.com/token"
	defaultGoogleAdsAPIBaseURL = "https://googleads.googleapis.com/v23"
	googleAdsLangPersian       = "languageConstants/1064"
	googleAdsLangEnglish       = "languageConstants/1000"
)

// GoogleAdsProvider آداپتور رسمی Google Ads API و Keyword Planner با پشتیبانی شفاف از Global-All و Global-FA.
type GoogleAdsProvider struct {
	mu            sync.RWMutex
	secrets       security.SecretStore
	httpClient    *http.Client
	oauthTokenURL string
	apiBaseURL    string
}

// NewGoogleAdsProvider نمونه استاندارد آداپتور Google Ads API را با آدرس‌های رسمی گوگل می‌سازد.
func NewGoogleAdsProvider(secrets security.SecretStore) *GoogleAdsProvider {
	return NewGoogleAdsProviderWithEndpoints(
		secrets,
		&http.Client{Timeout: 30 * time.Second},
		defaultGoogleOAuthTokenURL,
		defaultGoogleAdsAPIBaseURL,
	)
}

// NewGoogleAdsProviderWithEndpoints امکان تزریق آدرس سرور و کلاینت HTTP را (برای تست‌های Mock بدون فراخوانی واقعی) فراهم می‌کند.
func NewGoogleAdsProviderWithEndpoints(
	secrets security.SecretStore,
	httpClient *http.Client,
	oauthTokenURL string,
	apiBaseURL string,
) *GoogleAdsProvider {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	if strings.TrimSpace(oauthTokenURL) == "" {
		oauthTokenURL = defaultGoogleOAuthTokenURL
	}
	if strings.TrimSpace(apiBaseURL) == "" {
		apiBaseURL = defaultGoogleAdsAPIBaseURL
	}
	return &GoogleAdsProvider{
		secrets:       secrets,
		httpClient:    httpClient,
		oauthTokenURL: strings.TrimRight(oauthTokenURL, "/"),
		apiBaseURL:    strings.TrimRight(apiBaseURL, "/"),
	}
}

// SetHTTPClient کلاینت HTTP متصل به مدیر پروکسی پویا را روی آداپتور Google Ads تزریق می‌کند.
func (p *GoogleAdsProvider) SetHTTPClient(httpClient *http.Client) {
	if httpClient == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.httpClient = httpClient
}

func (p *GoogleAdsProvider) currentHTTPClient() *http.Client {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.httpClient != nil {
		return p.httpClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (p *GoogleAdsProvider) ID() string          { return "google_ads" }
func (p *GoogleAdsProvider) DisplayName() string { return "Google Ads API (Keyword Planner)" }
func (p *GoogleAdsProvider) Kind() ProviderKind  { return KindKeywordMetrics }
func (p *GoogleAdsProvider) Description() string {
	return "دریافت حجم جستجوی ماهانه تخمینی/تجمیعی، رقابت تبلیغاتی و Bid از API رسمی گوگل در حالت‌های All Locations + All Languages (Global-All) و All Locations + Persian (Global-FA)."
}

func (p *GoogleAdsProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsIranGeo:         false,
		SupportsPersianLanguage: true,
		SupportsMonthlyHistory:  true,
		SupportsCompetition:     true,
		SupportsBids:            true,
		RequiresCredentials:     true,
		OfficialAPI:             true,
		SupportedGeoScopes: []string{
			"Global-All (همه مکان‌ها + همه زبان‌ها)",
			"Global-FA (همه مکان‌ها + زبان فارسی)",
		},
		LimitationsNote: "کشور ایران (IR) در GeoTargetConstant پشتیبانی نمی‌شود. ارسال درخواست بدون فیلتر مکان و زبان (Global-All) یا فقط با زبان فارسی (Global-FA) از خطای محدودیت جغرافیایی جلوگیری می‌کند؛ اما برای عبارت‌های تماماً انگلیسی در Global-All آمار جهانی برمی‌گردد و داده‌ها هرگز به نام «ایران (IR)» برچسب‌گذاری نمی‌شوند.",
	}
}

// CheckAccess وضعیت واقعی کلیدها، الزامات Developer Token و محدودیت جغرافیایی ایران را بررسی و اعلام می‌کند.
func (p *GoogleAdsProvider) CheckAccess(_ context.Context) AccessCheckResult {
	requiredKeys := []struct {
		key   string
		label string
	}{
		{security.KeyGoogleAdsDeveloperToken, "Developer Token"},
		{security.KeyGoogleAdsClientID, "OAuth2 Client ID"},
		{security.KeyGoogleAdsClientSecret, "OAuth2 Client Secret"},
		{security.KeyGoogleAdsRefreshToken, "OAuth2 Refresh Token"},
		{security.KeyGoogleAdsCustomerID, "Customer ID"},
	}

	missing := make([]string, 0)
	for _, rk := range requiredKeys {
		if p.secrets == nil || !p.secrets.Has(rk.key) {
			missing = append(missing, rk.label)
		}
	}

	steps := []string{
		"۱. داشتن حساب Manager (MCC) مجاز در Google Ads و اخذ Developer Token (سطح Basic تا ۱۵٬۰۰۰ عملیات روزانه یا Standard).",
		"۲. فعال‌سازی Google Ads API در Google Cloud Console و دریافت OAuth2 Client ID، Client Secret و Refresh Token.",
		"۳. استفاده از حالت Global-All (همه مکان‌ها + همه زبان‌ها) یا Global-FA (همه مکان‌ها + فارسی) برای دوری از محدودیت نبود کد جغرافیایی ایران در API.",
		"۴. توجه: در حساب‌های بدون کمپین تبلیغاتی فعال، گوگل صرفاً بازه‌های گردشده ارائه می‌دهد و برای کلمات تماماً انگلیسی در Global-All آمار جهانی خواهد بود.",
	}

	res := AccessCheckResult{
		ProviderID:             p.ID(),
		ProviderName:           p.DisplayName(),
		IranGeoSupported:       false,
		PersianGlobalSupported: true,
		CredentialsComplete:    len(missing) == 0,
		MissingCredentials:     missing,
		RequiredSteps:          steps,
		OfficialPolicyNote:     "سرویس Google Ads هدف‌گذاری مستقیم geo=IR را پشتیبانی نمی‌کند. درخواست‌ها صرفاً بدون فیلتر جغرافیایی (Global-All / Global-FA) ارسال شده و با همان برچسب شفاف ذخیره می‌شوند.",
		CanOperateOffline:      true,
		CheckedAt:              time.Now().UTC().Format(time.RFC3339),
	}

	if len(missing) > 0 {
		res.Status = AccessStatusMissingCredentials
		res.Summary = fmt.Sprintf(
			"اتصال غیرفعال است (حالت Offline-First). %d کلید الزامی هنوز در مخزن امن ثبت نشده است؛ همچنین هدف‌گذاری مستقیم geo=IR در Google Ads API پشتیبانی نمی‌شود.",
			len(missing),
		)
		return res
	}

	res.Status = AccessStatusGeoRestricted
	res.Summary = "کلیدهای احراز هویت در مخزن امن ثبت شده‌اند. هدف‌گذاری مستقیم کشور ایران (geo=IR) پشتیبانی نمی‌شود، اما استعلام رسمی با محدوده‌های شفاف Global-All (همه مکان‌ها/زبان‌ها) و Global-FA قابل اجرا است."
	return res
}

type googleAdsCredentials struct {
	developerToken  string
	clientID        string
	clientSecret    string
	refreshToken    string
	customerID      string
	loginCustomerID string
}

func (p *GoogleAdsProvider) loadCredentials() (googleAdsCredentials, error) {
	if p.secrets == nil {
		return googleAdsCredentials{}, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryAPIAuth,
			Code:       "NO_SECRET_STORE",
			Message:    "مخزن امن کلیدها مقداردهی نشده است.",
			Retryable:  false,
		}
	}

	getReq := func(key, label string) (string, error) {
		v, err := p.secrets.Get(key)
		if err != nil || strings.TrimSpace(v) == "" {
			return "", &ProviderError{
				ProviderID: p.ID(),
				Category:   common.ErrCategoryAPIAuth,
				Code:       "MISSING_CREDENTIAL",
				Message:    fmt.Sprintf("کلید الزامی %s در مخزن امن ثبت نشده است.", label),
				Retryable:  false,
			}
		}
		return strings.TrimSpace(v), nil
	}

	var creds googleAdsCredentials
	var err error
	if creds.developerToken, err = getReq(security.KeyGoogleAdsDeveloperToken, "Developer Token"); err != nil {
		return creds, err
	}
	if creds.clientID, err = getReq(security.KeyGoogleAdsClientID, "OAuth2 Client ID"); err != nil {
		return creds, err
	}
	if creds.clientSecret, err = getReq(security.KeyGoogleAdsClientSecret, "OAuth2 Client Secret"); err != nil {
		return creds, err
	}
	if creds.refreshToken, err = getReq(security.KeyGoogleAdsRefreshToken, "OAuth2 Refresh Token"); err != nil {
		return creds, err
	}
	rawCID, err := getReq(security.KeyGoogleAdsCustomerID, "Customer ID")
	if err != nil {
		return creds, err
	}
	creds.customerID = strings.ReplaceAll(rawCID, "-", "")

	if loginCID, lErr := p.secrets.Get(security.KeyGoogleAdsLoginCustomerID); lErr == nil {
		creds.loginCustomerID = strings.ReplaceAll(strings.TrimSpace(loginCID), "-", "")
	}

	return creds, nil
}

// FetchKeywordMetrics متریک‌های تاریخی کلمات کلیدی را از Google Ads Keyword Planner در حالت Global-All یا Global-FA دریافت می‌کند.
func (p *GoogleAdsProvider) FetchKeywordMetrics(ctx context.Context, req KeywordMetricsRequest) ([]KeywordMetricRecord, error) {
	geoScope := strings.TrimSpace(req.GeoScope)
	if strings.EqualFold(geoScope, "IR") {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryInvalidKeyword,
			Code:       "GEO_IR_UNSUPPORTED",
			Message:    "هدف‌گذاری مستقیم کشور ایران (IR) در Google Ads API رسمی پشتیبانی نمی‌شود؛ از حالت Global-All (همه مکان‌ها و زبان‌ها) یا Global-FA استفاده کنید.",
			Retryable:  false,
		}
	}

	langReq := strings.ToLower(strings.TrimSpace(req.Language))
	if geoScope == "" {
		if langReq == "all" {
			geoScope = "Global-All"
		} else {
			geoScope = "Global-FA"
		}
	}

	cleanKeywords := make([]string, 0, len(req.Keywords))
	seenNorm := make(map[string]struct{}, len(req.Keywords))
	for _, kw := range req.Keywords {
		trimmed := strings.TrimSpace(kw)
		if trimmed == "" {
			continue
		}
		norm := textutil.NormalizePersian(trimmed)
		if _, dup := seenNorm[norm]; dup {
			continue
		}
		seenNorm[norm] = struct{}{}
		cleanKeywords = append(cleanKeywords, trimmed)
	}
	if len(cleanKeywords) == 0 {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryInvalidKeyword,
			Code:       "EMPTY_KEYWORDS",
			Message:    "حداقل یک کلمه کلیدی معتبر برای استعلام الزامی است.",
			Retryable:  false,
		}
	}

	creds, err := p.loadCredentials()
	if err != nil {
		return nil, err
	}

	accessToken, err := p.exchangeRefreshToken(ctx, creds)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"keywords":           cleanKeywords,
		"keywordPlanNetwork": "GOOGLE_SEARCH",
	}
	switch langReq {
	case "all":
	case "en":
		payload["language"] = googleAdsLangEnglish
	default:
		payload["language"] = googleAdsLangPersian
	}
	if req.IncludeHistory {
		payload["historicalMetricsOptions"] = map[string]any{
			"includeAverageCpc": true,
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryInternalProcessing,
			Code:       "MARSHAL_ERROR",
			Message:    "خطا در ساخت بدنه درخواست Google Ads API.",
			Technical:  err.Error(),
			Retryable:  false,
		}
	}

	endpoint := fmt.Sprintf("%s/customers/%s:generateKeywordHistoricalMetrics", p.apiBaseURL, url.PathEscape(creds.customerID))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryInternalProcessing,
			Code:       "REQUEST_BUILD_ERROR",
			Message:    "خطا در ساخت درخواست HTTP.",
			Technical:  err.Error(),
			Retryable:  false,
		}
	}

	httpReq.Header.Set("Authorization", "Bearer "+accessToken)
	httpReq.Header.Set("developer-token", creds.developerToken)
	httpReq.Header.Set("Content-Type", "application/json")
	if creds.loginCustomerID != "" {
		httpReq.Header.Set("login-customer-id", creds.loginCustomerID)
	}

	resp, err := p.currentHTTPClient().Do(httpReq)
	if err != nil {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryNetwork,
			Code:       "HTTP_TRANSPORT_ERROR",
			Message:    "خطای شبکه هنگام اتصال به Google Ads API.",
			Technical:  logger.RedactText(err.Error()),
			Retryable:  true,
		}
	}
	defer resp.Body.Close()

	respRaw, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryNetwork,
			Code:       "BODY_READ_ERROR",
			Message:    "خطا در خواندن پاسخ Google Ads API.",
			Technical:  err.Error(),
			Retryable:  true,
		}
	}

	requestID := strings.TrimSpace(resp.Header.Get("request-id"))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, classifyGoogleAdsHTTPError(p.ID(), resp.StatusCode, string(respRaw))
	}

	var parsed googleAdsHistoricalResponse
	if err := json.Unmarshal(respRaw, &parsed); err != nil {
		return nil, &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryParsing,
			HTTPStatus: resp.StatusCode,
			Code:       "JSON_PARSE_ERROR",
			Message:    "پاسخ دریافتی از Google Ads API فرمت JSON معتبر ندارد.",
			Technical:  err.Error(),
			Retryable:  false,
		}
	}

	now := time.Now().UTC()
	byNorm := make(map[string]googleAdsMetricResult, len(parsed.Results))
	for _, r := range parsed.Results {
		byNorm[textutil.NormalizePersian(r.Text)] = r
	}

	records := make([]KeywordMetricRecord, 0, len(cleanKeywords))
	for _, kw := range cleanKeywords {
		norm := textutil.NormalizePersian(kw)
		resItem, found := byNorm[norm]

		rec := KeywordMetricRecord{
			Keyword:           kw,
			ProviderName:      p.ID(),
			ProviderRequestID: requestID,
			FetchedAt:         now,
			GeoScope:          geoScope,
			DataType:          "search_volume",
			Unit:              "searches_per_month",
			DataNature:        common.DataNatureSourceEstimated,
			ValidityStatus:    "valid",
			MonthlyVolumes:    make([]MonthlyVolumePoint, 0),
		}

		if !found || resItem.KeywordMetrics == nil {
			rec.DataStatus = common.DataStatusNoData
			records = append(records, rec)
			continue
		}

		km := resItem.KeywordMetrics
		avgVal := parseFlexibleInt64(km.AvgMonthlySearches)
		compIdx := parseFlexibleFloat64(km.CompetitionIndex)
		avgCpcMicros := parseFlexibleInt64(km.AverageCpcMicros)
		bidLow := parseFlexibleInt64(km.LowTopOfPageBidMicros)
		bidHigh := parseFlexibleInt64(km.HighTopOfPageBidMicros)

		for _, mv := range km.MonthlySearchVolumes {
			ym := formatGoogleAdsYearMonth(mv.Year, mv.Month)
			if ym == "" {
				continue
			}
			mvVal := parseFlexibleInt64(mv.MonthlySearches)
			ptStatus := common.DataStatusNoData
			if mvVal != nil {
				ptStatus = common.DataStatusAvailable
			}
			rec.MonthlyVolumes = append(rec.MonthlyVolumes, MonthlyVolumePoint{
				YearMonth:    ym,
				SearchVolume: mvVal,
				DataStatus:   ptStatus,
			})
		}

		if len(rec.MonthlyVolumes) > 0 {
			rec.PeriodStart = rec.MonthlyVolumes[0].YearMonth
			rec.PeriodEnd = rec.MonthlyVolumes[len(rec.MonthlyVolumes)-1].YearMonth
		}

		if avgVal == nil && len(rec.MonthlyVolumes) == 0 {
			rec.DataStatus = common.DataStatusNoData
		} else {
			rec.DataStatus = common.DataStatusAvailable
			rec.AvgMonthlySearches = avgVal
			rec.Competition = normalizeCompetitionLevel(km.Competition)
			rec.CompetitionIndex = compIdx
			if avgCpcMicros != nil {
				cpcVal := float64(*avgCpcMicros) / 1_000_000.0
				rec.CPC = &cpcVal
			}
			rec.TopBidLow = bidLow
			rec.TopBidHigh = bidHigh
		}

		records = append(records, rec)
	}

	return records, nil
}

func (p *GoogleAdsProvider) exchangeRefreshToken(ctx context.Context, creds googleAdsCredentials) (string, error) {
	form := url.Values{}
	form.Set("client_id", creds.clientID)
	form.Set("client_secret", creds.clientSecret)
	form.Set("refresh_token", creds.refreshToken)
	form.Set("grant_type", "refresh_token")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.oauthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryInternalProcessing,
			Code:       "OAUTH_REQ_ERROR",
			Message:    "خطا در آماده‌سازی درخواست OAuth2.",
			Technical:  err.Error(),
			Retryable:  false,
		}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.currentHTTPClient().Do(req)
	if err != nil {
		return "", &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryNetwork,
			Code:       "OAUTH_NETWORK_ERROR",
			Message:    "خطای شبکه هنگام احراز هویت OAuth2 گوگل.",
			Technical:  logger.RedactText(err.Error()),
			Retryable:  true,
		}
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryAPIAuth,
			HTTPStatus: resp.StatusCode,
			Code:       fmt.Sprintf("OAUTH_HTTP_%d", resp.StatusCode),
			Message:    "احراز هویت OAuth2 گوگل ناموفق بود؛ Client ID، Client Secret یا Refresh Token نامعتبر است.",
			Technical:  logger.RedactText(string(raw)),
			Retryable:  false,
		}
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(raw, &tokenResp); err != nil || strings.TrimSpace(tokenResp.AccessToken) == "" {
		return "", &ProviderError{
			ProviderID: p.ID(),
			Category:   common.ErrCategoryAPIAuth,
			Code:       "OAUTH_EMPTY_TOKEN",
			Message:    "پاسخ OAuth2 گوگل فاقد access_token معتبر بود.",
			Retryable:  false,
		}
	}

	return tokenResp.AccessToken, nil
}

func classifyGoogleAdsHTTPError(providerID string, status int, rawBody string) *ProviderError {
	safeBody := logger.RedactText(rawBody)
	upper := strings.ToUpper(rawBody)

	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &ProviderError{
			ProviderID: providerID,
			Category:   common.ErrCategoryAPIAuth,
			HTTPStatus: status,
			Code:       fmt.Sprintf("HTTP_%d", status),
			Message:    fmt.Sprintf("خطای %d گوگل: %s", status, safeBody),
			Technical:  safeBody,
			Retryable:  false,
		}
	case status == http.StatusTooManyRequests:
		if strings.Contains(upper, "QUOTA") || strings.Contains(upper, "DAILY") {
			return &ProviderError{
				ProviderID: providerID,
				Category:   common.ErrCategoryAPIQuota,
				HTTPStatus: status,
				Code:       "HTTP_429_QUOTA",
				Message:    "سهمیه مجاز روزانه Google Ads API به پایان رسیده است.",
				Technical:  safeBody,
				Retryable:  false,
			}
		}
		return &ProviderError{
			ProviderID: providerID,
			Category:   common.ErrCategoryAPIRateLimit,
			HTTPStatus: status,
			Code:       "HTTP_429_RATE_LIMIT",
			Message:    "محدودیت نرخ درخواست (Rate Limit) در Google Ads API.",
			Technical:  safeBody,
			Retryable:  true,
		}
	case status >= 500:
		return &ProviderError{
			ProviderID: providerID,
			Category:   common.ErrCategoryNetwork,
			HTTPStatus: status,
			Code:       fmt.Sprintf("HTTP_%d", status),
			Message:    "خطای موقت سرور Google Ads API.",
			Technical:  safeBody,
			Retryable:  true,
		}
	default:
		return &ProviderError{
			ProviderID: providerID,
			Category:   common.ErrCategoryInvalidKeyword,
			HTTPStatus: status,
			Code:       fmt.Sprintf("HTTP_%d", status),
			Message:    fmt.Sprintf("درخواست توسط Google Ads API رد شد (کد %d).", status),
			Technical:  safeBody,
			Retryable:  false,
		}
	}
}

type googleAdsHistoricalResponse struct {
	Results []googleAdsMetricResult `json:"results"`
}

type googleAdsMetricResult struct {
	Text           string                 `json:"text"`
	KeywordMetrics *googleAdsMetricDetail `json:"keywordMetrics"`
}

type googleAdsMetricDetail struct {
	AvgMonthlySearches     json.RawMessage            `json:"avgMonthlySearches"`
	Competition            string                     `json:"competition"`
	CompetitionIndex       json.RawMessage            `json:"competitionIndex"`
	AverageCpcMicros       json.RawMessage            `json:"averageCpcMicros"`
	LowTopOfPageBidMicros  json.RawMessage            `json:"lowTopOfPageBidMicros"`
	HighTopOfPageBidMicros json.RawMessage            `json:"highTopOfPageBidMicros"`
	MonthlySearchVolumes   []googleAdsMonthlyVolEntry `json:"monthlySearchVolumes"`
}

type googleAdsMonthlyVolEntry struct {
	Year            json.RawMessage `json:"year"`
	Month           string          `json:"month"`
	MonthlySearches json.RawMessage `json:"monthlySearches"`
}

func parseFlexibleInt64(raw json.RawMessage) *int64 {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	trimmed = strings.Trim(trimmed, "\"")
	if trimmed == "" {
		return nil
	}
	v, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func parseFlexibleFloat64(raw json.RawMessage) *float64 {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	trimmed = strings.Trim(trimmed, "\"")
	if trimmed == "" {
		return nil
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return nil
	}
	return &v
}

func normalizeCompetitionLevel(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "LOW":
		return "low"
	case "MEDIUM":
		return "medium"
	case "HIGH":
		return "high"
	default:
		return ""
	}
}

var googleAdsMonthMap = map[string]string{
	"JANUARY":   "01",
	"FEBRUARY":  "02",
	"MARCH":     "03",
	"APRIL":     "04",
	"MAY":       "05",
	"JUNE":      "06",
	"JULY":      "07",
	"AUGUST":    "08",
	"SEPTEMBER": "09",
	"OCTOBER":   "10",
	"NOVEMBER":  "11",
	"DECEMBER":  "12",
}

func formatGoogleAdsYearMonth(yearRaw json.RawMessage, monthStr string) string {
	yearPtr := parseFlexibleInt64(yearRaw)
	if yearPtr == nil || *yearPtr < 2000 || *yearPtr > 2100 {
		return ""
	}
	mm, ok := googleAdsMonthMap[strings.ToUpper(strings.TrimSpace(monthStr))]
	if !ok {
		return ""
	}
	return fmt.Sprintf("%04d-%s", *yearPtr, mm)
}