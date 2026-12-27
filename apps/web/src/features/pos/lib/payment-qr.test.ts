import { describe, expect, it } from "bun:test";
import type { SalesCheckResponse, StoreVietQRBeneficiary } from "@/api/generated/models";
import { buildPaymentQr, withSnapshotAmount } from "./payment-qr";

const BENEFICIARY: StoreVietQRBeneficiary = {
  bank_bin: "970422",
  bank_short_name: "MBBank",
  account_number: "0987654321",
  account_name: "NGUYEN THU NGAN",
};

const CHECK: SalesCheckResponse = { id: "c1", balance_vnd: 45_000, transfer_reference: "MAY7K3QX9" };

describe("buildPaymentQr", () => {
  it("is unconfigured without a beneficiary, whatever the Check", () => {
    expect(buildPaymentQr({ beneficiary: null, check: CHECK, isCommitted: true, canConfigure: true })).toEqual({
      status: "unconfigured",
      canConfigure: true,
    });
  });

  it("treats an undefined beneficiary as unconfigured too", () => {
    expect(buildPaymentQr({ beneficiary: undefined, check: CHECK, isCommitted: true, canConfigure: false })).toEqual({
      status: "unconfigured",
      canConfigure: false,
    });
  });

  it("asks for a commit before the Check exists", () => {
    expect(buildPaymentQr({ beneficiary: BENEFICIARY, check: null, isCommitted: false, canConfigure: false })).toEqual({
      status: "needs-commit",
    });
  });

  it("never draws a QR from a draft, even if a stale Check is passed", () => {
    expect(buildPaymentQr({ beneficiary: BENEFICIARY, check: CHECK, isCommitted: false, canConfigure: false }).status).toBe(
      "needs-commit",
    );
  });

  it("draws the Check's balance and reference once committed", () => {
    const qr = buildPaymentQr({ beneficiary: BENEFICIARY, check: CHECK, isCommitted: true, canConfigure: false });
    expect(qr).toEqual({
      status: "ready",
      payload:
        "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
      bankShortName: "MBBank",
      accountNumber: "0987654321",
      accountName: "NGUYEN THU NGAN",
      reference: "MAY7K3QX9",
      amountVnd: 45_000,
    });
  });

  it("asks for a commit when a committed Check has nothing left to pay or no reference", () => {
    expect(buildPaymentQr({ beneficiary: BENEFICIARY, check: { ...CHECK, balance_vnd: 0 }, isCommitted: true, canConfigure: false }).status).toBe("needs-commit");
    expect(buildPaymentQr({ beneficiary: BENEFICIARY, check: { ...CHECK, transfer_reference: undefined }, isCommitted: true, canConfigure: false }).status).toBe("needs-commit");
  });
});

describe("withSnapshotAmount", () => {
  it("draws the dialog snapshot amount, not the live balance, so the QR matches Tổng cộng", () => {
    const live = { ...CHECK, balance_vnd: 60_000 };
    const qr = buildPaymentQr({
      beneficiary: BENEFICIARY,
      check: withSnapshotAmount(live, 45_000),
      isCommitted: true,
      canConfigure: false,
    });
    expect(qr.status === "ready" && qr.amountVnd).toBe(45_000);
  });

  it("keeps the rest of the Check and passes no Check through", () => {
    expect(withSnapshotAmount(CHECK, 10_000)).toEqual({ ...CHECK, balance_vnd: 10_000 });
    expect(withSnapshotAmount(null, 10_000)).toBeNull();
    expect(withSnapshotAmount(undefined, 10_000)).toBeNull();
  });
});

describe("buildPaymentQr with discounts", () => {
  it("encodes the discounted balance_vnd rather than base_charge_vnd", () => {
    const discounted: SalesCheckResponse = {
      id: "c-disc",
      base_charge_vnd: 200_000,
      discount_vnd: 38_000,
      charge_vnd: 162_000,
      balance_vnd: 162_000,
      transfer_reference: "MAY7K3QX9",
    };
    const qr = buildPaymentQr({
      beneficiary: BENEFICIARY,
      check: discounted,
      isCommitted: true,
      canConfigure: false,
    });
    expect(qr.status).toBe("ready");
    if (qr.status === "ready") {
      expect(qr.amountVnd).toBe(162_000);
      // EMVCo tag 54 = transaction amount (length 06 + "162000")
      expect(qr.payload).toContain("5406162000");
      expect(qr.payload).not.toContain("200000");
    }
  });
});
