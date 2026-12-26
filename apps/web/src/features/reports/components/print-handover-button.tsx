import { useState, type ReactElement } from "react";
import { Loader2, Printer } from "lucide-react";
import { toast } from "sonner";
import { getReportsShiftsShiftIdHandover } from "@/api/generated/endpoints/reports/reports";
import type { ReportsShiftHandoverResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { buildShiftHandoverDocument } from "@/lib/printing/builders/shift-handover";
import { printService } from "@/lib/printing/service";
import type { PrintPaperSize } from "@/lib/printing/types";
import { resolveForbidden } from "@/lib/query-client";
import { unwrap } from "@/lib/unwrap";
import { cn } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { reportErrorMessage } from "../api/use-reports";

export interface PrintHandoverButtonProps {
  shiftId: string;
  label?: string;
  compact?: boolean;
  className?: string;
}

const PAPER_OPTIONS: readonly { value: PrintPaperSize; label: string }[] = [
  { value: "80mm", label: "80mm" },
  { value: "a4", label: "A4" },
];

/**
 * Fetches shift handover data on demand and prints via the decoupled PrintService
 * with a persisted 80mm / A4 paper preference.
 */
export function PrintHandoverButton({
  shiftId,
  label = "In phiếu kết ca",
  compact = false,
  className,
}: PrintHandoverButtonProps): ReactElement {
  const [paper, setPaper] = useState<PrintPaperSize>(() => printService.getHandoverPaper());
  const [isPrinting, setIsPrinting] = useState(false);
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);

  const handlePaperChange = (next: PrintPaperSize) => {
    setPaper(next);
    printService.setHandoverPaper(next);
  };

  const handlePrint = async () => {
    if (!shiftId || isPrinting) return;
    setIsPrinting(true);
    try {
      let data: ReportsShiftHandoverResponse;
      try {
        const response = await getReportsShiftsShiftIdHandover(shiftId);
        data = unwrap(response);
      } catch (error) {
        void resolveForbidden(error);
        toast.error(reportErrorMessage(error));
        return;
      }

      try {
        const printedBy = displayName || loginCode || "Nhân viên";
        const doc = buildShiftHandoverDocument(data, printedBy, new Date());
        await printService.print(doc, paper);
      } catch (error) {
        toast.error(
          error instanceof Error && error.message
            ? error.message
            : "Không thể in phiếu kết ca. Vui lòng thử lại.",
        );
      }
    } finally {
      setIsPrinting(false);
    }
  };

  return (
    <div className={cn("inline-flex flex-wrap items-center gap-2", className)}>
      <div
        role="group"
        aria-label="Khổ giấy phiếu kết ca"
        className={cn(
          "inline-flex items-center rounded-xl border border-border bg-muted p-1",
          compact ? "h-10" : "h-12 min-h-[48px]",
        )}
      >
        {PAPER_OPTIONS.map((option) => {
          const active = paper === option.value;
          return (
            <button
              key={option.value}
              type="button"
              aria-pressed={active}
              onClick={() => handlePaperChange(option.value)}
              disabled={isPrinting}
              className={cn(
                "inline-flex h-full items-center justify-center rounded-lg px-3 text-xs font-bold transition outline-none select-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50",
                active
                  ? "bg-card text-foreground shadow-2xs"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {option.label}
            </button>
          );
        })}
      </div>

      <Button
        type="button"
        variant="outline"
        onClick={() => void handlePrint()}
        disabled={!shiftId || isPrinting}
        className={cn(
          "rounded-xl font-bold",
          compact ? "h-10 px-3 text-xs" : "h-12 min-h-[48px] px-4 text-xs sm:text-sm",
        )}
      >
        {isPrinting ? (
          <Loader2 aria-hidden className="h-4 w-4 animate-spin" />
        ) : (
          <Printer aria-hidden className="h-4 w-4" />
        )}
        <span>{isPrinting ? "Đang in…" : label}</span>
      </Button>
    </div>
  );
}
