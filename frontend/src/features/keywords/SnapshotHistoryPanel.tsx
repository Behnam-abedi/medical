import { useCallback, useEffect, useState } from "react";
import {
  compareDataSnapshots,
  listDataSnapshots,
  listTrendsHistory,
  type DataSnapshotRecord,
  type SnapshotComparisonResult,
  type TrendsSeriesView,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";

interface SnapshotHistoryPanelProps {
  refreshTick: number;
}

function changeBadge(changeType: string): { label: string; tone: BadgeTone } {
  switch (changeType) {
    case "improved":
      return { label: "رشد تقاضا", tone: "success" };
    case "declined":
      return { label: "افت تقاضا", tone: "danger" };
    case "unchanged":
      return { label: "بدون تغییر", tone: "neutral" };
    case "incomparable":
      return { label: "منبع/محدوده نامتجانس", tone: "warning" };
    default:
      return { label: "تغییر وضعیت داده", tone: "info" };
  }
}

export function SnapshotHistoryPanel({ refreshTick }: SnapshotHistoryPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [snapshots, setSnapshots] = useState<DataSnapshotRecord[]>([]);
  const [trends, setTrends] = useState<TrendsSeriesView[]>([]);
  const [oldSnapId, setOldSnapId] = useState<string>("");
  const [newSnapId, setNewSnapId] = useState<string>("");
  const [comparison, setComparison] = useState<SnapshotComparisonResult | null>(null);
  const [isComparing, setIsComparing] = useState(false);

  const loadHistory = useCallback(async () => {
    try {
      const [snaps, trendList] = await Promise.all([
        listDataSnapshots(50),
        listTrendsHistory(null, null, 20),
      ]);
      setSnapshots(snaps);
      setTrends(trendList);
      if (snaps.length >= 2) {
        setNewSnapId((prev) => prev || String(snaps[0].id));
        setOldSnapId((prev) => prev || String(snaps[1].id));
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تاریخچه اسنپ‌شات‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  }, [addToast]);

  useEffect(() => {
    loadHistory();
  }, [loadHistory, refreshTick]);

  const handleCompare = async () => {
    const oldID = Number(oldSnapId);
    const newID = Number(newSnapId);
    if (!oldID || !newID || oldID === newID) {
      addToast({
        title: "لطفاً دو اسنپ‌شات متفاوت را برای مقایسه انتخاب کنید",
        tone: "warning",
      });
      return;
    }

    setIsComparing(true);
    try {
      const res = await compareDataSnapshots(oldID, newID, 200);
      setComparison(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در مقایسه دو دوره",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsComparing(false);
    }
  };

  return (
    <div className="space-y-5 text-xs">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold">مقایسه دو دوره / تاریخ مستقل (Compare With Previous Data)</h3>
            <p className="text-slate-500 dark:text-slate-400 mt-0.5">
              داده‌های جدید هرگز تاریخچه قبلی را بازنویسی نمی‌کنند؛ دو اسنپ‌شات را انتخاب کنید تا تغییرات واقعی محاسبه شوند.
            </p>
          </div>
          <StatusBadge label="Append-Only History" tone="success" dot />
        </div>

        <div className="grid grid-cols-1 md:grid-cols-12 gap-3 items-end">
          <div className="md:col-span-5 space-y-1">
            <label className="block text-slate-500">دوره قبلی (مبنا)</label>
            <select
              value={oldSnapId}
              onChange={(e) => setOldSnapId(e.target.value)}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value="">— انتخاب اسنپ‌شات قبلی —</option>
              {snapshots.map((s) => (
                <option key={s.id} value={s.id}>
                  #{formatNumber(s.id, numeralStyle)} — {s.scopeSummary || s.runType} ({formatDateTime(s.startedAt, numeralStyle)})
                </option>
              ))}
            </select>
          </div>

          <div className="md:col-span-5 space-y-1">
            <label className="block text-slate-500">دوره جدید (مقصد مقایسه)</label>
            <select
              value={newSnapId}
              onChange={(e) => setNewSnapId(e.target.value)}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value="">— انتخاب اسنپ‌شات جدید —</option>
              {snapshots.map((s) => (
                <option key={s.id} value={s.id}>
                  #{formatNumber(s.id, numeralStyle)} — {s.scopeSummary || s.runType} ({formatDateTime(s.startedAt, numeralStyle)})
                </option>
              ))}
            </select>
          </div>

          <div className="md:col-span-2">
            <button
              type="button"
              disabled={isComparing || snapshots.length < 2}
              onClick={handleCompare}
              className="w-full py-2 px-3 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
            >
              {isComparing ? "در حال مقایسه..." : "مقایسه دوره‌ها"}
            </button>
          </div>
        </div>

        {comparison && (
          <div className="space-y-3 pt-3 border-t border-slate-200 dark:border-slate-800">
            <div className="flex flex-wrap items-center gap-4">
              <span>موارد مشترک مقایسه‌شده: <strong>{formatNumber(comparison.totalCompared, numeralStyle)}</strong></span>
              <span className="text-emerald-600 dark:text-emerald-400">
                رشد: <strong>{formatNumber(comparison.improvedCount, numeralStyle)}</strong>
              </span>
              <span className="text-rose-600 dark:text-rose-400">
                افت: <strong>{formatNumber(comparison.declinedCount, numeralStyle)}</strong>
              </span>
              <span className="text-slate-500">
                بدون تغییر: <strong>{formatNumber(comparison.unchangedCount, numeralStyle)}</strong>
              </span>
            </div>

            {comparison.items.length === 0 ? (
              <p className="text-slate-500">کلیدواژه مشترکی میان این دو اسنپ‌شات یافت نشد.</p>
            ) : (
              <div className="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800">
                <table className="w-full text-right border-collapse">
                  <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                    <tr>
                      <th className="px-3 py-2.5">کلمه کلیدی</th>
                      <th className="px-3 py-2.5">منبع / محدوده</th>
                      <th className="px-3 py-2.5">مقدار قبلی</th>
                      <th className="px-3 py-2.5">مقدار جدید</th>
                      <th className="px-3 py-2.5">تغییر مطلق</th>
                      <th className="px-3 py-2.5">درصد تغییر</th>
                      <th className="px-3 py-2.5">نتیجه</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                    {comparison.items.map((it) => {
                      const badge = changeBadge(it.changeType);
                      return (
                        <tr key={it.keywordId}>
                          <td className="px-3 py-2 font-medium">{it.term}</td>
                          <td className="px-3 py-2 font-mono text-[11px]" dir="ltr">
                            {it.providerName} ({it.geoScope})
                          </td>
                          <td className="px-3 py-2">{formatNumber(it.oldVolume, numeralStyle)}</td>
                          <td className="px-3 py-2 font-semibold">{formatNumber(it.newVolume, numeralStyle)}</td>
                          <td className="px-3 py-2">
                            {it.deltaAbs !== null
                              ? `${it.deltaAbs > 0 ? "+" : ""}${formatNumber(it.deltaAbs, numeralStyle)}`
                              : "—"}
                          </td>
                          <td className="px-3 py-2">
                            {it.deltaPct !== null
                              ? `${it.deltaPct > 0 ? "+" : ""}${formatNumber(it.deltaPct, numeralStyle)}٪`
                              : "—"}
                          </td>
                          <td className="px-3 py-2">
                            <StatusBadge label={badge.label} tone={badge.tone} />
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
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="px-5 py-3.5 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
          فهرست اسنپ‌شات‌های ثبت‌شده ({formatNumber(snapshots.length, numeralStyle)})
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-4 py-2.5">شناسه</th>
                <th className="px-4 py-2.5">نوع اجرا / توضیح</th>
                <th className="px-4 py-2.5">داده موجود</th>
                <th className="px-4 py-2.5">No Data</th>
                <th className="px-4 py-2.5">خطا</th>
                <th className="px-4 py-2.5">تاریخ ثبت</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {snapshots.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-6 py-8 text-center text-slate-500">
                    هنوز هیچ اسنپ‌شات داده‌ای وارد نشده است. از تب «ورود داده‌های رسمی و گوگل» اولین فایل خود را وارد کنید.
                  </td>
                </tr>
              ) : (
                snapshots.map((s) => (
                  <tr key={s.id}>
                    <td className="px-4 py-2.5 font-mono">#{formatNumber(s.id, numeralStyle)}</td>
                    <td className="px-4 py-2.5">
                      <div className="font-medium">{s.scopeSummary || s.runType}</div>
                      <div className="text-[11px] font-mono text-slate-400" dir="ltr">{s.runType}</div>
                    </td>
                    <td className="px-4 py-2.5 text-emerald-600 dark:text-emerald-400 font-semibold">
                      {formatNumber(s.completedCount, numeralStyle)}
                    </td>
                    <td className="px-4 py-2.5 text-amber-600 dark:text-amber-400">
                      {formatNumber(s.noDataCount, numeralStyle)}
                    </td>
                    <td className="px-4 py-2.5 text-rose-600 dark:text-rose-400">
                      {formatNumber(s.failedCount, numeralStyle)}
                    </td>
                    <td className="px-4 py-2.5 whitespace-nowrap text-slate-500">
                      {formatDateTime(s.startedAt, numeralStyle)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      {trends.length > 0 && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
          <div className="px-5 py-3.5 border-b border-slate-200 dark:border-slate-800 font-bold text-sm">
            سری‌های زمانی Google Trends ذخیره‌شده ({formatNumber(trends.length, numeralStyle)})
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-500 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-4 py-2.5">عبارت</th>
                  <th className="px-4 py-2.5">گروه نرمال‌سازی (Comparison Group)</th>
                  <th className="px-4 py-2.5">محدوده</th>
                  <th className="px-4 py-2.5">بازه زمانی</th>
                  <th className="px-4 py-2.5">تعداد نقاط</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {trends.map((t) => (
                  <tr key={t.id}>
                    <td className="px-4 py-2.5 font-medium">{t.term || "—"}</td>
                    <td className="px-4 py-2.5 font-mono text-[11px]" dir="ltr">{t.comparisonGroupId}</td>
                    <td className="px-4 py-2.5">{t.geoScope}</td>
                    <td className="px-4 py-2.5 font-mono text-[11px]" dir="ltr">
                      {t.periodStart} → {t.periodEnd}
                    </td>
                    <td className="px-4 py-2.5">{formatNumber(t.points.length, numeralStyle)} نقطه</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  );
}