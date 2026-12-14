import { describe, expect, it } from "bun:test";
import { buildVietQrPayload, crc16Ccitt } from "./vietqr";

/** Splits a TLV string into [id, value] pairs, for structural checks. */
function parseTlv(payload: string): [string, string][] {
  const out: [string, string][] = [];
  let i = 0;
  while (i < payload.length) {
    const id = payload.slice(i, i + 2);
    const len = Number.parseInt(payload.slice(i + 2, i + 4), 10);
    out.push([id, payload.slice(i + 4, i + 4 + len)]);
    i += 4 + len;
  }
  return out;
}

describe("crc16Ccitt", () => {
  it("matches the CRC-16/CCITT-FALSE check value", () => {
    expect(crc16Ccitt("123456789")).toBe("29B1");
  });

  it("pads to four uppercase hex digits", () => {
    expect(crc16Ccitt("")).toBe("FFFF");
  });
});

describe("buildVietQrPayload", () => {
  it("builds the MB Bank example", () => {
    expect(
      buildVietQrPayload({
        bin: "970422",
        accountNumber: "0987654321",
        amountVnd: 45_000,
        reference: "MAY7K3QX9",
      }),
    ).toBe(
      "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
    );
  });

  it("builds the Vietcombank example", () => {
    expect(
      buildVietQrPayload({
        bin: "970436",
        accountNumber: "1234567890123",
        amountVnd: 1_000_000,
        reference: "QMABCDEF",
      }),
    ).toBe(
      "00020101021238570010A00000072701270006970436011312345678901230208QRIBFTTA5303704540710000005802VN62120808QMABCDEF6304D318",
    );
  });

  it("orders the tags and nests the beneficiary", () => {
    const payload = buildVietQrPayload({
      bin: "970422",
      accountNumber: "0987654321",
      amountVnd: 12_000,
      reference: "MAYABCDEF",
    });
    const tags = parseTlv(payload);
    expect(tags.map(([id]) => id)).toEqual(["00", "01", "38", "53", "54", "58", "62", "63"]);
    const merchant = parseTlv(tags[2][1]);
    expect(merchant).toEqual([
      ["00", "A000000727"],
      ["01", "000697042201100987654321"],
      ["02", "QRIBFTTA"],
    ]);
    expect(tags[4][1]).toBe("12000");
    expect(parseTlv(tags[6][1])).toEqual([["08", "MAYABCDEF"]]);
  });

  it("ends with a CRC over everything before it", () => {
    const payload = buildVietQrPayload({
      bin: "970422",
      accountNumber: "0987654321",
      amountVnd: 1,
      reference: "MAYXXXXXX",
    });
    expect(payload.slice(-4)).toBe(crc16Ccitt(payload.slice(0, -4)));
  });

  it("refuses an amount that is not a positive whole number", () => {
    const base = { bin: "970422", accountNumber: "0987654321", reference: "MAYXXXXXX" };
    expect(() => buildVietQrPayload({ ...base, amountVnd: 0 })).toThrow();
    expect(() => buildVietQrPayload({ ...base, amountVnd: 12.5 })).toThrow();
  });
});
