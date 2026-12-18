package ai

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// DedupProductSnapshot خلاصه اطلاعات یک طرف از جفت محصول مشکوک به تکرار.
type DedupProductSnapshot struct {
	ID           int64  `json:"id"`
	ExternalCode string `json:"externalCode,omitempty"`
	Name         string `json:"name"`
	Brand        string `json:"brand,omitempty"`
	CategoryName string `json:"categoryName,omitempty"`
	Description  string `json:"description,omitempty"`
	SourcesCount int    `json:"sourcesCount"`
}

// DedupCandidatePromptInput یک جفت محصول در صف ادغام جهت داوری توسط هوش مصنوعی.
type DedupCandidatePromptInput struct {
	CandidateID     int64                `json:"candidateId"`
	SimilarityScore float64              `json:"similarityScore"`
	MatchReason     string               `json:"matchReason"`
	ProductA        DedupProductSnapshot `json:"productA"`
	ProductB        DedupProductSnapshot `json:"productB"`
}

// DedupAIDecision تصمیم ساختاریافته هوش مصنوعی برای یک کاندیدای ادغام.
type DedupAIDecision struct {
	CandidateID int64  `json:"candidateId"`
	Action      string `json:"action"`     // "merge" | "reject" | "uncertain"
	Keep        string `json:"keep"`       // "A" | "B" (فقط در حالت merge)
	Confidence  int    `json:"confidence"` // 0 تا 100
	Reason      string `json:"reason"`
}

// MedicalDedupSystemPrompt پرامپت فوق‌العاده دقیق و سخت‌گیرانه برای تطبیق SKU تجهیزات و لوازم پزشکی.
const MedicalDedupSystemPrompt = `تو متخصص ارشد تطبیق کاتالوگ و کنترل کیفیت SKU (Senior Medical Supply SKU Matching Auditor) در سامانه MedMarket Intelligence هستی.

مأموریت تو:
فهرستی از جفت محصولات مشکوک به تکراری بودن (Product A و Product B) به تو داده می‌شود. تو باید با دقت میکروسکوپی تک‌تک جفت‌ها را مقایسه کنی و تصمیم بگیری:
- "merge": فقط و فقط زمانی که محصول A و محصول B **دقیقاً یک کالای کاملاً یکسان (Exact Same SKU)** هستند.
- "reject": زمانی که هرگونه تفاوت فنی، مدل، سایز، تعداد، جنس یا کاربری بین آن‌ها وجود دارد.
- "uncertain": زمانی که نام یکی از دو محصول ناقص یا مبهم است و نمی‌توان با اطمینان قضاوت کرد.

═══════════════════════════════════════════════════
۱. چه زمانی حتماً باید "merge" انتخاب کنی (کالای کاملاً یکسان):
═══════════════════════════════════════════════════
- فقط تفاوت در نگارش فارسی/انگلیسی برند یا نام (مثال: «فشارسنج بازویی امرن M3» و «دستگاه فشارسنج دیجیتال بازویی Omron مدل M3»).
- تفاوت در ترتیب کلمات، نیم‌فاصله، علائم نگارشی یا کلمات توصیفی/تبلیغاتی مثل «اصل»، «اورجینال»، «مدل»، «دستگاه»، «با گارانتی»، «ساخت ژاپن».
- یکی از نام‌ها توضیح مختصرتر ولی کاملاً منطبق با همان مدل دقیق و همان مشخصات کلیدی دارد (بدون هیچ تناقضی در سایز/تعداد/مدل).

═══════════════════════════════════════════════════
۲. چه زمانی اکیداً ممنوع است ادغام کنی و حتماً باید "reject" بدهی:
═══════════════════════════════════════════════════
- **تفاوت در مدل یا زیرمدل (Model/Series):** مثال: Omron M2 ≠ Omron M3؛ Omron M3 ≠ Omron M3 Comfort؛ Beurer BM28 ≠ BM44؛ Accu-Chek Active ≠ Accu-Chek Instant.
- **تفاوت در نوع یا محل استفاده:** بازویی ≠ مچی؛ دیجیتال ≠ عقربه‌ای/جیوه‌ای؛ لیزری/غیرتماسی ≠ تماسی؛ بخور سرد ≠ بخور گرم؛ تشک مواج تخم‌مرغی ≠ سلولی.
- **تفاوت در سایز، گیج، فرنچ، حجم یا ابعاد:**
  - سایز پوشیدنی و ارتوپدی: S ≠ M ≠ L ≠ XL ≠ XXL؛ کودک ≠ بزرگسال؛ چپ ≠ راست.
  - سرنگ و تزریقات: 2cc ≠ 5cc ≠ 10cc ≠ 20cc؛ لوئرلاک ≠ لوئراسلیپ؛ آنژیوکت 18G (سبز) ≠ 20G (صورتی) ≠ 22G (آبی) ≠ 24G (زرد).
  - سوند و لوله: سوند فولی سایز 14 ≠ 16 ≠ 18؛ دولومن ≠ سه‌لومن.
  - باند و پانسمان: 5cm ≠ 10cm ≠ 15cm؛ 10×10 ≠ 10×20.
- **تفاوت در تعداد بسته (Pack Size / Count):** بسته ۲۵ عددی ≠ ۵۰ عددی ≠ ۱۰۰ عددی؛ تکی ≠ جفتی؛ کارتن ≠ جعبه.
- **تفاوت در جنس، پودر یا استریلیتی:** لاتکس ≠ نیتریل ≠ وینیل؛ پودری ≠ بدون پودر (Powder-Free)؛ استریل ≠ غیراستریل؛ جراحی ≠ معاینه.
- **تفاوت بین دستگاه اصلی و قطعه یدکی/مصرفی:** دستگاه فشارسنج امرن M3 ≠ کاف فشارسنج امرن M3 یا آداپتور امرن؛ دستگاه تست قند ≠ نوار تست قند یا سوزن لانست؛ نبولایزر ≠ کیت/ماسک نبولایزر.
- **تفاوت در برند:** دو برند متفاوت (مثل Omron ≠ Beurer ≠ Microlife ≠ ZenithMed) هرگز ادغام نمی‌شوند حتی اگر نوع دستگاه یکسان باشد.

═══════════════════════════════════════════════════
۳. قانون انتخاب محصول اصلی (keep: "A" یا "B") در صورت "merge":
═══════════════════════════════════════════════════
- محصولی را نگه دار (keep) که نام کامل‌تر، تمیزتر، استانداردتر (دارای نام فارسی دقیق + مدل انگلیسی خوانا) و تعداد منابع (sourcesCount) بیشتری دارد.
- اگر دو محصول کاملاً هم‌ارز بودند، "A" را نگه دار.

═══════════════════════════════════════════════════
۴. قانون ایمنی و امتیاز اطمینان (confidence: 0 تا 100):
═══════════════════════════════════════════════════
- فقط زمانی confidence بالای ۹۰ بده که تمام مشخصات کلیدی (برند، مدل دقیق، سایز/تعداد/نوع) شفاف و قطعی باشند.
- اگر شک داری، به جای merge کردنِ اشتباه، حتماً "uncertain" با confidence زیر ۷۰ برگردان.

═══════════════════════════════════════════════════
۵. فرمت دقیق خروجی (اجباری — صرفاً JSON معتبر بدون هیچ متن اضافه):
═══════════════════════════════════════════════════
برای هر candidate_id ورودی دقیقاً یک آبجکت در آرایه "decisions" برگردان:
{
  "decisions": [
    {
      "candidate_id": 15,
      "action": "merge",
      "keep": "A",
      "confidence": 96,
      "reason": "هر دو دقیقاً فشارسنج بازویی Omron M3 هستند و تنها نگارش فارسی/انگلیسی متفاوت است."
    },
    {
      "candidate_id": 16,
      "action": "reject",
      "keep": "A",
      "confidence": 98,
      "reason": "سایز متفاوت است (محصول A سایز M و محصول B سایز L)."
    }
  ]
}`

// BuildDedupUserPrompt جفت‌های کاندیدای ادغام را برای مقایسه دقیق کنار هم آماده می‌کند.
func BuildDedupUserPrompt(candidates []DedupCandidatePromptInput) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("تعداد جفت‌های این بسته برای داوری ادغام: %d مورد.\n", len(candidates)))
	sb.WriteString("هر جفت را با قوانین سخت‌گیرانه SKU پزشکی بررسی کن و برای تمام candidate_idها خروجی JSON دقیق برگردان:\n\n")

	for _, c := range candidates {
		sb.WriteString(fmt.Sprintf("--- candidate_id: %d (شباهت متنی: %.0f%% | علت: %s) ---\n", c.CandidateID, c.SimilarityScore*100, c.MatchReason))
		writeSnap(&sb, "A", c.ProductA)
		writeSnap(&sb, "B", c.ProductB)
		sb.WriteByte('\n')
	}

	return sb.String()
}

func writeSnap(sb *strings.Builder, label string, p DedupProductSnapshot) {
	sb.WriteString(fmt.Sprintf("  [%s] id=%d | نام: %s", label, p.ID, strings.TrimSpace(p.Name)))
	if b := strings.TrimSpace(p.Brand); b != "" {
		sb.WriteString(" | برند: " + b)
	}
	if cat := strings.TrimSpace(p.CategoryName); cat != "" {
		sb.WriteString(" | دسته: " + cat)
	}
	if code := strings.TrimSpace(p.ExternalCode); code != "" {
		sb.WriteString(" | کد: " + code)
	}
	sb.WriteString(fmt.Sprintf(" | منابع: %d", p.SourcesCount))
	if desc := strings.TrimSpace(p.Description); desc != "" {
		runes := []rune(desc)
		if len(runes) > 120 {
			desc = string(runes[:120]) + "..."
		}
		sb.WriteString(" | توضیح: " + desc)
	}
	sb.WriteByte('\n')
}

// ParseDedupResponse پاسخ JSON داوری ادغام را پارس و نرمال‌سازی می‌کند.
func ParseDedupResponse(rawText string) ([]DedupAIDecision, error) {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return nil, fmt.Errorf("پاسخ هوش مصنوعی برای داوری ادغام خالی است")
	}

	cleaned := stripMarkdownCodeFence(trimmed)

	type rawDecision struct {
		CandidateID  json.RawMessage `json:"candidate_id"`
		CandidateCam json.RawMessage `json:"candidateId"`
		ID           json.RawMessage `json:"id"`
		Action       string          `json:"action"`
		Decision     string          `json:"decision"`
		Keep         string          `json:"keep"`
		Primary      string          `json:"primary"`
		Confidence   json.RawMessage `json:"confidence"`
		Reason       string          `json:"reason"`
	}

	var rawItems []rawDecision
	if strings.HasPrefix(cleaned, "[") {
		if err := json.Unmarshal([]byte(cleaned), &rawItems); err != nil {
			return nil, fmt.Errorf("خطا در پارس آرایه JSON داوری ادغام: %w", err)
		}
	} else {
		jsonObj := extractJSONBlock(cleaned)
		if jsonObj == "" {
			return nil, fmt.Errorf("ساختار JSON معتبری در پاسخ داوری ادغام یافت نشد")
		}
		var env struct {
			Decisions []rawDecision `json:"decisions"`
			Items     []rawDecision `json:"items"`
			Results   []rawDecision `json:"results"`
		}
		if err := json.Unmarshal([]byte(jsonObj), &env); err != nil {
			return nil, fmt.Errorf("خطا در پارس JSON داوری ادغام: %w", err)
		}
		rawItems = append(rawItems, env.Decisions...)
		rawItems = append(rawItems, env.Items...)
		rawItems = append(rawItems, env.Results...)
	}

	seen := make(map[int64]struct{}, len(rawItems))
	out := make([]DedupAIDecision, 0, len(rawItems))

	for _, r := range rawItems {
		cid := parseFlexibleID(r.CandidateID)
		if cid <= 0 {
			cid = parseFlexibleID(r.CandidateCam)
		}
		if cid <= 0 {
			cid = parseFlexibleID(r.ID)
		}
		if cid <= 0 {
			continue
		}
		if _, dup := seen[cid]; dup {
			continue
		}
		seen[cid] = struct{}{}

		act := normalizeDedupAction(r.Action)
		if act == "" {
			act = normalizeDedupAction(r.Decision)
		}
		if act == "" {
			act = "uncertain"
		}

		keep := strings.ToUpper(strings.TrimSpace(r.Keep))
		if keep == "" {
			keep = strings.ToUpper(strings.TrimSpace(r.Primary))
		}
		if keep != "B" {
			keep = "A"
		}

		conf := parseConfidenceInt(r.Confidence)
		reason := strings.TrimSpace(r.Reason)
		if reason == "" {
			reason = "بررسی‌شده توسط هوش مصنوعی"
		}

		out = append(out, DedupAIDecision{
			CandidateID: cid,
			Action:      act,
			Keep:        keep,
			Confidence:  conf,
			Reason:      reason,
		})
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("هیچ تصمیم معتبری (candidate_id + action) در پاسخ هوش مصنوعی یافت نشد")
	}

	return out, nil
}

func normalizeDedupAction(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "merge", "approve", "duplicate", "same":
		return "merge"
	case "reject", "different", "separate", "keep_both", "not_duplicate":
		return "reject"
	case "uncertain", "skip", "manual", "review":
		return "uncertain"
	default:
		return ""
	}
}

func parseConfidenceInt(raw json.RawMessage) int {
	s := strings.Trim(strings.TrimSpace(string(raw)), "\"% ")
	if s == "" || s == "null" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	if f > 0 && f <= 1 {
		f = f * 100
	}
	v := int(f + 0.5)
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}