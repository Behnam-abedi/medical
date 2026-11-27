import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  getProductFilterOptions,
  scoreProductsBatch,
  type FilterOptions,
} from "../../lib/bridge";
import {
  getTopProducts,
  type RankedProductItem,
  type TopProductsResult,
} from "../../lib/intelligenceBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber, formatToman } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";
import {
  ProductIntelligenceModal,
  type DetailTab,
} from "../products/ProductIntelligenceModal";

interface TopProductsPageProps {
  onDatabaseChanged: () => void;
}

function scoreTone(score: number | null): BadgeTone {
  if (score === null) return "neutral";
  if (score >= 75) return "success";
  if (score >= 50) return "warning";
  return "danger";
}

function trendBadge(dir: string): { label: string; tone: BadgeTone } {
  switch (dir) {
    case "rising":
      return { label: "صعودی", tone: "success" };
    case "falling":
      return { label: "نزولی", tone: "danger" };
    case "stable":
      return { label: "پایدار", tone: "info" };
    default:
      return { label: "نامشخص", tone: "neutral" };
  }
}

function compLabelFA(comp: string): string {
  switch (comp.toLowerCase()) {
    case "low":
      return "کم";
    case "medium":
      return "متوسط";
    case "high":
      return "بالا";
    default:
      return "—";
  }
}

export function TopProductsPage({ onDatabaseChanged }: TopProductsPageProps) {
  const { numeralStyle, theme, addToast } = useUI();

  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [brand, setBrand] = useState("all");
  const [categoryId, setCategoryId] = useState<number | null>(null);
  const [trendDirection, setTrendDirection] = useState("all");
  const [competition, setCompetition] = useState("all");
  const [sortBy, setSortBy] = useState("business_opportunity");
  const [minConfidence, setMinConfidence] = useState(40);

  const [filters, setFilters] = useState<FilterOptions | null>(null);
  const [result, setResult] = useState<TopProductsResult | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isScoring, setIsScoring] = useState(false);
  const [detailTarget, setDetailTarget] = useState<{ id: number; tab: DetailTab } | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedSearch(searchInput.trim()), 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  useEffect(() => {
    getProductFilterOptions()
      .then((opt) => setFilters(opt))
      .catch(() => {});
  }, []);

  const loadTop = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await getTopProducts({
        search: debouncedSearch,
        brand,
        categoryId,
        trendDirection,
        competition,
        sortBy,
        minConfidence,
        limit: 100,
      });
      setResult(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری ۱۰۰ محصول برتر",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [debouncedSearch, brand, categoryId, trendDirection, competition, sortBy, minConfidence, addToast]);

  useEffect(() => {
    loadTop();
  }, [loadTop]);

  const handleBatchScore = async () => {
    setIsScoring(true);
    try {
      const res = await scoreProductsBatch(true, 1000);
      addToast({
        title: "امتیازدهی گروهی محصولات انجام شد",
        description: `${formatNumber(res.scoredCount, numeralStyle)} محصول امتیاز معتبر گرفتند و ${formatNumber(res.insufficientCount, numeralStyle)} محصول داده ناکافی داشتند.`,
        tone: "success",
      });
      await loadTop();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در محاسبه گروهی امتیازها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsScoring(false);
    }
  };

  const top10AvgBiz = useMemo(() => {
    const items = (result?.items ?? []).slice(0, 10);
    const valid = items
      .map((i) => i.businessOpportunityScore)
      .filter((v): v is number => v !== null);
    if (valid.length === 0) return null;
    return Math.round((valid.reduce((a, b) => a + b, 0) / valid.length) * 10) / 10;
  }, [result]);

  const top10ChartOption = useMemo<EChartsOption>(() => {
    const top10 = (result?.items ?? []).slice(0, 10);
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      legend: {
        top: 0,
        textStyle: { color: axisColor, fontSize: 11 },
      },
      grid: { left: 20, right: 20, top: 34, bottom: 56, containLabel: true },
      xAxis: {
        type: "category",
        data: top10.map((it) =>
          it.productName.length > 22 ? `${it.productName.slice(0, 22)}…` : it.productName
        ),
        axisLabel: { color: axisColor, rotate: 22, fontSize: 10 },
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
          name: "امتیاز فرصت تجاری",
          type: "bar",
          barMaxWidth: 22,
          data: top10.map((it) => it.businessOpportunityScore),
          itemStyle: { color: "#0284c7", borderRadius: [5, 5, 0, 0] },
        },
        {
          name: "امتیاز تقاضا (Demand)",
          type: "bar",
          barMaxWidth: 22,
          data: top10.map((it) => it.demandScore),
          itemStyle: { color: "#00baa4", borderRadius: [5, 5, 0, 0] },
        },
      ],
    };
  }, [result, theme]);

  const renderGrowth = (item: RankedProductItem) => {
    const val = item.qoqGrowthPct ?? item.yoyGrowthPct;
    if (val === null) return "—";
    const cls =
      val > 0
        ? "text-emerald-600 dark:text-emerald-400"
        : val < 0
        ? "text-rose-600 dark:text-rose-400"
        : "text-slate-500";
    return (
      <span className={`font-semibold ${cls}`}>
        {val > 0 ? "+" : ""}
        {formatNumber(val, numeralStyle)}٪
      </span>
    );
  };

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">۱۰۰ محصول برتر تجهیزات پزشکی</h2>
            <StatusBadge label="رتبه‌بندی واقعی + فیلتر Data Confidence" tone="success" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            تنها محصولاتی که امتیاز معتبر و اطمینان داده بالاتر از آستانه مجاز دارند در این رتبه‌بندی قرار می‌گیرند.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <button
            type="button"
            disabled={isScoring}
            onClick={handleBatchScore}
            className="px-3.5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {isScoring ? "در حال امتیازدهی..." : "بروزرسانی امتیاز محصولات"}
          </button>
          <button
            type="button"
            disabled={isLoading}
            onClick={loadTop}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">محصولات واجد شرایط رتبه‌بندی</div>
          <div className="text-2xl font-bold text-teal-600 dark:text-teal-400">
            {formatNumber(result?.totalEligible ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">حذف‌شده (فاقد امتیاز یا داده ناکافی)</div>
          <div className="text-2xl font-bold text-slate-500">
            {formatNumber(result?.excludedNoScore ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">میانگین فرصت تجاری ۱۰ محصول اول</div>
          <div className="text-2xl font-bold text-sky-600 dark:text-sky-400">
            {top10AvgBiz !== null ? `${formatNumber(top10AvgBiz, numeralStyle)} / ۱۰۰` : "—"}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">حداقل اطمینان داده فعال</div>
          <div className="text-2xl font-bold">
            {formatNumber(minConfidence, numeralStyle)}٪
          </div>
        </div>
      </section>

      {result && result.items.length > 0 && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-2">
          <div className="flex items-center justify-between text-xs">
            <h3 className="text-sm font-bold">مقایسه ۱۰ محصول برتر (فرصت تجاری در برابر تقاضا)</h3>
            <StatusBadge label="Apache ECharts" tone="info" />
          </div>
          <EChartBox option={top10ChartOption} height={270} />
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 text-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-7 gap-2.5">
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="جستجوی نام محصول یا برند..."
            className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={categoryId ?? ""}
            onChange={(e) => setCategoryId(e.target.value ? Number(e.target.value) : null)}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="">همه دسته‌بندی‌ها</option>
            {(filters?.categories ?? []).map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>

          <select
            value={brand}
            onChange={(e) => setBrand(e.target.value)}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه برندها</option>
            {(filters?.brands ?? []).map((b) => (
              <option key={b} value={b}>
                {b}
              </option>
            ))}
          </select>

          <select
            value={trendDirection}
            onChange={(e) => setTrendDirection(e.target.value)}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه روندها</option>
            <option value="rising">صعودی</option>
            <option value="stable">پایدار</option>
            <option value="falling">نزولی</option>
          </select>

          <select
            value={competition}
            onChange={(e) => setCompetition(e.target.value)}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه سطوح رقابت</option>
            <option value="low">رقابت کم</option>
            <option value="medium">رقابت متوسط</option>
            <option value="high">رقابت بالا</option>
          </select>

          <select
            value={sortBy}
            onChange={(e) => setSortBy(e.target.value)}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="business_opportunity">رتبه: فرصت تجاری</option>
            <option value="demand_score">رتبه: امتیاز تقاضا</option>
            <option value="growth_qoq">رتبه: رشد فصلی</option>
            <option value="volume">رتبه: حجم جستجو</option>
            <option value="margin">رتبه: حاشیه سود</option>
          </select>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 pt-3">
          <span className="text-slate-500">آستانه حداقل اطمینان داده:</span>
          {[40, 50, 60, 75].map((val) => (
            <button
              key={val}
              type="button"
              onClick={() => setMinConfidence(val)}
              className={`px-2.5 py-1 rounded-lg border text-[11px] ${
                minConfidence === val
                  ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300 font-semibold"
                  : "border-slate-200 dark:border-slate-700"
              }`}
            >
              {formatNumber(val, numeralStyle)}٪+
            </button>
          ))}
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-3 py-3 font-semibold text-center">رتبه</th>
                <th className="px-3 py-3 font-semibold">محصول</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">فرصت تجاری</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">Demand</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">حجم / رشد</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">حاشیه سود / فروش</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">روند / رقابت</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">اطمینان</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {!result || result.items.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-6 py-12 text-center text-slate-500">
                    {isLoading
                      ? "در حال محاسبه رتبه‌بندی ۱۰۰ محصول برتر..."
                      : "هنوز محصول امتیازدهی‌شده‌ای با این آستانه اطمینان وجود ندارد. ابتدا داده‌های بازار را وارد کرده و «بروزرسانی امتیاز محصولات» را اجرا کنید."}
                  </td>
                </tr>
              ) : (
                result.items.map((item) => {
                  const tr = trendBadge(item.trendDirection);
                  return (
                    <tr key={item.productId} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-3 py-3 text-center font-bold text-slate-500">
                        #{formatNumber(item.rank, numeralStyle)}
                      </td>
                      <td className="px-3 py-3 max-w-[230px]">
                        <div className="font-semibold truncate" title={item.productName}>
                          {item.productName}
                        </div>
                        <div className="text-[11px] text-slate-500 truncate">
                          {item.brand || "بدون برند"} {item.categoryName ? `• ${item.categoryName}` : ""}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <StatusBadge
                          label={
                            item.businessOpportunityScore !== null
                              ? formatNumber(item.businessOpportunityScore, numeralStyle)
                              : "—"
                          }
                          tone={scoreTone(item.businessOpportunityScore)}
                          dot
                        />
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap font-bold text-teal-600 dark:text-teal-400">
                        {item.demandScore !== null
                          ? formatNumber(item.demandScore, numeralStyle)
                          : "—"}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div>{formatNumber(item.avgMonthlySearches, numeralStyle)}</div>
                        <div className="text-[11px]">{renderGrowth(item)}</div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div className="font-semibold text-emerald-600 dark:text-emerald-400">
                          {item.profitMarginPct !== null
                            ? `${formatNumber(item.profitMarginPct, numeralStyle)}٪`
                            : "—"}
                        </div>
                        <div className="text-[10px] text-slate-400">
                          {formatToman(item.sellPrice, numeralStyle)}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div className="flex items-center gap-1.5">
                          <StatusBadge label={tr.label} tone={tr.tone} />
                          <span className="text-[11px] text-slate-500">
                            {compLabelFA(item.competition)}
                          </span>
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap font-medium">
                        {formatNumber(item.dataConfidence, numeralStyle)}٪
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <button
                          type="button"
                          onClick={() => setDetailTarget({ id: item.productId, tab: "score" })}
                          className="px-2.5 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-[11px] font-medium"
                        >
                          پرونده کامل
                        </button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>

      <ProductIntelligenceModal
        productId={detailTarget?.id ?? null}
        initialTab={detailTarget?.tab ?? "score"}
        onClose={() => setDetailTarget(null)}
        onUpdated={() => {
          loadTop();
          onDatabaseChanged();
        }}
      />
    </div>
  );
}