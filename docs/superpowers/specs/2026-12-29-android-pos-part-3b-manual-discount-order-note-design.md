# Android POS, part 3B: Manual Discounts, Service Session Order Note, and Dine-in Draft Total Parity

Date: 2026-12-29
Status: proposed (awaiting owner review)
Predecessor: [`2026-12-28-android-pos-part-3a-kds-pending-orders-design.md`](2026-12-28-android-pos-part-3a-kds-pending-orders-design.md)
Web & backend references:
- [`spec/decisions.md`](../../../spec/decisions.md) — ADR-102 (Manual discounts & Service Session Order Note)
- [`2026-12-28-manual-discount-and-order-note-design.md`](2026-12-28-manual-discount-and-order-note-design.md)
- Commit `3603c053` (`feat: manual discounts and order note at the POS (#89)`)
- Commit `cb19a7a6` (`fix(web): show the draft total instead of 0đ before a dine-in round is sent`)
- [`apps/web/src/features/pos/lib/manual-discount.ts`](../../../apps/web/src/features/pos/lib/manual-discount.ts)
- [`apps/web/src/lib/discounts.ts`](../../../apps/web/src/lib/discounts.ts)

Items marked **[call]** were decided by the author during design rather than stated upfront.
Everything else was stated or confirmed by the owner during brainstorming.

## 1. Intent

PR #89 (`3603c053`, ADR-102) added cashier-entered manual line and bill discounts (with mandatory
reason, stacking on top of automatic promotions, and explicit confirmation before settling a Check
at 0₫) plus a single Service Session `order_note` editable until closure. Commit `cb19a7a6` then
fixed the dine-in footer so unsent drafts display `Dự kiến phải trả` instead of hiding the total
or reading `0 đ` before the first round is sent.

On Android today:
- `ApiModels.kt` and `PosApi` do not decode or mutate manual discounts (`manual_discount`,
  `discounts_locked`, `manual_discount_vnd`, `source`) or `order_note` editing (`PUT .../note`),
  nor do they pass `confirm_zero` on `POST .../draft/commit`.
- `Selection.matchesDraftItem` does not check `line.manualDiscount == null`, which would corrupt
  quantity calculation when adding `quantity > 1` of an item that already has a manually discounted
  draft line.
- `OrderPanel` and `DineInPanel` only render flat discount totals and do not expose line/bill
  manual discount controls, stranded draft discount removal, order note editing, or the `cb19a7a6`
  unsent dine-in draft total footer.

Part 3B brings the Android cashier client to full POS parity with PR #89 and `cb19a7a6`:
1. **Manual line and bill discounts** (`PERCENT` 1–100 or positive whole VND `FIXED`, mandatory
   1–200 char reason) across draft items, draft bills, committed items, and unlocked Checks, with
   zero-bill confirmation across manual discount, takeaway checkout, and dine-in send-to-bar flows.
2. **Service Session `order_note` editing** via a compact summary row on the order panel plus a
   dedicated `OrderNoteDialog` (optimized for Android tablet soft keyboards).
3. **Dine-in unsent draft total footer parity** (`Dự kiến phải trả` before any round is billed)
   and complete server-projected discount/adjustment line breakdowns on both Takeaway and Dine-in
   panels.

All Android development stays on `Mirai3103/android-app` until ready to merge.

## 2. Scope

### Goals of part 3B

- Extend `ApiModels.kt`, `PosApi`, `PosApiClient`, and `FakePosApi` for all 9 new endpoints (8
  manual discount `PUT`/`DELETE` endpoints + `PUT /sales/service-sessions/{id}/note`), optional
  `confirm_zero` on `POST .../draft/commit`, and new response fields (`ManualDiscount`,
  `discounts_locked`, `manual_discount_vnd`, `source`, `CompletedSale.order_note`).
- Map all 8 new backend error codes in `ErrorMessages.kt` and `res/values/strings.xml`.
- Fix `matchesDraftItem` in `Selection.kt` to exclude draft lines carrying a `manualDiscount`.
- Port pure discount & order-note rules (`ManualDiscounts.kt` and `Discounts.kt`) with 1:1 parity
  against web `manual-discount.ts` and `discounts.ts`.
- Add `SaleStore.setOrderNote(note)` with retryable `request_id` and non-clobbering error return.
- Add app-scoped `ManualDiscountController` (wired in `AppContainer`, reset on `SignedOut`)
  handling all 4 manual discount targets and `409 DISCOUNT_ZERO_UNCONFIRMED` confirmation with a
  fresh `request_id`.
- Wire `409 DISCOUNT_ZERO_UNCONFIRMED` (minting a fresh `commit` `request_id` on confirm) and
  `409 DRAFT_DISCOUNT_CONFLICT` recovery into `CheckoutController` and `DineInController`.
- Add `ManualDiscountDialog` (with `%` / `đ` toggle, quick `%` chips `10%` / `20%` / `50%` /
  `100%`, numeric input, mandatory reason input with `x/200` counter, and `Bỏ giảm giá`),
  `ZeroDiscountConfirmDialog`, `OrderNoteRow`, `OrderNoteDialog`, and `StrandedDraftDiscountRow`.
- Update `DraftOrderLineRow`, `AllocationLineRow`, `OrderPanel`, `DineInPanel` (including
  `cb19a7a6` `Dự kiến phải trả` parity), `SalesScreen`, `CompletedSaleDialog`, and `OpenPosApp`.
- Zero changes to `apps/server`; zero new third-party dependencies.

### Non-goals of part 3B

- **Manager PIN, discount caps, or separate discount capabilities** — explicitly excluded by
  ADR-102 (`sales.operate` only).
- **Printing manual discounts or order notes on thermal receipts/kitchen tickets** — deferred to
  Part 4 (Peripherals).
- **Split Check / Merge Check UI** — stays on web; Android continues to surface the existing
  multiple-open-checks warning banner.
- **Reports / Promotions / Audit History UI** — permanently on the web app (ADR-103).
- **Blind shift count (`blind_shift_count`) or Shift Detail view** — deferred to Part 3C.

### Anti-goals

- Computing discount VND amounts or net totals client-side from catalog prices (ADR-053: server
  `Estimate`, `Check`, and `CheckDiscount` projections are the sole financial authority).
- Reusing a rejected unconfirmed `request_id` when resending with `confirm_zero = true` (would
  collide with `409 REQUEST_CONFLICT` because the command fingerprint changes).
- Allowing `ManualDiscountDialog` submission with a blank or whitespace-only reason.
- Displaying `order_note` or discount `reason` on customer-facing artifacts (not applicable in
  Part 3B UI, enforced as an invariant for Part 4).
- Adding Android Instrumented UI tests (`src/androidTest`, Espresso, Robolectric, Compose UI
  tests). Automated verification stays strictly JVM unit tests (`:app:testDebugUnitTest`).

## 3. Data Models, API Contract & Error Mapping

### 3.1 Model extensions (`core/network/ApiModels.kt`)

Add one new serializable DTO:

```kotlin
@Serializable
data class ManualDiscount(
    val kind: String,
    val value: Long,
    val reason: String,
)
```

Extend existing models with backward-compatible defaults:

| Model | Added field(s) | Wire JSON key |
| --- | --- | --- |
| `Draft` | `val manualDiscount: ManualDiscount? = null` | `manual_discount` |
| `DraftItem` | `val manualDiscount: ManualDiscount? = null` | `manual_discount` |
| `Discount` | `val source: String? = null` | `source` |
| `EstimateItem` | `val manualDiscountVnd: Long = 0` | `manual_discount_vnd` |
| `Check` | `val discountsLocked: Boolean = false` | `discounts_locked` |
| `Check` | `val manualDiscount: ManualDiscount? = null` | `manual_discount` |
| `CheckDiscount` | `val source: String = ""` | `source` |
| `Allocation` | `val manualDiscount: ManualDiscount? = null` | `manual_discount` |
| `CompletedSale` | `val orderNote: String? = null` | `order_note` |

`ServiceSession.orderNote` is already decoded in `ApiModels.kt` (added in Part 3A).

### 3.2 API surface (`core/network/PosApi.kt` & `PosApiClient.kt`)

Extend `commit`:
- `suspend fun commit(sessionId: String, requestId: String, confirmZero: Boolean = false): ServiceSession`
  - `POST /api/v1/sales/service-sessions/{id}/draft/commit`
  - Body: `{ "request_id": "..." }` when `confirmZero == false`; `{ "request_id": "...", "confirm_zero": true }` when `confirmZero == true`. **[call]** Keep `confirmZero: Boolean = false` default so existing callers and tests remain source-compatible.

Add 9 new methods (all return `ServiceSession`):

| Method | HTTP & Route | Body / Query |
| --- | --- | --- |
| `setOrderNote(sessionId, note, requestId)` | `PUT /api/v1/sales/service-sessions/{id}/note` | Body `{ request_id, note }` |
| `setDraftItemDiscount(sessionId, itemId, kind, value, reason, requestId)` | `PUT /api/v1/sales/service-sessions/{id}/draft/items/{item_id}/discount` | Body `{ request_id, kind, value, reason }` |
| `removeDraftItemDiscount(sessionId, itemId, requestId)` | `DELETE /api/v1/sales/service-sessions/{id}/draft/items/{item_id}/discount` | Query `?request_id=...` |
| `setDraftBillDiscount(sessionId, kind, value, reason, requestId)` | `PUT /api/v1/sales/service-sessions/{id}/draft/discount` | Body `{ request_id, kind, value, reason }` |
| `removeDraftBillDiscount(sessionId, requestId)` | `DELETE /api/v1/sales/service-sessions/{id}/draft/discount` | Query `?request_id=...` |
| `setCommittedItemDiscount(sessionId, committedItemId, kind, value, reason, confirmZero, requestId)` | `PUT /api/v1/sales/service-sessions/{id}/committed-items/{committed_item_id}/discount` | Body `{ request_id, kind, value, reason, confirm_zero? }` |
| `removeCommittedItemDiscount(sessionId, committedItemId, requestId)` | `DELETE /api/v1/sales/service-sessions/{id}/committed-items/{committed_item_id}/discount` | Query `?request_id=...` |
| `setCheckDiscount(checkId, kind, value, reason, confirmZero, requestId)` | `PUT /api/v1/sales/checks/{check_id}/discount` | Body `{ request_id, kind, value, reason, confirm_zero? }` |
| `removeCheckDiscount(checkId, requestId)` | `DELETE /api/v1/sales/checks/{check_id}/discount` | Query `?request_id=...` |

All four `DELETE` endpoints pass `request_id` as a query parameter (matching `PosApiClient.removeItem` and the server's `query:"request_id"` binding in `dto.go`). None of the new error codes are `401`/`403`, so `PosApiClient.apiError()` requires no auth-failure exemptions.

### 3.3 Error mapping (`core/error/ErrorMessages.kt` & `strings.xml`)

Add Vietnamese string resources matching `apps/web/src/lib/error-messages.ts`:

| Server error code | String resource | Vietnamese copy |
| --- | --- | --- |
| `INVALID_ORDER_NOTE` | `error_invalid_order_note` | `Ghi chú đơn hàng không hợp lệ (tối đa 200 ký tự).` |
| `DISCOUNT_ZERO_UNCONFIRMED` | `error_discount_zero_unconfirmed` | `Giảm giá đưa hóa đơn về 0đ. Vui lòng xác nhận để tất toán.` |
| `DRAFT_DISCOUNT_CONFLICT` | `error_draft_discount_conflict` | `Đơn nháp đang có giảm giá xung đột với hóa đơn hiện tại. Hãy bấm "Bỏ" ở dòng chiết khấu đơn của món chưa gửi rồi chốt lại.` |
| `CHECK_DISCOUNTS_LOCKED` | `error_check_discounts_locked` | `Hóa đơn đã thanh toán hoặc đã khóa, không thể thay đổi giảm giá.` |
| `INVALID_MANUAL_DISCOUNT` | `error_invalid_manual_discount` | `Giá trị giảm giá không hợp lệ. Phần trăm từ 1–100 hoặc số tiền nguyên dương.` |
| `DISCOUNT_REASON_REQUIRED` | `error_discount_reason_required` | `Vui lòng nhập lý do giảm giá (1–200 ký tự).` |
| `DRAFT_DISCOUNT_TARGETS_CHECK` | `error_draft_discount_targets_check` | `Đơn nháp đang gắn với hóa đơn mở. Vui lòng giảm giá trực tiếp trên hóa đơn đó.` |
| `DISCOUNT_WOULD_CLOSE_PENDING_BILL` | `error_discount_would_close_pending_bill` | `Không thể giảm hóa đơn về 0đ khi vẫn còn đơn nháp gắn với hóa đơn này.` |

### 3.4 Composition-merge fix (`feature/sales/rules/Selection.kt`)

Under ADR-102, `order_draft_items` includes `discount_key` in its composition unique index, so a
newly added item (undiscounted) never merges with an existing draft line carrying a manual
discount. Update `matchesDraftItem(line, menuItemId, config)` to return `false` whenever
`line.manualDiscount != null`. This ensures `SaleStore.addItemToSession` with `quantity > 1`
always computes `prevQty` and locates the newly added undiscounted line accurately.

## 4. Pure Rules (`feature/sales/rules/`)

### 4.1 `ManualDiscounts.kt`

Pure Kotlin rules matching `apps/web/src/features/pos/lib/manual-discount.ts`:

- `enum class ManualDiscountKind(val wireValue: String) { PERCENT("PERCENT"), FIXED("FIXED") }`
- `enum class ManualDiscountScope { ITEM, BILL }`
- `const val MAX_MANUAL_DISCOUNT_REASON_LENGTH = 200`
- `const val MAX_ORDER_NOTE_LENGTH = 200`
- `val QUICK_PERCENT_PRESETS = listOf(10L, 20L, 50L, 100L)`
- `validateManualDiscount(kind, rawValue, reason): ManualDiscountValidation`
  - Returns `Valid(value: Long, reason: String)` or `Invalid(@StringRes errorRes: Int)`.
  - Trims `reason`: rejects empty (`manual_discount_error_reason_required`) or
    `codePointCount(0, trimmed.length) > 200` (`manual_discount_error_reason_too_long`).
  - Trims `rawValue`: rejects empty (`manual_discount_error_value_required`), non-ASCII-digit
    string (`!trimmed.all { it in '0'..'9' }`), `Long` overflow (`toLongOrNull() == null`),
    `<= 0L`, or `kind == PERCENT && value > 100L`.
- `validateOrderNote(raw: String): OrderNoteValidation`
  - Trims `raw`: accepts empty (`""`, clears note); rejects `codePointCount > 200`
    (`order_note_error_too_long`).
- `formatManualDiscountSummary(discount: ManualDiscount?): String`
  - `"${discount.value}%"` for `PERCENT`, `formatVnd(discount.value)` for `FIXED`, `""` when null
    or non-positive.
- `isCheckDiscountsLocked(check: Check?): Boolean`
  - `true` when `check == null || check.state != "OPEN" || check.discountsLocked || check.effectiveReceivedVnd > 0L || check.payments.isNotEmpty()`.
- `latestOpenCheck(session: ServiceSession?): Check?`
  - Among `listLiveChecks(session).filter { it.state == "OPEN" }`, selects the latest by
    `createdAt` descending (matching server `LockCurrentOpenCheck`): parses ISO timestamps via
    `parseInstant`, preferring the later instant (on ties or missing timestamps, keeps the later
    candidate in list order, mirroring web `latestOpenCheck`).
- `resolveBillDiscountTarget(session: ServiceSession?): BillDiscountTarget`
  - Sealed interface: `CheckTarget(checkId, current)`, `DraftTarget(sessionId, current)`,
    `Locked`, `None`.
  - If `session == null` → `None`.
  - `hasEditableDraft = session.draft?.state == "EDITABLE"`.
  - `targetsExistingCheck = !hasEditableDraft || (session.draft?.checkTarget ?: "CURRENT_UNPAID") == "CURRENT_UNPAID"`.
  - When `targetsExistingCheck`, inspects `latestOpenCheck(session)`: if present, returns `Locked`
    if `isCheckDiscountsLocked(target)` else `CheckTarget(target.id, target.manualDiscount)`.
  - Otherwise, if `hasEditableDraft`, returns `DraftTarget(session.id, session.draft?.manualDiscount)`.
  - Otherwise `None`.
- `strandedDraftDiscount(session: ServiceSession?): ManualDiscount?`
  - Non-null when `session?.draft?.state == "EDITABLE"`, `resolveBillDiscountTarget(session)` is
    `CheckTarget` or `Locked`, and `session.draft.manualDiscount != null`.
- `zeroConfirmCheckForItem(session: ServiceSession?, committedItemId: String): Check?`
  - Finds live checks holding `committedItemId`; prefers one where every allocation is either
    `withdrawn` or `committedItemId`, else the first holding check.
- `zeroConfirmDiscountAmountVnd(session: ServiceSession?, targetCheck: Check? = null): Long`
  - If `targetCheck != null`: `maxOf(0L, targetCheck.chargeVnd + targetCheck.discountVnd)`.
  - Else if `session?.draft?.estimate != null`:
    `maxOf(0L, estimate.draftSubtotalVnd - estimate.addedChargeVnd)`.
  - Else `0L`.

### 4.2 `Discounts.kt`

Pure Kotlin projection helpers matching `apps/web/src/lib/discounts.ts`:

- `data class DiscountDisplayLine(val label: String? = null, @StringRes val labelRes: Int? = null, val amountVnd: Long, val isAdjustment: Boolean = false)`
- `itemDiscounts(check: Check?, allocationId: String): List<DiscountDisplayLine>` — collects
  `scope == "ITEM"` discounts on `check` whose `allocations` sum to `> 0L` for `allocationId`,
  using `promotionName` (fallback `R.string.sales_discount_default`).
- `itemDiscountVnd(check: Check?, allocationId: String): Long` — sum of `itemDiscounts`.
- `summaryDeductions(checks: List<Check>): List<DiscountDisplayLine>` — produces the ordered rows
  between `Tạm tính` and `Phải trả`:
  1. Sum of automatic `ITEM` discounts (`scope == "ITEM" && source != "MANUAL"`) as
     `R.string.sales_discount_item_auto` (*"Giảm giá món"*).
  2. Manual `ITEM` discounts (`scope == "ITEM" && source == "MANUAL"`) grouped by
     `promotionName.ifBlank { null }` (fallback `R.string.sales_discount_manual_item_default`,
     *"Giảm giá"*).
  3. Each `BILL` discount (`scope == "BILL"`) preserving order with `promotionName` (fallback
     `R.string.sales_discount_default`).
  4. Charge Adjustments summed by `kind` (`CANCELLATION` → `R.string.sales_adjustment_cancellation`,
     `COMP` → `R.string.sales_adjustment_comp`, `WITHDRAWAL` → `R.string.sales_adjustment_withdrawal`)
     with `isAdjustment = true`.
  - Filters out any row with `amountVnd <= 0L`.
- `checkHasDiscounts(check: Check?): Boolean` — `check?.discounts.orEmpty().any { it.amountVnd > 0L }`.
- `isEstimateFreshForLine(line: DraftItem, estimateItem: EstimateItem?): Boolean` — verifies
  `estimateItem != null` and `(estimateItem.netVnd + estimateItem.discountVnd + estimateItem.manualDiscountVnd) == fallbackLineTotal`,
  where `fallbackLineTotal = ((line.priceVnd ?: 0L) + line.selectedOptions.sumOf { it.surchargeVnd }) * maxOf(1, line.quantity)`.

## 5. App-Scoped State & Controllers

### 5.1 `SaleStore.setOrderNote` (`feature/sales/SaleStore.kt`)

Add `suspend fun setOrderNote(note: String): Result<ServiceSession>`:
- Requires an active session id (`currentActiveSessionId()`); otherwise returns a failure result.
- Trims `note`.
- Retains a retryable `request_id` keyed by `(sessionId, trimmedNote)` (cleared on success,
  session switch, `dropActivePointer`, or `clearInMemoryState`).
- Runs inside `runCommandWithEpoch`:
  - Calls `client.setOrderNote(sessionId, trimmed, reqId)`.
  - On success: clears retryable id, calls `applyActiveIfMatches(sessionId, updated, epochAtStart)`,
    and returns `Result.success(updated)`.
  - On failure: returns `Result.failure(error)` **without** overwriting `SaleState.notice` so
    `OrderNoteDialog` stays open with the user's draft text and displays the error inline.
  - When another command is already running (`runCommandWithEpoch` returns `null`), returns a
    busy failure.

### 5.2 `ManualDiscountController` (`feature/discount/ManualDiscountController.kt`)

App-scoped controller constructed in `AppContainer`, running on `container.scope`, reset on
`AuthState.SignedOut`:

```kotlin
sealed interface ManualDiscountTarget {
    val sessionId: String
    val scope: ManualDiscountScope

    data class DraftItem(override val sessionId: String, val itemId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.ITEM
    }
    data class DraftBill(override val sessionId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.BILL
    }
    data class CommittedItem(override val sessionId: String, val committedItemId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.ITEM
    }
    data class CheckBill(override val sessionId: String, val checkId: String) : ManualDiscountTarget {
        override val scope = ManualDiscountScope.BILL
    }
}

data class PendingZeroDiscountConfirm(
    val target: ManualDiscountTarget,
    val kind: ManualDiscountKind,
    val value: Long,
    val reason: String,
    val discountAmountVnd: Long,
)

data class ManualDiscountUiState(
    val mutating: Boolean = false,
    val pendingZeroConfirm: PendingZeroDiscountConfirm? = null,
    @StringRes val zeroConfirmErrorRes: Int? = null,
)

sealed interface ManualDiscountOutcome {
    data object Applied : ManualDiscountOutcome
    data class NeedsZeroConfirm(val discountAmountVnd: Long) : ManualDiscountOutcome
    data class Failed(@StringRes val errorRes: Int) : ManualDiscountOutcome
}
```

Behavior & invariants:
- Single-flight guard (`inFlight: AtomicBoolean`) and synchronized `stateLock` for `lastSessionId`
  and retryable `request_id` holders (`applyIds`, `removeIds`).
- All HTTP calls execute via `store.command { ... }` on `scope` (survives caller cancellation /
  rotation), and successful responses apply via `store.applySession(updated)`.
- `applyDiscount(target, kind, value, reason)`:
  - Fingerprint includes `confirmZero = false`: `"$target|${kind.wireValue}|$value|$reason|false"`.
  - If `PosApiException(code == "DISCOUNT_ZERO_UNCONFIRMED")` occurs on `CheckBill` or
    `CommittedItem`:
    - Computes `targetCheck` (`findCheckById` for `CheckBill`, `zeroConfirmCheckForItem` for
      `CommittedItem`) and `discountAmountVnd = zeroConfirmDiscountAmountVnd(session, targetCheck)`.
    - Clears `applyIds` (so the unconfirmed id is never reused) and stores
      `PendingZeroDiscountConfirm` in `_state`.
    - Returns `ManualDiscountOutcome.NeedsZeroConfirm(discountAmountVnd)` so `SalesScreen` closes
      `ManualDiscountDialog` and shows `ZeroDiscountConfirmDialog`.
  - On any other error: returns `ManualDiscountOutcome.Failed(messageRes(error))` so
    `ManualDiscountDialog` remains open with an inline error banner.
- `confirmZeroDiscount()`:
  - Reads and holds `pendingZeroConfirm`; executes the `PUT` with `confirmZero = true` and a
    **fresh** `request_id` (fingerprint ends with `"|true"` so network retries of the confirmed
    intent stay idempotent while never colliding with the prior unconfirmed request).
  - On success: clears `pendingZeroConfirm`, `zeroConfirmErrorRes`, and `applyIds`, applies
    updated `ServiceSession`, dismisses any stale notice.
  - On transport/unknown-outcome failure (`IOException` or `PosApiException.isOutcomeUnknown`):
    keeps `pendingZeroConfirm` and `applyIds` intact and sets `zeroConfirmErrorRes = messageRes(error)`
    so tapping `Xác nhận` again retries with the same confirmed `request_id`.
  - On definitive server error (e.g. `409 CHECK_DISCOUNTS_LOCKED`, `409 DISCOUNT_WOULD_CLOSE_PENDING_BILL`):
    clears `pendingZeroConfirm`, `zeroConfirmErrorRes`, and `applyIds`, and surfaces
    `store.showNotice(messageRes(error))`.
- `dismissZeroConfirm()`: clears `pendingZeroConfirm`, `zeroConfirmErrorRes`, and `applyIds`.
- `removeDiscount(target): Result<ServiceSession>`:
  - Runs the matching `DELETE` endpoint with retryable `request_id` keyed by target, applies
    updated `ServiceSession` via `store.applySession`, and returns `Result`. When called directly
    from an inline `"Bỏ"` button (not inside the dialog), `SalesScreen` shows any failure via
    `store.showNotice(messageRes(error))`; when called from inside `ManualDiscountDialog`, the
    dialog shows any failure inline.
- Collects `store.state` (with `CoroutineStart.UNDISPATCHED`): whenever `sale.session?.id` changes
  from `lastSessionId`, clears `pendingZeroConfirm` and retryable IDs. `reset()` performs the same
  cleanup on `AuthState.SignedOut`.

### 5.3 `CheckoutController` & `CheckoutIds` updates

- Add `fun resetCommitId() { commit = null }` to `CheckoutIds`.
- Add `val pendingZeroConfirmVnd: Long? = null` to `CheckoutState.Collecting`.
- Add `"DRAFT_DISCOUNT_CONFLICT"` to `CheckoutController.COMMIT_FAILURE_CODES` **[call]** so a
  stranded draft discount conflict closes `PaymentDialog` and surfaces the guidance notice on the
  order panel right next to `StrandedDraftDiscountRow`.
- Track private `pendingZeroMode: PendingZeroCheckoutMode?` (`Cash(tenderedVnd: Long)` |
  `PrepareQr`) cleared in `clearTransientState()` and whenever `onSaleStateChanged` observes a
  session switch or total drift.
- In `executeConfirmCash` and `executePrepareQr`, accept `confirmZero: Boolean = false` and pass it
  to `api.commit(session.id, commitReqId, confirmZero)`.
- When `api.commit` fails with `PosApiException(code == "DISCOUNT_ZERO_UNCONFIRMED")` and
  `!confirmZero`:
  - Compute `discountAmountVnd = zeroConfirmDiscountAmountVnd(session)`.
  - Save `pendingZeroMode` (`Cash(initial.tenderedVnd)` or `PrepareQr`).
  - Set `_state.value = initial.copy(working = false, pendingZeroConfirmVnd = discountAmountVnd, message = null)`
    (do not close `PaymentDialog` or show an error).
- Add `suspend fun confirmZeroCommit()`:
  - Guard against `inFlight` and missing `pendingZeroMode`.
  - Call `ids.resetCommitId()` so the confirmed commit mints a **fresh** `request_id`.
  - Clear `pendingZeroConfirmVnd` and `pendingZeroMode`, then execute `executeConfirmCash` or
    `executePrepareQr` with `confirmZero = true`.
  - When the server settles the Check at 0₫, existing `completeZeroBillTakeaway(committed.id, method)`
    transitions directly to `CheckoutState.Paid(appliedVnd = 0L, changeVnd = 0L, submit = SENDING)`
    and submits to the bar.
- Add `fun dismissZeroCommit()`: clears `pendingZeroMode` and sets `pendingZeroConfirmVnd = null`
  on `CheckoutState.Collecting`.
- Prevent `selectMethod`, `setTender`, `close`, and `nextCustomer` while `pendingZeroConfirmVnd != null`
  (the modal confirmation dialog owns interaction until confirmed or cancelled).

### 5.4 `DineInController` updates

- Add `val pendingZeroConfirmVnd: Long? = null` to `DineInUiState`.
- Add internal `confirmZero: Boolean = false` path on `sendToBar()`:
  - When `confirmZero == true`, clear `ids.commit` under `stateLock` before `obtainCommitId(sessionId)`
    so confirming zero always mints a **fresh** commit `request_id`.
  - Pass `confirmZero` to `api.commit(sessionId, reqId, confirmZero)`.
- When `api.commit` fails with `PosApiException(code == "DISCOUNT_ZERO_UNCONFIRMED")` and
  `!confirmZero`:
  - Clear `ids.commit` under `stateLock` (it belongs to the rejected unconfirmed attempt).
  - If still on `sessionId`, set `_state.update { it.copy(pendingZeroConfirmVnd = zeroConfirmDiscountAmountVnd(session)) }`
    and return without setting `sendError` or `store.showNotice`.
- Add `suspend fun confirmZeroSend(): Boolean`:
  - Clears `pendingZeroConfirmVnd` and runs `sendToBar(confirmZero = true)` (commits at 0₫ with
    fresh `request_id`, then proceeds directly to `api.submit`).
- Add `fun dismissZeroSend()`: clears `pendingZeroConfirmVnd`.
- Clear `pendingZeroConfirmVnd` in `onSaleStateChanged` (on session switch) and `reset()`.
- Because `"DRAFT_DISCOUNT_CONFLICT"` is in `CheckoutController.COMMIT_FAILURE_CODES`,
  `DineInController.classifySendFailure` automatically classifies it as `SendFailureKind.DRAFT`,
  clears `ids.commit`, and surfaces the guidance via `store.showNotice`.

### 5.5 `AppContainer` & `OpenPosApp` wiring

- Instantiate `manualDiscountController = ManualDiscountController(store = saleStore, newId = ::newRequestId, scope = scope)`
  in `AppContainer` and call `manualDiscountController.reset()` on `AuthState.SignedOut`.
- Collect `manualDiscountState` in `OpenPosApp`, wire discount & order-note callbacks into
  `SalesActions`, and wire `onCheckoutConfirmZero` / `onCheckoutDismissZero` for `PaymentDialog`'s
  zero-confirm overlay.

## 6. UI & Interaction Design

All UI follows `apps/android/AGENTS.md`: Material 3 Expressive tokens only (`MaterialTheme.colorScheme`,
`PosTheme.status`, `PosTheme.state`, `PosSpacing`, `mono*`), touch targets ≥ 48dp, Vietnamese copy
with full diacritics in `res/values/strings.xml`, no hardcoded colors or text sizes.

### 6.1 `ManualDiscountDialog` (`feature/discount/ui/ManualDiscountDialog.kt`)

Shared modal (`PosModalDialog`, `maxWidth = 440.dp`, non-dismissible while `busy`) for both
`ManualDiscountScope.ITEM` and `ManualDiscountScope.BILL`:
- **Title:** *"Giảm tay"* (`ITEM`) or *"Chiết khấu đơn"* (`BILL`).
- **Kind switch:** 2-column row of `PosChoiceTile` (`%` and `đ`, `minHeight = PosSpacing.touchTarget`,
  `Role.RadioButton`). Switching kind resets `touched` so stale validation doesn't flash.
- **Quick percent chips (visible when `kind == PERCENT`):** 4 equal-width `PosChoiceTile` or
  `FilterChip` buttons for **`10%`**, **`20%`**, **`50%`**, **`100%`** (`heightIn(min = 48.dp)`).
  Tapping a chip fills `rawValue` with `"10"` / `"20"` / `"50"` / `"100"` and marks value touched.
- **Value input:** `PosTextField` with `KeyboardType.Number`, mono typography, label
  *"Phần trăm giảm (1–100%)"* or *"Số tiền giảm (VNĐ)"*, placeholder *"Ví dụ: 20"* or
  *"Ví dụ: 15000"*.
- **Reason input:** `PosTextField` (2–3 lines, `singleLine = false`), label *"Lý do giảm giá (bắt buộc)"*,
  placeholder *"Ví dụ: Bạn chủ quán, khách quen..."*, right-aligned mono code-point counter
  `"$reasonCodePoints/200"` (turns `error` color when `> 200`).
- **Feedback:** Inline validation error (when `touched && !validation.ok`) and API error banner
  (`PosNoticeBanner(tone = Error)` when `errorRes != null`).
- **Actions:**
  - 2-column footer: `OutlinedButton` *"Đóng"* + `PosPrimaryButton` *"Áp dụng"* (enabled when
    `validation is Valid && !busy`, `loading = busy`).
  - When editing an existing discount (`current != null`): full-width destructive `OutlinedButton`
    *"Bỏ giảm giá"* (`minHeight = 48.dp`, `error` content/border) below the primary row.

### 6.2 `ZeroDiscountConfirmDialog` (`feature/discount/ui/ZeroDiscountConfirmDialog.kt`)

Reusable modal (`PosModalDialog`, `maxWidth = 440.dp`, non-dismissible while `busy`):
- Warning header with `ic_warning` in `PosTheme.status.warningContainer` and title
  *"Xác nhận giảm giá về 0đ"*.
- Body showing server-derived `discountAmountVnd` and `0 đ` in `monoTitleSmall`:
  *"Hóa đơn sẽ được giảm %1$s. Số tiền còn phải thanh toán: 0 đ."*
- Irreversible notice in `MaterialTheme.colorScheme.error`:
  *"Sau khi tất toán ở mức 0đ, hóa đơn không thể mở lại."*
- Optional inline `PosNoticeBanner(tone = Error)` when `errorRes != null` (for transient network
  retry feedback on `ManualDiscountController.confirmZeroDiscount`).
- 2-column footer (`minHeight = 48.dp`): `OutlinedButton` *"Hủy"* and `Button` *"Xác nhận"*
  (using `error` / warning-emphasis container with loading indicator while `busy`).

### 6.3 `OrderNoteRow` & `OrderNoteDialog` (`feature/sales/ui/OrderNoteRow.kt`, `OrderNoteDialog.kt`)

- **`OrderNoteRow`:**
  - Compact rounded card (`MaterialTheme.shapes.small`) shown whenever `session != null` on both
    Takeaway `OrderPanel` (all active phases, including post-payment) and `DineInPanel` (top of
    the scrollable body).
  - Visual states:
    - Saved note present: `PosTheme.status.warningContainer` background tint, bold label
      *"Ghi chú đơn"*, body showing the note (up to 3 lines with ellipsis on the strip; full text
      in dialog), trailing ≥ 48dp `TextButton` *"Sửa"*.
    - Empty: `surfaceContainerLow` with subtle `outlineVariant` border, label *"Ghi chú đơn"*,
      trailing ≥ 48dp `TextButton` *"+ Thêm"*.
  - Disabled when `!state.connected || busy || state.shiftOpen != true` (matching backend
    `SetOrderNoteHandler` open-shift requirement).
- **`OrderNoteDialog`:**
  - `PosModalDialog` (`maxWidth = 440.dp`, non-dismissible while `busy`), title *"Ghi chú đơn"*.
  - Multi-line `PosTextField` with placeholder *"Nhập ghi chú cho toàn đơn (để trống để xóa)..."*
    and live Unicode code-point counter `"$codePoints/200"`.
  - Inline validation error if `> 200` code points; `PosNoticeBanner(Error)` if server returns an
    error (dialog stays open so the cashier can edit or retry).
  - Footer: `OutlinedButton` *"Hủy"* + `PosPrimaryButton` *"Lưu"* (disabled if over 200 code points
    or busy; if trimmed note equals current note, closes without network call). When a saved note
    exists, optional secondary *"Xóa ghi chú"* action submits `""` to clear it in one tap.

### 6.4 Order Panel & Dine-in Panel Updates

- **`DraftOrderLineRow` (`feature/sales/ui/OrderPanel.kt`):**
  - Uses `isEstimateFreshForLine(line, estimateItem)` before reading `promoDiscountVnd = estimateItem.discountVnd`
    and `manualDiscountVnd = estimateItem.manualDiscountVnd`.
  - Price display: when `promoDiscountVnd + manualDiscountVnd > 0L`, renders the menu total struck
    through above or beside the net price (`monoTitleSmall`), matching web `LinePrice`.
  - Discount rows beneath notes/warnings:
    - If `promoDiscountVnd > 0L`: `Giảm giá món` / `-${formatVnd(promoDiscountVnd)}` in
      `PosTheme.status.onSuccessContainer`.
    - If `line.manualDiscount != null`: `Giảm tay ${formatManualDiscountSummary(line.manualDiscount)}`
      with `-${formatVnd(manualDiscountVnd)}` (when `> 0L`) plus ≥ 48dp touch-target `Sửa` and
      `Bỏ` text actions.
    - Else if `canEditDiscount && warning?.mustRemove != true`: `Giảm tay` + ≥ 48dp `+ Giảm giá`
      text action.
- **`AllocationLineRow` (`feature/sales/ui/OrderPanel.kt`):**
  - Accepts optional `check: Check?`, `canEditDiscount: Boolean`, `onEditDiscount`, and
    `onRemoveDiscount`.
  - When `check != null` and `allocation.id != null`: computes `itemDiscounts(check, allocation.id)`
    and `totalItemDiscount = itemDiscountVnd(check, allocation.id)`. Renders struck-through
    `allocation.amountVnd` + net amount (`allocation.amountVnd - totalItemDiscount`) when
    `totalItemDiscount > 0L`, plus each item discount breakdown row.
  - When `canEditDiscount && allocation.committedItemId != null`: shows the same `Giảm tay`
    controls (`+ Giảm giá` or `Giảm tay <summary> [Sửa] [Bỏ]`).
- **`StrandedDraftDiscountRow` (`feature/sales/ui/OrderPanel.kt`):**
  - Shown in the footer whenever `strandedDraftDiscount(session) != null`: displays
    *"Chiết khấu đơn (món chưa gửi) %1$s"* with a ≥ 48dp destructive *"Bỏ"* button calling
    `removeDiscount(ManualDiscountTarget.DraftBill(session.id))`.
- **Takeaway `OrderPanel` (`feature/sales/ui/OrderPanel.kt`):**
  - Shows `OrderNoteRow` whenever `session != null` (above the scrollable list or as first list
    item so it stays accessible in every active phase without cramping the footer). **[call]** Place
    `OrderNoteRow` as the first item inside the scrollable `LazyColumn` (consistent with
    `DineInPanel` and web `CheckPanel`) so the fixed footer never squeezes item rows on 800dp
    tablets.
  - `DRAFTING` footer:
    - Shows `Tạm tính` (`estimate.draftSubtotalVnd` or `draftSubtotal(draftItems)`).
    - Shows `StrandedDraftDiscountRow` if present.
    - Shows `Chiết khấu đơn` control row (`+ Giảm giá` / `Sửa` / `Bỏ`) whenever
      `billTarget !is Locked` and (`draftItems.isNotEmpty() || billManualDiscount != null`).
    - Shows server `estimate.discounts` rows (only `amountVnd > 0L`).
    - When `showEstimate` (`estimate != null && (draftDiscounts.isNotEmpty() || checkChargeVnd != addedChargeVnd)`):
      shows `Dự kiến phải trả` = `addedChargeVnd`, plus `Bill sau khi thêm món` = `checkChargeVnd`
      when `checkChargeVnd != addedChargeVnd`. Otherwise shows `Tổng cộng` = `totalVnd`.
  - Post-commit (`AWAITING_PAYMENT` / `AWAITING_SUBMIT` / `IN_PREPARATION` / `READY_TO_CLOSE`)
    footer:
    - Computes `canEditCheckDiscounts = !hasMultipleOpenChecks(session) && !isCheckDiscountsLocked(activeCheck) && state.canSell && !busy`.
    - Shows `Chiết khấu đơn` control row when `canEditCheckDiscounts` and `activeCheck != null`.
    - Shows `Tạm tính` + `summaryDeductions(liveChecks)` when `deductions.isNotEmpty()`.
    - Shows `Phải trả` / `Còn phải thu` (pre-settlement) or `Phải trả` / `Đã thu` / `Tiền thối`
      (post-settlement), keeping exact parity with web `CheckPanel`.
- **`DineInPanel` (`feature/dinein/ui/DineInPanel.kt`) — including `cb19a7a6` parity:**
  - Adds `OrderNoteRow` as the first item in the scrollable `LazyColumn`.
  - Wires item manual discount callbacks into `DraftOrderLineRow` (draft section) and into
    `AllocationLineRow` (submitted section, passing each allocation's owning `check` and
    `canEditDiscount = !isCheckDiscountsLocked(check) && !status.hasMultipleOpenChecks && canMutateDraft`).
  - Footer financial summary:
    - Renders `StrandedDraftDiscountRow` when `strandedDraftDiscount(session) != null`.
    - Renders `Chiết khấu đơn` control when `billTarget` is `CheckTarget`, or `DraftTarget` with
      `draftItems.isNotEmpty() || billTarget.current != null` (disabled if `!canMutateDraft`).
    - Computes:
      - `baseChargeVnd = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }`
      - `totalChargeVnd = liveChecks.sumOf { it.chargeVnd }`
      - `totalAppliedVnd = liveChecks.sumOf { it.totalAppliedVnd }`
      - `owedVnd = liveChecks.sumOf { it.balanceVnd }`
      - `deductions = summaryDeductions(liveChecks)`
      - `hasAnyCheckDiscounts = liveChecks.any(::checkHasDiscounts) || deductions.isNotEmpty()`
      - `nothingBilledYet = draftItems.isNotEmpty() && baseChargeVnd == 0L && totalAppliedVnd == 0L`
      - `addedChargeVnd = draftEstimate?.addedChargeVnd ?: draftSubtotal(draftItems)`
    - Renders:
      - If `hasAnyCheckDiscounts`: `Tạm tính` (`baseChargeVnd`), `deductions`, `Phải trả`
        (`if (totalAppliedVnd > 0L) totalChargeVnd else owedVnd`), and `Còn phải thu` (`owedVnd`)
        when `totalAppliedVnd > 0L`.
      - Else if `nothingBilledYet` (**`cb19a7a6` parity**): `Dự kiến phải trả` = `addedChargeVnd`
        in `PosTheme.status.onSuccessContainer` (`monoHeadlineSmall`).
      - Else if `liveChecks.isNotEmpty()`: `Còn phải thu` = `owedVnd`.
- **`CompletedSaleDialog` (`feature/pending/CompletedSaleDialog.kt`):**
  - If `!sale.orderNote.isNullOrBlank()`, shows a subtle `surfaceContainerLowest` note strip
    *"Ghi chú đơn: %1$s"* below the total card.
- **Overlay coordination (`SalesScreen` & `OpenPosApp`):**
  - `SalesScreen` tracks dialog state for `ManualDiscountDialog` (scoped to `currentSessionId`,
    auto-cleared on `LaunchedEffect(currentSessionId)`) and `OrderNoteDialog` (same session guard),
    and renders `ZeroDiscountConfirmDialog` when either
    `manualDiscountState.pendingZeroConfirm != null` or `dineInState.pendingZeroConfirmVnd != null`.
  - `OpenPosApp` renders `ZeroDiscountConfirmDialog` above `PaymentDialog` when
    `checkoutState is CheckoutState.Collecting && checkoutState.pendingZeroConfirmVnd != null`
    (with `isLandscape && !isLocked`).
  - `dialogBusy` across `SalesScreen` and `TablesScreen` includes `manualDiscountState.mutating` so
    overlapping mutations are disabled cleanly.

## 7. Error Handling & Edge Cases

- **Zero-bill confirmation idempotency:** Every path (`ManualDiscountController`, `CheckoutController`,
  `DineInController`) guarantees that the first unconfirmed attempt (`confirm_zero = false`) and
  the confirmed retry (`confirm_zero = true`) use **distinct** UUIDv7 `request_id`s, while network
  retries of the confirmed attempt reuse the confirmed `request_id` (or mint safely once cleared on
  final failure).
- **Stranded draft discount after table merge:** When a session with a draft bill discount is
  merged onto a session with an open Check, `resolveBillDiscountTarget` points at the open Check
  while `strandedDraftDiscount` surfaces the draft's old discount in `StrandedDraftDiscountRow`.
  If the cashier tries to send or pay before removing it, `409 DRAFT_DISCOUNT_CONFLICT` closes
  `PaymentDialog` (if open) and displays the Vietnamese instruction pointing to `"Bỏ"`.
- **Adding `quantity > 1` alongside a discounted line:** `matchesDraftItem` returns `false` when
  `line.manualDiscount != null`, preventing `SaleStore.addItemToSession` from miscomputing
  `targetQty` or targeting the discounted line.
- **Discounting a committed item while a draft still targets its Check (`409 DISCOUNT_WOULD_CLOSE_PENDING_BILL`):**
  Surfaced inline inside `ManualDiscountDialog` via `ErrorMessages.kt` without closing the dialog.
- **Stale draft estimates during edits:** `isEstimateFreshForLine` suppresses mismatched promo /
  manual line amounts until the fresh server projection arrives.
- **Session switch or sign-out mid-dialog:** `LaunchedEffect(currentSessionId)` dismisses
  `ManualDiscountDialog` / `OrderNoteDialog`; all three controllers (`ManualDiscountController`,
  `CheckoutController`, `DineInController`) clear `pendingZeroConfirm` and retryable IDs on
  session switch and `AuthState.SignedOut`.
- **Shift closed or closing:** Both manual discount controls and `OrderNoteRow` disable cleanly
  when `shiftOpen != true`; if a shift closes concurrently, server returns `409 OPEN_SALES_SHIFT_REQUIRED`
  and surfaces the existing Vietnamese message.

## 8. Verification & Testing

Strictly fast JVM unit tests (`:app:testDebugUnitTest`) plus lint and release R8 verification (no
instrumented or Compose UI tests per `apps/android/AGENTS.md`):

- **`PosApiClientTest`**: verifies all 9 new routes (HTTP methods, URL paths, JSON bodies,
  `request_id` query param on `DELETE`, `confirm_zero` on `commit`, `setCheckDiscount`,
  `setCommittedItemDiscount`) and decoding of `ManualDiscount`, `discounts_locked`,
  `manual_discount_vnd`, `source`, and `CompletedSale.order_note`.
- **`ErrorMessagesTest`**: verifies all 8 new server error codes map to their Vietnamese string
  resources.
- **`ManualDiscountsTest`**: tests `validateManualDiscount` (valid/invalid `%` and `FIXED`,
  overflow, blank/too-long Vietnamese Unicode reasons), `validateOrderNote` (empty clear, 200 code
  points boundary), `formatManualDiscountSummary`, `isCheckDiscountsLocked`, `latestOpenCheck`,
  `resolveBillDiscountTarget`, `strandedDraftDiscount`, `zeroConfirmCheckForItem`, and
  `zeroConfirmDiscountAmountVnd`.
- **`DiscountsTest`**: tests `itemDiscounts`, `itemDiscountVnd`, `summaryDeductions` (auto item,
  manual item grouping, bill discounts, adjustments), `checkHasDiscounts`, and
  `isEstimateFreshForLine`.
- **`SelectionTest`**: verifies `matchesDraftItem` returns `false` when `line.manualDiscount != null`.
- **`ManualDiscountControllerTest`**: tests apply & remove across all 4 targets, `409 DISCOUNT_ZERO_UNCONFIRMED`
  → confirm minting a fresh `request_id` → retry preserving the confirmed `request_id` on network
  error, dismiss, single-flight guard, session switch reset, and `reset()`.
- **`SaleStoreTest`**: tests `setOrderNote` success, retryable `request_id`, failure not clobbering
  `SaleState.notice`, and `addItem(qty > 1)` when an identical discounted line exists.
- **`CheckoutControllerTest`**: tests `DISCOUNT_ZERO_UNCONFIRMED` on cash and `prepareQr` →
  `confirmZeroCommit()` mints fresh `commitId`, sends `confirm_zero = true`, settles at 0₫ and
  submits; `dismissZeroCommit()`; and `DRAFT_DISCOUNT_CONFLICT` closing the payment dialog with a
  draft notice.
- **`DineInControllerTest`**: tests `DISCOUNT_ZERO_UNCONFIRMED` on `sendToBar()` →
  `confirmZeroSend()` mints fresh commit `request_id`, sends `confirm_zero = true`, and submits;
  `dismissZeroSend()`; and `DRAFT_DISCOUNT_CONFLICT` clearing commit id and surfacing notice.
- **Build & quality gates**:
  - `task android:test` (`:app:testDebugUnitTest`)
  - `task android:lint` (`:app:lintDebug`, 0 errors, 0 new warnings / `UnusedResources`)
  - `task android:release` (`:app:assembleRelease` with R8 minify & resource shrinking)
- **Manual device/emulator UAT checklist (recorded in `ROADMAP.md` on delivery):**
  - Apply/edit/remove manual line & bill discounts (`%` with quick chips and `đ`) on takeaway draft,
    unpaid committed check, dine-in draft, and sent dine-in items.
  - Trigger 100% discount zero-bill confirmation on draft checkout (cash & VietQR), dine-in send to
    bar, and committed check discount; verify Check settles at 0₫ and locks.
  - Add/edit/clear `Ghi chú đơn` via `OrderNoteDialog` on active takeaway (before & after payment)
    and dine-in sessions; confirm it appears on `Đơn chờ` cards and `CompletedSaleDialog`.
  - Verify dine-in unsent draft shows `Dự kiến phải trả` in the footer before sending the first
    round (`cb19a7a6`), switching to `Còn phải thu` once sent.
