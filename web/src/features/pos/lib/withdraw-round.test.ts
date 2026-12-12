import { describe, expect, it } from "bun:test";
import { canConfirmWithdraw, WITHDRAW_NOTE_MAX_LENGTH } from "./withdraw-round";

describe("canConfirmWithdraw", () => {
  it("lets any reason but OTHER through without a note", () => {
    expect(canConfirmWithdraw("SYSTEM_FAILURE", "")).toBe(true);
    expect(canConfirmWithdraw("CUSTOMER_REQUEST", "")).toBe(true);
    expect(canConfirmWithdraw("CUSTOMER_LEFT", "")).toBe(true);
  });

  it("requires a note for OTHER", () => {
    expect(canConfirmWithdraw("OTHER", "")).toBe(false);
    expect(canConfirmWithdraw("OTHER", "   ")).toBe(false);
    expect(canConfirmWithdraw("OTHER", "Khách đổi ý")).toBe(true);
  });

  it("caps the note at the server's limit, counted in characters not bytes", () => {
    expect(canConfirmWithdraw("OTHER", "ạ".repeat(WITHDRAW_NOTE_MAX_LENGTH))).toBe(true);
    expect(canConfirmWithdraw("OTHER", "ạ".repeat(WITHDRAW_NOTE_MAX_LENGTH + 1))).toBe(false);
    expect(canConfirmWithdraw("OTHER", `  ${"a".repeat(WITHDRAW_NOTE_MAX_LENGTH)}  `)).toBe(true);
  });

  it("rejects an unknown reason", () => {
    expect(canConfirmWithdraw("NOPE", "x")).toBe(false);
  });
});
