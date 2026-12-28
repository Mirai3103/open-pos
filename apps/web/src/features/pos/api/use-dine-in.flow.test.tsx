import { afterEach, describe, expect, it } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { InternalAxiosRequestConfig } from "axios";
import { renderToStaticMarkup } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { axiosInstance } from "@/lib/api-client";
import { deriveDineInStatus } from "../lib/dine-in";
import { useDineInFlow, type DineInFlow } from "./use-dine-in";

const originalAdapter = axiosInstance.defaults.adapter;
afterEach(() => {
  axiosInstance.defaults.adapter = originalAdapter;
});

describe("useDineInFlow DISCOUNT_ZERO_UNCONFIRMED sendToBar confirmation", () => {
  it("resends commit with confirm_zero: true and a NEW request_id after confirmZeroSend", async () => {
    const commitBodies: Array<{ request_id?: string; confirm_zero?: boolean }> = [];
    const calls: string[] = [];

    const session: SalesServiceSessionResponse = {
      id: "s1",
      service_number: "012",
      service_mode: "DINE_IN",
      state: "ACTIVE",
      tables: [{ id: "t1", name: "Bàn 1" }],
      draft: {
        state: "EDITABLE",
        items: [{ id: "i1", price_vnd: 50_000, quantity: 1 }],
        estimate: { draft_subtotal_vnd: 50_000, added_charge_vnd: 0, check_charge_vnd: 0 },
      },
      checks: [],
      orders: [],
      preparation_units: [],
    };
    const committed: SalesServiceSessionResponse = {
      ...session,
      draft: null,
      checks: [
        {
          id: "c1",
          state: "SETTLED",
          base_charge_vnd: 50_000,
          discount_vnd: 50_000,
          charge_vnd: 0,
          balance_vnd: 0,
          allocations: [{ id: "a1", committed_item_id: "ci1", amount_vnd: 50_000, submitted: false }],
        },
      ],
    };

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
        calls.push("commit");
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
        calls.push("submit");
        return reply({
          ...committed,
          orders: [{ id: "o1", items: [{ id: "oi1" }] }],
          preparation_units: [{ id: "u1", order_item_id: "oi1", item_name: "Cà phê", state: "QUEUED" }],
        });
      }
      return reply(committed);
    };

    const rendered: DineInFlow[] = [];
    function Probe() {
      rendered.push(
        useDineInFlow({
          activeSessionId: "s1",
          session,
          status: deriveDineInStatus(session),
          onDraftError: () => {},
        }),
      );
      return null;
    }
    renderToStaticMarkup(
      <QueryClientProvider client={new QueryClient()}>
        <Probe />
      </QueryClientProvider>,
    );

    const flow = rendered[0]!;
    await flow.sendToBar();
    expect(commitBodies).toHaveLength(1);
    expect(commitBodies[0]?.confirm_zero).toBeUndefined();
    expect(commitBodies[0]?.request_id).toBeTruthy();
    expect(calls).toEqual(["commit"]);

    await flow.confirmZeroSend();
    expect(commitBodies).toHaveLength(2);
    expect(commitBodies[1]?.confirm_zero).toBe(true);
    expect(commitBodies[1]?.request_id).toBeTruthy();
    expect(commitBodies[1]?.request_id).not.toBe(commitBodies[0]?.request_id);
    expect(calls).toEqual(["commit", "commit", "submit"]);
  });
});
