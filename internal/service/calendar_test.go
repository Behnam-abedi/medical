package service

import "testing"

func TestCalendar_GregorianToJalaliAndFormatting(t *testing.T) {
	cases := []struct {
		gy, gm, gd int
		jy, jm, jd int
	}{
		{2025, 3, 20, 1403, 12, 30}, // سال کبیسه ۱۴۰۳
		{2025, 3, 21, 1404, 1, 1},
		{2026, 3, 20, 1404, 12, 29}, // سال غیرکبیسه ۱۴۰۴
		{2026, 3, 21, 1405, 1, 1},
		{2026, 12, 4, 1405, 9, 13},
	}

	for _, tc := range cases {
		jy, jm, jd := GregorianToJalali(tc.gy, tc.gm, tc.gd)
		if jy != tc.jy || jm != tc.jm || jd != tc.jd {
			t.Errorf("GregorianToJalali(%d-%02d-%02d) = %d/%02d/%02d, expected %d/%02d/%02d",
				tc.gy, tc.gm, tc.gd, jy, jm, jd, tc.jy, tc.jm, tc.jd)
		}
	}

	if got := FormatYearMonthForCalendar("2026-03", CalendarJalali); got != "1404/12" {
		t.Errorf("expected numeric Jalali yearMonth 1404/12, got %q", got)
	}
	if got := FormatYearMonthForCalendar("2026-03", CalendarGregorian); got != "2026/03" {
		t.Errorf("expected Gregorian yearMonth 2026/03, got %q", got)
	}

	if got := FormatDateTimeForCalendar("2026-12-04", CalendarJalali); got != "1405/09/13" {
		t.Errorf("expected Jalali date 1405/09/13, got %q", got)
	}
	if got := FormatDateTimeForCalendar("2026-12-04", CalendarGregorian); got != "2026/12/04" {
		t.Errorf("expected Gregorian date 2026/12/04, got %q", got)
	}
}
