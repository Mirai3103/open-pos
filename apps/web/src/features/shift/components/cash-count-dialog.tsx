import { useState } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { CashCountEntrySection, useCashCountEntry } from "./cash-count-entry";
import { cashCountAmountCommand } from "@/features/shift/lib/shift-reconciliation";
import { useRecordCashCount } from "@/features/shift/api/use-shift";
import { messageForError } from "@/lib/error-messages";
import { useRetryableRequestId } from "@/lib/command";
import { playClick, playSuccess, playError } from "@/lib/sound";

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
      entry.setError(messageForError(err));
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
