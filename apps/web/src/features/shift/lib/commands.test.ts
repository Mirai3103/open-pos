import { describe, expect, it } from "bun:test";
import { createRetryableRequestId } from "@/lib/command";
import {
  cashCountAmountCommand,
  cashCountCommand,
  cashMovementCommand,
  closeShiftCommand,
  openShiftCommand,
  qrObservationCommand,
  startReconciliationAmountCommand,
  startReconciliationCommand,
} from "./commands";

function counterIds() {
  let n = 0;
  return createRetryableRequestId(() => `id-${++n}`);
}

describe("shift retry reuses the request id", () => {
  it("cash count: same counts keep the id, a changed denomination gets a new one", () => {
    const ids = counterIds();
    const first = ids.idFor(cashCountCommand({ 500_000: 2, 100_000: 1 }));
    expect(ids.idFor(cashCountCommand({ 500_000: 2, 100_000: 1 }))).toBe(first);
    expect(ids.idFor(cashCountCommand({ 500_000: 2, 100_000: 2 }))).not.toBe(first);
  });

  it("cash count: the payload is the denomination total", () => {
    expect(cashCountCommand({ 500_000: 2, 100_000: 1 })).toEqual({ counted_cash_vnd: 1_100_000 });
  });

  it("cash count amount: preserves exact integer VND including non-1,000 multiples", () => {
    expect(cashCountAmountCommand(1_330_500)).toEqual({ counted_cash_vnd: 1_330_500 });
    const ids = counterIds();
    const first = ids.idFor(cashCountAmountCommand(1_330_500));
    expect(ids.idFor(cashCountAmountCommand(1_330_500))).toBe(first);
    expect(ids.idFor(cashCountAmountCommand(1_330_000))).not.toBe(first);
  });

  it("cash count: a new id after reset, even for an identical count", () => {
    const ids = counterIds();
    const first = ids.idFor(cashCountCommand({ 50_000: 1 }));
    ids.reset();
    expect(ids.idFor(cashCountCommand({ 50_000: 1 }))).not.toBe(first);
  });

  it("cash movement: same payload keeps the id; amount, method, reason, note or approver change it", () => {
    const base = { method: "PAY_IN" as const, amountVnd: 100_000, reason: "SAFE_DROP" as const, note: "", approverLoginCode: "MGR1" };
    const ids = counterIds();
    const first = ids.idFor(cashMovementCommand(base));
    expect(ids.idFor(cashMovementCommand({ ...base }))).toBe(first);
    expect(ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000 }))).not.toBe(first);
    const second = ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000 }));
    expect(ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000, method: "PAY_OUT" }))).not.toBe(second);
    const third = ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000, method: "PAY_OUT" }));
    expect(ids.idFor(cashMovementCommand({ ...base, amountVnd: 200_000, method: "PAY_OUT", reason: "OTHER" }))).not.toBe(third);
    const fourth = ids.idFor(cashMovementCommand({ ...base, reason: "OTHER", note: "x" }));
    expect(ids.idFor(cashMovementCommand({ ...base, reason: "OTHER", note: "y" }))).not.toBe(fourth);
    const fifth = ids.idFor(cashMovementCommand(base));
    expect(ids.idFor(cashMovementCommand({ ...base, approverLoginCode: "MGR2" }))).not.toBe(fifth);
  });

  it("cash movement: the payload never carries the Manager PIN, and a blank note is dropped", () => {
    const command = cashMovementCommand({ method: "PAY_OUT", amountVnd: 50_000, reason: "SAFE_DROP", note: "   ", approverLoginCode: "MGR1" });
    expect(command).toEqual({ method: "PAY_OUT", amount_vnd: 50_000, reason: "SAFE_DROP", note: undefined, approver_login_code: "MGR1" });
    expect(Object.keys(command)).not.toContain("manager_pin");
  });

  it("cash movement: a note differing only by surrounding spaces is the same payload", () => {
    const base = { method: "PAY_IN" as const, amountVnd: 1, reason: "OTHER" as const, approverLoginCode: "M" };
    const ids = counterIds();
    const first = ids.idFor(cashMovementCommand({ ...base, note: "lý do" }));
    expect(ids.idFor(cashMovementCommand({ ...base, note: "  lý do " }))).toBe(first);
  });

  it("open shift: same float keeps the id, a different float changes it", () => {
    const ids = counterIds();
    const first = ids.idFor(openShiftCommand(1_000_000));
    expect(ids.idFor(openShiftCommand(1_000_000))).toBe(first);
    expect(ids.idFor(openShiftCommand(2_000_000))).not.toBe(first);
  });

  it("qr observation: either amount changing gives a new id", () => {
    const ids = counterIds();
    const first = ids.idFor(qrObservationCommand(10_000, 0));
    expect(ids.idFor(qrObservationCommand(10_000, 0))).toBe(first);
    expect(ids.idFor(qrObservationCommand(10_000, 5_000))).not.toBe(first);
    const second = ids.idFor(qrObservationCommand(10_000, 5_000));
    expect(ids.idFor(qrObservationCommand(12_000, 5_000))).not.toBe(second);
  });

  it("start reconciliation: same counts keep the id, a changed denomination gets a new one", () => {
    const ids = counterIds();
    const first = ids.idFor(startReconciliationCommand({ 200_000: 3 }));
    expect(ids.idFor(startReconciliationCommand({ 200_000: 3 }))).toBe(first);
    expect(ids.idFor(startReconciliationCommand({ 200_000: 4 }))).not.toBe(first);
  });

  it("start reconciliation amount: preserves exact integer VND including non-1,000 multiples", () => {
    expect(startReconciliationAmountCommand(1_330_500)).toEqual({ counted_cash_vnd: 1_330_500 });
    const ids = counterIds();
    const first = ids.idFor(startReconciliationAmountCommand(1_330_500));
    expect(ids.idFor(startReconciliationAmountCommand(1_330_500))).toBe(first);
    expect(ids.idFor(startReconciliationAmountCommand(1_331_000))).not.toBe(first);
  });

  it("close shift: same evidence and discrepancies keep the id; evidence or a reason change it", () => {
    const base = {
      finalCashCountId: "cc-2",
      finalQrObservationId: "qr-2",
      discrepancies: [{ dimension: "CASH" as const, reason: "CASH_COUNT_DIFFERENCE" as const, note: undefined }],
    };
    const ids = counterIds();
    const first = ids.idFor(closeShiftCommand(base));
    expect(ids.idFor(closeShiftCommand({ ...base, discrepancies: [...base.discrepancies] }))).toBe(first);
    expect(ids.idFor(closeShiftCommand({ ...base, finalCashCountId: "cc-3" }))).not.toBe(first);
    const second = ids.idFor(closeShiftCommand({ ...base, finalCashCountId: "cc-3" }));
    expect(
      ids.idFor(closeShiftCommand({ ...base, finalCashCountId: "cc-3", discrepancies: [{ dimension: "CASH", reason: "OTHER", note: "n" }] })),
    ).not.toBe(second);
  });

  it("close shift: the approver is not part of the payload", () => {
    const command = closeShiftCommand({ finalCashCountId: "a", finalQrObservationId: "b", discrepancies: [] });
    expect(Object.keys(command).sort()).toEqual(["discrepancies", "final_cash_count_id", "final_qr_observation_id"]);
  });
});
