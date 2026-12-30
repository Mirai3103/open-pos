# Android Command Idempotency and App-Scope Execution Design

Date: 2026-12-30
Status: implemented
Issue: #104

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

The Android client must preserve a UUIDv7 `request_id` only across retries of the
same logical intent, mint a fresh id when the intent changes or the server
permanently rejects it (4xx/409), and clear ids when the active Service Session
changes (`CONTEXT.md`: Supported POS Client; never queue writes offline).
In-flight writes must survive tab/dialog/Compose disposal by running on the
application scope, while caller cancellation still behaves like cancellation.

At HEAD (`00f21384`), this policy was implemented six different ways:

- `feature/dinein/DineInController.kt` and
  `feature/discount/ManualDiscountController.kt` each carry a private,
  character-for-character identical `RetryableRequestId`.
- `feature/shift/rules/ShiftCommands.kt` carries a third intent-keyed copy,
  `RetryableIntentId<K>`, instantiated with `remember` in five shift dialogs.
- `feature/sales/rules/CheckoutIds.kt` and `DineInIds.kt` overlap; the payment
  half of `DineInIds.kt` (`PayRequestState`, `nextPayRequestId`, `DineInPayState`,
  `payForCheck`, `payId`, `finishPayment`) has zero production callers.
- `feature/sales/SaleStore.kt` keeps nine `@Volatile` pending-id fields and a
  field-by-field clear routine; `feature/pending/PendingOrdersController.kt`
  keeps a `LinkedHashMap<String, String>` of close request ids.
- `OpenTableDialog` and `ChangeTablesDialog` (the latter lives at
  `feature/dinein/ui/ChangeTablesDialog.kt`, not `feature/tables/ui/`) mint
  `newRequestId()` in Compose `remember`; `TablesScreen` and `SalesScreen`
  bump `requestIdResetKey` counters on HTTP 409.
- The `val job = scope.launch { ... }; job.join()` non-cancellable pattern is
  repeated 14 times across `CheckoutController` (5), `DineInController` (4),
  `ManualDiscountController` (3), and `PendingOrdersController` (2), and is
  absent in `ShiftStore`, whose dialog submits run on the Compose scope.

## 2. Goals, Non-goals, Constraints

### Goals

1. One `core/command` module owns intent-keyed request-id reuse, success/failure
   reset rules, Service Session switch clearing, and app-scope command execution.
2. Delete both private `RetryableRequestId` copies, `RetryableIntentId` and its
   five dialog instances, the nine `@Volatile` pending-ID fields in `SaleStore`,
   the dead payment helpers in `DineInIds.kt`, and `CheckoutIds.kt`/`DineInIds.kt`.
3. Move `openTable`/`setTables` intent ownership out of Compose dialogs into
   `DineInController`; dialogs pass domain intent only.
4. Shift command request ids and app-scope execution live in `ShiftStore`; the
   five shift dialogs stop owning ids and survive composition disposal.
5. Keep the double-charge safety net for an outcome-unknown payment across a
   Service Session pointer change (existing `CheckoutControllerTest`).

### Non-goals

- No concurrency/state gates (#107), Sales Session consolidation (#105), Sales
  Shift orchestration (#103), or app coordinator (#106).
- No UI layout/copy changes beyond removing request-id props/counters.
- No `core/network` semantic changes, new dependencies, Gradle/version changes,
  or server/web/guest/desktop/launcher edits.

### Constraints

- `apps/android/AGENTS.md` is binding: minSdk 24, no Play Services, no new
  dependencies, no offline write queue, PINs never stored/logged, JVM unit tests
  only.
- `CONTEXT.md`: retries only cover idempotent requests carrying a preserved
  UUIDv7 `request_id`; fresh mint on intent change or permanent 4xx/409.
- Scope is `apps/android/**` plus the two `docs/superpowers/` files.

## 3. Decisions and Approaches

### 3.1 Module shape **[call]**

`core/command/AppCommands.kt` exports one deep runtime:

```kotlin
class CommandSlot<K : Any>(val name: String, val sessionScoped: Boolean = true)
class CommandTicket<K : Any> // slot, intent, requestId
enum class CommandFailureKind { Retryable, Permanent }
fun classifyCommandFailure(error: Throwable): CommandFailureKind
class AppCommands(val scope: CoroutineScope, newId: () -> String = ::newRequestId) {
    fun <K : Any> request(slot: CommandSlot<K>, intent: K): CommandTicket<K>
    fun <K : Any> succeed(ticket: CommandTicket<K>)
    fun <K : Any> fail(ticket: CommandTicket<K>, error: Throwable)
    fun <K : Any> clear(slot: CommandSlot<K>)
    fun freshId(): String
    fun bindServiceSession(sessionId: String?)
    fun clearAll()
    suspend fun <T> run(block: suspend () -> T): T
}
```

- `request` reuses the slot's id only while the stored intent equals the new
  intent; any change mints fresh. Intents are data classes/values that never
  contain PINs (`CashMovementIntent` already excludes the Manager PIN).
- `succeed(ticket)` forgets the slot when the ticket is still current;
  `fail(ticket, error)` forgets it only for a permanent failure.
- `classifyCommandFailure`: `PosApiException` with `statusCode in 400..499`
  (including 409) is `Permanent`; `PosApiException` with null or 5xx/gateway
  status and other `IOException`s are `Retryable`; everything else is
  `Permanent`. This keeps a 500/network retry on the same id (existing DineIn
  and Checkout tests) and mints fresh after any 4xx.
- `bindServiceSession(sessionId)` forgets every `sessionScoped` slot whenever
  the active Service Session changes (open/switch/merge/close/sign-out).
  `SaleStore` calls it from the authoritative session transitions.
  **[call]** Session-independent slots opt out with `sessionScoped = false`:
  checkout payment (recovery keyed by immutable Check/Payment payload — see
  3.3), pending close (keyed by target session id), and all shift commands
  (keyed by shift id).
- `run(block)` launches on the injected app scope and awaits a result in the
  caller. Caller cancellation cancels only the await (the app-scope block keeps
  running); `CancellationException` still propagates to the caller. A dead app
  scope propagates `CancellationException` and releases caller-owned locks via
  `finally`.
- `SaleStore` keeps its constructor `(api, prefs, scope, newId)` and owns
  `val commands: AppCommands`; checkout/dine-in/discount controllers use
  `store.commands` so all sales features share one registry and session
  binding. `ShiftStore` and `PendingOrdersController` receive or construct an
  `AppCommands` backed by the same container scope (shift slots shared through
  `saleStore.commands` in `AppContainer`).

### 3.2 Checkout and dine-in multi-step slots **[call]**

`CheckoutIds.kt` and `DineInIds.kt` are deleted; no shared
`core/command` knowledge of checkout phases. Each feature declares typed slots
and intent data classes locally:

- `CheckoutController`: `commit` (`CommitIntent(sessionId, confirmZero)`),
  `submit` (`SubmitIntent(sessionId)`), `pay` (`PayPayload`, `sessionScoped =
  false`; `PayPayload` moves from `CheckoutIds.kt` to `CheckoutController.kt`).
  `confirm_zero` invalidation falls out of the `confirmZero` flag in the commit
  intent; `paymentDone` clears pay (+ commit); `submitDone` clears submit.
- `DineInController`: `commit` (`SendCommitIntent(sessionId, confirmZero)`),
  `submit` (`SendSubmitIntent(sessionId)`), `clearDraft` (`sessionId`),
  `merge` (`MergeIntent(absorbedSessionId, intoSessionId)`), `withdraw`
  (`WithdrawIntent(sessionId, reason, note)`), `cancelUnit`
  (`CancelUnitIntent(sessionId, unitId, reason, trimmedNote)`), `openTable`
  (`OpenTableIntent(tableIds.sorted())`), `setTables`
  (`SetTablesIntent(sessionId, tableIds.sorted())`). Commit success clears
  commit and submit (matching old `commitDone`); withdraw success clears its
  slot plus commit/submit; zero-unconfirmed clears commit/submit and prompts.
- `ManualDiscountController`: `apply`
  (`DiscountApplyIntent(target, kind.wireValue, value, reason, confirmZero)`)
  and `remove` (`ManualDiscountTarget`); success clears both slots, dismiss
  clears apply, failure delegates to `fail(ticket, error)`.
- `PendingOrdersController`: close slot keyed by target session id
  (`sessionScoped = false`), `freshId()` for fulfill batches.

### 3.3 Payment recovery across Service Session pointer change **[call]**

`CheckoutControllerTest.payRequestIdIsPreservedAcrossRetryWhenSessionChangesToNullOrMergedWhileOutcomeUnknown`
must keep passing: an outcome-unknown payment retried after the active session
drops to null or merges must replay the same `request_id` to avoid double
charging. Therefore the pay slot is `sessionScoped = false` and keyed by the
immutable `PayPayload` (`method`, `checkId`, `appliedVnd`, `tenderedVnd`), which
is identical across that retry. Commit/submit slots remain session-scoped and
carry `sessionId`. When checkout closes/resets/next-customers or a payment
settles, pay/commit slots are cleared explicitly.

### 3.4 Session switch rule in `SaleStore` **[call]**

`SaleStore` initializes `commands.bindServiceSession(prefs.activeSessionId)`
and calls it at every authoritative active-session transition: `open`,
`openMergedSurvivor`, `hold`, `dropActivePointer`, `clearInMemoryState`
(also `clearAll`), refreshed merged/dropped pointers, `advanceFollowPointer`,
successful session start, and `applySession` / refresh completion. The nine
`@Volatile` pending-ID fields and `clearPendingOrderIds*` helpers are deleted;
`StartSessionIntent(mode)`, `OrderNoteIntent(sessionId, trimmedNote)`, and
`AbandonIntent(sessionId, reason)` keep prior intent semantics, and close uses a
`sessionId` slot.

### 3.5 Dialog boundary **[call]**

- `OpenTableDialog` takes `onConfirm: (List<String>) -> Unit` and no
  `requestIdResetKey`; `ChangeTablesDialog` takes `onSave: (List<String>) -> Unit`
  and no `requestIdResetKey`; `TablesScreen`/`SalesScreen` drop their reset
  counters and 409 increments. `DineInController.openTable(tableIds)` and
  `setTables(sessionId, tableIds)` own the tickets: a 409/4xx clears so the
  dialog's next tap mints fresh; an unknown failure keeps the same ticket.
- Shift dialogs call `ShiftStore` methods without request-id arguments.
  `ShiftStore` builds the existing `*Intent` values internally, runs the whole
  serialized command on `commands.run`, clears the slot on success, and applies
  `fail(ticket, error)` on failure. `RetryableIntentId` is deleted;
  `ShiftCommandSlots` replaces it in `ShiftCommands.kt`.

### 3.6 Controllers **[call]**

`CheckoutController`, `DineInController`, and `ManualDiscountController` drop
their `scope`/`ids`/`newId` parameters and take `(store: SaleStore)`; background
collectors/recovery launches use `store.commands.scope`. All 14 launch/join
blocks become `commands.run { ... }`, returning values directly instead of via
captured mutable outcome variables.

## 4. Files

Created:

- `core/command/AppCommands.kt` — runtime above.
- `app/src/test/java/com/laffy/openpos/core/command/AppCommandsTest.kt` —
  module behavior tests.
- `docs/superpowers/specs/2026-12-30-android-command-idempotency-design.md`
- `docs/superpowers/plans/2026-12-30-android-command-idempotency.md`

Deleted:

- `feature/sales/rules/CheckoutIds.kt`
- `feature/sales/rules/DineInIds.kt`
- `app/src/test/.../CheckoutIdsTest.kt`
- `app/src/test/.../DineInIdsTest.kt`

Modified (production): `SaleStore.kt`, `CheckoutController.kt`,
`DineInController.kt`, `ManualDiscountController.kt`,
`PendingOrdersController.kt`, `ShiftStore.kt`, `ShiftCommands.kt`, five shift
dialogs (`OpenShiftDialog`, `CashMovementDialog`, `CashCountDialog`,
`QrObservationDialog`, `CloseShiftDialog`), `OpenTableDialog.kt`,
`ChangeTablesDialog.kt`, `TablesScreen.kt`, `SalesScreen.kt`, `OpenPosApp.kt`,
`AppContainer.kt`.

Modified (tests): `ShiftCommandsTest`, controller/store tests whose constructor
or assertion contract changed, `ShiftStoreTest`.

## 5. Test Strategy

- `AppCommandsTest`: identical intent reuses; intent change mints; `succeed`
  clears; `fail` keeps on null/5xx/IOException and clears on 4xx/409;
  `bindServiceSession` clears session-scoped slots but keeps session-independent
  ones; `run` completes on app scope when caller is cancelled and propagates
  `CancellationException`; dead app scope releases `finally`/propagates.
- Controller tests: existing id-reuse tests stay; add automatic table
  intent tests (`openTable`/`setTables` reuse on unknown failure, fresh mint on
  409/4xx and intent change), checkout multi-step slots + `confirm_zero`
  invalidation, session switch clearing.
- `ShiftStoreTest`: commands run on app scope across caller cancellation;
  intent-keyed id reuse/freshness; `ShiftCommandsTest` keeps intent
  normalization/no-PIN checks and drops `RetryableIntentId` test.

## 6. Verification

- `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- `git diff --check`
- Grep proof of Done-when: no `RetryableRequestId`, `RetryableIntentId`,
  `CheckoutIds`, `DineInIds`, `@Volatile` pending-id fields,
  `requestIdResetKey`, or `newRequestId()` in dialogs/screens.
