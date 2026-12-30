# Android Command Idempotency Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One `core/command` module owns intent-keyed UUIDv7 `request_id` reuse/reset and non-cancellable app-scope command execution across Android features, deleting all six duplicate implementations and UI-owned table ids.

**Architecture:** `AppCommands` combines an intent-keyed ticket registry (`CommandSlot`, `CommandTicket`, success/4xx/409 reset, Service Session binding) with an app-scope `run` executor. Features declare typed local slots/intents; controllers/screens/dialogs pass domain intent only.

**Tech Stack:** Kotlin 2.5, coroutines 1.11, JUnit 4, Gradle 9.6 / AGP 9.5.

**Spec:** `docs/superpowers/specs/2026-12-30-android-command-idempotency-design.md`

## Global Constraints

- Edit only `apps/android/**` and the two `docs/superpowers/` files; no server/web/guest/desktop/launcher changes.
- minSdk 24, no Play Services, no new dependencies, no Gradle/version/R8 changes.
- Never queue writes offline; preserve UUIDv7 `request_id` only across retries of identical intent; fresh on intent change or permanent 4xx/409; clear on Service Session switch; PINs never stored/logged or included in intents.
- JVM unit tests only; no Robolectric/Compose UI tests.
- Delete obsolete symbols/files completely; no shims or re-exports.

## Review Focus

1. Outcome-unknown payment retried after the active session becomes null/merged still replays the exact same `request_id` (no double charge), while commit/submit from the old session never leak into a new session.
2. A permanent 4xx/409 clears only the failing slot; unknown/5xx/IOException keeps it; a stale in-flight completion cannot clear a newer ticket for the same slot.
3. `openTable`/`setTables` reuse ids on unknown failure, mint fresh after 409, and dialogs/screens hold zero request-id state.
4. Caller cancellation (tab/dialog/Compose disposal) leaves app-scope commands running; `ShiftStore` commands also survive caller cancellation and release busy state only when the command finishes.
5. `confirm_zero` commit invalidation mints a fresh commit id and never replays the declined id.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `app/src/main/java/com/laffy/openpos/core/command/AppCommands.kt` | Create | Slots, tickets, failure classification, session binding, app-scope run |
| `app/src/test/java/com/laffy/openpos/core/command/AppCommandsTest.kt` | Create | Module tests |
| `feature/sales/rules/CheckoutIds.kt`, `DineInIds.kt` | Delete | Replaced by feature-local slots on `AppCommands` |
| `feature/sales/SaleStore.kt` | Modify | Own `commands`; replace 9 pending fields + clear helpers; bind session transitions |
| `feature/checkout/CheckoutController.kt` | Modify | Local checkout slots, `(store)` ctor, `commands.run` |
| `feature/dinein/DineInController.kt` | Modify | Local dine-in slots incl. openTable/setTables; `(store)` ctor; `commands.run`; delete RetryableRequestId |
| `feature/discount/ManualDiscountController.kt` | Modify | Local discount slots; `(store)` ctor; `commands.run`; delete RetryableRequestId |
| `feature/pending/PendingOrdersController.kt` | Modify | Close-session ticket slot; `commands.run`; delete LinkedHashMap |
| `feature/shift/rules/ShiftCommands.kt` | Modify | Delete `RetryableIntentId`; add `ShiftCommandSlots` |
| `feature/shift/ShiftStore.kt` | Modify | Inject `AppCommands`; own shift tickets; run serialized commands via `commands.run` |
| `feature/shift/ui/{OpenShift,CashMovement,CashCount,QrObservation,CloseShift}Dialog.kt` | Modify | Drop RetryableIntentId/requestId; call store intent-only methods |
| `feature/tables/ui/OpenTableDialog.kt`, `feature/dinein/ui/ChangeTablesDialog.kt` | Modify | Drop requestId & requestIdResetKey; intent-only callbacks |
| `feature/tables/ui/TablesScreen.kt`, `feature/sales/ui/SalesScreen.kt` | Modify | Drop reset counters/409 increments & requestId plumbing |
| `app/OpenPosApp.kt`, `app/AppContainer.kt` | Modify | Intent-only openTable; pass `AppCommands`/store wiring |
| `app/src/test/.../CheckoutIdsTest.kt`, `DineInIdsTest.kt` | Delete | Obsolete helper tests |
| `app/src/test/.../ShiftCommandsTest.kt`, controller/store/shift tests | Modify | Migrate constructors/assertions; add required coverage |

---

### Task 1: `core/command/AppCommands`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/core/command/AppCommands.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/command/AppCommandsTest.kt`

**Interfaces:**
- Produces `CommandSlot<K>(name, sessionScoped = true)`, `CommandTicket<K>` (`requestId`), `CommandFailureKind`, `classifyCommandFailure`, `AppCommands(scope, newId = ::newRequestId)` with `request/succeed/fail/clear/freshId/bindServiceSession/clearAll/run`.

- [ ] **Step 1: Write failing `AppCommandsTest`**
  - reuse identical intent, mint on intent change, succeed clears, fail clears 4xx/409 and keeps null/500/IOException; stale ticket completion does not clear newer ticket.
  - `bindServiceSession` clears session-scoped slots and keeps `sessionScoped=false`.
  - `run` keeps block running when caller cancelled (gate via `CompletableDeferred`) and propagates `CancellationException` to caller; dead scope propagates cancellation.
- [ ] **Step 2: Run `:app:testDebugUnitTest --tests "*AppCommandsTest"` and confirm RED**
- [ ] **Step 3: Implement `AppCommands.kt` per spec §3.1**
- [ ] **Step 4: Run `AppCommandsTest` and confirm GREEN**
- [ ] **Step 5: Commit**

### Task 2: `SaleStore` pending ids → slots

**Files:**
- Modify: `feature/sales/SaleStore.kt`
- Test: `feature/sales/SaleStoreTest.kt`

**Interfaces:**
- Produces `val commands: AppCommands` on `SaleStore`; `SaleStore` ctor unchanged `(api, prefs, scope, newId)`.

- [ ] **Step 1: Replace the 9 `@Volatile` pending-ID fields and `clearPendingOrderIds*` with `SaleSlots` (start/orderNote/abandon/close) + tickets.**
- [ ] **Step 2: Replace one-off `newId()` calls with `commands.freshId()`; bind session at every active-session transition (`init`, `open`, `openMergedSurvivor`, `hold`, `dropActivePointer`, `clearInMemoryState`, `advanceFollowPointer`, start success, refresh completion, `applySession`).**
- [ ] **Step 3: Run `SaleStoreTest`; update assertions only where behavior changed per spec; commit.**

### Task 3: Checkout multi-step slots

**Files:**
- Delete: `feature/sales/rules/CheckoutIds.kt`, `CheckoutIdsTest.kt`
- Modify: `feature/checkout/CheckoutController.kt`, `CheckoutControllerTest.kt`

**Interfaces:**
- Produces `CheckoutController(store: SaleStore)`; `PayPayload` top-level in `CheckoutController.kt`.

- [ ] **Step 1: Move `PayPayload`; declare `CommitIntent(sessionId, confirmZero)`, `SubmitIntent(sessionId)`, `commit`/`submit` slots (session-scoped) and `pay` slot (`PayPayload`, `sessionScoped=false`).**
- [ ] **Step 2: Convert commit/pay/submit flows to tickets; `confirm_zero` uses `confirmZero=true` intent; success clears; `fail` handles 4xx; remove `pendingIdsReset`/`flushPendingIdsReset`; keep unknown-outcome pay recovery across session null/merge.**
- [ ] **Step 3: Replace 5 launch/join blocks with `store.commands.run`; background collectors use `store.commands.scope`.**
- [ ] **Step 4: Run `CheckoutControllerTest` (all tests including unknown-outcome session-change retry) and commit.**

### Task 4: Dine-in slots + table intent ownership

**Files:**
- Delete: `feature/sales/rules/DineInIds.kt`, `DineInIdsTest.kt`
- Modify: `feature/dinein/DineInController.kt`, `feature/tables/ui/OpenTableDialog.kt`, `feature/dinein/ui/ChangeTablesDialog.kt`, `feature/tables/ui/TablesScreen.kt`, `feature/sales/ui/SalesScreen.kt`, `app/OpenPosApp.kt`, `DineInControllerTest.kt`

**Interfaces:**
- Produces `DineInController(store: SaleStore)`, `openTable(tableIds: List<String>)`, `setTables(sessionId: String, tableIds: List<String>)`; dialogs `onConfirm(List<String>)` / `onSave(List<String>)`; screens/`OpenPosApp` intent-only callbacks.

- [ ] **Step 1: Declare dine-in slots/intents per spec §3.2; migrate sendToBar/clearDraft/merge/withdraw/cancelUnit/openTable/setTables to tickets + `commands.run`; delete private `RetryableRequestId`.**
- [ ] **Step 2: Remove requestId props/counters/409 key bumps from dialogs, screens, `SalesActions`, `OpenPosApp`.**
- [ ] **Step 3: Add table intent tests: unknown failure reuses id; 409/4xx mints fresh; selection change mints fresh. Run `DineInControllerTest` and commit.**

### Task 5: Manual discount slots

**Files:**
- Modify: `feature/discount/ManualDiscountController.kt`, `ManualDiscountControllerTest.kt`

- [ ] **Step 1: Declare apply/remove slots/intents; convert 3 launch/join blocks to `commands.run`; delete private `RetryableRequestId`; session switch clears via store binding.**
- [ ] **Step 2: Run `ManualDiscountControllerTest`; update/add assertions; commit.**

### Task 6: Pending orders close slot

**Files:**
- Modify: `feature/pending/PendingOrdersController.kt`, `PendingOrdersControllerTest.kt`

- [ ] **Step 1: Create `AppCommands(scope, newId)`; replace `closeRequestIds` map with close-session slot keyed by sessionId (`sessionScoped=false`); `fulfillUnits` uses `freshId()`; both commands run via `commands.run`; `reset` clears slot.**
- [ ] **Step 2: Run `PendingOrdersControllerTest`; keep existing async assertions; verify `closeSessionOnAlreadyCancelledScopeDoesNotLeakClosingState` with `CancellationException` propagation; commit.**

### Task 7: Shift store/dialogs migration

**Files:**
- Modify: `feature/shift/rules/ShiftCommands.kt`, `feature/shift/ShiftStore.kt`, five shift dialogs, `ShiftStoreTest.kt`, `ShiftCommandsTest.kt`, `AppContainer.kt`

- [ ] **Step 1: Delete `RetryableIntentId`; add `ShiftCommandSlots` (ints, `sessionScoped=false`).**
- [ ] **Step 2: Add `commands: AppCommands` to `ShiftStore`; intent-only command signatures (drop requestId; typed `CashMovementMethod`/`CashMovementReason` or intent); wrap serialized command in `commands.run`; request/succeed/fail tickets inside lock; `reset` clears shift slots.**
- [ ] **Step 3: Migrate 5 dialogs to intent-only store calls; remove id state/reset.**
- [ ] **Step 4: Update `ShiftStoreTest` (app-scope cancellation keeps command running and busy until release; id reuse/freshness) and `ShiftCommandsTest` (drop RetryableIntentId test; keep normalization/no-PIN).**
- [ ] **Step 5: Wire `AppContainer` (`saleStore.commands` to `ShiftStore`), run shift tests, commit.**

### Task 8: Cleanup, docs, full verification

- [ ] **Step 1: Update `apps/android/AGENTS.md` only if module layout text is stale (core/command description); update `git grep` proof.**
- [ ] **Step 2: Run `:app:testDebugUnitTest`, `:app:assembleDebug`, `:app:lintDebug`, `git diff --check` after last edit.**
- [ ] **Step 3: Verify every "Done when" checkbox; commit spec/plan/implementation; push; open PR with `Closes #104`; watch CI; squash merge when green; verify issue closed and report.**
