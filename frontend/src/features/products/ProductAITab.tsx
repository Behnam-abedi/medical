import { useCallback, useEffect, useState } from "react";
import {
  analyzeProductWithAI,
  estimateAICost,
  listProductAIAnalyses,
  type AIAnalysisRecord,
  type AICostEstimate,
  type AIMarketVerdict,
} from "../../lib/aiBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";

interface ProductAITabProps {
  productId: number;
}

export function aiVerdictMeta(verdict: AIMarketVerdict): {
  label: string;
  tone: BadgeTone;
} {
  switch (verdict) {
    case "strong_buy":
      return { label: "خرید قوی (Strong Buy)", tone: "success" };
    case "selective_buy":
      return { label: "خرید هدفمند (Selective Buy)", tone: "info" };
    case "monitor":
      return { label: "پایش بازار (Monitor)", tone: "warning" };
    case "avoid":
      return { label: "عدم توصیه خرید (Avoid)", tone: "danger" };
    default:
      return { label: "داده ناکافی (Insufficient Data)", tone: "neutral" };
  }
}

export function ProductAITab({ productId }: ProductAITabProps) {
  const { numeralStyle, addToast } = useUI();

  const [history, setHistory] = useState<AIAnalysisRecord[]>([]);
  const [estimate, setEstimate] = useState<AICostEstimate | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isEstimating, setIsEstimating] = useState(false);
  const [isRunning, setIsRunning] = useState(false);

  const loadHistory = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listProductAIAnalyses(productId, 15);
      setHistory(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تاریخچه تحلیل AI",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [productId, addToast]);

  useEffect(() => {
    setEstimate(null);
    loadHistory();
  }, [loadHistory]);

  const handleEstimate = async () => {
    setIsEstimating(true);
    try {
      const est = await estimateAICost([productId]);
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

  const handleRunAnalysis = async () => {
    setIsRunning(true);
    try {
      const rec = await analyzeProductWithAI(productId);
      setEstimate(null);
      addToast({
        title: "تحلیل هوشمند محصول با موفقیت ثبت شد",
        description: `${aiVerdictMeta(rec.marketVerdict).label} • ${formatNumber(rec.totalTokens, numeralStyle)} توکن ($${rec.estimatedCostUsd.toFixed(5)})`,
        tone: "success",
      });
      await loadHistory();
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای تحلیل هوشمند",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
      await loadHistory();
    } finally {
      setIsRunning(false);
    }
  };

  const latest = history[0] ?? null;

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-0.5">
          <div className="font-bold">اجرای تحلیل هوشمند محصول (ضدداده‌سازی + کنترل بودجه)</div>
          <div className="text-[11px] text-slate-500">
            پیش از ارسال به مدل، ابتدا برآورد دقیق توکن و هزینه دلاری را مشاهده و سپس تأیید کنید.
          </div>
        </div>
        <button
          type="button"
          disabled={isEstimating || isRunning}
          onClick={handleEstimate}
          className="px-3.5 py-2 rounded-xl border border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 font-medium disabled:opacity-40"
        >
          {isEstimating ? "در حال برآورد..." : "۱. پیش‌نمایش هزینه و توکن"}
        </button>
      </div>

      {estimate && (
        <div className="rounded-xl border border-sky-500/35 bg-sky-500/5 p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="font-bold">
              پیش‌نمایش هزینه ({estimate.provider} / <span className="font-mono" dir="ltr">{estimate.modelName}</span>)
            </div>
            <div className="font-mono text-xs" dir="ltr">
              ~{formatNumber(estimate.estimatedTotalTokens, numeralStyle)} tokens • ${estimate.estimatedCostUsd.toFixed(5)}
            </div>
          </div>

          {estimate.blockingReason ? (
            <div className="p-2.5 rounded-lg bg-rose-500/10 border border-rose-500/30 text-rose-700 dark:text-rose-300">
              {estimate.blockingReason}
            </div>
          ) : (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-[11px] text-slate-500">
                باقی‌مانده بودجه ماهانه: <strong dir="ltr">${estimate.remainingBudgetUsd.toFixed(4)}</strong>
              </span>
              <button
                type="button"
                disabled={isRunning}
                onClick={handleRunAnalysis}
                className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
              >
                {isRunning ? "در حال دریافت تحلیل از مدل..." : "۲. تأیید هزینه و اجرای تحلیل AI"}
              </button>
            </div>
          )}
        </div>
      )}

      {isLoading ? (
        <div className="py-10 text-center text-slate-500">در حال بارگذاری تحلیل‌های ثبت‌شده...</div>
      ) : !latest ? (
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 p-8 text-center text-slate-500">
          هنوز تحلیل هوش مصنوعی برای این محصول ثبت نشده است.
        </div>
      ) : (
        <div className="space-y-4">
          <div className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <StatusBadge
                  label={aiVerdictMeta(latest.marketVerdict).label}
                  tone={aiVerdictMeta(latest.marketVerdict).tone}
                  dot
                />
                <span className="font-mono text-[11px] text-slate-400" dir="ltr">
                  {latest.provider}/{latest.modelName}
                </span>
              </div>
              <span className="text-[11px] text-slate-500">
                {formatDateTime(latest.createdAt, numeralStyle)} •{" "}
                {formatNumber(latest.totalTokens, numeralStyle)} توکن (
                <span dir="ltr">${latest.estimatedCostUsd.toFixed(5)}</span>)
              </span>
            </div>

            {latest.status === "failed" ? (
              <div className="p-3 rounded-lg bg-rose-500/10 border border-rose-500/30 text-rose-600 dark:text-rose-300">
                خطا در اجرای تحلیل: {latest.errorMessage}
              </div>
            ) : (
              <>
                <p className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 leading-6">
                  {latest.executiveSummary}
                </p>

                {latest.targetBuyers.length > 0 && (
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-slate-500 font-semibold">خریداران هدف:</span>
                    {latest.targetBuyers.map((b) => (
                      <StatusBadge key={b} label={b} tone="info" />
                    ))}
                  </div>
                )}

                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  <div className="p-3 rounded-xl border border-emerald-500/30 bg-emerald-500/5 space-y-1">
                    <div className="font-bold text-emerald-700 dark:text-emerald-300">نقاط قوت</div>
                    <ul className="list-disc list-inside space-y-0.5 leading-5">
                      {latest.strengths.map((s) => (
                        <li key={s}>{s}</li>
                      ))}
                    </ul>
                  </div>

                  <div className="p-3 rounded-xl border border-rose-500/30 bg-rose-500/5 space-y-1">
                    <div className="font-bold text-rose-700 dark:text-rose-300">ریسک‌ها و هشدارها</div>
                    <ul className="list-disc list-inside space-y-0.5 leading-5">
                      {latest.risks.map((r) => (
                        <li key={r}>{r}</li>
                      ))}
                    </ul>
                  </div>
                </div>

                {latest.recommendedActions.length > 0 && (
                  <div className="p-3 rounded-xl border border-teal-500/30 bg-teal-500/5 space-y-1">
                    <div className="font-bold text-teal-700 dark:text-teal-300">اقدامات پیشنهادی</div>
                    <ul className="list-disc list-inside space-y-0.5 leading-5">
                      {latest.recommendedActions.map((a) => (
                        <li key={a}>{a}</li>
                      ))}
                    </ul>
                  </div>
                )}

                {latest.missingDataNotes.length > 0 && (
                  <div className="p-3 rounded-xl border border-amber-500/30 bg-amber-500/5 space-y-1">
                    <div className="font-bold text-amber-700 dark:text-amber-300">
                      محدودیت‌ها و داده‌های مفقود گزارش‌شده
                    </div>
                    <ul className="list-disc list-inside space-y-0.5 leading-5">
                      {latest.missingDataNotes.map((m) => (
                        <li key={m}>{m}</li>
                      ))}
                    </ul>
                  </div>
                )}
              </>
            )}
          </div>

          {history.length > 1 && (
            <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
              <div className="px-3.5 py-2 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 font-bold">
                تاریخچه Append-Only تحلیل‌های قبلی ({formatNumber(history.length, numeralStyle)})
              </div>
              <table className="w-full text-right border-collapse">
                <thead className="bg-slate-50/60 dark:bg-slate-950/40 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                  <tr>
                    <th className="px-3 py-2">تاریخ</th>
                    <th className="px-3 py-2">مدل</th>
                    <th className="px-3 py-2">حکم</th>
                    <th className="px-3 py-2">توکن / هزینه</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {history.map((h) => {
                    const meta = aiVerdictMeta(h.marketVerdict);
                    return (
                      <tr key={h.id}>
                        <td className="px-3 py-2">{formatDateTime(h.createdAt, numeralStyle)}</td>
                        <td className="px-3 py-2 font-mono text-[11px]" dir="ltr">
                          {h.provider}/{h.modelName}
                        </td>
                        <td className="px-3 py-2">
                          <StatusBadge
                            label={h.status === "failed" ? "ناموفق" : meta.label}
                            tone={h.status === "failed" ? "danger" : meta.tone}
                          />
                        </td>
                        <td className="px-3 py-2 font-mono text-[11px]" dir="ltr">
                          {h.totalTokens} / ${h.estimatedCostUsd.toFixed(5)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </div>
  );
}