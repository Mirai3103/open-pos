import { createFileRoute } from "@tanstack/react-router";
import { ShiftsView } from "@/features/reports/components/shifts-view";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports/shifts")({
  beforeLoad: () => requireCapability("reports.view"),
  component: ShiftsView,
});
