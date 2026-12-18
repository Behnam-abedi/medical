export type NavRouteId =
  | "dashboard"
  | "monthly-reports"
  | "products-all"
  | "products-unprocessed"
  | "products-processed"
  | "stocking-list"
  | "top-100"
  | "products-rising"
  | "products-falling"
  | "products-stable"
  | "opportunities"
  | "compare"
  | "ai-intelligence"
  | "keywords"
  | "brands"
  | "jobs"
  | "errors"
  | "logs"
  | "settings"
  | "backup";

export type NavGroupId = "overview" | "products" | "analytics" | "operations" | "system";

export type IconName =
  | "dashboard"
  | "products"
  | "unprocessed"
  | "processed"
  | "rising"
  | "falling"
  | "stable"
  | "opportunities"
  | "compare"
  | "keywords"
  | "brands"
  | "jobs"
  | "errors"
  | "logs"
  | "settings"
  | "backup"
  | "sun"
  | "moon"
  | "search"
  | "chevronRight"
  | "chevronLeft"
  | "activity"
  | "check"
  | "alert"
  | "info"
  | "close"
  | "refresh"
  | "shield";

export interface NavGroupConfig {
  id: NavGroupId;
  label: string;
}

export interface NavItemConfig {
  id: NavRouteId;
  label: string;
  shortDescription: string;
  group: NavGroupId;
  icon: IconName;
  targetStage: string;
  plannedFeatures: string[];
  dataIntegrityRule: string;
}

export const NAV_GROUPS: NavGroupConfig[] = [
  { id: "overview", label: "نمای کلی" },
  { id: "products", label: "مدیریت محصولات" },
  { id: "analytics", label: "تحلیل تقاضا و بازار" },
  { id: "operations", label: "پردازش و پایش" },
  { id: "system", label: "تنظیمات سامانه" },
];

export const NAV_ITEMS: NavItemConfig[] = [
  {
    id: "dashboard",
    label: "داشبورد",
    shortDescription: "نمای مدیریتی شاخص‌های کلیدی بازار، وضعیت پردازش و سلامت هسته",
    group: "overview",
    icon: "dashboard",
    targetStage: "مرحله ۱ (زیرمرحله ۱۹) و تکمیل در مرحله ۳",
    plannedFeatures: [
      "کارت‌های شاخص وضعیت کل ۱۱ هزار محصول بدون تولید عدد ساختگی",
      "فهرست ۱۰۰ محصول برتر تقاضا صرفاً بر پایه داده معتبر",
      "خلاصه فرصت‌های تازه بازار و آخرین تغییرات دوره‌ای",
    ],
    dataIntegrityRule: "نبود داده هرگز به‌عنوان تقاضای صفر یا عدد ساختگی نمایش داده نمی‌شود.",
  },
  {
    id: "monthly-reports",
    label: "گزارش‌های ماهانه",
    shortDescription: "تولید گزارش مدیریتی ماهانه، مقایسه دوره‌ای و خروجی Excel پنج‌شیتی / چاپی-PDF",
    group: "overview",
    icon: "logs",
    targetStage: "مرحله ۳ — زیرمرحله ۱۵ تا ۱۷",
    plannedFeatures: [
      "ثبت اسنپ‌شات رسمی ماهانه با KPIهای واقعی و مقایسه خودکار با دوره قبلی",
      "خروجی Excel ساختاریافته در ۵ شیت (خلاصه، برترین‌ها، فرصت‌ها، دسته‌ها و AI)",
      "خروجی گزارش چاپی/PDF آفلاین (RTL و ایمن در برابر XSS بدون CDN)",
    ],
    dataIntegrityRule: "تمامی شاخص‌های گزارش ماهانه مستقیماً از داده‌های تاییدشده دیتابیس بدون حدس‌زنی محاسبه می‌شوند.",
  },
  {
    id: "products-all",
    label: "تمام محصولات",
    shortDescription: "بانک کامل محصولات، ورود فایل Excel/CSV، فیلتر ترکیبی، ادغام دستی و خروجی",
    group: "products",
    icon: "products",
    targetStage: "مرحله ۱ — زیرمرحله ۷ تا ۱۳",
    plannedFeatures: [
      "ورود فایل Excel و CSV با تشخیص خودکار و نگاشت دستی ستون‌ها",
      "صفحه‌بندی سمت دیتابیس برای مدیریت روان ۱۱ تا ۱۰۰ هزار محصول",
      "تشخیص تشابه معنایی با مقایسه، تأیید دستی و امکان بازگشت ادغام (Undo)",
      "خروجی Excel و CSV دقیقاً مطابق فیلترهای فعال با انتخاب ستون‌ها",
    ],
    dataIntegrityRule: "هیچ محصولی به دلیل نبود قیمت، ناموجود بودن یا امتیاز پایین از بانک اصلی حذف نمی‌شود.",
  },
  {
    id: "products-unprocessed",
    label: "محصولات پردازش‌نشده",
    shortDescription: "فهرست محصولاتی که هنوز تحلیل و دریافت داده روی آن‌ها انجام نشده است",
    group: "products",
    icon: "unprocessed",
    targetStage: "مرحله ۱ — زیرمرحله ۱۱ و ۱۲",
    plannedFeatures: [
      "فیلتر خودکار محصولات در وضعیت Pending بدون تغییر در بانک اصلی",
      "انتخاب گروهی برای ارسال دستی به صف پردازش",
      "اولویت‌بندی محصولات پیش از شروع پردازش",
    ],
    dataIntegrityRule: "شروع پردازش صرفاً با دستور صریح کاربر انجام می‌شود.",
  },
  {
    id: "products-processed",
    label: "محصولات پردازش‌شده",
    shortDescription: "محصولات دارای خروجی تحلیلی، امتیاز تقاضا، امتیاز اطمینان و تاریخچه",
    group: "products",
    icon: "processed",
    targetStage: "مرحله ۱ (زیرمرحله ۱۲) و مرحله ۲",
    plannedFeatures: [
      "مشاهده Demand Score، Business Opportunity Score و Data Confidence",
      "باز کردن صفحه جزئیات اختصاصی هر محصول و نمودار ۲۴ ماهه",
      "مقایسه تاریخچه دوره‌های مختلف بدون بازنویسی داده‌های قبلی",
    ],
    dataIntegrityRule: "امتیاز تقاضا و امتیاز فرصت تجاری همیشه مستقل از یکدیگر نگهداری می‌شوند.",
  },
  {
    id: "stocking-list",
    label: "لیست موجودکردن در سایت",
    shortDescription: "مدیریت لیست محصولات منتخب برای موجود کردن در سایت، ثبت نوت اختصاصی و خروجی PDF/HTML",
    group: "products",
    icon: "check",
    targetStage: "فاز عملیاتی خرید و موجودی",
    plannedFeatures: [
      "انتخاب تک‌تک یا گروهی محصولات از کاتالوگ با فیلتر پیشرفته یکسان",
      "ثبت نوت و یادداشت اختصاصی، اولویت و وضعیت برای هر محصول",
      "خروجی مستقیم PDF و HTML فارسی (RTL) با تمام جزئیات و نوت‌ها",
    ],
    dataIntegrityRule: "تمام شاخص‌های نمایش‌داده‌شده در لیست و خروجی‌های PDF/HTML مستقیماً از دیتابیس واقعی خوانده می‌شوند.",
  },
  {
    id: "top-100",
    label: "۱۰۰ محصول برتر",
    shortDescription: "رتبه‌بندی واقعی برترین محصولات بر پایه فرصت تجاری، تقاضا و آستانه اطمینان داده",
    group: "analytics",
    icon: "activity",
    targetStage: "مرحله ۳ — زیرمرحله ۵ تا ۸",
    plannedFeatures: [
      "رتبه‌بندی بر اساس Business Opportunity Score، Demand Score، رشد، حجم و حاشیه سود",
      "نمودار مقایسه‌ای ۱۰ محصول برتر با Apache ECharts",
      "حذف خودکار محصولات فاقد امتیاز یا زیر آستانه Data Confidence",
    ],
    dataIntegrityRule: "تنها محصولات دارای امتیاز واقعی و اطمینان داده معتبر وارد رتبه‌بندی می‌شوند.",
  },
  {
    id: "products-rising",
    label: "محصولات صعودی",
    shortDescription: "محصولات دارای رشد معنادار با کنترل حجم پایه و حذف رشدهای کاذب",
    group: "analytics",
    icon: "rising",
    targetStage: "مرحله ۲ و مرحله ۳ — زیرمرحله ۵",
    plannedFeatures: [
      "محاسبه رشد تعدیل‌شده بر پایه حجم (Volume-Damped Growth)",
      "نمایش هم‌زمان رشد سه‌ماهه، رشد سالانه YoY و تغییر مطلق",
      "تفکیک رشد پایدار از جهش ناگهانی یا فصلی",
    ],
    dataIntegrityRule: "رشد در حجم بسیار پایین هرگز هم‌ارز رشد در حجم بالا رتبه‌بندی نمی‌شود.",
  },
  {
    id: "products-falling",
    label: "محصولات نزولی",
    shortDescription: "محصولات دارای افت تقاضا برای پایش ریسک تأمین و تحلیل علت افت",
    group: "analytics",
    icon: "falling",
    targetStage: "مرحله ۲ و مرحله ۳ — زیرمرحله ۶",
    plannedFeatures: [
      "مشاهده کامل تمام محصولات نزولی بدون حذف از دیتابیس",
      "تشخیص افت فصلی در برابر افت ساختاری بازار",
      "بررسی روند ۲۴ ماهه و خروجی Excel برای تصمیم‌گیری خرید",
    ],
    dataIntegrityRule: "تمامی محصولات نزولی با کامل‌ترین جزئیات و تاریخچه حفظ می‌شوند.",
  },
  {
    id: "products-stable",
    label: "محصولات پایدار",
    shortDescription: "محصولات دارای تقاضای مستمر و کم‌نوسان مناسب برای تأمین مطمئن",
    group: "analytics",
    icon: "stable",
    targetStage: "مرحله ۲ و مرحله ۳ — زیرمرحله ۷",
    plannedFeatures: [
      "سنجش ضریب پایداری در طول دوره‌های موجود",
      "شناسایی کالاهای پرتقاضای همیشگی با ریسک خواب سرمایه کمتر",
      "فیلتر بر اساس سطح اطمینان داده (Data Confidence)",
    ],
    dataIntegrityRule: "محصولات دارای داده ناکافی وارد گروه پایدار نمی‌شوند.",
  },
  {
    id: "opportunities",
    label: "فرصت‌های جدید",
    shortDescription: "شناسایی فرصت‌های واقعی بازار در ۵ الگوی مستند به داده",
    group: "analytics",
    icon: "opportunities",
    targetStage: "مرحله ۳ — زیرمرحله ۸",
    plannedFeatures: [
      "شناسایی شکاف عرضه، تقاضای بالا با رقابت کم، رشد سریع، حاشیه سود جذاب و اوج فصلی نزدیک",
      "نمودار توزیع فرصت‌ها و نمایش سیگنال‌های مستند هر محصول",
      "پیشنهاد اجرایی خرید و سرمایه‌گذاری صرفاً بر پایه داده معتبر",
    ],
    dataIntegrityRule: "شناسایی فرصت جدید هیچ محصول قدیمی را از بانک اطلاعاتی حذف نمی‌کند.",
  },
  {
    id: "compare",
    label: "مقایسه محصولات",
    shortDescription: "مقایسه گروهی ۲ تا ۱۰ محصول هم‌زمان روی نمودار ۲۴ ماهه و ماتریس شاخص‌ها",
    group: "analytics",
    icon: "compare",
    targetStage: "مرحله ۳ — زیرمرحله ۵ تا ۸",
    plannedFeatures: [
      "مقایسه هم‌زمان ۲ تا ۱۰ محصول با نمودار ۲۴ ماهه و نمودار امتیازها (Apache ECharts)",
      "برجسته‌سازی خودکار برترین محصول در هر شاخص",
      "کنترل همسانی منبع و محدوده جغرافیایی پیش از ترسیم نمودار مقایسه‌ای",
    ],
    dataIntegrityRule: "مقایسه داده‌ها صرفاً در صورت یکسان بودن منبع، دوره و روش نرمال‌سازی مجاز است.",
  },
  {
    id: "ai-intelligence",
    label: "تحلیل هوشمند AI",
    shortDescription: "تحلیل مدیریتی محصولات با OpenAI، Gemini و OpenAI-Compatible همراه با کنترل بودجه",
    group: "analytics",
    icon: "shield",
    targetStage: "مرحله ۳ — زیرمرحله ۹ تا ۱۴",
    plannedFeatures: [
      "پیش‌نمایش دقیق توکن و هزینه دلاری پیش از هر تحلیل",
      "کنترل سقف بودجه ماهانه و سقف هزینه هر اجرا",
      "تحلیل تکی و گروهی با قفل ضدداده‌سازی و تاریخچه Append-Only",
    ],
    dataIntegrityRule: "مدل هوش مصنوعی صرفاً داده‌های واقعی دیتابیس را تحلیل می‌کند و در داده ناکافی به insufficient_data محدود می‌شود.",
  },
  {
    id: "keywords",
    label: "کلمات کلیدی",
    shortDescription: "مدیریت کلمات کلیدی استخراج‌شده، مترادف‌ها، قصد خرید و متریک‌های مستقل",
    group: "analytics",
    icon: "keywords",
    targetStage: "مرحله ۲ — زیرمرحله ۵ و ۱۳",
    plannedFeatures: [
      "استخراج مترادف‌ها، نام انگلیسی، Long-tail و عبارات دارای قصد خرید",
      "بررسی مستقل حجم، رقابت، روند و منبع هر کلمه کلیدی",
      "حذف کلمه کلیدی نامرتبط از یک محصول بدون حذف خود محصول",
    ],
    dataIntegrityRule: "وضعیت هر کلمه کلیدی به‌طور شفاف به Data Available، No Data یا Fetch Error تفکیک می‌شود.",
  },
  {
    id: "brands",
    label: "تحلیل برندها",
    shortDescription: "شناسایی و مقایسه تقاضای برندهای تجهیزات پزشکی در هر گروه محصول",
    group: "analytics",
    icon: "brands",
    targetStage: "مرحله ۲ — زیرمرحله ۱۴",
    plannedFeatures: [
      "استخراج برندهای مرتبط با هر محصول (مانند Omron، Beurer، Microlife)",
      "نمودار مقایسه برندها و شناسایی برندهای در حال رشد",
      "پیشنهاد برندهای قابل بررسی صرفاً بر پایه داده قابل مشاهده",
    ],
    dataIntegrityRule: "در صورت ناکافی بودن داده یک برند، وضعیت آن صریحاً «نامشخص» اعلام می‌شود.",
  },
  {
    id: "jobs",
    label: "مدیریت پردازش‌ها",
    shortDescription: "صف پردازش موازی، کنترل Worker Pool، توقف، ادامه و بازیابی پس از قطعی",
    group: "operations",
    icon: "jobs",
    targetStage: "مرحله ۱ (زیرمرحله ۱۷ و ۱۸) و تکمیل در مرحله ۲",
    plannedFeatures: [
      "اجرای دستی بروزرسانی (همه، انتخاب‌شده، فیلترشده یا دسته‌بندی خاص)",
      "نمایش پیش‌نمایش تعداد اقلام و نوع داده پیش از شروع هر عملیات",
      "توقف (Pause)، ادامه (Resume)، لغو و بازیابی خودکار پس از کرش یا قطع اینترنت",
    ],
    dataIntegrityRule: "خطای یک منبع بیرونی هرگز مراحل محلی یا سایر منابع را متوقف نمی‌کند.",
  },
  {
    id: "errors",
    label: "مرکز خطاها",
    shortDescription: "Failed Products & Error Center — طبقه‌بندی ۹گانه خطاها و Retry هدفمند",
    group: "operations",
    icon: "errors",
    targetStage: "مرحله ۱ (زیرمرحله ۱۶) و مرحله ۲ (زیرمرحله ۲۰)",
    plannedFeatures: [
      "طبقه‌بندی خطاها (شبکه، احراز هویت، سهمیه، Rate Limit، دیتابیس و...)",
      "Retry تکی، گروهی یا سراسری و مشاهده جزئیات فنی و سابقه تلاش‌ها",
      "خروجی Excel و CSV از محصولات ناموفق",
    ],
    dataIntegrityRule: "وضعیت No Data هرگز به‌عنوان خطای پردازش (Failed) ثبت نمی‌شود.",
  },
  {
    id: "logs",
    label: "سیستم لاگ",
    shortDescription: "مشاهده زنده، جستجو، فیلتر پیشرفته و خروجی لاگ‌های ساختاریافته",
    group: "operations",
    icon: "logs",
    targetStage: "مرحله ۱ — زیرمرحله ۱۵",
    plannedFeatures: [
      "پشتیبانی کامل از سطوح DEBUG، INFO، WARN، ERROR و FATAL",
      "فیلتر بر اساس تاریخ، ماژول، API، محصول، شناسه عملیات و نوع خطا",
      "مشاهده زنده لاگ، کپی خطا و خروجی فایل",
    ],
    dataIntegrityRule: "تمام کلیدهای API، توکن‌ها و رمزها پیش از ثبت در لاگ به‌صورت خودکار حذف (Redact) می‌شوند.",
  },
  {
    id: "settings",
    label: "تنظیمات",
    shortDescription: "تنظیمات ظاهری، Workerها، وزن امتیازدهی، منابع داده، هوش مصنوعی و کلیدهای امن",
    group: "system",
    icon: "settings",
    targetStage: "فعال و کامل در مرحله ۳",
    plannedFeatures: [
      "تنظیمات ظاهری، تم روشن/تیره و قالب نمایش اعداد",
      "نگهداری امن API Keyها در Windows Credential Manager",
      "مدیریت وزن‌های امتیازدهی همراه با نسخه‌بندی الگوریتم",
      "تنظیمات ارائه‌دهندگان OpenAI، Gemini و OpenAI-Compatible و سقف بودجه",
    ],
    dataIntegrityRule: "هیچ کلید API یا رمز عبوری به‌صورت متن ساده ذخیره نمی‌شود.",
  },
  {
    id: "backup",
    label: "بکاپ و بازیابی",
    shortDescription: "پشتیبان‌گیری کامل دیتابیس و تنظیمات، بازیابی و مدیریت ایمن حذف اطلاعات",
    group: "system",
    icon: "backup",
    targetStage: "مرحله ۱ — زیرمرحله ۱۴",
    plannedFeatures: [
      "Export و Import بکاپ کامل شامل محصولات، تاریخچه، کلمات کلیدی، برندها و تنظیمات",
      "بکاپ خودکار پیش از عملیات حساس و Migration",
      "دکمه DELETE ALL DATA با ۳ سطح تفکیک‌شده، هشدار جدی و تأیید صریح",
    ],
    dataIntegrityRule: "تا پیش از تأیید نهایی و صریح کاربر هیچ داده‌ای پاک نمی‌شود.",
  },
];

export function getNavItemById(id: NavRouteId): NavItemConfig {
  return NAV_ITEMS.find((item) => item.id === id) ?? NAV_ITEMS[0];
}