import { useCallback, useEffect, useMemo, useState } from "react";
import {
  addManualProductKeyword,
  extractBatchKeywords,
  extractProductKeywords,
  getKeywordStats,
  getProductFilterOptions,
  getProductKeywords,
  listKeywords,
  setProductKeywordExcluded,
  type FilterOptions,
  type KeywordListQuery,
  type KeywordListResult,
  type KeywordOverviewStats,
  type ProductKeywordView,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { MarketDataImportPanel } from "./MarketDataImportPanel";
import { SnapshotHistoryPanel } from "./SnapshotHistoryPanel";
import { KeywordHistoryModal } from "./KeywordHistoryModal";
import { KeywordAnalyticsPanel } from "./KeywordAnalyticsPanel";
import {
  AdvancedFilterPanel,
  buildAdvancedFilterPayload,
  countActiveFilters,
  createInitialFilterState,
  type FilterFormState,
} from "../products/AdvancedFilterPanel";

interface KeywordsPageProps {
  onDatabaseChanged: () => void;
}

type KeywordsTab = "list" | "analytics" | "import" | "snapshots";

const KEYWORD_TYPE_LABELS: Record<string, string> = {
  primary: "نام اصلی محصول",
  alternative: "نام جایگزین",
  synonym: "مترادف",
  english: "نام انگلیسی",
  related: "مرتبط",
  long_tail: "Long-tail",
  commercial: "تجاری",
  purchase_intent: "قصد خرید",
  informational: "اطلاعاتی",
  common_typo: "غلط املایی رایج",
  brand: "برند",
  use_case: "کاربرد محصول",
};

const INTENT_LABELS: Record<string, { label: string; tone: BadgeTone }> = {
  transactional: { label: "قصد خرید", tone: "success" },
  commercial: { label: "تجاری", tone: "info" },
  informational: { label: "اطلاعاتی", tone: "neutral" },
  navigational: { label: "برندی", tone: "warning" },
  unknown: { label: "نامشخص", tone: "neutral" },
};

function dataStatusMeta(status: string): { label: string; tone: BadgeTone } {
  switch (status) {
    case "data_available":
      return { label: "Data Available", tone: "success" };
    case "no_data":
      return { label: "No Data", tone: "warning" };
    case "fetch_error":
      return { label: "Fetch Error", tone: "danger" };
    default:
      return { label: "در انتظار دریافت داده", tone: "neutral" };
  }
}

export function KeywordsPage({ onDatabaseChanged }: KeywordsPageProps) {
  const { numeralStyle, addToast } = useUI();

  const [activeTab, setActiveTab] = useState<KeywordsTab>("list");
  const [historyRefreshTick, setHistoryRefreshTick] = useState(0);

  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [keywordType, setKeywordType] = useState("all");
  const [intentType, setIntentType] = useState("all");
  const [language, setLanguage] = useState("all");
  const [dataStatus, setDataStatus] = useState("all");
  const [onlyBrand, setOnlyBrand] = useState(false);
  const [includeExcluded, setIncludeExcluded] = useState(false);
  const [sortBy, setSortBy] = useState("relevance");
  const [page, setPage] = useState(1);
  const [advFilters, setAdvFilters] = useState<FilterFormState>(() => createInitialFilterState("all"));
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [filterOptions, setFilterOptions] = useState<FilterOptions | null>(null);

  const [stats, setStats] = useState<KeywordOverviewStats | null>(null);
  const [data, setData] = useState<KeywordListResult | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isExtracting, setIsExtracting] = useState(false);
  const [batchLimit, setBatchLimit] = useState(500);

  const [compareProduct, setCompareProduct] = useState<{ id: number; name: string } | null>(null);
  const [compareItems, setCompareItems] = useState<ProductKeywordView[]>([]);
  const [loadingCompare, setLoadingCompare] = useState(false);
  const [manualTerm, setManualTerm] = useState("");
  const [manualType, setManualType] = useState("long_tail");
  const [manualIntent, setManualIntent] = useState("transactional");

  const [historyKeyword, setHistoryKeyword] = useState<{ id: number; term: string } | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebouncedSearch(searchInput.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  useEffect(() => {
    getProductFilterOptions()
      .then((opt) => setFilterOptions(opt))
      .catch(() => {});
  }, []);

  const activeFilterCount = useMemo(() => countActiveFilters(advFilters, "all"), [advFilters]);

  const activeQuery = useMemo<KeywordListQuery>(
    () => ({
      search: debouncedSearch,
      productId: null,
      keywordType,
      intentType,
      language,
      dataStatus,
      onlyBrand,
      includeExcluded,
      sortBy,
      sortDir: "desc",
      page,
      pageSize: 50,
      advancedFilter: buildAdvancedFilterPayload(advFilters),
    }),
    [
      debouncedSearch,
      keywordType,
      intentType,
      language,
      dataStatus,
      onlyBrand,
      includeExcluded,
      sortBy,
      page,
      advFilters,
    ]
  );

  const loadAll = useCallback(async () => {
    setIsLoading(true);
    try {
      const [st, list] = await Promise.all([getKeywordStats(), listKeywords(activeQuery)]);
      setStats(st);
      setData(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری کلمات کلیدی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [activeQuery, addToast]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const handleBatchExtract = async (onlyWithout: boolean) => {
    setIsExtracting(true);
    try {
      const res = await extractBatchKeywords(onlyWithout, batchLimit);
      addToast({
        title: "استخراج ۱۲گانه کلمات کلیدی انجام شد",
        description: `${formatNumber(res.processedProducts, numeralStyle)} محصول پردازش و ${formatNumber(res.totalKeywords, numeralStyle)} پیوند کلیدواژه در ${formatNumber(res.durationMs, numeralStyle)}ms ثبت شد.`,
        tone: "success",
      });
      setHistoryRefreshTick((t) => t + 1);
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در استخراج دسته‌ای کلمات کلیدی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsExtracting(false);
    }
  };

  const openProductComparison = async (productId: number, productName: string) => {
    setCompareProduct({ id: productId, name: productName });
    setLoadingCompare(true);
    try {
      const items = await getProductKeywords(productId, true);
      setCompareItems(items);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری کلمات کلیدی محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setLoadingCompare(false);
    }
  };

  const handleToggleExclude = async (item: ProductKeywordView) => {
    const nextExcluded = !item.isExcluded;
    try {
      await setProductKeywordExcluded(item.productId, item.keywordId, nextExcluded);
      addToast({
        title: nextExcluded
          ? `کلیدواژه «${item.term}» از محصول حذف شد (محصول حفظ گردید)`
          : `کلیدواژه «${item.term}» بازگردانی شد`,
        tone: nextExcluded ? "warning" : "success",
      });
      await loadAll();
      if (compareProduct && compareProduct.id === item.productId) {
        const refreshed = await getProductKeywords(item.productId, true);
        setCompareItems(refreshed);
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت کلیدواژه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleAddManual = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!compareProduct || !manualTerm.trim()) return;
    try {
      await addManualProductKeyword({
        productId: compareProduct.id,
        term: manualTerm.trim(),
        keywordType: manualType,
        intentType: manualIntent,
        isBrandKeyword: manualType === "brand",
        relevanceScore: 0.95,
      });
      setManualTerm("");
      addToast({ title: "کلمه کلیدی دستی اضافه شد", tone: "success" });
      const refreshed = await getProductKeywords(compareProduct.id, true);
      setCompareItems(refreshed);
      await loadAll();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ثبت کلمه کلیدی دستی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleReExtractSingle = async (productId: number) => {
    try {
      const res = await extractProductKeywords(productId);
      addToast({
        title: `${formatNumber(res.extractedCount, numeralStyle)} کلیدواژه برای محصول استخراج شد`,
        tone: "success",
      });
      const refreshed = await getProductKeywords(productId, true);
      setCompareItems(refreshed);
      await loadAll();
    } catch (err: unknown) {
      addToast({
        title: "خطا در استخراج مجدد محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleMarketDataImported = () => {
    setHistoryRefreshTick((t) => t + 1);
    loadAll();
    onDatabaseChanged();
  };

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2.5">
              <h2 className="text-base font-bold">موتور کلمات کلیدی، داده‌های رسمی گوگل و تاریخچه دوره‌ها</h2>
              <StatusBadge label="۱۲ دسته کلیدواژه + تحلیل Intent + Append-Only" tone="info" dot />
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              استخراج آفلاین ۱۲گانه، تحلیل پوشش داده و قصد خرید، ورود گزارش‌های رسمی و مقایسه دوره‌های زمانی
            </p>
          </div>

          {activeTab === "list" && (
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <select
                value={batchLimit}
                onChange={(e) => setBatchLimit(Number(e.target.value))}
                className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value={200}>دسته {formatNumber(200, numeralStyle)} محصول</option>
                <option value={500}>دسته {formatNumber(500, numeralStyle)} محصول</option>
                <option value={2000}>دسته {formatNumber(2000, numeralStyle)} محصول</option>
                <option value={12000}>کل بانک ({formatNumber(12000, numeralStyle)})</option>
              </select>

              <button
                type="button"
                disabled={isExtracting}
                onClick={() => handleBatchExtract(true)}
                className="px-4 py-2 rounded-xl font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-50"
              >
                {isExtracting ? "در حال استخراج..." : "استخراج کلمات کلیدی محصولات جدید"}
              </button>

              <button
                type="button"
                disabled={isLoading}
                onClick={loadAll}
                className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700"
              >
                <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
                بروزرسانی
              </button>
            </div>
          )}
        </div>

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
            جدول کلمات کلیدی ({formatNumber(stats?.activeProductLinks ?? 0, numeralStyle)})
          </button>
          <button
            type="button"
            onClick={() => setActiveTab("analytics")}
            className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
              activeTab === "analytics"
                ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            تحلیل کلمات کلیدی
          </button>
          <button
            type="button"
            onClick={() => setActiveTab("import")}
            className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
              activeTab === "import"
                ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            ورود داده‌های رسمی و گوگل
          </button>
          <button
            type="button"
            onClick={() => setActiveTab("snapshots")}
            className={`px-3.5 py-2 rounded-xl text-xs font-medium transition-colors ${
              activeTab === "snapshots"
                ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            تاریخچه اسنپ‌شات‌ها و مقایسه دوره‌ها
          </button>
        </div>
      </section>

      {activeTab === "analytics" ? (
        <KeywordAnalyticsPanel refreshTick={historyRefreshTick} />
      ) : activeTab === "import" ? (
        <MarketDataImportPanel onImported={handleMarketDataImported} />
      ) : activeTab === "snapshots" ? (
        <SnapshotHistoryPanel refreshTick={historyRefreshTick} />
      ) : (
        <>
          <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
              <div className="text-slate-500">کلیدواژه‌های یکتا</div>
              <div className="text-2xl font-bold text-teal-600 dark:text-teal-400">
                {formatNumber(stats?.totalUniqueKeywords ?? 0, numeralStyle)}
              </div>
              <div className="text-[11px] text-slate-400">
                کلیدواژه‌های برندی: {formatNumber(stats?.brandKeywordsCount ?? 0, numeralStyle)}
              </div>
            </div>

            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
              <div className="text-slate-500">پیوندهای فعال محصول-کلیدواژه</div>
              <div className="text-2xl font-bold">
                {formatNumber(stats?.activeProductLinks ?? 0, numeralStyle)}
              </div>
              <div className="text-[11px] text-slate-400">
                حذف‌شده توسط کاربر: {formatNumber(stats?.excludedLinks ?? 0, numeralStyle)}
              </div>
            </div>

            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
              <div className="text-slate-500">محصولات دارای کلیدواژه</div>
              <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400">
                {formatNumber(stats?.productsWithKeywords ?? 0, numeralStyle)}
              </div>
            </div>

            <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
              <div className="text-slate-500">محصولات بدون کلیدواژه</div>
              <div className="text-2xl font-bold text-amber-600 dark:text-amber-400">
                {formatNumber(stats?.productsWithoutKeywords ?? 0, numeralStyle)}
              </div>
            </div>
          </section>

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5">
              <input
                type="text"
                value={searchInput}
                onChange={(e) => setSearchInput(e.target.value)}
                placeholder="جستجو در کلمه کلیدی یا نام محصول..."
                className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              />

              <select
                value={keywordType}
                onChange={(e) => {
                  setKeywordType(e.target.value);
                  setPage(1);
                }}
                className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="all">همه ۱۲ نوع کلیدواژه</option>
                {Object.entries(KEYWORD_TYPE_LABELS).map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>

              <select
                value={intentType}
                onChange={(e) => {
                  setIntentType(e.target.value);
                  setPage(1);
                }}
                className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="all">همه قصدهای جستجو</option>
                <option value="transactional">قصد خرید (Transactional)</option>
                <option value="commercial">تجاری (Commercial)</option>
                <option value="informational">اطلاعاتی (Informational)</option>
                <option value="navigational">برندی (Navigational)</option>
              </select>

              <select
                value={language}
                onChange={(e) => {
                  setLanguage(e.target.value);
                  setPage(1);
                }}
                className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="all">همه زبان‌ها</option>
                <option value="fa">فارسی (FA)</option>
                <option value="en">انگلیسی (EN)</option>
              </select>

              <select
                value={dataStatus}
                onChange={(e) => {
                  setDataStatus(e.target.value);
                  setPage(1);
                }}
                className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="all">همه وضعیت‌های داده</option>
                <option value="data_available">Data Available</option>
                <option value="no_data">No Data</option>
                <option value="fetch_error">Fetch Error</option>
                <option value="not_fetched">در انتظار دریافت داده</option>
              </select>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
              <div className="flex flex-wrap items-center gap-4">
                <label className="inline-flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={onlyBrand}
                    onChange={(e) => {
                      setOnlyBrand(e.target.checked);
                      setPage(1);
                    }}
                    className="rounded border-slate-300 text-teal-600"
                  />
                  <span>فقط کلیدواژه‌های برندی</span>
                </label>

                <label className="inline-flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={includeExcluded}
                    onChange={(e) => {
                      setIncludeExcluded(e.target.checked);
                      setPage(1);
                    }}
                    className="rounded border-slate-300 text-teal-600"
                  />
                  <span>نمایش کلیدواژه‌های حذف‌شده (Excluded)</span>
                </label>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setFiltersOpen((v) => !v)}
                  className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border font-medium ${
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
                  value={sortBy}
                  onChange={(e) => {
                    setSortBy(e.target.value);
                    setPage(1);
                  }}
                  className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="relevance">مرتب‌سازی: امتیاز مرتبط بودن</option>
                  <option value="volume">مرتب‌سازی: حجم جستجو</option>
                  <option value="competition">مرتب‌سازی: شاخص رقابت</option>
                  <option value="id">مرتب‌سازی: جدیدترین</option>
                </select>
              </div>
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
            />
          </section>

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-4 py-3 font-semibold">عبارت کلیدواژه</th>
                    <th className="px-3 py-3 font-semibold">محصول مرتبط</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">نوع / قصد</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">مرتبط بودن</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">حجم جستجو</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">رقابت</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">وضعیت / منبع</th>
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {!data || data.items.length === 0 ? (
                    <tr>
                      <td colSpan={8} className="px-6 py-12 text-center text-slate-500">
                        {isLoading
                          ? "در حال بارگذاری کلمات کلیدی..."
                          : "کلمه کلیدی با این فیلتر یافت نشد."}
                      </td>
                    </tr>
                  ) : (
                    data.items.map((item) => {
                      const intentMeta = INTENT_LABELS[item.intentType] ?? INTENT_LABELS.unknown;
                      const dsMeta = dataStatusMeta(item.dataStatus);
                      return (
                        <tr
                          key={item.linkId}
                          className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                            item.isExcluded ? "opacity-55" : ""
                          }`}
                        >
                          <td className="px-4 py-3 font-medium">
                            <div className="flex items-center gap-2">
                              <span dir={item.language === "en" ? "ltr" : "rtl"}>{item.term}</span>
                              <span className="text-[10px] font-mono px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-500">
                                {item.language.toUpperCase()}
                              </span>
                            </div>
                          </td>
                          <td className="px-3 py-3 max-w-[190px]">
                            <button
                              type="button"
                              onClick={() => openProductComparison(item.productId, item.productName)}
                              className="text-right text-teal-600 dark:text-teal-400 hover:underline truncate block max-w-full"
                              title="مقایسه تمام کلمات کلیدی این محصول"
                            >
                              {item.productName}
                            </button>
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            <div className="flex items-center gap-1.5">
                              <span className="text-[11px]">
                                {KEYWORD_TYPE_LABELS[item.keywordType] ?? item.keywordType}
                              </span>
                              <StatusBadge label={intentMeta.label} tone={intentMeta.tone} />
                            </div>
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap font-semibold">
                            {formatNumber(Math.round(item.relevanceScore * 100), numeralStyle)}٪
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            {formatNumber(item.avgMonthlySearches, numeralStyle)}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap text-slate-500">
                            {item.competition || "—"}
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            <div className="flex flex-col gap-0.5 items-start">
                              <StatusBadge label={dsMeta.label} tone={dsMeta.tone} />
                              {item.providerName && (
                                <span className="text-[10px] font-mono text-slate-400" dir="ltr">
                                  {item.providerName} ({item.geoScope})
                                </span>
                              )}
                            </div>
                          </td>
                          <td className="px-3 py-3 whitespace-nowrap">
                            <div className="flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => setHistoryKeyword({ id: item.keywordId, term: item.term })}
                                className="px-2 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 text-[11px]"
                              >
                                تاریخچه
                              </button>
                              <button
                                type="button"
                                onClick={() => openProductComparison(item.productId, item.productName)}
                                className="px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 text-[11px]"
                              >
                                مقایسه
                              </button>
                              <button
                                type="button"
                                onClick={() => handleToggleExclude(item)}
                                className={`px-2 py-1 rounded-lg border text-[11px] ${
                                  item.isExcluded
                                    ? "border-emerald-500/40 text-emerald-600 dark:text-emerald-400"
                                    : "border-rose-500/30 text-rose-600 dark:text-rose-400"
                                }`}
                              >
                                {item.isExcluded ? "بازگردانی" : "حذف"}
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

            {data && data.total > 0 && (
              <div className="px-4 py-3 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex items-center justify-between text-xs">
                <span>
                  صفحه {formatNumber(data.page, numeralStyle)} از {formatNumber(data.totalPages, numeralStyle)} (مجموع {formatNumber(data.total, numeralStyle)} پیوند)
                </span>
                <div className="flex gap-1.5">
                  <button
                    type="button"
                    disabled={data.page <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    className="px-3 py-1 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    قبلی
                  </button>
                  <button
                    type="button"
                    disabled={data.page >= data.totalPages}
                    onClick={() => setPage((p) => p + 1)}
                    className="px-3 py-1 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    بعدی
                  </button>
                </div>
              </div>
            )}
          </section>
        </>
      )}

      {compareProduct && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-4xl max-h-[88vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
              <div>
                <h3 className="text-sm font-bold">
                  مقایسه و مدیریت کلمات کلیدی محصول #{formatNumber(compareProduct.id, numeralStyle)}
                </h3>
                <div className="text-xs text-slate-500 mt-0.5">{compareProduct.name}</div>
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => handleReExtractSingle(compareProduct.id)}
                  className="px-3 py-1.5 rounded-lg border border-teal-500/40 text-teal-600 dark:text-teal-400 text-xs"
                >
                  استخراج مجدد ۱۲گانه
                </button>
                <button
                  type="button"
                  onClick={() => setCompareProduct(null)}
                  className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
                >
                  <Icon name="close" className="w-4 h-4" />
                </button>
              </div>
            </div>

            <form
              onSubmit={handleAddManual}
              className="px-5 py-3 bg-slate-50 dark:bg-slate-950/60 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center gap-2 text-xs"
            >
              <input
                type="text"
                value={manualTerm}
                onChange={(e) => setManualTerm(e.target.value)}
                placeholder="افزودن کلمه کلیدی جدید به این محصول..."
                className="flex-1 min-w-[200px] px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
              />
              <select
                value={manualType}
                onChange={(e) => setManualType(e.target.value)}
                className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
              >
                {Object.entries(KEYWORD_TYPE_LABELS).map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>
              <select
                value={manualIntent}
                onChange={(e) => setManualIntent(e.target.value)}
                className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
              >
                <option value="transactional">قصد خرید</option>
                <option value="commercial">تجاری</option>
                <option value="informational">اطلاعاتی</option>
                <option value="navigational">برندی</option>
              </select>
              <button
                type="submit"
                disabled={!manualTerm.trim()}
                className="px-3.5 py-1.5 rounded-lg bg-teal-600 text-white font-medium disabled:opacity-40"
              >
                افزودن دستی
              </button>
            </form>

            <div className="flex-1 overflow-y-auto">
              {loadingCompare ? (
                <div className="p-10 text-center text-xs text-slate-500">در حال بارگذاری...</div>
              ) : (
                <table className="w-full text-xs text-right border-collapse">
                  <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800 sticky top-0">
                    <tr>
                      <th className="px-4 py-2.5">عبارت</th>
                      <th className="px-3 py-2.5">نوع</th>
                      <th className="px-3 py-2.5">مرتبط بودن</th>
                      <th className="px-3 py-2.5">حجم جستجو</th>
                      <th className="px-3 py-2.5">سهم نسبی</th>
                      <th className="px-3 py-2.5">منبع / وضعیت</th>
                      <th className="px-3 py-2.5">عملیات</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                    {compareItems.map((it) => {
                      const ds = dataStatusMeta(it.dataStatus);
                      return (
                        <tr key={it.linkId} className={it.isExcluded ? "opacity-50 line-through" : ""}>
                          <td className="px-4 py-2.5 font-medium" dir={it.language === "en" ? "ltr" : "rtl"}>
                            {it.term}
                          </td>
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            {KEYWORD_TYPE_LABELS[it.keywordType] ?? it.keywordType}
                          </td>
                          <td className="px-3 py-2.5 font-semibold">
                            {formatNumber(Math.round(it.relevanceScore * 100), numeralStyle)}٪
                          </td>
                          <td className="px-3 py-2.5">
                            {formatNumber(it.avgMonthlySearches, numeralStyle)}
                          </td>
                          <td className="px-3 py-2.5">
                            {it.demandSharePct !== null
                              ? `${formatNumber(it.demandSharePct, numeralStyle)}٪`
                              : "—"}
                          </td>
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            <StatusBadge label={ds.label} tone={ds.tone} />
                          </td>
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            <div className="flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => setHistoryKeyword({ id: it.keywordId, term: it.term })}
                                className="px-2 py-1 rounded-lg border border-teal-500/40 text-teal-600 dark:text-teal-400 text-[11px]"
                              >
                                تاریخچه
                              </button>
                              <button
                                type="button"
                                onClick={() => handleToggleExclude(it)}
                                className={`px-2 py-1 rounded-lg border text-[11px] ${
                                  it.isExcluded
                                    ? "border-emerald-500/40 text-emerald-600 dark:text-emerald-400"
                                    : "border-rose-500/30 text-rose-600 dark:text-rose-400"
                                }`}
                              >
                                {it.isExcluded ? "بازگردانی" : "حذف"}
                              </button>
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </div>
      )}

      <KeywordHistoryModal
        keyword={historyKeyword}
        onClose={() => setHistoryKeyword(null)}
      />
    </div>
  );
}