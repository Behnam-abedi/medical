package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	CalendarJalali    = "jalali"
	CalendarGregorian = "gregorian"
)

// NormalizeCalendarMode حالت تقویم ورودی را استانداردسازی می‌کند (پیش‌فرض: شمسی).
func NormalizeCalendarMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), CalendarGregorian) {
		return CalendarGregorian
	}
	return CalendarJalali
}

// GregorianToJalali تاریخ میلادی (سال، ماه ۱..۱۲، روز ۱..۳۱) را به تاریخ جلالی/شمسی تبدیل می‌کند.
func GregorianToJalali(gy, gm, gd int) (int, int, int) {
	if gm < 1 || gm > 12 || gd < 1 || gd > 31 {
		return gy, gm, gd
	}
	gdm := []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2++
	}
	days := 355666 + (365 * gy) + ((gy2 + 3) / 4) - ((gy2 + 99) / 100) + ((gy2 + 399) / 400) + gd + gdm[gm-1]
	jy := -1595 + (33 * (days / 12053))
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	var jm, jd int
	if days < 186 {
		jm = 1 + (days / 31)
		jd = 1 + (days % 31)
	} else {
		jm = 7 + ((days - 186) / 30)
		jd = 1 + ((days - 186) % 30)
	}
	return jy, jm, jd
}

// FormatDateTimeForCalendar زمان ISO یا تاریخ را بر اساس تقویم انتخاب‌شده با فرمت عددی (YYYY/MM/DD HH:MM) برمی‌گرداند.
func FormatDateTimeForCalendar(raw string, calendarMode string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	mode := NormalizeCalendarMode(calendarMode)

	// تاریخ بدون ساعت (YYYY-MM-DD)
	if len(trimmed) == 10 && strings.Count(trimmed, "-") == 2 {
		if t, err := time.Parse("2006-01-02", trimmed); err == nil {
			if mode == CalendarGregorian {
				return t.Format("2006/01/02")
			}
			jy, jm, jd := GregorianToJalali(t.Year(), int(t.Month()), t.Day())
			return fmt.Sprintf("%04d/%02d/%02d", jy, jm, jd)
		}
	}

	var parsed time.Time
	var ok bool
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			parsed = t.Local()
			ok = true
			break
		}
	}
	if !ok {
		return trimmed
	}

	if mode == CalendarGregorian {
		return fmt.Sprintf(
			"%04d/%02d/%02d %02d:%02d:%02d",
			parsed.Year(),
			int(parsed.Month()),
			parsed.Day(),
			parsed.Hour(),
			parsed.Minute(),
			parsed.Second(),
		)
	}

	jy, jm, jd := GregorianToJalali(parsed.Year(), int(parsed.Month()), parsed.Day())
	return fmt.Sprintf(
		"%04d/%02d/%02d %02d:%02d:%02d",
		jy,
		jm,
		jd,
		parsed.Hour(),
		parsed.Minute(),
		parsed.Second(),
	)
}

// FormatYearMonthForCalendar ماه استاندارد YYYY-MM را به‌صورت عددی مطابق تقویم انتخاب‌شده برمی‌گرداند (مثل 1405/09 یا 2026/12).
func FormatYearMonthForCalendar(ym string, calendarMode string) string {
	trimmed := strings.TrimSpace(ym)
	if trimmed == "" {
		return ""
	}
	norm := strings.ReplaceAll(trimmed, "/", "-")
	parts := strings.Split(norm, "-")
	if len(parts) != 2 {
		return trimmed
	}
	year, errY := strconv.Atoi(parts[0])
	month, errM := strconv.Atoi(parts[1])
	if errY != nil || errM != nil || month < 1 || month > 12 {
		return trimmed
	}

	mode := NormalizeCalendarMode(calendarMode)
	if mode == CalendarGregorian {
		return fmt.Sprintf("%04d/%02d", year, month)
	}
	// روز ۱۵ام ماه میلادی نگاشت یک‌به‌یک و بدون هم‌پوشانی به ماه شمسی متناظر ایجاد می‌کند.
	jy, jm, _ := GregorianToJalali(year, month, 15)
	return fmt.Sprintf("%04d/%02d", jy, jm)
}
