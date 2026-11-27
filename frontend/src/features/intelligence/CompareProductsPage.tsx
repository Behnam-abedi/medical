import { useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  listProducts,
  type ProductListItem,
  type ProductListQuery,
} from "../../lib/bridge";
import {
  compareProducts,
  getTopProducts,
  type ProductComparisonResult,
} from "../../lib/intelligenceBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber, formatToman } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";
import {
  ProductIntelligenceModal,
  type DetailTab,
} from "../products/ProductIntelligenceModal";

interface SelectedChip {
  id: number;
  name: string;
  brand: string;
}

const CHART_PALETTE = [
  "#00baa4",
  "#0284c7",
  "#f59e0b",
  "#e11d48",
  "#8b5cf6",
  "#16a34a",
  "#ec4899",
  "#06b6d4",
  "#ea580c",
  "#64748b",
];

function buildSearchQuery(search: string): ProductListQuery {
  return {
    search,
    brand: "",
    categoryId: null,
    uncategorizedOnly: false,
    processingStatus: "all",
    stockStatus: "all",
    priceFilter: "all",
    trendDirection: "all",
    competition: "all",
    minDemandScore: null,
    maxDemandScore: null,
    minBusinessScore: null,
    maxBusinessScore: null,
    minConfidence: null,
    maxConfidence: null,
    minSearchVolume: null,
    maxSearchVolume: null,
    minQoqGrowth: null,
    maxQoqGrowth: null,
    minYoyGrowth: null,
    maxYoyGrowth: null,
    onlyIncompleteData: false,
    onlyWithErrors: false,
    sortBy: "demand_score",
    sortDir: "desc",
    page: 1,
    pageSize: 12,
  };
}

export function CompareProductsPage() {
  const { numeralStyle, theme, addToast } = useUI();

  const [searchInput, setSearchInput] = useState("");
  const [searchResults, setSearchResults] = useState<ProductListItem[]>([]);
  const [isSearching, setIsSearching] = useState(false);

  const [selected, setSelected] = useState<SelectedChip[]>([]);
  const [comparison, setComparison] = useState<ProductComparisonResult | null>(null);
  const [isComparing, setIsComparing] = useState(false);
  const [detailTarget, setDetailTarget] = useState<{ id: number; tab: DetailTab } | null>(null);

  useEffect(() => {
    const t = window.setTimeout(async () => {
      setIsSearching(true);
      try {
        const res = await listProducts(buildSearchQuery(searchInput.trim()));
        setSearchResults(res.items);
      } catch {
        setSearchResults([]);
      } finally {
        setIsSearching(false);
      }
    }, 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const addProduct = (item: SelectedChip) => {
    if (selected.some((s) => s.id === item.id)) return;
    if (selected.length >= 10) {
      addToast({ title: "حداکثر ۱۰ محصول قابل مقایسه هم‌زمان هستند", tone: "warning" });
      return;
    }
    setSelected((prev) => [...prev, item]);
  };

  const removeProduct = (id: number) => {
    setSelected((prev) => prev.filter((s) => s.id !== id));
  };

  const runComparison = async (ids: number[]) => {
    if (ids.length < 2) {
      addToast({ title: "حداقل ۲ محصول برای مقایسه انتخاب کنید", tone: "warning" });
      return;
    }
    setIsComparing(true);
    try {
      const res = await compareProducts(ids);
      setComparison(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای مقایسه گروهی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsComparing(false);
    }
  };

  const handleLoadTop5 = async () => {
    try {
      const top = await getTopProducts({
        search: "",
        brand: "all",
        categoryId: null,
        trendDirection: "all",
        competition: "all",
        sortBy: "business_opportunity",
        minConfidence: 40,
        limit: 5,
      });
      if (top.items.length < 2) {
        addToast({
          title: "حداقل ۲ محصول امتیازدهی‌شده برای بارگذاری سریع یافت نشد",
          tone: "warning",
        });
        return;
      }
      const chips: SelectedChip[] = top.items.map((it) => ({
        id: it.productId,
        name: it.productName,
        brand: it.brand,
      }));
      setSelected(chips);
      await runComparison(chips.map((c) => c.id));
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری محصولات برتر",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const trendMultiLineOption = useMemo<EChartsOption | null>(() => {
    if (!comparison || !comparison.trendChartComparable || comparison.unifiedMonths.length === 0) {
      return null;
    }
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const series = comparison.items.map((it, idx) => {
      const byYM = new Map<string, number | null>();
      for (const pt of it.trend.series24m) {
        byYM.set(pt.yearMonth, pt.value);
      }
      const shortName =
        it.product.productName.length > 26
          ? `${it.product.productName.slice(0, 26)}…`
          : it.product.productName;
      return {
        name: shortName,
        type: "line" as const,
        smooth: 0.2,
        connectNulls: false, // حفظ شکاف واقعی ماه‌های بدون داده
        symbolSize: 6,
        lineStyle: { width: 2.2, color: CHART_PALETTE[idx % CHART_PALETTE.length] },
        itemStyle: { color: CHART_PALETTE[idx % CHART_PALETTE.length] },
        data: comparison.unifiedMonths.map((ym) => byYM.get(ym) ?? null),
      };
    });

    return {
      tooltip: { trigger: "axis" },
      legend: { bottom: 0, textStyle: { color: axisColor, fontSize: 11 } },
      grid: { left: 24, right: 24, top: 24, bottom: 72, containLabel: true },
      xAxis: {
        type: "category",
        data: comparison.unifiedMonths,
        axisLabel: { color: axisColor, rotate: 30, fontSize: 10 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series,
    };
  }, [comparison, theme]);

  const scoresCompareOption = useMemo<EChartsOption | null>(() => {
    if (!comparison || comparison.items.length === 0) return null;
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const labels = comparison.items.map((it) =>
      it.product.productName.length > 20
        ? `${it.product.productName.slice(0, 20)}…`
        : it.product.productName
    );

    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      legend: { top: 0, textStyle: { color: axisColor, fontSize: 11 } },
      grid: { left: 20, right: 20, top: 34, bottom: 52, containLabel: true },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: axisColor, rotate: 20, fontSize: 10 },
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
          name: "فرصت تجاری",
          type: "bar",
          barMaxWidth: 20,
          data: comparison.items.map((it) => it.product.businessOpportunityScore),
          itemStyle: { color: "#0284c7", borderRadius: [4, 4, 0, 0] },
        },
        {
          name: "Demand Score",
          type: "bar",
          barMaxWidth: 20,
          data: comparison.items.map((it) => it.product.demandScore),
          itemStyle: { color: "#00baa4", borderRadius: [4, 4, 0, 0] },
        },
        {
          name: "اطمینان داده",
          type: "bar",
          barMaxWidth: 20,
          data: comparison.items.map((it) => it.product.dataConfidence),
          itemStyle: { color: "#94a3b8", borderRadius: [4, 4, 0, 0] },
        },
      ],
    };
  }, [comparison, theme]);

  const highlightCls = (winnerId: number | null, currentId: number) =>
    winnerId !== null && winnerId === currentId
      ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 font-bold"
      : "";

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">مقایسه گروهی محصولات (۲ تا ۱۰ محصول)</h2>
            <StatusBadge label="کنترل همسانی منبع + نمودار ECharts" tone="info" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            مقایسه هم‌زمان تقاضا، فرصت تجاری، رشد، حاشیه سود و سری ۲۴ ماهه بدون ترکیب منابع نامتجانس
          </p>
        </div>

        <button
          type="button"
          onClick={handleLoadTop5}
          className="px-3.5 py-2 rounded-xl text-xs border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 hover:bg-teal-500/20 font-medium"
        >
          بارگذاری سریع ۵ محصول برتر
        </button>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4 text-xs">
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
          <div className="lg:col-span-6 space-y-2">
            <label className="block font-semibold">۱. جستجو و افزودن محصول به سبد مقایسه</label>
            <input
              type="text"
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder="نام محصول یا برند را جستجو کنید..."
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <div className="max-h-48 overflow-y-auto rounded-xl border border-slate-200 dark:border-slate-800 divide-y divide-slate-200 dark:divide-slate-800">
              {isSearching ? (
                <div className="p-4 text-center text-slate-500">در حال جستجو...</div>
              ) : searchResults.length === 0 ? (
                <div className="p-4 text-center text-slate-500">محصولی یافت نشد.</div>
              ) : (
                searchResults.map((p) => {
                  const already = selected.some((s) => s.id === p.id);
                  return (
                    <div
                      key={p.id}
                      className="px-3 py-2 flex items-center justify-between gap-2 hover:bg-slate-50 dark:hover:bg-slate-800/40"
                    >
                      <div className="min-w-0">
                        <div className="font-medium truncate">{p.name}</div>
                        <div className="text-[10px] text-slate-400">
                          #{formatNumber(p.id, numeralStyle)} • {p.brand || "بدون برند"} • Demand:{" "}
                          {p.demandScore !== null ? formatNumber(p.demandScore, numeralStyle) : "—"}
                        </div>
                      </div>
                      <button
                        type="button"
                        disabled={already || selected.length >= 10}
                        onClick={() => addProduct({ id: p.id, name: p.name, brand: p.brand })}
                        className="px-2.5 py-1 rounded-lg bg-teal-600 text-white text-[11px] shrink-0 disabled:opacity-35"
                      >
                        {already ? "انتخاب‌شده" : "+ افزودن"}
                      </button>
                    </div>
                  );
                })
              )}
            </div>
          </div>

          <div className="lg:col-span-6 flex flex-col justify-between gap-3">
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-semibold">
                  ۲. محصولات انتخاب‌شده ({formatNumber(selected.length, numeralStyle)} از ۱۰)
                </span>
                {selected.length > 0 && (
                  <button
                    type="button"
                    onClick={() => {
                      setSelected([]);
                      setComparison(null);
                    }}
                    className="text-rose-600 dark:text-rose-400 hover:underline text-[11px]"
                  >
                    پاک کردن همه
                  </button>
                )}
              </div>

              {selected.length === 0 ? (
                <div className="p-6 rounded-xl border border-dashed border-slate-300 dark:border-slate-700 text-center text-slate-500">
                  بین ۲ تا ۱۰ محصول از ستون راست اضافه کنید یا روی «بارگذاری سریع ۵ محصول برتر» کلیک نمایید.
                </div>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {selected.map((chip, idx) => (
                    <span
                      key={chip.id}
                      className="inline-flex items-center gap-2 px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                    >
                      <span
                        className="w-2.5 h-2.5 rounded-full shrink-0"
                        style={{ backgroundColor: CHART_PALETTE[idx % CHART_PALETTE.length] }}
                      />
                      <span className="max-w-[180px] truncate">{chip.name}</span>
                      <button
                        type="button"
                        onClick={() => removeProduct(chip.id)}
                        className="text-slate-400 hover:text-rose-500"
                      >
                        <Icon name="close" className="w-3.5 h-3.5" />
                      </button>
                    </span>
                  ))}
                </div>
              )}
            </div>

            <button
              type="button"
              disabled={isComparing || selected.length < 2}
              onClick={() => runComparison(selected.map((s) => s.id))}
              className="w-full py-2.5 px-4 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
            >
              {isComparing
                ? "در حال ساخت ماتریس مقایسه..."
                : `اجرای مقایسه گروهی (${formatNumber(selected.length, numeralStyle)} محصول)`}
            </button>
          </div>
        </div>
      </section>

      {comparison && (
        <>
          <section
            className={`rounded-2xl border p-4 text-xs ${
              comparison.trendChartComparable
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-800 dark:text-emerald-200"
                : "border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-200"
            }`}
          >
            <strong>وضعیت قابلیت مقایسه سری ۲۴ ماهه:</strong> {comparison.comparabilityNote}
          </section>

          <section className="grid grid-cols-1 lg:grid-cols-2 gap-5 text-xs">
            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-bold">مقایسه روند ۲۴ ماهه (با حفظ شکاف‌های واقعی)</h3>
                <StatusBadge
                  label={comparison.trendChartComparable ? "قابل مقایسه" : "نامتجانس / بدون داده"}
                  tone={comparison.trendChartComparable ? "success" : "warning"}
                />
              </div>
              {trendMultiLineOption ? (
                <EChartBox option={trendMultiLineOption} height={300} />
              ) : (
                <div className="h-[300px] flex items-center justify-center text-center text-slate-500 px-6">
                  {comparison.comparabilityNote}
                </div>
              )}
            </div>

            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-bold">مقایسه امتیازهای تقاضا، فرصت تجاری و اطمینان</h3>
                <StatusBadge label="Apache ECharts" tone="info" />
              </div>
              {scoresCompareOption && <EChartBox option={scoresCompareOption} height={300} />}
            </div>
          </section>

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
              جدول مقایسه شاخص به شاخص (برترین هر شاخص با رنگ سبز برجسته شده است)
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-4 py-3 font-semibold min-w-[160px]">شاخص مقایسه</th>
                    {comparison.items.map((it, idx) => (
                      <th key={it.product.productId} className="px-3 py-3 font-semibold min-w-[160px]">
                        <div className="flex items-center gap-1.5">
                          <span
                            className="w-2.5 h-2.5 rounded-full shrink-0"
                            style={{ backgroundColor: CHART_PALETTE[idx % CHART_PALETTE.length] }}
                          />
                          <span className="truncate max-w-[150px]" title={it.product.productName}>
                            {it.product.productName}
                          </span>
                        </div>
                        <div className="text-[10px] font-normal text-slate-400 mt-0.5">
                          {it.product.brand || "بدون برند"}
                        </div>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">امتیاز فرصت تجاری</td>
                    {comparison.items.map((it) => (
                      <td
                        key={it.product.productId}
                        className={`px-3 py-2.5 ${highlightCls(
                          comparison.highlights.bestOpportunityProductId,
                          it.product.productId
                        )}`}
                      >
                        {it.product.businessOpportunityScore !== null
                          ? `${formatNumber(it.product.businessOpportunityScore, numeralStyle)} / ۱۰۰`
                          : "داده ناکافی"}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">امتیاز تقاضا (Demand)</td>
                    {comparison.items.map((it) => (
                      <td
                        key={it.product.productId}
                        className={`px-3 py-2.5 ${highlightCls(
                          comparison.highlights.bestDemandProductId,
                          it.product.productId
                        )}`}
                      >
                        {it.product.demandScore !== null
                          ? `${formatNumber(it.product.demandScore, numeralStyle)} / ۱۰۰`
                          : "داده ناکافی"}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">اطمینان داده</td>
                    {comparison.items.map((it) => (
                      <td key={it.product.productId} className="px-3 py-2.5">
                        {formatNumber(it.product.dataConfidence, numeralStyle)}٪
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">میانگین جستجوی ماهانه</td>
                    {comparison.items.map((it) => (
                      <td
                        key={it.product.productId}
                        className={`px-3 py-2.5 ${highlightCls(
                          comparison.highlights.highestVolumeProductId,
                          it.product.productId
                        )}`}
                      >
                        {formatNumber(it.product.avgMonthlySearches, numeralStyle)}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">رشد تعدیل‌شده (QoQ / YoY)</td>
                    {comparison.items.map((it) => (
                      <td
                        key={it.product.productId}
                        className={`px-3 py-2.5 ${highlightCls(
                          comparison.highlights.fastestGrowingProductId,
                          it.product.productId
                        )}`}
                      >
                        {it.product.qoqGrowthPct !== null
                          ? `${it.product.qoqGrowthPct > 0 ? "+" : ""}${formatNumber(
                              it.product.qoqGrowthPct,
                              numeralStyle
                            )}٪`
                          : it.product.yoyGrowthPct !== null
                          ? `${it.product.yoyGrowthPct > 0 ? "+" : ""}${formatNumber(
                              it.product.yoyGrowthPct,
                              numeralStyle
                            )}٪`
                          : "—"}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">حاشیه سود واقعی</td>
                    {comparison.items.map((it) => (
                      <td
                        key={it.product.productId}
                        className={`px-3 py-2.5 ${highlightCls(
                          comparison.highlights.bestMarginProductId,
                          it.product.productId
                        )}`}
                      >
                        {it.product.profitMarginPct !== null
                          ? `${formatNumber(it.product.profitMarginPct, numeralStyle)}٪`
                          : "ثبت نشده"}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">قیمت فروش / خرید</td>
                    {comparison.items.map((it) => (
                      <td key={it.product.productId} className="px-3 py-2.5">
                        <div>{formatToman(it.product.sellPrice, numeralStyle)}</div>
                        <div className="text-[10px] text-slate-400">
                          خرید: {formatToman(it.product.buyPrice, numeralStyle)}
                        </div>
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">رقابت / موجودی</td>
                    {comparison.items.map((it) => (
                      <td key={it.product.productId} className="px-3 py-2.5">
                        {it.product.competition || "—"} •{" "}
                        {it.product.stockStatus === "in_stock"
                          ? "موجود"
                          : it.product.stockStatus === "out_of_stock"
                          ? "ناموجود"
                          : "نامشخص"}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">منبع / محدوده</td>
                    {comparison.items.map((it) => (
                      <td key={it.product.productId} className="px-3 py-2.5 font-mono text-[11px]" dir="ltr">
                        {it.trend.providerName
                          ? `${it.trend.providerName} (${it.trend.geoScope})`
                          : "—"}
                      </td>
                    ))}
                  </tr>
                  <tr>
                    <td className="px-4 py-2.5 font-semibold text-slate-500">پرونده کامل</td>
                    {comparison.items.map((it) => (
                      <td key={it.product.productId} className="px-3 py-2.5">
                        <button
                          type="button"
                          onClick={() => setDetailTarget({ id: it.product.productId, tab: "score" })}
                          className="px-2.5 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 text-[11px]"
                        >
                          باز کردن پرونده
                        </button>
                      </td>
                    ))}
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      <ProductIntelligenceModal
        productId={detailTarget?.id ?? null}
        initialTab={detailTarget?.tab ?? "score"}
        onClose={() => setDetailTarget(null)}
      />
    </div>
  );
}