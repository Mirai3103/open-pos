import type { SalesServiceSessionResponse } from "@/api/generated/models";

export interface UnassignedOrder {
  sessionId: string;
  serviceNumber: string;
  minutes: number;
}

/**
 * Active dine-in Sessions with no Table assigned, oldest first.
 */
export function unassignedOrders(
  sessions: SalesServiceSessionResponse[] | null | undefined,
  nowMs: number,
): UnassignedOrder[] {
  return (sessions ?? [])
    .filter(
      (s): s is SalesServiceSessionResponse & { id: string } =>
        Boolean(s.id) &&
        s.state === "ACTIVE" &&
        s.service_mode === "DINE_IN" &&
        (s.tables?.length ?? 0) === 0,
    )
    .slice()
    .sort((a, b) => {
      const ta = a.created_at ? Date.parse(a.created_at) : 0;
      const tb = b.created_at ? Date.parse(b.created_at) : 0;
      return ta - tb;
    })
    .map((s) => {
      const at = s.created_at ? Date.parse(s.created_at) : Number.NaN;
      const minutes = Number.isNaN(at) ? 0 : Math.max(0, Math.floor((nowMs - at) / 60_000));
      return {
        sessionId: s.id,
        serviceNumber: s.service_number ?? "",
        minutes,
      };
    });
}
