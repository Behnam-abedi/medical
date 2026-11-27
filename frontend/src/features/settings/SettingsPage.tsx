import { useCallback, useEffect, useState } from "react";
import {
  checkProviderAccess,
  deleteCredential,
  getProcessingSettings,
  getProvidersOverview,
  saveCredential,
  saveProcessingSettings,
  type AccessCheckResult,
  type CredentialSpec,
  type ProcessingSettings,
  type ProvidersOverview,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ScoringVersionsPanel } from "./ScoringVersionsPanel";
import { AISettingsPanel } from "./AISettingsPanel";

interface SettingsPageProps {
  onDatabaseChanged: () => void;
}

function accessStatusBadge(status: AccessCheckResult["status"]): {
  label: string;
  tone: BadgeTone;
} {
  switch (status) {
    case "ready":
      return { label: "آماده اتصال", tone: "success" };
    case "geo_restricted":
      return { label: "محدودیت geo=IR (قابل استفاده Global)", tone: "warning" };
    case "missing_credentials":
      return { label: "کلیدها ثبت نشده (Offline-First)", tone: "neutral" };
    case "no_public_official_api":
      return { label: "بدون API رسمی عمومی (ایمپورت CSV)", tone: "info" };
    default:
      return { label: "خطای اتصال", tone: "danger" };
  }
}

export function SettingsPage({ onDatabaseChanged }: SettingsPageProps) {
  const { numeralStyle, addToast } = useUI();

  const [isLoading, setIsLoading] = useState(false);
  const [overview, setOverview] = useState<ProvidersOverview | null>(null);
  const [processingCfg, setProcessingCfg] = useState<ProcessingSettings>({
    workerCount: 4,
    requestTimeoutSec: 30,
    maxRetries: 3,
    rateLimitPerSec: 2,
  });

  const [isSavingProcessing, setIsSavingProcessing] = useState(false);
  const [checkingProviderId, setCheckingProviderId] = useState<string | null>(null);
  const [credentialDrafts, setCredentialDrafts] = useState<Record<string, string>>({});
  const [busyCredKey, setBusyCredKey] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    setIsLoading(true);
    try {
      const [provOv, procCfg] = await Promise.all([
        getProvidersOverview(),
        getProcessingSettings(),
      ]);
      setOverview(provOv);
      setProcessingCfg(procCfg);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تنظیمات سامانه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const handleSaveProcessing = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsSavingProcessing(true);
    try {
      await saveProcessingSettings(processingCfg);
      addToast({
        title: "تنظیمات Worker Pool و مدیریت درخواست‌ها ذخیره شد",
        tone: "success",
      });
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره تنظیمات پردازش",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSavingProcessing(false);
    }
  };

  const handleCheckProvider = async (providerId: string) => {
    setCheckingProviderId(providerId);
    try {
      const res = await checkProviderAccess(providerId);
      addToast({
        title: `وضعیت ${res.providerName}`,
        description: res.summary,
        tone: res.status === "ready" ? "success" : "info",
      });
      await loadAll();
    } catch (err: unknown) {
      addToast({
        title: "خطا در بررسی دسترسی Provider",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setCheckingProviderId(null);
    }
  };

  const handleSaveCredential = async (spec: CredentialSpec) => {
    const val = (credentialDrafts[spec.key] ?? "").trim();
    if (!val) {
      addToast({
        title: `مقدار کلید «${spec.label}» نمی‌تواند خالی باشد`,
        tone: "warning",
      });
      return;
    }

    setBusyCredKey(spec.key);
    try {
      await saveCredential(spec.key, val);
      setCredentialDrafts((prev) => ({ ...prev, [spec.key]: "" }));
      addToast({
        title: `کلید «${spec.label}» در مخزن امن ذخیره شد`,
        description: "کلیدها هرگز در دیتابیس، لاگ یا خروجی بکاپ ذخیره نمی‌شوند.",
        tone: "success",
      });
      await loadAll();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره کلید امنیتی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyCredKey(null);
    }
  };

  const handleDeleteCredential = async (spec: CredentialSpec) => {
    setBusyCredKey(spec.key);
    try {
      await deleteCredential(spec.key);
      addToast({
        title: `کلید «${spec.label}» از مخزن امن حذف شد`,
        tone: "warning",
      });
      await loadAll();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف کلید امنیتی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyCredKey(null);
    }
  };

  const renderCredentialRow = (spec: CredentialSpec) => {
    const draft = credentialDrafts[spec.key] ?? "";
    const isBusy = busyCredKey === spec.key;

    return (
      <div
        key={spec.key}
        className="p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-2"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="font-semibold flex items-center gap-2">
              <span>{spec.label}</span>
              {spec.required && (
                <span className="text-[10px] text-amber-600 dark:text-amber-400">الزامی</span>
              )}
            </div>
            <div className="text-[11px] text-slate-500 mt-0.5">{spec.description}</div>
          </div>
          <StatusBadge
            label={spec.isConfigured ? "ثبت‌شده در مخزن امن" : "ثبت‌نشده"}
            tone={spec.isConfigured ? "success" : "neutral"}
            dot
          />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            type={spec.isSecret ? "password" : "text"}
            value={draft}
            onChange={(e) =>
              setCredentialDrafts((prev) => ({ ...prev, [spec.key]: e.target.value }))
            }
            placeholder={
              spec.isConfigured
                ? "مقدار جدید برای جایگزینی وارد کنید..."
                : `مقدار ${spec.label} را وارد کنید...`
            }
            dir="ltr"
            autoComplete="off"
            className="flex-1 min-w-[220px] px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 font-mono text-xs"
          />
          <button
            type="button"
            disabled={isBusy || !draft.trim()}
            onClick={() => handleSaveCredential(spec)}
            className="px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-xs font-medium disabled:opacity-40"
          >
            {isBusy ? "در حال ذخیره..." : "ذخیره امن"}
          </button>
          {spec.isConfigured && (
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handleDeleteCredential(spec)}
              className="px-3 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 text-xs disabled:opacity-40"
            >
              حذف
            </button>
          )}
        </div>
      </div>
    );
  };

  return (
    <div className="space-y-6 max-w-7xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-bold">تنظیمات هسته، منابع داده، کلیدهای امن و امتیازدهی</h2>
            {overview && (
              <StatusBadge
                label={`مخزن امن: ${overview.vaultBackendName}`}
                tone="success"
                dot
              />
            )}
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            پیکربندی Worker Pool، مدیریت کلیدهای API در مخزن امن سیستم‌عامل و تنظیم نسخه‌های الگوریتم امتیازدهی
          </p>
        </div>

        <button
          type="button"
          disabled={isLoading}
          onClick={loadAll}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
          بروزرسانی
        </button>
      </section>

      {/* ۱. تنظیمات Worker Pool و کنترل نرخ درخواست */}
      <form
        onSubmit={handleSaveProcessing}
        className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4 text-xs"
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-slate-800 pb-3">
          <div>
            <h3 className="text-sm font-bold">تنظیمات پیش‌فرض Worker Pool و مدیریت درخواست‌ها</h3>
            <p className="text-slate-500 dark:text-slate-400 mt-0.5">
              این مقادیر به‌صورت پیش‌فرض در صفحه «مدیریت پردازش‌ها» برای پردازش‌های دسته‌ای ۱۱ تا ۱۰۰ هزار محصول استفاده می‌شوند.
            </p>
          </div>
          <button
            type="submit"
            disabled={isSavingProcessing}
            className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {isSavingProcessing ? "در حال ذخیره..." : "ذخیره تنظیمات پردازش"}
          </button>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          <label className="space-y-1.5">
            <span className="block text-slate-500">تعداد Workerهای موازی (۱ تا ۳۲)</span>
            <input
              type="number"
              min={1}
              max={32}
              value={processingCfg.workerCount}
              onChange={(e) =>
                setProcessingCfg((prev) => ({
                  ...prev,
                  workerCount: Math.max(1, Math.min(32, Number(e.target.value) || 1)),
                }))
              }
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </label>

          <label className="space-y-1.5">
            <span className="block text-slate-500">مهلت زمانی هر درخواست (ثانیه)</span>
            <input
              type="number"
              min={5}
              max={300}
              value={processingCfg.requestTimeoutSec}
              onChange={(e) =>
                setProcessingCfg((prev) => ({
                  ...prev,
                  requestTimeoutSec: Math.max(5, Math.min(300, Number(e.target.value) || 30)),
                }))
              }
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </label>

          <label className="space-y-1.5">
            <span className="block text-slate-500">حداکثر تلاش مجدد (Retry)</span>
            <input
              type="number"
              min={0}
              max={10}
              value={processingCfg.maxRetries}
              onChange={(e) =>
                setProcessingCfg((prev) => ({
                  ...prev,
                  maxRetries: Math.max(0, Math.min(10, Number(e.target.value) || 0)),
                }))
              }
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </label>

          <label className="space-y-1.5">
            <span className="block text-slate-500">سقف نرخ (درخواست در ثانیه)</span>
            <input
              type="number"
              min={0}
              max={1000}
              step="0.5"
              value={processingCfg.rateLimitPerSec}
              onChange={(e) =>
                setProcessingCfg((prev) => ({
                  ...prev,
                  rateLimitPerSec: Math.max(0, Number(e.target.value) || 0),
                }))
              }
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            />
          </label>
        </div>
      </form>

      {/* ۲. گزارش شفاف دسترسی ایران و مدیریت Providerهای داده */}
      {overview && (
        <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-5 text-xs">
          <div className="space-y-2 border-b border-slate-200 dark:border-slate-800 pb-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-bold">منابع رسمی داده، شفافیت دسترسی ایران و مخزن امن کلیدها</h3>
              <StatusBadge label="بدون Scraping / بدون جعل داده" tone="info" dot />
            </div>
            <div className="p-3.5 rounded-xl border border-amber-500/30 bg-amber-500/10 text-amber-800 dark:text-amber-200 space-y-1 leading-5">
              <div>
                <strong>وضعیت Google Ads برای ایران:</strong> {overview.feasibility.googleAdsIranGeoStatus}
              </div>
              <div>
                <strong>وضعیت Google Trends:</strong> {overview.feasibility.googleTrendsOfficialNote}
              </div>
              <div>
                <strong>سیاست انطباق:</strong> {overview.feasibility.compliancePolicy}
              </div>
            </div>
          </div>

          <div className="space-y-4">
            {overview.providers.map((prov) => {
              const badge = accessStatusBadge(prov.access.status);
              return (
                <div
                  key={prov.id}
                  className="rounded-2xl border border-slate-200 dark:border-slate-800 p-4 space-y-3"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-bold">{prov.displayName}</span>
                        <StatusBadge label={badge.label} tone={badge.tone} dot />
                      </div>
                      <p className="text-slate-500 dark:text-slate-400">{prov.description}</p>
                    </div>

                    <button
                      type="button"
                      disabled={checkingProviderId === prov.id}
                      onClick={() => handleCheckProvider(prov.id)}
                      className="px-3.5 py-1.5 rounded-xl border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10 disabled:opacity-40"
                    >
                      {checkingProviderId === prov.id ? "در حال بررسی..." : "بررسی دسترسی"}
                    </button>
                  </div>

                  <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 space-y-1.5 leading-5">
                    <div>{prov.access.summary}</div>
                    {prov.capabilities.limitationsNote && (
                      <div className="text-[11px] text-amber-700 dark:text-amber-300">
                        {prov.capabilities.limitationsNote}
                      </div>
                    )}
                    {prov.access.checkedAt && (
                      <div className="text-[10px] text-slate-400">
                        آخرین بررسی: {formatDateTime(prov.access.checkedAt, numeralStyle)}
                      </div>
                    )}
                  </div>

                  {prov.credentials.length > 0 && (
                    <div className="space-y-2.5 pt-1">
                      {prov.credentials.map(renderCredentialRow)}
                    </div>
                  )}
                </div>
              );
            })}
          </div>

          {overview.aiCredentials.length > 0 && (
            <div className="pt-4 border-t border-slate-200 dark:border-slate-800 space-y-3">
              <div>
                <h4 className="text-sm font-bold">
                  کلیدهای سرویس‌های هوش مصنوعی (AI Product Intelligence — مرحله سوم)
                </h4>
                <p className="text-slate-500 dark:text-slate-400 mt-0.5">
                  تعداد کلیدهای قابل پیکربندی: {formatNumber(overview.aiCredentials.length, numeralStyle)} مورد (ذخیره امن درون {overview.vaultBackendName})
                </p>
              </div>
              <div className="space-y-2.5">
                {overview.aiCredentials.map(renderCredentialRow)}
              </div>
            </div>
          )}
        </section>
      )}

      {/* ۳. مدیریت نسخه‌ها و وزن‌های امتیازدهی (Demand Score & Business Opportunity Score) */}
      <ScoringVersionsPanel onDatabaseChanged={onDatabaseChanged} />
      <AISettingsPanel onDatabaseChanged={onDatabaseChanged} />
    </div>
  );
}