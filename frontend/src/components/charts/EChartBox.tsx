import { useEffect, useRef } from "react";
import * as echarts from "echarts";
import { useUI } from "../../context/UIContext";

interface EChartBoxProps {
  option: echarts.EChartsOption;
  height?: number;
  className?: string;
}

export function EChartBox({ option, height = 300, className = "" }: EChartBoxProps) {
  const { theme } = useUI();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const instanceRef = useRef<echarts.ECharts | null>(null);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const chart = echarts.init(el, undefined, { renderer: "canvas" });
    instanceRef.current = chart;

    const resizeObserver = new ResizeObserver(() => {
      chart.resize();
    });
    resizeObserver.observe(el);

    return () => {
      resizeObserver.disconnect();
      chart.dispose();
      instanceRef.current = null;
    };
  }, []);

  useEffect(() => {
    const chart = instanceRef.current;
    if (!chart) return;

    const textColor = theme === "dark" ? "#cbd5e1" : "#334155";
    const mergedOption: echarts.EChartsOption = {
      backgroundColor: "transparent",
      textStyle: {
        fontFamily: "'Vazirmatn', 'IRANYekan', system-ui, sans-serif",
        color: textColor,
      },
      ...option,
    };

    chart.setOption(mergedOption, { notMerge: true });
  }, [option, theme]);

  return (
    <div
      ref={containerRef}
      style={{ height: `${height}px`, width: "100%" }}
      className={className}
    />
  );
}