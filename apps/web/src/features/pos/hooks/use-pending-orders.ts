import { create } from "zustand";
import { messageForError } from "@/lib/error-messages";
import { useActiveSessions } from "../api/use-pos";
import { countReadyToClose, toPendingOrders, type PendingOrder } from "../lib/pending-orders";

export interface PendingOrders {
  isOpen: boolean;
  open: () => void;
  close: () => void;
  toggle: () => void;
  orders: PendingOrder[];
  readyCount: number;
  isLoading: boolean;
  errorMessage: string | null;
  /** When the list was last fetched; ages are measured against it. */
  nowMs: number;
  retry: () => void;
}

/** Shared so the header button and PosView's drawer agree on whether it is open. */
export const usePendingDrawerStore = create<{
  isOpen: boolean;
  setOpen: (isOpen: boolean) => void;
  toggle: () => void;
}>((set) => ({
  isOpen: false,
  setOpen: (isOpen) => set({ isOpen }),
  toggle: () => set((state) => ({ isOpen: !state.isOpen })),
}));

/**
 * The "Đơn đang chờ" drawer: whether it is open, and the active Sessions it
 * lists (polled faster while the cashier is looking at it).
 */
export function usePendingOrders(): PendingOrders {
  const isOpen = usePendingDrawerStore((s) => s.isOpen);
  const setOpen = usePendingDrawerStore((s) => s.setOpen);
  const toggle = usePendingDrawerStore((s) => s.toggle);
  const activeSessions = useActiveSessions(isOpen);
  const orders = toPendingOrders(activeSessions.data);

  return {
    isOpen,
    open: () => setOpen(true),
    close: () => setOpen(false),
    toggle,
    orders,
    readyCount: countReadyToClose(orders),
    isLoading: activeSessions.isLoading,
    errorMessage: activeSessions.isError ? messageForError(activeSessions.error) : null,
    nowMs: activeSessions.dataUpdatedAt,
    retry: () => void activeSessions.refetch(),
  };
}
