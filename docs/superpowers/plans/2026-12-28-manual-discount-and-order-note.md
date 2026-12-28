# Manual Discounts and Order Note Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a cashier enter a per-line and a whole-bill discount (percent or VND, with a reason) that stacks on automatic Promotions, and a note for the whole order.

**Architecture:** `manual_discounts` stores what the cashier asked for, keyed to a draft line, draft, committed item or Check. `internal/discount` evaluates it after the automatic Promotions, and `internal/checkledger` writes the result as ordinary `check_discounts` rows with `source = 'MANUAL'`, so corrections, refunds and reports keep working. The order note is a column on `service_sessions`.

**Tech Stack:** Go (echo, sqlc, PostgreSQL), swag + orval codegen, React + TanStack Query, `bun test`.

**Spec:** `docs/superpowers/specs/2026-12-28-manual-discount-and-order-note-design.md`

## Global Constraints

- Kind is `PERCENT` (integer 1–100) or `FIXED` (positive whole VND).
- Reason is required when setting: trimmed, 1–200 characters. Removing needs no reason.
- Permission is `sales.operate`. No Manager PIN, no cap setting.
- Order of calculation: item Promotion → manual line → bill Promotion → manual bill. Each works on what the previous step left.
- Percent rounds up to the next 1.000đ: per unit for lines, once for the bill. A fixed line amount is per unit. No step takes more than what is left.
- Promotion bill-total bounds still test the menu-price Subtotal.
- After a Check's discounts are locked: no change to existing lines or the bill discount; new lines may still take a manual line discount.
- Only the server computes money (ADR-053). Only `internal/checkledger` writes a Check's money (ADR-093).
- Discount names shown to people: `Giảm giá tay` (line), `Chiết khấu đơn` (bill). The reason is never printed on customer slips or shown to guests.
- Splits and merges never change the total VND of manual discount.
- A command that would bring a Check to 0 through a manual discount needs `confirm_zero`; a settled 0 Check cannot be reopened.
- Order note: trimmed, at most 200 characters, blank clears. Never on pre-checks or receipts.
- Migrations are rerunnable. The app is not live, so breaking API changes are fine.
- Branch `feat/manual-discount-order-note`, one commit per task, one PR at the end. No `Co-Authored-By` trailer.
- Never hand-edit generated code; run `task codegen`. Integration tests need `task db:up`.

## Review Focus

- A cancel or split shrinks an unlocked bill below a `FIXED` manual discount: the discount caps at what is left, never negative (Task 1, Task 2).
- A discount larger than a sent bill while the draft still has items: refused, so no discount is lost (Task 4).
- The same item is added again after its line was discounted: a new undiscounted line appears, with no unique-index error (Task 3).
- A repeated request (double tap, network retry): one discount, not two (Task 4).
- A Payment lands before the discount command: the command is refused and the collected amount stands (Task 4).
- A committed item split over two Checks, one of them paid: the line discount is refused for the whole item, nothing half-applied (Task 4).

---

### Task 1: Engine evaluates manual discounts

**Files:**
- Modify: `apps/server/internal/discount/engine.go`
- Test: `apps/server/internal/discount/engine_test.go`

**Interfaces:**
- Produces:
  ```go
  type Manual struct { Kind Kind; Value int64; StaffID uuid.UUID; Reason string }
  const ManualItemName, ManualBillName = "Giảm giá tay", "Chiết khấu đơn"
  // Line gains: Manual *Manual
  // Applied gains: Manual *Manual. For a manual entry Promotion holds only Scope, Kind, Value and Name.
  func Evaluate(lines []Line, promotions []Promotion, billAt time.Time, bills []Manual) (Result, error) // several after a merge, applied in order
  func EvaluateItems(lines []Line, promotions []Promotion, subtotalVND int64) ([]Applied, error) // now includes manual line entries
  ```
- `Result.Applied` order: item Promotions, manual lines (one entry per line, in line order), bill Promotion, manual bills in the given order.

- [ ] **Step 1: Write failing tests**
  - `TestManualStacksOnPromotions`: 2 × 35000, ITEM Promotion 10%, bill manual 20% → applied amounts `8000`, `13000`; `DiscountVND == 21000`.
  - `TestManualLinePercentRoundsPerUnit`: 2 × 35000, manual 10% → `8000`.
  - `TestManualLineFixedIsPerUnit`: 2 × 35000, manual FIXED 5000 → `10000`.
  - `TestManualNeverExceedsRemainder`: manual line FIXED 50000 on 1 × 35000 after a 10% Promotion → `31000`; manual bill FIXED 999999 → equals the remaining net, shares sum to it.
  - `TestManualKeepsBillPromotionThreshold`: bill Promotion with `MinBillVND` 70000 still applies when a manual line discount takes the net below 70000.
  - `TestSeveralManualBillsApplyInOrder`: FIXED 10000 then FIXED 50000 on 40000 → `10000`, `30000`.
  - `TestManualZeroRemainderIsOmitted`: a line already fully discounted yields no manual entry and no zero share.
- [ ] **Step 2:** `cd apps/server && go test ./internal/discount/ -run Manual -v` → FAIL (undefined `Manual`).
- [ ] **Step 3: Implement.** Reuse `unitAmount` and `allocate` by building a `Promotion{Scope, Kind, Value, Name}` from the `Manual`. Update the existing callers (`checkledger/discounts.go`, `sales/draft_estimate.go`) to pass `nil`.
- [ ] **Step 4:** `go test ./internal/discount/ ./internal/checkledger/` → PASS.
- [ ] **Step 5:** Commit `feat(discount): evaluate manual line and bill discounts`.

### Task 2: Storage and Check ledger

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000040_add_manual_discounts.sql`
- Create: `apps/server/internal/checkledger/manual.go`
- Modify: `apps/server/sql/queries/{checkledger,discount,sales}.sql`, `internal/checkledger/{discounts.go,ownership_test.go}`, `internal/discount/load.go`, `internal/sales/{discounts.go,dto.go}`
- Test: `apps/server/internal/checkledger/check_integration_test.go`

**Interfaces:**
- Consumes: Task 1 `discount.Manual`.
- Produces:
  - Table `manual_discounts(id, draft_item_id, order_draft_id, committed_item_id, check_id, kind, value, reason, staff_identity_id, staff_access_session_id, created_at)` with `num_nonnulls(<four targets>) = 1`, the Global Constraints as CHECKs, a partial unique index on the draft-item, draft and committed-item targets (a Check may hold several rows after a merge), `ON DELETE CASCADE` on the two draft targets. FK targets as `checks.settled_*` use.
  - `check_discounts` gains `source TEXT NOT NULL DEFAULT 'PROMOTION'`, `reason TEXT`, `staff_identity_id UUID`, `entered_at TIMESTAMPTZ` (snapshot of who entered it and when; reports and history read these, never `manual_discounts`); `promotion_id` and `campaign_id` become nullable; a CHECK requires both ids for `PROMOTION`, and neither plus reason and staff for `MANUAL`. Manual rows store `campaign_name = ''` and the fixed names from Task 1.
  - `order_draft_items` gains `discount_key TEXT NOT NULL DEFAULT ''`, added to `order_draft_item_composition_unique`.
  - In `checkledger`:
    ```go
    type ManualInput struct { Kind string; Value int64; Reason string }
    func (c *Check) SetBillDiscount(ctx context.Context, in ManualInput, by Evidence) error   // ErrDiscountsLocked when locked; reprices
    func (c *Check) ClearBillDiscount(ctx context.Context) error                              // same
    func (c *Check) SetLineDiscount(ctx context.Context, committedItemID uuid.UUID, in ManualInput, by Evidence) error
    func (c *Check) ClearLineDiscount(ctx context.Context, committedItemID uuid.UUID) error
    ```
  - `discount.CheckManual(ctx, q, checkID) ([]Manual, error)`; `discount.CheckLines` fills `Line.Manual` from the committed item's row.
  - `sales.CheckDiscountResponse`: `Source string`, `PromotionID *uuid.UUID`.
  - `SetBillDiscount` replaces every bill row of the Check. New write queries are `InsertCheckManualDiscount`, `DeleteCheckManualDiscounts`, `UpsertLineManualDiscount`, `DeleteLineManualDiscount`; add all four to the regexp in `ownership_test.go`.

- [ ] **Step 1: Write failing integration tests** using the file's existing world helpers:
  - `TestSetBillDiscountRepricesCheck`: 70000 Check, PERCENT 20 → `charge_vnd == 56000`, one `check_discounts` row with `source = 'MANUAL'` and the reason.
  - `TestManualFixedCapsAfterCancel`: FIXED 40000 on two 35000 units, cancel one → discount `35000`, charge `0`.
  - `TestSetDiscountOnLockedCheckIsRefused`: `errors.Is(err, ErrDiscountsLocked)`, charge unchanged.
  - `TestNewLineOnLockedCheckTakesLineDiscount`: a line added after lock with a manual row gets it; older rows untouched.
- [ ] **Step 2:** `go test -tags=integration ./internal/checkledger/` → FAIL.
- [ ] **Step 3:** Write the migration and queries, run `task server:sqlc`, implement. `replaceDiscounts` passes `CheckManual` to `Evaluate`; `discountNewLines` already covers lines through `EvaluateItems`.
- [ ] **Step 4:** `go test ./... && go test -tags=integration ./internal/checkledger/ ./internal/discount/ ./internal/sales/ ./internal/reports/` → PASS.
- [ ] **Step 5:** Commit `feat(ledger): store manual discounts on Checks`.

### Task 3: Draft discounts, estimate and Commit

**Files:**
- Create: `apps/server/internal/sales/manual_discount_draft.go`
- Modify: `internal/sales/{commit.go,draft_estimate.go,draft_add.go,draft_edit.go,projection.go,dto.go,domain.go,errors.go,routes.go,http.go}`, `sql/queries/sales.sql`, `internal/audit` (event area map)
- Test: create `internal/sales/manual_discount_draft_integration_test.go`

**Interfaces:**
- Consumes: Task 2 table, `ManualInput`, `discount.CheckManual`.
- Produces:
  - Routes (all `sales.operate`): `PUT|DELETE /sales/service-sessions/:id/draft/items/:item_id/discount`, `PUT|DELETE /sales/service-sessions/:id/draft/discount`. PUT body `{request_id, kind, value, reason}`; DELETE takes `request_id` like remove draft item. Both return the Service Session.
  - `ValidateManualDiscount(kind string, value int64, reason string) (checkledger.ManualInput, error)` — used by Task 4.
  - `ManualDiscountResponse{Kind, Value, Reason}` as `manual_discount` on `DraftItemResponse` and `OrderDraftResponse`.
  - `DraftEstimateItem.ManualDiscountVND` (`discount_vnd` stays the Promotion share; `net_vnd` subtracts both). `DraftEstimateDiscount.Source`.
  - A draft bill discount exists only while the draft has items: removing the last item and clearing the draft delete it.
  - The commit command gains `confirm_zero bool`; it is required only when a manual discount takes the Check to 0. The payment flow that commits passes it through.
  - Errors: `DISCOUNT_ZERO_UNCONFIRMED` (409), `DRAFT_DISCOUNT_CONFLICT` (409, at Commit the target Check is locked or has its own bill discount), `CHECK_DISCOUNTS_LOCKED` (409, the draft targets a locked Check), `INVALID_MANUAL_DISCOUNT` (400), `DISCOUNT_REASON_REQUIRED` (400), `DRAFT_DISCOUNT_TARGETS_CHECK` (409, the draft will join an open Check: discount that Check instead).
  - Audit events `MANUAL_DISCOUNT_SET`, `MANUAL_DISCOUNT_REMOVED` with `{service_session_id, scope, target_id, kind, value, reason, previous}`.

- [ ] **Step 1: Write failing tests**
  - `TestDraftLineDiscountEstimateMatchesCommit`: estimate added charge equals the committed Check charge for the Global Constraints example (49000).
  - `TestDiscountedLineDoesNotMerge`: discount a line, add the same item → two lines; edit the second's note to and from → still two lines, no error.
  - `TestDraftBillDiscountMovesToCheck`: after Commit the Check carries it.
  - `TestDraftBillDiscountRefusedWithOpenTarget`: `DRAFT_DISCOUNT_TARGETS_CHECK`; also `PUT check-target` to an existing Check while the draft has a bill discount returns the same error.
  - `TestManualDiscountRequiresReason`: `"   "` → `DISCOUNT_REASON_REQUIRED`; 201 characters → `INVALID_MANUAL_DISCOUNT`; PERCENT 101 and FIXED 0 → `INVALID_MANUAL_DISCOUNT`.
  - `TestFullDraftDiscountSettlesAtCommit`: PERCENT 100 without `confirm_zero` → `DISCOUNT_ZERO_UNCONFIRMED`, nothing committed; with it → Check `SETTLED`, charge 0.
  - `TestEmptiedDraftDropsBillDiscount`: discount, remove the only item, accept a guest round → no discount on it. Same after Clear.
  - `TestCommitRefusesConflictingBillDiscount`: target gains its own discount or a Payment after the draft was discounted → `DRAFT_DISCOUNT_CONFLICT`.
  - `TestRemovingLineDiscountMergesTwinLine`: two identical lines become one with the summed quantity and a merge audit row.
- [ ] **Step 2:** `go test -tags=integration ./internal/sales/ -run Manual -v` → FAIL.
- [ ] **Step 3: Implement.** Setting a line discount sets `discount_key` to the item id, clearing sets `''` and merges into an identical undiscounted line (same quantity check and merge audit as `applyCompositionChange`). Both composition lookup queries add `AND discount_key = ''`, and `applyCompositionChange` skips the lookup for a discounted line. In `commitOrderDraftCore`, copy draft rows to committed item and Check rows after `persistSnapshots` and before `check.AddLines`; the Check copy goes through `SetBillDiscount`.
- [ ] **Step 4:** `go test ./... && go test -tags=integration ./internal/sales/ ./internal/guestorder/ ./internal/audit/` → PASS.
- [ ] **Step 5:** Commit `feat(sales): manual discounts on the order draft`.

### Task 4: Discounts on unpaid Checks and sent lines

**Files:**
- Create: `apps/server/internal/sales/manual_discount_check.go`
- Modify: `internal/sales/{projection.go,dto.go,errors.go,routes.go,http.go,domain.go}`, `sql/queries/sales.sql`
- Test: create `internal/sales/manual_discount_check_integration_test.go`

**Interfaces:**
- Consumes: Task 2 `Check` methods; Task 3 `ValidateManualDiscount`, audit events, `ManualDiscountResponse`.
- Produces:
  - `PUT|DELETE /sales/checks/:check_id/discount` and `PUT|DELETE /sales/service-sessions/:id/committed-items/:committed_item_id/discount`. PUT body adds `confirm_zero bool`.
  - `manual_discount` on `CheckResponse` and `ChargeAllocationResponse`.
  - Errors: `DISCOUNT_ZERO_UNCONFIRMED` (from Task 3, here when a Check would reach 0 and `confirm_zero` is false), `CHECK_DISCOUNTS_LOCKED` (409), `DISCOUNT_WOULD_CLOSE_PENDING_BILL` (409, the Check would reach 0 while a draft with items targets it, whatever `confirm_zero` says).

- [ ] **Step 1: Write failing tests**
  - `TestCheckDiscountAfterSend`: dine-in, sent round, PERCENT 20 → charge drops, audit row written.
  - `TestCheckDiscountReplayIsIdempotent`: same `request_id` twice → one row, same response.
  - `TestCheckDiscountAfterPaymentRefused`: partial cash Payment then PUT and DELETE → `CHECK_DISCOUNTS_LOCKED`, charge unchanged.
  - `TestLineDiscountAcrossSplitWithPaidCheck`: → `CHECK_DISCOUNTS_LOCKED`, neither Check changes.
  - `TestZeroNeedsConfirmation`: PERCENT 100 without flag → `DISCOUNT_ZERO_UNCONFIRMED`, nothing written; with flag → Check `SETTLED`.
  - `TestDiscountCannotCloseBillWithPendingDraft`: 100000 sent, 60000 drafted, FIXED 120000 → `DISCOUNT_WOULD_CLOSE_PENDING_BILL`, Check unchanged.
- [ ] **Step 2:** `go test -tags=integration ./internal/sales/ -run "CheckDiscount|LineDiscount|Zero" -v` → FAIL.
- [ ] **Step 3: Implement.** Lock in the existing order, Check(s) → Session → Shift (`lockChecks`), require an open Shift and ACTIVE Session, `checkledger.Open` every Check holding the item, apply, check the zero rule inside the transaction, then `SettleIfCovered` once per Check.
- [ ] **Step 4:** `go test ./... && go test -tags=integration ./internal/sales/` → PASS.
- [ ] **Step 5:** Commit `feat(sales): manual discounts on unpaid Checks`.

### Task 5: Split, merge and session merge

**Files:**
- Modify: `internal/checkledger/manual.go`, `internal/checkledger/ownership_test.go`, `sql/queries/checkledger.sql`, `internal/sales/{check_restructuring.go,session_merge.go}`
- Test: `internal/sales/discount_restructuring_integration_test.go`

**Interfaces:**
- Produces, in `checkledger`, both leaving repricing to the caller and both joining the ownership regexp:
  ```go
  func (c *Check) ShareBillDiscounts(ctx context.Context, to *Check, movedVND, totalVND int64) error // split
  func (c *Check) AbsorbBillDiscounts(ctx context.Context, from *Check) error                       // merge and fold
  ```
- Rules: a split to a NEW_CHECK copies a `PERCENT` row to both. Every other split moves `current amount * movedNet / totalNet` (net = value after every discount except manual bill ones) (integer division, remainder stays) from the source to the destination as `FIXED`, keeping reason and staff. A merge keeps every row of both sides; when only one side has rows, or there are two or more, each becomes `FIXED` at the VND it currently takes. "Current amount" is read before `Unprice`.

- [ ] **Step 1: Write failing tests**
  - `TestSplitCopiesPercentBillDiscount`: both new and source Checks at 20%.
  - `TestSplitSharesFixedBillDiscount`: items 40000 + 160000 less 50000, move the 160000 → discounts 10000 and 40000, total due 150000.
  - `TestSplitIntoDiscountedCheckKeepsTotal`: total due equal before and after.
  - `TestMergeKeepsAmounts`: 500000 plus 100000 at 50% → 550000; 100000 at 10% plus 200000 less 50000 → 240000. Each row keeps its staff and reason.
  - `TestSessionMergeFoldsBillDiscounts`: two source Checks, same rule; locked fold moves rows unchanged.
  - `TestLineDiscountFollowsSplitAllocation`: both halves keep the line discount.
- [ ] **Step 2:** `go test -tags=integration ./internal/sales/ -run "Split|Merge" -v` → new tests FAIL.
- [ ] **Step 3: Implement.** Call before `Reprice`. The locked fold already moves the applied rows; move the intent rows there too.
- [ ] **Step 4:** `go test -tags=integration ./internal/sales/ ./internal/checkledger/` → PASS.
- [ ] **Step 5:** Commit `feat(sales): carry manual discounts through split and merge`.

### Task 6: Reports

**Files:**
- Modify: `sql/queries/reports.sql`, `internal/reports/{promotions.go,shift_detail.go,dto.go}`
- Test: `internal/reports/{promotions_integration_test.go,shift_detail_integration_test.go}`

**Interfaces:**
- Produces: `ManualDiscountStaffRow{staff_identity_id, display_name, bill_count, discount_vnd}`, as `manual_discounts` on the promotions report and on shift detail. Promotion period totals and `ReportsGetShiftNoPromotionSummary` consider `source = 'PROMOTION'` only. `bill_count` is distinct completed Checks per staff who entered the discount, amounts net of cancelled units; `discount_count` is dropped.

- [ ] **Step 1: Write failing tests:** a completed sale with a 10% Promotion and a manual bill discount → the Promotion lists show only the Promotion amount, `manual_discounts` shows the manual amount under the cashier, and overview `discount_vnd` equals their sum with `net = gross − discount − comp`; a sale with only a manual discount stays in the shift's no-promotion summary.
- [ ] **Step 2:** `go test -tags=integration ./internal/reports/` → FAIL.
- [ ] **Step 3: Implement.** Filter `ReportsGetPromotionPeriodTotals` and `ReportsGetShiftNoPromotionSummary` by source, add `ReportsGetManualDiscountTotals` and `ReportsGetShiftManualDiscounts`, run `task server:sqlc`. Read every other query touching `check_discounts` or `effective_check_discounts` and confirm manual rows are counted wherever a total discount is meant.
- [ ] **Step 4:** `go test ./... && go test -tags=integration ./internal/reports/ ./internal/inventory/ ./internal/shift/` → PASS.
- [ ] **Step 5:** Commit `feat(reports): manual discounts by staff`.

### Task 7: Order note (server)

**Files:**
- Create: `internal/platform/database/migrations/000041_add_service_session_order_note.sql`, `internal/sales/order_note.go`
- Modify: `internal/sales/{projection.go,dto.go,completed_sale_reads.go,session_merge.go,routes.go,http.go,domain.go,errors.go}`, `sql/queries/{sales,preparation}.sql`, `internal/preparation` (queue DTO), `internal/audit` (event area map)
- Test: create `internal/sales/order_note_integration_test.go`

**Interfaces:**
- Produces: `PUT /sales/service-sessions/:id/note` `{request_id, note}`; `order_note *string` on the Service Session, Completed Sale detail and active queue unit; error `INVALID_ORDER_NOTE` (400); audit `ORDER_NOTE_SET` `{service_session_id, note, previous}`.

- [ ] **Step 1: Write failing tests:** trims and stores; `"  "` clears to null; 201 characters refused; allowed after full Payment; refused on a closed Session; session merge of `"A"` and `"B"` gives `"B · A"` (survivor first), cut to 200 runes; queue unit and Completed Sale carry it.
- [ ] **Step 2:** `go test -tags=integration ./internal/sales/ -run OrderNote -v` → FAIL.
- [ ] **Step 3: Implement** with a length CHECK on the column.
- [ ] **Step 4:** `go test ./... && go test -tags=integration ./internal/sales/ ./internal/preparation/ ./internal/audit/` → PASS.
- [ ] **Step 5:** Commit `feat(sales): order note`.

### Task 8: Web — manual discounts

**Files:**
- Create: `apps/web/src/features/pos/lib/manual-discount.ts` (+ `.test.ts`), `features/pos/components/manual-discount-dialog.tsx` (+ `.test.tsx`), `features/pos/api/use-manual-discount.ts`
- Modify: `features/pos/components/{draft-panel,draft-item-row,dine-in-panel,check-panel,pos-view}.tsx` and their tests, `lib/discounts.ts`, `lib/error-messages.ts`, `features/history/lib/audit-labels.ts`, `features/history/lib/audit-details.ts`, `features/reports/components/{promotions-report-view,shift-detail-sections}.tsx`

**Interfaces:**
- Consumes: the generated client after `task codegen` (Tasks 3, 4, 6).
- Produces: `validateManualDiscount(kind, rawValue, reason): { ok: true; value: number; reason: string } | { ok: false; error: string }`; `ManualDiscountDialog` with `{open, scope: "ITEM" | "BILL", current, onSubmit(input), onRemove(), onClose()}`.

- [ ] **Step 1:** `task codegen`.
- [ ] **Step 2: Write failing tests**
  - lib: empty reason, 101%, `0`, decimals rejected; `"20"` + `" bạn chủ quán "` → `{ok: true, value: 20, reason: "bạn chủ quán"}`.
  - dialog: submit disabled until value and reason are valid; `Bỏ giảm giá` shown only with `current`.
  - draft panel: shows Promotion and `Giảm giá tay` lines separately and a `Chiết khấu đơn` control; all totals come from the server estimate.
  - check/dine-in panel: controls hidden when the Check has a Payment; `DISCOUNT_ZERO_UNCONFIRMED` opens a confirm, and confirming resends with `confirm_zero: true` and a new `request_id`.
  - checkout: `DISCOUNT_ZERO_UNCONFIRMED` from Commit opens the same confirm and resends with `confirm_zero: true`.
  - the confirm text states the amount discounted and what is left to pay, and that the bill cannot be reopened.
- [ ] **Step 3:** `cd apps/web && bun test src/features/pos` → FAIL.
- [ ] **Step 4: Implement.** The bill control edits the draft when it has no open target Check, otherwise that Check. `summaryDeductions` labels manual rows by name, separate from `Giảm giá món`. Add Vietnamese messages for every new error code and labels for the new audit events; add the `Giảm tay` table to both report views.
- [ ] **Step 5:** `bun test && bun run build && bun run lint` → PASS.
- [ ] **Step 6:** Commit `feat(web): enter manual discounts at the POS`.

### Task 9: Web — order note, slips and guest

**Files:**
- Create: `apps/web/src/features/pos/components/order-note-field.tsx` (+ `.test.tsx`)
- Modify: `features/pos/components/pos-order-panel.tsx` (or the two panels it renders), `features/pos/api/use-pos.ts`, `features/pending-orders/components/pending-order-card.tsx`, `features/kds/{lib/board.ts,components/ticket-card.tsx}`, `lib/printing/builders/{kitchen-ticket,customer-bill}.ts`, `features/history/components/sale-detail-sheet.tsx`, their tests, `apps/guest/src/components/table-orders-view.tsx` if it needs it

**Interfaces:**
- Consumes: `order_note` and the save route from Task 7.

- [ ] **Step 1: Write failing tests:** field saves on confirm with a 200-character limit; note renders on pending-order card, KDS ticket, sale detail and kitchen ticket document; the customer bill document does not contain the note or any discount reason but lists `Giảm giá tay` and `Chiết khấu đơn`.
- [ ] **Step 2:** `bun test` → FAIL.
- [ ] **Step 3: Implement.** Check the guest app renders manual rows by name with no reason; change it only if a test shows otherwise.
- [ ] **Step 4:** `bun test && bun run build && bun run lint` in `apps/web`, and the guest tests → PASS.
- [ ] **Step 5:** Commit `feat(web): order note`.

### Task 10: Docs and full verification

**Files:**
- Modify: `spec/decisions.md` (next free ADR number), `CONTEXT.md`, `docs/superpowers/specs/2026-12-27-promotion-campaigns-design.md` (note on the superseded non-goal)

- [ ] **Step 1:** Write the ADR (stacking order, `manual_discounts`, `source` column, no approval gate). Add **Manual Discount** and **Order Note** to `CONTEXT.md` and drop "manual cashier discount" from Promotion's _Avoid_.
- [ ] **Step 2:** `task check` and `cd apps/server && task test-integration` → all PASS.
- [ ] **Step 3:** Run the app and walk the spec §5 flow: takeaway with line + bill discount and a note, dine-in discount after send, pay, check receipt, KDS and report.
- [ ] **Step 4:** Commit `docs: record manual discounts and order note`.
