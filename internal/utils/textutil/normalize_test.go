package textutil

import "testing"

func TestNormalizePersian(t *testing.T) {
	got := NormalizePersian("  دستگاه فشارسنج ديجيتال   بازوئي  ۱۲۳  ")
	want := "دستگاه فشارسنج دیجیتال بازویی 123"
	if got != want {
		t.Errorf("خروجی نرمال‌سازی نادرست است: دریافت %q، انتظار %q", got, want)
	}
}

func TestParseOptionalPrice(t *testing.T) {
	price, warn := ParseOptionalPrice("۲,۸۵۰,۰۰۰ تومان")
	if warn || price == nil || *price != 2850000 {
		t.Fatalf("انتظار 2850000 بود ولی دریافت شد: price=%v warn=%v", price, warn)
	}

	emptyPrice, emptyWarn := ParseOptionalPrice("")
	if emptyWarn || emptyPrice != nil {
		t.Fatalf("برای رشته خالی باید nil بدون هشدار برگردد: price=%v warn=%v", emptyPrice, emptyWarn)
	}

	callPrice, callWarn := ParseOptionalPrice("تماس بگیرید")
	if !callWarn || callPrice != nil {
		t.Fatalf("برای متن غیرعددی باید nil همراه با هشدار برگردد: price=%v warn=%v", callPrice, callWarn)
	}
}

func TestNormalizeStockStatus(t *testing.T) {
	if got := NormalizeStockStatus("موجود در انبار"); got != "in_stock" {
		t.Errorf("انتظار in_stock بود ولی %s دریافت شد", got)
	}
	if got := NormalizeStockStatus("ناموجود"); got != "out_of_stock" {
		t.Errorf("انتظار out_of_stock بود ولی %s دریافت شد", got)
	}
	if got := NormalizeStockStatus(""); got != "unknown" {
		t.Errorf("انتظار unknown بود ولی %s دریافت شد", got)
	}
}