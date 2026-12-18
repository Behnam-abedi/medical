package textutil

import (
	"crypto/sha1"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode"
)

var digitReplacer = strings.NewReplacer(
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
	"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
	"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
)

var persianCharReplacer = strings.NewReplacer(
	"ي", "ی",
	"ى", "ی",
	"ئ", "ی",
	"ك", "ک",
	"ة", "ه",
	"ۀ", "ه",
	"أ", "ا",
	"إ", "ا",
	"آ", "ا",
	"ؤ", "و",
	"\u200c", " ",
	"\u200f", "",
	"\u200e", "",
	"\ufeff", "",
	"ـ", "",
)

// NormalizePersian متن فارسی/انگلیسی را برای جستجو، ایندکس و مقایسه یکدست می‌کند.
func NormalizePersian(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return ""
	}

	s = digitReplacer.Replace(s)
	s = persianCharReplacer.Replace(s)
	s = strings.ToLower(s)

	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false

	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteRune(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}

	return strings.TrimSpace(b.String())
}

// MakeSlug شناسه یکتا و خوانا برای دسته‌بندی‌ها می‌سازد.
func MakeSlug(input string) string {
	norm := NormalizePersian(input)
	if norm == "" {
		return "uncategorized"
	}

	var b strings.Builder
	lastDash := false
	for _, r := range norm {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteRune('-')
			lastDash = true
		}
	}

	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		sum := sha1.Sum([]byte(input))
		return "cat-" + hex.EncodeToString(sum[:6])
	}
	return slug
}

// ParseOptionalPrice رشته قیمت را به عدد صحیح (تومان) تبدیل می‌کند.
// در صورت خالی بودن یا غیرعددی بودن (مثل «تماس بگیرید»)، مقدار nil برمی‌گرداند و مانع ایمپورت نمی‌شود.
func ParseOptionalPrice(raw string) (*int64, bool) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" || cleaned == "-" || cleaned == "—" || strings.EqualFold(cleaned, "null") || strings.EqualFold(cleaned, "n/a") {
		return nil, false
	}

	cleaned = digitReplacer.Replace(cleaned)
	cleaned = strings.NewReplacer(
		",", "",
		"،", "",
		"_", "",
		"تومان", "",
		"تومن", "",
		"ریال", "",
		"ت", "",
		"IRR", "",
		"IRT", "",
		" ", "",
	).Replace(cleaned)

	if cleaned == "" {
		return nil, true
	}

	if dotIdx := strings.IndexByte(cleaned, '.'); dotIdx > 0 {
		cleaned = cleaned[:dotIdx]
	}

	val, err := strconv.ParseInt(cleaned, 10, 64)
	if err != nil || val < 0 {
		return nil, true
	}

	return &val, false
}

// NormalizeStockStatus وضعیت موجودی را به کلیدهای استاندارد نگاشت می‌کند.
func NormalizeStockStatus(raw string) string {
	norm := NormalizePersian(raw)
	if norm == "" {
		return "unknown"
	}

	switch {
	case strings.Contains(norm, "ناموجود") || strings.Contains(norm, "اتمام") ||
		norm == "out_of_stock" || norm == "outofstock" || norm == "out of stock" || norm == "0" || norm == "false" || norm == "no":
		return "out_of_stock"
	case strings.Contains(norm, "موجود") || norm == "in_stock" || norm == "instock" || norm == "in stock" ||
		norm == "available" || norm == "1" || norm == "true" || norm == "yes":
		return "in_stock"
	case strings.Contains(norm, "تماس") || strings.Contains(norm, "سفارش") || norm == "call" || norm == "call for price":
		return "call_for_price"
	default:
		return strings.TrimSpace(raw)
	}
}