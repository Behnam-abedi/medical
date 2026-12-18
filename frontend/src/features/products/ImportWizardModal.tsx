import { useState } from "react";
import {
  deleteImportBatch,
  importProductsFile,
  inspectImportFile,
  selectImportFile,
  type ColumnMapping,
  type FileInspectResult,
  type ImportBatchResult,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";

interface ImportWizardModalProps {
  open: boolean;
  onClose: () => void;
  onImportSuccess: (result: ImportBatchResult) => void;
  onBatchDeleted?: () => void;
}

interface MappingFieldSpec {
  key: keyof ColumnMapping;
  label: string;
  required?: boolean;
  hint: string;
}

const MAPPING_FIELDS: MappingFieldSpec[] = [
  { key: "name", label: "نام محصول", required: true, hint: "تنها فیلد الزامی برای ورود" },
  { key: "brand", label: "برند", hint: "اختیاری" },
  { key: "category", label: "دسته‌بندی", hint: "اختیاری (به‌صورت خام ذخیره می‌شود و بعداً قابل استخراج به‌عنوان پیشنهاد است)" },
  { key: "sellPrice", label: "قیمت فروش (تومان)", hint: "اختیاری — مستقل از امتیاز تقاضا" },
  { key: "buyPrice", label: "قیمت خرید (تومان)", hint: "اختیاری" },
  { key: "stockStatus", label: "وضعیت موجودی", hint: "موجود / ناموجود / تماس" },
  { key: "sourceSite", label: "نام سایت منبع", hint: "اختیاری" },
  { key: "sourceUrl", label: "آدرس محصول در سایت منبع", hint: "اختیاری" },
  { key: "externalCode", label: "شناسه / کد محصول", hint: "اختیاری (SKU یا ID)" },
  { key: "rawKeywords", label: "کلمات کلیدی احتمالی", hint: "اختیاری" },
  { key: "description", label: "توضیحات محصول", hint: "اختیاری" },
];

export function ImportWizardModal({
  open,
  onClose,
  onImportSuccess,
  onBatchDeleted,
}: ImportWizardModalProps) {
  const { numeralStyle, addToast } = useUI();

  const [inspectData, setInspectData] = useState<FileInspectResult | null>(null);
  const [mapping, setMapping] = useState<ColumnMapping | null>(null);
  const [defaultSourceSite, setDefaultSourceSite] = useState("");
  const [isInspecting, setIsInspecting] = useState(false);
  const [isImporting, setIsImporting] = useState(false);
  const [isDeletingBatch, setIsDeletingBatch] = useState(false);
  const [confirmUndoImportOpen, setConfirmUndoImportOpen] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [importResult, setImportResult] = useState<ImportBatchResult | null>(null);

  if (!open) {
    return null;
  }

  const handleResetAndClose = () => {
    if (isImporting || isDeletingBatch) {
      return;
    }
    setInspectData(null);
    setMapping(null);
    setDefaultSourceSite("");
    setErrorMessage(null);
    setImportResult(null);
    setConfirmUndoImportOpen(false);
    onClose();
  };

  const handleConfirmDeleteImportedBatch = async () => {
    const batchId = importResult?.importBatchId;
    setConfirmUndoImportOpen(false);
    if (!batchId) return;

    setIsDeletingBatch(true);
    setErrorMessage(null);
    try {
      const res = await deleteImportBatch(batchId);
      addToast({
        title: res.message,
        tone: "warning",
      });
      setInspectData(null);
      setMapping(null);
      setDefaultSourceSite("");
      setImportResult(null);
      onBatchDeleted?.();
      onClose();
    } catch (err: unknown) {
      setErrorMessage(err instanceof Error ? err.message : "خطا در حذف لیست واردشده");
    } finally {
      setIsDeletingBatch(false);
    }
  };

  const handlePickFile = async () => {
    setErrorMessage(null);
    setImportResult(null);
    try {
      const filePath = await selectImportFile();
      if (!filePath) {
        return;
      }
      setIsInspecting(true);
      const inspected = await inspectImportFile(filePath, "");
      setInspectData(inspected);
      setMapping(inspected.suggestedMapping);
    } catch (err: unknown) {
      setErrorMessage(err instanceof Error ? err.message : "خطا در بررسی فایل انتخاب‌شده");
    } finally {
      setIsInspecting(false);
    }
  };

  const handleSheetChange = async (sheetName: string) => {
    if (!inspectData) {
      return;
    }
    setIsInspecting(true);
    setErrorMessage(null);
    try {
      const inspected = await inspectImportFile(inspectData.filePath, sheetName);
      setInspectData(inspected);
      setMapping(inspected.suggestedMapping);
    } catch (err: unknown) {
      setErrorMessage(err instanceof Error ? err.message : "خطا در تغییر شیت Excel");
    } finally {
      setIsInspecting(false);
    }
  };

  const handleMappingChange = (field: keyof ColumnMapping, value: string) => {
    if (!mapping) {
      return;
    }
    setMapping({
      ...mapping,
      [field]: Number(value),
    });
  };

  const handleRunImport = async () => {
    if (!inspectData || !mapping) {
      return;
    }
    if (mapping.name < 0) {
      setErrorMessage("ستون «نام محصول» الزامی است و باید پیش از شروع انتخاب شود.");
      return;
    }

    setIsImporting(true);
    setErrorMessage(null);
    try {
      const result = await importProductsFile({
        filePath: inspectData.filePath,
        sheetName: inspectData.selectedSheet,
        mapping,
        defaultSourceSite: defaultSourceSite.trim(),
      });
      setImportResult(result);
      onImportSuccess(result);
      addToast({
        title: "ورود فایل محصولات با موفقیت انجام شد",
        description: `${formatNumber(result.importedCount, numeralStyle)} محصول در ${formatNumber(result.durationMs, numeralStyle)} میلی‌ثانیه ثبت شد.`,
        tone: "success",
      });
    } catch (err: unknown) {
      setErrorMessage(err instanceof Error ? err.message : "خطا هنگام ثبت محصولات در دیتابیس");
    } finally {
      setIsImporting(false);
    }
  };

  return (
    <>
      <div
        className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
        role="dialog"
        aria-modal="true"
      >
      <div className="w-full max-w-5xl max-h-[90vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
          <div>
            <h2 className="text-base font-bold">ورود فایل محصولات (Excel / CSV)</h2>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              تشخیص خودکار ستون‌ها، امکان نگاشت دستی و ثبت اتمیک بدون ادغام خودکار محصولات
            </p>
          </div>
          <button
            type="button"
            disabled={isImporting}
            onClick={handleResetAndClose}
            className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 disabled:opacity-40"
          >
            <Icon name="close" className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-5">
          {errorMessage && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3.5 text-xs text-rose-700 dark:text-rose-300">
              {errorMessage}
            </div>
          )}

          <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-4 flex flex-wrap items-center justify-between gap-4">
            <div className="space-y-1 min-w-0">
              <div className="text-xs font-semibold">
                {inspectData ? inspectData.fileName : "هنوز فایلی انتخاب نشده است"}
              </div>
              {inspectData ? (
                <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-500 dark:text-slate-400">
                  <StatusBadge label={inspectData.fileType.toUpperCase()} tone="info" />
                  <span>
                    تعداد ردیف داده: {formatNumber(inspectData.estimatedRows, numeralStyle)}
                  </span>
                  <span>
                    تعداد ستون: {formatNumber(inspectData.headers.length, numeralStyle)}
                  </span>
                </div>
              ) : (
                <p className="text-xs text-slate-500 dark:text-slate-400">
                  فرمت‌های پشتیبانی‌شده: Excel (.xlsx) و CSV (.csv) با انکودینگ UTF-8
                </p>
              )}
            </div>

            <div className="flex items-center gap-2.5">
              {inspectData && inspectData.sheets.length > 1 && (
                <select
                  value={inspectData.selectedSheet}
                  disabled={isInspecting || isImporting}
                  onChange={(e) => handleSheetChange(e.target.value)}
                  className="px-3 py-2 text-xs rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                >
                  {inspectData.sheets.map((sheet) => (
                    <option key={sheet} value={sheet}>
                      شیت: {sheet}
                    </option>
                  ))}
                </select>
              )}

              <button
                type="button"
                onClick={handlePickFile}
                disabled={isInspecting || isImporting}
                className="px-4 py-2 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-50 transition-colors"
              >
                {isInspecting
                  ? "در حال بررسی فایل..."
                  : inspectData
                  ? "تغییر فایل انتخاب‌شده"
                  : "انتخاب فایل Excel یا CSV"}
              </button>
            </div>
          </section>

          {importResult && (
            <section className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-4 space-y-3 text-xs">
              <div className="font-bold text-emerald-700 dark:text-emerald-300">
                گزارش نهایی ورود فایل
              </div>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                <div className="p-2.5 rounded-lg bg-white/70 dark:bg-slate-900/70">
                  <div className="text-slate-500">محصولات ثبت‌شده</div>
                  <div className="text-base font-bold mt-0.5">
                    {formatNumber(importResult.importedCount, numeralStyle)}
                  </div>
                </div>
                <div className="p-2.5 rounded-lg bg-white/70 dark:bg-slate-900/70">
                  <div className="text-slate-500">ردیف‌های بدون نام (رد شده)</div>
                  <div className="text-base font-bold mt-0.5">
                    {formatNumber(importResult.skippedEmptyNameCount, numeralStyle)}
                  </div>
                </div>
                <div className="p-2.5 rounded-lg bg-white/70 dark:bg-slate-900/70">
                  <div className="text-slate-500">دسته‌بندی خودکار</div>
                  <div className="text-base font-bold mt-0.5">
                    {formatNumber(importResult.createdCategoriesCount, numeralStyle)}
                  </div>
                </div>
                <div className="p-2.5 rounded-lg bg-white/70 dark:bg-slate-900/70">
                  <div className="text-slate-500">زمان اجرا</div>
                  <div className="text-base font-bold mt-0.5">
                    {formatNumber(importResult.durationMs, numeralStyle)} ms
                  </div>
                </div>
              </div>

              <div className="text-[11px] text-emerald-800 dark:text-emerald-200/90">
                نکته: دسته‌بندی‌های موجود در فایل به‌صورت خودکار ساخته نمی‌شوند؛ هر زمان بخواهید می‌توانید از بخش «مدیریت دسته‌بندی‌ها ← استخراج دسته‌های موجود در فایل‌ها» آن‌ها را به‌عنوان پیشنهاد بررسی و تأیید کنید.
              </div>

              {importResult.warnings.length > 0 && (
                <div className="space-y-1 pt-2 border-t border-emerald-500/20 text-[11px] text-amber-700 dark:text-amber-300">
                  <div className="font-semibold">
                    هشدارهای غیرمتوقف‌کننده ({formatNumber(importResult.unparsedPriceCount, numeralStyle)} مورد قیمت غیرعددی):
                  </div>
                  <ul className="list-disc list-inside space-y-0.5">
                    {importResult.warnings.map((w) => (
                      <li key={w}>{w}</li>
                    ))}
                  </ul>
                </div>
              )}
            </section>
          )}

          {inspectData && mapping && !importResult && (
            <>
              <section className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="text-sm font-bold">نگاشت ستون‌های فایل به فیلدهای سیستم</h3>
                  <div className="flex items-center gap-2 text-xs">
                    <label className="text-slate-500 dark:text-slate-400">
                      نام سایت منبع پیش‌فرض (در صورت نبود ستون منبع):
                    </label>
                    <input
                      type="text"
                      value={defaultSourceSite}
                      onChange={(e) => setDefaultSourceSite(e.target.value)}
                      placeholder="مثلاً: darman-kala.ir"
                      className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs w-48"
                    />
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                  {MAPPING_FIELDS.map((field) => (
                    <div
                      key={field.key}
                      className="p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/40 space-y-1.5"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <label className="text-xs font-semibold">
                          {field.label}
                          {field.required && <span className="text-rose-500 mr-1">*</span>}
                        </label>
                        <span className="text-[10px] text-slate-500">{field.hint}</span>
                      </div>
                      <select
                        value={mapping[field.key]}
                        onChange={(e) => handleMappingChange(field.key, e.target.value)}
                        className="w-full px-2.5 py-1.5 text-xs rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                      >
                        <option value={-1}>— نگاشت نشود —</option>
                        {inspectData.headers.map((header, idx) => (
                          <option key={`${idx}-${header}`} value={idx}>
                            ستون {formatNumber(idx + 1, numeralStyle)}: {header}
                          </option>
                        ))}
                      </select>
                    </div>
                  ))}
                </div>
              </section>

              <section className="space-y-2">
                <h3 className="text-sm font-bold">
                  پیش‌نمایش داده‌های فایل ({formatNumber(inspectData.sampleRows.length, numeralStyle)} ردیف اول)
                </h3>
                <div className="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800">
                  <table className="w-full text-xs text-right border-collapse">
                    <thead className="bg-slate-100 dark:bg-slate-800/80 text-slate-700 dark:text-slate-200">
                      <tr>
                        {inspectData.headers.map((h, i) => (
                          <th key={`${i}-${h}`} className="px-3 py-2 font-semibold whitespace-nowrap border-b border-slate-200 dark:border-slate-700">
                            {h}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                      {inspectData.sampleRows.map((row, rIdx) => (
                        <tr key={rIdx} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                          {row.map((cell, cIdx) => (
                            <td key={cIdx} className="px-3 py-2 max-w-[220px] truncate text-slate-600 dark:text-slate-300">
                              {cell || "—"}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            </>
          )}
        </div>

        <div className="px-5 py-3.5 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex items-center justify-between gap-3">
          <div className="text-[11px] text-slate-500 dark:text-slate-400">
            قانون حفاظت داده: محصولات تکراری به‌صورت خودکار ادغام نمی‌شوند و نبود قیمت مانع ثبت نیست.
          </div>
          <div className="flex items-center gap-2">
            {importResult && importResult.importBatchId && (
              <button
                type="button"
                disabled={isDeletingBatch}
                onClick={() => setConfirmUndoImportOpen(true)}
                className="px-4 py-2 rounded-xl text-xs font-semibold bg-rose-600 hover:bg-rose-700 text-white disabled:opacity-40"
              >
                {isDeletingBatch ? "در حال حذف کامل لیست..." : "لغو ورود و حذف این لیست"}
              </button>
            )}
            <button
              type="button"
              disabled={isImporting || isDeletingBatch}
              onClick={handleResetAndClose}
              className="px-4 py-2 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50"
            >
              {importResult ? "بستن" : "انصراف"}
            </button>
            {inspectData && mapping && !importResult && (
              <button
                type="button"
                disabled={isImporting || mapping.name < 0}
                onClick={handleRunImport}
                className="px-5 py-2 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40 transition-colors"
              >
                {isImporting
                  ? "در حال ثبت در دیتابیس SQLite..."
                  : `شروع ورود ${formatNumber(inspectData.estimatedRows, numeralStyle)} ردیف`}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>

    <ConfirmDialog
      open={confirmUndoImportOpen}
      title="لغو ورود و حذف کامل این لیست"
      description={`تمام ${formatNumber(importResult?.importedCount ?? 0, numeralStyle)} محصولی که از فایل «${inspectData?.fileName ?? ""}» وارد شدند به همراه دسته‌های جدید آن به‌طور کامل حذف می‌شوند. آیا مطمئن هستید؟`}
      confirmLabel="بله، حذف این لیست"
      cancelLabel="انصراف"
      tone="danger"
      onConfirm={handleConfirmDeleteImportedBatch}
      onCancel={() => setConfirmUndoImportOpen(false)}
    />
    </>
  );
}