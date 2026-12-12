import type { ReactNode } from "react";

export type TabItem = {
  id: string;
  label: string;
  badge?: string | number;
};

export function Tabs({
  items,
  value,
  onChange,
  right,
  ariaLabel,
}: {
  items: TabItem[];
  value: string;
  onChange: (id: string) => void;
  right?: ReactNode;
  ariaLabel?: string;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-slate-800">
      <div
        className="flex items-center gap-1 overflow-x-auto"
        role="tablist"
        aria-label={ariaLabel}
      >
        {items.map((item) => {
          const active = item.id === value;
          return (
            <button
              key={item.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => onChange(item.id)}
              className={`inline-flex items-center gap-2 border-b-2 px-3 py-2.5 text-sm font-medium transition-colors cursor-pointer ${
                active
                  ? "border-indigo-600 text-indigo-600 dark:border-indigo-400 dark:text-indigo-400"
                  : "border-transparent text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200"
              }`}
            >
              <span>{item.label}</span>
              {item.badge !== undefined && (
                <span className="rounded-full bg-slate-100 px-1.5 py-0.5 text-[0.6875rem] tabular-nums text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                  {item.badge}
                </span>
              )}
            </button>
          );
        })}
      </div>
      {right}
    </div>
  );
}
