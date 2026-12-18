import { useEffect, useState } from "react";
import {
  exportProducts,
  getExportColumns,
  selectExportPath,
  type ExportColumnSpec,
  type ExportResult,
  type ProductListQuery,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface ExportModalProps {
  open: boolean;
  filteredTotal: number;
  activeQuery: ProductListQuery;
  onClose: () => void;
}

type ExportFormat = "xlsx" | "csv";
type ExportMode = "combined" | "base_only" | "analytics_only" | "separate_sheets";

export function ExportModal({
  open,
  filteredTotal,
  activeQuery,
  onClose,
}: ExportModalProps) {
  const { numeralStyle, calendarMode, addToast } = useUI();

  const [columns, setColumns] = useState<ExportColumnSpec[]>([]);
  const [selectedKeys, setSelectedKeys] = useState<string[]>([]);
  const [format, setFormat] = useState<ExportFormat>("xlsx");
  const [mode, setMode] = useState<ExportMode>("combined");
  const [isExporting, setIsExporting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [result, setResult] = useState<ExportResult | null>(null);

  useEffect(() => {
    if (!open) {
      setErrorMsg(null);
      setResult(null);
      return;
    }

    getExportColumns()
      .then((specs) => {
        setColumns(specs);
        setSelectedKeys(specs.filter((c) => c.defaultChecked).map((c) => c.key));
      })
      .catch((err: unknown) => {
        setErrorMsg(err instanceof Error ? err.message : "خطا در خواندن ستون‌های خروجی");
      });
  }, [open]);

  if (!open) {
    return null;
  }

  const baseCols = columns.filter((c) => c.group === "base");
  const analyticsCols = columns.filter((c) => c.group === "analytics");

  const toggleColumn = (key: string) => {
    setSelectedKeys((prev) =>
      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]
    );
  };

  const selectGroup = (group: "base" | "analytics", selectAll: boolean) => {
    const groupKeys = columns.filter((c) => c.group === group).map((c) => c.key);
    if (selectAll) {
      setSelectedKeys((prev) => Array.from(new Set([...prev, ...groupKeys])));
    } else {
      setSelectedKeys((prev) => prev.filter((k) => !groupKeys.includes(k)));
    }
  };

  const handleFormatChange = (nextFormat: ExportFormat) => {
    setFormat(nextFormat);
    if (nextFormat === "csv" && mode === "separate_sheets") {
      setMode("combined");
    }
  };

  const handleRunExport = async () => {
    if (selectedKeys.length === 0) {
      setErrorMsg("حداقل یک ستون باید برای خروجی انتخاب شود.");
      return;
    }

    setErrorMsg(null);
    setResult(null);

    try {
      const targetPath = await selectExportPath(format);
      if (!targetPath) {
        return;
      }

      setIsExporting(true);
      const exportRes = await exportProducts({
        format,
        mode,
        columns: selectedKeys,
        query: activeQuery,
        outputPath: targetPath,
        calendarMode,
      });

      setResult(exportRes);
      addToast({
        title: "فایل خروجی با موفقیت ذخیره شد",
        description: `${formatNumber(exportRes.exportedRows, numeralStyle)} محصول مطابق فیلترهای فعال ذخیره شد.`,
        tone: "success",
      });
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : "خطا در تولید فایل خروجی");
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
      role="dialog"
      aria-modal="true"
    >
      <div className="w-full max-w-3xl max-h-[88vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2.5">
              <h2 className="text-base font-bold">خروجی گرفتن از لیست فیلترشده</h2>
              <StatusBadge
                label={`${formatNumber(filteredTotal, numeralStyle)} محصول منطبق با فیلتر`}
                tone="info"
              />
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              خروجی دقیقاً مطابق فیلترها و مرتب‌سازی فعال فعلی ایجاد می‌شود و هیچ محصول اضافه‌ای وارد آن نخواهد شد.
            </p>
          </div>
          <button
            type="button"
            disabled={isExporting}
            onClick={onClose}
            className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
          >
            <Icon name="close" className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-5 text-xs">
          {errorMsg && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3.5 text-rose-700 dark:text-rose-300">
              {errorMsg}
            </div>
          )}

          {result && (
            <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-4 space-y-2 text-emerald-800 dark:text-emerald-300">
              <div className="font-bold">خروجی با موفقیت ذخیره شد</div>
              <div className="flex flex-wrap gap-4">
                <span>تعداد ردیف: <strong>{formatNumber(result.exportedRows, numeralStyle)}</strong></span>
                <span>تعداد ستون: <strong>{formatNumber(result.columnCount, numeralStyle)}</strong></span>
                <span>زمان اجرا: <strong>{formatNumber(result.durationMs, numeralStyle)} ms</strong></span>
              </div>
              <code
                dir="ltr"
                className="block p-2 rounded-lg bg-white/70 dark:bg-slate-950/80 text-[11px] break-all"
              >
                {result.filePath}
              </code>
            </div>
          )}

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div className="space-y-2">
              <label className="block font-semibold">فرمت فایل خروجی</label>
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  onClick={() => handleFormatChange("xlsx")}
                  className={`py-2.5 px-3 rounded-xl border font-medium ${
                    format === "xlsx"
                      ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300"
                      : "border-slate-200 dark:border-slate-700"
                  }`}
                >
                  Excel (.xlsx)
                </button>
                <button
                  type="button"
                  onClick={() => handleFormatChange("csv")}
                  className={`py-2.5 px-3 rounded-xl border font-medium ${
                    format === "csv"
                      ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300"
                      : "border-slate-200 dark:border-slate-700"
                  }`}
                >
                  CSV (UTF-8 BOM)
                </button>
              </div>
            </div>

            <div className="space-y-2">
              <label className="block font-semibold">نحوه تفکیک اطلاعات پایه و تحلیلی</label>
              <select
                value={mode}
                onChange={(e) => setMode(e.target.value as ExportMode)}
                className="w-full px-3 py-2.5 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
              >
                <option value="combined">یکجا (اطلاعات پایه + تحلیلی در یک جدول)</option>
                <option value="base_only">فقط اطلاعات پایه محصولات</option>
                <option value="analytics_only">فقط اطلاعات تحلیلی (همراه با شناسه و نام)</option>
                {format === "xlsx" && (
                  <option value="separate_sheets">دو شیت مجزا در اکسل (پایه + تحلیلی)</option>
                )}
              </select>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div
              className={`rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3 ${
                mode === "analytics_only" ? "opacity-50" : ""
              }`}
            >
              <div className="flex items-center justify-between">
                <span className="font-bold">ستون‌های اطلاعات پایه</span>
                <div className="flex items-center gap-2 text-[11px]">
                  <button
                    type="button"
                    onClick={() => selectGroup("base", true)}
                    className="text-teal-600 dark:text-teal-400 hover:underline"
                  >
                    همه
                  </button>
                  <button
                    type="button"
                    onClick={() => selectGroup("base", false)}
                    className="text-slate-500 hover:underline"
                  >
                    هیچ‌کدام
                  </button>
                </div>
              </div>

              <div className="space-y-2 max-h-56 overflow-y-auto">
                {baseCols.map((col) => (
                  <label key={col.key} className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={selectedKeys.includes(col.key)}
                      onChange={() => toggleColumn(col.key)}
                      className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                    />
                    <span>{col.label}</span>
                  </label>
                ))}
              </div>
            </div>

            <div
              className={`rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3 ${
                mode === "base_only" ? "opacity-50" : ""
              }`}
            >
              <div className="flex items-center justify-between">
                <span className="font-bold">ستون‌های اطلاعات تحلیلی</span>
                <div className="flex items-center gap-2 text-[11px]">
                  <button
                    type="button"
                    onClick={() => selectGroup("analytics", true)}
                    className="text-teal-600 dark:text-teal-400 hover:underline"
                  >
                    همه
                  </button>
                  <button
                    type="button"
                    onClick={() => selectGroup("analytics", false)}
                    className="text-slate-500 hover:underline"
                  >
                    هیچ‌کدام
                  </button>
                </div>
              </div>

              <div className="space-y-2 max-h-56 overflow-y-auto">
                {analyticsCols.map((col) => (
                  <label key={col.key} className="flex items-center gap-2 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={selectedKeys.includes(col.key)}
                      onChange={() => toggleColumn(col.key)}
                      className="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                    />
                    <span>{col.label}</span>
                  </label>
                ))}
              </div>
            </div>
          </div>
        </div>

        <div className="px-5 py-3.5 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex items-center justify-between gap-3">
          <span className="text-[11px] text-slate-500">
            فیلدهای بدون داده در خروجی به‌صورت خالی ثبت می‌شوند (هرگز عدد صفر ساختگی درج نمی‌شود).
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={isExporting}
              onClick={onClose}
              className="px-4 py-2 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
            >
              بستن
            </button>
            <button
              type="button"
              disabled={isExporting || filteredTotal === 0 || selectedKeys.length === 0}
              onClick={handleRunExport}
              className="px-5 py-2 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40"
            >
              {isExporting
                ? "در حال تولید فایل خروجی..."
                : `ذخیره خروجی (${formatNumber(filteredTotal, numeralStyle)} محصول)`}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}