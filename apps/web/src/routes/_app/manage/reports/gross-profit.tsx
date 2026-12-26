import { createFileRoute } from "@tanstack/react-router";
import { GrossProfitReportView } from "@/features/inventory-reports/components/gross-profit-report-view";
import { requireStoreFeature } from "@/features/store-features/api/use-store-features";
import { StoreFeatureGate } from "@/features/store-features/components/store-feature-gate";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/reports/gross-profit")({
  beforeLoad: async () => {
    requireCapability("inventory.view_costs");
    await requireStoreFeature(INVENTORY_FEATURE);
  },
  component: () => (
    <StoreFeatureGate featureKey={INVENTORY_FEATURE}>
      <GrossProfitReportView />
    </StoreFeatureGate>
  ),
});
