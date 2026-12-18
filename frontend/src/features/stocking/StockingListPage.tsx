import { useCallback, useEffect, useMemo, useState } from "react";
import {
  getProductFilterOptions,
  listFilteredProductIds,
  listProducts,
  type FilterOptions,
  type ProductListQuery,
  type ProductListResult,
} from "../../lib/bridge";
import {
  addProductsToStockingList,
  clearStockingList,
  exportStockingList,
  listStockingItems,
  listStockingProductIds,
  removeProductsFromStockingList,
  selectStockingExportPath,
  updateStockingItem,
  type StockingItem,
  type StockingListResult,
  type StockingPriority,
  type StockingStatus,
} from "../../lib/stockingBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber, formatToman } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import {
  AdvancedFilterPanel,
  buildProductListQueryFromFilters,
  countActiveFilters,
  createInitialFilterState,
  type FilterFormState,
} from "../products/AdvancedFilterPanel";
import { ProductIntelligenceModal, type DetailTab } from "../products/ProductIntelligenceModal";

type StockingTab = "list" | "catalog";

interface RowDraft {
  note: string;
  priority: StockingPriority;
  status: StockingStatus;
  targetQty: string;
  dirty: boolean;
}

export function StockingListPage() {
  const { numeralStyle, calendarMode, addToast } = useUI();

  const [activeTab, setActiveTab] = useState<StockingTab>("list");

  // --- وضعیت لیست موجودی ---
  const [searchListInput, setSearchListInput] = useState("");
  const [debouncedListSearch, setDebouncedListSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [priorityFilter, setPriorityFilter] = useState("all");
  const [exportTitle, setExportTitle] = useState("لیست محصولات جهت موجود کردن در سایت");

  const [listData, setListData] = useState<StockingListResult | null>(null);
  const [existingIds, setExistingIds] = useState<Set<number>>(new Set());
  const [drafts, setDrafts] = useState<Record<number, RowDraft>>({});
  const [savingRowId, setSavingRowId] = useState<number | null>(null);
  const [selectedListIds, setSelectedListIds] = useState<number[]>([]);
  const [isLoadingList, setIsLoadingList] = useState(false);
  const [exportingFormat, setExportingFormat] = useState<"html" | "pdf" | null>(null);
  const [confirmClearOpen, setConfirmClearOpen] = useState(false);

  // --- وضعیت انتخاب از کاتالوگ ---
  const [catalogSearchInput, setCatalogSearchInput] = useState("");
  const [debouncedCatalogSearch, setDebouncedCatalogSearch] = useState("");
  const [advFilters, setAdvFilters] = useState<FilterFormState>(() => createInitialFilterState("all"));
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [filterOptions, setFilterOptions] = useState<FilterOptions | null>(null);
  const [sortBy, setSortBy] = useState("business_score");
  const [sortDir, setSortDir] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [catalogData, setCatalogData] = useState<ProductListResult | null>(null);
  const [isLoadingCatalog, setIsLoadingCatalog] = useState(false);
  const [selectedCatalogIds, setSelectedCatalogIds] = useState<number[]>([]);
  const [defaultAddNote, setDefaultAddNote] = useState("");
  const [defaultAddPriority, setDefaultAddPriority] = useState<StockingPriority>("medium");
  const [isAdding, setIsAdding] = useState(false);

  const [detailTarget, setDetailTarget] = useState<{ id: number; tab: DetailTab } | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedListSearch(searchListInput.trim()), 250);
    return () => window.clearTimeout(t);
  }, [searchListInput]);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebouncedCatalogSearch(catalogSearchInput.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(t);
  }, [catalogSearchInput]);

  useEffect(() => {
    getProductFilterOptions()
      .then((opt) => setFilterOptions(opt))
      .catch(() => {});
  }, []);

  const syncDraftsFromItems = useCallback((items: StockingItem[]) => {
    setDrafts((prev) => {
      const next: Record<number, RowDraft> = {};
      for (const it of items) {
        const cur = prev[it.productId];
        if (cur && cur.dirty) {
          next[it.productId] = cur;
        } else {
          next[it.productId] = {
            note: it.note ?? "",
            priority: it.priority,
            status: it.status,
            targetQty: it.targetQty !== null && it.targetQty !== undefined ? String(it.targetQty) : "",
            dirty: false,
          };
        }
      }
      return next;
    });
  }, []);

  const loadStockingList = useCallback(async () => {
    setIsLoadingList(true);
    try {
      const [res, ids] = await Promise.all([
        listStockingItems({
          search: debouncedListSearch,
          status: statusFilter,
          priority: priorityFilter,
        }),
        listStockingProductIds(),
      ]);
      setListData(res);
      setExistingIds(new Set(ids));
      syncDraftsFromItems(res.items);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری لیست موجودکردن در سایت",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoadingList(false);
    }
  }, [debouncedListSearch, statusFilter, priorityFilter, syncDraftsFromItems, addToast]);

  useEffect(() => {
    loadStockingList();
  }, [loadStockingList]);

  const catalogQuery = useMemo<ProductListQuery>(
    () =>
      buildProductListQueryFromFilters(advFilters, {
        search: debouncedCatalogSearch,
        sortBy,
        sortDir,
        page,
        pageSize,
      }),
    [advFilters, debouncedCatalogSearch, sortBy, sortDir, page, pageSize]
  );

  const activeFilterCount = useMemo(() => countActiveFilters(advFilters, "all"), [advFilters]);

  const loadCatalog = useCallback(async () => {
    if (activeTab !== "catalog") return;
    setIsLoadingCatalog(true);
    try {
      const res = await listProducts(catalogQuery);
      setCatalogData(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری کاتالوگ محصولات",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoadingCatalog(false);
    }
  }, [activeTab, catalogQuery, addToast]);

  useEffect(() => {
    loadCatalog();
  }, [loadCatalog]);

  const updateRowDraft = (productId: number, patch: Partial<RowDraft>) => {
    setDrafts((prev) => {
      const cur = prev[productId] ?? {
        note: "",
        priority: "medium" as StockingPriority,
        status: "planned" as StockingStatus,
        targetQty: "",
        dirty: false,
      };
      return {
        ...prev,
        [productId]: { ...cur, ...patch, dirty: true },
      };
    });
  };

  const handleSaveRow = async (productId: number) => {
    const d = drafts[productId];
    if (!d) return;
    setSavingRowId(productId);
    try {
      const qtyTrim = d.targetQty.trim();
      const parsedQty = qtyTrim === "" ? null : parseInt(qtyTrim, 10);
      const updated = await updateStockingItem({
        productId,
        note: d.note,
        priority: d.priority,
        status: d.status,
        targetQty: parsedQty !== null && Number.isFinite(parsedQty) && parsedQty >= 0 ? parsedQty : null,
      });
      setDrafts((prev) => ({
        ...prev,
        [productId]: {
          note: updated.note,
          priority: updated.priority,
          status: updated.status,
          targetQty: updated.targetQty !== null ? String(updated.targetQty) : "",
          dirty: false,
        },
      }));
      addToast({ title: "نوت و وضعیت محصول ذخیره شد", tone: "success" });
      await loadStockingList();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره نوت",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setSavingRowId(null);
    }
  };

  const handleSaveAllDirty = async () => {
    const dirtyIds = Object.entries(drafts)
      .filter(([, d]) => d.dirty)
      .map(([id]) => Number(id));
    if (dirtyIds.length === 0) return;
    for (const pid of dirtyIds) {
      await handleSaveRow(pid);
    }
  };

  const handleRemoveProducts = async (ids: number[]) => {
    if (ids.length === 0) return;
    try {
      const removed = await removeProductsFromStockingList(ids);
      setSelectedListIds((prev) => prev.filter((id) => !ids.includes(id)));
      addToast({
        title: `${formatNumber(removed, numeralStyle)} محصول از لیست حذف شد`,
        tone: "info",
      });
      await loadStockingList();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف محصول از لیست",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleClearAll = async () => {
    try {
      const removed = await clearStockingList();
      setSelectedListIds([]);
      setConfirmClearOpen(false);
      addToast({
        title: `کل لیست پاک‌سازی شد (${formatNumber(removed, numeralStyle)} محصول)`,
        tone: "warning",
      });
      await loadStockingList();
    } catch (err: unknown) {
      addToast({
        title: "خطا در پاک‌سازی لیست",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleAddSelectedFromCatalog = async (idsToAdd: number[]) => {
    if (idsToAdd.length === 0) {
      addToast({ title: "ابتدا حداقل یک محصول را تیک بزنید", tone: "warning" });
      return;
    }
    setIsAdding(true);
    try {
      const res = await addProductsToStockingList({
        productIds: idsToAdd,
        defaultNote: defaultAddNote,
        priority: defaultAddPriority,
      });
      addToast({
        title: "محصولات به لیست موجودکردن در سایت اضافه شدند",
        description: `${formatNumber(res.addedCount, numeralStyle)} محصول جدید ثبت شد (${formatNumber(res.skippedCount, numeralStyle)} مورد قبلاً موجود بود). کل لیست: ${formatNumber(res.totalInList, numeralStyle)}.`,
        tone: "success",
      });
      setSelectedCatalogIds([]);
      await loadStockingList();
    } catch (err: unknown) {
      addToast({
        title: "خطا در افزودن محصولات",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAdding(false);
    }
  };

  const handleAddAllFilteredFromCatalog = async () => {
    setIsAdding(true);
    try {
      const ids = await listFilteredProductIds(catalogQuery);
      if (ids.length === 0) {
        addToast({ title: "هیچ محصولی با این فیلتر یافت نشد", tone: "warning" });
        return;
      }
      await handleAddSelectedFromCatalog(ids);
    } catch (err: unknown) {
      addToast({
        title: "خطا در واکشی محصولات فیلترشده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAdding(false);
    }
  };

  const handleExport = async (format: "html" | "pdf") => {
    if (!listData || listData.items.length === 0) {
      addToast({ title: "لیست محصولات برای خروجی گرفتن خالی است", tone: "warning" });
      return;
    }
    // ذخیره خودکار نوت‌های ذخیره‌نشده پیش از خروجی
    await handleSaveAllDirty();

    setExportingFormat(format);
    try {
      const outputPath = await selectStockingExportPath(format);
      if (!outputPath) {
        return;
      }
      const res = await exportStockingList({
        format,
        outputPath,
        title: exportTitle.trim() || "لیست محصولات جهت موجود کردن در سایت",
        calendarMode,
        filter: {
          search: debouncedListSearch,
          status: statusFilter,
          priority: priorityFilter,
        },
      });
      addToast({
        title: format === "pdf" ? "خروجی PDF با موفقیت تولید شد" : "خروجی HTML با موفقیت ذخیره شد",
        description: `مسیر: ${res.filePath} (${formatNumber(res.itemCount, numeralStyle)} محصول) — ${res.note}`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: `خطا در خروجی ${format.toUpperCase()}`,
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setExportingFormat(null);
    }
  };

  const dirtyCount = useMemo(
    () => Object.values(drafts).filter((d) => d.dirty).length,
    [drafts]
  );

  const toggleCatalogRow = (id: number) => {
    setSelectedCatalogIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  const allCatalogPageSelected = useMemo(() => {
    const items = catalogData?.items ?? [];
    if (items.length === 0) return false;
    return items.every((it) => selectedCatalogIds.includes(it.id));
  }, [catalogData, selectedCatalogIds]);

  const toggleAllCatalogPage = () => {
    const items = catalogData?.items ?? [];
    if (allCatalogPageSelected) {
      const pageIds = new Set(items.map((it) => it.id));
      setSelectedCatalogIds((prev) => prev.filter((id) => !pageIds.has(id)));
    } else {
      setSelectedCatalogIds((prev) => {
        const s = new Set(prev);
        for (const it of items) s.add(it.id);
        return Array.from(s);
      });
    }
  };

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">لیست محصولات جهت موجود کردن در سایت</h2>
            <StatusBadge
              label={`${formatNumber(listData?.totalCount ?? 0, numeralStyle)} محصول در لیست`}
              tone="info"
              dot
            />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            مدیریت لیست تأمین و موجودی سایت، ثبت نوت و یادداشت خرید برای هر محصول و دریافت خروجی مستقیم PDF یا HTML
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <button
            type="button"
            disabled={exportingFormat !== null || (listData?.items.length ?? 0) === 0}
            onClick={() => handleExport("pdf")}
            className="px-3.5 py-2 rounded-xl bg-rose-600 hover:bg-rose-700 text-white font-medium disabled:opacity-40"
          >
            {exportingFormat === "pdf" ? "در حال تولید PDF..." : "خروجی PDF"}
          </button>

          <button
            type="button"
            disabled={exportingFormat !== null || (listData?.items.length ?? 0) === 0}
            onClick={() => handleExport("html")}
            className="px-3.5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {exportingFormat === "html" ? "در حال تولید HTML..." : "خروجی HTML"}
          </button>

          <button
            type="button"
            disabled={isLoadingList}
            onClick={loadStockingList}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoadingList ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-5 gap-3 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">کل محصولات لیست</div>
          <div className="text-2xl font-bold text-teal-600 dark:text-teal-400">
            {formatNumber(listData?.totalCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">اولویت بالا</div>
          <div className="text-2xl font-bold text-rose-600 dark:text-rose-400">
            {formatNumber(listData?.highCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">برنامه‌ریزی‌شده</div>
          <div className="text-2xl font-bold text-sky-600 dark:text-sky-400">
            {formatNumber(listData?.plannedCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">سفارش‌داده‌شده</div>
          <div className="text-2xl font-bold text-violet-600 dark:text-violet-400">
            {formatNumber(listData?.orderedCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">موجودشده در سایت</div>
          <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400">
            {formatNumber(listData?.stockedCount ?? 0, numeralStyle)}
          </div>
        </div>
      </section>

      <div className="flex flex-wrap items-center gap-2 text-xs">
        <button
          type="button"
          onClick={() => setActiveTab("list")}
          className={`px-4 py-2 rounded-xl font-semibold border transition-colors ${
            activeTab === "list"
              ? "border-teal-500 bg-teal-600 text-white"
              : "border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-50 dark:hover:bg-slate-800"
          }`}
        >
          لیست موجودی و نوت‌ها ({formatNumber(listData?.totalCount ?? 0, numeralStyle)})
        </button>

        <button
          type="button"
          onClick={() => setActiveTab("catalog")}
          className={`px-4 py-2 rounded-xl font-semibold border transition-colors ${
            activeTab === "catalog"
              ? "border-teal-500 bg-teal-600 text-white"
              : "border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-50 dark:hover:bg-slate-800"
          }`}
        >
          + افزودن محصول از کاتالوگ (با فیلتر پیشرفته)
        </button>
      </div>

      {activeTab === "list" ? (
        <>
          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
              <input
                type="text"
                value={searchListInput}
                onChange={(e) => setSearchListInput(e.target.value)}
                placeholder="جستجو در نام محصول، برند یا متن نوت..."
                className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />

              <select
                value={statusFilter}
                onChange={(e) => setStatusFilter(e.target.value)}
                className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="all">همه وضعیت‌ها</option>
                <option value="planned">برنامه‌ریزی‌شده</option>
                <option value="ordered">سفارش‌داده‌شده</option>
                <option value="stocked">موجودشده در سایت</option>
              </select>

              <select
                value={priorityFilter}
                onChange={(e) => setPriorityFilter(e.target.value)}
                className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="all">همه اولویت‌ها</option>
                <option value="high">اولویت بالا</option>
                <option value="medium">اولویت متوسط</option>
                <option value="low">اولویت پایین</option>
              </select>

              <input
                type="text"
                value={exportTitle}
                onChange={(e) => setExportTitle(e.target.value)}
                placeholder="عنوان فایل خروجی PDF / HTML..."
                className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
              <div className="flex flex-wrap items-center gap-2">
                {dirtyCount > 0 && (
                  <button
                    type="button"
                    onClick={handleSaveAllDirty}
                    className="px-3.5 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white font-medium"
                  >
                    ذخیره همه تغییرات نوت ({formatNumber(dirtyCount, numeralStyle)})
                  </button>
                )}

                {selectedListIds.length > 0 && (
                  <button
                    type="button"
                    onClick={() => handleRemoveProducts(selectedListIds)}
                    className="px-3.5 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white font-medium"
                  >
                    حذف {formatNumber(selectedListIds.length, numeralStyle)} مورد انتخاب‌شده
                  </button>
                )}
              </div>

              {(listData?.totalCount ?? 0) > 0 && (
                <button
                  type="button"
                  onClick={() => setConfirmClearOpen(true)}
                  className="px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
                >
                  پاک‌سازی کامل لیست
                </button>
              )}
            </div>
          </section>

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-3 w-10">
                      <input
                        type="checkbox"
                        checked={
                          (listData?.items.length ?? 0) > 0 &&
                          (listData?.items ?? []).every((i) => selectedListIds.includes(i.productId))
                        }
                        onChange={(e) => {
                          if (e.target.checked) {
                            setSelectedListIds((listData?.items ?? []).map((i) => i.productId));
                          } else {
                            setSelectedListIds([]);
                          }
                        }}
                      />
                    </th>
                    <th className="px-3 py-3 font-semibold">محصول / برند</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">قیمت خرید / فروش</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">شاخص بازار</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">اولویت / وضعیت / تعداد</th>
                    <th className="px-3 py-3 font-semibold min-w-[260px]">نوت و یادداشت خرید</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {!listData || listData.items.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="p-10 text-center text-slate-500">
                        {isLoadingList
                          ? "در حال بارگذاری لیست..."
                          : "هنوز محصولی در لیست موجودکردن در سایت ثبت نشده است. از تب «افزودن محصول از کاتالوگ» یا صفحات محصولات و مقایسه، محصولات دلخواه را اضافه کنید."}
                      </td>
                    </tr>
                  ) : (
                    listData.items.map((item) => {
                      const d = drafts[item.productId] ?? {
                        note: item.note,
                        priority: item.priority,
                        status: item.status,
                        targetQty: item.targetQty !== null ? String(item.targetQty) : "",
                        dirty: false,
                      };
                      const isSaving = savingRowId === item.productId;
                      return (
                        <tr
                          key={item.productId}
                          className="hover:bg-slate-50/70 dark:hover:bg-slate-800/30 align-top"
                        >
                          <td className="px-3 py-3">
                            <input
                              type="checkbox"
                              checked={selectedListIds.includes(item.productId)}
                              onChange={() =>
                                setSelectedListIds((prev) =>
                                  prev.includes(item.productId)
                                    ? prev.filter((x) => x !== item.productId)
                                    : [...prev, item.productId]
                                )
                              }
                            />
                          </td>
                          <td className="px-3 py-3 max-w-[240px]">
                            <button
                              type="button"
                              onClick={() =>
                                setDetailTarget({ id: item.productId, tab: "score" })
                              }
                              className="font-semibold text-right hover:text-teal-600 dark:hover:text-teal-400"
                            >
                              {item.productName}
                            </button>
                            <div className="text-[11px] text-slate-500 mt-0.5">
                              {item.brand || "بدون برند"} • {item.categoryName || "بدون دسته"}
                            </div>
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap text-[11px]">
                            <div>خرید: {formatToman(item.buyPrice, numeralStyle)}</div>
                            <div className="text-slate-500">
                              فروش: {formatToman(item.sellPrice, numeralStyle)}
                            </div>
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap text-[11px]">
                            <div>
                              تقاضا:{" "}
                              <strong>
                                {item.demandScore !== null
                                  ? formatNumber(item.demandScore, numeralStyle)
                                  : "—"}
                              </strong>{" "}
                              | فرصت:{" "}
                              <strong>
                                {item.businessOpportunityScore !== null
                                  ? formatNumber(item.businessOpportunityScore, numeralStyle)
                                  : "—"}
                              </strong>
                            </div>
                            <div className="text-slate-500">
                              جستجو:{" "}
                              {item.avgMonthlySearches !== null
                                ? formatNumber(item.avgMonthlySearches, numeralStyle)
                                : "—"}
                            </div>
                          </td>
                          <td className="px-3 py-3 space-y-1.5 min-w-[155px]">
                            <select
                              value={d.priority}
                              onChange={(e) =>
                                updateRowDraft(item.productId, {
                                  priority: e.target.value as StockingPriority,
                                })
                              }
                              className="w-full px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-[11px]"
                            >
                              <option value="high">اولویت بالا</option>
                              <option value="medium">اولویت متوسط</option>
                              <option value="low">اولویت پایین</option>
                            </select>

                            <select
                              value={d.status}
                              onChange={(e) =>
                                updateRowDraft(item.productId, {
                                  status: e.target.value as StockingStatus,
                                })
                              }
                              className="w-full px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-[11px]"
                            >
                              <option value="planned">برنامه‌ریزی‌شده</option>
                              <option value="ordered">سفارش‌داده‌شده</option>
                              <option value="stocked">موجودشده در سایت</option>
                            </select>

                            <input
                              type="number"
                              min={0}
                              value={d.targetQty}
                              onChange={(e) =>
                                updateRowDraft(item.productId, { targetQty: e.target.value })
                              }
                              placeholder="تعداد هدف"
                              className="w-full px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-[11px]"
                            />
                          </td>
                          <td className="px-3 py-3">
                            <textarea
                              rows={3}
                              value={d.note}
                              onChange={(e) =>
                                updateRowDraft(item.productId, { note: e.target.value })
                              }
                              onKeyDown={(e) => {
                                if (e.ctrlKey && e.key === "Enter") {
                                  handleSaveRow(item.productId);
                                }
                              }}
                              placeholder="نوت اختصاصی این محصول (تأمین‌کننده، قیمت پیشنهادی، مدل، دلیل موجود کردن و...)"
                              className={`w-full px-2.5 py-2 rounded-xl border text-xs resize-y ${
                                d.dirty
                                  ? "border-amber-500 bg-amber-50/40 dark:bg-amber-950/20"
                                  : "border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                              }`}
                            />
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap space-y-1.5">
                            <button
                              type="button"
                              disabled={isSaving || !d.dirty}
                              onClick={() => handleSaveRow(item.productId)}
                              className="block w-full px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-35"
                            >
                              {isSaving ? "ذخیره..." : "ذخیره نوت"}
                            </button>
                            <button
                              type="button"
                              onClick={() => handleRemoveProducts([item.productId])}
                              className="block w-full px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
                            >
                              حذف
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
        </>
      ) : (
        <section className="space-y-4">
          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
            <div className="flex flex-wrap items-center gap-2.5">
              <input
                type="text"
                value={catalogSearchInput}
                onChange={(e) => setCatalogSearchInput(e.target.value)}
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

            <div className="flex flex-wrap items-center gap-2.5 pt-2 border-t border-slate-100 dark:border-slate-800">
              <input
                type="text"
                value={defaultAddNote}
                onChange={(e) => setDefaultAddNote(e.target.value)}
                placeholder="نوت اولیه مشترک (اختیاری) برای محصولات جدید..."
                className="flex-1 min-w-[200px] px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />
              <select
                value={defaultAddPriority}
                onChange={(e) => setDefaultAddPriority(e.target.value as StockingPriority)}
                className="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="high">اولویت بالا</option>
                <option value="medium">اولویت متوسط</option>
                <option value="low">اولویت پایین</option>
              </select>
              <button
                type="button"
                disabled={isAdding || selectedCatalogIds.length === 0}
                onClick={() => handleAddSelectedFromCatalog(selectedCatalogIds)}
                className="px-3.5 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
              >
                افزودن {formatNumber(selectedCatalogIds.length, numeralStyle)} محصول انتخاب‌شده
              </button>
              <button
                type="button"
                disabled={isAdding || (catalogData?.total ?? 0) === 0}
                onClick={handleAddAllFilteredFromCatalog}
                className="px-3.5 py-1.5 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10 font-medium disabled:opacity-40"
              >
                افزودن همه {formatNumber(catalogData?.total ?? 0, numeralStyle)} محصول فیلترشده
              </button>
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-3 w-10">
                      <input
                        type="checkbox"
                        checked={allCatalogPageSelected}
                        onChange={toggleAllCatalogPage}
                      />
                    </th>
                    <th className="px-3 py-3 font-semibold">محصول</th>
                    <th className="px-3 py-3 font-semibold">برند / دسته</th>
                    <th className="px-3 py-3 font-semibold">Demand / فرصت</th>
                    <th className="px-3 py-3 font-semibold">جستجوی ماهانه</th>
                    <th className="px-3 py-3 font-semibold">وضعیت</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                  {isLoadingCatalog ? (
                    <tr>
                      <td colSpan={6} className="p-8 text-center text-slate-500">
                        در حال بارگذاری کاتالوگ...
                      </td>
                    </tr>
                  ) : (catalogData?.items.length ?? 0) === 0 ? (
                    <tr>
                      <td colSpan={6} className="p-8 text-center text-slate-500">
                        محصولی مطابق این فیلتر یافت نشد.
                      </td>
                    </tr>
                  ) : (
                    (catalogData?.items ?? []).map((it) => {
                      const inList = existingIds.has(it.id);
                      return (
                        <tr
                          key={it.id}
                          className="hover:bg-slate-50/70 dark:hover:bg-slate-800/30"
                        >
                          <td className="px-3 py-2.5">
                            <input
                              type="checkbox"
                              checked={selectedCatalogIds.includes(it.id)}
                              onChange={() => toggleCatalogRow(it.id)}
                            />
                          </td>
                          <td className="px-3 py-2.5 font-medium">{it.name}</td>
                          <td className="px-3 py-2.5 text-slate-500">
                            {it.brand || "—"} • {it.categoryName || "بدون دسته"}
                          </td>
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            {it.demandScore !== null ? formatNumber(it.demandScore, numeralStyle) : "—"} /{" "}
                            {it.businessOpportunityScore !== null
                              ? formatNumber(it.businessOpportunityScore, numeralStyle)
                              : "—"}
                          </td>
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            {it.avgMonthlySearches !== null
                              ? formatNumber(it.avgMonthlySearches, numeralStyle)
                              : "—"}
                          </td>
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            {inList ? (
                              <StatusBadge label="در لیست موجودی" tone="success" />
                            ) : (
                              <button
                                type="button"
                                onClick={() => handleAddSelectedFromCatalog([it.id])}
                                className="px-2.5 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10 text-[11px]"
                              >
                                + افزودن
                              </button>
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>

            {catalogData && catalogData.totalPages > 1 && (
              <div className="px-4 py-3 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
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
        </section>
      )}

      <ConfirmDialog
        open={confirmClearOpen}
        title="پاک‌سازی کامل لیست موجودکردن در سایت"
        description="آیا از حذف تمامی محصولات و نوت‌های ثبت‌شده در لیست موجودی اطمینان دارید؟ (محصولات اصلی کاتالوگ دست‌نخورده باقی می‌مانند)"
        confirmLabel="پاک‌سازی کامل"
        tone="danger"
        onConfirm={handleClearAll}
        onCancel={() => setConfirmClearOpen(false)}
      />

      {detailTarget && (
        <ProductIntelligenceModal
          productId={detailTarget.id}
          initialTab={detailTarget.tab}
          onClose={() => setDetailTarget(null)}
          onUpdated={loadStockingList}
        />
      )}
    </div>
  );
}
