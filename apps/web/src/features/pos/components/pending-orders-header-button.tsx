import { usePendingOrders } from "../hooks/use-pending-orders";
import { PendingOrdersButton } from "./pending-orders-drawer";

/** "Đơn chờ" in the POS header; the drawer itself is rendered by PosView. */
export function PendingOrdersHeaderButton() {
  const pending = usePendingOrders();
  return <PendingOrdersButton count={pending.orders.length} readyCount={pending.readyCount} onClick={pending.open} />;
}
