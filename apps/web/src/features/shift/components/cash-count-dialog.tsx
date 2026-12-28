import { useState, type ReactElement } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Modal } from "@/components/ui/modal";
import { DenominationCalculator } from "./denomination-calculator";
import {
  type DenominationCounts,
  calculateDenominationTotal,
} from "@/features/shift/lib/denomination";
import { useRecordCashCount } from "@/features/shift/api/use-shift";
import { cashCountAmountCommand } from "@/features/shift/lib/commands";
import { useRetryableRequestId } from "@/lib/command";
import { cn, formatVND } from "@/lib/utils";
import { playClick, playSuccess, playError } from "@/lib/sound";

export type CashCountMode = "quick" | "denomination";

export interface CashCountFormState {
  countMode: CashCountMode;
  quickTotalInput: string;
  counts: DenominationCounts;
  countsDirty: boolean;
  error: string | null;
}

/** Parses a numeric VND text field into an exact non-negative integer. */
// oxlint-disable-next-line react/only-export-components
export function parseWholeVnd(raw: string): number {
  const digits = raw.replace(/\D/g, "");
  if (!digits) return 0;
  const parsed = Number.parseInt(digits, 10);
  return Number.isSafeInteger(parsed) && parsed >= 0 ? parsed : 0;
}

// oxlint-disable-next-line react/only-export-components
export function createCashCountFormState(showGuided: boolean): CashCountFormState {
  return {
    countMode: showGuided ? "quick" : "denomination",
    quickTotalInput: "",
    counts: {},
    countsDirty: false,
    error: null,
  };
}

// oxlint-disable-next-line react/only-export-components
export function computeCountedCash(
  state: Pick<CashCountFormState, "countMode" | "quickTotalInput" | "counts">,
  showGuided: boolean,
): { effectiveMode: CashCountMode; countedCash: number } {
  const effectiveMode: CashCountMode = showGuided ? state.countMode : "denomination";
  const countedCash =
    effectiveMode === "quick"
      ? parseWholeVnd(state.quickTotalInput)
      : calculateDenominationTotal(state.counts);
  return { effectiveMode, countedCash };
}

/**
 * Handles a live `showGuided` change without wiping in-progress denomination counts:
 * - Turning guided OFF (`true -> false`): fail closed by clearing guided fields only.
 * - Turning guided ON (`false -> true`): preserve whatever the cashier already entered.
 */
// oxlint-disable-next-line react/only-export-components
export function applyGuidedChange(
  state: CashCountFormState,
  nextShowGuided: boolean,
): CashCountFormState {
  if (nextShowGuided) return state;
  return {
    ...state,
    countMode: "denomination",
    quickTotalInput: "",
    countsDirty: false,
    error: null,
  };
}

// oxlint-disable-next-line react/only-export-components
export function applyCashCountModeChange(
  state: CashCountFormState,
  effectiveMode: CashCountMode,
  nextMode: CashCountMode,
): CashCountFormState {
  if (nextMode === "quick" && effectiveMode === "denomination" && state.countsDirty) {
    return {
      ...state,
      countMode: nextMode,
      quickTotalInput: String(calculateDenominationTotal(state.counts)),
      countsDirty: false,
    };
  }
  return { ...state, countMode: nextMode };
}

// oxlint-disable-next-line react/only-export-components
export function applyCashCountQuickFill(
  state: CashCountFormState,
  expectedCashVnd: number,
): CashCountFormState {
  const clamped = Math.max(0, Math.trunc(Number.isFinite(expectedCashVnd) ? expectedCashVnd : 0));
  return {
    ...state,
    countMode: "quick",
    quickTotalInput: String(clamped),
    countsDirty: false,
    error: null,
  };
}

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

interface CashCountDialogProps {
  shiftId: string;
  isOpen: boolean;
  onClose: () => void;
  expectedCashVnd?: number | null;
  guidedMode?: boolean;
}

export function CashCountDialog({
  shiftId,
  isOpen,
  onClose,
  expectedCashVnd,
  guidedMode = false,
}: CashCountDialogProps) {
  const { recordCashCount, isPending } = useRecordCashCount(shiftId);
  const entry = useCashCountEntry({ guided: guidedMode, expectedCashVnd });
  const [prevIsOpen, setPrevIsOpen] = useState(isOpen);
  const requestId = useRetryableRequestId();

  // Reset form state only when the dialog opens (`false -> true`), never on `blind_shift_count` changes.
  if (isOpen !== prevIsOpen) {
    setPrevIsOpen(isOpen);
    if (isOpen) {
      entry.reset();
    }
  }

  if (!isOpen) return null;

  const handleSubmit = async () => {
    playClick();
    if (entry.countedCash < 0) {
      playError();
      entry.setError("Số tiền không hợp lệ");
      return;
    }

    try {
      const command = cashCountAmountCommand(entry.countedCash);
      await recordCashCount({ request_id: requestId.idFor(command), ...command });
      requestId.reset();
      playSuccess();
      onClose();
    } catch (err: unknown) {
      playError();
      entry.setError(err instanceof Error ? err.message : "Không thể ghi nhận kiểm đếm lại");
    }
  };

  return (
    <Modal
      labelledBy="cash-count-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/60 backdrop-blur-xs animate-in fade-in duration-200"
      panelClassName="bg-card border border-border shadow-xl rounded-2xl w-full max-w-lg max-h-[90vh] overflow-y-auto flex flex-col p-6 gap-4"
    >
      <div className="flex items-start justify-between">
        <div>
          <h2 id="cash-count-title" className="text-base font-bold text-foreground">
            Đếm lại tiền mặt
          </h2>
          <p className="text-xs text-muted-foreground">
            Ghi nhận số lần đếm mới vào biên bản đối soát
          </p>
        </div>
        <button
          type="button"
          aria-label="Đóng"
          onClick={onClose}
          className="flex h-12 w-12 min-h-[48px] min-w-[48px] items-center justify-center rounded-xl text-muted-foreground hover:bg-muted transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <X className="w-5 h-5" />
        </button>
      </div>

      <CashCountEntrySection
        guided={entry.showGuided}
        expectedCashVnd={expectedCashVnd}
        countMode={entry.effectiveMode}
        quickTotalInput={entry.quickTotalInput}
        counts={entry.counts}
        countedCash={entry.countedCash}
        totalLabel="Tổng tiền kiểm đếm lần này:"
        quickInputId="cash-count-quick-total"
        onModeChange={entry.handleModeChange}
        onQuickTotalInputChange={entry.handleQuickTotalInputChange}
        onCountsChange={entry.handleCountsChange}
        onQuickFill={entry.handleQuickFill}
      />

      {entry.error && (
        <p role="alert" className="text-xs text-destructive text-center font-medium">
          {entry.error}
        </p>
      )}

      <div className="flex items-center gap-3 mt-2">
        <Button type="button" variant="outline" onClick={onClose} className="w-1/2 h-12 rounded-xl">
          Huỷ
        </Button>
        <Button
          type="button"
          onClick={handleSubmit}
          disabled={isPending}
          className="w-1/2 h-12 rounded-xl font-bold shadow-sm"
        >
          {isPending ? "Đang ghi..." : "Ghi nhận số đếm"}
        </Button>
      </div>
    </Modal>
  );
}
