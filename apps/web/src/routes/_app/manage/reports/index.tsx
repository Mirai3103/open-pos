import { createFileRoute } from "@tanstack/react-router";
import { OverviewView } from "@/features/reports/components/overview-view";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports/")({
  beforeLoad: () => requireCapability("reports.view"),
  component: OverviewView,
});
