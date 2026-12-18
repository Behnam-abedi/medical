package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	domainai "medmarket-intelligence/internal/domain/ai"
)

const (
	defaultOpenAIEndpoint = "https://api.openai.com/v1/chat/completions"
	defaultGeminiBaseURL  = "https://generativelanguage.googleapis.com/v1beta"
)

// CompletionRequest ورودی استاندارد ارسال به ارائه‌دهنده هوش مصنوعی.
type CompletionRequest struct {
	Provider        string
	ModelName       string
	APIKey          string
	CustomBaseURL   string
	SystemPrompt    string
	UserPrompt      string
	Temperature     float64
	MaxOutputTokens int
	Timeout         time.Duration
}

// CompletionResult خروجی خام و آمار واقعی توکن‌های گزارش‌شده توسط API.
type CompletionResult struct {
	RawText          string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	DurationMs       int64
}

// Client کلاینت استاندارد Pure-Go برای ارتباط امن با OpenAI، Gemini و سرورهای OpenAI-Compatible.
type Client struct {
	mu             sync.RWMutex
	httpClient     *http.Client
	openAIEndpoint string
	geminiBaseURL  string
}

// NewClient نمونه پیش‌فرض کلاینت AI را می‌سازد.
func NewClient() *Client {
	return &Client{
		httpClient:     &http.Client{Timeout: 60 * time.Second},
		openAIEndpoint: defaultOpenAIEndpoint,
		geminiBaseURL:  defaultGeminiBaseURL,
	}
}

// NewClientWithEndpoints نمونه قابل تزریق برای تست‌های واحد و یکپارچه (httptest.Server) می‌سازد.
func NewClientWithEndpoints(httpClient *http.Client, openAIEndpoint string, geminiBaseURL string) *Client {
	c := NewClient()
	if httpClient != nil {
		c.httpClient = httpClient
	}
	if strings.TrimSpace(openAIEndpoint) != "" {
		c.openAIEndpoint = strings.TrimSpace(openAIEndpoint)
	}
	if strings.TrimSpace(geminiBaseURL) != "" {
		c.geminiBaseURL = strings.TrimRight(strings.TrimSpace(geminiBaseURL), "/")
	}
	return c
}

// SetHTTPClient کلاینت HTTP متصل به مدیر پروکسی پویا را روی کلاینت AI تزریق می‌کند.
func (c *Client) SetHTTPClient(httpClient *http.Client) {
	if httpClient == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.httpClient = httpClient
}

func (c *Client) currentHTTPClient() *http.Client {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.httpClient != nil {
		return c.httpClient
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// Complete درخواست تولید پاسخ JSON ساختاریافته را به ارائه‌دهنده انتخابی ارسال می‌کند.
func (c *Client) Complete(ctx context.Context, req CompletionRequest) (CompletionResult, error) {
	if strings.TrimSpace(req.APIKey) == "" {
		return CompletionResult{}, errors.New("کلید API ارائه‌دهنده هوش مصنوعی در مخزن امن ثبت نشده است")
	}
	if strings.TrimSpace(req.ModelName) == "" {
		return CompletionResult{}, errors.New("نام مدل هوش مصنوعی مشخص نشده است")
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	switch strings.ToLower(strings.TrimSpace(req.Provider)) {
	case domainai.ProviderOpenAI:
		return c.completeOpenAIStyle(callCtx, c.openAIEndpoint, req, true)
	case domainai.ProviderOpenAICompatible:
		endpoint, err := resolveOpenAICompatibleEndpoint(req.CustomBaseURL)
		if err != nil {
			return CompletionResult{}, err
		}
		return c.completeOpenAIStyle(callCtx, endpoint, req, false)
	case domainai.ProviderGemini:
		return c.completeGemini(callCtx, req)
	default:
		return CompletionResult{}, fmt.Errorf("ارائه‌دهنده هوش مصنوعی %q پشتیبانی نمی‌شود", req.Provider)
	}
}

func (c *Client) completeOpenAIStyle(
	ctx context.Context,
	endpoint string,
	req CompletionRequest,
	enforceJSONFormat bool,
) (CompletionResult, error) {
	started := time.Now()

	payload := map[string]any{
		"model":       req.ModelName,
		"temperature": req.Temperature,
		"max_tokens":  req.MaxOutputTokens,
		"messages": []map[string]string{
			{"role": "system", "content": req.SystemPrompt},
			{"role": "user", "content": req.UserPrompt},
		},
	}
	if enforceJSONFormat {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return CompletionResult{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return CompletionResult{}, fmt.Errorf("خطا در ساخت درخواست HTTP: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(req.APIKey))

	resp, err := c.currentHTTPClient().Do(httpReq)
	if err != nil {
		return CompletionResult{}, fmt.Errorf("خطا در ارتباط شبکه با سرویس هوش مصنوعی: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return CompletionResult{}, fmt.Errorf("خطا در خواندن پاسخ سرویس هوش مصنوعی: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CompletionResult{}, fmt.Errorf(
			"پاسخ ناموفق از سرویس هوش مصنوعی (HTTP %d): %s",
			resp.StatusCode,
			sanitizeErrorSnippet(string(respBytes), req.APIKey),
		)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return CompletionResult{}, fmt.Errorf("ساختار پاسخ OpenAI قابل خواندن نیست: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return CompletionResult{}, errors.New("مدل هوش مصنوعی پاسخ متنی خالی برگرداند")
	}

	rawText := parsed.Choices[0].Message.Content
	pTok := parsed.Usage.PromptTokens
	cTok := parsed.Usage.CompletionTokens
	tTok := parsed.Usage.TotalTokens
	if pTok == 0 {
		pTok = EstimateTextTokens(req.SystemPrompt + "\n" + req.UserPrompt)
	}
	if cTok == 0 {
		cTok = EstimateTextTokens(rawText)
	}
	if tTok == 0 {
		tTok = pTok + cTok
	}

	return CompletionResult{
		RawText:          rawText,
		PromptTokens:     pTok,
		CompletionTokens: cTok,
		TotalTokens:      tTok,
		DurationMs:       time.Since(started).Milliseconds(),
	}, nil
}

func (c *Client) completeGemini(ctx context.Context, req CompletionRequest) (CompletionResult, error) {
	started := time.Now()

	base := c.geminiBaseURL
	if strings.TrimSpace(req.CustomBaseURL) != "" {
		base = strings.TrimRight(strings.TrimSpace(req.CustomBaseURL), "/")
	}
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", base, strings.TrimSpace(req.ModelName))

	payload := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": req.SystemPrompt}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": req.UserPrompt}},
			},
		},
		"generationConfig": map[string]any{
			"temperature":      req.Temperature,
			"maxOutputTokens":  req.MaxOutputTokens,
			"responseMimeType": "application/json",
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return CompletionResult{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return CompletionResult{}, fmt.Errorf("خطا در ساخت درخواست Gemini: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", strings.TrimSpace(req.APIKey))

	resp, err := c.currentHTTPClient().Do(httpReq)
	if err != nil {
		return CompletionResult{}, fmt.Errorf("خطا در ارتباط شبکه با Gemini API: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return CompletionResult{}, fmt.Errorf("خطا در خواندن پاسخ Gemini API: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CompletionResult{}, fmt.Errorf(
			"پاسخ ناموفق از Gemini API (HTTP %d): %s",
			resp.StatusCode,
			sanitizeErrorSnippet(string(respBytes), req.APIKey),
		)
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return CompletionResult{}, fmt.Errorf("ساختار پاسخ Gemini قابل خواندن نیست: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return CompletionResult{}, errors.New("مدل Gemini پاسخ متنی خالی برگرداند")
	}

	var sb strings.Builder
	for _, pt := range parsed.Candidates[0].Content.Parts {
		sb.WriteString(pt.Text)
	}
	rawText := strings.TrimSpace(sb.String())
	if rawText == "" {
		return CompletionResult{}, errors.New("متن پاسخ Gemini خالی بود")
	}

	pTok := parsed.UsageMetadata.PromptTokenCount
	cTok := parsed.UsageMetadata.CandidatesTokenCount
	tTok := parsed.UsageMetadata.TotalTokenCount
	if pTok == 0 {
		pTok = EstimateTextTokens(req.SystemPrompt + "\n" + req.UserPrompt)
	}
	if cTok == 0 {
		cTok = EstimateTextTokens(rawText)
	}
	if tTok == 0 {
		tTok = pTok + cTok
	}

	return CompletionResult{
		RawText:          rawText,
		PromptTokens:     pTok,
		CompletionTokens: cTok,
		TotalTokens:      tTok,
		DurationMs:       time.Since(started).Milliseconds(),
	}, nil
}

func resolveOpenAICompatibleEndpoint(baseURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return "", errors.New("برای حالت OpenAI-Compatible وارد کردن آدرس سرور (Base URL) الزامی است")
	}
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return "", errors.New("آدرس Base URL باید با http:// یا https:// شروع شود")
	}
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed, nil
	}
	return trimmed + "/chat/completions", nil
}

func sanitizeErrorSnippet(raw string, apiKey string) string {
	clean := strings.TrimSpace(raw)
	if key := strings.TrimSpace(apiKey); key != "" {
		clean = strings.ReplaceAll(clean, key, "[REDACTED]")
	}
	if len(clean) > 280 {
		clean = clean[:280] + "..."
	}
	return clean
}