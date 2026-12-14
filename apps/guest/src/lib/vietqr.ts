/**
 * The VietQR (EMVCo / NAPAS) payload for a bank transfer to the cafe's
 * account, built on the device so the QR works without Internet (ADR-069).
 *
 * Kept self-contained inside `apps/guest` so the guest SPA has zero
 * dependencies on `apps/web`.
 */
export interface VietQrInput {
  /** NAPAS BIN of the beneficiary bank, 6 digits. */
  bin: string;
  accountNumber: string;
  /** Whole VND, > 0. */
  amountVnd: number;
  /** The Check's Transfer Reference, carried as the purpose of transaction. */
  reference: string;
}

const NAPAS_GUID = "A000000727";
const SERVICE_TO_ACCOUNT = "QRIBFTTA";

function field(id: string, value: string): string {
  if (value.length > 99) {
    throw new Error(`VietQR field ${id} is longer than 99 characters`);
  }
  return id + String(value.length).padStart(2, "0") + value;
}

/** CRC-16/CCITT-FALSE over the UTF-8 bytes, as 4 uppercase hex digits. */
export function crc16Ccitt(input: string): string {
  let crc = 0xffff;
  for (const byte of new TextEncoder().encode(input)) {
    crc ^= byte << 8;
    for (let i = 0; i < 8; i += 1) {
      crc = crc & 0x8000 ? (crc << 1) ^ 0x1021 : crc << 1;
      crc &= 0xffff;
    }
  }
  return crc.toString(16).toUpperCase().padStart(4, "0");
}

export function buildVietQrPayload({ bin, accountNumber, amountVnd, reference }: VietQrInput): string {
  if (!Number.isInteger(amountVnd) || amountVnd <= 0) {
    throw new Error("VietQR amount must be a positive whole number of VND");
  }
  const beneficiary = field("00", bin) + field("01", accountNumber);
  const merchant = field("00", NAPAS_GUID) + field("01", beneficiary) + field("02", SERVICE_TO_ACCOUNT);
  const body =
    field("00", "01") +
    field("01", "12") +
    field("38", merchant) +
    field("53", "704") +
    field("54", String(amountVnd)) +
    field("58", "VN") +
    field("62", field("08", reference)) +
    "6304";
  return body + crc16Ccitt(body);
}
