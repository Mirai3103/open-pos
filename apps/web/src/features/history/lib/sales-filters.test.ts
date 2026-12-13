import { describe, expect, it } from "bun:test";
import { toCompletedSalesParams, type SalesFilters } from "./sales-filters";

const NOW = new Date("2026-12-13T17:30:00Z");

const EMPTY: SalesFilters = {
  query: "",
  method: "",
  completedBy: "",
  period: "today",
  now: NOW,
};

describe("toCompletedSalesParams", () => {
  it("gives a Manager the local-day window plus every filter", () => {
    expect(
      toCompletedSalesParams(
        { ...EMPTY, query: "K7Q2", method: "MANUAL_QR", completedBy: "u-1" },
        "manager",
      ),
    ).toEqual({
      completed_from: "2026-12-13T17:00:00.000Z",
      completed_to: "2026-12-14T17:00:00.000Z",
      q: "K7Q2",
      method: "MANUAL_QR",
      completed_by: "u-1",
    });
  });

  it("uses the chosen preset for a Manager's window", () => {
    expect(toCompletedSalesParams({ ...EMPTY, period: "yesterday" }, "manager")).toEqual({
      completed_from: "2026-12-12T17:00:00.000Z",
      completed_to: "2026-12-13T17:00:00.000Z",
    });
  });

  it("never sends a window for a Cashier: the server scopes to the Shift", () => {
    expect(
      toCompletedSalesParams(
        { ...EMPTY, period: "last7", query: "K7Q2", method: "MANUAL_QR" },
        "cashier",
      ),
    ).toEqual({ q: "K7Q2", method: "MANUAL_QR" });
  });

  it("never sends a staff filter for a Cashier", () => {
    expect(toCompletedSalesParams({ ...EMPTY, completedBy: "u-1" }, "cashier")).toEqual({});
  });

  it("drops empty strings", () => {
    expect(toCompletedSalesParams({ ...EMPTY, query: "   ", method: "", completedBy: "" }, "manager")).toEqual({
      completed_from: "2026-12-13T17:00:00.000Z",
      completed_to: "2026-12-14T17:00:00.000Z",
    });
  });

  it("trims the search text", () => {
    expect(toCompletedSalesParams({ ...EMPTY, query: "  Bàn 02  " }, "cashier")).toEqual({ q: "Bàn 02" });
  });

  it("passes a custom range through to the server", () => {
    expect(
      toCompletedSalesParams({ ...EMPTY, period: "custom", customRange: { from: "2026-12-01", to: "2026-12-03" } }, "manager"),
    ).toEqual({
      completed_from: "2026-11-30T17:00:00.000Z",
      completed_to: "2026-12-03T17:00:00.000Z",
    });
  });
});
