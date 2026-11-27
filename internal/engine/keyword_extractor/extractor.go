package keyword_extractor

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"medmarket-intelligence/internal/domain/analytics"
	"medmarket-intelligence/internal/utils/textutil"
)

type medicalConceptRule struct {
	triggers     []string
	coreFA       string
	alternatives []string
	synonyms     []string
	english      []string
	related      []string
	useCases     []string
	typos        []string
}

type brandRule struct {
	canonicalEN string
	canonicalFA string
	aliases     []string
}

var medicalConceptDictionary = []medicalConceptRule{
	{
		triggers:     []string{"فشارسنج", "فشار سنج", "فشار خون", "فشارخون"},
		coreFA:       "فشارسنج",
		alternatives: []string{"دستگاه فشارسنج", "فشارسنج دیجیتال"},
		synonyms:     []string{"دستگاه اندازه گیری فشار خون", "دستگاه فشار خون"},
		english:      []string{"blood pressure monitor", "digital sphygmomanometer"},
		related:      []string{"کاف فشارسنج", "آداپتور فشارسنج"},
		useCases:     []string{"کنترل فشار خون در منزل", "اندازه گیری فشار خون خانگی"},
		typos:        []string{"فشار سنج", "دستگاه فشارخون"},
	},
	{
		triggers:     []string{"اکسیمتر", "اکسی متر", "پالس اکسیمتر", "پالس اکسی متر"},
		coreFA:       "پالس اکسیمتر",
		alternatives: []string{"پالس اکسیمتر انگشتی", "اکسیمتر انگشتی"},
		synonyms:     []string{"دستگاه سنجش اکسیژن خون", "دستگاه تست اکسیژن خون"},
		english:      []string{"pulse oximeter", "fingertip pulse oximeter"},
		related:      []string{"سنسور پالس اکسیمتر", "اکسیژن سنج خون"},
		useCases:     []string{"اندازه گیری اکسیژن خون در منزل", "پایش ضربان قلب و اکسیژن خون"},
		typos:        []string{"پالس اکسی متر", "اکسی متر انگشتی", "پالس اکسیمیتر"},
	},
	{
		triggers:     []string{"تب سنج", "تبسنج", "دماسنج", "ترمومتر"},
		coreFA:       "تب سنج",
		alternatives: []string{"تب سنج دیجیتال", "تب سنج لیزری غیرتماسی"},
		synonyms:     []string{"دماسنج طبی", "ترمومتر پزشکی"},
		english:      []string{"medical thermometer", "infrared thermometer"},
		related:      []string{"تب سنج نوزاد", "تب سنج پیشانی"},
		useCases:     []string{"اندازه گیری دمای بدن", "تشخیص تب کودک در منزل"},
		typos:        []string{"تبسنج", "ترمومیتر", "تب سنج لیزری"},
	},
	{
		triggers:     []string{"قند خون", "قندخون", "گلوکومتر", "تست قند"},
		coreFA:       "دستگاه تست قند خون",
		alternatives: []string{"دستگاه قند خون", "گلوکومتر دیجیتال"},
		synonyms:     []string{"دستگاه اندازه گیری قند خون", "قند سنج خانگی"},
		english:      []string{"glucometer", "blood glucose meter"},
		related:      []string{"نوار تست قند خون", "سوزن لانست قند خون"},
		useCases:     []string{"کنترل دیابت در منزل", "تست روزانه قند خون"},
		typos:        []string{"گلوکومیتر", "دستگاه قندخون"},
	},
	{
		triggers:     []string{"اکسیژن ساز", "اکسیژنساز"},
		coreFA:       "اکسیژن ساز",
		alternatives: []string{"دستگاه اکسیژن ساز خانگی", "اکسیژن ساز ۵ لیتری"},
		synonyms:     []string{"تولیدکننده اکسیژن پزشکی", "کنسنتراتور اکسیژن"},
		english:      []string{"oxygen concentrator", "home oxygen concentrator"},
		related:      []string{"لیوان مرطوب کننده اکسیژن ساز", "نازال اکسیژن", "فیلتر اکسیژن ساز"},
		useCases:     []string{"اکسیژن تراپی بیماران ریوی در منزل", "تامین اکسیژن بیمار"},
		typos:        []string{"اکسیژنساز", "دستگاه اکسیژن ساز"},
	},
	{
		triggers:     []string{"نبولایزر", "نبیولایزر"},
		coreFA:       "نبولایزر",
		alternatives: []string{"دستگاه نبولایزر خانگی", "نبولایزر کمپرسوری"},
		synonyms:     []string{"دستگاه بخور دارویی", "دستگاه استنشاق دارو"},
		english:      []string{"nebulizer", "compressor nebulizer"},
		related:      []string{"ماسک نبولایزر", "کیت نبولایزر کودک و بزرگسال"},
		useCases:     []string{"درمان آسم و تنگی نفس در منزل", "دارورسانی تنفسی"},
		typos:        []string{"نبیولایزر", "نبولایزر تنفسی"},
	},
	{
		triggers:     []string{"بخور سرد", "بخور گرم", "رطوبت ساز", "دستگاه بخور"},
		coreFA:       "دستگاه بخور",
		alternatives: []string{"دستگاه بخور سرد اولتراسونیک", "بخور سرد خانگی"},
		synonyms:     []string{"رطوبت ساز هوا", "رطوبت ساز اولتراسونیک"},
		english:      []string{"ultrasonic humidifier", "cool mist humidifier"},
		related:      []string{"فیلتر دستگاه بخور", "بخور سرد کودک"},
		useCases:     []string{"تامین رطوبت اتاق خواب و کودک", "کاهش خشکی مجاری تنفسی"},
		typos:        []string{"بخورسرد", "رطوبت ساز التراسونیک"},
	},
	{
		triggers:     []string{"تشک مواج", "تشکمواج"},
		coreFA:       "تشک مواج",
		alternatives: []string{"تشک مواج سلولی", "تشک مواج تخم مرغی"},
		synonyms:     []string{"تشک ضد زخم بستر", "تشک بادی بیمار"},
		english:      []string{"anti decubitus air mattress", "medical air mattress"},
		related:      []string{"پمپ تشک مواج", "تشک برقی زخم بستر"},
		useCases:     []string{"پیشگیری از زخم بستر بیمار", "مراقبت از بیمار بستری در منزل"},
		typos:        []string{"تشکمواج", "تشک ضد زخم بستر"},
	},
	{
		triggers:     []string{"ویلچر", "صندلی چرخدار"},
		coreFA:       "ویلچر",
		alternatives: []string{"ویلچر تاشو", "ویلچر برقی", "ویلچر ارتوپدی"},
		synonyms:     []string{"صندلی چرخدار بیمار", "صندلی چرخدار معلولین"},
		english:      []string{"wheelchair", "folding wheelchair"},
		related:      []string{"کوسن ویلچر", "لاستیک ویلچر", "ویلچر حمام"},
		useCases:     []string{"جابجایی بیمار و سالمند", "توانبخشی و حرکت بیمار"},
		typos:        []string{"ویلچیر", "ویل چر"},
	},
	{
		triggers:     []string{"گوشی پزشکی", "استتوسکوپ", "گوشی معاینه"},
		coreFA:       "گوشی پزشکی",
		alternatives: []string{"گوشی معاینه پزشکی", "استتوسکوپ کاردیولوژی"},
		synonyms:     []string{"استتوسکوپ", "گوشی سمع قلب و ریه"},
		english:      []string{"stethoscope", "medical stethoscope"},
		related:      []string{"دیافراگم گوشی پزشکی", "سردوشی استتوسکوپ"},
		useCases:     []string{"معاینه قلب و ریه در مطب", "استفاده دانشجویان پزشکی و پرستاری"},
		typos:        []string{"استتوسکپ", "استوسکوپ"},
	},
	{
		triggers:     []string{"ساکشن"},
		coreFA:       "دستگاه ساکشن",
		alternatives: []string{"ساکشن پرتابل", "ساکشن جراحی"},
		synonyms:     []string{"دستگاه مکش ترشحات بیمار", "ساکشن پزشکی"},
		english:      []string{"medical suction machine", "portable suction unit"},
		related:      []string{"سوند ساکشن", "شیشه باتل ساکشن", "فیلتر آنتی باکتریال ساکشن"},
		useCases:     []string{"تخلیه ترشحات تنفسی بیمار", "مراقبت ICU در منزل"},
		typos:        []string{"ساکشن پرتابل", "ساکشن برقی"},
	},
	{
		triggers:     []string{"یورین باتل", "یورینباتل", "لوله ادرار"},
		coreFA:       "یورین باتل",
		alternatives: []string{"ظرف نمونه ادرار", "یورین باتل استریل"},
		synonyms:     []string{"لیوان آزمایش ادرار", "ظرف کشت ادرار"},
		english:      []string{"urine specimen container", "urine bottle"},
		related:      []string{"ظرف نمونه مدفوع", "ملزومات آزمایشگاهی یکبار مصرف"},
		useCases:     []string{"نمونه گیری ادرار آزمایشگاهی", "تجهیز آزمایشگاه تشخیص طبی"},
		typos:        []string{"یورینباتل", "یورین باطل"},
	},
	{
		triggers:     []string{"یخچال پزشکی", "یخچال آزمایشگاهی", "یخچال ویترینی"},
		coreFA:       "یخچال پزشکی",
		alternatives: []string{"یخچال دارویی", "یخچال آزمایشگاهی"},
		synonyms:     []string{"یخچال نگهداری واکسن و دارو", "یخچال کلینیکی"},
		english:      []string{"medical refrigerator", "pharmacy refrigerator"},
		related:      []string{"دیتالاگر دمای یخچال", "یخچال بانک خون"},
		useCases:     []string{"نگهداری دارو و واکسن در دمای استاندارد", "تجهیز داروخانه و آزمایشگاه"},
		typos:        []string{"یخچال داروئی", "یخچال ازمایشگاهی"},
	},
	{
		triggers:     []string{"یونیت معاینه", "تخت معاینه", "تخت بیمارستانی"},
		coreFA:       "تجهیزات معاینه و بستری",
		alternatives: []string{"یونیت معاینه پزشک", "تخت معاینه کلینیکی"},
		synonyms:     []string{"تجهیزات مطب و درمانگاه", "یونیت گوش و حلق و بینی"},
		english:      []string{"medical examination unit", "examination table"},
		related:      []string{"چراغ معاینه", "پله دو پله معاینه", "ملحفه رولی یکبار مصرف"},
		useCases:     []string{"تجهیز مطب و کلینیک تخصصی", "معاینه بیماران سرپایی"},
		typos:        []string{"یونیت معاینه", "تخت معاینه"},
	},
	{
		triggers:     []string{"اتوکلاو"},
		coreFA:       "اتوکلاو",
		alternatives: []string{"اتوکلاو کلاس B", "اتوکلاو دندانپزشکی"},
		synonyms:     []string{"دستگاه استریل بخار", "استریلایزر بخار پزشکی"},
		english:      []string{"medical autoclave", "class b autoclave"},
		related:      []string{"رول استریل اتوکلاو", "تست اندیکاتور اتوکلاو"},
		useCases:     []string{"استریل کردن ابزار جراحی و دندانپزشکی", "تجهیز کلینیک و مطب"},
		typos:        []string{"اتوکلاو کلاس بی", "اتو کلاو"},
	},
	{
		triggers:     []string{"واکر", "عصا"},
		coreFA:       "واکر و عصای طبی",
		alternatives: []string{"واکر تاشو سالمندان", "عصای طبی آلومینیومی"},
		synonyms:     []string{"کمک حرکتی سالمند", "واکر ارتوپدی"},
		english:      []string{"medical walker", "orthopedic cane"},
		related:      []string{"لاستیک زیر عصا", "واکر چرخدار"},
		useCases:     []string{"کمک به راه رفتن سالمندان و بیماران", "توانبخشی پس از جراحی"},
		typos:        []string{"واکر تاشو", "عصا طبی"},
	},
	{
		triggers:     []string{"دستکش", "گان", "ماسک", "سرنگ", "پانسمان", "گاز استریل"},
		coreFA:       "مصرفی پزشکی",
		alternatives: []string{"لوازم مصرفی مطب و کلینیک"},
		synonyms:     []string{"تجهیزات یکبار مصرف پزشکی"},
		english:      []string{"medical consumables", "disposable medical supplies"},
		related:      []string{"ضدعفونی کننده سطوح پزشکی", "پنبه و الکل طبی"},
		useCases:     []string{"مصرف روزانه مطب و بیمارستان", "رعایت بهداشت و کنترل عفونت"},
		typos:        []string{"مصرفی کلینیک"},
	},
}

var medicalBrandDictionary = []brandRule{
	{canonicalEN: "Omron", canonicalFA: "امرن", aliases: []string{"omron", "امرن", "عمرون", "امران"}},
	{canonicalEN: "Beurer", canonicalFA: "بیورر", aliases: []string{"beurer", "بیورر", "بورر"}},
	{canonicalEN: "Microlife", canonicalFA: "میکرولایف", aliases: []string{"microlife", "میکرولایف", "مایکرولایف"}},
	{canonicalEN: "Rossmax", canonicalFA: "روسماکس", aliases: []string{"rossmax", "روسماکس", "روسمکس"}},
	{canonicalEN: "Yuwell", canonicalFA: "یوول", aliases: []string{"yuwell", "یوول", "یو ول"}},
	{canonicalEN: "ZenithMed", canonicalFA: "زنیت مد", aliases: []string{"zenithmed", "zenith med", "زنیت مد", "زنیتمد"}},
	{canonicalEN: "Littmann", canonicalFA: "لیتمن", aliases: []string{"littmann", "لیتمن", "لیت مان"}},
	{canonicalEN: "Riester", canonicalFA: "ریستر", aliases: []string{"riester", "ریستر"}},
	{canonicalEN: "Accu-Chek", canonicalFA: "آکیوچک", aliases: []string{"accu-chek", "accuchek", "accu chek", "اکیوچک", "آکیوچک"}},
	{canonicalEN: "GlucoCard", canonicalFA: "گلوکوکارت", aliases: []string{"glucocard", "گلوکوکارت", "گلوکوکارد"}},
	{canonicalEN: "EasyGluco", canonicalFA: "ایزی گلوکو", aliases: []string{"easygluco", "ایزی گلوکو"}},
	{canonicalEN: "Citizen", canonicalFA: "سیتیزن", aliases: []string{"citizen", "سیتیزن"}},
	{canonicalEN: "B.Well", canonicalFA: "بی ول", aliases: []string{"b.well", "bwell", "بی ول"}},
	{canonicalEN: "Welch Allyn", canonicalFA: "ولش آلن", aliases: []string{"welch allyn", "ولش الن", "ولش آلن"}},
	{canonicalEN: "Longfian", canonicalFA: "لانگفیان", aliases: []string{"longfian", "لانگفیان"}},
	{canonicalEN: "Nidek", canonicalFA: "نایدک", aliases: []string{"nidek", "نایدک"}},
	{canonicalEN: "Apex", canonicalFA: "اپکس", aliases: []string{"apex", "اپکس"}},
	{canonicalEN: "Empex", canonicalFA: "امپکس", aliases: []string{"empex", "امپکس"}},
	{canonicalEN: "Glamour", canonicalFA: "گلامور", aliases: []string{"glamour", "گلامور"}},
	{canonicalEN: "Saadat", canonicalFA: "سعادت", aliases: []string{"saadat", "سعادت"}},
	{canonicalEN: "Soha", canonicalFA: "سها", aliases: []string{"soha", "سها"}},
}

// Extractor موتور قوانین و الگوهای استخراج کلمات کلیدی تجهیزات پزشکی ایران است.
type Extractor struct{}

// New نمونه جدیدی از موتور استخراج کلمات کلیدی می‌سازد.
func New() *Extractor {
	return &Extractor{}
}

// Extract برای هر محصول، کلمات کلیدی ۱۲گانه را با امتیاز مرتبط بودن و بدون تکرار استخراج می‌کند.
func (e *Extractor) Extract(in analytics.ProductKeywordSourceInput) []analytics.ExtractedKeyword {
	rawName := strings.TrimSpace(in.Name)
	if rawName == "" {
		return nil
	}

	normName := textutil.NormalizePersian(rawName)
	normBrand := textutil.NormalizePersian(in.Brand)
	normCat := textutil.NormalizePersian(in.CategoryName)

	// نگاشت یکتا بر پایه normalized_term + language جهت جلوگیری از تکرار با حفظ بیشترین relevance
	collected := make(map[string]analytics.ExtractedKeyword, 28)

	add := func(term, kwType, intent string, isBrand bool, relevance float64, sourceType string) {
		clean := cleanDisplayTerm(term)
		if len([]rune(clean)) < 2 {
			return
		}
		norm := textutil.NormalizePersian(clean)
		if len([]rune(norm)) < 2 {
			return
		}
		lang := detectLanguage(norm)
		key := lang + "::" + norm

		rel := math.Round(math.Max(0.1, math.Min(1.0, relevance))*100) / 100
		if existing, exists := collected[key]; exists {
			if rel > existing.RelevanceScore {
				existing.RelevanceScore = rel
				existing.KeywordType = kwType
				existing.IntentType = intent
				existing.IsBrandKeyword = existing.IsBrandKeyword || isBrand
				collected[key] = existing
			}
			return
		}

		collected[key] = analytics.ExtractedKeyword{
			Term:           clean,
			NormalizedTerm: norm,
			Language:       lang,
			KeywordType:    kwType,
			IntentType:     intent,
			IsBrandKeyword: isBrand,
			RelevanceScore: rel,
			SourceType:     sourceType,
		}
	}

	// ۱. نام اصلی محصول (Primary)
	add(rawName, "primary", "commercial", false, 1.00, "extracted")

	// ۲. تشخیص برند از ستون برند یا متن نام محصول
	detectedBrands := detectBrands(normName, normBrand, in.Brand)
	primaryBrandEN := ""
	primaryBrandFA := ""
	for idx, br := range detectedBrands {
		if idx == 0 {
			primaryBrandEN = br.canonicalEN
			primaryBrandFA = br.canonicalFA
		}
		if br.canonicalFA != "" {
			add(br.canonicalFA, "brand", "navigational", true, 0.82, "extracted")
		}
		if br.canonicalEN != "" {
			add(br.canonicalEN, "brand", "navigational", true, 0.80, "extracted")
		}
	}
	// اگر کاربر برند خاصی ثبت کرده که در دیکشنری نبود
	if strings.TrimSpace(in.Brand) != "" && len(detectedBrands) == 0 {
		brandTrim := strings.TrimSpace(in.Brand)
		add(brandTrim, "brand", "navigational", true, 0.82, "extracted")
		if detectLanguage(textutil.NormalizePersian(brandTrim)) == "en" {
			primaryBrandEN = brandTrim
		} else {
			primaryBrandFA = brandTrim
		}
	}

	// ۳. استخراج نام کوتاه/جایگزین (حذف کلمات پیشوندی مثل «دستگاه» یا مدل عددی انتهایی)
	shortBase := buildShortProductBase(rawName)
	if shortBase != "" && textutil.NormalizePersian(shortBase) != normName {
		add(shortBase, "alternative", "commercial", false, 0.90, "extracted")
	}
	basePhrase := shortBase
	if basePhrase == "" {
		basePhrase = rawName
	}

	// ۴. تطبیق با فرهنگ تخصصی تجهیزات پزشکی ایران
	matchedConcepts := matchConcepts(normName, normCat)
	for _, concept := range matchedConcepts {
		for _, alt := range concept.alternatives {
			add(alt, "alternative", "commercial", false, 0.86, "extracted")
		}
		for _, syn := range concept.synonyms {
			add(syn, "synonym", "commercial", false, 0.85, "extracted")
		}
		for _, en := range concept.english {
			add(en, "english", "commercial", false, 0.80, "extracted")
			if primaryBrandEN != "" {
				add(primaryBrandEN+" "+en, "english", "transactional", true, 0.86, "extracted")
			}
		}
		for _, rel := range concept.related {
			add(rel, "related", "commercial", false, 0.72, "extracted")
		}
		for _, uc := range concept.useCases {
			add(uc, "use_case", "informational", false, 0.74, "extracted")
		}
		for _, typo := range concept.typos {
			add(typo, "common_typo", "commercial", false, 0.65, "extracted")
		}
	}

	// ۵. نام‌های انگلیسی استخراج‌شده مستقیم از متن محصول (مثل مدل‌ها یا عبارات لاتین موجود در عنوان)
	if latinSpan := extractEnglishPhrase(rawName); latinSpan != "" {
		add(latinSpan, "english", "commercial", primaryBrandEN != "", 0.78, "extracted")
	}

	// ۶. کلمات تجاری (Commercial) و قصد خرید (Purchase Intent / Transactional)
	add("قیمت "+basePhrase, "commercial", "commercial", false, 0.94, "extracted")
	add("لیست قیمت "+basePhrase, "commercial", "commercial", false, 0.84, "extracted")
	add("بهترین "+basePhrase, "commercial", "commercial", false, 0.83, "extracted")

	add("خرید "+basePhrase, "purchase_intent", "transactional", false, 0.95, "extracted")
	add("خرید اینترنتی "+basePhrase, "purchase_intent", "transactional", false, 0.88, "extracted")
	add("فروش "+basePhrase, "purchase_intent", "transactional", false, 0.85, "extracted")

	if primaryBrandFA != "" && !strings.Contains(textutil.NormalizePersian(basePhrase), textutil.NormalizePersian(primaryBrandFA)) {
		add("خرید "+basePhrase+" "+primaryBrandFA, "long_tail", "transactional", true, 0.91, "extracted")
		add("قیمت "+basePhrase+" "+primaryBrandFA, "long_tail", "commercial", true, 0.90, "extracted")
	} else {
		add("خرید و قیمت "+basePhrase+" اصل", "long_tail", "transactional", false, 0.82, "extracted")
		add("بهترین مارک "+basePhrase+" در ایران", "long_tail", "commercial", false, 0.79, "extracted")
	}

	// ۷. کلمات اطلاعاتی (Informational)
	add("راهنمای خرید "+basePhrase, "informational", "informational", false, 0.76, "extracted")
	add("طرز استفاده از "+basePhrase, "informational", "informational", false, 0.71, "extracted")

	// ۸. غلط‌های املایی و فاصله‌گذاری رایج (برای محصولاتی که در فرهنگ تخصصی هم نبودند)
	for _, typo := range generateCommonPersianTypos(basePhrase) {
		add(typo, "common_typo", "commercial", false, 0.62, "extracted")
	}

	// ۹. عبارت مرتبط با کاربرد عمومی اگر هیچ کانسپت تخصصی تطابق نداشت
	if len(matchedConcepts) == 0 {
		if strings.TrimSpace(in.CategoryName) != "" {
			add(basePhrase+" "+strings.TrimSpace(in.CategoryName), "related", "commercial", false, 0.72, "extracted")
		}
		add("کاربرد "+basePhrase, "use_case", "informational", false, 0.70, "extracted")
	}

	// ۱۰. کلمات کلیدی اولیه موجود در فایل ورودی کاربر (در صورت وجود)
	if strings.TrimSpace(in.RawKeywords) != "" {
		parts := strings.FieldsFunc(in.RawKeywords, func(r rune) bool {
			return r == ',' || r == '،' || r == ';' || r == '|' || r == '\n'
		})
		for _, p := range parts {
			add(p, "related", "commercial", false, 0.80, "imported_seed")
		}
	}

	result := make([]analytics.ExtractedKeyword, 0, len(collected))
	for _, item := range collected {
		result = append(result, item)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].RelevanceScore == result[j].RelevanceScore {
			return result[i].Term < result[j].Term
		}
		return result[i].RelevanceScore > result[j].RelevanceScore
	})

	return result
}

func matchConcepts(normName, normCat string) []medicalConceptRule {
	combined := normName
	if normCat != "" {
		combined += " " + normCat
	}
	matched := make([]medicalConceptRule, 0, 2)
	for _, rule := range medicalConceptDictionary {
		for _, trig := range rule.triggers {
			if strings.Contains(normName, textutil.NormalizePersian(trig)) {
				matched = append(matched, rule)
				break
			}
		}
	}
	if len(matched) == 0 && normCat != "" {
		for _, rule := range medicalConceptDictionary {
			for _, trig := range rule.triggers {
				if strings.Contains(combined, textutil.NormalizePersian(trig)) {
					matched = append(matched, rule)
					break
				}
			}
		}
	}
	return matched
}

func detectBrands(normName, normBrand, rawBrand string) []brandRule {
	found := make([]brandRule, 0, 2)
	seen := make(map[string]struct{})
	haystack := normName + " " + normBrand + " " + strings.ToLower(rawBrand)

	for _, br := range medicalBrandDictionary {
		for _, alias := range br.aliases {
			normAlias := textutil.NormalizePersian(alias)
			if normAlias == "" {
				continue
			}
			if containsWholeWord(haystack, normAlias) {
				if _, dup := seen[br.canonicalEN]; !dup {
					seen[br.canonicalEN] = struct{}{}
					found = append(found, br)
				}
				break
			}
		}
	}
	return found
}

func containsWholeWord(haystack, needle string) bool {
	if haystack == needle {
		return true
	}
	padded := " " + haystack + " "
	return strings.Contains(padded, " "+needle+" ")
}

func buildShortProductBase(rawName string) string {
	cleaned := strings.TrimSpace(rawName)
	cleaned = strings.TrimPrefix(cleaned, "دستگاه ")
	cleaned = strings.TrimPrefix(cleaned, "تجهیزات ")
	fields := strings.Fields(cleaned)
	if len(fields) > 5 {
		fields = fields[:5]
	}
	return strings.TrimSpace(strings.Join(fields, " "))
}

func extractEnglishPhrase(rawName string) string {
	var tokens []string
	for _, f := range strings.Fields(rawName) {
		hasLatin := false
		allASCII := true
		for _, r := range f {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				hasLatin = true
			} else if r > 127 {
				allASCII = false
				break
			}
		}
		if hasLatin && allASCII && len(f) >= 2 {
			tokens = append(tokens, f)
		}
	}
	return strings.TrimSpace(strings.Join(tokens, " "))
}

func generateCommonPersianTypos(phrase string) []string {
	out := make([]string, 0, 2)
	// حالت بدون نیم‌فاصله و بدون فاصله میان ترکیب‌های دوتایی رایج
	if strings.Contains(phrase, "\u200c") {
		out = append(out, strings.ReplaceAll(phrase, "\u200c", ""))
		out = append(out, strings.ReplaceAll(phrase, "\u200c", " "))
	}
	if strings.Contains(phrase, "آ") {
		out = append(out, strings.ReplaceAll(phrase, "آ", "ا"))
	}
	if strings.Contains(phrase, "سنج") && !strings.Contains(phrase, " سنج") {
		out = append(out, strings.Replace(phrase, "سنج", " سنج", 1))
	}
	if strings.Contains(phrase, "ساز") && !strings.Contains(phrase, " ساز") {
		out = append(out, strings.Replace(phrase, "ساز", " ساز", 1))
	}
	return out
}

func cleanDisplayTerm(term string) string {
	fields := strings.Fields(strings.TrimSpace(term))
	return strings.Join(fields, " ")
}

func detectLanguage(norm string) string {
	latinCount := 0
	persianCount := 0
	for _, r := range norm {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			latinCount++
		} else if unicode.Is(unicode.Arabic, r) {
			persianCount++
		}
	}
	if latinCount > 0 && persianCount == 0 {
		return "en"
	}
	return "fa"
}