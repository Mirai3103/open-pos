import { describe, expect, it } from "bun:test";
import type { StoreBank, StoreProfileResponse } from "@/api/generated/models";
import {
  draftFromProfile,
  fieldForErrorCode,
  filterBanks,
  foldAccountName,
  isDraftDirty,
  previewPayload,
  toUpdateCommand,
  type StoreDraft,
} from "./store-form";

const PROFILE: StoreProfileResponse = {
  store_name: "The MAY Coffee",
  address: "12 Lý Tự Trọng",
  hotline: "0987 654 321",
  transfer_prefix: "MAY",
  wifi_info: "The MAY Guest · MK: 12345678",
  receipt_footer: "Cảm ơn quý khách!",
  vietqr: { bank_bin: "970422", bank_short_name: "MBBank", account_number: "0987654321", account_name: "NGUYEN THU NGAN" },
  updated_at: "2026-12-08T09:00:00+07:00",
};

const BANKS: StoreBank[] = [
  { bin: "970436", code: "VCB", short_name: "Vietcombank", name: "Ngân hàng TMCP Ngoại Thương Việt Nam" },
  { bin: "970422", code: "MB", short_name: "MBBank", name: "Ngân hàng TMCP Quân đội" },
  { bin: "970407", code: "TCB", short_name: "Techcombank", name: "Ngân hàng TMCP Kỹ thương Việt Nam" },
];

describe("draftFromProfile", () => {
  it("copies a configured profile", () => {
    expect(draftFromProfile(PROFILE)).toEqual({
      storeName: "The MAY Coffee",
      address: "12 Lý Tự Trọng",
      hotline: "0987 654 321",
      transferPrefix: "MAY",
      wifiInfo: "The MAY Guest · MK: 12345678",
      receiptFooter: "Cảm ơn quý khách!",
      vietqrEnabled: true,
      bankBin: "970422",
      accountNumber: "0987654321",
      accountName: "NGUYEN THU NGAN",
    });
  });

  it("defaults wifiInfo and receiptFooter to empty strings when missing", () => {
    const draft = draftFromProfile({ ...PROFILE, wifi_info: undefined, receipt_footer: undefined });
    expect(draft.wifiInfo).toBe("");
    expect(draft.receiptFooter).toBe("");
  });

  it("starts VietQR off when unconfigured", () => {
    const draft = draftFromProfile({ ...PROFILE, vietqr: undefined });
    expect(draft.vietqrEnabled).toBe(false);
    expect(draft.bankBin).toBe("");
  });

  it("starts VietQR off when the server sends null", () => {
    const draft = draftFromProfile({ ...PROFILE, vietqr: null });
    expect(draft.vietqrEnabled).toBe(false);
    expect(draft.accountNumber).toBe("");
  });
});

describe("toUpdateCommand", () => {
  it("sends vietqr only when enabled", () => {
    const draft = draftFromProfile(PROFILE);
    expect(toUpdateCommand(draft, "rid").vietqr).toEqual({
      bank_bin: "970422",
      account_number: "0987654321",
      account_name: "NGUYEN THU NGAN",
    });
    const off = toUpdateCommand({ ...draft, vietqrEnabled: false }, "rid");
    expect(off.vietqr).toBeNull();
    expect(off.request_id).toBe("rid");
    expect(off.store_name).toBe("The MAY Coffee");
    expect(off.wifi_info).toBe("The MAY Guest · MK: 12345678");
    expect(off.receipt_footer).toBe("Cảm ơn quý khách!");
  });
});

describe("foldAccountName", () => {
  it("matches the server's folding", () => {
    expect(foldAccountName("Nguyễn Thu Ngân")).toBe("NGUYEN THU NGAN");
    expect(foldAccountName("  đỗ   văn  đạt ")).toBe("DO VAN DAT");
  });
});

describe("isDraftDirty", () => {
  it("compares every field", () => {
    const draft = draftFromProfile(PROFILE);
    expect(isDraftDirty(draft, { ...draft })).toBe(false);
    expect(isDraftDirty(draft, { ...draft, hotline: "1" })).toBe(true);
    expect(isDraftDirty(draft, { ...draft, wifiInfo: "Other Wifi" })).toBe(true);
    expect(isDraftDirty(draft, { ...draft, receiptFooter: "Hẹn gặp lại" })).toBe(true);
  });
});

describe("fieldForErrorCode", () => {
  it("maps each server code to its input", () => {
    expect(fieldForErrorCode("STORE_NAME_INVALID")).toBe("storeName");
    expect(fieldForErrorCode("TRANSFER_PREFIX_INVALID")).toBe("transferPrefix");
    expect(fieldForErrorCode("STORE_WIFI_INFO_INVALID")).toBe("wifiInfo");
    expect(fieldForErrorCode("STORE_RECEIPT_FOOTER_INVALID")).toBe("receiptFooter");
    expect(fieldForErrorCode("VIETQR_BANK_UNKNOWN")).toBe("bankBin");
    expect(fieldForErrorCode("VIETQR_ACCOUNT_NAME_INVALID")).toBe("accountName");
    expect(fieldForErrorCode("FORBIDDEN")).toBeNull();
  });
});

describe("previewPayload", () => {
  it("builds a sample QR from a complete beneficiary", () => {
    const payload = previewPayload(draftFromProfile(PROFILE));
    expect(payload).toContain("0006970422");
    expect(payload).toContain("540545000");
    expect(payload).toContain("0809MAYXXXXXX");
  });

  it("uses the normalized account number and prefix", () => {
    const draft: StoreDraft = { ...draftFromProfile(PROFILE), accountNumber: "0987 654 321", transferPrefix: "qm" };
    expect(previewPayload(draft)).toContain("0808QMXXXXXX");
  });

  it("returns null while VietQR is off or incomplete", () => {
    const draft = draftFromProfile(PROFILE);
    expect(previewPayload({ ...draft, vietqrEnabled: false })).toBeNull();
    expect(previewPayload({ ...draft, bankBin: "" })).toBeNull();
    expect(previewPayload({ ...draft, accountNumber: "123" })).toBeNull();
    expect(previewPayload({ ...draft, transferPrefix: "M" })).toBeNull();
  });

  it("returns null while the holder name is empty or folds to something the server rejects", () => {
    const draft = draftFromProfile(PROFILE);
    expect(previewPayload({ ...draft, accountName: "" })).toBeNull();
    expect(previewPayload({ ...draft, accountName: "A" })).toBeNull();
    expect(previewPayload({ ...draft, accountName: "Nguyễn 2" })).toBeNull();
    expect(previewPayload({ ...draft, accountName: "Nguyễn Thu Ngân" })).not.toBeNull();
  });
});

describe("filterBanks", () => {
  it("matches short name, full name or code, without diacritics", () => {
    expect(filterBanks(BANKS, "mb").map((b) => b.bin)).toEqual(["970422"]);
    expect(filterBanks(BANKS, "ngoai thuong").map((b) => b.bin)).toEqual(["970436"]);
    expect(filterBanks(BANKS, "TCB").map((b) => b.bin)).toEqual(["970407"]);
    expect(filterBanks(BANKS, "  ")).toHaveLength(3);
  });
});
