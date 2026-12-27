# Design Specification: Customer Bills & Receipt Printing (Operational Printing Spec 2)

- **Date:** 2026-12-27
- **Status:** Approved design, ready for spec review
- **Scope:** Spec 2 of 2 for Operational Printing — Customer Pre-check slips (*Phiếu tạm tính*, with optional offline VietQR), Customer Payment Receipts (*Phiếu thanh toán*, live & `[IN LẠI]` reprints from POS and `/history`), Store Profile receipt customization (`wifi_info`, `receipt_footer`), per-device receipt preferences under `/settings`, and Takeaway single-batch coordination with Spec 1 over `BrowserPrintTransport` (`window.print()`).
- **Predecessors:**
  - `ADR-088` (`PrintDocument` AST + swappable `PrintTransport`)
  - [`2026-12-27-preparation-stations-and-kitchen-label-printing-design.md`](2026-12-27-preparation-stations-and-kitchen-label-printing-design.md) (`ADR-090`, Operational Printing Spec 1)
  - [`2026-12-08-ba-2-store-profile-vietqr-design.md`](2026-12-08-ba-2-store-profile-vietqr-design.md) (`ADR-067`, Store Profile & VietQR)
- **Packages:**
  - Backend: migration `000033_add_store_profile_receipt_fields.sql`, `apps/server/sql/queries/store.sql`, `apps/server/internal/platform/database/sqlc/` (regenerated), `apps/server/internal/store/` (`store.go`, `profile.go`, `commands.go`, `reads.go`, `http.go`, tests), OpenAPI / Swagger regeneration
  - Frontend: `apps/web/src/api/generated/` (orval codegen), `apps/web/src/lib/printing/` (`types.ts`, `transports/browser-print.ts`, `print.css`, `builders/customer-bill.ts`), `apps/web/src/stores/use-preferences-store.ts`, `apps/web/src/features/store/` (`store-form.ts`, `store-profile-form.tsx`), `apps/web/src/features/printing/` (customer bill controller & takeaway batch coordination), `apps/web/src/features/settings/` (`settings-view.tsx`), `apps/web/src/features/pos/` (`dine-in-panel.tsx`, `dine-in-actions.tsx`, `payment-dialog.tsx`, `pos-payment-dialog.tsx`, `check-panel.tsx`, `check-panel-actions.tsx`, `pending-order-row.tsx`, `completed-sale-dialog.tsx`, `pos-view.tsx`), `apps/web/src/features/history/` (`sale-detail-sheet.tsx`)
  - Docs: `spec/decisions.md` (`ADR-091`), `docs/backlog/open-questions.md` (update non-fiscal receipt boundary status), `ROADMAP.md`

---

## 1. Purpose

Operational Printing Spec 1 (`ADR-090`) shipped Preparation Stations (`BA-3`), Kitchen Tickets, and Cup Labels on top of `PrintDocument` + `PrintTransport` (`ADR-088`). The cafe still has no defined customer-facing printed document:

1. Waiters serving dine-in tables cannot print a **Pre-check slip (*Phiếu tạm tính*)** with server-authoritative totals and a scannable **VietQR** code so guests can verify their items and pay at the table.
2. Cashiers cannot print a **Payment Receipt (*Phiếu thanh toán*)** upon collecting payment, nor reprint a receipt (`[IN LẠI]`) from active POS sessions or `/history` (including post-sale Comps/Refunds when present).
3. Managers cannot configure basic cafe receipt footer details (**Wi-Fi info** and a **custom thank-you message**) in one place for every terminal.
4. Terminals with a single counter thermal printer need clean coordination between Spec 2 (Customer Receipt) and Spec 1 (Kitchen Ticket / Cup Label) during Takeaway checkout so `window.print()` never collides or drops jobs.

### Goals

1. **Always available — no Store Feature flag**: Every store gets Customer Bill & Receipt printing out of the box (consistent with Shift Handover and Report printing), while per-device auto-print defaults to **OFF** in `/settings` so mobile/waiter phones never trigger unexpected print dialogs.
2. **Explicit non-fiscal receipt boundary**: Clearly separates internal cafe slips (*Phiếu tạm tính*, *Phiếu thanh toán*) from Vietnamese registered fiscal e-invoices (*hóa đơn GTGT*), satisfying the non-fiscal half of [`docs/backlog/open-questions.md`](../../backlog/open-questions.md) without pre-empting a future fiscal e-invoice subsystem.
3. **Store-wide receipt customization on `StoreProfile`**: Adds optional `wifi_info` and `receipt_footer` fields to `store_profile` (`internal/store`) without adding a new table or endpoint, while keeping unauthenticated `GET /api/v1/store/public-profile` strictly limited to `store_name`.
4. **Hardware-agnostic AST (`ADR-088`)**: Adds `receipt-items` and `qr` blocks to `PrintBlock` so `BrowserPrintTransport` renders clean `80mm` / `58mm` layouts and offline black-on-white SVG VietQR codes using existing `qrcode.react` (zero new npm packages), while future ESC/POS transports consume the exact same AST (`GS ( k` QR commands + formatted receipt lines).
5. **Single-printer Takeaway batching**: When a terminal enables both auto-print Payment Receipt and auto-print Kitchen Ticket on the **same thermal paper width** (`80mm` or `58mm`), Takeaway checkout emits **one `printBatch`** (`[receiptDoc, ...kitchenDocs]`) with a cut divider between customer copy and kitchen copy.

### Non-Goals

- **Registered Vietnamese fiscal e-invoices (*Hóa đơn điện tử / GTGT*, tax authority registration, buyer MST/company info, XML signing)** — remains outside Core POS until the cafe's fiscal identity and e-invoice provider are chosen (`docs/backlog/open-questions.md`).
- **Hardware printer drivers / direct ESC-POS (USB, LAN TCP/IP port 9100, Bluetooth) or cash-drawer kick pulses** — deferred to the hardware transport phase; `PrintDocument` carries `kind` and `cutAfter` metadata ready for it.
- **A4 customer invoice templates** — Spec 2 targets thermal receipt rolls (`80mm` and `58mm`).
- **Printing Pre-checks from uncommitted `OrderDraft` items** — Pre-checks require committed server-authoritative Check(s) so paper totals and VietQR Transfer References never diverge from what the POS collects.
- **Server-side receipt numbering, receipt storage tables, or Audit Events on print actions** — printing stays pure client-side with zero extra HTTP round-trips and zero audit-log noise (matching Spec 1, Shift Handover, and Reports).

### Anti-Goals

- **Blocking or rolling back Payment, Submit, or Session Closure on print failure.** Any `window.print()` failure or dialog cancellation is caught cleanly and never mutates financial state.
- **Displaying fiscal invoice terminology or tax IDs.** Receipts must never display *"HÓA ĐƠN GIÁ TRỊ GIA TĂNG"*, *"HÓA ĐƠN BÁN HÀNG"*, or fake tax codes.
- **Leaking Wi-Fi credentials to unauthenticated callers.** `GET /api/v1/store/public-profile` must continue returning only `store_name`.
- **Rewriting settled sale totals on `/history` reprints.** Post-sale Comps and Refunds appear in a separate `ĐIỀU CHỈNH SAU BÁN` section below the immutable original settled total (`ADR-041`).

---

## 2. Decisions Taken in Conversation

1. **Always available (no Store Feature switch):** Customer bill & receipt printing is enabled for all stores without a `store_features` toggle; per-device auto-print defaults to OFF in `/settings`.
2. **VietQR on Pre-check + `StoreProfile` extension:** Pre-check slips print a scannable offline VietQR code when enabled on the device, configured in `StoreProfile`, and the Check has a positive balance and `transfer_reference`. `StoreProfile` gains optional `wifi_info` and `receipt_footer` fields (`internal/store` + migration `000033` + `/manage/store`).
3. **Thermal paper (`80mm` / `58mm`) + Smart Takeaway batching:** Per-device `receiptPaper` supports `80mm` (default) and `58mm`; `receiptAutoPrint` defaults to `false`. On Takeaway checkout, if `receiptAutoPrint` is ON and `kitchenAutoPrint === "kitchen"` with the same paper width, both print in one `printBatch([receiptDoc, ...kitchenDocs])` with a cut divider. Otherwise, `receiptAutoPrint` prints the receipt and leaves 1-tap kitchen/label buttons on the result screen.
4. **Committed-only Pre-check, explicit non-fiscal disclaimer, client-side reprints without Audit Events:** Pre-check requires committed Check(s) with `balance_vnd > 0` (disabled when uncommitted draft items exist, matching *Thu tiền*). Every customer slip carries the non-fiscal disclaimer; reprints carry `[IN LẠI]`; no backend Audit Event is recorded on print.

---

## 3. Non-Fiscal Receipt Boundary

This specification resolves the **non-fiscal opening-day customer slip boundary** referenced in [`docs/backlog/open-questions.md`](../../backlog/open-questions.md):

| Document | Title | When Permitted | Financial Authority | Fiscal Status |
| --- | --- | --- | --- | --- |
| **Pre-check** (*Phiếu tạm tính*) | `PHIẾU TẠM TÍNH` | Open Check(s) with `balance_vnd > 0`, at least one non-withdrawn allocation, and no uncommitted draft items on the Session | Live `CheckResponse` (server-committed prices, adjustments, partial payments, `transfer_reference`) | Non-fiscal: banner/subtitle *"Chưa thanh toán — Vui lòng kiểm tra trước khi thanh toán"* + footer *"Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT"* |
| **Payment Receipt** (*Phiếu thanh toán*) | `PHIẾU THANH TOÁN` | Settled Check(s) (`state === "SETTLED"` or `balance_vnd === 0` with valid payment/comp settlement) on an active POS Session or a `CompletedSaleResponse` | Settled `CheckResponse` / `CompletedSaleCheckResponse` (plus additive `post_sale_corrections` on `CompletedSaleResponse`) | Non-fiscal: footer *"Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT"*. Reprints display `[IN LẠI]` banner and reprint timestamp |

No change is made to `CONTEXT.md`'s commercial/financial model: a `Check` remains the billing grouping, `Payment` remains the receipt of money, and both printed documents are pure derived views rendered at print time.

---

## 4. Backend Specification (`internal/store`)

No changes are required in `internal/sales`, `internal/preparation`, or `internal/audit`.

### 4.1 Migration `000033_add_store_profile_receipt_fields.sql`

File: `apps/server/internal/platform/database/migrations/000033_add_store_profile_receipt_fields.sql`

```sql
ALTER TABLE store_profile
    ADD COLUMN IF NOT EXISTS wifi_info TEXT NOT NULL DEFAULT ''
        CHECK (char_length(wifi_info) <= 120),
    ADD COLUMN IF NOT EXISTS receipt_footer TEXT NOT NULL DEFAULT ''
        CHECK (char_length(receipt_footer) <= 200);
```

### 4.2 SQL Queries (`apps/server/sql/queries/store.sql`)

Update `UpdateStoreProfile` to also persist `wifi_info` and `receipt_footer`:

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

`GetStoreProfile` (`SELECT * FROM store_profile WHERE id = 1`) and `LockStoreProfile` automatically pick up the new columns upon `sqlc generate`. `GetStoreName` remains unchanged so `GET /api/v1/store/public-profile` returns only `store_name`.

### 4.3 Domain DTOs, Normalization, Validation & HTTP Mapping

1. **Struct extensions** (`profile.go`, `reads.go`):
   - `UpdateProfileCommand`: adds `WifiInfo string \`json:"wifi_info"\`` and `ReceiptFooter string \`json:"receipt_footer"\``.
   - `Profile`: adds `WifiInfo string \`json:"wifi_info"\`` and `ReceiptFooter string \`json:"receipt_footer"\`` (included in idempotency fingerprint, no-op comparison, and `STORE_PROFILE_UPDATED` audit `before`/`after`).
   - `ProfileResponse`: adds `WifiInfo string \`json:"wifi_info"\`` and `ReceiptFooter string \`json:"receipt_footer"\``.
   - `PublicProfileResponse`: **unchanged** (`StoreName` only).
2. **Normalization (`NormalizeProfile`)**:
   - `WifiInfo`: `strings.TrimSpace(cmd.WifiInfo)` (rejects embedded line breaks in validation so it stays a clean single line).
   - `ReceiptFooter`: converts `\r\n` and `\r` to `\n`, trims leading/trailing whitespace via `strings.TrimSpace`.
3. **Validation (`ValidateProfile`)**:
   - `ErrWifiInfoInvalid` → HTTP `400`, code `STORE_WIFI_INFO_INVALID`:
     - `utf8.RuneCountInString(p.WifiInfo) > 120` or contains `\n` or `\r`.
   - `ErrReceiptFooterInvalid` → HTTP `400`, code `STORE_RECEIPT_FOOTER_INVALID`:
     - `utf8.RuneCountInString(p.ReceiptFooter) > 200`, OR when non-empty has more than `3` lines (`strings.Count(p.ReceiptFooter, "\n") > 2`).
4. **Error mapping (`http.go`)**:
   - Add `badRequest(ErrWifiInfoInvalid, "STORE_WIFI_INFO_INVALID")` and `badRequest(ErrReceiptFooterInvalid, "STORE_RECEIPT_FOOTER_INVALID")` to `httpErrors`.
5. **Codegen**:
   - Regenerate `sqlc`, Swagger (`docs/swagger.*`), and TypeScript models (`apps/web/src/api/generated/`).

---

## 5. Printing Architecture (`apps/web/src/lib/printing/`, ADR-088 & ADR-091)

### 5.1 Extended Types (`apps/web/src/lib/printing/types.ts`)

```typescript
export type PrintDocumentKind =
  | "report"
  | "handover"
  | "kitchen_ticket"
  | "cup_label"
  | "pre_check"
  | "payment_receipt";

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

Both `PrintReceiptItemsBlock` and `PrintQrBlock` join the `PrintBlock` union. Keeping currency formatting (`unitPriceText`, `lineTotalText`, and modifier surcharge text such as `"Trân châu trắng (+5.000₫)"`) in the pure builder matches `PrintKeyValueRow`, `PrintTableBlock`, and `PrintCupLabelBlock`, so transports stay locale- and currency-agnostic.

### 5.2 `BrowserPrintTransport` & `print.css` Extensions

1. **Rendering `receipt-items` (`browser-print.ts` + `print.css`)**:
   - Each item renders as `.open-pos-print-receipt-item`:
     - Top row (`.open-pos-print-receipt-item-head`): bold `itemName` + optional `(sizeName)` on the left; bold `tabular-nums` `lineTotalText` on the right.
     - Sub-row (`.open-pos-print-receipt-item-calc`): muted `${quantity} × ${unitPriceText}`.
     - Modifiers list (`.open-pos-print-receipt-item-modifiers`): compact indented lines `+ ${mod}` (already formatted by the builder, e.g., `Trân châu trắng (+5.000₫)` or `Ít đá`).
     - Note (`.open-pos-print-receipt-item-note`): muted italic `Ghi chú: ${note}` when present.
   - Separated by subtle dotted row hairlines; `break-inside: avoid` per item.
   - All text interpolated strictly via `escapeHTML`.
2. **Rendering `qr` (`browser-print.ts` + `print.css`)**:
   - A pure helper `renderQrCodeSvgMarkup(payload, sizePx)` backed by `QRCodeSVG` (`qrcode.react`) + `renderToStaticMarkup` (`react-dom/server`) generates inline SVG with `level="M"`, `marginSize={4}`, `bgColor="#ffffff"`, `fgColor="#000000"`.
   - `renderPrintDocumentHTML`, `renderPrintBatchHTML`, and `BrowserPrintTransport` all accept an optional QR SVG renderer parameter (defaulting to `renderQrCodeSvgMarkup`) and size the QR from `paper` (`144px` on `80mm`, `120px` on `58mm`).
   - Renders inside `.open-pos-print-qr` (centered, `break-inside: avoid`):
     - Optional `.open-pos-print-qr-title`
     - `.open-pos-print-qr-code` containing the inline SVG (forced white background with `print-color-adjust: exact`)
     - Optional `.open-pos-print-qr-lines` with monospace emphasis for account number and transfer reference.
   - If `payload.trim() === ""`, renders nothing safely.
3. **Thermal batch compatibility**:
   - `printBatch([receiptDoc, ...kitchenDocs], "80mm")` already inserts `.open-pos-print-cut-divider` (`✂ - - - - - - - - - -`) and `break-after: page` between every thermal document (`cutAfter !== false`), requiring zero structural changes to `printBatch`.

### 5.3 Pure Customer Bill Builders (`apps/web/src/lib/printing/builders/customer-bill.ts`)

Shared constants:
- `DEFAULT_RECEIPT_FOOTER = "Cảm ơn quý khách & hẹn gặp lại!"`
- `NON_FISCAL_DISCLAIMER = "Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT"`
- `PRE_CHECK_SUBTITLE = "Chưa thanh toán — Vui lòng kiểm tra trước khi thanh toán"`

#### Shared Normalization & Consolidation
- **Allocations**:
  - Exclude every allocation with `withdrawn === true` or `allocated_quantity <= 0`.
  - Compute `unitPriceVnd`:
    - If `committed_quantity > 0 && committed_total_vnd != null`: `Math.round(committed_total_vnd / committed_quantity)`.
    - Otherwise `allocated_quantity > 0`: `Math.round(amount_vnd / allocated_quantity)`.
  - Consolidate identical allocations sharing `(itemName, sizeName, sortedModifiersKeyWithSurcharges, trimmedNote, unitPriceVnd)` by summing `allocated_quantity` and `amount_vnd`, preserving first-seen order.
- **Store Header & Footer**:
  - Header lines: `[profile.address, profile.hotline ? "Hotline: " + profile.hotline : null]` filtered to non-empty trimmed strings.
  - Footer lines:
    1. Optional `Wi-Fi: ${profile.wifi_info}` when non-empty.
    2. Custom `profile.receipt_footer` split on `\n` (trimmed non-empty lines), falling back to `[DEFAULT_RECEIPT_FOOTER]`.
    3. Always appends `NON_FISCAL_DISCLAIMER` as the final footer line.

#### `buildPreCheckDocument(input: PreCheckBuildInput): PrintDocument | null`
- **Inputs**: `session`, `checkId?` (defaults to the session's live open check), `storeProfile`, `actorName`, `printedAt` (default `new Date()`), `paper: "80mm" | "58mm"`, `showQr: boolean`.
- **Eligibility**: returns `null` if no target check exists, `balance_vnd <= 0`, or 0 non-withdrawn items exist.
- **Document (`kind: "pre_check"`, `cutAfter: true`)**:
  1. `header`: `storeName`, `[address, hotline]`, title `"PHIẾU TẠM TÍNH"`.
  2. `note`: `[PRE_CHECK_SUBTITLE]`.
  3. `meta`:
     - `Đơn`: `#${serviceNumber}` · `Bàn ...` (or `Mang đi`)
     - `Giờ in`: `DD/MM/YYYY HH:mm` (`Asia/Ho_Chi_Minh`)
     - `Thu ngân`: `actorName`
  4. `divider` (`dashed`)
  5. `receipt-items`: consolidated item rows.
  6. `divider` (`dashed`)
  7. `kv` (Totals):
     - `Tổng số món`: `${totalQuantity} món`
     - When adjustments (`baseChargeVnd > chargeVnd`) or partial payments (`effectiveReceivedVnd > 0`) exist:
       - `Tạm tính`: `formatVND(baseChargeVnd)`
       - If `baseChargeVnd > chargeVnd`: `Miễn phí / Giảm trừ`: `-${formatVND(baseChargeVnd - chargeVnd)}`
       - If `effectiveReceivedVnd > 0`: `Đã thanh toán`: `-${formatVND(effectiveReceivedVnd)}`
     - Final bold row (`emphasis: "strong"`): label is `CÒN PHẢI THU` when `effectiveReceivedVnd > 0`, otherwise `TỔNG CỘNG`, value `formatVND(balanceVnd)`.
  8. Optional `qr` block (when `showQr === true` AND `storeProfile.vietqr?.bank_bin` AND `storeProfile.vietqr?.account_number` AND `check.transfer_reference` non-empty AND `balanceVnd > 0`):
     - `payload`: `buildVietQrPayload({ bin, accountNumber, amountVnd: balanceVnd, reference: check.transfer_reference })`
     - `title`: `"Quét VietQR để thanh toán"`
     - `lines`: `[bankShortName ? "${bankShortName} · ${accountNumber}" : accountNumber, accountName, "Nội dung CK: ${check.transfer_reference}", "Số tiền: ${formatVND(balanceVnd)}"]` (filtering empty strings).
  9. `divider` (`dashed`) + footer `note` (Wi-Fi + receipt footer) + `footer` (`NON_FISCAL_DISCLAIMER`).

#### `buildPaymentReceiptDocuments(input: SessionReceiptBuildInput): PrintDocument[]` & `buildCompletedSaleReceiptDocuments(input: CompletedSaleReceiptBuildInput): PrintDocument[]`
- Both adapt into one shared pure core `buildReceiptDocumentFromCheck(...)` (`kind: "payment_receipt"`, `cutAfter: true`):
  - For an active `ServiceSessionResponse`: selects the specified `checkId` (or all live settled checks; returns `[]` if none are settled).
  - For a `CompletedSaleResponse`: builds 1 `PrintDocument` per `CompletedSaleCheckResponse` (almost always 1; if split into multiple checks, returns `[doc1, doc2, ...]` printed in one batch with cut dividers and `Phiếu 1/N` subtitle).
- **Blocks per receipt**:
  1. `header`: `storeName`, `[address, hotline]`, title `"PHIẾU THANH TOÁN"`.
  2. When `isReprint === true`: `banner` (`tone: "alert"`, `text: "IN LẠI"`).
  3. `meta`:
     - `Đơn`: `#${serviceNumber}` · `Bàn ...` (or `Mang đi`)
     - `Thanh toán`: `DD/MM/YYYY HH:mm` (latest valid payment `received_at`, or `completed_at`)
     - If `isReprint === true`: `Giờ in lại`: `DD/MM/YYYY HH:mm`
     - `Thu ngân`: `actorName` / `completed_by_display_name`
  4. `divider` (`dashed`)
  5. `receipt-items`: consolidated non-withdrawn items.
  6. `divider` (`dashed`)
  7. `kv` (Totals):
     - `Tổng số món`: `${totalQuantity} món`
     - If `baseChargeVnd > chargeVnd`:
       - `Tạm tính`: `formatVND(baseChargeVnd)`
       - `Miễn phí / Giảm trừ`: `-${formatVND(baseChargeVnd - chargeVnd)}`
     - **`TỔNG THANH TOÁN`** (`emphasis: "strong"`): `formatVND(chargeVnd)`.
  8. `divider` (`dashed`) + `kv` (Payments — non-voided payments only):
     - For each non-voided `CASH` payment:
       - `Tiền mặt (khách đưa)`: `formatVND(cash_tendered_vnd ?? applied_amount_vnd)`
       - `Tiền thối`: `formatVND(change_due_vnd ?? 0)`
     - For each non-voided `MANUAL_QR` payment:
       - `Chuyển khoản (VietQR)`: `formatVND(applied_amount_vnd)`
       - If `transaction_reference`: `Mã GD`: `transaction_reference` (`emphasis: "muted"`)
     - If check had pre-closure completed refunds (`total_refunded_vnd > 0`):
       - `Đã hoàn tiền`: `-${formatVND(total_refunded_vnd)}`
     - If check settled purely via 100% Comp (`chargeVnd === 0` and 0 valid payments):
       - `Thanh toán`: `Miễn phí toàn bộ (0₫)`
  9. **Post-sale corrections** (on `CompletedSaleResponse` when `post_sale_corrections.length > 0`, placed on the final check document):
     - `divider` (`dashed`)
     - `section`: `"ĐIỀU CHỈNH SAU BÁN"`
     - `kv`:
       - Each post-sale Comp: `Miễn phí sau bán`: `formatVND(amount_vnd)`
       - Each deduplicated post-sale Refund: `Hoàn tiền (${methodLabel})`: `formatVND(amount_vnd)` (with `(Chưa hoàn)` suffix if still pending)
       - If total `outstanding_refund_vnd > 0`: `Còn phải hoàn` (`emphasis: "danger"`): `formatVND(outstandingTotal)`
  10. `divider` (`dashed`) + footer `note` (Wi-Fi + receipt footer) + `footer` (`NON_FISCAL_DISCLAIMER`).

#### Sample Builders (for `/settings` Test Print)
- `buildSamplePreCheckDocument(profile, paper, showQr)` and `buildSamplePaymentReceiptDocument(profile, paper)`:
  - Use the live `StoreProfile` (falling back to `"Open POS Cafe"` when unavailable), 2 representative items (*Cà phê sữa đá (L)* + *Trân châu trắng*, *Bánh sừng bò*), sample VietQR (`SAMPLE_AMOUNT_VND` + `transfer_prefix + "000001"`) when VietQR is configured and `showQr` is true, and real `wifi_info` / `receipt_footer`.

---

## 6. Frontend UI Flows & Takeaway Batch Coordination

### 6.1 Store Profile Form (`/manage/store`)
- `StoreDraft` (`apps/web/src/features/store/lib/store-form.ts`) adds `wifiInfo` and `receiptFooter`, mapped cleanly to `wifi_info` and `receipt_footer` in `toUpdateCommand` and `draftFromProfile`, plus `STORE_WIFI_INFO_INVALID` / `STORE_RECEIPT_FOOTER_INVALID` in `FIELD_BY_CODE`.
- `StoreProfileForm` adds a **"Thông tin in trên hóa đơn"** section with:
  - Input **Thông tin Wi-Fi** (`maxLength={120}`, placeholder `VD: The MAY Guest · MK: 12345678`, live character counter).
  - Textarea **Lời chào cuối phiếu** (`maxLength={200}`, rows `3`, placeholder `Cảm ơn quý khách & hẹn gặp lại!`, helper text *"Tối đa 3 dòng, tối đa 200 ký tự. Để trống sẽ dùng lời chào mặc định."*, live character counter).

### 6.2 Per-Device Preferences (`/settings` & `usePreferencesStore`)
- `usePreferencesStore` (`pos_preferences` in `localStorage`) adds:
  - `receiptAutoPrint: boolean` (default `false`)
  - `receiptPaper: "80mm" | "58mm"` (default `"80mm"`)
  - `receiptShowQr: boolean` (default `true`)
- `SettingsView` adds a **"In hóa đơn khách hàng"** card (`scope="device"`, always visible — no Store Feature gate):
  - **Tự động in phiếu thanh toán**: `Switch` (default OFF). When `receiptAutoPrint` is ON and Spec 1's active `kitchenAutoPrint` is non-`"off"`, displays a concise contextual note:
    - `kitchenAutoPrint === "kitchen"` and `receiptPaper === kitchenPaper`: *"Đơn Mang đi sẽ tự động gộp Phiếu thanh toán và Phiếu bếp trong 1 lần in duy nhất (có vạch cắt)."*
    - Otherwise: *"Đơn Mang đi sẽ ưu tiên tự động in Phiếu thanh toán; Phiếu bếp / Tem ly vẫn có nút in 1 chạm trên màn hình kết quả."*
  - **Khổ giấy hóa đơn**: `Segmented` (`80mm` / `58mm`).
  - **In mã VietQR trên phiếu tạm tính**: `Switch` (default ON; helper text notes whether Store Profile currently has VietQR configured).
  - **In thử kiểm tra máy in**: **"In thử tạm tính"** and **"In thử thanh toán"** buttons.

### 6.3 Customer Bill Printing Controller (`apps/web/src/features/printing/use-customer-bill-print.ts`)

Pure factory `createCustomerBillPrintController(deps)` + React hook `useCustomerBillPrint()` (reading `useStoreProfile()`, `usePreferencesStore()`, `useSessionStore()`, and `useOperationalPrint()`):

- **`printPreCheck(session, opts?: { checkId?: string })`**:
  - Builds Pre-check doc via `buildPreCheckDocument`; if `null`, notifies `"Đơn này chưa có khoản cần thu để in tạm tính"`; otherwise calls `printService.printBatch([doc], receiptPaper)`.
- **`printSessionReceipt(session, opts?: { checkId?: string; isReprint?: boolean })`**:
  - Builds receipt doc(s) via `buildPaymentReceiptDocuments`; if empty, notifies `"Đơn này chưa được thanh toán"`; otherwise calls `printService.printBatch(docs, receiptPaper)`.
- **`printCompletedSaleReceipt(sale)`**:
  - Always passes `isReprint: true`, builds via `buildCompletedSaleReceiptDocuments`, calls `printService.printBatch(docs, receiptPaper)`.
- **`autoPrintAfterPayment(input)`** — unified auto-print coordinator for POS checkout:
  - Input: `{ session, serviceMode, submittedOrderId?: string | null, submitSucceeded?: boolean, actorName?: string | null }`.
  - Decision matrix:
    1. **Dine-in (`serviceMode === "DINE_IN"`)**:
       - If `receiptAutoPrint === true` → print `[...receiptDocs]` at `receiptPaper`, return `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
       - Else → no-op.
    2. **Takeaway (`serviceMode === "TAKEAWAY"`)**:
       - If `receiptAutoPrint === true`:
         - If `submitSucceeded === true` AND `submittedOrderId` AND `canPrintKitchen` AND `kitchenAutoPrint === "kitchen"` AND `receiptPaper === kitchenPaper`:
           - Build `receiptDocs` + `kitchenDocs` (at `receiptPaper`, `isReprint: false`). If every item skips kitchen tickets (`kitchenDocs` is empty), the batch naturally contains only `receiptDocs`.
           - Call **one** `printBatch([...receiptDocs, ...kitchenDocs], receiptPaper)`!
           - Return `{ printedReceipt: true, printedKitchen: kitchenDocs.length > 0, printedLabels: false }` so `pos-view.tsx` records kitchen keys as printed (`ALL_STATIONS_PRINTED_KEY`) only when `printedKitchen === true`.
         - Else (either `submitSucceeded === false`, `kitchenAutoPrint === "off"`, `kitchenAutoPrint === "label"`, or `receiptPaper !== kitchenPaper`):
           - Print `[...receiptDocs]` at `receiptPaper` (customer receipt takes priority; manual 1-tap kitchen/label buttons remain visible on the result screen).
           - Return `{ printedReceipt: true, printedKitchen: false, printedLabels: false }`.
       - If `receiptAutoPrint === false`:
         - Delegate to Spec 1's `autoPrintAfterSubmit` when `submitSucceeded && submittedOrderId` (exact existing behavior, zero regression!).

### 6.4 POS & History UI Touchpoints

1. **`DineInPanel` & `DineInActions` (`apps/web/src/features/pos/components/`)**:
   - When `status.openCheck !== null && !status.hasMultipleOpenChecks` (check is open with `balance_vnd > 0`): show secondary button **"In tạm tính"** (disabled when `!canCollect(status)`, i.e., uncommitted draft items exist).
   - When the session has settled check(s) (`status.canClose` or `owed === 0` with settled check): show **"In phiếu thanh toán"** (or **"In lại phiếu thanh toán"** if already printed in this session state).
2. **`PaymentDialog` & `PosPaymentDialog`**:
   - Before payment (`!isPaid && isCommitted && totalVnd > 0`): compact secondary button **"In tạm tính"** so a cashier can print a pre-check right before collecting money.
   - Result screen (`isPaid === true`): new `postPaymentActions?: React.ReactNode` slot rendered unconditionally for **both Dine-in and Takeaway** (even if Takeaway `submitStatus === "failed"`), displaying 1-tap **"In phiếu thanh toán"** (switching to **"In lại phiếu thanh toán"** once printed). Existing `postSubmitActions` stays right below it when `submitStatus === "submitted"`.
3. **`CheckPanel` & `CheckPanelActions`**:
   - Unpaid committed check → **"In tạm tính"**.
   - Settled check → **"In lại phiếu thanh toán"**.
4. **`PendingOrderRow` / `PendingOrdersDrawer`**:
   - Settled takeaway/pending session → compact **"In lại hóa đơn"** button alongside existing Spec 1 reprint buttons.
   - Committed unpaid session → compact **"In tạm tính"** button.
5. **`CompletedSaleDialog` (POS session closure dialog)**:
   - Secondary button **"In lại phiếu thanh toán"** (`isReprint: true`).
6. **`SaleDetailSheet` / `SaleDetailContent` (`/history`)**:
   - Action button **"In lại phiếu thanh toán"** (`isReprint: true`) placed prominently in the action area (available to both Cashier viewing current-shift sales and Manager viewing full history; Barista has no access to `/history`).

---

## 7. Error Handling & Edge Cases

1. **Store Profile still loading or transiently unavailable when printing**: falls back gracefully to `storeName: "Open POS"`, empty address/hotline/Wi-Fi, default thank-you footer, and omits VietQR rather than crashing or blocking printing.
2. **Store Profile has no VietQR configured while device has `receiptShowQr: true`**: Pre-check prints cleanly without a QR block (no empty box or broken image); `/settings` shows a subtle hint that VietQR must be configured in `/manage/store`.
3. **All items withdrawn or Check has 0 balance when invoking Pre-check**: builder returns `null`; controller shows an informative toast without calling `window.print()`.
4. **Takeaway checkout succeeds in paying but `SubmitOrder` fails**: `autoPrintAfterPayment` still prints the Payment Receipt (when `receiptAutoPrint` is ON) because the customer has already paid, and `postPaymentActions` still offers manual **"In phiếu thanh toán"** on the result screen.
5. **Voided payments on a Check**: excluded from customer-facing payment lines so a cashier's corrected entry mistake never confuses the customer receipt; only valid confirmed payments appear.
6. **Multi-check Completed Sale**: emits 1 receipt per Check in a single `printBatch` with cut dividers and `Phiếu 1/N` labels.
7. **Browser print error / Cancel**: caught around `printBatch`, shows a non-blocking error toast on real exceptions, cleans up `#open-pos-print-root` via `afterprint` + fallback timer, never alters POS state.

---

## 8. Testing & Verification Plan

### Backend (Go Unit & Integration Tests — `apps/server/internal/store/`)
1. **Migration `000033`**: verifies `wifi_info` and `receipt_footer` default to `''` and enforce `char_length` DB constraints.
2. **Normalization & validation (`profile_test.go`)**:
   - Valid `wifi_info` (up to 120 Unicode runes) and `receipt_footer` (up to 200 Unicode runes, 1–3 lines, `\r\n` normalized to `\n`).
   - Rejects `wifi_info` > 120 runes or containing newline (`ErrWifiInfoInvalid` → `400 STORE_WIFI_INFO_INVALID`).
   - Rejects `receipt_footer` > 200 runes or > 3 lines (`ErrReceiptFooterInvalid` → `400 STORE_RECEIPT_FOOTER_INVALID`).
3. **HTTP & Integration (`store_integration_test.go`)**:
   - `PUT /api/v1/store/profile` persists `wifi_info` and `receipt_footer`, records `before`/`after` in `STORE_PROFILE_UPDATED` audit event, handles idempotent replay and no-op updates.
   - `GET /api/v1/store/profile` returns both fields; `GET /api/v1/store/public-profile` returns **only** `store_name` (asserts JSON keys do not include `wifi_info` or `receipt_footer`).

### Frontend (`bun test`)
1. **`apps/web/src/lib/printing/builders/customer-bill.test.ts`**:
   - Pre-check: item consolidation across rounds, excluding `withdrawn` allocations, partial payments & comp adjustments (`CÒN PHẢI THU` vs `TỔNG CỘNG`), VietQR inclusion/omission rules, custom vs default footer, Wi-Fi line, non-fiscal disclaimer, returns `null` on zero balance.
   - Payment receipt (live Session & `CompletedSaleResponse`): cash tender + change, Manual QR + transaction reference, mixed/multi-payment, voided payment exclusion, 100% comp receipt, `[IN LẠI]` banner & reprint timestamp, `ĐIỀU CHỈNH SAU BÁN` section for post-sale Comps/Refunds/outstanding refund, multi-check batching.
2. **`apps/web/src/lib/printing/printing.test.ts`**:
   - `renderPrintDocumentHTML` for `receipt-items` (XSS escaping, modifiers with/without surcharge, note) and `qr` (SVG output, title, lines, empty payload no-op).
   - `renderPrintBatchHTML` combining `payment_receipt` + `kitchen_ticket` emits cut divider between them.
3. **`apps/web/src/features/printing/use-customer-bill-print.test.ts`**:
   - Full Takeaway auto-print decision matrix:
     - `receiptAutoPrint: true` + `kitchenAutoPrint: "kitchen"` + same paper (`80mm`/`80mm` or `58mm`/`58mm`) + `submitSucceeded: true` → single `printBatch` with `[receipt, ...kitchen]`.
     - `receiptAutoPrint: true` + `kitchenAutoPrint: "kitchen"` + different paper (`80mm`/`58mm`) → prints receipt only.
     - `receiptAutoPrint: true` + `kitchenAutoPrint: "label"` → prints receipt only.
     - `receiptAutoPrint: true` + `submitSucceeded: false` → still prints receipt.
     - `receiptAutoPrint: false` → delegates cleanly to Spec 1 `autoPrintAfterSubmit`.
   - Dine-in auto-print prints receipt only when `receiptAutoPrint: true`.
4. **UI & Store tests**:
   - `store-form.test.ts` & `store-profile-form.test.tsx`: `wifiInfo` & `receiptFooter` round-trip, dirty detection, error-code field mapping.
   - `use-preferences-store` merge tests: `receiptAutoPrint`, `receiptPaper`, `receiptShowQr` validation & fallback defaults.
   - `settings-view.test.tsx`: renders *In hóa đơn khách hàng* unconditionally, shows Takeaway batching hint accurately, triggers test prints.
   - `payment-dialog.test.tsx`, `dine-in-actions.test.tsx`, `sale-detail-sheet.test.tsx`: verify Pre-check disabled when draft items exist, Payment Receipt button renders on paid result screen (both Dine-in and Takeaway) and `/history` detail sheet.

---

## 9. Architecture Decision Record (`ADR-091`) & Documentation Updates

Record **ADR-091** in `spec/decisions.md` during implementation:
- Customer Pre-check slips (*Phiếu tạm tính*) and Payment Receipts (*Phiếu thanh toán*) are derived client-side views rendered through `apps/web/src/lib/printing/` (`ADR-088`) without introducing server-side receipt tables, sequential receipt numbering, or print Audit Events.
- Both documents explicitly enforce a non-fiscal boundary (prohibiting VAT/fiscal invoice titles or tax IDs and carrying a non-fiscal disclaimer), leaving registered fiscal e-invoicing to a future dedicated subsystem once the cafe's fiscal identity is confirmed.
- `StoreProfile` (`internal/store`) owns store-wide receipt customization (`wifi_info`, `receipt_footer`), strictly excluded from unauthenticated `/store/public-profile`.
- `PrintBlock` adds `receipt-items` and `qr` (rendered as offline black-on-white SVG via `qrcode.react` in `BrowserPrintTransport`, ready for native ESC/POS `GS ( k` QR commands in future hardware transports), and Takeaway checkout merges same-paper Payment Receipt + Kitchen Ticket auto-prints into one `printBatch`.
- Update `docs/backlog/open-questions.md` (recording that the non-fiscal customer receipt boundary is settled in ADR-091 while the fiscal e-invoice path remains open) and `ROADMAP.md`.
