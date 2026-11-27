import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  analyzeProductBrands,
  analyzeProductTrend,
  compareProductBrands,
  extractProductKeywords,
  getLatestProductScore,
  getProductDetail,
  getProductKeywords,
  listProductScoreHistory,
  scoreProduct,
  setProductKeywordExcluded,
  type BrandComparisonResult,
  type BusinessOpportunityBreakdown,
  type ProductDetail,
  type ProductKeywordView,
  type ProductScoreResult,
  type ProductTrendAnalysis,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber, formatToman } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { TrendChart24M } from "../../components/charts/TrendChart24M";
import { EChartBox } from "../../components/charts/EChartBox";
import { ProductAITab } from "./ProductAITab";

interface ProductIntelligenceModalProps {
  productId: number | null;
  initialTab?: DetailTab;
  onClose: () => void;
  onUpdated?: () => void;
}

export type DetailTab =
  | "overview"
  | "score"
  | "trend"
  | "keywords"
  | "brands"
  | "ai"
  | "history";

function scoreTone(score: number | null): BadgeTone {
  if (score === null) return "neutral";
  if (score >= 70) return "success";
  if (score >= 45) return "warning";
  return "danger";
}

function tierBadge(tier: BusinessOpportunityBreakdown["tier"]): {
  label: string;
  tone: BadgeTone;
} {
  switch (tier) {
    case "high_priority":
      return { label: "اولویت بالای سرمایه‌گذاری", tone: "success" };
    case "promising":
      return { label: "فرصت جذاب", tone: "info" };
    case "moderate":
      return { label: "فرصت متوسط", tone: "warning" };
    case "low_priority":
      return { label: "اولویت پایین", tone: "danger" };
    default:
      return { label: "داده ناکافی", tone: "neutral" };
  }
}

function stockBadge(st: string): { label: string; tone: BadgeTone } {
  switch (st) {
    case "in_stock":
      return { label: "موجود", tone: "success" };
    case "out_of_stock":
      return { label: "ناموجود", tone: "danger" };
    default:
      return { label: "نامشخص", tone: "neutral" };
  }
}

export function ProductIntelligenceModal({
  productId,
  initialTab = "score",
  onClose,
  onUpdated,
}: ProductIntelligenceModalProps) {
  const { numeralStyle, theme, addToast } = useUI();

  const [activeTab, setActiveTab] = useState<DetailTab>(initialTab);
  const [isLoading, setIsLoading] = useState(false);
  const [isActionBusy, setIsActionBusy] = useState(false);

  const [detail, setDetail] = useState<ProductDetail | null>(null);
  const [latestScore, setLatestScore] = useState<ProductScoreResult | null>(null);
  const [scoreHistory, setScoreHistory] = useState<ProductScoreResult[]>([]);
  const [trend, setTrend] = useState<ProductTrendAnalysis | null>(null);
  const [keywords, setKeywords] = useState<ProductKeywordView[]>([]);
  const [brands, setBrands] = useState<BrandComparisonResult | null>(null);

  useEffect(() => {
    setActiveTab(initialTab);
  }, [initialTab, productId]);

  const loadAll = useCallback(async () => {
    if (!productId) return;
    setIsLoading(true);
    try {
      const [det, sc, hist, tr, kws, br] = await Promise.all([
        getProductDetail(productId),
        getLatestProductScore(productId),
        listProductScoreHistory(productId, 20),
        analyzeProductTrend(productId),
        getProductKeywords(productId, true),
        compareProductBrands(productId),
      ]);
      setDetail(det);
      setLatestScore(sc);
      setScoreHistory(hist);
      setTrend(tr);
      setKeywords(kws);
      setBrands(br);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری پرونده کامل محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [productId, addToast]);

  useEffect(() => {
    if (productId) {
      loadAll();
    }
  }, [productId, loadAll]);

  const handleRecalculateScore = async () => {
    if (!productId) return;
    setIsActionBusy(true);
    try {
      const res = await scoreProduct(productId);
      setLatestScore(res);
      addToast({
        title:
          res.demandScore !== null
            ? `امتیازها محاسبه شد — تقاضا: ${formatNumber(res.demandScore, numeralStyle)} | فرصت تجاری: ${formatNumber(res.businessOpportunityScore, numeralStyle)}`
            : "ارزیابی ثبت شد (داده کافی برای صدور امتیاز موجود نیست)",
        description: res.summaryText,
        tone: res.demandScore !== null ? "success" : "warning",
      });
      await loadAll();
      onUpdated?.();
    } catch (err: unknown) {
      addToast({
        title: "خطا در محاسبه امتیاز محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsActionBusy(false);
    }
  };

  const handleReExtractKeywords = async () => {
    if (!productId) return;
    setIsActionBusy(true);
    try {
      const res = await extractProductKeywords(productId);
      addToast({
        title: `${formatNumber(res.extractedCount, numeralStyle)} کلمه کلیدی استخراج شد`,
        tone: "success",
      });
      await loadAll();
      onUpdated?.();
    } catch (err: unknown) {
      addToast({
        title: "خطا در استخراج کلمات کلیدی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsActionBusy(false);
    }
  };

  const handleToggleKeyword = async (kw: ProductKeywordView) => {
    if (!productId) return;
    try {
      await setProductKeywordExcluded(productId, kw.keywordId, !kw.isExcluded);
      await loadAll();
      onUpdated?.();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت کلیدواژه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleAnalyzeBrands = async () => {
    if (!productId) return;
    setIsActionBusy(true);
    try {
      const res = await analyzeProductBrands(productId);
      setBrands(res);
      addToast({
        title: `تحلیل ${formatNumber(res.totalBrands, numeralStyle)} برند مرتبط ذخیره شد`,
        tone: "success",
      });
      onUpdated?.();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تحلیل برندهای محصول",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsActionBusy(false);
    }
  };

  const brandBarOption = useMemo<EChartsOption | null>(() => {
    const known = (brands?.brands ?? []).filter(
      (b) => b.dataStatus === "data_available" && b.demandMetric !== null
    );
    if (known.length === 0) return null;
    const isDark = theme === "dark";
    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 20, right: 20, top: 20, bottom: 40, containLabel: true },
      xAxis: {
        type: "category",
        data: known.map((b) => (b.brandFa ? `${b.brandName} (${b.brandFa})` : b.brandName)),
        axisLabel: { color: isDark ? "#94a3b8" : "#475569", fontSize: 11 },
      },
      yAxis: {
        type: "value",
        axisLabel: { color: isDark ? "#94a3b8" : "#475569", fontSize: 11 },
        splitLine: { lineStyle: { color: isDark ? "#1e293b" : "#e2e8f0" } },
      },
      series: [
        {
          name: "تقاضای برند",
          type: "bar",
          barMaxWidth: 36,
          data: known.map((b) => b.demandMetric ?? 0),
          itemStyle: { color: "#00baa4", borderRadius: [6, 6, 0, 0] },
        },
      ],
    };
  }, [brands, theme]);

  if (!productId) {
    return null;
  }

  const biz = latestScore?.businessOpportunity ?? null;
  const bizTier = biz ? tierBadge(biz.tier) : null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-3 sm:p-5"
      role="dialog"
      aria-modal="true"
    >
      <div className="w-full max-w-5xl max-h-[92vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-xs text-slate-400">
                #{formatNumber(productId, numeralStyle)}
              </span>
              <h2 className="text-base font-bold truncate">
                {detail?.product.name ?? "در حال بارگذاری پرونده محصول..."}
              </h2>
              {latestScore && (
                <>
                  <StatusBadge
                    label={
                      latestScore.demandScore !== null
                        ? `Demand: ${formatNumber(latestScore.demandScore, numeralStyle)}`
                        : "Demand: داده ناکافی"
                    }
                    tone={scoreTone(latestScore.demandScore)}
                    dot
                  />
                  {latestScore.businessOpportunityScore !== null && (
                    <StatusBadge
                      label={`فرصت تجاری: ${formatNumber(latestScore.businessOpportunityScore, numeralStyle)}`}
                      tone={scoreTone(latestScore.businessOpportunityScore)}
                      dot
                    />
                  )}
                </>
              )}
            </div>
            <div className="text-xs text-slate-500 flex flex-wrap gap-3">
              <span>برند: <strong>{detail?.product.brand || "نامشخص"}</strong></span>
              <span>دسته: <strong>{detail?.categoryName || "بدون دسته‌بندی"}</strong></span>
              <span>اطمینان داده: <strong>{formatNumber(latestScore?.dataConfidence ?? 0, numeralStyle)}٪</strong></span>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={isActionBusy || isLoading}
              onClick={handleRecalculateScore}
              className="px-3.5 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white text-xs font-medium disabled:opacity-40"
            >
              {isActionBusy ? "در حال محاسبه..." : "محاسبه / بروزرسانی امتیازها"}
            </button>
            <button
              type="button"
              onClick={onClose}
              className="p-2 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
            >
              <Icon name="close" className="w-4 h-4" />
            </button>
          </div>
        </div>

        <div className="px-5 py-2.5 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex flex-wrap gap-1.5 text-xs">
          {(
            [
              ["score", "امتیاز تقاضا و فرصت تجاری"],
              ["trend", "نمودار ۲۴ ماهه و روند"],
              ["keywords", `کلمات کلیدی (${formatNumber(keywords.length, numeralStyle)})`],
              ["brands", `برندهای مرتبط (${formatNumber(brands?.totalBrands ?? 0, numeralStyle)})`],
              ["ai", "تحلیل هوشمند AI"],
              ["overview", `مشخصات و منابع (${formatNumber(detail?.sources.length ?? 0, numeralStyle)})`],
              ["history", `تاریخچه امتیازها (${formatNumber(scoreHistory.length, numeralStyle)})`],
            ] as [DetailTab, string][]
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              onClick={() => setActiveTab(id)}
              className={`px-3 py-1.5 rounded-xl font-medium transition-colors ${
                activeTab === id
                  ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                  : "text-slate-600 dark:text-slate-400 hover:bg-slate-200/60 dark:hover:bg-slate-800"
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        <div className="flex-1 overflow-y-auto p-5 text-xs space-y-5">
          {isLoading ? (
            <div className="py-16 text-center text-slate-500">در حال بارگذاری اطلاعات کامل محصول...</div>
          ) : activeTab === "score" ? (
            !latestScore ? (
              <div className="rounded-2xl border border-slate-200 dark:border-slate-800 p-10 text-center space-y-3">
                <p className="text-slate-500">
                  هنوز امتیازی برای این محصول محاسبه و ثبت نشده است.
                </p>
                <button
                  type="button"
                  disabled={isActionBusy}
                  onClick={handleRecalculateScore}
                  className="px-4 py-2 rounded-xl bg-teal-600 text-white font-medium"
                >
                  محاسبه اولین امتیاز تقاضا و فرصت تجاری
                </button>
              </div>
            ) : (
              <div className="space-y-5">
                <div className="grid grid-cols-2 lg:grid-cols-5 gap-3">
                  <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950">
                    <div className="text-slate-500">امتیاز تقاضا (Demand)</div>
                    <div className="text-2xl font-bold text-teal-600 dark:text-teal-400 mt-1">
                      {latestScore.demandScore !== null
                        ? `${formatNumber(latestScore.demandScore, numeralStyle)} / ۱۰۰`
                        : "داده ناکافی"}
                    </div>
                  </div>
                  <div className="p-4 rounded-2xl border border-sky-500/30 bg-sky-500/5">
                    <div className="text-slate-500">امتیاز فرصت تجاری</div>
                    <div className="text-2xl font-bold text-sky-600 dark:text-sky-400 mt-1">
                      {latestScore.businessOpportunityScore !== null
                        ? `${formatNumber(latestScore.businessOpportunityScore, numeralStyle)} / ۱۰۰`
                        : "داده ناکافی"}
                    </div>
                    {bizTier && (
                      <div className="mt-1">
                        <StatusBadge label={bizTier.label} tone={bizTier.tone} />
                      </div>
                    )}
                  </div>
                  <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950">
                    <div className="text-slate-500">حاشیه سود واقعی</div>
                    <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400 mt-1">
                      {biz?.profitMarginPct !== null && biz?.profitMarginPct !== undefined
                        ? `${formatNumber(biz.profitMarginPct, numeralStyle)}٪`
                        : "ثبت نشده"}
                    </div>
                  </div>
                  <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950">
                    <div className="text-slate-500">اطمینان داده (Confidence)</div>
                    <div className="text-2xl font-bold mt-1">
                      {formatNumber(latestScore.dataConfidence, numeralStyle)}٪
                    </div>
                  </div>
                  <div className="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950">
                    <div className="text-slate-500">نسخه الگوریتم</div>
                    <div className="text-base font-bold font-mono mt-1" dir="ltr">
                      {latestScore.scoringVersionTag}
                    </div>
                    <div className="text-[10px] font-mono text-slate-400" dir="ltr">
                      {latestScore.providerName
                        ? `${latestScore.providerName} (${latestScore.geoScope})`
                        : "بدون منبع"}
                    </div>
                  </div>
                </div>

                <div className="p-3.5 rounded-xl border border-sky-500/30 bg-sky-500/5 text-sky-800 dark:text-sky-200 space-y-1">
                  <div>{latestScore.summaryText}</div>
                  {biz?.summaryText && <div className="font-semibold">{biz.summaryText}</div>}
                </div>

                {biz && (
                  <div className="rounded-xl border border-sky-500/30 overflow-hidden">
                    <div className="px-4 py-3 bg-sky-500/10 border-b border-sky-500/20 flex flex-wrap items-center justify-between gap-2">
                      <span className="font-bold text-sky-800 dark:text-sky-200">
                        ریزمعیارهای امتیاز فرصت تجاری (Business Opportunity Score — پوشش {formatNumber(biz.availableWeightPct, numeralStyle)}٪)
                      </span>
                      {bizTier && <StatusBadge label={bizTier.label} tone={bizTier.tone} dot />}
                    </div>

                    <div className="overflow-x-auto">
                      <table className="w-full text-right border-collapse">
                        <thead className="bg-slate-50/70 dark:bg-slate-950/50 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                          <tr>
                            <th className="px-3 py-2.5">معیار تجاری</th>
                            <th className="px-3 py-2.5">وضعیت</th>
                            <th className="px-3 py-2.5">مقدار مشاهده‌شده</th>
                            <th className="px-3 py-2.5">وزن پایه</th>
                            <th className="px-3 py-2.5">وزن مؤثر</th>
                            <th className="px-3 py-2.5">نمره خام</th>
                            <th className="px-3 py-2.5">امتیاز وزنی</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                          {biz.factors.map((f) => (
                            <tr key={f.key} className={!f.available ? "opacity-60" : ""}>
                              <td className="px-3 py-2">
                                <div className="font-medium">{f.labelFa}</div>
                                <div className="text-[10px] text-slate-400">{f.note}</div>
                              </td>
                              <td className="px-3 py-2 whitespace-nowrap">
                                <StatusBadge
                                  label={f.available ? "موجود" : "حذف وزن"}
                                  tone={f.available ? "success" : "neutral"}
                                />
                              </td>
                              <td className="px-3 py-2 whitespace-nowrap">
                                {f.observedValueStr || "—"}
                              </td>
                              <td className="px-3 py-2">{formatNumber(f.baseWeight, numeralStyle)}٪</td>
                              <td className="px-3 py-2 font-semibold">
                                {f.available ? `${formatNumber(f.effectiveWeight, numeralStyle)}٪` : "—"}
                              </td>
                              <td className="px-3 py-2">
                                {f.rawScore !== null ? formatNumber(f.rawScore, numeralStyle) : "—"}
                              </td>
                              <td className="px-3 py-2 font-bold text-sky-600 dark:text-sky-400">
                                {f.weightedPoints !== null
                                  ? formatNumber(f.weightedPoints, numeralStyle)
                                  : "—"}
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>

                    {(biz.positiveReasons.length > 0 || biz.negativeReasons.length > 0) && (
                      <div className="grid grid-cols-1 md:grid-cols-2 gap-3 p-3.5 bg-slate-50/70 dark:bg-slate-950/40 border-t border-slate-200 dark:border-slate-800">
                        <div className="space-y-1">
                          <div className="font-bold text-emerald-700 dark:text-emerald-300">
                            مزایای تجاری شناسایی‌شده
                          </div>
                          {biz.positiveReasons.length === 0 ? (
                            <div className="text-slate-500">مورد برجسته‌ای ثبت نشده است.</div>
                          ) : (
                            <ul className="list-disc list-inside space-y-0.5 leading-5">
                              {biz.positiveReasons.map((r) => (
                                <li key={r}>{r}</li>
                              ))}
                            </ul>
                          )}
                        </div>
                        <div className="space-y-1">
                          <div className="font-bold text-amber-700 dark:text-amber-300">
                            محدودیت‌ها و ریسک‌های تجاری
                          </div>
                          {biz.negativeReasons.length === 0 ? (
                            <div className="text-slate-500">ریسک خاصی ثبت نشده است.</div>
                          ) : (
                            <ul className="list-disc list-inside space-y-0.5 leading-5">
                              {biz.negativeReasons.map((r) => (
                                <li key={r}>{r}</li>
                              ))}
                            </ul>
                          )}
                        </div>
                      </div>
                    )}
                  </div>
                )}

                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4 space-y-2">
                    <div className="font-bold text-emerald-700 dark:text-emerald-300">
                      نقاط قوت تقاضا (Demand)
                    </div>
                    {latestScore.positiveReasons.length === 0 ? (
                      <div className="text-slate-500">دلیل مثبت قابل اتکایی ثبت نشده است.</div>
                    ) : (
                      <ul className="space-y-1 list-disc list-inside leading-5">
                        {latestScore.positiveReasons.map((r) => (
                          <li key={r}>{r}</li>
                        ))}
                      </ul>
                    )}
                  </div>

                  <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-4 space-y-2">
                    <div className="font-bold text-amber-700 dark:text-amber-300">
                      نقاط ضعف تقاضا و داده‌های ناموجود
                    </div>
                    {latestScore.negativeReasons.length === 0 ? (
                      <div className="text-slate-500">هشدار یا محدودیتی ثبت نشده است.</div>
                    ) : (
                      <ul className="space-y-1 list-disc list-inside leading-5">
                        {latestScore.negativeReasons.map((r) => (
                          <li key={r}>{r}</li>
                        ))}
                      </ul>
                    )}
                  </div>
                </div>

                <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
                  <div className="px-4 py-3 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 font-bold">
                    ریزمعیارهای امتیاز تقاضا (Demand Score — پوشش {formatNumber(latestScore.availableWeightPct, numeralStyle)}٪)
                  </div>
                  <div className="overflow-x-auto">
                    <table className="w-full text-right border-collapse">
                      <thead className="bg-slate-50/70 dark:bg-slate-950/50 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                        <tr>
                          <th className="px-3 py-2.5">معیار</th>
                          <th className="px-3 py-2.5">وضعیت</th>
                          <th className="px-3 py-2.5">مقدار مشاهده‌شده</th>
                          <th className="px-3 py-2.5">وزن پایه</th>
                          <th className="px-3 py-2.5">وزن مؤثر</th>
                          <th className="px-3 py-2.5">نمره خام</th>
                          <th className="px-3 py-2.5">امتیاز وزنی</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                        {latestScore.factors.map((f) => (
                          <tr key={f.key} className={!f.available ? "opacity-60" : ""}>
                            <td className="px-3 py-2">
                              <div className="font-medium">{f.labelFa}</div>
                              <div className="text-[10px] text-slate-400">{f.note}</div>
                            </td>
                            <td className="px-3 py-2 whitespace-nowrap">
                              <StatusBadge
                                label={f.available ? "موجود" : "حذف وزن"}
                                tone={f.available ? "success" : "neutral"}
                              />
                            </td>
                            <td className="px-3 py-2 whitespace-nowrap">
                              {f.observedValueStr || "—"}
                            </td>
                            <td className="px-3 py-2">{formatNumber(f.baseWeight, numeralStyle)}٪</td>
                            <td className="px-3 py-2 font-semibold">
                              {f.available ? `${formatNumber(f.effectiveWeight, numeralStyle)}٪` : "—"}
                            </td>
                            <td className="px-3 py-2">
                              {f.rawScore !== null ? formatNumber(f.rawScore, numeralStyle) : "—"}
                            </td>
                            <td className="px-3 py-2 font-bold text-teal-600 dark:text-teal-400">
                              {f.weightedPoints !== null
                                ? formatNumber(f.weightedPoints, numeralStyle)
                                : "—"}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              </div>
            )
          ) : activeTab === "trend" ? (
            trend ? (
              <div className="space-y-4">
                <div className="p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  {trend.summaryText}
                </div>
                <TrendChart24M analysis={trend} height={300} />
              </div>
            ) : null
          ) : activeTab === "keywords" ? (
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <span className="font-bold">کلمات کلیدی متصل به محصول</span>
                <button
                  type="button"
                  disabled={isActionBusy}
                  onClick={handleReExtractKeywords}
                  className="px-3 py-1.5 rounded-lg border border-teal-500/40 text-teal-600 dark:text-teal-400"
                >
                  استخراج مجدد ۱۲گانه
                </button>
              </div>
              <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
                <table className="w-full text-right border-collapse">
                  <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                    <tr>
                      <th className="px-3 py-2.5">عبارت</th>
                      <th className="px-3 py-2.5">نوع / قصد</th>
                      <th className="px-3 py-2.5">مرتبط بودن</th>
                      <th className="px-3 py-2.5">حجم جستجو</th>
                      <th className="px-3 py-2.5">سهم نسبی</th>
                      <th className="px-3 py-2.5">وضعیت</th>
                      <th className="px-3 py-2.5">عملیات</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                    {keywords.map((kw) => (
                      <tr key={kw.linkId} className={kw.isExcluded ? "opacity-50 line-through" : ""}>
                        <td className="px-3 py-2 font-medium" dir={kw.language === "en" ? "ltr" : "rtl"}>
                          {kw.term}
                        </td>
                        <td className="px-3 py-2 text-[11px]">{kw.keywordType} / {kw.intentType}</td>
                        <td className="px-3 py-2">{formatNumber(Math.round(kw.relevanceScore * 100), numeralStyle)}٪</td>
                        <td className="px-3 py-2">{formatNumber(kw.avgMonthlySearches, numeralStyle)}</td>
                        <td className="px-3 py-2">
                          {kw.demandSharePct !== null ? `${formatNumber(kw.demandSharePct, numeralStyle)}٪` : "—"}
                        </td>
                        <td className="px-3 py-2">{kw.dataStatus}</td>
                        <td className="px-3 py-2">
                          <button
                            type="button"
                            onClick={() => handleToggleKeyword(kw)}
                            className="px-2 py-1 rounded border border-slate-300 dark:border-slate-700 text-[11px]"
                          >
                            {kw.isExcluded ? "بازگردانی" : "حذف"}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          ) : activeTab === "brands" ? (
            <div className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>{brands?.comparabilityReason}</div>
                <button
                  type="button"
                  disabled={isActionBusy}
                  onClick={handleAnalyzeBrands}
                  className="px-3 py-1.5 rounded-lg bg-teal-600 text-white"
                >
                  بروزرسانی و ذخیره تحلیل برندها
                </button>
              </div>
              {brandBarOption && (
                <div className="rounded-xl border border-slate-200 dark:border-slate-800 p-4">
                  <EChartBox option={brandBarOption} height={240} />
                </div>
              )}
              <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
                <table className="w-full text-right border-collapse">
                  <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                    <tr>
                      <th className="px-3 py-2.5">برند</th>
                      <th className="px-3 py-2.5">تقاضا</th>
                      <th className="px-3 py-2.5">سهم تقاضا</th>
                      <th className="px-3 py-2.5">رشد</th>
                      <th className="px-3 py-2.5">پیشنهاد</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                    {(brands?.brands ?? []).map((b) => (
                      <tr key={b.brandName}>
                        <td className="px-3 py-2 font-semibold">
                          {b.brandName} {b.brandFa ? `(${b.brandFa})` : ""}
                        </td>
                        <td className="px-3 py-2">
                          {b.demandMetric !== null ? formatNumber(Math.round(b.demandMetric), numeralStyle) : "—"}
                        </td>
                        <td className="px-3 py-2">
                          {b.demandSharePct !== null ? `${formatNumber(b.demandSharePct, numeralStyle)}٪` : "—"}
                        </td>
                        <td className="px-3 py-2">
                          {b.growthPct !== null ? `${b.growthPct > 0 ? "+" : ""}${formatNumber(b.growthPct, numeralStyle)}٪` : "—"}
                        </td>
                        <td className="px-3 py-2 text-[11px]">{b.recommendationReason}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          ) : activeTab === "ai" ? (
            <ProductAITab productId={productId} />
          ) : activeTab === "overview" ? (
            detail ? (
              <div className="space-y-4">
                <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
                  <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">کد خارجی محصول</div>
                    <div className="font-mono mt-1" dir="ltr">{detail.product.externalCode || "—"}</div>
                  </div>
                  <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">تاریخ اولین ورود</div>
                    <div className="mt-1">{formatDateTime(detail.product.firstImportedAt, numeralStyle)}</div>
                  </div>
                  <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                    <div className="text-slate-500">وضعیت پردازش</div>
                    <div className="font-semibold mt-1">{detail.product.processingStatus}</div>
                  </div>
                </div>

                {detail.product.description && (
                  <div className="p-4 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 leading-6">
                    {detail.product.description}
                  </div>
                )}

                <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
                  <div className="px-4 py-2.5 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 font-bold">
                    منابع ثبت‌شده محصول ({formatNumber(detail.sources.length, numeralStyle)})
                  </div>
                  <table className="w-full text-right border-collapse">
                    <thead className="bg-slate-50/70 dark:bg-slate-950/40 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                      <tr>
                        <th className="px-3 py-2">سایت منبع</th>
                        <th className="px-3 py-2">قیمت خرید</th>
                        <th className="px-3 py-2">قیمت فروش</th>
                        <th className="px-3 py-2">موجودی</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                      {detail.sources.map((src) => {
                        const st = stockBadge(src.stockStatus);
                        return (
                          <tr key={src.id}>
                            <td className="px-3 py-2 font-mono" dir="ltr">{src.sourceSite || "—"}</td>
                            <td className="px-3 py-2">{formatToman(src.buyPrice, numeralStyle)}</td>
                            <td className="px-3 py-2 font-semibold">{formatToman(src.sellPrice, numeralStyle)}</td>
                            <td className="px-3 py-2">
                              <StatusBadge label={st.label} tone={st.tone} />
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            ) : null
          ) : (
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
              <table className="w-full text-right border-collapse">
                <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-2.5">شناسه</th>
                    <th className="px-3 py-2.5">نسخه</th>
                    <th className="px-3 py-2.5">Demand Score</th>
                    <th className="px-3 py-2.5">فرصت تجاری</th>
                    <th className="px-3 py-2.5">اطمینان داده</th>
                    <th className="px-3 py-2.5">روند</th>
                    <th className="px-3 py-2.5">تاریخ محاسبه</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {scoreHistory.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-8 text-center text-slate-500">
                        هنوز سابقه‌ای ثبت نشده است.
                      </td>
                    </tr>
                  ) : (
                    scoreHistory.map((h) => (
                      <tr key={h.scoreHistoryId}>
                        <td className="px-3 py-2 font-mono">#{formatNumber(h.scoreHistoryId, numeralStyle)}</td>
                        <td className="px-3 py-2 font-mono" dir="ltr">{h.scoringVersionTag}</td>
                        <td className="px-3 py-2 font-bold">
                          {h.demandScore !== null ? formatNumber(h.demandScore, numeralStyle) : "داده ناکافی"}
                        </td>
                        <td className="px-3 py-2 font-bold text-sky-600 dark:text-sky-400">
                          {h.businessOpportunityScore !== null
                            ? formatNumber(h.businessOpportunityScore, numeralStyle)
                            : "داده ناکافی"}
                        </td>
                        <td className="px-3 py-2">{formatNumber(h.dataConfidence, numeralStyle)}٪</td>
                        <td className="px-3 py-2">{h.trendDirection}</td>
                        <td className="px-3 py-2 text-slate-500">
                          {h.calculatedAt ? formatDateTime(h.calculatedAt, numeralStyle) : "—"}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}