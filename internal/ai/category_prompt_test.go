package ai

import (
	"strings"
	"testing"
)

func TestCategorizationPrompt_InjectsExistingCategoriesAndParsesFormats(t *testing.T) {
	existing := []string{"فشارسنج", "ارتوپدی و توانبخشی", "پانسمان و مراقبت زخم"}
	items := []CategoryProductInput{
		{ID: 101, Name: "فشارسنج بازویی امرن M3", Brand: "Omron"},
		{ID: 102, Name: "زانوبند کشی نئوپرن پاک سمن", Brand: "پاک سمن"},
		{ID: 103, Name: "دستگاه تست قند خون اکیوچک اکتیو", Brand: "Accu-Chek"},
	}

	packet := BuildManualCategorizationPromptPacket(2, 5, existing, items)
	if !strings.Contains(packet, "فهرست دسته‌بندی‌های فعلی سایت (3 دسته") {
		t.Fatal("پرامپت دستی باید تعداد و لیست دسته‌بندی‌های فعلی سایت را تزریق کند")
	}
	if !strings.Contains(packet, "1. فشارسنج") || !strings.Contains(packet, "[بسته شماره 2 از 5]") {
		t.Fatal("ساختار بسته دوم و تزریق دسته‌بندی‌های قبلی کامل نیست")
	}

	// ۱. تست فرمت استاندارد گروه‌بندی‌شده داخل کد Markdown
	groupedRaw := "```json\n" +
		`{"new_categories":["تست قند خون"],"assignments":{"فشارسنج":[101],"ارتوپدی و توانبخشی":[102],"تست قند خون":["103"]}}` +
		"\n```"
	parsed1, err := ParseCategorizationResponse(groupedRaw)
	if err != nil {
		t.Fatalf("خطا در پارس فرمت گروه‌بندی‌شده: %v", err)
	}
	if len(parsed1.Assignments) != 3 || len(parsed1.NewCategories) != 1 || parsed1.NewCategories[0] != "تست قند خون" {
		t.Fatalf("خروجی پارس گروه‌بندی‌شده نادرست است: %+v", parsed1)
	}

	// ۲. تست فرمت آرایه‌ای (اگر مدل خارجی لیست تک‌تک برگرداند)
	arrayRaw := `[{"id": 101, "category": "فشارسنج"}, {"product_id": 102, "category_name": "ارتوپدی و توانبخشی"}]`
	parsed2, err := ParseCategorizationResponse(arrayRaw)
	if err != nil {
		t.Fatalf("خطا در پارس فرمت آرایه‌ای: %v", err)
	}
	if len(parsed2.Assignments) != 2 || parsed2.Assignments[0].ProductID != 101 || parsed2.Assignments[1].CategoryName != "ارتوپدی و توانبخشی" {
		t.Fatalf("خروجی پارس آرایه‌ای نادرست است: %+v", parsed2)
	}

	// ۳. تست فرمت ساختاریافته جدید (چنددسته‌ای + برند + درصد اطمینان + دلیل)
	packetWithBrands := BuildManualCategorizationPromptPacketWithBrands(1, 2, existing, []string{"Omron", "Beurer"}, items)
	if !strings.Contains(packetWithBrands, "فهرست برندهای تأییدشده سایت (2 برند") || !strings.Contains(packetWithBrands, "Omron | Beurer") {
		t.Fatal("پرامپت جدید باید فهرست برندهای تأییدشده را تزریق کند")
	}

	richRaw := `{
		"new_categories": ["تست قند خون"],
		"new_brands": ["Accu-Chek"],
		"items": [
			{
				"id": 101,
				"primary_category": "فشارسنج",
				"secondary_categories": ["تجهیزات خانگی"],
				"brand": "Omron",
				"category_confidence": 96,
				"brand_confidence": 98,
				"reason": ""
			},
			{
				"id": 103,
				"primary_category": "تست قند خون",
				"secondary_categories": [],
				"brand": "Accu-Chek",
				"category_confidence": 0.82,
				"brand_confidence": 91,
				"reason": "دسته جدید پیشنهادی"
			}
		]
	}`
	parsed3, err := ParseCategorizationResponse(richRaw)
	if err != nil {
		t.Fatalf("خطا در پارس فرمت ساختاریافته جدید: %v", err)
	}
	if len(parsed3.NewCategories) != 1 || len(parsed3.NewBrands) != 1 || parsed3.NewBrands[0] != "Accu-Chek" {
		t.Fatalf("لیست دسته‌ها/برندهای جدید نادرست است: %+v", parsed3)
	}
	if len(parsed3.Assignments) != 2 || len(parsed3.Assignments[0].SecondaryCategories) != 1 || parsed3.Assignments[0].BrandName != "Omron" {
		t.Fatalf("جزئیات محصول اول نادرست است: %+v", parsed3.Assignments[0])
	}
	if parsed3.Assignments[1].CategoryConfidence == nil || *parsed3.Assignments[1].CategoryConfidence != 82 {
		t.Fatalf("تبدیل درصد اطمینان 0.82 به 82 انجام نشد: %+v", parsed3.Assignments[1].CategoryConfidence)
	}
}