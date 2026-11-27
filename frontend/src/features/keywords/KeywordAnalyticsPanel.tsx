import { useCallback, useEffect, useMemo, useState } from "react";
import type { EChartsOption } from "echarts";
import {
  getKeywordAnalyticsSummary,
  type KeywordAnalyticsSummary,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { EChartBox } from "../../components/charts/EChartBox";

interface KeywordAnalyticsPanelProps {
  refreshTick: number;
}

const INTENT_NAMES: Record<string, string> = {
  transactional: "قصد خرید (Transactional)",
  commercial: "تجاری (Commercial)",
  informational: "اطلاعاتی (Informational)",
  navigational: "برندی (Navigational)",
  unknown: "نامشخص",
};

export function KeywordAnalyticsPanel({ refreshTick }: KeywordAnalyticsPanelProps) {
  const { numeralStyle, theme, addToast } = useUI();

  const [summary, setSummary] = useState<KeywordAnalyticsSummary | null>(null);
  const [isLoading, setIsLoading] = useState(false);

  const loadSummary = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await getKeywordAnalyticsSummary(15);
      setSummary(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تحلیل کلمات کلیدی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadSummary();
  }, [loadSummary, refreshTick]);

  const intentChartOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const rows = summary?.intentBreakdown ?? [];
    return {
      tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
      grid: { left: 20, right: 20, top: 20, bottom: 36, containLabel: true },
      xAxis: {
        type: "category",
        data: rows.map((r) => INTENT_NAMES[r.key] ?? r.key),
        axisLabel: { color: isDark ? "#94a3b8" : "#475569", fontSize: 11 },
      },
      yAxis: {
        type: "value",
        axisLabel: { color: isDark ? "#94a3b8" : "#475569", fontSize: 11 },
        splitLine: { lineStyle: { color: isDark ? "#1e293b" : "#e2e8f0" } },
      },
      series: [
        {
          name: "کل کلیدواژه‌ها",
          type: "bar",
          barMaxWidth: 32,
          data: rows.map((r) => r.keywordCount),
          itemStyle: { color: "#0284c7", borderRadius: [6, 6, 0, 0] },
        },
        {
          name: "دارای داده واقعی",
          type: "bar",
          barMaxWidth: 32,
          data: rows.map((r) => r.withDataCount),
          itemStyle: { color: "#00baa4", borderRadius: [6, 6, 0, 0] },
        },
      ],
    };
  }, [summary, theme]);

  if (isLoading && !summary) {
    return (
      <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-12 text-center text-xs text-slate-500">
        در حال بارگذاری گزارش تحلیلی کلمات کلیدی...
      </div>
    );
  }

  return (
    <div className="space-y-5 text-xs">
      <section className="grid grid-cols-2 lg:grid-cols-5 gap-4">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">کل کلیدواژه‌های یکتا</div>
          <div className="text-xl font-bold">
            {formatNumber(summary?.totalUniqueKeywords ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">پوشش داده واقعی</div>
          <div className="text-xl font-bold text-teal-600 dark:text-teal-400">
            {formatNumber(summary?.dataCoveragePct ?? 0, numeralStyle)}٪
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">Data Available</div>
          <div className="text-xl font-bold text-emerald-600 dark:text-emerald-400">
            {formatNumber(summary?.withDataCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">No Data</div>
          <div className="text-xl font-bold text-amber-600 dark:text-amber-400">
            {formatNumber(summary?.noDataCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">در انتظار دریافت</div>
          <div className="text-xl font-bold text-slate-500">
            {formatNumber(summary?.notFetchedCount ?? 0, numeralStyle)}
          </div>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-bold">توزیع کلمات کلیدی بر اساس قصد کاربر (Intent Breakdown)</h3>
          <StatusBadge label="کل در برابر دارای داده واقعی" tone="info" />
        </div>
        {!summary || summary.intentBreakdown.length === 0 ? (
          <div className="py-10 text-center text-slate-500">
            هنوز کلیدواژه‌ای برای تحلیل ثبت نشده است.
          </div>
        ) : (
          <EChartBox option={intentChartOption} height={260} />
        )}
      </section>

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
            برترین کلیدواژه‌های دارای حجم جستجوی واقعی
          </div>
          {!summary || summary.topKeywords.length === 0 ? (
            <div className="p-8 text-center text-slate-500">
              هنوز حجم جستجوی واقعی ثبت نشده است.
            </div>
          ) : (
            <table className="w-full text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2.5">کلیدواژه</th>
                  <th className="px-3 py-2.5">حجم ماهانه</th>
                  <th className="px-3 py-2.5">منبع</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {summary.topKeywords.map((kw) => (
                  <tr key={kw.linkId}>
                    <td className="px-3 py-2 font-medium">{kw.term}</td>
                    <td className="px-3 py-2 font-semibold text-teal-600 dark:text-teal-400">
                      {formatNumber(kw.avgMonthlySearches, numeralStyle)}
                    </td>
                    <td className="px-3 py-2 font-mono text-[11px]" dir="ltr">
                      {kw.providerName} ({kw.geoScope})
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
            برترین کلیدواژه‌های قصد خرید (Transactional)
          </div>
          {!summary || summary.topCommercialKeywords.length === 0 ? (
            <div className="p-8 text-center text-slate-500">
              هنوز کلیدواژه قصد خرید با داده واقعی ثبت نشده است.
            </div>
          ) : (
            <table className="w-full text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2.5">کلیدواژه</th>
                  <th className="px-3 py-2.5">حجم ماهانه</th>
                  <th className="px-3 py-2.5">رقابت</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {summary.topCommercialKeywords.map((kw) => (
                  <tr key={kw.linkId}>
                    <td className="px-3 py-2 font-medium">{kw.term}</td>
                    <td className="px-3 py-2 font-semibold text-emerald-600 dark:text-emerald-400">
                      {formatNumber(kw.avgMonthlySearches, numeralStyle)}
                    </td>
                    <td className="px-3 py-2 text-slate-500">{kw.competition || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </section>
    </div>
  );
}