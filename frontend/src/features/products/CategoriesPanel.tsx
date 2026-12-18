import { useCallback, useEffect, useMemo, useState } from "react";
import {
  createCategory,
  deleteCategoriesBatch,
  deleteCategory,
  extractImportCategories,
  listCategories,
  seedStandardMedicalCategories,
  updateCategoriesStatusBatch,
  updateCategory,
  type CategoryStatus,
  type CategoryWithCount,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { SmartCategorizerPanel } from "./SmartCategorizerPanel";
import { CategoryProductsModal } from "./CategoryProductsModal";
import { BrandsAndProposalsPanel } from "./BrandsAndProposalsPanel";
import { CategorySEOPanel } from "./CategorySEOPanel";

interface CategoriesPanelProps {
  onChanged: () => void;
}

type CategoriesSubTab = "manage" | "proposals-brands" | "smart-ai" | "seo";
type StatusFilter = "all" | CategoryStatus;

function categoryStatusBadge(cat: CategoryWithCount): { label: string; tone: BadgeTone } {
  const st = cat.status || (cat.isConfirmed ? "confirmed" : "suggested");
  switch (st) {
    case "confirmed":
      return { label: "تأییدشده", tone: "success" };
    case "inactive":
      return { label: "غیرفعال", tone: "neutral" };
    default:
      return { label: "پیشنهادی", tone: "warning" };
  }
}

function sourceTypeLabel(sourceType: string): { label: string; tone: BadgeTone } {
  switch (sourceType) {
    case "import":
      return { label: "استخراج از فایل", tone: "info" };
    case "ai":
    case "ai_suggested":
      return { label: "پیشنهاد AI", tone: "warning" };
    default:
      return { label: "دستی", tone: "neutral" };
  }
}

export function CategoriesPanel({ onChanged }: CategoriesPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [subTab, setSubTab] = useState<CategoriesSubTab>("manage");
  const [categories, setCategories] = useState<CategoryWithCount[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [selectedIds, setSelectedIds] = useState<number[]>([]);

  const [newName, setNewName] = useState("");
  const [newParentId, setNewParentId] = useState<string>("");
  const [isSubmitting, setIsSubmitting] = useState(false);

  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [editParentId, setEditParentId] = useState<string>("");
  const [editStatus, setEditStatus] = useState<CategoryStatus>("confirmed");

  const [deleteTarget, setDeleteTarget] = useState<CategoryWithCount | null>(null);
  const [bulkDeleteOpen, setBulkDeleteOpen] = useState(false);
  const [viewingProductsCat, setViewingProductsCat] = useState<CategoryWithCount | null>(null);
  const [seoTargetCatId, setSeoTargetCatId] = useState<number | null>(null);

  const loadCategories = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listCategories();
      setCategories(list);
      setSelectedIds((prev) => prev.filter((id) => list.some((c) => c.id === id)));
    } catch (err: unknown) {
      addToast({
        title: "خطا در بارگذاری دسته‌بندی‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadCategories();
  }, [loadCategories]);

  const statusCounts = useMemo(() => {
    const counts = { all: categories.length, confirmed: 0, suggested: 0, inactive: 0 };
    for (const c of categories) {
      const st = c.status || (c.isConfirmed ? "confirmed" : "suggested");
      if (st === "confirmed") counts.confirmed++;
      else if (st === "inactive") counts.inactive++;
      else counts.suggested++;
    }
    return counts;
  }, [categories]);

  const filteredCategories = useMemo(() => {
    const q = search.trim().toLowerCase();
    return categories.filter((c) => {
      const st = c.status || (c.isConfirmed ? "confirmed" : "suggested");
      if (statusFilter !== "all" && st !== statusFilter) {
        return false;
      }
      if (q) {
        const matchName = c.name.toLowerCase().includes(q);
        const matchParent = (c.parentName || "").toLowerCase().includes(q);
        if (!matchName && !matchParent) return false;
      }
      return true;
    });
  }, [categories, search, statusFilter]);

  const allVisibleSelected =
    filteredCategories.length > 0 &&
    filteredCategories.every((c) => selectedIds.includes(c.id));

  const toggleSelectAllVisible = () => {
    if (allVisibleSelected) {
      const visibleSet = new Set(filteredCategories.map((c) => c.id));
      setSelectedIds((prev) => prev.filter((id) => !visibleSet.has(id)));
    } else {
      const merged = new Set(selectedIds);
      for (const c of filteredCategories) merged.add(c.id);
      setSelectedIds(Array.from(merged));
    }
  };

  const toggleSelectRow = (id: number) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]
    );
  };

  const handleSeedStandard = async () => {
    setIsSubmitting(true);
    try {
      const created = await seedStandardMedicalCategories();
      addToast({
        title:
          created > 0
            ? `${formatNumber(created, numeralStyle)} دسته‌بندی استاندارد تجهیزات پزشکی اضافه شد`
            : "تمام ۶ دسته‌بندی استاندارد از قبل موجود بودند",
        tone: "success",
      });
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در افزودن دسته‌بندی‌های استاندارد",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleExtractFromImportFiles = async () => {
    setIsSubmitting(true);
    try {
      const res = await extractImportCategories(null);
      addToast({
        title:
          res.createdSuggestedCount > 0
            ? `${formatNumber(res.createdSuggestedCount, numeralStyle)} دسته‌بندی پیشنهادی از فایل‌ها استخراج شد`
            : "دسته‌بندی جدیدی برای استخراج یافت نشد",
        description: res.message,
        tone: res.createdSuggestedCount > 0 ? "success" : "info",
      });
      if (res.createdSuggestedCount > 0) {
        setStatusFilter("suggested");
      }
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در استخراج دسته‌بندی‌های فایل",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newName.trim()) {
      return;
    }
    setIsSubmitting(true);
    try {
      await createCategory({
        name: newName.trim(),
        parentId: newParentId ? Number(newParentId) : null,
      });
      setNewName("");
      setNewParentId("");
      addToast({ title: "دسته‌بندی جدید ثبت شد", tone: "success" });
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ایجاد دسته‌بندی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const startEdit = (cat: CategoryWithCount) => {
    setEditingId(cat.id);
    setEditName(cat.name);
    setEditParentId(cat.parentId ? String(cat.parentId) : "");
    setEditStatus(cat.status || (cat.isConfirmed ? "confirmed" : "suggested"));
  };

  const handleSaveEdit = async () => {
    if (!editingId || !editName.trim()) {
      return;
    }
    setIsSubmitting(true);
    try {
      await updateCategory({
        id: editingId,
        name: editName.trim(),
        parentId: editParentId ? Number(editParentId) : null,
        status: editStatus,
      });
      setEditingId(null);
      addToast({ title: "دسته‌بندی ویرایش شد", tone: "success" });
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در ویرایش دسته‌بندی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleQuickStatusChange = async (ids: number[], status: CategoryStatus) => {
    if (ids.length === 0) return;
    setIsSubmitting(true);
    try {
      const updated = await updateCategoriesStatusBatch({ categoryIds: ids, status });
      const label =
        status === "confirmed"
          ? "تأییدشده"
          : status === "inactive"
          ? "غیرفعال"
          : "پیشنهادی";
      addToast({
        title: `وضعیت ${formatNumber(updated, numeralStyle)} دسته‌بندی به «${label}» تغییر کرد`,
        tone: "success",
      });
      setSelectedIds([]);
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت دسته‌بندی‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) {
      return;
    }
    setIsSubmitting(true);
    try {
      await deleteCategory(deleteTarget.id);
      addToast({
        title: `دسته‌بندی «${deleteTarget.name}» حذف شد`,
        description:
          "محصولات مرتبط حذف نشده‌اند؛ در صورت وجود دسته دوم، دسته اصلی جدید جایگزین شد و در غیر این صورت به حالت دسته‌بندی‌نشده رفتند.",
        tone: "warning",
      });
      setDeleteTarget(null);
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف دسته‌بندی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleConfirmBulkDelete = async () => {
    if (selectedIds.length === 0) {
      setBulkDeleteOpen(false);
      return;
    }
    setIsSubmitting(true);
    try {
      const res = await deleteCategoriesBatch(selectedIds);
      addToast({
        title: res.message,
        tone: "warning",
      });
      setBulkDeleteOpen(false);
      setSelectedIds([]);
      await loadCategories();
      onChanged();
    } catch (err: unknown) {
      addToast({
        title: "خطا در حذف گروهی دسته‌بندی‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="space-y-5">
      {/* نوار جابه‌جایی بین مدیریت دستی و دسته‌بندی هوشمند */}
      <div className="flex flex-wrap items-center gap-2 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-3 text-xs">
        <button
          type="button"
          onClick={() => setSubTab("manage")}
          className={`px-4 py-2 rounded-xl font-semibold transition-colors ${
            subTab === "manage"
              ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
              : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          }`}
        >
          لیست و مدیریت دسته‌بندی‌ها ({formatNumber(categories.length, numeralStyle)})
        </button>
        <button
          type="button"
          onClick={() => setSubTab("proposals-brands")}
          className={`px-4 py-2 rounded-xl font-semibold transition-colors ${
            subTab === "proposals-brands"
              ? "bg-amber-500/15 text-amber-700 dark:text-amber-300 border border-amber-500/30"
              : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          }`}
        >
          صف پیشنهادها و مدیریت برندها
          {statusCounts.suggested > 0 && (
            <span className="mr-1.5 px-1.5 py-0.5 rounded-full bg-amber-500/20 text-amber-700 dark:text-amber-300 text-[10px]">
              {formatNumber(statusCounts.suggested, numeralStyle)}
            </span>
          )}
        </button>
        <button
          type="button"
          onClick={() => setSubTab("smart-ai")}
          className={`px-4 py-2 rounded-xl font-semibold transition-colors ${
            subTab === "smart-ai"
              ? "bg-sky-500/15 text-sky-700 dark:text-sky-300 border border-sky-500/30"
              : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          }`}
        >
          دسته‌بندی هوشمند با هوش مصنوعی (API + دستی ۵۰۰تایی)
        </button>
        <button
          type="button"
          onClick={() => {
            setSeoTargetCatId(null);
            setSubTab("seo");
          }}
          className={`px-4 py-2 rounded-xl font-semibold transition-colors ${
            subTab === "seo"
              ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border border-emerald-500/30"
              : "text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          }`}
        >
          تحلیل سئو و اولویت‌بندی دسته‌ها
        </button>
      </div>

      {subTab === "smart-ai" ? (
        <SmartCategorizerPanel
          onApplied={() => {
            loadCategories();
            onChanged();
          }}
        />
      ) : subTab === "proposals-brands" ? (
        <BrandsAndProposalsPanel
          categories={categories}
          onChanged={() => {
            loadCategories();
            onChanged();
          }}
        />
      ) : subTab === "seo" ? (
        <CategorySEOPanel
          categories={categories}
          initialCategoryId={seoTargetCatId}
          onCategoriesChanged={() => {
            loadCategories();
            onChanged();
          }}
        />
      ) : (
        <>
          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 className="text-sm font-bold">مدیریت دسته‌بندی محصولات تجهیزات پزشکی</h3>
                <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
                  پشتیبانی از ساختار درختی، وضعیت سه‌حالته (تأییدشده / پیشنهادی / غیرفعال)، حذف گروهی و استخراج مستقل دسته‌های فایل ورودی
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={isSubmitting}
                  onClick={handleExtractFromImportFiles}
                  className="px-3.5 py-2 rounded-xl text-xs font-medium border border-sky-500/40 text-sky-700 dark:text-sky-300 bg-sky-500/10 hover:bg-sky-500/20 disabled:opacity-50"
                >
                  استخراج دسته‌های موجود در فایل‌ها
                </button>
                <button
                  type="button"
                  disabled={isSubmitting}
                  onClick={handleSeedStandard}
                  className="px-3.5 py-2 rounded-xl text-xs font-medium border border-teal-500/40 text-teal-700 dark:text-teal-300 bg-teal-500/10 hover:bg-teal-500/20 disabled:opacity-50"
                >
                  افزودن ۶ دسته‌بندی استاندارد تجهیزات پزشکی
                </button>
              </div>
            </div>

            <form
              onSubmit={handleCreate}
              className="grid grid-cols-1 md:grid-cols-12 gap-3 pt-2 border-t border-slate-200 dark:border-slate-800"
            >
              <div className="md:col-span-6">
                <input
                  type="text"
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder="نام دسته‌بندی جدید (مثلاً: تجهیزات تنفسی و اکسیژن‌تراپی)"
                  className="w-full px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
                />
              </div>
              <div className="md:col-span-4">
                <select
                  value={newParentId}
                  onChange={(e) => setNewParentId(e.target.value)}
                  className="w-full px-3 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950"
                >
                  <option value="">بدون دسته‌بندی والد (سطح اصلی)</option>
                  {categories.map((cat) => (
                    <option key={cat.id} value={cat.id}>
                      والد: {cat.name}
                    </option>
                  ))}
                </select>
              </div>
              <div className="md:col-span-2">
                <button
                  type="submit"
                  disabled={isSubmitting || !newName.trim()}
                  className="w-full py-2 px-3 rounded-xl text-xs font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40"
                >
                  افزودن دسته
                </button>
              </div>
            </form>
          </section>

          <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
            {/* نوار فیلتر وضعیت، جستجو و عملیات گروهی */}
            <div className="p-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3 text-xs">
              <div className="flex flex-wrap items-center gap-1.5">
                {(
                  [
                    ["all", "همه", statusCounts.all],
                    ["confirmed", "تأییدشده", statusCounts.confirmed],
                    ["suggested", "پیشنهادی", statusCounts.suggested],
                    ["inactive", "غیرفعال", statusCounts.inactive],
                  ] as [StatusFilter, string, number][]
                ).map(([key, label, count]) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => setStatusFilter(key)}
                    className={`px-3 py-1.5 rounded-xl font-medium transition-colors ${
                      statusFilter === key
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
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="جستجوی نام دسته‌بندی یا والد..."
                className="w-full sm:w-64 px-3 py-1.5 rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
              />
            </div>

            {selectedIds.length > 0 && (
              <div className="px-4 py-2.5 bg-teal-500/10 border-b border-teal-500/20 flex flex-wrap items-center justify-between gap-2 text-xs">
                <span className="font-semibold text-teal-800 dark:text-teal-200">
                  {formatNumber(selectedIds.length, numeralStyle)} دسته‌بندی انتخاب شده است
                </span>
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    disabled={isSubmitting}
                    onClick={() => handleQuickStatusChange(selectedIds, "confirmed")}
                    className="px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-700 text-white font-medium disabled:opacity-40"
                  >
                    تأیید گروهی
                  </button>
                  <button
                    type="button"
                    disabled={isSubmitting}
                    onClick={() => handleQuickStatusChange(selectedIds, "inactive")}
                    className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium disabled:opacity-40"
                  >
                    غیرفعال‌سازی گروهی
                  </button>
                  <button
                    type="button"
                    disabled={isSubmitting}
                    onClick={() => setBulkDeleteOpen(true)}
                    className="px-3 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-700 text-white font-medium disabled:opacity-40"
                  >
                    حذف گروهی
                  </button>
                  <button
                    type="button"
                    onClick={() => setSelectedIds([])}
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
                        checked={allVisibleSelected}
                        onChange={toggleSelectAllVisible}
                        aria-label="انتخاب همه دسته‌بندی‌های قابل نمایش"
                        className="rounded border-slate-300 dark:border-slate-600"
                      />
                    </th>
                    <th className="px-4 py-3 font-semibold">نام دسته‌بندی</th>
                    <th className="px-4 py-3 font-semibold">دسته والد</th>
                    <th className="px-4 py-3 font-semibold">منبع ایجاد</th>
                    <th className="px-4 py-3 font-semibold">محصولات فعال</th>
                    <th className="px-4 py-3 font-semibold">وضعیت</th>
                    <th className="px-4 py-3 font-semibold">عملیات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                  {filteredCategories.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-6 py-10 text-center text-slate-500">
                        {isLoading
                          ? "در حال بارگذاری..."
                          : categories.length === 0
                          ? "هنوز دسته‌بندی ثبت نشده است. می‌توانید ۶ دسته‌بندی استاندارد را اضافه کنید، دسته‌های موجود در فایل‌ها را استخراج کنید یا دسته دلخواه بسازید."
                          : "هیچ دسته‌بندی‌ای مطابق فیلتر فعلی یافت نشد."}
                      </td>
                    </tr>
                  ) : (
                    filteredCategories.map((cat) => {
                      const isEditing = editingId === cat.id;
                      const stBadge = categoryStatusBadge(cat);
                      const srcBadge = sourceTypeLabel(cat.sourceType);
                      const currentStatus = cat.status || (cat.isConfirmed ? "confirmed" : "suggested");
                      return (
                        <tr
                          key={cat.id}
                          className={`hover:bg-slate-50 dark:hover:bg-slate-800/40 ${
                            selectedIds.includes(cat.id) ? "bg-teal-500/5" : ""
                          }`}
                        >
                          <td className="px-3 py-3 text-center">
                            <input
                              type="checkbox"
                              checked={selectedIds.includes(cat.id)}
                              onChange={() => toggleSelectRow(cat.id)}
                              aria-label={`انتخاب ${cat.name}`}
                              className="rounded border-slate-300 dark:border-slate-600"
                            />
                          </td>
                          <td className="px-4 py-3 font-medium">
                            {isEditing ? (
                              <input
                                type="text"
                                value={editName}
                                onChange={(e) => setEditName(e.target.value)}
                                className="w-full max-w-xs px-2.5 py-1.5 rounded-lg border border-teal-500 bg-white dark:bg-slate-950 text-xs"
                              />
                            ) : (
                              cat.name
                            )}
                          </td>
                          <td className="px-4 py-3 text-slate-600 dark:text-slate-300">
                            {isEditing ? (
                              <select
                                value={editParentId}
                                onChange={(e) => setEditParentId(e.target.value)}
                                className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                              >
                                <option value="">بدون والد</option>
                                {categories
                                  .filter((other) => other.id !== cat.id)
                                  .map((other) => (
                                    <option key={other.id} value={other.id}>
                                      {other.name}
                                    </option>
                                  ))}
                              </select>
                            ) : (
                              cat.parentName || "—"
                            )}
                          </td>
                          <td className="px-4 py-3">
                            <StatusBadge label={srcBadge.label} tone={srcBadge.tone} />
                          </td>
                          <td className="px-4 py-3">
                            <button
                              type="button"
                              onClick={() => setViewingProductsCat(cat)}
                              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-teal-500/15 hover:text-teal-700 dark:hover:text-teal-300 font-semibold transition-colors"
                              title="مشاهده لیست محصولات متصل به این دسته‌بندی"
                            >
                              <span>{formatNumber(cat.productCount, numeralStyle)}</span>
                              <span className="text-[10px] font-normal opacity-80">مشاهده</span>
                            </button>
                          </td>
                          <td className="px-4 py-3">
                            {isEditing ? (
                              <select
                                value={editStatus}
                                onChange={(e) => setEditStatus(e.target.value as CategoryStatus)}
                                className="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-xs"
                              >
                                <option value="confirmed">تأییدشده</option>
                                <option value="suggested">پیشنهادی</option>
                                <option value="inactive">غیرفعال</option>
                              </select>
                            ) : (
                              <StatusBadge label={stBadge.label} tone={stBadge.tone} dot />
                            )}
                          </td>
                          <td className="px-4 py-3 whitespace-nowrap">
                            {isEditing ? (
                              <div className="flex items-center gap-2">
                                <button
                                  type="button"
                                  disabled={isSubmitting}
                                  onClick={handleSaveEdit}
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
                                {currentStatus !== "confirmed" && (
                                  <button
                                    type="button"
                                    disabled={isSubmitting}
                                    onClick={() => handleQuickStatusChange([cat.id], "confirmed")}
                                    className="px-2.5 py-1 rounded-lg bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border border-emerald-500/30 hover:bg-emerald-500/25 text-[11px]"
                                  >
                                    تأیید
                                  </button>
                                )}
                                <button
                                  type="button"
                                  onClick={() => {
                                    setSeoTargetCatId(cat.id);
                                    setSubTab("seo");
                                  }}
                                  className="px-2.5 py-1 rounded-lg border border-sky-500/40 text-sky-700 dark:text-sky-300 hover:bg-sky-500/10 text-[11px]"
                                >
                                  تحلیل سئو
                                </button>
                                <button
                                  type="button"
                                  onClick={() => startEdit(cat)}
                                  className="px-2.5 py-1 rounded-lg border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 text-[11px]"
                                >
                                  ویرایش
                                </button>
                                <button
                                  type="button"
                                  onClick={() => setDeleteTarget(cat)}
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
        </>
      )}

      <CategoryProductsModal
        category={viewingProductsCat}
        onClose={() => setViewingProductsCat(null)}
        onProductsChanged={() => {
          loadCategories();
          onChanged();
        }}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        title="حذف دسته‌بندی"
        description={
          deleteTarget
            ? `آیا از حذف دسته‌بندی «${deleteTarget.name}» مطمئن هستید؟ هیچ محصولی حذف نخواهد شد و ${formatNumber(deleteTarget.productCount, numeralStyle)} محصول مرتبط در صورت نبود دسته دیگر به حالت «دسته‌بندی‌نشده» منتقل می‌شوند.`
            : ""
        }
        confirmLabel="حذف دسته‌بندی"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />

      <ConfirmDialog
        open={bulkDeleteOpen}
        title="حذف گروهی دسته‌بندی‌ها"
        description={`آیا از حذف ${formatNumber(selectedIds.length, numeralStyle)} دسته‌بندی انتخاب‌شده مطمئن هستید؟ هیچ محصولی از بانک حذف نخواهد شد.`}
        confirmLabel="حذف گروهی"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmBulkDelete}
        onCancel={() => setBulkDeleteOpen(false)}
      />
    </div>
  );
}
