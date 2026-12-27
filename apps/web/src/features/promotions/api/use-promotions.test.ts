import { afterAll, describe, expect, it } from "bun:test";
import { axiosInstance } from "@/lib/api-client";
import { sendCampaignEnabled, sendPromotionEnabled } from "./use-promotions";

const originalAdapter = axiosInstance.defaults.adapter;
afterAll(() => {
  axiosInstance.defaults.adapter = originalAdapter;
});

/** What one call puts on the wire. */
async function wire(send: () => Promise<unknown>) {
  const sent: { method?: string; url?: string; body: unknown }[] = [];
  axiosInstance.defaults.adapter = async (config) => {
    sent.push({ method: config.method, url: config.url, body: JSON.parse(String(config.data)) });
    return { data: { data: { id: "c1" } }, status: 200, statusText: "OK", headers: {}, config };
  };
  await send();
  return sent;
}

describe("the on/off switch", () => {
  it("sends only the request id and enabled for a Campaign", async () => {
    expect(await wire(() => sendCampaignEnabled("c1", false, "req-1"))).toEqual([
      { method: "post", url: "/promotions/campaigns/c1/set-enabled", body: { request_id: "req-1", enabled: false } },
    ]);
  });

  it("sends only the request id and enabled for a Promotion", async () => {
    expect(await wire(() => sendPromotionEnabled("p1", true, "req-2"))).toEqual([
      { method: "post", url: "/promotions/p1/set-enabled", body: { request_id: "req-2", enabled: true } },
    ]);
  });
});
