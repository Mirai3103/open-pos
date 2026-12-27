import type {
  StoreBank,
  StoreProfileResponse,
  StoreUpdateProfileCommand,
} from "@/api/generated/models";
import { normalizeVietnamese } from "@/lib/search";
import { buildVietQrPayload } from "@/lib/vietqr";

/** Required by PUT /store/profile and the Quản lý tab (ADR-067). */
export const STORE_CAPABILITY = "store.administer";

export interface StoreDraft {
  storeName: string;
  address: string;
  hotline: string;
  transferPrefix: string;
  wifiInfo: string;
  receiptFooter: string;
  vietqrEnabled: boolean;
  bankBin: string;
  accountNumber: string;
  accountName: string;
}

export type StoreField =
  | "storeName"
  | "address"
  | "hotline"
  | "transferPrefix"
  | "wifiInfo"
  | "receiptFooter"
  | "bankBin"
  | "accountNumber"
  | "accountName";

export function draftFromProfile(profile: StoreProfileResponse | null): StoreDraft {
  const qr = profile?.vietqr ?? null;
  return {
    storeName: profile?.store_name ?? "",
    address: profile?.address ?? "",
    hotline: profile?.hotline ?? "",
    transferPrefix: profile?.transfer_prefix ?? "",
    wifiInfo: profile?.wifi_info ?? "",
    receiptFooter: profile?.receipt_footer ?? "",
    vietqrEnabled: qr !== null,
    bankBin: qr?.bank_bin ?? "",
    accountNumber: qr?.account_number ?? "",
    accountName: qr?.account_name ?? "",
  };
}

/** The server normalizes too; the client sends what the Manager typed. */
export function toUpdateCommand(draft: StoreDraft, requestId: string): StoreUpdateProfileCommand {
  return {
    request_id: requestId,
    store_name: draft.storeName,
    address: draft.address,
    hotline: draft.hotline,
    transfer_prefix: draft.transferPrefix,
    wifi_info: draft.wifiInfo,
    receipt_footer: draft.receiptFooter,
    vietqr: draft.vietqrEnabled
      ? { bank_bin: draft.bankBin, account_number: draft.accountNumber, account_name: draft.accountName }
      : null,
  };
}

/** The holder name as banks show it; mirrors store.FoldAccountName. */
export function foldAccountName(input: string): string {
  return normalizeVietnamese(input).toUpperCase();
}

export function isDraftDirty(a: StoreDraft, b: StoreDraft): boolean {
  return (Object.keys(a) as (keyof StoreDraft)[]).some((key) => a[key] !== b[key]);
}

const FIELD_BY_CODE: Record<string, StoreField> = {
  STORE_NAME_INVALID: "storeName",
  STORE_ADDRESS_INVALID: "address",
  STORE_HOTLINE_INVALID: "hotline",
  STORE_WIFI_INFO_INVALID: "wifiInfo",
  STORE_RECEIPT_FOOTER_INVALID: "receiptFooter",
  TRANSFER_PREFIX_INVALID: "transferPrefix",
  VIETQR_BANK_UNKNOWN: "bankBin",
  VIETQR_ACCOUNT_NUMBER_INVALID: "accountNumber",
  VIETQR_ACCOUNT_NAME_INVALID: "accountName",
};

export function fieldForErrorCode(code: string): StoreField | null {
  return FIELD_BY_CODE[code] ?? null;
}

/** The sample bill the preview QR carries. */
export const SAMPLE_AMOUNT_VND = 45_000;

/**
 * A real QR for the sample bill, or null while the beneficiary is off or not
 * yet valid. "XXXXXX" stands in for a Check's code (X is in the alphabet).
 */
export function previewPayload(draft: StoreDraft): string | null {
  if (!draft.vietqrEnabled) return null;
  const bin = draft.bankBin.trim();
  const account = draft.accountNumber.replace(/\s+/g, "").toUpperCase();
  const prefix = draft.transferPrefix.trim().toUpperCase();
  const holder = foldAccountName(draft.accountName);
  if (
    !/^[0-9]{6}$/.test(bin) ||
    !/^[0-9A-Z]{6,19}$/.test(account) ||
    !/^[A-Z]{2,5}$/.test(prefix) ||
    !/^[A-Z ]{2,50}$/.test(holder)
  ) {
    return null;
  }
  return buildVietQrPayload({ bin, accountNumber: account, amountVnd: SAMPLE_AMOUNT_VND, reference: `${prefix}XXXXXX` });
}

export function filterBanks(banks: readonly StoreBank[], query: string): StoreBank[] {
  const q = normalizeVietnamese(query);
  if (!q) return [...banks];
  // Match at a word start, so "mb" finds MBBank without also finding Vietcombank.
  return banks.filter((b) =>
    [b.short_name, b.name, b.code].some((value) => ` ${normalizeVietnamese(value ?? "")}`.includes(` ${q}`)),
  );
}
