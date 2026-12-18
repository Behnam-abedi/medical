import { useCallback, useEffect, useMemo, useState } from "react";
import {
  createBrand,
  deleteBrandsBatch,
  deleteCategoriesBatch,
  listBrands,
  updateBrand,
  updateBrandsStatusBatch,
  updateCategoriesStatusBatch,
  type BrandMasterStatus,
  type BrandRecord,
  type CategoryWithCount,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";

interface BrandsAndProposalsPanelProps {
  categories: CategoryWithCount[];
  onChanged: () => void;
}

type BrandStatusFilter = "all" | BrandMasterStatus;

function statusBadge(st: BrandMasterStatus): { label: string; tone: BadgeTone } {
  switch (st) {
    case "confirmed":
      return { label: "تأییدشده", tone: "success" };
    case "inactive":
      return { label: "غیرفعال", tone: "neutral" };
    default:
      return { label: "پیشنهادی", tone: "warning" };
  }
}

function sourceBadge(src: string): { label: string; tone: BadgeTone } {
  switch (src) {
    case "ai":
    case "ai_suggested":
      return { label: "پیشنهاد AI", tone: "warning" };
    case "import":
      return { label: "استخراج از فایل", tone: "info" };
    default:
      return { label: "دستی", tone: "neutral" };
  }
}

function parseAliasesInput(raw: string): string[] {
  return raw
    .split(/[،,\n]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function BrandsAndProposalsPanel({
  categories,
  onChanged,
}: BrandsAndProposalsPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [brands, setBrands] = useState<BrandRecord[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [isBusy, setIsBusy] = useState(false);

  // انتخاب در صف پیشنهادهای دسته‌بندی
  const [selectedSuggestedCatIds, setSelectedSuggestedCatIds] = useState<number[]>([]);
  const [rejectCatsConfirmOpen, setRejectCatsConfirmOpen] = useState(false);

  // فرم ایجاد برند جدید
  const [newName, setNewName] = useState("");
  const [newNameFa, setNewNameFa] = useState("");
  const [newAliasesText, setNewAliasesText] = useState("");

  // فیلتر و انتخاب جدول برندها
  const [brandSearch, setBrandSearch] = useState("");
  const [brandStatusFilter, setBrandStatusFilter] = useState<BrandStatusFilter>("all");
  const [selectedBrandIds, setSelectedBrandIds] = useState<number[]>([]);
  const [bulkDeleteBrandsOpen, setBulkDeleteBrandsOpen] = useState(false);
  const [singleDeleteBrand, setSingleDeleteBrand] = useState<BrandRecord | null>(null);

  // ویرایش inline برند
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [editNameFa, setEditNameFa] = useState("");
  const [editAliasesText, setEditAliasesText] = useState("");
  const [editStatus, setEditStatus] = useState<BrandMasterStatus>("confirmed");

  const loadBrands = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listBrands();
      setBrands(list);
      setSelectedBrandIds((prev) => prev.filter((id) => list.some((b) => b.id === id)));
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری لیست برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadBrands();
  }, [loadBrands]);

  const suggestedCategories = useMemo(
    () =>
      categories.filter(
        (c) => (c.status || (c.isConfirmed ? "confirmed" : "suggested")) === "suggested"
      ),
    [categories]
  );

  useEffect(() => {
    setSelectedSuggestedCatIds((prev) =>
      prev.filter((id) => suggestedCategories.some((c) => c.id === id))
    );
  }, [suggestedCategories]);

  const brandCounts = useMemo(() => {
    const counts = { all: brands.length, confirmed: 0, suggested: 0, inactive: 0 };
    for (const b of brands) {
      if (b.status === "confirmed") counts.confirmed++;
      else if (b.status === "inactive") counts.inactive++;
      else counts.suggested++;
    }
    return counts;
  }, [brands]);

  const filteredBrands = useMemo(() => {
    const q = brandSearch.trim().toLowerCase();
    return brands.filter((b) => {
      if (brandStatusFilter !== "all" && b.status !== brandStatusFilter) {
        return false;
      }
      if (q) {
        const hay = `${b.name} ${b.nameFa} ${b.aliases.join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [brandSearch, brandStatusFilter, brands]);

  const allSuggestedCatsSelected =
    suggestedCategories.length > 0 &&
    suggestedCategories.every((c) => selectedSuggestedCatIds.includes(c.id));

  const toggleAllSuggestedCats = () => {
    if (allSuggestedCatsSelected) {
      setSelectedSuggestedCatIds([]);
    } else {
      setSelectedSuggestedCatIds(suggestedCategories.map((c) => c.id));
    }
  };

  const allVisibleBrandsSelected =
    filteredBrands.length > 0 &&
    filteredBrands.every((b) => selectedBrandIds.includes(b.id));

  const toggleAllVisibleBrands = () => {
    if (allVisibleBrandsSelected) {
      const visibleSet = new Set(filteredBrands.map((b) => b.id));
      setSelectedBrandIds((prev) => prev.filter((id) => !visibleSet.has(id)));
    } else {
      const merged = new Set(selectedBrandIds);
      for (const b of filteredBrands) merged.add(b.id);
      setSelectedBrandIds(Array.from(merged));
    }
  };

  const handleApproveSuggestedCats = async (ids: number[]) => {
    if (ids.length === 0) return;
    setIsBusy(true);
    try {
      const updated = await updateCategoriesStatusBatch({
        categoryIds: ids,
        status: "confirmed",
      });
      addToast({
        title: `${formatNumber(updated, numeralStyle)} دسته‌بندی پیشنهادی تأیید شد`,
        tone: "success",
      });
      setSelectedSuggestedCatIds([]);
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تأیید دسته‌بندی‌های پیشنهادی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleConfirmRejectSuggestedCats = async () => {
    if (selectedSuggestedCatIds.length === 0) {
      setRejectCatsConfirmOpen(false);
      return;
    }
    setIsBusy(true);
    try {
      const res = await deleteCategoriesBatch(selectedSuggestedCatIds);
      addToast({ title: res.message, tone: "warning" });
      setRejectCatsConfirmOpen(false);
      setSelectedSuggestedCatIds([]);
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در رد و حذف دسته‌بندی‌های پیشنهادی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleCreateBrand = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newName.trim()) return;
    setIsBusy(true);
    try {
      await createBrand({
        name: newName.trim(),
        nameFa: newNameFa.trim(),
        aliases: parseAliasesInput(newAliasesText),
        sourceType: "manual",
        status: "confirmed",
      });
      setNewName("");
      setNewNameFa("");
      setNewAliasesText("");
      addToast({ title: "برند رسمی جدید ثبت شد", tone: "success" });
      await loadBrands();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ایجاد برند",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const startEditBrand = (b: BrandRecord) => {
    setEditingId(b.id);
    setEditName(b.name);
    setEditNameFa(b.nameFa);
    setEditAliasesText(b.aliases.join("، "));
    setEditStatus(b.status);
  };

  const handleSaveBrandEdit = async () => {
    if (!editingId || !editName.trim()) return;
    setIsBusy(true);
    try {
      await updateBrand({
        id: editingId,
        name: editName.trim(),
        nameFa: editNameFa.trim(),
        aliases: parseAliasesInput(editAliasesText),
        status: editStatus,
      });
      setEditingId(null);
      addToast({ title: "برند ویرایش و با محصولات متصل همگام شد", tone: "success" });
      await loadBrands();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ویرایش برند",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleBrandStatusBatch = async (ids: number[], status: BrandMasterStatus) => {
    if (ids.length === 0) return;
    setIsBusy(true);
    try {
      const updated = await updateBrandsStatusBatch({ brandIds: ids, status });
      const label = statusBadge(status).label;
      addToast({
        title: `وضعیت ${formatNumber(updated, numeralStyle)} برند به «${label}» تغییر یافت`,
        tone: "success",
      });
      setSelectedBrandIds([]);
      await loadBrands();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handleDeleteBrandsConfirmed = async (ids: number[]) => {
    if (ids.length === 0) return;
    setIsBusy(true);
    try {
      const res = await deleteBrandsBatch(ids);
      addToast({ title: res.message, tone: "warning" });
      setSingleDeleteBrand(null);
      setBulkDeleteBrandsOpen(false);
      setSelectedBrandIds([]);
      await loadBrands();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف برندها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* بخش ۱: صف تأیید گروهی دسته‌بندی‌های پیشنهادی */}
      <section className="rounded-2xl border border-amber-500/30 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="px-5 py-4 bg-amber-500/5 border-b border-amber-500/20 flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <h3 className="text-sm font-bold">صف دسته‌بندی‌های پیشنهادی در انتظار تأیید</h3>
              <StatusBadge
                label={`${formatNumber(suggestedCategories.length, numeralStyle)} مورد`}
                tone={suggestedCategories.length > 0 ? "warning" : "success"}
              />
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              دسته‌بندی‌های استخراج‌شده از فایل ورودی یا پیشنهادهای هوش مصنوعی پیش از قطعی‌شدن در این صف قرار می‌گیرند
            </p>
          </div>

          {suggestedCategories.length > 0 && (
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <button
                type="button"
                disabled={isBusy}
                onClick={() =>
                  handleApproveSuggestedCats(
                    selectedSuggestedCatIds.length > 0
                      ? selectedSuggestedCatIds
                      : suggestedCategories.map((c) => c.id)
                  )
                }
                className="px-3 py-1.5 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white font-medium disabled:opacity-40"
              >
                {selectedSuggestedCatIds.length > 0
                  ? `تأیید موارد انتخاب‌شده (${formatNumber(selectedSuggestedCatIds.length, numeralStyle)})`
                  : "تأیید همه دسته‌های پیشنهادی"}
              </button>
              {selectedSuggestedCatIds.length > 0 && (
                <button
                  type="button"
                  disabled={isBusy}
                  onClick={() => setRejectCatsConfirmOpen(true)}
                  className="px-3 py-1.5 rounded-xl bg-rose-600 hover:bg-rose-700 text-white font-medium disabled:opacity-40"
                >
                  رد و حذف انتخاب‌شده‌ها
                </button>
              )}
            </div>
          )}
        </div>

        {suggestedCategories.length === 0 ? (
          <div className="px-6 py-6 text-xs text-slate-500 text-center">
            در حال حاضر هیچ دسته‌بندی پیشنهادی در انتظار تأیید وجود ندارد.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs text-right border-collapse">
              <thead className="bg-slate-50 dark:bg-slate-950/60 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="px-3 py-2.5 w-10 text-center">
                    <input
                      type="checkbox"
                      checked={allSuggestedCatsSelected}
                      onChange={toggleAllSuggestedCats}
                    />
                  </th>
                  <th className="px-4 py-2.5 font-semibold">نام دسته‌بندی پیشنهادی</th>
                  <th className="px-4 py-2.5 font-semibold">منبع</th>
                  <th className="px-4 py-2.5 font-semibold">عملیات سریع</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {suggestedCategories.map((cat) => {
                  const src = sourceBadge(cat.sourceType);
                  return (
                    <tr key={cat.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-3 py-2.5 text-center">
                        <input
                          type="checkbox"
                          checked={selectedSuggestedCatIds.includes(cat.id)}
                          onChange={() =>
                            setSelectedSuggestedCatIds((prev) =>
                              prev.includes(cat.id)
                                ? prev.filter((x) => x !== cat.id)
                                : [...prev, cat.id]
                            )
                          }
                        />
                      </td>
                      <td className="px-4 py-2.5 font-medium">{cat.name}</td>
                      <td className="px-4 py-2.5">
                        <StatusBadge label={src.label} tone={src.tone} />
                      </td>
                      <td className="px-4 py-2.5 whitespace-nowrap">
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => handleApproveSuggestedCats([cat.id])}
                          className="px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border border-emerald-500/30 hover:bg-emerald-500/25 text-[11px]"
                        >
                          تأیید و فعال‌سازی
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* بخش ۲: مدیریت فهرست رسمی برندها و صف برندهای پیشنهادی */}
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div>
          <h3 className="text-sm font-bold">مدیریت فهرست رسمی برندها</h3>
          <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            برندهای تأییدشده این فهرست در تحلیل‌های برند و دسته‌بندی هوشمند AI استفاده می‌شوند و با فیلد برند محصولات همگام می‌مانند
          </p>
        </div>

        <form
          onSubmit={handleCreateBrand}
          className="grid grid-cols-1 md:grid-cols-12 gap-3 pt-2 border-t border-slate-200 dark:border-slate-800"
        >
          <div className="md:col-span-3">
            <input
              type="text"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="نام استاندارد برند (مثلاً: Omron)"
              className="w-full px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
            />
          </div>
          <div className="md:col-span-3">
            <input
              type="text"
              value={newNameFa}
              onChange={(e) => setNewNameFa(e.target.value)}
              placeholder="نام فارسی (مثلاً: امرن)"
              className="w-full px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
            />
          </div>
          <div className="md:col-span-4">
            <input
              type="text"
              value={newAliasesText}
              onChange={(e) => setNewAliasesText(e.target.value)}
              placeholder="نام‌های جایگزین (جداشده با ویرگول، مثلاً: عمرون، امران)"
              className="w-full px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
            />
          </div>
          <div className="md:col-span-2">
            <button
              type="submit"
              disabled={isBusy || !newName.trim()}
              className="w-full py-2 px-3 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40"
            >
              افزودن برند
            </button>
          </div>
        </form>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="p-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3 text-xs">
          <div className="flex flex-wrap items-center gap-1.5">
            {(
              [
                ["all", "همه برندها", brandCounts.all],
                ["confirmed", "تأییدشده", brandCounts.confirmed],
                ["suggested", "پیشنهادی", brandCounts.suggested],
                ["inactive", "غیرفعال", brandCounts.inactive],
              ] as [BrandStatusFilter, string, number][]
            ).map(([key, label, count]) => (
              <button
                key={key}
                type="button"
                onClick={() => setBrandStatusFilter(key)}
                className={`px-3 py-1.5 rounded-xl font-medium transition-colors ${
                  brandStatusFilter === key
                    ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                    : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
                }`}
              >
                {label} ({formatNumber(count, numeralStyle)})
              </button>
            ))}
          </div>

          <input
            type="text"
            value={brandSearch}
            onChange={(e) => setBrandSearch(e.target.value)}
            placeholder="جستجو در نام برند، نام فارسی یا نام جایگزین..."
            className="w-full sm:w-64 px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
          />
        </div>

        {selectedBrandIds.length > 0 && (
          <div className="px-4 py-2.5 bg-teal-500/10 border-b border-teal-500/20 flex flex-wrap items-center justify-between gap-2 text-xs">
            <span className="font-semibold text-teal-800 dark:text-teal-200">
              {formatNumber(selectedBrandIds.length, numeralStyle)} برند انتخاب شده است
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={isBusy}
                onClick={() => handleBrandStatusBatch(selectedBrandIds, "confirmed")}
                className="px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white font-medium disabled:opacity-40"
              >
                تأیید گروهی
              </button>
              <button
                type="button"
                disabled={isBusy}
                onClick={() => handleBrandStatusBatch(selectedBrandIds, "inactive")}
                className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium disabled:opacity-40"
              >
                غیرفعال‌سازی گروهی
              </button>
              <button
                type="button"
                disabled={isBusy}
                onClick={() => setBulkDeleteBrandsOpen(true)}
                className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white font-medium disabled:opacity-40"
              >
                حذف گروهی
              </button>
              <button
                type="button"
                onClick={() => setSelectedBrandIds([])}
                className="px-2.5 py-1.5 rounded-lg text-slate-500 hover:text-slate-700 dark:hover:text-slate-200"
              >
                لغو انتخاب
              </button>
            </div>
          </div>
        )}

        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-3 py-3 w-10 text-center">
                  <input
                    type="checkbox"
                    checked={allVisibleBrandsSelected}
                    onChange={toggleAllVisibleBrands}
                  />
                </th>
                <th className="px-4 py-3 font-semibold">نام استاندارد</th>
                <th className="px-4 py-3 font-semibold">نام فارسی</th>
                <th className="px-4 py-3 font-semibold">نام‌های جایگزین</th>
                <th className="px-4 py-3 font-semibold">منبع</th>
                <th className="px-4 py-3 font-semibold">محصولات فعال</th>
                <th className="px-4 py-3 font-semibold">وضعیت</th>
                <th className="px-4 py-3 font-semibold">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {filteredBrands.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-6 py-10 text-center text-slate-500">
                    {isLoading
                      ? "در حال بارگذاری برندها..."
                      : brands.length === 0
                      ? "هنوز برندی در فهرست رسمی ثبت نشده است. می‌توانید برندهای دلخواه را دستی اضافه کنید یا پس از اجرای دسته‌بندی هوشمند AI برندهای کشف‌شده را اینجا تأیید کنید."
                      : "هیچ برندی مطابق فیلتر فعلی یافت نشد."}
                  </td>
                </tr>
              ) : (
                filteredBrands.map((b) => {
                  const isEditing = editingId === b.id;
                  const st = statusBadge(b.status);
                  const src = sourceBadge(b.sourceType);
                  return (
                    <tr
                      key={b.id}
                      className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                        selectedBrandIds.includes(b.id) ? "bg-teal-500/5" : ""
                      }`}
                    >
                      <td className="px-3 py-3 text-center">
                        <input
                          type="checkbox"
                          checked={selectedBrandIds.includes(b.id)}
                          onChange={() =>
                            setSelectedBrandIds((prev) =>
                              prev.includes(b.id)
                                ? prev.filter((x) => x !== b.id)
                                : [...prev, b.id]
                            )
                          }
                        />
                      </td>
                      <td className="px-4 py-3 font-medium">
                        {isEditing ? (
                          <input
                            type="text"
                            value={editName}
                            onChange={(e) => setEditName(e.target.value)}
                            className="w-full max-w-[160px] px-2 py-1 rounded-lg border border-teal-500 bg-white dark:bg-slate-950 text-xs"
                          />
                        ) : (
                          b.name
                        )}
                      </td>
                      <td className="px-4 py-3">
                        {isEditing ? (
                          <input
                            type="text"
                            value={editNameFa}
                            onChange={(e) => setEditNameFa(e.target.value)}
                            className="w-full max-w-[140px] px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                          />
                        ) : (
                          b.nameFa || "—"
                        )}
                      </td>
                      <td className="px-4 py-3 text-slate-500">
                        {isEditing ? (
                          <input
                            type="text"
                            value={editAliasesText}
                            onChange={(e) => setEditAliasesText(e.target.value)}
                            className="w-full max-w-[190px] px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                          />
                        ) : b.aliases.length > 0 ? (
                          b.aliases.join("، ")
                        ) : (
                          "—"
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <StatusBadge label={src.label} tone={src.tone} />
                      </td>
                      <td className="px-4 py-3 font-semibold">
                        {formatNumber(b.productCount, numeralStyle)}
                      </td>
                      <td className="px-4 py-3">
                        {isEditing ? (
                          <select
                            value={editStatus}
                            onChange={(e) => setEditStatus(e.target.value as BrandMasterStatus)}
                            className="px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                          >
                            <option value="confirmed">تأییدشده</option>
                            <option value="suggested">پیشنهادی</option>
                            <option value="inactive">غیرفعال</option>
                          </select>
                        ) : (
                          <StatusBadge label={st.label} tone={st.tone} dot />
                        )}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        {isEditing ? (
                          <div className="flex items-center gap-1.5">
                            <button
                              type="button"
                              disabled={isBusy}
                              onClick={handleSaveBrandEdit}
                              className="px-2.5 py-1 rounded-lg bg-teal-600 text-white text-[11px]"
                            >
                              ذخیره
                            </button>
                            <button
                              type="button"
                              onClick={() => setEditingId(null)}
                              className="px-2.5 py-1 rounded-lg border border-slate-300 dark:border-slate-700 text-[11px]"
                            >
                              انصراف
                            </button>
                          </div>
                        ) : (
                          <div className="flex items-center gap-1.5">
                            {b.status !== "confirmed" && (
                              <button
                                type="button"
                                disabled={isBusy}
                                onClick={() => handleBrandStatusBatch([b.id], "confirmed")}
                                className="px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border border-emerald-500/30 hover:bg-emerald-500/25 text-[11px]"
                              >
                                تأیید
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() => startEditBrand(b)}
                              className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
                            >
                              ویرایش
                            </button>
                            <button
                              type="button"
                              onClick={() => setSingleDeleteBrand(b)}
                              className="px-2.5 py-1 rounded-lg border border-rose-500/30 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10 text-[11px]"
                            >
                              حذف
                            </button>
                          </div>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>

      <ConfirmDialog
        open={rejectCatsConfirmOpen}
        title="رد و حذف دسته‌بندی‌های پیشنهادی"
        description={`آیا از حذف ${formatNumber(selectedSuggestedCatIds.length, numeralStyle)} دسته‌بندی پیشنهادی انتخاب‌شده مطمئن هستید؟ هیچ محصولی حذف نخواهد شد.`}
        confirmLabel="رد و حذف"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmRejectSuggestedCats}
        onCancel={() => setRejectCatsConfirmOpen(false)}
      />

      <ConfirmDialog
        open={singleDeleteBrand !== null}
        title="حذف برند"
        description={
          singleDeleteBrand
            ? `آیا از حذف برند «${singleDeleteBrand.name}» مطمئن هستید؟ محصولات مرتبط حذف نمی‌شوند و فقط اتصال برند آن‌ها پاک می‌شود.`
            : ""
        }
        confirmLabel="حذف برند"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={() =>
          singleDeleteBrand ? handleDeleteBrandsConfirmed([singleDeleteBrand.id]) : undefined
        }
        onCancel={() => setSingleDeleteBrand(null)}
      />

      <ConfirmDialog
        open={bulkDeleteBrandsOpen}
        title="حذف گروهی برندها"
        description={`آیا از حذف ${formatNumber(selectedBrandIds.length, numeralStyle)} برند انتخاب‌شده مطمئن هستید؟ محصولات مرتبط حفظ می‌شوند.`}
        confirmLabel="حذف گروهی"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={() => handleDeleteBrandsConfirmed(selectedBrandIds)}
        onCancel={() => setBulkDeleteBrandsOpen(false)}
      />
    </div>
  );
}
