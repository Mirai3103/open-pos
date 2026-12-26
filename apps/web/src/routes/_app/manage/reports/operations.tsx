import { createFileRoute } from "@tanstack/react-router";
import { OperationsView } from "@/features/reports/components/operations-view";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports/operations")({
  beforeLoad: () => requireCapability("reports.view"),
  component: OperationsView,
});
