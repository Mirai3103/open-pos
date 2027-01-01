import type { ReactElement, ReactNode } from "react";
import { cn } from "@/lib/utils";

export interface ChartCardProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  isEmpty?: boolean;
  emptyMessage?: string;
  footer?: ReactNode;
  className?: string;
  children: ReactNode;
}

export function ChartCard({
  title,
  subtitle,
  action,
  isEmpty = false,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  footer,
  className,
  children,
}: ChartCardProps): ReactElement {
  return (
    <section
      className={cn(
        "flex flex-col gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs",
        className,
      )}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex flex-col gap-0.5">
          <h2 className="text-sm font-bold text-foreground">{title}</h2>
          {subtitle && <p className="text-xs text-muted-foreground">{subtitle}</p>}
        </div>
        {action && <div className="shrink-0">{action}</div>}
      </div>

      {isEmpty ? (
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          {emptyMessage}
        </p>
      ) : (
        children
      )}

      {!isEmpty && footer}
    </section>
  );
}

export interface ChartMetricOption<T extends string> {
  key: T;
  label: string;
}

export interface ChartMetricSwitchProps<T extends string> {
  ariaLabel: string;
  options: readonly ChartMetricOption<T>[];
  value: T;
  onChange: (next: T) => void;
}

export function ChartMetricSwitch<T extends string>({
  ariaLabel,
  options,
  value,
  onChange,
}: ChartMetricSwitchProps<T>): ReactElement {
  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className="inline-flex items-center rounded-lg border border-border bg-muted p-0.5"
    >
      {options.map((opt) => {
        const active = opt.key === value;
        return (
          <button
            key={opt.key}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onChange(opt.key)}
            className={cn(
              "min-h-[48px] rounded-md px-2.5 text-2xs font-bold transition outline-none focus-visible:ring-2 focus-visible:ring-ring",
              active
                ? "bg-card text-foreground shadow-2xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}
