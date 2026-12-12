import { ChevronRight } from "lucide-react";

export type BreadcrumbItem = {
  label: string;
  onClick?: () => void;
};

export function Breadcrumb({
  items,
  className = "",
}: {
  items: BreadcrumbItem[];
  className?: string;
}) {
  if (items.length === 0) return null;

  return (
    <nav aria-label="Breadcrumb" className={`min-w-0 ${className}`}>
      <ol className="flex min-w-0 items-center gap-1.5 text-sm whitespace-nowrap">
        {items.map((item, idx) => {
          const isFirst = idx === 0;
          const isLast = idx === items.length - 1;
          const isIntermediate = !isFirst && !isLast;

          return (
            <li
              key={`${item.label}-${idx}`}
              className={`min-w-0 items-center gap-1.5 ${
                isIntermediate ? "hidden sm:inline-flex" : "inline-flex"
              }`}
            >
              {idx > 0 && (
                <ChevronRight
                  aria-hidden="true"
                  className="h-3.5 w-3.5 shrink-0 text-slate-400 dark:text-slate-500"
                />
              )}
              {isLast ? (
                <span
                  aria-current="page"
                  className="truncate font-medium text-slate-900 dark:text-slate-100"
                >
                  {item.label}
                </span>
              ) : item.onClick ? (
                <button
                  type="button"
                  onClick={item.onClick}
                  className="truncate text-slate-500 transition-colors hover:text-slate-900 dark:text-slate-400 dark:hover:text-slate-100 cursor-pointer"
                >
                  {item.label}
                </button>
              ) : (
                <span className="truncate text-slate-500 dark:text-slate-400">
                  {item.label}
                </span>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
