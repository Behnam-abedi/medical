import { useCallback, useEffect, useState } from "react";
import {
  backupDatabase,
  exportFullBackup,
  exportSettings,
  importFullBackup,
  importSettings,
  listLocalBackups,
  restoreDatabase,
  selectBackupOpenPath,
  selectBackupSavePath,
  type BackupFileInfo,
  type BackupOperationResult,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { formatDateTime, formatNumber } from "../../utils/format";
import { Icon } from "../../components/Icons";
import { StatusBadge, type BadgeTone } from "../../components/ui/StatusBadge";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";

interface BackupPageProps {
  onDatabaseChanged: () => void;
}

interface PendingRestoreAction {
  kind: "full" | "database" | "settings";
  filePath: string;
  title: string;
  description: string;
}

function formatFileSize(bytes: number, style: "fa" | "en"): string {
  if (bytes < 1024) {
    return `${formatNumber(bytes, style)} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${formatNumber(Number((bytes / 1024).toFixed(1)), style)} KB`;
  }
  return `${formatNumber(Number((bytes / (1024 * 1024)).toFixed(2)), style)} MB`;
}

function renderBackupKindBadge(kind: BackupFileInfo["backupKind"]): { label: string; tone: BadgeTone } {
  switch (kind) {
    case "full_zip":
      return { label: "بکاپ کامل (ZIP)", tone: "success" };
    case "database":
      return { label: "دیتابیس (SQLite)", tone: "info" };
    default:
      return { label: "تنظیمات (JSON)", tone: "warning" };
  }
}

export function BackupPage({ onDatabaseChanged }: BackupPageProps) {
  const { numeralStyle, setActiveRoute, addToast } = useUI();

  const [backups, setBackups] = useState<BackupFileInfo[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [isBusy, setIsBusy] = useState(false);
  const [lastResult, setLastResult] = useState<BackupOperationResult | null>(null);
  const [pendingRestore, setPendingRestore] = useState<PendingRestoreAction | null>(null);

  const loadBackups = useCallback(async () => {
    setIsLoading(true);
    try {
      const list = await listLocalBackups();
      setBackups(list);
    } catch (err: unknown) {
      addToast({
        title: "خطا در خواندن فهرست بکاپ‌ها",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [addToast]);

  useEffect(() => {
    loadBackups();
  }, [loadBackups]);

  const handleExportAction = async (kind: "full" | "database" | "settings") => {
    try {
      const targetPath = await selectBackupSavePath(kind);
      if (!targetPath) {
        return;
      }

      setIsBusy(true);
      let res: BackupOperationResult;
      if (kind === "full") {
        res = await exportFullBackup(targetPath);
      } else if (kind === "database") {
        res = await backupDatabase(targetPath);
      } else {
        res = await exportSettings(targetPath);
      }

      setLastResult(res);
      addToast({
        title: res.message,
        description: `حجم: ${formatFileSize(res.sizeBytes, numeralStyle)}`,
        tone: "success",
      });
      await loadBackups();
    } catch (err: unknown) {
      addToast({
        title: "خطا در تهیه بکاپ",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  const handlePickRestoreFile = async (kind: "full" | "database" | "settings") => {
    try {
      const chosenPath = await selectBackupOpenPath(kind);
      if (!chosenPath) {
        return;
      }
      queueRestoreConfirmation(kind, chosenPath);
    } catch (err: unknown) {
      addToast({
        title: "خطا در انتخاب فایل بازیابی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    }
  };

  const queueRestoreConfirmation = (
    kind: "full" | "database" | "settings",
    filePath: string
  ) => {
    if (kind === "full") {
      setPendingRestore({
        kind,
        filePath,
        title: "بازیابی بکاپ کامل سامانه (Import Full Backup)",
        description:
          "فایل ZIP انتخاب‌شده از نظر سلامت و هش SHA-256 بررسی می‌شود، ابتدا یک بکاپ ایمنی خودکار از وضعیت فعلی گرفته می‌شود و سپس تمام داده‌ها با فایل بکاپ جایگزین می‌شوند. ادامه می‌دهید؟",
      });
    } else if (kind === "database") {
      setPendingRestore({
        kind,
        filePath,
        title: "بازیابی دیتابیس (Restore Database)",
        description:
          "ابتدا سلامت فایل SQLite بررسی و از دیتابیس فعلی بکاپ ایمنی خودکار گرفته می‌شود؛ سپس دیتابیس فعال جایگزین خواهد شد. ادامه می‌دهید؟",
      });
    } else {
      setPendingRestore({
        kind,
        filePath,
        title: "ورود تنظیمات از فایل JSON (Import Settings)",
        description:
          "تنظیمات غیرحساس و نسخه‌های امتیازدهی موجود در فایل JSON روی تنظیمات فعلی اعمال می‌شوند. داده‌های محصولات تغییر نمی‌کنند. ادامه می‌دهید؟",
      });
    }
  };

  const handleConfirmRestore = async () => {
    if (!pendingRestore) {
      return;
    }
    const action = pendingRestore;
    setPendingRestore(null);
    setIsBusy(true);

    try {
      let res: BackupOperationResult;
      if (action.kind === "full") {
        res = await importFullBackup(action.filePath);
      } else if (action.kind === "database") {
        res = await restoreDatabase(action.filePath);
      } else {
        res = await importSettings(action.filePath);
      }

      setLastResult(res);
      addToast({
        title: res.message,
        description: res.safetyBackup ? "بکاپ ایمنی از وضعیت قبلی نیز ذخیره شد." : undefined,
        tone: "success",
      });
      await loadBackups();
      onDatabaseChanged();
    } catch (err: unknown) {
      addToast({
        title: "بازیابی ناموفق بود (دیتابیس فعلی حفظ شد)",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsBusy(false);
    }
  };

  return (
    <div className="space-y-6 max-w-6xl mx-auto">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex items-center gap-2.5">
            <h2 className="text-base font-bold">مرکز بکاپ و بازیابی اطلاعات</h2>
            <StatusBadge label="Snapshot یکپارچه WAL + SHA-256" tone="success" dot />
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            پشتیبان‌گیری شامل تمام محصولات، تاریخچه داده‌ها، کلمات کلیدی، برندها، تحلیل‌ها، تنظیمات و وضعیت ادامه پردازش‌ها
          </p>
        </div>

        <button
          type="button"
          onClick={() => setActiveRoute("settings")}
          className="px-3.5 py-2 rounded-xl text-xs font-medium border border-rose-500/40 text-rose-600 dark:text-rose-400 hover:bg-rose-500/10"
        >
          مدیریت حذف اطلاعات (DELETE ALL DATA) در تنظیمات
        </button>
      </section>

      {lastResult && (
        <section className="rounded-2xl border border-emerald-500/40 bg-emerald-500/10 p-4 space-y-2 text-xs text-emerald-800 dark:text-emerald-300">
          <div className="font-bold">{lastResult.message}</div>
          <div className="space-y-1">
            <code dir="ltr" className="block p-2 rounded-lg bg-white/70 dark:bg-slate-950/70 break-all">
              {lastResult.filePath}
            </code>
            {lastResult.safetyBackup && (
              <div className="text-[11px]">
                بکاپ ایمنی قبلی:{" "}
                <code dir="ltr" className="font-mono">
                  {lastResult.safetyBackup}
                </code>
              </div>
            )}
          </div>
        </section>
      )}

      <section className="grid grid-cols-1 md:grid-cols-3 gap-4 text-xs">
        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-col justify-between gap-4">
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-bold">بکاپ کامل سامانه (ZIP)</h3>
              <StatusBadge label="پیشنهادی" tone="success" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              شامل دیتابیس یکپارچه، تنظیمات غیرحساس و فایل Manifest دارای کد صحت SHA-256 برای انتقال بین سیستم‌ها.
            </p>
          </div>
          <div className="grid grid-cols-1 gap-2">
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handleExportAction("full")}
              className="py-2.5 px-3 rounded-xl font-medium bg-teal-600 hover:bg-teal-700 text-white disabled:opacity-40"
            >
              Export Full Backup
            </button>
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handlePickRestoreFile("full")}
              className="py-2.5 px-3 rounded-xl font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
            >
              Import Full Backup
            </button>
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-col justify-between gap-4">
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-bold">دیتابیس SQLite (.db)</h3>
              <StatusBadge label="VACUUM INTO" tone="info" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              تهیه فایل مستقیم SQLite قابل باز کردن در DB Browser و بازیابی آن پس از بررسی کامل `integrity_check`.
            </p>
          </div>
          <div className="grid grid-cols-1 gap-2">
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handleExportAction("database")}
              className="py-2.5 px-3 rounded-xl font-medium bg-slate-800 hover:bg-slate-700 dark:bg-slate-700 dark:hover:bg-slate-600 text-white disabled:opacity-40"
            >
              Backup Database
            </button>
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handlePickRestoreFile("database")}
              className="py-2.5 px-3 rounded-xl font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
            >
              Restore Database
            </button>
          </div>
        </div>

        <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 flex flex-col justify-between gap-4">
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-bold">تنظیمات و وزن‌ها (JSON)</h3>
              <StatusBadge label="بدون API Key" tone="warning" />
            </div>
            <p className="text-slate-500 dark:text-slate-400 leading-5">
              خروجی و ورود مستقل تنظیمات عمومی و نسخه‌های الگوریتم امتیازدهی بدون ذخیره هیچ کلید محرمانه‌ای.
            </p>
          </div>
          <div className="grid grid-cols-1 gap-2">
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handleExportAction("settings")}
              className="py-2.5 px-3 rounded-xl font-medium bg-slate-800 hover:bg-slate-700 dark:bg-slate-700 dark:hover:bg-slate-600 text-white disabled:opacity-40"
            >
              Export Settings
            </button>
            <button
              type="button"
              disabled={isBusy}
              onClick={() => handlePickRestoreFile("settings")}
              className="py-2.5 px-3 rounded-xl font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
            >
              Import Settings
            </button>
          </div>
        </div>
      </section>

      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-bold">بکاپ‌های محلی ذخیره‌شده در پوشه BackupsDir</h3>
            <p className="text-xs text-slate-500 mt-0.5">
              شامل بکاپ‌های دستی و بکاپ‌های ایمنی خودکار پیش از بازیابی یا حذف
            </p>
          </div>
          <button
            type="button"
            disabled={isLoading}
            onClick={loadBackups}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs border border-slate-200 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
            بروزرسانی
          </button>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-xs text-right border-collapse">
            <thead className="bg-slate-50 dark:bg-slate-950/70 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="px-4 py-3 font-semibold">نام فایل</th>
                <th className="px-4 py-3 font-semibold">نوع بکاپ</th>
                <th className="px-4 py-3 font-semibold">حجم</th>
                <th className="px-4 py-3 font-semibold">تاریخ ثبت</th>
                <th className="px-4 py-3 font-semibold">عملیات</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {backups.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-6 py-10 text-center text-slate-500">
                    هنوز بکاپی در پوشه محلی ثبت نشده است. توصیه می‌شود همین الان یک «Export Full Backup» از ۱۰٬۹۰۶ محصول خود تهیه کنید.
                  </td>
                </tr>
              ) : (
                backups.map((b) => {
                  const badge = renderBackupKindBadge(b.backupKind);
                  const restoreKind =
                    b.backupKind === "full_zip"
                      ? "full"
                      : b.backupKind === "database"
                      ? "database"
                      : "settings";
                  return (
                    <tr key={b.filePath} className="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td className="px-4 py-3 font-mono text-[11px]" dir="ltr">
                        {b.fileName}
                      </td>
                      <td className="px-4 py-3">
                        <StatusBadge label={badge.label} tone={badge.tone} />
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        {formatFileSize(b.sizeBytes, numeralStyle)}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        {formatDateTime(b.modifiedAt, numeralStyle)}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => queueRestoreConfirmation(restoreKind, b.filePath)}
                          className="px-3 py-1 rounded-lg border border-teal-500/40 text-teal-700 dark:text-teal-300 hover:bg-teal-500/10 text-[11px] font-medium"
                        >
                          بازیابی از این فایل
                        </button>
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
        open={pendingRestore !== null}
        title={pendingRestore?.title ?? ""}
        description={pendingRestore?.description ?? ""}
        confirmLabel="تأیید و شروع بازیابی"
        cancelLabel="انصراف"
        tone="warning"
        onConfirm={handleConfirmRestore}
        onCancel={() => setPendingRestore(null)}
      />
    </div>
  );
}