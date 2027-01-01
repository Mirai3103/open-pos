import { useState } from "react";
import { AlertCircle, CheckCircle2, RefreshCw, Clock, X } from "lucide-react";
import { useCurrentShift } from "@/features/shift/api/use-shift";
import { PrintHandoverButton } from "@/features/reports/components/print-handover-button";
import { NoActiveShiftView } from "./no-active-shift-view";
import { OpenShiftDialog } from "./open-shift-dialog";
import { OpenShiftDashboard } from "./open-shift-dashboard";
import { ClosingReconciliationView } from "./closing-reconciliation-view";
import { Button } from "@/components/ui/button";
import { narrowShift } from "@/features/shift/lib/shift-reconciliation";
import { messageForError } from "@/lib/error-messages";
import { ApiError } from "@/lib/unwrap";

function loadErrorMessage(error: unknown): string {
  if (!error) return "Đã xảy ra lỗi kết nối";
  if (error instanceof ApiError) return messageForError(error);
  if (error instanceof Error && error.message) return error.message;
  return "Đã xảy ra lỗi kết nối";
}

export function ShiftView() {
  const { data: rawShift, isLoading, isError, error, refetch } = useCurrentShift();
  const [openShiftModalOpen, setOpenShiftModalOpen] = useState(false);
  const [lastClosedShiftId, setLastClosedShiftId] = useState<string | null>(null);

  if (isLoading) {
    return (
      <div className="flex flex-col items-center justify-center p-12 min-h-[60vh] gap-4">
        <h1 className="sr-only">Ca làm việc</h1>
        <div className="w-12 h-12 rounded-2xl bg-primary-soft text-primary flex items-center justify-center animate-pulse">
          <Clock className="w-6 h-6 animate-spin" />
        </div>
        <p className="text-sm text-muted-foreground font-medium">Đang tải thông tin ca làm việc...</p>
      </div>
    );
  }

  if (isError && rawShift === undefined) {
    return (
      <div className="flex flex-col items-center justify-center p-8 max-w-md mx-auto min-h-[60vh] text-center gap-4">
        <div className="w-12 h-12 rounded-2xl bg-destructive-soft text-destructive flex items-center justify-center">
          <AlertCircle className="w-6 h-6" />
        </div>
        <div className="space-y-1">
          <h1 className="text-base font-bold text-foreground">Không thể tải thông tin ca</h1>
          <p className="text-xs text-muted-foreground">{loadErrorMessage(error)}</p>
        </div>
        <Button type="button" variant="outline" onClick={() => refetch()} className="rounded-xl h-12 min-h-[48px]">
          <RefreshCw className="w-4 h-4 mr-2" />
          Thử lại
        </Button>
      </div>
    );
  }

  const shift = narrowShift(rawShift);
  const showClosedBanner = Boolean(lastClosedShiftId) && !shift;

  return (
    <div className="min-h-full pb-12">
      <h1 className="sr-only">Ca làm việc</h1>
      {showClosedBanner && lastClosedShiftId && (
        <div
          role="status"
          className="mx-auto mt-4 flex max-w-3xl flex-col gap-3 rounded-2xl border border-success/30 bg-success-soft px-4 py-3 text-success sm:mx-6 sm:flex-row sm:items-center sm:justify-between lg:mx-auto"
        >
          <div className="flex items-center gap-2.5 text-sm font-bold">
            <CheckCircle2 aria-hidden className="h-5 w-5 shrink-0" />
            <span>Ca làm việc đã đóng thành công</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <PrintHandoverButton shiftId={lastClosedShiftId} compact />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Đóng thông báo"
              onClick={() => setLastClosedShiftId(null)}
              className="h-12 w-12 min-h-[48px] min-w-[48px] rounded-xl text-success hover:bg-success/10 hover:text-success"
            >
              <X aria-hidden className="h-4 w-4" />
            </Button>
          </div>
        </div>
      )}
      {/* State Router */}
      {!shift ? (
        <>
          <NoActiveShiftView onOpen={() => setOpenShiftModalOpen(true)} />
          <OpenShiftDialog
            isOpen={openShiftModalOpen}
            onClose={() => setOpenShiftModalOpen(false)}
          />
        </>
      ) : shift.state === "OPEN" ? (
        <OpenShiftDashboard shift={shift} />
      ) : (
        <ClosingReconciliationView
          shift={shift}
          onClosed={(id) => setLastClosedShiftId(id)}
        />
      )}
    </div>
  );
}
