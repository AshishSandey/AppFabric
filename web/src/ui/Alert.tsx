import type { ReactNode } from "react";
import { AlertCircle, CheckCircle2, Info, AlertTriangle } from "lucide-react";

export type AlertTone = "info" | "success" | "warning" | "danger";

const TONE_MAP: Record<AlertTone, { classes: string; Icon: typeof Info }> = {
  info: {
    classes:
      "border-indigo-200 bg-indigo-50/70 text-indigo-900 dark:border-indigo-900/70 dark:bg-indigo-950/40 dark:text-indigo-200",
    Icon: Info,
  },
  success: {
    classes:
      "border-emerald-200 bg-emerald-50/70 text-emerald-900 dark:border-emerald-900/70 dark:bg-emerald-950/40 dark:text-emerald-200",
    Icon: CheckCircle2,
  },
  warning: {
    classes:
      "border-amber-200 bg-amber-50/70 text-amber-900 dark:border-amber-900/70 dark:bg-amber-950/40 dark:text-amber-200",
    Icon: AlertTriangle,
  },
  danger: {
    classes:
      "border-rose-200 bg-rose-50/70 text-rose-900 dark:border-rose-900/70 dark:bg-rose-950/40 dark:text-rose-200",
    Icon: AlertCircle,
  },
};

export function Alert({
  tone = "info",
  title,
  action,
  children,
  className = "",
}: {
  tone?: AlertTone;
  title?: string;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  const { classes, Icon } = TONE_MAP[tone];
  return (
    <div
      role={tone === "danger" ? "alert" : undefined}
      className={`flex items-start gap-3 rounded-xl border px-4 py-3 text-sm ${classes} ${className}`}
    >
      <Icon className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="min-w-0 flex-1">
        {title && <p className="font-medium">{title}</p>}
        <div className="text-xs opacity-90">{children}</div>
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}
