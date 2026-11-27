import type { FilterOptions } from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";

export interface FilterFormState {
  brand: string;
  categoryMode: string; // "all" | "uncategorized" | numeric id string
  processingStatus: string;
  stockStatus: string;
  priceFilter: string;
  trendDirection: string;
  competition: string;
  minDemandScore: string;
  maxDemandScore: string;
  minBusinessScore: string;
  maxBusinessScore: string;
  minConfidence: string;
  maxConfidence: string;
  minSearchVolume: string;
  maxSearchVolume: string;
  minQoqGrowth: string;
  maxQoqGrowth: string;
  minYoyGrowth: string;
  maxYoyGrowth: string;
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
    competition: "all",
    minDemandScore: "",
    maxDemandScore: "",
    minBusinessScore: "",
    maxBusinessScore: "",
    minConfidence: "",
    maxConfidence: "",
    minSearchVolume: "",
    maxSearchVolume: "",
    minQoqGrowth: "",
    maxQoqGrowth: "",
    minYoyGrowth: "",
    maxYoyGrowth: "",
    onlyIncompleteData: false,
    onlyWithErrors: false,
  };
}

export function countActiveFilters(state: FilterFormState, presetStatus: string): number {
  let count = 0;
  if (state.brand !== "all") count++;
  if (state.categoryMode !== "all") count++;
  if (presetStatus === "all" && state.processingStatus !== "all") count++;
  if (state.stockStatus !== "all") count++;
  if (state.priceFilter !== "all") count++;
  if (state.trendDirection !== "all") count++;
  if (state.competition !== "all") count++;
  if (state.minDemandScore || state.maxDemandScore) count++;
  if (state.minBusinessScore || state.maxBusinessScore) count++;
  if (state.minConfidence || state.maxConfidence) count++;
  if (state.minSearchVolume || state.maxSearchVolume) count++;
  if (state.minQoqGrowth || state.maxQoqGrowth) count++;
  if (state.minYoyGrowth || state.maxYoyGrowth) count++;
  if (state.onlyIncompleteData) count++;
  if (state.onlyWithErrors) count++;
  return count;
}

interface AdvancedFilterPanelProps {
  open: boolean;
  presetStatus: string;
  filters: FilterFormState;
  options: FilterOptions | null;
  onChange: (next: FilterFormState) => void;
  onReset: () => void;
  onApplyTopGrowthSort: () => void;
}

export function AdvancedFilterPanel({
  open,
  presetStatus,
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
          <label className="block text-[11px] text-slate-500">Data Confidence (%)</label>
          <div className="grid grid-cols-2 gap-1.5">
            <input
              type="number"
              value={filters.minConfidence}
              onChange={(e) => update("minConfidence", e.target.value)}
              placeholder="حداقل"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="number"
              value={filters.maxConfidence}
              onChange={(e) => update("maxConfidence", e.target.value)}
              placeholder="حداکثر"
              className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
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
          <label className="block text-[11px] text-slate-500">رشد سه‌ماهه QoQ (%)</label>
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
              onClick={() => update("processingStatus", filters.processingStatus === "pending" ? "all" : "pending")}
              className={`px-2.5 py-1 rounded-lg border text-[11px] ${
                filters.processingStatus === "pending"
                  ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300"
                  : "border-slate-300 dark:border-slate-700"
              }`}
            >
              محصولات بدون پردازش
            </button>
          )}

          <button
            type="button"
            onClick={onApplyTopGrowthSort}
            className="px-2.5 py-1 rounded-lg border border-emerald-500/40 text-emerald-700 dark:text-emerald-300 hover:bg-emerald-500/10 text-[11px]"
          >
            بیشترین رشد سالانه (YoY)
          </button>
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