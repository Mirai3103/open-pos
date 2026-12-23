import { describe, expect, it } from "bun:test";
import { readFileSync } from "node:fs";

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
});
