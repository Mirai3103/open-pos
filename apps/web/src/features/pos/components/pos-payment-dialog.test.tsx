import { describe, expect, it, mock } from "bun:test";
import { renderToString } from "react-dom/server";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

mock.module("@tanstack/react-router", () => ({
  Link: ({ children }: { children?: React.ReactNode }) => <a>{children}</a>,
}));

import { PosPaymentDialog, type PosPaymentDialogProps } from "./pos-payment-dialog";

const checkout = {
  isPaymentOpen: true,
  isPaying: true,
  paymentError: null,
  changeDueVnd: null,
  paidMethod: null,
  paidAmountVnd: null,
  submitStatus: "idle",
  submitError: null,
} as unknown as PosPaymentDialogProps["checkout"];

function render(phase: PosPaymentDialogProps["phase"], session: PosPaymentDialogProps["session"]) {
  return renderToString(
    <QueryClientProvider client={new QueryClient()}>
      <PosPaymentDialog
        session={session}
        phase={phase}
        isDineIn={false}
        checkout={checkout}
        dineIn={{} as PosPaymentDialogProps["dineIn"]}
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
