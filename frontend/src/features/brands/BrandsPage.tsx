import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  analyzeBrandsBatch,
  listBrandAnalytics,
  type BrandAnalysisItem,
  type BrandComparisonResult,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";

interface BrandsPageProps {
  onDatabaseChanged: () => void;
}

function recStatusBadge(status: BrandAnalysisItem["recommendationStatus"]): {
  label: string;
  tone: BadgeTone;
} {
  switch (status) {
    case "recommended":
      return { label: "پیشنهادی (مبتنی بر داده)", tone: "success" };
    case "watch":
      return { label: "در حال پایش", tone: "info" };
    case "low_demand":
      return { label: "تقاضای پایین", tone: "warning" };
    default:
      return { label: "نامشخص (داده ناکافی)", tone: "neutral" };
  }
}

export function BrandsPage({ onDatabaseChanged }: BrandsPageProps) {
  const { numeralStyle, theme, addToast } = useUI();

  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [onlyGrowing, setOnlyGrowing] = useState(false);
  const [onlyWithData, setOnlyWithData] = useState(false);
  const [onlyRecommended, setOnlyRecommended] = useState(false);
  const [providerFilter, setProviderFilter] = useState("all");
  const [geoFilter, setGeoFilter] = useState("all");
  const [batchLimit, setBatchLimit] = useState(500);

  const [result, setResult] = useState<BrandComparisonResult | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isAnalyzing, setIsAnalyzing] = useState(false);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedSearch(searchInput.trim()), 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const loadBrands = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await listBrandAnalytics({
        search: debouncedSearch,
        onlyGrowing,
        onlyWithData,
        onlyRecommended,
        providerName: providerFilter,
        geoScope: geoFilter,
        limit: 200,
      });
      setResult(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تحلیل برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [debouncedSearch, onlyGrowing, onlyWithData, onlyRecommended, providerFilter, geoFilter, addToast]);

  useEffect(() => {
    loadBrands();
  }, [loadBrands]);

  const handleRunBatch = async () => {
    setIsAnalyzing(true);
    try {
      const run = await analyzeBrandsBatch(batchLimit);
      addToast({
        title: "تحلیل گروهی برندها با موفقیت ثبت شد",
        description: `${formatNumber(run.analyzedProducts, numeralStyle)} محصول بررسی و ${formatNumber(run.savedRecords, numeralStyle)} رکورد تاریخی برند ذخیره شد.`,
        tone: "success",
      });
      await loadBrands();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای تحلیل برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAnalyzing(false);
    }
  };

  const brandsWithDemand = useMemo(
    () =>
      (result?.brands ?? [])
        .filter((b) => b.dataStatus === "data_available" && b.demandMetric !== null)
        .slice(0, 12),
    [result]
  );

  const demandBarOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const labels = brandsWithDemand.map((b) =>
      b.brandFa ? `${b.brandName} (${b.brandFa})` : b.brandName
    );
    const values = brandsWithDemand.map((b) => b.demandMetric ?? 0);

    return {
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
      },
      grid: { left: 24, right: 24, top: 24, bottom: 56, containLabel: true },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: axisColor, rotate: labels.length > 6 ? 25 : 0, fontSize: 11 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: "تقاضای جستجوی ثبت‌شده",
          type: "bar",
          barMaxWidth: 38,
          data: values,
          itemStyle: {
            color: "#00baa4",
            borderRadius: [6, 6, 0, 0],
          },
        },
      ],
    };
  }, [brandsWithDemand, theme]);

  const sharePieOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const shareItems = (result?.brands ?? [])
      .filter((b) => b.demandSharePct !== null && b.demandSharePct > 0)
      .slice(0, 10);

    return {
      tooltip: {
        trigger: "item",
        formatter: "{b}: {c}٪",
      },
      legend: {
        bottom: 0,
        textStyle: { color: isDark ? "#cbd5e1" : "#334155", fontSize: 11 },
      },
      series: [
        {
          name: "سهم تقاضا",
          type: "pie",
          radius: ["42%", "70%"],
          center: ["50%", "44%"],
          avoidLabelOverlap: true,
          itemStyle: { borderRadius: 6, borderWidth: 2, borderColor: isDark ? "#0f172a" : "#ffffff" },
          label: { show: true, formatter: "{b}\n{c}٪", fontSize: 11 },
          data: shareItems.map((b) => ({
            name: b.brandFa ? `${b.brandName} (${b.brandFa})` : b.brandName,
            value: b.demandSharePct ?? 0,
          })),
        },
      ],
    };
  }, [result, theme]);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">تحلیل برندهای تجهیزات پزشکی</h2>
            <StatusBadge label="مقایسه کنترل‌شده + بدون داده‌سازی" tone="info" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            شناسایی برندهای مرتبط، سنجش رشد واقعی، مقایسه سهم تقاضا (صرفاً با منبع و دوره همسان) و اعلام وضعیت نامشخص در صورت کمبود داده
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select
            value={batchLimit}
            onChange={(e) => setBatchLimit(Number(e.target.value))}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value={200}>تحلیل {formatNumber(200, numeralStyle)} محصول</option>
            <option value={500}>تحلیل {formatNumber(500, numeralStyle)} محصول</option>
            <option value={2000}>تحلیل {formatNumber(2000, numeralStyle)} محصول</option>
            <option value={12000}>تحلیل کل کاتالوگ</option>
          </select>

          <button
            type="button"
            disabled={isAnalyzing}
            onClick={handleRunBatch}
            className="px-4 py-2 rounded-xl font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-50"
          >
            {isAnalyzing ? "در حال تحلیل برندها..." : "اجرای تحلیل گروهی برندها"}
          </button>

          <button
            type="button"
            disabled={isLoading}
            onClick={loadBrands}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">کل برندهای شناسایی‌شده</div>
          <div className="text-2xl font-bold">
            {formatNumber(result?.totalBrands ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">برندهای دارای داده معتبر</div>
          <div className="text-2xl font-bold text-teal-600 dark:text-teal-400">
            {formatNumber(result?.knownBrandsCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">برندهای در حال رشد (۱۰٪+)</div>
          <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400">
            {formatNumber(result?.growingBrandsCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">وضعیت نامشخص (داده ناکافی)</div>
          <div className="text-2xl font-bold text-slate-500">
            {formatNumber(result?.unknownBrandsCount ?? 0, numeralStyle)}
          </div>
        </div>
      </section>

      {result && (
        <section
          className={`rounded-2xl border p-4 text-xs flex flex-wrap items-center justify-between gap-3 ${
            result.comparable
              ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-800 dark:text-emerald-200"
              : "border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-200"
          }`}
        >
          <div>
            <strong>وضعیت قابلیت مقایسه سهم تقاضا:</strong> {result.comparabilityReason}
          </div>
          {result.providerName && (
            <StatusBadge
              label={`${result.providerName} (${result.geoScope})`}
              tone={result.comparable ? "success" : "warning"}
            />
          )}
        </section>
      )}

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-5 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">مقایسه تقاضای جستجوی ثبت‌شده برندها</h3>
            <StatusBadge label="Apache ECharts" tone="info" />
          </div>
          {brandsWithDemand.length === 0 ? (
            <div className="h-[280px] flex items-center justify-center text-center text-slate-500 px-6">
              هنوز متریک جستجوی واقعی برای کلیدواژه‌های برندی ثبت نشده است. پس از ورود فایل متریک یا استعلام Google Ads و کلیک روی «اجرای تحلیل گروهی برندها»، نمودار واقعی نمایش داده می‌شود.
            </div>
          ) : (
            <EChartBox option={demandBarOption} height={280} />
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">نمودار سهم تقاضای برندها</h3>
            <StatusBadge
              label={result?.comparable ? "قابل مقایسه (هم‌منبع)" : "غیرفعال تا همسانی منبع"}
              tone={result?.comparable ? "success" : "warning"}
            />
          </div>
          {!result?.comparable ? (
            <div className="h-[280px] flex items-center justify-center text-center text-slate-500 px-6">
              {result?.comparabilityReason ||
                "برای نمایش سهم تقاضا، حداقل ۲ برند با داده معتبر از منبع و محدوده جغرافیایی یکسان لازم است."}
            </div>
          ) : (
            <EChartBox option={sharePieOption} height={280} />
          )}
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="جستجوی نام برند (فارسی یا انگلیسی)..."
            className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={providerFilter}
            onChange={(e) => setProviderFilter(e.target.value)}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه منابع داده</option>
            <option value="google_ads">google_ads</option>
            <option value="keyword_planner_csv">keyword_planner_csv</option>
            <option value="google_search_console">google_search_console</option>
            <option value="manual_keyword_import">manual_keyword_import</option>
          </select>

          <select
            value={geoFilter}
            onChange={(e) => setGeoFilter(e.target.value)}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه محدوده‌های جغرافیایی</option>
            <option value="Global-All">Global-All</option>
            <option value="Global-FA">Global-FA</option>
            <option value="IR">IR</option>
          </select>

          <div className="flex items-center justify-end gap-3 flex-wrap">
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={onlyWithData}
                onChange={(e) => setOnlyWithData(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>دارای داده</span>
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={onlyGrowing}
                onChange={(e) => setOnlyGrowing(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>رو‌به‌رشد</span>
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={onlyRecommended}
                onChange={(e) => setOnlyRecommended(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>پیشنهادی</span>
            </label>
          </div>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-4 py-3 font-semibold">برند</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">محصولات کاتالوگ</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">تقاضای جستجو</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">سهم تقاضا</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">رشد ۶ماهه</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">اطمینان داده</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">وضعیت پیشنهادی</th>
                <th className="px-4 py-3 font-semibold">توضیح تحلیلی</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {!result || result.brands.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-6 py-12 text-center text-slate-500">
                    {isLoading
                      ? "در حال بارگذاری لیست برندها..."
                      : "برندی با فیلترهای انتخاب‌شده یافت نشد."}
                  </td>
                </tr>
              ) : (
                result.brands.map((b) => {
                  const rec = recStatusBadge(b.recommendationStatus);
                  return (
                    <tr key={b.brandName} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-3">
                        <div className="font-bold">{b.brandName}</div>
                        {b.brandFa && (
                          <div className="text-[11px] text-slate-500">{b.brandFa}</div>
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {formatNumber(b.productCount, numeralStyle)} محصول
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap font-semibold">
                        {b.demandMetric !== null
                          ? formatNumber(Math.round(b.demandMetric), numeralStyle)
                          : "—"}
                        {b.providerName && (
                          <div className="text-[10px] font-mono text-slate-400" dir="ltr">
                            {b.providerName} ({b.geoScope})
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap font-semibold text-teal-600 dark:text-teal-400">
                        {b.demandSharePct !== null
                          ? `${formatNumber(b.demandSharePct, numeralStyle)}٪`
                          : "—"}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {b.growthPct !== null ? (
                          <span
                            className={`font-semibold ${
                              b.growthPct > 0
                                ? "text-emerald-600 dark:text-emerald-400"
                                : b.growthPct < 0
                                ? "text-rose-600 dark:text-rose-400"
                                : "text-slate-500"
                            }`}
                          >
                            {b.growthPct > 0 ? "+" : ""}
                            {formatNumber(b.growthPct, numeralStyle)}٪
                          </span>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {b.dataConfidence > 0
                          ? `${formatNumber(b.dataConfidence, numeralStyle)}٪`
                          : "—"}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <StatusBadge label={rec.label} tone={rec.tone} dot />
                      </td>
                      <td className="px-4 py-3 text-[11px] text-slate-600 dark:text-slate-300 max-w-xs leading-5">
                        {b.recommendationReason}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}