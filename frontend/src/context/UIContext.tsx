import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import type { NavRouteId } from "../types/navigation";
import type { NumeralStyle } from "../utils/format";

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

  const [sidebarCollapsed, setSidebarCollapsedState] = useState<boolean>(() => {
    return localStorage.getItem(STORAGE_KEYS.sidebar) === "true";
  });

  const [activeRoute, setActiveRoute] = useState<NavRouteId>("dashboard");
  const [toasts, setToasts] = useState<ToastItem[]>([]);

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

  const setSidebarCollapsed = useCallback((collapsed: boolean) => {
    setSidebarCollapsedState(collapsed);
  }, []);

  const toggleSidebar = useCallback(() => {
    setSidebarCollapsedState((prev) => !prev);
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

  const resetUIPreferences = useCallback(() => {
    setThemeState("dark");
    setNumeralStyleState("fa");
    setSidebarCollapsedState(false);
    localStorage.removeItem(STORAGE_KEYS.theme);
    localStorage.removeItem(STORAGE_KEYS.numerals);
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