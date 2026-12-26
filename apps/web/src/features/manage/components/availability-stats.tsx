import type { ReactElement, ReactNode } from "react";
import { AlertOctagon, CheckCircle2, Coffee, RefreshCw } from "lucide-react";
import { cn } from "@/lib/utils";
import type { StockSummary } from "../lib/availability-cards";

interface StatCardProps {
  label: string;
  value: number;
  hint: string;
  icon: ReactNode;
  tone: "neutral" | "good" | "bad";
}

const TONES = {
  neutral: {
    card: "border-border",
    label: "text-muted-foreground",
    value: "text-foreground",
    hint: "text-muted-foreground",
    icon: "border-border bg-muted text-muted-foreground",
  },
  good: {
    card: "border-success/30",
    label: "text-success",
    value: "text-success",
    hint: "font-medium text-success",
    icon: "border-success/30 bg-success-soft text-success",
  },
  bad: {
    card: "border-destructive/30",
    label: "text-destructive",
    value: "text-destructive",
    hint: "font-medium text-destructive",
    icon: "border-destructive/30 bg-destructive-soft text-destructive",
  },
} as const;

function StatCard({ label, value, hint, icon, tone }: StatCardProps): ReactElement {
  const t = TONES[tone];
  return (
    <div className={cn("flex items-center justify-between rounded-2xl border bg-card p-4 shadow-card", t.card)}>
      <div>
        <span className={cn("text-2xs font-bold tracking-wider uppercase", t.label)}>{label}</span>
        <div className={cn("mt-0.5 font-mono text-2xl font-bold", t.value)}>{value}</div>
        <span className={cn("text-xs", t.hint)}>{hint}</span>
      </div>
      <div className={cn("flex h-10 w-10 items-center justify-center rounded-xl border", t.icon)}>{icon}</div>
    </div>
  );
}

export interface AvailabilityStatsProps {
  summary: StockSummary;
  /** Entries restore-all would turn back on: items, Sizes, and toppings. */
  restoreCount: number;
  onRestore: () => void;
}

export function AvailabilityStats({ summary, restoreCount, onRestore }: AvailabilityStatsProps): ReactElement {
  return (
    <div className="grid grid-cols-1 gap-3.5 @min-[40rem]/manage:grid-cols-2 @7xl/manage:grid-cols-4">
      <StatCard
        label="Tổng danh mục"
        value={summary.total}
        hint={`${summary.items} món + ${summary.toppings} topping`}
        icon={<Coffee className="h-5 w-5" />}
        tone="neutral"
      />
      <StatCard
        label="Đang còn hàng"
        value={summary.available}
        hint="Bình thường tại quầy"
        icon={<CheckCircle2 className="h-5 w-5" />}
        tone="good"
      />
      <StatCard
        label="Tạm hết hàng"
        value={summary.unavailable}
        hint="Khóa chọn trên POS"
        icon={<AlertOctagon className="h-5 w-5" />}
        tone="bad"
      />
      <div className="flex flex-col justify-center gap-2 rounded-2xl border border-border bg-card p-3.5 shadow-card">
        <span className="text-2xs font-bold tracking-wider text-muted-foreground uppercase">Thao tác kho nhanh</span>
        <button
          type="button"
          onClick={onRestore}
          disabled={restoreCount === 0}
          className="flex h-12 min-h-[48px] cursor-pointer items-center justify-center gap-2 rounded-xl border border-primary/30 bg-primary-soft/60 px-4 text-xs font-bold text-primary transition select-none hover:border-primary/60 hover:bg-primary-soft active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50 sm:text-sm"
        >
          <RefreshCw className="h-4 w-4 text-primary" />
          <span>{restoreCount > 0 ? `Khôi phục tất cả Còn hàng (${restoreCount})` : "Khôi phục tất cả Còn hàng"}</span>
        </button>
      </div>
    </div>
  );
}
