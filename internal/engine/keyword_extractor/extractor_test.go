package keyword_extractor

import (
	"testing"

	"medmarket-intelligence/internal/domain/analytics"
)

func TestExtractor_ExtractsAllKeyCategoriesForMedicalProduct(t *testing.T) {
	ext := New()

	keywords := ext.Extract(analytics.ProductKeywordSourceInput{
		ProductID:    1,
		Name:         "دستگاه فشارسنج بازویی دیجیتال امرن M3",
		Brand:        "", // عمداً خالی تا تشخیص خودکار برند Omron از نام محصول تست شود
		CategoryName: "تجهیزات پزشکی خانگی",
	})

	if len(keywords) < 12 {
		t.Fatalf("انتظار حداقل ۱۲ کلیدواژه متنوع بود ولی %d استخراج شد", len(keywords))
	}

	seenTypes := make(map[string]bool)
	seenLangs := make(map[string]bool)
	hasBrand := false

	for _, kw := range keywords {
		seenTypes[kw.KeywordType] = true
		seenLangs[kw.Language] = true
		if kw.IsBrandKeyword {
			hasBrand = true
		}
		if kw.RelevanceScore <= 0 || kw.RelevanceScore > 1 {
			t.Errorf("امتیاز مرتبط بودن نامعتبر برای %q: %f", kw.Term, kw.RelevanceScore)
		}
	}

	requiredTypes := []string{
		"primary",
		"alternative",
		"synonym",
		"english",
		"related",
		"long_tail",
		"commercial",
		"purchase_intent",
		"informational",
		"common_typo",
		"brand",
		"use_case",
	}

	for _, reqType := range requiredTypes {
		if !seenTypes[reqType] {
			t.Errorf("نوع کلیدواژه %q در خروجی استخراج یافت نشد", reqType)
		}
	}

	if !seenLangs["fa"] || !seenLangs["en"] {
		t.Errorf("خروجی باید شامل هر دو زبان فارسی و انگلیسی باشد: %+v", seenLangs)
	}
	if !hasBrand {
		t.Error("برند Omron/امرن باید به‌صورت خودکار از نام محصول شناسایی می‌شد")
	}
}