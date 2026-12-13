import { createFileRoute } from "@tanstack/react-router";
import { HistoryLayout } from "@/features/history/components/history-layout";
import { requireAnyCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/history")({
  beforeLoad: () => requireAnyCapability(["sales.operate"]),
  // Task 7's detail sheet reads the selected sale from here.
  validateSearch: (search: Record<string, unknown>) => ({
    sale: typeof search.sale === "string" ? search.sale : undefined,
  }),
  component: HistoryLayout,
});
