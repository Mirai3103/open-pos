# Android Sales UI Projection Collapse Design

Date: 2026-12-30
Status: implemented
Issue: #108

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

The Android sales screen still carries the wiring cost of rules that were carved out
for unit tests: `SalesScreen` keeps 24 dialog-scoped `mutableStateOf` flags across
nine dialogs (28 `mutableStateOf` declarations including search, category, compact
sheet, and inline-discount busy) plus a hand-maintained reset list;
`OrderPanelContent` forwards ~30 parameters into `DineInPanel`; both panels
re-derive the same visibility, enablement, money, and Check Discount state from
`SaleState` during composition; and `SaleStore` computes the full `toPendingOrders`
projection on every refresh only for `OpenPosApp` to read `.size`, while
`PendingOrderLines.buildPendingOrderCards` computes the same projection again.

At HEAD (`1676819f`, after #103/#104/#105/#107/#109/#110) the prerequisites are in
place: `ServiceSessionCommands` owns Service Session mutations and the single
busy/zero-confirm state, `core/command` owns request ids and 409 clearing for
table intents, and `ShiftScreen` already demonstrates the single sealed dialog
state pattern.

The goal is to collapse the sales display projection without changing business
rules, money math, copy, or UX: one sealed `SalesDialog` state in `SalesScreen`,
one pre-derived `SessionPanelModel` consumed by thin `OrderPanel`/`DineInPanel`
renderers, one pending count computed at refresh instead of a redundant
`toPendingOrders` call, and the dead `countReadyToClose` helper removed.

## 2. Goals, Non-goals, Constraints

### Goals

1. `SalesScreen` tracks dialogs through one sealed `SalesDialog` value plus
   `SalesDialogState` (`dialog`, `busy`, `errorRes`) with pure transitions tested on
   the JVM. Opening a dialog resets error/busy; submission guards double taps;
   success closes; failure keeps the dialog and shows `messageRes`; Service Session
   switch resets session-scoped dialogs with the same retention rules as today.
2. One pre-derived `SessionPanelModel` (sealed `Takeaway`/`DineIn`) computed by
   `deriveSessionPanelModel(state, sendErrorRes, discountBusy, showInlineNotice)`
   carries every visibility, enablement, summary, progress, and Check Discount
   display value the panels need. `OrderPanel.kt` and `DineInPanel.kt` stop
   importing panel-level rule functions and re-evaluating them in composition.
3. Panel callbacks are grouped in one `@Immutable OrderPanelActions`; `OrderPanelContent`
   and `DineInPanel` take `(model, actions, modifier)` instead of ~30 pass-through
   parameters. `DineInHeader` also consumes the model and actions directly.
4. `SaleState.pending` (a full `List<PendingOrder>` computed only for `.size`) is
   replaced by `pendingCount: Int` computed during refresh from the session list.
   `toPendingOrders` then runs only once in `buildPendingOrderCards`.
   `countReadyToClose` is deleted.
5. Ultra-shallow correction reason micro-rules are grouped: `CancelUnit.kt` and
   `WithdrawRound.kt` become one `CorrectionReasons.kt` (same package/symbols).
6. The duplicated `OpenTableDialog` busy/error submission shell in `TablesScreen`
   and `SalesScreen` is unified in one host; request-id preservation and 409
   clearing remain owned by the landed `ServiceSessionCommands`/`core/command` seam.
7. JVM unit tests cover the pre-derived takeaway/dine-in visibility, enablement,
   and Check Discount display states, `SalesDialogState` transitions/resets on
   Service Session switch, and single pending-count projection.

### Non-goals

- No change to business rules, money/tax math, discount/zero-bill eligibility,
  permissions, error-message copy, or customer-facing behavior.
- No layout redesign or new visual states; compact portrait layout from #110 is
  preserved.
- No change to `ServiceSessionCommands`, `DineInSessionCommands`, `core/command`,
  `core/state`, `SaleStore` command/mutation logic, `AppContainer` sign-out
  teardown, or top-level routing (#106 follows).
- No `feature/shift/**` changes beyond shared components; no `apps/web/**`,
  `apps/server/**`, `apps/guest/**`, desktop, or launcher edits; no Gradle,
  dependency, app-id, R8/minify changes.
- No new Compose UI/instrumented tests (`apps/android/AGENTS.md`).

### Constraints

- minSdk 24; no Google Play Services; no new dependencies.
- Never queue writes offline; table `request_id`s stay owned by the command module
  and are never minted in Compose.
- PINs never stored/logged; server is authoritative.
- JVM unit tests only (`:app:testDebugUnitTest`); Compose files stay thin.

## 3. Decisions and Approaches

### 3.1 Sealed `SalesDialog` + `SalesDialogState` **[call]**

Mirror `ShiftScreen`'s single `activeDialog` approach, but keep the shared
busy/error pair in one immutable value so transitions are pure and testable:

```kotlin
@Immutable
data class SalesDialogState(
    val dialog: SalesDialog? = null,
    val busy: Boolean = false,
    @StringRes val errorRes: Int? = null,
)
```

`SalesDialog` variants: `Picker(target)`, `ConfirmCancel(request)`,
`ChangeTables(sessionId)`, `Merge(sessionId)`, `WithdrawRound(sessionId)`,
`CancelUnit(sessionId, unit)`, `OpenTableIdle`, `Discount(request)`,
`OrderNote(sessionId)`.

Pure transitions in `SalesDialogState.kt`:

- `open(dialog)` resets busy/error and replaces the active dialog.
- `submitting(dialog)` sets `busy = true` and clears `errorRes` only when `dialog`
  is still active and not busy.
- `succeeded(dialog)` resets to `SalesDialogState()` only when `dialog` is active.
- `failed(dialog, errorRes)` clears busy and records `errorRes` only when active.
- `cancelled(dialog)` clears busy only when active (coroutine cancellation).
- `dismissed(dialog)` clears only when active and idle.
- `resetOnSessionChange(currentSessionId)` mirrors the existing LaunchedEffect:
  all session-scoped dialogs clear, `Picker(Add)` survives, `Picker(Edit)` clears,
  `OpenTableIdle` clears for a non-null session id (kept only if new id is null,
  matching the old `if (currentSessionId != null)` guard).
- `visibleDialog(session, currentSessionId, preferredMode)` returns the active
  dialog only when its session id matches the current session (or, for
  `OpenTableIdle`, when there is no session and the preferred mode is dine-in;
  `Picker(Add)` is always valid).

The six copy-pasted submit/error blocks collapse into one local `submitDialog`
helper for `Result<T>` actions (change tables, merge, withdraw, cancel unit,
order note, discount removal), plus small variants for the picker (`Boolean`) and
manual-discount apply (`ManualDiscountOutcome`). Inline remove-discount keeps its
separate `inlineDiscountBusy` because it is not dialog state. Confirmation
dialogs close before invoking their action, as today.

Alternatives rejected:

- Keep `ShiftScreen`-style separate `activeDialog`/`dialogBusy`/`dialogFailure`
  fields: transitions cannot be JVM-tested as a value and reset logic spreads
  again across recomposition.
- Move dialog state into `SaleStore`: dialogs are screen-local presentation;
  moving them into the store couples unrelated refresh tests and risks resurrecting
  dialogs on refresh.
- Keep one state field per dialog but wrap in a holder class: still N fields and
  still requires manual reset; does not meet "one sealed dialog state".

### 3.2 `SessionPanelModel` and `OrderPanelActions` **[call]**

`deriveSessionPanelModel` lives in `feature/sales/rules/SessionPanelModel.kt` (pure
Kotlin, no Compose imports) and returns a sealed value:

- Common fields on `SessionPanelModel`: `activeMode`, `effectiveBusy`
  (`state.busy || discountBusy`), `connected`, `canAct`
  (`state.canSell && !discountBusy`), `modeLocked` (`!canSwitchMode`),
  `modeSwitchEnabled` (`connected && !effectiveBusy`), `shiftOpen`,
  `shiftClosing`, `inlineNoticeRes` (`state.notice` only when inline notices are
  shown).
- `SessionPanelModel.Takeaway` holds: phase, abandon visibility/enablement,
  select-table button, title kind (`DINE_IN_NO_TABLE`/`TAKEAWAY`/`SERVICE_NUMBER`)
  + service number, item count, order note add/row state, shift banner visibility,
  draft items + estimate-by-line map, precomputed allocation rows
  (`check`, `allocation`, `showDiscountControls`), and a nullable
  `TakeawayFooterModel`.
- `TakeawayFooterModel` holds the draft summary (`showSubtotal`, subtotal,
  stranded discount, bill discount control, discount rows, `showEstimate`,
  expected total, projected bill, show-total fallback) or check summary
  (bill discount control, subtotal/deductions visibility, base charge, payable,
  paid, change, owed rows), payment-method selection, phase, and button
  visibility/enablement plus preparation progress.
- `SessionPanelModel.DineIn` holds: header fields (service number, table label,
  named-table flag, clear-draft/abandon visibility, order note add), banner flags
  (shift, inline notice, multiple open checks, send error + withdraw button),
  draft items + estimate map + `draftEstimate` + draft-estimate summary flag,
  unsubmitted/submitted allocation rows with per-row discount-control flags,
  cancellable queued units, sent-section visibility, empty-round flag, stranded
  discount, bill discount control, Check Discount summary fields (`hasAnyCheckDiscounts`,
  deductions, money summary, expected/owed branches), send/collect/close action
  visibility/enablement, loading flags (`sending`, `backEnabled`), and abandon
  label/enablement.
- Check Discount display state is explicit in the model: `PanelAllocationRow.showDiscountControls`,
  `PanelBillDiscountControl(visible, current, enabled)`, and the check summary
  (`baseChargeVnd`, `deductions`, `payableVnd`, `showPaidRow`, `showChangeRow`,
  `showOwedRow`, `hasAnyCheckDiscounts`). The UI never calls
  `resolveBillDiscountTarget`, `isCheckDiscountsLocked`, `latestOpenCheck`,
  `strandedDraftDiscount`, `summaryDeductions`, `checkHasDiscounts`,
  `hasMultipleOpenChecks`, or `isPostPaymentPhase` itself.

Callbacks are grouped in `OrderPanelActions`, a single `@Immutable` class in
`feature/sales/ui/OrderPanelActions.kt`. `OrderPanelContent(model, actions, modifier)`
dispatches on the sealed model; `DineInPanel(model, actions, modifier)` and
`TakeawayOrderPanelContent(model, actions)` render it. `DineInHeader(model, actions)`
also consumes the dine-in model instead of deriving labels from `session`.

Per-row composables (`DraftOrderLineRow`, `AllocationLineRow`) keep their
row-local formatting helpers (`lineWarning`, `isEstimateFreshForLine`,
`itemDiscounts`, `itemDiscountVnd`, `formatManualDiscountSummary`) because they
run per item row rather than per panel and precomputing per-line warning objects
would add allocations on every refresh. Panel-level rules are evaluated once in
`deriveSessionPanelModel`.

The model is derived in `SalesScreen` with `remember(state, sessionUiState.sendError,
discountBusy, activePickerTarget)` and passed to both the expanded pane and the
compact `OrderSheet` content.

Alternatives rejected:

- Put computation inside each panel composable: leaves duplicated rule evaluation
  and makes the model untestable without Compose; the issue explicitly wants one
  pre-derived JVM-tested projection.
- Put derived values as properties on `SaleState`: those depend on UI context
  (`discountBusy`, inline notice visibility, `sessionUiState.sendError`) and are
  not server state; keeping them in a pure projection avoids stale caches.
- Keep the 30-callback signature and only add the model: still drills 31 params
  verbatim into `DineInPanel`, which is one of the issue's friction points.

### 3.3 Pending count instead of a redundant projection **[call]**

`SaleState.pending: List<PendingOrder>` is deleted and replaced by
`pendingCount: Int = 0`. During session refresh:

```kotlin
val nextPendingCount = results.sessions?.getOrNull()
    ?.let { sessions -> sessions.count { it.id.isNotBlank() } }
    ?: current.pendingCount
```

`toPendingOrders` already filters `it.id.isNotBlank()` and maps every remaining
session one-to-one, so this count is identical to the old `.size` without running
the projection. `OpenPosApp` uses `saleState.pendingCount` for both
`PosTopBar`/`PosBottomBar`. `PendingOrderLines.buildPendingOrderCards` remains the
only caller of `toPendingOrders` (once per `sessions` change). `countReadyToClose`
in `PendingOrders.kt` (zero production callers) is deleted.

Note: `PendingOrder` remains the intermediate row summary used by
`buildPendingOrderCards`; its other fields (sorting priority, phase, totals) are
still needed there. Only the precomputed list in `SaleState` disappears.

Alternatives rejected:

- Cache `List<PendingOrder>` in `SaleState` and pass it into `buildPendingOrderCards`:
  `buildPendingOrderCards` still needs full `ServiceSession` objects for line
  items and would have to re-associate by id; it keeps a large list in every
  `SaleState` update and retains the "only used for size" mismatch.
- Derive `pendingCount` as a getter on `SaleState`: recomputes in composition on
  every recomposition; computing once at refresh matches the old update cadence.

### 3.4 Group correction reason micro-rules **[call]**

`CancelUnit.kt` (25 lines) and `WithdrawRound.kt` (50 lines) share
`ReasonOption`, `canConfirmWithReason`, and code-point note length, and their
dialogs sit next to each other under `feature/dinein/ui/`. They are merged into
`feature/sales/rules/CorrectionReasons.kt` with the same package and public
symbols (`ReasonOption`, `WITHDRAW_*`, `CANCEL_UNIT_*`, `withdrawNoteLength`,
`canConfirmWithdraw`, `canConfirmCancelUnit`), keeping parity with web
`withdraw-round.ts` and web `api/session-corrections.ts` (cancel-unit reason
catalog) legible in one file. No call site or test changes.

`QrConfirm.kt` (23 lines) and `Unassigned.kt` (35 lines) are kept as internal
files: each maps 1:1 to a web parity module (`qr-confirm.ts`,
`tables/lib/unassigned.ts`) and neither is owned by the sales panel projection
(they serve `CheckoutController` and `SaleStore`). Deleting them would reduce
parity legibility without consolidating any caller.

### 3.5 Unify `OpenTableDialog` submission shell **[call]**

Request-id reuse, 4xx/409 clearing, and the post-409 tables refresh already live
in `DineInSessionCommands.openTable` (`SessionSlots.openTable` +
`commands.fail` + `launchRefresh`) from #104/#105. What remains duplicated is the
Compose-side busy/error/close shell in `TablesScreen` and `SalesScreen`.

Add `feature/tables/ui/OpenTableDialogHost.kt`:

- `OpenTableRequestState(submitting: Boolean, @StringRes errorRes: Int?)` with
  pure transitions `submitting()`, `failed(errorRes)`, `cancelled()`, and
  `cleared()`.
- `OpenTableDialogHost(initialTableId, tables, externalBusy, onOpenTable,
  onSuccess, onDismiss)` wraps `OpenTableDialog`, remembers the request state per
  `initialTableId`, guards double taps against `submitting || externalBusy`, runs
  `onOpenTable(selectedIds)` in the caller's composition scope, clears busy in
  `finally`, calls `onSuccess` on success, and records `messageRes(error)` on
  failure. Cancellation from leaving composition leaves the state untouched.
- `TablesScreen` keeps only `openTableTargetId` and delegates confirm/dismiss to
  the host.
- `SalesScreen` renders the host for `SalesDialog.OpenTableIdle` and closes that
  dialog on success/dismiss.

This is not part of #106: it does not touch app-level lifecycle, sign-out, or
routing; it removes duplicate UI wiring in files already in #108's scope.

## 4. Interface

```kotlin
// feature/sales/ui/SalesDialogState.kt (internal)
sealed interface SalesDialog {
    data class Picker(val target: PickerTarget) : SalesDialog
    data class ConfirmCancel(val request: ConfirmCancelRequest) : SalesDialog
    data class ChangeTables(val sessionId: String) : SalesDialog
    data class Merge(val sessionId: String) : SalesDialog
    data class WithdrawRound(val sessionId: String) : SalesDialog
    data class CancelUnit(val sessionId: String, val unit: PreparationUnit) : SalesDialog
    data object OpenTableIdle : SalesDialog
    data class Discount(val request: DiscountDialogRequest) : SalesDialog
    data class OrderNote(val sessionId: String) : SalesDialog
}

data class SalesDialogState(
    val dialog: SalesDialog? = null,
    val busy: Boolean = false,
    @StringRes val errorRes: Int? = null,
)

internal fun SalesDialogState.open(dialog: SalesDialog): SalesDialogState
internal fun SalesDialogState.submitting(dialog: SalesDialog): SalesDialogState
internal fun SalesDialogState.succeeded(dialog: SalesDialog): SalesDialogState
internal fun SalesDialogState.failed(dialog: SalesDialog, @StringRes errorRes: Int): SalesDialogState
internal fun SalesDialogState.cancelled(dialog: SalesDialog): SalesDialogState
internal fun SalesDialogState.dismissed(dialog: SalesDialog): SalesDialogState
internal fun SalesDialogState.resetOnSessionChange(currentSessionId: String?): SalesDialogState
internal fun SalesDialogState.visibleDialog(
    session: ServiceSession?,
    currentSessionId: String?,
    preferredMode: ServiceMode,
): SalesDialog?
```

```kotlin
// feature/sales/rules/SessionPanelModel.kt
fun deriveSessionPanelModel(
    state: SaleState,
    sendErrorRes: Int? = null,
    discountBusy: Boolean = false,
    showInlineNotice: Boolean = true,
): SessionPanelModel

sealed interface SessionPanelModel {
    data class Takeaway(/* chrome + takeaway fields + footer: TakeawayFooterModel? */) : SessionPanelModel
    data class DineIn(/* chrome + dine-in fields */) : SessionPanelModel
}

data class PanelAllocationRow(
    val check: Check,
    val allocation: Allocation,
    val showDiscountControls: Boolean,
)

data class PanelBillDiscountControl(
    val visible: Boolean,
    val current: ManualDiscount?,
    val enabled: Boolean,
)
```

```kotlin
// feature/sales/ui/OrderPanelActions.kt
@Immutable
class OrderPanelActions(
    val onLineClick: (DraftItem) -> Unit,
    val onSetQuantity: (DraftItem, Int) -> Unit,
    val onRemoveLine: (DraftItem) -> Unit,
    val onHold: () -> Unit,
    val onAbandonClick: () -> Unit,
    val onCheckout: () -> Unit,
    val onSubmit: () -> Unit,
    val onClose: () -> Unit,
    val onDismissNotice: () -> Unit,
    val onSelectMode: (ServiceMode) -> Unit,
    val onSelectPaymentMethod: (PaymentMethod) -> Unit,
    val onSelectTableClick: () -> Unit,
    val onNewOrder: () -> Unit,
    val onChangeTablesClick: () -> Unit,
    val onMergeClick: () -> Unit,
    val onClearDraftClick: () -> Unit,
    val onSendToBar: () -> Unit,
    val onWithdrawRoundClick: () -> Unit,
    val onCancelUnitClick: (PreparationUnit) -> Unit,
    val onAbandonTableClick: () -> Unit,
    val onBackToFloor: () -> Unit,
    val onGoToShift: () -> Unit,
    val onEditOrderNoteClick: () -> Unit,
    val onEditDraftItemDiscount: (DraftItem) -> Unit,
    val onRemoveDraftItemDiscount: (DraftItem) -> Unit,
    val onEditCommittedItemDiscount: (String, ManualDiscount?) -> Unit,
    val onRemoveCommittedItemDiscount: (String) -> Unit,
    val onEditBillDiscount: () -> Unit,
    val onRemoveBillDiscount: () -> Unit,
    val onRemoveStrandedDraftDiscount: () -> Unit,
)
```

```kotlin
// feature/tables/ui/OpenTableDialogHost.kt (internal)
data class OpenTableRequestState(
    val submitting: Boolean = false,
    @StringRes val errorRes: Int? = null,
)
```

`SaleState.pending` is replaced by `SaleState.pendingCount: Int`.
`countReadyToClose` is removed. `feature/sales/rules/CorrectionReasons.kt` replaces
`CancelUnit.kt` and `WithdrawRound.kt`.

## 5. Implementation

- Add `SessionPanelModel.kt` with the sealed model, sub-models, and derivation;
  route every panel-level rule call from `OrderPanel.kt`/`DineInPanel.kt`/
  `DineInHeader.kt` through it.
- Add `OrderPanelActions.kt`; rewrite `OrderPanelContent` to `(model, actions,
  modifier)`, `TakeawayOrderPanelContent` to `(model, actions)`, `DineInPanel` to
  `(model, actions, modifier)`, and `DineInHeader` to `(model, actions)`.
- Add `SalesDialogState.kt`; rewrite `SalesScreen` to one `dialogState`, one
  `LaunchedEffect(currentSessionId)` reset, a single `submitDialog` helper, and
  a single `OrderPanelActions` instance.
- Add `OpenTableDialogHost.kt`; update `TablesScreen` and `SalesScreen` to use it.
- Replace `SaleState.pending` with `pendingCount`, update `SaleStore` refresh and
  `OpenPosApp`; delete `countReadyToClose`; merge `CancelUnit.kt` and
  `WithdrawRound.kt` into `CorrectionReasons.kt`.
- Update existing assertions (`SaleStoreTest`, `PendingOrdersTest`) and add
  `SessionPanelModelTest`, `SalesDialogStateTest`, `OpenTableRequestStateTest`.

## 6. Test Strategy

- `SessionPanelModelTest` (JVM):
  - takeaway no-session/dine-in idle state: select-table visibility, title kind,
    no footer;
  - takeaway drafting: draft items/count/estimate/discounts, checkout enablement
    blocked by warning line or busy/discountBusy, abandon visibility/enablement,
    refund-first block, shift banner vs empty-draft banner handling;
  - takeaway check states: Check Discount deductions visible, bill discount
    control visible/current/hidden when locked/multiple open checks, paid/change/
    owed rows by phase, post-payment payable total;
  - dine-in drafting/sent states: send/collect/close visibility and enablement,
    warning-blocked send, clear-draft/abandon-table, withdraw-round button on
    send error, shift banner, empty round, draft-estimate summary, sent section,
    cancellable units, submitted-allocation discount controls;
  - dine-in Check Discount states: `hasAnyCheckDiscounts` summary rows,
    bill-discount control visibility/current, multiple open checks, locked check,
    stranded draft discount, expected total vs owed summary branches.
- `SalesDialogStateTest` (JVM): open/submit/succeed/fail/cancel/dismiss guards;
  session-switch reset preserves `Picker(Add)`, clears session dialogs + Edit
  picker + non-null-session idle open-table; `visibleDialog` matching session and
  preferred mode.
- `OpenTableRequestStateTest` (JVM): submit clears prior error, failure clears
  busy and stores error, cancel clears busy.
- `SaleStoreTest`: `pendingCount` counts non-blank session ids after refresh, keeps
  prior count on failed sessions read, resets to 0 on `clearInMemoryState`.
- `PendingOrdersTest`: remove `countsOrdersReadyToClose`; keep ordering/summary
  tests as proof `toPendingOrders` behavior is unchanged.
- Existing tests remain green; no Compose/instrumented tests.

## 7. Verification

- `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- `git diff --check`
- Grep proof: `SalesScreen` has one `mutableStateOf<SalesDialogState>` and no
  per-dialog flags; `OrderPanel.kt`/`DineInPanel.kt` no longer import the panel
  rule functions; `countReadyToClose` and `SaleState.pending` are absent;
  `toPendingOrders` has one production caller (`buildPendingOrderCards`);
  `CancelUnit.kt`/`WithdrawRound.kt` are gone and `CorrectionReasons.kt` exists.
- Manual/static check that `apps/android/app/src/main/java` has no leftover
  private dialog request types and that `OpenTableDialogHost` is the only UI
  submit/error shell for opening tables.
