import { useCallback, useEffect, useMemo, useState } from "react";
import {
  activateScoringVersion,
  compareScoringVersions,
  createScoringVersion,
  listProducts,
  listScoringVersions,
  type ProductListItem,
  type ProductListQuery,
  type ScoringVersionComparison,
  type ScoringVersionConfig,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface ScoringVersionsPanelProps {
  onDatabaseChanged: () => void;
}

const DEMAND_WEIGHT_FIELDS: { key: string; label: string; def: number }[] = [
  { key: "monthly_search_volume", label: "حجم جستجوی ماهانه", def: 22 },
  { key: "qoq_growth", label: "رشد فصلی تعدیل‌شده (QoQ)", def: 16 },
  { key: "yoy_growth", label: "رشد سالانه تعدیل‌شده (YoY)", def: 15 },
  { key: "demand_stability", label: "پایداری تقاضا", def: 13 },
  { key: "seasonality", label: "وضعیت فصلی بودن", def: 8 },
  { key: "ad_competition", label: "رقابت تبلیغاتی", def: 8 },
  { key: "related_keywords_count", label: "تعداد کلیدواژه‌های دارای داده", def: 7 },
  { key: "brand_demand", label: "تقاضای برند مرتبط", def: 6 },
  { key: "purchase_intent", label: "قصد خرید جستجوگران", def: 5 },
];

const BUSINESS_WEIGHT_FIELDS: { key: string; label: string; def: number }[] = [
  { key: "biz_demand_strength", label: "قدرت تقاضا (Demand Score)", def: 30 },
  { key: "biz_growth_momentum", label: "شتاب رشد تعدیل‌شده", def: 20 },
  { key: "biz_profit_margin", label: "حاشیه سود واقعی ثبت‌شده", def: 20 },
  { key: "biz_competition_gap", label: "شکاف رقابت و عرضه", def: 15 },
  { key: "biz_market_stability", label: "پایداری و غیرفصلی بودن", def: 15 },
];

const SAMPLE_PRODUCTS_QUERY: ProductListQuery = {
  search: "",
  brand: "",
  categoryId: null,
  uncategorizedOnly: false,
  processingStatus: "all",
  stockStatus: "all",
  priceFilter: "all",
  trendDirection: "all",
  competition: "all",
  minDemandScore: null,
  maxDemandScore: null,
  minBusinessScore: null,
  maxBusinessScore: null,
  minConfidence: null,
  maxConfidence: null,
  minSearchVolume: null,
  maxSearchVolume: null,
  minQoqGrowth: null,
  maxQoqGrowth: null,
  minYoyGrowth: null,
  maxYoyGrowth: null,
  onlyIncompleteData: false,
  onlyWithErrors: false,
  sortBy: "demand_score",
  sortDir: "desc",
  page: 1,
  pageSize: 40,
};

function defaultDemandMap(): Record<string, number> {
  const m: Record<string, number> = {};
  for (const f of DEMAND_WEIGHT_FIELDS) m[f.key] = f.def;
  return m;
}

function defaultBizMap(): Record<string, number> {
  const m: Record<string, number> = {};
  for (const f of BUSINESS_WEIGHT_FIELDS) m[f.key] = f.def;
  return m;
}

export function ScoringVersionsPanel({ onDatabaseChanged }: ScoringVersionsPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [versions, setVersions] = useState<ScoringVersionConfig[]>([]);
  const [sampleProducts, setSampleProducts] = useState<ProductListItem[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  // فرم ایجاد نسخه جدید
  const [versionTag, setVersionTag] = useState("");
  const [description, setDescription] = useState("");
  const [activateOnSave, setActivateOnSave] = useState(true);
  const [demandWeights, setDemandWeights] = useState<Record<string, number>>(defaultDemandMap);
  const [businessWeights, setBusinessWeights] = useState<Record<string, number>>(defaultBizMap);
  const [minConfidence, setMinConfidence] = useState(40);
  const [minBaseVolume, setMinBaseVolume] = useState(200);
  const [isSaving, setIsSaving] = useState(false);

  // شبیه‌ساز مقایسه دو نسخه
  const [compareProductId, setCompareProductId] = useState<string>("");
  const [versionAId, setVersionAId] = useState<string>("");
  const [versionBId, setVersionBId] = useState<string>("");
  const [comparison, setComparison] = useState<ScoringVersionComparison | null>(null);
  const [isComparing, setIsComparing] = useState(false);

  const loadData = useCallback(async () => {
    setIsLoading(true);
    try {
      const [verList, prodRes] = await Promise.all([
        listScoringVersions(),
        listProducts(SAMPLE_PRODUCTS_QUERY),
      ]);
      setVersions(verList);
      setSampleProducts(prodRes.items);
      if (verList.length >= 2) {
        setVersionAId((prev) => prev || String(verList[verList.length - 1].id));
        setVersionBId((prev) => prev || String(verList[0].id));
      } else if (verList.length === 1) {
        setVersionAId((prev) => prev || String(verList[0].id));
        setVersionBId((prev) => prev || String(verList[0].id));
      }
      if (prodRes.items.length > 0) {
        setCompareProductId((prev) => prev || String(prodRes.items[0].id));
      }
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری نسخه‌های امتیازدهی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const demandSum = useMemo(
    () => Object.values(demandWeights).reduce((acc, v) => acc + (Number(v) || 0), 0),
    [demandWeights]
  );

  const businessSum = useMemo(
    () => Object.values(businessWeights).reduce((acc, v) => acc + (Number(v) || 0), 0),
    [businessWeights]
  );

  const loadTemplateFromVersion = (ver: ScoringVersionConfig) => {
    setDemandWeights({ ...defaultDemandMap(), ...ver.weights });
    setBusinessWeights({ ...defaultBizMap(), ...ver.businessWeights });
    setMinConfidence(ver.thresholds.min_confidence_for_score || 40);
    setMinBaseVolume(ver.thresholds.min_base_volume_for_full_growth || 200);
    setVersionTag(`${ver.versionTag}-custom`);
    addToast({
      title: `وزن‌های نسخه ${ver.versionTag} در فرم بارگذاری شد`,
      tone: "info",
    });
  };

  const handleCreateVersion = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!versionTag.trim()) {
      addToast({ title: "برچسب نسخه (مثلاً v1.1.0-profit) الزامی است", tone: "warning" });
      return;
    }

    setIsSaving(true);
    try {
      const created = await createScoringVersion({
        versionTag: versionTag.trim(),
        formulaSemver: "1.1.0",
        weights: demandWeights,
        businessWeights,
        thresholds: {
          min_confidence_for_score: minConfidence,
          min_base_volume_for_full_growth: minBaseVolume,
          volume_damping_log_base: 10,
        },
        description: description.trim(),
        activate: activateOnSave,
      });
      setVersionTag("");
      setDescription("");
      addToast({
        title: `نسخه «${created.versionTag}» ثبت شد`,
        description: created.isActive
          ? "به‌عنوان نسخه فعال جدید تنظیم شد. برای اعمال روی محصولات قبلی، امتیازدهی گروهی را اجرا کنید."
          : "در آرشیو نسخه‌ها ذخیره شد.",
        tone: "success",
      });
      await loadData();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ثبت نسخه جدید امتیازدهی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSaving(false);
    }
  };

  const handleActivate = async (ver: ScoringVersionConfig) => {
    try {
      await activateScoringVersion(ver.id);
      addToast({
        title: `نسخه «${ver.versionTag}» فعال شد`,
        tone: "success",
      });
      await loadData();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در فعال‌سازی نسخه",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const handleCompare = async () => {
    const pid = Number(compareProductId);
    const vA = Number(versionAId);
    const vB = Number(versionBId);
    if (!pid || !vA || !vB) {
      addToast({ title: "لطفاً محصول و هر دو نسخه را انتخاب کنید", tone: "warning" });
      return;
    }

    setIsComparing(true);
    try {
      const res = await compareScoringVersions(pid, vA, vB);
      setComparison(res);
    } catch (err: unknown) {
      addToast({
        title: "خطا در مقایسه دو نسخه امتیازدهی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsComparing(false);
    }
  };

  const formatDelta = (delta: number | null) => {
    if (delta === null) return "—";
    return `${delta > 0 ? "+" : ""}${formatNumber(delta, numeralStyle)}`;
  };

  return (
    <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-6 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 dark:border-slate-800 pb-4">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-bold">
              مدیریت وزن‌های امتیازدهی و مقایسه نسخه‌های الگوریتم (Demand & Business Opportunity)
            </h3>
            <StatusBadge label="قابل تنظیم و نسخه‌گذاری‌شده" tone="info" dot />
          </div>
          <p className="text-slate-500 dark:text-slate-400 mt-1">
            هر تغییر در وزن‌ها به صورت نسخه مستقل ثبت می‌شود تا تاریخچه امتیازهای قبلی دست‌نخورده و قابل مقایسه باقی بماند.
          </p>
        </div>
        <button
          type="button"
          disabled={isLoading}
          onClick={loadData}
          className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700"
        >
          <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
          بروزرسانی
        </button>
      </div>

      {/* ۱. جدول نسخه‌های موجود */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
        <div className="px-4 py-2.5 bg-slate-50 dark:bg-slate-950/70 border-b border-slate-200 dark:border-slate-800 font-bold">
          نسخه‌های ثبت‌شده ({formatNumber(versions.length, numeralStyle)})
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-right border-collapse">
            <thead className="bg-slate-50/70 dark:bg-slate-950/40 text-slate-500 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-3 py-2">نسخه</th>
                <th className="px-3 py-2">وضعیت</th>
                <th className="px-3 py-2">آستانه Confidence</th>
                <th className="px-3 py-2">حداقل حجم پایه</th>
                <th className="px-3 py-2">توضیحات</th>
                <th className="px-3 py-2">تاریخ</th>
                <th className="px-3 py-2">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {versions.map((ver) => (
                <tr key={ver.id}>
                  <td className="px-3 py-2 font-mono font-bold" dir="ltr">
                    {ver.versionTag}
                  </td>
                  <td className="px-3 py-2 whitespace-nowrap">
                    <StatusBadge
                      label={ver.isActive ? "نسخه فعال" : "آرشیو"}
                      tone={ver.isActive ? "success" : "neutral"}
                      dot={ver.isActive}
                    />
                  </td>
                  <td className="px-3 py-2">
                    {formatNumber(ver.thresholds.min_confidence_for_score, numeralStyle)}٪
                  </td>
                  <td className="px-3 py-2">
                    {formatNumber(ver.thresholds.min_base_volume_for_full_growth, numeralStyle)}
                  </td>
                  <td className="px-3 py-2 text-slate-500 max-w-xs truncate">
                    {ver.description || "—"}
                  </td>
                  <td className="px-3 py-2 whitespace-nowrap text-slate-500">
                    {ver.createdAt ? formatDateTime(ver.createdAt, numeralStyle) : "—"}
                  </td>
                  <td className="px-3 py-2 whitespace-nowrap">
                    <div className="flex items-center gap-1.5">
                      {!ver.isActive && (
                        <button
                          type="button"
                          onClick={() => handleActivate(ver)}
                          className="px-2.5 py-1 rounded-lg bg-teal-600 text-white text-[11px]"
                        >
                          فعال‌سازی
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => loadTemplateFromVersion(ver)}
                        className="px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 text-[11px]"
                      >
                        کپی در فرم
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* ۲. فرم ایجاد نسخه جدید با وزن‌های سفارشی */}
      <form
        onSubmit={handleCreateVersion}
        className="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/60 dark:bg-slate-950/50 p-4 space-y-4"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h4 className="font-bold text-sm">ایجاد نسخه جدید امتیازدهی با وزن‌های دلخواه</h4>
          <div className="flex flex-wrap items-center gap-2 text-[11px]">
            <StatusBadge
              label={`مجموع وزن Demand: ${formatNumber(demandSum, numeralStyle)}`}
              tone={Math.abs(demandSum - 100) < 0.1 ? "success" : "warning"}
            />
            <StatusBadge
              label={`مجموع وزن فرصت تجاری: ${formatNumber(businessSum, numeralStyle)}`}
              tone={Math.abs(businessSum - 100) < 0.1 ? "success" : "warning"}
            />
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
          <input
            type="text"
            value={versionTag}
            onChange={(e) => setVersionTag(e.target.value)}
            placeholder="نام نسخه (مثلاً v1.1.0-profit)"
            dir="ltr"
            className="px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 font-mono"
          />
          <input
            type="text"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="توضیح استراتژی این نسخه..."
            className="md:col-span-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900"
          />
          <label className="inline-flex items-center gap-2 px-2 cursor-pointer">
            <input
              type="checkbox"
              checked={activateOnSave}
              onChange={(e) => setActivateOnSave(e.target.checked)}
              className="rounded border-slate-300 text-teal-600"
            />
            <span>بلافاصله فعال شود</span>
          </label>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-3.5 space-y-2.5">
            <div className="font-bold text-teal-700 dark:text-teal-300">
              وزن معیارهای Demand Score (۹ معیار)
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {DEMAND_WEIGHT_FIELDS.map((f) => (
                <label key={f.key} className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-slate-600 dark:text-slate-300 truncate">
                    {f.label}
                  </span>
                  <input
                    type="number"
                    min={0}
                    max={100}
                    value={demandWeights[f.key] ?? 0}
                    onChange={(e) =>
                      setDemandWeights((prev) => ({
                        ...prev,
                        [f.key]: Math.max(0, Number(e.target.value) || 0),
                      }))
                    }
                    className="w-16 px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-center"
                  />
                </label>
              ))}
            </div>
          </div>

          <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-3.5 space-y-3">
            <div className="font-bold text-sky-700 dark:text-sky-300">
              وزن معیارهای Business Opportunity Score (۵ معیار) و آستانه‌ها
            </div>
            <div className="space-y-2">
              {BUSINESS_WEIGHT_FIELDS.map((f) => (
                <label key={f.key} className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-slate-600 dark:text-slate-300">
                    {f.label}
                  </span>
                  <input
                    type="number"
                    min={0}
                    max={100}
                    value={businessWeights[f.key] ?? 0}
                    onChange={(e) =>
                      setBusinessWeights((prev) => ({
                        ...prev,
                        [f.key]: Math.max(0, Number(e.target.value) || 0),
                      }))
                    }
                    className="w-16 px-2 py-1 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 text-center"
                  />
                </label>
              ))}
            </div>

            <div className="pt-2 border-t border-slate-200 dark:border-slate-800 grid grid-cols-2 gap-2">
              <label className="space-y-1">
                <span className="block text-[11px] text-slate-500">حداقل Data Confidence (٪)</span>
                <input
                  type="number"
                  min={10}
                  max={90}
                  value={minConfidence}
                  onChange={(e) => setMinConfidence(Math.max(10, Math.min(90, Number(e.target.value) || 40)))}
                  className="w-full px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                />
              </label>
              <label className="space-y-1">
                <span className="block text-[11px] text-slate-500">آستانه حجم پایه (Damping)</span>
                <input
                  type="number"
                  min={10}
                  max={5000}
                  value={minBaseVolume}
                  onChange={(e) => setMinBaseVolume(Math.max(10, Number(e.target.value) || 200))}
                  className="w-full px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                />
              </label>
            </div>
          </div>
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={isSaving || !versionTag.trim()}
            className="px-4 py-2 rounded-xl bg-teal-600 hover:bg-teal-700 text-white font-medium disabled:opacity-40"
          >
            {isSaving ? "در حال ثبت نسخه..." : "ذخیره نسخه جدید امتیازدهی"}
          </button>
        </div>
      </form>

      {/* ۳. شبیه‌ساز مقایسه زنده دو نسخه روی یک محصول */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3">
        <div>
          <h4 className="font-bold text-sm">مقایسه زنده دو نسخه الگوریتم روی یک محصول</h4>
          <p className="text-[11px] text-slate-500 mt-0.5">
            بدون تغییر در دیتابیس ببینید تغییر وزن‌ها چه اثری روی Demand Score و Business Opportunity Score یک محصول می‌گذارد.
          </p>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-12 gap-2.5 items-end">
          <div className="md:col-span-5 space-y-1">
            <label className="block text-[11px] text-slate-500">محصول هدف</label>
            <select
              value={compareProductId}
              onChange={(e) => setCompareProductId(e.target.value)}
              className="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
            >
              <option value="">— انتخاب محصول —</option>
              {sampleProducts.map((p) => (
                <option key={p.id} value={p.id}>
                  #{formatNumber(p.id, numeralStyle)} — {p.name}
                </option>
              ))}
            </select>
          </div>

          <div className="md:col-span-2 space-y-1">
            <label className="block text-[11px] text-slate-500">نسخه مبنا (A)</label>
            <select
              value={versionAId}
              onChange={(e) => setVersionAId(e.target.value)}
              className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
            >
              {versions.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.versionTag}
                </option>
              ))}
            </select>
          </div>

          <div className="md:col-span-2 space-y-1">
            <label className="block text-[11px] text-slate-500">نسخه جدید (B)</label>
            <select
              value={versionBId}
              onChange={(e) => setVersionBId(e.target.value)}
              className="w-full px-2.5 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono"
            >
              {versions.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.versionTag}
                </option>
              ))}
            </select>
          </div>

          <div className="md:col-span-3">
            <button
              type="button"
              disabled={isComparing || !compareProductId || versions.length === 0}
              onClick={handleCompare}
              className="w-full py-2 px-3 rounded-xl bg-slate-800 hover:bg-slate-700 dark:bg-slate-700 dark:hover:bg-slate-600 text-white font-medium disabled:opacity-40"
            >
              {isComparing ? "در حال شبیه‌سازی..." : "اجرای مقایسه نسخه‌ها"}
            </button>
          </div>
        </div>

        {comparison && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3 pt-3 border-t border-slate-200 dark:border-slate-800">
            <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 space-y-1">
              <div className="text-[11px] text-slate-500">نسخه A ({comparison.versionA.versionTag})</div>
              <div>
                Demand Score:{" "}
                <strong>
                  {comparison.resultA.demandScore !== null
                    ? formatNumber(comparison.resultA.demandScore, numeralStyle)
                    : "داده ناکافی"}
                </strong>
              </div>
              <div>
                Business Opportunity:{" "}
                <strong>
                  {comparison.resultA.businessOpportunityScore !== null
                    ? formatNumber(comparison.resultA.businessOpportunityScore, numeralStyle)
                    : "داده ناکافی"}
                </strong>
              </div>
            </div>

            <div className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 space-y-1">
              <div className="text-[11px] text-slate-500">نسخه B ({comparison.versionB.versionTag})</div>
              <div>
                Demand Score:{" "}
                <strong>
                  {comparison.resultB.demandScore !== null
                    ? formatNumber(comparison.resultB.demandScore, numeralStyle)
                    : "داده ناکافی"}
                </strong>
              </div>
              <div>
                Business Opportunity:{" "}
                <strong>
                  {comparison.resultB.businessOpportunityScore !== null
                    ? formatNumber(comparison.resultB.businessOpportunityScore, numeralStyle)
                    : "داده ناکافی"}
                </strong>
              </div>
            </div>

            <div className="p-3 rounded-xl bg-teal-500/10 border border-teal-500/30 space-y-1">
              <div className="text-[11px] text-teal-700 dark:text-teal-300 font-bold">
                اختلاف (B − A)
              </div>
              <div>
                تغییر Demand Score: <strong>{formatDelta(comparison.demandScoreDelta)}</strong>
              </div>
              <div>
                تغییر فرصت تجاری: <strong>{formatDelta(comparison.businessScoreDelta)}</strong>
              </div>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}