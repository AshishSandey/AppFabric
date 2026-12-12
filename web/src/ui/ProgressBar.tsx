export function ProgressBar({
  value,
  max,
  enforcement,
  "aria-label": ariaLabel = "Quota usage",
}: {
  value: number;
  max: number;
  enforcement?: string;
  "aria-label"?: string;
}) {
  const unlimited = max < 0;
  const pct = unlimited || max === 0 ? 0 : Math.min(100, Math.round((value / max) * 100));

  let barColor = "bg-indigo-600 dark:bg-indigo-500";
  if (!unlimited) {
    if (pct >= 90) {
      barColor = enforcement === "hard_block" ? "bg-rose-500" : "bg-amber-500";
    } else if (pct >= 75) {
      barColor = "bg-amber-500";
    }
  }

  return (
    <div
      role="progressbar"
      aria-label={ariaLabel}
      aria-valuemin={0}
      aria-valuemax={unlimited ? undefined : max}
      aria-valuenow={unlimited ? undefined : value}
      aria-valuetext={unlimited ? "Unlimited" : `${value} of ${max} (${pct}%)`}
      className="h-2 w-full overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800"
    >
      <div
        className={`h-full rounded-full transition-all duration-300 ${
          unlimited ? "bg-slate-200 dark:bg-slate-700" : barColor
        }`}
        style={{ width: unlimited ? "100%" : `${pct}%` }}
      />
    </div>
  );
}
