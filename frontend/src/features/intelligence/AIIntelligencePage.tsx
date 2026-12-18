import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  getProductFilterOptions,
  listFilteredProductIds,
  listProducts,
  type FilterOptions,
  type ProductListQuery,
  type ProductListResult,
} from "../../lib/bridge";
import { getTopProducts } from "../../lib/intelligenceBridge";
import {
  cancelBatchAIAnalysis,
  estimateAICost,
  getAIUsageSummary,
  getBatchAIAnalysisProgress,
  listRecentAIAnalyses,
  startBatchAIAnalysis,
  type AIAnalysisRecord,
  type AIBatchAnalysisProgress,
  type AICostEstimate,
  type AIUsageSummary,
} from "../../lib/aiBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { aiVerdictMeta } from "../products/ProductAITab";
import { ProductIntelligenceModal } from "../products/ProductIntelligenceModal";
import {
  AdvancedFilterPanel,
  buildProductListQueryFromFilters,
  countActiveFilters,
  createInitialFilterState,
  type FilterFormState,
} from "../products/AdvancedFilterPanel";

export function AIIntelligencePage() {
  const { numeralStyle, addToast } = useUI();

  const [usage, setUsage] = useState<AIUsageSummary | null>(null);
  const [recent, setRecent] = useState<AIAnalysisRecord[]>([]);
  const [isLoadingOverview, setIsLoadingOverview] = useState(false);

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

  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [chunkSize, setChunkSize] = useState<number>(10);
  const [skipIfAnalyzed, setSkipIfAnalyzed] = useState(true);

  const [estimate, setEstimate] = useState<AICostEstimate | null>(null);
  const [isEstimating, setIsEstimating] = useState(false);
  const [isStarting, setIsStarting] = useState(false);
  const [progress, setProgress] = useState<AIBatchAnalysisProgress | null>(null);

  const [detailProductId, setDetailProductId] = useState<number | null>(null);
  const prevRunningRef = useRef(false);

  const loadOverview = useCallback(async () => {
    setIsLoadingOverview(true);
    try {
      const [u, list] = await Promise.all([getAIUsageSummary(), listRecentAIAnalyses(60)]);
      setUsage(u);
      setRecent(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری وضعیت AI Product Intelligence",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoadingOverview(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadOverview();
    getProductFilterOptions()
      .then((opt) => setFilterOptions(opt))
      .catch(() => {});
  }, [loadOverview]);

  // بازیابی فوری وضعیت عملیات پس‌زمینه (حتی پس از خروج به صفحه لاگ و بازگشت)
  useEffect(() => {
    let active = true;
    const poll = async () => {
      try {
        const p = await getBatchAIAnalysisProgress();
        if (!active) return;
        setProgress(p);
        if (prevRunningRef.current && !p.running) {
          loadOverview();
        }
        prevRunningRef.current = p.running;
      } catch {
        // نادیده گرفتن خطای موقت پولینگ
      }
    };
    poll();
    const timer = window.setInterval(poll, 900);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [loadOverview]);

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
        title: "خطا در بارگذاری فهرست محصولات",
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

  const toggleProduct = (id: number) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
    setEstimate(null);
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
    setEstimate(null);
  };

  const handleSelectAllFiltered = async () => {
    try {
      const ids = await listFilteredProductIds(activeQuery);
      if (ids.length === 0) {
        addToast({ title: "هیچ محصولی مطابق فیلتر فعلی یافت نشد", tone: "warning" });
        return;
      }
      setSelectedIds(ids);
      setEstimate(null);
      addToast({
        title: `${formatNumber(ids.length, numeralStyle)} محصول فیلترشده انتخاب شد`,
        tone: "info",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در انتخاب محصولات فیلترشده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const loadTopProductsQuick = async (count: number) => {
    try {
      const top = await getTopProducts({
        search: "",
        brand: "all",
        categoryId: null,
        trendDirection: "all",
        competition: "all",
        sortBy: "business_opportunity",
        minConfidence: 40,
        limit: count,
      });
      if (top.items.length === 0) {
        addToast({ title: "محصول امتیازدهی‌شده‌ای یافت نشد", tone: "warning" });
        return;
      }
      setSelectedIds(top.items.map((it) => it.productId));
      setEstimate(null);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری محصولات برتر",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleEstimate = async () => {
    if (selectedIds.length === 0) {
      addToast({ title: "ابتدا حداقل یک محصول را تیک بزنید", tone: "warning" });
      return;
    }
    setIsEstimating(true);
    try {
      const est = await estimateAICost(selectedIds);
      setEstimate(est);
    } catch (err: unknown) {
      addToast({
        title: "خطا در برآورد هزینه AI",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsEstimating(false);
    }
  };

  const handleStartBatch = async (idsToRun: number[]) => {
    if (idsToRun.length === 0) {
      addToast({ title: "حداقل یک محصول انتخاب کنید", tone: "warning" });
      return;
    }
    const safeChunk = Math.max(1, Math.min(100, Number(chunkSize) || 10));
    setIsStarting(true);
    try {
      const p = await startBatchAIAnalysis({
        productIds: idsToRun,
        skipIfAnalyzed,
        chunkSize: safeChunk,
      });
      setProgress(p);
      setEstimate(null);
      addToast({
        title: "تحلیل هوشمند گروهی شروع شد",
        description: `${formatNumber(idsToRun.length, numeralStyle)} محصول در دسته‌های ${formatNumber(safeChunk, numeralStyle)}تایی در پس‌زمینه تحلیل می‌شوند.`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در شروع تحلیل گروهی AI",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsStarting(false);
    }
  };

  const handleCancelBatch = async () => {
    try {
      await cancelBatchAIAnalysis();
      addToast({
        title: "درخواست توقف ثبت شد",
        description: "نتایج محصولات تحلیل‌شده حفظ شده و می‌توانید ادامه را بعداً ازسر بگیرید.",
        tone: "warning",
      });
    } catch {
      // ignore
    }
  };

  const progressPct = useMemo(() => {
    if (!progress || progress.totalProducts <= 0) return 0;
    return Math.min(100, Math.round((progress.processedProducts / progress.totalProducts) * 100));
  }, [progress]);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">تحلیل هوشمند محصولات (AI Product Intelligence)</h2>
            <StatusBadge
              label={usage?.enabled ? `${usage.activeProvider} / ${usage.activeModel}` : "غیرفعال در تنظیمات"}
              tone={usage?.enabled ? "success" : "neutral"}
              dot
            />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            مشاهده کل محصولات با فیلتر پیشرفته یکسان، انتخاب دستی محصولات دلخواه و اجرای تحلیل هوشمند به‌صورت دسته‌ای (مثلاً ۱۰ تا ۱۰ تا) با پایش زنده و کنترل بودجه
          </p>
        </div>

        <button
          type="button"
          disabled={isLoadingOverview}
          onClick={() => {
            loadOverview();
            loadCatalog();
          }}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoadingOverview ? "animate-spin" : ""}`} />
          بروزرسانی
        </button>
      </section>

      {usage && (
        <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
            <div className="text-slate-500">مصرف ماهانه / سقف بودجه</div>
            <div className="text-xl font-bold font-mono" dir="ltr">
              ${usage.monthSpentUsd.toFixed(4)} / ${usage.monthlyBudgetUsd.toFixed(2)}
            </div>
            <div className="w-full h-1.5 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden mt-1">
              <div
                className={`h-full ${usage.budgetUsedPct >= 85 ? "bg-rose-500" : "bg-teal-500"}`}
                style={{ width: `${Math.min(100, usage.budgetUsedPct)}%` }}
              />
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
            <div className="text-slate-500">باقی‌مانده بودجه ماهانه</div>
            <div className="text-xl font-bold font-mono text-emerald-600 dark:text-emerald-400" dir="ltr">
              ${usage.remainingBudgetUsd.toFixed(4)}
            </div>
            <div className="text-[11px] text-slate-400">
              توکن ماه جاری: {formatNumber(usage.monthTotalTokens, numeralStyle)}
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
            <div className="text-slate-500">فراخوانی‌های ماه جاری</div>
            <div className="text-xl font-bold">
              {formatNumber(usage.monthCallsCount, numeralStyle)}
            </div>
            <div className="text-[11px] text-slate-400">
              ناموفق: {formatNumber(usage.monthFailedCalls, numeralStyle)}
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
            <div className="text-slate-500">کل تحلیل‌های ذخیره‌شده</div>
            <div className="text-xl font-bold text-teal-600 dark:text-teal-400">
              {formatNumber(usage.allTimeAnalyses, numeralStyle)}
            </div>
            <div className="text-[11px] text-slate-400">
              کلید API: {usage.apiKeyConfigured ? "ثبت‌شده" : "ثبت‌نشده"}
            </div>
          </div>
        </section>
      )}

      {progress && progress.status !== "idle" && (
        <section className="rounded-2xl border border-teal-500/40 bg-teal-500/5 dark:bg-teal-950/20 p-4 space-y-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge
                label={
                  progress.running
                    ? `در حال اجرا — دسته ${formatNumber(progress.currentChunk, numeralStyle)} از ${formatNumber(progress.totalChunks, numeralStyle)}`
                    : progress.status === "paused"
                    ? "متوقف‌شده (قابل ادامه)"
                    : progress.status === "completed"
                    ? "تکمیل‌شده"
                    : "خطا"
                }
                tone={
                  progress.running
                    ? "info"
                    : progress.status === "completed"
                    ? "success"
                    : "warning"
                }
                dot
              />
              <span className="font-semibold">
                {formatNumber(progress.processedProducts, numeralStyle)} از{" "}
                {formatNumber(progress.totalProducts, numeralStyle)} محصول ({formatNumber(progressPct, numeralStyle)}٪)
              </span>
              {progress.currentProductName && progress.running && (
                <span className="text-slate-500 truncate max-w-xs">
                  محصول فعلی: {progress.currentProductName}
                </span>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {progress.running && (
                <button
                  type="button"
                  onClick={handleCancelBatch}
                  className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white font-medium"
                >
                  توقف موقت (Stop)
                </button>
              )}
              {!progress.running && progress.remainingIds.length > 0 && (
                <button
                  type="button"
                  disabled={isStarting}
                  onClick={() => handleStartBatch(progress.remainingIds)}
                  className="px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white font-medium"
                >
                  ادامه تحلیل ({formatNumber(progress.remainingIds.length, numeralStyle)} محصول باقی‌مانده)
                </button>
              )}
            </div>
          </div>

          <div className="w-full h-2.5 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
            <div
              className={`h-full transition-all duration-300 ${
                progress.running
                  ? "bg-teal-500"
                  : progress.status === "completed"
                  ? "bg-emerald-500"
                  : "bg-amber-500"
              }`}
              style={{ width: `${progressPct}%` }}
            />
          </div>

          <div className="flex flex-wrap items-center gap-4 text-[11px] text-slate-600 dark:text-slate-300">
            <span>موفق: <strong>{formatNumber(progress.completedCount, numeralStyle)}</strong></span>
            <span>ردشده (قبلاً تحلیل‌شده): <strong>{formatNumber(progress.skippedCount, numeralStyle)}</strong></span>
            <span>ناموفق: <strong>{formatNumber(progress.failedCount, numeralStyle)}</strong></span>
            <span>اندازه دسته: <strong>{formatNumber(progress.chunkSize, numeralStyle)} محصول</strong></span>
            <span dir="ltr" className="font-mono">
              Tokens: {progress.totalTokens} | Cost: ${progress.totalCostUsd.toFixed(5)}
            </span>
          </div>

          {progress.stopReason && (
            <div className="text-[11px] text-amber-700 dark:text-amber-300 font-medium">
              {progress.stopReason}
            </div>
          )}
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold">انتخاب محصولات از کل کاتالوگ برای تحلیل هوشمند AI</h3>
            <p className="text-[11px] text-slate-500 mt-0.5">
              محصولات را با فیلتر پیشرفته محدود کنید، موارد دلخواه را تیک بزنید و تحلیل را به‌صورت دسته‌ای (مثلاً ۱۰ تا ۱۰ تا) اجرا کنید.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => loadTopProductsQuick(10)}
              className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            >
              انتخاب ۱۰ محصول برتر
            </button>
            <button
              type="button"
              onClick={handleSelectAllFiltered}
              className="px-3 py-1.5 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10"
            >
              انتخاب همه {formatNumber(catalogData?.total ?? 0, numeralStyle)} محصول فیلترشده
            </button>
            {selectedIds.length > 0 && (
              <button
                type="button"
                onClick={() => {
                  setSelectedIds([]);
                  setEstimate(null);
                }}
                className="px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
              >
                پاک کردن انتخاب‌ها ({formatNumber(selectedIds.length, numeralStyle)})
              </button>
            )}
          </div>
        </div>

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

        {/* نوار تنظیم دسته و اجرا */}
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-3 flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <span className="font-semibold text-teal-700 dark:text-teal-300">
              انتخاب‌شده: {formatNumber(selectedIds.length, numeralStyle)} محصول
            </span>

            <div className="flex items-center gap-1.5">
              <span className="text-slate-500">تحلیل دسته‌ای:</span>
              {[5, 10, 20, 50].map((sz) => (
                <button
                  key={sz}
                  type="button"
                  onClick={() => setChunkSize(sz)}
                  className={`px-2 py-1 rounded-lg border text-[11px] ${
                    chunkSize === sz
                      ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300 font-semibold"
                      : "border-slate-200 dark:border-slate-700"
                  }`}
                >
                  {formatNumber(sz, numeralStyle)}تایی
                </button>
              ))}
              <input
                type="number"
                min={1}
                max={100}
                value={chunkSize}
                onChange={(e) => setChunkSize(Math.max(1, Math.min(100, Number(e.target.value) || 10)))}
                className="w-16 px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-center"
              />
            </div>

            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={skipIfAnalyzed}
                onChange={(e) => setSkipIfAnalyzed(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>رد کردن محصولات تحلیل‌شده قبلی</span>
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              disabled={isEstimating || selectedIds.length === 0}
              onClick={handleEstimate}
              className="px-3.5 py-2 rounded-xl border border-teal-500/50 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10 font-medium disabled:opacity-40"
            >
              {isEstimating ? "در حال برآورد..." : "برآورد هزینه"}
            </button>

            <button
              type="button"
              disabled={isStarting || Boolean(progress?.running) || selectedIds.length === 0}
              onClick={() => handleStartBatch(selectedIds)}
              className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
            >
              {progress?.running
                ? "تحلیل در حال اجرا است..."
                : `شروع تحلیل AI (${formatNumber(selectedIds.length, numeralStyle)} محصول — ${formatNumber(chunkSize, numeralStyle)} تا ${formatNumber(chunkSize, numeralStyle)} تا)`}
            </button>
          </div>
        </div>

        {estimate && (
          <div className="rounded-xl border border-sky-500/30 bg-sky-500/5 p-3 flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="space-y-0.5">
              <div className="font-semibold">
                برآورد برای {formatNumber(estimate.targetProducts, numeralStyle)} محصول ({estimate.provider} / {estimate.modelName}):
              </div>
              <div className="text-slate-600 dark:text-slate-300 font-mono" dir="ltr">
                Tokens ≈ {estimate.estimatedTotalTokens.toLocaleString()} | Cost ≈ ${estimate.estimatedCostUsd.toFixed(5)} | Remaining Monthly: ${estimate.remainingBudgetUsd.toFixed(4)}
              </div>
              {estimate.blockingReason && (
                <div className="text-rose-600 dark:text-rose-400 font-medium">
                  {estimate.blockingReason}
                </div>
              )}
            </div>
            <StatusBadge
              label={estimate.withinBudget && !estimate.blockingReason ? "مجاز در سقف بودجه" : "هشدار / مسدود"}
              tone={estimate.withinBudget && !estimate.blockingReason ? "success" : "danger"}
            />
          </div>
        )}

        {/* جدول صفحه‌بندی‌شده همه محصولات */}
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-xs text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2.5 w-10">
                    <input type="checkbox" checked={allOnPageSelected} onChange={toggleAllOnPage} />
                  </th>
                  <th className="px-3 py-2.5 font-semibold">محصول</th>
                  <th className="px-3 py-2.5 font-semibold">برند / دسته‌بندی</th>
                  <th className="px-3 py-2.5 font-semibold whitespace-nowrap">Demand / فرصت</th>
                  <th className="px-3 py-2.5 font-semibold whitespace-nowrap">جستجوی ماهانه</th>
                  <th className="px-3 py-2.5 font-semibold whitespace-nowrap">رشد QoQ</th>
                  <th className="px-3 py-2.5 font-semibold whitespace-nowrap">اطمینان داده</th>
                  <th className="px-3 py-2.5 font-semibold whitespace-nowrap">پرونده</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
                {isLoadingCatalog ? (
                  <tr>
                    <td colSpan={8} className="p-8 text-center text-slate-500">
                      در حال بارگذاری محصولات...
                    </td>
                  </tr>
                ) : (catalogData?.items.length ?? 0) === 0 ? (
                  <tr>
                    <td colSpan={8} className="p-8 text-center text-slate-500">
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
                        <td className="px-3 py-2.5">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleProduct(it.id)}
                          />
                        </td>
                        <td className="px-3 py-2.5 font-medium max-w-[260px] truncate" title={it.name}>
                          {it.name}
                        </td>
                        <td className="px-3 py-2.5 text-slate-500">
                          {it.brand || "—"} • {it.categoryName || "بدون دسته"}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          <strong>{it.demandScore !== null ? formatNumber(it.demandScore, numeralStyle) : "—"}</strong>
                          {" / "}
                          <span>{it.businessOpportunityScore !== null ? formatNumber(it.businessOpportunityScore, numeralStyle) : "—"}</span>
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          {it.avgMonthlySearches !== null
                            ? formatNumber(it.avgMonthlySearches, numeralStyle)
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          {it.qoqGrowthPct !== null
                            ? `${it.qoqGrowthPct > 0 ? "+" : ""}${formatNumber(it.qoqGrowthPct, numeralStyle)}٪`
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          {it.dataConfidenceScore !== null
                            ? `${formatNumber(it.dataConfidenceScore, numeralStyle)}٪`
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          <button
                            type="button"
                            onClick={() => setDetailProductId(it.id)}
                            className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
                          >
                            مشاهده AI
                          </button>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          {catalogData && catalogData.totalPages > 1 && (
            <div className="px-4 py-2.5 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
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

      {/* آرشیو آخرین تحلیل‌های AI */}
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
        <h3 className="text-sm font-bold">
          آخرین تحلیل‌های هوش مصنوعی ذخیره‌شده ({formatNumber(recent.length, numeralStyle)})
        </h3>

        {recent.length === 0 ? (
          <div className="p-8 text-center text-slate-500">
            هنوز تحلیل هوش مصنوعی ثبت نشده است.
          </div>
        ) : (
          <div className="space-y-2.5">
            {recent.map((rec) => {
              const vm = aiVerdictMeta(rec.marketVerdict);
              return (
                <div
                  key={rec.id}
                  className="rounded-xl border border-slate-200 dark:border-slate-800 p-3.5 flex flex-wrap items-start justify-between gap-3"
                >
                  <div className="space-y-1 flex-1 min-w-[260px]">
                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        onClick={() => setDetailProductId(rec.productId)}
                        className="font-bold hover:text-teal-600 dark:hover:text-teal-400"
                      >
                        {rec.productName || `محصول #${rec.productId}`}
                      </button>
                      <StatusBadge label={vm.label} tone={vm.tone} />
                      <span className="text-[11px] text-slate-400 font-mono" dir="ltr">
                        {rec.provider}/{rec.modelName} • ${rec.estimatedCostUsd.toFixed(5)}
                      </span>
                    </div>
                    <p className="text-slate-600 dark:text-slate-300 leading-relaxed">
                      {rec.status === "failed" ? rec.errorMessage : rec.executiveSummary}
                    </p>
                  </div>

                  <div className="text-left space-y-1.5 shrink-0">
                    <div className="text-[11px] text-slate-400">
                      {formatDateTime(rec.createdAt, numeralStyle)}
                    </div>
                    <button
                      type="button"
                      onClick={() => setDetailProductId(rec.productId)}
                      className="px-3 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
                    >
                      جزئیات کامل
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {detailProductId !== null && (
        <ProductIntelligenceModal
          productId={detailProductId}
          initialTab="ai"
          onClose={() => setDetailProductId(null)}
          onUpdated={loadOverview}
        />
      )}
    </div>
  );
}
