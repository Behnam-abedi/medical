package ai

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// BrandPromptProductInput ورودی سبک هر محصول برای پرامپت تشخیص برند.
type BrandPromptProductInput struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ExistingBrandHint نمایش خلاصه هر برند ثبت‌شده برای جلوگیری از ایجاد برندهای تکراری با املای متفاوت.
type ExistingBrandHint struct {
	Name   string
	NameFA string
}

// ExtractedBrandDecision خروجی پارس‌شده برند برای یک محصول.
type ExtractedBrandDecision struct {
	ProductID int64  `json:"id"`
	Brand     string `json:"brand"`
	BrandFA   string `json:"brandFa"`
}

// MedicalBrandExtractionSystemPrompt پرامپت تخصصی استخراج و یکسان‌سازی برند واقعی محصولات پزشکی.
const MedicalBrandExtractionSystemPrompt = `تو متخصص ارشد شناسایی برند و تولیدکنندگان تجهیزات، ملزومات و کالاهای پزشکی در بازار ایران و جهان هستی.

مأموریت تو:
لیست نام محصولات فروشگاه به همراه «فهرست برندهای ثبت‌شده فعلی» به تو داده می‌شود. تو باید نام هر محصول را دقیق بررسی کنی و **فقط در صورتی که نام برند، شرکت سازنده یا مارک تجاری مشخصی در عنوان محصول وجود دارد**، آن را استخراج و استانداردسازی کنی.

قوانین بسیار مهم و الزامی:
1) **یکسان‌سازی برندهای هم‌نام (جلوگیری از تکرار):** ابتدا «فهرست برندهای ثبت‌شده فعلی» را ببین. اگر برند محصول با یکی از برندهای موجود یکی است (حتی با املای متفاوت فارسی یا انگلیسی مثل «امرن / عمرون / Omron» یا «بی ول / B.Well» یا «سوپا / Supa» یا «تری ام / 3M»)، **دقیقاً همان نام استاندارد ثبت‌شده** را برگردان تا تمام محصولات آن برند زیر یک نام واحد جمع شوند.
2) **نام استاندارد و نام فارسی:** برای برندهای بین‌المللی، نام استاندارد لاتین را در فیلد "brand" و معادل رایج فارسی را در "brand_fa" بنویس (مثلاً brand: "Omron", brand_fa: "امرن"). برای برندهای ایرانی که نام فارسی دارند، نام رسمی برند را بنویس (مثلاً brand: "Supa", brand_fa: "سوپا" یا اگر فقط نام فارسی شناخته می‌شود هر دو را فارسی بگذار).
3) **ممنوعیت ساخت برند جعلی برای کالاهای بدون برند:** اگر در عنوان محصول هیچ نام برند یا کارخانه سازنده‌ای ذکر نشده است (مثلاً «آبسلانگ چوبی بسته ۱۰۰ عددی»، «گاز استریل ۱۰×۱۰»، «دستکش لاتکس بدون پودر سایز مدیوم» بدون ذکر مارک)، **به هیچ وجه برند حدس نزن** و هرگز کلماتی مثل «متفرقه»، «بدون برند»، «عمومی»، «ایرانی»، «چینی»، «طبی» یا نوع کالا را به عنوان برند ننویس؛ چنین محصولاتی را یا اصلاً در آرایه نیاور و یا "brand": "" بگذار.

فرمت دقیق خروجی (صرفاً JSON معتبر بدون هیچ توضیح اضافه):
{
  "items": [
    {"id": 101, "brand": "Omron", "brand_fa": "امرن"},
    {"id": 105, "brand": "Supa", "brand_fa": "سوپا"}
  ]
}`

// BuildBrandExtractionUserPrompt پرامپت ارسالی شامل فهرست برندهای موجود و لیست محصولات را می‌سازد.
func BuildBrandExtractionUserPrompt(existing []ExistingBrandHint, products []BrandPromptProductInput) string {
	var sb strings.Builder

	sb.WriteString("فهرست برندهای ثبت‌شده فعلی در سیستم (در صورت تطابق، عیناً از همین نام استاندارد استفاده کن):\n")
	if len(existing) == 0 {
		sb.WriteString("(هنوز برندی ثبت نشده است)\n")
	} else {
		maxHints := len(existing)
		if maxHints > 350 {
			maxHints = 350
		}
		parts := make([]string, 0, maxHints)
		for i := 0; i < maxHints; i++ {
			b := existing[i]
			name := strings.TrimSpace(b.Name)
			if name == "" {
				continue
			}
			fa := strings.TrimSpace(b.NameFA)
			if fa != "" && !strings.EqualFold(fa, name) {
				parts = append(parts, fmt.Sprintf("%s (%s)", name, fa))
			} else {
				parts = append(parts, name)
			}
		}
		sb.WriteString(strings.Join(parts, " | "))
		sb.WriteString("\n")
	}

	sb.WriteString("\nلیست محصولات جهت تشخیص برند (فقط برای محصولاتی که برند واقعی در عنوانشان هست ردیف برگردان):\n")
	for _, p := range products {
		cleanName := strings.Join(strings.Fields(strings.TrimSpace(p.Name)), " ")
		sb.WriteString(fmt.Sprintf("%d | %s\n", p.ID, cleanName))
	}
	return sb.String()
}

// BuildManualBrandPromptPacket بسته کامل پرامپت دستی ۵۰۰تایی برای کپی در چت‌بات‌های خارجی تولید می‌کند.
func BuildManualBrandPromptPacket(
	batchNum int,
	totalBatches int,
	existing []ExistingBrandHint,
	products []BrandPromptProductInput,
) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# پرامپت شناسایی و یکسان‌سازی هوشمند برند محصولات پزشکی (بسته %d از %d)\n\n", batchNum, totalBatches))
	sb.WriteString(MedicalBrandExtractionSystemPrompt)
	sb.WriteString("\n\n═══════════════════════════════════════════════════\n")
	sb.WriteString(BuildBrandExtractionUserPrompt(existing, products))
	return sb.String()
}

// ParseBrandExtractionResponse خروجی JSON هوش مصنوعی (شامل بلوک کد Markdown یا آرایه مستقیم) را پارس می‌کند.
func ParseBrandExtractionResponse(raw string) ([]ExtractedBrandDecision, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return nil, fmt.Errorf("پاسخ هوش مصنوعی خالی است")
	}

	// حذف حصارهای احتمالی ```json ... ```
	if idx := strings.Index(cleaned, "```"); idx >= 0 {
		rest := cleaned[idx+3:]
		if nl := strings.Index(rest, "\n"); nl >= 0 {
			rest = rest[nl+1:]
		}
		if endFence := strings.LastIndex(rest, "```"); endFence >= 0 {
			cleaned = strings.TrimSpace(rest[:endFence])
		}
	}

	type rawItem struct {
		ID         any    `json:"id"`
		ProductID  any    `json:"product_id"`
		ProductID2 any    `json:"productId"`
		Brand      string `json:"brand"`
		BrandName  string `json:"brand_name"`
		BrandName2 string `json:"brandName"`
		BrandFA    string `json:"brand_fa"`
		BrandFA2   string `json:"brandFa"`
	}

	parseID := func(v any) int64 {
		switch val := v.(type) {
		case float64:
			return int64(val)
		case int64:
			return val
		case int:
			return int64(val)
		case string:
			n, _ := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
			return n
		default:
			return 0
		}
	}

	convert := func(arr []rawItem) []ExtractedBrandDecision {
		out := make([]ExtractedBrandDecision, 0, len(arr))
		for _, r := range arr {
			pid := parseID(r.ID)
			if pid <= 0 {
				pid = parseID(r.ProductID)
			}
			if pid <= 0 {
				pid = parseID(r.ProductID2)
			}
			if pid <= 0 {
				continue
			}
			b := strings.TrimSpace(r.Brand)
			if b == "" {
				b = strings.TrimSpace(r.BrandName)
			}
			if b == "" {
				b = strings.TrimSpace(r.BrandName2)
			}
			fa := strings.TrimSpace(r.BrandFA)
			if fa == "" {
				fa = strings.TrimSpace(r.BrandFA2)
			}
			out = append(out, ExtractedBrandDecision{
				ProductID: pid,
				Brand:     b,
				BrandFA:   fa,
			})
		}
		return out
	}

	// حالت ۱: شیء JSON شامل آرایه items یا brands
	if objStart := strings.Index(cleaned, "{"); objStart >= 0 {
		if objEnd := strings.LastIndex(cleaned, "}"); objEnd > objStart {
			sub := cleaned[objStart : objEnd+1]
			var wrapper struct {
				Items   []rawItem `json:"items"`
				Brands  []rawItem `json:"brands"`
				Results []rawItem `json:"results"`
			}
			if err := json.Unmarshal([]byte(sub), &wrapper); err == nil {
				if wrapper.Items != nil {
					return convert(wrapper.Items), nil
				}
				if wrapper.Brands != nil {
					return convert(wrapper.Brands), nil
				}
				if wrapper.Results != nil {
					return convert(wrapper.Results), nil
				}
			}
		}
	}

	// حالت ۲: آرایه مستقیم JSON
	if arrStart := strings.Index(cleaned, "["); arrStart >= 0 {
		if arrEnd := strings.LastIndex(cleaned, "]"); arrEnd > arrStart {
			sub := cleaned[arrStart : arrEnd+1]
			var arr []rawItem
			if err := json.Unmarshal([]byte(sub), &arr); err == nil {
				return convert(arr), nil
			}
		}
	}

	return nil, fmt.Errorf("ساختار JSON معتبری در پاسخ برندها یافت نشد")
}
