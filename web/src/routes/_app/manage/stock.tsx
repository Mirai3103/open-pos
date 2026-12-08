import { createFileRoute } from "@tanstack/react-router";
import { StockRouteView } from "@/features/inventory/components/stock-view";
import { parseStockView, type StockViewKey } from "@/features/inventory/lib/stock-view";
import { requireStoreFeature } from "@/features/store-features/api/use-store-features";
import { StoreFeatureGate } from "@/features/store-features/components/store-feature-gate";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/stock")({
  validateSearch: (search: Record<string, unknown>): { view?: StockViewKey } => ({
    view: parseStockView(search.view),
  }),
  beforeLoad: async () => {
    requireCapability("inventory.administer");
    await requireStoreFeature(INVENTORY_FEATURE);
  },
  component: () => (
    <StoreFeatureGate featureKey={INVENTORY_FEATURE}>
      <StockRouteView />
    </StoreFeatureGate>
  ),
});
