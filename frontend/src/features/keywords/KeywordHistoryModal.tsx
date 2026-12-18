import { useEffect, useState } from "react";
import {
  getKeywordMetricHistory,
  type KeywordMetricHistoryView,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber, formatYearMonth } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface KeywordHistoryModalProps {
  keyword: { id: number; term: string } | null;
  onClose: () => void;
}

export function KeywordHistoryModal({ keyword, onClose }: KeywordHistoryModalProps) {
  const { numeralStyle } = useUI();

  const [records, setRecords] = useState<KeywordMetricHistoryView[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  useEffect(() => {
    if (!keyword) {
      setRecords([]);
      return;
    }
    setIsLoading(true);
    getKeywordMetricHistory(keyword.id, 24)
      .then((list) => setRecords(list))
      .catch(() => setRecords([]))
      .finally(() => setIsLoading(false));
  }, [keyword]);

  if (!keyword) {
    return null;
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
      role="dialog"
      aria-modal="true"
    >
      <div className="w-full max-w-3xl max-h-[85vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold">تاریخچه Append-Only کلیدواژه: «{keyword.term}»</h3>
            <div className="text-[11px] text-slate-500 mt-0.5">
              تمام رکوردهای تاریخی بدون بازنویسی؛ ماه‌های فاقد داده بدون عدد مصنوعی نمایش داده می‌شوند.
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
          >
            <Icon name="close" className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4 text-xs">
          {isLoading ? (
            <div className="py-10 text-center text-slate-500">در حال بارگذاری تاریخچه...</div>
          ) : records.length === 0 ? (
            <div className="py-10 text-center text-slate-500">
              هنوز هیچ رکورد تاریخی از منابع خارجی برای این کلمه کلیدی ثبت نشده است.
            </div>
          ) : (
            records.map((rec) => (
              <div
                key={rec.id}
                className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 p-4 space-y-3"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <StatusBadge
                      label={rec.dataStatus}
                      tone={
                        rec.dataStatus === "data_available"
                          ? "success"
                          : rec.dataStatus === "no_data"
                          ? "warning"
                          : "danger"
                      }
                    />
                    <span className="font-mono text-[11px]" dir="ltr">
                      {rec.providerName} • {rec.geoScope} • {rec.dataNature}
                    </span>
                  </div>
                  <span className="text-[11px] text-slate-500">
                    {formatDateTime(rec.fetchedAt, numeralStyle)}
                  </span>
                </div>

                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11px]">
                  <div>
                    حجم ماهانه: <strong>{formatNumber(rec.avgMonthlySearches, numeralStyle)}</strong>
                  </div>
                  <div>
                    رقابت: <strong>{rec.competition || "—"}</strong>
                  </div>
                  <div>
                    شاخص رقابت: <strong>{formatNumber(rec.competitionIndex, numeralStyle)}</strong>
                  </div>
                  <div>
                    Snapshot: <strong>{rec.snapshotId ? `#${formatNumber(rec.snapshotId, numeralStyle)}` : "—"}</strong>
                  </div>
                </div>

                {rec.monthlyVolumes.length > 0 && (
                  <div className="pt-2 border-t border-slate-200/70 dark:border-slate-800 space-y-1.5">
                    <div className="font-semibold text-[11px]">
                      سری ماهانه ثبت‌شده ({formatNumber(rec.monthlyVolumes.length, numeralStyle)} ماه):
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {rec.monthlyVolumes.map((mv) => (
                        <div
                          key={mv.id}
                          className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-[11px]"
                        >
                          <span className="font-mono text-slate-500 ml-1.5" dir="ltr">
                            {formatYearMonth(mv.yearMonth, numeralStyle)}:
                          </span>
                          <strong>
                            {mv.searchVolume !== null
                              ? formatNumber(mv.searchVolume, numeralStyle)
                              : "بدون داده"}
                          </strong>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  );
}