import { describe, expect, it } from "bun:test";
import {
  useSellableMenu,
  useServiceSession,
  useStartTakeawaySession,
  useAddDraftItem,
  useUpdateDraftItemQuantity,
  useUpdateDraftItemSize,
  useUpdateDraftItemModifiers,
  useUpdateDraftItemPreparationNote,
  useRemoveDraftItem,
  useStartNextDraft,
  useSetServiceMode,
  sessionPollInterval,
  sellableMenuPollInterval,
} from "./use-pos";
import type { SalesServiceSessionResponse } from "@/api/generated/models";

describe("use-pos API Seam exports", () => {
  it("exports all required hook functions", () => {
    expect(typeof useSellableMenu).toBe("function");
    expect(typeof useServiceSession).toBe("function");
    expect(typeof useStartTakeawaySession).toBe("function");
    expect(typeof useAddDraftItem).toBe("function");
    expect(typeof useUpdateDraftItemQuantity).toBe("function");
    expect(typeof useUpdateDraftItemSize).toBe("function");
    expect(typeof useUpdateDraftItemModifiers).toBe("function");
    expect(typeof useUpdateDraftItemPreparationNote).toBe("function");
    expect(typeof useRemoveDraftItem).toBe("function");
  });
});

describe("useStartNextDraft", () => {
  it("is exported", () => {
    expect(typeof useStartNextDraft).toBe("function");
  });
});

describe("useSetServiceMode", () => {
  it("is exported", () => {
    expect(typeof useSetServiceMode).toBe("function");
  });
});

describe("sellableMenuPollInterval", () => {
  it("is 30 s whether or not signals arrive", () => {
    expect(sellableMenuPollInterval(false)).toBe(30_000);
    expect(sellableMenuPollInterval(true)).toBe(30_000);
  });
});

describe("sessionPollInterval", () => {
  const dineIn = (overrides: Partial<SalesServiceSessionResponse>) =>
    ({
      id: "s1",
      service_mode: "DINE_IN",
      state: "ACTIVE",
      draft: null,
      checks: [],
      orders: [],
      preparation_units: [],
      ...overrides,
    }) as SalesServiceSessionResponse;
  const inPreparation = dineIn({
    preparation_units: [{ id: "u1", order_item_id: "oi1", state: "QUEUED" }],
  } as Partial<SalesServiceSessionResponse>);
  const idle = dineIn({
    draft: { id: "d1", state: "EDITABLE", items: [] },
  } as Partial<SalesServiceSessionResponse>);

  it("polls an order in preparation fast only while signals are down", () => {
    expect(sessionPollInterval(false, inPreparation)).toBe(5_000);
    expect(sessionPollInterval(true, inPreparation)).toBe(30_000);
  });

  it("keeps a 30 s fallback poll on an idle order", () => {
    expect(sessionPollInterval(false, idle)).toBe(30_000);
    expect(sessionPollInterval(true, idle)).toBe(30_000);
  });
});
