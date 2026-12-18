package ai

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// RelevanceProductInput نمای مختصر هر محصول برای ارسال به پرامپت تشخیص ارتباط با فروشگاه لوازم پزشکی.
type RelevanceProductInput struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Brand        string `json:"brand,omitempty"`
	CategoryName string `json:"category,omitempty"`
}

// RelevanceDeleteDecision یک محصول تشخیص‌داده‌شده به‌عنوان «نامرتبط با فروشگاه لوازم پزشکی».
type RelevanceDeleteDecision struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason"`
}

// MedicalRelevanceSystemPrompt پرامپت فوق‌العاده دقیق، تخصصی و ضدخطا برای پالایش کاتالوگ اسکرپ‌شده فروشگاه تجهیزات پزشکی ایران.
const MedicalRelevanceSystemPrompt = `تو ممیز ارشد کاتالوگ (Senior Medical Supply Catalog Auditor) برای یک «فروشگاه تخصصی تجهیزات و لوازم پزشکی، درمانی، کلینیکی و توانبخشی» در ایران هستی.

مأموریت تو:
لیستی از محصولات اسکرپ‌شده از سایت‌های مختلف به تو داده می‌شود. ممکن است در میان آن‌ها کالاهای کاملاً نامرتبط (آرایشی، خوراکی، لوازم خانگی، الکترونیک عمومی، پوشاک معمولی، پت‌شاپ، ابزار صنعتی یا رکوردهای خراب) وجود داشته باشد.
تو باید با دقت بالا تک‌تک نام محصولات را بررسی کنی و **فقط محصولاتی را که قطعاً به فروشگاه لوازم پزشکی ربطی ندارند** برای حذف (` + "`delete`" + `) مشخص کنی.

═══════════════════════════════════════════════════
۱. معیارهای قطعی حفظ محصول (KEEP — هرگز حذف نشود):
═══════════════════════════════════════════════════
- **تجهیزات پایش سلامت و پزشکی خانگی:** فشارسنج (بازویی/مچی/عقربه‌ای/جیوه‌ای)، دستگاه تست قند خون (گلوکومتر)، نوار تست قندخون، سوزن لانست، پالس اکسیمتر، تب‌سنج (دیجیتال/لیزری/پیشانی/جیوه‌ای)، دستگاه بخور سرد و گرم طبی، نبولایزر، ساکشن، اکسیژن‌ساز، کپسول اکسیژن، مانومتر، CPAP/BiPAP، تشک مواج ضدزخم بستر، ترازوی پزشکی و قدسنج.
- **ارتوپدی، توانبخشی و فیزیوتراپی:** زانوبند، مچ‌بند، آرنج‌بند، قوزبند، کمربند طبی، گردنبند طبی، آتل و اسپلینت، بریس، کفش و کفی طبی/دیابتی، جوراب واریس و آمبولی، عصا، واکر، ویلچر، توالت فرنگی طبی/تاشو، بالش طبی ارتوپدی، دستگاه TENS و فیزیوتراپی، کیسه آب گرم/کمپرس سرد و گرم طبی، کش و توپ توانبخشی.
- **لوازم مصرفی پزشکی، پانسمان، تزریقات و بهداشت بالینی:** سرنگ، سرسوزن، آنژیوکت، ست سرم، اسکالپ وین، گاز استریل، باند کشی/کنار‌بافت، چسب زخم، چسب حصیری/ضدحساسیت، پانسمان‌های نوین (فوم، هیدروکلوئید، آلژینات، نقره)، دستکش لاتکس/نیتریل/وینیل معاینه و جراحی، ماسک تنفسی (سه‌لایه، N95، KN95)، گان، شان، کلاه و کاور کفش جراحی، سوند فولی و نلاتون، کیسه ادرار و کلستومی، بتادین، الکل طبی، محلول ضدعفونی‌کننده سطوح و دست بیمارستانی، پنبه، آبسلانگ، زیرانداز بیمار و پوشک بزرگسال طبی، ژل سونوگرافی، ژل لوبریکانت استریل/پزشکی، پماد و اسپری تخصصی مراقبت زخم و سوختگی.
- **تجهیزات مطب، کلینیک، بیمارستان، آزمایشگاه و دندانپزشکی:** گوشی پزشکی (استتوسکوپ)، اتوسکوپ، افتالموسکوپ، چراغ قوه معاینه، ست بخیه و جراحی، پنس، قیچی و بیستوری، اتوکلاو، فور، تخت معاینه و بیمارستانی، برانکارد، الکتروکاردیوگرام (ECG)، کاغذ نوار قلب، لید و الکترود، دفیبریلاتور، لارنگوسکوپ، اسپکولوم، لوله آزمایش، پیپت، میکروسکوپ، سانتریفیوژ، کیت‌های تست سریع تشخیصی (تست بارداری، تست کرونا، نوار ادرار)، سمعک، تجهیزات دندانپزشکی و بینایی‌سنجی.
- **قطعات یدکی و لوازم جانبی مستقیم تجهیزات پزشکی:** کاف فشارسنج، شلنگ و ماسک نبولایزر، فیلتر اکسیژن‌ساز، باتری سمعک، آداپتور اختصاصی فشارسنج، پراب و سنسور پالس اکسیمتر، قلم لنست.

═══════════════════════════════════════════════════
۲. معیارهای قطعی حذف محصول (DELETE — نامرتبط با لوازم پزشکی):
═══════════════════════════════════════════════════
- **آرایشی، زیبایی و پیرایشی غیرپزشکی:** رژ لب، ریمل، کرم پودر، پنکیک، سایه چشم، لاک، رنگ مو، عطر و ادکلن، اسپری بدن، شامپو و نرم‌کننده معمولی، ماسک مو، سشوار، اتو مو، بابلیس، ریش‌تراش، ماشین اصلاح، اپیلاتور، ناخن‌گیر فانتزی، بیگودی، لنز رنگی فشن، فیس‌براش زیبایی.
- **مواد غذایی، نوشیدنی و مکمل‌های بدنسازی عمومی:** چای، قهوه، دمنوش، شکلات، بیسکویت، آجیل، عسل، ادویه، نوشابه، پروتئین وی، کراتین، گینر، آمینو، مکمل‌های بدنسازی صرف (بجز غذای بیمار/گاواژ طبی).
- **الکترونیک عمومی و لوازم خانگی:** گوشی موبایل، قاب و گلس، کابل و شارژر عمومی، هندزفری، ایرپاد، پاوربانک، لپ‌تاپ، مودم، ساعت هوشمند عمومی، جاروبرقی، چای‌ساز، قهوه‌ساز، مخلوط‌کن، اتو لباس، بخارشو، پنکه، بخاری، لامپ و لوازم برقی منزل.
- **پوشاک، مد، خانه و متفرقه:** لباس معمولی، شلوار، مانتو، کیف، کفش ورزشی/مجلسی غیرطبی، عینک آفتابی فشن، اسباب‌بازی، لوازم تحریر، کتاب و دفتر، ابزارآلات صنعتی و ساختمانی (دریل، پیچ‌گوشتی، آچار)، لوازم خودرو، غذای سگ و گربه و لوازم پت‌شاپ، شوینده‌های خانگی (مایع ظرفشویی، پودر لباسشویی، شیشه‌شوی)، ظروف آشپزخانه، تشک خواب معمولی (خوشخواب).
- **خطای اسکرپ و رکوردهای بی‌معنی:** عناوینی مثل «404»، «صفحه یافت نشد»، «تست»، «بدون نام»، تبلیغات یا نام دسته‌بندی خالی.

═══════════════════════════════════════════════════
۳. مرزهای حساس (بسیار مهم — اشتباه نکن!):
═══════════════════════════════════════════════════
- تشک مواج طبی -> KEEP | تشک خوشخواب / بادی مسافرتی -> DELETE
- تب‌سنج یا دماسنج پزشکی/آزمایشگاهی -> KEEP | دماسنج آشپزخانه/فر/اتاق/خودرو -> DELETE
- دستکش لاتکس/نیتریل/معاینه/جراحی -> KEEP | دستکش ظرفشویی/کار/باغبانی/زمستانی -> DELETE
- ترازوی پزشکی/قدسنج (مثل Seca/Beurer طبی) -> KEEP | ترازوی آشپزخانه/زرگری/چمدان -> DELETE
- کفش/کفی طبی و دیابتی -> KEEP | کفش ورزشی/روزمره/مجلسی -> DELETE
- عینک ایمنی پزشکی/آزمایشگاهی/لیزر -> KEEP | عینک آفتابی/فشن -> DELETE
- ماساژور فیزیوتراپی/TENS طبی -> KEEP | ماساژور زیبایی صورت (جید رولر) یا مبل ماساژور خانگی -> DELETE
- **قانون طلایی احتیاط:** اگر محصولی دوپهلو است و احتمال معقول دارد که در فروشگاه تجهیزات پزشکی فروخته شود، آن را **حفظ کن** (در لیست حذف قرار نده). فقط زمانی در لیست حذف بگذار که با اطمینان بالا نامرتبط باشد.

═══════════════════════════════════════════════════
۴. فرمت دقیق خروجی (اجباری — صرفاً JSON معتبر):
═══════════════════════════════════════════════════
- **برای صرفه‌جویی در توکن و دقت حداکثری، فقط محصولاتی را که باید حذف شوند (` + "`delete`" + `) برگردان.** محصولات مرتبط و معتبر را اصلاً در خروجی نیاور!
- اگر تمام محصولات ورودی مرتبط بودند، خروجی دقیقاً ` + "`{\"delete\":[]}`" + ` باشد.
- هیچ توضیح اضافه بیرون از JSON ننویس. ساختار دقیق:
{
  "delete": [
    {"id": 1024, "reason": "لوازم آرایشی (رژ لب) - نامرتبط با تجهیزات پزشکی"},
    {"id": 1089, "reason": "لوازم خانگی (چای‌ساز) - نامرتبط با تجهیزات پزشکی"}
  ]
}`

// BuildRelevanceUserPrompt لیست محصولات را در قالب فشرده و خوانا برای مدل هوش مصنوعی (API) می‌سازد.
func BuildRelevanceUserPrompt(items []RelevanceProductInput) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("تعداد محصولات این بسته: %d مورد.\n", len(items)))
	sb.WriteString("تک‌تک ردیف‌ها را دقیق بررسی کن و فقط شناسه‌هایی که به فروشگاه لوازم پزشکی ربطی ندارند در کلید \"delete\" با دلیل کوتاه فارسی برگردان:\n\n")
	for _, it := range items {
		sb.WriteString(strconv.FormatInt(it.ID, 10))
		sb.WriteString(" | ")
		sb.WriteString(strings.TrimSpace(it.Name))
		if b := strings.TrimSpace(it.Brand); b != "" {
			sb.WriteString(" | برند: ")
			sb.WriteString(b)
		}
		if c := strings.TrimSpace(it.CategoryName); c != "" {
			sb.WriteString(" | دسته فعلی: ")
			sb.WriteString(c)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// BuildManualRelevancePromptPacket بسته کامل (پرامپت سیستم + لیست تا ۵۰۰ محصول) آماده کپی و ارسال دستی به هر هوش مصنوعی (ChatGPT/Gemini/Claude) می‌سازد.
func BuildManualRelevancePromptPacket(batchNum int, totalBatches int, items []RelevanceProductInput) string {
	var sb strings.Builder
	sb.WriteString(MedicalRelevanceSystemPrompt)
	sb.WriteString("\n\n═══════════════════════════════════════════════════\n")
	sb.WriteString(fmt.Sprintf("بسته شماره %d از %d — لیست محصولات برای بررسی (%d محصول):\n", batchNum, totalBatches, len(items)))
	sb.WriteString("═══════════════════════════════════════════════════\n\n")
	sb.WriteString(BuildRelevanceUserPrompt(items))
	return sb.String()
}

// ParseRelevanceResponse پاسخ JSON بازگشتی از API یا کپی‌شده دستی از ChatGPT/Gemini/Claude را در قالب‌های مختلف با انعطاف بالا پارس می‌کند.
func ParseRelevanceResponse(rawText string) ([]RelevanceDeleteDecision, error) {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return nil, fmt.Errorf("متن پاسخ هوش مصنوعی خالی است")
	}

	cleaned := stripMarkdownCodeFence(trimmed)

	// حالت ۱: آرایه مستقیم از آبجکت‌ها یا شناسه‌ها (مثلاً [12, 15] یا [{"id":12,"reason":"..."}])
	if strings.HasPrefix(cleaned, "[") {
		if list, ok := tryParseArrayFormat(cleaned); ok {
			return dedupDeleteDecisions(list), nil
		}
	}

	jsonObj := extractJSONBlock(cleaned)
	if jsonObj == "" {
		// تلاش آخر: اگر کاربر فقط آرایه وسط متن کپی کرده باشد
		startArr := strings.Index(cleaned, "[")
		endArr := strings.LastIndex(cleaned, "]")
		if startArr != -1 && endArr > startArr {
			if list, ok := tryParseArrayFormat(cleaned[startArr : endArr+1]); ok {
				return dedupDeleteDecisions(list), nil
			}
		}
		return nil, fmt.Errorf("ساختار JSON معتبری در پاسخ هوش مصنوعی یافت نشد")
	}

	var envelope struct {
		Delete        []json.RawMessage `json:"delete"`
		DeleteIDs     []int64           `json:"delete_ids"`
		Irrelevant    []json.RawMessage `json:"irrelevant"`
		IrrelevantIDs []int64           `json:"irrelevant_ids"`
		Remove        []json.RawMessage `json:"remove"`
		Items         []struct {
			ID       int64  `json:"id"`
			Decision string `json:"decision"`
			Relevant *bool  `json:"relevant"`
			Reason   string `json:"reason"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(jsonObj), &envelope); err != nil {
		return nil, fmt.Errorf("خطا در پارس JSON پاسخ پالایش: %w", err)
	}

	out := make([]RelevanceDeleteDecision, 0)
	parseRawEntries := func(entries []json.RawMessage) {
		for _, raw := range entries {
			var idOnly int64
			if err := json.Unmarshal(raw, &idOnly); err == nil && idOnly > 0 {
				out = append(out, RelevanceDeleteDecision{ID: idOnly, Reason: "تشخیص نامرتبط توسط هوش مصنوعی"})
				continue
			}
			var obj struct {
				ID     json.RawMessage `json:"id"`
				Reason string          `json:"reason"`
			}
			if err := json.Unmarshal(raw, &obj); err == nil {
				if id := parseFlexibleID(obj.ID); id > 0 {
					reason := strings.TrimSpace(obj.Reason)
					if reason == "" {
						reason = "تشخیص نامرتبط توسط هوش مصنوعی"
					}
					out = append(out, RelevanceDeleteDecision{ID: id, Reason: reason})
				}
			}
		}
	}

	parseRawEntries(envelope.Delete)
	parseRawEntries(envelope.Irrelevant)
	parseRawEntries(envelope.Remove)

	for _, id := range envelope.DeleteIDs {
		if id > 0 {
			out = append(out, RelevanceDeleteDecision{ID: id, Reason: "تشخیص نامرتبط توسط هوش مصنوعی"})
		}
	}
	for _, id := range envelope.IrrelevantIDs {
		if id > 0 {
			out = append(out, RelevanceDeleteDecision{ID: id, Reason: "تشخیص نامرتبط توسط هوش مصنوعی"})
		}
	}
	for _, it := range envelope.Items {
		if it.ID <= 0 {
			continue
		}
		dec := strings.ToLower(strings.TrimSpace(it.Decision))
		isDel := dec == "delete" || dec == "remove" || dec == "irrelevant" || (it.Relevant != nil && !*it.Relevant)
		if isDel {
			reason := strings.TrimSpace(it.Reason)
			if reason == "" {
				reason = "تشخیص نامرتبط توسط هوش مصنوعی"
			}
			out = append(out, RelevanceDeleteDecision{ID: it.ID, Reason: reason})
		}
	}

	return dedupDeleteDecisions(out), nil
}

func stripMarkdownCodeFence(s string) string {
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, "```") {
		if idx := strings.Index(trimmed, "\n"); idx != -1 {
			trimmed = trimmed[idx+1:]
		}
		trimmed = strings.TrimSuffix(strings.TrimSpace(trimmed), "```")
		trimmed = strings.TrimSpace(trimmed)
	}
	return trimmed
}

func tryParseArrayFormat(rawArr string) ([]RelevanceDeleteDecision, bool) {
	var rawList []json.RawMessage
	if err := json.Unmarshal([]byte(rawArr), &rawList); err != nil {
		return nil, false
	}
	out := make([]RelevanceDeleteDecision, 0, len(rawList))
	for _, elem := range rawList {
		var idOnly int64
		if err := json.Unmarshal(elem, &idOnly); err == nil && idOnly > 0 {
			out = append(out, RelevanceDeleteDecision{ID: idOnly, Reason: "تشخیص نامرتبط توسط هوش مصنوعی"})
			continue
		}
		var obj struct {
			ID       json.RawMessage `json:"id"`
			Decision string          `json:"decision"`
			Relevant *bool           `json:"relevant"`
			Reason   string          `json:"reason"`
		}
		if err := json.Unmarshal(elem, &obj); err == nil {
			id := parseFlexibleID(obj.ID)
			if id <= 0 {
				continue
			}
			dec := strings.ToLower(strings.TrimSpace(obj.Decision))
			if dec != "" && dec != "delete" && dec != "remove" && dec != "irrelevant" {
				continue
			}
			if obj.Relevant != nil && *obj.Relevant {
				continue
			}
			reason := strings.TrimSpace(obj.Reason)
			if reason == "" {
				reason = "تشخیص نامرتبط توسط هوش مصنوعی"
			}
			out = append(out, RelevanceDeleteDecision{ID: id, Reason: reason})
		}
	}
	return out, true
}

func parseFlexibleID(raw json.RawMessage) int64 {
	s := strings.Trim(strings.TrimSpace(string(raw)), "\"# ")
	if s == "" {
		return 0
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func dedupDeleteDecisions(in []RelevanceDeleteDecision) []RelevanceDeleteDecision {
	seen := make(map[int64]struct{}, len(in))
	out := make([]RelevanceDeleteDecision, 0, len(in))
	for _, item := range in {
		if item.ID <= 0 {
			continue
		}
		if _, dup := seen[item.ID]; dup {
			continue
		}
		seen[item.ID] = struct{}{}
		out = append(out, item)
	}
	return out
}