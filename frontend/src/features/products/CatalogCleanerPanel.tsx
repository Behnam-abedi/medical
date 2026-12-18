import { useCallback, useEffect, useState } from "react";
import {
  cancelAPIRelevanceScan,
  deleteIrrelevantProducts,
  getAPIRelevanceScanProgress,
  getCatalogCleanerState,
  getManualRelevanceBatch,
  importManualRelevanceResponse,
  keepIrrelevantProducts,
  rebuildCleanerBatches,
  runAPIRelevanceScan,
  saveManualPromptFile,
  selectPromptSavePath,
  type APIRelevanceScanProgress,
  type ManualRelevanceBatchResult,
  type RelevanceReviewStats,
  type RelevanceScanResult,
} from "../../lib/catalogCleanerBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface CatalogCleanerPanelProps {
  onChanged: () => void;
}

type CleanerMode = "manual" | "api";

export function CatalogCleanerPanel({ onChanged }: CatalogCleanerPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [mode, setMode] = useState<CleanerMode>("manual");

  // وضعیت حالت دستی ۵۰۰تایی
  const [manualBatchNum, setManualBatchNum] = useState(1);
  const [manualBatchSize, setManualBatchSize] = useState(500);
  const [includeReviewedManual, setIncludeReviewedManual] = useState(false);
  const [manualBatch, setManualBatch] = useState<ManualRelevanceBatchResult | null>(null);
  const [isLoadingBatch, setIsLoadingBatch] = useState(false);
  const [manualResponseText, setManualResponseText] = useState("");
  const [isParsingManual, setIsParsingManual] = useState(false);

  // وضعیت حالت API مستقیم (پیش‌فرض: ادامه خودکار از اولین محصول بررسی‌نشده)
  const [apiBatchNum, setApiBatchNum] = useState(1);
  const [apiBatchSize, setApiBatchSize] = useState(500); // 0 یعنی کل محصولات بررسی‌نشده باقی‌مانده
  const [apiChunkSize, setApiChunkSize] = useState(50);
  const [apiAutoDelete, setApiAutoDelete] = useState(false);
  const [includeReviewedAPI, setIncludeReviewedAPI] = useState(false);
  const [isRunningAPI, setIsRunningAPI] = useState(false);
  const [apiProgress, setApiProgress] = useState<APIRelevanceScanProgress | null>(null);

  // نتایج مشترک و آمار بررسی‌ها
  const [reviewStats, setReviewStats] = useState<RelevanceReviewStats | null>(null);
  const [scanResult, setScanResult] = useState<RelevanceScanResult | null>(null);
  const [selectedDeleteIds, setSelectedDeleteIds] = useState<number[]>([]);
  const [isDeleting, setIsDeleting] = useState(false);
  const [isKeeping, setIsKeeping] = useState(false);
  const [isRebuildingBatches, setIsRebuildingBatches] = useState(false);
  const [busyRowId, setBusyRowId] = useState<number | null>(null);

  const loadCleanerState = useCallback(async (restoreFlaggedIfEmpty = false) => {
    try {
      const state = await getCatalogCleanerState();
      setReviewStats(state.stats);
      if (restoreFlaggedIfEmpty && state.flaggedCandidates.length > 0) {
        setScanResult({
          mode: "manual",
          scannedCount: state.stats.totalReviewed,
          irrelevantCount: state.flaggedCandidates.length,
          autoDeletedCount: 0,
          markedReviewedCount: 0,
          allPageReviewed: false,
          unknownIdsCount: 0,
          chunksProcessed: 0,
          totalTokens: 0,
          totalCostUsd: 0,
          durationMs: 0,
          warnings: [],
          stats: state.stats,
          candidates: state.flaggedCandidates,
        });
        setSelectedDeleteIds(state.flaggedCandidates.map((c) => c.productId));
      }
    } catch {
      // خطای اولیه وضعیت باعث توقف صفحه نمی‌شود
    }
  }, []);

  const loadManualBatch = useCallback(
    async (batchNum: number, batchSize: number, includeReviewed = false) => {
      setIsLoadingBatch(true);
      try {
        const res = await getManualRelevanceBatch({
          batchNumber: batchNum,
          batchSize,
          includeReviewed,
        });
        setManualBatch(res);
        setManualBatchNum(res.batchNumber);
        if (res.stats) {
          setReviewStats(res.stats);
        }
      } catch (err: unknown) {
        addToast({
          title: "خطا در آماده‌سازی بسته محصولات",
          description: err instanceof Error ? err.message : "خطای نامشخص",
          tone: "error",
        });
      } finally {
        setIsLoadingBatch(false);
      }
    },
    [addToast]
  );

  useEffect(() => {
    void loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual);
  }, [loadManualBatch, manualBatchNum, manualBatchSize, includeReviewedManual]);

  useEffect(() => {
    void loadCleanerState(true);
  }, [loadCleanerState]);

  const handleRebuildBatches = async () => {
    if (isRebuildingBatches) return;
    setIsRebuildingBatches(true);
    try {
      const res = await rebuildCleanerBatches(manualBatchSize);
      setManualBatch(res);
      setManualBatchNum(res.batchNumber);
      if (res.stats) {
        setReviewStats(res.stats);
      }
      addToast({
        title: "صفحه‌بندی صفحات با محصولات باقی‌مانده بازسازی شد",
        description: `${formatNumber(res.totalBatches, numeralStyle)} صفحه جدید (بدون حذف وضعیت بررسی محصولات) ایجاد شد.`,
        tone: "info",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در صفحه‌بندی مجدد",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRebuildingBatches(false);
    }
  };

  const handleCopyPrompt = async () => {
    if (!manualBatch?.promptText) return;
    try {
      await navigator.clipboard.writeText(manualBatch.promptText);
      addToast({
        title: `پرامپت و لیست بسته ${formatNumber(manualBatch.batchNumber, numeralStyle)} کپی شد`,
        description: `${formatNumber(manualBatch.itemsInBatch, numeralStyle)} محصول آماده ارسال به ChatGPT، Gemini یا Claude است.`,
        tone: "success",
      });
    } catch {
      addToast({
        title: "کپی مستقیم ناموفق بود",
        description: "می‌توانید از دکمه «ذخیره در فایل متنی (.txt)» استفاده کنید.",
        tone: "warning",
      });
    }
  };

  const handleSavePromptFile = async () => {
    if (!manualBatch?.promptText) return;
    try {
      const path = await selectPromptSavePath(
        "medmarket_relevance_filter",
        manualBatch.batchNumber
      );
      if (!path) return;
      const saved = await saveManualPromptFile(
        manualBatch.promptText,
        path,
        "medmarket_relevance_filter",
        manualBatch.batchNumber
      );
      addToast({
        title: "فایل پرامپت بسته محصولات ذخیره شد",
        description: saved,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره فایل پرامپت",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handlePreviewManualResponse = async () => {
    if (!manualResponseText.trim()) {
      addToast({
        title: "ابتدا خروجی JSON هوش مصنوعی را در کادر وارد کنید",
        tone: "warning",
      });
      return;
    }
    setIsParsingManual(true);
    try {
      const reviewedIds =
        manualBatch && !manualBatch.allPageReviewed
          ? manualBatch.promptProductIds
          : manualBatch?.promptProductIds ?? [];
      const res = await importManualRelevanceResponse({
        rawAiResponse: manualResponseText,
        reviewedProductIds: reviewedIds,
      });
      setScanResult(res);
      setSelectedDeleteIds(res.candidates.map((c) => c.productId));
      if (res.stats) {
        setReviewStats(res.stats);
      }
      addToast({
        title:
          res.irrelevantCount > 0
            ? `${formatNumber(res.irrelevantCount, numeralStyle)} محصول نامرتبط شناسایی شد`
            : "هیچ محصول نامرتبطی در پاسخ هوش مصنوعی وجود نداشت",
        description: `وضعیت بررسی ${formatNumber(res.markedReviewedCount, numeralStyle)} محصول در دیتابیس ثبت شد.`,
        tone: res.irrelevantCount > 0 ? "warning" : "success",
      });
      await loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن پاسخ هوش مصنوعی",
        description: err instanceof Error ? err.message : "فرمت JSON معتبر نیست.",
        tone: "error",
      });
    } finally {
      setIsParsingManual(false);
    }
  };

  useEffect(() => {
    if (!isRunningAPI) {
      setApiProgress(null);
      return;
    }
    let active = true;
    const timer = window.setInterval(async () => {
      try {
        const prog = await getAPIRelevanceScanProgress();
        if (active && prog.running) {
          setApiProgress(prog);
        }
      } catch {
        // بی‌سروصدا
      }
    }, 900);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [isRunningAPI]);

  const handleStopAPIScan = async () => {
    try {
      await cancelAPIRelevanceScan();
      addToast({
        title: "درخواست توقف امن ثبت شد",
        description: "تمام تکه‌های بررسی‌شده تا این لحظه در دیتابیس ذخیره شده و محفوظ می‌مانند.",
        tone: "info",
      });
    } catch {
      // بی‌سروصدا
    }
  };

  const handleRunAPIScan = async () => {
    setIsRunningAPI(true);
    try {
      const scanAll = !includeReviewedAPI && apiBatchSize === 0;
      const effectiveSize =
        includeReviewedAPI && (apiBatchSize <= 0 || apiBatchSize > 1000)
          ? 500
          : apiBatchSize;
      const res = await runAPIRelevanceScan({
        batchNumber: apiBatchNum,
        batchSize: scanAll ? 0 : effectiveSize,
        scanAllUnreviewed: scanAll,
        chunkSize: apiChunkSize,
        autoDelete: apiAutoDelete,
        includeReviewed: includeReviewedAPI,
      });
      setScanResult(res);
      setSelectedDeleteIds(
        res.autoDeletedCount > 0 ? [] : res.candidates.map((c) => c.productId)
      );
      if (res.stats) {
        setReviewStats(res.stats);
      }
      if (includeReviewedAPI && res.scannedCount > 0) {
        setApiBatchNum((n) => n + 1);
      }

      if (res.allPageReviewed && res.scannedCount === 0) {
        addToast({
          title: includeReviewedAPI
            ? "محصولی در این بسته برای بررسی وجود ندارد"
            : "تمام محصولات کاتالوگ بررسی شده‌اند",
          description:
            res.warnings[0] ??
            "هیچ محصول بررسی‌نشده‌ای در کاتالوگ باقی نمانده است.",
          tone: "success",
        });
      } else if (res.autoDeletedCount > 0) {
        addToast({
          title: `${formatNumber(res.autoDeletedCount, numeralStyle)} محصول نامرتبط به‌صورت خودکار حذف شد`,
          description: `بررسی ${formatNumber(res.scannedCount, numeralStyle)} محصول • باقی‌مانده بررسی‌نشده: ${formatNumber(res.stats?.totalUnreviewed ?? 0, numeralStyle)} • هزینه: $${res.totalCostUsd.toFixed(5)}`,
          tone: "warning",
        });
        onChanged();
        await loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual);
      } else {
        addToast({
          title: `بررسی API پایان یافت (${formatNumber(res.irrelevantCount, numeralStyle)} نامرتبط جدید از ${formatNumber(res.scannedCount, numeralStyle)} محصول)`,
          description: `باقی‌مانده بررسی‌نشده: ${formatNumber(res.stats?.totalUnreviewed ?? 0, numeralStyle)} • توکن: ${formatNumber(res.totalTokens, numeralStyle)} • هزینه: $${res.totalCostUsd.toFixed(5)}`,
          tone: res.irrelevantCount > 0 ? "warning" : "success",
        });
        await loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual);
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای پالایش هوشمند API",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRunningAPI(false);
      setApiProgress(null);
    }
  };

  const executeDeleteIds = async (ids: number[], singleRowId?: number) => {
    if (ids.length === 0 || isDeleting || isKeeping) return;

    if (singleRowId !== undefined) {
      setBusyRowId(singleRowId);
    }
    setIsDeleting(true);
    try {
      const res = await deleteIrrelevantProducts(ids);
      addToast({
        title: res.message,
        tone: "success",
      });

      const removedSet = new Set(ids);
      setScanResult((prev) => {
        if (!prev) return null;
        const remaining = prev.candidates.filter((c) => !removedSet.has(c.productId));
        return {
          ...prev,
          candidates: remaining,
          irrelevantCount: remaining.length,
        };
      });
      setSelectedDeleteIds((prev) => prev.filter((id) => !removedSet.has(id)));
      if (singleRowId === undefined) {
        setManualResponseText("");
      }
      onChanged();
      await Promise.all([
        loadCleanerState(false),
        loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف محصولات نامرتبط",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsDeleting(false);
      setBusyRowId(null);
    }
  };

  const executeKeepIds = async (ids: number[], singleRowId?: number) => {
    if (ids.length === 0 || isDeleting || isKeeping) return;

    if (singleRowId !== undefined) {
      setBusyRowId(singleRowId);
    }
    setIsKeeping(true);
    try {
      const res = await keepIrrelevantProducts(ids);
      addToast({
        title: res.message,
        tone: "info",
      });

      const keptSet = new Set(ids);
      setScanResult((prev) => {
        if (!prev) return null;
        const remaining = prev.candidates.filter((c) => !keptSet.has(c.productId));
        return {
          ...prev,
          candidates: remaining,
          irrelevantCount: remaining.length,
        };
      });
      setSelectedDeleteIds((prev) => prev.filter((id) => !keptSet.has(id)));
      await Promise.all([
        loadCleanerState(false),
        loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در ثبت وضعیت عدم حذف",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsKeeping(false);
      setBusyRowId(null);
    }
  };

  const toggleSelectCandidate = (productId: number) => {
    setSelectedDeleteIds((prev) =>
      prev.includes(productId)
        ? prev.filter((id) => id !== productId)
        : [...prev, productId]
    );
  };

  const allCandidatesSelected =
    Boolean(scanResult && scanResult.candidates.length > 0) &&
    (scanResult?.candidates.every((c) => selectedDeleteIds.includes(c.productId)) ?? false);

  return (
    <div className="space-y-5 text-xs">
      {/* هدر و انتخاب حالت دستی ۵۰۰تایی یا API مستقیم */}
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-bold">
                پالایش هوشمند محصولات نامرتبط اسکرپ‌شده (مخصوص فروشگاه لوازم پزشکی)
              </h3>
              <StatusBadge label="پرامپت سخت‌گیرانه + ثبت بررسی‌ها در دیتابیس" tone="info" dot />
              {reviewStats && (
                <StatusBadge
                  label={`بررسی‌شده: ${formatNumber(reviewStats.totalReviewed, numeralStyle)} از ${formatNumber(reviewStats.totalActive, numeralStyle)}`}
                  tone={reviewStats.totalUnreviewed === 0 && reviewStats.totalActive > 0 ? "success" : "info"}
                />
              )}
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              تشخیص و حذف کالاهای نامرتبط (آرایشی، خوراکی، لوازم خانگی، الکترونیک عمومی و خطاهای اسکرپ) با ثبت وضعیت بررسی هر صفحه در دیتابیس و حذف/عدم حذف فوری.
            </p>
            {reviewStats && (
              <div className="flex flex-wrap items-center gap-3 text-[11px] pt-1 text-slate-600 dark:text-slate-300">
                <span>
                  بررسی‌نشده: <strong>{formatNumber(reviewStats.totalUnreviewed, numeralStyle)}</strong>
                </span>
                <span>•</span>
                <span>
                  در انتظار تصمیم حذف/حفظ: <strong>{formatNumber(reviewStats.totalFlaggedIrrelevant, numeralStyle)}</strong>
                </span>
                <span>•</span>
                <span>
                  مرتبط / حفظ‌شده: <strong>{formatNumber(reviewStats.totalKept, numeralStyle)}</strong>
                </span>
              </div>
            )}
          </div>

          <div className="inline-flex rounded-xl border border-slate-200 dark:border-slate-700 p-1 bg-slate-50 dark:bg-slate-950">
            <button
              type="button"
              onClick={() => setMode("manual")}
              className={`px-3.5 py-1.5 rounded-lg font-semibold transition-colors ${
                mode === "manual"
                  ? "bg-teal-600 text-white"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-200/60 dark:hover:bg-slate-800"
              }`}
            >
              خروجی دستی ۵۰۰تایی + پرامپت
            </button>
            <button
              type="button"
              onClick={() => setMode("api")}
              className={`px-3.5 py-1.5 rounded-lg font-semibold transition-colors ${
                mode === "api"
                  ? "bg-teal-600 text-white"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-200/60 dark:hover:bg-slate-800"
              }`}
            >
              اجرای خودکار با API هوش مصنوعی
            </button>
          </div>
        </div>

        {mode === "manual" ? (
          <div className="space-y-4 pt-3 border-t border-slate-200 dark:border-slate-800">
            {/* گام ۱: انتخاب بسته ۵۰۰تایی و دریافت پرامپت */}
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 p-4 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="font-bold text-slate-800 dark:text-slate-100">
                  گام ۱: دریافت پرامپت تخصصی و لیست محصولات بسته{" "}
                  {formatNumber(manualBatch?.batchNumber ?? manualBatchNum, numeralStyle)} از{" "}
                  {formatNumber(manualBatch?.totalBatches ?? 1, numeralStyle)}
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <select
                    value={manualBatchSize}
                    onChange={(e) => {
                      setManualBatchSize(Number(e.target.value));
                      setManualBatchNum(1);
                    }}
                    className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                  >
                    <option value={250}>بسته‌های ۲۵۰تایی</option>
                    <option value={500}>بسته‌های ۵۰۰تایی (پیشنهادی)</option>
                    <option value={1000}>بسته‌های ۱۰۰۰تایی</option>
                  </select>

                  <div className="inline-flex items-center gap-1">
                    <button
                      type="button"
                      disabled={isLoadingBatch || manualBatchNum <= 1}
                      onClick={() => setManualBatchNum((n) => Math.max(1, n - 1))}
                      className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 disabled:opacity-40"
                    >
                      بسته قبلی
                    </button>
                    <span className="px-2 font-mono">
                      {formatNumber(manualBatch?.batchNumber ?? manualBatchNum, numeralStyle)} /{" "}
                      {formatNumber(manualBatch?.totalBatches ?? 1, numeralStyle)}
                    </span>
                    <button
                      type="button"
                      disabled={
                        isLoadingBatch ||
                        !manualBatch ||
                        manualBatchNum >= manualBatch.totalBatches
                      }
                      onClick={() => setManualBatchNum((n) => n + 1)}
                      className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 disabled:opacity-40"
                    >
                      بسته بعدی
                    </button>
                  </div>

                  <button
                    type="button"
                    disabled={isLoadingBatch || isRebuildingBatches}
                    onClick={() =>
                      loadManualBatch(manualBatchNum, manualBatchSize, includeReviewedManual)
                    }
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 disabled:opacity-40"
                  >
                    <Icon
                      name="refresh"
                      className={`w-3.5 h-3.5 ${isLoadingBatch ? "animate-spin" : ""}`}
                    />
                    بازخوانی
                  </button>

                  <button
                    type="button"
                    disabled={isLoadingBatch || isRebuildingBatches}
                    onClick={() => void handleRebuildBatches()}
                    title="چیدن دوباره صفحات با محصولات باقی‌مانده (در حالت عادی، صفحات برای جلوگیری از جابه‌جایی ثابت می‌مانند)"
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
                  >
                    {isRebuildingBatches ? "در حال چیدمان..." : "صفحه‌بندی مجدد"}
                  </button>

                  <label className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={includeReviewedManual}
                      onChange={(e) => setIncludeReviewedManual(e.target.checked)}
                      className="rounded border-slate-300 text-teal-600"
                    />
                    <span>بررسی مجدد موارد بررسی‌شده</span>
                  </label>
                </div>
              </div>

              {manualBatch && (
                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-500">
                  <span>
                    صفحه {formatNumber(manualBatch.batchNumber, numeralStyle)} از{" "}
                    {formatNumber(manualBatch.totalBatches, numeralStyle)} (ثابت):{" "}
                    <strong>{formatNumber(manualBatch.pageTotal, numeralStyle)}</strong> محصول باقیمانده در این صفحه (در پرامپت:{" "}
                    {formatNumber(manualBatch.itemsInBatch, numeralStyle)} بررسی‌نشده • قبلاً بررسی‌شده:{" "}
                    {formatNumber(manualBatch.pageAlreadyReviewed, numeralStyle)}) • کل فعال:{" "}
                    {formatNumber(manualBatch.totalProducts, numeralStyle)}
                  </span>
                  <span>
                    طول متن: {formatNumber(manualBatch.estimatedChars, numeralStyle)} کاراکتر
                  </span>
                </div>
              )}

              {((manualBatch?.allPageReviewed && !includeReviewedManual) || manualBatch?.pageEmptyDeleted) && (
                <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 flex flex-wrap items-center justify-between gap-2 text-xs text-emerald-800 dark:text-emerald-200">
                  <span>{manualBatch.message || "همه محصولات این صفحه قبلاً بررسی شده‌اند."}</span>
                  <div className="flex items-center gap-2">
                    {manualBatchNum < manualBatch.totalBatches && (
                      <button
                        type="button"
                        onClick={() => setManualBatchNum((n) => n + 1)}
                        className="px-3 py-1 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white font-medium"
                      >
                        رفتن به صفحه بعد
                      </button>
                    )}
                    {!manualBatch.pageEmptyDeleted && (
                      <button
                        type="button"
                        onClick={() => setIncludeReviewedManual(true)}
                        className="px-3 py-1 rounded-lg border border-emerald-600/40 hover:bg-emerald-500/15 font-medium"
                      >
                        بررسی مجدد همین صفحه
                      </button>
                    )}
                  </div>
                </div>
              )}

              <textarea
                readOnly
                rows={7}
                value={
                  isLoadingBatch
                    ? "در حال آماده‌سازی پرامپت و لیست محصولات..."
                    : manualBatch?.pageEmptyDeleted || (manualBatch?.allPageReviewed && !includeReviewedManual)
                    ? manualBatch.message || "همه محصولات این صفحه قبلاً بررسی شده‌اند."
                    : manualBatch?.promptText || "محصول فعالی در دیتابیس وجود ندارد."
                }
                className="w-full p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 font-mono text-[11px] leading-5 focus:outline-none"
              />

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={!manualBatch?.promptText}
                  onClick={handleCopyPrompt}
                  className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
                >
                  کپی کل پرامپت و لیست محصولات
                </button>
                <button
                  type="button"
                  disabled={!manualBatch?.promptText}
                  onClick={handleSavePromptFile}
                  className="px-4 py-2 rounded-xl border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 hover:bg-teal-500/20 font-medium disabled:opacity-40"
                >
                  ذخیره در فایل متنی (.txt)
                </button>
              </div>
            </div>

            {/* گام ۲: ورود خروجی JSON هوش مصنوعی */}
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 p-4 space-y-3">
              <div className="font-bold text-slate-800 dark:text-slate-100">
                گام ۲: وارد کردن پاسخ JSON هوش مصنوعی برای پیش‌نمایش و اعمال حذف
              </div>
              <textarea
                rows={6}
                value={manualResponseText}
                onChange={(e) => setManualResponseText(e.target.value)}
                dir="ltr"
                placeholder={`پاسخ JSON هوش مصنوعی را اینجا جای‌گذاری (Paste) کنید، مثال:\n{\n  "delete": [\n    {"id": 1024, "reason": "لوازم آرایشی نامرتبط"}\n  ]\n}`}
                className="w-full p-3 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 font-mono text-[11px] leading-5 focus:outline-none focus:ring-2 focus:ring-teal-500"
              />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-[11px] text-slate-500">
                  خروجی شامل بلوک کد Markdown JSON یا آرایه مستقیم شناسه‌ها هم به‌صورت خودکار تشخیص داده می‌شود.
                </span>
                <div className="flex items-center gap-2">
                  {manualResponseText && (
                    <button
                      type="button"
                      onClick={() => setManualResponseText("")}
                      className="px-3 py-2 rounded-xl border border-slate-300 dark:border-slate-700"
                    >
                      پاک کردن کادر
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={isParsingManual || !manualResponseText.trim()}
                    onClick={handlePreviewManualResponse}
                    className="px-4 py-2 rounded-xl bg-sky-600 hover:bg-sky-700 text-white font-semibold disabled:opacity-40"
                  >
                    {isParsingManual
                      ? "در حال تطبیق با دیتابیس..."
                      : "تحلیل پاسخ و نمایش پیش‌نمایش حذف"}
                  </button>
                </div>
              </div>
            </div>
          </div>
        ) : (
          <div className="space-y-4 pt-3 border-t border-slate-200 dark:border-slate-800">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              {includeReviewedAPI ? (
                <label className="space-y-1">
                  <span className="block text-slate-500">شماره بسته جهت بررسی مجدد</span>
                  <input
                    type="number"
                    min={1}
                    disabled={isRunningAPI}
                    value={apiBatchNum}
                    onChange={(e) => setApiBatchNum(Math.max(1, Number(e.target.value) || 1))}
                    dir="ltr"
                    className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
                  />
                </label>
              ) : (
                <div className="space-y-1">
                  <span className="block text-slate-500">صف انتخاب محصولات</span>
                  <div className="w-full px-3 py-2 rounded-xl border border-teal-500/30 bg-teal-500/10 text-teal-800 dark:text-teal-200 font-medium text-[11px]">
                    ادامه خودکار از بررسی‌نشده‌ها (
                    {formatNumber(reviewStats?.totalUnreviewed ?? 0, numeralStyle)} باقی‌مانده)
                  </div>
                </div>
              )}

              <label className="space-y-1">
                <span className="block text-slate-500">تعداد محصولات این بررسی</span>
                <select
                  disabled={isRunningAPI}
                  value={
                    includeReviewedAPI && (apiBatchSize === 0 || apiBatchSize > 1000)
                      ? 500
                      : apiBatchSize
                  }
                  onChange={(e) => setApiBatchSize(Number(e.target.value))}
                  className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value={50}>۵۰ محصول بعدی</option>
                  <option value={100}>۱۰۰ محصول بعدی</option>
                  <option value={200}>۲۰۰ محصول بعدی</option>
                  <option value={500}>۵۰۰ محصول بعدی (پیشنهادی)</option>
                  <option value={1000}>۱,۰۰۰ محصول بعدی</option>
                  {!includeReviewedAPI && (
                    <>
                      <option value={2000}>۲,۰۰۰ محصول بعدی</option>
                      <option value={0}>
                        کل محصولات بررسی‌نشده باقی‌مانده (
                        {formatNumber(reviewStats?.totalUnreviewed ?? 0, numeralStyle)} محصول)
                      </option>
                    </>
                  )}
                </select>
              </label>

              <label className="space-y-1">
                <span className="block text-slate-500">اندازه هر تکه ارسالی به API</span>
                <select
                  disabled={isRunningAPI}
                  value={apiChunkSize}
                  onChange={(e) => setApiChunkSize(Number(e.target.value))}
                  className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value={25}>۲۵ محصول (دقت بسیار بالا)</option>
                  <option value={50}>۵۰ محصول (متعادل)</option>
                  <option value={100}>۱۰۰ محصول (سریع‌تر)</option>
                </select>
              </label>

              <label className="flex items-center gap-2 p-2.5 rounded-xl border border-amber-500/30 bg-amber-500/5 cursor-pointer self-end">
                <input
                  type="checkbox"
                  disabled={isRunningAPI}
                  checked={apiAutoDelete}
                  onChange={(e) => setApiAutoDelete(e.target.checked)}
                  className="rounded border-slate-300 text-rose-600"
                />
                <span className="text-[11px] font-semibold text-amber-800 dark:text-amber-300">
                  حذف خودکار بلافاصله بدون پیش‌نمایش
                </span>
              </label>

              <label className="flex items-center gap-2 p-2.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 cursor-pointer self-end">
                <input
                  type="checkbox"
                  disabled={isRunningAPI}
                  checked={includeReviewedAPI}
                  onChange={(e) => {
                    const checked = e.target.checked;
                    setIncludeReviewedAPI(checked);
                    if (checked && (apiBatchSize === 0 || apiBatchSize > 1000)) {
                      setApiBatchSize(500);
                    }
                  }}
                  className="rounded border-slate-300 text-teal-600"
                />
                <span className="text-[11px] font-medium">
                  بررسی مجدد یک بسته مشخص از موارد قبلاً بررسی‌شده
                </span>
              </label>
            </div>

            {isRunningAPI && (
              <div className="p-4 rounded-xl border border-sky-500/40 bg-sky-500/10 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="font-semibold text-sky-900 dark:text-sky-100">
                    {apiProgress && apiProgress.totalTarget > 0
                      ? `در حال پالایش تکه ${formatNumber(apiProgress.currentChunk, numeralStyle)} از ${formatNumber(apiProgress.totalChunks, numeralStyle)} — ${formatNumber(apiProgress.scannedSoFar, numeralStyle)} از ${formatNumber(apiProgress.totalTarget, numeralStyle)} محصول بررسی و ذخیره شد`
                      : "در حال آماده‌سازی صف محصولات بررسی‌نشده و ارسال به هوش مصنوعی..."}
                  </div>
                  <button
                    type="button"
                    disabled={apiProgress?.cancelRequested}
                    onClick={handleStopAPIScan}
                    className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white text-[11px] font-semibold disabled:opacity-50"
                  >
                    {apiProgress?.cancelRequested
                      ? "در حال توقف امن..."
                      : "توقف امن (حفظ تکه‌های ذخیره‌شده)"}
                  </button>
                </div>

                {apiProgress && apiProgress.totalTarget > 0 && (
                  <>
                    <div className="w-full h-2 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                      <div
                        className="h-full bg-teal-500 transition-all duration-300"
                        style={{
                          width: `${Math.min(
                            100,
                            Math.round((apiProgress.scannedSoFar / apiProgress.totalTarget) * 100)
                          )}%`,
                        }}
                      />
                    </div>
                    <div className="flex flex-wrap items-center gap-3 text-[11px] text-slate-600 dark:text-slate-300">
                      <span>
                        نامرتبط شناسایی‌شده در این اجرا:{" "}
                        <strong>{formatNumber(apiProgress.flaggedSoFar, numeralStyle)}</strong>
                      </span>
                      {apiProgress.autoDeletedSoFar > 0 && (
                        <span>
                          • حذف‌شده خودکار:{" "}
                          <strong>{formatNumber(apiProgress.autoDeletedSoFar, numeralStyle)}</strong>
                        </span>
                      )}
                      <span>
                        • توکن مصرفی:{" "}
                        <strong>{formatNumber(apiProgress.totalTokens, numeralStyle)}</strong>
                      </span>
                      <span>
                        • هزینه تا این لحظه: <strong>${apiProgress.totalCostUsd.toFixed(5)}</strong>
                      </span>
                    </div>
                  </>
                )}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3 p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-[11px] text-slate-500 leading-5">
                نتیجه هر تکه ({formatNumber(apiChunkSize, numeralStyle)} محصول) بلافاصله در دیتابیس ثبت می‌شود؛ بنابراین در هر بار اجرا فقط محصولات بررسی‌نشده بعدی ارسال می‌شوند و حتی در صورت توقف وسط کار، پیشرفت شما کامل حفظ می‌شود.
              </div>
              <button
                type="button"
                disabled={
                  isRunningAPI ||
                  (!includeReviewedAPI && reviewStats !== null && reviewStats.totalUnreviewed === 0)
                }
                onClick={handleRunAPIScan}
                className="px-5 py-2.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold shrink-0 disabled:opacity-40"
              >
                {isRunningAPI
                  ? "در حال بررسی محصولات توسط هوش مصنوعی..."
                  : apiBatchSize === 0 && !includeReviewedAPI
                  ? `شروع پالایش کل باقی‌مانده‌ها (${formatNumber(reviewStats?.totalUnreviewed ?? 0, numeralStyle)} محصول)`
                  : "شروع پالایش هوشمند با API"}
              </button>
            </div>
          </div>
        )}
      </section>

      {/* نتایج پالایش و جدول پیش‌نمایش قبل از حذف */}
      {scanResult && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="p-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h4 className="text-sm font-bold">
                  محصولات تشخیص‌داده‌شده به‌عنوان نامرتبط (
                  {formatNumber(scanResult.candidates.length, numeralStyle)})
                </h4>
                {scanResult.mode === "api" && (
                  <StatusBadge
                    label={`${formatNumber(scanResult.totalTokens, numeralStyle)} توکن • $${scanResult.totalCostUsd.toFixed(5)}`}
                    tone="info"
                  />
                )}
                {scanResult.autoDeletedCount > 0 && (
                  <StatusBadge
                    label={`${formatNumber(scanResult.autoDeletedCount, numeralStyle)} محصول حذف شد`}
                    tone="warning"
                    dot
                  />
                )}
              </div>
              <p className="text-[11px] text-slate-500">
                می‌توانید برای هر محصول به‌صورت تکی یا گروهی «حذف» (اجرای فوری بدون پنجره تأیید) یا «عدم حذف» را انتخاب کنید.
              </p>
            </div>

            {scanResult.autoDeletedCount === 0 && scanResult.candidates.length > 0 && (
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={isDeleting || isKeeping || selectedDeleteIds.length === 0}
                  onClick={() => void executeKeepIds(selectedDeleteIds)}
                  className="px-3.5 py-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 hover:bg-emerald-500/20 text-emerald-700 dark:text-emerald-300 font-semibold disabled:opacity-40"
                >
                  {isKeeping && busyRowId === null
                    ? "در حال ثبت..."
                    : `عدم حذف (${formatNumber(selectedDeleteIds.length, numeralStyle)})`}
                </button>
                <button
                  type="button"
                  disabled={isDeleting || isKeeping || selectedDeleteIds.length === 0}
                  onClick={() => void executeDeleteIds(selectedDeleteIds)}
                  className="px-4 py-2 rounded-xl bg-rose-600 hover:bg-rose-700 text-white font-bold disabled:opacity-40"
                >
                  {isDeleting && busyRowId === null
                    ? "در حال حذف..."
                    : `حذف گروهی (${formatNumber(selectedDeleteIds.length, numeralStyle)})`}
                </button>
              </div>
            )}
          </div>

          {scanResult.warnings.length > 0 && (
            <div className="px-4 py-3 bg-amber-500/10 border-b border-amber-500/20 text-amber-800 dark:text-amber-200 space-y-1">
              {scanResult.warnings.map((w, idx) => (
                <div key={idx}>• {w}</div>
              ))}
            </div>
          )}

          <div className="overflow-x-auto">
            <table className="w-full text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  {scanResult.autoDeletedCount === 0 && (
                    <th className="px-3 py-3 w-10">
                      <input
                        type="checkbox"
                        checked={allCandidatesSelected}
                        onChange={() =>
                          setSelectedDeleteIds(
                            allCandidatesSelected
                              ? []
                              : scanResult.candidates.map((c) => c.productId)
                          )
                        }
                        className="rounded border-slate-300 text-rose-600"
                      />
                    </th>
                  )}
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">شناسه</th>
                  <th className="px-4 py-3 font-semibold">نام محصول</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">برند</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">دسته فعلی</th>
                  <th className="px-4 py-3 font-semibold">علت نامرتبط بودن (تشخیص AI)</th>
                  {scanResult.autoDeletedCount === 0 && (
                    <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
                  )}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {scanResult.candidates.length === 0 ? (
                  <tr>
                    <td
                      colSpan={scanResult.autoDeletedCount === 0 ? 7 : 5}
                      className="px-6 py-10 text-center text-emerald-600 dark:text-emerald-400 font-medium"
                    >
                      هیچ محصول نامرتبطی برای حذف در این لیست وجود ندارد.
                    </td>
                  </tr>
                ) : (
                  scanResult.candidates.map((item) => {
                    const checked = selectedDeleteIds.includes(item.productId);
                    const rowBusy = busyRowId === item.productId || (busyRowId === null && (isDeleting || isKeeping));
                    return (
                      <tr
                        key={item.productId}
                        className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                          !checked && scanResult.autoDeletedCount === 0 ? "opacity-50" : ""
                        }`}
                      >
                        {scanResult.autoDeletedCount === 0 && (
                          <td className="px-3 py-2.5">
                            <input
                              type="checkbox"
                              checked={checked}
                              onChange={() => toggleSelectCandidate(item.productId)}
                              className="rounded border-slate-300 text-rose-600"
                            />
                          </td>
                        )}
                        <td className="px-3 py-2.5 font-mono text-slate-500 whitespace-nowrap">
                          #{formatNumber(item.productId, numeralStyle)}
                        </td>
                        <td
                          className="px-4 py-2.5 font-semibold max-w-xs truncate"
                          title={item.productName}
                        >
                          {item.productName}
                        </td>
                        <td className="px-3 py-2.5 whitespace-nowrap">{item.brand || "—"}</td>
                        <td className="px-3 py-2.5 whitespace-nowrap">
                          {item.categoryName || "دسته‌بندی‌نشده"}
                        </td>
                        <td className="px-4 py-2.5 text-rose-700 dark:text-rose-300">
                          {item.reason}
                        </td>
                        {scanResult.autoDeletedCount === 0 && (
                          <td className="px-3 py-2.5 whitespace-nowrap">
                            <div className="flex items-center gap-1.5">
                              <button
                                type="button"
                                disabled={rowBusy}
                                onClick={() => void executeDeleteIds([item.productId], item.productId)}
                                className="px-2.5 py-1 rounded-lg bg-rose-600 hover:bg-rose-700 text-white text-[11px] font-medium disabled:opacity-40"
                              >
                                حذف
                              </button>
                              <button
                                type="button"
                                disabled={rowBusy}
                                onClick={() => void executeKeepIds([item.productId], item.productId)}
                                className="px-2.5 py-1 rounded-lg border border-emerald-500/40 bg-emerald-500/10 hover:bg-emerald-500/20 text-emerald-700 dark:text-emerald-300 text-[11px] font-medium disabled:opacity-40"
                              >
                                عدم حذف
                              </button>
                            </div>
                          </td>
                        )}
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  );
}