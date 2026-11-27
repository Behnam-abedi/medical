import { useCallback, useEffect, useState } from "react";
import {
  cancelJob,
  getJobRecoveryReport,
  getProcessingSettings,
  getProviderGuardStats,
  listCategories,
  listJobItems,
  listJobs,
  pauseJob,
  previewJob,
  resetProviderCircuit,
  resumeJob,
  retryFailedJobItems,
  startJob,
  subscribeEvent,
  type CategoryWithCount,
  type CreateJobRequest,
  type JobItemListResult,
  type JobPreview,
  type JobProgressEvent,
  type JobRecord,
  type ProviderGuardStats,
  type RecoveryReport,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";

interface JobsPageProps {
  onDatabaseChanged: () => void;
}

type PipelineJobType = "local_catalog_prep" | "market_data_fetch" | "demand_scoring";

const JOB_STATUS_META: Record<string, { label: string; tone: BadgeTone }> = {
  pending: { label: "در صف انتظار", tone: "info" },
  running: { label: "در حال اجرا", tone: "warning" },
  completed: { label: "تکمیل‌شده", tone: "success" },
  partially_completed: { label: "تکمیل ناقص", tone: "warning" },
  failed: { label: "ناموفق", tone: "danger" },
  paused: { label: "متوقف‌شده (قابل ادامه)", tone: "info" },
  cancelled: { label: "لغوشده", tone: "neutral" },
  retry_scheduled: { label: "در صف Retry", tone: "warning" },
};

export function JobsPage({ onDatabaseChanged }: JobsPageProps) {
  const { numeralStyle, addToast } = useUI();

  const [jobs, setJobs] = useState<JobRecord[]>([]);
  const [categories, setCategories] = useState<CategoryWithCount[]>([]);
  const [recovery, setRecovery] = useState<RecoveryReport | null>(null);
  const [guardStats, setGuardStats] = useState<ProviderGuardStats[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  // فرم شروع دستی پردازش
  const [jobType, setJobType] = useState<PipelineJobType>("market_data_fetch");
  const [scopeType, setScopeType] = useState<CreateJobRequest["scopeType"]>("unprocessed");
  const [selectedCatIds, setSelectedCatIds] = useState<number[]>([]);
  const [workerCount, setWorkerCount] = useState(4);
  const [rateLimitPerSec, setRateLimitPerSec] = useState(2);
  const [maxRetries, setMaxRetries] = useState(3);

  // تنظیمات خط لوله مرحله ۲ (Deduplication + Provider)
  const [language, setLanguage] = useState<"all" | "fa" | "en">("all");
  const [cacheTtlHours, setCacheTtlHours] = useState(720);
  const [maxKeywordsPerProduct, setMaxKeywordsPerProduct] = useState(6);

  const [previewData, setPreviewData] = useState<JobPreview | null>(null);
  const [isPreviewing, setIsPreviewing] = useState(false);
  const [isStarting, setIsStarting] = useState(false);

  const [cancelTargetId, setCancelTargetId] = useState<number | null>(null);

  const [inspectJob, setInspectJob] = useState<JobRecord | null>(null);
  const [itemsStatusFilter, setItemsStatusFilter] = useState("all");
  const [itemsPage, setItemsPage] = useState(1);
  const [itemsData, setItemsData] = useState<JobItemListResult | null>(null);

  const loadGuardStats = useCallback(async () => {
    try {
      const stats = await getProviderGuardStats();
      setGuardStats(stats);
    } catch {
      // در صورت خطا خالی می‌ماند
    }
  }, []);

  const loadInitial = useCallback(async () => {
    setIsLoading(true);
    try {
      const [jobList, cats, rec, cfg, stats] = await Promise.all([
        listJobs(50),
        listCategories(),
        getJobRecoveryReport(),
        getProcessingSettings(),
        getProviderGuardStats(),
      ]);
      setJobs(jobList);
      setCategories(cats);
      setRecovery(rec);
      setWorkerCount(cfg.workerCount);
      setRateLimitPerSec(cfg.rateLimitPerSec);
      setMaxRetries(cfg.maxRetries);
      setGuardStats(stats);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری مدیریت پردازش‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadInitial();
  }, [loadInitial]);

  useEffect(() => {
    const unsubscribe = subscribeEvent<JobProgressEvent>("jobs:progress", (evt) => {
      setJobs((prev) => {
        const idx = prev.findIndex((j) => j.id === evt.job.id);
        if (idx === -1) {
          return [evt.job, ...prev];
        }
        const next = [...prev];
        next[idx] = evt.job;
        return next;
      });
      loadGuardStats();
      if (
        evt.job.status === "completed" ||
        evt.job.status === "paused" ||
        evt.job.status === "cancelled" ||
        evt.job.status === "partially_completed" ||
        evt.job.status === "failed"
      ) {
        onDatabaseChanged();
      }
    });
    return () => unsubscribe();
  }, [onDatabaseChanged, loadGuardStats]);

  const loadJobItemsList = useCallback(async () => {
    if (!inspectJob) return;
    try {
      const res = await listJobItems(inspectJob.id, itemsStatusFilter, itemsPage, 25);
      setItemsData(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن اقلام صف",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  }, [inspectJob, itemsStatusFilter, itemsPage, addToast]);

  useEffect(() => {
    loadJobItemsList();
  }, [loadJobItemsList]);

  const buildRequest = (): CreateJobRequest => {
    if (jobType === "market_data_fetch") {
      return {
        title: "",
        jobType: "market_data_fetch",
        scopeType,
        productIds: [],
        categoryIds: selectedCatIds,
        workerCount,
        rateLimitPerSec,
        maxRetries,
        stages: [
          "catalog_validate",
          "keyword_extract",
          "keyword_metrics_fetch",
          "demand_score_calc",
        ],
        providerId: "google_ads",
        geoScope: language === "all" ? "Global-All" : "Global-FA",
        language,
        cacheTtlHours,
        maxKeywordsPerProduct,
      };
    }

    if (jobType === "demand_scoring") {
      return {
        title: "",
        jobType: "demand_scoring",
        scopeType,
        productIds: [],
        categoryIds: selectedCatIds,
        workerCount,
        rateLimitPerSec: 0,
        maxRetries,
        stages: ["demand_score_calc"],
      };
    }

    return {
      title: "",
      jobType: "local_catalog_prep",
      scopeType,
      productIds: [],
      categoryIds: selectedCatIds,
      workerCount,
      rateLimitPerSec,
      maxRetries,
      stages: ["catalog_validate", "keyword_extract"],
    };
  };

  const handlePreview = async () => {
    setIsPreviewing(true);
    setPreviewData(null);
    try {
      const p = await previewJob(buildRequest());
      setPreviewData(p);
    } catch (err: unknown) {
      addToast({
        title: "خطا در محاسبه پیش‌نمایش صف",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsPreviewing(false);
    }
  };

  const handleConfirmStart = async () => {
    if (!previewData || previewData.targetCount === 0) return;
    setIsStarting(true);
    try {
      const created = await startJob(buildRequest());
      setPreviewData(null);
      setJobs((prev) => [created, ...prev.filter((j) => j.id !== created.id)]);
      addToast({
        title: `پردازش #${formatNumber(created.id, numeralStyle)} شروع شد`,
        description: `${formatNumber(created.totalItems, numeralStyle)} محصول در صف با ${formatNumber(created.workerCount, numeralStyle)} Worker`,
        tone: "success",
      });
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در شروع پردازش",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsStarting(false);
    }
  };

  const handleResetCircuit = async (providerId: string) => {
    try {
      await resetProviderCircuit(providerId);
      addToast({
        title: `Circuit Breaker منبع ${providerId} بازنشانی شد`,
        tone: "success",
      });
      await loadGuardStats();
    } catch (err: unknown) {
      addToast({
        title: "خطا در بازنشانی Circuit Breaker",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handlePause = async (id: number) => {
    try {
      const updated = await pauseJob(id);
      setJobs((prev) => prev.map((j) => (j.id === id ? updated : j)));
      addToast({
        title: `پردازش #${formatNumber(id, numeralStyle)} متوقف (Paused) شد`,
        tone: "info",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در توقف پردازش",
        description: err instanceof Error ? err.message : "",
        tone: "error",
      });
    }
  };

  const handleResume = async (id: number) => {
    try {
      const updated = await resumeJob(id);
      setJobs((prev) => prev.map((j) => (j.id === id ? updated : j)));
      addToast({
        title: `ادامه پردازش #${formatNumber(id, numeralStyle)} از مرحله باقی‌مانده شروع شد`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در ادامه پردازش",
        description: err instanceof Error ? err.message : "",
        tone: "error",
      });
    }
  };

  const handleConfirmCancel = async () => {
    if (!cancelTargetId) return;
    const id = cancelTargetId;
    setCancelTargetId(null);
    try {
      const updated = await cancelJob(id);
      setJobs((prev) => prev.map((j) => (j.id === id ? updated : j)));
      addToast({
        title: `پردازش #${formatNumber(id, numeralStyle)} لغو شد`,
        description: "اقلام تکمیل‌شده قبلی حفظ شده‌اند.",
        tone: "warning",
      });
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در لغو پردازش",
        description: err instanceof Error ? err.message : "",
        tone: "error",
      });
    }
  };

  const handleRetryFailed = async (id: number) => {
    try {
      const updated = await retryFailedJobItems(id);
      setJobs((prev) => prev.map((j) => (j.id === id ? updated : j)));
      addToast({
        title: `تلاش مجدد برای اقلام ناموفق پردازش #${formatNumber(id, numeralStyle)} آغاز شد`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در تلاش مجدد",
        description: err instanceof Error ? err.message : "",
        tone: "error",
      });
    }
  };

  const toggleCategory = (catId: number) => {
    setSelectedCatIds((prev) =>
      prev.includes(catId) ? prev.filter((id) => id !== catId) : [...prev, catId]
    );
    setPreviewData(null);
  };

  const pausedRecoverableJobs = jobs.filter(
    (j) => j.status === "paused" || j.status === "pending"
  );

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      {recovery && (recovery.recoveredJobs > 0 || pausedRecoverableJobs.length > 0) && (
        <section className="rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4 flex flex-wrap items-center justify-between gap-3 text-xs">
          <div className="space-y-0.5 text-amber-800 dark:text-amber-200">
            <div className="font-bold">
              {formatNumber(pausedRecoverableJobs.length, numeralStyle)} صف پردازش ناتمام و قابل ادامه در دیتابیس وجود دارد
            </div>
            <div>
              مطابق قوانین سیستم، هیچ پردازشی به‌صورت خودکار اجرا نمی‌شود؛ برای ادامه دقیق از محصولات باقی‌مانده روی «ادامه (Resume)» کلیک کنید.
            </div>
          </div>
          {pausedRecoverableJobs[0] && (
            <button
              type="button"
              onClick={() => handleResume(pausedRecoverableJobs[0].id)}
              className="px-4 py-2 rounded-xl bg-amber-600 hover:bg-amber-700 text-white font-medium"
            >
              ادامه آخرین صف ناتمام (#{formatNumber(pausedRecoverableJobs[0].id, numeralStyle)})
            </button>
          )}
        </section>
      )}

      {guardStats.length > 0 && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-bold">
              پایش زنده کنترل نرخ، صرفه‌جویی Deduplication و Circuit Breaker منابع
            </h3>
            <StatusBadge label="ایزوله‌سازی خطای Providerها فعال" tone="info" dot />
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            {guardStats.map((st) => (
              <div
                key={st.providerId}
                className="p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-2"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-mono font-bold" dir="ltr">
                    {st.providerId}
                  </span>
                  <div className="flex items-center gap-2">
                    <StatusBadge
                      label={st.circuitOpen ? "Circuit Breaker باز (متوقف)" : "سالم و آماده"}
                      tone={st.circuitOpen ? "danger" : "success"}
                      dot
                    />
                    {st.circuitOpen && (
                      <button
                        type="button"
                        onClick={() => handleResetCircuit(st.providerId)}
                        className="px-2.5 py-1 rounded-lg bg-amber-600 text-white text-[11px]"
                      >
                        بازنشانی Circuit
                      </button>
                    )}
                  </div>
                </div>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11px]">
                  <div>
                    تماس API: <strong>{formatNumber(st.totalApiCalls, numeralStyle)}</strong>
                  </div>
                  <div className="text-emerald-600 dark:text-emerald-400">
                    صرفه‌جویی Dedup:{" "}
                    <strong>{formatNumber(st.deduplicatedSkipped, numeralStyle)}</strong>
                  </div>
                  <div className="text-amber-600 dark:text-amber-400">
                    برخورد 429: <strong>{formatNumber(st.rateLimitHits, numeralStyle)}</strong>
                  </div>
                  <div className="text-rose-600 dark:text-rose-400">
                    خطا: <strong>{formatNumber(st.failedCalls, numeralStyle)}</strong>
                  </div>
                </div>
                {st.circuitOpen && st.circuitReason && (
                  <div className="text-[11px] text-rose-600 dark:text-rose-400">
                    علت توقف خودکار: {st.circuitReason}
                  </div>
                )}
              </div>
            ))}
          </div>
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 dark:border-slate-800 pb-4">
          <div>
            <div className="flex flex-wrap items-center gap-2.5">
              <h2 className="text-base font-bold">شروع دستی پردازش و مدیریت Worker Pool</h2>
              <StatusBadge label="Deduplication مشترک + Checkpoint پایدار" tone="success" dot />
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-1">
              می‌توانید مراحل آفلاین (نرمال‌سازی و استخراج ۱۲گانه کلیدواژه)، خط لوله کامل دریافت داده بازار و امتیازدهی، یا محاسبه مستقل Demand Score را به‌صورت دستی اجرا کنید.
            </p>
          </div>
          <button
            type="button"
            disabled={isLoading}
            onClick={loadInitial}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl text-xs border border-slate-200 dark:border-slate-700"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-5 gap-3 text-xs">
          <div className="space-y-1">
            <label className="block text-slate-500">نوع خط لوله پردازش</label>
            <select
              value={jobType}
              onChange={(e) => {
                setJobType(e.target.value as PipelineJobType);
                setPreviewData(null);
              }}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value="local_catalog_prep">
                آفلاین: اعتبارسنجی + استخراج ۱۲گانه کلیدواژه
              </option>
              <option value="market_data_fetch">
                کامل مرحله ۲: استخراج + Google Ads + محاسبه امتیاز تقاضا
              </option>
              <option value="demand_scoring">
                امتیازدهی پایه: محاسبه Demand Score و Data Confidence روی داده‌های موجود
              </option>
            </select>
          </div>

          <div className="space-y-1">
            <label className="block text-slate-500">محدوده بروزرسانی دستی</label>
            <select
              value={scopeType}
              onChange={(e) => {
                setScopeType(e.target.value as CreateJobRequest["scopeType"]);
                setPreviewData(null);
              }}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value="unprocessed">محصولات پردازش‌نشده و ناتمام</option>
              <option value="all">Update All Products (همه محصولات)</option>
              <option value="categories">Update Selected Categories (دسته‌بندی انتخابی)</option>
              <option value="retry_failed">Retry Failed Products (محصولات ناموفق)</option>
            </select>
          </div>

          <div className="space-y-1">
            <label className="block text-slate-500">تعداد Workerهای موازی (۱ تا ۳۲)</label>
            <input
              type="number"
              min={1}
              max={32}
              value={workerCount}
              onChange={(e) => {
                setWorkerCount(Math.max(1, Math.min(32, Number(e.target.value) || 1)));
                setPreviewData(null);
              }}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>

          <div className="space-y-1">
            <label className="block text-slate-500">سقف نرخ (درخواست/ثانیه)</label>
            <input
              type="number"
              min={0}
              max={1000}
              disabled={jobType === "demand_scoring"}
              value={jobType === "demand_scoring" ? 0 : rateLimitPerSec}
              onChange={(e) => {
                setRateLimitPerSec(Math.max(0, Number(e.target.value) || 0));
                setPreviewData(null);
              }}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 disabled:opacity-50"
            />
          </div>

          <div className="space-y-1">
            <label className="block text-slate-500">حداکثر Retry</label>
            <input
              type="number"
              min={0}
              max={10}
              value={maxRetries}
              onChange={(e) => {
                setMaxRetries(Math.max(0, Math.min(10, Number(e.target.value) || 0)));
                setPreviewData(null);
              }}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        {jobType === "market_data_fetch" && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3 p-3.5 rounded-xl border border-sky-500/30 bg-sky-500/5 text-xs">
            <div className="space-y-1">
              <label className="block text-slate-600 dark:text-slate-300 font-medium">
                محدوده جغرافیایی و زبان Google Ads
              </label>
              <select
                value={language}
                onChange={(e) => {
                  setLanguage(e.target.value as "all" | "fa" | "en");
                  setPreviewData(null);
                }}
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900"
              >
                <option value="all">Global-All (همه مکان‌ها + همه زبان‌ها — پیشنهادی)</option>
                <option value="fa">Global-FA (همه مکان‌ها + زبان فارسی)</option>
                <option value="en">Global-EN (همه مکان‌ها + انگلیسی)</option>
              </select>
            </div>

            <div className="space-y-1">
              <label className="block text-slate-600 dark:text-slate-300 font-medium">
                اعتبار کش Deduplication (ساعت)
              </label>
              <input
                type="number"
                min={0}
                max={4320}
                value={cacheTtlHours}
                onChange={(e) => {
                  setCacheTtlHours(Math.max(0, Number(e.target.value) || 0));
                  setPreviewData(null);
                }}
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900"
              />
            </div>

            <div className="space-y-1">
              <label className="block text-slate-600 dark:text-slate-300 font-medium">
                حداکثر کلیدواژه ارسالی هر محصول (۱ تا ۲۵)
              </label>
              <input
                type="number"
                min={1}
                max={25}
                value={maxKeywordsPerProduct}
                onChange={(e) => {
                  setMaxKeywordsPerProduct(
                    Math.max(1, Math.min(25, Number(e.target.value) || 1))
                  );
                  setPreviewData(null);
                }}
                className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900"
              />
            </div>
          </div>
        )}

        {scopeType === "categories" && (
          <div className="p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 space-y-2 text-xs">
            <div className="font-semibold">انتخاب دسته‌بندی‌ها:</div>
            {categories.length === 0 ? (
              <div className="text-slate-500">هنوز دسته‌بندی ثبت نشده است.</div>
            ) : (
              <div className="flex flex-wrap gap-2">
                {categories.map((cat) => {
                  const active = selectedCatIds.includes(cat.id);
                  return (
                    <button
                      key={cat.id}
                      type="button"
                      onClick={() => toggleCategory(cat.id)}
                      className={`px-3 py-1.5 rounded-lg border text-xs ${
                        active
                          ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300"
                          : "border-slate-300 dark:border-slate-700"
                      }`}
                    >
                      {cat.name} ({formatNumber(cat.productCount, numeralStyle)})
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3 pt-2">
          <button
            type="button"
            disabled={isPreviewing}
            onClick={handlePreview}
            className="px-4 py-2 rounded-xl text-xs font-medium border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 hover:bg-teal-500/20 disabled:opacity-50"
          >
            {isPreviewing
              ? "در حال محاسبه پیش‌نمایش..."
              : "۱. پیش‌نمایش تعداد محصولات و جزئیات قبل از شروع"}
          </button>

          {previewData && (
            <div className="flex-1 min-w-[280px] rounded-xl border border-teal-500/40 bg-teal-500/5 p-3.5 flex flex-wrap items-center justify-between gap-3 text-xs">
              <div className="space-y-1">
                <div className="font-bold text-teal-700 dark:text-teal-300">
                  پیش‌نمایش آماده: {formatNumber(previewData.targetCount, numeralStyle)} محصول (
                  {previewData.scopeSummary})
                </div>
                <div className="text-slate-600 dark:text-slate-400">
                  مراحل: <code dir="ltr">{previewData.stages.join(" → ")}</code>
                  {previewData.geoScope ? ` • ${previewData.geoScope}` : ""} •{" "}
                  {formatNumber(previewData.workerCount, numeralStyle)} Worker
                </div>
              </div>

              <button
                type="button"
                disabled={isStarting || previewData.targetCount === 0}
                onClick={handleConfirmStart}
                className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
              >
                {isStarting ? "در حال ساخت صف..." : "۲. تأیید و شروع پردازش"}
              </button>
            </div>
          )}
        </div>
      </section>

      <section className="space-y-3">
        <h3 className="text-sm font-bold px-1">
          تاریخچه و وضعیت زنده صف‌های پردازش ({formatNumber(jobs.length, numeralStyle)})
        </h3>

        {jobs.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-10 text-center text-xs text-slate-500">
            هنوز صف پردازشی ایجاد نشده است. از بخش بالا یک پیش‌نمایش بگیرید و به‌صورت دستی شروع کنید.
          </div>
        ) : (
          jobs.map((job) => {
            const meta = JOB_STATUS_META[job.status] ?? {
              label: job.status,
              tone: "neutral" as BadgeTone,
            };
            const doneCount = job.completedItems + job.failedItems + job.partialItems;
            const pct =
              job.totalItems > 0
                ? Math.min(100, Math.round((doneCount / job.totalItems) * 1000) / 10)
                : 0;

            return (
              <div
                key={job.id}
                className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs"
              >
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-slate-400">
                        #{formatNumber(job.id, numeralStyle)}
                      </span>
                      <span className="font-bold text-sm">{job.title}</span>
                      <StatusBadge label={meta.label} tone={meta.tone} dot />
                    </div>
                    <div className="text-[11px] text-slate-500 flex flex-wrap gap-4">
                      <span>ایجاد: {formatDateTime(job.createdAt, numeralStyle)}</span>
                      <span>Workerها: {formatNumber(job.workerCount, numeralStyle)}</span>
                      {job.finishedAt && (
                        <span>پایان: {formatDateTime(job.finishedAt, numeralStyle)}</span>
                      )}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    {job.status === "running" && (
                      <button
                        type="button"
                        onClick={() => handlePause(job.id)}
                        className="px-3 py-1.5 rounded-xl bg-amber-600 hover:bg-amber-700 text-white font-medium"
                      >
                        توقف (Pause)
                      </button>
                    )}

                    {(job.status === "paused" || job.status === "pending") && (
                      <button
                        type="button"
                        onClick={() => handleResume(job.id)}
                        className="px-3 py-1.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium"
                      >
                        ادامه (Resume)
                      </button>
                    )}

                    {(job.failedItems > 0 || job.partialItems > 0) &&
                      job.status !== "running" && (
                        <button
                          type="button"
                          onClick={() => handleRetryFailed(job.id)}
                          className="px-3 py-1.5 rounded-xl border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10"
                        >
                          Retry موارد ناموفق
                        </button>
                      )}

                    {(job.status === "running" ||
                      job.status === "paused" ||
                      job.status === "pending") && (
                      <button
                        type="button"
                        onClick={() => setCancelTargetId(job.id)}
                        className="px-3 py-1.5 rounded-xl border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
                      >
                        لغو (Cancel)
                      </button>
                    )}

                    <button
                      type="button"
                      onClick={() => {
                        setInspectJob(job);
                        setItemsStatusFilter("all");
                        setItemsPage(1);
                      }}
                      className="px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
                    >
                      مشاهده اقلام صف
                    </button>
                  </div>
                </div>

                <div className="space-y-1.5">
                  <div className="flex items-center justify-between text-[11px]">
                    <span>
                      پیشرفت: <strong>{formatNumber(pct, numeralStyle)}٪</strong> (
                      {formatNumber(doneCount, numeralStyle)} از{" "}
                      {formatNumber(job.totalItems, numeralStyle)})
                    </span>
                    <div className="flex flex-wrap items-center gap-3">
                      <span className="text-emerald-600 dark:text-emerald-400">
                        تکمیل‌شده: {formatNumber(job.completedItems, numeralStyle)}
                      </span>
                      <span className="text-amber-600 dark:text-amber-400">
                        ناقص: {formatNumber(job.partialItems, numeralStyle)}
                      </span>
                      <span className="text-sky-600 dark:text-sky-400">
                        No Data: {formatNumber(job.noDataItems, numeralStyle)}
                      </span>
                      <span className="text-rose-600 dark:text-rose-400">
                        خطا: {formatNumber(job.failedItems, numeralStyle)}
                      </span>
                    </div>
                  </div>
                  <div className="w-full h-2.5 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                    <div
                      className={`h-full transition-all duration-300 ${
                        job.status === "failed"
                          ? "bg-rose-500"
                          : job.status === "paused"
                          ? "bg-amber-500"
                          : "bg-teal-500"
                      }`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>
              </div>
            );
          })
        )}
      </section>

      {inspectJob && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-4xl max-h-[85vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
              <div>
                <h3 className="text-sm font-bold">
                  اقلام صف #{formatNumber(inspectJob.id, numeralStyle)} — {inspectJob.title}
                </h3>
              </div>
              <div className="flex items-center gap-2">
                <select
                  value={itemsStatusFilter}
                  onChange={(e) => {
                    setItemsStatusFilter(e.target.value);
                    setItemsPage(1);
                  }}
                  className="px-2.5 py-1.5 text-xs rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="all">همه وضعیت‌ها</option>
                  <option value="pending">Pending</option>
                  <option value="running">Running</option>
                  <option value="completed">Completed</option>
                  <option value="partially_completed">Partially Completed</option>
                  <option value="failed">Failed</option>
                  <option value="retry_scheduled">Retry Scheduled</option>
                  <option value="cancelled">Cancelled</option>
                </select>
                <button
                  type="button"
                  onClick={() => setInspectJob(null)}
                  className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
                >
                  <Icon name="close" className="w-4 h-4" />
                </button>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto">
              <table className="w-full text-xs text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800 sticky top-0">
                  <tr>
                    <th className="px-3 py-2.5">محصول</th>
                    <th className="px-3 py-2.5">وضعیت</th>
                    <th className="px-3 py-2.5">مراحل تکمیل‌شده (Checkpoint)</th>
                    <th className="px-3 py-2.5">Retry</th>
                    <th className="px-3 py-2.5">آخرین پیام</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {(itemsData?.items ?? []).map((it) => {
                    const st = JOB_STATUS_META[it.status] ?? {
                      label: it.status,
                      tone: "neutral" as BadgeTone,
                    };
                    return (
                      <tr key={it.id}>
                        <td className="px-3 py-2 font-medium max-w-xs truncate">
                          #{formatNumber(it.productId, numeralStyle)} — {it.productName}
                        </td>
                        <td className="px-3 py-2 whitespace-nowrap">
                          <StatusBadge label={st.label} tone={st.tone} />
                        </td>
                        <td className="px-3 py-2 font-mono text-[11px]" dir="ltr">
                          {it.completedStagesJson}
                        </td>
                        <td className="px-3 py-2 text-center">
                          {formatNumber(it.retryCount, numeralStyle)}/
                          {formatNumber(it.maxRetries, numeralStyle)}
                        </td>
                        <td className="px-3 py-2 text-rose-500 max-w-xs truncate">
                          {it.lastErrorMessage ||
                            (it.lastErrorCode === "NO_DATA" ? "No Data" : "—")}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>

            {itemsData && itemsData.totalPages > 1 && (
              <div className="px-4 py-3 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
                <span>
                  صفحه {formatNumber(itemsData.page, numeralStyle)} از{" "}
                  {formatNumber(itemsData.totalPages, numeralStyle)}
                </span>
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={itemsData.page <= 1}
                    onClick={() => setItemsPage((p) => Math.max(1, p - 1))}
                    className="px-3 py-1 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    قبلی
                  </button>
                  <button
                    type="button"
                    disabled={itemsData.page >= itemsData.totalPages}
                    onClick={() => setItemsPage((p) => p + 1)}
                    className="px-3 py-1 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                  >
                    بعدی
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      <ConfirmDialog
        open={cancelTargetId !== null}
        title="لغو صف پردازش"
        description="آیا از لغو این صف مطمئن هستید؟ اقلام باقی‌مانده لغو می‌شوند، اما تمامی محصولاتی که تا این لحظه تکمیل شده‌اند در دیتابیس حفظ خواهند شد."
        confirmLabel="تأیید و لغو صف"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmCancel}
        onCancel={() => setCancelTargetId(null)}
      />
    </div>
  );
}