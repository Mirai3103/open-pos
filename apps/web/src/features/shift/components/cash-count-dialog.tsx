import { useState, useEffect } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { DenominationCalculator } from "./denomination-calculator";
import {
  type DenominationCounts,
  calculateDenominationTotal,
} from "@/features/shift/lib/denomination";
import { useRecordCashCount } from "@/features/shift/api/use-shift";
import { cashCountCommand } from "@/features/shift/lib/commands";
import { useRetryableRequestId } from "@/lib/command";
import { formatVND } from "@/lib/utils";
import { playClick, playSuccess, playError } from "@/lib/sound";

interface CashCountDialogProps {
  shiftId: string;
  isOpen: boolean;
  onClose: () => void;
}

export function CashCountDialog({ shiftId, isOpen, onClose }: CashCountDialogProps) {
  const { recordCashCount, isPending } = useRecordCashCount(shiftId);
  const [counts, setCounts] = useState<DenominationCounts>({});
  const [error, setError] = useState<string | null>(null);
  const requestId = useRetryableRequestId();

  useEffect(() => {
    if (isOpen) {
      // oxlint-disable-next-line react/set-state-in-effect
      setCounts({});
      setError(null);
    }
  }, [isOpen]);

  if (!isOpen) return null;

  const countedCash = calculateDenominationTotal(counts);

  const handleSubmit = async () => {
    playClick();
    if (countedCash < 0) {
      playError();
      setError("Số tiền không hợp lệ");
      return;
    }

    try {
      const command = cashCountCommand(counts);
      await recordCashCount({ request_id: requestId.idFor(command), ...command });
      requestId.reset();
      playSuccess();
      onClose();
    } catch (err: unknown) {
      playError();
      setError(err instanceof Error ? err.message : "Không thể ghi nhận kiểm đếm lại");
    }
  };

  return (
    <Modal
      labelledBy="cash-count-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/60 backdrop-blur-xs animate-in fade-in duration-200"
      panelClassName="bg-card border border-border shadow-xl rounded-2xl w-full max-w-lg overflow-hidden flex flex-col p-6 gap-4"
    >
        <div className="flex items-start justify-between">
          <div>
            <h2 id="cash-count-title" className="text-base font-bold text-foreground">Đếm lại tiền mặt</h2>
            <p className="text-xs text-muted-foreground">Ghi nhận số lần đếm mới vào biên bản đối soát</p>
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

        <DenominationCalculator counts={counts} onChange={setCounts} />

        <div className="p-3.5 rounded-xl bg-success-soft border border-success/30 flex items-center justify-between">
          <span className="text-xs font-semibold text-success">Tổng tiền kiểm đếm lần này:</span>
          <span className="font-mono text-lg font-bold text-success">{formatVND(countedCash)}</span>
        </div>

        {error && <p role="alert" className="text-xs text-destructive text-center font-medium">{error}</p>}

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
