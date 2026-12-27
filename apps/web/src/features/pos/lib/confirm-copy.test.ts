import { describe, expect, it } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { confirmCopyFor } from "./confirm-copy";

describe("confirmCopyFor", () => {
  const takeaway = { id: "s1", service_number: "007", service_mode: "TAKEAWAY" } as SalesServiceSessionResponse;
  const dineIn = {
    id: "s2",
    service_number: "012",
    service_mode: "DINE_IN",
    tables: [{ id: "t4", name: "Bàn 4" }],
  } as SalesServiceSessionResponse;

  it("words the takeaway confirm with the Service Number", () => {
    expect(confirmCopyFor("abandon-takeaway", takeaway)).toEqual({ title: "Hủy đơn #007?", confirmLabel: "Hủy đơn" });
  });

  it("words the clear-draft confirm", () => {
    expect(confirmCopyFor("clear-draft", dineIn).title).toBe("Xóa các món đang soạn?");
  });

  it("words the table confirm with the real table label", () => {
    expect(confirmCopyFor("abandon-table", dineIn)).toEqual({
      title: "Hủy Bàn 4? Bàn sẽ được trả trống.",
      confirmLabel: "Hủy bàn",
    });
  });

  it("words abandon-table by service number without mentioning freeing tables when no table is assigned", () => {
    const noTable = {
      id: "s3",
      service_number: "S00008",
      service_mode: "DINE_IN",
      tables: [],
    } as SalesServiceSessionResponse;
    expect(confirmCopyFor("abandon-table", noTable)).toEqual({
      title: "Hủy đơn #S00008?",
      confirmLabel: "Hủy cả đơn",
    });
  });
});
