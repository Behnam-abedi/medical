import type { ReactNode } from "react";
import { Header } from "./Header";
import { Sidebar } from "./Sidebar";
import { ToastContainer } from "../ui/ToastContainer";

interface AppShellProps {
  version: string;
  coreConnected: boolean;
  isPinging: boolean;
  onPing: () => void;
  children: ReactNode;
}

export function AppShell({
  version,
  coreConnected,
  isPinging,
  onPing,
  children,
}: AppShellProps) {
  return (
    <div className="min-h-screen flex bg-slate-50 text-slate-900 dark:bg-slate-950 dark:text-slate-100 transition-colors">
      <Sidebar version={version} />

      <div className="flex-1 min-w-0 flex flex-col">
        <Header
          coreConnected={coreConnected}
          isPinging={isPinging}
          onPing={onPing}
        />
        <main className="flex-1 p-5 md:p-6 overflow-x-hidden">{children}</main>
      </div>

      <ToastContainer />
    </div>
  );
}