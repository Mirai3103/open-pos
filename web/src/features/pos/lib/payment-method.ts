import { create } from "zustand";

export type PaymentMethod = "CASH" | "MANUAL_QR";

/**
 * The tab the payment dialog opens on, chosen on the draft panel. Kept for
 * the terminal's session in memory; the dialog can still switch.
 */
export const usePaymentMethodStore = create<{ method: PaymentMethod; setMethod: (method: PaymentMethod) => void }>()(
  (set) => ({
    method: "CASH",
    setMethod: (method) => set({ method }),
  }),
);
