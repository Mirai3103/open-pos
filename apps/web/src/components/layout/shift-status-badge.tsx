import { useCurrentShift } from "@/features/shift";
import { shiftStatusLabel } from "./header-controls";

/** "Đã mở ca" in the header. Mount only for sessions that can sell. */
export function ShiftStatusBadge() {
  const { data, isLoading, isError } = useCurrentShift();
  const label = shiftStatusLabel(data, isLoading, isError);
  if (!label) return null;

  return (
    <div
      title={label}
      className={`flex h-11 shrink-0 items-center gap-2 rounded-xl border px-3 text-xs font-semibold ${
        data?.state === "OPEN"
          ? "border-success/30 bg-success-soft text-success"
          : "border-warning/30 bg-warning-soft text-warning"
      }`}
    >
      <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-current" />
      <span className="sr-only min-[1366px]:not-sr-only">{label}</span>
    </div>
  );
}
