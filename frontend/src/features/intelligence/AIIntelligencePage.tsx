import { useCallback, useEffect, useState } from "react";
import {
  listProducts,
  type ProductListItem,
  type ProductListQuery,
} from "../../lib/bridge";
import { getTopProducts } from "../../lib/intelligenceBridge";
import {
  analyzeProductsBatchWithAI,
  estimateAICost,
  getAIUsageSummary,
  listRecentAIAnalyses,
  type AIAnalysisRecord,
  type AIBatchAnalysisResult,
  type AICostEstimate,
  type AIUsageSummary,
} from "../../lib/aiBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { aiVerdictMeta } from "../products/ProductAITab";
import { ProductIntelligenceModal } from "../products/ProductIntelligenceModal";

interface SelectedChip {
  id: number;
  name: string;
}

function buildSearchQuery(search: string): ProductListQuery {
  return {
    search,
    brand: "",
    categoryId: null,
    uncategorizedOnly: false,
    processingStatus: "all",
    stockStatus: "all",
    priceFilter: "all",
    trendDirection: "all",
    competition: "all",
    minDemandScore: null,
    maxDemandScore: null,
    minBusinessScore: null,
    maxBusinessScore: null,
    minConfidence: null,
    maxConfidence: null,
    minSearchVolume: null,
    maxSearchVolume: null,
    minQoqGrowth: null,
    maxQoqGrowth: null,
    minYoyGrowth: null,
    maxYoyGrowth: null,
    onlyIncompleteData: false,
    onlyWithErrors: false,
    sortBy: "business_opportunity",
    sortDir: "desc",
    page: 1,
    pageSize: 15,
  };
}

export function AIIntelligencePage() {
  const { numeralStyle, addToast } = useUI();

  const [usage, setUsage] = useState<AIUsageSummary | null>(null);
  const [recent, setRecent] = useState<AIAnalysisRecord[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  const [searchInput, setSearchInput] = useState("");
  const [searchResults, setSearchResults] = useState<ProductListItem[]>([]);
  const [selected, setSelected] = useState<SelectedChip[]>([]);
  const [skipIfAnalyzed, setSkipIfAnalyzed] = useState(true);

  const [estimate, setEstimate] = useState<AICostEstimate | null>(null);
  const [isEstimating, setIsEstimating] = useState(false);
  const [isRunningBatch, setIsRunningBatch] = useState(false);
  const [lastBatch, setLastBatch] = useState<AIBatchAnalysisResult | null>(null);

  const [detailProductId, setDetailProductId] = useState<number | null>(null);

  const loadOverview = useCallback(async () => {
    setIsLoading(true);
    try {
      const [u, list] = await Promise.all([
        getAIUsageSummary(),
        listRecentAIAnalyses(50),
      ]);
      setUsage(u);
      setRecent(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری وضعیت AI Product Intelligence",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadOverview();
  }, [loadOverview]);

  useEffect(() => {
    const t = window.setTimeout(async () => {
      try {
        const res = await listProducts(buildSearchQuery(searchInput.trim()));
        setSearchResults(res.items);
      } catch {
        setSearchResults([]);
      }
    }, 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const addProduct = (chip: SelectedChip) => {
    if (selected.some((s) => s.id === chip.id)) return;
    if (selected.length >= 25) {
      addToast({ title: "حداکثر ۲۵ محصول در هر دسته قابل تحلیل هم‌زمان است", tone: "warning" });
      return;
    }
    setSelected((prev) => [...prev, chip]);
    setEstimate(null);
  };

  const removeProduct = (id: number) => {
    setSelected((prev) => prev.filter((s) => s.id !== id));
    setEstimate(null);
  };

  const loadTopProducts = async (count: number) => {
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
        addToast({
          title: "محصول امتیازدهی‌شده‌ای برای بارگذاری یافت نشد",
          tone: "warning",
        });
        return;
      }
      setSelected(top.items.map((it) => ({ id: it.productId, name: it.productName })));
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
    if (selected.length === 0) {
      addToast({ title: "حداقل یک محصول انتخاب کنید", tone: "warning" });
      return;
    }
    setIsEstimating(true);
    try {
      const est = await estimateAICost(selected.map((s) => s.id));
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

  const handleRunBatch = async () => {
    if (selected.length === 0) return;
    setIsRunningBatch(true);
    setLastBatch(null);
    try {
      const res = await analyzeProductsBatchWithAI({
        productIds: selected.map((s) => s.id),
        skipIfAnalyzed,
        maxProductsLimit: 25,
      });
      setLastBatch(res);
      setEstimate(null);
      addToast({
        title: `تحلیل گروهی AI انجام شد (${formatNumber(res.completedCount, numeralStyle)} موفق)`,
        description: res.stoppedByBudget
          ? res.stopReason
          : `ردشده: ${formatNumber(res.skippedCount, numeralStyle)} • ناموفق: ${formatNumber(res.failedCount, numeralStyle)} • هزینه: $${res.totalCostUsd.toFixed(5)}`,
        tone: res.failedCount > 0 || res.stoppedByBudget ? "warning" : "success",
      });
      await loadOverview();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای تحلیل گروهی AI",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRunningBatch(false);
    }
  };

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
            تحلیل مدیریتی صرفاً بر پایه داده‌های واقعی ثبت‌شده، با پیش‌نمایش دقیق هزینه، قفل ضدداده‌سازی و کنترل سخت‌گیرانه بودجه ماهانه
          </p>
        </div>

        <button
          type="button"
          disabled={isLoading}
          onClick={loadOverview}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs border border-slate-200 dark:border-slate-700"
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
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
            <div className="text-slate-500">باقی‌مانده بودجه ماه</div>
            <div className="text-xl font-bold font-mono text-emerald-600 dark:text-emerald-400" dir="ltr">
              ${usage.remainingBudgetUsd.toFixed(4)}
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
            <div className="text-slate-500">توکن مصرفی ماه جاری</div>
            <div className="text-xl font-bold">
              {formatNumber(usage.monthTotalTokens, numeralStyle)}
            </div>
            <div className="text-[11px] text-slate-400">
              {formatNumber(usage.monthCallsCount, numeralStyle)} تماس ({formatNumber(usage.monthFailedCalls, numeralStyle)} خطا)
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
            <div className="text-slate-500">کل تحلیل‌های موفق ثبت‌شده</div>
            <div className="text-xl font-bold text-teal-600 dark:text-teal-400">
              {formatNumber(usage.allTimeAnalyses, numeralStyle)}
            </div>
            <div className="text-[11px] text-slate-400">
              کلید API: {usage.apiKeyConfigured ? "ثبت‌شده در مخزن امن" : "ثبت‌نشده"}
            </div>
          </div>
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-bold">اجرای تحلیل هوشمند تکی یا گروهی (حداکثر ۲۵ محصول در هر اجرا)</h3>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => loadTopProducts(5)}
              className="px-3 py-1.5 rounded-lg border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300"
            >
              انتخاب ۵ محصول برتر
            </button>
            <button
              type="button"
              onClick={() => loadTopProducts(10)}
              className="px-3 py-1.5 rounded-lg border border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-300"
            >
              انتخاب ۱۰ محصول برتر
            </button>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
          <div className="lg:col-span-6 space-y-2">
            <input
              type="text"
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder="جستجوی محصول برای افزودن به صف تحلیل AI..."
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <div className="max-h-48 overflow-y-auto rounded-xl border border-slate-200 dark:border-slate-800 divide-y divide-slate-200 dark:divide-slate-800">
              {searchResults.map((p) => {
                const added = selected.some((s) => s.id === p.id);
                return (
                  <div
                    key={p.id}
                    className="px-3 py-2 flex items-center justify-between gap-2 hover:bg-slate-50 dark:hover:bg-slate-800/40"
                  >
                    <div className="min-w-0">
                      <div className="font-medium truncate">{p.name}</div>
                      <div className="text-[10px] text-slate-400">
                        #{formatNumber(p.id, numeralStyle)} • فرصت تجاری:{" "}
                        {p.businessOpportunityScore !== null
                          ? formatNumber(p.businessOpportunityScore, numeralStyle)
                          : "—"}
                      </div>
                    </div>
                    <button
                      type="button"
                      disabled={added || selected.length >= 25}
                      onClick={() => addProduct({ id: p.id, name: p.name })}
                      className="px-2.5 py-1 rounded-lg bg-teal-600 text-white text-[11px] shrink-0 disabled:opacity-35"
                    >
                      {added ? "انتخاب‌شده" : "+ افزودن"}
                    </button>
                  </div>
                );
              })}
            </div>
          </div>

          <div className="lg:col-span-6 flex flex-col justify-between gap-3">
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-semibold">
                  محصولات انتخاب‌شده ({formatNumber(selected.length, numeralStyle)} از ۲۵)
                </span>
                {selected.length > 0 && (
                  <button
                    type="button"
                    onClick={() => {
                      setSelected([]);
                      setEstimate(null);
                    }}
                    className="text-rose-600 dark:text-rose-400 hover:underline text-[11px]"
                  >
                    پاک کردن همه
                  </button>
                )}
              </div>

              {selected.length === 0 ? (
                <div className="p-6 rounded-xl border border-dashed border-slate-300 dark:border-slate-700 text-center text-slate-500">
                  محصولات مورد نظر را از فهرست راست اضافه کنید یا یکی از گزینه‌های بارگذاری سریع محصولات برتر را بزنید.
                </div>
              ) : (
                <div className="flex flex-wrap gap-1.5 max-h-32 overflow-y-auto">
                  {selected.map((s) => (
                    <span
                      key={s.id}
                      className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                    >
                      <span className="max-w-[170px] truncate">{s.name}</span>
                      <button
                        type="button"
                        onClick={() => removeProduct(s.id)}
                        className="text-slate-400 hover:text-rose-500"
                      >
                        <Icon name="close" className="w-3 h-3" />
                      </button>
                    </span>
                  ))}
                </div>
              )}
            </div>

            <div className="space-y-2">
              <label className="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={skipIfAnalyzed}
                  onChange={(e) => setSkipIfAnalyzed(e.target.checked)}
                  className="rounded border-slate-300 text-teal-600"
                />
                <span>رد کردن محصولاتی که قبلاً تحلیل موفق AI داشته‌اند (صرفه‌جویی در هزینه)</span>
              </label>

              <button
                type="button"
                disabled={isEstimating || selected.length === 0}
                onClick={handleEstimate}
                className="w-full py-2 px-4 rounded-xl border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 font-semibold disabled:opacity-40"
              >
                {isEstimating
                  ? "در حال محاسبه توکن و هزینه..."
                  : `۱. پیش‌نمایش هزینه برای ${formatNumber(selected.length, numeralStyle)} محصول`}
              </button>
            </div>
          </div>
        </div>

        {estimate && (
          <div className="rounded-xl border border-sky-500/40 bg-sky-500/5 p-4 space-y-3">
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
              <div>
                <div className="text-slate-500">تعداد محصولات</div>
                <div className="font-bold text-sm">{formatNumber(estimate.targetProducts, numeralStyle)}</div>
              </div>
              <div>
                <div className="text-slate-500">تخمین کل توکن</div>
                <div className="font-bold text-sm">
                  {formatNumber(estimate.estimatedTotalTokens, numeralStyle)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">هزینه برآوردی</div>
                <div className="font-bold text-sm font-mono text-sky-700 dark:text-sky-300" dir="ltr">
                  ${estimate.estimatedCostUsd.toFixed(5)}
                </div>
              </div>
              <div>
                <div className="text-slate-500">سقف هر اجرا / باقی‌مانده ماه</div>
                <div className="font-bold text-sm font-mono" dir="ltr">
                  ${estimate.maxRunCostUsd.toFixed(2)} / ${estimate.remainingBudgetUsd.toFixed(4)}
                </div>
              </div>
            </div>

            {estimate.blockingReason ? (
              <div className="p-3 rounded-lg bg-rose-500/10 border border-rose-500/30 text-rose-700 dark:text-rose-300">
                {estimate.blockingReason}
              </div>
            ) : (
              <div className="flex justify-end">
                <button
                  type="button"
                  disabled={isRunningBatch}
                  onClick={handleRunBatch}
                  className="px-5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
                >
                  {isRunningBatch
                    ? "در حال اجرای تحلیل هوشمند گروهی..."
                    : "۲. تأیید هزینه و شروع تحلیل هوشمند"}
                </button>
              </div>
            )}
          </div>
        )}

        {lastBatch && (
          <div className="p-3.5 rounded-xl border border-emerald-500/30 bg-emerald-500/5 flex flex-wrap items-center justify-between gap-2">
            <span>
              نتیجه آخرین دسته: <strong>{formatNumber(lastBatch.completedCount, numeralStyle)}</strong> موفق •{" "}
              <strong>{formatNumber(lastBatch.skippedCount, numeralStyle)}</strong> ردشده •{" "}
              <strong>{formatNumber(lastBatch.failedCount, numeralStyle)}</strong> ناموفق
              {lastBatch.stopReason ? ` (${lastBatch.stopReason})` : ""}
            </span>
            <span className="font-mono" dir="ltr">
              {lastBatch.totalTokens} tokens • ${lastBatch.totalCostUsd.toFixed(5)}
            </span>
          </div>
        )}
      </section>

      <section className="space-y-3 text-xs">
        <h3 className="text-sm font-bold px-1">
          آخرین تحلیل‌های هوشمند ثبت‌شده ({formatNumber(recent.length, numeralStyle)})
        </h3>

        {recent.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-10 text-center text-slate-500">
            هنوز تحلیل هوش مصنوعی در دیتابیس ثبت نشده است. ابتدا در صفحه «تنظیمات» کلید API و تنظیمات AI را فعال کنید.
          </div>
        ) : (
          recent.map((rec) => {
            const meta = aiVerdictMeta(rec.marketVerdict);
            return (
              <div
                key={rec.id}
                className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-2.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-bold text-sm">{rec.productName || `محصول #${rec.productId}`}</span>
                    <StatusBadge
                      label={rec.status === "failed" ? "ناموفق" : meta.label}
                      tone={rec.status === "failed" ? "danger" : meta.tone}
                      dot
                    />
                    <span className="font-mono text-[11px] text-slate-400" dir="ltr">
                      {rec.provider}/{rec.modelName}
                    </span>
                  </div>

                  <div className="flex items-center gap-2">
                    <span className="text-[11px] text-slate-500">
                      {formatDateTime(rec.createdAt, numeralStyle)} •{" "}
                      <span className="font-mono" dir="ltr">${rec.estimatedCostUsd.toFixed(5)}</span>
                    </span>
                    <button
                      type="button"
                      onClick={() => setDetailProductId(rec.productId)}
                      className="px-2.5 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 text-[11px]"
                    >
                      پرونده و جزئیات AI
                    </button>
                  </div>
                </div>

                {rec.status === "failed" ? (
                  <div className="text-rose-600 dark:text-rose-400">{rec.errorMessage}</div>
                ) : (
                  <p className="text-slate-600 dark:text-slate-300 leading-5">
                    {rec.executiveSummary}
                  </p>
                )}
              </div>
            );
          })
        )}
      </section>

      <ProductIntelligenceModal
        productId={detailProductId}
        initialTab="ai"
        onClose={() => setDetailProductId(null)}
        onUpdated={loadOverview}
      />
    </div>
  );
}