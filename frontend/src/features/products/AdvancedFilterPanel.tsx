import type { AdvancedFilterPayload, FilterOptions, ProductListQuery } from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";

export interface FilterFormState {
  brand: string;
  categoryMode: string; // "all" | "uncategorized" | numeric id string
  processingStatus: string;
  stockStatus: string;
  priceFilter: string;
  trendDirection: string;
  seasonalityStatus: string;
  competition: string;
  purchaseIntent: string;
  minDemandScore: string;
  maxDemandScore: string;
  minBusinessScore: string;
  maxBusinessScore: string;
  minConfidence: string;
  maxConfidence: string;
  minDataCoverage: string;
  maxDataCoverage: string;
  minSearchVolume: string;
  maxSearchVolume: string;
  minQoqGrowth: string;
  maxQoqGrowth: string;
  minYoyGrowth: string;
  maxYoyGrowth: string;
  minStabilityScore: string;
  maxStabilityScore: string;
  minRelatedKeywordsWithData: string;
  maxRelatedKeywordsWithData: string;
  onlyIncompleteData: boolean;
  onlyWithErrors: boolean;
}

export function createInitialFilterState(presetStatus = "all"): FilterFormState {
  return {
    brand: "all",
    categoryMode: "all",
    processingStatus: presetStatus,
    stockStatus: "all",
    priceFilter: "all",
    trendDirection: "all",
    seasonalityStatus: "all",
    competition: "all",
    purchaseIntent: "all",
    minDemandScore: "",
    maxDemandScore: "",
    minBusinessScore: "",
    maxBusinessScore: "",
    minConfidence: "",
    maxConfidence: "",
    minDataCoverage: "",
    maxDataCoverage: "",
    minSearchVolume: "",
    maxSearchVolume: "",
    minQoqGrowth: "",
    maxQoqGrowth: "",
    minYoyGrowth: "",
    maxYoyGrowth: "",
    minStabilityScore: "",
    maxStabilityScore: "",
    minRelatedKeywordsWithData: "",
    maxRelatedKeywordsWithData: "",
    onlyIncompleteData: false,
    onlyWithErrors: false,
  };
}

function parseOptionalFloat(raw: string): number | null {
  const t = raw.trim();
  if (!t) return null;
  const n = Number(t);
  return Number.isFinite(n) ? n : null;
}

function parseOptionalInt(raw: string): number | null {
  const t = raw.trim();
  if (!t) return null;
  const n = parseInt(t, 10);
  return Number.isFinite(n) ? n : null;
}

export function buildAdvancedFilterPayload(state: FilterFormState): AdvancedFilterPayload {
  const uncategorizedOnly = state.categoryMode === "uncategorized";
  const categoryId =
    !uncategorizedOnly && state.categoryMode !== "all"
      ? parseOptionalInt(state.categoryMode)
      : null;

  return {
    brand: state.brand,
    categoryId,
    uncategorizedOnly,
    processingStatus: state.processingStatus,
    stockStatus: state.stockStatus,
    priceFilter: state.priceFilter,
    trendDirection: state.trendDirection,
    seasonalityStatus: state.seasonalityStatus,
    competition: state.competition,
    purchaseIntent: state.purchaseIntent,
    minDemandScore: parseOptionalFloat(state.minDemandScore),
    maxDemandScore: parseOptionalFloat(state.maxDemandScore),
    minBusinessScore: parseOptionalFloat(state.minBusinessScore),
    maxBusinessScore: parseOptionalFloat(state.maxBusinessScore),
    minConfidence: parseOptionalFloat(state.minConfidence),
    maxConfidence: parseOptionalFloat(state.maxConfidence),
    minDataCoverage: parseOptionalFloat(state.minDataCoverage),
    maxDataCoverage: parseOptionalFloat(state.maxDataCoverage),
    minSearchVolume: parseOptionalInt(state.minSearchVolume),
    maxSearchVolume: parseOptionalInt(state.maxSearchVolume),
    minQoqGrowth: parseOptionalFloat(state.minQoqGrowth),
    maxQoqGrowth: parseOptionalFloat(state.maxQoqGrowth),
    minYoyGrowth: parseOptionalFloat(state.minYoyGrowth),
    maxYoyGrowth: parseOptionalFloat(state.maxYoyGrowth),
    minStabilityScore: parseOptionalFloat(state.minStabilityScore),
    maxStabilityScore: parseOptionalFloat(state.maxStabilityScore),
    minRelatedKeywordsWithData: parseOptionalInt(state.minRelatedKeywordsWithData),
    maxRelatedKeywordsWithData: parseOptionalInt(state.maxRelatedKeywordsWithData),
    onlyIncompleteData: state.onlyIncompleteData,
    onlyWithErrors: state.onlyWithErrors,
  };
}

export function buildProductListQueryFromFilters(
  state: FilterFormState,
  overrides: {
    search: string;
    sortBy: string;
    sortDir: "asc" | "desc";
    page: number;
    pageSize: number;
    importBatchId?: number | null;
  }
): ProductListQuery {
  const af = buildAdvancedFilterPayload(state);
  return {
    search: overrides.search,
    brand: af.brand,
    categoryId: af.categoryId,
    importBatchId: overrides.importBatchId ?? null,
    uncategorizedOnly: af.uncategorizedOnly,
    processingStatus: af.processingStatus,
    stockStatus: af.stockStatus,
    priceFilter: af.priceFilter,
    trendDirection: af.trendDirection,
    seasonalityStatus: af.seasonalityStatus,
    competition: af.competition,
    purchaseIntent: af.purchaseIntent,
    minDemandScore: af.minDemandScore,
    maxDemandScore: af.maxDemandScore,
    minBusinessScore: af.minBusinessScore,
    maxBusinessScore: af.maxBusinessScore,
    minConfidence: af.minConfidence,
    maxConfidence: af.maxConfidence,
    minDataCoverage: af.minDataCoverage,
    maxDataCoverage: af.maxDataCoverage,
    minSearchVolume: af.minSearchVolume,
    maxSearchVolume: af.maxSearchVolume,
    minQoqGrowth: af.minQoqGrowth,
    maxQoqGrowth: af.maxQoqGrowth,
    minYoyGrowth: af.minYoyGrowth,
    maxYoyGrowth: af.maxYoyGrowth,
    minStabilityScore: af.minStabilityScore,
    maxStabilityScore: af.maxStabilityScore,
    minRelatedKeywordsWithData: af.minRelatedKeywordsWithData,
    maxRelatedKeywordsWithData: af.maxRelatedKeywordsWithData,
    onlyIncompleteData: af.onlyIncompleteData,
    onlyWithErrors: af.onlyWithErrors,
    sortBy: overrides.sortBy,
    sortDir: overrides.sortDir,
    page: overrides.page,
    pageSize: overrides.pageSize,
  };
}

export function countActiveFilters(state: FilterFormState, presetStatus = "all"): number {
  let count = 0;
  if (state.brand !== "all") count++;
  if (state.categoryMode !== "all") count++;
  if (presetStatus === "all" && state.processingStatus !== "all") count++;
  if (state.stockStatus !== "all") count++;
  if (state.priceFilter !== "all") count++;
  if (state.trendDirection !== "all") count++;
  if (state.seasonalityStatus !== "all") count++;
  if (state.competition !== "all") count++;
  if (state.purchaseIntent !== "all") count++;
  if (state.minDemandScore || state.maxDemandScore) count++;
  if (state.minBusinessScore || state.maxBusinessScore) count++;
  if (state.minConfidence || state.maxConfidence) count++;
  if (state.minDataCoverage || state.maxDataCoverage) count++;
  if (state.minSearchVolume || state.maxSearchVolume) count++;
  if (state.minQoqGrowth || state.maxQoqGrowth) count++;
  if (state.minYoyGrowth || state.maxYoyGrowth) count++;
  if (state.minStabilityScore || state.maxStabilityScore) count++;
  if (state.minRelatedKeywordsWithData || state.maxRelatedKeywordsWithData) count++;
  if (state.onlyIncompleteData) count++;
  if (state.onlyWithErrors) count++;
  return count;
}

interface AdvancedFilterPanelProps {
  open: boolean;
  presetStatus?: string;
  filters: FilterFormState;
  options: FilterOptions | null;
  onChange: (next: FilterFormState) => void;
  onReset: () => void;
  onApplyTopGrowthSort?: () => void;
}

export function AdvancedFilterPanel({
  open,
  presetStatus = "all",
  filters,
  options,
  onChange,
  onReset,
  onApplyTopGrowthSort,
}: AdvancedFilterPanelProps) {
  const { numeralStyle } = useUI();

  if (!open) {
    return null;
  }

  const update = <K extends keyof FilterFormState>(key: K, value: FilterFormState[K]) => {
    onChange({ ...filters, [key]: value });
  };

  return (
    <div className="pt-4 mt-3 border-t border-slate-200 dark:border-slate-800 space-y-4 text-xs">
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">برند</label>
          <select
            value={filters.brand}
            onChange={(e) => update("brand", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه برندها</option>
            <option value="__empty__">بدون برند ثبت‌شده</option>
            {(options?.brands ?? []).map((b) => (
              <option key={b} value={b}>
                {b}
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">دسته‌بندی</label>
          <select
            value={filters.categoryMode}
            onChange={(e) => update("categoryMode", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه دسته‌بندی‌ها</option>
            <option value="uncategorized">دسته‌بندی‌نشده</option>
            {(options?.categories ?? []).map((cat) => (
              <option key={cat.id} value={String(cat.id)}>
                {cat.name} ({formatNumber(cat.productCount, numeralStyle)})
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">وضعیت موجودی</label>
          <select
            value={filters.stockStatus}
            onChange={(e) => update("stockStatus", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه وضعیت‌های موجودی</option>
            <option value="in_stock">موجود</option>
            <option value="out_of_stock">ناموجود</option>
            <option value="call_for_price">تماس بگیرید</option>
            <option value="unknown">نامشخص</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">وضعیت قیمت</label>
          <select
            value={filters.priceFilter}
            onChange={(e) => update("priceFilter", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه محصولات</option>
            <option value="with_price">فقط دارای قیمت فروش</option>
            <option value="without_price">فقط بدون قیمت فروش</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">جهت روند تقاضا</label>
          <select
            value={filters.trendDirection}
            onChange={(e) => update("trendDirection", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه روندها</option>
            <option value="rising">روند صعودی</option>
            <option value="falling">روند نزولی</option>
            <option value="stable">تقاضای پایدار</option>
            <option value="insufficient_data">داده ناکافی</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">وضعیت فصلی</label>
          <select
            value={filters.seasonalityStatus}
            onChange={(e) => update("seasonalityStatus", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه وضعیت‌های فصلی</option>
            <option value="seasonal">فصلی (Seasonal)</option>
            <option value="non_seasonal">غیرفصلی (Non-Seasonal)</option>
            <option value="insufficient_data">داده ناکافی</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">رقابت تبلیغاتی</label>
          <select
            value={filters.competition}
            onChange={(e) => update("competition", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه سطوح رقابت</option>
            <option value="low">پایین (Low)</option>
            <option value="medium">متوسط (Medium)</option>
            <option value="high">بالا (High)</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">قصد خرید</label>
          <select
            value={filters.purchaseIntent}
            onChange={(e) => update("purchaseIntent", e.target.value)}
            className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه قصدهای خرید</option>
            <option value="transactional">قصد خرید مستقیم (Transactional)</option>
            <option value="commercial">تحقیق تجاری (Commercial)</option>
            <option value="informational">اطلاعاتی (Informational)</option>
            <option value="navigational">ناوبری / برند (Navigational)</option>
          </select>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">حجم جستجوی ماهانه</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minSearchVolume}
              onChange={(e) => update("minSearchVolume", e.target.value)}
              placeholder="حداقل"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxSearchVolume}
              onChange={(e) => update("maxSearchVolume", e.target.value)}
              placeholder="حداکثر"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">رشد فصلی تعدیل‌شده (QoQ %)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minQoqGrowth}
              onChange={(e) => update("minQoqGrowth", e.target.value)}
              placeholder="حداقل %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxQoqGrowth}
              onChange={(e) => update("maxQoqGrowth", e.target.value)}
              placeholder="حداکثر %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">پایداری تقاضا (۰ تا ۱۰۰)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minStabilityScore}
              onChange={(e) => update("minStabilityScore", e.target.value)}
              placeholder="حداقل"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxStabilityScore}
              onChange={(e) => update("maxStabilityScore", e.target.value)}
              placeholder="حداکثر"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">کلمات کلیدی مرتبط دارای داده</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minRelatedKeywordsWithData}
              onChange={(e) => update("minRelatedKeywordsWithData", e.target.value)}
              placeholder="حداقل تعداد"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxRelatedKeywordsWithData}
              onChange={(e) => update("maxRelatedKeywordsWithData", e.target.value)}
              placeholder="حداکثر تعداد"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">پوشش داده (٪)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minDataCoverage}
              onChange={(e) => update("minDataCoverage", e.target.value)}
              placeholder="حداقل %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxDataCoverage}
              onChange={(e) => update("maxDataCoverage", e.target.value)}
              placeholder="حداکثر %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">اطمینان داده (٪)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minConfidence}
              onChange={(e) => update("minConfidence", e.target.value)}
              placeholder="حداقل %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxConfidence}
              onChange={(e) => update("maxConfidence", e.target.value)}
              placeholder="حداکثر %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">Demand Score (۰ تا ۱۰۰)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minDemandScore}
              onChange={(e) => update("minDemandScore", e.target.value)}
              placeholder="حداقل"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxDemandScore}
              onChange={(e) => update("maxDemandScore", e.target.value)}
              placeholder="حداکثر"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">Business Opportunity Score</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minBusinessScore}
              onChange={(e) => update("minBusinessScore", e.target.value)}
              placeholder="حداقل"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxBusinessScore}
              onChange={(e) => update("maxBusinessScore", e.target.value)}
              placeholder="حداکثر"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="block text-[11px] text-slate-500">رشد سالانه YoY (%)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minYoyGrowth}
              onChange={(e) => update("minYoyGrowth", e.target.value)}
              placeholder="حداقل %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxYoyGrowth}
              onChange={(e) => update("maxYoyGrowth", e.target.value)}
              placeholder="حداکثر %"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 pt-2 border-t border-slate-200/70 dark:border-slate-800">
        <div className="flex flex-wrap items-center gap-4">
          <label className="inline-flex items-center gap-2 cursor-pointer">
            <input
              type="checkbox"
              checked={filters.onlyIncompleteData}
              onChange={(e) => update("onlyIncompleteData", e.target.checked)}
              className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
            />
            <span>فقط محصولات دارای داده ناقص</span>
          </label>

          <label className="inline-flex items-center gap-2 cursor-pointer">
            <input
              type="checkbox"
              checked={filters.onlyWithErrors}
              onChange={(e) => update("onlyWithErrors", e.target.checked)}
              className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
            />
            <span>فقط محصولات دارای خطا</span>
          </label>

          {presetStatus === "all" && (
            <button
              type="button"
              onClick={() =>
                update("processingStatus", filters.processingStatus === "pending" ? "all" : "pending")
              }
              className={`px-2.5 py-1 rounded-lg border text-[11px] ${
                filters.processingStatus === "pending"
                  ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300"
                  : "border-slate-300 dark:border-slate-700"
              }`}
            >
              محصولات بدون پردازش
            </button>
          )}

          {onApplyTopGrowthSort && (
            <button
              type="button"
              onClick={onApplyTopGrowthSort}
              className="px-2.5 py-1 rounded-lg border border-emerald-500/40 text-emerald-700 dark:text-emerald-300 hover:bg-emerald-500/10 text-[11px]"
            >
              بیشترین رشد سالانه (YoY)
            </button>
          )}
        </div>

        <button
          type="button"
          onClick={onReset}
          className="px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 text-[11px] font-medium"
        >
          پاک کردن همه فیلترها
        </button>
      </div>
    </div>
  );
}
