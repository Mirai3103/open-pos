import { createFileRoute, redirect } from "@tanstack/react-router";
import { RecipesRouteView } from "@/features/inventory/components/recipes-view";
import { parseRecipesView, type RecipesViewKey } from "@/features/inventory/lib/recipes-view";
import { requireStoreFeature } from "@/features/store-features/api/use-store-features";
import { StoreFeatureGate } from "@/features/store-features/components/store-feature-gate";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/manage/recipes")({
  validateSearch: (search: Record<string, unknown>): { view?: RecipesViewKey } => ({
    view: parseRecipesView(search.view),
  }),
  beforeLoad: async ({ search }) => {
    requireCapability("inventory.view_costs");
    await requireStoreFeature(INVENTORY_FEATURE);
    if (search.view === "report") {
      throw redirect({ to: "/manage/reports/gross-profit" });
    }
  },
  component: () => (
    <StoreFeatureGate featureKey={INVENTORY_FEATURE}>
      <RecipesRouteView />
    </StoreFeatureGate>
  ),
});
