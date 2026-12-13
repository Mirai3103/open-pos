import type { ReactElement } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { AuditTab } from "@/features/history/components/audit-tab";
import { requireAnyCapability } from "@/lib/guards";

function AuditHistory(): ReactElement {
  const { session, number } = Route.useSearch();
  const navigate = useNavigate();

  return (
    <AuditTab
      sessionId={session}
      sessionNumber={number}
      onClearSession={() =>
        void navigate({
          to: "/history/audit",
          search: { sale: undefined, session: undefined, number: undefined },
        })
      }
    />
  );
}

export const Route = createFileRoute("/_app/history/audit")({
  beforeLoad: () => requireAnyCapability(["audit.inspect"]),
  // The sale detail sheet links here with the Session it belongs to; `number`
  // only labels the removable chip.
  validateSearch: (search: Record<string, unknown>): { session?: string; number?: string } => ({
    session: typeof search.session === "string" ? search.session : undefined,
    number: typeof search.number === "string" ? search.number : undefined,
  }),
  component: AuditHistory,
});
