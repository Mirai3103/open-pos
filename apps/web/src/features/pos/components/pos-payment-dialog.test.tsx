import { afterEach, describe, expect, it, mock, spyOn } from "bun:test";
import { renderToString } from "react-dom/server";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import * as reactHotkeysHook from "react-hotkeys-hook";

mock.module("@tanstack/react-router", () => ({
  Link: ({ children }: { children?: React.ReactNode }) => <a>{children}</a>,
}));

import { PosPaymentDialog, type PosPaymentDialogProps } from "./pos-payment-dialog";

const capturedEnabled: Array<boolean | undefined> = [];
let hotkeysSpy: ReturnType<typeof spyOn<typeof reactHotkeysHook, "useHotkeys">> | null = null;

afterEach(() => {
  hotkeysSpy?.mockRestore();
  hotkeysSpy = null;
  capturedEnabled.length = 0;
});

const checkout = {
  isPaymentOpen: true,
  isPaying: true,
  paymentError: null,
  changeDueVnd: null,
  paidMethod: null,
  paidAmountVnd: null,
  submitStatus: "idle",
  submitError: null,
  zeroConfirm: null,
} as unknown as PosPaymentDialogProps["checkout"];

function render(
  phase: PosPaymentDialogProps["phase"],
  session: PosPaymentDialogProps["session"],
  overrides?: {
    isDineIn?: boolean;
    checkout?: PosPaymentDialogProps["checkout"];
    dineIn?: PosPaymentDialogProps["dineIn"];
  },
) {
  return renderToString(
    <QueryClientProvider client={new QueryClient()}>
      <PosPaymentDialog
        session={session}
        phase={phase}
        isDineIn={overrides?.isDineIn ?? false}
        checkout={overrides?.checkout ?? checkout}
        dineIn={overrides?.dineIn ?? ({} as PosPaymentDialogProps["dineIn"])}
      />
    </QueryClientProvider>,
  );
}

describe("PosPaymentDialog zero-bill state", () => {
  it("shows for a draft the server estimates at 0 ₫", () => {
    const html = render("DRAFTING", {
      draft: { items: [], estimate: { added_charge_vnd: 0 } },
    });
    expect(html).toContain("không cần thu tiền");
  });

  it("never shows after a payment, while the submit is still to run", () => {
    const html = render("AWAITING_SUBMIT", { checks: [{ id: "c1", state: "SETTLED", balance_vnd: 0 }] });
    expect(html).not.toContain("không cần thu tiền");
    expect(html).not.toContain("Chốt &amp; gửi bếp");
  });
});

describe("PosPaymentDialog hotkey suppression", () => {
  it("disables PaymentDialog keypad hotkeys while takeaway zeroConfirm dialog is open", () => {
    hotkeysSpy = spyOn(reactHotkeysHook, "useHotkeys").mockImplementation(
      (_keys, _cb, options?: { enabled?: boolean }) => {
        capturedEnabled.push(options?.enabled);
      },
    );

    render("DRAFTING", { draft: { items: [], estimate: { added_charge_vnd: 0 } } }, {
      checkout: { ...checkout, zeroConfirm: { discountAmountVnd: 50_000 } } as unknown as PosPaymentDialogProps["checkout"],
    });
    expect(capturedEnabled.length).toBe(5);
    expect(capturedEnabled.every((enabled) => enabled === false)).toBe(true);

    capturedEnabled.length = 0;
    render("DRAFTING", { draft: { items: [], estimate: { added_charge_vnd: 0 } } }, {
      checkout: { ...checkout, zeroConfirm: null } as unknown as PosPaymentDialogProps["checkout"],
    });
    expect(capturedEnabled.length).toBe(5);
    expect(capturedEnabled.every((enabled) => enabled === true)).toBe(true);
  });

  it("disables PaymentDialog keypad hotkeys while dine-in zeroConfirm dialog is open", () => {
    hotkeysSpy = spyOn(reactHotkeysHook, "useHotkeys").mockImplementation(
      (_keys, _cb, options?: { enabled?: boolean }) => {
        capturedEnabled.push(options?.enabled);
      },
    );

    const dineIn = {
      isPaymentOpen: true,
      isPaying: false,
      paymentError: null,
      changeDueVnd: null,
      paymentTotalVnd: 50_000,
      paidMethod: null,
      zeroConfirm: { discountAmountVnd: 50_000 },
      closePaymentDialog: () => {},
      confirmPayment: async () => {},
      confirmQrPayment: async () => {},
      finishPayment: () => {},
    } as unknown as PosPaymentDialogProps["dineIn"];

    render("AWAITING_PAYMENT", { checks: [{ id: "c1", state: "OPEN", balance_vnd: 50_000 }] }, {
      isDineIn: true,
      dineIn,
    });
    expect(capturedEnabled.length).toBe(5);
    expect(capturedEnabled.every((enabled) => enabled === false)).toBe(true);
  });
});
