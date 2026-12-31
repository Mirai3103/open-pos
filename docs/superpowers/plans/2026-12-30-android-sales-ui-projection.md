# Android Sales UI Projection Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Collapse `SalesScreen`'s loose dialog state, pre-derive one JVM-tested `SessionPanelModel` for `OrderPanel`/`DineInPanel`, compute the pending badge count once, unify the `OpenTableDialog` submission shell, and delete dead/grouped micro-rules without changing behavior.

**Architecture:** Pure `SalesDialogState` transitions plus one sealed `SalesDialog` live in `feature/sales/ui` and drive all `SalesScreen` dialogs. A pure `deriveSessionPanelModel` in `feature/sales/rules` owns every visibility/enablement/Check Discount value consumed by thin `OrderPanel`/`DineInPanel`/`DineInHeader` renderers receiving one `OrderPanelActions` bundle. `SaleState` carries `pendingCount: Int` computed in refresh instead of a full `PendingOrder` list. `OpenTableDialogHost` owns only the Compose busy/error shell; request ids and 409 clearing stay in `DineInSessionCommands`.

**Tech Stack:** Kotlin, Jetpack Compose, JUnit4, kotlinx.coroutines, existing `SaleState`/`SessionUiState`/`ServiceSession` models.

**Spec:** `docs/superpowers/specs/2026-12-30-android-sales-ui-projection-design.md`

## Global Constraints

- minSdk 24; preserve Android 7 compatibility.
- No Google Play Services, no new dependencies, no Gradle/version/config changes, no app-id change, do not disable R8/minify.
- Never queue writes offline; table `request_id`s remain owned by `SessionSlots`/`AppCommands`; 409/4xx clears slots in `DineInSessionCommands`.
- PINs never stored/logged.
- Scope: `apps/android/**` plus this plan and the spec only; do not touch `apps/server/**`, `apps/web/**`, `apps/guest/**`, desktop, or launcher.
- Preserve business rules, money math, copy, compact layout, and existing UX; tests must prove parity, not re-pin changed behavior.
- JVM unit tests only (`:app:testDebugUnitTest`); no instrumented/Compose UI tests.
- Every task leaves the tree compiling and the narrow tests green before commit.

## Review Focus

- A dialog action in flight across a Service Session switch must not write its busy/error state onto the new session's dialog (`submitting`/`succeeded`/`failed`/`cancelled` must be identity-guarded by the captured dialog value).
- Dismiss while a submission is busy must be ignored; dismissing while `SaleState.busy` (external command) must keep existing per-dialog guards.
- `OpenTableIdle` retains its old reset rule (cleared on non-null session id, not on null); `Picker(Add)` survives session switches while `Picker(Edit)` clears.
- Takeaway/dine-in footer money branches must reproduce every old condition: post-payment vs awaiting payment, partial applied vs unpaid, estimated draft vs subtotal fallback, locked check vs multiple open checks, stranded draft discount.
- Pending badge count must exclude blank session ids exactly like `toPendingOrders` and keep the previous count when the sessions read fails.

---

### Task 1: Pending count dedup and dead helper removal

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/PendingOrders.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/PendingOrdersTest.kt`

**Interfaces:**
- Produces: `SaleState.pendingCount: Int = 0`; `SaleState.pending` removed.
- Removes: `countReadyToClose(orders: List<PendingOrder>): Int`.

- [ ] Change `SaleStoreTest.clearInMemoryStateKeepsActiveSessionId` to assert `pendingCount == 0`; add a refresh test with non-blank and blank session ids asserting `pendingCount` equals the non-blank count, and a failed-sessions-read assertion keeping the prior count (run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests '*SaleStoreTest*'`; expect failure because `pendingCount` does not exist).
- [ ] Replace `SaleState.pending` with `pendingCount`, compute it in `SaleStore` refresh as `sessions.count { it.id.isNotBlank() }`, switch `OpenPosApp` to `saleState.pendingCount`, remove `PendingOrder`/`toPendingOrders` imports from `SaleStore`, and delete `countReadyToClose` plus its test `countsOrdersReadyToClose`.
- [ ] Run `:app:testDebugUnitTest --tests '*SaleStoreTest*' --tests '*PendingOrdersTest*'` (expect PASS) and commit.

### Task 2: Group correction reason micro-rules

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CorrectionReasons.kt`
- Delete: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CancelUnit.kt`
- Delete: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/WithdrawRound.kt`

**Interfaces:**
- Same package/symbols: `ReasonOption`, `WITHDRAW_REASONS`, `WITHDRAW_REASON_OTHER`, `DEFAULT_WITHDRAW_REASON`, `WITHDRAW_NOTE_MAX_LENGTH`, `withdrawNoteLength`, `canConfirmWithdraw`, `CANCEL_UNIT_REASONS`, `CANCEL_UNIT_REASON_OTHER`, `DEFAULT_CANCEL_UNIT_REASON`, `CANCEL_UNIT_NOTE_MAX_LENGTH`, `canConfirmCancelUnit`.

- [ ] Move the two files' contents into `CorrectionReasons.kt` with one shared `ReasonOption`/`canConfirmWithReason`; delete the old files.
- [ ] Run `:app:testDebugUnitTest --tests '*WithdrawRoundTest*' --tests '*CancelUnitTest*'` (expect PASS) and commit.

### Task 3: `SessionPanelModel` projection and JVM tests

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/SessionPanelModel.kt`
- Create: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/SessionPanelModelTest.kt`

**Interfaces:**
- `deriveSessionPanelModel(state: SaleState, sendErrorRes: Int? = null, discountBusy: Boolean = false, showInlineNotice: Boolean = true): SessionPanelModel`
- `sealed interface SessionPanelModel { data class Takeaway(...); data class DineIn(...) }`
- `data class PanelAllocationRow(check: Check, allocation: Allocation, showDiscountControls: Boolean)`
- `data class PanelBillDiscountControl(visible: Boolean, current: ManualDiscount?, enabled: Boolean)`
- `data class TakeawayFooterModel`, `DraftFooterSummary`, `CheckFooterSummary`, `PanelDiscountRow`.

- [ ] Write `SessionPanelModelTest` first (failing compile/pass expectations): takeaway no-session/select-table; takeaway drafting checkout enablement blocked by warning/busy; abandon hidden/enabled/refund-blocked; check discount deductions + bill control visibility/locked/multiple checks; post-payment paid/change rows; dine-in send/collect/close visibility and enablement; send warning block; withdraw-round on send error; clear-draft/abandon-table; sent section/cancellable units; dine-in check discount and expected/owed summary branches. Run it and observe failure.
- [ ] Implement `SessionPanelModel.kt` with exact parity to current `OrderPanel.kt`/`DineInPanel.kt` conditionals; run the new test file until green.
- [ ] Commit.

### Task 4: `OrderPanelActions` + thin panels

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanelActions.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInPanel.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInHeader.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt` (call site passes model/actions; full dialog rewrite is Task 5)

**Interfaces:**
- `OrderPanelContent(model: SessionPanelModel, actions: OrderPanelActions, modifier: Modifier = Modifier)`
- `DineInPanel(model: SessionPanelModel.DineIn, actions: OrderPanelActions, modifier: Modifier = Modifier)`
- `DineInHeader(model: SessionPanelModel.DineIn, actions: OrderPanelActions, modifier: Modifier = Modifier)`

- [ ] Add `OrderPanelActions`; rewrite `OrderPanel.kt` takeaway content/footer to render `SessionPanelModel.Takeaway` fields with no panel-level rule imports; rewrite `DineInPanel.kt`/`DineInHeader.kt` to render `SessionPanelModel.DineIn`; `SalesScreen` constructs the model with `remember(state, sessionUiState.sendError, discountBusy, activePickerTarget)` and one `OrderPanelActions` instance.
- [ ] Run `:app:testDebugUnitTest --tests '*SessionPanelModelTest*' --tests '*OrderPanelFormattingTest*'` and commit.

### Task 5: Sealed `SalesDialogState` + `SalesScreen` collapse

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesDialogState.kt`
- Create: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/ui/SalesDialogStateTest.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt`

**Interfaces:**
- `SalesDialog` variants and `SalesDialogState(dialog, busy, errorRes)` plus pure transitions `open`, `submitting`, `succeeded`, `failed`, `cancelled`, `dismissed`, `resetOnSessionChange`, `visibleDialog` (see spec §4).

- [ ] Write `SalesDialogStateTest`: open resets busy/error; submit clears error and sets busy; success clears state; failure clears busy and stores error; cancel clears busy; dismiss ignored while busy; identity guard ignores stale dialog; session-switch reset preserves `Picker(Add)`, clears Edit picker/session dialogs, clears `OpenTableIdle` for non-null id and keeps for null; `visibleDialog` matches session id, `OpenTableIdle` requires null session + dine-in preferred mode, `Picker(Add)` always visible. Run and observe failure.
- [ ] Implement `SalesDialogState.kt`; rewrite `SalesScreen.kt`: one `var dialogState by remember { mutableStateOf(SalesDialogState()) }`, one `LaunchedEffect(currentSessionId)` calling `resetOnSessionChange` + `orderSheetOpen = false` + `inlineDiscountBusy = false`, one `submitDialog` helper replacing the repeated submit/error blocks, `validDialog = dialogState.visibleDialog(...)`, and dialog rendering switched on `validDialog`. `inlineDiscountBusy` may remain a separate non-dialog flag.
- [ ] Run `SalesDialogStateTest` and commit.

### Task 6: Unified `OpenTableDialogHost`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/OpenTableDialogHost.kt`
- Create: `apps/android/app/src/test/java/com/laffy/openpos/feature/tables/ui/OpenTableRequestStateTest.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt`

**Interfaces:**
- `internal data class OpenTableRequestState(submitting, errorRes)` + `submitting()`, `failed(errorRes)`, `cancelled()`, `cleared()`.
- `OpenTableDialogHost(initialTableId, tables, externalBusy, onOpenTable, onSuccess, onDismiss)`.

- [ ] Write `OpenTableRequestStateTest` (submit clears prior error; failure clears busy and stores error; cancel clears busy; clear resets both), run and observe failure.
- [ ] Implement state + host; replace `opening/openErrorRes` in `TablesScreen` and the open-table idle busy/error wiring in `SalesScreen` (rendered when `validDialog == SalesDialog.OpenTableIdle`) with `OpenTableDialogHost`.
- [ ] Run `OpenTableRequestStateTest` and commit.

### Task 7: Full Android verification and issue checklist

- [ ] `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- [ ] `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- [ ] `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- [ ] `git diff --check`
- [ ] Verify each "Done when" checkbox against code + tests; grep proofs from spec §7; `git status --short` clean after commits.
- [ ] Push, open PR (`Closes #108`), wait for green CI, squash-merge, verify issue closed.
