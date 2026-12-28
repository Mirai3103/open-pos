import { useState } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Modal } from "@/components/ui/modal";
import { useRecordQRObservation } from "@/features/shift/api/use-shift";
import { qrObservationCommand } from "@/features/shift/lib/commands";
import { useRetryableRequestId } from "@/lib/command";
import { formatVND } from "@/lib/utils";
import { playClick, playSuccess, playError } from "@/lib/sound";

/** Clamps quick-fill values to non-negative finite whole-VND strings. */
// oxlint-disable-next-line react/only-export-components
export function clampQuickFillVnd(value?: number | null): string {
  const raw = value ?? 0;
  return String(Math.max(0, Math.trunc(Number.isFinite(raw) ? raw : 0)));
}

interface QRObservationDialogProps {
  shiftId: string;
  isOpen: boolean;
  onClose: () => void;
  initialReceived?: number;
  initialRefunded?: number;
  expectedReceivedVnd?: number | null;
  expectedRefundedVnd?: number | null;
  guidedMode?: boolean;
}

export function QRObservationDialog({
  shiftId,
  isOpen,
  onClose,
  initialReceived = 0,
  initialRefunded = 0,
  expectedReceivedVnd,
  expectedRefundedVnd,
  guidedMode = false,
}: QRObservationDialogProps) {
  const { recordQRObservation, isPending } = useRecordQRObservation(shiftId);
  // Read once: the parent mounts this dialog on each open, and another
  // terminal's observation must not overwrite what is being typed.
  const [received, setReceived] = useState(initialReceived.toString());
  const [refunded, setRefunded] = useState(initialRefunded.toString());
  const [error, setError] = useState<string | null>(null);
  const requestId = useRetryableRequestId();

  if (!isOpen) return null;

  const numReceived = parseInt(received.replace(/\D/g, ""), 10) || 0;
  const numRefunded = parseInt(refunded.replace(/\D/g, ""), 10) || 0;

  const handleQuickFill = () => {
    if (!guidedMode) return;
    playClick();
    setReceived(clampQuickFillVnd(expectedReceivedVnd));
    setRefunded(clampQuickFillVnd(expectedRefundedVnd));
    setError(null);
  };

  const handleSubmit = async () => {
    playClick();
    if (numReceived < 0 || numRefunded < 0) {
      playError();
      setError("Số tiền quan sát không được âm");
      return;
    }

    try {
      const command = qrObservationCommand(numReceived, numRefunded);
      await recordQRObservation({ request_id: requestId.idFor(command), ...command });
      requestId.reset();
      playSuccess();
      onClose();
    } catch (err: unknown) {
      playError();
      setError(err instanceof Error ? err.message : "Lỗi ghi nhận quan sát VietQR");
    }
  };

  return (
    <Modal
      labelledBy="qr-observation-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/60 backdrop-blur-xs animate-in fade-in duration-200"
      panelClassName="bg-card border border-border shadow-xl rounded-2xl w-full max-w-md overflow-hidden flex flex-col p-6 gap-4"
    >
        <div className="flex items-start justify-between">
          <div>
            <h2 id="qr-observation-title" className="text-base font-bold text-foreground">Đối soát VietQR qua ứng dụng ngân hàng</h2>
            <p className="text-xs text-muted-foreground">Nhập số tiền thực tế ghi nhận từ biến động số dư tài khoản</p>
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

        {guidedMode && (
          <div className="flex items-center justify-between gap-2 rounded-xl border border-primary/30 bg-primary-soft/60 px-3.5 py-2.5">
            <span className="text-xs font-medium text-muted-foreground">
              Gợi ý theo số hệ thống
            </span>
            <Button
              type="button"
              variant="outline"
              onClick={handleQuickFill}
              className="min-h-[40px] h-10 rounded-xl border-primary/40 bg-card px-3 text-xs font-bold text-primary hover:bg-primary-soft"
            >
              Điền theo dự kiến
            </Button>
          </div>
        )}

        <div className="space-y-1.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label htmlFor="qr-observation-received" className="text-xs font-semibold text-muted-foreground">
              Tổng tiền VietQR đã nhận (VND)
            </label>
            {guidedMode && (
              <span className="font-mono text-2xs font-semibold tabular-nums text-primary">
                {`Dự kiến: ${formatVND(expectedReceivedVnd ?? 0)}`}
              </span>
            )}
          </div>
          <Input
            id="qr-observation-received"
            type="text"
            inputMode="numeric"
            value={received}
            onChange={(e) => setReceived(e.target.value)}
            className="font-mono text-lg font-bold h-12"
          />
        </div>

        <div className="space-y-1.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label htmlFor="qr-observation-refunded" className="text-xs font-semibold text-muted-foreground">
              Tổng tiền VietQR đã hoàn trả (VND)
            </label>
            {guidedMode && (
              <span className="font-mono text-2xs font-semibold tabular-nums text-primary">
                {`Dự kiến: ${formatVND(expectedRefundedVnd ?? 0)}`}
              </span>
            )}
          </div>
          <Input
            id="qr-observation-refunded"
            type="text"
            inputMode="numeric"
            value={refunded}
            onChange={(e) => setRefunded(e.target.value)}
            className="font-mono text-lg font-bold h-12"
          />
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
            {isPending ? "Đang ghi..." : "Xác nhận đối soát QR"}
          </Button>
        </div>
    </Modal>
  );
}
