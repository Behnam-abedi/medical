import { useState } from "react";
import {
  checkExternalBundleFile,
  importExternalBundle,
  selectExternalBundleFile,
  type ExternalBundleFileCheck,
  type ExternalBundleImportResult,
  type ExternalBundleSlot,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface ExternalBundleImportPanelProps {
  onImported: () => void;
}

interface SlotMeta {
  slot: ExternalBundleSlot;
  number: string;
  title: string;
  subtitle: string;
  badge: string;
}

const SLOTS: SlotMeta[] = [
  {
    slot: "products",
    number: "۱",
    title: "خروجی کامل محصولات (Products)",
    subtitle: "ستون‌های product_id، product_name، brand، category، price، stock، description و product_url",
    badge: "محصولات",
  },
  {
    slot: "product_keywords",
    number: "۲",
    title: "جدول رابط محصول ↔ کلمه (Product Keywords)",
    subtitle: "جدول Many-to-Many شامل product_id، keyword_id، relevance_score، keyword_type و approval_status",
    badge: "اتصال دقیق",
  },
  {
    slot: "central_keywords",
    number: "۳",
    title: "بانک مرکزی کلمات یکتا (Central Keywords)",
    subtitle: "آمار یکتا (حجم جستجو، رقابت، Bid، Average CPC) همراه با آرایه JSON آمار ۱۲/۲۴ ماهه",
    badge: "آمار + ماهانه",
  },
  {
    slot: "monthly_metrics",
    number: "۴",
    title: "سری زمانی ماهانه (Monthly Metrics)",
    subtitle: "اختیاری (اگر فایل ۳ را داده‌اید JSON آن خوانده می‌شود؛ در صورت انتخاب، بدون تکرار ادغام می‌شود)",
    badge: "اختیاری",
  },
];

const DETECTED_TYPE_LABELS: Record<string, string> = {
  products: "Products",
  product_keywords: "Product Keywords",
  central_keywords: "Central Keywords",
  monthly_metrics: "Monthly Metrics",
  unknown: "نامشخص",
};

export function ExternalBundleImportPanel({ onImported }: ExternalBundleImportPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [files, setFiles] = useState<Record<ExternalBundleSlot, ExternalBundleFileCheck | null>>({
    products: null,
    product_keywords: null,
    central_keywords: null,
    monthly_metrics: null,
  });

  const [providerName, setProviderName] = useState("google_ads");
  const [geoScope, setGeoScope] = useState("Global-FA");
  const [matchMode, setMatchMode] = useState<"match_or_create" | "always_create" | "match_only">("match_or_create");
  const [includeUnconnected, setIncludeUnconnected] = useState(false);
  const [autoScore, setAutoScore] = useState(true);
  const [scopeSummary, setScopeSummary] = useState("");

  const [checkingSlot, setCheckingSlot] = useState<ExternalBundleSlot | null>(null);
  const [isImporting, setIsImporting] = useState(false);
  const [lastResult, setLastResult] = useState<ExternalBundleImportResult | null>(null);

  const selectedCount = Object.values(files).filter(Boolean).length;

  const handleSelectFile = async (slot: ExternalBundleSlot) => {
    try {
      const path = await selectExternalBundleFile(slot);
      if (!path) return;

      setCheckingSlot(slot);
      const check = await checkExternalBundleFile(path);
      setFiles((prev) => ({ ...prev, [slot]: check }));

      if (check.detectedType !== "unknown" && check.detectedType !== slot) {
        addToast({
          title: "هشدار تطابق نوع فایل",
          description: `فایل انتخاب‌شده شبیه «${DETECTED_TYPE_LABELS[check.detectedType]}» است اما در جایگاه «${DETECTED_TYPE_LABELS[slot]}» قرار گرفت.`,
          tone: "warning",
        });
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در بررسی فایل انتخاب‌شده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setCheckingSlot(null);
    }
  };

  const handleClearFile = (slot: ExternalBundleSlot) => {
    setFiles((prev) => ({ ...prev, [slot]: null }));
  };

  const handleImportBundle = async () => {
    if (selectedCount === 0) {
      addToast({
        title: "فایلی انتخاب نشده است",
        description: "حداقل یکی از فایل‌های بسته خروجی را انتخاب کنید.",
        tone: "warning",
      });
      return;
    }

    setIsImporting(true);
    try {
      const res = await importExternalBundle({
        productsFilePath: files.products?.filePath ?? "",
        productKeywordsFilePath: files.product_keywords?.filePath ?? "",
        centralKeywordsFilePath: files.central_keywords?.filePath ?? "",
        monthlyMetricsFilePath: files.monthly_metrics?.filePath ?? "",
        providerName: providerName.trim() || "google_ads",
        geoScope,
        productMatchMode: matchMode,
        includeUnconnectedCentralKeywords: includeUnconnected,
        autoCalculateScores: autoScore,
        scopeSummary: scopeSummary.trim(),
      });
      setLastResult(res);
      addToast({
        title: `ورود بسته یکپارچه انجام شد (Snapshot #${formatNumber(res.snapshotId, numeralStyle)})`,
        description: `${formatNumber(res.createdProducts, numeralStyle)} محصول جدید، ${formatNumber(res.productKeywordLinksSaved, numeralStyle)} اتصال کلمه و ${formatNumber(res.monthlyVolumePointsSaved, numeralStyle)} نقطه ماهانه ثبت شد.`,
        tone: "success",
      });
      onImported();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ورود بسته یکپارچه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsImporting(false);
    }
  };

  return (
    <section className="rounded-2xl border-2 border-teal-500/30 bg-white dark:bg-slate-900 p-5 space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-bold">ورود بسته یکپارچه ۴ فایلی (محصولات + ارتباط کلمات + آمار ۱۲/۲۴ ماهه)</h3>
            <StatusBadge label="CSV / Excel (.xlsx)" tone="success" />
          </div>
          <p className="text-slate-500 dark:text-slate-400 leading-5">
            خروجی ۴ فایلی نرم‌افزار تحقیق کلمات کلیدی را با حفظ کامل روابط Many-to-Many، دسته‌بندی سلسله‌مراتبی، امتیاز ارتباط، قصد جستجو، CPC/Bid (میکرو) و روند ۲۴ ماهه به‌صورت اتمیک وارد کنید.
          </p>
        </div>
        <StatusBadge
          label={`${formatNumber(selectedCount, numeralStyle)} از ۴ فایل انتخاب‌شده`}
          tone={selectedCount > 0 ? "info" : "neutral"}
        />
      </div>

      {lastResult && (
        <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-4 space-y-2 text-emerald-900 dark:text-emerald-200">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-bold">
              بسته با موفقیت وارد شد — Snapshot #{formatNumber(lastResult.snapshotId, numeralStyle)}
              {lastResult.importBatchId ? ` | Batch #${formatNumber(lastResult.importBatchId, numeralStyle)}` : ""}
            </span>
            <StatusBadge
              label={`${formatNumber(lastResult.durationMs, numeralStyle)} میلی‌ثانیه`}
              tone="success"
            />
          </div>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11px] pt-1">
            <div className="rounded-lg bg-white/60 dark:bg-slate-950/40 px-2.5 py-1.5">
              محصولات جدید: <strong>{formatNumber(lastResult.createdProducts, numeralStyle)}</strong>
              {lastResult.matchedExistingProducts > 0 && (
                <span className="text-slate-600 dark:text-slate-400">
                  {" "}(تطبیق موجود: {formatNumber(lastResult.matchedExistingProducts, numeralStyle)})
                </span>
              )}
            </div>
            <div className="rounded-lg bg-white/60 dark:bg-slate-950/40 px-2.5 py-1.5">
              اتصال محصول↔کلمه: <strong>{formatNumber(lastResult.productKeywordLinksSaved, numeralStyle)}</strong>
            </div>
            <div className="rounded-lg bg-white/60 dark:bg-slate-950/40 px-2.5 py-1.5">
              کلیدواژه‌ها / متریک: <strong>{formatNumber(lastResult.totalKeywordsUpserted, numeralStyle)}</strong> /{" "}
              <strong>{formatNumber(lastResult.keywordMetricsSaved, numeralStyle)}</strong>
            </div>
            <div className="rounded-lg bg-white/60 dark:bg-slate-950/40 px-2.5 py-1.5">
              نقاط ماهانه ۲۴ماهه: <strong>{formatNumber(lastResult.monthlyVolumePointsSaved, numeralStyle)}</strong>
            </div>
          </div>
          <div className="flex flex-wrap gap-4 text-[11px]">
            <span>دسته‌بندی جدید: <strong>{formatNumber(lastResult.createdCategories, numeralStyle)}</strong></span>
            <span>متریک دارای داده: <strong>{formatNumber(lastResult.dataAvailableMetrics, numeralStyle)}</strong></span>
            <span>بدون داده: <strong>{formatNumber(lastResult.noDataMetrics, numeralStyle)}</strong></span>
            {lastResult.scoredProducts > 0 && (
              <span>محصولات امتیازدهی‌شده: <strong>{formatNumber(lastResult.scoredProducts, numeralStyle)}</strong></span>
            )}
            {lastResult.unmatchedLinkRows > 0 && (
              <span className="text-amber-700 dark:text-amber-300">
                ردیف‌های لینک بدون محصول منطبق: <strong>{formatNumber(lastResult.unmatchedLinkRows, numeralStyle)}</strong>
              </span>
            )}
          </div>
          {lastResult.warnings.length > 0 && (
            <ul className="list-disc list-inside text-[11px] text-amber-700 dark:text-amber-300 pt-1 space-y-0.5">
              {lastResult.warnings.map((w) => (
                <li key={w}>{w}</li>
              ))}
            </ul>
          )}
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        {SLOTS.map((item) => {
          const picked = files[item.slot];
          const mismatch = picked && picked.detectedType !== "unknown" && picked.detectedType !== item.slot;
          return (
            <div
              key={item.slot}
              className={`rounded-xl border p-3.5 flex flex-col justify-between gap-2.5 ${
                mismatch
                  ? "border-amber-500/60 bg-amber-500/5"
                  : picked
                  ? "border-teal-500/50 bg-teal-500/5"
                  : "border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/50"
              }`}
            >
              <div className="space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-bold text-slate-800 dark:text-slate-100">
                    {item.number}. {item.title}
                  </span>
                  <StatusBadge
                    label={picked ? `${formatNumber(picked.rowCount, numeralStyle)} ردیف` : item.badge}
                    tone={mismatch ? "warning" : picked ? "success" : "neutral"}
                  />
                </div>
                <p className="text-[11px] text-slate-500 dark:text-slate-400 leading-5">{item.subtitle}</p>
              </div>

              {picked && (
                <div className="text-[11px] rounded-lg bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 px-2.5 py-1.5 flex items-center justify-between gap-2">
                  <span className="truncate font-mono" title={picked.filePath}>
                    {picked.fileName}
                  </span>
                  {mismatch && (
                    <span className="text-amber-600 dark:text-amber-400 shrink-0">
                      نوع تشخیص‌داده‌شده: {DETECTED_TYPE_LABELS[picked.detectedType]}
                    </span>
                  )}
                </div>
              )}

              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={isImporting || checkingSlot !== null}
                  onClick={() => handleSelectFile(item.slot)}
                  className="flex-1 py-1.5 px-3 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium disabled:opacity-40"
                >
                  {checkingSlot === item.slot
                    ? "در حال بررسی فایل..."
                    : picked
                    ? "تغییر فایل"
                    : "انتخاب فایل CSV / Excel"}
                </button>
                {picked && (
                  <button
                    type="button"
                    disabled={isImporting}
                    onClick={() => handleClearFile(item.slot)}
                    className="py-1.5 px-2.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 disabled:opacity-40"
                  >
                    حذف
                  </button>
                )}
              </div>
            </div>
          );
        })}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3 pt-1">
        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500 dark:text-slate-400">نحوه تطبیق محصولات</label>
          <select
            value={matchMode}
            onChange={(e) => setMatchMode(e.target.value as "match_or_create" | "always_create" | "match_only")}
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="match_or_create">تطبیق با موجود + افزودن جدید (پیشنهادی)</option>
            <option value="always_create">همیشه ثبت محصولات جدید</option>
            <option value="match_only">فقط اتصال به محصولات موجود</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500 dark:text-slate-400">محدوده جغرافیایی آمار</label>
          <select
            value={geoScope}
            onChange={(e) => setGeoScope(e.target.value)}
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="Global-FA">فارسی جهانی (Global-FA)</option>
            <option value="Global-All">همه مکان‌ها/زبان‌ها (Global-All)</option>
            <option value="IR">کشور ایران (IR)</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500 dark:text-slate-400">نام منبع آمار (Provider)</label>
          <input
            type="text"
            value={providerName}
            onChange={(e) => setProviderName(e.target.value)}
            placeholder="google_ads"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
        <div className="flex flex-wrap items-center gap-4">
          <label className="inline-flex items-center gap-2 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={autoScore}
              onChange={(e) => setAutoScore(e.target.checked)}
              className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
            />
            <span>محاسبه خودکار امتیاز تقاضا و فرصت تجاری پس از ورود</span>
          </label>
          <label className="inline-flex items-center gap-2 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={includeUnconnected}
              onChange={(e) => setIncludeUnconnected(e.target.checked)}
              className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
            />
            <span>ورود کلمات بدون محصول متصل در Central Keywords</span>
          </label>
        </div>

        <div className="flex items-center gap-2 w-full sm:w-auto">
          <input
            type="text"
            value={scopeSummary}
            onChange={(e) => setScopeSummary(e.target.value)}
            placeholder="توضیح دوره (اختیاری)"
            className="flex-1 sm:w-48 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />
          <button
            type="button"
            disabled={isImporting || selectedCount === 0}
            onClick={handleImportBundle}
            className="py-2.5 px-5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-bold disabled:opacity-40 shrink-0"
          >
            {isImporting ? "در حال ورود و پردازش بسته..." : "شروع ورود یکپارچه بسته"}
          </button>
        </div>
      </div>
    </section>
  );
}
