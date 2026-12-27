import { describe, expect, it, mock } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { autoPrintConfirmedGuestOrder } from "./use-guest-inbox";

const sampleSession: SalesServiceSessionResponse = {
  id: "sess-1",
  service_number: "018",
  service_mode: "DINE_IN",
  state: "ACTIVE",
  tables: [{ id: "t-1", name: "Bàn 02" }],
  orders: [{ id: "order-9" }],
};

describe("autoPrintConfirmedGuestOrder", () => {
  it("fetches the confirmed session and triggers autoPrintAfterSubmit when kitchen auto-print is enabled", async () => {
    const fetchSession = mock(async () => sampleSession);
    const autoPrintAfterSubmit = mock(async () => ({
      printed: true,
      count: 1,
      kind: "kitchen" as const,
    }));

    await autoPrintConfirmedGuestOrder(
      { service_session_id: "sess-1", order_id: "order-9" },
      {
        kitchenAutoPrint: "kitchen",
        operationalPrint: {
          canPrintKitchen: true,
          canPrintLabels: false,
          autoPrintAfterSubmit,
        },
        fetchSession,
      },
    );

    expect(fetchSession).toHaveBeenCalledWith("sess-1");
    expect(autoPrintAfterSubmit).toHaveBeenCalledWith(sampleSession, "order-9");
  });

  it("triggers autoPrintAfterSubmit when label auto-print is enabled", async () => {
    const fetchSession = mock(async () => sampleSession);
    const autoPrintAfterSubmit = mock(async () => ({
      printed: true,
      count: 2,
      kind: "label" as const,
    }));

    await autoPrintConfirmedGuestOrder(
      { service_session_id: "sess-1", order_id: "order-9" },
      {
        kitchenAutoPrint: "label",
        operationalPrint: {
          canPrintKitchen: false,
          canPrintLabels: true,
          autoPrintAfterSubmit,
        },
        fetchSession,
      },
    );

    expect(fetchSession).toHaveBeenCalledTimes(1);
    expect(autoPrintAfterSubmit).toHaveBeenCalledWith(sampleSession, "order-9");
  });

  it("does not fetch the session when auto-print is off or the corresponding store feature is disabled", async () => {
    const fetchSession = mock(async () => sampleSession);
    const autoPrintAfterSubmit = mock(async () => ({ printed: false, count: 0 }));

    await autoPrintConfirmedGuestOrder(
      { service_session_id: "sess-1", order_id: "order-9" },
      {
        kitchenAutoPrint: "off",
        operationalPrint: {
          canPrintKitchen: true,
          canPrintLabels: true,
          autoPrintAfterSubmit,
        },
        fetchSession,
      },
    );

    await autoPrintConfirmedGuestOrder(
      { service_session_id: "sess-1", order_id: "order-9" },
      {
        kitchenAutoPrint: "kitchen",
        operationalPrint: {
          canPrintKitchen: false,
          canPrintLabels: true,
          autoPrintAfterSubmit,
        },
        fetchSession,
      },
    );

    expect(fetchSession).not.toHaveBeenCalled();
    expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
  });

  it("swallows session fetch failures so guest order confirmation never fails", async () => {
    const fetchSession = mock(async () => {
      throw new Error("network error");
    });
    const autoPrintAfterSubmit = mock(async () => ({ printed: false, count: 0 }));

    await expect(
      autoPrintConfirmedGuestOrder(
        { service_session_id: "sess-1", order_id: "order-9" },
        {
          kitchenAutoPrint: "kitchen",
          operationalPrint: {
            canPrintKitchen: true,
            canPrintLabels: false,
            autoPrintAfterSubmit,
          },
          fetchSession,
        },
      ),
    ).resolves.toBeUndefined();

    expect(autoPrintAfterSubmit).not.toHaveBeenCalled();
  });
});
