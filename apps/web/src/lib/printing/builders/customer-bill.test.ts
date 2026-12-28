import { describe, expect, it } from "bun:test";
import type {
  SalesCheckResponse,
  SalesCompletedSaleResponse,
  SalesServiceSessionResponse,
  StoreProfileResponse,
} from "@/api/generated/models";
import { buildVietQrPayload } from "@/lib/vietqr";
import { formatVND } from "@/lib/utils";
import type {
  PrintBannerBlock,
  PrintDocument,
  PrintHeaderBlock,
  PrintKeyValueBlock,
  PrintMetaBlock,
  PrintNoteBlock,
  PrintQrBlock,
  PrintReceiptItemsBlock,
  PrintSectionBlock,
} from "../types";
import {
  buildCompletedSaleReceiptDocuments,
  buildPaymentReceiptDocuments,
  buildPreCheckDocument,
  buildSamplePaymentReceiptDocument,
  buildSamplePreCheckDocument,
  DEFAULT_RECEIPT_FOOTER,
  NON_FISCAL_DISCLAIMER,
  PRE_CHECK_SUBTITLE,
} from "./customer-bill";
import { renderPrintDocumentHTML } from "../transports/browser-print";

// 2026-12-26T09:45:00Z === 26/12/2026 16:45 in Asia/Ho_Chi_Minh (UTC+7)
const PRINTED_AT = new Date("2026-12-26T09:45:00.000Z");
// 2026-12-26T09:30:00Z === 26/12/2026 16:30 in Asia/Ho_Chi_Minh (UTC+7)
const PAID_AT = "2026-12-26T09:30:00.000Z";
// 2026-12-26T09:20:00Z === 26/12/2026 16:20 in Asia/Ho_Chi_Minh (UTC+7)
const EARLIER_PAID_AT = "2026-12-26T09:20:00.000Z";
// 2026-12-26T09:35:00Z === 26/12/2026 16:35 in Asia/Ho_Chi_Minh (UTC+7)
const COMPLETED_AT = "2026-12-26T09:35:00.000Z";

const FULL_PROFILE: StoreProfileResponse = {
  store_name: "The MAY Coffee",
  address: "123 Nguyễn Huệ, Q.1, TP.HCM",
  hotline: "0901 234 567",
  wifi_info: "MAY_CAFE / 12345678",
  receipt_footer: "Hẹn gặp lại quý khách!\nĐánh giá 5 sao trên Google",
  transfer_prefix: "MAY",
  vietqr: {
    bank_bin: "970422",
    bank_short_name: "MBBank",
    account_number: "0123456789",
    account_name: "NGUYEN VAN A",
  },
};

function findBlock<T extends { type: string }>(
  doc: PrintDocument,
  type: T["type"],
  predicate?: (block: T) => boolean,
): T | undefined {
  return doc.blocks.find(
    (b): b is Extract<PrintDocument["blocks"][number], T> =>
      b.type === type && (!predicate || predicate(b as T)),
  ) as T | undefined;
}

function findBlocks<T extends { type: string }>(doc: PrintDocument, type: T["type"]): T[] {
  return doc.blocks.filter((b): b is Extract<PrintDocument["blocks"][number], T> => b.type === type) as T[];
}

function assertNonFiscalCompliance(doc: PrintDocument): void {
  const serialized = JSON.stringify(doc);
  expect(serialized).not.toContain("HÓA ĐƠN GIÁ TRỊ GIA TĂNG");
  expect(serialized).not.toContain("HÓA ĐƠN BÁN HÀNG");
  expect(serialized).not.toMatch(/\bMST\b/);
  const lastBlock = doc.blocks[doc.blocks.length - 1];
  expect(lastBlock).toEqual({ type: "footer", text: NON_FISCAL_DISCLAIMER });
}

function makeOpenSession(checkOverrides: Partial<SalesCheckResponse> = {}): SalesServiceSessionResponse {
  return {
    id: "sess-1",
    service_number: "12",
    service_mode: "DINE_IN",
    state: "OPEN",
    tables: [{ id: "t-5", name: "Bàn 05" }],
    checks: [
      {
        id: "chk-1",
        state: "OPEN",
        base_charge_vnd: 90_000,
        charge_vnd: 90_000,
        effective_received_vnd: 0,
        balance_vnd: 90_000,
        transfer_reference: "MAY000012",
        allocations: [
          {
            id: "a-1",
            name: "Cà phê sữa đá",
            size_name: "L",
            allocated_quantity: 1,
            committed_quantity: 2,
            committed_total_vnd: 90_000,
            amount_vnd: 45_000,
            modifiers: [
              { option_name: "Ít đường", surcharge_vnd: 0 },
              { option_name: "Trân châu trắng", surcharge_vnd: 10_000 },
            ],
            preparation_note: "  Ít đá  ",
          },
          {
            id: "a-2",
            name: "Cà phê sữa đá",
            size_name: "L",
            allocated_quantity: 1,
            committed_quantity: 2,
            committed_total_vnd: 90_000,
            amount_vnd: 45_000,
            modifiers: [
              { option_name: "Trân châu trắng", surcharge_vnd: 10_000 },
              { option_name: "Ít đường", surcharge_vnd: 0 },
            ],
            preparation_note: "Ít đá",
          },
          {
            id: "a-withdrawn",
            name: "Món đã hủy",
            allocated_quantity: 1,
            amount_vnd: 30_000,
            withdrawn: true,
          },
          {
            id: "a-zero-qty",
            name: "Món 0 số lượng",
            allocated_quantity: 0,
            amount_vnd: 0,
          },
        ],
        ...checkOverrides,
      },
    ],
  };
}

describe("buildPreCheckDocument", () => {
  it("builds a complete pre-check with VietQR, consolidated items, store header/footer, and Asia/Ho_Chi_Minh timestamp", () => {
    const doc = buildPreCheckDocument({
      session: makeOpenSession(),
      storeProfile: FULL_PROFILE,
      actorName: "Trần Thị Bình",
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: true,
    });

    expect(doc).not.toBeNull();
    const d = doc!;
    assertNonFiscalCompliance(d);
    expect(d.kind).toBe("pre_check");
    expect(d.cutAfter).toBe(true);
    expect(d.defaultPaper).toBe("80mm");
    expect(JSON.parse(JSON.stringify(d))).toEqual(d);

    const header = findBlock<PrintHeaderBlock>(d, "header");
    expect(header).toEqual({
      type: "header",
      storeName: "The MAY Coffee",
      title: "PHIẾU TẠM TÍNH",
      lines: ["123 Nguyễn Huệ, Q.1, TP.HCM", "Hotline: 0901 234 567"],
    });

    const notes = findBlocks<PrintNoteBlock>(d, "note");
    expect(notes[0]).toEqual({ type: "note", lines: [PRE_CHECK_SUBTITLE] });
    expect(notes[1]).toEqual({
      type: "note",
      lines: [
        "Wi-Fi: MAY_CAFE / 12345678",
        "Hẹn gặp lại quý khách!",
        "Đánh giá 5 sao trên Google",
      ],
    });

    const meta = findBlock<PrintMetaBlock>(d, "meta");
    expect(meta?.items).toEqual([
      { label: "Đơn", value: "#12 · Bàn 05" },
      { label: "Giờ in", value: "26/12/2026 16:45" },
      { label: "Thu ngân", value: "Trần Thị Bình" },
    ]);

    const items = findBlock<PrintReceiptItemsBlock>(d, "receipt-items")?.items ?? [];
    expect(items).toEqual([
      {
        quantity: 2,
        itemName: "Cà phê sữa đá",
        sizeName: "L",
        modifiers: ["Ít đường", `Trân châu trắng (+${formatVND(10_000)})`],
        note: "Ít đá",
        unitPriceText: formatVND(45_000),
        lineTotalText: formatVND(90_000),
      },
    ]);

    const totals = findBlock<PrintKeyValueBlock>(d, "kv");
    expect(totals?.rows).toEqual([
      { label: "Tổng số món", value: "2 món" },
      { label: "TỔNG CỘNG", value: formatVND(90_000), emphasis: "strong" },
    ]);

    const qr = findBlock<PrintQrBlock>(d, "qr");
    expect(qr).toEqual({
      type: "qr",
      payload: buildVietQrPayload({
        bin: "970422",
        accountNumber: "0123456789",
        amountVnd: 90_000,
        reference: "MAY000012",
      }),
      title: "Quét VietQR để thanh toán",
      lines: [
        "MBBank · 0123456789",
        "NGUYEN VAN A",
        "Nội dung CK: MAY000012",
        `Số tiền: ${formatVND(90_000)}`,
      ],
    });
  });

  it("shows adjustments and partial payments, switching the bold row to CÒN PHẢI THU", () => {
    const doc = buildPreCheckDocument({
      session: makeOpenSession({
        base_charge_vnd: 100_000,
        charge_vnd: 80_000,
        effective_received_vnd: 30_000,
        balance_vnd: 50_000,
      }),
      storeProfile: null,
      printedAt: PRINTED_AT,
      paper: "58mm",
      showQr: false,
    });

    expect(doc).not.toBeNull();
    const d = doc!;
    assertNonFiscalCompliance(d);
    expect(d.defaultPaper).toBe("58mm");

    const header = findBlock<PrintHeaderBlock>(d, "header");
    expect(header?.storeName).toBe("Open POS");
    expect(header?.lines).toBeUndefined();

    const meta = findBlock<PrintMetaBlock>(d, "meta");
    expect(meta?.items).toEqual([
      { label: "Đơn", value: "#12 · Bàn 05" },
      { label: "Giờ in", value: "26/12/2026 16:45" },
    ]);

    const totals = findBlock<PrintKeyValueBlock>(d, "kv");
    expect(totals?.rows).toEqual([
      { label: "Tổng số món", value: "2 món" },
      { label: "Tạm tính", value: formatVND(100_000) },
      { label: "Miễn phí / Giảm trừ", value: `-${formatVND(20_000)}` },
      { label: "Đã thanh toán", value: `-${formatVND(30_000)}` },
      { label: "CÒN PHẢI THU", value: formatVND(50_000), emphasis: "strong" },
    ]);

    const footerNotes = findBlocks<PrintNoteBlock>(d, "note");
    expect(footerNotes[1]).toEqual({ type: "note", lines: [DEFAULT_RECEIPT_FOOTER] });
    expect(findBlock<PrintQrBlock>(d, "qr")).toBeUndefined();
  });

  it("shows Tạm tính + Miễn phí / Giảm trừ with TỔNG CỘNG when there are adjustments but no partial payment", () => {
    const doc = buildPreCheckDocument({
      session: makeOpenSession({
        base_charge_vnd: 100_000,
        charge_vnd: 75_000,
        effective_received_vnd: 0,
        balance_vnd: 75_000,
      }),
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: false,
    });

    const totals = findBlock<PrintKeyValueBlock>(doc!, "kv");
    expect(totals?.rows).toEqual([
      { label: "Tổng số món", value: "2 món" },
      { label: "Tạm tính", value: formatVND(100_000) },
      { label: "Miễn phí / Giảm trừ", value: `-${formatVND(25_000)}` },
      { label: "TỔNG CỘNG", value: formatVND(75_000), emphasis: "strong" },
    ]);
  });

  it("separates allocations with different modifier surcharges, notes, or unit prices and falls back to amount_vnd / allocated_quantity", () => {
    const session = makeOpenSession({
      balance_vnd: 120_000,
      charge_vnd: 120_000,
      base_charge_vnd: 120_000,
      allocations: [
        {
          id: "a-1",
          name: "Trà đào",
          allocated_quantity: 2,
          amount_vnd: 70_000,
          modifiers: [{ option_name: "Thạch", surcharge_vnd: 5_000 }],
        },
        {
          id: "a-2",
          name: "Trà đào",
          allocated_quantity: 1,
          amount_vnd: 40_000,
          modifiers: [{ option_name: "Thạch", surcharge_vnd: 10_000 }],
        },
        {
          id: "a-3",
          name: "Trà đào",
          allocated_quantity: 1,
          amount_vnd: 35_000,
          modifiers: [{ option_name: "Thạch", surcharge_vnd: 5_000 }],
          preparation_note: "Không đá",
        },
      ],
    });

    const doc = buildPreCheckDocument({
      session,
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: false,
    });

    const items = findBlock<PrintReceiptItemsBlock>(doc!, "receipt-items")?.items ?? [];
    expect(items).toEqual([
      {
        quantity: 2,
        itemName: "Trà đào",
        sizeName: null,
        modifiers: [`Thạch (+${formatVND(5_000)})`],
        note: null,
        unitPriceText: formatVND(35_000),
        lineTotalText: formatVND(70_000),
      },
      {
        quantity: 1,
        itemName: "Trà đào",
        sizeName: null,
        modifiers: [`Thạch (+${formatVND(10_000)})`],
        note: null,
        unitPriceText: formatVND(40_000),
        lineTotalText: formatVND(40_000),
      },
      {
        quantity: 1,
        itemName: "Trà đào",
        sizeName: null,
        modifiers: [`Thạch (+${formatVND(5_000)})`],
        note: "Không đá",
        unitPriceText: formatVND(35_000),
        lineTotalText: formatVND(35_000),
      },
    ]);
  });

  it("omits QR when showQr is false, VietQR is incomplete, or transfer_reference is missing, and omits bankShortName prefix when blank", () => {
    const noRef = buildPreCheckDocument({
      session: makeOpenSession({ transfer_reference: "   " }),
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: true,
    });
    expect(findBlock<PrintQrBlock>(noRef!, "qr")).toBeUndefined();

    const noBankBin = buildPreCheckDocument({
      session: makeOpenSession(),
      storeProfile: {
        ...FULL_PROFILE,
        vietqr: { account_number: "0123456789" },
      },
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: true,
    });
    expect(findBlock<PrintQrBlock>(noBankBin!, "qr")).toBeUndefined();

    const noShortName = buildPreCheckDocument({
      session: makeOpenSession(),
      storeProfile: {
        ...FULL_PROFILE,
        vietqr: {
          bank_bin: "970422",
          bank_short_name: "",
          account_number: "0123456789",
          account_name: "",
        },
      },
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: true,
    });
    expect(findBlock<PrintQrBlock>(noShortName!, "qr")?.lines).toEqual([
      "0123456789",
      "Nội dung CK: MAY000012",
      `Số tiền: ${formatVND(90_000)}`,
    ]);
  });

  it("formats TAKEAWAY service mode as Mang về, tableless DINE_IN as Tại chỗ, and skips merged checks when picking default open check", () => {
    const session: SalesServiceSessionResponse = {
      id: "sess-takeaway",
      service_number: "#25",
      service_mode: "TAKEAWAY",
      checks: [
        {
          id: "chk-merged",
          state: "MERGED",
          merged_into_check_id: "chk-live",
          balance_vnd: 50_000,
          allocations: [{ id: "a-m", name: "Merged", allocated_quantity: 1, amount_vnd: 50_000 }],
        },
        {
          id: "chk-paid",
          state: "SETTLED",
          balance_vnd: 0,
          allocations: [{ id: "a-p", name: "Paid", allocated_quantity: 1, amount_vnd: 30_000 }],
        },
        {
          id: "chk-live",
          state: "OPEN",
          balance_vnd: 35_000,
          charge_vnd: 35_000,
          allocations: [{ id: "a-l", name: "Bạc xỉu", allocated_quantity: 1, amount_vnd: 35_000 }],
        },
      ],
    };

    const doc = buildPreCheckDocument({
      session,
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: false,
    });

    expect(findBlock<PrintMetaBlock>(doc!, "meta")?.items[0]).toEqual({
      label: "Đơn",
      value: "#25 · Mang về",
    });
    expect(findBlock<PrintReceiptItemsBlock>(doc!, "receipt-items")?.items[0]?.itemName).toBe("Bạc xỉu");

    const dineInNoTableDoc = buildPreCheckDocument({
      session: { ...session, service_mode: "DINE_IN", tables: [] },
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: false,
    });
    expect(findBlock<PrintMetaBlock>(dineInNoTableDoc!, "meta")?.items[0]).toEqual({
      label: "Đơn",
      value: "#25 · Tại chỗ",
    });
  });

  it("returns null when no check exists, balance_vnd <= 0, or all items are withdrawn", () => {
    expect(
      buildPreCheckDocument({
        session: { id: "s-empty", service_number: "1", checks: [] },
        printedAt: PRINTED_AT,
        paper: "80mm",
        showQr: false,
      }),
    ).toBeNull();

    expect(
      buildPreCheckDocument({
        session: makeOpenSession({ balance_vnd: 0 }),
        printedAt: PRINTED_AT,
        paper: "80mm",
        showQr: false,
      }),
    ).toBeNull();

    expect(
      buildPreCheckDocument({
        session: makeOpenSession({
          allocations: [{ id: "a-w", name: "X", allocated_quantity: 1, amount_vnd: 40_000, withdrawn: true }],
        }),
        printedAt: PRINTED_AT,
        paper: "80mm",
        showQr: false,
      }),
    ).toBeNull();

    expect(
      buildPreCheckDocument({
        session: makeOpenSession(),
        checkId: "non-existent",
        printedAt: PRINTED_AT,
        paper: "80mm",
        showQr: false,
      }),
    ).toBeNull();
  });
});

describe("buildPaymentReceiptDocuments", () => {
  it("builds receipt documents for live settled checks, skips voided payments, handles cash/QR/refunds, and respects isReprint", () => {
    const session: SalesServiceSessionResponse = {
      id: "sess-pay",
      service_number: "18",
      service_mode: "DINE_IN",
      tables: [{ id: "t-3", name: "Bàn 3" }, { id: "t-4", name: "Bàn 4" }],
      checks: [
        {
          id: "chk-settled-1",
          state: "SETTLED",
          base_charge_vnd: 100_000,
          charge_vnd: 80_000,
          balance_vnd: 0,
          total_refunded_vnd: 10_000,
          allocations: [
            { id: "a-1", name: "Americano", allocated_quantity: 2, amount_vnd: 100_000 },
          ],
          payments: [
            {
              id: "p-void",
              method: "CASH",
              applied_amount_vnd: 80_000,
              cash_tendered_vnd: 100_000,
              change_due_vnd: 20_000,
              received_at: PAID_AT,
              void: { reason: "WRONG_AMOUNT" },
            },
            {
              id: "p-cash",
              method: "CASH",
              applied_amount_vnd: 50_000,
              cash_tendered_vnd: 100_000,
              change_due_vnd: 50_000,
              received_at: EARLIER_PAID_AT,
            },
            {
              id: "p-qr",
              method: "MANUAL_QR",
              applied_amount_vnd: 30_000,
              transaction_reference: "FT26360123",
              received_at: PAID_AT,
            },
          ],
        },
        {
          id: "chk-open",
          state: "OPEN",
          balance_vnd: 40_000,
          allocations: [{ id: "a-open", name: "Chưa trả", allocated_quantity: 1, amount_vnd: 40_000 }],
        },
      ],
    };

    const docs = buildPaymentReceiptDocuments({
      session,
      storeProfile: FULL_PROFILE,
      actorName: "Lê Minh",
      isReprint: false,
      printedAt: PRINTED_AT,
      paper: "80mm",
    });

    expect(docs).toHaveLength(1);
    const d = docs[0]!;
    assertNonFiscalCompliance(d);
    expect(d.kind).toBe("payment_receipt");
    expect(d.cutAfter).toBe(true);
    expect(d.defaultPaper).toBe("80mm");
    expect(findBlock<PrintBannerBlock>(d, "banner")).toBeUndefined();
    expect(findBlock<PrintHeaderBlock>(d, "header")?.title).toBe("PHIẾU THANH TOÁN");

    const meta = findBlock<PrintMetaBlock>(d, "meta");
    expect(meta?.items).toEqual([
      { label: "Đơn", value: "#18 · Bàn 3, 4" },
      { label: "Thanh toán", value: "26/12/2026 16:30" },
      { label: "Thu ngân", value: "Lê Minh" },
    ]);

    const kvBlocks = findBlocks<PrintKeyValueBlock>(d, "kv");
    expect(kvBlocks[0]?.rows).toEqual([
      { label: "Tổng số món", value: "2 món" },
      { label: "Tạm tính", value: formatVND(100_000) },
      { label: "Miễn phí / Giảm trừ", value: `-${formatVND(20_000)}` },
      { label: "TỔNG THANH TOÁN", value: formatVND(80_000), emphasis: "strong" },
    ]);

    expect(kvBlocks[1]?.rows).toEqual([
      { label: "Tiền mặt (khách đưa)", value: formatVND(100_000) },
      { label: "Tiền thối", value: formatVND(50_000) },
      { label: "Chuyển khoản (VietQR)", value: formatVND(30_000) },
      { label: "Mã GD", value: "FT26360123", emphasis: "muted" },
      { label: "Đã hoàn tiền", value: `-${formatVND(10_000)}` },
    ]);
  });

  it("handles 100% comped checks and returns [] when no checks are settled", () => {
    const compSession: SalesServiceSessionResponse = {
      id: "sess-comp",
      service_number: "19",
      service_mode: "TAKEAWAY",
      checks: [
        {
          id: "chk-comp",
          state: "OPEN",
          base_charge_vnd: 45_000,
          charge_vnd: 0,
          balance_vnd: 0,
          charge_adjustments: [{ id: "adj-1", kind: "COMP", amount_vnd: 45_000 }],
          allocations: [{ id: "a-1", name: "Matcha Latte", allocated_quantity: 1, amount_vnd: 45_000 }],
          payments: [],
        },
      ],
    };

    const docs = buildPaymentReceiptDocuments({
      session: compSession,
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "58mm",
    });

    expect(docs).toHaveLength(1);
    const kvBlocks = findBlocks<PrintKeyValueBlock>(docs[0]!, "kv");
    expect(kvBlocks[1]?.rows).toEqual([
      { label: "Thanh toán", value: "Miễn phí toàn bộ (0₫)" },
    ]);

    expect(
      buildPaymentReceiptDocuments({
        session: makeOpenSession(),
        storeProfile: FULL_PROFILE,
        printedAt: PRINTED_AT,
        paper: "80mm",
      }),
    ).toEqual([]);
  });

  it("respects explicit checkId and returns [] if that check is not settled", () => {
    const session: SalesServiceSessionResponse = {
      id: "sess-multi",
      service_number: "20",
      service_mode: "TAKEAWAY",
      checks: [
        {
          id: "chk-1",
          state: "SETTLED",
          charge_vnd: 30_000,
          balance_vnd: 0,
          allocations: [{ id: "a-1", name: "Trà đen", allocated_quantity: 1, amount_vnd: 30_000 }],
          payments: [{ id: "p-1", method: "CASH", applied_amount_vnd: 30_000, cash_tendered_vnd: 30_000, change_due_vnd: 0 }],
        },
        {
          id: "chk-2",
          state: "OPEN",
          charge_vnd: 25_000,
          balance_vnd: 25_000,
          allocations: [{ id: "a-2", name: "Trà chanh", allocated_quantity: 1, amount_vnd: 25_000 }],
        },
      ],
    };

    expect(
      buildPaymentReceiptDocuments({
        session,
        checkId: "chk-1",
        printedAt: PRINTED_AT,
        paper: "80mm",
      }),
    ).toHaveLength(1);

    expect(
      buildPaymentReceiptDocuments({
        session,
        checkId: "chk-2",
        printedAt: PRINTED_AT,
        paper: "80mm",
      }),
    ).toEqual([]);
  });
});

describe("buildCompletedSaleReceiptDocuments", () => {
  it("builds multi-check reprint receipts by default, deduplicates post-sale refunds, preserves TỔNG THANH TOÁN, and appends ĐIỀU CHỈNH SAU BÁN on the final check only", () => {
    const sharedRefund = {
      id: "ref-shared",
      method: "MANUAL_QR",
      amount_vnd: 40_000,
      state: "PENDING",
    };

    const sale: SalesCompletedSaleResponse = {
      id: "sale-1",
      service_number: "31",
      service_mode: "DINE_IN",
      table_names: ["Bàn 02"],
      completed_at: COMPLETED_AT,
      completed_by_display_name: "Phạm Hùng",
      checks: [
        {
          id: "c-1",
          state: "SETTLED",
          base_charge_vnd: 50_000,
          charge_vnd: 50_000,
          balance_vnd: 0,
          allocations: [{ id: "a-1", name: "Latte", allocated_quantity: 1, amount_vnd: 50_000 }],
          payments: [
            {
              id: "p-1",
              method: "CASH",
              applied_amount_vnd: 50_000,
              cash_tendered_vnd: 100_000,
              change_due_vnd: 50_000,
              received_at: PAID_AT,
            },
          ],
        },
        {
          id: "c-2",
          state: "SETTLED",
          base_charge_vnd: 70_000,
          charge_vnd: 70_000,
          balance_vnd: 0,
          allocations: [{ id: "a-2", name: "Matcha", allocated_quantity: 1, amount_vnd: 70_000 }],
          payments: [
            {
              id: "p-2",
              method: "MANUAL_QR",
              applied_amount_vnd: 70_000,
            },
          ],
        },
      ],
      post_sale_corrections: [
        {
          comp: { id: "comp-1", amount_vnd: 25_000 },
          outstanding_refund_vnd: 25_000,
          refunds: [sharedRefund],
        },
        {
          adjustment: { id: "adj-2", kind: "COMP", amount_vnd: 15_000 },
          outstanding_refund_vnd: 15_000,
          refunds: [
            sharedRefund,
            {
              id: "ref-done",
              method: "CASH",
              amount_vnd: 10_000,
              state: "COMPLETED",
            },
          ],
        },
      ],
    };

    const docs = buildCompletedSaleReceiptDocuments({
      sale,
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
    });

    expect(docs).toHaveLength(2);
    for (const d of docs) {
      assertNonFiscalCompliance(d);
      expect(d.kind).toBe("payment_receipt");
      expect(findBlock<PrintBannerBlock>(d, "banner")).toEqual({
        type: "banner",
        tone: "alert",
        text: "IN LẠI",
      });
    }

    // Check 1 meta + no post-sale section
    const meta1 = findBlock<PrintMetaBlock>(docs[0]!, "meta");
    expect(meta1?.items).toEqual([
      { label: "Đơn", value: "#31 · Bàn 02" },
      { label: "Phiếu", value: "1/2" },
      { label: "Thanh toán", value: "26/12/2026 16:30" },
      { label: "Giờ in lại", value: "26/12/2026 16:45" },
      { label: "Thu ngân", value: "Phạm Hùng" },
    ]);
    expect(findBlock<PrintSectionBlock>(docs[0]!, "section")).toBeUndefined();

    // Check 2 falls back to completed_at when payment lacks received_at, preserves original TỔNG THANH TOÁN, and appends ĐIỀU CHỈNH SAU BÁN
    const meta2 = findBlock<PrintMetaBlock>(docs[1]!, "meta");
    expect(meta2?.items).toContainEqual({ label: "Phiếu", value: "2/2" });
    expect(meta2?.items).toContainEqual({ label: "Thanh toán", value: "26/12/2026 16:35" });

    const kv2 = findBlocks<PrintKeyValueBlock>(docs[1]!, "kv");
    expect(kv2[0]?.rows).toContainEqual({
      label: "TỔNG THANH TOÁN",
      value: formatVND(70_000),
      emphasis: "strong",
    });

    expect(findBlock<PrintSectionBlock>(docs[1]!, "section")).toEqual({
      type: "section",
      title: "ĐIỀU CHỈNH SAU BÁN",
    });
    expect(kv2[2]?.rows).toEqual([
      { label: "Miễn phí sau bán", value: formatVND(25_000) },
      { label: "Miễn phí sau bán", value: formatVND(15_000) },
      { label: "Hoàn tiền (VietQR)", value: `${formatVND(40_000)} (Chưa hoàn)` },
      { label: "Hoàn tiền (Tiền mặt)", value: formatVND(10_000) },
      { label: "Còn phải hoàn", value: formatVND(40_000), emphasis: "danger" },
    ]);
  });

  it("omits IN LẠI banner and Giờ in lại when isReprint is explicitly false", () => {
    const sale: SalesCompletedSaleResponse = {
      id: "sale-orig",
      service_number: "32",
      service_mode: "TAKEAWAY",
      completed_at: COMPLETED_AT,
      checks: [
        {
          id: "c-1",
          charge_vnd: 35_000,
          balance_vnd: 0,
          allocations: [{ id: "a-1", name: "Cà phê đen", allocated_quantity: 1, amount_vnd: 35_000 }],
          payments: [
            { id: "p-1", method: "CASH", applied_amount_vnd: 35_000, cash_tendered_vnd: 50_000, change_due_vnd: 15_000 },
          ],
        },
      ],
    };

    const docs = buildCompletedSaleReceiptDocuments({
      sale,
      isReprint: false,
      printedAt: PRINTED_AT,
      paper: "58mm",
    });

    expect(docs).toHaveLength(1);
    expect(findBlock<PrintBannerBlock>(docs[0]!, "banner")).toBeUndefined();
    const meta = findBlock<PrintMetaBlock>(docs[0]!, "meta");
    expect(meta?.items.find((i) => i.label === "Giờ in lại")).toBeUndefined();
    expect(meta?.items.find((i) => i.label === "Phiếu")).toBeUndefined();
  });
});

describe("sample receipt builders", () => {
  it("builds sample pre-check using live profile with VietQR when configured and falls back to Open POS Cafe when null", () => {
    const withProfile = buildSamplePreCheckDocument(FULL_PROFILE, "80mm", true);
    assertNonFiscalCompliance(withProfile);
    expect(withProfile.kind).toBe("pre_check");
    expect(findBlock<PrintHeaderBlock>(withProfile, "header")?.storeName).toBe("The MAY Coffee");
    const items = findBlock<PrintReceiptItemsBlock>(withProfile, "receipt-items")?.items ?? [];
    expect(items).toHaveLength(2);
    expect(items[0]?.itemName).toBe("Cà phê sữa đá");
    expect(items[0]?.sizeName).toBe("L");
    expect(items[0]?.modifiers.some((m) => m.includes("Trân châu trắng"))).toBe(true);
    expect(items[1]?.itemName).toBe("Bánh sừng bò");
    const qr = findBlock<PrintQrBlock>(withProfile, "qr");
    expect(qr).toBeDefined();
    expect(qr?.lines?.some((l) => l.includes("MAY000001"))).toBe(true);

    const noQr = buildSamplePreCheckDocument(FULL_PROFILE, "58mm", false);
    expect(noQr.defaultPaper).toBe("58mm");
    expect(findBlock<PrintQrBlock>(noQr, "qr")).toBeUndefined();

    const fallback = buildSamplePreCheckDocument(null, "80mm", true);
    expect(findBlock<PrintHeaderBlock>(fallback, "header")?.storeName).toBe("Open POS Cafe");
    expect(findBlock<PrintQrBlock>(fallback, "qr")).toBeUndefined();
    expect(findBlocks<PrintNoteBlock>(fallback, "note")[1]?.lines).toEqual([DEFAULT_RECEIPT_FOOTER]);
  });

  it("builds sample payment receipt using live profile and falls back to Open POS Cafe when null", () => {
    const withProfile = buildSamplePaymentReceiptDocument(FULL_PROFILE, "80mm");
    assertNonFiscalCompliance(withProfile);
    expect(withProfile.kind).toBe("payment_receipt");
    expect(findBlock<PrintBannerBlock>(withProfile, "banner")).toBeUndefined();
    expect(findBlock<PrintHeaderBlock>(withProfile, "header")?.storeName).toBe("The MAY Coffee");
    expect(findBlock<PrintReceiptItemsBlock>(withProfile, "receipt-items")?.items).toHaveLength(2);

    const fallback = buildSamplePaymentReceiptDocument(undefined, "58mm");
    expect(fallback.defaultPaper).toBe("58mm");
    expect(findBlock<PrintHeaderBlock>(fallback, "header")?.storeName).toBe("Open POS Cafe");
    expect(findBlocks<PrintNoteBlock>(fallback, "note")[0]?.lines).toEqual([DEFAULT_RECEIPT_FOOTER]);
  });
});

describe("promotion discounts on customer slips", () => {
  const PAPERS = ["80mm", "58mm"] as const;
  const money = (vnd: number) => formatVND(vnd);
  const off = (vnd: number) => `-${formatVND(vnd)}`;

  const coffee = (id = "a-coffee", quantity = 2) => ({
    id,
    name: "Cà phê sữa",
    allocated_quantity: quantity,
    committed_quantity: 2,
    committed_total_vnd: 100_000,
    amount_vnd: quantity * 50_000,
  });
  const cake = {
    id: "a-cake",
    name: "Bánh",
    allocated_quantity: 1,
    committed_quantity: 1,
    committed_total_vnd: 100_000,
    amount_vnd: 100_000,
  };
  const itemDiscount = (...shares: [string, number][]) => ({
    id: "d-item",
    scope: "ITEM" as const,
    promotion_name: "Cà phê -20%",
    amount_vnd: shares.reduce((sum, [, amount]) => sum + amount, 0),
    allocations: shares.map(([charge_allocation_id, amount_vnd]) => ({ charge_allocation_id, amount_vnd })),
  });
  const billDiscount = (amount_vnd: number, name = "Bill lớn -10%") => ({
    id: "d-bill",
    scope: "BILL" as const,
    promotion_name: name,
    amount_vnd,
  });

  const specCheck = (over: Partial<SalesCheckResponse> = {}): SalesCheckResponse => ({
    id: "chk-1",
    state: "OPEN",
    base_charge_vnd: 200_000,
    discount_vnd: 38_000,
    charge_vnd: 162_000,
    effective_received_vnd: 0,
    balance_vnd: 162_000,
    allocations: [coffee(), cake],
    discounts: [itemDiscount(["a-coffee", 20_000]), billDiscount(18_000)],
    ...over,
  });
  const cash: NonNullable<SalesCheckResponse["payments"]> = [
    { id: "p1", method: "CASH", applied_amount_vnd: 162_000, cash_tendered_vnd: 200_000, change_due_vnd: 38_000 },
  ];
  const settled = (over: Partial<SalesCheckResponse> = {}) =>
    specCheck({ state: "SETTLED", balance_vnd: 0, effective_received_vnd: 162_000, payments: cash, ...over });
  const session = (...checks: SalesCheckResponse[]): SalesServiceSessionResponse => ({
    id: "sess-1",
    service_number: "12",
    service_mode: "TAKEAWAY",
    checks,
  });

  const preCheck = (check: SalesCheckResponse, paper: "80mm" | "58mm" = "80mm") =>
    buildPreCheckDocument({ session: session(check), paper, showQr: false, printedAt: PRINTED_AT })!;
  const receipt = (check: SalesCheckResponse, paper: "80mm" | "58mm" = "80mm") =>
    buildPaymentReceiptDocuments({ session: session(check), paper, printedAt: PRINTED_AT })[0]!;
  const reprint = (check: SalesCheckResponse, paper: "80mm" | "58mm" = "80mm", corrections: object[] = []) =>
    buildCompletedSaleReceiptDocuments({
      sale: { id: "sale-1", service_number: "12", checks: [check], post_sale_corrections: corrections },
      paper,
      printedAt: PRINTED_AT,
    })[0]!;

  const itemsOf = (doc: PrintDocument) => findBlock<PrintReceiptItemsBlock>(doc, "receipt-items")!.items;
  const kvRows = (doc: PrintDocument, index = 0) =>
    (findBlocks<PrintKeyValueBlock>(doc, "kv")[index]?.rows ?? []).map((row) => [row.label, row.value]);

  const SPEC_ROWS = [
    ["Tổng số món", "3 món"],
    ["Tạm tính", money(200_000)],
    ["Giảm giá món", off(20_000)],
    ["Bill lớn -10%", off(18_000)],
  ];

  for (const paper of PAPERS) {
    it(`prints the spec example on the pre-check, receipt and reprint at ${paper}`, () => {
      const docs = [
        { doc: preCheck(specCheck(), paper), total: "TỔNG CỘNG" },
        { doc: receipt(settled(), paper), total: "TỔNG THANH TOÁN" },
        { doc: reprint(settled(), paper), total: "TỔNG THANH TOÁN" },
      ];
      for (const { doc, total } of docs) {
        const [coffeeRow, cakeRow] = itemsOf(doc);
        expect(coffeeRow!.lineTotalText).toBe(money(100_000));
        expect(coffeeRow!.discounts).toEqual([{ label: "Cà phê -20%", amountText: off(20_000) }]);
        expect(cakeRow!.discounts).toBeUndefined();
        expect(kvRows(doc)).toEqual([...SPEC_ROWS, [total, money(162_000)]]);
        expect(doc.defaultPaper).toBe(paper);
      }
    });
  }

  it("reconciles a cancellation on a locked bill with the refund", () => {
    const doc = receipt(
      settled({
        charge_vnd: 72_000,
        total_refunded_vnd: 90_000,
        charge_adjustments: [{ id: "j1", kind: "CANCELLATION", amount_vnd: 90_000 }],
      }),
    );
    expect(kvRows(doc)).toEqual([...SPEC_ROWS, ["Hủy món", off(90_000)], ["TỔNG THANH TOÁN", money(72_000)]]);
    expect(kvRows(doc, 1)).toEqual([
      ["Tiền mặt (khách đưa)", money(200_000)],
      ["Tiền thối", money(38_000)],
      ["Đã hoàn tiền", off(90_000)],
    ]);
  });

  it("keeps Đã thanh toán and CÒN PHẢI THU on a partially paid pre-check", () => {
    const doc = preCheck(specCheck({ effective_received_vnd: 100_000, balance_vnd: 62_000 }));
    expect(kvRows(doc)).toEqual([...SPEC_ROWS, ["Đã thanh toán", off(100_000)], ["CÒN PHẢI THU", money(62_000)]]);
  });

  it("sums one consolidated line's discounts per promotion name", () => {
    const allocations = [coffee("a-1", 1), coffee("a-2", 1)];
    const half = preCheck(
      specCheck({
        base_charge_vnd: 100_000,
        charge_vnd: 90_000,
        balance_vnd: 90_000,
        allocations,
        discounts: [itemDiscount(["a-2", 10_000])],
      }),
    );
    expect(itemsOf(half)).toHaveLength(1);
    expect(itemsOf(half)[0]!.quantity).toBe(2);
    expect(itemsOf(half)[0]!.discounts).toEqual([{ label: "Cà phê -20%", amountText: off(10_000) }]);

    const both = preCheck(
      specCheck({ allocations, discounts: [itemDiscount(["a-1", 10_000], ["a-2", 10_000])] }),
    );
    expect(itemsOf(both)[0]!.discounts).toEqual([{ label: "Cà phê -20%", amountText: off(20_000) }]);
  });

  it("gives each Check of a split bill its own discounts", () => {
    const docs = buildPaymentReceiptDocuments({
      session: session(
        settled({
          id: "chk-1",
          base_charge_vnd: 100_000,
          charge_vnd: 72_000,
          allocations: [coffee()],
          discounts: [itemDiscount(["a-coffee", 20_000]), billDiscount(8_000)],
        }),
        settled({
          id: "chk-2",
          base_charge_vnd: 100_000,
          charge_vnd: 90_000,
          allocations: [cake],
          discounts: [billDiscount(10_000)],
        }),
      ),
      paper: "80mm",
      printedAt: PRINTED_AT,
    });
    expect(docs).toHaveLength(2);
    expect(kvRows(docs[0]!)).toEqual([
      ["Tổng số món", "2 món"],
      ["Tạm tính", money(100_000)],
      ["Giảm giá món", off(20_000)],
      ["Bill lớn -10%", off(8_000)],
      ["TỔNG THANH TOÁN", money(72_000)],
    ]);
    expect(kvRows(docs[1]!)).toEqual([
      ["Tổng số món", "1 món"],
      ["Tạm tính", money(100_000)],
      ["Bill lớn -10%", off(10_000)],
      ["TỔNG THANH TOÁN", money(90_000)],
    ]);
    expect(itemsOf(docs[1]!)[0]!.discounts).toBeUndefined();
  });

  it("says nothing was collected for a bill a promotion brought to 0", () => {
    const free = specCheck({
      state: "SETTLED",
      charge_vnd: 0,
      balance_vnd: 0,
      discounts: [billDiscount(200_000, "Miễn phí khai trương")],
    });
    for (const doc of [receipt(free), reprint(free)]) {
      expect(kvRows(doc)).toEqual([
        ["Tổng số món", "3 món"],
        ["Tạm tính", money(200_000)],
        ["Miễn phí khai trương", off(200_000)],
        ["TỔNG THANH TOÁN", money(0)],
      ]);
      expect(kvRows(doc, 1)).toEqual([["Thanh toán", "Miễn phí toàn bộ (0₫)"]]);
    }
  });

  it("reprints a discounted bill with its post-sale correction", () => {
    const doc = reprint(settled(), "58mm", [
      { comp: { id: "c1", amount_vnd: 90_000 }, outstanding_refund_vnd: 90_000 },
    ]);
    expect(kvRows(doc)).toEqual([...SPEC_ROWS, ["TỔNG THANH TOÁN", money(162_000)]]);
    expect(kvRows(doc, 2)).toEqual([
      ["Miễn phí sau bán", money(90_000)],
      ["Còn phải hoàn", money(90_000)],
    ]);
  });

  it("leaves an undiscounted bill with an adjustment on the single reduction row", () => {
    const doc = preCheck(
      specCheck({
        charge_vnd: 110_000,
        balance_vnd: 110_000,
        discounts: [],
        charge_adjustments: [{ id: "j1", kind: "CANCELLATION", amount_vnd: 90_000 }],
      }),
    );
    expect(kvRows(doc)).toEqual([
      ["Tổng số món", "3 món"],
      ["Tạm tính", money(200_000)],
      ["Miễn phí / Giảm trừ", off(90_000)],
      ["TỔNG CỘNG", money(110_000)],
    ]);
    for (const item of itemsOf(doc)) expect("discounts" in item).toBe(false);
  });

  for (const paper of PAPERS) {
    it(`prints long promotion names under their line at ${paper}`, () => {
      const name = `Mừng khai trương <đợt 1> giảm giá cà phê ${"rất ".repeat(12)}dài`;
      const doc = preCheck(
        specCheck({ discounts: [{ ...itemDiscount(["a-coffee", 20_000]), promotion_name: name }] }),
        paper,
      );
      const html = renderPrintDocumentHTML(doc, paper);
      const escaped = name.replace("<", "&lt;").replace(">", "&gt;");
      expect(html).toContain(
        `<div class="open-pos-print-receipt-item-discount"><span class="open-pos-print-receipt-item-discount-name">${escaped}</span><span class="open-pos-print-receipt-item-discount-amount">${off(20_000)}</span></div>`,
      );
    });
  }

  it("styles discount names to wrap and amounts to stay whole", async () => {
    const css = await Bun.file(new URL("../print.css", import.meta.url)).text();
    const rule = (selector: string) =>
      css.slice(css.indexOf(`${selector} {`)).split("}")[0] ?? "";
    expect(rule(".open-pos-print-receipt-item-discount-name")).toContain("overflow-wrap: anywhere");
    expect(rule(".open-pos-print-receipt-item-discount-name")).toContain("min-width: 0");
    expect(rule(".open-pos-print-receipt-item-discount-amount")).toContain("white-space: nowrap");
    expect(rule(".open-pos-print-kv-label")).toContain("overflow-wrap: anywhere");
  });
});

describe("manual discounts and order_note privacy (Spec §6)", () => {
  const SECRET_ORDER_NOTE = "KHACH_VIP_NOI_BO_ORDER_NOTE";
  const SECRET_ITEM_REASON = "LY_DO_GIAM_MON_NOI_BO";
  const SECRET_BILL_REASON = "LY_DO_GIAM_DON_NOI_BO";

  function makeManualCheck(state: "OPEN" | "SETTLED"): SalesCheckResponse {
    return {
      id: "chk-manual",
      state,
      base_charge_vnd: 200_000,
      discount_vnd: 38_000,
      charge_vnd: 162_000,
      effective_received_vnd: state === "SETTLED" ? 162_000 : 0,
      balance_vnd: state === "SETTLED" ? 0 : 162_000,
      manual_discount: {
        kind: "PERCENT",
        value: 10,
        reason: SECRET_BILL_REASON,
      },
      allocations: [
        {
          id: "a-coffee",
          name: "Cà phê sữa",
          allocated_quantity: 2,
          committed_quantity: 2,
          committed_total_vnd: 100_000,
          amount_vnd: 100_000,
          manual_discount: {
            kind: "PERCENT",
            value: 20,
            reason: SECRET_ITEM_REASON,
          },
        },
        {
          id: "a-cake",
          name: "Bánh",
          allocated_quantity: 1,
          committed_quantity: 1,
          committed_total_vnd: 100_000,
          amount_vnd: 100_000,
        },
      ],
      discounts: [
        {
          id: "d-manual-item",
          scope: "ITEM",
          source: "MANUAL",
          promotion_name: "Giảm giá",
          amount_vnd: 20_000,
          reason: SECRET_ITEM_REASON,
          allocations: [{ charge_allocation_id: "a-coffee", amount_vnd: 20_000 }],
        } as never,
        {
          id: "d-manual-bill",
          scope: "BILL",
          source: "MANUAL",
          promotion_name: "Chiết khấu đơn",
          amount_vnd: 18_000,
          reason: SECRET_BILL_REASON,
          allocations: [
            { charge_allocation_id: "a-coffee", amount_vnd: 8_000 },
            { charge_allocation_id: "a-cake", amount_vnd: 10_000 },
          ],
        } as never,
      ],
      payments:
        state === "SETTLED"
          ? [
              {
                id: "p-1",
                method: "CASH",
                applied_amount_vnd: 162_000,
                cash_tendered_vnd: 200_000,
                change_due_vnd: 38_000,
                received_at: PAID_AT,
              },
            ]
          : [],
    };
  }

  function assertSpec6(doc: PrintDocument, paper: "80mm" | "58mm"): void {
    const serialized = JSON.stringify(doc);
    const html = renderPrintDocumentHTML(doc, paper);

    expect(serialized).not.toContain(SECRET_ORDER_NOTE);
    expect(serialized).not.toContain(SECRET_ITEM_REASON);
    expect(serialized).not.toContain(SECRET_BILL_REASON);
    expect(html).not.toContain(SECRET_ORDER_NOTE);
    expect(html).not.toContain(SECRET_ITEM_REASON);
    expect(html).not.toContain(SECRET_BILL_REASON);
    expect(html).not.toContain("Giảm giá tay");

    const receiptItems = findBlock<PrintReceiptItemsBlock>(doc, "receipt-items")?.items ?? [];
    const coffee = receiptItems.find((r) => r.itemName === "Cà phê sữa");
    expect(coffee?.discounts).toEqual([{ label: "Giảm giá", amountText: `-${formatVND(20_000)}` }]);

    const kv = findBlock<PrintKeyValueBlock>(doc, "kv")?.rows ?? [];
    expect(kv).toContainEqual({ label: "Giảm giá", value: `-${formatVND(20_000)}` });
    expect(kv).toContainEqual({ label: "Chiết khấu đơn", value: `-${formatVND(18_000)}` });
  }

  it("excludes order_note and manual discount reasons on pre-check bills", () => {
    const doc = buildPreCheckDocument({
      session: {
        ...makeOpenSession(),
        order_note: SECRET_ORDER_NOTE,
        checks: [makeManualCheck("OPEN")],
      },
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
      showQr: false,
    });
    expect(doc).not.toBeNull();
    assertSpec6(doc!, "80mm");
  });

  it("excludes order_note and manual discount reasons on live payment receipts", () => {
    const docs = buildPaymentReceiptDocuments({
      session: {
        ...makeOpenSession(),
        order_note: SECRET_ORDER_NOTE,
        checks: [makeManualCheck("SETTLED")],
      },
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "58mm",
    });
    expect(docs).toHaveLength(1);
    assertSpec6(docs[0]!, "58mm");
  });

  it("excludes order_note and manual discount reasons on completed sale receipts", () => {
    const sale: SalesCompletedSaleResponse = {
      id: "sale-manual",
      service_number: "99",
      service_mode: "TAKEAWAY",
      completed_at: COMPLETED_AT,
      order_note: SECRET_ORDER_NOTE,
      checks: [makeManualCheck("SETTLED")],
    };
    const docs = buildCompletedSaleReceiptDocuments({
      sale,
      storeProfile: FULL_PROFILE,
      printedAt: PRINTED_AT,
      paper: "80mm",
    });
    expect(docs).toHaveLength(1);
    assertSpec6(docs[0]!, "80mm");
  });
});
