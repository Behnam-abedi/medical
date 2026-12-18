import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  deleteMonthlyReport,
  exportMonthlyReport,
  generateMonthlyReport,
  getMonthlyReport,
  listMonthlyReports,
  selectReportExportPath,
  type MonthlyReportRecord,
  type MonthlyReportSummary,
} from "../../lib/reportBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber, formatYearMonth } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { EChartBox } from "../../components/charts/EChartBox";
import {
  ProductIntelligenceModal,
  type DetailTab,
} from "../products/ProductIntelligenceModal";
import { aiVerdictMeta } from "../products/ProductAITab";

function getCurrentYearMonth(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, "0");
  return `${y}-${m}`;
}

function formatSignedDelta(
  val: number | null,
  style: "fa" | "en",
  suffix = ""
): string {
  if (val === null) return "—";
  const sign = val > 0 ? "+" : "";
  return `${sign}${formatNumber(val, style)}${suffix}`;
}

export function MonthlyReportsPage() {
  const { numeralStyle, calendarMode, theme, addToast } = useUI();

  const [reports, setReports] = useState<MonthlyReportSummary[]>([]);
  const [activeReport, setActiveReport] = useState<MonthlyReportRecord | null>(null);
  const [isLoadingList, setIsLoadingList] = useState(false);
  const [isLoadingDetail, setIsLoadingDetail] = useState(false);

  // فرم تولید گزارش جدید
  const [reportMonth, setReportMonth] = useState(getCurrentYearMonth);
  const [title, setTitle] = useState("");
  const [minConfidence, setMinConfidence] = useState(40);
  const [topLimit, setTopLimit] = useState(20);
  const [notes, setNotes] = useState("");
  const [isGenerating, setIsGenerating] = useState(false);

  const [exportingFormat, setExportingFormat] = useState<"xlsx" | "html" | null>(null);
  const [deleteTargetId, setDeleteTargetId] = useState<number | null>(null);
  const [detailTarget, setDetailTarget] = useState<{ id: number; tab: DetailTab } | null>(null);

  const loadReportDetail = useCallback(
    async (reportId: number) => {
      setIsLoadingDetail(true);
      try {
        const rec = await getMonthlyReport(reportId);
        setActiveReport(rec);
      } catch (err: unknown) {
        addToast({
          title: "خطا در بارگذاری جزئیات گزارش ماهانه",
          description: err instanceof Error ? err.message : "خطای نامشخص",
          tone: "error",
        });
      } finally {
        setIsLoadingDetail(false);
      }
    },
    [addToast]
  );

  const loadArchive = useCallback(
    async (selectId?: number) => {
      setIsLoadingList(true);
      try {
        const list = await listMonthlyReports(36);
        setReports(list);
        const targetId = selectId ?? activeReport?.id ?? list[0]?.id ?? null;
        if (targetId && list.some((r) => r.id === targetId)) {
          await loadReportDetail(targetId);
        } else if (list.length > 0) {
          await loadReportDetail(list[0].id);
        } else {
          setActiveReport(null);
        }
      } catch (err: unknown) {
        addToast({
          title: "خطا در بارگذاری آرشیو گزارش‌های ماهانه",
          description: err instanceof Error ? err.message : "خطای نامشخص",
          tone: "error",
        });
      } finally {
        setIsLoadingList(false);
      }
    },
    [activeReport?.id, loadReportDetail, addToast]
  );

  useEffect(() => {
    loadArchive();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleGenerate = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsGenerating(true);
    try {
      const created = await generateMonthlyReport({
        reportMonth: reportMonth.trim() || getCurrentYearMonth(),
        title: title.trim(),
        minConfidence,
        topLimit,
        notes: notes.trim(),
      });
      setTitle("");
      setNotes("");
      setActiveReport(created);
      addToast({
        title: `گزارش ماهانه دوره ${formatYearMonth(created.reportMonth, numeralStyle, calendarMode)} تولید و آرشیو شد`,
        description: `${formatNumber(created.kpis.scoredProductsCount, numeralStyle)} محصول امتیازدار و ${formatNumber(created.kpis.totalOpportunities, numeralStyle)} فرصت جدید در این اسنپ‌شات ثبت شد.`,
        tone: "success",
      });
      await loadArchive(created.id);
    } catch (err: unknown) {
      addToast({
        title: "خطا در تولید گزارش ماهانه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsGenerating(false);
    }
  };

  const handleExport = async (format: "xlsx" | "html") => {
    if (!activeReport) return;
    setExportingFormat(format);
    try {
      const outputPath = await selectReportExportPath(format, activeReport.reportMonth);
      if (!outputPath) {
        return;
      }
      const res = await exportMonthlyReport({
        reportId: activeReport.id,
        format,
        outputPath,
        calendarMode,
      });
      addToast({
        title:
          format === "xlsx"
            ? "خروجی Excel پنج‌شیتی گزارش ماهانه ذخیره شد"
            : "گزارش چاپی/PDF (HTML آفلاین) ذخیره شد",
        description:
          format === "html"
            ? `مسیر: ${res.filePath} — فایل را در مرورگر باز کرده و برای ذخیره PDF کلید Ctrl+P بزنید.`
            : `مسیر: ${res.filePath} (${formatNumber(res.sheets.length, numeralStyle)} شیت)`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در خروجی گرفتن از گزارش ماهانه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setExportingFormat(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTargetId) return;
    const idToDelete = deleteTargetId;
    setDeleteTargetId(null);
    try {
      await deleteMonthlyReport(idToDelete);
      addToast({
        title: `گزارش ماهانه #${formatNumber(idToDelete, numeralStyle)} حذف شد`,
        tone: "warning",
      });
      await loadArchive();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف گزارش ماهانه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const trendChartOption = useMemo<EChartsOption | null>(() => {
    if (!activeReport) return null;
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";
    const k = activeReport.kpis;

    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 20, right: 20, top: 20, bottom: 32, containLabel: true },
      xAxis: {
        type: "category",
        data: ["صعودی", "پایدار", "نزولی", "فصلی", "اولویت بالا"],
        axisLabel: { color: axisColor, fontSize: 11 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: "تعداد محصول",
          type: "bar",
          barMaxWidth: 38,
          data: [
            { value: k.risingCount, itemStyle: { color: "#10b981", borderRadius: [6, 6, 0, 0] } },
            { value: k.stableCount, itemStyle: { color: "#0284c7", borderRadius: [6, 6, 0, 0] } },
            { value: k.fallingCount, itemStyle: { color: "#f43f5e", borderRadius: [6, 6, 0, 0] } },
            { value: k.seasonalCount, itemStyle: { color: "#f59e0b", borderRadius: [6, 6, 0, 0] } },
            { value: k.highPriorityCount, itemStyle: { color: "#0f766e", borderRadius: [6, 6, 0, 0] } },
          ],
        },
      ],
    };
  }, [activeReport, theme]);

  const categoryChartOption = useMemo<EChartsOption | null>(() => {
    if (!activeReport) return null;
    const scoredCats = activeReport.topCategories
      .filter((c) => c.scoredCount > 0)
      .slice(0, 8);
    if (scoredCats.length === 0) return null;

    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      legend: { top: 0, textStyle: { color: axisColor, fontSize: 11 } },
      grid: { left: 20, right: 20, top: 34, bottom: 48, containLabel: true },
      xAxis: {
        type: "category",
        data: scoredCats.map((c) =>
          c.categoryName.length > 18 ? `${c.categoryName.slice(0, 18)}…` : c.categoryName
        ),
        axisLabel: { color: axisColor, rotate: 18, fontSize: 10 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        min: 0,
        max: 100,
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: "میانگین فرصت تجاری",
          type: "bar",
          barMaxWidth: 20,
          data: scoredCats.map((c) => c.avgBusinessScore),
          itemStyle: { color: "#0284c7", borderRadius: [4, 4, 0, 0] },
        },
        {
          name: "میانگین Demand",
          type: "bar",
          barMaxWidth: 20,
          data: scoredCats.map((c) => c.avgDemandScore),
          itemStyle: { color: "#00baa4", borderRadius: [4, 4, 0, 0] },
        },
      ],
    };
  }, [activeReport, theme]);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">سیستم گزارش ماهانه مدیریتی</h2>
            <StatusBadge label="آرشیو Append-Only + خروجی Excel و چاپی/PDF" tone="success" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            ثبت اسنپ‌شات رسمی وضعیت کل بازار، مقایسه خودکار با دوره قبلی و خروجی ساختاریافته برای مدیریت خرید
          </p>
        </div>

        <button
          type="button"
          disabled={isLoadingList}
          onClick={() => loadArchive()}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoadingList ? "animate-spin" : ""}`} />
          بروزرسانی آرشیو
        </button>
      </section>

      {/* فرم تولید دستی گزارش ماهانه جدید */}
      <form
        onSubmit={handleGenerate}
        className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-bold">تولید اسنپ‌شات گزارش ماهانه جدید</h3>
          <button
            type="submit"
            disabled={isGenerating}
            className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
          >
            {isGenerating ? "در حال تولید گزارش..." : "تولید و ذخیره گزارش ماهانه"}
          </button>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-12 gap-3">
          <label className="lg:col-span-2 space-y-1">
            <span className="block text-slate-500">ماه گزارش</span>
            <input
              type="month"
              value={reportMonth}
              onChange={(e) => setReportMonth(e.target.value)}
              dir="ltr"
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
            />
            {reportMonth && (
              <span className="block text-[10px] text-teal-600 dark:text-teal-400">
                معادل دوره: {formatYearMonth(reportMonth, numeralStyle, calendarMode)}
              </span>
            )}
          </label>

          <label className="lg:col-span-4 space-y-1">
            <span className="block text-slate-500">عنوان گزارش (اختیاری)</span>
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="پیش‌فرض: گزارش ماهانه مدیریتی بازار تجهیزات پزشکی..."
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </label>

          <label className="lg:col-span-2 space-y-1">
            <span className="block text-slate-500">حداقل اطمینان (٪)</span>
            <select
              value={minConfidence}
              onChange={(e) => setMinConfidence(Number(e.target.value))}
              className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value={40}>۴۰٪+</option>
              <option value={50}>۵۰٪+</option>
              <option value={60}>۶۰٪+</option>
              <option value={75}>۷۵٪+</option>
            </select>
          </label>

          <label className="lg:col-span-2 space-y-1">
            <span className="block text-slate-500">سقف محصولات برتر</span>
            <select
              value={topLimit}
              onChange={(e) => setTopLimit(Number(e.target.value))}
              className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value={10}>۱۰ محصول اول</option>
              <option value={20}>۲۰ محصول اول</option>
              <option value={50}>۵۰ محصول اول</option>
              <option value={100}>۱۰۰ محصول اول</option>
            </select>
          </label>

          <label className="lg:col-span-2 space-y-1">
            <span className="block text-slate-500">یادداشت کوتاه</span>
            <input
              type="text"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="یادداشت مدیر خرید..."
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </label>
        </div>
      </form>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        {/* ستون آرشیو گزارش‌های ثبت‌شده */}
        <aside className="lg:col-span-3 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden text-xs">
          <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/70 font-bold">
            آرشیو گزارش‌ها ({formatNumber(reports.length, numeralStyle)})
          </div>

          {reports.length === 0 ? (
            <div className="p-6 text-center text-slate-500">
              هنوز گزارشی ثبت نشده است. از فرم بالا اولین گزارش ماهانه را تولید کنید.
            </div>
          ) : (
            <div className="divide-y divide-slate-200 dark:divide-slate-800 max-h-[680px] overflow-y-auto">
              {reports.map((rep) => {
                const isSelected = activeReport?.id === rep.id;
                return (
                  <div
                    key={rep.id}
                    className={`p-3.5 transition-colors cursor-pointer ${
                      isSelected
                        ? "bg-teal-500/10 border-r-4 border-teal-500"
                        : "hover:bg-slate-50 dark:hover:bg-slate-800/40"
                    }`}
                    onClick={() => loadReportDetail(rep.id)}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono font-bold text-teal-700 dark:text-teal-300" dir="ltr">
                        {formatYearMonth(rep.reportMonth, numeralStyle, calendarMode)}
                      </span>
                      <span className="text-[10px] font-mono text-slate-400">
                        #{formatNumber(rep.id, numeralStyle)}
                      </span>
                    </div>
                    <div className="font-semibold mt-1 line-clamp-2">{rep.title}</div>
                    <div className="text-[10px] text-slate-500 mt-1 flex items-center justify-between gap-1">
                      <span>امتیازدار: {formatNumber(rep.kpis.scoredProductsCount, numeralStyle)}</span>
                      <span>فرصت: {formatNumber(rep.kpis.totalOpportunities, numeralStyle)}</span>
                    </div>
                    <div className="text-[10px] text-slate-400 mt-0.5">
                      {formatDateTime(rep.generatedAt, numeralStyle)}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </aside>

        {/* بدنه نمایش گزارش انتخاب‌شده */}
        <main className="lg:col-span-9 space-y-5 text-xs">
          {isLoadingDetail ? (
            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-16 text-center text-slate-500">
              در حال بارگذاری جزئیات گزارش ماهانه...
            </div>
          ) : !activeReport ? (
            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-16 text-center text-slate-500">
              هیچ گزارش ماهانه‌ای برای نمایش انتخاب نشده است. ابتدا یک گزارش جدید از بخش بالا تولید کنید.
            </div>
          ) : (
            <>
              {/* هدر گزارش و دکمه‌های خروجی */}
              <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="text-base font-bold">{activeReport.title}</h3>
                      <StatusBadge
                        label={`دوره ${formatYearMonth(activeReport.reportMonth, numeralStyle, calendarMode)}`}
                        tone="info"
                        dot
                      />
                      <span className="font-mono text-[11px] text-slate-400" dir="ltr">
                        {activeReport.scoringVersionTag}
                      </span>
                    </div>
                    <div className="text-[11px] text-slate-500">
                      تاریخ تولید: {formatDateTime(activeReport.generatedAt, numeralStyle)} • حداقل اطمینان:{" "}
                      {formatNumber(activeReport.minConfidence, numeralStyle)}٪
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={exportingFormat !== null}
                      onClick={() => handleExport("xlsx")}
                      className="px-3.5 py-2 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white font-medium disabled:opacity-40"
                    >
                      {exportingFormat === "xlsx" ? "در حال ساخت Excel..." : "خروجی Excel (۵ شیت)"}
                    </button>
                    <button
                      type="button"
                      disabled={exportingFormat !== null}
                      onClick={() => handleExport("html")}
                      className="px-3.5 py-2 rounded-xl bg-sky-600 hover:bg-sky-700 text-white font-medium disabled:opacity-40"
                    >
                      {exportingFormat === "html" ? "در حال ساخت HTML..." : "خروجی چاپی / PDF"}
                    </button>
                    <button
                      type="button"
                      onClick={() => setDeleteTargetId(activeReport.id)}
                      className="px-3 py-2 rounded-xl border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
                    >
                      حذف گزارش
                    </button>
                  </div>
                </div>

                {/* بنر مقایسه با دوره قبل و یادداشت */}
                <div className="p-3.5 rounded-xl border border-teal-500/30 bg-teal-500/5 space-y-1.5">
                  <div className="font-semibold text-teal-800 dark:text-teal-200">
                    {activeReport.comparison.note}
                  </div>
                  {activeReport.comparison.comparable && (
                    <div className="flex flex-wrap gap-4 text-[11px] text-slate-600 dark:text-slate-300">
                      <span>
                        تغییر امتیازدارها:{" "}
                        <strong>{formatSignedDelta(activeReport.comparison.scoredDelta, numeralStyle)}</strong>
                      </span>
                      <span>
                        تغییر صعودی‌ها:{" "}
                        <strong>{formatSignedDelta(activeReport.comparison.risingDelta, numeralStyle)}</strong>
                      </span>
                      <span>
                        تغییر فرصت‌ها:{" "}
                        <strong>{formatSignedDelta(activeReport.comparison.opportunitiesDelta, numeralStyle)}</strong>
                      </span>
                      <span>
                        تغییر میانگین Demand:{" "}
                        <strong>{formatSignedDelta(activeReport.comparison.avgDemandDelta, numeralStyle)}</strong>
                      </span>
                      <span>
                        تغییر میانگین فرصت تجاری:{" "}
                        <strong>{formatSignedDelta(activeReport.comparison.avgBusinessDelta, numeralStyle)}</strong>
                      </span>
                    </div>
                  )}
                  {activeReport.notes && (
                    <div className="text-slate-600 dark:text-slate-300 pt-1 border-t border-teal-500/20">
                      <strong>یادداشت مدیریتی:</strong> {activeReport.notes}
                    </div>
                  )}
                </div>

                {/* ۸ کارت شاخص کلیدی واقعی */}
                <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
                  <div className="p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">محصولات فعال / امتیازدار</div>
                    <div className="text-lg font-bold mt-1">
                      {formatNumber(activeReport.kpis.scoredProductsCount, numeralStyle)}{" "}
                      <span className="text-xs font-normal text-slate-400">
                        از {formatNumber(activeReport.kpis.totalActiveProducts, numeralStyle)}
                      </span>
                    </div>
                  </div>

                  <div className="p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">میانگین فرصت تجاری / Demand</div>
                    <div className="text-lg font-bold text-sky-600 dark:text-sky-400 mt-1">
                      {activeReport.kpis.avgBusinessOpportunityScore !== null
                        ? formatNumber(activeReport.kpis.avgBusinessOpportunityScore, numeralStyle)
                        : "—"}
                      <span className="text-xs font-normal text-slate-400 mx-1">/</span>
                      <span className="text-teal-600 dark:text-teal-400">
                        {activeReport.kpis.avgDemandScore !== null
                          ? formatNumber(activeReport.kpis.avgDemandScore, numeralStyle)
                          : "—"}
                      </span>
                    </div>
                  </div>

                  <div className="p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">فرصت‌های جدید / اولویت بالا</div>
                    <div className="text-lg font-bold text-emerald-600 dark:text-emerald-400 mt-1">
                      {formatNumber(activeReport.kpis.totalOpportunities, numeralStyle)} /{" "}
                      {formatNumber(activeReport.kpis.highPriorityCount, numeralStyle)}
                    </div>
                  </div>

                  <div className="p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">تحلیل AI ماه (هزینه)</div>
                    <div className="text-lg font-bold mt-1">
                      {formatNumber(activeReport.kpis.monthAiAnalysesCount, numeralStyle)}{" "}
                      <span className="text-xs font-mono text-slate-400" dir="ltr">
                        (${activeReport.kpis.monthAiCostUsd.toFixed(4)})
                      </span>
                    </div>
                  </div>
                </div>
              </section>

              {/* نمودارهای تحلیلی گزارش ماهانه */}
              <section className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                {trendChartOption && (
                  <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-2">
                    <h4 className="font-bold text-sm">توزیع روندها و اولویت سرمایه‌گذاری</h4>
                    <EChartBox option={trendChartOption} height={240} />
                  </div>
                )}

                <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-2">
                  <h4 className="font-bold text-sm">میانگین امتیاز برترین دسته‌بندی‌های پزشکی</h4>
                  {categoryChartOption ? (
                    <EChartBox option={categoryChartOption} height={240} />
                  ) : (
                    <div className="h-[240px] flex items-center justify-center text-slate-500">
                      هنوز دسته‌بندی دارای محصول امتیازدهی‌شده در این گزارش ثبت نشده است.
                    </div>
                  )}
                </div>
              </section>

              {/* جدول برترین محصولات دوره */}
              <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
                <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
                  برترین محصولات دوره ({formatNumber(activeReport.topProducts.length, numeralStyle)})
                </div>
                <div className="overflow-x-auto">
                  <table className="w-full text-right border-collapse">
                    <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                      <tr>
                        <th className="px-3 py-2.5 text-center">رتبه</th>
                        <th className="px-3 py-2.5">محصول</th>
                        <th className="px-3 py-2.5">فرصت تجاری</th>
                        <th className="px-3 py-2.5">Demand</th>
                        <th className="px-3 py-2.5">جستجو / ماه</th>
                        <th className="px-3 py-2.5">حاشیه سود</th>
                        <th className="px-3 py-2.5">عملیات</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                      {activeReport.topProducts.length === 0 ? (
                        <tr>
                          <td colSpan={7} className="px-4 py-8 text-center text-slate-500">
                            محصول امتیازدهی‌شده‌ای در این اسنپ‌شات ثبت نشده است.
                          </td>
                        </tr>
                      ) : (
                        activeReport.topProducts.map((it) => (
                          <tr key={it.productId} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                            <td className="px-3 py-2 text-center font-bold text-slate-500">
                              #{formatNumber(it.rank, numeralStyle)}
                            </td>
                            <td className="px-3 py-2 max-w-[230px]">
                              <div className="font-semibold truncate">{it.productName}</div>
                              <div className="text-[10px] text-slate-400">
                                {it.brand || "بدون برند"} {it.categoryName ? `• ${it.categoryName}` : ""}
                              </div>
                            </td>
                            <td className="px-3 py-2 font-bold text-sky-600 dark:text-sky-400">
                              {it.businessOpportunityScore !== null
                                ? formatNumber(it.businessOpportunityScore, numeralStyle)
                                : "—"}
                            </td>
                            <td className="px-3 py-2 font-bold text-teal-600 dark:text-teal-400">
                              {it.demandScore !== null
                                ? formatNumber(it.demandScore, numeralStyle)
                                : "—"}
                            </td>
                            <td className="px-3 py-2">
                              {formatNumber(it.avgMonthlySearches, numeralStyle)}
                            </td>
                            <td className="px-3 py-2 text-emerald-600 dark:text-emerald-400">
                              {it.profitMarginPct !== null
                                ? `${formatNumber(it.profitMarginPct, numeralStyle)}٪`
                                : "—"}
                            </td>
                            <td className="px-3 py-2">
                              <button
                                type="button"
                                onClick={() => setDetailTarget({ id: it.productId, tab: "score" })}
                                className="px-2.5 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 text-[11px]"
                              >
                                پرونده
                              </button>
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </section>

              {/* جدول فرصت‌های شناسایی‌شده و گزیده تحلیل‌های AI */}
              {activeReport.opportunities.length > 0 && (
                <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
                  <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
                    فرصت‌های کلیدی بازار در این دوره ({formatNumber(activeReport.opportunities.length, numeralStyle)})
                  </div>
                  <div className="overflow-x-auto">
                    <table className="w-full text-right border-collapse">
                      <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                        <tr>
                          <th className="px-3 py-2.5">محصول</th>
                          <th className="px-3 py-2.5">نوع فرصت</th>
                          <th className="px-3 py-2.5">امتیاز</th>
                          <th className="px-3 py-2.5">پیشنهاد اجرایی</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                        {activeReport.opportunities.map((opp, i) => (
                          <tr key={`${opp.product.productId}-${opp.opportunityType}-${i}`}>
                            <td className="px-3 py-2 font-semibold">{opp.product.productName}</td>
                            <td className="px-3 py-2 whitespace-nowrap">
                              <StatusBadge label={opp.opportunityTypeLabel} tone="info" />
                            </td>
                            <td className="px-3 py-2 font-bold text-teal-600 dark:text-teal-400">
                              {formatNumber(opp.opportunityScore, numeralStyle)}
                            </td>
                            <td className="px-3 py-2 text-slate-600 dark:text-slate-300">
                              {opp.actionHint}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </section>
              )}

              {activeReport.aiHighlights.length > 0 && (
                <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3">
                  <h4 className="font-bold text-sm">
                    گزیده تحلیل‌های هوش مصنوعی ({formatNumber(activeReport.aiHighlights.length, numeralStyle)})
                  </h4>
                  <div className="space-y-2.5">
                    {activeReport.aiHighlights.map((aiRec) => {
                      const meta = aiVerdictMeta(aiRec.marketVerdict);
                      return (
                        <div
                          key={aiRec.id}
                          className="p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/50 space-y-1"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className="font-bold">{aiRec.productName}</span>
                              <StatusBadge label={meta.label} tone={meta.tone} dot />
                            </div>
                            <button
                              type="button"
                              onClick={() => setDetailTarget({ id: aiRec.productId, tab: "ai" })}
                              className="text-teal-600 dark:text-teal-400 hover:underline text-[11px]"
                            >
                              مشاهده کامل
                            </button>
                          </div>
                          <p className="text-slate-600 dark:text-slate-300 leading-5">
                            {aiRec.executiveSummary}
                          </p>
                        </div>
                      );
                    })}
                  </div>
                </section>
              )}
            </>
          )}
        </main>
      </div>

      <ProductIntelligenceModal
        productId={detailTarget?.id ?? null}
        initialTab={detailTarget?.tab ?? "score"}
        onClose={() => setDetailTarget(null)}
      />

      <ConfirmDialog
        open={deleteTargetId !== null}
        title="حذف گزارش ماهانه از آرشیو"
        description="آیا از حذف این گزارش ماهانه مطمئن هستید؟ این عملیات فقط رکورد اسنپ‌شات گزارش را حذف می‌کند و هیچ تغییری در محصولات یا تاریخچه امتیازها ایجاد نمی‌نماید."
        confirmLabel="تأیید و حذف گزارش"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmDelete}
        onCancel={() => setDeleteTargetId(null)}
      />
    </div>
  );
}