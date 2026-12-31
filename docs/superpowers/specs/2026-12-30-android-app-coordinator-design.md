# Android App Coordinator Design

Date: 2026-12-30
Status: implemented
Issue: #106

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

`OpenPosApp` is both the Compose UI shell and the only place the Android app wires
cross-module runtime behavior. At HEAD (`e7f74b51`, after #103, #104, #105, #107,
#108 and #109 merged) that wiring lives inside `@Composable` code and cannot be
covered by the JVM test suite:

- `OpenPosApp.kt` runs the foreground `GET /changes` loop inside a `LaunchedEffect`
  + `repeatOnLifecycle` and dispatches `shift`, `features`,
  `ShiftDetailStore.REFRESH_TOPICS` and `SaleStore.refresh(..., includeShift = false)`
  inside the loop.
- `blind_shift_count` gating is spread across two `LaunchedEffect`s (detail purge and
  tab-driven detail refresh), the change-loop branch, and `ShiftScreen` presentation.
- `OpenPosApp` launches writes such as `setQuantity`, `removeLine`, `abandon`,
  `close`, `sendToBar`, `fulfillUnits`, `closePendingSession` and `lock` on the
  Composable `rememberCoroutineScope()`, while checkout/confirm-zero actions already
  use `container.scope`. A tab switch or composition disposal cancels the former.
- `AppContainer.init` resets stores on `AuthState.SignedOut` through a hand-written
  list, and `OpenPosApp` separately resets four Compose states.
- A second private `OpenPosApp(...)` composable takes ~50 parameters just to pass the
  container's state and callbacks to the UI.

The goal is one pure-Kotlin, JVM-testable coordinator module under `app/` that owns
realtime foreground sync, topic fan-out, tab-driven `ShiftDetailStore` loading and
`blind_shift_count` purge, consistent app-scope write dispatch, and sign-out
teardown, while `OpenPosApp` returns to declarative routing, overlays and
`SecureWindowEffect`.

## 2. Goals, Non-goals, Constraints

### Goals

1. `app/AppCoordinator.kt` (pure Kotlin, no Compose/Android view imports) owns:
   - foreground `GET /changes` lifecycle and topic fan-out;
   - active-tab state and tab-driven `ShiftDetailStore` refresh;
   - `blind_shift_count` purge/refresh enforcement over `ShiftDetailStore`;
   - app-scope write dispatch for UI callbacks;
   - `AuthState.SignedOut` teardown through an `AppResets` registry;
   - `serverUrl`/connection transitions and host lifecycle commands.
2. `OpenPosApp` shrinks to declarative routing (`Connect` / `Checking` / `SignIn` /
   workspace / `Lock`), workspace shell + overlays, `LocalUserActivity`,
   `SecureWindowEffect`, and a lifecycle-event forwarder; the ~50-parameter private
   composable is deleted (no replacement pass-through seam).
3. Every write triggered from UI executes on the application `CoroutineScope`
   (`container.scope`) using the non-cancellable execution pattern shared with
   `core/command/AppCommands.run` (`runOnAppScope`), never on a cancellable Compose
   scope.
4. JVM tests cover the issue's Done-when cases plus coordinator foreground/lifecycle,
   topic fan-out, app-scope dispatch survival and sign-out registry behavior.
5. All existing Android behavior, copy, blind-count boundary, and tests stay intact.

### Non-goals

- No UI redesign, copy change, layout change, or Compose dialog rewrites.
- No change to `SaleStore`, `ShiftStore`, `ShiftDetailStore`, `StoreFeaturesStore`,
  `ServiceSessionCommands`, `CheckoutController`, `PendingOrdersController`,
  `SessionManager` or `core/network` semantics.
- No change to `GET /changes` long-poll/backoff/403/404 semantics from #109.
- No `OrientationGuard`: it no longer exists at HEAD (#110 replaced orientation
  locking with width-adaptive layouts; `apps/android/AGENTS.md` forbids orientation
  locks). Only `SecureWindowEffect` and the existing compact/expanded shell remain.
- No server/web/guest/desktop/launcher edits, no Gradle/dependency/version/R8 changes,
  no new dependencies, no offline write queue, no PIN storage.

### Constraints

- `apps/android/AGENTS.md` is binding: minSdk 24, no Google Play Services, no
  instrumented tests, JVM unit tests only, Vietnamese copy unchanged.
- `CONTEXT.md`: never queue writes offline; the server is authoritative; retries keep
  a UUIDv7 `request_id` only for identical intent; PINs are transient arguments.
- Scope: `apps/android/**` plus the two `docs/superpowers/` files.
- Existing store/controller tests remain green; no test assertions re-pinned.

## 3. Decisions and Approaches

### 3.1 Coordinator module shape **[call]**

One public `AppCoordinator` in `app/AppCoordinator.kt` coordinates the existing
modules instead of duplicating their logic:

```kotlin
data class AppUiState(
    val activeTab: PosTab = PosTab.SALES,
    val completedSale: CompletedSale? = null,
)

class AppCoordinator(
    private val scope: CoroutineScope,                 // application scope (AppContainer.scope)
    private val prefs: AppPrefs,                       // server URL port
    private val sessionManager: SessionManager,
    private val changes: () -> ChangesApi,             // narrow realtime port
    private val saleStore: SaleStore,
    private val shiftStore: ShiftStore,
    private val shiftDetailStore: ShiftDetailStore,
    private val storeFeaturesStore: StoreFeaturesStore,
    private val sessionCommands: ServiceSessionCommands,
    private val checkoutController: CheckoutController,
    private val pendingOrdersController: PendingOrdersController,
    private val resetAllStores: () -> Unit,            // AppResets::resetAll
    private val pause: suspend (Long) -> Unit = { delay(it) },
)
```

- The coordinator takes the application scope explicitly, so lifecycle/cancellation
  is observable in JVM tests (a cancelled scope stops the loop; `pause` is injectable
  for 403/backoff tests).
- It depends on `AppPrefs` (initial/updated `serverUrl`) and the narrow `ChangesApi`
  port; every other collaborator already owns its narrow `PosApi` port. No new broad
  `PosApi` dependency is introduced.
- `serverUrl` moves into coordinator state (`StateFlow<String?>`, initialised from
  `prefs.serverUrl`): `ConnectScreen.onConnected` calls `onServerConnected()` and
  `onChangeServer` calls `onChangeServer()`, which mirror the old
  `remember(serverUrl)` resets and restart/stop foreground sync.
- Alternatives rejected:
  - Leaving the `/changes` loop in a ViewModel: adds an Android dependency and leaves
    `ShiftDetailStore`/`AppPrefs`/sign-out teardown split across two owners.
  - A bag of small coordinators with no facade: callers would still re-assemble the
    ordering between auth, server URL, tab, blind flag and detail store; the issue
    asks one module that owns those rules.

### 3.2 Ephemeral UI overlays **[call]**

- `completedSale` moves into `AppUiState`: it is produced by an app-scope command
  (`ServiceSessionCommands.close()`), must survive composition disposal while that
  command finishes, and its dismissal can change the active tab (dine-in with table
  names returns to `Bàn`). `AppCoordinator.dismissCompletedSale()` implements the
  existing dismissal rule.
- `closedShiftSummary` and `managerApprovalVisible` stay Compose-local in the
  workspace host/`OpenPosApp`: they are produced by Compose-hosted `ShiftScreen`
  dialogs, feed only `ClosedShiftSummaryDialog` and `SecureWindowEffect`, and have no
  cross-module lifecycle. They reset when the workspace leaves composition on
  sign-out/server change and `managerApprovalVisible` is cleared on `SignedOut` for
  the top-level `SecureWindowEffect`.
- `activeTab` moves into `AppUiState` so tab-driven `ShiftDetailStore` loading is
  testable and sign-out/server-change resets are centralized.

### 3.3 Foreground `/changes` lifecycle and topic fan-out **[call]**

- Compose only forwards lifecycle events: `ON_START -> setForeground(true)`,
  `ON_STOP -> setForeground(false)`, `ON_RESUME -> onHostResumed()` (which cancels
  the previous auth refresh and runs `sessionManager.refresh()` on the app scope,
  matching the old `DisposableEffect`). It also reports the current state on attach
  so an already-STARTED/RESUMED host does not miss the initial event.
- `AppCoordinator.updateSync()` starts one sync job on the app scope when
  `foreground && serverUrl != null && sessionManager.state is Active`; otherwise it
  cancels the job. Auth-state, server-connect/change, and foreground changes call
  `updateSync()`/`restartSync()`.
- The sync job runs in a `coroutineScope` that launches the initial
  `saleStore.refresh(includeShift = false)`, `shiftStore.refresh()`,
  `storeFeaturesStore.refresh()` concurrently and then `runChangeLoop(...)`, exactly
  as the old `repeatOnLifecycle` block did. Topic refreshes are child launches of
  that scope, so backgrounding/restart cancels the loop and its in-flight refreshes.
- `dispatchTopics(topics)` preserves the old branch order and conditions:
  - `"shift"` → launch `shiftStore.refresh()`;
  - `"features"` → launch `storeFeaturesStore.refresh()`;
  - active tab `SHIFT` + current shift `OPEN` + `!blindShiftCountEnabled` +
    `topics intersects ShiftDetailStore.REFRESH_TOPICS` → launch
    `shiftDetailStore.refresh(activeShift.id)`;
  - launch `saleStore.refresh(topics, includeShift = false)`.
  `shiftStore.refresh()` pushes the projection through `onShiftChanged` →
  `saleStore.applyShift`, so a `shift` topic updates both `ShiftStore` and
  `SaleStore`.
- `runChangeLoop` keeps its #109 semantics untouched (`fetch`, `setConnected`,
  `pause`, `onForbidden`). `onForbidden` runs `sessionManager.refresh()` and returns
  `sessionManager.state.value !is AuthState.Active`: a `403` retries with backoff
  while the session stays `Active` and stops only when it leaves `Active`
  (locked/signed out). Cancellation of the foreground job or app scope cancels an
  in-flight long poll.
- The old `ON_RESUME` auth refresh job is owned by the coordinator
  (`authRefreshJob`), cancelled before each new refresh.

### 3.4 `blind_shift_count` purge/refresh policy **[call]**

One coordinator flow collector combines:

- `sessionManager.state` → `is Active`;
- `serverUrl` → configured;
- `uiState.activeTab`;
- `shiftStore.state.shift` → `(id, state)` (distinct until changed);
- `storeFeaturesStore.state.blindShiftCountEnabled` (distinct until changed).

On every change:

- If `!cashierActive || shiftId == null || shiftState != OPEN || blindOn` →
  `shiftDetailStore.clear()` immediately (covers sign-out/server loss, no shift,
  non-OPEN shift, and `features` toggling `blind_shift_count` ON).
- Else if `activeTab == SHIFT` → launch `shiftDetailStore.refresh(shiftId)` on the
  app scope (covers selecting the tab, returning to it, blind toggling OFF, and the
  shift projection becoming OPEN). Leaving the SHIFT tab keeps the cached detail,
  matching the old behavior.
- `ShiftStore`'s own blind/OPEN coordination (from #103) remains the write-side gate;
  the coordinator only adds the app-level tab/features/foreground policy.
- `ShiftScreen` keeps presentation-only blind-count gating (guided inputs, hidden
  expected amounts, closing detail dialogs when blind turns ON). It is rendering
  behavior, not data purge; removing it would change UX. Recorded as a decision and
  `ShiftScreen.kt` is left unchanged.

### 3.5 Consistent app-scope command dispatch **[call]**

- Extract the non-cancellable execution body of `AppCommands.run` into
  `core/command` as `suspend fun <T> runOnAppScope(scope: CoroutineScope, block:
  suspend () -> T): T`; `AppCommands.run(block)` delegates to it (no semantic
  change). Caller cancellation cancels only the await; `CancellationException`
  still propagates.
- `AppCoordinator` exposes action methods used by the UI:
  - awaiting actions (`addItem`, `editLine`, `openTable`, `setTables`, `mergeInto`,
    `withdrawRound`, `cancelUnit`, `setOrderNote`, `applyManualDiscount`,
    `removeManualDiscount`, `signIn`, `unlock`, `signOut`) wrap
    `sessionCommands`/`sessionManager` in `runOnAppScope(scope)` so the write runs
    on the app scope and dialog callers only await the result;
  - fire-and-forget actions (`setQuantity`, `removeLine`, `abandon`, `abandonTable`,
    `clearDraft`, `closeOrder`, `switchMode`, `sendToBar`, `confirmZero`,
    `submitActiveOrder`, `prepareQr`, `confirmPayment`, `resubmitPayment`,
    `fulfillUnits`, `closePendingSession`, `lock`) dispatch with `scope.launch`, so
    Compose disposal/tab changes cannot cancel them.
  - Synchronous pointer/notice/preference updates (`hold`, `enterSession`,
    `leaveToFloor`, dismissals, `selectMethod`, `setTender`, checkout open/close)
    remain direct state updates, not network writes.
- `openTable` keeps the old post-success sequence inside the app-scope block:
  `sessionCommands.open(session.id)`, `applySession(session)`, `selectTab(SALES)`.
- `closeOrder` stores the returned `CompletedSale` in `AppUiState.completedSale`;
  `abandonTable` switches to `TABLES` when a tabbed session was abandoned.

### 3.6 Unified `Staff Access Session` sign-out teardown **[call]**

- Add `app/AppResets.kt`:

```kotlin
class AppResets {
    fun register(reset: () -> Unit)
    fun resetAll()
}

fun appStoreResets(
    saleStore: SaleStore,
    shiftStore: ShiftStore,
    shiftDetailStore: ShiftDetailStore,
    checkoutController: CheckoutController,
    sessionCommands: ServiceSessionCommands,
    storeFeaturesStore: StoreFeaturesStore,
    pendingOrdersController: PendingOrdersController,
): AppResets
```

- `AppContainer` builds the registry through `appStoreResets(...)` (explicitly
  registering every store's existing reset once, in the old order:
  `saleStore.clearInMemoryState`, `shiftStore.reset`, `shiftDetailStore.clear`,
  `checkoutController.reset`, `sessionCommands.reset`, `storeFeaturesStore.reset`,
  `pendingOrdersController.reset`) and passes `resets::resetAll` to the coordinator.
  A newly added store registers in this one factory and cannot be forgotten in the
  sign-out path. The registry factory is pure Kotlin and JVM-tested with real stores.
- The coordinator observes `sessionManager.state`; on every `SignedOut` emission it
  calls `resetAllStores()` and resets `AppUiState()` (`activeTab = SALES`,
  `completedSale = null`). The old `AppContainer.init` collector is deleted.
- `AppResets` is a plain ordered list (registration order is preserved so
  `sessionCommands.reset()`/`checkoutController.reset()` run after
  `saleStore.clearInMemoryState()`).

### 3.7 `OpenPosApp` seam removal **[call]**

- Delete the private 50-parameter `OpenPosApp(...)` overload.
- `OpenPosApp(container, modifier)` collects only routing state (`serverUrl`,
  `authState`, `refreshError`, `appState`), hosts `HostLifecycleEffect`,
  `SecureWindowEffect`, `LocalUserActivity`, and routes to `ConnectScreen`,
  `CheckingScreen`, `SignInScreen`, or the private `WorkspaceHost`.
- `WorkspaceHost(container, authState, onManagerApprovalVisibleChanged)` collects the
  workspace store states and `AppUiState` directly from `container`/`coordinator`,
  builds `SalesActions` with coordinator method references, renders the existing
  scaffold/tabs, and hosts the workspace overlays (`LockScreen`, `PaymentDialog`,
  `CompletedSaleDialog`, `ClosedShiftSummaryDialog`, checkout zero confirmation).
  No `rememberCoroutineScope` remains in `OpenPosApp.kt`.
- The old `salesActions` callback bodies and `remember(serverUrl)` UI resets are
  replaced by coordinator calls; no pass-through parameter bag is reintroduced.

## 4. Interface

```kotlin
package com.laffy.openpos.app

data class AppUiState(
    val activeTab: PosTab = PosTab.SALES,
    val completedSale: CompletedSale? = null,
)

class AppCoordinator(
    scope: CoroutineScope,
    prefs: AppPrefs,
    sessionManager: SessionManager,
    changes: () -> ChangesApi,
    saleStore: SaleStore,
    shiftStore: ShiftStore,
    shiftDetailStore: ShiftDetailStore,
    storeFeaturesStore: StoreFeaturesStore,
    sessionCommands: ServiceSessionCommands,
    checkoutController: CheckoutController,
    pendingOrdersController: PendingOrdersController,
    resetAllStores: () -> Unit,
    pause: suspend (Long) -> Unit = { delay(it) },
) {
    val uiState: StateFlow<AppUiState>
    val serverUrl: StateFlow<String?>

    fun setForeground(foreground: Boolean)
    fun onHostResumed()
    fun refreshAuth()
    fun onServerConnected()
    fun onChangeServer()
    fun selectTab(tab: PosTab)
    fun enterSession(sessionId: String)
    fun leaveToFloor()
    fun dismissCompletedSale()

    suspend fun signIn(code: String, pin: String): PosApiException?
    suspend fun unlock(pin: String): PosApiException?
    suspend fun signOut()
    fun lock()

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean
    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean
    fun setQuantity(line: DraftItem, quantity: Int)
    fun removeLine(line: DraftItem)
    fun abandon(reason: String)
    fun abandonTable()
    fun clearDraft()
    fun closeOrder()
    fun switchMode(mode: ServiceMode)
    fun sendToBar()
    suspend fun setTables(sessionId: String, tableIds: List<String>): Result<ServiceSession>
    suspend fun openTable(tableIds: List<String>): Result<ServiceSession>
    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession>
    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession>
    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit>
    suspend fun setOrderNote(note: String): Result<ServiceSession>
    suspend fun applyManualDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): ManualDiscountOutcome
    suspend fun removeManualDiscount(target: ManualDiscountTarget): Result<ServiceSession>
    fun confirmZero()
    fun submitActiveOrder()
    fun prepareQr()
    fun confirmPayment()
    fun resubmitPayment()
    fun fulfillUnits(unitIds: List<String>)
    fun closePendingSession(sessionId: String, serviceNumber: String)
}

class AppResets {
    fun register(reset: () -> Unit)
    fun resetAll()
}

fun appStoreResets(
    saleStore: SaleStore,
    shiftStore: ShiftStore,
    shiftDetailStore: ShiftDetailStore,
    checkoutController: CheckoutController,
    sessionCommands: ServiceSessionCommands,
    storeFeaturesStore: StoreFeaturesStore,
    pendingOrdersController: PendingOrdersController,
): AppResets
```

`core/command/AppCommands.kt` adds:

```kotlin
suspend fun <T> runOnAppScope(scope: CoroutineScope, block: suspend () -> T): T
```

so `AppCommands.run(block)` is `runOnAppScope(scope, block)`.

## 5. Implementation

- `core/command/AppCommands.kt`: extract `runOnAppScope`; keep `AppCommands.run`
  contract identical.
- Create `app/AppCoordinator.kt`: state flows, init collectors (auth teardown +
  detail policy), sync job lifecycle, `runSync`/`dispatchTopics`, server/host
  methods, action dispatch methods.
- Create `app/AppResets.kt`: registry and `appStoreResets(...)` factory.
- `app/AppContainer.kt`: build `AppResets` via `appStoreResets`, construct
  `coordinator` last, delete the old sign-out collector `init` block.
- `app/OpenPosApp.kt`: delete private 50-parameter composer; rewrite public
  `OpenPosApp` as routing + `HostLifecycleEffect` + `SecureWindowEffect`; add private
  `WorkspaceHost` collecting workspace state and building `SalesActions` from
  coordinator methods; move overlays into `WorkspaceHost`.
- Leave `ShiftScreen.kt`, stores, controllers and `feature/auth/**` unchanged.
- Docs: this spec and its plan.

## 6. Test Strategy

New `app/src/test/java/com/laffy/openpos/app/AppCoordinatorTest.kt` (in-memory
`FakePosApi` + `FakeAppPrefs`, real stores, real `SessionManager`, a controllable
change feed, and virtual-time polling through the injected `pause` defaults) plus
`AppResetsTest.kt` for the sign-out registry:

- `features` topic / refresh returning `blind_shift_count = true` clears a loaded
  `ShiftDetailStore` immediately; toggling it back OFF on the SHIFT tab reloads it.
- `shift` topic refreshes `ShiftStore` and updates `SaleStore` (`shiftOpen`,
  `shiftState`) via `applyShift`, with `saleStore.refresh(topics, includeShift =
  false)` fan-out preserved.
- `403` on `/changes` while `SessionManager.refresh()` keeps `Active` retries with
  backoff and keeps polling; once the session leaves `Active` (locked/signed out)
  the loop stops and makes no further `changes` calls.
- `SignedOut` via `appStoreResets` resets every store (`SaleState`,
  `ShiftState`, `ShiftDetailState`, `StoreFeaturesState`, `CheckoutState.Closed`,
  `SessionUiState`, `PendingOrdersUiState`) and coordinator UI state; a registry
  test verifies registration order and that every registered callback runs.
- Coordinator lifecycle: `setForeground(false)` and cancelling the injected scope
  cancel an in-flight long poll; starting requires `Active` + configured server;
  locking cancels sync; `onServerConnected`/`onChangeServer` reset tab/overlay and
  restart/stop sync; `onHostResumed` refreshes auth.
- Tab-driven detail loading: selecting `SHIFT` with an `OPEN` shift and blind OFF
  calls `shiftDetail`; leaving and returning to the tab reloads; non-OPEN shift,
  blind ON, unloaded features (fail-closed) and inactive session do not load.
- App-scope dispatch: cancelling a caller awaiting `openTable`/`addItem` does not
  cancel the app-scope write; fire-and-forget `setQuantity`/`closeOrder` updates the
  store/`completedSale` after composition-style caller cancellation; `closeOrder`
  stores `completedSale` and `dismissCompletedSale` switches to `TABLES` only for
  dine-in sales with tables.
- Existing JVM tests (`ChangeLoopTest`, `StateGatesTest`, `ShiftStoreTest`,
  `ServiceSessionCommands*Test`, `SessionManagerTest`, `CheckoutControllerTest`,
  `PendingOrdersControllerTest`, `AppCommandsTest`, etc.) remain green.

## 7. Verification

- `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- `git diff --check`
- Grep proof of Done-when:
  - no `runChangeLoop`, `repeatOnLifecycle`, `ShiftDetailStore.REFRESH_TOPICS`,
    `LaunchedEffect` detail/change effects, or `rememberCoroutineScope` in
    `OpenPosApp.kt`;
  - no second `private fun OpenPosApp(` overload and no 50-parameter pass-through
    composable;
  - `ShiftDetailStore` purge/tab rules live in `app/AppCoordinator.kt`;
  - all UI write callbacks in `OpenPosApp.kt` reference coordinator methods rather
    than launching on `container.scope`/Compose scope.
