import { createFileRoute } from "@tanstack/react-router";
import { requireCapability } from "@/lib/guards";

export const Route = createFileRoute("/_app/orders")({
  beforeLoad: () => requireCapability("sales.operate"),
  component: OrdersRouteStub,
});

function OrdersRouteStub() {
  return (
    <div className="flex h-full items-center justify-center p-6 text-sm text-muted-foreground">
      Đang tải màn hình Đơn đang chờ...
    </div>
  );
}
