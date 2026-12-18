import { useMemo, useState } from "react";
import { useUI } from "../../context/UIContext";
import { getNavItemById, NAV_ITEMS, type NavRouteId } from "../../types/navigation";
import { Icon } from "../Icons";
import { StatusBadge } from "../ui/StatusBadge";

interface HeaderProps {
  coreConnected: boolean;
  isPinging: boolean;
  onPing: () => void;
}

export function Header({ coreConnected, isPinging, onPing }: HeaderProps) {
  const {
    activeRoute,
    setActiveRoute,
    theme,
    toggleTheme,
    numeralStyle,
    toggleNumeralStyle,
    calendarMode,
    toggleCalendarMode,
    proxyConfig,
    isTogglingProxy,
    toggleProxyEnabled,
  } = useUI();

  const [searchQuery, setSearchQuery] = useState("");
  const currentItem = getNavItemById(activeRoute);

  const matchedRoutes = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) {
      return [];
    }
    return NAV_ITEMS.filter(
      (item) =>
        item.label.toLowerCase().includes(q) ||
        item.shortDescription.toLowerCase().includes(q)
    ).slice(0, 6);
  }, [searchQuery]);

  const handleSelectRoute = (route: NavRouteId) => {
    setActiveRoute(route);
    setSearchQuery("");
  };

  return (
    <header className="h-16 shrink-0 sticky top-0 z-30 px-5 flex items-center justify-between gap-4 border-b border-slate-200 dark:border-slate-800 bg-white/90 dark:bg-slate-900/90 backdrop-blur-md">
      <div className="min-w-0">
        <h1 className="text-base font-bold truncate">{currentItem.label}</h1>
        <p className="text-xs text-slate-500 dark:text-slate-400 truncate hidden sm:block">
          {currentItem.shortDescription}
        </p>
      </div>

      <div className="flex items-center gap-2.5 shrink-0">
        <div className="relative hidden lg:block w-64">
          <span className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 pointer-events-none">
            <Icon name="search" className="w-3.5 h-3.5" />
          </span>
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="جستجوی سریع بخش‌ها..."
            className="w-full pr-8 pl-3 py-1.5 text-xs rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 focus:outline-none focus:ring-2 focus:ring-teal-500"
          />

          {matchedRoutes.length > 0 && (
            <div className="absolute left-0 right-0 mt-1.5 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 shadow-xl py-1.5 z-40">
              {matchedRoutes.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => handleSelectRoute(item.id)}
                  className="w-full px-3 py-2 text-right hover:bg-slate-100 dark:hover:bg-slate-800 flex items-center gap-2.5"
                >
                  <Icon name={item.icon} className="w-4 h-4 text-teal-500 shrink-0" />
                  <div className="min-w-0">
                    <div className="text-xs font-medium truncate">{item.label}</div>
                    <div className="text-[11px] text-slate-500 dark:text-slate-400 truncate">
                      {item.shortDescription}
                    </div>
                  </div>
                </button>
              ))}
            </div>
          )}
        </div>

        <StatusBadge
          label={coreConnected ? "هسته Go متصل" : "عدم اتصال هسته"}
          tone={coreConnected ? "success" : "danger"}
          dot
        />

        {/* وضعیت و کنترل پروکسی در هدر */}
        <div className="inline-flex items-center rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 overflow-hidden">
          <button
            type="button"
            disabled={isTogglingProxy}
            onClick={() => void toggleProxyEnabled()}
            title={
              proxyConfig?.enabled
                ? `پروکسی فعال است (${proxyConfig.protocol.toUpperCase()} — ${proxyConfig.host}:${proxyConfig.port}). برای خاموش کردن سریع کلیک کنید.`
                : "پروکسی خاموش است. برای روشن کردن سریع کلیک کنید."
            }
            className={`inline-flex items-center gap-1.5 px-2.5 py-1.5 text-xs font-medium transition-colors disabled:opacity-50 ${
              proxyConfig?.enabled
                ? "text-emerald-700 dark:text-emerald-300 bg-emerald-500/10 hover:bg-emerald-500/20"
                : "text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800"
            }`}
          >
            <span
              className={`w-2 h-2 rounded-full ${
                proxyConfig?.enabled ? "bg-emerald-500 animate-pulse" : "bg-slate-400"
              }`}
            />
            <span>
              {proxyConfig?.enabled
                ? `پروکسی روشن (${proxyConfig.protocol.toUpperCase()})`
                : "پروکسی خاموش"}
            </span>
          </button>
          <button
            type="button"
            onClick={() => setActiveRoute("settings")}
            title="باز کردن تنظیمات پروکسی"
            aria-label="باز کردن تنظیمات پروکسی"
            className="px-2 py-1.5 border-r border-slate-200 dark:border-slate-700 text-slate-500 hover:text-teal-600 dark:hover:text-teal-300 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors"
          >
            <Icon name="settings" className="w-3.5 h-3.5" />
          </button>
        </div>

        <button
          type="button"
          onClick={onPing}
          disabled={isPinging}
          title="بررسی زنده ارتباط با هسته Go"
          className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50 transition-colors"
        >
          <Icon name="activity" className={`w-3.5 h-3.5 text-teal-500 ${isPinging ? "animate-pulse" : ""}`} />
          <span className="hidden md:inline">بررسی هسته</span>
        </button>

        {/* سوییچ تقویم شمسی / میلادی در کل برنامه */}
        <button
          type="button"
          onClick={toggleCalendarMode}
          title="تغییر تقویم تاریخ‌ها و گزارش‌ها (شمسی / میلادی)"
          className={`px-2.5 py-1.5 rounded-lg text-xs font-medium border transition-colors ${
            calendarMode === "jalali"
              ? "border-teal-500/40 bg-teal-500/10 text-teal-700 dark:text-teal-300 hover:bg-teal-500/20"
              : "border-sky-500/40 bg-sky-500/10 text-sky-700 dark:text-sky-300 hover:bg-sky-500/20"
          }`}
        >
          {calendarMode === "jalali" ? "شمسی" : "میلادی"}
        </button>

        <button
          type="button"
          onClick={toggleNumeralStyle}
          title="تغییر قالب نمایش اعداد (فارسی / انگلیسی)"
          className="px-2.5 py-1.5 rounded-lg text-xs font-medium border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors"
        >
          {numeralStyle === "fa" ? "۱۲۳" : "123"}
        </button>

        <button
          type="button"
          onClick={toggleTheme}
          title={theme === "dark" ? "تغییر به حالت روشن" : "تغییر به حالت تیره"}
          className="p-2 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors"
        >
          <Icon name={theme === "dark" ? "sun" : "moon"} className="w-4 h-4 text-amber-500" />
        </button>
      </div>
    </header>
  );
}