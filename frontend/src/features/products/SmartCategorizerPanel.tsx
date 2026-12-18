import { useCallback, useEffect, useRef, useState } from "react";
import {
  saveManualPromptFile,
  selectPromptSavePath,
} from "../../lib/catalogCleanerBridge";
import {
  applyCategorization,
  approveCategorizerProposals,
  cancelAPICategorization,
  getAPICategorizationProgress,
  getManualCategorizationBatch,
  listCategorizationHistory,
  listCategorizerProposals,
  previewManualCategorizationResponse,
  queueCategorizerManualReview,
  rejectCategorizerProposals,
  runAPICategorization,
  startAPICategorization,
  undoCategorizationChange,
  type AICatBrandProposal,
  type APICategorizationProgress,
  type CategorizationChangeRecord,
  type CategorizationPreviewItem,
  type CategorizationPreviewResult,
  type ManualCategorizationBatchResult,
} from "../../lib/categorizerBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface SmartCategorizerPanelProps {
  onApplied: () => void;
}

type CategorizerMode = "manual" | "api";
type BottomSectionTab = "proposals" | "history";

function formatConfidence(v: number | null | undefined, numeralStyle: "fa" | "en"): string {
  if (v === null || v === undefined) return "—";
  return `${formatNumber(Math.round(v), numeralStyle)}٪`;
}

function sourceLabel(src: string): string {
  switch (src) {
    case "ai_auto":
      return "خودکار AI (≥۹۰٪)";
    case "user":
      return "تأیید دستی صف";
    default:
      return "اعمال دستی پیش‌نمایش";
  }
}

export function SmartCategorizerPanel({ onApplied }: SmartCategorizerPanelProps) {
  const { numeralStyle, calendarMode, addToast } = useUI();

  const [mode, setMode] = useState<CategorizerMode>("manual");
  const [uncategorizedOnly, setUncategorizedOnly] = useState(true);
  const [includeReviewed, setIncludeReviewed] = useState(false);

  // حالت دستی ۵۰۰تایی
  const [manualBatchNum, setManualBatchNum] = useState(1);
  const [manualBatchSize, setManualBatchSize] = useState(500);
  const [manualBatch, setManualBatch] = useState<ManualCategorizationBatchResult | null>(null);
  const [isLoadingBatch, setIsLoadingBatch] = useState(false);
  const [manualResponseText, setManualResponseText] = useState("");
  const [isParsingManual, setIsParsingManual] = useState(false);

  // حالت API مستقیم (اجرای پس‌زمینه پایدار + بررسی ۵۰تایی کل کاتالوگ + تزریق زنجیره‌ای دسته‌ها)
  const [apiBatchNum, setApiBatchNum] = useState(1);
  const [apiBatchSize, setApiBatchSize] = useState(500); // 0 یعنی کل محصولات بررسی‌نشده باقی‌مانده
  const [apiChunkSize, setApiChunkSize] = useState(50);
  const [apiAutoApply, setApiAutoApply] = useState(true);
  const [autoCreateNew90, setAutoCreateNew90] = useState(true);
  const [isRunningAPI, setIsRunningAPI] = useState(false);
  const [apiProgress, setApiProgress] = useState<APICategorizationProgress | null>(null);
  const lastSyncedScannedRef = useRef<number>(0);

  // پیش‌نمایش و اعمال نهایی
  const [preview, setPreview] = useState<CategorizationPreviewResult | null>(null);
  const [editableItems, setEditableItems] = useState<CategorizationPreviewItem[]>([]);
  const [selectedProductIds, setSelectedProductIds] = useState<number[]>([]);
  const [isApplying, setIsApplying] = useState(false);

  // صف بررسی دستی (< ۹۰٪) و تاریخچه/Undo
  const [bottomTab, setBottomTab] = useState<BottomSectionTab>("proposals");
  const [proposals, setProposals] = useState<AICatBrandProposal[]>([]);
  const [selectedProposalIds, setSelectedProposalIds] = useState<number[]>([]);
  const [history, setHistory] = useState<CategorizationChangeRecord[]>([]);
  const [isBusyQueue, setIsBusyQueue] = useState(false);

  const loadManualBatch = useCallback(
    async (batchNum: number, batchSize: number, uncatOnly: boolean, incReviewed: boolean) => {
      setIsLoadingBatch(true);
      try {
        const res = await getManualCategorizationBatch({
          batchNumber: batchNum,
          batchSize,
          uncategorizedOnly: uncatOnly,
          includeReviewed: incReviewed,
        });
        setManualBatch(res);
        setManualBatchNum(res.batchNumber);
      } catch (err: unknown) {
        addToast({
          title: "خطا در آماده‌سازی بسته دسته‌بندی",
          description: err instanceof Error ? err.message : "خطای نامشخص",
          tone: "error",
        });
      } finally {
        setIsLoadingBatch(false);
      }
    },
    [addToast]
  );

  const loadProposalsAndHistory = useCallback(async () => {
    try {
      const [propsList, histList] = await Promise.all([
        listCategorizerProposals(200),
        listCategorizationHistory(100),
      ]);
      setProposals(propsList);
      setSelectedProposalIds((prev) =>
        prev.filter((id) => propsList.some((p) => p.id === id))
      );
      setHistory(histList);
    } catch {
      // خطاهای اولیه بی‌سروصدا نادیده گرفته می‌شوند
    }
  }, []);

  useEffect(() => {
    loadManualBatch(manualBatchNum, manualBatchSize, uncategorizedOnly, includeReviewed);
  }, [loadManualBatch, manualBatchNum, manualBatchSize, uncategorizedOnly, includeReviewed]);

  useEffect(() => {
    loadProposalsAndHistory();
  }, [loadProposalsAndHistory]);

  const handleCopyPrompt = async () => {
    if (!manualBatch?.promptText) return;
    try {
      await navigator.clipboard.writeText(manualBatch.promptText);
      addToast({
        title: `پرامپت دسته‌بندی و برند بسته ${formatNumber(manualBatch.batchNumber, numeralStyle)} کپی شد`,
        description: `${formatNumber(manualBatch.itemsInBatch, numeralStyle)} محصول + ${formatNumber(manualBatch.existingCategories.length, numeralStyle)} دسته تأییدشده + ${formatNumber(manualBatch.existingBrands.length, numeralStyle)} برند تأییدشده`,
        tone: "success",
      });
    } catch {
      addToast({
        title: "کپی مستقیم ناموفق بود",
        description: "از دکمه «ذخیره در فایل متنی (.txt)» استفاده کنید.",
        tone: "warning",
      });
    }
  };

  const handleSavePromptFile = async () => {
    if (!manualBatch?.promptText) return;
    try {
      const path = await selectPromptSavePath(
        "medmarket_categorization",
        manualBatch.batchNumber
      );
      if (!path) return;
      const saved = await saveManualPromptFile(
        manualBatch.promptText,
        path,
        "medmarket_categorization",
        manualBatch.batchNumber
      );
      addToast({
        title: "فایل پرامپت دسته‌بندی ذخیره شد",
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

  const applyPreviewState = (res: CategorizationPreviewResult) => {
    setPreview(res);
    setEditableItems(res.items);
    setSelectedProductIds(
      res.autoAppliedCount > 0 ? [] : res.items.map((it) => it.productId)
    );
  };

  const handlePreviewManual = async () => {
    if (!manualResponseText.trim()) {
      addToast({
        title: "ابتدا پاسخ JSON هوش مصنوعی را در کادر وارد کنید",
        tone: "warning",
      });
      return;
    }
    setIsParsingManual(true);
    try {
      const res = await previewManualCategorizationResponse(manualResponseText);
      applyPreviewState(res);
      addToast({
        title: `${formatNumber(res.matchedCount, numeralStyle)} محصول تحلیل شد`,
        description: `${formatNumber(res.autoApplyReadyCount, numeralStyle)} مورد آماده اعمال (≥۹۰٪) • ${formatNumber(res.manualReviewCount, numeralStyle)} مورد نیازمند بررسی دستی`,
        tone: "success",
      });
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

  // هنگام ورود یا بازگشت به صفحه (مثلاً از صفحه لاگ‌ها)، وضعیت اجرای پس‌زمینه را بلافاصله بازیابی می‌کند
  useEffect(() => {
    let mounted = true;
    getAPICategorizationProgress()
      .then((prog) => {
        if (!mounted) return;
        if (prog.running) {
          lastSyncedScannedRef.current = prog.scannedSoFar;
          setMode("api");
          setApiProgress(prog);
          setIsRunningAPI(true);
        } else if (prog.status && prog.status !== "idle" && prog.totalTarget > 0) {
          setMode("api");
          setApiProgress(prog);
        }
      })
      .catch(() => {});
    return () => {
      mounted = false;
    };
  }, []);

  useEffect(() => {
    if (!isRunningAPI) {
      return;
    }
    let active = true;
    const timer = window.setInterval(async () => {
      try {
        const prog = await getAPICategorizationProgress();
        if (!active) return;
        setApiProgress(prog);

        if (prog.scannedSoFar !== lastSyncedScannedRef.current) {
          lastSyncedScannedRef.current = prog.scannedSoFar;
          onApplied();
          void loadManualBatch(1, manualBatchSize, uncategorizedOnly, includeReviewed);
          void loadProposalsAndHistory();
        }

        if (!prog.running) {
          setIsRunningAPI(false);
          onApplied();
          await Promise.all([
            loadManualBatch(1, manualBatchSize, uncategorizedOnly, includeReviewed),
            loadProposalsAndHistory(),
          ]);
          addToast({
            title:
              prog.status === "paused"
                ? "عملیات دسته‌بندی موقتاً متوقف شد"
                : prog.status === "failed"
                ? "خطا در اجرای دسته‌بندی هوشمند"
                : "عملیات دسته‌بندی هوشمند پایان یافت",
            description: prog.lastMessage || undefined,
            tone:
              prog.status === "failed"
                ? "error"
                : prog.status === "paused"
                ? "warning"
                : "success",
          });
        }
      } catch {
        // بی‌سروصدا
      }
    }, 900);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [
    addToast,
    includeReviewed,
    isRunningAPI,
    loadManualBatch,
    loadProposalsAndHistory,
    manualBatchSize,
    onApplied,
    uncategorizedOnly,
  ]);

  const handleStopAPI = async () => {
    try {
      await cancelAPICategorization();
      addToast({
        title: "درخواست توقف موقت ثبت شد",
        description:
          "پس از اتمام تکه فعلی، عملیات متوقف می‌شود و با دکمه «ادامه بررسی» می‌توانید از ادامه محصولات باقی‌مانده از سر بگیرید.",
        tone: "info",
      });
    } catch {
      // بی‌سروصدا
    }
  };

  const handleRunAPI = async () => {
    const scanAll = !includeReviewed && apiBatchSize === 0;
    const effectiveSize =
      includeReviewed && (apiBatchSize <= 0 || apiBatchSize > 2000)
        ? 500
        : apiBatchSize;
    const payload = {
      batchNumber: apiBatchNum,
      batchSize: scanAll ? 0 : effectiveSize,
      scanAllUnreviewed: scanAll,
      chunkSize: apiChunkSize,
      uncategorizedOnly,
      includeReviewed,
      autoApply: apiAutoApply,
      autoApproveNewHighConfidence: apiAutoApply && autoCreateNew90,
    };

    // در حالت ذخیره خودکار (پیش‌فرض)، عملیات در پس‌زمینه بک‌اند اجرا می‌شود تا با رفتن به صفحه لاگ‌ها قطع نشود
    if (apiAutoApply) {
      try {
        lastSyncedScannedRef.current = 0;
        const prog = await startAPICategorization(payload);
        setApiProgress(prog);
        setIsRunningAPI(prog.running);
        if (includeReviewed) {
          setApiBatchNum((n) => n + 1);
        }
      } catch (err: unknown) {
        addToast({
          title: "خطا در شروع دسته‌بندی هوشمند API",
          description: err instanceof Error ? err.message : "خطای نامشخص",
          tone: "error",
        });
      }
      return;
    }

    // حالت پیش‌نمایش بدون ذخیره فوری در دیتابیس
    setIsRunningAPI(true);
    try {
      const res = await runAPICategorization(payload);
      applyPreviewState(res);
      addToast({
        title:
          res.scannedCount === 0
            ? "محصول بررسی‌نشده‌ای در این فیلتر وجود ندارد"
            : `پیش‌نمایش API آماده شد (${formatNumber(res.matchedCount, numeralStyle)} محصول)`,
        description:
          res.scannedCount === 0
            ? res.warnings[0]
            : `هزینه: $${res.totalCostUsd.toFixed(5)}`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای دسته‌بندی هوشمند API",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRunningAPI(false);
    }
  };

  const handleApplySelected = async () => {
    const selectedSet = new Set(selectedProductIds);
    const toApply = editableItems
      .filter(
        (it) =>
          selectedSet.has(it.productId) &&
          (it.targetCategory.trim() !== "" || it.targetBrand.trim() !== "")
      )
      .map((it) => ({
        productId: it.productId,
        categoryName: it.targetCategory.trim(),
        secondaryCategories: it.secondaryCategories,
        brandName: it.targetBrand.trim(),
        categoryConfidence: it.categoryConfidence,
        brandConfidence: it.brandConfidence,
        reason: it.reason,
        source: "ai_manual" as const,
      }));

    if (toApply.length === 0) {
      addToast({ title: "حداقل یک محصول معتبر انتخاب کنید", tone: "warning" });
      return;
    }

    setIsApplying(true);
    try {
      const res = await applyCategorization(toApply);
      addToast({
        title: res.message,
        description: "تاریخچه تمام تغییرات ثبت شد و از بخش «تاریخچه و Undo» قابل بازگردانی است.",
        tone: "success",
      });
      setPreview(null);
      setEditableItems([]);
      setSelectedProductIds([]);
      setManualResponseText("");
      onApplied();
      await Promise.all([
        loadManualBatch(1, manualBatchSize, uncategorizedOnly, includeReviewed),
        loadProposalsAndHistory(),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در اعمال دسته‌بندی و برند",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsApplying(false);
    }
  };

  const handleSmartSplitApplyAndQueue = async () => {
    if (editableItems.length === 0) return;
    const eligible = editableItems.filter((it) => it.autoApplyEligible);
    const manualReview = editableItems.filter((it) => !it.autoApplyEligible);

    setIsApplying(true);
    try {
      let appliedCount = 0;
      let queuedCount = 0;

      if (eligible.length > 0) {
        const res = await applyCategorization(
          eligible.map((it) => ({
            productId: it.productId,
            categoryName: it.targetCategory.trim(),
            secondaryCategories: it.secondaryCategories,
            brandName: it.targetBrand.trim(),
            categoryConfidence: it.categoryConfidence,
            brandConfidence: it.brandConfidence,
            reason: it.reason,
            source: "ai_auto" as const,
          }))
        );
        appliedCount = res.updatedProductsCount;
      }

      if (manualReview.length > 0) {
        queuedCount = await queueCategorizerManualReview(
          preview?.mode || "manual",
          manualReview
        );
      }

      addToast({
        title: `${formatNumber(appliedCount, numeralStyle)} مورد (≥۹۰٪) اعمال شد و ${formatNumber(queuedCount, numeralStyle)} مورد به صف بررسی دستی منتقل گردید`,
        description: "دسته‌ها و برندهای جدید به‌صورت پیشنهادی ثبت شدند و منتظر تأیید شما هستند.",
        tone: "success",
      });
      setPreview(null);
      setEditableItems([]);
      setSelectedProductIds([]);
      setManualResponseText("");
      onApplied();
      await Promise.all([
        loadManualBatch(1, manualBatchSize, uncategorizedOnly, includeReviewed),
        loadProposalsAndHistory(),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در تفکیک و اعمال هوشمند",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsApplying(false);
    }
  };

  const handleApproveProposals = async (ids: number[]) => {
    if (ids.length === 0) return;
    setIsBusyQueue(true);
    try {
      const res = await approveCategorizerProposals(ids);
      addToast({ title: res.message, tone: "success" });
      setSelectedProposalIds([]);
      onApplied();
      await Promise.all([
        loadManualBatch(manualBatchNum, manualBatchSize, uncategorizedOnly, includeReviewed),
        loadProposalsAndHistory(),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در تأیید پیشنهادها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyQueue(false);
    }
  };

  const handleRejectProposals = async (ids: number[]) => {
    if (ids.length === 0) return;
    setIsBusyQueue(true);
    try {
      const rejected = await rejectCategorizerProposals(ids);
      addToast({
        title: `${formatNumber(rejected, numeralStyle)} پیشنهاد از صف بررسی دستی رد شد`,
        tone: "warning",
      });
      setSelectedProposalIds([]);
      await Promise.all([
        loadManualBatch(manualBatchNum, manualBatchSize, uncategorizedOnly, includeReviewed),
        loadProposalsAndHistory(),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در رد پیشنهادها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyQueue(false);
    }
  };

  const handleUndoChange = async (historyId: number) => {
    setIsBusyQueue(true);
    try {
      await undoCategorizationChange(historyId);
      addToast({
        title: "تغییر دسته‌بندی و برند به حالت دقیق قبلی بازگردانی شد (Undo)",
        tone: "success",
      });
      onApplied();
      await Promise.all([
        loadManualBatch(manualBatchNum, manualBatchSize, uncategorizedOnly, includeReviewed),
        loadProposalsAndHistory(),
      ]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بازگردانی تغییر (Undo)",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusyQueue(false);
    }
  };

  const updateItemField = (
    productId: number,
    patch: Partial<Pick<CategorizationPreviewItem, "targetCategory" | "targetBrand" | "secondaryCategories">>
  ) => {
    setEditableItems((prev) =>
      prev.map((it) => (it.productId === productId ? { ...it, ...patch } : it))
    );
  };

  const toggleSelectItem = (productId: number) => {
    setSelectedProductIds((prev) =>
      prev.includes(productId)
        ? prev.filter((id) => id !== productId)
        : [...prev, productId]
    );
  };

  const allSelected =
    editableItems.length > 0 &&
    editableItems.every((it) => selectedProductIds.includes(it.productId));

  const allProposalsSelected =
    proposals.length > 0 && proposals.every((p) => selectedProposalIds.includes(p.id));

  const stats = manualBatch?.reviewStats;

  return (
    <div className="space-y-5 text-xs">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-bold">
                دسته‌بندی چندگانه و برندگذاری هوشمند با AI (آستانه اطمینان ۹۰٪ + Undo)
              </h3>
              <StatusBadge label="تزریق دسته‌ها و برندهای تأییدشده" tone="success" dot />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              محصولات بررسی‌شده در دیتابیس ثبت می‌شوند تا دوباره به AI ارسال نشوند؛ موارد ≥ ۹۰٪ روی دسته‌ها و برندهای تأییدشده آماده اعمال هستند و موارد مبهم با دلیل شفاف به صف بررسی دستی می‌روند.
            </p>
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

        {/* کارت‌های آمار وضعیت بررسی در دیتابیس */}
        {stats && (
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
            <div className="p-2.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950">
              <div className="text-[11px] text-slate-500">کل محصولات فعال</div>
              <div className="text-base font-bold mt-0.5">{formatNumber(stats.totalActive, numeralStyle)}</div>
            </div>
            <div className="p-2.5 rounded-xl border border-sky-500/30 bg-sky-500/5">
              <div className="text-[11px] text-sky-700 dark:text-sky-300">بررسی‌نشده (آماده AI)</div>
              <div className="text-base font-bold text-sky-700 dark:text-sky-300 mt-0.5">
                {formatNumber(stats.unreviewedCount, numeralStyle)}
              </div>
            </div>
            <div className="p-2.5 rounded-xl border border-emerald-500/30 bg-emerald-500/5">
              <div className="text-[11px] text-emerald-700 dark:text-emerald-300">بررسی‌شده و قطعی</div>
              <div className="text-base font-bold text-emerald-700 dark:text-emerald-300 mt-0.5">
                {formatNumber(stats.reviewedCount, numeralStyle)}
              </div>
            </div>
            <div className="p-2.5 rounded-xl border border-amber-500/30 bg-amber-500/5">
              <div className="text-[11px] text-amber-700 dark:text-amber-300">نیازمند بررسی دستی</div>
              <div className="text-base font-bold text-amber-700 dark:text-amber-300 mt-0.5">
                {formatNumber(stats.needsManualReviewCount, numeralStyle)}
              </div>
            </div>
            <div className="p-2.5 rounded-xl border border-teal-500/30 bg-teal-500/5">
              <div className="text-[11px] text-teal-700 dark:text-teal-300">صف پیشنهادهای باز</div>
              <div className="text-base font-bold text-teal-700 dark:text-teal-300 mt-0.5">
                {formatNumber(proposals.length, numeralStyle)}
              </div>
            </div>
          </div>
        )}

        {/* فیلتر دامنه محصولات + نمایش دسته‌ها و برندهای تأییدشده */}
        <div className="rounded-xl border border-teal-500/30 bg-teal-500/5 p-3.5 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-4">
              <label className="inline-flex items-center gap-2 cursor-pointer font-semibold text-teal-800 dark:text-teal-200">
                <input
                  type="checkbox"
                  checked={uncategorizedOnly}
                  onChange={(e) => {
                    setUncategorizedOnly(e.target.checked);
                    setManualBatchNum(1);
                    setApiBatchNum(1);
                  }}
                  className="rounded border-slate-300 text-teal-600"
                />
                <span>فقط محصولات بدون دسته‌بندی</span>
              </label>

              <label className="inline-flex items-center gap-2 cursor-pointer font-medium text-slate-700 dark:text-slate-300">
                <input
                  type="checkbox"
                  checked={includeReviewed}
                  onChange={(e) => {
                    setIncludeReviewed(e.target.checked);
                    setManualBatchNum(1);
                    setApiBatchNum(1);
                  }}
                  className="rounded border-slate-300 text-teal-600"
                />
                <span>بازبررسی مجدد محصولات قبلاً بررسی‌شده</span>
              </label>
            </div>

            <div className="text-[11px] text-slate-500 flex flex-wrap gap-3">
              <span>
                دسته‌های تأییدشده:{" "}
                <strong>{formatNumber(manualBatch?.existingCategories.length ?? 0, numeralStyle)}</strong>
              </span>
              <span>
                برندهای تأییدشده:{" "}
                <strong>{formatNumber(manualBatch?.existingBrands.length ?? 0, numeralStyle)}</strong>
              </span>
            </div>
          </div>

          {manualBatch && manualBatch.existingCategories.length > 0 && (
            <div className="flex flex-wrap gap-1.5 max-h-20 overflow-y-auto pt-1">
              {manualBatch.existingCategories.map((cat) => (
                <span
                  key={cat}
                  className="px-2 py-0.5 rounded-md bg-white dark:bg-slate-900 border border-teal-500/30 text-[11px] text-slate-700 dark:text-slate-300"
                >
                  {cat}
                </span>
              ))}
            </div>
          )}
        </div>

        {mode === "manual" ? (
          <div className="space-y-4 pt-2 border-t border-slate-200 dark:border-slate-800">
            {/* گام ۱: خروجی بسته ۵۰۰تایی */}
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 p-4 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="font-bold text-slate-800 dark:text-slate-100">
                  گام ۱: کپی پرامپت کامل دسته‌بندی و برند (بسته{" "}
                  {formatNumber(manualBatch?.batchNumber ?? manualBatchNum, numeralStyle)} از{" "}
                  {formatNumber(manualBatch?.totalBatches ?? 1, numeralStyle)})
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
                    disabled={isLoadingBatch}
                    onClick={() =>
                      loadManualBatch(
                        manualBatchNum,
                        manualBatchSize,
                        uncategorizedOnly,
                        includeReviewed
                      )
                    }
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                  >
                    <Icon
                      name="refresh"
                      className={`w-3.5 h-3.5 ${isLoadingBatch ? "animate-spin" : ""}`}
                    />
                    بازخوانی
                  </button>
                </div>
              </div>

              {manualBatch && (
                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-500">
                  <span>
                    بازه فعلی: ردیف {formatNumber(manualBatch.rangeStart, numeralStyle)} تا{" "}
                    {formatNumber(manualBatch.rangeEnd, numeralStyle)} از کل{" "}
                    {formatNumber(manualBatch.totalProducts, numeralStyle)} محصول (
                    {formatNumber(manualBatch.itemsInBatch, numeralStyle)} محصول در این بسته)
                  </span>
                  <span>
                    طول متن: {formatNumber(manualBatch.estimatedChars, numeralStyle)} کاراکتر
                  </span>
                </div>
              )}

              <textarea
                readOnly
                rows={7}
                value={
                  isLoadingBatch
                    ? "در حال آماده‌سازی پرامپت و تزریق دسته‌بندی‌ها و برندهای تأییدشده..."
                    : manualBatch?.promptText ||
                      "محصول بررسی‌نشده‌ای در این فیلتر وجود ندارد. برای بررسی مجدد، گزینه «بازبررسی مجدد محصولات قبلاً بررسی‌شده» را فعال کنید."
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
                  کپی پرامپت + دسته‌ها و برندهای تأییدشده + لیست محصولات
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

            {/* گام ۲: ورود پاسخ هوش مصنوعی */}
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 p-4 space-y-3">
              <div className="font-bold text-slate-800 dark:text-slate-100">
                گام ۲: وارد کردن پاسخ JSON هوش مصنوعی برای پیش‌نمایش، تفکیک ۹۰٪ و اعمال
              </div>
              <textarea
                rows={6}
                value={manualResponseText}
                onChange={(e) => setManualResponseText(e.target.value)}
                dir="ltr"
                placeholder={`پاسخ JSON هوش مصنوعی را اینجا جای‌گذاری کنید، مثال:\n{\n  "new_categories": [],\n  "new_brands": [],\n  "items": [\n    {"id": 101, "primary_category": "فشارسنج", "secondary_categories": [], "brand": "Omron", "category_confidence": 96, "brand_confidence": 98, "reason": ""}\n  ]\n}`}
                className="w-full p-3 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 font-mono text-[11px] leading-5 focus:outline-none focus:ring-2 focus:ring-teal-500"
              />
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-[11px] text-slate-500">
                  پشتیبانی از قالب جدید (چنددسته‌ای + برند + درصد اطمینان + دلیل) و قالب قدیمی.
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
                    onClick={handlePreviewManual}
                    className="px-4 py-2 rounded-xl bg-sky-600 hover:bg-sky-700 text-white font-semibold disabled:opacity-40"
                  >
                    {isParsingManual
                      ? "در حال تطبیق با دیتابیس..."
                      : "تحلیل پاسخ و نمایش پیش‌نمایش"}
                  </button>
                </div>
              </div>
            </div>
          </div>
        ) : (
          <div className="space-y-4 pt-2 border-t border-slate-200 dark:border-slate-800">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              {includeReviewed ? (
                <label className="space-y-1">
                  <span className="block text-slate-500">شماره بسته جهت بازبررسی</span>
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
                    {formatNumber(manualBatch?.totalProducts ?? stats?.unreviewedCount ?? 0, numeralStyle)}{" "}
                    واجد شرایط)
                  </div>
                </div>
              )}

              <label className="space-y-1">
                <span className="block text-slate-500">تعداد محصولات این اجرا</span>
                <select
                  disabled={isRunningAPI}
                  value={
                    includeReviewed && (apiBatchSize === 0 || apiBatchSize > 2000)
                      ? 500
                      : apiBatchSize
                  }
                  onChange={(e) => {
                    const nextVal = Number(e.target.value);
                    setApiBatchSize(nextVal);
                    if (nextVal === 0 || nextVal >= 1000) {
                      setApiAutoApply(true);
                    }
                  }}
                  className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value={50}>۵۰ محصول بعدی</option>
                  <option value={100}>۱۰۰ محصول بعدی</option>
                  <option value={200}>۲۰۰ محصول بعدی</option>
                  <option value={500}>۵۰۰ محصول بعدی (پیشنهادی)</option>
                  <option value={1000}>۱,۰۰۰ محصول بعدی</option>
                  <option value={2000}>۲,۰۰۰ محصول بعدی</option>
                  {!includeReviewed && (
                    <option value={0}>
                      کل محصولات باقی‌مانده یکجا (
                      {formatNumber(
                        manualBatch?.totalProducts ?? stats?.unreviewedCount ?? 0,
                        numeralStyle
                      )}{" "}
                      محصول — ارسال ۵۰ تا ۵۰ تا)
                    </option>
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
                  <option value={50}>۵۰ محصول (پیشنهادی — متعادل)</option>
                  <option value={100}>۱۰۰ محصول (سریع‌تر)</option>
                </select>
              </label>

              <label className="flex items-center gap-2 p-2.5 rounded-xl border border-teal-500/30 bg-teal-500/5 cursor-pointer self-end">
                <input
                  type="checkbox"
                  disabled={isRunningAPI}
                  checked={apiAutoApply}
                  onChange={(e) => setApiAutoApply(e.target.checked)}
                  className="rounded border-slate-300 text-teal-600"
                />
                <span className="text-[11px] font-semibold text-teal-800 dark:text-teal-300">
                  ذخیره فوری هر تکه در پس‌زمینه
                </span>
              </label>
            </div>

            {apiAutoApply && (
              <label className="inline-flex items-center gap-2 px-3 py-2 rounded-xl border border-emerald-500/30 bg-emerald-500/5 cursor-pointer">
                <input
                  type="checkbox"
                  disabled={isRunningAPI}
                  checked={autoCreateNew90}
                  onChange={(e) => setAutoCreateNew90(e.target.checked)}
                  className="rounded border-slate-300 text-emerald-600"
                />
                <span className="text-[11px] font-semibold text-emerald-800 dark:text-emerald-300">
                  ایجاد خودکار دسته‌ها و برندهای جدید با اطمینان ≥ ۹۰٪ و اتصال مستقیم به محصولات (پیشنهادی برای کاتالوگ جدید)
                </span>
              </label>
            )}

            {(isRunningAPI || (apiProgress && apiProgress.status !== "idle" && apiProgress.totalTarget > 0)) && (
              <div
                className={`p-4 rounded-xl border space-y-2.5 ${
                  isRunningAPI
                    ? "border-sky-500/40 bg-sky-500/10"
                    : apiProgress?.status === "paused"
                    ? "border-amber-500/40 bg-amber-500/10"
                    : apiProgress?.status === "failed"
                    ? "border-rose-500/40 bg-rose-500/10"
                    : "border-emerald-500/40 bg-emerald-500/10"
                }`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="space-y-0.5">
                    <div className="font-bold">
                      {isRunningAPI && apiProgress && apiProgress.totalTarget > 0
                        ? `در حال اجرای پس‌زمینه: تکه ${formatNumber(apiProgress.currentChunk, numeralStyle)} از ${formatNumber(apiProgress.totalChunks, numeralStyle)} — ${formatNumber(apiProgress.scannedSoFar, numeralStyle)} از ${formatNumber(apiProgress.totalTarget, numeralStyle)} محصول`
                        : isRunningAPI
                        ? "در حال آماده‌سازی لیست محصولات و ارسال تکه اول به هوش مصنوعی..."
                        : apiProgress?.status === "paused"
                        ? `متوقف‌شده در تکه ${formatNumber(apiProgress.currentChunk, numeralStyle)} از ${formatNumber(apiProgress.totalChunks, numeralStyle)} (${formatNumber(apiProgress.scannedSoFar, numeralStyle)} محصول ذخیره شد)`
                        : apiProgress?.status === "failed"
                        ? "اجرای دسته‌بندی با خطا متوقف شد"
                        : `تکمیل شد (${formatNumber(apiProgress?.scannedSoFar ?? 0, numeralStyle)} محصول بررسی شد)`}
                    </div>
                    {apiProgress?.lastMessage && (
                      <div className="text-[11px] text-slate-600 dark:text-slate-300">
                        {apiProgress.lastMessage}
                      </div>
                    )}
                  </div>

                  <div className="flex items-center gap-2">
                    {isRunningAPI ? (
                      <button
                        type="button"
                        disabled={apiProgress?.cancelRequested}
                        onClick={handleStopAPI}
                        className="px-3.5 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white text-[11px] font-semibold disabled:opacity-50"
                      >
                        {apiProgress?.cancelRequested
                          ? "در حال توقف امن..."
                          : "توقف موقت (Stop)"}
                      </button>
                    ) : (
                      (apiProgress?.status === "paused" ||
                        apiProgress?.status === "failed" ||
                        (manualBatch?.totalProducts ?? 0) > 0) && (
                        <button
                          type="button"
                          disabled={
                            !includeReviewed &&
                            manualBatch !== null &&
                            manualBatch.totalProducts === 0
                          }
                          onClick={handleRunAPI}
                          className="px-3.5 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white text-[11px] font-semibold disabled:opacity-40"
                        >
                          ادامه بررسی از محصولات باقی‌مانده (
                          {formatNumber(
                            manualBatch?.totalProducts ?? stats?.unreviewedCount ?? 0,
                            numeralStyle
                          )}{" "}
                          محصول)
                        </button>
                      )
                    )}
                  </div>
                </div>

                {apiProgress && apiProgress.totalTarget > 0 && (
                  <>
                    <div className="w-full h-2.5 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                      <div
                        className={`h-full transition-all duration-300 ${
                          apiProgress.status === "paused"
                            ? "bg-amber-500"
                            : apiProgress.status === "failed"
                            ? "bg-rose-500"
                            : "bg-teal-500"
                        }`}
                        style={{
                          width: `${Math.min(
                            100,
                            Math.round((apiProgress.scannedSoFar / apiProgress.totalTarget) * 100)
                          )}%`,
                        }}
                      />
                    </div>
                    <div className="flex flex-wrap items-center gap-3 text-[11px] text-slate-600 dark:text-slate-300">
                      <span className="text-teal-700 dark:text-teal-300">
                        دسته‌های فعال در پرامپت:{" "}
                        <strong>
                          {formatNumber(apiProgress.activeCategoriesCount, numeralStyle)} دسته
                        </strong>
                      </span>
                      <span>
                        • دسته‌های جدید ساخته‌شده:{" "}
                        <strong>
                          {formatNumber(apiProgress.createdCategoriesSoFar, numeralStyle)}
                        </strong>
                      </span>
                      <span>
                        • محصولات دسته‌بندی‌شده:{" "}
                        <strong>{formatNumber(apiProgress.autoAppliedSoFar, numeralStyle)}</strong>
                      </span>
                      <span>
                        • صف بررسی دستی:{" "}
                        <strong>{formatNumber(apiProgress.queuedReviewSoFar, numeralStyle)}</strong>
                      </span>
                      {apiProgress.failedChunksSoFar > 0 && (
                        <span className="text-rose-600 dark:text-rose-400">
                          • تکه دارای خطا:{" "}
                          <strong>
                            {formatNumber(apiProgress.failedChunksSoFar, numeralStyle)}
                          </strong>
                        </span>
                      )}
                      <span>
                        • توکن:{" "}
                        <strong>{formatNumber(apiProgress.totalTokens, numeralStyle)}</strong>
                      </span>
                      <span>
                        • هزینه: <strong>${apiProgress.totalCostUsd.toFixed(5)}</strong>
                      </span>
                    </div>
                  </>
                )}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3 p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-[11px] text-slate-500 leading-5">
                محصولات در تکه‌های {formatNumber(apiChunkSize, numeralStyle)}تایی ارسال می‌شوند و در ابتدای هر تکه، تمام دسته‌بندی‌های قبلی + دسته‌های جدیدِ ساخته‌شده در تکه‌های قبل به هوش مصنوعی داده می‌شوند تا از ساخت دسته‌های تکراری جلوگیری شود.
              </div>
              <button
                type="button"
                disabled={
                  isRunningAPI ||
                  (!includeReviewed &&
                    manualBatch !== null &&
                    manualBatch.totalProducts === 0)
                }
                onClick={handleRunAPI}
                className="px-5 py-2.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold shrink-0 disabled:opacity-40"
              >
                {isRunningAPI
                  ? "در حال دسته‌بندی و برندگذاری با API..."
                  : apiBatchSize === 0 && !includeReviewed
                  ? `شروع دسته‌بندی کل باقی‌مانده‌ها (${formatNumber(
                      manualBatch?.totalProducts ?? stats?.unreviewedCount ?? 0,
                      numeralStyle
                    )} محصول)`
                  : "شروع دسته‌بندی و برندگذاری با API"}
              </button>
            </div>
          </div>
        )}
      </section>

      {/* بخش پیش‌نمایش و اعمال نهایی */}
      {preview && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="p-4 border-b border-slate-200 dark:border-slate-800 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h4 className="text-sm font-bold">
                    پیش‌نمایش ({formatNumber(editableItems.length, numeralStyle)} محصول)
                  </h4>
                  <StatusBadge
                    label={`آماده اعمال ≥۹۰٪: ${formatNumber(preview.autoApplyReadyCount, numeralStyle)}`}
                    tone="success"
                    dot
                  />
                  <StatusBadge
                    label={`نیازمند بررسی دستی: ${formatNumber(preview.manualReviewCount, numeralStyle)}`}
                    tone={preview.manualReviewCount > 0 ? "warning" : "neutral"}
                  />
                  {preview.newBrandsToCreate.length > 0 && (
                    <StatusBadge
                      label={`${formatNumber(preview.newBrandsToCreate.length, numeralStyle)} برند جدید`}
                      tone="info"
                    />
                  )}
                  {preview.mode === "api" && (
                    <StatusBadge
                      label={`${formatNumber(preview.totalTokens, numeralStyle)} توکن • $${preview.totalCostUsd.toFixed(5)}`}
                      tone="info"
                    />
                  )}
                </div>
                <p className="text-[11px] text-slate-500">
                  می‌توانید دسته اصلی و برند هر ردیف را ویرایش کنید، یا با دکمه تفکیک هوشمند موارد ≥۹۰٪ را اعمال و بقیه را به صف بررسی دستی بفرستید.
                </p>
              </div>

              {preview.autoAppliedCount === 0 && preview.queuedProposalsCount === 0 && editableItems.length > 0 && (
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    disabled={isApplying}
                    onClick={handleSmartSplitApplyAndQueue}
                    className="px-3.5 py-2 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white font-semibold disabled:opacity-40"
                  >
                    اعمال ≥۹۰٪ ({formatNumber(preview.autoApplyReadyCount, numeralStyle)}) + صف دستی ({formatNumber(preview.manualReviewCount, numeralStyle)})
                  </button>
                  <button
                    type="button"
                    disabled={isApplying || selectedProductIds.length === 0}
                    onClick={handleApplySelected}
                    className="px-3.5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
                  >
                    {isApplying
                      ? "در حال ذخیره..."
                      : `اعمال مستقیم انتخاب‌شده‌ها (${formatNumber(selectedProductIds.length, numeralStyle)})`}
                  </button>
                </div>
              )}
            </div>
          </div>

          {preview.warnings.length > 0 && (
            <div className="px-4 py-3 bg-amber-500/10 border-b border-amber-500/20 text-amber-800 dark:text-amber-200 space-y-1">
              {preview.warnings.map((w, i) => (
                <div key={i}>• {w}</div>
              ))}
            </div>
          )}

          <div className="overflow-x-auto max-h-[460px] overflow-y-auto">
            <table className="w-full text-right border-collapse">
              <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  {preview.autoAppliedCount === 0 && preview.queuedProposalsCount === 0 && (
                    <th className="px-3 py-3 w-10">
                      <input
                        type="checkbox"
                        checked={allSelected}
                        onChange={() =>
                          setSelectedProductIds(
                            allSelected ? [] : editableItems.map((it) => it.productId)
                          )
                        }
                        className="rounded border-slate-300 text-teal-600"
                      />
                    </th>
                  )}
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">شناسه</th>
                  <th className="px-3 py-3 font-semibold">محصول</th>
                  <th className="px-3 py-3 font-semibold">دسته اصلی + فرعی</th>
                  <th className="px-3 py-3 font-semibold">برند پیشنهادی</th>
                  <th className="px-3 py-3 font-semibold whitespace-nowrap">اطمینان</th>
                  <th className="px-3 py-3 font-semibold">وضعیت / دلیل AI</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {editableItems.map((it) => {
                  const checked = selectedProductIds.includes(it.productId);
                  return (
                    <tr
                      key={it.productId}
                      className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                        !checked && preview.autoAppliedCount === 0 && preview.queuedProposalsCount === 0
                          ? "opacity-50"
                          : ""
                      }`}
                    >
                      {preview.autoAppliedCount === 0 && preview.queuedProposalsCount === 0 && (
                        <td className="px-3 py-2">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleSelectItem(it.productId)}
                            className="rounded border-slate-300 text-teal-600"
                          />
                        </td>
                      )}
                      <td className="px-3 py-2 font-mono text-slate-500 whitespace-nowrap">
                        #{formatNumber(it.productId, numeralStyle)}
                      </td>
                      <td className="px-3 py-2 max-w-[220px]">
                        <div className="font-medium truncate" title={it.productName}>
                          {it.productName}
                        </div>
                        <div className="text-[10px] text-slate-400">
                          فعلی: {it.currentCategory || "بدون دسته"} • {it.brand || "بدون برند"}
                        </div>
                      </td>
                      <td className="px-3 py-2 space-y-1">
                        <input
                          type="text"
                          value={it.targetCategory}
                          onChange={(e) =>
                            updateItemField(it.productId, { targetCategory: e.target.value })
                          }
                          className="w-full min-w-[150px] px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                        />
                        {it.secondaryCategories.length > 0 && (
                          <div className="flex flex-wrap gap-1">
                            {it.secondaryCategories.map((sc) => (
                              <span
                                key={sc}
                                className="px-1.5 py-0.5 rounded bg-sky-500/10 text-sky-700 dark:text-sky-300 text-[10px]"
                              >
                                + {sc}
                              </span>
                            ))}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-2">
                        <input
                          type="text"
                          value={it.targetBrand}
                          placeholder="—"
                          onChange={(e) =>
                            updateItemField(it.productId, { targetBrand: e.target.value })
                          }
                          className="w-full min-w-[110px] px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                        />
                        {it.isNewBrand && (
                          <span className="inline-block mt-0.5 text-[10px] text-amber-600 dark:text-amber-400">
                            برند جدید
                          </span>
                        )}
                      </td>
                      <td className="px-3 py-2 whitespace-nowrap font-mono text-[11px]">
                        <div>دسته: {formatConfidence(it.categoryConfidence, numeralStyle)}</div>
                        {it.targetBrand && (
                          <div className="text-slate-500">
                            برند: {formatConfidence(it.brandConfidence, numeralStyle)}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-2 max-w-[240px]">
                        <StatusBadge
                          label={it.autoApplyEligible ? "آماده اعمال ≥۹۰٪" : "نیازمند بررسی دستی"}
                          tone={it.autoApplyEligible ? "success" : "warning"}
                        />
                        {it.reason && (
                          <div className="text-[11px] text-slate-500 mt-1 leading-4">
                            {it.reason}
                          </div>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* بخش پایین: صف بررسی دستی (< ۹۰٪) و تاریخچه تغییرات (Undo) */}
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => setBottomTab("proposals")}
              className={`px-3 py-1.5 rounded-xl font-semibold ${
                bottomTab === "proposals"
                  ? "bg-amber-500/15 text-amber-700 dark:text-amber-300 border border-amber-500/30"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
              }`}
            >
              صف بررسی دستی موارد زیر ۹۰٪ ({formatNumber(proposals.length, numeralStyle)})
            </button>
            <button
              type="button"
              onClick={() => setBottomTab("history")}
              className={`px-3 py-1.5 rounded-xl font-semibold ${
                bottomTab === "history"
                  ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
              }`}
            >
              تاریخچه تغییرات و بازگردانی / Undo ({formatNumber(history.length, numeralStyle)})
            </button>
          </div>

          {bottomTab === "proposals" && selectedProposalIds.length > 0 && (
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={isBusyQueue}
                onClick={() => handleApproveProposals(selectedProposalIds)}
                className="px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white font-medium disabled:opacity-40"
              >
                تأیید و اعمال ({formatNumber(selectedProposalIds.length, numeralStyle)})
              </button>
              <button
                type="button"
                disabled={isBusyQueue}
                onClick={() => handleRejectProposals(selectedProposalIds)}
                className="px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 font-medium disabled:opacity-40"
              >
                رد انتخاب‌شده‌ها
              </button>
            </div>
          )}
        </div>

        {bottomTab === "proposals" ? (
          proposals.length === 0 ? (
            <div className="px-6 py-8 text-center text-slate-500">
              صف بررسی دستی خالی است.
            </div>
          ) : (
            <div className="overflow-x-auto max-h-[360px] overflow-y-auto">
              <table className="w-full text-right border-collapse">
                <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-2.5 w-10 text-center">
                      <input
                        type="checkbox"
                        checked={allProposalsSelected}
                        onChange={() =>
                          setSelectedProposalIds(
                            allProposalsSelected ? [] : proposals.map((p) => p.id)
                          )
                        }
                      />
                    </th>
                    <th className="px-3 py-2.5 font-semibold">محصول</th>
                    <th className="px-3 py-2.5 font-semibold">دسته‌های پیشنهادی</th>
                    <th className="px-3 py-2.5 font-semibold">برند پیشنهادی</th>
                    <th className="px-3 py-2.5 font-semibold">اطمینان</th>
                    <th className="px-3 py-2.5 font-semibold">دلیل AI</th>
                    <th className="px-3 py-2.5 font-semibold">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {proposals.map((p) => (
                    <tr key={p.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-3 py-2.5 text-center">
                        <input
                          type="checkbox"
                          checked={selectedProposalIds.includes(p.id)}
                          onChange={() =>
                            setSelectedProposalIds((prev) =>
                              prev.includes(p.id)
                                ? prev.filter((x) => x !== p.id)
                                : [...prev, p.id]
                            )
                          }
                        />
                      </td>
                      <td className="px-3 py-2.5 font-medium max-w-[220px] truncate" title={p.productName}>
                        #{formatNumber(p.productId, numeralStyle)} — {p.productName}
                      </td>
                      <td className="px-3 py-2.5">
                        <span className="font-semibold">{p.primaryCategory || "—"}</span>
                        {p.secondaryCategories.length > 0 && (
                          <div className="text-[10px] text-sky-600 dark:text-sky-400">
                            + {p.secondaryCategories.join("، ")}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-2.5">{p.brandName || "—"}</td>
                      <td className="px-3 py-2.5 font-mono text-[11px] whitespace-nowrap">
                        <div>دسته: {formatConfidence(p.categoryConfidence, numeralStyle)}</div>
                        {p.brandName && (
                          <div className="text-slate-500">
                            برند: {formatConfidence(p.brandConfidence, numeralStyle)}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-2.5 text-slate-500 max-w-[240px]">
                        {p.reason || "—"}
                      </td>
                      <td className="px-3 py-2.5 whitespace-nowrap">
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            disabled={isBusyQueue}
                            onClick={() => handleApproveProposals([p.id])}
                            className="px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border border-emerald-500/30 text-[11px]"
                          >
                            تأیید
                          </button>
                          <button
                            type="button"
                            disabled={isBusyQueue}
                            onClick={() => handleRejectProposals([p.id])}
                            className="px-2.5 py-1 rounded-lg border border-rose-500/30 text-rose-600 dark:text-rose-400 text-[11px]"
                          >
                            رد
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        ) : history.length === 0 ? (
          <div className="px-6 py-8 text-center text-slate-500">
            هنوز تغییری در تاریخچه ثبت نشده است.
          </div>
        ) : (
          <div className="overflow-x-auto max-h-[360px] overflow-y-auto">
            <table className="w-full text-right border-collapse">
              <thead className="sticky top-0 bg-slate-50 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2.5 font-semibold">محصول</th>
                  <th className="px-3 py-2.5 font-semibold">قبل</th>
                  <th className="px-3 py-2.5 font-semibold">بعد</th>
                  <th className="px-3 py-2.5 font-semibold">منبع و زمان</th>
                  <th className="px-3 py-2.5 font-semibold">عملیات</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {history.map((h) => (
                  <tr
                    key={h.id}
                    className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                      h.isReverted ? "opacity-55" : ""
                    }`}
                  >
                    <td className="px-3 py-2.5 font-medium max-w-[200px] truncate" title={h.productName}>
                      #{formatNumber(h.productId, numeralStyle)} — {h.productName}
                    </td>
                    <td className="px-3 py-2.5 text-slate-500">
                      <div>
                        دسته:{" "}
                        {h.beforeCategories.length > 0
                          ? h.beforeCategories.map((c) => c.categoryName).join("، ")
                          : "—"}
                      </div>
                      <div className="text-[10px]">برند: {h.beforeBrandName || "—"}</div>
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="font-semibold">
                        دسته:{" "}
                        {h.afterCategories.length > 0
                          ? h.afterCategories.map((c) => c.categoryName).join("، ")
                          : "—"}
                      </div>
                      <div className="text-[10px] text-teal-600 dark:text-teal-400">
                        برند: {h.afterBrandName || "—"}
                      </div>
                    </td>
                    <td className="px-3 py-2.5 text-[11px] text-slate-500 whitespace-nowrap">
                      <div>{sourceLabel(h.source)}</div>
                      <div>{formatDateTime(h.appliedAt, numeralStyle, calendarMode)}</div>
                    </td>
                    <td className="px-3 py-2.5 whitespace-nowrap">
                      {h.isReverted ? (
                        <StatusBadge label="بازگردانی‌شده" tone="neutral" />
                      ) : (
                        <button
                          type="button"
                          disabled={isBusyQueue}
                          onClick={() => handleUndoChange(h.id)}
                          className="px-2.5 py-1 rounded-lg border border-amber-500/40 text-amber-700 dark:text-amber-300 hover:bg-amber-500/10 text-[11px] font-medium"
                        >
                          بازگردانی (Undo)
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
