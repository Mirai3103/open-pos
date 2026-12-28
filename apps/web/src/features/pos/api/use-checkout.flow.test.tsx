import { afterEach, describe, expect, it } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { InternalAxiosRequestConfig } from "axios";
import { renderToStaticMarkup } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { createCustomerBillPrintController } from "@/features/printing/use-customer-bill-print";
import { axiosInstance } from "@/lib/api-client";
import type { PrintDocument } from "@/lib/printing/types";
import type { PosPhase } from "../lib/phase";
import { useCheckoutFlow, type CheckoutFlow, type CheckoutFlowOptions } from "./use-checkout";

/**
 * The whole takeaway checkout, from the hook to the print transport: what is
 * sent to the server and how many print batches leave the terminal.
 */

const originalAdapter = axiosInstance.defaults.adapter;
afterEach(() => {
  axiosInstance.defaults.adapter = originalAdapter;
});

type Check = NonNullable<SalesServiceSessionResponse["checks"]>[number];

function sessionWith(check: Check, extra: Partial<SalesServiceSessionResponse> = {}): SalesServiceSessionResponse {
  return { id: "s1", service_number: "007", service_mode: "TAKEAWAY", checks: [check], ...extra };
}

function makeCheck(total: number, state: "OPEN" | "SETTLED", paid?: "CASH" | "MANUAL_QR"): Check {
  return {
    id: "c1",
    state,
    base_charge_vnd: total || 50_000,
    charge_vnd: total,
    balance_vnd: state === "OPEN" ? total : 0,
    allocations: [
      {
        id: "a1",
        name: "Cà phê",
        allocated_quantity: 1,
        committed_quantity: 1,
        committed_total_vnd: total || 50_000,
        amount_vnd: total || 50_000,
        submitted: false,
      },
    ],
    payments: paid ? [{ id: "p1", method: paid, applied_amount_vnd: total }] : [],
  };
}

interface Scenario {
  method: "CASH" | "QR";
  totalVnd: number;
  submitOk: boolean;
  autoPrint: boolean;
}

async function runScenario({ method, totalVnd, submitOk, autoPrint }: Scenario) {
  const calls: string[] = [];
  const batches: PrintDocument["kind"][][] = [];
  const committed = sessionWith(makeCheck(totalVnd, totalVnd === 0 ? "SETTLED" : "OPEN"));
  const paid = sessionWith(makeCheck(totalVnd, "SETTLED", method === "CASH" ? "CASH" : "MANUAL_QR"));

  axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
    const url = config.url ?? "";
    const reply = (data: unknown) => ({
      data: { success: true, data },
      status: 200,
      statusText: "OK",
      headers: {},
      config,
    });
    if (url.endsWith("/draft/commit")) {
      calls.push("commit");
      return reply(committed);
    }
    if (url.includes("/payments/")) {
      calls.push("pay");
      return reply(paid);
    }
    if (url.endsWith("/submit")) {
      calls.push("submit");
      if (!submitOk) {
        throw {
          isAxiosError: true,
          config,
          response: { status: 422, data: { success: false, error: { code: "X", message: "lỗi" } } },
        };
      }
      const settled = totalVnd === 0 ? committed : paid;
      return reply({
        ...settled,
        orders: [{ id: "o1", items: [{ id: "oi1" }] }],
        preparation_units: [{ id: "u1", order_item_id: "oi1", item_name: "Cà phê", state: "QUEUED" }],
      });
    }
    return reply(committed);
  };

  const printSubmitted = async () => {
    batches.push(["kitchen_ticket"]);
    return { printed: true, count: 1, kind: "kitchen" as const };
  };
  const controller = createCustomerBillPrintController({
    storeProfile: null,
    receiptAutoPrint: autoPrint,
    receiptPaper: "80mm",
    receiptShowQr: false,
    canPrintKitchen: true,
    splitByStation: false,
    stationOrder: [],
    kitchenAutoPrint: "kitchen",
    kitchenPaper: "80mm",
    defaultActorName: "Thu ngân",
    printBatch: async (docs) => void batches.push(docs.map((doc) => doc.kind)),
    autoPrintAfterSubmit: printSubmitted,
  });

  // Qr confirm starts from an already committed Check; everything else drafts.
  const confirmsQr = method === "QR" && totalVnd > 0;
  const phase: PosPhase = confirmsQr ? "AWAITING_PAYMENT" : "DRAFTING";
  const printing: Promise<unknown>[] = [];
  const options: CheckoutFlowOptions = {
    activeSessionId: "s1",
    session: confirmsQr
      ? committed
      : {
          id: "s1",
          service_mode: "TAKEAWAY",
          // The estimate the cashier saw, matching what Commit will charge.
          draft: { items: [], estimate: { added_charge_vnd: totalVnd } },
        },
    phase,
    isShiftOpen: true,
    draftItemCount: 1,
    clearSession: () => {},
    onDraftError: () => {},
    // As pos-view wires them.
    onSubmitted: () => void printing.push(printSubmitted()),
    onCheckoutSettled: (outcome) =>
      void printing.push(
        controller.autoPrintAfterPayment({ ...outcome, serviceMode: "TAKEAWAY" }),
      ),
  };

  const rendered: CheckoutFlow[] = [];
  function Probe() {
    rendered.push(useCheckoutFlow(options));
    return null;
  }
  renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <Probe />
    </QueryClientProvider>,
  );

  const flow = rendered[0]!;
  if (method === "CASH") await flow.confirmPayment(totalVnd);
  else if (confirmsQr) await flow.confirmQrPayment();
  else await flow.prepareQr();
  await Promise.all(printing);

  return { calls, batches };
}

describe("takeaway checkout calls", () => {
  const bills = [
    { name: "cash", method: "CASH", totalVnd: 162_000, before: ["commit", "pay"] },
    { name: "QR confirm", method: "QR", totalVnd: 162_000, before: ["pay"] },
    { name: "0 ₫ cash tab", method: "CASH", totalVnd: 0, before: ["commit"] },
    { name: "0 ₫ QR tab", method: "QR", totalVnd: 0, before: ["commit"] },
  ] as const;

  for (const bill of bills) {
    for (const submitOk of [true, false]) {
      for (const autoPrint of [true, false]) {
        it(`${bill.name}, submit ${submitOk ? "succeeds" : "fails"}, auto-print ${autoPrint ? "on" : "off"}`, async () => {
          const { calls, batches } = await runScenario({ ...bill, submitOk, autoPrint });

          expect(calls).toEqual([...bill.before, "submit"]);
          const expected = autoPrint
            ? [submitOk ? ["payment_receipt", "kitchen_ticket"] : ["payment_receipt"]]
            : submitOk
              ? [["kitchen_ticket"]]
              : [];
          expect(batches).toEqual(expected);
        });
      }
    }
  }
});

describe("DISCOUNT_ZERO_UNCONFIRMED commit confirmation", () => {
  it("resends commit with confirm_zero: true and a NEW request_id after confirmation", async () => {
    const commitBodies: Array<{ request_id?: string; confirm_zero?: boolean }> = [];
    const committed = sessionWith(makeCheck(0, "SETTLED"));

    axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      const url = config.url ?? "";
      const body = typeof config.data === "string" ? JSON.parse(config.data) : (config.data ?? {});
      const reply = (data: unknown) => ({
        data: { success: true, data },
        status: 200,
        statusText: "OK",
        headers: {},
        config,
      });
      if (url.endsWith("/draft/commit")) {
        commitBodies.push(body);
        if (!body.confirm_zero) {
          throw {
            isAxiosError: true,
            config,
            response: {
              status: 409,
              data: {
                success: false,
                error: { code: "DISCOUNT_ZERO_UNCONFIRMED", message: "confirm zero" },
              },
            },
          };
        }
        return reply(committed);
      }
      if (url.endsWith("/submit")) {
        return reply({
          ...committed,
          orders: [{ id: "o1", items: [{ id: "oi1" }] }],
          preparation_units: [{ id: "u1", order_item_id: "oi1", item_name: "Cà phê", state: "QUEUED" }],
        });
      }
      return reply(committed);
    };

    const rendered: CheckoutFlow[] = [];
    const options: CheckoutFlowOptions = {
      activeSessionId: "s1",
      session: {
        id: "s1",
        service_mode: "TAKEAWAY",
        draft: {
          items: [{ id: "i1", price_vnd: 50_000, quantity: 1 }],
          estimate: { draft_subtotal_vnd: 50_000, added_charge_vnd: 0, check_charge_vnd: 0 },
        },
      },
      phase: "DRAFTING",
      isShiftOpen: true,
      draftItemCount: 1,
      clearSession: () => {},
      onDraftError: () => {},
    };
    function Probe() {
      rendered.push(useCheckoutFlow(options));
      return null;
    }
    renderToStaticMarkup(
      <QueryClientProvider client={new QueryClient()}>
        <Probe />
      </QueryClientProvider>,
    );

    const flow = rendered[0]!;
    await flow.confirmPayment(0);
    expect(commitBodies).toHaveLength(1);
    expect(commitBodies[0]?.confirm_zero).toBeUndefined();
    expect(commitBodies[0]?.request_id).toBeTruthy();

    await flow.confirmZeroCommit();
    expect(commitBodies).toHaveLength(2);
    expect(commitBodies[1]?.confirm_zero).toBe(true);
    expect(commitBodies[1]?.request_id).toBeTruthy();
    expect(commitBodies[1]?.request_id).not.toBe(commitBodies[0]?.request_id);
  });
});
