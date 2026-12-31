# Android Sales Shift Workflow Deepening Design

Date: 2026-12-30
Status: implemented
Issue: #103

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

`ShiftStore` is shallow on writes. Even after `core/command` (#104) moved
shift commands onto the application `CoroutineScope` and `core/state` (#107)
centralized the command gate, the five shift dialogs still own submission
coroutines, `outcomeUnknown` classification, duplicated `Manager Approval`
`403 MANAGER_APPROVAL_UNAVAILABLE` retry branching, and `CloseShiftDialog`
still performs the `Shift Reconciliation` snapshot staleness check before
`closeShift`. Because `apps/android/AGENTS.md` forbids Compose/instrumented
tests, none of those branches or the tab-exit survival of writes is covered by
JVM tests.

At HEAD (`8cf7bdc1`) the remaining friction is:

- `OpenShiftDialog`, `CashCountDialog`, `QrObservationDialog` and
  `CloseShiftDialog` still launch their write awaits from `rememberCoroutineScope`
  and classify `result.error?.isOutcomeUnknown` / `MANAGER_APPROVAL_UNAVAILABLE`
  themselves (plus `CashMovementDialog` for the approval branch). The write is
  already non-cancellable inside `ShiftStore` via `AppCommands.run`, but the
  decision logic lives in Compose code and cannot be tested on the JVM.
- `CloseShiftDialog` compares `pendingClose.finalCashCountId` /
  `finalQrObservationId` against `latestReconciliation` inside the
  `ManagerApprovalDialog` submit lambda, so a stale reconciliation arriving
  while a Manager types their PIN is rejected only in Compose code.
- `CashMovementDialog` and `CloseShiftDialog` each repeat the
  `MANAGER_APPROVAL_UNAVAILABLE` → `RetryInDialog` vs `DismissWithError`
  branch.
- `AppCommands.fail` treats every 4xx (including
  `403 MANAGER_APPROVAL_UNAVAILABLE`) as permanent and clears the slot, so a
  wrong Manager PIN followed by a corrected PIN currently mints a fresh
  `request_id` even though the logical command intent never changed.
- `ShiftScreen` manually refreshes `ShiftDetailStore` after cash movements
  (`onRecorded` → `onRefreshShiftDetail` in `OpenPosApp`), with the
  `blind_shift_count` gate duplicated in the app shell and screen.
- No JVM test covers Manager Approval wrong-PIN retry with preserved
  `request_id`, stale reconciliation detected during PIN entry,
  `outcomeUnknown` retry preservation, or `ShiftDetailStore` refresh/clear
  coordination with shift writes.

The outcome must preserve the existing UI copy/UX, the blind-count boundary
(`ShiftStore` never retains OPEN-shift financial figures; `ShiftDetailStore`
owns them), and the `CONTEXT.md` invariant that PINs are transient `suspend`
arguments and are never stored in state, prefs, or logs.

## 2. Goals, Non-goals, Constraints

### Goals

1. Deepen `ShiftStore` into the single Sales Shift workflow module accepting
   high-level intents and a transient Manager PIN, returning typed
   `Approved` / `RetryApproval` / `OutcomeUnknown` / `Rejected` outcomes.
2. Move Manager Approval retry classification, wrong-PIN request-id
   preservation, and `CloseShift` reconciliation snapshot staleness checks
   into `ShiftStore`.
3. Coordinate `ShiftDetailStore` refresh/clear with shift writes and feature
   switches from `ShiftStore`; remove the manual post-cash-movement refresh
   callback from `ShiftScreen`/`OpenPosApp`.
4. Make all five shift dialogs thin display/input composables: no
   `rememberCoroutineScope`, no request IDs, no `isOutcomeUnknown` /
   `MANAGER_APPROVAL_UNAVAILABLE` classification, no staleness checks; keep
   `ManagerApprovalDialog` a thin PIN/login input dialog.
5. Keep all five shift writes on the app `CoroutineScope` (through
   `AppCommands.run`) so navigation/disposal cannot cancel an in-flight write.
6. JVM tests cover the Manager Approval wrong-PIN retry with preserved
   `request_id`, stale reconciliation detected during PIN entry,
   `outcomeUnknown` retry preservation, `ShiftDetailStore` refresh/clear
   coordination, and non-cancellable write survival.

### Non-goals

- No change to `core/command` or `core/state` behavior or APIs. Shift's
  `MANAGER_APPROVAL_UNAVAILABLE` exception to the 4xx slot-clearing rule is a
  feature-local classification in `ShiftStore`, not a generic `AppCommands`
  change.
- No app-level `/changes` lifecycle, sign-out coordinator, or global
  `blind_shift_count` policy rewrite (#106). Existing `OpenPosApp`
  LaunchedEffects/change-loop refresh triggers remain as app-level safety nets.
- No `SaleStore`, sales/dine-in/checkout/discount/pending changes, no UI
  layout/copy changes, no server/web/guest/desktop/launcher edits.
- No new dependencies, Gradle/version changes, offline queue, or Play
  Services.

### Constraints

- `apps/android/AGENTS.md` is binding: minSdk 24, no Google Play Services, no
  new dependencies, no offline write queue, PINs never stored/logged, JVM
  unit tests only.
- `CONTEXT.md`: retries only cover idempotent requests carrying a preserved
  UUIDv7 `request_id`; fresh mint on intent change or permanent rejection.
- Scope is `apps/android/**` plus the two `docs/superpowers/` files.

## 3. Decisions and Approaches

### 3.1 Deepen `ShiftStore` directly with internal collaborators **[call]**

`ShiftStore` already owns the current `CurrentShift` projection, blind-count
redaction, single-flight command serialization (`CommandGate`), and pushing
projections to `SaleStore.applyShift`. Adding a sibling controller would
either duplicate that serialization or leave a shallow write seam behind it.

Chosen: `ShiftStore` takes `ShiftDetailStore` and `StoreFeaturesStore` as
constructor collaborators and becomes the one Sales Shift workflow module.
`ShiftDetailStore` stays a separate owner of live financial detail, so
`ShiftStore` still never retains OPEN-shift financial figures; it only calls
`detailStore.refresh/clear`. `StoreFeaturesStore` is read for the fail-closed
`blind_shift_count` switch. All writes still execute through the existing
`AppCommands` shared from `SaleStore` (container scope).

Constructor:

```kotlin
class ShiftStore(
    private val api: () -> ShiftApi,
    private val commands: AppCommands,
    private val detailStore: ShiftDetailStore,
    private val features: StoreFeaturesStore,
    private val onShiftChanged: (CurrentShift?) -> Unit = {},
)
```

### 3.2 Typed outcome interface **[call]**

All six write methods accept high-level intent values (reusing the existing
normalized `feature/shift/rules/ShiftCommands.kt` intents that exclude PINs)
plus a transient Manager PIN parameter where approval applies:

```kotlin
sealed interface ShiftOutcome<out T> {
    data class Approved<out T>(val data: T) : ShiftOutcome<T>
    sealed interface Failure : ShiftOutcome<Nothing> {
        @get:StringRes val messageRes: Int
    }
    data class RetryApproval(@StringRes override val messageRes: Int) : Failure
    data class OutcomeUnknown(@StringRes override val messageRes: Int) : Failure
    data class Rejected(@StringRes override val messageRes: Int) : Failure
}
```

```kotlin
suspend fun openShift(intent: OpenShiftIntent): ShiftOutcome<CurrentShift>
suspend fun recordCashMovement(
    intent: CashMovementIntent,
    managerPin: String,
): ShiftOutcome<CashMovementResult>
suspend fun startReconciliation(intent: StartReconciliationIntent): ShiftOutcome<CurrentShift>
suspend fun recordCashCount(intent: CashCountIntent): ShiftOutcome<CashCountResult>
suspend fun recordQrObservation(intent: QrObservationIntent): ShiftOutcome<QrObservationResult>
suspend fun closeShift(
    intent: CloseShiftIntent,
    approverLoginCode: String? = null,
    managerPin: String? = null,
): ShiftOutcome<ClosedShiftDetail>
suspend fun refreshDetail(shiftId: String)
```

`ShiftCommandSlots` moves into `ShiftStore.kt` as a private `ShiftSlots`
object with the same four session-independent slot names; `ShiftCommands.kt`
keeps only the domain intent values/normalization. `ShiftCommandResult` is
deleted and every caller/test switches to `ShiftOutcome`.

### 3.3 Classification rules **[call]**

`ShiftStore` classifies failures once, after the app-scope command:

- Success → `Approved(data)`.
- `PosApiException.code == MANAGER_APPROVAL_UNAVAILABLE` →
  `RetryApproval(messageRes(error))`. The ticket is **not** passed to
  `commands.fail`, preserving its `request_id` for an identical retry. Reason:
  the server re-runs Manager approval before claiming idempotency, the Manager
  PIN is verification input excluded from the intent and server fingerprint,
  and a wrong PIN is not a permanent rejection of the shift command (matches
  the web retryable request id keyed on business payload without credentials).
- `PosApiException.isOutcomeUnknown` (no response or 502/503/504) →
  `OutcomeUnknown(R.string.shift_unknown_outcome)`; `commands.fail` keeps the
  ticket for these retryable failures as before.
- Any other error (permanent 4xx including 409, busy single-flight conflict,
  other exceptions) → `Rejected(messageRes(error))` (or
  `R.string.error_conflict` when the gate rejects a concurrent command).
  Permanent 4xx clears the slot through `commands.fail`, minting fresh on the
  next intent.

The Manager PIN never enters an intent, `ShiftState`, `CommandSlot`, logs, or
`StateFlow`. It is only passed as the transient `managerPin` suspend argument
and forwarded to the API call.

### 3.4 Reconciliation snapshot staleness check **[call]**

`closeShift(intent, approverLoginCode, managerPin)` validates the close
snapshot inside the serialized app-scope command block before calling the
API: the current `ShiftStore` projection must be the same shift with a
reconciliation whose latest `cashCounts` id and latest `qrObservations` id
equal `intent.finalCashCountId` and `intent.finalQrObservationId`. Otherwise
it returns `Rejected(R.string.error_shift_reconciliation_stale)` without
calling `closeShift` and without minting a request id. The check runs under
the `CommandGate`, so a refresh arriving during the command defers as before.

This replaces the `CloseShiftDialog` `pendingClose`/`currentRec` id
comparison for every close (exact and discrepancy). A background refresh that
adds a recount/QR observation while the Manager types a PIN in
`ManagerApprovalDialog` therefore produces the same stale copy from the
module, and the dialog simply renders the typed failure. Server-side
`SHIFT_RECONCILIATION_STALE` / `SALES_SHIFT_ALREADY_CLOSED` failures keep
their existing post-failure `currentShift` refresh in `ShiftStore`.

### 3.5 `ShiftDetailStore` coordination **[call]**

`ShiftStore` owns these coordination rules (all executed on app scope or
synchronously with the projection update):

- Successful `openShift`: clear any previous shift's `ShiftDetailStore`
  state; the app's live-detail effect loads the new OPEN shift when allowed.
- Successful `recordCashMovement`: refresh `ShiftDetailStore` for the shift
  when `!blind_shift_count` and the projection is that shift in `OPEN`;
  otherwise clear it. This replaces `ShiftScreen.onRecorded` →
  `OpenPosApp.onRefreshShiftDetail`.
- Successful `startReconciliation`, `recordCashCount`, `recordQrObservation`
  (CLOSING) and `closeShift` (no shift): clear `ShiftDetailStore` whenever the
  projection is null/non-OPEN or blind count is on.
- `ShiftStore.refresh()` / its locked current-shift refresh: clear
  `ShiftDetailStore` when the fetched shift is null, non-OPEN, or blind count
  is on.
- `refreshDetail(shiftId)`: when blind count is off and the projection is
  that shift in `OPEN`, run `detailStore.refresh(shiftId)` on the app scope;
  otherwise clear the detail store. Used by the Shift screen retry/detail
  refresh instead of duplicating the blind/OPEN gate in `OpenPosApp`.
- `reset()`: clears `ShiftDetailStore` too (the AppContainer sign-out
  collector drops its redundant explicit clear).

The `OpenPosApp` tab-activation and `/changes` refresh triggers remain
app-level lifecycle (owned by #106) and continue to call the detail store
through the same gates.

### 3.6 Thin dialogs **[call]**

The five dialogs become display/input composables with no
`rememberCoroutineScope`, no request-id ownership, no
`isOutcomeUnknown`/`MANAGER_APPROVAL_UNAVAILABLE` checks, and no reconciliation
staleness checks. `ShiftScreen` (the shift workspace host) owns the single
`rememberCoroutineScope` for dialog submissions, tracks `dialogBusy` and the
typed `dialogFailure: ShiftOutcome.Failure?`, and invokes the suspend
`ShiftStore` methods. `CashMovementDialog` and `CloseShiftDialog` pass a
suspend submit lambda into `ManagerApprovalDialog` and map the typed
`ShiftOutcome` to the existing `ManagerApprovalOutcome` (`RetryApproval` →
`RetryInDialog`; `OutcomeUnknown`/`Rejected` → `DismissWithError` and parent
banner; `Approved` → success). `ManagerApprovalDialog` stays a thin input
composable with its existing submit/PIN-clear behavior. UI copy, warning vs
error banner tones, and the `shift_retry` button label after `OutcomeUnknown`
stay identical.

## 4. Files

Production:

- `feature/shift/ShiftStore.kt` — intent-based methods, `ShiftOutcome`
  classification, approval ticket preservation, close snapshot staleness,
  detail/features coordination, private `ShiftSlots`.
- `feature/shift/ShiftOutcome.kt` — new typed outcome type.
- `feature/shift/rules/ShiftCommands.kt` — domain intents/normalization only
  (`ShiftCommandSlots` removed).
- `feature/shift/ui/OpenShiftDialog.kt`, `CashMovementDialog.kt`,
  `CashCountDialog.kt`, `QrObservationDialog.kt`, `CloseShiftDialog.kt` —
  thin display/input.
- `feature/shift/ui/ShiftScreen.kt` — dialog submission host and typed
  failure state; detail retry calls `store.refreshDetail`.
- `app/AppContainer.kt` — reorder `StoreFeaturesStore` → `ShiftDetailStore` →
  `ShiftStore` collaborator wiring; drop redundant detail clear.
- `app/OpenPosApp.kt` — remove the `onRefreshShiftDetail` callback wiring
  (app-level detail effects stay).
- `feature/shift/ShiftDetailStore.kt` — unchanged public behavior (doc comment
  may mention coordination).

Tests:

- `feature/shift/ShiftStoreTest.kt` — updated to `ShiftOutcome` and new
  collaborators; new coverage for wrong-PIN retry request-id preservation,
  stale reconciliation during PIN entry, `outcomeUnknown` retry preservation,
  `ShiftDetailStore` refresh/clear coordination, and non-cancellable write
  survival across all five writes.
- `core/state/StateGatesTest.kt` — construct `ShiftStore` with test
  collaborators.
- `feature/shift/rules/ShiftCommandsTest.kt` — unchanged intent/no-PIN tests.

Docs:

- `docs/superpowers/specs/2026-12-30-android-shift-workflow-design.md`
- `docs/superpowers/plans/2026-12-30-android-shift-workflow.md`

## 5. Test Strategy

- **Manager Approval wrong-PIN retry preserves `request_id`**: FakePosApi
  returns `403 MANAGER_APPROVAL_UNAVAILABLE` on the first cash-movement and
  discrepant-close attempt, then success on the corrected PIN. Assert both
  attempts used the same request id, the outcome is `RetryApproval` then
  `Approved`, and the Manager PIN never appears in the recorded intent/state.
- **Stale reconciliation during PIN entry**: seed a CLOSING shift with
  `cc-1`/`qr-1`, build the `CloseShiftIntent` snapshot, then apply a
  refresh that exposes `cc-2` before calling `closeShift(...)`. Assert
  `Rejected(R.string.error_shift_reconciliation_stale)` and that the
  `closeShift` API was never called.
- **`outcomeUnknown` retry preservation**: a network/504 failure returns
  `OutcomeUnknown(R.string.shift_unknown_outcome)` and the identical retry
  reuses the same request id; a permanent 4xx returns `Rejected` and the next
  attempt mints fresh. Covered for open shift and cash movement.
- **`ShiftDetailStore` coordination**: with `blind_shift_count` off, a
  successful cash movement refreshes detail; with it on/unloaded, no detail
  call is made and cached detail is cleared; close/reconciliation/reset clear
  detail; `refreshDetail` respects the blind and OPEN gates.
- **Non-cancellable writes**: cancelling the caller coroutine mid-flight for
  open, cash movement, start reconciliation/cash count, QR observation, and
  close leaves the app-scope command running to completion and state updated.
- Existing shift tests (`ShiftDetailStoreTest`, `ShiftCommandsTest`,
  `GuidedReconciliationTest`, `ShiftDiscrepancyTest`, `CashMovementRulesTest`,
  `DenominationTest`, `ShiftDetailFormattingTest`, `ShiftUiHelpersTest`,
  `ClosedShiftSummaryFormatTest`) remain green.

## 6. Verification

- `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- `git diff --check`
- Grep proof: no `RetryableIntentId`, `ServerErrorCodes`, `isOutcomeUnknown`,
  `MANAGER_APPROVAL_UNAVAILABLE`, `rememberCoroutineScope`, or
  `ShiftCommandResult` in the five shift dialogs; no
  `onRefreshShiftDetail`/`onRecorded` detail-refresh callback in
  `ShiftScreen`/`OpenPosApp`; PINs absent from intents/state.
