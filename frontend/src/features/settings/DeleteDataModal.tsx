import { useEffect, useState } from "react";
import {
  deleteAllData,
  type DeleteDataResult,
  type DeleteDataScope,
} from "../../lib/bridge";
import { useUI } from "../../context/UIContext";
import { Icon } from "../../components/Icons";

interface DeleteDataModalProps {
  open: boolean;
  onClose: () => void;
  onDeleted: (result: DeleteDataResult) => void;
}

interface DeleteScopeOption {
  id: DeleteDataScope;
  title: string;
  confirmPhrase: string;
  deletes: string;
  preserves: string;
}

const DELETE_OPTIONS: DeleteScopeOption[] = [
  {
    id: "external_data",
    title: "۱. حذف اطلاعات جمع‌آوری‌شده از منابع خارجی",
    confirmPhrase: "DELETE EXTERNAL DATA",
    deletes:
      "متریک‌های گوگل، روندهای ۲۴ ماهه، تحلیل برندها، تاریخچه امتیازها، تحلیل‌های هوش مصنوعی، صف پردازش و خطاهای پردازش.",
    preserves:
      "تمام محصولات واردشده، منابع و قیمت‌ها، دسته‌بندی‌ها، کلمات کلیدی پایه، تنظیمات و اطلاعات اتصال شما کاملاً حفظ می‌شوند.",
  },
  {
    id: "products_and_analytics",
    title: "۲. حذف محصولات و داده‌های تحلیلی",
    confirmPhrase: "DELETE PRODUCTS",
    deletes:
      "تمام محصولات، منابع، دسته‌بندی‌ها، تاریخچه ادغام‌ها، کلمات کلیدی، داده‌های گوگل، امتیازها، تحلیل‌های AI و صف پردازش.",
    preserves:
      "تنظیمات ضروری نرم‌افزار، وزن‌های امتیازدهی و کلیدهای امنیتی API در سیستم‌عامل حفظ می‌شوند.",
  },
  {
    id: "factory_reset",
    title: "۳. بازگردانی کامل نرم‌افزار به حالت اولیه",
    confirmPhrase: "FACTORY RESET",
    deletes:
      "تمام محصولات، تاریخچه‌ها، لاگ‌های قبلی، تنظیمات ذخیره‌شده در دیتابیس و بازگردانی وزن‌ها به نسخه پایه v1.0.0.",
    preserves:
      "کلیدهای امنیتی ذخیره‌شده در Credential Manager سیستم‌عامل بدون اجازه مجزا پاک نمی‌شوند.",
  },
];

export function DeleteDataModal({
  open,
  onClose,
  onDeleted,
}: DeleteDataModalProps) {
  const { addToast } = useUI();

  const [scope, setScope] = useState<DeleteDataScope>("external_data");
  const [createBackup, setCreateBackup] = useState(true);
  const [confirmPhrase, setConfirmPhrase] = useState("");
  const [acknowledged, setAcknowledged] = useState(false);
  const [isDeleting, setIsDeleting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [result, setResult] = useState<DeleteDataResult | null>(null);

  useEffect(() => {
    if (!open) {
      setScope("external_data");
      setCreateBackup(true);
      setConfirmPhrase("");
      setAcknowledged(false);
      setErrorMsg(null);
      setResult(null);
    }
  }, [open]);

  if (!open) {
    return null;
  }

  const activeOption =
    DELETE_OPTIONS.find((opt) => opt.id === scope) ?? DELETE_OPTIONS[0];
  const phraseMatches = confirmPhrase.trim() === activeOption.confirmPhrase;
  const canExecute = phraseMatches && acknowledged && !isDeleting;

  const handleExecute = async () => {
    if (!canExecute) {
      return;
    }
    setIsDeleting(true);
    setErrorMsg(null);
    try {
      const res = await deleteAllData({
        scope,
        confirmPhrase: confirmPhrase.trim(),
        createBackupBeforeDelete: createBackup,
      });
      setResult(res);
      onDeleted(res);
      addToast({
        title: "عملیات حذف با تأیید شما اجرا و ثبت شد",
        description: res.safetyBackupPath
          ? "بکاپ ایمنی پیش از حذف در پوشه بکاپ‌ها ذخیره شد."
          : res.message,
        tone: "warning",
      });
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : "خطا در اجرای عملیات حذف");
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-4"
      role="dialog"
      aria-modal="true"
    >
      <div className="w-full max-w-2xl max-h-[90vh] flex flex-col rounded-2xl border border-rose-500/40 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
        <div className="px-5 py-4 border-b border-rose-500/30 bg-rose-500/10 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2.5 text-rose-700 dark:text-rose-300">
            <Icon name="alert" className="w-5 h-5 shrink-0" />
            <div>
              <h2 className="text-base font-bold">DELETE ALL DATA — عملیات حساس حذف اطلاعات</h2>
              <p className="text-xs opacity-90 mt-0.5">
                تا پیش از تأیید نهایی و ورود عبارت امنیتی، هیچ داده‌ای حذف نخواهد شد.
              </p>
            </div>
          </div>
          <button
            type="button"
            disabled={isDeleting}
            onClick={onClose}
            className="p-1.5 rounded-lg text-rose-500 hover:bg-rose-500/15"
          >
            <Icon name="close" className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-5 text-xs">
          {errorMsg && (
            <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3.5 text-rose-700 dark:text-rose-300">
              {errorMsg}
            </div>
          )}

          {result ? (
            <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 space-y-3">
              <div className="font-bold text-amber-800 dark:text-amber-300">
                {result.message}
              </div>
              {result.safetyBackupPath && (
                <div className="space-y-1">
                  <div className="text-slate-600 dark:text-slate-300">
                    مسیر بکاپ ایمنی تهیه‌شده پیش از حذف:
                  </div>
                  <code
                    dir="ltr"
                    className="block p-2 rounded-lg bg-white/80 dark:bg-slate-950 text-[11px] break-all"
                  >
                    {result.safetyBackupPath}
                  </code>
                </div>
              )}
              <div className="text-[11px] text-slate-600 dark:text-slate-400">
                این عملیات به‌صورت خودکار در سیستم لاگ ثبت شد.
              </div>
            </div>
          ) : (
            <>
              <div className="space-y-2.5">
                <div className="font-bold text-slate-700 dark:text-slate-200">
                  لطفاً سطح دقیق حذف را انتخاب کنید:
                </div>

                {DELETE_OPTIONS.map((opt) => {
                  const selected = scope === opt.id;
                  return (
                    <label
                      key={opt.id}
                      className={`block p-4 rounded-xl border cursor-pointer transition-colors space-y-1.5 ${
                        selected
                          ? "border-rose-500 bg-rose-500/5"
                          : "border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800/40"
                      }`}
                    >
                      <div className="flex items-center gap-2.5">
                        <input
                          type="radio"
                          name="delete_scope"
                          checked={selected}
                          onChange={() => {
                            setScope(opt.id);
                            setConfirmPhrase("");
                          }}
                          className="text-rose-600 focus:ring-rose-500"
                        />
                        <span className="font-bold text-sm">{opt.title}</span>
                      </div>
                      <p className="text-rose-700 dark:text-rose-300 pr-6 leading-5">
                        <strong>حذف می‌شود:</strong> {opt.deletes}
                      </p>
                      <p className="text-emerald-700 dark:text-emerald-400 pr-6 leading-5">
                        <strong>حفظ می‌شود:</strong> {opt.preserves}
                      </p>
                    </label>
                  );
                })}
              </div>

              <div className="rounded-xl border border-teal-500/30 bg-teal-500/5 p-3.5">
                <label className="flex items-start gap-2.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={createBackup}
                    onChange={(e) => setCreateBackup(e.target.checked)}
                    className="mt-0.5 rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                  />
                  <div>
                    <div className="font-bold text-teal-700 dark:text-teal-300">
                      تهیه بکاپ کامل خودکار (ZIP) پیش از حذف — توصیه اکید
                    </div>
                    <div className="text-slate-600 dark:text-slate-400 mt-0.5">
                      در صورت بروز خطا در تهیه بکاپ، عملیات حذف به‌طور خودکار لغو می‌شود تا هیچ داده‌ای از دست نرود.
                    </div>
                  </div>
                </label>
              </div>

              <div className="space-y-3 pt-2 border-t border-slate-200 dark:border-slate-800">
                <div className="space-y-1.5">
                  <label className="block text-slate-600 dark:text-slate-300">
                    برای فعال شدن دکمه حذف، عبارت{" "}
                    <code className="px-1.5 py-0.5 rounded bg-rose-500/15 text-rose-600 dark:text-rose-400 font-mono">
                      {activeOption.confirmPhrase}
                    </code>{" "}
                    را دقیقاً وارد کنید:
                  </label>
                  <input
                    type="text"
                    value={confirmPhrase}
                    onChange={(e) => setConfirmPhrase(e.target.value)}
                    dir="ltr"
                    placeholder={activeOption.confirmPhrase}
                    className="w-full px-3 py-2 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 font-mono text-xs focus:outline-none focus:ring-2 focus:ring-rose-500"
                  />
                </div>

                <label className="flex items-center gap-2 cursor-pointer text-slate-700 dark:text-slate-300">
                  <input
                    type="checkbox"
                    checked={acknowledged}
                    onChange={(e) => setAcknowledged(e.target.checked)}
                    className="rounded border-slate-300 text-rose-600 focus:ring-rose-500"
                  />
                  <span>
                    آگاه هستم که اطلاعات انتخاب‌شده پاک می‌شوند و عملیات حذف در سیستم لاگ ثبت خواهد شد.
                  </span>
                </label>
              </div>
            </>
          )}
        </div>

        <div className="px-5 py-3.5 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 flex items-center justify-end gap-2.5">
          <button
            type="button"
            disabled={isDeleting}
            onClick={onClose}
            className="px-4 py-2 rounded-xl text-xs font-medium border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
          >
            {result ? "بستن" : "انصراف"}
          </button>
          {!result && (
            <button
              type="button"
              disabled={!canExecute}
              onClick={handleExecute}
              className="px-5 py-2 rounded-xl text-xs font-bold bg-rose-600 hover:bg-rose-700 text-white disabled:opacity-40 disabled:cursor-not-allowed"
            >
              {isDeleting ? "در حال اجرای ایمن عملیات..." : "تأیید نهایی و اجرای حذف"}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}