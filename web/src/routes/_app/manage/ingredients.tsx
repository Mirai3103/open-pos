import { createFileRoute } from "@tanstack/react-router";
import { IngredientsView } from "@/features/inventory/components/ingredients-view";
import { requireStoreFeature } from "@/features/store-features/api/use-store-features";
import { StoreFeatureGate } from "@/features/store-features/components/store-feature-gate";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/ingredients")({
  beforeLoad: async () => {
    requireCapability("inventory.administer");
    await requireStoreFeature(INVENTORY_FEATURE);
  },
  component: () => (
    <StoreFeatureGate featureKey={INVENTORY_FEATURE}>
      <IngredientsView />
    </StoreFeatureGate>
  ),
});
