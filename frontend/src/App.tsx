import { useCallback, useEffect, useState } from "react";
import {
  fetchDatabaseStatus,
  fetchSystemInfo,
  pingBackend,
  type DatabaseStatus,
  type PingResponse,
  type SystemInfo,
} from "./lib/bridge";
import { UIProvider, useUI } from "./context/UIContext";
import { AppShell } from "./components/layout/AppShell";
import { getNavItemById } from "./types/navigation";
import { DashboardPage } from "./features/dashboard/DashboardPage";
import { MonthlyReportsPage } from "./features/reports/MonthlyReportsPage";
import { SettingsPage } from "./features/settings/SettingsPage";
import { ProductsPage } from "./features/products/ProductsPage";
import { BackupPage } from "./features/backup/BackupPage";
import { LogsPage } from "./features/logs/LogsPage";
import { ErrorCenterPage } from "./features/errors/ErrorCenterPage";
import { JobsPage } from "./features/jobs/JobsPage";
import { KeywordsPage } from "./features/keywords/KeywordsPage";
import { BrandsPage } from "./features/brands/BrandsPage";
import { TrendsPage } from "./features/trends/TrendsPage";
import { TopProductsPage } from "./features/intelligence/TopProductsPage";
import { OpportunitiesPage } from "./features/intelligence/OpportunitiesPage";
import { CompareProductsPage } from "./features/intelligence/CompareProductsPage";
import { AIIntelligencePage } from "./features/intelligence/AIIntelligencePage";
import { StockingListPage } from "./features/stocking/StockingListPage";
import { ModulePlaceholderPage } from "./features/common/ModulePlaceholderPage";

function AppContent() {
  const { activeRoute, addToast } = useUI();

  const [systemInfo, setSystemInfo] = useState<SystemInfo | null>(null);
  const [dbStatus, setDbStatus] = useState<DatabaseStatus | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [lastPing, setLastPing] = useState<PingResponse | null>(null);
  const [isPinging, setIsPinging] = useState(false);
  const [refreshTick, setRefreshTick] = useState(0);

  const loadCoreStatus = useCallback(async () => {
    const [info, db] = await Promise.all([
      fetchSystemInfo(),
      fetchDatabaseStatus(),
    ]);
    setSystemInfo(info);
    setDbStatus(db);
    setLoadError(null);
  }, []);

  const refreshDatabaseStatus = useCallback(() => {
    setRefreshTick((t) => t + 1);
    fetchDatabaseStatus()
      .then((db) => setDbStatus(db))
      .catch(() => {});
  }, []);

  useEffect(() => {
    let isMounted = true;
    loadCoreStatus().catch((err: unknown) => {
      if (isMounted) {
        setLoadError(
          err instanceof Error
            ? err.message
            : "خطای نامشخص در ارتباط با بک‌اند و دیتابیس"
        );
      }
    });

    return () => {
      isMounted = false;
    };
  }, [loadCoreStatus]);

  const handlePing = useCallback(async () => {
    setIsPinging(true);
    try {
      const [response, db] = await Promise.all([
        pingBackend(),
        fetchDatabaseStatus(),
      ]);
      setLastPing(response);
      setDbStatus(db);
      setRefreshTick((t) => t + 1);
      addToast({
        title: response.message,
        description: `دیتابیس SQLite (${db.journalMode.toUpperCase()}) — نسخه مایگریشن: ${db.schemaVersion}`,
        tone: "success",
      });
    } catch (err: unknown) {
      addToast({
        title: "خطا در بررسی هسته یا دیتابیس",
        description: err instanceof Error ? err.message : "پاسخی دریافت نشد.",
        tone: "error",
      });
    } finally {
      setIsPinging(false);
    }
  }, [addToast]);

  const renderCurrentPage = () => {
    const route: string = activeRoute;

    if (route === "dashboard") {
      return (
        <DashboardPage
          systemInfo={systemInfo}
          dbStatus={dbStatus}
          loadError={loadError}
          lastPing={lastPing}
          isPinging={isPinging}
          refreshTick={refreshTick}
          onPing={handlePing}
        />
      );
    }

    if (route === "monthly-reports") {
      return <MonthlyReportsPage />;
    }

    if (route === "products-all") {
      return (
        <ProductsPage
          title="تمام محصولات"
          presetStatus="all"
          onDatabaseChanged={refreshDatabaseStatus}
        />
      );
    }

    if (route === "products-unprocessed") {
      return (
        <ProductsPage
          title="محصولات پردازش‌نشده"
          presetStatus="pending"
          onDatabaseChanged={refreshDatabaseStatus}
        />
      );
    }

    if (route === "products-processed") {
      return (
        <ProductsPage
          title="محصولات پردازش‌شده"
          presetStatus="completed"
          onDatabaseChanged={refreshDatabaseStatus}
        />
      );
    }

    if (route === "stocking-list") {
      return <StockingListPage />;
    }

    if (route === "products-rising") {
      return (
        <TrendsPage
          key="rising"
          title="محصولات صعودی (رشد تقاضا)"
          presetDirection="rising"
          onDatabaseChanged={refreshDatabaseStatus}
        />
      );
    }

    if (route === "products-falling") {
      return (
        <TrendsPage
          key="falling"
          title="محصولات نزولی (افت تقاضا)"
          presetDirection="falling"
          onDatabaseChanged={refreshDatabaseStatus}
        />
      );
    }

    if (route === "products-stable") {
      return (
        <TrendsPage
          key="stable"
          title="محصولات پایدار (تقاضای مستمر)"
          presetDirection="stable"
          onDatabaseChanged={refreshDatabaseStatus}
        />
      );
    }

    if (
      route === "top-100" ||
      route === "top100" ||
      route === "top-products" ||
      route === "products-top100" ||
      route === "products-top"
    ) {
      return <TopProductsPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (
      route === "opportunities" ||
      route === "new-opportunities" ||
      route === "market-opportunities"
    ) {
      return <OpportunitiesPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (
      route === "compare" ||
      route === "comparison" ||
      route === "products-compare" ||
      route === "product-compare"
    ) {
      return <CompareProductsPage />;
    }

    if (route === "ai-intelligence") {
      return <AIIntelligencePage />;
    }

    if (route === "keywords") {
      return <KeywordsPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (route === "brands") {
      return <BrandsPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (route === "jobs") {
      return <JobsPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (route === "errors") {
      return <ErrorCenterPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (route === "logs") {
      return <LogsPage />;
    }

    if (route === "backup") {
      return <BackupPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    if (route === "settings") {
      return <SettingsPage onDatabaseChanged={refreshDatabaseStatus} />;
    }

    return <ModulePlaceholderPage item={getNavItemById(activeRoute)} />;
  };

  return (
    <AppShell
      version={systemInfo?.version ?? "1.0.0"}
      coreConnected={systemInfo !== null && (dbStatus?.connected ?? false)}
      isPinging={isPinging}
      onPing={handlePing}
    >
      {renderCurrentPage()}
    </AppShell>
  );
}

export default function App() {
  return (
    <UIProvider>
      <AppContent />
    </UIProvider>
  );
}