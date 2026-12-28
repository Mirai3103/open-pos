import { describe, expect, it } from "bun:test";
import { readFileSync } from "node:fs";
import { clampQuickFillVnd } from "./qr-observation-dialog";

const read = (name: string) => readFileSync(new URL(name, import.meta.url), "utf8");

// No DOM renderer exists in this repo, so a mounted dialog cannot be given new
// props here. These guard the two facts that keep typing safe: the dialog reads
// the observed amounts only as initial state, and it is mounted on each open.
describe("QRObservationDialog amounts", () => {
  it("never syncs the fields from later prop changes", () => {
    expect(read("./qr-observation-dialog.tsx")).not.toContain("useEffect");
  });

  it("is mounted each time it opens, so it starts from the latest amounts", () => {
    expect(read("./closing-reconciliation-view.tsx")).toMatch(/\{qrOpen && \(\s*<QRObservationDialog/);
  });

  it("clamps quick-fill values to non-negative finite whole-VND strings", () => {
    expect(clampQuickFillVnd(-50_000)).toBe("0");
    expect(clampQuickFillVnd(-0)).toBe("0");
    expect(clampQuickFillVnd(Number.NaN)).toBe("0");
    expect(clampQuickFillVnd(Number.POSITIVE_INFINITY)).toBe("0");
    expect(clampQuickFillVnd(Number.NEGATIVE_INFINITY)).toBe("0");
    expect(clampQuickFillVnd(null)).toBe("0");
    expect(clampQuickFillVnd(undefined)).toBe("0");
    expect(clampQuickFillVnd(250_000.9)).toBe("250000");
    expect(clampQuickFillVnd(400_000)).toBe("400000");

    const source = read("./qr-observation-dialog.tsx");
    expect(source).toContain("clampQuickFillVnd(expectedReceivedVnd)");
    expect(source).toContain("clampQuickFillVnd(expectedRefundedVnd)");
  });
});
