import { useMemo } from "react";
import type { EChartsOption } from "echarts";
import type { ProductTrendAnalysis } from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateOnly, formatNumber, formatYearMonth } from "../../utils/format";
import { StatusBadge } from "../ui/StatusBadge";
import { EChartBox } from "./EChartBox";

interface TrendChart24MProps {
  analysis: ProductTrendAnalysis;
  height?: number;
}

export function TrendChart24M({ analysis, height = 290 }: TrendChart24MProps) {
  const { theme, numeralStyle, calendarMode } = useUI();

  const mainOption = useMemo<EChartsOption>(() => {
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const labels = analysis.series24m.map((pt) =>
      formatYearMonth(pt.yearMonth, numeralStyle, calendarMode)
    );
    const seriesData = analysis.series24m.map((pt) => {
      if (pt.value === null) {
        return null;
      }
      if (pt.isPeak) {
        return {
          value: pt.value,
          symbolSize: 10,
          itemStyle: { color: "#f59e0b", borderColor: "#ffffff", borderWidth: 2 },
        };
      }
      return pt.value;
    });

    const unitLabel =
      analysis.dataNature === "relative_index"
        ? "شاخص نسبی (۰ تا ۱۰۰)"
        : "حجم جستجوی ماهانه";

    return {
      tooltip: {
        trigger: "axis",
        formatter: (params: unknown) => {
          const list = Array.isArray(params) ? params : [params];
          const first = list[0] as { dataIndex?: number } | undefined;
          const idx = first?.dataIndex ?? 0;
          const pt = analysis.series24m[idx];
          if (!pt) return "";
          const valText =
            pt.value !== null
              ? `<strong>${formatNumber(pt.value, numeralStyle)}</strong>`
              : `<span style="color:#f59e0b">بدون داده (No Data)</span>`;
          const ymLabel = formatYearMonth(pt.yearMonth, numeralStyle, calendarMode);
          const peakBadge = pt.isPeak ? " • <strong>ماه اوج</strong>" : "";
          return `<div style="direction:rtl;text-align:right;font-size:12px;">
            <div style="margin-bottom:4px;font-weight:700;">${ymLabel}${peakBadge}</div>
            <div>${unitLabel}: ${valText}</div>
          </div>`;
        },
      },
      grid: { left: 24, right: 24, top: 28, bottom: 52, containLabel: true },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: axisColor, rotate: 35, fontSize: 10 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        name: unitLabel,
        nameTextStyle: { color: axisColor, fontSize: 11 },
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: unitLabel,
          type: "line",
          smooth: 0.25,
          connectNulls: false, // قانون قطعی: ماه‌های فاقد داده به هم وصل نمی‌شوند و صفر ساختگی ندارند
          symbol: "circle",
          symbolSize: 6,
          lineStyle: { color: "#00baa4", width: 2.5 },
          itemStyle: { color: "#00baa4" },
          areaStyle: {
            color: isDark ? "rgba(0, 186, 164, 0.14)" : "rgba(0, 186, 164, 0.16)",
          },
          data: seriesData,
        },
      ],
    };
  }, [analysis, theme, numeralStyle, calendarMode]);

  const relativeTrend = analysis.relativeTrends?.[0] ?? null;

  const relativeOption = useMemo<EChartsOption | null>(() => {
    if (!relativeTrend || relativeTrend.points.length === 0) {
      return null;
    }
    const isDark = theme === "dark";
    const axisColor = isDark ? "#94a3b8" : "#475569";
    const splitColor = isDark ? "#1e293b" : "#e2e8f0";

    const formatTrendDate = (raw: string) => {
      const trimmed = raw.trim();
      if (/^\d{4}-\d{2}-\d{2}/.test(trimmed)) {
        return formatDateOnly(trimmed.slice(0, 10), numeralStyle, calendarMode);
      }
      if (/^\d{4}-\d{2}$/.test(trimmed)) {
        return formatYearMonth(trimmed, numeralStyle, calendarMode);
      }
      return trimmed;
    };

    return {
      tooltip: { trigger: "axis" },
      grid: { left: 24, right: 24, top: 24, bottom: 48, containLabel: true },
      xAxis: {
        type: "category",
        data: relativeTrend.points.map((p) => formatTrendDate(p.dateLabel)),
        axisLabel: { color: axisColor, rotate: 30, fontSize: 10 },
        axisLine: { lineStyle: { color: splitColor } },
      },
      yAxis: {
        type: "value",
        min: 0,
        max: 100,
        name: "شاخص نسبی Trends",
        nameTextStyle: { color: axisColor, fontSize: 11 },
        axisLabel: { color: axisColor, fontSize: 11 },
        splitLine: { lineStyle: { color: splitColor } },
      },
      series: [
        {
          name: relativeTrend.term || "Google Trends",
          type: "line",
          smooth: 0.2,
          connectNulls: false,
          lineStyle: { color: "#38bdf8", width: 2 },
          itemStyle: { color: "#38bdf8" },
          data: relativeTrend.points.map((p) => p.value),
        },
      ],
    };
  }, [relativeTrend, theme, numeralStyle, calendarMode]);

  if (analysis.series24m.length === 0) {
    return (
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 p-8 text-center text-xs text-slate-500">
        هیچ سری ماهانه‌ای برای ترسیم نمودار ۲۴ ماهه این محصول ثبت نشده است.
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-4 space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-bold">نمودار ۲۴ ماهه تقاضای جستجو</span>
            <StatusBadge
              label={`${analysis.providerName} (${analysis.geoScope})`}
              tone="info"
            />
            {analysis.missingMonthsCount > 0 && (
              <StatusBadge
                label={`${formatNumber(analysis.missingMonthsCount, numeralStyle)} ماه بدون داده (شکاف واقعی)`}
                tone="warning"
              />
            )}
          </div>
          {analysis.peakMonth && (
            <span className="text-[11px] text-amber-600 dark:text-amber-400 font-semibold">
              ماه اوج: {formatYearMonth(analysis.peakMonth, numeralStyle, calendarMode)}
            </span>
          )}
        </div>
        <EChartBox option={mainOption} height={height} />
      </div>

      {relativeOption && relativeTrend && analysis.dataNature !== "relative_index" && (
        <div className="rounded-xl border border-sky-500/30 bg-sky-500/5 p-4 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="flex items-center gap-2">
              <span className="font-bold">نمودار مجزای روند نسبی Google Trends (۰ تا ۱۰۰)</span>
              <StatusBadge label="Relative Index" tone="info" />
            </div>
            <span className="font-mono text-[11px] text-slate-500" dir="ltr">
              group: {relativeTrend.comparisonGroupId} ({relativeTrend.geoScope})
            </span>
          </div>
          <EChartBox option={relativeOption} height={220} />
        </div>
      )}
    </div>
  );
}