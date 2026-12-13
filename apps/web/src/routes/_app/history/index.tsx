import { createFileRoute } from "@tanstack/react-router";
import { SalesHistoryTab } from "@/features/history/components/sales-history-tab";

export const Route = createFileRoute("/_app/history/")({
  component: SalesHistoryTab,
});
