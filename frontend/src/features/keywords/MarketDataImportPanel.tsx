import { useState } from "react";
import {
  fetchGoogleAdsKeywords,
  importGoogleTrendsCSV,
  importKeywordMetricsFile,
  importSearchConsoleFile,
  selectMarketDataFile,
  type MarketDataImportResult,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { ExternalBundleImportPanel } from "./ExternalBundleImportPanel";

interface MarketDataImportPanelProps {
  onImported: () => void;
}

export function MarketDataImportPanel({ onImported }: MarketDataImportPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [kwProvider, setKwProvider] = useState("keyword_planner_csv");
  const [kwGeoScope, setKwGeoScope] = useState("Global-All");
  const [kwNature, setKwNature] = useState("source_estimated");
  const [kwSummary, setKwSummary] = useState("");

  const [trendsGroup, setTrendsGroup] = useState("");
  const [trendsAnchor, setTrendsAnchor] = useState("");
  const [trendsGeo, setTrendsGeo] = useState("IR");

  const [gscPeriodStart, setGscPeriodStart] = useState("");
  const [gscPeriodEnd, setGscPeriodEnd] = useState("");

  const [adsKeywordsText, setAdsKeywordsText] = useState("");
  const [adsLang, setAdsLang] = useState<"all" | "fa" | "en">("all");

  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [lastResult, setLastResult] = useState<MarketDataImportResult | null>(null);

  const handleImportKeywordFile = async () => {
    try {
      const filePath = await selectMarketDataFile("keyword_metrics");
      if (!filePath) return;

      setBusyAction("keyword_metrics");
      const res = await importKeywordMetricsFile({
        filePath,
        sheetName: "",
        providerName: kwProvider.trim() || "manual_keyword_import",
        geoScope: kwGeoScope,
        dataNature: kwNature,
        periodStart: "",
        periodEnd: "",
        scopeSummary: kwSummary.trim(),
      });
      setLastResult(res);
      addToast({
        title: `فایل متریک کلمات کلیدی ثبت شد (Snapshot #${formatNumber(res.snapshotId, numeralStyle)})`,
        description: `${formatNumber(res.savedRecords, numeralStyle)} رکورد (${formatNumber(res.noDataCount, numeralStyle)} بدون داده) ذخیره شد.`,
        tone: "success",
      });
      onImported();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ورود فایل متریک کلمات کلیدی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyAction(null);
    }
  };

  const handleImportTrendsFile = async () => {
    try {
      const filePath = await selectMarketDataFile("trends");
      if (!filePath) return;

      setBusyAction("trends");
      const res = await importGoogleTrendsCSV({
        filePath,
        comparisonGroupId: trendsGroup.trim(),
        anchorTerm: trendsAnchor.trim(),
        geoScope: trendsGeo,
        scopeSummary: "",
      });
      setLastResult(res);
      addToast({
        title: `فایل رسمی Google Trends ثبت شد (Snapshot #${formatNumber(res.snapshotId, numeralStyle)})`,
        description: `${formatNumber(res.savedRecords, numeralStyle)} سری در گروه نرمال‌سازی ${res.comparisonGroupId}`,
        tone: "success",
      });
      onImported();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ورود فایل Google Trends CSV",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyAction(null);
    }
  };

  const handleImportGSCFile = async () => {
    try {
      const filePath = await selectMarketDataFile("gsc");
      if (!filePath) return;

      setBusyAction("gsc");
      const res = await importSearchConsoleFile({
        filePath,
        sheetName: "",
        geoScope: "IR",
        periodStart: gscPeriodStart.trim(),
        periodEnd: gscPeriodEnd.trim(),
        scopeSummary: "",
      });
      setLastResult(res);
      addToast({
        title: `گزارش Google Search Console ثبت شد (Snapshot #${formatNumber(res.snapshotId, numeralStyle)})`,
        description: `${formatNumber(res.savedRecords, numeralStyle)} رکورد واقعی ایران ذخیره شد.`,
        tone: "success",
      });
      onImported();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ورود فایل Google Search Console",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyAction(null);
    }
  };

  const handleGoogleAdsDirectFetch = async () => {
    const terms = adsKeywordsText
      .split(/\r?\n|,|،/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (terms.length === 0) return;

    const geoScope = adsLang === "all" ? "Global-All" : "Global-FA";
    setBusyAction("google_ads");
    try {
      const res = await fetchGoogleAdsKeywords({
        keywords: terms,
        language: adsLang,
        geoScope,
        includeHistory: true,
        scopeSummary: "",
      });
      setLastResult(res);
      addToast({
        title: `استعلام Google Ads API انجام شد (Snapshot #${formatNumber(res.snapshotId, numeralStyle)})`,
        description: `${formatNumber(res.dataAvailableCount, numeralStyle)} موجود و ${formatNumber(res.noDataCount, numeralStyle)} بدون داده (${geoScope}).`,
        tone: "success",
      });
      onImported();
    } catch (err: unknown) {
      addToast({
        title: "استعلام Google Ads API ناموفق بود",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyAction(null);
    }
  };

  return (
    <div className="space-y-5 text-xs">
      <ExternalBundleImportPanel onImported={onImported} />

      {lastResult && (
        <section className="rounded-2xl border border-emerald-500/40 bg-emerald-500/10 p-4 space-y-2 text-emerald-800 dark:text-emerald-200">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-bold">
              ثبت تاریخی با موفقیت انجام شد — Snapshot #{formatNumber(lastResult.snapshotId, numeralStyle)}
            </span>
            <StatusBadge label={`${lastResult.providerName} (${lastResult.geoScope})`} tone="success" />
          </div>
          <div className="flex flex-wrap gap-4 text-[11px]">
            <span>رکوردهای ثبت‌شده: <strong>{formatNumber(lastResult.savedRecords, numeralStyle)}</strong></span>
            <span>داده موجود: <strong>{formatNumber(lastResult.dataAvailableCount, numeralStyle)}</strong></span>
            <span>بدون داده (No Data): <strong>{formatNumber(lastResult.noDataCount, numeralStyle)}</strong></span>
            <span>نقاط ماهانه/روند: <strong>{formatNumber(lastResult.savedMonthlyPoints, numeralStyle)}</strong></span>
            <span>تطبیق با کلیدواژه‌های موجود: <strong>{formatNumber(lastResult.matchedExistingKeywords, numeralStyle)}</strong></span>
          </div>
          {lastResult.warnings.length > 0 && (
            <ul className="list-disc list-inside text-[11px] text-amber-700 dark:text-amber-300 pt-1">
              {lastResult.warnings.map((w) => (
                <li key={w}>{w}</li>
              ))}
            </ul>
          )}
        </section>
      )}

      <section className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-col justify-between gap-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h3 className="text-sm font-bold">۱. فایل متریک کلمات کلیدی</h3>
              <StatusBadge label="CSV / Excel" tone="info" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              ورود خروجی Keyword Planner (از جمله خروجی‌های All Locations + All Languages)، میزفا تولز، جت‌سئو، Ahrefs یا SEMrush همراه با تشخیص خودکار ستون‌های ماهانه.
            </p>

            <div className="space-y-2">
              <input
                type="text"
                value={kwProvider}
                onChange={(e) => setKwProvider(e.target.value)}
                placeholder="نام منبع (مثلاً keyword_planner_csv)"
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />
              <div className="grid grid-cols-2 gap-2">
                <select
                  value={kwGeoScope}
                  onChange={(e) => setKwGeoScope(e.target.value)}
                  className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="Global-All">همه مکان‌ها/زبان‌ها (Global-All)</option>
                  <option value="Global-FA">فارسی جهانی (Global-FA)</option>
                  <option value="IR">کشور ایران (IR)</option>
                </select>
                <select
                  value={kwNature}
                  onChange={(e) => setKwNature(e.target.value)}
                  className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="source_estimated">تخمینی منبع</option>
                  <option value="actual">داده واقعی</option>
                </select>
              </div>
              <input
                type="text"
                value={kwSummary}
                onChange={(e) => setKwSummary(e.target.value)}
                placeholder="توضیح دوره (اختیاری، مثلاً گزارش آذر ۱۴۰۵)"
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />
            </div>
          </div>

          <button
            type="button"
            disabled={busyAction !== null}
            onClick={handleImportKeywordFile}
            className="w-full py-2.5 px-4 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {busyAction === "keyword_metrics" ? "در حال ثبت تاریخچه..." : "انتخاب و ورود فایل متریک"}
          </button>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-col justify-between gap-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h3 className="text-sm font-bold">۲. فایل رسمی Google Trends</h3>
              <StatusBadge label="Relative Index" tone="warning" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              ورود مستقیم فایل خروجی رسمی `multiTimeline.csv` با ذخیره هم‌زمان تمام عبارات فایل در یک گروه نرمال‌سازی یکسان (`comparison_group_id`).
            </p>

            <div className="space-y-2">
              <input
                type="text"
                value={trendsGroup}
                onChange={(e) => setTrendsGroup(e.target.value)}
                placeholder="شناسه گروه مقایسه (خالی = تولید خودکار)"
                dir="ltr"
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
              />
              <input
                type="text"
                value={trendsAnchor}
                onChange={(e) => setTrendsAnchor(e.target.value)}
                placeholder="عبارت مرجع / Anchor (اختیاری)"
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />
              <select
                value={trendsGeo}
                onChange={(e) => setTrendsGeo(e.target.value)}
                className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="IR">ایران (IR)</option>
                <option value="Global-FA">جهانی فارسی (Global-FA)</option>
              </select>
            </div>
          </div>

          <button
            type="button"
            disabled={busyAction !== null}
            onClick={handleImportTrendsFile}
            className="w-full py-2.5 px-4 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {busyAction === "trends" ? "در حال ثبت سری Trends..." : "انتخاب و ورود فایل Trends CSV"}
          </button>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-col justify-between gap-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h3 className="text-sm font-bold">۳. Google Search Console</h3>
              <StatusBadge label="Actual IR" tone="success" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              ورود فایل رسمی `Queries.csv` از سرچ کنسول فروشگاه شما؛ تنها منبع رسمی و رایگان با داده واقعی ایمپرشن و کلیک کاربران ایران.
            </p>

            <div className="space-y-2">
              <div className="grid grid-cols-2 gap-2">
                <input
                  type="text"
                  value={gscPeriodStart}
                  onChange={(e) => setGscPeriodStart(e.target.value)}
                  placeholder="شروع بازه (مثلاً 2026-10)"
                  dir="ltr"
                  className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                />
                <input
                  type="text"
                  value={gscPeriodEnd}
                  onChange={(e) => setGscPeriodEnd(e.target.value)}
                  placeholder="پایان بازه (مثلاً 2026-11)"
                  dir="ltr"
                  className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                />
              </div>
              <div className="p-2.5 rounded-xl bg-emerald-500/10 border border-emerald-500/20 text-[11px] text-emerald-700 dark:text-emerald-300">
                ماهیت داده: <strong>Actual (واقعی)</strong> • محدوده: <strong>IR</strong>
              </div>
            </div>
          </div>

          <button
            type="button"
            disabled={busyAction !== null}
            onClick={handleImportGSCFile}
            className="w-full py-2.5 px-4 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {busyAction === "gsc" ? "در حال ثبت گزارش GSC..." : "انتخاب و ورود فایل Search Console"}
          </button>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-bold">استعلام مستقیم اختیاری Google Ads Keyword Planner API</h3>
              <StatusBadge label="Global-All / Global-FA (بدون geo=IR)" tone="warning" dot />
            </div>
            <p className="text-slate-500 dark:text-slate-400 mt-0.5">
              حالت «همه مکان‌ها + همه زبان‌ها (Global-All)» فیلتر جغرافیایی و زبانی ارسال نمی‌کند و برای عبارات فارسی مناسب است؛ توجه داشته باشید برای عبارات تماماً انگلیسی آمار جهانی برمی‌گردد.
            </p>
          </div>
          <select
            value={adsLang}
            onChange={(e) => setAdsLang(e.target.value as "all" | "fa" | "en")}
            className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه مکان‌ها + همه زبان‌ها (Global-All — پیشنهادی)</option>
            <option value="fa">همه مکان‌ها + زبان فارسی (Global-FA)</option>
            <option value="en">همه مکان‌ها + زبان انگلیسی</option>
          </select>
        </div>

        <textarea
          rows={3}
          value={adsKeywordsText}
          onChange={(e) => setAdsKeywordsText(e.target.value)}
          placeholder="کلمات کلیدی را هر کدام در یک خط یا با ویرگول وارد کنید (مثلاً: فشارسنج بازویی، پالس اکسیمتر انگشتی)"
          className="w-full p-3 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-xs"
        />

        <div className="flex justify-end">
          <button
            type="button"
            disabled={busyAction !== null || !adsKeywordsText.trim()}
            onClick={handleGoogleAdsDirectFetch}
            className="px-4 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 dark:bg-slate-700 dark:hover:bg-slate-600 text-white font-medium disabled:opacity-40"
          >
            {busyAction === "google_ads"
              ? "در حال استعلام از Google Ads..."
              : `استعلام دستی از Google Ads API (${adsLang === "all" ? "Global-All" : "Global-FA"})`}
          </button>
        </div>
      </section>
    </div>
  );
}