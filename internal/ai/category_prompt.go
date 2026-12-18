package ai

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// CategoryProductInput نمای سبک هر محصول برای ارسال به پرامپت دسته‌بندی و برندگذاری هوشمند.
type CategoryProductInput struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Brand           string `json:"brand,omitempty"`
	CurrentCategory string `json:"currentCategory,omitempty"`
}

// CategorizationAssignment انتساب یک محصول به دسته‌بندی اصلی، دسته‌های فرعی، برند و درصد اطمینان.
type CategorizationAssignment struct {
	ProductID           int64    `json:"productId"`
	CategoryName        string   `json:"categoryName"`
	SecondaryCategories []string `json:"secondaryCategories,omitempty"`
	BrandName           string   `json:"brandName,omitempty"`
	CategoryConfidence  *float64 `json:"categoryConfidence,omitempty"`
	BrandConfidence     *float64 `json:"brandConfidence,omitempty"`
	Reason              string   `json:"reason,omitempty"`
}

// ParsedCategorizationResponse خروجی پارس‌شده و استاندارد پاسخ هوش مصنوعی برای دسته‌بندی و تشخیص برند.
type ParsedCategorizationResponse struct {
	NewCategories []string                   `json:"newCategories"`
	NewBrands     []string                   `json:"newBrands"`
	Assignments   []CategorizationAssignment `json:"assignments"`
}

// MedicalCategorizationSystemPrompt پرامپت تخصصی معماری دسته‌بندی (Taxonomy) و تشخیص برند برای فروشگاه تجهیزات پزشکی ایران.
const MedicalCategorizationSystemPrompt = `تو معمار ارشد دسته‌بندی و برندگذاری فروشگاه‌های اینترنتی (Senior E-Commerce Taxonomy & Brand Architect) برای یک «فروشگاه تخصصی تجهیزات و لوازم پزشکی ایران» هستی.

مأموریت تو:
لیست محصولات فروشگاه به همراه «فهرست دسته‌بندی‌های تأییدشده سایت» و «فهرست برندهای تأییدشده سایت» به تو داده می‌شود. تو باید برای هر محصول:
1) مناسب‌ترین «دسته‌بندی اصلی» (و در صورت نیاز حداکثر ۲ «دسته‌بندی فرعی») را انتخاب کنی.
2) نام «برند» واقعی محصول را از نام یا مشخصات آن تشخیص دهی (یا اگر برند مشخص نیست، خالی بگذاری).
3) درصد اطمینان صادقانه از ۰ تا ۱۰۰ برای دسته‌بندی (category_confidence) و برند (brand_confidence) ثبت کنی و هرجا اطمینان زیر ۹۰ است یا ابهام وجود دارد، دلیل کوتاه و شفاف (reason) بنویسی.

═══════════════════════════════════════════════════
۱. قانون طلایی عدم ایجاد دسته یا برند تکراری (بسیار مهم):
═══════════════════════════════════════════════════
- **اولویت اول و قطعی برای دسته‌بندی:** ابتدا «فهرست دسته‌بندی‌های تأییدشده سایت» را بررسی کن. اگر یکی از دسته‌های موجود مناسب است، **عیناً همان نام را بدون تغییر حتی یک حرف** استفاده کن. هرگز مترادف نساز.
- **اولویت اول و قطعی برای برند:** ابتدا «فهرست برندهای تأییدشده سایت» را بررسی کن. اگر برند محصول در این فهرست هست، عیناً همان نام استاندارد را بنویس. اگر برند معتبر جدیدی تشخیص دادی، نام استاندارد آن را در آرایه new_brands نیز بیاور. اگر محصول برند مشخصی ندارد، brand را "" بگذار و هرگز حدس بی‌اساس نزن.
- **چنددسته‌ای واقعی:** فقط وقتی محصول واقعاً به بیش از یک دسته تعلق دارد (مثلاً دستگاه بخور و رطوبت‌ساز کودک یا تجهیزات تنفسی خانگی)، دسته فرعی در secondary_categories بگذار؛ در غیر این صورت آرایه خالی [] بگذار.

═══════════════════════════════════════════════════
۲. استانداردهای دسته‌بندی تروتمیز فروشگاهی:
═══════════════════════════════════════════════════
- نام‌های کوتاه، رسمی و مشتری‌پسند فارسی (۲ تا ۴ کلمه).
- بدون نام برند، مدل، سایز یا کلمات کلی مثل «سایر» و «متفرقه».
- لوازم جانبی (مثل کاف فشارسنج یا نوار قند خون) در دسته دستگاه اصلی قرار بگیرند.
- پوشش ۱۰۰٪ شناسه‌های ورودی.

═══════════════════════════════════════════════════
۳. فرمت دقیق و فشرده خروجی (اجباری — صرفاً JSON معتبر بدون متن اضافه):
═══════════════════════════════════════════════════
نکته بهینه‌سازی: برای جلوگیری از طولانی شدن خروجی، هر آیتم را در یک خط بنویس؛ اگر secondary_categories خالی است یا reason لازم نیست (اطمینان ≥ ۹۰)، از نوشتن فیلدهای خالی خودداری کن.
{
  "new_categories": ["فقط نام دسته‌های کاملاً جدیدی که در فهرست فعلی نبودند"],
  "new_brands": ["فقط نام برندهای کاملاً جدیدی که در فهرست فعلی نبودند"],
  "items": [
    {"id": 101, "primary_category": "نام دقیق دسته اصلی", "brand": "Omron", "category_confidence": 96, "brand_confidence": 98},
    {"id": 102, "primary_category": "نام دقیق دسته اصلی", "secondary_categories": ["دسته فرعی"], "brand": "", "category_confidence": 74, "brand_confidence": 0, "reason": "عنوان مبهم"}
  ]
}`

// BuildCategorizationUserPrompt لیست دسته‌بندی‌های فعلی دیتابیس و محصولات این بسته را ترکیب می‌کند.
func BuildCategorizationUserPrompt(existingCategories []string, items []CategoryProductInput) string {
	return BuildCategorizationUserPromptWithBrands(existingCategories, nil, items)
}

// BuildCategorizationUserPromptWithBrands دسته‌بندی‌های تأییدشده، برندهای تأییدشده و محصولات بسته را ترکیب می‌کند.
func BuildCategorizationUserPromptWithBrands(
	existingCategories []string,
	existingBrands []string,
	items []CategoryProductInput,
) string {
	var sb strings.Builder

	cleanExisting := cleanUniqueCategoryNames(existingCategories)
	sb.WriteString("═══════════════════════════════════════════════════\n")
	sb.WriteString(fmt.Sprintf("فهرست دسته‌بندی‌های فعلی سایت (%d دسته — در اولویت قطعی استفاده مجدد):\n", len(cleanExisting)))
	sb.WriteString("═══════════════════════════════════════════════════\n")
	if len(cleanExisting) == 0 {
		sb.WriteString("(هنوز دسته‌بندی تأییدشده‌ای ثبت نشده است؛ یک ساختار پایه استاندارد، تروتمیز و منسجم پیشنهاد بده.)\n")
	} else {
		for i, cat := range cleanExisting {
			sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, cat))
		}
	}

	cleanBrands := cleanUniqueCategoryNames(existingBrands)
	sb.WriteString("\n═══════════════════════════════════════════════════\n")
	sb.WriteString(fmt.Sprintf("فهرست برندهای تأییدشده سایت (%d برند — در اولویت تطبیق):\n", len(cleanBrands)))
	sb.WriteString("═══════════════════════════════════════════════════\n")
	if len(cleanBrands) == 0 {
		sb.WriteString("(هنوز برندی در سیستم تأیید نشده است؛ برندهای معتبر تشخیص‌داده‌شده را در new_brands نیز اعلام کن.)\n")
	} else {
		sb.WriteString(strings.Join(cleanBrands, " | "))
		sb.WriteByte('\n')
	}

	sb.WriteString("\n═══════════════════════════════════════════════════\n")
	sb.WriteString(fmt.Sprintf("لیست محصولات این بسته برای دسته‌بندی و تشخیص برند (%d محصول):\n", len(items)))
	sb.WriteString("═══════════════════════════════════════════════════\n")
	for _, it := range items {
		sb.WriteString(strconv.FormatInt(it.ID, 10))
		sb.WriteString(" | ")
		sb.WriteString(strings.TrimSpace(it.Name))
		if b := strings.TrimSpace(it.Brand); b != "" {
			sb.WriteString(" | برند فعلی: ")
			sb.WriteString(b)
		}
		if c := strings.TrimSpace(it.CurrentCategory); c != "" {
			sb.WriteString(" | دسته فعلی: ")
			sb.WriteString(c)
		}
		sb.WriteByte('\n')
	}

	sb.WriteString("\nلطفاً تمام شناسه‌های بالا را دقیقاً در قالب JSON استاندارد (کلیدهای new_categories، new_brands و items) برگردان.")
	return sb.String()
}

// BuildManualCategorizationPromptPacket بسته کامل (پرامپت سیستم + دسته‌بندی‌های فعلی + لیست محصولات) می‌سازد.
func BuildManualCategorizationPromptPacket(
	batchNum int,
	totalBatches int,
	existingCategories []string,
	items []CategoryProductInput,
) string {
	return BuildManualCategorizationPromptPacketWithBrands(batchNum, totalBatches, existingCategories, nil, items)
}

// BuildManualCategorizationPromptPacketWithBrands بسته کامل پرامپت دستی همراه با دسته‌ها و برندهای تأییدشده می‌سازد.
func BuildManualCategorizationPromptPacketWithBrands(
	batchNum int,
	totalBatches int,
	existingCategories []string,
	existingBrands []string,
	items []CategoryProductInput,
) string {
	var sb strings.Builder
	sb.WriteString(MedicalCategorizationSystemPrompt)
	sb.WriteString(fmt.Sprintf("\n\n[بسته شماره %d از %d]\n\n", batchNum, totalBatches))
	sb.WriteString(BuildCategorizationUserPromptWithBrands(existingCategories, existingBrands, items))
	return sb.String()
}

// ParseCategorizationResponse پاسخ JSON دسته‌بندی و برندگذاری را در تمامی قالب‌های جدید و قدیمی پارس می‌کند.
func ParseCategorizationResponse(rawText string) (ParsedCategorizationResponse, error) {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return ParsedCategorizationResponse{}, fmt.Errorf("متن پاسخ هوش مصنوعی خالی است")
	}

	cleaned := stripMarkdownCodeFence(trimmed)

	// حالت ۱: آرایه مستقیم [{"id": 101, "primary_category": "...", "brand": "..."}, ...]
	if strings.HasPrefix(cleaned, "[") {
		items, err := parseCategorizationArray(cleaned)
		if err == nil && len(items) > 0 {
			return finalizeParsedCategorization(nil, nil, items), nil
		}
	}

	jsonObj := extractJSONBlock(cleaned)
	if jsonObj == "" {
		// بازیابی هوشمند آیتم‌های کامل در صورتی که پاسخ طولانی در انتهای JSON بریده شده باشد
		if salvaged := salvageTruncatedCategorizationItems(cleaned); len(salvaged) > 0 {
			return finalizeParsedCategorization(nil, nil, salvaged), nil
		}
		return ParsedCategorizationResponse{}, fmt.Errorf("ساختار JSON معتبری در پاسخ دسته‌بندی یافت نشد")
	}

	var envelope struct {
		NewCategories []string        `json:"new_categories"`
		NewCatsCamel  []string        `json:"newCategories"`
		NewBrands     []string        `json:"new_brands"`
		NewBrandsCml  []string        `json:"newBrands"`
		Assignments   json.RawMessage `json:"assignments"`
		Categories    json.RawMessage `json:"categories"`
		Items         json.RawMessage `json:"items"`
		Products      json.RawMessage `json:"products"`
	}
	if err := json.Unmarshal([]byte(jsonObj), &envelope); err != nil {
		if salvaged := salvageTruncatedCategorizationItems(cleaned); len(salvaged) > 0 {
			return finalizeParsedCategorization(nil, nil, salvaged), nil
		}
		return ParsedCategorizationResponse{}, fmt.Errorf("خطا در پارس JSON پاسخ دسته‌بندی: %w", err)
	}

	declaredNewCats := append(envelope.NewCategories, envelope.NewCatsCamel...)
	declaredNewBrands := append(envelope.NewBrands, envelope.NewBrandsCml...)
	assignments := make([]CategorizationAssignment, 0)

	tryExtractFromRaw := func(raw json.RawMessage) {
		s := strings.TrimSpace(string(raw))
		if s == "" || s == "null" {
			return
		}
		if strings.HasPrefix(s, "{") {
			if list, err := parseGroupedAssignmentsMap(s); err == nil {
				assignments = append(assignments, list...)
			}
			return
		}
		if strings.HasPrefix(s, "[") {
			if list, err := parseCategorizationArray(s); err == nil {
				assignments = append(assignments, list...)
			}
		}
	}

	tryExtractFromRaw(envelope.Items)
	tryExtractFromRaw(envelope.Assignments)
	tryExtractFromRaw(envelope.Categories)
	tryExtractFromRaw(envelope.Products)

	// حالت fallback: اگر کل آبجکت ریشه مستقیماً نقشه {"نام دسته": [1,2,3]} بود
	if len(assignments) == 0 {
		if list, err := parseGroupedAssignmentsMap(jsonObj); err == nil && len(list) > 0 {
			assignments = append(assignments, list...)
		}
	}

	if len(assignments) == 0 {
		if salvaged := salvageTruncatedCategorizationItems(cleaned); len(salvaged) > 0 {
			return finalizeParsedCategorization(declaredNewCats, declaredNewBrands, salvaged), nil
		}
		return ParsedCategorizationResponse{}, fmt.Errorf("هیچ انتساب دسته‌بندی معتبری (شناسه محصول + نام دسته) در پاسخ یافت نشد")
	}

	return finalizeParsedCategorization(declaredNewCats, declaredNewBrands, assignments), nil
}

// salvageTruncatedCategorizationItems در صورت بریده شدن انتهای پاسخ JSON، تمام آبجکت‌های {...} کاملی که دارای id و دسته هستند را استخراج می‌کند.
func salvageTruncatedCategorizationItems(raw string) []CategorizationAssignment {
	startIdx := strings.Index(raw, "[")
	if itemsKey := strings.Index(raw, `"items"`); itemsKey >= 0 {
		if arrAfter := strings.Index(raw[itemsKey:], "["); arrAfter >= 0 {
			startIdx = itemsKey + arrAfter
		}
	}
	if startIdx < 0 {
		return nil
	}

	sub := raw[startIdx:]
	objs := make([]string, 0, 32)
	inString := false
	escaped := false
	depth := 0
	objStart := -1

	for i := 0; i < len(sub); i++ {
		ch := sub[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inString {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if ch == '{' {
			if depth == 0 {
				objStart = i
			}
			depth++
		} else if ch == '}' {
			if depth > 0 {
				depth--
				if depth == 0 && objStart >= 0 {
					objs = append(objs, sub[objStart:i+1])
					objStart = -1
				}
			}
		}
	}

	if len(objs) == 0 {
		return nil
	}
	rebuilt := "[" + strings.Join(objs, ",") + "]"
	list, err := parseCategorizationArray(rebuilt)
	if err != nil {
		return nil
	}
	return list
}

func parseGroupedAssignmentsMap(rawMapJSON string) ([]CategorizationAssignment, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rawMapJSON), &rawMap); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(rawMap))
	for k := range rawMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]CategorizationAssignment, 0)
	for _, catName := range keys {
		lowerKey := strings.ToLower(strings.TrimSpace(catName))
		if lowerKey == "new_categories" || lowerKey == "newcategories" ||
			lowerKey == "new_brands" || lowerKey == "newbrands" ||
			lowerKey == "notes" || lowerKey == "summary" {
			continue
		}
		cleanCat := normalizeCategoryLabel(catName)
		if cleanCat == "" {
			continue
		}

		var rawIDs []json.RawMessage
		if err := json.Unmarshal(rawMap[catName], &rawIDs); err != nil {
			continue
		}
		for _, idRaw := range rawIDs {
			if id := parseFlexibleID(idRaw); id > 0 {
				out = append(out, CategorizationAssignment{
					ProductID:    id,
					CategoryName: cleanCat,
				})
			}
		}
	}

	return out, nil
}

func parseCategorizationArray(rawArrJSON string) ([]CategorizationAssignment, error) {
	var entries []struct {
		ID                   json.RawMessage `json:"id"`
		ProductID            json.RawMessage `json:"productId"`
		ProductIDSnk         json.RawMessage `json:"product_id"`
		PrimaryCategory      string          `json:"primary_category"`
		PrimaryCategoryCml   string          `json:"primaryCategory"`
		Category             string          `json:"category"`
		CategoryName         string          `json:"categoryName"`
		CategorySnk          string          `json:"category_name"`
		SecondaryCategories  []string        `json:"secondary_categories"`
		SecondaryCatsCamel   []string        `json:"secondaryCategories"`
		Categories           []string        `json:"categories"`
		Brand                string          `json:"brand"`
		BrandName            string          `json:"brand_name"`
		BrandNameCamel       string          `json:"brandName"`
		CategoryConfidence   *float64        `json:"category_confidence"`
		CategoryConfCamel    *float64        `json:"categoryConfidence"`
		BrandConfidence      *float64        `json:"brand_confidence"`
		BrandConfCamel       *float64        `json:"brandConfidence"`
		Confidence           *float64        `json:"confidence"`
		Reason               string          `json:"reason"`
		Note                 string          `json:"note"`
	}
	if err := json.Unmarshal([]byte(rawArrJSON), &entries); err != nil {
		return nil, err
	}

	out := make([]CategorizationAssignment, 0, len(entries))
	for _, e := range entries {
		id := parseFlexibleID(e.ID)
		if id <= 0 {
			id = parseFlexibleID(e.ProductID)
		}
		if id <= 0 {
			id = parseFlexibleID(e.ProductIDSnk)
		}
		if id <= 0 {
			continue
		}

		primary := firstNonEmptyLabel(
			e.PrimaryCategory,
			e.PrimaryCategoryCml,
			e.Category,
			e.CategoryName,
			e.CategorySnk,
		)
		secondary := make([]string, 0)
		secondary = append(secondary, e.SecondaryCategories...)
		secondary = append(secondary, e.SecondaryCatsCamel...)
		if len(e.Categories) > 0 {
			if primary == "" {
				primary = normalizeCategoryLabel(e.Categories[0])
				secondary = append(secondary, e.Categories[1:]...)
			} else {
				secondary = append(secondary, e.Categories...)
			}
		}

		brand := firstNonEmptyLabel(e.Brand, e.BrandName, e.BrandNameCamel)
		if primary == "" && brand == "" {
			continue
		}

		// حذف تکراری و حذف دسته اصلی از لیست دسته‌های فرعی
		cleanSec := make([]string, 0, len(secondary))
		seenSec := map[string]struct{}{strings.ToLower(primary): {}}
		for _, s := range secondary {
			cs := normalizeCategoryLabel(s)
			if cs == "" {
				continue
			}
			lk := strings.ToLower(cs)
			if _, exists := seenSec[lk]; exists {
				continue
			}
			seenSec[lk] = struct{}{}
			cleanSec = append(cleanSec, cs)
		}

		catConf := normalizeConfidencePtr(firstNonNilFloat(e.CategoryConfidence, e.CategoryConfCamel, e.Confidence))
		brandConf := normalizeConfidencePtr(firstNonNilFloat(e.BrandConfidence, e.BrandConfCamel))
		reason := firstNonEmptyLabel(e.Reason, e.Note)

		out = append(out, CategorizationAssignment{
			ProductID:           id,
			CategoryName:        primary,
			SecondaryCategories: cleanSec,
			BrandName:           brand,
			CategoryConfidence:  catConf,
			BrandConfidence:     brandConf,
			Reason:              reason,
		})
	}
	return out, nil
}

func firstNonEmptyLabel(values ...string) string {
	for _, v := range values {
		if c := normalizeCategoryLabel(v); c != "" {
			return c
		}
	}
	return ""
}

func firstNonNilFloat(values ...*float64) *float64 {
	for _, v := range values {
		if v != nil {
			val := *v
			return &val
		}
	}
	return nil
}

func normalizeConfidencePtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	val := *v
	if val > 0 && val <= 1 {
		val = val * 100
	}
	if val < 0 {
		val = 0
	}
	if val > 100 {
		val = 100
	}
	return &val
}

func finalizeParsedCategorization(
	declaredNewCats []string,
	declaredNewBrands []string,
	rawAssignments []CategorizationAssignment,
) ParsedCategorizationResponse {
	seenProd := make(map[int64]struct{}, len(rawAssignments))
	cleanAssignments := make([]CategorizationAssignment, 0, len(rawAssignments))
	for _, a := range rawAssignments {
		if a.ProductID <= 0 {
			continue
		}
		cat := normalizeCategoryLabel(a.CategoryName)
		brand := normalizeCategoryLabel(a.BrandName)
		if cat == "" && brand == "" {
			continue
		}
		if _, dup := seenProd[a.ProductID]; dup {
			continue
		}
		seenProd[a.ProductID] = struct{}{}
		a.CategoryName = cat
		a.BrandName = brand
		a.SecondaryCategories = cleanUniqueCategoryNames(a.SecondaryCategories)
		cleanAssignments = append(cleanAssignments, a)
	}

	sort.Slice(cleanAssignments, func(i, j int) bool {
		return cleanAssignments[i].ProductID < cleanAssignments[j].ProductID
	})

	return ParsedCategorizationResponse{
		NewCategories: cleanUniqueCategoryNames(declaredNewCats),
		NewBrands:     cleanUniqueCategoryNames(declaredNewBrands),
		Assignments:   cleanAssignments,
	}
}

func normalizeCategoryLabel(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func cleanUniqueCategoryNames(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, c := range in {
		clean := normalizeCategoryLabel(c)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out
}
