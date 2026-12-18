import { useCallback, useEffect, useMemo, useState } from "react";
import {
  getProductFilterOptions,
  listTrendOverview,
  scoreProductsBatch,
  type FilterOptions,
  type TrendOverviewResult,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber, formatYearMonth } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import {
  ProductIntelligenceModal,
  type DetailTab,
} from "../products/ProductIntelligenceModal";
import {
  AdvancedFilterPanel,
  buildAdvancedFilterPayload,
  countActiveFilters,
  createInitialFilterState,
  type FilterFormState,
} from "../products/AdvancedFilterPanel";

interface TrendsPageProps {
  title: string;
  presetDirection: "rising" | "falling" | "stable" | "all";
  onDatabaseChanged: () => void;
}

function directionMeta(dir: string): { label: string; tone: BadgeTone } {
  switch (dir) {
    case "rising":
      return { label: "صعودی", tone: "success" };
    case "falling":
      return { label: "نزولی", tone: "danger" };
    case "stable":
      return { label: "پایدار", tone: "info" };
    default:
      return { label: "داده ناکافی", tone: "neutral" };
  }
}

function seasonalityMeta(st: string): { label: string; tone: BadgeTone } {
  switch (st) {
    case "seasonal":
      return { label: "فصلی", tone: "warning" };
    case "non_seasonal":
      return { label: "غیرفصلی (مستمر)", tone: "success" };
    default:
      return { label: "نامشخص (<۱۲ ماه)", tone: "neutral" };
  }
}

function formatSignedPct(val: number | null, style: "fa" | "en"): string {
  if (val === null) return "—";
  const prefix = val > 0 ? "+" : "";
  return `${prefix}${formatNumber(val, style)}٪`;
}

export function TrendsPage({
  title,
  presetDirection,
  onDatabaseChanged,
}: TrendsPageProps) {
  const { numeralStyle, calendarMode, addToast } = useUI();

  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [direction, setDirection] = useState<string>(presetDirection);
  const [seasonality, setSeasonality] = useState<string>("all");
  const [sortBy, setSortBy] = useState<string>("adjusted_qoq");
  const [onlyWithData, setOnlyWithData] = useState<boolean>(true);
  const [advFilters, setAdvFilters] = useState<FilterFormState>(() => ({
    ...createInitialFilterState("all"),
    trendDirection: presetDirection,
  }));
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [filterOptions, setFilterOptions] = useState<FilterOptions | null>(null);

  const [result, setResult] = useState<TrendOverviewResult | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isScoringBatch, setIsScoringBatch] = useState(false);
  const [detailTarget, setDetailTarget] = useState<{
    id: number;
    tab: DetailTab;
  } | null>(null);

  useEffect(() => {
    setDirection(presetDirection);
    setAdvFilters((prev) => ({ ...prev, trendDirection: presetDirection }));
  }, [presetDirection]);

  useEffect(() => {
    getProductFilterOptions()
      .then((opt) => setFilterOptions(opt))
      .catch(() => {});
  }, []);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedSearch(searchInput.trim()), 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const activeFilterCount = useMemo(() => countActiveFilters(advFilters, "all"), [advFilters]);

  const loadTrends = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await listTrendOverview({
        search: debouncedSearch,
        trendDirection: direction,
        seasonalityStatus: seasonality,
        categoryName: "all",
        brand: "all",
        onlyWithData,
        sortBy,
        limit: 200,
        advancedFilter: buildAdvancedFilterPayload(advFilters),
      });
      setResult(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تحلیل روند تقاضا",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [debouncedSearch, direction, seasonality, onlyWithData, sortBy, advFilters, addToast]);

  useEffect(() => {
    loadTrends();
  }, [loadTrends]);

  const handleBatchScore = async () => {
    setIsScoringBatch(true);
    try {
      const res = await scoreProductsBatch(true, 1000);
      addToast({
        title: "محاسبه گروهی امتیاز تقاضا (Demand Score) انجام شد",
        description: `${formatNumber(res.scoredCount, numeralStyle)} محصول امتیاز گرفتند و ${formatNumber(res.insufficientCount, numeralStyle)} محصول دارای داده ناکافی بودند.`,
        tone: "success",
      });
      await loadTrends();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در محاسبه گروهی امتیازها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsScoringBatch(false);
    }
  };

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">{title}</h2>
            <StatusBadge label="Volume-Damped Growth + Demand Score" tone="info" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            تحلیل QoQ، YoY، رشد تعدیل‌شده بر پایه حجم پایه، فصلی بودن و دسترسی مستقیم به پرونده ۶تبه هر محصول
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <button
            type="button"
            disabled={isScoringBatch}
            onClick={handleBatchScore}
            className="px-3.5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {isScoringBatch ? "در حال امتیازدهی..." : "محاسبه گروهی امتیاز تقاضا"}
          </button>
          <button
            type="button"
            disabled={isLoading}
            onClick={loadTrends}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-5 gap-4 text-xs">
        <button
          type="button"
          onClick={() => setDirection("rising")}
          className={`text-right rounded-2xl border p-4 space-y-1 transition-colors ${
            direction === "rising"
              ? "border-emerald-500 bg-emerald-500/10"
              : "border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900"
          }`}
        >
          <div className="text-slate-500">محصولات صعودی</div>
          <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400">
            {formatNumber(result?.risingCount ?? 0, numeralStyle)}
          </div>
        </button>

        <button
          type="button"
          onClick={() => setDirection("falling")}
          className={`text-right rounded-2xl border p-4 space-y-1 transition-colors ${
            direction === "falling"
              ? "border-rose-500 bg-rose-500/10"
              : "border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900"
          }`}
        >
          <div className="text-slate-500">محصولات نزولی</div>
          <div className="text-2xl font-bold text-rose-600 dark:text-rose-400">
            {formatNumber(result?.fallingCount ?? 0, numeralStyle)}
          </div>
        </button>

        <button
          type="button"
          onClick={() => setDirection("stable")}
          className={`text-right rounded-2xl border p-4 space-y-1 transition-colors ${
            direction === "stable"
              ? "border-sky-500 bg-sky-500/10"
              : "border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900"
          }`}
        >
          <div className="text-slate-500">محصولات پایدار</div>
          <div className="text-2xl font-bold text-sky-600 dark:text-sky-400">
            {formatNumber(result?.stableCount ?? 0, numeralStyle)}
          </div>
        </button>

        <button
          type="button"
          onClick={() => {
            setDirection("all");
            setSeasonality("seasonal");
          }}
          className="text-right rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1"
        >
          <div className="text-slate-500">محصولات فصلی</div>
          <div className="text-2xl font-bold text-amber-600 dark:text-amber-400">
            {formatNumber(result?.seasonalCount ?? 0, numeralStyle)}
          </div>
        </button>

        <button
          type="button"
          onClick={() => {
            setOnlyWithData(false);
            setDirection("insufficient_data");
            setSeasonality("all");
          }}
          className="text-right rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1"
        >
          <div className="text-slate-500">داده ناکافی</div>
          <div className="text-2xl font-bold text-slate-500">
            {formatNumber(result?.insufficientCount ?? 0, numeralStyle)}
          </div>
        </button>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 text-xs">
        <div className="flex flex-wrap items-center gap-2.5">
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="جستجوی نام محصول یا برند..."
            className="flex-1 min-w-[220px] px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={direction}
            onChange={(e) => {
              setDirection(e.target.value);
              setAdvFilters((prev) => ({ ...prev, trendDirection: e.target.value }));
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه جهت‌های روند</option>
            <option value="rising">صعودی (Rising)</option>
            <option value="falling">نزولی (Falling)</option>
            <option value="stable">پایدار (Stable)</option>
            <option value="insufficient_data">داده ناکافی</option>
          </select>

          <select
            value={seasonality}
            onChange={(e) => {
              setSeasonality(e.target.value);
              setAdvFilters((prev) => ({ ...prev, seasonalityStatus: e.target.value }));
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه وضعیت‌های فصلی</option>
            <option value="seasonal">فصلی (Seasonal)</option>
            <option value="non_seasonal">غیرفصلی (مستمر)</option>
            <option value="insufficient_data">نامشخص</option>
          </select>

          <select
            value={sortBy}
            onChange={(e) => setSortBy(e.target.value)}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="adjusted_qoq">مرتب‌سازی: رشد فصلی تعدیل‌شده</option>
            <option value="adjusted_yoy">مرتب‌سازی: رشد سالانه تعدیل‌شده</option>
            <option value="volume">مرتب‌سازی: میانگین جستجوی ماهانه</option>
            <option value="stability">مرتب‌سازی: امتیاز پایداری</option>
            <option value="confidence">مرتب‌سازی: اطمینان داده</option>
          </select>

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

          <label className="inline-flex items-center gap-2 cursor-pointer px-1">
            <input
              type="checkbox"
              checked={onlyWithData}
              onChange={(e) => setOnlyWithData(e.target.checked)}
              className="rounded border-slate-300 text-teal-600"
            />
            <span>فقط دارای داده</span>
          </label>
        </div>

        <AdvancedFilterPanel
          open={filtersOpen}
          presetStatus="all"
          filters={advFilters}
          options={filterOptions}
          onChange={(next) => {
            setAdvFilters(next);
            setDirection(next.trendDirection);
            setSeasonality(next.seasonalityStatus);
          }}
          onReset={() => {
            const init = { ...createInitialFilterState("all"), trendDirection: presetDirection };
            setAdvFilters(init);
            setDirection(presetDirection);
            setSeasonality("all");
          }}
          onApplyTopGrowthSort={() => setSortBy("adjusted_yoy")}
        />
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-4 py-3 font-semibold">محصول</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">میانگین ماهانه</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">QoQ تعدیل‌شده</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">YoY تعدیل‌شده</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">جهت روند</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">فصلی / ماه اوج</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">پایداری / اطمینان</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {!result || result.items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-6 py-12 text-center text-slate-500">
                    {isLoading
                      ? "در حال محاسبه تحلیل روند ۲۴ ماهه..."
                      : "محصولی با این جهت روند و فیلتر یافت نشد."}
                  </td>
                </tr>
              ) : (
                result.items.map((item) => {
                  const dir = directionMeta(item.trendDirection);
                  const sea = seasonalityMeta(item.seasonalityStatus);
                  return (
                    <tr key={item.productId} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-3 max-w-[240px]">
                        <div className="font-semibold truncate" title={item.productName}>
                          {item.productName}
                        </div>
                        <div className="text-[11px] text-slate-500 truncate">
                          {item.brand || "بدون برند"} {item.categoryName ? `• ${item.categoryName}` : ""}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div className="font-semibold">
                          {item.avgMonthlySearches !== null
                            ? formatNumber(Math.round(item.avgMonthlySearches), numeralStyle)
                            : "—"}
                        </div>
                        <div className="text-[10px] text-slate-400">
                          {formatNumber(item.validMonthsCount, numeralStyle)} از{" "}
                          {formatNumber(item.totalWindowMonths, numeralStyle)} ماه
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div
                          className={`font-semibold ${
                            (item.adjustedQoqGrowthPct ?? 0) > 0
                              ? "text-emerald-600 dark:text-emerald-400"
                              : (item.adjustedQoqGrowthPct ?? 0) < 0
                              ? "text-rose-600 dark:text-rose-400"
                              : "text-slate-500"
                          }`}
                        >
                          {formatSignedPct(item.adjustedQoqGrowthPct, numeralStyle)}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div
                          className={`font-semibold ${
                            (item.adjustedYoyGrowthPct ?? 0) > 0
                              ? "text-emerald-600 dark:text-emerald-400"
                              : (item.adjustedYoyGrowthPct ?? 0) < 0
                              ? "text-rose-600 dark:text-rose-400"
                              : "text-slate-500"
                          }`}
                        >
                          {formatSignedPct(item.adjustedYoyGrowthPct, numeralStyle)}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <StatusBadge label={dir.label} tone={dir.tone} dot />
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div className="space-y-0.5">
                          <StatusBadge label={sea.label} tone={sea.tone} />
                          {item.peakMonth && (
                            <div className="text-[10px] text-slate-500">
                              اوج: {formatYearMonth(item.peakMonth, numeralStyle, calendarMode)}
                            </div>
                          )}
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap text-[11px]">
                        <div>
                          پایداری:{" "}
                          <strong>
                            {item.stabilityScore !== null
                              ? `${formatNumber(item.stabilityScore, numeralStyle)}٪`
                              : "—"}
                          </strong>
                        </div>
                        <div className="text-slate-500">
                          اطمینان: {formatNumber(item.trendConfidence, numeralStyle)}٪
                        </div>
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => setDetailTarget({ id: item.productId, tab: "trend" })}
                            className="px-2.5 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-[11px] font-medium"
                          >
                            نمودار
                          </button>
                          <button
                            type="button"
                            onClick={() => setDetailTarget({ id: item.productId, tab: "score" })}
                            className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-[11px] font-medium"
                          >
                            پرونده کامل
                          </button>
                        </div>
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
          loadTrends();
          onDatabaseChanged();
        }}
      />
    </div>
  );
}