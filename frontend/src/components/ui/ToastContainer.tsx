import { useUI, type ToastTone } from "../../context/UIContext";
import { Icon } from "../Icons";

const TOAST_STYLES: Record<ToastTone, string> = {
  success:
    "border-emerald-500/40 bg-white dark:bg-slate-900 text-emerald-700 dark:text-emerald-300",
  error:
    "border-rose-500/40 bg-white dark:bg-slate-900 text-rose-700 dark:text-rose-300",
  warning:
    "border-amber-500/40 bg-white dark:bg-slate-900 text-amber-700 dark:text-amber-300",
  info:
    "border-sky-500/40 bg-white dark:bg-slate-900 text-sky-700 dark:text-sky-300",
};

export function ToastContainer() {
  const { toasts, removeToast } = useUI();

  if (toasts.length === 0) {
    return null;
  }

  return (
    <div className="fixed bottom-4 left-4 z-50 flex flex-col gap-2.5 w-80 max-w-[calc(100vw-2rem)]">
      {toasts.map((toast) => (
        <div
          key={toast.id}
          className={`rounded-xl border shadow-lg p-3.5 flex items-start justify-between gap-3 ${TOAST_STYLES[toast.tone]}`}
        >
          <div className="flex items-start gap-2.5 min-w-0">
            <Icon
              name={
                toast.tone === "success"
                  ? "check"
                  : toast.tone === "info"
                  ? "info"
                  : "alert"
              }
              className="w-4 h-4 mt-0.5 shrink-0"
            />
            <div className="min-w-0">
              <div className="text-xs font-bold leading-5">{toast.title}</div>
              {toast.description && (
                <div className="text-xs text-slate-600 dark:text-slate-400 mt-0.5 break-words">
                  {toast.description}
                </div>
              )}
            </div>
          </div>
          <button
            type="button"
            onClick={() => removeToast(toast.id)}
            className="p-0.5 rounded text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 shrink-0"
            aria-label="بستن اعلان"
          >
            <Icon name="close" className="w-3.5 h-3.5" />
          </button>
        </div>
      ))}
    </div>
  );
}