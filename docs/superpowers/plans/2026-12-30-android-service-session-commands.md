# Android Service Session Commands Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Consolidate every Android Service Session mutation, the single-flight busy state, and the unified `DISCOUNT_ZERO_UNCONFIRMED` gate behind one `ServiceSessionCommands` module, and share one serialized close path between the sales panel and `Đơn chờ`.

**Architecture:** `SaleStore` stays the server-projection/refresh store; it exposes one gated command runner and internal projection helpers. A new `feature/sales/session/` module provides the public `ServiceSessionCommands` facade over package-private collaborators (runtime, UI/zero state, draft, dine-in, manual discount, closer, checkout commands). `CheckoutController` keeps Payment dialog state and calls the internal checkout command scope; `PendingOrdersController` keeps Preparation Unit fulfillment and delegates close to the shared close command.

**Tech Stack:** Kotlin, kotlinx.coroutines, JUnit4, `core/command` (`AppCommands`/`CommandSlot`/`CommandTicket`), `core/state` (`CommandGate`/`RefreshGate`), `PosApi`/`AppPrefs` ports.

**Spec:** `docs/superpowers/specs/2026-12-30-android-service-session-commands-design.md`

## Global Constraints

- minSdk 24; preserve Android 7 compatibility.
- No Google Play Services, no new dependencies, no Gradle/version/config changes, no app-id change, do not disable R8/minify.
- Never queue writes offline; preserve UUIDv7 `request_id` only across retries of identical intent; clear on intent change and permanent 4xx/409; clear on Service Session switch.
- PINs (cashier and Manager Approval) never stored in `StateFlow`, `AppPrefs`, logs, or `State`.
- Use `ServerErrorCodes`/`WireStates`/`WireValues` constants; no new string literals for server codes.
- Scope: `apps/android/**` and the two `docs/superpowers/` files only; do not touch `feature/shift/**`, `apps/server/**`, `apps/web/**`, `apps/guest/**`, desktop, or launcher.
- Preserve zero-bill/discount eligibility and money math unchanged; keep UI copy and existing per-action UX.
- JVM unit tests only (`:app:testDebugUnitTest`); no instrumented tests.
- No single Kotlin file in the new module past ~500-600 lines.

## Review Focus

- A zero-bill prompt from one surface (manual discount, send-to-bar, checkout) must not be overwritten or confirmed by another surface; session switch must clear it.
- A close from either surface while a refresh is in flight must not show `sale_order_gone`; an external close must still show it.
- A caller cancellation must not cancel an in-flight controller-origin command on the app scope, while a SaleStore-origin draft command still unwedges on cancellation.
- A sign-out/reset during an in-flight command must not resurrect session projections, pending prompts, or error notices.
- A 409/retry must keep or mint the right request ids (`commit`, `submit`, `pay`, `discount.apply`, `discount.remove`, `close`, table intents) across multi-step flows.

---

### Task 1: Shared gate runtime and SaleStore projection helpers

**Review:** per-task — concurrency

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/session/SessionRuntime.kt`

**Interfaces:**
- Produces: `SaleStore.runSessionCommand(suppressGoneFor: String?, block: suspend SessionCommandScope.() -> T): SessionCommandRun<T>?`
- Produces: internal `SaleStore` helpers `currentSessionId()`, `isEpochCurrent(epoch)`, `shouldRereadAfterError(error)`, `rereadActiveSessionAfterError(error, epoch, suppressGoneFor)`, `rereadActiveSessionReturning(activeId, epoch, suppressGoneFor)`, `applyActiveIfMatches(sessionId, session, epoch, suppressGoneFor)`, `applySessionProjection(session, suppressGoneFor)`, `adoptMergedSurvivor(survivor)`, `dropActivePointer(showGoneNotice, clearNotice)`, `reportCommandError(error, hadActiveSessionBefore, isSelfClose)`.
- Produces: `internal class SessionRuntime(store: SaleStore)` with `command(...)` (caller scope), `appCommand(...)` (app scope via `commands.run`), and `SessionCommandScope` (`api`, `commands`, `epochAtStart`, `call(skipRereadIf, block)`, `isCurrentSession(sessionId)`, `applyActive`, `applySession(sessionId?)`, `reread`).
- Removes: `SaleStore.selfClosedSessionId`, `markSessionClosed`, `runCommandWithEpoch` controller-specific calls.

- [ ] Add internal projection helpers in `SaleStore` threading a per-command `suppressGoneFor` instead of `selfClosedSessionId`; keep `applySession` public (no suppress), remove `markSessionClosed`.
- [ ] Add `runSessionCommand` on top of `gate.runCommand` with busy toggle and deferred refresh drain.
- [ ] Create `SessionCommandScope`/`SessionRuntime` with `call` implementing the existing result + reread-on-error rules (`409`/outcome-unknown/IOException → reread; epoch current guard).
- [ ] Verify with `:app:testDebugUnitTest --tests '*StateGatesTest' --tests '*SaleStoreTest'` after SaleStore tests are retargeted in Task 6.
- [ ] Commit.

### Task 2: Session UI/zero state and module facade

**Review:** per-task — concurrency

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/session/SessionUiController.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/session/ServiceSessionCommands.kt`

**Interfaces:**
- Produces: `enum class ZeroConfirmKind { MANUAL_DISCOUNT, DINE_IN_SEND, CHECKOUT }`, `data class ZeroConfirmPrompt(val kind: ZeroConfirmKind, val amountVnd: Long)`, `data class SessionUiState(@StringRes val sendError: Int? = null, val zeroConfirm: ZeroConfirmPrompt? = null, @StringRes val zeroConfirmErrorRes: Int? = null)`.
- Produces internal `PendingZero(kind, sessionId, amountVnd, confirm: suspend () -> Boolean, dismiss: () -> Unit)` holder with `showZero`, `clearZero(kind?)`, `setZeroError`, `pendingZero`, `setSendError`, `reset`.
- Produces `ServiceSessionCommands(store: SaleStore)` public methods from spec §4; module init starts one `store.state` session-id watcher clearing zero prompt/sendError on session switch.

- [ ] Implement `SessionUiController` with synchronized pending-zero slot and `StateFlow<SessionUiState>`.
- [ ] Implement `ServiceSessionCommands` facade delegating to collaborators (compiled after Tasks 3-5).
- [ ] Add the single session-switch watcher (`CoroutineStart.UNDISPATCHED`) clearing unified UI state on active session id change.
- [ ] Commit after collaborators compile.

### Task 3: Draft, dine-in, discount, close collaborators

**Review:** per-task — concurrency

**Files:**
- Create: `feature/sales/session/DraftSessionCommands.kt`
- Create: `feature/sales/session/DineInSessionCommands.kt`
- Create: `feature/sales/session/ManualDiscountCommands.kt`
- Create: `feature/sales/session/SessionCloser.kt`
- Create: `feature/discount/ManualDiscountTypes.kt` (move `ManualDiscountTarget`, `ManualDiscountOutcome`)
- Delete: `feature/dinein/DineInController.kt`, `feature/discount/ManualDiscountController.kt`

**Interfaces:**
- `DraftSessionCommands`: `addItem`, `editLine`, `setQuantity`, `removeLine`, `setOrderNote`, `switchMode`, `abandon`; internal `abandonInScope(ctx, reason)` reused by dine-in abandon-table.
- `DineInSessionCommands`: `sendToBar`, `openTable`, `setTables`, `clearDraft`, `abandonTable`, `mergeInto`, `withdrawRound`, `cancelUnit`; app-scope execution; send-to-bar single gate command (commit+submit); zero-unconfirmed registers `PendingZero(DINE_IN_SEND, amount, confirm = confirmZeroSend)`; `COMMIT_FAILURE_CODES`/`SUBMIT_ALREADY_DONE_CODES` move here/shared internal constants; `launchTablesAndSessionsRefresh()` after table/merge/cancel/abandon success and 409 conflicts.
- `ManualDiscountCommands`: `applyDiscount`, `removeDiscount`, `confirmZeroDiscount`; zero-unconfirmed registers `PendingZero(MANUAL_DISCOUNT, ...)` with retry-error semantics.
- `SessionCloser`: `closeActive()` and `closeSession(sessionId)` sharing `CommandSlot<String>("session.close", sessionScoped = false)`, `suppressGoneFor`, pointer cleanup, 404/already-closed handling.

- [ ] Move `ManualDiscountTarget`/`ManualDiscountOutcome` into `Feature/discount/ManualDiscountTypes.kt`.
- [ ] Port SaleStore draft/order-note/switch-mode/abandon logic into `DraftSessionCommands` (preserve request-id intents and notices).
- [ ] Port `DineInController` into `DineInSessionCommands` as one gate command per flow; use `ctx.call` for per-step reread semantics; use unified zero gate.
- [ ] Port `ManualDiscountController` into `ManualDiscountCommands` using unified zero gate (apply/remove slot clearing, retryable error keeps prompt).
- [ ] Implement shared `SessionCloser` and remove `SaleStore` mutations/self-close patch; delete obsolete controller files.
- [ ] Commit.

### Task 4: Checkout command scope and narrowed CheckoutController

**Review:** per-task — concurrency

**Files:**
- Create: `feature/sales/session/CheckoutSessionCommands.kt`
- Modify: `feature/checkout/CheckoutController.kt`, `feature/checkout/PaymentDialog.kt`
- Delete: `feature/checkout` references to `COMMIT_FAILURE_CODES`/`SUBMIT_ALREADY_DONE_CODES`

**Interfaces:**
- `CheckoutSessionCommands`: slots `checkout.commit`, `checkout.submit`, `checkout.pay` (`sessionScoped = false`), intent data `CommitIntent`, `SubmitIntent`, `PayPayload`; `flow(runtime, block)`; `commit(scope, sessionId, confirmZero): Result<ServiceSession>`; `pay(scope, payload): Result<ServiceSession>`; `submit(scope, sessionId): SubmitOutcome` (`Submitted`, `AlreadyDone`, `Failed`); `clearAll(commands)`, `clearPaymentSlots(commands)`.
- `CheckoutController(store: SaleStore, session: ServiceSessionCommands)`: no `inFlight`, no zero prompt fields; `CheckoutState.Collecting` drops `working`/`pendingZeroConfirmVnd`; all flow steps run inside `session.checkoutFlow`; zero-unconfirmed registers `PendingZero(CHECKOUT, amount, confirm = resume mode, dismiss = clear mode)`; state collector retains payment projection sync and clears checkout pending prompt on total change/session switch via module.
- `PaymentDialog(state, busy, zeroPending, ...)`.

- [ ] Implement `CheckoutSessionCommands` and move checkout slots/API calls/constants.
- [ ] Rewrite `CheckoutController` flows to use the internal scope, unified zero gate, and `saleState.busy`; keep QR/snapshot/recovery/partial-payment/submit behavior.
- [ ] Update `PaymentDialog` to take `busy`/`zeroPending`.
- [ ] Commit.

### Task 5: Pending orders, UI call sites, AppContainer

**Files:**
- Modify: `feature/pending/PendingOrdersController.kt`
- Modify: `app/AppContainer.kt`, `app/OpenPosApp.kt`, `feature/sales/ui/SalesScreen.kt`, `feature/dinein/ui/DineInPanel.kt`, `feature/sales/ui/OrderPanel.kt`, `feature/tables/ui/TablesScreen.kt`
- Delete: `DineInUiState`, `ManualDiscountUiState` references.

**Interfaces:**
- `PendingOrdersController(api, sessionCommands, onRefreshFeatures, onRefreshSessions, newId, scope)`; `closeSession` delegates to `sessionCommands.closeSession` inside its app-scope + epoch/notice guards; no close slot/`onSessionClosed`.
- `OpenPosApp` collects `sessionCommands.uiState`; `SalesActions` has unified `onConfirmZero`/`onDismissZero`; `SalesScreen(dineInState=?, manualDiscountState=?)` becomes `sessionUiState: SessionUiState`; `DineInPanel`/`OrderPanelContent` take `sessionUiState`; `TablesScreen` busy = `saleState.busy`; checkout zero dialog rendered in `OpenPosApp` from unified state.
- `AppContainer` constructs `ServiceSessionCommands`, `CheckoutController(store, sessionCommands)`, new `PendingOrdersController`, resets `sessionCommands` on sign-out.

- [ ] Rewrite `PendingOrdersController.closeSession` delegation and reset.
- [ ] Update `AppContainer` wiring and sign-out resets.
- [ ] Update `OpenPosApp`, `SalesScreen`, `SalesActions`, `DineInPanel`, `OrderPanel`, `TablesScreen`, `PaymentDialog` call sites.
- [ ] Compile with `:app:compileDebugKotlin` and fix breakages.
- [ ] Commit.

### Task 6: Tests through the single session seam

**Files:**
- Create: `app/src/test/java/com/laffy/openpos/feature/sales/session/ServiceSessionCommandsTest.kt` (draft + dine-in + discount + close)
- Create: `app/src/test/java/com/laffy/openpos/feature/sales/session/ServiceSessionCommandsCrossFlowTest.kt`
- Create: `app/src/test/java/com/laffy/openpos/feature/sales/session/SessionZeroConfirmTest.kt`
- Modify: `feature/checkout/CheckoutControllerTest.kt`, `feature/sales/SaleStoreTest.kt`, `feature/pending/PendingOrdersControllerTest.kt`
- Delete: `feature/dinein/DineInControllerTest.kt`, `feature/discount/ManualDiscountControllerTest.kt`

**Interfaces:**
- Harness builds `FakePosApi` + `FakeAppPrefs` + `SaleStore` + `ServiceSessionCommands`; assertions use `session.uiState.value`, `store.state.value`, `api.calls`.
- Checkout tests use `session.confirmZero()`/`session.dismissZero()` and replace `Collecting.working` assertions with `store.state.value.busy` or state absence; `sessionCommands` constructed from the same store.

- [ ] Port draft/order-note/switch-mode/abandon/dine-in/discount/close tests into the new harness, preserving request-id and error-mapping assertions.
- [ ] Add cross-action test: 100% manual discount → confirm zero → send to bar → confirm zero → close from Pending Orders through `ServiceSessionCommands`.
- [ ] Add unified zero-gate tests: manual retry/keep-error/definitive/dismiss, send confirm/dismiss/transient, checkout cash/QR confirm + transient, session switch clears prompt, single prompt.
- [ ] Add single-flight tests: concurrent send-to-bar/discount/checkout close each only once; close from sales panel and Pending Orders share one serialized path/id; external close still shows gone notice; own close no notice; reset/sign-out no resurrection.
- [ ] Update `SaleStoreTest` to use `ServiceSessionCommands` for mutations and keep projection/refresh coverage.
- [ ] Update `CheckoutControllerTest` and `PendingOrdersControllerTest` constructors/states; delete obsolete controller test files.
- [ ] Run `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest` and iterate until green.
- [ ] Commit.

### Task 7: Final Android verification and docs

- [ ] Run `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`.
- [ ] Run `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`.
- [ ] Run `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`.
- [ ] Run `git diff --check` and grep proofs from spec §7.
- [ ] Verify every issue "Done when" checkbox against code/tests; update spec status if needed.
- [ ] Commit remaining changes, ensure `git status` clean.
