import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import type { NavRouteId } from "../types/navigation";
import {
  getProxySettings,
  saveProxySettings,
  type ProxyConfig,
} from "../lib/settingsBridge";
import {
  setActiveCalendarMode,
  type CalendarMode,
  type NumeralStyle,
} from "../utils/format";

export type ThemeMode = "dark" | "light";
export type ToastTone = "success" | "error" | "warning" | "info";

export interface ToastItem {
  id: string;
  title: string;
  description?: string;
  tone: ToastTone;
}

interface UIContextValue {
  theme: ThemeMode;
  setTheme: (mode: ThemeMode) => void;
  toggleTheme: () => void;
  numeralStyle: NumeralStyle;
  setNumeralStyle: (style: NumeralStyle) => void;
  toggleNumeralStyle: () => void;
  calendarMode: CalendarMode;
  setCalendarMode: (mode: CalendarMode) => void;
  toggleCalendarMode: () => void;
  proxyConfig: ProxyConfig | null;
  isTogglingProxy: boolean;
  refreshProxyConfig: () => Promise<void>;
  toggleProxyEnabled: () => Promise<void>;
  syncProxyConfig: (cfg: ProxyConfig) => void;
  sidebarCollapsed: boolean;
  setSidebarCollapsed: (collapsed: boolean) => void;
  toggleSidebar: () => void;
  activeRoute: NavRouteId;
  setActiveRoute: (route: NavRouteId) => void;
  toasts: ToastItem[];
  addToast: (toast: Omit<ToastItem, "id">) => void;
  removeToast: (id: string) => void;
  resetUIPreferences: () => void;
}

const STORAGE_KEYS = {
  theme: "medmarket_theme",
  numerals: "medmarket_numerals",
  calendar: "medmarket_calendar",
  sidebar: "medmarket_sidebar_collapsed",
} as const;

const UIContext = createContext<UIContextValue | null>(null);

export function UIProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<ThemeMode>(() => {
    return localStorage.getItem(STORAGE_KEYS.theme) === "light" ? "light" : "dark";
  });

  const [numeralStyle, setNumeralStyleState] = useState<NumeralStyle>(() => {
    return localStorage.getItem(STORAGE_KEYS.numerals) === "en" ? "en" : "fa";
  });

  const [calendarMode, setCalendarModeState] = useState<CalendarMode>(() => {
    return localStorage.getItem(STORAGE_KEYS.calendar) === "gregorian"
      ? "gregorian"
      : "jalali";
  });

  const [sidebarCollapsed, setSidebarCollapsedState] = useState<boolean>(() => {
    return localStorage.getItem(STORAGE_KEYS.sidebar) === "true";
  });

  const [proxyConfig, setProxyConfig] = useState<ProxyConfig | null>(null);
  const [isTogglingProxy, setIsTogglingProxy] = useState(false);

  const [activeRoute, setActiveRoute] = useState<NavRouteId>("dashboard");
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const refreshProxyConfig = useCallback(async () => {
    try {
      const cfg = await getProxySettings();
      setProxyConfig(cfg);
    } catch {
      // خارج از محیط Wails یا هنگام قطع موقت هسته، مقدار قبلی حفظ می‌شود
    }
  }, []);

  useEffect(() => {
    void refreshProxyConfig();
  }, [refreshProxyConfig]);

  useEffect(() => {
    const root = document.documentElement;
    if (theme === "dark") {
      root.classList.add("dark");
    } else {
      root.classList.remove("dark");
    }
    localStorage.setItem(STORAGE_KEYS.theme, theme);
  }, [theme]);

  useEffect(() => {
    localStorage.setItem(STORAGE_KEYS.numerals, numeralStyle);
  }, [numeralStyle]);

  useEffect(() => {
    setActiveCalendarMode(calendarMode);
    localStorage.setItem(STORAGE_KEYS.calendar, calendarMode);
  }, [calendarMode]);

  useEffect(() => {
    localStorage.setItem(STORAGE_KEYS.sidebar, String(sidebarCollapsed));
  }, [sidebarCollapsed]);

  const setTheme = useCallback((mode: ThemeMode) => setThemeState(mode), []);
  const toggleTheme = useCallback(() => {
    setThemeState((prev) => (prev === "dark" ? "light" : "dark"));
  }, []);

  const setNumeralStyle = useCallback((style: NumeralStyle) => {
    setNumeralStyleState(style);
  }, []);

  const toggleNumeralStyle = useCallback(() => {
    setNumeralStyleState((prev) => (prev === "fa" ? "en" : "fa"));
  }, []);

  const setCalendarMode = useCallback((mode: CalendarMode) => {
    setActiveCalendarMode(mode);
    setCalendarModeState(mode);
  }, []);

  const toggleCalendarMode = useCallback(() => {
    setCalendarModeState((prev) => {
      const next: CalendarMode = prev === "jalali" ? "gregorian" : "jalali";
      setActiveCalendarMode(next);
      return next;
    });
  }, []);

  const setSidebarCollapsed = useCallback((collapsed: boolean) => {
    setSidebarCollapsedState(collapsed);
  }, []);

  const toggleSidebar = useCallback(() => {
    setSidebarCollapsedState((prev) => !prev);
  }, []);

  const syncProxyConfig = useCallback((cfg: ProxyConfig) => {
    setProxyConfig(cfg);
  }, []);

  const removeToast = useCallback((id: string) => {
    setToasts((prev) => prev.filter((item) => item.id !== id));
  }, []);

  const addToast = useCallback(
    (toast: Omit<ToastItem, "id">) => {
      const id = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
      setToasts((prev) => [...prev.slice(-3), { ...toast, id }]);
      window.setTimeout(() => {
        removeToast(id);
      }, 4500);
    },
    [removeToast]
  );

  const toggleProxyEnabled = useCallback(async () => {
    if (isTogglingProxy) return;
    setIsTogglingProxy(true);
    try {
      const current = proxyConfig ?? (await getProxySettings());
      const nextEnabled = !current.enabled;
      if (nextEnabled && (!current.host?.trim() || !current.port || current.port <= 0)) {
        setProxyConfig(current);
        addToast({
          title: "تنظیمات پروکسی کامل نیست",
          description: "ابتدا آدرس سرور (Host) و پورت پروکسی را در تنظیمات وارد کنید.",
          tone: "warning",
        });
        setActiveRoute("settings");
        return;
      }
      const saved = await saveProxySettings({
        ...current,
        enabled: nextEnabled,
      });
      setProxyConfig(saved);
      addToast({
        title: saved.enabled
          ? `پروکسی روشن شد (${saved.protocol.toUpperCase()} — ${saved.host}:${saved.port})`
          : "پروکسی خاموش شد (اتصال مستقیم)",
        tone: saved.enabled ? "success" : "info",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در تغییر وضعیت پروکسی",
        description: err instanceof Error ? err.message : "خطای نامشخص",
        tone: "error",
      });
    } finally {
      setIsTogglingProxy(false);
    }
  }, [isTogglingProxy, proxyConfig, addToast]);

  const resetUIPreferences = useCallback(() => {
    setThemeState("dark");
    setNumeralStyleState("fa");
    setActiveCalendarMode("jalali");
    setCalendarModeState("jalali");
    setSidebarCollapsedState(false);
    localStorage.removeItem(STORAGE_KEYS.theme);
    localStorage.removeItem(STORAGE_KEYS.numerals);
    localStorage.removeItem(STORAGE_KEYS.calendar);
    localStorage.removeItem(STORAGE_KEYS.sidebar);
  }, []);

  return (
    <UIContext.Provider
      value={{
        theme,
        setTheme,
        toggleTheme,
        numeralStyle,
        setNumeralStyle,
        toggleNumeralStyle,
        calendarMode,
        setCalendarMode,
        toggleCalendarMode,
        proxyConfig,
        isTogglingProxy,
        refreshProxyConfig,
        toggleProxyEnabled,
        syncProxyConfig,
        sidebarCollapsed,
        setSidebarCollapsed,
        toggleSidebar,
        activeRoute,
        setActiveRoute,
        toasts,
        addToast,
        removeToast,
        resetUIPreferences,
      }}
    >
      {children}
    </UIContext.Provider>
  );
}

export function useUI(): UIContextValue {
  const ctx = useContext(UIContext);
  if (!ctx) {
    throw new Error("useUI باید درون UIProvider استفاده شود.");
  }
  return ctx;
}