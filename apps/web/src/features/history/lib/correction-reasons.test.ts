import { describe, expect, it } from "bun:test";
import { compReasonLabel, refundReasonLabel, voidReasonLabel } from "./correction-reasons";

describe("correction reason labels", () => {
  it("labels every stored code in Vietnamese", () => {
    for (const code of ["DUPLICATE_PAYMENT", "WRONG_AMOUNT", "WRONG_METHOD", "PAYMENT_RECORDED_IN_ERROR", "OTHER"]) {
      expect(voidReasonLabel(code)).not.toBe(code);
    }
    for (const code of ["CUSTOMER_REQUEST", "ITEM_UNAVAILABLE", "CAFE_ERROR", "OTHER"]) {
      expect(refundReasonLabel(code)).not.toBe(code);
    }
    for (const code of ["CAFE_ERROR", "QUALITY_FAILURE", "SERVICE_RECOVERY", "OTHER"]) {
      expect(compReasonLabel(code)).not.toBe(code);
    }
    expect(voidReasonLabel("WRONG_AMOUNT")).toBe("Sai số tiền");
    expect(refundReasonLabel("CUSTOMER_REQUEST")).toBe("Khách yêu cầu");
    expect(compReasonLabel("CAFE_ERROR")).toBe("Lỗi của quán");
  });

  it("shows an unknown code as stored and nothing for none", () => {
    expect(voidReasonLabel("NEW_CODE")).toBe("NEW_CODE");
    expect(refundReasonLabel(undefined)).toBe("");
  });
});
