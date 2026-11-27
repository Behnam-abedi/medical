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