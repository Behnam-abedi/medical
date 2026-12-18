import { useCallback, useEffect, useState } from "react";
import {
  deleteImportBatch,
  listImportBatches,
  type ImportBatchRecord,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";

interface ImportBatchesModalProps {
  open: boolean;
  onClose: () => void;
  onBatchDeleted: (deletedBatchId: number) => void;
  onFilterByBatch: (batch: { id: number; fileName: string }) => void;
}

export function ImportBatchesModal({
  open,
  onClose,
  onBatchDeleted,
  onFilterByBatch,
}: ImportBatchesModalProps) {
  const { numeralStyle, addToast } = useUI();

  const [batches, setBatches] = useState<ImportBatchRecord[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [deletingId, setDeletingId] = useState<number | null>(null);
  const [confirmTarget, setConfirmTarget] = useState<ImportBatchRecord | null>(null);

  const loadBatches = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listImportBatches(100);
      setBatches(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری لیست‌های واردشده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    if (open) {
      loadBatches();
    } else {
      setConfirmTarget(null);
    }
  }, [open, loadBatches]);

  if (!open) {
    return null;
  }

  const handleConfirmDelete = async () => {
    if (!confirmTarget) return;
    const target = confirmTarget;
    setConfirmTarget(null);
    setDeletingId(target.id);
    try {
      const res = await deleteImportBatch(target.id);
      addToast({
        title: res.message,
        description:
          res.deletedKeywords > 0 || res.deletedJobs > 0
            ? `${formatNumber(res.deletedKeywords, numeralStyle)} کلیدواژه بدون سابقه و ${formatNumber(res.deletedJobs, numeralStyle)} صف خالی نیز پاک‌سازی شدند.`
            : undefined,
        tone: "warning",
      });
      await loadBatches();
      onBatchDeleted(target.id);
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف لیست واردشده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <>
      <div
        className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
        role="dialog"
        aria-modal="true"
      >
        <div className="w-full max-w-4xl max-h-[88vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
          <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
            <div>
              <h2 className="text-base font-bold">مدیریت و حذف لیست‌های واردشده (Excel / CSV)</h2>
              <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
                هر فایل واردشده به‌صورت مستقل ردیابی می‌شود؛ می‌توانید هر لیست را همراه با تمام محصولات، دسته‌های اختصاصی و سوابق آن به‌طور کامل حذف کنید.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={isLoading || deletingId !== null}
                onClick={loadBatches}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
              >
                <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
                بروزرسانی
              </button>
              <button
                type="button"
                disabled={deletingId !== null}
                onClick={onClose}
                className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 disabled:opacity-40"
              >
                <Icon name="close" className="w-4 h-4" />
              </button>
            </div>
          </div>

          <div className="flex-1 overflow-y-auto p-5 space-y-3 text-xs">
            {isLoading && batches.length === 0 ? (
              <div className="py-12 text-center text-slate-500">
                در حال بارگذاری فهرست فایل‌های واردشده...
              </div>
            ) : batches.length === 0 ? (
              <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-8 text-center text-slate-500">
                هنوز هیچ لیست محصولی از طریق بخش ورود فایل ثبت نشده است.
              </div>
            ) : (
              batches.map((b) => (
                <div
                  key={b.id}
                  className="p-4 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/50 flex flex-wrap items-center justify-between gap-4"
                >
                  <div className="space-y-1.5 min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-slate-400">
                        #{formatNumber(b.id, numeralStyle)}
                      </span>
                      <span className="font-bold text-sm truncate" dir="ltr">
                        {b.fileName}
                      </span>
                      {b.sheetName && (
                        <StatusBadge label={`شیت: ${b.sheetName}`} tone="info" />
                      )}
                      {b.defaultSourceSite && (
                        <StatusBadge label={b.defaultSourceSite} tone="neutral" />
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-4 text-[11px] text-slate-600 dark:text-slate-400">
                      <span>
                        تاریخ ورود: <strong>{formatDateTime(b.createdAt, numeralStyle)}</strong>
                      </span>
                      <span>
                        ورود اولیه: <strong>{formatNumber(b.importedCount, numeralStyle)}</strong> محصول
                      </span>
                      <span>
                        باقی‌مانده فعال:{" "}
                        <strong className="text-teal-600 dark:text-teal-400">
                          {formatNumber(b.activeProductsCount, numeralStyle)}
                        </strong>
                      </span>
                      <span>
                        دسته‌های جدید فایل:{" "}
                        <strong>{formatNumber(b.createdCategoriesCount, numeralStyle)}</strong>
                      </span>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2 shrink-0">
                    <button
                      type="button"
                      disabled={deletingId !== null || b.activeProductsCount === 0}
                      onClick={() => {
                        onFilterByBatch({ id: b.id, fileName: b.fileName });
                        onClose();
                      }}
                      className="px-3 py-1.5 rounded-xl border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium disabled:opacity-40"
                    >
                      مشاهده در جدول
                    </button>
                    <button
                      type="button"
                      disabled={deletingId !== null}
                      onClick={() => setConfirmTarget(b)}
                      className="px-3.5 py-1.5 rounded-xl bg-rose-600 hover:bg-rose-700 text-white font-semibold disabled:opacity-40"
                    >
                      {deletingId === b.id ? "در حال حذف کامل..." : "حذف کامل این لیست"}
                    </button>
                  </div>
                </div>
              ))
            )}
          </div>

          <div className="px-5 py-3.5 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex items-center justify-between gap-3 text-[11px] text-slate-500">
            <span>
              حذف هر لیست تمام محصولات همان فایل، قیمت‌ها، امتیازها، تحلیل‌های AI، خطاها و دسته‌های اختصاصی آن را پاک کرده و سایر لیست‌ها را دست‌نخورده حفظ می‌کند.
            </span>
            <button
              type="button"
              disabled={deletingId !== null}
              onClick={onClose}
              className="px-4 py-2 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-slate-700 dark:text-slate-200 shrink-0"
            >
              بستن
            </button>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={confirmTarget !== null}
        title={`حذف کامل لیست «${confirmTarget?.fileName ?? ""}»`}
        description={`آیا مطمئن هستید؟ تمام ${formatNumber(confirmTarget?.activeProductsCount ?? 0, numeralStyle)} محصول باقی‌مانده از این فایل به همراه منابع، امتیازها، تحلیل‌های AI، صف‌های متوقف/خطاها و دسته‌بندی‌های اختصاصی این فایل به‌طور کامل از حافظه نرم‌افزار حذف می‌شوند. سایر فایل‌ها و داده‌های بازار دست‌نخورده می‌مانند.`}
        confirmLabel="بله، حذف کامل این لیست"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmDelete}
        onCancel={() => setConfirmTarget(null)}
      />
    </>
  );
}
