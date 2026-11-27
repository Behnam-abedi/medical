import { useUI } from "../../context/UIContext";
import { NAV_GROUPS, NAV_ITEMS } from "../../types/navigation";
import { Icon } from "../Icons";

interface SidebarProps {
  version: string;
}

export function Sidebar({ version }: SidebarProps) {
  const { activeRoute, setActiveRoute, sidebarCollapsed, toggleSidebar } = useUI();

  return (
    <aside
      className={`shrink-0 h-screen sticky top-0 flex flex-col border-l border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 transition-all duration-200 ${
        sidebarCollapsed ? "w-[72px]" : "w-64"
      }`}
    >
      <div className="h-16 px-3.5 flex items-center justify-between border-b border-slate-200 dark:border-slate-800">
        {!sidebarCollapsed && (
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="h-2.5 w-2.5 rounded-full bg-teal-500 shrink-0" />
              <span className="font-bold text-sm truncate">MedMarket</span>
            </div>
            <div className="text-[11px] text-slate-500 dark:text-slate-400 truncate">
              تحلیل بازار تجهیزات پزشکی
            </div>
          </div>
        )}

        <button
          type="button"
          onClick={toggleSidebar}
          title={sidebarCollapsed ? "باز کردن منو" : "جمع کردن منو"}
          className={`p-2 rounded-lg text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-slate-100 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors ${
            sidebarCollapsed ? "mx-auto" : ""
          }`}
        >
          <Icon name={sidebarCollapsed ? "chevronLeft" : "chevronRight"} className="w-4 h-4" />
        </button>
      </div>

      <nav className="flex-1 overflow-y-auto py-3 px-2.5 space-y-4">
        {NAV_GROUPS.map((group) => {
          const items = NAV_ITEMS.filter((item) => item.group === group.id);
          return (
            <div key={group.id} className="space-y-1">
              {!sidebarCollapsed && (
                <div className="px-2.5 pb-1 text-[11px] font-semibold text-slate-400 dark:text-slate-500">
                  {group.label}
                </div>
              )}

              {items.map((item) => {
                const isActive = activeRoute === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    title={sidebarCollapsed ? item.label : undefined}
                    onClick={() => setActiveRoute(item.id)}
                    className={`w-full flex items-center gap-2.5 px-2.5 py-2 rounded-xl text-xs font-medium transition-colors ${
                      sidebarCollapsed ? "justify-center" : "justify-start"
                    } ${
                      isActive
                        ? "bg-teal-500/15 text-teal-700 dark:text-teal-300 border border-teal-500/30"
                        : "text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800/70 border border-transparent"
                    }`}
                  >
                    <Icon
                      name={item.icon}
                      className={`w-4 h-4 shrink-0 ${
                        isActive
                          ? "text-teal-600 dark:text-teal-400"
                          : "text-slate-500 dark:text-slate-400"
                      }`}
                    />
                    {!sidebarCollapsed && <span className="truncate">{item.label}</span>}
                  </button>
                );
              })}
            </div>
          );
        })}
      </nav>

      <div className="p-3 border-t border-slate-200 dark:border-slate-800 text-[11px] text-slate-500 dark:text-slate-400">
        {sidebarCollapsed ? (
          <div className="text-center font-mono" dir="ltr">
            v0.2
          </div>
        ) : (
          <div className="flex items-center justify-between gap-2">
            <span>نسخه هسته</span>
            <span className="font-mono text-slate-700 dark:text-slate-300" dir="ltr">
              {version}
            </span>
          </div>
        )}
      </div>
    </aside>
  );
}