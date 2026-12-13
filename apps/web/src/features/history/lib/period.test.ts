import { describe, expect, it } from "bun:test";
import { msUntilNextLocalDay, periodRange } from "./period";

// 17:30Z on 13/12 is 00:30 on 14/12 in Vietnam (UTC+7, no DST), so a range
// built from UTC midnight would land on the wrong local day.
const NOW = new Date("2026-12-13T17:30:00Z");

describe("periodRange", () => {
  it("starts today at local midnight, not UTC midnight", () => {
    expect(periodRange("today", NOW)).toEqual({
      from: "2026-12-13T17:00:00.000Z",
      to: "2026-12-14T17:00:00.000Z",
    });
  });

  it("covers the previous local day for yesterday", () => {
    expect(periodRange("yesterday", NOW)).toEqual({
      from: "2026-12-12T17:00:00.000Z",
      to: "2026-12-13T17:00:00.000Z",
    });
  });

  it("covers the 7 local days ending tomorrow at local midnight", () => {
    expect(periodRange("last7", NOW)).toEqual({
      from: "2026-12-07T17:00:00.000Z",
      to: "2026-12-14T17:00:00.000Z",
    });
  });

  it("turns chosen local dates into a half-open range", () => {
    expect(periodRange("custom", NOW, { from: "2026-12-01", to: "2026-12-03" })).toEqual({
      from: "2026-11-30T17:00:00.000Z",
      to: "2026-12-03T17:00:00.000Z",
    });
  });

  it("accepts a custom range of exactly 31 days", () => {
    expect(periodRange("custom", NOW, { from: "2026-12-01", to: "2026-12-31" }).to).toBe("2026-12-31T17:00:00.000Z");
  });

  it("rejects a custom range longer than 31 days", () => {
    expect(() => periodRange("custom", NOW, { from: "2026-12-01", to: "2027-01-01" })).toThrow();
  });

  it("rejects a custom range that runs backwards", () => {
    expect(() => periodRange("custom", NOW, { from: "2026-12-03", to: "2026-12-01" })).toThrow();
  });

  it("rejects a custom preset without a range", () => {
    expect(() => periodRange("custom", NOW)).toThrow();
  });
});

describe("msUntilNextLocalDay", () => {
  it("counts to the next local midnight, not UTC midnight", () => {
    // 23:30 local on 13/12 is 16:30Z; local midnight is 17:00Z.
    expect(msUntilNextLocalDay(new Date("2026-12-13T16:30:00Z"))).toBe(30 * 60 * 1000);
    // 00:00 local exactly starts a new day: a full day remains.
    expect(msUntilNextLocalDay(new Date("2026-12-13T17:00:00Z"))).toBe(24 * 60 * 60 * 1000);
  });

  it("lands where today's window ends", () => {
    const now = new Date("2026-12-13T03:15:00Z");
    expect(new Date(now.getTime() + msUntilNextLocalDay(now)).toISOString()).toBe(periodRange("today", now).to);
  });
});
