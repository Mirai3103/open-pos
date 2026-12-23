import { describe, expect, it } from "bun:test";
import { showsShiftLoadError } from "./shift-view-state";

describe("showsShiftLoadError", () => {
  it("shows the load error when the Shift was never read", () => {
    expect(showsShiftLoadError(true, undefined)).toBe(true);
  });

  it("keeps the screen and its open dialogs when a refresh fails", () => {
    expect(showsShiftLoadError(true, { id: "shift-1", state: "OPEN" })).toBe(false);
    // null was read too: there is no open Shift.
    expect(showsShiftLoadError(true, null)).toBe(false);
  });

  it("shows no error without one", () => {
    expect(showsShiftLoadError(false, undefined)).toBe(false);
    expect(showsShiftLoadError(false, null)).toBe(false);
  });
});
