import { describe, it, expect } from "bun:test";
import { decideQrAction, QR_CONFIRM_GUARD_MS } from "./qr-confirm";

describe("decideQrAction", () => {
  it("prepares the QR from an uncommitted draft", () => {
    expect(decideQrAction({ status: "needs-commit", isCommitted: false, guarded: false, repeat: false })).toBe("prepare");
  });

  it("ignores a held (auto-repeated) Enter on every QR step", () => {
    expect(decideQrAction({ status: "needs-commit", isCommitted: false, guarded: false, repeat: true })).toBe("ignore");
    expect(decideQrAction({ status: "ready", isCommitted: true, guarded: false, repeat: true })).toBe("ignore");
  });

  it("ignores a confirm while the freshly shown QR is still guarded", () => {
    expect(decideQrAction({ status: "ready", isCommitted: true, guarded: true, repeat: false })).toBe("ignore");
  });

  it("records the transfer once the guard has passed", () => {
    expect(decideQrAction({ status: "ready", isCommitted: true, guarded: false, repeat: false })).toBe("confirm");
  });

  it("does nothing when unconfigured or already committed without a QR", () => {
    expect(decideQrAction({ status: "unconfigured", isCommitted: false, guarded: false, repeat: false })).toBe("ignore");
    expect(decideQrAction({ status: "needs-commit", isCommitted: true, guarded: false, repeat: false })).toBe("ignore");
  });

  it("guards for one second", () => {
    expect(QR_CONFIRM_GUARD_MS).toBe(1000);
  });
});
