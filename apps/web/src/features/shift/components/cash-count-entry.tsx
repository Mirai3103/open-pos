import { useState, type ReactElement } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  applyCashCountModeChange,
  applyCashCountQuickFill,
  applyGuidedChange,
  computeCountedCash,
  createCashCountFormState,
  type CashCountFormState,
  type CashCountMode,
  type DenominationCounts,
} from "@/features/shift/lib/shift-reconciliation";
import { playClick } from "@/lib/sound";
import { cn, formatVND } from "@/lib/utils";
import { DenominationCalculator } from "./denomination-calculator";

export interface UseCashCountEntryOptions {
  guided: boolean;
  expectedCashVnd?: number | null;
}

/**
 * Shared cash-count state machine used by both Start Reconciliation and
 * Closing Cash Count dialogs so mode switching, exact quick-fill, reset, and
 * mid-shift blind-count flips behave identically.
 */
// oxlint-disable-next-line react/only-export-components
export function useCashCountEntry({ guided, expectedCashVnd }: UseCashCountEntryOptions) {
  const showGuided = guided && expectedCashVnd != null;
  const [state, setState] = useState<CashCountFormState>(() =>
    createCashCountFormState(showGuided),
  );
  const [prevGuided, setPrevGuided] = useState(showGuided);

  if (showGuided !== prevGuided) {
    setPrevGuided(showGuided);
    if (!showGuided) {
      setState((current) => applyGuidedChange(current, false));
    }
  }

  const { effectiveMode, countedCash } = computeCountedCash(state, showGuided);

  const reset = () => {
    setState(createCashCountFormState(showGuided));
  };

  const setError = (error: string | null) => {
    setState((current) => ({ ...current, error }));
  };

  const handleModeChange = (nextMode: CashCountMode) => {
    setState((current) => applyCashCountModeChange(current, effectiveMode, nextMode));
  };

  const handleQuickTotalInputChange = (quickTotalInput: string) => {
    setState((current) => ({ ...current, quickTotalInput }));
  };

  const handleCountsChange = (counts: DenominationCounts) => {
    setState((current) => ({ ...current, counts, countsDirty: true }));
  };

  const handleQuickFill = () => {
    if (!showGuided || expectedCashVnd == null) return;
    playClick();
    setState((current) => applyCashCountQuickFill(current, expectedCashVnd));
  };

  return {
    showGuided,
    effectiveMode,
    countedCash,
    quickTotalInput: state.quickTotalInput,
    counts: state.counts,
    error: state.error,
    setError,
    reset,
    handleModeChange,
    handleQuickTotalInputChange,
    handleCountsChange,
    handleQuickFill,
  };
}

export interface CashCountEntrySectionProps {
  guided: boolean;
  expectedCashVnd?: number | null;
  countMode: CashCountMode;
  quickTotalInput: string;
  counts: DenominationCounts;
  countedCash?: number;
  totalLabel: string;
  quickInputId?: string;
  onModeChange: (mode: CashCountMode) => void;
  onQuickTotalInputChange: (value: string) => void;
  onCountsChange: (counts: DenominationCounts) => void;
  onQuickFill: () => void;
}

/**
 * Shared cash-count input surface used by both Start Reconciliation and
 * Closing Cash Count dialogs. When `guided` is false, renders ONLY the blind
 * denomination calculator with zero expected figures or quick-fill controls.
 */
export function CashCountEntrySection({
  guided,
  expectedCashVnd,
  countMode,
  quickTotalInput,
  counts,
  countedCash: providedCountedCash,
  totalLabel,
  quickInputId = "cash-count-quick-total",
  onModeChange,
  onQuickTotalInputChange,
  onCountsChange,
  onQuickFill,
}: CashCountEntrySectionProps): ReactElement {
  const showGuided = guided && expectedCashVnd != null;
  const computed = computeCountedCash(
    { countMode, quickTotalInput, counts },
    showGuided,
  );
  const effectiveMode = computed.effectiveMode;
  const countedCash = providedCountedCash ?? computed.countedCash;
  const diff = showGuided ? countedCash - expectedCashVnd : 0;

  return (
    <div className="space-y-4">
      {showGuided && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-primary/30 bg-primary-soft/60 px-3.5 py-3">
          <div className="space-y-0.5">
            <span className="text-xs font-semibold text-muted-foreground block">
              Tiền mặt dự kiến trong két:
            </span>
            <span className="font-mono text-base font-bold tabular-nums text-primary">
              {formatVND(expectedCashVnd)}
            </span>
          </div>
          <Button
            type="button"
            variant="outline"
            onClick={onQuickFill}
            className="min-h-[44px] h-11 rounded-xl border-primary/40 bg-card px-3 text-xs font-bold text-primary hover:bg-primary-soft"
          >
            Điền bằng dự kiến
          </Button>
        </div>
      )}

      {showGuided && (
        <div
          role="tablist"
          aria-label="Chế độ nhập tiền mặt"
          className="grid grid-cols-2 gap-1 rounded-xl border border-border bg-muted/50 p-1"
        >
          <button
            type="button"
            role="tab"
            aria-selected={effectiveMode === "quick"}
            onClick={() => onModeChange("quick")}
            className={cn(
              "min-h-[44px] rounded-lg px-3 text-xs font-bold transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              effectiveMode === "quick"
                ? "bg-card text-foreground shadow-xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            Nhập tổng nhanh
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={effectiveMode === "denomination"}
            onClick={() => onModeChange("denomination")}
            className={cn(
              "min-h-[44px] rounded-lg px-3 text-xs font-bold transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              effectiveMode === "denomination"
                ? "bg-card text-foreground shadow-xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            Đếm theo mệnh giá
          </button>
        </div>
      )}

      {effectiveMode === "quick" ? (
        <div className="space-y-2 rounded-xl border border-border bg-muted/20 p-4">
          <label
            htmlFor={quickInputId}
            className="text-xs font-semibold text-muted-foreground block"
          >
            Tổng tiền mặt thực tế (VND)
          </label>
          <Input
            id={quickInputId}
            type="text"
            inputMode="numeric"
            value={quickTotalInput}
            placeholder="0"
            onChange={(e) => onQuickTotalInputChange(e.target.value)}
            className="h-12 font-mono text-lg font-bold tabular-nums"
          />
          <p className="text-2xs text-muted-foreground">
            Hỗ trợ nhập số nguyên VND chính xác (kể cả số lẻ dưới 1.000 đ).
          </p>
        </div>
      ) : (
        <DenominationCalculator counts={counts} onChange={onCountsChange} />
      )}

      <div className="space-y-2 rounded-xl border border-success/30 bg-success-soft p-3.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs font-semibold text-success">{totalLabel}</span>
          <span className="font-mono text-lg font-bold tabular-nums text-success">
            {formatVND(countedCash)}
          </span>
        </div>
        {showGuided && (
          <div className="flex items-center justify-between gap-2 border-t border-success/20 pt-2 text-xs">
            <span className="font-medium text-muted-foreground">So với dự kiến:</span>
            <span
              className={cn(
                "font-mono font-bold tabular-nums",
                diff === 0 ? "text-success" : "text-warning",
              )}
            >
              {diff === 0
                ? "Khớp dự kiến"
                : diff > 0
                  ? `Thừa +${formatVND(diff)}`
                  : `Thiếu -${formatVND(Math.abs(diff))}`}
            </span>
          </div>
        )}
      </div>
    </div>
  );
}
