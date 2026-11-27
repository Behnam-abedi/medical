import { useCallback, useEffect, useState } from "react";
import {
  getAIModelPresets,
  getAISettings,
  getAIUsageSummary,
  saveAISettings,
  type AIModelPreset,
  type AIProviderType,
  type AISettings,
  type AIUsageSummary,
} from "../../lib/aiBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface AISettingsPanelProps {
  onDatabaseChanged: () => void;
}

const DEFAULT_AI_CFG: AISettings = {
  enabled: false,
  activeProvider: "openai",
  modelName: "gpt-4o-mini",
  customBaseUrl: "",
  temperature: 0.2,
  maxOutputTokens: 900,
  timeoutSec: 45,
  monthlyBudgetUsd: 10,
  maxRunCostUsd: 1.5,
  inputPricePer1m: 0.15,
  outputPricePer1m: 0.6,
  updatedAt: "",
};

export function AISettingsPanel({ onDatabaseChanged }: AISettingsPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [cfg, setCfg] = useState<AISettings>(DEFAULT_AI_CFG);
  const [presets, setPresets] = useState<AIModelPreset[]>([]);
  const [usage, setUsage] = useState<AIUsageSummary | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isSaving, setIsSaving] = useState(false);

  const loadAI = useCallback(async () => {
    setIsLoading(true);
    try {
      const [settings, modelPresets, usageSum] = await Promise.all([
        getAISettings(),
        getAIModelPresets(),
        getAIUsageSummary(),
      ]);
      setCfg(settings);
      setPresets(modelPresets);
      setUsage(usageSum);
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری تنظیمات هوش مصنوعی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadAI();
  }, [loadAI]);

  const applyPreset = (p: AIModelPreset) => {
    setCfg((prev) => ({
      ...prev,
      activeProvider: p.provider,
      modelName: p.modelName,
      inputPricePer1m: p.inputPricePer1m,
      outputPricePer1m: p.outputPricePer1m,
    }));
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsSaving(true);
    try {
      const saved = await saveAISettings(cfg);
      setCfg(saved);
      addToast({
        title: "تنظیمات AI Product Intelligence ذخیره شد",
        description: `ارائه‌دهنده: ${saved.activeProvider} | مدل: ${saved.modelName} | بودجه ماهانه: $${saved.monthlyBudgetUsd.toFixed(2)}`,
        tone: "success",
      });
      await loadAI();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره تنظیمات AI",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <form
      onSubmit={handleSave}
      className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-5 text-xs"
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 dark:border-slate-800 pb-4">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-bold">
              تنظیمات مدل، نرخ توکن و سقف بودجه AI Product Intelligence
            </h3>
            <StatusBadge
              label={cfg.enabled ? "ماژول AI فعال" : "ماژول AI غیرفعال"}
              tone={cfg.enabled ? "success" : "neutral"}
              dot
            />
            {usage && (
              <StatusBadge
                label={usage.apiKeyConfigured ? "کلید API ثبت‌شده" : "کلید API ثبت‌نشده"}
                tone={usage.apiKeyConfigured ? "success" : "warning"}
              />
            )}
          </div>
          <p className="text-slate-500 dark:text-slate-400 mt-1">
            کلیدهای API از بخش «کلیدهای سرویس‌های هوش مصنوعی» در بالا درون مخزن امن سیستم‌عامل نگهداری می‌شوند.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={isLoading}
            onClick={loadAI}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
          <button
            type="submit"
            disabled={isSaving}
            className="px-4 py-1.5 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {isSaving ? "در حال ذخیره..." : "ذخیره تنظیمات AI"}
          </button>
        </div>
      </div>

      {usage && (
        <div className="p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>
              مصرف ماه جاری (از {usage.monthStart}):{" "}
              <strong dir="ltr">${usage.monthSpentUsd.toFixed(4)}</strong> از{" "}
              <strong dir="ltr">${usage.monthlyBudgetUsd.toFixed(2)}</strong>
            </span>
            <span className="text-slate-500">
              {formatNumber(usage.monthCallsCount, numeralStyle)} تماس •{" "}
              {formatNumber(usage.monthTotalTokens, numeralStyle)} توکن
            </span>
          </div>
          <div className="w-full h-2 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
            <div
              className={`h-full transition-all ${
                usage.budgetUsedPct >= 85 ? "bg-rose-500" : "bg-teal-500"
              }`}
              style={{ width: `${Math.min(100, usage.budgetUsedPct)}%` }}
            />
          </div>
        </div>
      )}

      {presets.length > 0 && (
        <div className="space-y-1.5">
          <div className="text-[11px] text-slate-500">انتخاب سریع مدل و نرخ مرجع:</div>
          <div className="flex flex-wrap gap-2">
            {presets.map((p) => (
              <button
                key={`${p.provider}-${p.modelName}`}
                type="button"
                onClick={() => applyPreset(p)}
                className={`px-2.5 py-1 rounded-lg border font-mono text-[11px] transition-colors ${
                  cfg.activeProvider === p.provider && cfg.modelName === p.modelName
                    ? "border-teal-500 bg-teal-500/15 text-teal-700 dark:text-teal-300 font-semibold"
                    : "border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
                }`}
                dir="ltr"
              >
                {p.provider}: {p.modelName} (${p.inputPricePer1m}/${p.outputPricePer1m})
              </button>
            ))}
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3">
        <label className="flex items-center gap-2 p-2.5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 cursor-pointer">
          <input
            type="checkbox"
            checked={cfg.enabled}
            onChange={(e) => setCfg((prev) => ({ ...prev, enabled: e.target.checked }))}
            className="rounded border-slate-300 text-teal-600"
          />
          <span className="font-semibold">فعال‌سازی اجرای تحلیل هوش مصنوعی</span>
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">ارائه‌دهنده فعال</span>
          <select
            value={cfg.activeProvider}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                activeProvider: e.target.value as AIProviderType,
              }))
            }
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
          >
            <option value="openai">OpenAI (رسمی)</option>
            <option value="gemini">Google Gemini (رسمی)</option>
            <option value="openai_compatible">OpenAI-Compatible (سرور سفارشی / داخلی)</option>
          </select>
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">نام مدل (Model Name)</span>
          <input
            type="text"
            value={cfg.modelName}
            onChange={(e) => setCfg((prev) => ({ ...prev, modelName: e.target.value }))}
            dir="ltr"
            placeholder="gpt-4o-mini / gemini-2.5-flash"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">
            آدرس سرور سفارشی (الزامی برای OpenAI-Compatible)
          </span>
          <input
            type="text"
            value={cfg.customBaseUrl}
            onChange={(e) => setCfg((prev) => ({ ...prev, customBaseUrl: e.target.value }))}
            dir="ltr"
            placeholder="https://api.example.com/v1"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">سقف بودجه ماهانه (دلار USD)</span>
          <input
            type="number"
            min={0}
            step="0.5"
            value={cfg.monthlyBudgetUsd}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                monthlyBudgetUsd: Math.max(0, Number(e.target.value) || 0),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">حداکثر هزینه هر اجرا (دلار USD)</span>
          <input
            type="number"
            min={0}
            step="0.1"
            value={cfg.maxRunCostUsd}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                maxRunCostUsd: Math.max(0, Number(e.target.value) || 0),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">نرخ ورودی (دلار / ۱ میلیون توکن)</span>
          <input
            type="number"
            min={0}
            step="0.01"
            value={cfg.inputPricePer1m}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                inputPricePer1m: Math.max(0, Number(e.target.value) || 0),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">نرخ خروجی (دلار / ۱ میلیون توکن)</span>
          <input
            type="number"
            min={0}
            step="0.01"
            value={cfg.outputPricePer1m}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                outputPricePer1m: Math.max(0, Number(e.target.value) || 0),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">دمای مدل (Temperature: 0 تا 1)</span>
          <input
            type="number"
            min={0}
            max={1}
            step="0.05"
            value={cfg.temperature}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                temperature: Math.max(0, Math.min(1, Number(e.target.value) || 0)),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">حداکثر توکن خروجی هر محصول</span>
          <input
            type="number"
            min={150}
            max={4096}
            value={cfg.maxOutputTokens}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                maxOutputTokens: Math.max(150, Math.min(4096, Number(e.target.value) || 900)),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>

        <label className="space-y-1">
          <span className="block text-slate-500">مهلت زمانی پاسخ (ثانیه)</span>
          <input
            type="number"
            min={10}
            max={180}
            value={cfg.timeoutSec}
            onChange={(e) =>
              setCfg((prev) => ({
                ...prev,
                timeoutSec: Math.max(10, Math.min(180, Number(e.target.value) || 45)),
              }))
            }
            dir="ltr"
            className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
          />
        </label>
      </div>
    </form>
  );
}