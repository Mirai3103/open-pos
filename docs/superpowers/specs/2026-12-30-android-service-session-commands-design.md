# Android Service Session Commands Consolidation Design

Date: 2026-12-30
Status: implemented
Issue: #105

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

Service Session mutations are fragmented across five peer modules (~3,700 lines) that
reach across each other's seams, keep four overlapping busy locks, duplicate the
`DISCOUNT_ZERO_UNCONFIRMED` state machine three times, and close sessions through two
incompatible paths. At HEAD (`8cf7bdc1`, after #109/#104/#107):

- `feature/dinein/DineInController.kt` imports
  `CheckoutController.COMMIT_FAILURE_CODES` and `SUBMIT_ALREADY_DONE_CODES`
  (`DineInController.kt:11`); `CheckoutController.kt` carries the only copies of those
  sets plus `isZeroUnconfirmed`.
- Three zero-bill state machines: `ManualDiscountController.pendingZeroConfirm` +
  `zeroConfirmErrorRes`, `DineInController.pendingZeroConfirmVnd`, and
  `CheckoutController.pendingZeroConfirmVnd` + `pendingZeroMode`, each with its own
  prompt handling and retry rules.
- Four busy locks/watchers: `SaleStore`'s `CommandGate` busy flag,
  `CheckoutController.inFlight`, `DineInController.inFlight`, and
  `ManualDiscountController.inFlight`; each controller also collects `store.state` to
  clear its own session-scoped UI flags. `PendingOrdersController` adds a fifth
  close lock and a private `AppCommands` instance.
- `SaleStore` still owns draft editing, switch-mode, abandon, order note, and close
  mutations in addition to its projection/refresh role.
- `PendingOrdersController.closeSession` calls `PosApi.close` outside
  `SaleStore`'s serialized command gate and patches the active pointer through
  `SaleStore.markSessionClosed`, which sets `selfClosedSessionId` so delayed rereads
  do not show `sale_order_gone`.
- Controllers manually write back projections and notices (`applySession`,
  `openMergedSurvivor`, `showNotice`, `dismissNotice`, `refreshTablesAndSessions`).

The goal is one deep Service Session module that owns every Service Session mutation,
the single busy state, and the unified zero-bill confirmation gate, while
`CheckoutController` narrows to Payment dialog state (tender, offline VietQR snapshot,
`Collecting` -> `Paid`) and `PendingOrdersController` delegates closing to the shared
serialized path. Observable state, error mapping, request-id preservation, and
user-visible copy must not change.

## 2. Goals, Non-goals, Constraints

### Goals

1. One public `ServiceSessionCommands` facade owns all Service Session mutations:
   draft editing, order note, start/switch/abandon, dine-in send-to-bar / tables /
   merge / withdraw / cancel, manual line and bill discounts, checkout commit / pay /
   submit, and session close. Callers interact only through this facade; focused
   internal collaborators keep every file around or below ~500-600 lines.
2. One busy state: `SaleState.busy` is set by the shared `CommandGate` for every
   Service Session command (including close from `Đơn chờ`). The three controller
   `inFlight` flags and their duplicate state projections disappear.
3. One zero-bill gate: one module-owned pending confirmation (`SessionUiState.zeroConfirm`
   + `zeroConfirmErrorRes`) covers manual discounts, dine-in send-to-bar, and checkout
   commit, with one confirm/dismiss callback pair rendered by the UI.
4. One close path: `ServiceSessionCommands.close()` and
   `ServiceSessionCommands.closeSession(sessionId)` share the same gated command and
   active-pointer cleanup; `selfClosedSessionId` and `markSessionClosed` are deleted.
5. Zero cross-imports between `DineInController`, `CheckoutController`, and
   `ManualDiscountController`: `DineInController` and `ManualDiscountController` are
   deleted; their commands/types move to the module (domain target/outcome types stay
   in `feature/discount`).
6. `CheckoutController` drops commit/submit/payment API calls, request-id slots, zero
   state, and its `inFlight` flag; it keeps Payment dialog state and calls the module's
   internal checkout command scope for API steps.
7. JVM tests exercise cross-action flows through the single session seam, including
   100% manual discount -> send to bar -> close from Pending Orders, zero-confirm
   retry for all three surfaces, session-switch reset, single-flight busy lock, and
   merge/abandon/close paths.

### Non-goals

- No UI layout/redesign of `SalesScreen`/`OrderPanel` projections or dialog sprawl
  (#108); only state/callback signature updates needed by the unified state.
- No `feature/shift/**` changes (#103), no `feature/shift` behavior changes.
- No server/web/guest/desktop/launcher edits, no Gradle/dependency changes, no new
  dependencies.
- No change to zero-bill/discount eligibility, money math, tax, permissions, or
  error-message copy; no change to `PosApi`/`AppPrefs` semantics.
- No change to offline behavior (writes are never queued offline), request-id
  idempotency rules, or PIN storage rules.

### Constraints

- `apps/android/AGENTS.md`: minSdk 24, no Play Services, no new dependencies, PINs
  never stored/logged, JVM unit tests only (`testDebugUnitTest`), no instrumented tests.
- `CONTEXT.md`: never queue writes offline; preserve a UUIDv7 `request_id` only
  across retries of the identical intent; server is authoritative; PINs transient.
- `core/command` (`AppCommands`, `CommandSlot`, `CommandTicket`), `core/state`
  (`CommandGate`, `RefreshGate`, `readCatching`), narrow `PosApi` seams, and
  `ServerErrorCodes`/`WireStates` constants are reused, not duplicated.
- Scope is `apps/android/**` plus this spec and its plan.

## 3. Decisions and Approaches

### 3.1 Module shape and ownership **[call]**

`feature/sales/session/ServiceSessionCommands.kt` is the one public interface.
`SaleStore` becomes the server-projection and refresh store (menu/shift/tables/store
profile/sessions, active-session pointer, follow-merge tracking, notices) and exposes
internal projection helpers plus one shared gated command runner. The module owns
commands, request-id slots, the unified `SessionUiState`, and the zero-bill gate.

Internal decomposition (all package-private/`internal` to the module, target <= ~500
lines each):

- `ServiceSessionCommands.kt` - public facade, unified zero confirm dispatch,
  session-lifecycle delegates (`open`/`hold`/`applySession`), one session-switch
  watcher.
- `SessionRuntime.kt` - `SessionRuntime` (`command` in caller scope, `appCommand` on
  the app scope) and `SessionCommandScope` (single-flight scope with `call` that
  performs error reread semantics, projection application, and current-session checks).
- `SessionUiController.kt` - `SessionUiState`, `ZeroConfirmPrompt`,
  `ZeroConfirmKind`, and the thread-safe pending-zero holder + confirm/dismiss
  dispatcher; exposes `sendError`, `zeroConfirm`, `zeroConfirmErrorRes`.
- `DraftSessionCommands.kt` - add/edit/quantity/remove line, order note, start session,
  merge retry, switch mode, abandon.
- `DineInSessionCommands.kt` - send-to-bar (commit + submit), zero-confirm send,
  open/set tables, clear draft, abandon table, merge, withdraw round, cancel unit.
- `ManualDiscountCommands.kt` - apply/remove manual discounts and the confirmed-zero
  retry state transitions.
- `SessionCloser.kt` - shared `close` command used by the sales panel and
  `PendingOrdersController`.
- `CheckoutSessionCommands.kt` - checkout `commit`, `pay`, `submit` slots/API steps
  exposed to `CheckoutController` through an internal scope; no dialog state.

Alternatives rejected:

- Keep `DineInController`/`ManualDiscountController` as thin facades over the module:
  leaves three public states and three caller surfaces, and the issue explicitly asks
  for one interface and one busy/zero state.
- Move the whole projection store into the module (rename `SaleStore`): unnecessary
  churn across read-only UI and refresh tests; the issue scopes `SaleStore` changes to
  mutation consolidation.
- One giant module file: violates the ~500-600 line split constraint.

### 3.2 Single-flight busy state **[call]**

`SaleState.busy` remains the single busy state and is driven only by
`CommandGate.runCommand` (acquire -> `busy = true`, release -> `busy = false`). Every
module action runs its **whole logical flow** in one gate command:
`commit` + `submit` for send-to-bar, `commit` + `pay` + `submit` for checkout,
and close from either surface. The removed controller `inFlight` flags existed to
serialize multi-step flows; a single gate acquisition now does that while keeping
deferred-refresh draining and stale-read protection from #107.

Actions that previously ran on the app scope (`DineInController`,
`ManualDiscountController`, `CheckoutController`, `PendingOrdersController`) keep that
behavior through `SessionRuntime.appCommand` (`commands.run { gate command }`);
actions moved from `SaleStore` (`addItem`, `editLine`, `setQuantity`, `removeLine`,
`setOrderNote`, `switchMode`, `abandon`) keep caller-scope `SessionRuntime.command` so
existing cancellation semantics and tests (`cancellationDuringRereadUnwedgesStore`)
are preserved. Close uses `appCommand` for uniform write survival.

Busy input from `PendingOrdersController.fulfillUnits` is deliberately separate: it
is a Preparation Unit counter-fulfillment collaborator with its own per-unit ref
counts, not a Service Session mutation.

### 3.3 Unified `DISCOUNT_ZERO_UNCONFIRMED` gate **[call]**

The module holds one `PendingZero` (kind, sessionId, amount, suspend confirm handler,
dismiss handler) and publishes:

```kotlin
enum class ZeroConfirmKind { MANUAL_DISCOUNT, DINE_IN_SEND, CHECKOUT }
data class ZeroConfirmPrompt(val kind: ZeroConfirmKind, val amountVnd: Long)
data class SessionUiState(
    @StringRes val sendError: Int? = null,
    val zeroConfirm: ZeroConfirmPrompt? = null,
    @StringRes val zeroConfirmErrorRes: Int? = null,
)
```

- Every surface detects `409 DISCOUNT_ZERO_UNCONFIRMED` with the same helper (configured
  code + `confirmZero == false`), computes the amount with the existing
  `zeroConfirmDiscountAmountVnd`/`zeroConfirmCheckForItem` rules, and registers a
  `PendingZero` with its continuation.
- Manual discount: confirm retries with `confirmZero=true`; a retryable failure keeps
  the prompt and sets `zeroConfirmErrorRes` (same confirmed request id reused); a
  permanent failure clears the prompt and shows the notice; dismiss clears the apply
  slot and prompt.
- Dine-in send: confirm retries with `confirmZero=true` (commit slot cleared first, so
  a fresh commit id); the prompt is cleared inside the command; retryable/permanent
  failures use the existing `sendError`/notice classification.
- Checkout: confirm re-enters the checkout flow with `confirmZero=true` and the saved
  mode (`Cash(tenderedVnd)` or `PrepareQr`); the prompt is cleared at the start of the
  confirmed command; failures go through the existing checkout message handling. The
  last local `pendingZeroMode` is cleared on session switch/total change/reset.
- Session switch (active session id change) clears the prompt, `zeroConfirmErrorRes`,
  and `sendError` from the single module-level watcher (`store.state` session id).
- UI renders one `ZeroDiscountConfirmDialog` pair of callbacks in `SalesScreen` for
  manual/send prompts and in `OpenPosApp` for checkout prompts, wired to
  `confirmZero()`/`dismissZero()`.

### 3.4 Shared close path **[call]**

`PendingOrdersController` remains a Preparation Unit counter-fulfillment collaborator
and delegates `closeSession` to `ServiceSessionCommands.closeSession(sessionId)`; it
keeps its epoch-guarded notices and callbacks for feature refresh and session refresh.
`ServiceSessionCommands.close()` (sales panel) and `closeSession()` share
`SessionCloser.closeInternal(sessionId)`:

- One `CommandSlot<String>("session.close", sessionScoped = false)` keyed by target
  session id, requested through `AppCommands` (retryable failures keep the id, 4xx
  clears).
- Executed through the shared gate with `suppressGoneFor = sessionId`.
- On success: clear the active pointer without a gone notice (`showGoneNotice = false`,
  `clearNotice = true`) if the closed session is active; `PendingOrdersController`
  then sets its success notice and refreshes sessions (its existing UX/epoch guards).
- On `404 SERVICE_SESSION_NOT_FOUND` or `409 SERVICE_SESSION_ALREADY_CLOSED`: drop the
  active pointer without a gone notice; pending shows its error notice, sales panel
  reports the error notice except for session-not-found.
- `SaleStore.selfClosedSessionId` and `SaleStore.markSessionClosed` are deleted.
  The per-command `suppressGoneFor` argument replaces the shared mutable patch: a
  close/re-abandon reread that observes its own target gone passes the id into
  `applyActiveIfMatches`/`rereadActiveSessionReturning`/`followMergedSession`, so no
  stale field can race another command or double tap. Because close holds the gate,
  a deferred refresh drains only after the pointer has been cleared.

### 3.5 Narrowed `CheckoutController` **[call]**

`CheckoutController(store, sessionCommands)` keeps `CheckoutState.Collecting` /
`Paid`, cash tender, offline VietQR snapshots/stale checks, outage/recovery handling,
partial payments, submit status, and messages. It drops:

- `inFlight` (the module gate is the single lock),
- `pendingZeroConfirmVnd` and `pendingZeroMode` prompt fields exposed to UI (only the
  local continuation mode remains),
- commit/submit/payment request-id slots and API calls (moved to
  `CheckoutSessionCommands`).

Commit/pay/submit run inside one `checkoutFlow` gate acquisition so the Payment dialog
remains single-flight across its multi-step flow. `Collecting.working` is removed from
the state; `PaymentDialog` receives `busy = saleState.busy` and
`zeroPending = sessionUiState.zeroConfirm != null`. Checkout's existing
`store.state` collector remains solely to sync the Payment dialog projection
(totals/QR/recovery/session close); it no longer owns a zero-bill state machine or
busy lock.

### 3.6 UI wiring **[call]**

- `OpenPosApp` collects `sessionCommands.uiState`; removes `dineInState` and
  `manualDiscountState`; passes `SessionUiState` to `SalesScreen`/`OrderPanel` and
  `saleState.busy` to `PaymentDialog`/`TablesScreen`.
- `SalesActions` replaces the four separate zero-confirm callbacks with
  `onConfirmZero`/`onDismissZero`; `SalesScreen` renders the single zero dialog for
  non-checkout prompts. Copy and dialog content are unchanged.
- `DineInPanel`/`OrderPanelContent` take `SessionUiState` (sendError + busy comes from
  `SaleState.busy`).
- `TablesScreen` busy is `saleState.busy`.
- `AppContainer` constructs `ServiceSessionCommands(saleStore)`, wires
  `CheckoutController(store, sessionCommands)` and
  `PendingOrdersController(api, sessionCommands, ...)`, and resets
  `sessionCommands` on sign-out.

## 4. Interface

```kotlin
package com.laffy.openpos.feature.sales.session

enum class ZeroConfirmKind { MANUAL_DISCOUNT, DINE_IN_SEND, CHECKOUT }

data class ZeroConfirmPrompt(val kind: ZeroConfirmKind, val amountVnd: Long)

data class SessionUiState(
    @StringRes val sendError: Int? = null,
    val zeroConfirm: ZeroConfirmPrompt? = null,
    @StringRes val zeroConfirmErrorRes: Int? = null,
)

class ServiceSessionCommands(store: SaleStore) {
    val uiState: StateFlow<SessionUiState>

    fun open(sessionId: String)
    fun hold()
    fun applySession(session: ServiceSession)
    fun clearSendError()
    fun reset()

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean
    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean
    suspend fun setQuantity(line: DraftItem, quantity: Int): Boolean
    suspend fun removeLine(line: DraftItem): Boolean
    suspend fun setOrderNote(note: String): Result<ServiceSession>
    suspend fun switchMode(mode: ServiceMode): Boolean
    suspend fun abandon(reason: String = WireValues.ABANDON_REASON_CUSTOMER_REQUEST): Boolean

    suspend fun sendToBar(): Boolean
    suspend fun openTable(tableIds: List<String>): Result<ServiceSession>
    suspend fun setTables(sessionId: String, tableIds: List<String>): Result<ServiceSession>
    suspend fun clearDraft(): Boolean
    suspend fun abandonTable(): Boolean
    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession>
    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession>
    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit>

    suspend fun applyDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): ManualDiscountOutcome
    suspend fun removeDiscount(target: ManualDiscountTarget): Result<ServiceSession>

    suspend fun close(): CompletedSale?
    suspend fun closeSession(sessionId: String): Result<CompletedSale>?

    suspend fun confirmZero(): Boolean
    fun dismissZero()
}
```

Internal checkout contract (used only by `CheckoutController`):

```kotlin
internal class CheckoutSessionCommands {
    suspend fun <T> flow(runtime: SessionRuntime, block: suspend SessionCommandScope.() -> T): SessionCommandRun<T>?
    suspend fun SessionCommandScope.commit(sessionId: String, confirmZero: Boolean): Result<ServiceSession>
    suspend fun SessionCommandScope.pay(payload: PayPayload): Result<ServiceSession>
    suspend fun SessionCommandScope.submit(sessionId: String): SubmitOutcome
    fun clearAll(commands: AppCommands)
    fun clearPaymentSlots(commands: AppCommands)
}
```

`SaleStore` internal helpers used by the module: gated `runSessionCommand`, projection
application with `suppressGoneFor`, follow-merge/gone-pointer transitions, notice
helpers, and `currentSessionId()`/`isEpochCurrent()`. Public `SaleStore` keeps
projections, refresh, active pointer (`open`/`hold` are delegated from the module;
`applySession` stays callable by tests/UI for server-projection injection), notices,
`setPreferredPaymentMethod`, `applyShift`, `clearInMemoryState`, and `commands`.

## 5. Implementation

- `SaleStore`: remove all mutation methods and `selfClosedSessionId`/`markSessionClosed`;
  add `runSessionCommand` (shared `CommandGate` acquisition + deferred drain) and
  internal projection/reread helpers with `suppressGoneFor`.
- Add `feature/sales/session/**` files above; move `ManualDiscountTarget` /
  `ManualDiscountOutcome` to `feature/discount/ManualDiscountTypes.kt`; move checkout
  constants into a shared internal `SessionErrors`/`CheckoutSessionCommands` so no
  controller imports another.
- Delete `feature/dinein/DineInController.kt`, `feature/discount/ManualDiscountController.kt`,
  `DineInUiState`, `ManualDiscountUiState`, `PendingZeroDiscountConfirm`.
- Rewrite `CheckoutController` on top of `CheckoutSessionCommands` + `SessionRuntime`,
  removing `inFlight`, commit/pay/submit slots and zero prompt fields.
- Rewrite `PendingOrdersController.closeSession` to delegate to
  `ServiceSessionCommands.closeSession`; delete its close slot and `onSessionClosed`.
- Update `OpenPosApp`, `SalesScreen`, `DineInPanel`, `OrderPanel`, `PaymentDialog`,
  `TablesScreen`, `AppContainer`, `SalesActions` as in 3.6.
- Tests: replace obsolete `DineInControllerTest`/`ManualDiscountControllerTest` and
  retarget `CheckoutControllerTest`/`SaleStoreTest`/`PendingOrdersControllerTest` to
  the new facade; add `ServiceSessionCommandsTest` suites (draft, dine-in, discount,
  close, checkout, cross-action flows) through the single seam.

## 6. Test Strategy

- Cross-action flow through the single seam: 100% manual discount -> zero confirm ->
  send to bar -> zero confirm -> close from Pending Orders, asserting request ids,
  prompts, projections, active pointer, and pending notice.
- Zero-bill gate: manual discount retry/keep-error/definitive-error/dismiss, dine-in
  send confirm/dismiss/transient-error/session-not-submittable, checkout
  cash/prepare-QR confirm and transient-error freshness, unified dismiss, session-switch
  reset, single prompt at a time.
- Single-flight busy: concurrent send-to-bar, discount, checkout confirm, close, and
  general blocker command; only one commits; close from both surfaces serialized.
- Close: id reuse on network retry, fresh after 409/already-closed, no gone notice on
  own close, external close still shows gone notice, active and non-active close from
  Pending Orders, pointer cleared once.
- Draft/dine-in/discount behaviors ported from the deleted controller/store tests:
  request-id fingerprinting and clearing, merge follow, conflict refresh, 409/404
  mapping, session switch resets, sign-out suppression, order note, switch mode,
  abandon.
- Checkout dialog tests updated for `busy`/unified zero state while preserving all
  existing payment behaviors (tender, QR snapshot, stale checks, recovery, partial
  payments, submit/resubmit).
- `SaleStoreTest` keeps projection/refresh/follow/notice coverage; mutation tests move
  to `ServiceSessionCommands*Test` with the same assertions where behavior is
  preserved.

## 7. Verification

- `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- `git diff --check`
- Grep proof: no `DineInController`, `ManualDiscountController`, `DineInUiState`,
  `ManualDiscountUiState`, `PendingZeroDiscountConfirm`, `selfClosedSessionId`,
  `markSessionClosed`, `inFlight = AtomicBoolean`, `pendingZeroConfirmVnd`,
  `COMMIT_FAILURE_CODES` imports across controllers, or cross-imports between
  `feature/dinein`, `feature/checkout`, and `feature/discount` controllers.
