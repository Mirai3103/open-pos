import { createFileRoute } from "@tanstack/react-router";
import { BatchProductionButton } from "@/features/inventory/components/batch-production-dialog";
import { PendingOrdersView } from "@/features/pending-orders/components/pending-orders-view";
import { useKdsEnabled } from "@/features/store-features/api/use-store-features";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/orders")({
  beforeLoad: () => requireCapability("sales.operate"),
  component: OrdersPage,
});

function OrdersPage() {
  const kdsEnabled = useKdsEnabled();
  return (
    <PendingOrdersView
      headerActions={!kdsEnabled ? <BatchProductionButton /> : undefined}
    />
  );
}
