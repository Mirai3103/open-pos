import { describe, expect, it } from "bun:test";
import { formatVND } from "@/lib/utils";
import { detailEntries } from "./audit-details";

const UUID = "123e4567-e89b-12d3-a456-426614174000";

describe("detailEntries", () => {
  it("formats *_vnd as money and gives known keys a Vietnamese label", () => {
    expect(detailEntries({ applied_amount_vnd: 109000 })).toEqual([
      { key: "applied_amount_vnd", label: "Số tiền áp dụng", value: formatVND(109000) },
    ]);
  });

  it("shortens a uuid to its first eight characters and keeps the whole id for copying", () => {
    const entries = detailEntries({ refund_id: UUID });
    expect(entries).toEqual([{ key: "refund_id", label: "Mã hoàn tiền", value: "123e4567", fullValue: UUID }]);
  });

  it("keeps the whole id of a uuid inside an array", () => {
    expect(detailEntries({ payment_ids: [UUID] })).toEqual([
      {
        key: "payment_ids",
        label: "Payment ids",
        value: [{ key: "0", label: "#1", value: "123e4567", fullValue: UUID }],
      },
    ]);
  });

  it("names a Service Session without assuming a table", () => {
    expect(detailEntries({ service_session_id: UUID })).toEqual([
      { key: "service_session_id", label: "Mã phiên phục vụ", value: "123e4567", fullValue: UUID },
    ]);
  });

  it("labels what a settlement did to the charge", () => {
    expect(
      detailEntries({ charge_before_vnd: 162000, charge_after_vnd: 90000, charge_adjustment_ids: [UUID] }).map(
        (entry) => entry.label,
      ),
    ).toEqual(["Tiền hóa đơn trước", "Tiền hóa đơn sau", "Mã điều chỉnh"]);
  });

  it("formats an ISO timestamp in local time", () => {
    expect(detailEntries({ occurred_at: "2026-12-13T09:46:00Z" })).toEqual([
      { key: "occurred_at", label: "Thời điểm", value: "16:46:00 13/12/2026" },
    ]);
  });

  it("turns a nested array into sub-entries", () => {
    expect(detailEntries({ refunds: [{ amount_vnd: 5000, reason: "Thiếu topping" }] })).toEqual([
      {
        key: "refunds",
        label: "Hoàn tiền",
        value: [
          {
            key: "0",
            label: "#1",
            value: [
              { key: "amount_vnd", label: "Số tiền", value: formatVND(5000) },
              { key: "reason", label: "Lý do", value: "Thiếu topping" },
            ],
          },
        ],
      },
    ]);
  });

  it("turns a nested object into sub-entries", () => {
    expect(detailEntries({ approval: { approver_name: "Lan", pin_ok: true } })).toEqual([
      {
        key: "approval",
        label: "Phê duyệt",
        value: [
          { key: "approver_name", label: "Người duyệt", value: "Lan" },
          { key: "pin_ok", label: "PIN hợp lệ", value: "Có" },
        ],
      },
    ]);
  });

  it("keeps insertion order and renders an absent value as a dash", () => {
    const entries = detailEntries({ note: "Không ống hút", voided_by: null });
    expect(entries.map((entry) => entry.key)).toEqual(["note", "voided_by"]);
    expect(entries[1]?.value).toBe("—");
  });

  it("labels discount and check_charge_vnd audit keys in Vietnamese", () => {
    expect(detailEntries({ discount_vnd: 38_000, check_charge_vnd: 162_000 })).toEqual([
      { key: "discount_vnd", label: "Giảm giá", value: formatVND(38_000) },
      { key: "check_charge_vnd", label: "Tiền hóa đơn", value: formatVND(162_000) },
    ]);
  });

  it("labels from_mode and to_mode audit keys in Vietnamese", () => {
    expect(detailEntries({ from_mode: "TAKEAWAY", to_mode: "DINE_IN" })).toEqual([
      { key: "from_mode", label: "Từ hình thức", value: "TAKEAWAY" },
      { key: "to_mode", label: "Sang hình thức", value: "DINE_IN" },
    ]);
  });

  it("labels manual discount audit keys in Vietnamese", () => {
    expect(
      detailEntries({
        scope: "ITEM",
        target_id: UUID,
        kind: "PERCENT",
        value: 20,
        reason: "Bạn chủ quán",
        previous: null,
      }).map((entry) => entry.label),
    ).toEqual(["Phạm vi", "Mã mục tiêu", "Loại", "Giá trị", "Lý do", "Trước đó"]);
  });
});
