import { Outlet, createFileRoute } from "@tanstack/react-router";
import { validateReportSearch } from "@/features/reports/lib/period";
import { requireAnyCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports")({
  beforeLoad: () => requireAnyCapability(["reports.view", "inventory.view_costs"]),
  validateSearch: validateReportSearch,
  component: () => <Outlet />,
});
