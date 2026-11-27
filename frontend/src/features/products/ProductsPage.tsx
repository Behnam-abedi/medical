import { useCallback, useEffect, useMemo, useState } from "react";
import {
  assignProductsCategory,
  getProductDetail,
  getProductFilterOptions,
  listProducts,
  type FilterOptions,
  type ProductDetail,
  type ProductListQuery,
  type ProductListResult,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber, formatToman } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ImportWizardModal } from "./ImportWizardModal";
import { CategoriesPanel } from "./CategoriesPanel";
import { DedupPanel } from "./DedupPanel";
import {
  AdvancedFilterPanel,
  countActiveFilters,
  createInitialFilterState,
  type FilterFormState,
} from "./AdvancedFilterPanel";
import { ExportModal } from "./ExportModal";

interface ProductsPageProps {
  title: string;
  presetStatus?: string;
  onDatabaseChanged: () => void;
}

type ProductsViewTab = "list" | "categories" | "dedup";

const PROCESSING_STATUS_META: Record<string, { label: string; tone: BadgeTone }> = {
  pending: { label: "پردازش‌نشده", tone: "info" },
  running: { label: "در حال پردازش", tone: "warning" },
  completed: { label: "تکمیل‌شده", tone: "success" },
  partially_completed: { label: "تکمیل ناقص", tone: "warning" },
  failed: { label: "خطا", tone: "danger" },
  paused: { label: "متوقف‌شده", tone: "neutral" },
  cancelled: { label: "لغوشده", tone: "neutral" },
  retry_scheduled: { label: "در صف تلاش مجدد", tone: "warning" },
};

function renderStockLabel(status: string): { label: string; tone: BadgeTone } {
  switch (status) {
    case "in_stock":
      return { label: "موجود", tone: "success" };
    case "out_of_stock":
      return { label: "ناموجود", tone: "danger" };
    case "call_for_price":
      return { label: "تماس بگیرید", tone: "warning" };
    default:
      return { label: "نامشخص", tone: "neutral" };
  }
}

function parseOptionalNumber(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  const num = Number(trimmed);
  return Number.isFinite(num) ? num : null;
}

function parseOptionalInt(raw: string): number | null {
  const num = parseOptionalNumber(raw);
  return num === null ? null : Math.trunc(num);
}

export function ProductsPage({
  title,
  presetStatus = "all",
  onDatabaseChanged,
}: ProductsPageProps) {
  const { numeralStyle, addToast } = useUI();

  const [activeTab, setActiveTab] = useState<ProductsViewTab>("list");
  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [filters, setFilters] = useState<FilterFormState>(() =>
    createInitialFilterState(presetStatus)
  );
  const [filtersOpen, setFiltersOpen] = useState(false);

  const [sortBy, setSortBy] = useState("id");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);

  const [data, setData] = useState<ProductListResult | null>(null);
  const [filterOptions, setFilterOptions] = useState<FilterOptions | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [bulkCategoryId, setBulkCategoryId] = useState<string>("");
  const [isAssigning, setIsAssigning] = useState(false);

  const [importOpen, setImportOpen] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [selectedDetail, setSelectedDetail] = useState<ProductDetail | null>(null);
  const [detailCategoryId, setDetailCategoryId] = useState<string>("");
  const [loadingDetail, setLoadingDetail] = useState(false);

  useEffect(() => {
    setFilters(createInitialFilterState(presetStatus));
    setActiveTab("list");
    setSelectedIds([]);
    setPage(1);
  }, [presetStatus]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedSearch(searchInput.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(timer);
  }, [searchInput]);

  const activeQuery = useMemo<ProductListQuery>(() => {
    const isUncat = filters.categoryMode === "uncategorized";
    const categoryId =
      !isUncat && filters.categoryMode !== "all" ? Number(filters.categoryMode) : null;

    return {
      search: debouncedSearch,
      brand: filters.brand,
      categoryId,
      uncategorizedOnly: isUncat,
      processingStatus: presetStatus === "all" ? filters.processingStatus : presetStatus,
      stockStatus: filters.stockStatus,
      priceFilter: filters.priceFilter,
      trendDirection: filters.trendDirection,
      competition: filters.competition,
      minDemandScore: parseOptionalNumber(filters.minDemandScore),
      maxDemandScore: parseOptionalNumber(filters.maxDemandScore),
      minBusinessScore: parseOptionalNumber(filters.minBusinessScore),
      maxBusinessScore: parseOptionalNumber(filters.maxBusinessScore),
      minConfidence: parseOptionalNumber(filters.minConfidence),
      maxConfidence: parseOptionalNumber(filters.maxConfidence),
      minSearchVolume: parseOptionalInt(filters.minSearchVolume),
      maxSearchVolume: parseOptionalInt(filters.maxSearchVolume),
      minQoqGrowth: parseOptionalNumber(filters.minQoqGrowth),
      maxQoqGrowth: parseOptionalNumber(filters.maxQoqGrowth),
      minYoyGrowth: parseOptionalNumber(filters.minYoyGrowth),
      maxYoyGrowth: parseOptionalNumber(filters.maxYoyGrowth),
      onlyIncompleteData: filters.onlyIncompleteData,
      onlyWithErrors: filters.onlyWithErrors,
      sortBy,
      sortDir,
      page,
      pageSize,
    };
  }, [debouncedSearch, filters, presetStatus, sortBy, sortDir, page, pageSize]);

  const activeFilterCount = useMemo(
    () => countActiveFilters(filters, presetStatus),
    [filters, presetStatus]
  );

  const loadFilterOptions = useCallback(async () => {
    try {
      const opts = await getProductFilterOptions();
      setFilterOptions(opts);
    } catch {
      // خطا در صفحه مربوطه مدیریت می‌شود.
    }
  }, []);

  const fetchList = useCallback(async () => {
    setIsLoading(true);
    setLoadError(null);
    try {
      const res = await listProducts(activeQuery);
      setData(res);
      setSelectedIds([]);
    } catch (err: unknown) {
      setLoadError(err instanceof Error ? err.message : "خطا در خواندن لیست محصولات");
    } finally {
      setIsLoading(false);
    }
  }, [activeQuery]);

  useEffect(() => {
    loadFilterOptions();
  }, [loadFilterOptions]);

  useEffect(() => {
    if (activeTab === "list") {
      fetchList();
    }
  }, [activeTab, fetchList]);

  const handleSort = (column: string) => {
    if (sortBy === column) {
      setSortDir((prev) => (prev === "desc" ? "asc" : "desc"));
    } else {
      setSortBy(column);
      setSortDir("desc");
    }
    setPage(1);
  };

  const renderSortIndicator = (column: string) => {
    if (sortBy !== column) {
      return "";
    }
    return sortDir === "asc" ? " ↑" : " ↓";
  };

  const handleOpenDetail = async (id: number) => {
    setLoadingDetail(true);
    try {
      const detail = await getProductDetail(id);
      setSelectedDetail(detail);
      setDetailCategoryId(detail.product.categoryId ? String(detail.product.categoryId) : "");
    } catch (err: unknown) {
      addToast({
        title: "خطا در دریافت جزئیات محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setLoadingDetail(false);
    }
  };

  const toggleSelectRow = (id: number) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]
    );
  };

  const toggleSelectAllOnPage = () => {
    if (!data || data.items.length === 0) {
      return;
    }
    const pageIds = data.items.map((item) => item.id);
    const allSelected = pageIds.every((id) => selectedIds.includes(id));
    if (allSelected) {
      setSelectedIds([]);
    } else {
      setSelectedIds(pageIds);
    }
  };

  const handleBulkAssignCategory = async () => {
    if (selectedIds.length === 0) {
      return;
    }
    setIsAssigning(true);
    try {
      const updated = await assignProductsCategory({
        productIds: selectedIds,
        categoryId: bulkCategoryId ? Number(bulkCategoryId) : null,
      });
      addToast({
        title: `دسته‌بندی ${formatNumber(updated, numeralStyle)} محصول به‌روزرسانی شد`,
        tone: "success",
      });
      setSelectedIds([]);
      await Promise.all([fetchList(), loadFilterOptions()]);
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر گروهی دسته‌بندی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAssigning(false);
    }
  };

  const handleSaveDetailCategory = async () => {
    if (!selectedDetail) {
      return;
    }
    setIsAssigning(true);
    try {
      await assignProductsCategory({
        productIds: [selectedDetail.product.id],
        categoryId: detailCategoryId ? Number(detailCategoryId) : null,
      });
      const refreshed = await getProductDetail(selectedDetail.product.id);
      setSelectedDetail(refreshed);
      addToast({ title: "دسته‌بندی محصول ذخیره شد", tone: "success" });
      await Promise.all([fetchList(), loadFilterOptions()]);
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره دسته‌بندی محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAssigning(false);
    }
  };

  const handleSubmoduleChange = () => {
    loadFilterOptions();
    fetchList();
    onDatabaseChanged();
  };

  const categories = filterOptions?.categories ?? [];
  const allOnPageSelected =
    Boolean(data && data.items.length > 0) &&
    (data?.items.every((item) => selectedIds.includes(item.id)) ?? false);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2.5">
              <h2 className="text-base font-bold">{title}</h2>
              <StatusBadge
                label={`${formatNumber(data?.total ?? 0, numeralStyle)} محصول`}
                tone="info"
              />
              {activeFilterCount > 0 && (
                <StatusBadge
                  label={`${formatNumber(activeFilterCount, numeralStyle)} فیلتر فعال`}
                  tone="warning"
                  dot
                />
              )}
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              فیلترهای ترکیبی بدون تغییر بانک اصلی، مرتب‌سازی سمت دیتابیس و خروجی دقیق Excel/CSV
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {activeTab === "list" && (
              <>
                <button
                  type="button"
                  onClick={fetchList}
                  disabled={isLoading}
                  className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl text-xs font-medium border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50"
                >
                  <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
                  بروزرسانی
                </button>

                <button
                  type="button"
                  disabled={!data || data.total === 0}
                  onClick={() => setExportOpen(true)}
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-medium border border-teal-500/40 text-teal-700 dark:text-teal-300 bg-teal-500/10 hover:bg-teal-500/20 disabled:opacity-40"
                >
                  خروجی Excel / CSV
                </button>
              </>
            )}

            <button
              type="button"
              onClick={() => setImportOpen(true)}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white transition-colors"
            >
              <Icon name="products" className="w-3.5 h-3.5" />
              ورود فایل Excel / CSV
            </button>
          </div>
        </div>

        {presetStatus === "all" && (
          <div className="flex flex-wrap items-center gap-2 pt-3 border-t border-slate-200 dark:border-slate-800">
            <button
              type="button"
              onClick={() => setActiveTab("list")}
              className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
                activeTab === "list"
                  ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
              }`}
            >
              جدول پیشرفته محصولات
            </button>
            <button
              type="button"
              onClick={() => setActiveTab("categories")}
              className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
                activeTab === "categories"
                  ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
              }`}
            >
              مدیریت دسته‌بندی‌ها ({formatNumber(categories.length, numeralStyle)})
            </button>
            <button
              type="button"
              onClick={() => setActiveTab("dedup")}
              className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
                activeTab === "dedup"
                  ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
              }`}
            >
              تشخیص و ادغام محصولات مشابه
            </button>
          </div>
        )}
      </section>

      {activeTab === "categories" ? (
        <CategoriesPanel onChanged={handleSubmoduleChange} />
      ) : activeTab === "dedup" ? (
        <DedupPanel onChanged={handleSubmoduleChange} />
      ) : (
        <>
          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative flex-1 min-w-[220px]">
                <span className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400">
                  <Icon name="search" className="w-4 h-4" />
                </span>
                <input
                  type="text"
                  value={searchInput}
                  onChange={(e) => setSearchInput(e.target.value)}
                  placeholder="جستجو در نام محصول، برند یا کد محصول..."
                  className="w-full pr-9 pl-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
                />
              </div>

              {presetStatus === "all" && (
                <select
                  value={filters.processingStatus}
                  onChange={(e) => {
                    setFilters((prev) => ({ ...prev, processingStatus: e.target.value }));
                    setPage(1);
                  }}
                  className="px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="all">همه وضعیت‌های پردازش</option>
                  <option value="pending">پردازش‌نشده (Pending)</option>
                  <option value="completed">پردازش‌شده (Completed)</option>
                  <option value="partially_completed">تکمیل ناقص</option>
                  <option value="failed">دارای خطا</option>
                  <option value="paused">متوقف‌شده</option>
                </select>
              )}

              <select
                value={sortBy}
                onChange={(e) => {
                  setSortBy(e.target.value);
                  setPage(1);
                }}
                className="px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="id">مرتب‌سازی: شناسه</option>
                <option value="name">مرتب‌سازی: نام محصول</option>
                <option value="demand_score">مرتب‌سازی: Demand Score</option>
                <option value="business_score">مرتب‌سازی: Business Opportunity</option>
                <option value="search_volume">مرتب‌سازی: حجم جستجو</option>
                <option value="yoy_growth">مرتب‌سازی: رشد سالانه YoY</option>
                <option value="qoq_growth">مرتب‌سازی: رشد سه‌ماهه QoQ</option>
                <option value="sell_price">مرتب‌سازی: قیمت فروش</option>
              </select>

              <button
                type="button"
                onClick={() => setSortDir((d) => (d === "desc" ? "asc" : "desc"))}
                title="تغییر جهت مرتب‌سازی"
                className="px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                {sortDir === "desc" ? "نزولی ↓" : "صعودی ↑"}
              </button>

              <button
                type="button"
                onClick={() => setFiltersOpen((o) => !o)}
                className={`px-3.5 py-2 text-xs font-medium rounded-xl border transition-colors ${
                  filtersOpen || activeFilterCount > 0
                    ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300"
                    : "border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 hover:bg-slate-100 dark:hover:bg-slate-800"
                }`}
              >
                فیلترهای پیشرفته{activeFilterCount > 0 ? ` (${formatNumber(activeFilterCount, numeralStyle)})` : ""}
              </button>

              <select
                value={pageSize}
                onChange={(e) => {
                  setPageSize(Number(e.target.value));
                  setPage(1);
                }}
                className="px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value={25}>{formatNumber(25, numeralStyle)} ردیف</option>
                <option value={50}>{formatNumber(50, numeralStyle)} ردیف</option>
                <option value={100}>{formatNumber(100, numeralStyle)} ردیف</option>
              </select>
            </div>

            <AdvancedFilterPanel
              open={filtersOpen}
              presetStatus={presetStatus}
              filters={filters}
              options={filterOptions}
              onChange={(next) => {
                setFilters(next);
                setPage(1);
              }}
              onReset={() => {
                setFilters(createInitialFilterState(presetStatus));
                setSearchInput("");
                setSortBy("id");
                setSortDir("desc");
                setPage(1);
              }}
              onApplyTopGrowthSort={() => {
                setSortBy("yoy_growth");
                setSortDir("desc");
                setPage(1);
              }}
            />

            {selectedIds.length > 0 && (
              <div className="rounded-xl bg-teal-500/10 border border-teal-500/30 p-3 flex flex-wrap items-center justify-between gap-3 text-xs">
                <span className="font-semibold text-teal-700 dark:text-teal-300">
                  {formatNumber(selectedIds.length, numeralStyle)} محصول انتخاب شده است
                </span>
                <div className="flex flex-wrap items-center gap-2">
                  <select
                    value={bulkCategoryId}
                    onChange={(e) => setBulkCategoryId(e.target.value)}
                    className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs"
                  >
                    <option value="">حذف دسته‌بندی (دسته‌بندی‌نشده)</option>
                    {categories.map((cat) => (
                      <option key={cat.id} value={cat.id}>
                        {cat.name}
                      </option>
                    ))}
                  </select>
                  <button
                    type="button"
                    disabled={isAssigning}
                    onClick={handleBulkAssignCategory}
                    className="px-3.5 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-50"
                  >
                    اعمال دسته‌بندی
                  </button>
                  <button
                    type="button"
                    onClick={() => setSelectedIds([])}
                    className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700"
                  >
                    لغو انتخاب
                  </button>
                </div>
              </div>
            )}
          </section>

          {loadError && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-4 text-xs text-rose-700 dark:text-rose-300">
              {loadError}
            </div>
          )}

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-3 w-10">
                      <input
                        type="checkbox"
                        checked={allOnPageSelected}
                        onChange={toggleSelectAllOnPage}
                        aria-label="انتخاب همه محصولات صفحه"
                        className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                      />
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">
                      <button type="button" onClick={() => handleSort("id")} className="hover:text-teal-500">
                        شناسه{renderSortIndicator("id")}
                      </button>
                    </th>
                    <th className="px-4 py-3 font-semibold">
                      <button type="button" onClick={() => handleSort("name")} className="hover:text-teal-500">
                        نام محصول{renderSortIndicator("name")}
                      </button>
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">
                      <button type="button" onClick={() => handleSort("brand")} className="hover:text-teal-500">
                        برند{renderSortIndicator("brand")}
                      </button>
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">دسته‌بندی</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">
                      <button type="button" onClick={() => handleSort("demand_score")} className="hover:text-teal-500">
                        Demand{renderSortIndicator("demand_score")}
                      </button>
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">
                      <button type="button" onClick={() => handleSort("search_volume")} className="hover:text-teal-500">
                        حجم جستجو{renderSortIndicator("search_volume")}
                      </button>
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">
                      <button type="button" onClick={() => handleSort("yoy_growth")} className="hover:text-teal-500">
                        رشد YoY{renderSortIndicator("yoy_growth")}
                      </button>
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">
                      <button type="button" onClick={() => handleSort("sell_price")} className="hover:text-teal-500">
                        قیمت فروش{renderSortIndicator("sell_price")}
                      </button>
                    </th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">وضعیت</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {!data || data.items.length === 0 ? (
                    <tr>
                      <td colSpan={11} className="px-6 py-12 text-center text-slate-500 dark:text-slate-400">
                        {isLoading
                          ? "در حال بارگذاری محصولات از دیتابیس..."
                          : "محصولی مطابق فیلترهای انتخاب‌شده یافت نشد."}
                      </td>
                    </tr>
                  ) : (
                    data.items.map((item) => {
                      const statusMeta = PROCESSING_STATUS_META[item.processingStatus] ?? {
                        label: item.processingStatus,
                        tone: "neutral" as BadgeTone,
                      };

                      return (
                        <tr
                          key={item.id}
                          className="hover:bg-slate-50 dark:hover:bg-slate-800/40 transition-colors"
                        >
                          <td className="px-3 py-3">
                            <input
                              type="checkbox"
                              checked={selectedIds.includes(item.id)}
                              onChange={() => toggleSelectRow(item.id)}
                              aria-label={`انتخاب ${item.name}`}
                              className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                            />
                          </td>
                          <td className="px-3 py-3 font-mono text-slate-500 whitespace-nowrap">
                            #{formatNumber(item.id, numeralStyle)}
                          </td>
                          <td className="px-4 py-3 font-medium max-w-xs">
                            <div className="truncate" title={item.name}>
                              {item.name}
                            </div>
                            {item.sourceSite && (
                              <div className="text-[11px] text-slate-400 truncate">
                                {item.sourceSite}
                                {item.sourcesCount > 1
                                  ? ` (+${formatNumber(item.sourcesCount - 1, numeralStyle)})`
                                  : ""}
                              </div>
                            )}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap text-slate-600 dark:text-slate-300">
                            {item.brand || "—"}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap text-slate-600 dark:text-slate-300">
                            {item.categoryName || "دسته‌بندی‌نشده"}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap font-semibold">
                            {item.demandScore !== null
                              ? formatNumber(Math.round(item.demandScore), numeralStyle)
                              : "—"}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            {formatNumber(item.avgMonthlySearches, numeralStyle)}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            {item.yoyGrowthPct !== null ? (
                              <span
                                className={
                                  item.yoyGrowthPct >= 0
                                    ? "text-emerald-600 dark:text-emerald-400 font-medium"
                                    : "text-rose-600 dark:text-rose-400 font-medium"
                                }
                              >
                                {item.yoyGrowthPct >= 0 ? "+" : ""}
                                {formatNumber(Number(item.yoyGrowthPct.toFixed(1)), numeralStyle)}٪
                              </span>
                            ) : (
                              "—"
                            )}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            {formatToman(item.sellPrice, numeralStyle)}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            <StatusBadge label={statusMeta.label} tone={statusMeta.tone} dot />
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            <button
                              type="button"
                              disabled={loadingDetail}
                              onClick={() => handleOpenDetail(item.id)}
                              className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px] font-medium"
                            >
                              جزئیات
                            </button>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>

            {data && data.total > 0 && (
              <div className="px-4 py-3 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex flex-wrap items-center justify-between gap-3 text-xs">
                <div className="text-slate-600 dark:text-slate-400">
                  صفحه {formatNumber(data.page, numeralStyle)} از{" "}
                  {formatNumber(data.totalPages, numeralStyle)} (مجموع{" "}
                  {formatNumber(data.total, numeralStyle)} محصول)
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={data.page <= 1 || isLoading}
                    onClick={() => setPage(1)}
                    className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    اولین
                  </button>
                  <button
                    type="button"
                    disabled={data.page <= 1 || isLoading}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    قبلی
                  </button>
                  <button
                    type="button"
                    disabled={data.page >= data.totalPages || isLoading}
                    onClick={() => setPage((p) => Math.min(data.totalPages, p + 1))}
                    className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    بعدی
                  </button>
                  <button
                    type="button"
                    disabled={data.page >= data.totalPages || isLoading}
                    onClick={() => setPage(data.totalPages)}
                    className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    آخرین
                  </button>
                </div>
              </div>
            )}
          </section>
        </>
      )}

      <ImportWizardModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onImportSuccess={() => {
          setPage(1);
          handleSubmoduleChange();
        }}
      />

      <ExportModal
        open={exportOpen}
        filteredTotal={data?.total ?? 0}
        activeQuery={activeQuery}
        onClose={() => setExportOpen(false)}
      />

      {selectedDetail && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-2xl max-h-[85vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
              <div className="min-w-0">
                <h3 className="text-sm font-bold truncate">{selectedDetail.product.name}</h3>
                <div className="text-[11px] text-slate-500 mt-0.5">
                  شناسه داخلی: #{formatNumber(selectedDetail.product.id, numeralStyle)}
                </div>
              </div>
              <button
                type="button"
                onClick={() => setSelectedDetail(null)}
                className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
              >
                <Icon name="close" className="w-4 h-4" />
              </button>
            </div>

            <div className="p-5 overflow-y-auto space-y-5 text-xs">
              <dl className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  <dt className="text-slate-500">برند</dt>
                  <dd className="font-semibold mt-1">{selectedDetail.product.brand || "ثبت نشده"}</dd>
                </div>
                <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 space-y-1.5">
                  <dt className="text-slate-500">دسته‌بندی محصول</dt>
                  <dd className="flex items-center gap-2">
                    <select
                      value={detailCategoryId}
                      onChange={(e) => setDetailCategoryId(e.target.value)}
                      className="flex-1 px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs"
                    >
                      <option value="">دسته‌بندی‌نشده</option>
                      {categories.map((cat) => (
                        <option key={cat.id} value={cat.id}>
                          {cat.name}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      disabled={isAssigning}
                      onClick={handleSaveDetailCategory}
                      className="px-2.5 py-1 rounded-lg bg-teal-600 text-white text-[11px] disabled:opacity-50"
                    >
                      ذخیره
                    </button>
                  </dd>
                </div>
                <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  <dt className="text-slate-500">تاریخ اولین ورود به سیستم</dt>
                  <dd className="font-semibold mt-1">
                    {formatDateTime(selectedDetail.product.firstImportedAt, numeralStyle)}
                  </dd>
                </div>
                <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  <dt className="text-slate-500">آخرین پردازش</dt>
                  <dd className="font-semibold mt-1">
                    {selectedDetail.product.lastProcessedAt
                      ? formatDateTime(selectedDetail.product.lastProcessedAt, numeralStyle)
                      : "هنوز پردازش نشده"}
                  </dd>
                </div>
              </dl>

              {selectedDetail.product.description && (
                <div className="space-y-1">
                  <div className="font-semibold text-slate-700 dark:text-slate-300">توضیحات</div>
                  <p className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 leading-6 text-slate-600 dark:text-slate-300">
                    {selectedDetail.product.description}
                  </p>
                </div>
              )}

              <div className="space-y-2">
                <div className="font-semibold text-slate-700 dark:text-slate-300">
                  منابع و اطلاعات اقتصادی مستقل ({formatNumber(selectedDetail.sources.length, numeralStyle)} منبع)
                </div>
                {selectedDetail.sources.map((src) => (
                  <div
                    key={src.id}
                    className="p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-2"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-semibold">{src.sourceSite || "منبع بدون نام"}</span>
                      <StatusBadge
                        label={renderStockLabel(src.stockStatus).label}
                        tone={renderStockLabel(src.stockStatus).tone}
                      />
                    </div>
                    <div className="grid grid-cols-2 gap-2 text-[11px]">
                      <div>قیمت خرید: {formatToman(src.buyPrice, numeralStyle)}</div>
                      <div>قیمت فروش: {formatToman(src.sellPrice, numeralStyle)}</div>
                    </div>
                    {src.sourceUrl && (
                      <div className="text-[11px] font-mono text-teal-600 dark:text-teal-400 break-all" dir="ltr">
                        {src.sourceUrl}
                      </div>
                    )}
                    {src.rawKeywords && (
                      <div className="text-[11px] text-slate-500">
                        کلمات کلیدی اولیه: {src.rawKeywords}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}