import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  getProductFilterOptions,
  listFilteredProductIds,
  listProducts,
  type FilterOptions,
  type ProductListQuery,
  type ProductListResult,
} from "../../lib/bridge";
import {
  compareProducts,
  type ComparedProductItem,
  type ProductComparisonResult,
} from "../../lib/intelligenceBridge";
import { addProductsToStockingList } from "../../lib/stockingBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber, formatToman, formatYearMonth } from "../../utils/format";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";
import {
  ProductIntelligenceModal,
  type DetailTab,
} from "../products/ProductIntelligenceModal";
import {
  AdvancedFilterPanel,
  buildProductListQueryFromFilters,
  countActiveFilters,
  createInitialFilterState,
  type FilterFormState,
} from "../products/AdvancedFilterPanel";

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
  "#14b8a6",
  "#3b82f6",
  "#eab308",
  "#f43f5e",
  "#a855f7",
];

interface BatchComparedEntry {
  groupIndex: number;
  item: ComparedProductItem;
}

export function CompareProductsPage() {
  const { numeralStyle, calendarMode, theme, addToast } = useUI();

  // --- فیلتر پیشرفته یکسان و جدول کامل محصولات ---
  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [advFilters, setAdvFilters] = useState<FilterFormState>(() => createInitialFilterState("all"));
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [filterOptions, setFilterOptions] = useState<FilterOptions | null>(null);
  const [sortBy, setSortBy] = useState("business_score");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);

  const [catalogData, setCatalogData] = useState<ProductListResult | null>(null);
  const [isLoadingCatalog, setIsLoadingCatalog] = useState(false);

  // --- انتخاب انبوه و مقایسه دسته‌ای (۱۰تایی، ۲۰تایی یا دلخواه) ---
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [quickPickCount, setQuickPickCount] = useState<number>(500);
  const [groupSize, setGroupSize] = useState<number>(10);
  const [activeGroupIdx, setActiveGroupIdx] = useState<number>(0);

  const [comparison, setComparison] = useState<ProductComparisonResult | null>(null);
  const [isComparing, setIsComparing] = useState(false);

  // اجرای خودکار همه دسته‌ها
  const [isRunningAllGroups, setIsRunningAllGroups] = useState(false);
  const [batchDoneGroups, setBatchDoneGroups] = useState(0);
  const [batchSummaryEntries, setBatchSummaryEntries] = useState<BatchComparedEntry[]>([]);
  const [summarySortBy, setSummarySortBy] = useState<"opportunity" | "demand" | "volume" | "growth">("opportunity");
  const cancelAllRef = useRef(false);

  const [detailTarget, setDetailTarget] = useState<{ id: number; tab: DetailTab } | null>(null);

  useEffect(() => {
    getProductFilterOptions()
      .then((opt) => setFilterOptions(opt))
      .catch(() => {});
  }, []);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebouncedSearch(searchInput.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const activeQuery = useMemo<ProductListQuery>(
    () =>
      buildProductListQueryFromFilters(advFilters, {
        search: debouncedSearch,
        sortBy,
        sortDir,
        page,
        pageSize,
      }),
    [advFilters, debouncedSearch, sortBy, sortDir, page, pageSize]
  );

  const activeFilterCount = useMemo(() => countActiveFilters(advFilters, "all"), [advFilters]);

  const loadCatalog = useCallback(async () => {
    setIsLoadingCatalog(true);
    try {
      const res = await listProducts(activeQuery);
      setCatalogData(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری لیست محصولات",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoadingCatalog(false);
    }
  }, [activeQuery, addToast]);

  useEffect(() => {
    loadCatalog();
  }, [loadCatalog]);

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds]);

  const safeGroupSize = Math.max(2, Math.min(50, Number(groupSize) || 10));

  const groups = useMemo<number[][]>(() => {
    const out: number[][] = [];
    for (let i = 0; i < selectedIds.length; i += safeGroupSize) {
      out.push(selectedIds.slice(i, i + safeGroupSize));
    }
    return out;
  }, [selectedIds, safeGroupSize]);

  useEffect(() => {
    if (activeGroupIdx >= groups.length) {
      setActiveGroupIdx(0);
    }
  }, [groups.length, activeGroupIdx]);

  const toggleProduct = (id: number) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const allOnPageSelected = useMemo(() => {
    const items = catalogData?.items ?? [];
    return items.length > 0 && items.every((it) => selectedSet.has(it.id));
  }, [catalogData, selectedSet]);

  const toggleAllOnPage = () => {
    const items = catalogData?.items ?? [];
    if (allOnPageSelected) {
      const pageSet = new Set(items.map((it) => it.id));
      setSelectedIds((prev) => prev.filter((id) => !pageSet.has(id)));
    } else {
      setSelectedIds((prev) => {
        const s = new Set(prev);
        for (const it of items) s.add(it.id);
        return Array.from(s);
      });
    }
  };

  const handleSelectFilteredTopN = async (limitN: number | null) => {
    try {
      const allIds = await listFilteredProductIds(activeQuery);
      if (allIds.length === 0) {
        addToast({ title: "هیچ محصولی مطابق فیلتر فعلی یافت نشد", tone: "warning" });
        return;
      }
      const picked = limitN !== null && limitN > 0 ? allIds.slice(0, limitN) : allIds;
      setSelectedIds(picked);
      setActiveGroupIdx(0);
      setBatchSummaryEntries([]);
      addToast({
        title: `${formatNumber(picked.length, numeralStyle)} محصول انتخاب شد`,
        description: `در ${formatNumber(Math.ceil(picked.length / safeGroupSize), numeralStyle)} دسته ${formatNumber(safeGroupSize, numeralStyle)}تایی آماده مقایسه است.`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در انتخاب گروهی محصولات",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const runGroupComparison = async (gIdx: number) => {
    const chunk = groups[gIdx];
    if (!chunk || chunk.length < 2) {
      addToast({ title: "این دسته کمتر از ۲ محصول دارد", tone: "warning" });
      return;
    }
    setActiveGroupIdx(gIdx);
    setIsComparing(true);
    try {
      const res = await compareProducts(chunk);
      setComparison(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای مقایسه دسته",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsComparing(false);
    }
  };

  const handleCompareAllGroups = async () => {
    const runnableGroups = groups.filter((g) => g.length >= 2);
    if (runnableGroups.length === 0) {
      addToast({ title: "حداقل ۲ محصول برای مقایسه انتخاب کنید", tone: "warning" });
      return;
    }
    cancelAllRef.current = false;
    setIsRunningAllGroups(true);
    setBatchDoneGroups(0);
    setBatchSummaryEntries([]);

    const collected: BatchComparedEntry[] = [];
    let firstRes: ProductComparisonResult | null = null;

    try {
      for (let i = 0; i < groups.length; i++) {
        if (cancelAllRef.current) break;
        const chunk = groups[i];
        if (chunk.length < 2) continue;
        const res = await compareProducts(chunk);
        if (!firstRes) {
          firstRes = res;
          setComparison(res);
          setActiveGroupIdx(i);
        }
        for (const it of res.items) {
          collected.push({ groupIndex: i, item: it });
        }
        setBatchDoneGroups(i + 1);
        setBatchSummaryEntries([...collected]);
      }

      addToast({
        title: cancelAllRef.current ? "مقایسه خودکار متوقف شد" : "مقایسه تمام دسته‌ها تکمیل شد",
        description: `${formatNumber(collected.length, numeralStyle)} محصول در ${formatNumber(runnableGroups.length, numeralStyle)} دسته مقایسه و رتبه‌بندی شدند.`,
        tone: cancelAllRef.current ? "warning" : "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در مقایسه دسته‌ای محصولات",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRunningAllGroups(false);
    }
  };

  const handleAddToStocking = async (ids: number[]) => {
    if (ids.length === 0) return;
    try {
      const res = await addProductsToStockingList({
        productIds: ids,
        defaultNote: "انتخاب‌شده از بخش مقایسه محصولات",
        priority: "high",
      });
      addToast({
        title: "به لیست موجودکردن در سایت اضافه شد",
        description: `${formatNumber(res.addedCount, numeralStyle)} محصول جدید ثبت شد (کل لیست: ${formatNumber(res.totalInList, numeralStyle)}).`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در افزودن به لیست موجودی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const sortedSummaryEntries = useMemo(() => {
    const copy = [...batchSummaryEntries];
    const num = (v: number | null | undefined) => (v === null || v === undefined ? -1e18 : v);
    copy.sort((a, b) => {
      switch (summarySortBy) {
        case "demand":
          return num(b.item.product.demandScore) - num(a.item.product.demandScore);
        case "volume":
          return num(b.item.product.avgMonthlySearches) - num(a.item.product.avgMonthlySearches);
        case "growth":
          return num(b.item.product.qoqGrowthPct) - num(a.item.product.qoqGrowthPct);
        default:
          return (
            num(b.item.product.businessOpportunityScore) -
            num(a.item.product.businessOpportunityScore)
          );
      }
    });
    return copy;
  }, [batchSummaryEntries, summarySortBy]);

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
        it.product.productName.length > 24
          ? `${it.product.productName.slice(0, 24)}…`
          : it.product.productName;
      return {
        name: shortName,
        type: "line" as const,
        smooth: 0.2,
        connectNulls: false,
        symbolSize: 5,
        lineStyle: { width: 2, color: CHART_PALETTE[idx % CHART_PALETTE.length] },
        itemStyle: { color: CHART_PALETTE[idx % CHART_PALETTE.length] },
        data: comparison.unifiedMonths.map((ym) => byYM.get(ym) ?? null),
      };
    });

    return {
      tooltip: { trigger: "axis" },
      legend: { type: "scroll", bottom: 0, textStyle: { color: axisColor, fontSize: 11 } },
      grid: { left: 24, right: 24, top: 24, bottom: 72, containLabel: true },
      xAxis: {
        type: "category",
        data: comparison.unifiedMonths.map((ym) =>
          formatYearMonth(ym, numeralStyle, calendarMode)
        ),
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
  }, [comparison, theme, numeralStyle, calendarMode]);

  const scoresCompareOption = useMemo<EChartsOption | null>(() => {
    if (!comparison || comparison.items.length === 0) return null;
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const labels = comparison.items.map((it) =>
      it.product.productName.length > 18
        ? `${it.product.productName.slice(0, 18)}…`
        : it.product.productName
    );

    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      legend: { top: 0, textStyle: { color: axisColor, fontSize: 11 } },
      grid: { left: 20, right: 20, top: 34, bottom: 56, containLabel: true },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: axisColor, rotate: 24, fontSize: 10 },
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
          name: "امتیاز تقاضا",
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
          itemStyle: { color: "#f59e0b", borderRadius: [4, 4, 0, 0] },
        },
      ],
    };
  }, [comparison, theme]);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">مقایسه انبوه و دسته‌ای محصولات</h2>
            <StatusBadge
              label="فیلتر پیشرفته + دسته‌بندی ۱۰تایی / ۲۰تایی / دلخواه"
              tone="info"
              dot
            />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            کل محصولات را فیلتر کنید، تعداد دلخواه (مثلاً ۵۰۰ محصول) را انتخاب کنید و به‌صورت دسته‌ای (۱۰ تا ۱۰ تا، ۲۰ تا ۲۰ تا یا هر عدد دلخواه تا ۵۰) با نمودار و جدول مقایسه کنید.
          </p>
        </div>
      </section>

      {/* بخش انتخاب محصولات با فیلتر پیشرفته یکسان */}
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4 text-xs">
        <div className="flex flex-wrap items-center gap-2.5">
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="جستجو در نام، برند یا کد محصول..."
            className="flex-1 min-w-[220px] px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={sortBy}
            onChange={(e) => {
              setSortBy(e.target.value);
              setPage(1);
            }}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="business_score">مرتب‌سازی: فرصت تجاری</option>
            <option value="demand_score">مرتب‌سازی: امتیاز تقاضا</option>
            <option value="search_volume">مرتب‌سازی: حجم جستجو</option>
            <option value="qoq_growth">مرتب‌سازی: رشد فصلی</option>
            <option value="yoy_growth">مرتب‌سازی: رشد سالانه</option>
            <option value="data_confidence">مرتب‌سازی: اطمینان داده</option>
            <option value="id">مرتب‌سازی: جدیدترین</option>
          </select>

          <button
            type="button"
            onClick={() => setSortDir((d) => (d === "desc" ? "asc" : "desc"))}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700"
          >
            {sortDir === "desc" ? "نزولی ↓" : "صعودی ↑"}
          </button>

          <button
            type="button"
            onClick={() => setFiltersOpen((v) => !v)}
            className={`inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border font-medium ${
              filtersOpen || activeFilterCount > 0
                ? "border-teal-500 bg-teal-500/10 text-teal-700 dark:text-teal-300"
                : "border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            فیلترهای پیشرفته
            {activeFilterCount > 0 && (
              <span className="px-1.5 py-0.5 rounded-full bg-teal-600 text-white text-[10px]">
                {formatNumber(activeFilterCount, numeralStyle)}
              </span>
            )}
          </button>

          <select
            value={pageSize}
            onChange={(e) => {
              setPageSize(Number(e.target.value));
              setPage(1);
            }}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value={25}>۲۵ در صفحه</option>
            <option value={50}>۵۰ در صفحه</option>
            <option value={100}>۱۰۰ در صفحه</option>
          </select>
        </div>

        <AdvancedFilterPanel
          open={filtersOpen}
          presetStatus="all"
          filters={advFilters}
          options={filterOptions}
          onChange={(next) => {
            setAdvFilters(next);
            setPage(1);
          }}
          onReset={() => {
            setAdvFilters(createInitialFilterState("all"));
            setPage(1);
          }}
          onApplyTopGrowthSort={() => {
            setSortBy("yoy_growth");
            setSortDir("desc");
            setPage(1);
          }}
        />

        {/* نوار انتخاب سریع N محصول فیلترشده */}
        <div className="flex flex-wrap items-center justify-between gap-2.5 pt-2 border-t border-slate-100 dark:border-slate-800">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-slate-500">انتخاب سریع از نتایج فیلتر:</span>
            {[50, 100, 200, 500].map((n) => (
              <button
                key={n}
                type="button"
                onClick={() => handleSelectFilteredTopN(n)}
                className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                {formatNumber(n, numeralStyle)} محصول اول
              </button>
            ))}
            <div className="inline-flex items-center gap-1">
              <input
                type="number"
                min={2}
                value={quickPickCount}
                onChange={(e) => setQuickPickCount(Math.max(2, Number(e.target.value) || 2))}
                className="w-20 px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-center"
              />
              <button
                type="button"
                onClick={() => handleSelectFilteredTopN(quickPickCount)}
                className="px-2.5 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10"
              >
                انتخاب این تعداد
              </button>
            </div>
            <button
              type="button"
              onClick={() => handleSelectFilteredTopN(null)}
              className="px-2.5 py-1 rounded-lg border border-sky-500/40 text-sky-700 dark:text-sky-300 hover:bg-sky-500/10"
            >
              همه ({formatNumber(catalogData?.total ?? 0, numeralStyle)})
            </button>
          </div>

          {selectedIds.length > 0 && (
            <button
              type="button"
              onClick={() => {
                setSelectedIds([]);
                setComparison(null);
                setBatchSummaryEntries([]);
              }}
              className="px-3 py-1 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
            >
              پاک کردن انتخاب‌ها ({formatNumber(selectedIds.length, numeralStyle)})
            </button>
          )}
        </div>

        {/* جدول کل محصولات برای تیک زدن دستی */}
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
          <div className="overflow-x-auto max-h-[340px]">
            <table className="w-full text-xs text-right border-collapse">
              <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2.5 w-10">
                    <input type="checkbox" checked={allOnPageSelected} onChange={toggleAllOnPage} />
                  </th>
                  <th className="px-3 py-2.5 font-semibold">محصول</th>
                  <th className="px-3 py-2.5 font-semibold">برند / دسته‌بندی</th>
                  <th className="px-3 py-2.5 font-semibold">Demand / فرصت</th>
                  <th className="px-3 py-2.5 font-semibold">جستجوی ماهانه</th>
                  <th className="px-3 py-2.5 font-semibold">رشد QoQ</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                {isLoadingCatalog ? (
                  <tr>
                    <td colSpan={6} className="p-6 text-center text-slate-500">
                      در حال بارگذاری محصولات...
                    </td>
                  </tr>
                ) : (catalogData?.items.length ?? 0) === 0 ? (
                  <tr>
                    <td colSpan={6} className="p-6 text-center text-slate-500">
                      محصولی با این فیلترها یافت نشد.
                    </td>
                  </tr>
                ) : (
                  (catalogData?.items ?? []).map((it) => {
                    const checked = selectedSet.has(it.id);
                    return (
                      <tr
                        key={it.id}
                        className={`hover:bg-slate-50/70 dark:hover:bg-slate-800/30 ${
                          checked ? "bg-teal-500/5" : ""
                        }`}
                      >
                        <td className="px-3 py-2">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleProduct(it.id)}
                          />
                        </td>
                        <td className="px-3 py-2 font-medium max-w-[260px] truncate" title={it.name}>
                          {it.name}
                        </td>
                        <td className="px-3 py-2 text-slate-500">
                          {it.brand || "—"} • {it.categoryName || "بدون دسته"}
                        </td>
                        <td className="px-3 py-2 whitespace-nowrap">
                          <strong>{it.demandScore !== null ? formatNumber(it.demandScore, numeralStyle) : "—"}</strong>
                          {" / "}
                          <span>{it.businessOpportunityScore !== null ? formatNumber(it.businessOpportunityScore, numeralStyle) : "—"}</span>
                        </td>
                        <td className="px-3 py-2 whitespace-nowrap">
                          {it.avgMonthlySearches !== null
                            ? formatNumber(it.avgMonthlySearches, numeralStyle)
                            : "—"}
                        </td>
                        <td className="px-3 py-2 whitespace-nowrap">
                          {it.qoqGrowthPct !== null
                            ? `${it.qoqGrowthPct > 0 ? "+" : ""}${formatNumber(it.qoqGrowthPct, numeralStyle)}٪`
                            : "—"}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          {catalogData && catalogData.totalPages > 1 && (
            <div className="px-4 py-2 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
              <span className="text-slate-500">
                صفحه {formatNumber(catalogData.page, numeralStyle)} از{" "}
                {formatNumber(catalogData.totalPages, numeralStyle)} (کل:{" "}
                {formatNumber(catalogData.total, numeralStyle)} محصول)
              </span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  className="px-3 py-1 rounded-lg border border-slate-200 dark:border-slate-700 disabled:opacity-40"
                >
                  قبلی
                </button>
                <button
                  type="button"
                  disabled={page >= catalogData.totalPages}
                  onClick={() => setPage((p) => Math.min(catalogData.totalPages, p + 1))}
                  className="px-3 py-1 rounded-lg border border-slate-200 dark:border-slate-700 disabled:opacity-40"
                >
                  بعدی
                </button>
              </div>
            </div>
          )}
        </div>

        {/* کنترل دسته‌بندی و اجرای مقایسه */}
        <div className="rounded-xl border border-teal-500/30 bg-teal-500/5 p-3.5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-3">
              <span className="font-bold text-teal-700 dark:text-teal-300">
                {formatNumber(selectedIds.length, numeralStyle)} محصول انتخاب‌شده ({formatNumber(groups.length, numeralStyle)} دسته {formatNumber(safeGroupSize, numeralStyle)}تایی)
              </span>

              <div className="flex flex-wrap items-center gap-1.5">
                <span className="text-slate-500">اندازه هر دسته مقایسه:</span>
                {[5, 10, 20, 30, 50].map((sz) => (
                  <button
                    key={sz}
                    type="button"
                    onClick={() => {
                      setGroupSize(sz);
                      setActiveGroupIdx(0);
                    }}
                    className={`px-2 py-1 rounded-lg border text-[11px] ${
                      safeGroupSize === sz
                        ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300 font-semibold"
                        : "border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900"
                    }`}
                  >
                    {formatNumber(sz, numeralStyle)}تایی
                  </button>
                ))}
                <input
                  type="number"
                  min={2}
                  max={50}
                  value={groupSize}
                  onChange={(e) => {
                    setGroupSize(Math.max(2, Math.min(50, Number(e.target.value) || 2)));
                    setActiveGroupIdx(0);
                  }}
                  className="w-16 px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-center"
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {groups.length > 0 && (
                <button
                  type="button"
                  disabled={isComparing || isRunningAllGroups || (groups[activeGroupIdx]?.length ?? 0) < 2}
                  onClick={() => runGroupComparison(activeGroupIdx)}
                  className="px-3.5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
                >
                  {isComparing
                    ? "در حال مقایسه..."
                    : `مقایسه دسته ${formatNumber(activeGroupIdx + 1, numeralStyle)} از ${formatNumber(groups.length, numeralStyle)}`}
                </button>
              )}

              {groups.length > 1 && !isRunningAllGroups && (
                <button
                  type="button"
                  disabled={isComparing}
                  onClick={handleCompareAllGroups}
                  className="px-3.5 py-2 rounded-xl bg-sky-600 hover:bg-sky-700 text-white font-semibold disabled:opacity-40"
                >
                  مقایسه خودکار همه {formatNumber(groups.length, numeralStyle)} دسته
                </button>
              )}

              {isRunningAllGroups && (
                <button
                  type="button"
                  onClick={() => {
                    cancelAllRef.current = true;
                  }}
                  className="px-3.5 py-2 rounded-xl bg-rose-600 hover:bg-rose-700 text-white font-semibold"
                >
                  توقف ({formatNumber(batchDoneGroups, numeralStyle)} / {formatNumber(groups.length, numeralStyle)})
                </button>
              )}
            </div>
          </div>

          {groups.length > 1 && (
            <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-teal-500/20">
              <button
                type="button"
                disabled={activeGroupIdx <= 0 || isComparing}
                onClick={() => runGroupComparison(activeGroupIdx - 1)}
                className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 disabled:opacity-40"
              >
                دسته قبلی
              </button>
              <select
                value={activeGroupIdx}
                onChange={(e) => runGroupComparison(Number(e.target.value))}
                className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900"
              >
                {groups.map((g, idx) => (
                  <option key={idx} value={idx}>
                    دسته {formatNumber(idx + 1, numeralStyle)} (محصولات{" "}
                    {formatNumber(idx * safeGroupSize + 1, numeralStyle)} تا{" "}
                    {formatNumber(idx * safeGroupSize + g.length, numeralStyle)})
                  </option>
                ))}
              </select>
              <button
                type="button"
                disabled={activeGroupIdx >= groups.length - 1 || isComparing}
                onClick={() => runGroupComparison(activeGroupIdx + 1)}
                className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 disabled:opacity-40"
              >
                دسته بعدی
              </button>
            </div>
          )}
        </div>
      </section>

      {/* خلاصه مقایسه خودکار کل دسته‌ها */}
      {sortedSummaryEntries.length > 0 && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-bold">
                رتبه‌بندی یکپارچه کل محصولات مقایسه‌شده ({formatNumber(sortedSummaryEntries.length, numeralStyle)} محصول)
              </h3>
              <p className="text-[11px] text-slate-500">
                برترین محصولات کل دسته‌ها؛ روی هر ردیف می‌توانید دسته آن را باز کرده یا مستقیماً به لیست موجودی اضافه کنید.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <select
                value={summarySortBy}
                onChange={(e) => setSummarySortBy(e.target.value as typeof summarySortBy)}
                className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="opportunity">رتبه: فرصت تجاری</option>
                <option value="demand">رتبه: امتیاز تقاضا</option>
                <option value="volume">رتبه: حجم جستجو</option>
                <option value="growth">رتبه: رشد فصلی QoQ</option>
              </select>
              <button
                type="button"
                onClick={() =>
                  handleAddToStocking(
                    sortedSummaryEntries.slice(0, 20).map((e) => e.item.product.productId)
                  )
                }
                className="px-3 py-1.5 rounded-lg bg-sky-600 hover:bg-sky-700 text-white font-medium"
              >
                افزودن ۲۰ محصول برتر به لیست موجودی
              </button>
            </div>
          </div>

          <div className="overflow-x-auto max-h-[360px]">
            <table className="w-full text-xs text-right border-collapse">
              <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2">#</th>
                  <th className="px-3 py-2">محصول</th>
                  <th className="px-3 py-2">دسته</th>
                  <th className="px-3 py-2">فرصت تجاری</th>
                  <th className="px-3 py-2">تقاضا</th>
                  <th className="px-3 py-2">جستجوی ماهانه</th>
                  <th className="px-3 py-2">رشد QoQ</th>
                  <th className="px-3 py-2">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                {sortedSummaryEntries.slice(0, 100).map((entry, idx) => {
                  const p = entry.item.product;
                  return (
                    <tr key={`${entry.groupIndex}-${p.productId}`} className="hover:bg-slate-50/70 dark:hover:bg-slate-800/30">
                      <td className="px-3 py-2 font-semibold">{formatNumber(idx + 1, numeralStyle)}</td>
                      <td className="px-3 py-2 font-medium">{p.productName}</td>
                      <td className="px-3 py-2">
                        <button
                          type="button"
                          onClick={() => runGroupComparison(entry.groupIndex)}
                          className="text-teal-600 dark:text-teal-400 hover:underline"
                        >
                          دسته {formatNumber(entry.groupIndex + 1, numeralStyle)}
                        </button>
                      </td>
                      <td className="px-3 py-2 font-semibold">
                        {p.businessOpportunityScore !== null ? formatNumber(p.businessOpportunityScore, numeralStyle) : "—"}
                      </td>
                      <td className="px-3 py-2">
                        {p.demandScore !== null ? formatNumber(p.demandScore, numeralStyle) : "—"}
                      </td>
                      <td className="px-3 py-2">
                        {p.avgMonthlySearches !== null ? formatNumber(p.avgMonthlySearches, numeralStyle) : "—"}
                      </td>
                      <td className="px-3 py-2">
                        {p.qoqGrowthPct !== null
                          ? `${p.qoqGrowthPct > 0 ? "+" : ""}${formatNumber(p.qoqGrowthPct, numeralStyle)}٪`
                          : "—"}
                      </td>
                      <td className="px-3 py-2 whitespace-nowrap space-x-1.5 space-x-reverse">
                        <button
                          type="button"
                          onClick={() => handleAddToStocking([p.productId])}
                          className="px-2 py-1 rounded-lg border border-sky-500/40 text-sky-700 dark:text-sky-300 hover:bg-sky-500/10 text-[11px]"
                        >
                          + لیست موجودی
                        </button>
                        <button
                          type="button"
                          onClick={() => setDetailTarget({ id: p.productId, tab: "score" })}
                          className="px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 text-[11px]"
                        >
                          پرونده
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* نمودارها و ماتریس مقایسه دسته فعلی */}
      {comparison && (
        <>
          <section
            className={`rounded-2xl border p-4 text-xs flex flex-wrap items-center justify-between gap-2 ${
              comparison.trendChartComparable
                ? "border-emerald-500/30 bg-emerald-500/5 text-emerald-800 dark:text-emerald-200"
                : "border-amber-500/30 bg-amber-500/5 text-amber-800 dark:text-amber-200"
            }`}
          >
            <div>
              <strong>
                نتیجه مقایسه دسته {formatNumber(activeGroupIdx + 1, numeralStyle)} ({formatNumber(comparison.productCount, numeralStyle)} محصول):
              </strong>{" "}
              {comparison.comparabilityNote}
            </div>
            <button
              type="button"
              onClick={() =>
                handleAddToStocking(comparison.items.map((it) => it.product.productId))
              }
              className="px-3 py-1.5 rounded-lg bg-sky-600 hover:bg-sky-700 text-white font-medium"
            >
              افزودن کل این دسته به لیست موجودی
            </button>
          </section>

          <section className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            {trendMultiLineOption && (
              <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-2">
                <h3 className="text-sm font-bold">مقایسه سری ۲۴ ماهه جستجو</h3>
                <EChartBox option={trendMultiLineOption} height={310} />
              </div>
            )}

            {scoresCompareOption && (
              <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-2">
                <h3 className="text-sm font-bold">مقایسه امتیازهای تقاضا، فرصت و اطمینان</h3>
                <EChartBox option={scoresCompareOption} height={310} />
              </div>
            )}
          </section>

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-3 font-semibold">محصول</th>
                    <th className="px-3 py-3 font-semibold">برند / دسته</th>
                    <th className="px-3 py-3 font-semibold">فرصت تجاری</th>
                    <th className="px-3 py-3 font-semibold">تقاضا</th>
                    <th className="px-3 py-3 font-semibold">اطمینان</th>
                    <th className="px-3 py-3 font-semibold">جستجوی ماهانه</th>
                    <th className="px-3 py-3 font-semibold">رشد QoQ</th>
                    <th className="px-3 py-3 font-semibold">قیمت فروش / حاشیه</th>
                    <th className="px-3 py-3 font-semibold">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {comparison.items.map((it) => {
                    const p = it.product;
                    const isBestOpp = comparison.highlights.bestOpportunityProductId === p.productId;
                    return (
                      <tr key={p.productId} className="hover:bg-slate-50/70 dark:hover:bg-slate-800/30">
                        <td className="px-3 py-2.5 font-semibold">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span>{p.productName}</span>
                            {isBestOpp && <StatusBadge label="برترین فرصت" tone="success" />}
                          </div>
                        </td>
                        <td className="px-3 py-2.5 text-slate-500">
                          {p.brand || "—"} • {p.categoryName || "—"}
                        </td>
                        <td className="px-3 py-2.5 font-bold text-sky-600 dark:text-sky-400">
                          {p.businessOpportunityScore !== null
                            ? formatNumber(p.businessOpportunityScore, numeralStyle)
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5 font-bold text-teal-600 dark:text-teal-400">
                          {p.demandScore !== null ? formatNumber(p.demandScore, numeralStyle) : "—"}
                        </td>
                        <td className="px-3 py-2.5">{formatNumber(p.dataConfidence, numeralStyle)}٪</td>
                        <td className="px-3 py-2.5">
                          {p.avgMonthlySearches !== null
                            ? formatNumber(p.avgMonthlySearches, numeralStyle)
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5">
                          {p.qoqGrowthPct !== null
                            ? `${p.qoqGrowthPct > 0 ? "+" : ""}${formatNumber(p.qoqGrowthPct, numeralStyle)}٪`
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          <div>{formatToman(p.sellPrice, numeralStyle)}</div>
                          {p.profitMarginPct !== null && (
                            <div className="text-[11px] text-emerald-600 dark:text-emerald-400">
                              سود: {formatNumber(p.profitMarginPct, numeralStyle)}٪
                            </div>
                          )}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap space-x-1.5 space-x-reverse">
                          <button
                            type="button"
                            onClick={() => handleAddToStocking([p.productId])}
                            className="px-2 py-1 rounded-lg border border-sky-500/40 text-sky-700 dark:text-sky-300 hover:bg-sky-500/10 text-[11px]"
                          >
                            + موجودی
                          </button>
                          <button
                            type="button"
                            onClick={() => setDetailTarget({ id: p.productId, tab: "score" })}
                            className="px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 text-[11px]"
                          >
                            پرونده
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      {detailTarget && (
        <ProductIntelligenceModal
          productId={detailTarget.id}
          initialTab={detailTarget.tab}
          onClose={() => setDetailTarget(null)}
          onUpdated={loadCatalog}
        />
      )}
    </div>
  );
}
