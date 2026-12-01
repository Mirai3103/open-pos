import { describe, expect, it } from "bun:test";
import {
  formatQty,
  isAmbiguousDecimal,
  formatUnitCost,
  ownUnitKey,
  parseAmount,
  parseDecimal,
  round2,
  round3,
  round4,
  systemUnitKey,
  toStockQuantity,
  unitKeyOf,
  unitLabel,
  unitOptionsFor,
} from "./units";

describe("unit options (spec §3.1)", () => {
  it("offers same-dimension system units, then the Ingredient's own units", () => {
    const options = unitOptionsFor("g", [{ id: "u1", name: "muỗng", stockQuantity: 15 }]);
    expect(options.map((o) => o.key)).toEqual(["sys:g", "sys:kg", "own:u1"]);
    expect(options[1]).toMatchObject({ label: "kg", factor: 1000, ref: { unit_code: "kg" } });
    expect(options[2]).toMatchObject({ label: "muỗng (15 g)", factor: 15, ref: { ingredient_unit_id: "u1" } });
  });

  it("never offers a unit of another dimension", () => {
    expect(unitOptionsFor("ml", []).map((o) => o.label)).toEqual(["ml", "l"]);
    expect(unitOptionsFor("piece", []).map((o) => o.label)).toEqual(["cái"]);
  });

  it("keys a stored unit reference", () => {
    expect(unitKeyOf({ unit_code: "kg" })).toBe(systemUnitKey("kg"));
    expect(unitKeyOf({ unit_code: null, ingredient_unit_id: "u1" })).toBe(ownUnitKey("u1"));
  });

  it("labels stock units", () => {
    expect(unitLabel("piece")).toBe("cái");
    expect(unitLabel("g")).toBe("g");
  });
});

describe("rounding", () => {
  it("rounds half away from zero, like the server", () => {
    expect(round3(0.0005)).toBe(0.001);
    expect(round3(-0.0005)).toBe(-0.001);
    expect(round4(25000 / 380)).toBe(65.7895);
    expect(round2(1184.211)).toBe(1184.21);
  });

  it("normalizes a quantity to Stock Units at 3 decimals", () => {
    expect(toStockQuantity(2, 15)).toBe(30);
    expect(toStockQuantity(0.3333, 3)).toBe(0.999);
  });
});

describe("parsing", () => {
  it("reads a decimal written with a comma or a dot", () => {
    expect(parseDecimal("0,5")).toBe(0.5);
    expect(parseDecimal(" 12.25 ")).toBe(12.25);
    expect(parseDecimal("-3")).toBe(-3);
    expect(parseDecimal(".5")).toBe(0.5);
    expect(parseDecimal("")).toBeNull();
    expect(parseDecimal("abc")).toBeNull();
    expect(parseDecimal("1,2,3")).toBeNull();
  });

  it("refuses a dot before exactly three digits, which reads as thousands in vi-VN", () => {
    // The amount beside it reads "25.000" as 25000; reading "1.000" as 1 would record a cost 1000x off.
    expect(parseAmount("25.000")).toBe(25000);
    expect(parseDecimal("1.000")).toBeNull();
    expect(parseDecimal("12.500")).toBeNull();
    expect(parseDecimal("-1.000")).toBeNull();
    expect(isAmbiguousDecimal("1.000")).toBe(true);
    expect(isAmbiguousDecimal(" 250.000 ")).toBe(true);
    // A comma is the decimal mark; a leading zero or another digit count is never a thousands group.
    expect(parseDecimal("1,500")).toBe(1.5);
    expect(parseDecimal("0.500")).toBe(0.5);
    expect(parseDecimal("1.25")).toBe(1.25);
    expect(parseDecimal("1.2500")).toBe(1.25);
    expect(parseDecimal("1000")).toBe(1000);
    expect(isAmbiguousDecimal("1,000")).toBe(false);
  });

  it("reads a whole VND amount with separators", () => {
    expect(parseAmount("25.000")).toBe(25000);
    expect(parseAmount("25 000 ₫")).toBe(25000);
    expect(parseAmount("")).toBeNull();
    expect(parseAmount("-5")).toBeNull();
    expect(parseAmount("1,5k")).toBeNull();
    expect(parseAmount("25000")).toBe(25000);
    expect(parseAmount("25,000")).toBe(25000);
    expect(parseAmount("1 250 000")).toBe(1250000);
    expect(parseAmount("25,5")).toBeNull();
    expect(parseAmount("2.5.0")).toBeNull();
    expect(parseAmount("abc")).toBeNull();
  });
});

describe("formatting", () => {
  it("formats quantities and unit costs the Vietnamese way", () => {
    expect(formatQty(1234.5)).toBe("1234,5");
    expect(formatQty(1000)).toBe("1000");
    expect(formatQty(0.125)).toBe("0,125");
    expect(formatUnitCost(65.7895)).toBe("65,79 ₫");
  });

  it("formats quantities so they read back unchanged", () => {
    for (const n of [1000, 1.125, 380, 0.5, -5, -1.125, 1234567.891]) {
      expect(parseDecimal(formatQty(n))).toBe(n);
    }
  });
});
