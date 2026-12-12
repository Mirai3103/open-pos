import { describe, expect, it } from "bun:test";
import { compactTableLabel } from "./table-label";

describe("compactTableLabel", () => {
  it("is empty for no names", () => {
    expect(compactTableLabel([])).toBe("");
  });

  it("returns a single name as it is", () => {
    expect(compactTableLabel(["Bàn 3"])).toBe("Bàn 3");
    expect(compactTableLabel(["T1-01"])).toBe("T1-01");
  });

  it("collapses names that share a prefix", () => {
    expect(compactTableLabel(["Bàn 3", "Bàn 4"])).toBe("Bàn 3, 4");
    expect(compactTableLabel(["Bàn 1", "Bàn 2", "Bàn 7"])).toBe("Bàn 1, 2, 7");
  });

  it("keeps a multi-word prefix", () => {
    expect(compactTableLabel(["Bàn VIP 1", "Bàn VIP 2"])).toBe("Bàn VIP 1, 2");
  });

  it("joins names with different prefixes unchanged", () => {
    expect(compactTableLabel(["Bàn 1", "Sân 2"])).toBe("Bàn 1, Sân 2");
    expect(compactTableLabel(["Bàn 1", "Bàn VIP 2"])).toBe("Bàn 1, Bàn VIP 2");
  });

  it("joins names without a space unchanged", () => {
    expect(compactTableLabel(["T1-01", "T1-02"])).toBe("T1-01, T1-02");
    expect(compactTableLabel(["Bàn 3", "T1-02"])).toBe("Bàn 3, T1-02");
  });
});
