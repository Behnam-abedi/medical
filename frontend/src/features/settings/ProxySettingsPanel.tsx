import { useCallback, useEffect, useState } from "react";
import {
  getProxySettings,
  saveProxySettings,
  testProxyConnection,
  type ProxyConfig,
  type ProxyProtocol,
  type ProxyTestResult,
} from "../../lib/settingsBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { StatusBadge } from "../../components/ui/StatusBadge";

const DEFAULT_PROXY: ProxyConfig = {
  enabled: false,
  protocol: "http",
  host: "127.0.0.1",
  port: 10809,
  username: "",
  password: "",
  updatedAt: "",
};

const QUICK_PRESETS: { label: string; protocol: ProxyProtocol; port: number }[] = [
  { label: "v2rayN HTTP (10809)", protocol: "http", port: 10809 },
  { label: "v2rayN SOCKS5 (10808)", protocol: "socks5", port: 10808 },
  { label: "Clash / Verge (7890)", protocol: "http", port: 7890 },
  { label: "Hiddify HTTP (12334)", protocol: "http", port: 12334 },
  { label: "Nekoray SOCKS5 (2080)", protocol: "socks5", port: 2080 },
];

export function ProxySettingsPanel() {
  const { numeralStyle, addToast, proxyConfig, syncProxyConfig } = useUI();

  const [cfg, setCfg] = useState<ProxyConfig>(DEFAULT_PROXY);
  const [isLoading, setIsLoading] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [isTesting, setIsTesting] = useState(false);
  const [testTarget, setTestTarget] = useState("https://www.gstatic.com/generate_204");
  const [testResult, setTestResult] = useState<ProxyTestResult | null>(null);
  const [showPassword, setShowPassword] = useState(false);

  const loadProxy = useCallback(async () => {
    setIsLoading(true);
    try {
      const loaded = await getProxySettings();
      setCfg(loaded);
      syncProxyConfig(loaded);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن تنظیمات پروکسی شبکه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast, syncProxyConfig]);

  useEffect(() => {
    if (!proxyConfig) {
      return;
    }
    setCfg((prev) => ({
      ...prev,
      enabled: proxyConfig.enabled,
      updatedAt: proxyConfig.updatedAt,
    }));
  }, [proxyConfig?.enabled, proxyConfig?.updatedAt]);

  useEffect(() => {
    loadProxy();
  }, [loadProxy]);

  const handleSave = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setIsSaving(true);
    try {
      const saved = await saveProxySettings(cfg);
      setCfg(saved);
      syncProxyConfig(saved);
      addToast({
        title: saved.enabled
          ? `پروکسی شبکه فعال شد (${saved.protocol.toUpperCase()} — ${saved.host}:${saved.port})`
          : "پروکسی شبکه خاموش شد (اتصال مستقیم)",
        description: "تغییر بدون نیاز به بستن برنامه روی Google Ads و هوش مصنوعی اعمال شد.",
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره تنظیمات پروکسی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSaving(false);
    }
  };

  const handleQuickToggle = async (nextEnabled: boolean) => {
    const nextCfg: ProxyConfig = { ...cfg, enabled: nextEnabled };
    setCfg(nextCfg);
    setIsSaving(true);
    try {
      const saved = await saveProxySettings(nextCfg);
      setCfg(saved);
      syncProxyConfig(saved);
      addToast({
        title: saved.enabled
          ? `پروکسی روشن شد (${saved.protocol}://${saved.host}:${saved.port})`
          : "پروکسی خاموش شد (اتصال مستقیم)",
        tone: "info",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت پروکسی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSaving(false);
    }
  };

  const handleTest = async () => {
    setIsTesting(true);
    setTestResult(null);
    try {
      // ذخیره خودکار پیش از تست تا دقیقاً تنظیمات نمایش‌داده‌شده در فرم تست شود
      const saved = await saveProxySettings(cfg);
      setCfg(saved);
      syncProxyConfig(saved);
      const res = await testProxyConnection(testTarget.trim());
      setTestResult(res);
      addToast({
        title: res.success ? "اتصال شبکه برقرار است" : "اتصال ناموفق بود",
        description: res.message,
        tone: res.success ? "success" : "error",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در اجرای تست اتصال",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsTesting(false);
    }
  };

  return (
    <form
      onSubmit={handleSave}
      className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4 text-xs"
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 dark:border-slate-800 pb-3.5">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-bold">پروکسی شبکه و عبور از VPN سیستم (Google Ads و هوش مصنوعی)</h3>
            <StatusBadge
              label={
                cfg.enabled
                  ? `فعال: ${cfg.protocol.toUpperCase()} (${cfg.host}:${cfg.port})`
                  : "خاموش (اتصال مستقیم)"
              }
              tone={cfg.enabled ? "success" : "neutral"}
              dot
            />
          </div>
          <p className="text-slate-500 dark:text-slate-400">
            برای عبور درخواست‌های Google Ads و API هوش مصنوعی از VPN سیستم (مثل v2rayN، Clash یا Hiddify)، پروکسی را روشن کرده و پورت را وارد کنید.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={isSaving || isLoading}
            onClick={() => handleQuickToggle(!cfg.enabled)}
            className={`px-3.5 py-2 rounded-xl font-semibold transition-colors disabled:opacity-40 ${
              cfg.enabled
                ? "bg-amber-500/15 text-amber-700 dark:text-amber-300 border border-amber-500/40"
                : "bg-emerald-600 hover:bg-emerald-700 text-white"
            }`}
          >
            {cfg.enabled ? "خاموش کردن پروکسی" : "روشن کردن پروکسی"}
          </button>

          <button
            type="submit"
            disabled={isSaving || isLoading}
            className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {isSaving ? "در حال ذخیره..." : "ذخیره تنظیمات پروکسی"}
          </button>
        </div>
      </div>

      {/* دکمه‌های انتخاب سریع پورت VPNهای رایج */}
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-slate-500">تنظیم سریع پورت‌های رایج:</span>
        {QUICK_PRESETS.map((preset) => (
          <button
            key={preset.label}
            type="button"
            onClick={() =>
              setCfg((prev) => ({
                ...prev,
                enabled: true,
                protocol: preset.protocol,
                host: "127.0.0.1",
                port: preset.port,
              }))
            }
            dir="ltr"
            className={`px-2.5 py-1 rounded-lg border font-mono text-[11px] transition-colors ${
              cfg.protocol === preset.protocol && cfg.port === preset.port && cfg.enabled
                ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300 font-semibold"
                : "border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            {preset.label}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
        <label className="space-y-1">
          <span className="block text-slate-500">پروتکل پروکسی</span>
          <select
            value={cfg.protocol}
            onChange={(e) =>
              setCfg((prev) => ({ ...prev, protocol: e.target.value as ProxyProtocol }))
            }
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="http">HTTP / HTTPS Proxy</option>
            <option value="socks5">SOCKS5 (با DNS از سمت VPN)</option>
          </select>
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">آدرس هاست (Host)</span>
          <input
            type="text"
            value={cfg.host}
            onChange={(e) => setCfg((prev) => ({ ...prev, host: e.target.value }))}
            dir="ltr"
            placeholder="127.0.0.1"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">پورت پروکسی (Port)</span>
          <input
            type="number"
            min={1}
            max={65535}
            value={cfg.port}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                port: Math.max(1, Math.min(65535, Number(e.target.value) || 10809)),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">نام کاربری (اختیاری)</span>
          <input
            type="text"
            value={cfg.username}
            onChange={(e) => setCfg((prev) => ({ ...prev, username: e.target.value }))}
            dir="ltr"
            autoComplete="off"
            placeholder="خالی اگر نیاز نیست"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">رمز عبور (اختیاری)</span>
          <div className="flex items-center gap-1">
            <input
              type={showPassword ? "text" : "password"}
              value={cfg.password}
              onChange={(e) => setCfg((prev) => ({ ...prev, password: e.target.value }))}
              dir="ltr"
              autoComplete="off"
              placeholder="اختیاری"
              className="flex-1 min-w-0 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              className="px-2 py-2 rounded-xl border border-slate-200 dark:border-slate-700 text-[11px] shrink-0"
            >
              {showPassword ? "مخفی" : "نمایش"}
            </button>
          </div>
        </label>
      </div>

      {/* تست زنده اتصال */}
      <div className="pt-2 border-t border-slate-200 dark:border-slate-800 flex flex-wrap items-center gap-2">
        <span className="text-slate-500">تست زنده اتصال به:</span>
        <input
          type="text"
          value={testTarget}
          onChange={(e) => setTestTarget(e.target.value)}
          dir="ltr"
          className="flex-1 min-w-[240px] px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
        />
        <button
          type="button"
          disabled={isTesting}
          onClick={handleTest}
          className="px-4 py-1.5 rounded-xl border border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-300 hover:bg-sky-500/20 font-medium disabled:opacity-40"
        >
          {isTesting ? "در حال تست اتصال..." : "تست زنده پروکسی"}
        </button>
      </div>

      {testResult && (
        <div
          className={`p-3 rounded-xl border leading-5 ${
            testResult.success
              ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-800 dark:text-emerald-200"
              : "border-rose-500/40 bg-rose-500/10 text-rose-800 dark:text-rose-200"
          }`}
        >
          <div className="font-semibold">{testResult.message}</div>
          <div className="text-[11px] opacity-85 mt-0.5 font-mono" dir="ltr">
            Route: {testResult.routeMode} • Latency: {formatNumber(testResult.latencyMs, numeralStyle)} ms
          </div>
        </div>
      )}
    </form>
  );
}