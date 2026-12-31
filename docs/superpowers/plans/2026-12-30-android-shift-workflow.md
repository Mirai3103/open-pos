# Android Sales Shift Workflow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deepen `ShiftStore` into the Sales Shift workflow module with typed intents/outcomes, approval retry classification, reconciliation staleness checks, and `ShiftDetailStore` coordination, then make the five shift dialogs thin display/input composables and prove the financial flow with JVM tests.

**Architecture:** `ShiftStore` (existing single owner of the current shift projection and `CommandGate` serialization) takes `ShiftDetailStore` and `StoreFeaturesStore` collaborators and returns `ShiftOutcome` (`Approved` / `RetryApproval` / `OutcomeUnknown` / `Rejected`) from intent-based suspend methods running on `AppCommands.scope`. `ShiftScreen` hosts dialog submissions and renders typed failures; dialogs keep only input state. `ShiftDetailStore` stays the sole owner of live OPEN-shift financial detail.

**Tech Stack:** Kotlin 2.5, kotlinx.coroutines 1.11, JUnit 4, Gradle 9.6 / AGP 9.5, Jetpack Compose Material 3.

**Spec:** `docs/superpowers/specs/2026-12-30-android-shift-workflow-design.md`

## Global Constraints

- Edit only `apps/android/**` and the two `docs/superpowers/` files; no server/web/guest/desktop/launcher changes.
- minSdk 24, no Play Services, no new dependencies, no Gradle/version/R8 changes.
- Never queue writes offline; PINs (cashier and Manager Approval) are transient `suspend` arguments only — never in intents, `StateFlow`, `AppPrefs`, logs, or state.
- Preserve all UI copy/UX and the blind-count boundary (`ShiftStore` never stores OPEN-shift financial figures).
- Delete obsolete symbols completely (`ShiftCommandResult`, `ShiftCommandSlots`, dialog write coroutines); no shims, aliases, or re-exports.
- JVM unit tests only; do not add androidTest/Compose tests.
- Link to `docs/superpowers/specs/2026-12-30-android-shift-workflow-design.md` §3–5 when a detail is unclear.

## Review Focus

1. Wrong Manager PIN returns `RetryApproval` without clearing the `AppCommands` slot, so the corrected-PIN retry sends the same `request_id`; the PIN never enters an intent/state/log.
2. A reconciliation refresh between snapshot capture and `closeShift` (e.g. during PIN entry) returns `Rejected(error_shift_reconciliation_stale)` without calling the close API or consuming a request id.
3. `outcomeUnknown` (no response/502/503/504) returns `OutcomeUnknown` and preserves the `request_id` on retry; permanent 4xx returns `Rejected` and mints fresh next time.
4. A canceled caller coroutine does not cancel any of the five shift writes and `busy` always releases; sign-out `reset()` still drops stale command results/deferred refreshes.
5. `ShiftDetailStore` is cleared whenever the shift leaves `OPEN` / closes / blind count is on, and refreshed after a cash movement only when blind count is off and the projection is the matching OPEN shift; blind-count fail-closed behavior is never weakened.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `app/src/main/java/com/laffy/openpos/feature/shift/ShiftOutcome.kt` | Create | `ShiftOutcome` sealed hierarchy with `@StringRes messageRes` on failures |
| `feature/shift/ShiftStore.kt` | Modify | Intent-based write methods, typed classification, close staleness, detail/feature coordination, private slots |
| `feature/shift/rules/ShiftCommands.kt` | Modify | Keep only intent data classes/normalization; remove `ShiftCommandSlots` |
| `feature/shift/ui/OpenShiftDialog.kt` | Modify | Thin input dialog (`busy`, `failure`, `onSubmit`) |
| `feature/shift/ui/CashMovementDialog.kt` | Modify | Thin input + approval overlay; no outcome classification |
| `feature/shift/ui/CashCountDialog.kt` | Modify | Thin input dialog (`busy`, `failure`, `nextAttemptNumber`, `onSubmit`) |
| `feature/shift/ui/QrObservationDialog.kt` | Modify | Thin input dialog (`busy`, `failure`, `nextAttemptNumber`, `onSubmit`) |
| `feature/shift/ui/CloseShiftDialog.kt` | Modify | Thin input dialog; snapshot intent; no staleness/classification |
| `feature/shift/ui/ShiftScreen.kt` | Modify | Own dialog submit coroutine/busy/failure; call `store.refreshDetail` |
| `app/AppContainer.kt` | Modify | Reorder feature/detail/shift wiring; pass collaborators; drop redundant clear |
| `app/OpenPosApp.kt` | Modify | Remove `onRefreshShiftDetail` callback wiring |
| `app/src/test/java/.../feature/shift/ShiftStoreTest.kt` | Modify | Update to new API; add required JVM coverage |
| `app/src/test/java/.../core/state/StateGatesTest.kt` | Modify | Construct `ShiftStore` with collaborators |
| `docs/superpowers/specs/2026-12-30-android-shift-workflow-design.md` | Create | Design doc |
| `docs/superpowers/plans/2026-12-30-android-shift-workflow.md` | Create | This plan |

---

### Task 1: Deepen `ShiftStore` into the Sales Shift workflow module

**Review:** per-task — security/concurrency/money

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftOutcome.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftCommands.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftStoreTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/state/StateGatesTest.kt`

**Interfaces:**
- Produces:
  - `sealed interface ShiftOutcome<out T>` with `Approved<T>(data: T)`, `Failure` (`messageRes: Int`), `RetryApproval(messageRes)`, `OutcomeUnknown(messageRes)`, `Rejected(messageRes)`.
  - `ShiftStore(api: () -> ShiftApi, commands: AppCommands, detailStore: ShiftDetailStore, features: StoreFeaturesStore, onShiftChanged: (CurrentShift?) -> Unit = {})`.
  - `suspend fun openShift(OpenShiftIntent): ShiftOutcome<CurrentShift>`; `recordCashMovement(CashMovementIntent, managerPin: String): ShiftOutcome<CashMovementResult>`; `startReconciliation(StartReconciliationIntent): ShiftOutcome<CurrentShift>`; `recordCashCount(CashCountIntent): ShiftOutcome<CashCountResult>`; `recordQrObservation(QrObservationIntent): ShiftOutcome<QrObservationResult>`; `closeShift(CloseShiftIntent, approverLoginCode: String? = null, managerPin: String? = null): ShiftOutcome<ClosedShiftDetail>`; `suspend fun refreshDetail(shiftId: String)`.
  - Private `ShiftSlots` object in `ShiftStore.kt`: slots `"shift.open"`, `"shift.cash_movement"`, `"shift.start_reconciliation"`, `"shift.cash_count"`, `"shift.qr_observation"`, `"shift.close"` all `sessionScoped = false`.
- Consumes: existing `OpenShiftIntent`, `CashMovementIntent`, `StartReconciliationIntent`, `CashCountIntent`, `QrObservationIntent`, `CloseShiftIntent` from `rules/ShiftCommands.kt`; `ShiftDetailStore`, `StoreFeaturesStore`.

- [ ] **Step 1: Write/update failing tests in `ShiftStoreTest.kt` for the new API and behavior**
  - Add a harness building `StoreFeaturesStore { api }`, `ShiftDetailStore({ api }, features::refresh)`, and `ShiftStore(api, commands, detail, features)`; helper `enableLiveDetail(api, features)` sets `api.onFeatures = { mapOf("blind_shift_count" to false) }; features.refresh()`.
  - `recordCashMovementWrongManagerPinRetryReusesRequestIdAndReturnsRetryApproval`: first call throws `PosApiException(403, ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE, ...)`, second succeeds; assert outcomes `RetryApproval(R.string.error_manager_approval_unavailable)` then `Approved(result)`, recorded `request_id`s equal, and `managerPin` was not stored in `intent`.
  - `closeShiftWrongManagerPinRetryReusesRequestIdAndReturnsRetryApproval`: seed `closingShiftModel(qrObservations = listOf(QrObservationAttempt("qr-1", 1, 0, 0)))` via `refresh`; first `closeShift(intent, "QL01", "0000")` returns 403 `MANAGER_APPROVAL_UNAVAILABLE`, second with `"1234"` succeeds; same request id; success clears shift and sets `lastClosedShift`.
  - `closeShiftRejectsStaleReconciliationSnapshotWithoutCallingApi`: seed `cc-1`/`qr-1`, build intent with those ids and one discrepancy; then `api.onCurrentShift = { closingShiftModel(cashCounts = [cc-1, cc-2], qrObservations = [qr-1]) }; store.refresh()`; call `closeShift(intent, "QL01", "1234")`; assert `Rejected(R.string.error_shift_reconciliation_stale)`, `api.calls` contains no `closeShift`, and state still shows `cc-2`.
  - `outcomeUnknownReturnsOutcomeUnknownAndPreservesRequestIdOnRetry`: for open shift and cash movement, first call throws `PosApiException(null, "NETWORK_ERROR", "timeout")` or `PosApiException(504, ...)`, assert `OutcomeUnknown(R.string.shift_unknown_outcome)` and identical retry uses same request id; permanent 409 → `Rejected` and next call gets a fresh id.
  - `cashMovementRefreshesDetailWhenBlindCountOffAndSkipsWhenOn`: with live detail enabled and OPEN shift `sh-1`, `api.onShiftDetail = { id -> detail(id) }`; after successful `recordCashMovement`, `runCurrent()` and assert one `"shiftDetail sh-1"` call and detail state populated. With default/unloaded features (blind fail-closed) assert no `shiftDetail` call and detail state empty; also seed a cached detail then make `recordCashMovement` success with blind on → detail cleared.
  - `closingTransitionsAndResetClearShiftDetailStore`: seed detail via `refreshDetail("sh-1")`; successful `startReconciliation` clears detail; `closeShift` success clears detail; `reset()` clears detail; `refresh()` returning null or `CLOSING` clears detail. `refreshDetail` with blind on or non-OPEN/other shift clears and makes no API call.
  - `callerCancellationDoesNotCancelAnyShiftWriteAndReleasesBusy`: using gated FakePosApi handlers for `recordCashMovement`, `startReconciliation`, `recordCashCount`, `recordQrObservation`, `closeShift` (with hydrated closing state and matching snapshot ids), launch each, cancel caller after start, assert API still completes on release, outcome/state updated, and `busy` false.
  - Update existing tests from `ShiftCommandResult.Success/Failure` to `ShiftOutcome.Approved/Rejected/OutcomeUnknown/RetryApproval`; update close tests to seed `qr-1` in the fixture and matching snapshot ids; update busy-conflict expectation to `Rejected(R.string.error_conflict)`.
  - Update the two `ShiftStore(...)` constructors in `StateGatesTest.kt` to build `StoreFeaturesStore`/`ShiftDetailStore` collaborators.

- [ ] **Step 2: Run tests to confirm RED**
  - `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.feature.shift.ShiftStoreTest"`
  - Expected: FAIL/compile errors on missing `ShiftOutcome` and new `ShiftStore` interface.

- [ ] **Step 3: Create `ShiftOutcome.kt` and refactor `ShiftStore.kt`**
  - Define the sealed outcome hierarchy per spec §3.2 (`Failure` exposes `@get:StringRes val messageRes: Int`; nested variants `RetryApproval`, `OutcomeUnknown`, `Rejected`).
  - Move `ShiftCommandSlots` from `rules/ShiftCommands.kt` into private `ShiftSlots` in `ShiftStore.kt` with identical names and `sessionScoped = false`; remove the old object.
  - Replace write methods with intent-based suspend methods; build/validate intents at the boundary only; no PIN field in any intent.
  - Restructure `runSlottedCommand`/`runSerializedCommand` to return `ShiftOutcome<T>`: run inside `commands.run` → `gate.runCommand { ... }`; precheck support for close staleness; on success `Approved`; on `MANAGER_APPROVAL_UNAVAILABLE` skip `commands.fail` and return `RetryApproval(messageRes(error))`; on `PosApiException.isOutcomeUnknown` return `OutcomeUnknown(R.string.shift_unknown_outcome)`; otherwise `Rejected(messageRes(error))`; busy single-flight returns `Rejected(R.string.error_conflict)`.
  - Close staleness precheck inside serialized block: compare `_state.value.shift` id + reconciliation latest cashCount/qrObservation ids with `intent`; return `Rejected(R.string.error_shift_reconciliation_stale)` before requesting a ticket when mismatched.
  - Add detail/features coordination helpers per spec §3.5: clear on open/close/CLOSING/not-OPEN/blind/reset; refresh on cash movement when `!features.state.value.blindShiftCountEnabled` and matching OPEN shift; `refreshDetail(shiftId)` runs `commands.run { detailStore.refresh(shiftId) }` when allowed else `detailStore.clear()`; call sync from `refresh()`, `refreshCurrentShiftLocked()`, and each write success within the epoch guard.
  - Keep `onShiftChanged`, notices, cash-count/QR merge logic, close `onFailure` refresh (stale/already-closed), and `reset()` epoch/command clearing unchanged.

- [ ] **Step 4: Run narrow tests to confirm GREEN**
  - `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.feature.shift.ShiftStoreTest" --tests "com.laffy.openpos.feature.shift.ShiftDetailStoreTest" --tests "com.laffy.openpos.core.state.StateGatesTest" --tests "com.laffy.openpos.feature.shift.rules.ShiftCommandsTest"`
  - Expected: PASS.

- [ ] **Step 5: Commit**
  - `git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftOutcome.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftCommands.kt apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftStoreTest.kt apps/android/app/src/test/java/com/laffy/openpos/core/state/StateGatesTest.kt docs/superpowers/specs/2026-12-30-android-shift-workflow-design.md docs/superpowers/plans/2026-12-30-android-shift-workflow.md`
  - `git commit -m "refactor(android/shift): deepen ShiftStore workflow with typed outcomes"`

### Task 2: Thin dialogs, host wiring, and AppContainer/OpenPosApp plumbing

**Review:** per-task — security (PIN handling in approval dialog) and UI boundary

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CloseShiftDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`

**Interfaces:**
- Consumes Task 1 `ShiftStore` intent methods and `ShiftOutcome`; `ShiftScreen` owns `dialogBusy: Boolean` and `dialogFailure: ShiftOutcome.Failure?` and calls `store.openShift(OpenShiftIntent)`, `store.recordCashMovement(CashMovementIntent, pin)`, `store.startReconciliation(StartReconciliationIntent)`, `store.recordCashCount(CashCountIntent)`, `store.recordQrObservation(QrObservationIntent)`, `store.closeShift(CloseShiftIntent, approverLoginCode, managerPin)`, `store.refreshDetail(shiftId)`.
- Produces dialog signatures:
  - `OpenShiftDialog(busy: Boolean, failure: ShiftOutcome.Failure?, onSubmit: (Long) -> Unit, onDismiss: () -> Unit)`
  - `CashMovementDialog(shiftId, initialMethod, managerPrefillCode, failure: ShiftOutcome.Failure?, onFailure: (ShiftOutcome.Failure?) -> Unit, submitMovement: suspend (CashMovementIntent, String) -> ShiftOutcome<CashMovementResult>, onApprovalVisibleChanged, onDismiss)`
  - `CashCountDialog(shiftId, mode, busy, failure, nextAttemptNumber: Int, guided, expectedCashVnd, onSubmit: (Long) -> Unit, onDismiss)`
  - `QrObservationDialog(shiftId, initialReceivedVnd, initialRefundedVnd, busy, failure, nextAttemptNumber: Int, guided, expectedReceivedVnd, expectedRefundedVnd, onSubmit: (Long, Long) -> Unit, onDismiss)`
  - `CloseShiftDialog(shiftId, reconciliation, managerPrefillCode, busy, failure, onFailure, onExactClose: (CloseShiftIntent) -> Unit, submitApproval: suspend (CloseShiftIntent, String, String) -> ShiftOutcome<ClosedShiftDetail>, onApprovalVisibleChanged, onClosed, onDismiss)`

- [ ] **Step 1: Make `OpenShiftDialog`, `CashCountDialog`, `QrObservationDialog` pure input/display**
  - Remove `rememberCoroutineScope`, `submitting`, `errorRes`, `outcomeUnknown`, `ShiftStore`/`ShiftCommandResult` imports; use `busy` for disabled/loading states, render `failure?.messageRes` with `Warning` tone iff `failure is ShiftOutcome.OutcomeUnknown` else `Error`, button label `shift_retry` iff `failure is ShiftOutcome.OutcomeUnknown`.
  - `CashCountDialog`/`QrObservationDialog` take `nextAttemptNumber` instead of reading store state; keep all form state/validation/guided logic and copy identical.
  - On submit call `onSubmit(amount)` / `onSubmit(received, refunded)` only after local validation passes.

- [ ] **Step 2: Make `CashMovementDialog` and `CloseShiftDialog` thin approval hosts**
  - `CashMovementDialog`: remove `ShiftCommandResult`/`ServerErrorCodes`/`ShiftStore`; keep form validation `validationErrorRes`, derive banner from `validationErrorRes` or `failure?.messageRes` (warning iff `failure is ShiftOutcome.OutcomeUnknown`); clear validation and call `onFailure(null)` on input changes; on approval submit build `CashMovementIntent(shiftId, method, amountVnd, reason, note, approverCode)` and call `submitMovement(intent, pin)`; map `Approved` → close approval + `onDismiss()` + `ManagerApprovalOutcome.Approved`, `RetryApproval` → `RetryInDialog(outcome.messageRes)`, `OutcomeUnknown`/`Rejected` → close approval + `onFailure(outcome)` + `DismissWithError(outcome.messageRes)`. Keep note normalization via intent factory, not a pre-normalized duplicate.
  - `CloseShiftDialog`: remove `ShiftCommandResult`/`ServerErrorCodes`/`ShiftStore` and the `currentCashId`/`currentQrId` staleness comparison; keep local discrepancy validation (`validationErrorRes`, `errorDimension`) and derive banner from validation or `failure?.messageRes`; replace `PendingDiscrepancyClose` with `pendingClose: CloseShiftIntent?` (also the approval overlay flag); exact close calls `onExactClose(CloseShiftIntent(shiftId, cashId, qrId, emptyList()))`; discrepancy confirm validates via `buildDiscrepancyInputs` then sets `pendingClose = CloseShiftIntent(shiftId, cashId, qrId, built.inputs)`; ManagerApprovalDialog `onSubmit` calls `submitApproval(snapshot, approverCode, pin)` and maps `Approved` → clear pendingClose + `onClosed(outcome.data)` + `Approved`, `RetryApproval` → keep pendingClose + `RetryInDialog(messageRes)`, `OutcomeUnknown`/`Rejected` → clear pendingClose + `onFailure(outcome)` + `DismissWithError(messageRes)`. `onDismiss` of approval clears pendingClose; parent dismiss disabled while `busy || pendingClose != null`.
  - Keep `ManagerApprovalDialog` body unchanged (still thin input/display; owns only its submit coroutine and PIN clearing).

- [ ] **Step 3: Wire `ShiftScreen` host submissions**
  - Add `dialogBusy`, `dialogFailure`, `openDialog(dialog)` resetting them; helper `submitShift(request, onApproved)` launching on `rememberCoroutineScope` (the store command itself is non-cancellable app-scope inside `ShiftStore`), setting busy, clearing failure, switching on `ShiftOutcome.Approved`/`Failure`.
  - Reset busy/failure and `onApprovalVisibleChanged(false)` when `validDialog == null` / shift identity or state changes / blind count hides a dialog.
  - Pass the new dialog props; compute `nextAttemptNumber` for CashCount (existing formula) and QR (existing formula); on cash movement pass `submitMovement = { intent, pin -> store.recordCashMovement(intent, pin) }` and `onFailure = { dialogFailure = it }`; on close pass `onExactClose` calling `submitShift({ store.closeShift(intent) }) { detail -> activeDialog = null; onShowClosedSummary(detail) }`, `submitApproval = { intent, code, pin -> store.closeShift(intent, code, pin) }`, `onFailure = { dialogFailure = it }`, `onClosed = { detail -> activeDialog = null; onShowClosedSummary(detail) }`.
  - Replace `onRefreshDetail(shift.id)` / `onRefreshDetail(validDialog.shiftId)` with `scope.launch { store.refreshDetail(...) }`; remove `onRefreshDetail` parameter and `onRecorded` post-cash-movement callback.

- [ ] **Step 4: Update `AppContainer` and `OpenPosApp`**
  - `AppContainer`: create `storeFeaturesStore`, then `shiftDetailStore` (`onForbidden = storeFeaturesStore::refresh`), then `shiftStore(api = ::api, commands = saleStore.commands, detailStore = shiftDetailStore, features = storeFeaturesStore, onShiftChanged = saleStore::applyShift)`; remove `shiftDetailStore.clear()` from SignedOut collector because `shiftStore.reset()` clears detail.
  - `OpenPosApp`: remove `onRefreshShiftDetail` parameter/lambda and its pass into inner `OpenPosApp`/`ShiftScreen`; keep existing `shiftDetailStore.clear/refresh` LaunchedEffects and `/changes` detail refresh.

- [ ] **Step 5: Run compile + unit tests + lint for changed surface**
  - `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.feature.shift.*" --tests "com.laffy.openpos.core.state.StateGatesTest"`
  - `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
  - Expected: PASS/compile success; fix any unused imports or copy mismatches before committing.

- [ ] **Step 6: Commit**
  - `git add` the seven modified production files (five dialogs, `ShiftScreen.kt`, `AppContainer.kt`, `OpenPosApp.kt`) and `git commit -m "refactor(android/shift): make shift dialogs thin display composables"`.

### Task 3: Verification and delivery

- [ ] **Step 1: Grep proof**
  - No `RetryableIntentId`, `ServerErrorCodes`, `isOutcomeUnknown`, `MANAGER_APPROVAL_UNAVAILABLE`, `rememberCoroutineScope`, or `ShiftCommandResult` in `OpenShiftDialog.kt`, `CashMovementDialog.kt`, `CashCountDialog.kt`, `QrObservationDialog.kt`, `CloseShiftDialog.kt`.
  - No `onRefreshShiftDetail`, `onRefreshDetail`, or `onRecorded` detail-refresh callback remains in `ShiftScreen.kt`/`OpenPosApp.kt`; `ShiftCommandSlots` gone from `rules/ShiftCommands.kt`; PIN not a field of any intent data class.

- [ ] **Step 2: Run full required Android checks after the last edit**
  - `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest` — expect BUILD SUCCESSFUL, all tests pass.
  - `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug` — expect BUILD SUCCESSFUL.
  - `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug` — expect BUILD SUCCESSFUL (or record a clearly pre-existing unrelated lint failure).
  - `git diff --check` — expect no whitespace errors.

- [ ] **Step 3: Verify every issue #103 Done-when checkbox against code + tests, check `git status` clean, push `git push -u origin HEAD`, open PR with `Closes #103`, wait for green CI, squash-merge, verify issue closed, and report `worker_done`.
