import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { sessionTableLabel } from "./dine-in";
import type { CancelAction } from "./session-actions";

/** What the confirm asks and what its button says, for each cancel action. */
export function confirmCopyFor(
  action: NonNullable<CancelAction>,
  session: SalesServiceSessionResponse | null,
): { title: string; confirmLabel: string } {
  switch (action) {
    case "abandon-takeaway":
      return { title: `Hủy đơn #${session?.service_number ?? ""}?`, confirmLabel: "Hủy đơn" };
    case "clear-draft":
      return { title: "Xóa các món đang soạn?", confirmLabel: "Xóa món" };
    case "abandon-table":
      return { title: `Hủy ${sessionTableLabel(session)}? Bàn sẽ được trả trống.`, confirmLabel: "Hủy bàn" };
  }
}
