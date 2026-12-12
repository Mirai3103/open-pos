import { createFileRoute } from "@tanstack/react-router";
import { BatchProductionButton } from "@/features/inventory/components/batch-production-dialog";
import { KdsView } from "@/features/kds/components/kds-view";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/kds")({
  beforeLoad: () => requireCapability("preparation.operate"),
  component: () => <KdsView headerActions={<BatchProductionButton />} />,
});
