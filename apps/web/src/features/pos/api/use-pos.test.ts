import { describe, expect, it } from "bun:test";
import {
  IN_PREPARATION_POLL_MS,
  SELLABLE_MENU_POLL_MS,
  useSellableMenu,
  useServiceSession,
  useStartTakeawaySession,
  useStartNextDraft,
  useSetServiceMode,
} from "./use-pos";

describe("use-pos API Seam exports", () => {
  it("exports all required hook functions", () => {
    expect(typeof useSellableMenu).toBe("function");
    expect(typeof useServiceSession).toBe("function");
    expect(typeof useStartTakeawaySession).toBe("function");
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

describe("polling constants", () => {
  it("keep the sellable menu's 30 s fallback poll", () => {
    expect(SELLABLE_MENU_POLL_MS).toBe(30_000);
  });

  it("keep the open order's 5 s fast poll while in preparation", () => {
    expect(IN_PREPARATION_POLL_MS).toBe(5_000);
  });
});
