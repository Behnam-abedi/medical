import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  analyzeBrandsBatch,
  listBrandAnalytics,
  type BrandAnalysisItem,
  type BrandComparisonResult,
} from "../../lib/bridge";
import {
  cancelAPIBrandScan,
  getAIBrandExtractorState,
  getAPIBrandScanProgress,
  getManualBrandBatch,
  importManualBrandResponse,
  runAPIBrandScan,
  type APIBrandScanProgress,
  type BrandScanStats,
  type ManualBrandBatchResult,
} from "../../lib/brandExtractorBridge";
import {
  saveManualPromptFile,
  selectPromptSavePath,
} from "../../lib/catalogCleanerBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";
import { BrandProductsModal, type BrandModalTarget } from "./BrandProductsModal";

interface BrandsPageProps {
  onDatabaseChanged: () => void;
}

function recStatusBadge(status: BrandAnalysisItem["recommendationStatus"]): {
  label: string;
  tone: BadgeTone;
} {
  switch (status) {
    case "recommended":
      return { label: "پیشنهادی (مبتنی بر داده)", tone: "success" };
    case "watch":
      return { label: "در حال پایش", tone: "info" };
    case "low_demand":
      return { label: "تقاضای پایین", tone: "warning" };
    default:
      return { label: "نامشخص (داده ناکافی)", tone: "neutral" };
  }
}

export function BrandsPage({ onDatabaseChanged }: BrandsPageProps) {
  const { numeralStyle, theme, addToast } = useUI();

  const [searchInput, setSearchInput] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [onlyGrowing, setOnlyGrowing] = useState(false);
  const [onlyWithData, setOnlyWithData] = useState(false);
  const [onlyRecommended, setOnlyRecommended] = useState(false);
  const [providerFilter, setProviderFilter] = useState("all");
  const [geoFilter, setGeoFilter] = useState("all");
  const [batchLimit, setBatchLimit] = useState(500);

  const [result, setResult] = useState<BrandComparisonResult | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isAnalyzing, setIsAnalyzing] = useState(false);

  // استخراج و ثبت هوشمند برند محصولات با هوش مصنوعی (API + دستی ۵۰۰تایی)
  const [scanStats, setScanStats] = useState<BrandScanStats | null>(null);
  const [aiMode, setAiMode] = useState<"api" | "manual">("api");
  const [apiBatchSize, setApiBatchSize] = useState(500); // 0 یعنی کل بررسی‌نشده‌ها
  const [apiChunkSize, setApiChunkSize] = useState(50);
  const [includeReviewedAPI, setIncludeReviewedAPI] = useState(false);
  const [apiBatchNum, setApiBatchNum] = useState(1);
  const [isRunningAIScan, setIsRunningAIScan] = useState(false);
  const [aiProgress, setAiProgress] = useState<APIBrandScanProgress | null>(null);

  const [manualBatchSize, setManualBatchSize] = useState(500);
  const [manualBatchNum, setManualBatchNum] = useState(1);
  const [includeReviewedManual, setIncludeReviewedManual] = useState(false);
  const [manualBatch, setManualBatch] = useState<ManualBrandBatchResult | null>(null);
  const [isLoadingManualBatch, setIsLoadingManualBatch] = useState(false);
  const [manualRawInput, setManualRawInput] = useState("");
  const [isImportingManual, setIsImportingManual] = useState(false);

  // پنجره مشاهده لیست محصولات هر برند
  const [selectedBrandModal, setSelectedBrandModal] = useState<BrandModalTarget | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedSearch(searchInput.trim()), 250);
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const loadScanStats = useCallback(async () => {
    try {
      const st = await getAIBrandExtractorState();
      setScanStats(st);
    } catch {
      // بی‌سروصدا
    }
  }, []);

  const loadBrands = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await listBrandAnalytics({
        search: debouncedSearch,
        onlyGrowing,
        onlyWithData,
        onlyRecommended,
        providerName: providerFilter,
        geoScope: geoFilter,
        limit: 1000,
      });
      setResult(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تحلیل برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [debouncedSearch, onlyGrowing, onlyWithData, onlyRecommended, providerFilter, geoFilter, addToast]);

  useEffect(() => {
    loadBrands();
    loadScanStats();
  }, [loadBrands, loadScanStats]);

  const loadManualBatchData = useCallback(
    async (bNum: number, bSize: number, incReviewed: boolean) => {
      setIsLoadingManualBatch(true);
      try {
        const res = await getManualBrandBatch({
          batchNumber: bNum,
          batchSize: bSize,
          includeReviewed: incReviewed,
        });
        setManualBatch(res);
        setManualBatchNum(res.batchNumber);
        setScanStats(res.stats);
      } catch (err: unknown) {
        addToast({
          title: "خطا در آماده‌سازی پرامپت شناسایی برند",
          description: err instanceof Error ? err.message : "خطای نامشخص",
          tone: "error",
        });
      } finally {
        setIsLoadingManualBatch(false);
      }
    },
    [addToast]
  );

  useEffect(() => {
    if (aiMode === "manual") {
      void loadManualBatchData(manualBatchNum, manualBatchSize, includeReviewedManual);
    }
  }, [aiMode, loadManualBatchData, manualBatchNum, manualBatchSize, includeReviewedManual]);

  useEffect(() => {
    if (!isRunningAIScan) {
      setAiProgress(null);
      return;
    }
    let active = true;
    const timer = window.setInterval(async () => {
      try {
        const prog = await getAPIBrandScanProgress();
        if (active && prog.running) {
          setAiProgress(prog);
        }
      } catch {
        // بی‌سروصدا
      }
    }, 900);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [isRunningAIScan]);

  const handleRunAIBrandScan = async () => {
    setIsRunningAIScan(true);
    try {
      const scanAll = !includeReviewedAPI && apiBatchSize === 0;
      const res = await runAPIBrandScan({
        batchSize: scanAll ? 0 : apiBatchSize,
        scanAllUnreviewed: scanAll,
        chunkSize: apiChunkSize,
        includeReviewed: includeReviewedAPI,
        batchNumber: apiBatchNum,
      });
      setScanStats(res.stats);
      if (includeReviewedAPI && res.scannedCount > 0) {
        setApiBatchNum((n) => n + 1);
      }
      addToast({
        title: res.allReviewed ? "تمام محصولات قبلاً بررسی شده‌اند" : "شناسایی هوشمند برندها انجام شد",
        description: `${res.message}${res.totalCostUsd > 0 ? ` • هزینه: $${res.totalCostUsd.toFixed(5)}` : ""}`,
        tone: "success",
      });
      await loadBrands();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در شناسایی هوشمند برندها با API",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsRunningAIScan(false);
      setAiProgress(null);
    }
  };

  const handleStopAIBrandScan = async () => {
    try {
      await cancelAPIBrandScan();
      addToast({
        title: "درخواست توقف امن ثبت شد",
        description: "تمام برندهای استخراج‌شده تا این لحظه در دیتابیس ذخیره شده و محفوظ هستند.",
        tone: "info",
      });
    } catch {
      // بی‌سروصدا
    }
  };

  const handleCopyManualBrandPrompt = async () => {
    if (!manualBatch?.promptText) return;
    try {
      await navigator.clipboard.writeText(manualBatch.promptText);
      addToast({
        title: "پرامپت شناسایی برند کپی شد",
        description: `${formatNumber(manualBatch.itemsInBatch, numeralStyle)} محصول آماده ارسال به هوش مصنوعی است.`,
        tone: "success",
      });
    } catch {
      addToast({
        title: "کپی مستقیم ناموفق بود",
        description: "از دکمه ذخیره در فایل متنی (.txt) استفاده کنید.",
        tone: "warning",
      });
    }
  };

  const handleSaveManualBrandPrompt = async () => {
    if (!manualBatch?.promptText) return;
    try {
      const path = await selectPromptSavePath("medmarket_brand_extract", manualBatch.batchNumber);
      if (!path) return;
      const saved = await saveManualPromptFile(
        manualBatch.promptText,
        path,
        "medmarket_brand_extract",
        manualBatch.batchNumber
      );
      addToast({
        title: "فایل پرامپت ذخیره شد",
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

  const handleImportManualBrandJSON = async () => {
    if (!manualRawInput.trim()) return;
    setIsImportingManual(true);
    try {
      const res = await importManualBrandResponse({
        rawAiResponse: manualRawInput,
        reviewedProductIds: manualBatch?.promptProductIds ?? [],
      });
      setScanStats(res.stats);
      setManualRawInput("");
      addToast({
        title: "برندها با موفقیت ثبت و یکسان‌سازی شدند",
        description: res.message,
        tone: "success",
      });
      await Promise.all([
        loadBrands(),
        loadManualBatchData(manualBatchNum, manualBatchSize, includeReviewedManual),
      ]);
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن پاسخ JSON برندها",
        description: err instanceof Error ? err.message : "فرمت JSON معتبر نیست",
        tone: "error",
      });
    } finally {
      setIsImportingManual(false);
    }
  };

  const handleRunBatch = async () => {
    setIsAnalyzing(true);
    try {
      const run = await analyzeBrandsBatch(batchLimit);
      addToast({
        title: "تحلیل گروهی برندها با موفقیت ثبت شد",
        description: `${formatNumber(run.analyzedProducts, numeralStyle)} محصول بررسی و ${formatNumber(run.savedRecords, numeralStyle)} رکورد تاریخی برند ذخیره شد.`,
        tone: "success",
      });
      await loadBrands();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای تحلیل برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsAnalyzing(false);
    }
  };

  const brandsWithDemand = useMemo(
    () =>
      (result?.brands ?? [])
        .filter((b) => b.dataStatus === "data_available" && b.demandMetric !== null)
        .slice(0, 12),
    [result]
  );

  const demandBarOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const labels = brandsWithDemand.map((b) =>
      b.brandFa ? `${b.brandName} (${b.brandFa})` : b.brandName
    );
    const values = brandsWithDemand.map((b) => b.demandMetric ?? 0);

    return {
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
      },
      grid: { left: 24, right: 24, top: 24, bottom: 56, containLabel: true },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: axisColor, rotate: labels.length > 6 ? 25 : 0, fontSize: 11 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: "تقاضای جستجوی ثبت‌شده",
          type: "bar",
          barMaxWidth: 38,
          data: values,
          itemStyle: {
            color: "#00baa4",
            borderRadius: [6, 6, 0, 0],
          },
        },
      ],
    };
  }, [brandsWithDemand, theme]);

  const sharePieOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const shareItems = (result?.brands ?? [])
      .filter((b) => b.demandSharePct !== null && b.demandSharePct > 0)
      .slice(0, 10);

    return {
      tooltip: {
        trigger: "item",
        formatter: "{b}: {c}٪",
      },
      legend: {
        bottom: 0,
        textStyle: { color: isDark ? "#cbd5e1" : "#334155", fontSize: 11 },
      },
      series: [
        {
          name: "سهم تقاضا",
          type: "pie",
          radius: ["42%", "70%"],
          center: ["50%", "44%"],
          avoidLabelOverlap: true,
          itemStyle: { borderRadius: 6, borderWidth: 2, borderColor: isDark ? "#0f172a" : "#ffffff" },
          label: { show: true, formatter: "{b}\n{c}٪", fontSize: 11 },
          data: shareItems.map((b) => ({
            name: b.brandFa ? `${b.brandName} (${b.brandFa})` : b.brandName,
            value: b.demandSharePct ?? 0,
          })),
        },
      ],
    };
  }, [result, theme]);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">تحلیل برندهای تجهیزات پزشکی</h2>
            <StatusBadge label="مقایسه کنترل‌شده + بدون داده‌سازی" tone="info" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            شناسایی برندهای مرتبط، سنجش رشد واقعی، مقایسه سهم تقاضا (صرفاً با منبع و دوره همسان) و اعلام وضعیت نامشخص در صورت کمبود داده
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          <select
            value={batchLimit}
            onChange={(e) => setBatchLimit(Number(e.target.value))}
            className="px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value={200}>تحلیل {formatNumber(200, numeralStyle)} محصول</option>
            <option value={500}>تحلیل {formatNumber(500, numeralStyle)} محصول</option>
            <option value={2000}>تحلیل {formatNumber(2000, numeralStyle)} محصول</option>
            <option value={12000}>تحلیل کل کاتالوگ</option>
          </select>

          <button
            type="button"
            disabled={isAnalyzing}
            onClick={handleRunBatch}
            className="px-4 py-2 rounded-xl font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-50"
          >
            {isAnalyzing ? "در حال محاسبه تقاضای برندها..." : "محاسبه تقاضای جستجوی برندها"}
          </button>

          <button
            type="button"
            disabled={isLoading}
            onClick={() => {
              loadBrands();
              loadScanStats();
            }}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>
      </section>

      {/* بخش شناسایی و ثبت هوشمند برند کل محصولات با هوش مصنوعی */}
      <section className="rounded-2xl border border-teal-500/30 bg-white dark:bg-slate-900 p-5 space-y-4 text-xs">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-bold">
                شناسایی، یکسان‌سازی و ثبت هوشمند برند محصولات با هوش مصنوعی (AI)
              </h3>
              <StatusBadge label="تجمیع خودکار محصولات هم‌برند" tone="success" dot />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              بررسی عنوان محصولات کاتالوگ توسط هوش مصنوعی، استخراج برند واقعی، ادغام املای فارسی/انگلیسی هم‌برندها (مثلاً امرن و Omron) در یک رکورد واحد و اتصال مستقیم به محصولات.
            </p>
            {scanStats && (
              <div className="flex flex-wrap items-center gap-3 pt-1 text-[11px] text-slate-600 dark:text-slate-300">
                <span>
                  کل محصولات فعال:{" "}
                  <strong>{formatNumber(scanStats.totalActive, numeralStyle)}</strong>
                </span>
                <span>•</span>
                <span className="text-teal-700 dark:text-teal-300">
                  دارای برند ثبت‌شده:{" "}
                  <strong>{formatNumber(scanStats.withBrand, numeralStyle)}</strong>
                </span>
                <span>•</span>
                <span>
                  بررسی‌شده فاقد برند:{" "}
                  <strong>{formatNumber(scanStats.reviewedNoBrand, numeralStyle)}</strong>
                </span>
                <span>•</span>
                <span className="text-amber-700 dark:text-amber-300">
                  بررسی‌نشده باقی‌مانده:{" "}
                  <strong>{formatNumber(scanStats.unreviewedNoBrand, numeralStyle)}</strong>
                </span>
              </div>
            )}
          </div>

          <div className="inline-flex rounded-xl border border-slate-200 dark:border-slate-700 p-1 bg-slate-50 dark:bg-slate-950">
            <button
              type="button"
              onClick={() => setAiMode("api")}
              className={`px-3.5 py-1.5 rounded-lg font-semibold transition-colors ${
                aiMode === "api"
                  ? "bg-teal-600 text-white"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-200/60 dark:hover:bg-slate-800"
              }`}
            >
              اجرای خودکار با API هوش مصنوعی
            </button>
            <button
              type="button"
              onClick={() => setAiMode("manual")}
              className={`px-3.5 py-1.5 rounded-lg font-semibold transition-colors ${
                aiMode === "manual"
                  ? "bg-teal-600 text-white"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-200/60 dark:hover:bg-slate-800"
              }`}
            >
              کپی پرامپت ۵۰۰تایی (دستی)
            </button>
          </div>
        </div>

        {aiMode === "api" ? (
          <div className="space-y-3 pt-3 border-t border-slate-200 dark:border-slate-800">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              {includeReviewedAPI ? (
                <label className="space-y-1">
                  <span className="block text-slate-500">شماره بسته جهت بازبررسی</span>
                  <input
                    type="number"
                    min={1}
                    disabled={isRunningAIScan}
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
                    {formatNumber(scanStats?.unreviewedNoBrand ?? 0, numeralStyle)} باقی‌مانده)
                  </div>
                </div>
              )}

              <label className="space-y-1">
                <span className="block text-slate-500">تعداد محصولات این بررسی</span>
                <select
                  disabled={isRunningAIScan}
                  value={includeReviewedAPI && apiBatchSize === 0 ? 500 : apiBatchSize}
                  onChange={(e) => setApiBatchSize(Number(e.target.value))}
                  className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value={100}>۱۰۰ محصول بعدی</option>
                  <option value={200}>۲۰۰ محصول بعدی</option>
                  <option value={500}>۵۰۰ محصول بعدی (پیشنهادی)</option>
                  <option value={1000}>۱,۰۰۰ محصول بعدی</option>
                  <option value={2000}>۲,۰۰۰ محصول بعدی</option>
                  {!includeReviewedAPI && (
                    <option value={0}>
                      کل محصولات بررسی‌نشده باقی‌مانده (
                      {formatNumber(scanStats?.unreviewedNoBrand ?? 0, numeralStyle)} محصول)
                    </option>
                  )}
                </select>
              </label>

              <label className="space-y-1">
                <span className="block text-slate-500">اندازه هر تکه ارسالی به API</span>
                <select
                  disabled={isRunningAIScan}
                  value={apiChunkSize}
                  onChange={(e) => setApiChunkSize(Number(e.target.value))}
                  className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value={25}>۲۵ محصول (دقت بسیار بالا)</option>
                  <option value={50}>۵۰ محصول (متعادل)</option>
                  <option value={100}>۱۰۰ محصول (سریع‌تر)</option>
                </select>
              </label>

              <label className="flex items-center gap-2 p-2.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 cursor-pointer self-end">
                <input
                  type="checkbox"
                  disabled={isRunningAIScan}
                  checked={includeReviewedAPI}
                  onChange={(e) => {
                    const checked = e.target.checked;
                    setIncludeReviewedAPI(checked);
                    if (checked && apiBatchSize === 0) {
                      setApiBatchSize(500);
                    }
                  }}
                  className="rounded border-slate-300 text-teal-600"
                />
                <span className="text-[11px] font-medium">بازبررسی موارد قبلاً بررسی‌شده</span>
              </label>
            </div>

            {isRunningAIScan && (
              <div className="p-4 rounded-xl border border-sky-500/40 bg-sky-500/10 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="font-semibold text-sky-900 dark:text-sky-100">
                    {aiProgress && aiProgress.totalTarget > 0
                      ? `در حال بررسی تکه ${formatNumber(aiProgress.currentChunk, numeralStyle)} از ${formatNumber(aiProgress.totalChunks, numeralStyle)} — ${formatNumber(aiProgress.scannedSoFar, numeralStyle)} از ${formatNumber(aiProgress.totalTarget, numeralStyle)} محصول بررسی و ذخیره شد`
                      : "در حال آماده‌سازی لیست محصولات و ارسال به هوش مصنوعی..."}
                  </div>
                  <button
                    type="button"
                    disabled={aiProgress?.cancelRequested}
                    onClick={handleStopAIBrandScan}
                    className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white text-[11px] font-semibold disabled:opacity-50"
                  >
                    {aiProgress?.cancelRequested
                      ? "در حال توقف امن..."
                      : "توقف امن (حفظ تکه‌های ذخیره‌شده)"}
                  </button>
                </div>

                {aiProgress && aiProgress.totalTarget > 0 && (
                  <>
                    <div className="w-full h-2 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                      <div
                        className="h-full bg-teal-500 transition-all duration-300"
                        style={{
                          width: `${Math.min(
                            100,
                            Math.round((aiProgress.scannedSoFar / aiProgress.totalTarget) * 100)
                          )}%`,
                        }}
                      />
                    </div>
                    <div className="flex flex-wrap items-center gap-3 text-[11px] text-slate-600 dark:text-slate-300">
                      <span>
                        محصولات برنددار ثبت‌شده:{" "}
                        <strong>{formatNumber(aiProgress.assignedSoFar, numeralStyle)}</strong>
                      </span>
                      <span>
                        • برند یکتای جدید:{" "}
                        <strong>{formatNumber(aiProgress.createdBrandsSoFar, numeralStyle)}</strong>
                      </span>
                      <span>
                        • بدون برند:{" "}
                        <strong>{formatNumber(aiProgress.noBrandSoFar, numeralStyle)}</strong>
                      </span>
                      <span>
                        • هزینه تا این لحظه:{" "}
                        <strong>${aiProgress.totalCostUsd.toFixed(5)}</strong>
                      </span>
                    </div>
                  </>
                )}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3 p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-[11px] text-slate-500 leading-5">
                نتیجه هر تکه ({formatNumber(apiChunkSize, numeralStyle)} محصول) بلافاصله در جدول برندها و پرونده محصولات ذخیره می‌شود و برندهای تکراری با یکدیگر ادغام می‌شوند.
              </div>
              <button
                type="button"
                disabled={
                  isRunningAIScan ||
                  (!includeReviewedAPI && scanStats !== null && scanStats.unreviewedNoBrand === 0)
                }
                onClick={handleRunAIBrandScan}
                className="px-5 py-2.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold shrink-0 disabled:opacity-40"
              >
                {isRunningAIScan
                  ? "در حال شناسایی برند محصولات..."
                  : apiBatchSize === 0 && !includeReviewedAPI
                  ? `شروع شناسایی برند کل باقی‌مانده‌ها (${formatNumber(scanStats?.unreviewedNoBrand ?? 0, numeralStyle)} محصول)`
                  : "شروع شناسایی هوشمند برند با API"}
              </button>
            </div>
          </div>
        ) : (
          <div className="space-y-3 pt-3 border-t border-slate-200 dark:border-slate-800">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <select
                  value={manualBatchSize}
                  onChange={(e) => {
                    setManualBatchSize(Number(e.target.value));
                    setManualBatchNum(1);
                  }}
                  className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                >
                  <option value={250}>بسته ۲۵۰تایی</option>
                  <option value={500}>بسته ۵۰۰تایی (پیشنهادی)</option>
                  <option value={1000}>بسته ۱۰۰۰تایی</option>
                </select>
                <label className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={includeReviewedManual}
                    onChange={(e) => setIncludeReviewedManual(e.target.checked)}
                    className="rounded border-slate-300 text-teal-600"
                  />
                  <span>شامل محصولات قبلاً بررسی‌شده</span>
                </label>
                {includeReviewedManual && manualBatch && (
                  <div className="inline-flex items-center gap-1">
                    <button
                      type="button"
                      disabled={isLoadingManualBatch || manualBatchNum <= 1}
                      onClick={() => setManualBatchNum((n) => Math.max(1, n - 1))}
                      className="px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                    >
                      قبلی
                    </button>
                    <span className="px-2 font-mono">
                      {formatNumber(manualBatch.batchNumber, numeralStyle)} /{" "}
                      {formatNumber(manualBatch.totalBatches, numeralStyle)}
                    </span>
                    <button
                      type="button"
                      disabled={isLoadingManualBatch || manualBatchNum >= manualBatch.totalBatches}
                      onClick={() => setManualBatchNum((n) => n + 1)}
                      className="px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
                    >
                      بعدی
                    </button>
                  </div>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={!manualBatch?.promptText}
                  onClick={handleCopyManualBrandPrompt}
                  className="px-3.5 py-1.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
                >
                  کپی پرامپت و لیست ({formatNumber(manualBatch?.itemsInBatch ?? 0, numeralStyle)} محصول)
                </button>
                <button
                  type="button"
                  disabled={!manualBatch?.promptText}
                  onClick={handleSaveManualBrandPrompt}
                  className="px-3 py-1.5 rounded-xl border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 disabled:opacity-40"
                >
                  ذخیره فایل (.txt)
                </button>
              </div>
            </div>

            <textarea
              rows={5}
              dir="ltr"
              value={manualRawInput}
              onChange={(e) => setManualRawInput(e.target.value)}
              placeholder={`پاسخ JSON هوش مصنوعی را اینجا جای‌گذاری کنید، مثال:\n{\n  "items": [\n    {"id": 101, "brand": "Omron", "brand_fa": "امرن"}\n  ]\n}`}
              className="w-full p-3 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono text-[11px]"
            />
            <div className="flex justify-end">
              <button
                type="button"
                disabled={isImportingManual || !manualRawInput.trim()}
                onClick={handleImportManualBrandJSON}
                className="px-4 py-2 rounded-xl bg-sky-600 hover:bg-sky-700 text-white font-semibold disabled:opacity-40"
              >
                {isImportingManual
                  ? "در حال ثبت و یکسان‌سازی برندها..."
                  : "ثبت و اتصال برندهای پاسخ AI به محصولات"}
              </button>
            </div>
          </div>
        )}
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">کل برندهای شناسایی‌شده</div>
          <div className="text-2xl font-bold">
            {formatNumber(result?.totalBrands ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">برندهای دارای داده معتبر</div>
          <div className="text-2xl font-bold text-teal-600 dark:text-teal-400">
            {formatNumber(result?.knownBrandsCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">برندهای در حال رشد (۱۰٪+)</div>
          <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400">
            {formatNumber(result?.growingBrandsCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">وضعیت نامشخص (داده ناکافی)</div>
          <div className="text-2xl font-bold text-slate-500">
            {formatNumber(result?.unknownBrandsCount ?? 0, numeralStyle)}
          </div>
        </div>
      </section>

      {result && (
        <section
          className={`rounded-2xl border p-4 text-xs flex flex-wrap items-center justify-between gap-3 ${
            result.comparable
              ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-800 dark:text-emerald-200"
              : "border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-200"
          }`}
        >
          <div>
            <strong>وضعیت قابلیت مقایسه سهم تقاضا:</strong> {result.comparabilityReason}
          </div>
          {result.providerName && (
            <StatusBadge
              label={`${result.providerName} (${result.geoScope})`}
              tone={result.comparable ? "success" : "warning"}
            />
          )}
        </section>
      )}

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-5 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">مقایسه تقاضای جستجوی ثبت‌شده برندها</h3>
            <StatusBadge label="Apache ECharts" tone="info" />
          </div>
          {brandsWithDemand.length === 0 ? (
            <div className="h-[280px] flex items-center justify-center text-center text-slate-500 px-6">
              هنوز متریک جستجوی واقعی برای کلیدواژه‌های برندی ثبت نشده است. پس از ورود فایل متریک یا استعلام Google Ads و کلیک روی «اجرای تحلیل گروهی برندها»، نمودار واقعی نمایش داده می‌شود.
            </div>
          ) : (
            <EChartBox option={demandBarOption} height={280} />
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">نمودار سهم تقاضای برندها</h3>
            <StatusBadge
              label={result?.comparable ? "قابل مقایسه (هم‌منبع)" : "غیرفعال تا همسانی منبع"}
              tone={result?.comparable ? "success" : "warning"}
            />
          </div>
          {!result?.comparable ? (
            <div className="h-[280px] flex items-center justify-center text-center text-slate-500 px-6">
              {result?.comparabilityReason ||
                "برای نمایش سهم تقاضا، حداقل ۲ برند با داده معتبر از منبع و محدوده جغرافیایی یکسان لازم است."}
            </div>
          ) : (
            <EChartBox option={sharePieOption} height={280} />
          )}
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="جستجوی نام برند (فارسی یا انگلیسی)..."
            className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={providerFilter}
            onChange={(e) => setProviderFilter(e.target.value)}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه منابع داده</option>
            <option value="google_ads">google_ads</option>
            <option value="keyword_planner_csv">keyword_planner_csv</option>
            <option value="google_search_console">google_search_console</option>
            <option value="manual_keyword_import">manual_keyword_import</option>
          </select>

          <select
            value={geoFilter}
            onChange={(e) => setGeoFilter(e.target.value)}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه محدوده‌های جغرافیایی</option>
            <option value="Global-All">Global-All</option>
            <option value="Global-FA">Global-FA</option>
            <option value="IR">IR</option>
          </select>

          <div className="flex items-center justify-end gap-3 flex-wrap">
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={onlyWithData}
                onChange={(e) => setOnlyWithData(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>دارای داده</span>
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={onlyGrowing}
                onChange={(e) => setOnlyGrowing(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>رو‌به‌رشد</span>
            </label>
            <label className="inline-flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={onlyRecommended}
                onChange={(e) => setOnlyRecommended(e.target.checked)}
                className="rounded border-slate-300 text-teal-600"
              />
              <span>پیشنهادی</span>
            </label>
          </div>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-4 py-3 font-semibold">برند</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">محصولات کاتالوگ</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">تقاضای جستجو</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">سهم تقاضا</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">رشد ۶ماهه</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">اطمینان داده</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">وضعیت پیشنهادی</th>
                <th className="px-4 py-3 font-semibold">توضیح تحلیلی</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {!result || result.brands.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-6 py-12 text-center text-slate-500">
                    {isLoading
                      ? "در حال بارگذاری لیست برندها..."
                      : "برندی با فیلترهای انتخاب‌شده یافت نشد."}
                  </td>
                </tr>
              ) : (
                result.brands.map((b) => {
                  const rec = recStatusBadge(b.recommendationStatus);
                  return (
                    <tr key={b.brandName} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-3">
                        <div className="font-bold">{b.brandName}</div>
                        {b.brandFa && (
                          <div className="text-[11px] text-slate-500">{b.brandFa}</div>
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {b.productCount > 0 ? (
                          <button
                            type="button"
                            onClick={() =>
                              setSelectedBrandModal({
                                brandName: b.brandName,
                                brandFa: b.brandFa,
                              })
                            }
                            className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-teal-500/15 hover:bg-teal-500/25 text-teal-700 dark:text-teal-300 border border-teal-500/30 font-semibold transition-colors"
                          >
                            <span>{formatNumber(b.productCount, numeralStyle)} محصول</span>
                            <span className="text-[10px] opacity-80">(مشاهده لیست)</span>
                          </button>
                        ) : (
                          <span className="text-slate-400">۰ محصول</span>
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap font-semibold">
                        {b.demandMetric !== null
                          ? formatNumber(Math.round(b.demandMetric), numeralStyle)
                          : "—"}
                        {b.providerName && (
                          <div className="text-[10px] font-mono text-slate-400" dir="ltr">
                            {b.providerName} ({b.geoScope})
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap font-semibold text-teal-600 dark:text-teal-400">
                        {b.demandSharePct !== null
                          ? `${formatNumber(b.demandSharePct, numeralStyle)}٪`
                          : "—"}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {b.growthPct !== null ? (
                          <span
                            className={`font-semibold ${
                              b.growthPct > 0
                                ? "text-emerald-600 dark:text-emerald-400"
                                : b.growthPct < 0
                                ? "text-rose-600 dark:text-rose-400"
                                : "text-slate-500"
                            }`}
                          >
                            {b.growthPct > 0 ? "+" : ""}
                            {formatNumber(b.growthPct, numeralStyle)}٪
                          </span>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        {b.dataConfidence > 0
                          ? `${formatNumber(b.dataConfidence, numeralStyle)}٪`
                          : "—"}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <StatusBadge label={rec.label} tone={rec.tone} dot />
                      </td>
                      <td className="px-4 py-3 text-[11px] text-slate-600 dark:text-slate-300 max-w-xs leading-5">
                        {b.recommendationReason}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>

      <BrandProductsModal
        brandTarget={selectedBrandModal}
        onClose={() => setSelectedBrandModal(null)}
        onProductsChanged={() => {
          loadBrands();
          loadScanStats();
          onDatabaseChanged();
        }}
      />
    </div>
  );
}