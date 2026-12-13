import type { ReactElement } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { SalesHistoryTab } from "@/features/history/components/sales-history-tab";
import { SaleDetailSheet } from "@/features/history/components/sale-detail-sheet";
import { useSessionStore } from "@/stores/use-session-store";

function HistoryIndex(): ReactElement {
  const { sale } = Route.useSearch();
  const navigate = useNavigate();
  const capabilities = useSessionStore((state) => state.capabilities);

  return (
    <>
      <SalesHistoryTab />
      <SaleDetailSheet
        saleId={sale}
        onClose={() => void navigate({ to: "/history", search: { sale: undefined } })}
        canInspectAudit={capabilities.includes("audit.inspect")}
        onOpenAudit={(session, number) =>
          void navigate({ to: "/history/audit", search: { sale: undefined, session, number } })
        }
      />
    </>
  );
}

export const Route = createFileRoute("/_app/history/")({
  component: HistoryIndex,
});
