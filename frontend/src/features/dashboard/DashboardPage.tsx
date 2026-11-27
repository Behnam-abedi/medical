import { useCallback, useEffect, useState } from "react";
import { useUI } from "../../context/UIContext";
import {
  getDashboardOverview,
  type DashboardOverview,
  type DatabaseStatus,
  type PingResponse,
  type SystemInfo,
} from "../../lib/bridge";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import type { NavRouteId } from "../../types/navigation";

interface DashboardPageProps {
  systemInfo: SystemInfo | null;
  dbStatus: DatabaseStatus | null;
  loadError: string | null;
  lastPing: PingResponse | null;
  isPinging: boolean;
  refreshTick: number;
  onPing: () => void;
}

interface MetricCardSpec {
  label: string;
  value: string;
  badgeLabel: string;
  sublabel: string;
  tone: BadgeTone;
  targetRoute?: NavRouteId;
}

export function DashboardPage({
  systemInfo,
  dbStatus,
  loadError,
  lastPing,
  isPinging,
  refreshTick,
  onPing,
}: DashboardPageProps) {
  const { numeralStyle, setActiveRoute } = useUI();

  const [overview, setOverview] = useState<DashboardOverview | null>(null);
  const [isLoadingOv, setIsLoadingOv] = useState(false);

  const loadOverview = useCallback(async () => {
    setIsLoadingOv(true);
    try {
      const ov = await getDashboardOverview();
      setOverview(ov);
    } catch {
      // خطای اتصال از طریق loadError نمایش داده می‌شود
    } finally {
      setIsLoadingOv(false);
    }
  }, []);

  useEffect(() => {
    loadOverview();
  }, [loadOverview, refreshTick]);

  const handleRefreshAll = () => {
    onPing();
    loadOverview();
  };

  const hasAnalytics = overview?.hasAnalyticsData ?? false;

  const metrics: MetricCardSpec[] = [
    {
      label: "تعداد کل محصولات",
      value: overview ? formatNumber(overview.totalProducts, numeralStyle) : "—",
      badgeLabel: "بانک فعال",
      sublabel: "هیچ محصولی بدون دستور شما حذف نمی‌شود",
      tone: "info",
      targetRoute: "products-all",
    },
    {
      label: "محصولات پردازش‌شده",
      value: overview ? formatNumber(overview.processedProducts, numeralStyle) : "—",
      badgeLabel: "تکمیل‌شده",
      sublabel: "آماده برای تحلیل و بررسی",
      tone: "success",
      targetRoute: "products-processed",
    },
    {
      label: "محصولات پردازش‌نشده",
      value: overview ? formatNumber(overview.unprocessedProducts, numeralStyle) : "—",
      badgeLabel: "در انتظار",
      sublabel: "آماده ارسال دستی به صف Worker Pool",
      tone: "warning",
      targetRoute: "products-unprocessed",
    },
    {
      label: "محصولات دارای خطا",
      value: overview ? formatNumber(overview.errorProducts, numeralStyle) : "—",
      badgeLabel:
        overview && overview.openErrorsCount > 0
          ? `${formatNumber(overview.openErrorsCount, numeralStyle)} خطای باز`
          : "بدون خطا",
      sublabel: "No Data هرگز خطا ثبت نمی‌شود",
      tone: overview && overview.errorProducts > 0 ? "danger" : "success",
      targetRoute: "errors",
    },
    {
      label: "محصولات دارای داده ناقص",
      value: overview ? formatNumber(overview.incompleteDataProducts, numeralStyle) : "—",
      badgeLabel: "تفکیک از صفر",
      sublabel: "نیازمند تکمیل داده‌های گوگل در مرحله ۲",
      tone: "warning",
      targetRoute: "products-all",
    },
    {
      label: "تقاضای صعودی",
      value: hasAnalytics && overview ? formatNumber(overview.risingProducts, numeralStyle) : "—",
      badgeLabel: hasAnalytics ? "داده واقعی" : "مرحله ۲ و ۳",
      sublabel: "رشد تعدیل‌شده بر پایه حجم پایه",
      tone: hasAnalytics ? "success" : "neutral",
      targetRoute: "products-rising",
    },
    {
      label: "تقاضای نزولی",
      value: hasAnalytics && overview ? formatNumber(overview.fallingProducts, numeralStyle) : "—",
      badgeLabel: hasAnalytics ? "داده واقعی" : "مرحله ۲ و ۳",
      sublabel: "حفظ کامل محصولات نزولی برای تحلیل",
      tone: hasAnalytics ? "danger" : "neutral",
      targetRoute: "products-falling",
    },
    {
      label: "تقاضای پایدار",
      value: hasAnalytics && overview ? formatNumber(overview.stableProducts, numeralStyle) : "—",
      badgeLabel: hasAnalytics ? "داده واقعی" : "مرحله ۲ و ۳",
      sublabel: "تقاضای مستمر و کم‌نوسان بازار",
      tone: hasAnalytics ? "info" : "neutral",
      targetRoute: "products-stable",
    },
  ];

  return (
    <div className="space-y-6 max-w-7xl mx-auto">
      {loadError && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-700 dark:text-rose-300">
          <strong className="block mb-1">خطا در دریافت اطلاعات از هسته Go:</strong>
          {loadError}
        </div>
      )}

      {overview && overview.recoverableJobsCount > 0 && (
        <section className="rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4 flex flex-wrap items-center justify-between gap-3 text-xs">
          <div className="text-amber-800 dark:text-amber-200">
            <strong>{formatNumber(overview.recoverableJobsCount, numeralStyle)} صف پردازش ناتمام</strong>{" "}
            در انتظار ادامه دستی شماست.
          </div>
          <button
            type="button"
            onClick={() => setActiveRoute("jobs")}
            className="px-3.5 py-1.5 rounded-xl bg-amber-600 hover:bg-amber-700 text-white font-medium"
          >
            رفتن به مدیریت پردازش‌ها
          </button>
        </section>
      )}

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-lg font-bold">داشبورد مدیریتی MedMarket Intelligence</h2>
            <StatusBadge
              label={dbStatus?.connected ? "هسته مرحله ۱ آماده (WAL)" : "دیتابیس نامشخص"}
              tone={dbStatus?.connected ? "success" : "danger"}
              dot
            />
          </div>
          <p className="text-xs text-slate-600 dark:text-slate-400">
            آخرین زمان بروزرسانی اطلاعات:{" "}
            <strong className="text-slate-800 dark:text-slate-200">
              {overview?.lastUpdatedAt
                ? formatDateTime(overview.lastUpdatedAt, numeralStyle)
                : "هنوز اطلاعاتی ثبت نشده"}
            </strong>
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => setActiveRoute("products-all")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            مدیریت محصولات
          </button>
          <button
            type="button"
            onClick={() => setActiveRoute("jobs")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            مدیریت پردازش‌ها
          </button>
          <button
            type="button"
            onClick={() => setActiveRoute("backup")}
            className="px-3 py-2 rounded-xl text-xs font-medium border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            بکاپ و بازیابی
          </button>
          <button
            type="button"
            onClick={handleRefreshAll}
            disabled={isPinging || isLoadingOv}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-50"
          >
            <Icon
              name="refresh"
              className={`w-3.5 h-3.5 ${isPinging || isLoadingOv ? "animate-spin" : ""}`}
            />
            بروزرسانی آمار
          </button>
        </div>
      </section>

      <section className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        {metrics.map((card) => (
          <button
            key={card.label}
            type="button"
            onClick={() => card.targetRoute && setActiveRoute(card.targetRoute)}
            className="text-right rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 hover:border-teal-500/40 p-4 flex flex-col justify-between gap-3 transition-colors"
          >
            <div className="flex items-start justify-between gap-2 w-full">
              <span className="text-xs font-medium text-slate-600 dark:text-slate-400">
                {card.label}
              </span>
              <StatusBadge label={card.badgeLabel} tone={card.tone} />
            </div>
            <div
              className={`text-2xl font-bold ${
                card.value === "—"
                  ? "text-slate-400 dark:text-slate-600"
                  : "text-slate-900 dark:text-slate-100"
              }`}
            >
              {card.value}
            </div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400">
              {card.sublabel}
            </div>
          </button>
        ))}
      </section>

      <section className="grid grid-cols-2 lg:grid-cols-4 gap-4 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">دسته‌بندی‌های ثبت‌شده</div>
          <div className="text-xl font-bold">
            {overview ? formatNumber(overview.totalCategories, numeralStyle) : "—"}
          </div>
          <div className="text-[11px] text-slate-400">
            بدون دسته‌بندی:{" "}
            {overview ? formatNumber(overview.uncategorizedProducts, numeralStyle) : "—"}
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">کلمات کلیدی پایه استخراج‌شده</div>
          <div className="text-xl font-bold text-teal-600 dark:text-teal-400">
            {overview ? formatNumber(overview.totalKeywords, numeralStyle) : "—"}
          </div>
          <div className="text-[11px] text-slate-400">آماده برای اتصال منابع مرحله ۲</div>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">پیشنهادهای تشابه در انتظار بررسی</div>
          <div className="text-xl font-bold text-amber-600 dark:text-amber-400">
            {overview ? formatNumber(overview.pendingMergeCandidates, numeralStyle) : "—"}
          </div>
          <div className="text-[11px] text-slate-400">ادغام صرفاً با تأیید دستی کاربر</div>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-1">
          <div className="text-slate-500">نسخه فعال الگوریتم امتیازدهی</div>
          <div className="text-xl font-bold font-mono text-sky-600 dark:text-sky-400" dir="ltr">
            {dbStatus?.activeScoringVersion || "v1.0.0"}
          </div>
          <div className="text-[11px] text-slate-400">
            Migration نسخه {formatNumber(dbStatus?.schemaVersion ?? 2, numeralStyle)}
          </div>
        </div>
      </section>

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-5 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">برترین دسته‌بندی‌های بانک محصولات</h3>
            <button
              type="button"
              onClick={() => setActiveRoute("products-all")}
              className="text-teal-600 dark:text-teal-400 hover:underline"
            >
              مشاهده همه
            </button>
          </div>
          {!overview || overview.topCategories.length === 0 ? (
            <p className="text-slate-500 py-4 text-center">
              هنوز محصولی به دسته‌بندی اختصاص داده نشده است.
            </p>
          ) : (
            <div className="space-y-2.5">
              {overview.topCategories.map((cat) => {
                const pct =
                  overview.totalProducts > 0
                    ? Math.min(100, Math.round((cat.count / overview.totalProducts) * 100))
                    : 0;
                return (
                  <div key={cat.name} className="space-y-1">
                    <div className="flex items-center justify-between">
                      <span className="font-medium truncate">{cat.name}</span>
                      <span className="text-slate-500 shrink-0">
                        {formatNumber(cat.count, numeralStyle)} محصول ({formatNumber(pct, numeralStyle)}٪)
                      </span>
                    </div>
                    <div className="h-2 rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden">
                      <div className="h-full bg-teal-500 rounded-full" style={{ width: `${pct}%` }} />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">برترین برندهای ثبت‌شده در کاتالوگ</h3>
            <button
              type="button"
              onClick={() => setActiveRoute("products-all")}
              className="text-teal-600 dark:text-teal-400 hover:underline"
            >
              فیلتر برند
            </button>
          </div>
          {!overview || overview.topBrands.length === 0 ? (
            <p className="text-slate-500 py-4 text-center">
              هنوز برندی برای محصولات ثبت نشده است.
            </p>
          ) : (
            <div className="space-y-2.5">
              {overview.topBrands.map((brand) => {
                const pct =
                  overview.totalProducts > 0
                    ? Math.min(100, Math.round((brand.count / overview.totalProducts) * 100))
                    : 0;
                return (
                  <div key={brand.name} className="space-y-1">
                    <div className="flex items-center justify-between">
                      <span className="font-medium truncate">{brand.name}</span>
                      <span className="text-slate-500 shrink-0">
                        {formatNumber(brand.count, numeralStyle)} محصول
                      </span>
                    </div>
                    <div className="h-2 rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden">
                      <div className="h-full bg-sky-500 rounded-full" style={{ width: `${pct}%` }} />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </section>

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-5 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">آخرین عملیات‌های صف پردازش (Jobs)</h3>
            <button
              type="button"
              onClick={() => setActiveRoute("jobs")}
              className="text-teal-600 dark:text-teal-400 hover:underline"
            >
              مدیریت پردازش‌ها
            </button>
          </div>
          {!overview || overview.recentJobs.length === 0 ? (
            <p className="text-slate-500 py-4 text-center">هنوز صف پردازشی اجرا نشده است.</p>
          ) : (
            <div className="space-y-2">
              {overview.recentJobs.map((job) => (
                <div
                  key={job.id}
                  className="p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 flex items-center justify-between gap-2"
                >
                  <div className="min-w-0">
                    <div className="font-semibold truncate">{job.title}</div>
                    <div className="text-[11px] text-slate-500 mt-0.5">
                      تکمیل‌شده: {formatNumber(job.completedItems, numeralStyle)} از{" "}
                      {formatNumber(job.totalItems, numeralStyle)}
                    </div>
                  </div>
                  <StatusBadge
                    label={job.status}
                    tone={
                      job.status === "completed"
                        ? "success"
                        : job.status === "failed"
                        ? "danger"
                        : "warning"
                    }
                  />
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold">آخرین رویدادهای سیستم لاگ</h3>
            <button
              type="button"
              onClick={() => setActiveRoute("logs")}
              className="text-teal-600 dark:text-teal-400 hover:underline"
            >
              مشاهده همه لاگ‌ها
            </button>
          </div>
          {!overview || overview.recentLogs.length === 0 ? (
            <p className="text-slate-500 py-4 text-center">رویدادی ثبت نشده است.</p>
          ) : (
            <div className="space-y-2">
              {overview.recentLogs.map((logItem) => (
                <div
                  key={logItem.id}
                  className="p-2.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 flex items-center justify-between gap-2"
                >
                  <div className="min-w-0">
                    <div className="truncate font-medium">{logItem.message}</div>
                    <div className="text-[11px] text-slate-400 font-mono" dir="ltr">
                      {logItem.module}
                    </div>
                  </div>
                  <StatusBadge
                    label={logItem.level}
                    tone={
                      logItem.level === "ERROR" || logItem.level === "FATAL"
                        ? "danger"
                        : logItem.level === "WARN"
                        ? "warning"
                        : "info"
                    }
                  />
                </div>
              ))}
            </div>
          )}
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-3 mb-3">
          <h3 className="text-sm font-bold flex items-center gap-2">
            <Icon name="shield" className="w-4 h-4 text-teal-500" />
            مشخصات فنی هسته و دیتابیس محلی
          </h3>
          <StatusBadge
            label={
              dbStatus?.connected
                ? `SQLite (${dbStatus.journalMode.toUpperCase()}) • FK: ON • Migration v${dbStatus.schemaVersion}`
                : "نامشخص"
            }
            tone={dbStatus?.connected ? "success" : "danger"}
          />
        </div>
        {systemInfo && dbStatus && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3 text-[11px]">
            <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-slate-500">محیط اجرا</div>
              <div className="font-mono mt-1" dir="ltr">
                {systemInfo.os}/{systemInfo.arch} • {systemInfo.goVersion}
              </div>
            </div>
            <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-slate-500">آخرین Ping هسته</div>
              <div className="mt-1">
                {lastPing ? formatDateTime(lastPing.timestamp, numeralStyle) : formatDateTime(systemInfo.startedAt, numeralStyle)}
              </div>
            </div>
            <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-slate-500">مسیر دیتابیس</div>
              <div className="font-mono mt-1 truncate" dir="ltr" title={dbStatus.filePath}>
                {dbStatus.filePath}
              </div>
            </div>
          </div>
        )}
      </section>
    </div>
  );
}