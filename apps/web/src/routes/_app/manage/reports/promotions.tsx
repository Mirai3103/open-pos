import { createFileRoute } from "@tanstack/react-router";
import { PromotionsReportView } from "@/features/reports/components/promotions-report-view";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports/promotions")({
  beforeLoad: () => requireCapability("reports.view"),
  component: PromotionsReportView,
});
