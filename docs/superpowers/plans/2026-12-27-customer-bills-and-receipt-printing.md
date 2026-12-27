# Customer Bills & Receipt Printing (Operational Printing Spec 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship Customer Pre-check slips (*Phiếu tạm tính*, with optional offline VietQR) and Payment Receipts (*Phiếu thanh toán*, live & `[IN LẠI]` reprints across POS and `/history`), backed by `StoreProfile` receipt customization (`wifi_info`, `receipt_footer`), hardware-agnostic `PrintDocument` AST blocks (`receipt-items`, `qr`), per-device `/settings` controls, and single-batch Takeaway print coordination with Spec 1.

**Architecture:** Extend `apps/server/internal/store` (`store_profile` migration `000033`) with two optional columns (`wifi_info`, `receipt_footer`) kept strictly off `/store/public-profile`. Extend `apps/web/src/lib/printing/` (`ADR-088` & `ADR-090`) with `receipt-items` and `qr` AST blocks (rendered as inline black-on-white SVG via existing `qrcode.react` + `react-dom/server`, zero new dependencies) and pure builders in `builders/customer-bill.ts`. Orchestrate all customer receipt printing and Takeaway single-batch coordination (`[receiptDoc, ...kitchenDocs]`) in `apps/web/src/features/printing/use-customer-bill-print.ts`, wired across POS, `/history`, `/settings`, and `/manage/store`.

**Tech Stack:** Go (Echo, sqlc, pgx, testify), PostgreSQL migrations, TypeScript / React 19, Zustand (`persist`), TanStack Query, `qrcode.react` + `react-dom/server`, Bun test (`bun test`), Taskfile (`task codegen`, `task check`).

**Spec:** [`docs/superpowers/specs/2026-12-27-customer-bills-and-receipt-printing-design.md`](../specs/2026-12-27-customer-bills-and-receipt-printing-design.md)

## Global Constraints

- **No Store Feature flag:** Customer bill & receipt printing is always available store-wide (no `store_features` toggle).
- **Non-fiscal boundary:** Never render `"HÓA ĐƠN GIÁ TRỊ GIA TĂNG"`, `"HÓA ĐƠN BÁN HÀNG"`, or tax IDs. Pre-checks use title `"PHIẾU TẠM TÍNH"` + subtitle `"Chưa thanh toán — Vui lòng kiểm tra trước khi thanh toán"`. Payment receipts use title `"PHIẾU THANH TOÁN"` (with `[IN LẠI]` banner on reprints). Every customer slip ends with `"Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT"`.
- **No extra npm dependencies:** Reuse existing `qrcode.react` (`QRCodeSVG`) and `react-dom/server` (`renderToStaticMarkup`).
- **No changes to `internal/sales`, `internal/preparation`, or `internal/audit`:** All financial/order data already lives on `ServiceSessionResponse` and `CompletedSaleResponse`. No backend Audit Event is written on print actions.
- **Public profile privacy:** `GET /api/v1/store/public-profile` returns only `store_name` — never `wifi_info` or `receipt_footer`.
- **Non-blocking printing:** Any print error or browser dialog cancellation never reverts or blocks `Pay`, `Submit`, or `CloseSession`.
- **Windows PowerShell shell:** Run commands with `;` (not `&&`), or run `task` / `go` / `bun` directly in the appropriate working directory.

---

### Task 1: Backend `StoreProfile` Receipt Fields (`wifi_info`, `receipt_footer`), Migration `000033`, & Codegen

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000033_add_store_profile_receipt_fields.sql`
- Modify: `apps/server/sql/queries/store.sql`
- Modify: `apps/server/internal/store/store.go`
- Modify: `apps/server/internal/store/profile.go`
- Modify: `apps/server/internal/store/commands.go`
- Modify: `apps/server/internal/store/reads.go`
- Modify: `apps/server/internal/store/http.go`
- Modify: `apps/server/internal/store/profile_test.go`
- Modify: `apps/server/internal/store/store_integration_test.go`
- Regenerate: `apps/server/internal/platform/database/sqlc/*`, `apps/server/docs/swagger.*`, `apps/web/src/api/generated/*`

**Interfaces:**
- Consumes: existing `store_profile` table and `command.Runner` pipeline in `apps/server/internal/store`
- Produces:
  - `GET /api/v1/store/profile` and `PUT /api/v1/store/profile` JSON fields `wifi_info: string` and `receipt_footer: string`
  - Error codes `STORE_WIFI_INFO_INVALID` (HTTP 400) and `STORE_RECEIPT_FOOTER_INVALID` (HTTP 400)
  - Regenerated TS types `StoreProfileResponse` and `StoreUpdateProfileCommand` with `wifi_info?: string` and `receipt_footer?: string`

- [ ] **Step 1: Add migration `000033_add_store_profile_receipt_fields.sql`**

Create `apps/server/internal/platform/database/migrations/000033_add_store_profile_receipt_fields.sql` (forward-only plain SQL matching `000032`):

```sql
-- 000033: Store Profile receipt customization fields (Operational Printing Spec 2).

ALTER TABLE store_profile
    ADD COLUMN IF NOT EXISTS wifi_info TEXT NOT NULL DEFAULT ''
        CHECK (char_length(wifi_info) <= 120),
    ADD COLUMN IF NOT EXISTS receipt_footer TEXT NOT NULL DEFAULT ''
        CHECK (char_length(receipt_footer) <= 200);
```

- [ ] **Step 2: Update `apps/server/sql/queries/store.sql`**

Replace `UpdateStoreProfile` in `apps/server/sql/queries/store.sql`:

```sql
-- name: UpdateStoreProfile :one
UPDATE store_profile
SET store_name = sqlc.arg(store_name),
    address = sqlc.arg(address),
    hotline = sqlc.arg(hotline),
    transfer_prefix = sqlc.arg(transfer_prefix),
    vietqr_bank_bin = sqlc.narg(vietqr_bank_bin),
    vietqr_account_number = sqlc.narg(vietqr_account_number),
    vietqr_account_name = sqlc.narg(vietqr_account_name),
    wifi_info = sqlc.arg(wifi_info),
    receipt_footer = sqlc.arg(receipt_footer),
    updated_at = now(),
    updated_by_staff_identity_id = sqlc.arg(actor_id)::uuid
WHERE id = 1
RETURNING *;
```

- [ ] **Step 3: Write failing unit tests in `apps/server/internal/store/profile_test.go`**

Extend `TestNormalizeProfile` and `TestValidateProfile` in `apps/server/internal/store/profile_test.go`:

```go
func TestNormalizeProfileReceiptFields(t *testing.T) {
	got := NormalizeProfile(UpdateProfileCommand{
		StoreName:      "Quán Mây",
		TransferPrefix: "MAY",
		WifiInfo:       "  The MAY · MK: 12345678  ",
		ReceiptFooter:  "  Cảm ơn quý khách!\r\nHẹn gặp lại\r\n  ",
	})
	assert.Equal(t, "The MAY · MK: 12345678", got.WifiInfo)
	assert.Equal(t, "Cảm ơn quý khách!\nHẹn gặp lại", got.ReceiptFooter)
}
```

And add validation test cases in `TestValidateProfile`:

```go
{"valid receipt fields", func(p *Profile) {
	p.WifiInfo = strings.Repeat("á", 120)
	p.ReceiptFooter = "Dòng 1\nDòng 2\nDòng 3"
}, nil},
{"long wifi info", func(p *Profile) { p.WifiInfo = strings.Repeat("á", 121) }, ErrWifiInfoInvalid},
{"multiline wifi info", func(p *Profile) { p.WifiInfo = "SSID\nPASS" }, ErrWifiInfoInvalid},
{"long receipt footer", func(p *Profile) { p.ReceiptFooter = strings.Repeat("a", 201) }, ErrReceiptFooterInvalid},
{"too many footer lines", func(p *Profile) { p.ReceiptFooter = "1\n2\n3\n4" }, ErrReceiptFooterInvalid},
```

*(Handle `tc.want == nil` with `require.NoError` inside the loop.)*

- [ ] **Step 4: Run unit tests to verify they fail**

Run: `go test ./internal/store -run "TestNormalizeProfile|TestValidateProfile" -v` (in `apps/server`)
Expected: FAIL to compile (`WifiInfo`, `ReceiptFooter`, `ErrWifiInfoInvalid`, `ErrReceiptFooterInvalid` undefined).

- [ ] **Step 5: Implement backend changes in `internal/store` & regenerate `sqlc`**

1. In `apps/server/internal/store/store.go`, add validation sentinels:

```go
	ErrWifiInfoInvalid      = errors.New("wifi info must be a single line of at most 120 characters")
	ErrReceiptFooterInvalid = errors.New("receipt footer must be at most 200 characters and 3 lines")
```

2. In `apps/server/internal/store/profile.go`:
   - Add `WifiInfo string \`json:"wifi_info"\`` and `ReceiptFooter string \`json:"receipt_footer"\`` to `UpdateProfileCommand` and `Profile`.
   - In `NormalizeProfile`:

```go
	footer := strings.ReplaceAll(cmd.ReceiptFooter, "\r\n", "\n")
	footer = strings.ReplaceAll(footer, "\r", "\n")
	p := Profile{
		StoreName:      strings.TrimSpace(cmd.StoreName),
		Address:        strings.TrimSpace(cmd.Address),
		Hotline:        strings.TrimSpace(cmd.Hotline),
		TransferPrefix: strings.ToUpper(strings.TrimSpace(cmd.TransferPrefix)),
		WifiInfo:       strings.TrimSpace(cmd.WifiInfo),
		ReceiptFooter:  strings.TrimSpace(footer),
	}
```

   - In `ValidateProfile` (before `if p.VietQR == nil`):

```go
	if utf8.RuneCountInString(p.WifiInfo) > 120 || strings.ContainsAny(p.WifiInfo, "\r\n") {
		return ErrWifiInfoInvalid
	}
	if utf8.RuneCountInString(p.ReceiptFooter) > 200 || strings.Count(p.ReceiptFooter, "\n") > 2 {
		return ErrReceiptFooterInvalid
	}
```

3. In `apps/server/internal/store/reads.go`:
   - Add `WifiInfo string \`json:"wifi_info"\`` and `ReceiptFooter string \`json:"receipt_footer"\`` to `ProfileResponse`.
   - Copy `row.WifiInfo` and `row.ReceiptFooter` in `profileFromRow` and `toResponse`.
   - Leave `PublicProfileResponse` strictly untouched (`StoreName` only).

4. In `apps/server/internal/store/commands.go`:
   - Pass `WifiInfo: p.WifiInfo` and `ReceiptFooter: p.ReceiptFooter` in `updateParams`.

5. In `apps/server/internal/store/http.go`:
   - Add `badRequest(ErrWifiInfoInvalid, "STORE_WIFI_INFO_INVALID")` and `badRequest(ErrReceiptFooterInvalid, "STORE_RECEIPT_FOOTER_INVALID")` to `httpErrors`.

6. Run codegen from repo root:
   - Run: `task codegen` (regenerates `sqlc`, Swagger docs, and Orval TS client).

- [ ] **Step 6: Add integration test assertions in `apps/server/internal/store/store_integration_test.go`**

Add a test `TestStoreProfileReceiptFieldsAndPublicIsolation` verifying:
- `PUT /api/v1/store/profile` persists `wifi_info` and `receipt_footer` and returns them on `GET /api/v1/store/profile`.
- Audit event `STORE_PROFILE_UPDATED` records `before` and `after` including `wifi_info` and `receipt_footer`.
- Invalid `wifi_info` (>120 chars) returns `400` with `error.code == "STORE_WIFI_INFO_INVALID"`.
- Invalid `receipt_footer` (>3 lines) returns `400` with `error.code == "STORE_RECEIPT_FOOTER_INVALID"`.
- `GET /api/v1/store/public-profile` returns JSON containing `store_name` and **does not contain** keys `"wifi_info"` or `"receipt_footer"`.

- [ ] **Step 7: Run Go tests to verify Task 1 passes**

Run: `go test ./internal/store/... -v` (in `apps/server`)
Expected: PASS (unit + integration tests).

- [ ] **Step 8: Commit Task 1**

```powershell
git add apps/server/internal/platform/database/migrations/000033_add_store_profile_receipt_fields.sql apps/server/sql/queries/store.sql apps/server/internal/platform/database/sqlc apps/server/internal/store apps/server/docs apps/web/src/api/generated
git commit -m "feat(store): add wifi_info and receipt_footer to StoreProfile for receipts"
```

---

### Task 2: Printing AST (`receipt-items`, `qr`) + `BrowserPrintTransport` & `print.css`

**Files:**
- Modify: `apps/web/src/lib/printing/types.ts`
- Modify: `apps/web/src/lib/printing/transports/browser-print.ts`
- Modify: `apps/web/src/lib/printing/print.css`
- Modify: `apps/web/src/lib/printing/printing.test.ts`

**Interfaces:**
- Consumes: `QRCodeSVG` (`qrcode.react`), `renderToStaticMarkup` (`react-dom/server`)
- Produces:
  - `PrintDocumentKind` extended with `"pre_check" | "payment_receipt"`
  - `PrintReceiptItemRow`, `PrintReceiptItemsBlock`, `PrintQrBlock` exported from `apps/web/src/lib/printing/types.ts`
  - `renderQrCodeSvgMarkup(payload: string, sizePx: number): string` exported from `apps/web/src/lib/printing/transports/browser-print.ts`
  - `renderPrintDocumentHTML(doc, paper, renderQrSvg?)` and `renderPrintBatchHTML(docs, paper, renderQrSvg?)` supporting `"receipt-items"` and `"qr"` blocks

- [ ] **Step 1: Write failing tests in `apps/web/src/lib/printing/printing.test.ts`**

Add tests for `receipt-items`, `qr`, and mixed `payment_receipt` + `kitchen_ticket` thermal batches:

```typescript
test("renders receipt-items block with stacked layout and escapes XSS", () => {
  const doc: PrintDocument = {
    id: "receipt-1",
    title: "PHIẾU THANH TOÁN",
    defaultPaper: "80mm",
    kind: "payment_receipt",
    blocks: [
      {
        type: "receipt-items",
        items: [
          {
            quantity: 2,
            itemName: "Cà phê <script>",
            sizeName: "L",
            modifiers: ["Trân châu (+5.000₫)", "Ít đá"],
            note: "Mang ly riêng",
            unitPriceText: "40.000₫",
            lineTotalText: "80.000₫",
          },
        ],
      },
    ],
  };

  const html = renderPrintDocumentHTML(doc, "80mm");
  expect(html).toContain('data-kind="payment_receipt"');
  expect(html).toContain("open-pos-print-receipt-item");
  expect(html).toContain("Cà phê &lt;script&gt;");
  expect(html).not.toContain("<script>");
  expect(html).toContain("2 × 40.000₫");
  expect(html).toContain("80.000₫");
  expect(html).toContain("+ Trân châu (+5.000₫)");
  expect(html).toContain("Ghi chú: Mang ly riêng");
});

test("renders qr block as inline SVG sized by paper and skips empty payload", () => {
  const doc: PrintDocument = {
    id: "precheck-1",
    title: "PHIẾU TẠM TÍNH",
    defaultPaper: "58mm",
    kind: "pre_check",
    blocks: [
      {
        type: "qr",
        payload: "00020101021238570010A00000072701270006970422011009876543210208QRIBFTTA53037045405450005802VN62110807MAY00016304ABCD",
        title: "Quét VietQR để thanh toán",
        lines: ["MBBank · 0987654321", "Nội dung CK: MAY0001"],
      },
      {
        type: "qr",
        payload: "   ",
        title: "Should not render",
      },
    ],
  };

  const html = renderPrintDocumentHTML(doc, "58mm");
  expect(html).toContain("open-pos-print-qr");
  expect(html).toContain("<svg");
  expect(html).toContain('width="120"');
  expect(html).toContain("Quét VietQR để thanh toán");
  expect(html).toContain("MBBank · 0987654321");
  expect(html).not.toContain("Should not render");
});

test("renders payment_receipt + kitchen_ticket thermal batch with cut divider", () => {
  const receipt: PrintDocument = {
    id: "r-1",
    title: "PHIẾU THANH TOÁN",
    defaultPaper: "80mm",
    kind: "payment_receipt",
    cutAfter: true,
    blocks: [{ type: "footer", text: "Phiếu nội bộ" }],
  };
  const kitchen: PrintDocument = {
    id: "k-1",
    title: "PHIẾU BẾP",
    defaultPaper: "80mm",
    kind: "kitchen_ticket",
    cutAfter: true,
    blocks: [{ type: "banner", text: "QUẦY CÀ PHÊ" }],
  };

  const html = renderPrintBatchHTML([receipt, kitchen], "80mm");
  expect(html).toContain("open-pos-print-cut-divider");
  expect(html).toContain('data-kind="payment_receipt"');
  expect(html).toContain('data-kind="kitchen_ticket"');
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test src/lib/printing/printing.test.ts` (in `apps/web`)
Expected: FAIL (type/runtime failure for `receipt-items` and `qr` blocks).

- [ ] **Step 3: Extend `apps/web/src/lib/printing/types.ts`**

Update `PrintDocumentKind`, add `PrintReceiptItemRow`, `PrintReceiptItemsBlock`, `PrintQrBlock`, and add them to `PrintBlock`:

```typescript
export type PrintDocumentKind =
  | "report"
  | "handover"
  | "kitchen_ticket"
  | "cup_label"
  | "pre_check"
  | "payment_receipt";

/** Single customer-facing receipt item line with pre-formatted VND strings. */
export interface PrintReceiptItemRow {
  quantity: number;
  itemName: string;
  sizeName?: string | null;
  modifiers: readonly string[];
  note?: string | null;
  unitPriceText: string;
  lineTotalText: string;
}

/** Customer receipt item list block with stacked 2-tier layout safe for 80mm and 58mm rolls. */
export interface PrintReceiptItemsBlock {
  type: "receipt-items";
  items: readonly PrintReceiptItemRow[];
}

/** Transport-agnostic QR block (e.g., VietQR on Pre-check). */
export interface PrintQrBlock {
  type: "qr";
  payload: string;
  title?: string | null;
  lines?: readonly string[];
}
```

Add `| PrintReceiptItemsBlock | PrintQrBlock` to `PrintBlock`.

- [ ] **Step 4: Implement `receipt-items` & `qr` rendering in `apps/web/src/lib/printing/transports/browser-print.ts` and styles in `print.css`**

In `browser-print.ts`:
- Import `createElement` from `"react"`, `renderToStaticMarkup` from `"react-dom/server"`, and `QRCodeSVG` from `"qrcode.react"`.
- Add exported `QrSvgRenderer` type and `renderQrCodeSvgMarkup`:

```typescript
export type QrSvgRenderer = (payload: string, sizePx: number) => string;

export function renderQrCodeSvgMarkup(payload: string, sizePx: number): string {
  return renderToStaticMarkup(
    createElement(QRCodeSVG, {
      value: payload,
      size: sizePx,
      level: "M",
      marginSize: 4,
      bgColor: "#ffffff",
      fgColor: "#000000",
      title: "VietQR",
    }),
  );
}
```

- Pass `paper` and `renderQrSvg: QrSvgRenderer = renderQrCodeSvgMarkup` through `renderSingleDocumentHTML` / `renderBlockHTML`:
  - `case "receipt-items"`: renders `.open-pos-print-receipt-items` containing `.open-pos-print-receipt-item` rows with `.open-pos-print-receipt-item-head` (`itemName` + optional `(sizeName)` and `lineTotalText`), `.open-pos-print-receipt-item-calc` (`${item.quantity} × ${item.unitPriceText}`), `.open-pos-print-receipt-item-modifiers` (`+ ${mod}`), and `.open-pos-print-receipt-item-note` (`Ghi chú: ${item.note}`).
  - `case "qr"`: trims `block.payload`; if empty, returns `""`. Computes `sizePx = paper === "58mm" ? 120 : 144`, renders `.open-pos-print-qr` with optional `.open-pos-print-qr-title`, `.open-pos-print-qr-code` (`renderQrSvg(payload, sizePx)`), and optional `.open-pos-print-qr-lines` (`<p>` per escaped line).
- Update `BrowserPrintTransport` constructor to accept optional `renderQrSvg: QrSvgRenderer = renderQrCodeSvgMarkup` and forward it to `renderPrintBatchHTML`.
- Add thermal print CSS rules for `.open-pos-print-receipt-items`, `.open-pos-print-receipt-item`, `.open-pos-print-receipt-item-head`, `.open-pos-print-receipt-item-calc`, `.open-pos-print-receipt-item-modifiers`, `.open-pos-print-receipt-item-note`, `.open-pos-print-qr`, `.open-pos-print-qr-title`, `.open-pos-print-qr-code`, `.open-pos-print-qr-lines` in `apps/web/src/lib/printing/print.css` (with `print-color-adjust: exact` and white background on `.open-pos-print-qr-code`, `break-inside: avoid` on item and QR blocks, and compact font scaling for `data-paper="58mm"`).

- [ ] **Step 5: Run tests to verify Task 2 passes**

Run: `bun test src/lib/printing/printing.test.ts` (in `apps/web`)
Expected: PASS.

- [ ] **Step 6: Commit Task 2**

```powershell
git add apps/web/src/lib/printing/types.ts apps/web/src/lib/printing/transports/browser-print.ts apps/web/src/lib/printing/print.css apps/web/src/lib/printing/printing.test.ts
git commit -m "feat(printing): add receipt-items and offline qr AST blocks to BrowserPrintTransport"
```

---

### Task 3: Pure Customer Bill Builders (`customer-bill.ts`)

**Files:**
- Create: `apps/web/src/lib/printing/builders/customer-bill.ts`
- Create: `apps/web/src/lib/printing/builders/customer-bill.test.ts`

**Interfaces:**
- Consumes:
  - `PrintDocument`, `PrintBlock`, `PrintReceiptItemRow` from `../types`
  - `buildVietQrPayload` from `@/lib/vietqr`
  - `formatVND` from `@/lib/utils`
  - Generated models `SalesServiceSessionResponse`, `SalesCompletedSaleResponse`, `SalesCheckResponse`, `SalesCompletedSaleCheckResponse`, `StoreProfileResponse`
- Produces (exported from `apps/web/src/lib/printing/builders/customer-bill.ts`):
  - `ReceiptPaperSize = "80mm" | "58mm"`
  - `DEFAULT_RECEIPT_FOOTER`, `NON_FISCAL_DISCLAIMER`, `PRE_CHECK_SUBTITLE`
  - `buildPreCheckDocument(input: PreCheckBuildInput): PrintDocument | null`
  - `buildPaymentReceiptDocuments(input: SessionReceiptBuildInput): PrintDocument[]`
  - `buildCompletedSaleReceiptDocuments(input: CompletedSaleReceiptBuildInput): PrintDocument[]`
  - `buildSamplePreCheckDocument(profile: StoreProfileResponse | null | undefined, paper: ReceiptPaperSize, showQr: boolean): PrintDocument`
  - `buildSamplePaymentReceiptDocument(profile: StoreProfileResponse | null | undefined, paper: ReceiptPaperSize): PrintDocument`

- [ ] **Step 1: Write failing unit tests in `apps/web/src/lib/printing/builders/customer-bill.test.ts`**

Cover every rule from Spec §5.3:
1. `buildPreCheckDocument`:
   - Consolidates identical allocations across rounds (summing `allocated_quantity` & `amount_vnd`), excludes `withdrawn === true`, formats modifiers with/without surcharge (`"Trân châu (+5.000₫)"`, `"Ít đá"`).
   - Shows `TỔNG CỘNG` when no partial payment exists, and `Tạm tính` + `Miễn phí / Giảm trừ` + `Đã thanh toán` + `CÒN PHẢI THU` when adjustments or partial payments exist.
   - Emits `qr` block with valid VietQR payload + bank/account/reference lines ONLY when `showQr === true` AND `profile.vietqr` configured AND `transfer_reference` non-empty AND `balance_vnd > 0`.
   - Omits `qr` block when `showQr === false` or `profile.vietqr == null`.
   - Returns `null` when check balance `<= 0` or no non-withdrawn items exist.
   - Includes `Wi-Fi:` line when `profile.wifi_info` is set, uses custom `receipt_footer` (or `DEFAULT_RECEIPT_FOOTER`), always ends with `NON_FISCAL_DISCLAIMER`, and never contains `"HÓA ĐƠN GIÁ TRỊ GIA TĂNG"` or `"MST"`.
2. `buildPaymentReceiptDocuments`:
   - Builds settled Check from live `ServiceSessionResponse`, prints cash tendered + change due, Manual QR + transaction reference, excludes voided payments, handles 100% comp (`Miễn phí toàn bộ (0₫)`), returns `[]` when no check is settled.
   - Adds `[IN LẠI]` (`banner` block) and `Giờ in lại` meta row when `isReprint === true`.
3. `buildCompletedSaleReceiptDocuments`:
   - Always marks `[IN LẠI]` when `isReprint !== false`, formats `CompletedSaleResponse` checks (emitting `Phiếu 1/2`, `Phiếu 2/2` when multi-check).
   - Appends `ĐIỀU CHỈNH SAU BÁN` section with post-sale Comps, deduplicated post-sale Refunds (showing `(Chưa hoàn)` for `PENDING`), and `Còn phải hoàn` when `outstanding_refund_vnd > 0`, without altering `TỔNG THANH TOÁN`.
4. `buildSamplePreCheckDocument` & `buildSamplePaymentReceiptDocument`:
   - Uses live `StoreProfileResponse` fields when provided, falls back to `"Open POS Cafe"` when `null`.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test src/lib/printing/builders/customer-bill.test.ts` (in `apps/web`)
Expected: FAIL (`Cannot find module './customer-bill'`).

- [ ] **Step 3: Implement `apps/web/src/lib/printing/builders/customer-bill.ts`**

Implement pure helpers and exported builders matching all spec rules:
- `formatDateTimeVN(value)` formatting in `Asia/Ho_Chi_Minh` (`DD/MM/YYYY HH:mm`).
- `consolidateReceiptItems(allocations)` excluding `withdrawn === true` or `allocated_quantity <= 0`, computing `unitPriceVnd`, formatting modifiers (`surcharge_vnd > 0 ? "${option_name} (+${formatVND(surcharge_vnd)})" : option_name`), sorting modifiers canonically for consolidation key while preserving display readability, summing `quantity` and `amountVnd`, formatting `unitPriceText` & `lineTotalText` via `formatVND`.
- `buildStoreHeader(profile, title)` and `buildReceiptFooterBlocks(profile)` (Wi-Fi + multiline `receipt_footer` or `DEFAULT_RECEIPT_FOOTER` + `NON_FISCAL_DISCLAIMER`).
- `buildPreCheckDocument`, `buildPaymentReceiptDocuments`, `buildCompletedSaleReceiptDocuments`, `buildSamplePreCheckDocument`, `buildSamplePaymentReceiptDocument`.

- [ ] **Step 4: Run tests to verify Task 3 passes**

Run: `bun test src/lib/printing/builders/customer-bill.test.ts` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit Task 3**

```powershell
git add apps/web/src/lib/printing/builders/customer-bill.ts apps/web/src/lib/printing/builders/customer-bill.test.ts
git commit -m "feat(printing): add pure customer pre-check and payment receipt builders"
```

---

### Task 4: Per-Device Receipt Preferences, `/settings` UI, & `/manage/store` Form

**Files:**
- Modify: `apps/web/src/lib/error-messages.ts`
- Modify: `apps/web/src/stores/use-preferences-store.ts`
- Modify: `apps/web/src/stores/use-preferences-store.test.ts` (or create if absent)
- Modify: `apps/web/src/features/store/lib/store-form.ts`
- Modify: `apps/web/src/features/store/lib/store-form.test.ts`
- Modify: `apps/web/src/features/store/components/store-profile-form.tsx`
- Modify: `apps/web/src/features/store/components/store-profile-form.test.tsx`
- Modify: `apps/web/src/features/settings/components/settings-view.tsx`
- Modify: `apps/web/src/features/settings/components/settings-view.test.tsx`

**Interfaces:**
- Consumes:
  - `StoreProfileResponse.wifi_info`, `StoreProfileResponse.receipt_footer` (Task 1)
  - `buildSamplePreCheckDocument`, `buildSamplePaymentReceiptDocument`, `ReceiptPaperSize` (Task 3)
  - `useStoreProfile` (`apps/web/src/features/store/api/use-store-profile.ts`)
- Produces:
  - `usePreferencesStore` fields: `receiptAutoPrint: boolean` (default `false`), `receiptPaper: ReceiptPaperSize` (default `"80mm"`), `receiptShowQr: boolean` (default `true`) and setters `setReceiptAutoPrint`, `setReceiptPaper`, `setReceiptShowQr`
  - `ReceiptPrintSettingsSection` exported component in `settings-view.tsx`
  - `/manage/store` inputs for `wifi_info` and `receipt_footer`

- [ ] **Step 1: Write failing tests for preferences, `store-form`, `StoreProfileForm`, and `SettingsView`**

1. In `use-preferences-store` tests: verify defaults (`receiptAutoPrint: false`, `receiptPaper: "80mm"`, `receiptShowQr: true`), valid persistence (`"58mm"`, `true`, `false`), and corrupt fallback handling in `mergePreferences`.
2. In `store-form.test.ts`: verify `draftFromProfile` populates `wifiInfo` and `receiptFooter`, `toUpdateCommand` emits `wifi_info` and `receipt_footer`, `isDraftDirty` detects changes in both, and `fieldForErrorCode` maps `STORE_WIFI_INFO_INVALID -> "wifiInfo"` and `STORE_RECEIPT_FOOTER_INVALID -> "receiptFooter"`.
3. In `store-profile-form.test.tsx`: verify rendering of "Thông tin in trên hóa đơn", Wi-Fi input, receipt footer textarea, and field errors.
4. In `settings-view.test.tsx`: verify `ReceiptPrintSettingsSection` renders unconditionally (even when Spec 1 Store Features are OFF), shows same-paper batching note when `receiptAutoPrint === true && kitchenAutoPrint === "kitchen" && receiptPaper === kitchenPaper`, shows priority note when `kitchenAutoPrint === "label"` or different paper widths, and renders "In thử tạm tính" and "In thử thanh toán" buttons.

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun test src/features/store/ src/features/settings/ src/stores/` (in `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Implement error messages, `usePreferencesStore`, `store-form`, `StoreProfileForm`, and `SettingsView`**

1. In `apps/web/src/lib/error-messages.ts`, add:

```typescript
  STORE_WIFI_INFO_INVALID: "Thông tin Wi-Fi chỉ gồm 1 dòng, tối đa 120 ký tự.",
  STORE_RECEIPT_FOOTER_INVALID: "Lời chào cuối phiếu tối đa 3 dòng và 200 ký tự.",
```

2. In `apps/web/src/stores/use-preferences-store.ts`:
   - Add `RECEIPT_PAPER_SIZES = ["80mm", "58mm"] as const` and `type ReceiptPaperSize = (typeof RECEIPT_PAPER_SIZES)[number]`.
   - Add `receiptAutoPrint`, `receiptPaper`, `receiptShowQr` and their setters to `PreferencesState`, `mergePreferences`, and `createPreferencesStore`.

3. In `apps/web/src/features/store/lib/store-form.ts`:
   - Add `wifiInfo: string` and `receiptFooter: string` to `StoreDraft`, `StoreField`, `draftFromProfile`, `toUpdateCommand`, and `FIELD_BY_CODE`.

4. In `apps/web/src/features/store/components/store-profile-form.tsx`:
   - Add section **"Thông tin in trên hóa đơn"** with `Receipt` icon:
     - `Field` (`id="store-wifi"`, `label="Thông tin Wi-Fi"`, `hint="${draft.wifiInfo.length}/120 ký tự · In ở cuối phiếu tạm tính và phiếu thanh toán"`, `error={fieldErrors.wifiInfo}`): `<input maxLength={120} placeholder="VD: The MAY Guest · MK: 12345678" ... />`.
     - `Field` (`id="store-receipt-footer"`, `label="Lời chào cuối phiếu"`, `hint="${draft.receiptFooter.length}/200 ký tự · Tối đa 3 dòng. Để trống sẽ dùng lời chào mặc định."`, `error={fieldErrors.receiptFooter}`): `<textarea rows={3} maxLength={200} placeholder="Cảm ơn quý khách & hẹn gặp lại!" ... />`.

5. In `apps/web/src/features/settings/components/settings-view.tsx`:
   - Add exported `ReceiptPrintSettingsSection` (always rendered in `SettingsView`, `scope="device"`, icon `Receipt`):
     - Row **Tự động in phiếu thanh toán**: `Switch` + contextual hint when `receiptAutoPrint` is ON and active Spec 1 auto-print is non-`"off"`.
     - Row **Khổ giấy hóa đơn**: `Segmented` (`80mm` / `58mm`).
     - Row **In mã VietQR trên phiếu tạm tính**: `Switch` + hint noting if Store Profile has VietQR configured or not (`useStoreProfile()`).
     - Row **In thử kiểm tra máy in**: buttons **"In thử tạm tính"** and **"In thử thanh toán"** calling `printService.print(buildSamplePreCheckDocument(...), receiptPaper)` / `printService.print(buildSamplePaymentReceiptDocument(...), receiptPaper)` with toast error handling.

- [ ] **Step 4: Run tests to verify Task 4 passes**

Run: `bun test src/features/store/ src/features/settings/ src/stores/` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit Task 4**

```powershell
git add apps/web/src/lib/error-messages.ts apps/web/src/stores/ apps/web/src/features/store/ apps/web/src/features/settings/
git commit -m "feat(web): add receipt preferences, /settings section, and /manage/store receipt fields"
```

---

### Task 5: Customer Bill Print Controller & Takeaway Single-Batch Coordinator

**Files:**
- Create: `apps/web/src/features/printing/use-customer-bill-print.ts`
- Create: `apps/web/src/features/printing/use-customer-bill-print.test.ts`

**Interfaces:**
- Consumes:
  - `buildPreCheckDocument`, `buildPaymentReceiptDocuments`, `buildCompletedSaleReceiptDocuments` (Task 3)
  - `buildKitchenTicketDocuments`, `selectOrderPrintableUnits`, `resolveOrderTicketContext` (from `builders/kitchen-ticket.ts` & `use-operational-print.ts`)
  - `usePreferencesStore` receipt & kitchen preferences (Task 4)
  - `useStoreProfile` (`features/store/api/use-store-profile.ts`)
  - `printService` (`lib/printing/service.ts`)
- Produces (exported from `apps/web/src/features/printing/use-customer-bill-print.ts`):
  - `CustomerBillPrintResult`: `{ printed: boolean; count: number; empty?: boolean; error?: string }`
  - `AutoPrintAfterPaymentOutcome`: `{ printedReceipt: boolean; printedKitchen: boolean; printedLabels: boolean; error?: string }`
  - `createCustomerBillPrintController(deps)`
  - `useCustomerBillPrint(options?)` returning:
    - `printPreCheck(session, opts?: { checkId?: string })`
    - `printSessionReceipt(session, opts?: { checkId?: string; isReprint?: boolean })`
    - `printCompletedSaleReceipt(sale)`
    - `autoPrintAfterPayment(input: { session: SalesServiceSessionResponse; serviceMode: "DINE_IN" | "TAKEAWAY"; checkId?: string; submittedOrderId?: string | null; submitSucceeded?: boolean; actorName?: string | null })`

- [ ] **Step 1: Write failing unit tests in `apps/web/src/features/printing/use-customer-bill-print.test.ts`**

Test every branch of the matrix:
1. `printPreCheck`: prints 1 `pre_check` doc at `receiptPaper`, notifies info when check has zero balance, catches transport error and calls `notifyError`.
2. `printSessionReceipt`: prints settled check doc(s), passes `isReprint: true` when requested, notifies info when session has no settled check.
3. `printCompletedSaleReceipt`: always sets `isReprint: true`, prints all checks in 1 `printBatch`.
4. `autoPrintAfterPayment` — Dine-in:
   - `receiptAutoPrint: true` → calls `printBatch([receiptDoc], receiptPaper)` and returns `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
   - `receiptAutoPrint: false` → no-op (`printBatch` not called).
5. `autoPrintAfterPayment` — Takeaway:
   - `receiptAutoPrint: true`, `submitSucceeded: true`, `kitchenAutoPrint: "kitchen"`, `canPrintKitchen: true`, `receiptPaper === kitchenPaper` (`"80mm"`) → calls `printBatch` **once** with `[receiptDoc, ...kitchenDocs]` at `"80mm"`, returns `{ printedReceipt: true, printedKitchen: true, printedLabels: false }`.
   - Same as above when all items have `skip_kitchen_ticket: true` → calls `printBatch` **once** with `[receiptDoc]`, returns `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
   - `receiptAutoPrint: true`, `kitchenAutoPrint: "kitchen"`, `receiptPaper: "80mm"`, `kitchenPaper: "58mm"` → calls `printBatch` with `[receiptDoc]` only, returns `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
   - `receiptAutoPrint: true`, `kitchenAutoPrint: "label"` → calls `printBatch` with `[receiptDoc]` only, returns `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
   - `receiptAutoPrint: true`, `submitSucceeded: false` → still calls `printBatch` with `[receiptDoc]` only, returns `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
   - `receiptAutoPrint: false`, `submitSucceeded: true`, `kitchenAutoPrint: "kitchen"` → delegates to Spec 1 `autoPrintAfterSubmit`, returns `{ printedReceipt: false, printedKitchen: true, printedLabels: false }`.
   - `receiptAutoPrint: false`, `submitSucceeded: true`, `kitchenAutoPrint: "label"` → delegates to Spec 1 `autoPrintAfterSubmit`, returns `{ printedReceipt: false, printedKitchen: false, printedLabels: true }`.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test src/features/printing/use-customer-bill-print.test.ts` (in `apps/web`)
Expected: FAIL (`Cannot find module './use-customer-bill-print'`).

- [ ] **Step 3: Implement `apps/web/src/features/printing/use-customer-bill-print.ts`**

Implement `createCustomerBillPrintController` and `useCustomerBillPrint` cleanly reusing `selectOrderPrintableUnits`, `resolveOrderTicketContext`, `buildKitchenTicketDocuments`, and `useOperationalPrint` (zero duplicated kitchen-ticket building logic!).

- [ ] **Step 4: Run tests to verify Task 5 passes**

Run: `bun test src/features/printing/use-customer-bill-print.test.ts` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit Task 5**

```powershell
git add apps/web/src/features/printing/use-customer-bill-print.ts apps/web/src/features/printing/use-customer-bill-print.test.ts
git commit -m "feat(printing): add customer bill print controller with Takeaway single-batch coordination"
```

---

### Task 6: POS Checkout Hooks & UI Touchpoints

**Files:**
- Modify: `apps/web/src/features/pos/api/use-checkout.ts`
- Modify: `apps/web/src/features/pos/api/use-dine-in.ts`
- Modify: `apps/web/src/features/pos/components/payment-dialog.tsx`
- Modify: `apps/web/src/features/pos/components/payment-dialog.test.tsx`
- Modify: `apps/web/src/features/pos/components/pos-payment-dialog.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-actions.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-actions.test.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-panel.tsx`
- Modify: `apps/web/src/features/pos/components/check-panel-actions.tsx`
- Modify: `apps/web/src/features/pos/components/check-panel.tsx`
- Modify: `apps/web/src/features/pos/components/pending-order-row.tsx`
- Modify: `apps/web/src/features/pos/components/pending-orders-drawer.tsx`
- Modify: `apps/web/src/features/pos/components/completed-sale-dialog.tsx`
- Modify: `apps/web/src/features/pos/components/pos-order-panel.tsx`
- Modify: `apps/web/src/features/pos/components/pos-view.tsx`

**Interfaces:**
- Consumes: `useCustomerBillPrint`, `AutoPrintAfterPaymentOutcome` (Task 5)
- Produces:
  - `useCheckoutFlow` option `onCheckoutSettled?: (outcome: { session: SalesServiceSessionResponse; checkId: string; submittedOrderId: string | null; submitSucceeded: boolean }) => void`
  - `useDineInFlow` option `onPaid?: (paidSession: SalesServiceSessionResponse, checkId: string) => void`
  - `PaymentDialog` optional props `onPrintPreCheck?: () => void` and `postPaymentActions?: React.ReactNode`
  - Pre-check & Payment Receipt print actions on `DineInActions`, `CheckPanelActions`, `PendingOrderRow`, and `CompletedSaleDialog`

- [ ] **Step 1: Write failing component tests in `payment-dialog.test.tsx` and `dine-in-actions.test.tsx`**

1. In `payment-dialog.test.tsx`:
   - When `isPaid === true` and `submitStatus === "idle"` (Dine-in) or `submitStatus === "failed"` (Takeaway submit failed), `postPaymentActions` renders on the result screen!
   - When `!isPaid && isCommitted && totalVnd > 0 && onPrintPreCheck`, the **"In tạm tính"** button renders and fires `onPrintPreCheck`.
2. In `dine-in-actions.test.tsx`:
   - When `status.openCheck` exists and `canCollect(status)` is true, **"In tạm tính"** button renders enabled and calls `onPrintPreCheck`.
   - When `status.openCheck` exists and uncommitted draft items exist (`!canCollect(status)`), **"In tạm tính"** button renders disabled.
   - When `status.canClose` is true (or `hasSettledCheck`), **"In phiếu thanh toán"** renders and calls `onPrintReceipt`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun test src/features/pos/components/payment-dialog.test.tsx src/features/pos/components/dine-in-actions.test.tsx` (in `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Update `use-checkout.ts` and `use-dine-in.ts` payment callbacks**

1. In `apps/web/src/features/pos/api/use-checkout.ts`:
   - Add `onCheckoutSettled?: (outcome: { session: SalesServiceSessionResponse; checkId: string; submittedOrderId: string | null; submitSucceeded: boolean }) => void` to `CheckoutFlowOptions`.
   - Refactor `runSubmit(sid, { suppressOnSubmitted?: boolean })` to return `{ ok: boolean; session: SalesServiceSessionResponse | null; orderId: string | null }`.
   - In `confirmPayment` and `confirmQrPayment`:
     - If `!selectOpenCheck(paid) && hasUnsubmittedWork(paid)`: call `const sub = await runSubmit(activeSessionId, { suppressOnSubmitted: Boolean(onCheckoutSettled) })`, then invoke `onCheckoutSettled?.({ session: sub.session ?? paid, checkId: check.id, submittedOrderId: sub.orderId, submitSucceeded: sub.ok })` inside a `try/catch`.
     - Else if `!selectOpenCheck(paid)`: invoke `onCheckoutSettled?.({ session: paid, checkId: check.id, submittedOrderId: null, submitSucceeded: false })` inside a `try/catch`.
   - Keep standalone `submitOrder()` firing `onSubmitted` as before (when retrying a stuck `AWAITING_SUBMIT` session).

2. In `apps/web/src/features/pos/api/use-dine-in.ts`:
   - Add `onPaid?: (paidSession: SalesServiceSessionResponse, checkId: string) => void` to `DineInFlowOptions`.
   - In `collect`, capture `paid` from both `payCash` and `payManualQr`, then call `onPaid?.(paid, check.id)` inside `try/catch` (non-blocking).

- [ ] **Step 4: Wire UI components (`PaymentDialog`, `PosPaymentDialog`, `DineInActions`, `DineInPanel`, `CheckPanelActions`, `CheckPanel`, `PendingOrderRow`, `PendingOrdersDrawer`, `CompletedSaleDialog`, `PosOrderPanel`, `PosView`)**

1. **`payment-dialog.tsx`**:
   - Add `onPrintPreCheck?: () => void` and `postPaymentActions?: React.ReactNode`.
   - On result screen (`isPaid`): render `{postPaymentActions}` right below `<SubmitOutcome />` (unconditionally for Dine-in and Takeaway!), followed by `{submitStatus === "submitted" && postSubmitActions}`.
   - In unpaid view (`!isPaid`): when `isCommitted && totalVnd > 0 && onPrintPreCheck`, render a compact **"In tạm tính"** button (with `Receipt` icon) in the dialog footer/header area without competing with the primary pay button.
2. **`dine-in-actions.tsx` & `dine-in-panel.tsx`**:
   - Add `onPrintPreCheck?: () => void`, `onPrintReceipt?: () => void`, `hasSettledCheck?: boolean`, `receiptPrinted?: boolean`.
   - When `showCollect && onPrintPreCheck`: render secondary button **"In tạm tính"** (`disabled={!canCollect(status)}`).
   - When `!showCollect && hasSettledCheck && onPrintReceipt`: render secondary button `receiptPrinted ? "In lại phiếu thanh toán" : "In phiếu thanh toán"`.
3. **`check-panel-actions.tsx` & `check-panel.tsx`**:
   - Add `onPrintPreCheck?: () => void` (shown in `AWAITING_PAYMENT` when `canCollect`) and `onPrintReceipt?: () => void` (shown in post-payment phases `AWAITING_SUBMIT`, `IN_PREPARATION`, `READY_TO_CLOSE` as **"In lại phiếu thanh toán"**).
4. **`pending-order-row.tsx` & `pending-orders-drawer.tsx`**:
   - Add `onPrintPreCheck?: (session: SalesServiceSessionResponse) => void` and `onPrintReceipt?: (session: SalesServiceSessionResponse) => void`.
   - Show compact **"In tạm tính"** when `order.phase === "AWAITING_PAYMENT"` or **"In lại hóa đơn"** when `isPostPaymentPhase(order.phase)` inside the row's print action bar (alongside Spec 1 buttons, or creating the bar even when Spec 1 features are OFF!).
5. **`completed-sale-dialog.tsx`**:
   - Add optional `onPrintReceipt?: () => void`; when provided, render secondary button **"In lại phiếu thanh toán"** above **"Xong (Enter)"**.
6. **`pos-view.tsx` & `pos-payment-dialog.tsx` & `pos-order-panel.tsx`**:
   - Instantiate `const customerBillPrint = useCustomerBillPrint({ onNotify: handlePrintNotify })`.
   - Track `paidReceiptBanner: { session: SalesServiceSessionResponse; checkId: string; printed: boolean } | null` (reset when `activeSessionId` changes or payment dialog closes/opens for a new payment).
   - Wire `handleCheckoutSettled` (Takeaway) and `handleDineInPaid` (Dine-in) to call `customerBillPrint.autoPrintAfterPayment(...)`, setting `paidReceiptBanner` (`printed: res.printedReceipt`) and, when Takeaway submitted an order, setting `postSubmitBanner` (marking `ALL_STATIONS_PRINTED_KEY` when `res.printedKitchen === true`).
   - Pass `postPaymentActions` and `onPrintPreCheck` to `PosPaymentDialog`, `onPrintPreCheck` / `onPrintReceipt` to `PosOrderPanel` and `PendingOrdersDrawer`, and `onPrintReceipt` to `CompletedSaleDialog`.

- [ ] **Step 5: Run all POS tests to verify Task 6 passes**

Run: `bun test src/features/pos/` (in `apps/web`)
Expected: PASS.

- [ ] **Step 6: Commit Task 6**

```powershell
git add apps/web/src/features/pos/
git commit -m "feat(pos): wire pre-check and payment receipt printing across POS flows"
```

---

### Task 7: `/history` Receipt Reprint, ADR-091, Documentation Updates, & Full Verification

**Files:**
- Modify: `apps/web/src/features/history/components/sale-detail-sheet.tsx`
- Modify: `apps/web/src/features/history/components/sale-detail-sheet.test.tsx`
- Modify: `spec/decisions.md`
- Modify: `docs/backlog/open-questions.md`
- Modify: `ROADMAP.md`

**Interfaces:**
- Consumes: `useCustomerBillPrint` (`printCompletedSaleReceipt`) from Task 5
- Produces:
  - `SaleDetailContent` optional prop `onPrintReceipt?: (sale: SalesCompletedSaleResponse) => void`
  - `ADR-091` in `spec/decisions.md`
  - Updated `docs/backlog/open-questions.md` and `ROADMAP.md`

- [ ] **Step 1: Write failing test in `apps/web/src/features/history/components/sale-detail-sheet.test.tsx`**

Add a test verifying that `SaleDetailContent` renders **"In lại phiếu thanh toán"** when `onPrintReceipt` is provided (for both Cashier where `canInspectAudit={false}` and Manager where `canInspectAudit={true}`).

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test src/features/history/components/sale-detail-sheet.test.tsx` (in `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Wire reprint button in `apps/web/src/features/history/components/sale-detail-sheet.tsx`**

- Add `onPrintReceipt?: (sale: SalesCompletedSaleResponse) => void` to `SaleDetailContentProps`.
- Render a full-width 48px-touch-target button **"In lại phiếu thanh toán"** (with `Printer` icon) in `SaleDetailContent` whenever `onPrintReceipt` is passed (above the Manager-only *"Xem nhật ký của đơn này"* link so both Cashier and Manager see it).
- In `SaleDetailSheetBody`, call `const customerBillPrint = useCustomerBillPrint()` and pass `onPrintReceipt={(target) => void customerBillPrint.printCompletedSaleReceipt(target)}` to `SaleDetailContent`.

- [ ] **Step 4: Run history tests**

Run: `bun test src/features/history/` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Record `ADR-091` and update `docs/backlog/open-questions.md` & `ROADMAP.md`**

1. Append **ADR-091** to `spec/decisions.md` documenting:
   - Customer Pre-check (*Phiếu tạm tính*) & Payment Receipt (*Phiếu thanh toán*) as non-fiscal client-derived views over `apps/web/src/lib/printing/` (`ADR-088`), always available without a Store Feature toggle, with no server receipt table or print Audit Events.
   - `StoreProfile` receipt customization (`wifi_info`, `receipt_footer`, migration `000033`), kept strictly off `/store/public-profile`.
   - `receipt-items` and `qr` AST blocks (offline SVG via `qrcode.react` in `BrowserPrintTransport`, ESC/POS-ready `payload`), and Takeaway single-batch coordination (`[receiptDoc, ...kitchenDocs]`) when paper widths match Spec 1.
2. Update [`docs/backlog/open-questions.md`](../../backlog/open-questions.md) under **Receipt and PDF boundary** to note that **non-fiscal customer slips** (*Phiếu tạm tính* and *Phiếu thanh toán*) are now specified and shipped by ADR-091, while **registered fiscal e-invoices** remain gated by cafe fiscal identity and provider selection.
3. Update `ROADMAP.md` to record Operational Printing Spec 2 (ADR-091) as delivered alongside Spec 1 and update the `/settings` description.

- [ ] **Step 6: Run full verification suite**

Run from repo root:
- `go test ./...` (in `apps/server`)
- `bun run lint` and `bun test` and `bun run build` (in `apps/web`)
- Or `task check` from repo root to verify every CI gate passes with zero warnings/errors.

- [ ] **Step 7: Commit Task 7**

```powershell
git add apps/web/src/features/history/ spec/decisions.md docs/backlog/open-questions.md ROADMAP.md
git commit -m "feat(history,docs): add receipt reprint in /history and record ADR-091"
```
