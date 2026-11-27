import type { NavItemConfig } from "../../types/navigation";
import { Icon } from "../../components/Icons";
import { StatusBadge } from "../../components/ui/StatusBadge";

interface ModulePlaceholderPageProps {
  item: NavItemConfig;
}

export function ModulePlaceholderPage({ item }: ModulePlaceholderPageProps) {
  return (
    <div className="max-w-4xl mx-auto space-y-5">
      <section className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 space-y-5">
        <div className="flex flex-wrap items-start justify-between gap-4 border-b border-slate-200 dark:border-slate-800 pb-4">
          <div className="flex items-start gap-3.5">
            <div className="p-3 rounded-2xl bg-teal-500/15 text-teal-600 dark:text-teal-400">
              <Icon name={item.icon} className="w-6 h-6" />
            </div>
            <div>
              <h2 className="text-lg font-bold">{item.label}</h2>
              <p className="text-xs text-slate-500 dark:text-slate-400 mt-1">
                {item.shortDescription}
              </p>
            </div>
          </div>

          <StatusBadge label="در انتظار پیاده‌سازی" tone="warning" dot />
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4 text-xs">
          <div className="p-4 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 space-y-2">
            <div className="font-semibold text-slate-700 dark:text-slate-300">
              زمان‌بندی پیاده‌سازی در نقشه راه
            </div>
            <div className="text-teal-700 dark:text-teal-400 font-medium">
              {item.targetStage}
            </div>
          </div>

          <div className="p-4 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 space-y-2">
            <div className="font-semibold text-slate-700 dark:text-slate-300">
              قانون صحت و اعتبار داده در این بخش
            </div>
            <div className="text-slate-600 dark:text-slate-400 leading-5">
              {item.dataIntegrityRule}
            </div>
          </div>
        </div>

        <div className="space-y-2.5">
          <h3 className="text-xs font-bold text-slate-700 dark:text-slate-300">
            قابلیت‌های برنامه‌ریزی‌شده برای این صفحه:
          </h3>
          <ul className="space-y-2 text-xs text-slate-600 dark:text-slate-300">
            {item.plannedFeatures.map((feature) => (
              <li
                key={feature}
                className="flex items-start gap-2.5 p-2.5 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200/70 dark:border-slate-800/80"
              >
                <span className="mt-1 h-1.5 w-1.5 rounded-full bg-teal-500 shrink-0" />
                <span>{feature}</span>
              </li>
            ))}
          </ul>
        </div>
      </section>
    </div>
  );
}