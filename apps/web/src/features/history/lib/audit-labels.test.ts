import { describe, expect, it } from "bun:test";
import rawEventTypes from "./audit-event-types.json";
import { AUDIT_EVENT_LABELS, auditEventLabel } from "./audit-labels";

interface EventTypeEntry {
  type: string;
  area: string;
}

const EVENT_TYPES = rawEventTypes as EventTypeEntry[];

// §6.4: every type in Bán hàng, Ca & quỹ, Pha chế and Nhân viên has a label;
// the remaining areas may fall back to the stored type.
const LABELLED_AREAS: Record<string, true> = { sales: true, shift: true, preparation: true, staff: true };

describe("audit event labels", () => {
  it("labels every sales, shift, preparation and staff event type", () => {
    const missing = EVENT_TYPES.filter(
      (entry) => LABELLED_AREAS[entry.area] === true && !AUDIT_EVENT_LABELS[entry.type]?.trim(),
    ).map((entry) => `${entry.area}:${entry.type}`);
    expect(missing).toEqual([]);
  });

  it("does not carry an empty label", () => {
    for (const [type, label] of Object.entries(AUDIT_EVENT_LABELS)) {
      expect(label.trim(), type).not.toBe("");
    }
  });

  it("uses the stored type when no label exists", () => {
    expect(auditEventLabel("PROBE_DONE")).toBe("PROBE_DONE");
    expect(auditEventLabel("CASH_PAYMENT_RECORDED")).toBe("Thu tiền mặt");
  });

  it("keeps the sales round and generic Service Session wording", () => {
    // A sales Round Withdrawal is not a preparation unit; takeaway sessions
    // have no table, so the generic Service Session wording covers both modes.
    expect(auditEventLabel("ROUND_WITHDRAWN")).toBe("Bỏ đợt chưa gửi bếp");
    expect(auditEventLabel("SERVICE_SESSION_STARTED")).toBe("Bắt đầu phiên phục vụ");
    expect(auditEventLabel("SERVICE_SESSION_CLOSED")).toBe("Kết thúc phiên phục vụ");
  });
});
