package logger

import (
	"encoding/json"
	"regexp"
	"strings"
)

const RedactedPlaceholder = "[REDACTED]"

var sensitiveFieldTokens = []string{
	"api_key",
	"apikey",
	"x-api-key",
	"authorization",
	"bearer",
	"password",
	"passwd",
	"secret",
	"token",
	"credential",
	"private_key",
	"client_secret",
	"developer_token",
	"refresh_token",
	"access_token",
}

var (
	reBearer     = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._\-+/=]{8,}`)
	reOpenAIKey  = regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{12,}`)
	reGoogleKey  = regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{16,}`)
	reKeyValPair = regexp.MustCompile(`(?i)\b(api[_-]?key|password|passwd|secret|access[_-]?token|refresh[_-]?token|developer[_-]?token|client[_-]?secret|token)\s*[:=]\s*["']?([^\s"',;}{]+)["']?`)
)

// IsSensitiveKey بررسی می‌کند آیا نام یک کلید در JSON یا Map حاوی اطلاعات محرمانه است یا خیر.
func IsSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, tok := range sensitiveFieldTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

// RedactText کلیدهای API، توکن‌های Bearer و رمزهای عبور را از هر متن ساده حذف می‌کند.
func RedactText(input string) string {
	if strings.TrimSpace(input) == "" {
		return input
	}

	out := reBearer.ReplaceAllString(input, "Bearer "+RedactedPlaceholder)
	out = reOpenAIKey.ReplaceAllString(out, RedactedPlaceholder)
	out = reGoogleKey.ReplaceAllString(out, RedactedPlaceholder)
	out = reKeyValPair.ReplaceAllString(out, "$1="+RedactedPlaceholder)
	return out
}

// RedactMap به‌صورت بازگشتی تمام فیلدهای محرمانه را درون Mapها و آرایه‌ها پاک‌سازی می‌کند.
func RedactMap(data map[string]any) map[string]any {
	if data == nil {
		return map[string]any{}
	}
	cleaned := make(map[string]any, len(data))
	for k, v := range data {
		if IsSensitiveKey(k) {
			cleaned[k] = RedactedPlaceholder
			continue
		}
		cleaned[k] = redactValue(v)
	}
	return cleaned
}

func redactValue(val any) any {
	switch v := val.(type) {
	case string:
		return RedactText(v)
	case map[string]any:
		return RedactMap(v)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactValue(item)
		}
		return out
	default:
		return val
	}
}

// RedactJSONString یک رشته JSON دلخواه را پالایش کرده و رشته JSON ایمن برمی‌گرداند.
func RedactJSONString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "{}"
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
		safe := RedactMap(parsed)
		b, mErr := json.Marshal(safe)
		if mErr == nil {
			return string(b)
		}
	}

	return RedactText(trimmed)
}