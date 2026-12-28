import { createFileRoute } from "@tanstack/react-router";
import { BatchProductionButton } from "@/features/inventory/components/batch-production-dialog";
import { KdsView } from "@/features/kds/components/kds-view";
import { requireKdsFeature } from "@/features/store-features/api/use-store-features";
import { StoreFeatureGate } from "@/features/store-features/components/store-feature-gate";
import { KDS_FEATURE, kdsDisabledRedirectTarget } from "@/features/store-features/lib/store-features";
import { requireCapability } from "@/lib/guards";
import { useSessionStore } from "@/stores/use-session-store";

function KdsRoute() {
  const capabilities = useSessionStore((s) => s.capabilities);
  return (
    <StoreFeatureGate
      featureKey={KDS_FEATURE}
      defaultEnabled
      redirectTo={kdsDisabledRedirectTarget(capabilities)}
    >
      <KdsView headerActions={<BatchProductionButton />} />
    </StoreFeatureGate>
  );
}

export const Route = createFileRoute("/_app/kds")({
  beforeLoad: async () => {
    requireCapability("preparation.operate");
    await requireKdsFeature();
  },
  component: KdsRoute,
});
