import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import { getProductFilterOptions, type FilterOptions } from "../../lib/bridge";
import {
  detectMarketOpportunities,
  type MarketOpportunityItem,
  type OpportunityResult,
  type OpportunityTypeKey,
} from "../../lib/intelligenceBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";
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

interface OpportunitiesPageProps {
  onDatabaseChanged: () => void;
}

const OPPORTUNITY_TYPES: { key: OpportunityTypeKey; label: string; color: string }[] = [
  { key: "supply_gap_out_of_stock", label: "شکاف عرضه (ناموجود پرتقاضا)", color: "#e11d48" },
  { key: "high_demand_low_competition", label: "تقاضای بالا با رقابت کم", color: "#00baa4" },
  { key: "fast_rising_demand", label: "رشد سریع تقاضا", color: "#0284c7" },
  { key: "high_margin_opportunity", label: "حاشیه سود جذاب", color: "#16a34a" },
  { key: "upcoming_seasonal_peak", label: "فرصت فصلی نزدیک", color: "#d97706" },
];

function priorityBadge(p: MarketOpportunityItem["priorityLevel"]): {
  label: string;
  tone: BadgeTone;
} {
  switch (p) {
    case "high":
      return { label: "اولویت بالا", tone: "success" };
    case "medium":
      return { label: "اولویت متوسط", tone: "info" };
    default:
      return { label: "قابل پایش", tone: "warning" };
  }
}

export function OpportunitiesPage({ onDatabaseChanged }: OpportunitiesPageProps) {
  const { numeralStyle, theme, addToast } = useUI();

  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [selectedType, setSelectedType] = useState<string>("all");
  const [minConfidence, setMinConfidence] = useState(40);
  const [advFilters, setAdvFilters] = useState<FilterFormState>(() => createInitialFilterState("all"));
  const [filtersOpen, setFiltersOpen] = useState(false);

  const [filterOptions, setFilterOptions] = useState<FilterOptions | null>(null);
  const [result, setResult] = useState<OpportunityResult | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [detailTarget, setDetailTarget] = useState<{ id: number; tab: DetailTab } | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedSearch(searchInput.trim()), 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  useEffect(() => {
    getProductFilterOptions()
      .then((opt) => setFilterOptions(opt))
      .catch(() => {});
  }, []);

  const activeFilterCount = useMemo(() => countActiveFilters(advFilters, "all"), [advFilters]);

  const loadOpportunities = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await detectMarketOpportunities({
        search: debouncedSearch,
        opportunityType: selectedType,
        categoryId: null,
        brand: "all",
        minConfidence,
        limit: 150,
        advancedFilter: buildAdvancedFilterPayload(advFilters),
      });
      setResult(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در شناسایی فرصت‌های جدید بازار",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [debouncedSearch, selectedType, minConfidence, advFilters, addToast]);

  useEffect(() => {
    loadOpportunities();
  }, [loadOpportunities]);

  const distributionOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";
    const counts = result?.typeCounts ?? {};

    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 20, right: 20, top: 20, bottom: 44, containLabel: true },
      xAxis: {
        type: "category",
        data: OPPORTUNITY_TYPES.map((t) => t.label),
        axisLabel: { color: axisColor, fontSize: 10, rotate: 12 },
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
          name: "تعداد فرصت شناسایی‌شده",
          type: "bar",
          barMaxWidth: 38,
          data: OPPORTUNITY_TYPES.map((t) => ({
            value: counts[t.key] ?? 0,
            itemStyle: { color: t.color, borderRadius: [6, 6, 0, 0] },
          })),
        },
      ],
    };
  }, [result, theme]);

  const totalAllTypes = useMemo(() => {
    return Object.values(result?.typeCounts ?? {}).reduce((a, b) => a + b, 0);
  }, [result]);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">سیستم شناسایی فرصت‌های جدید بازار</h2>
            <StatusBadge label="۵ الگوی واقعی + مستند به سیگنال داده" tone="info" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            شناسایی خودکار شکاف‌های عرضه، محصولات پرتقاضا با رقابت کم، روندهای صعودی پرشتاب، حاشیه سود جذاب و اوج‌های فصلی نزدیک
          </p>
        </div>

        <button
          type="button"
          disabled={isLoading}
          onClick={loadOpportunities}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
          اسکن مجدد فرصت‌ها
        </button>
      </section>

      <section className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-5 gap-3 text-xs">
        {OPPORTUNITY_TYPES.map((t) => {
          const active = selectedType === t.key;
          const cnt = result?.typeCounts?.[t.key] ?? 0;
          return (
            <button
              key={t.key}
              type="button"
              onClick={() => setSelectedType((prev) => (prev === t.key ? "all" : t.key))}
              className={`text-right rounded-2xl border p-3.5 space-y-1.5 transition-colors ${
                active
                  ? "border-teal-500 bg-teal-500/10"
                  : "border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 hover:bg-slate-50 dark:hover:bg-slate-800/40"
              }`}
            >
              <div className="flex items-center justify-between gap-1">
                <span
                  className="w-2.5 h-2.5 rounded-full shrink-0"
                  style={{ backgroundColor: t.color }}
                />
                <span className="text-[11px] text-slate-500 truncate">{t.label}</span>
              </div>
              <div className="text-2xl font-bold">{formatNumber(cnt, numeralStyle)}</div>
            </button>
          );
        })}
      </section>

      {totalAllTypes > 0 && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-2">
          <div className="flex items-center justify-between text-xs">
            <h3 className="text-sm font-bold">توزیع فرصت‌های شناسایی‌شده به تفکیک الگو</h3>
            {selectedType !== "all" && (
              <button
                type="button"
                onClick={() => setSelectedType("all")}
                className="text-teal-600 dark:text-teal-400 hover:underline"
              >
                نمایش همه الگوها
              </button>
            )}
          </div>
          <EChartBox option={distributionOption} height={220} />
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 text-xs">
        <div className="flex flex-wrap items-center gap-2.5">
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="جستجوی محصول یا برند..."
            className="flex-1 min-w-[220px] px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={minConfidence}
            onChange={(e) => setMinConfidence(Number(e.target.value))}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value={40}>اطمینان داده ۴۰٪+</option>
            <option value={55}>اطمینان داده ۵۵٪+</option>
            <option value={70}>اطمینان داده ۷۰٪+</option>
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
        </div>

        <AdvancedFilterPanel
          open={filtersOpen}
          presetStatus="all"
          filters={advFilters}
          options={filterOptions}
          onChange={setAdvFilters}
          onReset={() => setAdvFilters(createInitialFilterState("all"))}
        />
      </section>

      <section className="space-y-3 text-xs">
        {!result || result.items.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-12 text-center text-slate-500">
            {isLoading
              ? "در حال تحلیل فرصت‌های واقعی بازار..."
              : "فرصتی با این فیلترها و آستانه اطمینان یافت نشد. پس از ورود داده‌های جستجو و اجرای امتیازدهی محصولات، فرصت‌های مستند در این بخش نمایش داده می‌شوند."}
          </div>
        ) : (
          result.items.map((opp, idx) => {
            const pBadge = priorityBadge(opp.priorityLevel);
            return (
              <div
                key={`${opp.product.productId}-${opp.opportunityType}-${idx}`}
                className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-bold">{opp.product.productName}</span>
                      <StatusBadge label={opp.opportunityTypeLabel} tone="info" dot />
                      <StatusBadge label={pBadge.label} tone={pBadge.tone} />
                    </div>
                    <div className="text-[11px] text-slate-500 flex flex-wrap gap-3">
                      <span>برند: <strong>{opp.product.brand || "نامشخص"}</strong></span>
                      <span>دسته: <strong>{opp.product.categoryName || "—"}</strong></span>
                      <span>
                        امتیاز فرصت:{" "}
                        <strong className="text-teal-600 dark:text-teal-400">
                          {formatNumber(opp.opportunityScore, numeralStyle)} / ۱۰۰
                        </strong>
                      </span>
                      <span>
                        اطمینان داده: <strong>{formatNumber(opp.product.dataConfidence, numeralStyle)}٪</strong>
                      </span>
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => setDetailTarget({ id: opp.product.productId, tab: "trend" })}
                      className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-[11px]"
                    >
                      نمودار ۲۴ ماهه
                    </button>
                    <button
                      type="button"
                      onClick={() => setDetailTarget({ id: opp.product.productId, tab: "score" })}
                      className="px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-[11px] font-medium"
                    >
                      پرونده کامل
                    </button>
                  </div>
                </div>

                <div className="grid grid-cols-1 md:grid-cols-12 gap-3">
                  <ul className="md:col-span-7 list-disc list-inside space-y-1 text-slate-600 dark:text-slate-300 leading-5">
                    {opp.matchedSignals.map((sig) => (
                      <li key={sig}>{sig}</li>
                    ))}
                  </ul>
                  <div className="md:col-span-5 p-3 rounded-xl bg-teal-500/10 border border-teal-500/25 text-teal-800 dark:text-teal-200 leading-5">
                    <div className="font-bold mb-1">پیشنهاد اجرایی:</div>
                    <div>{opp.actionHint}</div>
                  </div>
                </div>
              </div>
            );
          })
        )}
      </section>

      <ProductIntelligenceModal
        productId={detailTarget?.id ?? null}
        initialTab={detailTarget?.tab ?? "score"}
        onClose={() => setDetailTarget(null)}
        onUpdated={() => {
          loadOpportunities();
          onDatabaseChanged();
        }}
      />
    </div>
  );
}