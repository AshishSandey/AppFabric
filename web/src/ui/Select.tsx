import { useId, type SelectHTMLAttributes, type ReactNode } from "react";

type Props = SelectHTMLAttributes<HTMLSelectElement> & {
  label?: string;
  hint?: string;
  error?: string;
  children: ReactNode;
};

export function Select({ label, hint, error, id, className = "", children, ...rest }: Props) {
  const generatedId = useId();
  const selectId = id ?? generatedId;
  const hintId = `${selectId}-hint`;
  const errorId = `${selectId}-error`;
  return (
    <div className="flex flex-col gap-1.5">
      {label && (
        <label htmlFor={selectId} className="text-xs font-medium text-slate-700 dark:text-slate-300">
          {label}
          {rest.required && <span aria-hidden="true" className="ml-0.5 text-rose-500">*</span>}
        </label>
      )}
      <select
        id={selectId}
        aria-invalid={Boolean(error) || undefined}
        aria-describedby={error ? errorId : hint ? hintId : undefined}
        className={`min-h-9 py-1.5 w-full rounded-lg border bg-white px-3 text-sm text-slate-900 transition-colors focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/20 dark:bg-slate-950 dark:text-slate-100 ${
          error
            ? "border-rose-400 dark:border-rose-600"
            : "border-slate-200 dark:border-slate-800"
        } ${className}`}
        {...rest}
      >
        {children}
      </select>
      {error ? (
        <p id={errorId} role="alert" className="text-xs text-rose-600 dark:text-rose-400">{error}</p>
      ) : (
        hint && <p id={hintId} className="text-xs text-slate-500 dark:text-slate-400">{hint}</p>
      )}
    </div>
  );
}
