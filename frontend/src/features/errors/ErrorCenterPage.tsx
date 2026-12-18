import { useCallback, useEffect, useMemo, useState } from "react";
import {
  exportErrors,
  getErrorSummary,
  getProductRetryHistory,
  listErrors,
  removeErrorsFromQueue,
  resolveErrorItems,
  retryAllOpenErrors,
  retryErrorItems,
  selectErrorExportPath,
  type ErrorListResult,
  type ErrorQuery,
  type ErrorRecordItem,
  type ErrorSummary,
  type SystemLogItem,
} from "../../lib/bridge";
import { clearAllErrors, deleteErrorItems } from "../../lib/errorBridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";

interface ErrorCenterPageProps {
  onDatabaseChanged: () => void;
}

const ERROR_CATEGORY_LABELS: Record<string, string> = {
  network_error: "Network Error (خطای شبکه)",
  api_authentication_error: "API Authentication Error",
  api_quota_error: "API Quota Error",
  api_rate_limit: "API Rate Limit",
  invalid_keyword: "Invalid Keyword",
  database_error: "Database Error",
  parsing_error: "Parsing Error",
  internal_processing_error: "Internal Processing Error",
};

function statusBadgeMeta(status: ErrorRecordItem["status"]): { label: string; tone: BadgeTone } {
  switch (status) {
    case "open":
      return { label: "ناموفق (باز)", tone: "danger" };
    case "retrying":
      return { label: "در صف Retry", tone: "warning" };
    case "resolved":
      return { label: "برطرف‌شده", tone: "success" };
    case "dismissed":
      return { label: "حذف‌شده از صف", tone: "neutral" };
  }
}

export function ErrorCenterPage({ onDatabaseChanged }: ErrorCenterPageProps) {
  const { numeralStyle, addToast } = useUI();

  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("all");
  const [status, setStatus] = useState("all");
  const [stage, setStage] = useState("all");
  const [dateFrom, setDateFrom] = useState("");
  const [dateTo, setDateTo] = useState("");
  const [page, setPage] = useState(1);

  const [summary, setSummary] = useState<ErrorSummary | null>(null);
  const [data, setData] = useState<ErrorListResult | null>(null);
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [isBusy, setIsBusy] = useState(false);

  const [detailItem, setDetailItem] = useState<ErrorRecordItem | null>(null);
  const [detailHistory, setDetailHistory] = useState<SystemLogItem[]>([]);
  const [confirmRemoveIds, setConfirmRemoveIds] = useState<number[] | null>(null);
  const [confirmDeleteIds, setConfirmDeleteIds] = useState<number[] | null>(null);
  const [confirmClearAll, setConfirmClearAll] = useState(false);

  const activeQuery = useMemo<ErrorQuery>(
    () => ({
      search: search.trim(),
      errorCategory: category,
      status,
      stage,
      dateFrom,
      dateTo,
      page,
      pageSize: 30,
    }),
    [search, category, status, stage, dateFrom, dateTo, page]
  );

  const loadAll = useCallback(async () => {
    setIsLoading(true);
    try {
      const [sum, list] = await Promise.all([
        getErrorSummary(),
        listErrors(activeQuery),
      ]);
      setSummary(sum);
      setData(list);
      setSelectedIds([]);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری مرکز خطاها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [activeQuery, addToast]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const handleRetrySelected = async (ids: number[]) => {
    if (ids.length === 0) return;
    setIsBusy(true);
    try {
      const res = await retryErrorItems(ids);
      addToast({ title: res.message, tone: "success" });
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در زمان‌بندی تلاش مجدد",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleRetryAll = async () => {
    setIsBusy(true);
    try {
      const res = await retryAllOpenErrors();
      addToast({ title: res.message, tone: "success" });
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در Retry همه خطاهای باز",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleConfirmRemove = async () => {
    if (!confirmRemoveIds || confirmRemoveIds.length === 0) return;
    const ids = confirmRemoveIds;
    setConfirmRemoveIds(null);
    setIsBusy(true);
    try {
      const res = await removeErrorsFromQueue(ids);
      addToast({ title: res.message, tone: "warning" });
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در خروج از صف پردازش",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleConfirmDelete = async () => {
    if (!confirmDeleteIds || confirmDeleteIds.length === 0) return;
    const ids = confirmDeleteIds;
    setConfirmDeleteIds(null);
    setIsBusy(true);
    try {
      const res = await deleteErrorItems(ids);
      addToast({
        title: "خطاهای انتخاب‌شده از لیست پاک شدند",
        description: res.message,
        tone: "warning",
      });
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در پاک کردن موارد انتخاب‌شده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleConfirmClearAll = async () => {
    setConfirmClearAll(false);
    setIsBusy(true);
    try {
      const res = await clearAllErrors();
      addToast({
        title: "لیست خطاها به‌طور کامل خالی شد",
        description: res.message,
        tone: "warning",
      });
      setPage(1);
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در خالی کردن لیست خطاها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleResolveSelected = async (ids: number[]) => {
    if (ids.length === 0) return;
    setIsBusy(true);
    try {
      const res = await resolveErrorItems(ids);
      addToast({ title: res.message, tone: "info" });
      await loadAll();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در بستن خطاها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleExport = async (format: "xlsx" | "csv") => {
    try {
      const path = await selectErrorExportPath(format);
      if (!path) return;
      setIsBusy(true);
      const res = await exportErrors({
        format,
        query: activeQuery,
        outputPath: path,
      });
      addToast({
        title: `خروجی ${format.toUpperCase()} مرکز خطاها ذخیره شد`,
        description: `${formatNumber(res.exportedRows, numeralStyle)} رکورد ذخیره شد.`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در خروجی مرکز خطاها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleOpenDetail = async (item: ErrorRecordItem) => {
    setDetailItem(item);
    setDetailHistory([]);
    if (item.productId) {
      try {
        const hist = await getProductRetryHistory(item.productId, 20);
        setDetailHistory(hist);
      } catch {
        // در صورت خطا خالی می‌ماند
      }
    }
  };

  const handleCopyError = async (item: ErrorRecordItem) => {
    const text = `[${item.errorCategory}] ${item.errorCode}\nProduct: ${item.productName}\nStage: ${item.stage}\nMessage: ${item.errorMessage}\nDetails: ${item.technicalDetails}`;
    try {
      await navigator.clipboard.writeText(text);
      addToast({ title: "متن و جزئیات فنی خطا کپی شد", tone: "success" });
    } catch {
      addToast({ title: "کپی ناموفق بود", tone: "error" });
    }
  };

  const toggleSelect = (id: number) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  const allOnPageSelected =
    Boolean(data && data.items.length > 0) &&
    (data?.items.every((i) => selectedIds.includes(i.id)) ?? false);

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">مرکز خطاها — Failed Products &amp; Error Center</h2>
            <StatusBadge label="No Data هرگز خطا ثبت نمی‌شود" tone="info" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            طبقه‌بندی خطاهای واقعی پردازش، Retry تکی/گروهی/سراسری، پاک‌سازی کامل لیست خطاها و خروجی Excel/CSV
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={isBusy || !summary || summary.openCount === 0}
            onClick={handleRetryAll}
            className="px-3.5 py-2 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40"
          >
            Retry همه خطاهای باز ({formatNumber(summary?.openCount ?? 0, numeralStyle)})
          </button>

          <button
            type="button"
            disabled={isBusy || !summary || summary.totalErrors === 0}
            onClick={() => setConfirmClearAll(true)}
            className="px-3.5 py-2 rounded-xl text-xs font-semibold bg-rose-600 hover:bg-rose-700 text-white disabled:opacity-40"
          >
            خالی کردن کامل لیست خطاها ({formatNumber(summary?.totalErrors ?? 0, numeralStyle)})
          </button>

          <button
            type="button"
            disabled={isBusy || !data || data.total === 0}
            onClick={() => handleExport("xlsx")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-teal-500/40 text-teal-700 dark:text-teal-300 bg-teal-500/10 disabled:opacity-40"
          >
            خروجی Excel
          </button>

          <button
            type="button"
            disabled={isBusy || !data || data.total === 0}
            onClick={() => handleExport("csv")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 disabled:opacity-40"
          >
            خروجی CSV
          </button>

          <button
            type="button"
            disabled={isLoading}
            onClick={loadAll}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl text-xs font-medium border border-slate-200 dark:border-slate-700"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">خطاهای باز (نیازمند بررسی)</div>
          <div className="text-2xl font-bold text-rose-600 dark:text-rose-400">
            {formatNumber(summary?.openCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">در صف تلاش مجدد (Retry)</div>
          <div className="text-2xl font-bold text-amber-600 dark:text-amber-400">
            {formatNumber(summary?.retryingCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">برطرف‌شده</div>
          <div className="text-2xl font-bold text-emerald-600 dark:text-emerald-400">
            {formatNumber(summary?.resolvedCount ?? 0, numeralStyle)}
          </div>
        </div>
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">حذف‌شده از صف پردازش</div>
          <div className="text-2xl font-bold text-slate-600 dark:text-slate-300">
            {formatNumber(summary?.dismissedCount ?? 0, numeralStyle)}
          </div>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5">
          <input
            type="text"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder="جستجو نام محصول، علت خطا یا کد..."
            className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={category}
            onChange={(e) => {
              setCategory(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه انواع خطا</option>
            {Object.entries(ERROR_CATEGORY_LABELS).map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>

          <select
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه وضعیت‌ها</option>
            <option value="open">باز (ناموفق)</option>
            <option value="retrying">در صف Retry</option>
            <option value="resolved">برطرف‌شده</option>
            <option value="dismissed">حذف‌شده از صف</option>
          </select>

          <select
            value={stage}
            onChange={(e) => {
              setStage(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه مراحل شکست</option>
            {(summary?.availableStages ?? []).map((st) => (
              <option key={st} value={st}>
                {st}
              </option>
            ))}
          </select>

          <div className="flex items-center gap-1.5">
            <input
              type="date"
              value={dateFrom}
              onChange={(e) => {
                setDateFrom(e.target.value);
                setPage(1);
              }}
              className="flex-1 min-w-0 px-2 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <input
              type="date"
              value={dateTo}
              onChange={(e) => {
                setDateTo(e.target.value);
                setPage(1);
              }}
              className="flex-1 min-w-0 px-2 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </div>
        </div>

        {selectedIds.length > 0 && (
          <div className="rounded-xl bg-teal-500/10 border border-teal-500/30 p-3 flex flex-wrap items-center justify-between gap-3">
            <span className="font-semibold text-teal-700 dark:text-teal-300">
              {formatNumber(selectedIds.length, numeralStyle)} خطا انتخاب شده است
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={isBusy}
                onClick={() => handleRetrySelected(selectedIds)}
                className="px-3 py-1.5 rounded-lg bg-teal-600 text-white font-medium"
              >
                Retry گروهی
              </button>
              <button
                type="button"
                disabled={isBusy}
                onClick={() => handleResolveSelected(selectedIds)}
                className="px-3 py-1.5 rounded-lg border border-emerald-500/40 text-emerald-700 dark:text-emerald-300"
              >
                علامت به‌عنوان برطرف‌شده
              </button>
              <button
                type="button"
                disabled={isBusy}
                onClick={() => setConfirmRemoveIds(selectedIds)}
                className="px-3 py-1.5 rounded-lg border border-amber-500/40 text-amber-700 dark:text-amber-300"
              >
                خروج از صف (آرشیو)
              </button>
              <button
                type="button"
                disabled={isBusy}
                onClick={() => setConfirmDeleteIds(selectedIds)}
                className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white font-medium"
              >
                پاک کردن دائمی از لیست
              </button>
            </div>
          </div>
        )}
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-3 py-3 w-10">
                  <input
                    type="checkbox"
                    checked={allOnPageSelected}
                    onChange={() => {
                      if (!data) return;
                      setSelectedIds(allOnPageSelected ? [] : data.items.map((i) => i.id));
                    }}
                    className="rounded border-slate-300 text-teal-600"
                  />
                </th>
                <th className="px-3 py-3 font-semibold">نام محصول</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">مرحله شکست</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">نوع خطا</th>
                <th className="px-4 py-3 font-semibold">علت خطا</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">تلاش‌ها</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">وضعیت</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">تاریخ</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {!data || data.items.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-6 py-12 text-center text-slate-500">
                    {isLoading
                      ? "در حال بارگذاری مرکز خطاها..."
                      : "هیچ محصول ناموفقی ثبت نشده است. وضعیت سامانه سالم است."}
                  </td>
                </tr>
              ) : (
                data.items.map((item) => {
                  const st = statusBadgeMeta(item.status);
                  return (
                    <tr key={item.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-3 py-3">
                        <input
                          type="checkbox"
                          checked={selectedIds.includes(item.id)}
                          onChange={() => toggleSelect(item.id)}
                          className="rounded border-slate-300 text-teal-600"
                        />
                      </td>
                      <td className="px-3 py-3 font-medium max-w-[200px] truncate" title={item.productName}>
                        {item.productName || "عمومی سامانه"}
                      </td>
                      <td className="px-3 py-3 font-mono text-[11px] whitespace-nowrap" dir="ltr">
                        {item.stage}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap text-[11px]">
                        {ERROR_CATEGORY_LABELS[item.errorCategory] ?? item.errorCategory}
                      </td>
                      <td className="px-4 py-3 max-w-xs truncate" title={item.errorMessage}>
                        {item.errorMessage}
                      </td>
                      <td className="px-3 py-3 text-center font-semibold">
                        {formatNumber(item.retryCount, numeralStyle)}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <StatusBadge label={st.label} tone={st.tone} dot />
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap text-[11px] text-slate-500">
                        {formatDateTime(item.occurredAt, numeralStyle)}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            disabled={isBusy || item.status === "resolved" || item.status === "dismissed"}
                            onClick={() => handleRetrySelected([item.id])}
                            className="px-2 py-1 rounded-lg bg-teal-600 text-white text-[11px] disabled:opacity-40"
                          >
                            Retry
                          </button>
                          <button
                            type="button"
                            onClick={() => handleOpenDetail(item)}
                            className="px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 text-[11px]"
                          >
                            جزئیات
                          </button>
                          <button
                            type="button"
                            disabled={isBusy}
                            onClick={() => setConfirmDeleteIds([item.id])}
                            className="px-2 py-1 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 text-[11px] disabled:opacity-40"
                          >
                            پاک کردن
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {data && data.totalPages > 1 && (
          <div className="px-4 py-3 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
            <span className="text-slate-500">
              صفحه {formatNumber(data.page, numeralStyle)} از {formatNumber(data.totalPages, numeralStyle)} (
              {formatNumber(data.total, numeralStyle)} مورد)
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={data.page <= 1 || isLoading}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 disabled:opacity-40"
              >
                قبلی
              </button>
              <button
                type="button"
                disabled={data.page >= data.totalPages || isLoading}
                onClick={() => setPage((p) => p + 1)}
                className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 disabled:opacity-40"
              >
                بعدی
              </button>
            </div>
          </div>
        )}
      </section>

      {detailItem && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-2xl max-h-[85vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
              <div>
                <h3 className="text-sm font-bold">{detailItem.productName || "خطای سیستمی"}</h3>
                <div className="text-[11px] text-slate-500 font-mono mt-0.5" dir="ltr">
                  {detailItem.errorCategory} • {detailItem.errorCode || "NO_CODE"}
                </div>
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => handleCopyError(detailItem)}
                  className="px-3 py-1 rounded-lg border border-teal-500/40 text-teal-600 dark:text-teal-400 text-xs"
                >
                  کپی خطا
                </button>
                <button
                  type="button"
                  onClick={() => setDetailItem(null)}
                  className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
                >
                  <Icon name="close" className="w-4 h-4" />
                </button>
              </div>
            </div>

            <div className="p-5 overflow-y-auto space-y-4 text-xs">
              <div className="p-3.5 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-700 dark:text-rose-300 leading-6">
                {detailItem.errorMessage}
              </div>

              {detailItem.technicalDetails && (
                <div className="space-y-1.5">
                  <div className="font-semibold">جزئیات فنی</div>
                  <pre
                    dir="ltr"
                    className="p-3.5 rounded-xl bg-slate-950 text-slate-200 text-[11px] font-mono overflow-x-auto max-h-52 whitespace-pre-wrap"
                  >
                    {detailItem.technicalDetails}
                  </pre>
                </div>
              )}

              {detailHistory.length > 0 && (
                <div className="space-y-2 pt-2 border-t border-slate-200 dark:border-slate-800">
                  <div className="font-semibold">سابقه تلاش‌های مجدد این محصول</div>
                  <div className="space-y-1.5 max-h-40 overflow-y-auto">
                    {detailHistory.map((h) => (
                      <div
                        key={h.id}
                        className="p-2 rounded-lg border border-slate-200 dark:border-slate-800 flex items-center justify-between gap-2 text-[11px]"
                      >
                        <span className="truncate">{h.message}</span>
                        <span className="shrink-0 text-slate-400">
                          {formatDateTime(h.createdAt, numeralStyle)}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={confirmRemoveIds !== null}
        title="خروج از صف پردازش (آرشیو)"
        description="محصولات انتخاب‌شده از صف پردازش خارج شده و وضعیت خطای آن‌ها به «حذف‌شده از صف» تغییر می‌کند، اما رکورد خطا برای گزارش‌گیری حفظ می‌شود. ادامه می‌دهید؟"
        confirmLabel="خروج از صف پردازش"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmRemove}
        onCancel={() => setConfirmRemoveIds(null)}
      />

      <ConfirmDialog
        open={confirmDeleteIds !== null}
        title="پاک کردن دائمی خطاهای انتخاب‌شده"
        description="رکوردهای خطای انتخاب‌شده به‌طور کامل از لیست مرکز خطاها حذف می‌شوند و سامانه دیگر برای محصولات مرتبط تلاش مجدد (Retry) انجام نخواهد داد. خود محصولات در کاتالوگ اصلی کاملاً حفظ می‌شوند."
        confirmLabel="پاک کردن از لیست"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmDelete}
        onCancel={() => setConfirmDeleteIds(null)}
      />

      <ConfirmDialog
        open={confirmClearAll}
        title="خالی کردن کامل لیست خطاها"
        description="تمام رکوردهای مرکز خطاها به‌طور کامل پاک می‌شوند و تمامی محصولات ناموفق از صف تلاش مجدد (Retry) خارج می‌گردند تا دیگر تلاشی برای آن‌ها انجام نشود. هیچ محصولی از بانک اصلی حذف نخواهد شد."
        confirmLabel="تأیید و خالی کردن کامل لیست"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmClearAll}
        onCancel={() => setConfirmClearAll(false)}
      />
    </div>
  );
}