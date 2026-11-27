import { useCallback, useEffect, useState } from "react";
import {
  checkProviderAccess,
  deleteCredential,
  getProvidersOverview,
  saveCredential,
  type AccessCheckResult,
  type CredentialSpec,
  type ProvidersOverview,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";

function accessTone(status: AccessCheckResult["status"]): { label: string; tone: BadgeTone } {
  switch (status) {
    case "ready":
      return { label: "آماده به کار", tone: "success" };
    case "geo_restricted":
      return { label: "محدودیت جغرافیایی ایران", tone: "warning" };
    case "missing_credentials":
      return { label: "کلیدها ثبت نشده (Offline)", tone: "neutral" };
    case "no_public_official_api":
      return { label: "بدون API رسمی انبوه", tone: "warning" };
    default:
      return { label: "خطای اتصال", tone: "danger" };
  }
}

export function DataSourcesPanel() {
  const { addToast } = useUI();

  const [overview, setOverview] = useState<ProvidersOverview | null>(null);
  const [draftValues, setDraftValues] = useState<Record<string, string>>({});
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [checkingProvider, setCheckingProvider] = useState<string | null>(null);

  const loadOverview = useCallback(async () => {
    try {
      const ov = await getProvidersOverview();
      setOverview(ov);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری وضعیت منابع داده",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  }, [addToast]);

  useEffect(() => {
    loadOverview();
  }, [loadOverview]);

  const handleSaveCred = async (spec: CredentialSpec) => {
    const val = (draftValues[spec.key] ?? "").trim();
    if (!val) {
      return;
    }
    setBusyKey(spec.key);
    try {
      await saveCredential(spec.key, val);
      setDraftValues((prev) => ({ ...prev, [spec.key]: "" }));
      addToast({
        title: `کلید «${spec.label}» در مخزن امن ذخیره شد`,
        description: overview?.vaultBackendName,
        tone: "success",
      });
      await loadOverview();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره کلید امنیتی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyKey(null);
    }
  };

  const handleDeleteCred = async (spec: CredentialSpec) => {
    setBusyKey(spec.key);
    try {
      await deleteCredential(spec.key);
      addToast({
        title: `کلید «${spec.label}» از مخزن امن حذف شد`,
        tone: "warning",
      });
      await loadOverview();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف کلید امنیتی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setBusyKey(null);
    }
  };

  const handleCheckAccess = async (providerId: string) => {
    setCheckingProvider(providerId);
    try {
      const res = await checkProviderAccess(providerId);
      addToast({
        title: `بررسی ${res.providerName}`,
        description: res.summary,
        tone: res.status === "ready" ? "success" : "info",
      });
      await loadOverview();
    } catch (err: unknown) {
      addToast({
        title: "خطا در بررسی دسترسی منبع",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setCheckingProvider(null);
    }
  };

  const renderCredentialRow = (spec: CredentialSpec) => {
    const isBusy = busyKey === spec.key;
    return (
      <div
        key={spec.key}
        className="p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-2"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="font-semibold text-xs">
              {spec.label}
              {spec.required && <span className="text-rose-500 mr-1">*</span>}
            </div>
            <div className="text-[11px] text-slate-500">{spec.description}</div>
          </div>
          <StatusBadge
            label={spec.isConfigured ? "ذخیره‌شده در Vault" : "ثبت نشده"}
            tone={spec.isConfigured ? "success" : "neutral"}
            dot
          />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            type={spec.isSecret ? "password" : "text"}
            value={draftValues[spec.key] ?? ""}
            onChange={(e) =>
              setDraftValues((prev) => ({ ...prev, [spec.key]: e.target.value }))
            }
            dir="ltr"
            autoComplete="off"
            placeholder={
              spec.isConfigured
                ? "برای جایگزینی مقدار جدید وارد کنید (مقدار فعلی امن است)"
                : `مقدار ${spec.label} را وارد کنید...`
            }
            className="flex-1 min-w-[200px] px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-mono"
          />
          <button
            type="button"
            disabled={isBusy || !(draftValues[spec.key] ?? "").trim()}
            onClick={() => handleSaveCred(spec)}
            className="px-3 py-1.5 rounded-lg bg-teal-600 hover:bg-teal-700 text-white text-xs font-medium disabled:opacity-40"
          >
            ذخیره امن
          </button>
          {spec.isConfigured && (
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handleDeleteCred(spec)}
              className="px-2.5 py-1.5 rounded-lg border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 text-xs disabled:opacity-40"
            >
              حذف
            </button>
          )}
        </div>
      </div>
    );
  };

  if (!overview) {
    return null;
  }

  return (
    <div className="space-y-5 text-xs">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 dark:border-slate-800 pb-3">
          <div>
            <h3 className="text-sm font-bold">
              منابع داده گوگل، بررسی دسترسی بازار ایران و مخزن امن API Keyها
            </h3>
            <p className="text-slate-500 dark:text-slate-400 mt-0.5">
              تمامی کلیدها خارج از دیتابیس و فایل تنظیمات، مستقیماً در{" "}
              <strong dir="ltr">{overview.vaultBackendName}</strong> ذخیره می‌شوند.
            </p>
          </div>
          <StatusBadge label={overview.vaultBackendName} tone="success" dot />
        </div>

        <div className="rounded-xl border border-sky-500/30 bg-sky-500/5 p-4 space-y-2">
          <div className="font-bold text-sky-700 dark:text-sky-300">
            گزارش شفاف دسترسی منابع گوگل برای بازار ایران
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5 text-[11px] leading-5">
            <div>
              <strong>Google Ads API (ایران):</strong> {overview.feasibility.googleAdsIranGeoStatus}
            </div>
            <div>
              <strong>Google Trends:</strong> {overview.feasibility.googleTrendsOfficialNote}
            </div>
          </div>
          <div className="pt-1 border-t border-sky-500/20 text-[11px] text-slate-600 dark:text-slate-300">
            <strong>مسیرهای مجاز و پیشنهادی:</strong>
            <ul className="mt-1 space-y-0.5 list-disc list-inside">
              {overview.feasibility.recommendedLegalSources.map((src) => (
                <li key={src}>{src}</li>
              ))}
            </ul>
          </div>
        </div>

        <div className="space-y-4">
          {overview.providers.map((prov) => {
            const st = accessTone(prov.access.status);
            return (
              <div
                key={prov.id}
                className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-bold text-sm">{prov.displayName}</span>
                      <StatusBadge label={st.label} tone={st.tone} dot />
                      <StatusBadge
                        label={
                          prov.capabilities.supportsIranGeo
                            ? "پشتیبانی ایران (IR)"
                            : "بدون پشتیبانی geo=IR"
                        }
                        tone={prov.capabilities.supportsIranGeo ? "success" : "warning"}
                      />
                    </div>
                    <p className="text-slate-500 dark:text-slate-400">{prov.description}</p>
                  </div>

                  <button
                    type="button"
                    disabled={checkingProvider === prov.id}
                    onClick={() => handleCheckAccess(prov.id)}
                    className="px-3 py-1.5 rounded-xl border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium disabled:opacity-40"
                  >
                    {checkingProvider === prov.id ? "در حال بررسی..." : "بررسی وضعیت دسترسی"}
                  </button>
                </div>

                <div className="p-3 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200/80 dark:border-slate-800 text-[11px] leading-5 text-slate-700 dark:text-slate-300">
                  <div>{prov.access.summary}</div>
                  <div className="text-slate-500 mt-1">{prov.capabilities.limitationsNote}</div>
                </div>

                {prov.credentials.length > 0 && (
                  <div className="space-y-2 pt-1">
                    {prov.credentials.map(renderCredentialRow)}
                  </div>
                )}
              </div>
            );
          })}
        </div>

        <div className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3">
          <div>
            <div className="font-bold text-sm">کلیدهای امن هوش مصنوعی (OpenAI و Gemini — آماده برای مرحله ۳)</div>
            <div className="text-[11px] text-slate-500 mt-0.5">
              ذخیره‌سازی ایمن در همان مخزن سیستم‌عامل؛ بدون هیچ فراخوانی خودکار
            </div>
          </div>
          <div className="space-y-2">{overview.aiCredentials.map(renderCredentialRow)}</div>
        </div>
      </section>
    </div>
  );
}