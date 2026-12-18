import { useCallback, useEffect, useState } from "react";
import {
  getCategorySEOWeights,
  saveCategorySEOWeights,
  type CategorySEOWeightsConfig,
} from "../../lib/categorySeoBridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface CategorySEOWeightsPanelProps {
  onSaved?: () => void;
  compact?: boolean;
}

const DEFAULT_WEIGHTS: CategorySEOWeightsConfig = {
  searchVolume: 25,
  demandTrend: 20,
  commercialValue: 20,
  clusterDepth: 15,
  adCompetition: 10,
  organicSerp: 10,
  minCoverageForScore: 40,
};

const WEIGHT_FIELDS: {
  key: keyof Omit<CategorySEOWeightsConfig, "minCoverageForScore">;
  label: string;
  hint: string;
}[] = [
  {
    key: "searchVolume",
    label: "۱. حجم جستجوی واقعی خوشه‌ها",
    hint: "مجموع جستجوی ماهانه کلیدواژه‌های دسته (پیش‌فرض ۲۵)",
  },
  {
    key: "demandTrend",
    label: "۲. روند رشد تقاضا (سری ماهانه)",
    hint: "رشد تقاضای ۱۲ تا ۲۴ ماهه (پیش‌فرض ۲۰)",
  },
  {
    key: "commercialValue",
    label: "۳. قصد خرید و ارزش تجاری / CPC",
    hint: "سهم کلمات خرید/قیمت و CPC گوگل ادز (پیش‌فرض ۲۰)",
  },
  {
    key: "clusterDepth",
    label: "۴. پوشش و تنوع خوشه‌های محتوایی",
    hint: "تعداد خوشه‌ها و کلیدواژه‌های داده‌دار (پیش‌فرض ۱۵)",
  },
  {
    key: "adCompetition",
    label: "۵. رقابت تبلیغاتی Google Ads (جدا از سئو)",
    hint: "شاخص رقابت تبلیغاتی Ads (پیش‌فرض ۱۰)",
  },
  {
    key: "organicSerp",
    label: "۶. فرصت سئوی ارگانیک (بر پایه SERP)",
    hint: "در صورت نبود SERP خودکار از فرمول حذف می‌شود (پیش‌فرض ۱۰)",
  },
];

export function CategorySEOWeightsPanel({
  onSaved,
  compact = false,
}: CategorySEOWeightsPanelProps) {
  const { numeralStyle, addToast } = useUI();
  const [cfg, setCfg] = useState<CategorySEOWeightsConfig>(DEFAULT_WEIGHTS);
  const [isSaving, setIsSaving] = useState(false);

  const loadWeights = useCallback(async () => {
    try {
      const loaded = await getCategorySEOWeights();
      setCfg(loaded);
    } catch {
      // استفاده از پیش‌فرض در صورت خطای اولیه
    }
  }, []);

  useEffect(() => {
    loadWeights();
  }, [loadWeights]);

  const totalWeight =
    cfg.searchVolume +
    cfg.demandTrend +
    cfg.commercialValue +
    cfg.clusterDepth +
    cfg.adCompetition +
    cfg.organicSerp;

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsSaving(true);
    try {
      await saveCategorySEOWeights(cfg);
      addToast({
        title: "وزن‌های اختصاصی سئوی دسته‌بندی ذخیره شد",
        description: "این وزن‌ها کاملاً مستقل از وزن‌های امتیازدهی محصولات هستند. با اجرای مجدد تحلیل سئوی دسته‌ها، امتیازها بر اساس وزن جدید محاسبه می‌شوند.",
        tone: "success",
      });
      onSaved?.();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ذخیره وزن‌های سئوی دسته‌بندی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <section
      className={`rounded-2xl border border-teal-500/30 bg-white dark:bg-slate-900 ${
        compact ? "p-4" : "p-5"
      } space-y-4 text-xs`}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="flex items-center gap-2 flex-wrap">
            <h3 className="text-sm font-bold">
              وزن‌های امتیازدهی سئوی دسته‌بندی‌ها (مستقل از محصولات)
            </h3>
            <StatusBadge
              label={`مجموع وزن پایه: ${formatNumber(Math.round(totalWeight * 10) / 10, numeralStyle)}`}
              tone={Math.abs(totalWeight - 100) < 0.1 ? "success" : "info"}
            />
          </div>
          <p className="text-slate-500 dark:text-slate-400 mt-0.5">
            تنظیمات این بخش فقط روی «تحلیل سئو و اولویت‌بندی دسته‌بندی‌ها» اثر دارد و هیچ تغییری در فرمول امتیازدهی محصولات ایجاد نمی‌کند. معیارهای بدون داده به‌طور خودکار نرمال‌سازی می‌شوند.
          </p>
        </div>

        <button
          type="button"
          onClick={() => setCfg(DEFAULT_WEIGHTS)}
          className="px-3 py-1.5 rounded-xl border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
        >
          بازگردانی پیش‌فرض استاندارد (۱۰۰)
        </button>
      </div>

      <form onSubmit={handleSave} className="space-y-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          {WEIGHT_FIELDS.map((f) => (
            <label
              key={f.key}
              className="p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 space-y-1.5"
            >
              <div className="font-semibold text-slate-800 dark:text-slate-200">{f.label}</div>
              <input
                type="number"
                min={0}
                max={100}
                step={1}
                dir="ltr"
                value={cfg[f.key]}
                onChange={(e) =>
                  setCfg((prev) => ({
                    ...prev,
                    [f.key]: Math.max(0, Math.min(100, Number(e.target.value) || 0)),
                  }))
                }
                className="w-full px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 font-mono"
              />
              <div className="text-[10px] text-slate-500">{f.hint}</div>
            </label>
          ))}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-2 border-t border-slate-200 dark:border-slate-800">
          <label className="flex items-center gap-2">
            <span className="text-slate-600 dark:text-slate-400">
              حداقل پوشش معیارهای داده‌دار برای صدور امتیاز عددی (٪):
            </span>
            <input
              type="number"
              min={10}
              max={100}
              dir="ltr"
              value={cfg.minCoverageForScore}
              onChange={(e) =>
                setCfg((prev) => ({
                  ...prev,
                  minCoverageForScore: Math.max(10, Math.min(100, Number(e.target.value) || 40)),
                }))
              }
              className="w-20 px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
            />
          </label>

          <button
            type="submit"
            disabled={isSaving || totalWeight <= 0}
            className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-semibold disabled:opacity-40"
          >
            {isSaving ? "در حال ذخیره..." : "ذخیره وزن‌های سئوی دسته‌بندی"}
          </button>
        </div>
      </form>
    </section>
  );
}
