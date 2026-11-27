import { useCallback, useEffect, useState } from "react";
import {
  createCategory,
  deleteCategory,
  listCategories,
  seedStandardMedicalCategories,
  updateCategory,
  type CategoryWithCount,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatNumber } from "../../utils/format";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface CategoriesPanelProps {
  onChanged: () => void;
}

export function CategoriesPanel({ onChanged }: CategoriesPanelProps) {
  const { numeralStyle, addToast } = useUI();

  const [categories, setCategories] = useState<CategoryWithCount[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  const [newName, setNewName] = useState("");
  const [newParentId, setNewParentId] = useState<string>("");
  const [isSubmitting, setIsSubmitting] = useState(false);

  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [editParentId, setEditParentId] = useState<string>("");

  const [deleteTarget, setDeleteTarget] = useState<CategoryWithCount | null>(null);

  const loadCategories = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listCategories();
      setCategories(list);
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

  const handleConfirmDelete = async () => {
    if (!deleteTarget) {
      return;
    }
    setIsSubmitting(true);
    try {
      await deleteCategory(deleteTarget.id);
      addToast({
        title: `دسته‌بندی «${deleteTarget.name}» حذف شد`,
        description: "محصولات این دسته حذف نشده‌اند و در وضعیت دسته‌بندی‌نشده باقی ماندند.",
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

  return (
    <div className="space-y-5">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold">مدیریت دسته‌بندی محصولات تجهیزات پزشکی</h3>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              ایجاد، ویرایش ساختار درختی و افزودن دسته‌های پایه بدون هیچ تغییر خودکار بدون تأیید شما
            </p>
          </div>
          <button
            type="button"
            disabled={isSubmitting}
            onClick={handleSeedStandard}
            className="px-3.5 py-2 rounded-xl text-xs font-medium border border-teal-500/40 text-teal-700 dark:text-teal-300 bg-teal-500/10 hover:bg-teal-500/20 disabled:opacity-50"
          >
            افزودن ۶ دسته‌بندی استاندارد تجهیزات پزشکی
          </button>
        </div>

        <form onSubmit={handleCreate} className="grid grid-cols-1 md:grid-cols-12 gap-3 pt-2 border-t border-slate-200 dark:border-slate-800">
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
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-4 py-3 font-semibold">نام دسته‌بندی</th>
                <th className="px-4 py-3 font-semibold">دسته والد</th>
                <th className="px-4 py-3 font-semibold">تعداد محصولات فعال</th>
                <th className="px-4 py-3 font-semibold">وضعیت</th>
                <th className="px-4 py-3 font-semibold">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {categories.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-6 py-10 text-center text-slate-500">
                    {isLoading
                      ? "در حال بارگذاری..."
                      : "هنوز دسته‌بندی ثبت نشده است. می‌توانید ۶ دسته‌بندی استاندارد را اضافه کنید یا دسته دلخواه بسازید."}
                  </td>
                </tr>
              ) : (
                categories.map((cat) => {
                  const isEditing = editingId === cat.id;
                  return (
                    <tr key={cat.id} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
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
                      <td className="px-4 py-3 font-semibold">
                        {formatNumber(cat.productCount, numeralStyle)}
                      </td>
                      <td className="px-4 py-3">
                        <StatusBadge
                          label={cat.isConfirmed ? "تأییدشده" : "پیشنهاد AI"}
                          tone={cat.isConfirmed ? "success" : "warning"}
                        />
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
                          <div className="flex items-center gap-2">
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

      <ConfirmDialog
        open={deleteTarget !== null}
        title="حذف دسته‌بندی"
        description={
          deleteTarget
            ? `آیا از حذف دسته‌بندی «${deleteTarget.name}» مطمئن هستید؟ هیچ محصولی حذف نخواهد شد و ${formatNumber(deleteTarget.productCount, numeralStyle)} محصول مرتبط به حالت «دسته‌بندی‌نشده» منتقل می‌شوند.`
            : ""
        }
        confirmLabel="حذف دسته‌بندی"
        cancelLabel="انصراف"
        tone="danger"
        onConfirm={handleConfirmDelete}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  );
}