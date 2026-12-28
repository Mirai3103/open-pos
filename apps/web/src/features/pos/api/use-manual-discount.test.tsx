import { afterEach, describe, expect, it } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { InternalAxiosRequestConfig } from "axios";
import { renderToStaticMarkup } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { axiosInstance } from "@/lib/api-client";
import {
  executeManualDiscountSubmit,
  useManualDiscountMutations,
} from "./use-manual-discount";

const originalAdapter = axiosInstance.defaults.adapter;
afterEach(() => {
  axiosInstance.defaults.adapter = originalAdapter;
});

function mountMutations(sessionId: string) {
  const rendered: Array<ReturnType<typeof useManualDiscountMutations>> = [];
  function Probe() {
    rendered.push(useManualDiscountMutations(sessionId));
    return null;
  }
  renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <Probe />
    </QueryClientProvider>,
  );
  return rendered[0]!;
}

describe("executeManualDiscountSubmit DISCOUNT_ZERO_UNCONFIRMED retry", () => {
  it("resends Check bill discount PUT with confirm_zero: true and a NEW request_id", async () => {
    const putBodies: Array<{ url: string; body: { request_id?: string; confirm_zero?: boolean } }> = [];
    const session: SalesServiceSessionResponse = {
      id: "s1",
      checks: [
        {
          id: "c1",
          state: "OPEN",
          base_charge_vnd: 100_000,
          charge_vnd: 70_000,
          discount_vnd: 10_000,
          allocations: [{ id: "a1", committed_item_id: "ci1", amount_vnd: 100_000 }],
        },
      ],
    };

    axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      const url = config.url ?? "";
      const body = typeof config.data === "string" ? JSON.parse(config.data) : (config.data ?? {});
      putBodies.push({ url, body });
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
      return {
        data: { success: true, data: session },
        status: 200,
        statusText: "OK",
        headers: {},
        config,
      };
    };

    const mutations = mountMutations("s1");
    let zeroConfirm: { discountAmountVnd: number; retry: () => Promise<void> } | null = null;
    let succeeded = 0;

    await executeManualDiscountSubmit(
      {
        session,
        ...mutations,
        onSuccess: () => {
          succeeded += 1;
        },
        onZeroConfirm: (pending) => {
          zeroConfirm = pending;
        },
        onError: (err) => {
          throw err;
        },
      },
      { sessionId: "s1", kind: "CHECK", targetId: "c1" },
      { kind: "PERCENT", value: 100, reason: "Mời bạn" },
    );

    expect(putBodies).toHaveLength(1);
    expect(putBodies[0]?.url).toBe("/sales/checks/c1/discount");
    expect(putBodies[0]?.body.confirm_zero).toBeUndefined();
    expect(putBodies[0]?.body.request_id).toBeTruthy();
    expect(zeroConfirm).not.toBeNull();
    expect(zeroConfirm!.discountAmountVnd).toBe(80_000);
    expect(succeeded).toBe(0);

    await zeroConfirm!.retry();
    expect(putBodies).toHaveLength(2);
    expect(putBodies[1]?.url).toBe("/sales/checks/c1/discount");
    expect(putBodies[1]?.body.confirm_zero).toBe(true);
    expect(putBodies[1]?.body.request_id).toBeTruthy();
    expect(putBodies[1]?.body.request_id).not.toBe(putBodies[0]?.body.request_id);
    expect(succeeded).toBe(1);
  });

  it("resends committed-item line discount PUT with confirm_zero: true and a NEW request_id", async () => {
    const putBodies: Array<{ url: string; body: { request_id?: string; confirm_zero?: boolean } }> = [];
    const session: SalesServiceSessionResponse = {
      id: "s1",
      checks: [
        {
          id: "c1",
          state: "OPEN",
          charge_vnd: 50_000,
          discount_vnd: 0,
          allocations: [{ id: "a1", committed_item_id: "ci-99", amount_vnd: 50_000 }],
        },
      ],
    };

    axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      const url = config.url ?? "";
      const body = typeof config.data === "string" ? JSON.parse(config.data) : (config.data ?? {});
      putBodies.push({ url, body });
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
      return {
        data: { success: true, data: session },
        status: 200,
        statusText: "OK",
        headers: {},
        config,
      };
    };

    const mutations = mountMutations("s1");
    let zeroConfirm: { discountAmountVnd: number; retry: () => Promise<void> } | null = null;
    let succeeded = 0;

    await executeManualDiscountSubmit(
      {
        session,
        ...mutations,
        onSuccess: () => {
          succeeded += 1;
        },
        onZeroConfirm: (pending) => {
          zeroConfirm = pending;
        },
        onError: (err) => {
          throw err;
        },
      },
      { sessionId: "s1", kind: "COMMITTED_ITEM", targetId: "ci-99" },
      { kind: "FIXED", value: 50_000, reason: "Bù lỗi pha chế" },
    );

    expect(putBodies).toHaveLength(1);
    expect(putBodies[0]?.url).toBe("/sales/service-sessions/s1/committed-items/ci-99/discount");
    expect(putBodies[0]?.body.confirm_zero).toBeUndefined();
    expect(zeroConfirm).not.toBeNull();
    expect(zeroConfirm!.discountAmountVnd).toBe(50_000);

    await zeroConfirm!.retry();
    expect(putBodies).toHaveLength(2);
    expect(putBodies[1]?.url).toBe("/sales/service-sessions/s1/committed-items/ci-99/discount");
    expect(putBodies[1]?.body.confirm_zero).toBe(true);
    expect(putBodies[1]?.body.request_id).not.toBe(putBodies[0]?.body.request_id);
    expect(succeeded).toBe(1);
  });
});
