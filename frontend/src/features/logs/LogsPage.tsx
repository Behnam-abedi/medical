import { useCallback, useEffect, useMemo, useState } from "react";
import {
  exportLogs,
  getLogFilterOptions,
  getProductRetryHistory,
  listLogs,
  selectLogExportPath,
  subscribeEvent,
  type LogFilterOptions,
  type LogListResult,
  type LogQuery,
  type SystemLogItem,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";

function levelTone(level: string): BadgeTone {
  switch (level) {
    case "FATAL":
    case "ERROR":
      return "danger";
    case "WARN":
      return "warning";
    case "INFO":
      return "info";
    default:
      return "neutral";
  }
}

function prettyJSON(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

export function LogsPage() {
  const { numeralStyle, addToast } = useUI();

  const [search, setSearch] = useState("");
  const [level, setLevel] = useState("ALL");
  const [moduleFilter, setModuleFilter] = useState("all");
  const [apiFilter, setApiFilter] = useState("all");
  const [operationId, setOperationId] = useState("");
  const [productQuery, setProductQuery] = useState("");
  const [errorCode, setErrorCode] = useState("all");
  const [requestStatus, setRequestStatus] = useState("all");
  const [dateFrom, setDateFrom] = useState("");
  const [dateTo, setDateTo] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);

  const [liveEnabled, setLiveEnabled] = useState(true);
  const [data, setData] = useState<LogListResult | null>(null);
  const [options, setOptions] = useState<LogFilterOptions | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isExporting, setIsExporting] = useState(false);

  const [selectedLog, setSelectedLog] = useState<SystemLogItem | null>(null);
  const [retryHistory, setRetryHistory] = useState<SystemLogItem[]>([]);

  const activeQuery = useMemo<LogQuery>(
    () => ({
      search: search.trim(),
      level,
      module: moduleFilter,
      apiName: apiFilter,
      operationId: operationId.trim(),
      productQuery: productQuery.trim(),
      productId: null,
      errorCode,
      requestStatus,
      dateFrom,
      dateTo,
      page,
      pageSize,
    }),
    [
      search,
      level,
      moduleFilter,
      apiFilter,
      operationId,
      productQuery,
      errorCode,
      requestStatus,
      dateFrom,
      dateTo,
      page,
      pageSize,
    ]
  );

  const loadOptions = useCallback(async () => {
    try {
      const opts = await getLogFilterOptions();
      setOptions(opts);
    } catch {
      // خطا در لیست اصلی مدیریت می‌شود
    }
  }, []);

  const fetchLogs = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await listLogs(activeQuery);
      setData(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن لاگ‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [activeQuery, addToast]);

  useEffect(() => {
    loadOptions();
  }, [loadOptions]);

  useEffect(() => {
    fetchLogs();
  }, [fetchLogs]);

  // اشتراک در استریم زنده لاگ‌های هسته Go
  useEffect(() => {
    if (!liveEnabled) {
      return;
    }

    const unsubscribe = subscribeEvent<SystemLogItem>("system:log", (incoming) => {
      if (page !== 1) {
        return;
      }
      if (level !== "ALL" && incoming.level !== level) {
        return;
      }
      if (moduleFilter !== "all" && incoming.module !== moduleFilter) {
        return;
      }
      if (apiFilter !== "all" && incoming.apiName !== apiFilter) {
        return;
      }
      if (requestStatus !== "all" && incoming.requestStatus !== requestStatus) {
        return;
      }
      if (search.trim()) {
        const q = search.trim().toLowerCase();
        const hay = `${incoming.message} ${incoming.detailsJson} ${incoming.operationId} ${incoming.productName} ${incoming.errorCode}`.toLowerCase();
        if (!hay.includes(q)) {
          return;
        }
      }

      setData((prev) => {
        if (!prev) {
          return prev;
        }
        const exists = prev.items.some((i) => i.id === incoming.id && incoming.id > 0);
        if (exists) {
          return prev;
        }
        return {
          ...prev,
          total: prev.total + 1,
          items: [incoming, ...prev.items].slice(0, pageSize),
        };
      });
    });

    return () => unsubscribe();
  }, [liveEnabled, page, pageSize, level, moduleFilter, apiFilter, requestStatus, search]);

  const handleOpenDetail = async (item: SystemLogItem) => {
    setSelectedLog(item);
    setRetryHistory([]);
    if (item.productId) {
      try {
        const hist = await getProductRetryHistory(item.productId, 20);
        setRetryHistory(hist);
      } catch {
        // سابقه در صورت خطا خالی می‌ماند
      }
    }
  };

  const handleCopyLog = async (item: SystemLogItem) => {
    const payload = JSON.stringify(item, null, 2);
    try {
      await navigator.clipboard.writeText(payload);
      addToast({ title: "جزئیات کامل لاگ کپی شد", tone: "success" });
    } catch {
      addToast({ title: "کپی در کلیپ‌بورد ناموفق بود", tone: "error" });
    }
  };

  const handleExport = async (format: "csv" | "jsonl") => {
    try {
      const targetPath = await selectLogExportPath(format);
      if (!targetPath) {
        return;
      }
      setIsExporting(true);
      const res = await exportLogs({
        format,
        query: activeQuery,
        outputPath: targetPath,
      });
      addToast({
        title: `خروجی لاگ‌ها (${format.toUpperCase()}) ذخیره شد`,
        description: `${formatNumber(res.exportedRows, numeralStyle)} رکورد ذخیره شد.`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در خروجی گرفتن از لاگ‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsExporting(false);
    }
  };

  const handleResetFilters = () => {
    setSearch("");
    setLevel("ALL");
    setModuleFilter("all");
    setApiFilter("all");
    setOperationId("");
    setProductQuery("");
    setErrorCode("all");
    setRequestStatus("all");
    setDateFrom("");
    setDateTo("");
    setPage(1);
  };

  return (
    <div className="space-y-5 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">سیستم لاگ ساختاریافته</h2>
            <StatusBadge
              label={`${formatNumber(data?.total ?? 0, numeralStyle)} رویداد`}
              tone="info"
            />
            <StatusBadge
              label={liveEnabled ? "مشاهده زنده فعال" : "مشاهده زنده متوقف"}
              tone={liveEnabled ? "success" : "neutral"}
              dot
            />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            ثبت هم‌زمان در فایل چرخشی JSONL و SQLite — تمام کلیدهای API و توکن‌ها به‌طور خودکار پالایش (Redact) می‌شوند.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => setLiveEnabled((v) => !v)}
            className={`px-3 py-2 rounded-xl text-xs font-medium border ${
              liveEnabled
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                : "border-slate-300 dark:border-slate-700"
            }`}
          >
            {liveEnabled ? "توقف مشاهده زنده" : "فعال‌سازی مشاهده زنده"}
          </button>

          <button
            type="button"
            disabled={isLoading}
            onClick={() => {
              fetchLogs();
              loadOptions();
            }}
            className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl text-xs font-medium border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>

          <button
            type="button"
            disabled={isExporting || !data || data.total === 0}
            onClick={() => handleExport("csv")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-teal-500/40 text-teal-700 dark:text-teal-300 bg-teal-500/10 hover:bg-teal-500/20 disabled:opacity-40"
          >
            خروجی CSV
          </button>

          <button
            type="button"
            disabled={isExporting || !data || data.total === 0}
            onClick={() => handleExport("jsonl")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
          >
            خروجی JSONL
          </button>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 text-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
          <input
            type="text"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder="جستجو در پیام، جزئیات یا کد خطا..."
            className="lg:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={level}
            onChange={(e) => {
              setLevel(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="ALL">همه سطوح لاگ</option>
            <option value="DEBUG">DEBUG</option>
            <option value="INFO">INFO</option>
            <option value="WARN">WARN</option>
            <option value="ERROR">ERROR</option>
            <option value="FATAL">FATAL</option>
          </select>

          <select
            value={moduleFilter}
            onChange={(e) => {
              setModuleFilter(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه ماژول‌ها</option>
            {(options?.modules ?? []).map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>

          <select
            value={requestStatus}
            onChange={(e) => {
              setRequestStatus(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه وضعیت‌ها</option>
            <option value="success">موفق (success)</option>
            <option value="warning">هشدار (warning)</option>
            <option value="failed">ناموفق (failed)</option>
            <option value="no_data">بدون داده (no_data)</option>
          </select>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5">
          <input
            type="text"
            value={productQuery}
            onChange={(e) => {
              setProductQuery(e.target.value);
              setPage(1);
            }}
            placeholder="فیلتر نام محصول..."
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <input
            type="text"
            value={operationId}
            onChange={(e) => {
              setOperationId(e.target.value);
              setPage(1);
            }}
            placeholder="شناسه عملیات (Operation ID)"
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <select
            value={apiFilter}
            onChange={(e) => {
              setApiFilter(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه APIها</option>
            {(options?.apiNames ?? []).map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>

          <select
            value={errorCode}
            onChange={(e) => {
              setErrorCode(e.target.value);
              setPage(1);
            }}
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="all">همه کدهای خطا</option>
            {(options?.errorCodes ?? []).map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>

          <input
            type="date"
            value={dateFrom}
            onChange={(e) => {
              setDateFrom(e.target.value);
              setPage(1);
            }}
            title="از تاریخ"
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          />

          <div className="flex items-center gap-2">
            <input
              type="date"
              value={dateTo}
              onChange={(e) => {
                setDateTo(e.target.value);
                setPage(1);
              }}
              title="تا تاریخ"
              className="flex-1 min-w-0 px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
            <button
              type="button"
              onClick={handleResetFilters}
              className="px-2.5 py-2 rounded-xl border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 whitespace-nowrap"
            >
              پاک
            </button>
          </div>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">زمان</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">سطح</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">ماژول / API</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">محصول</th>
                <th className="px-4 py-3 font-semibold">پیام رویداد</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">مدت</th>
                <th className="px-3 py-3 font-semibold whitespace-nowrap">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {!data || data.items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-6 py-12 text-center text-slate-500">
                    {isLoading ? "در حال بارگذاری لاگ‌ها..." : "رویدادی با فیلترهای انتخاب‌شده یافت نشد."}
                  </td>
                </tr>
              ) : (
                data.items.map((item) => (
                  <tr key={item.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td className="px-3 py-2.5 whitespace-nowrap text-[11px] text-slate-500">
                      {formatDateTime(item.createdAt, numeralStyle)}
                    </td>
                    <td className="px-3 py-2.5 whitespace-nowrap">
                      <StatusBadge label={item.level} tone={levelTone(item.level)} />
                    </td>
                    <td className="px-3 py-2.5 whitespace-nowrap font-mono text-[11px]" dir="ltr">
                      <div>{item.module}</div>
                      {item.apiName && <div className="text-slate-400">{item.apiName}</div>}
                    </td>
                    <td className="px-3 py-2.5 max-w-[160px] truncate text-slate-600 dark:text-slate-300">
                      {item.productName || "—"}
                    </td>
                    <td className="px-4 py-2.5 max-w-md">
                      <div className="truncate font-medium" title={item.message}>
                        {item.message}
                      </div>
                      <div className="flex items-center gap-3 text-[11px] text-slate-400 font-mono" dir="ltr">
                        {item.operationId && <span>op: {item.operationId}</span>}
                        {item.errorCode && <span className="text-rose-500">code: {item.errorCode}</span>}
                      </div>
                    </td>
                    <td className="px-3 py-2.5 whitespace-nowrap font-mono text-[11px] text-slate-500" dir="ltr">
                      {item.durationMs > 0 ? `${item.durationMs} ms` : "—"}
                    </td>
                    <td className="px-3 py-2.5 whitespace-nowrap">
                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() => handleOpenDetail(item)}
                          className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
                        >
                          جزئیات
                        </button>
                        <button
                          type="button"
                          onClick={() => handleCopyLog(item)}
                          className="px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
                        >
                          کپی
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {data && data.total > 0 && (
          <div className="px-4 py-3 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex flex-wrap items-center justify-between gap-3 text-xs">
            <div className="flex items-center gap-3 text-slate-600 dark:text-slate-400">
              <span>
                صفحه {formatNumber(data.page, numeralStyle)} از{" "}
                {formatNumber(data.totalPages, numeralStyle)}
              </span>
              <select
                value={pageSize}
                onChange={(e) => {
                  setPageSize(Number(e.target.value));
                  setPage(1);
                }}
                className="px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
              >
                <option value={25}>{formatNumber(25, numeralStyle)} ردیف</option>
                <option value={50}>{formatNumber(50, numeralStyle)} ردیف</option>
                <option value={100}>{formatNumber(100, numeralStyle)} ردیف</option>
              </select>
            </div>
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                disabled={data.page <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
              >
                قبلی
              </button>
              <button
                type="button"
                disabled={data.page >= data.totalPages}
                onClick={() => setPage((p) => p + 1)}
                className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40"
              >
                بعدی
              </button>
            </div>
          </div>
        )}
      </section>

      {selectedLog && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-2xl max-h-[85vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
            <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
              <div className="flex items-center gap-2.5">
                <StatusBadge label={selectedLog.level} tone={levelTone(selectedLog.level)} />
                <h3 className="text-sm font-bold">جزئیات فنی رویداد #{formatNumber(selectedLog.id, numeralStyle)}</h3>
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => handleCopyLog(selectedLog)}
                  className="px-3 py-1 rounded-lg border border-teal-500/40 text-teal-600 dark:text-teal-400 text-xs"
                >
                  کپی کامل JSON
                </button>
                <button
                  type="button"
                  onClick={() => setSelectedLog(null)}
                  className="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
                >
                  <Icon name="close" className="w-4 h-4" />
                </button>
              </div>
            </div>

            <div className="p-5 overflow-y-auto space-y-4 text-xs">
              <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 font-medium leading-6">
                {selectedLog.message}
              </div>

              <dl className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
                <div className="p-2.5 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  <dt className="text-slate-500">ماژول</dt>
                  <dd className="font-mono mt-0.5" dir="ltr">{selectedLog.module}</dd>
                </div>
                <div className="p-2.5 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  <dt className="text-slate-500">شناسه عملیات</dt>
                  <dd className="font-mono mt-0.5 break-all" dir="ltr">{selectedLog.operationId || "—"}</dd>
                </div>
                <div className="p-2.5 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
                  <dt className="text-slate-500">تعداد Retry</dt>
                  <dd className="font-semibold mt-0.5">{formatNumber(selectedLog.retryCount, numeralStyle)}</dd>
                </div>
              </dl>

              <div className="space-y-1.5">
                <div className="font-semibold">جزئیات فنی ساختاریافته (JSON)</div>
                <pre
                  dir="ltr"
                  className="p-3.5 rounded-xl bg-slate-950 text-slate-200 text-[11px] font-mono overflow-x-auto max-h-60"
                >
                  {prettyJSON(selectedLog.detailsJson)}
                </pre>
              </div>

              {retryHistory.length > 0 && (
                <div className="space-y-2 pt-2 border-t border-slate-200 dark:border-slate-800">
                  <div className="font-semibold">
                    سابقه رویدادها و تلاش‌های مجدد این محصول ({formatNumber(retryHistory.length, numeralStyle)})
                  </div>
                  <div className="space-y-1.5 max-h-40 overflow-y-auto">
                    {retryHistory.map((h) => (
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
    </div>
  );
}