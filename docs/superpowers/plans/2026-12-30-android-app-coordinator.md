# Android App Coordinator Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extract realtime `/changes` lifecycle, topic fan-out, tab-driven `ShiftDetailStore` loading, `blind_shift_count` purge/refresh policy, app-scope write dispatch and `SignedOut` teardown from `OpenPosApp`/`AppContainer` into a pure-Kotlin `AppCoordinator`, shrink `OpenPosApp` to declarative routing/overlays/`SecureWindowEffect`, and prove the behavior with JVM tests.

**Architecture:** `AppCoordinator` runs on the application `CoroutineScope` injected by `AppContainer`, owns `serverUrl`/`activeTab`/`completedSale` state, drives one foreground sync job (`runChangeLoop` + topic child launches), observes auth/shift/features flows for detail policy and `SignedOut` teardown (`AppResets` registry), and dispatches UI writes on the app scope via `runOnAppScope`/`scope.launch`. `OpenPosApp` only routes, forwards lifecycle events, renders the workspace/overlays and `SecureWindowEffect`; the 50-parameter private composable is deleted.

**Tech Stack:** Kotlin 2.5, kotlinx.coroutines 1.11, JUnit 4, kotlinx.coroutines-test, Jetpack Compose Material 3, Gradle 9.6 / AGP 9.5.

**Spec:** `docs/superpowers/specs/2026-12-30-android-app-coordinator-design.md`

## Global Constraints

- Edit only `apps/android/**` and the two `docs/superpowers/` files; no server/web/guest/desktop/launcher changes.
- minSdk 24, no Play Services, no new dependencies, no Gradle/version/R8 changes.
- Never queue writes offline; PINs (cashier and Manager Approval) are transient `suspend` arguments only — never in coordinator state, `AppPrefs`, logs or `StateFlow`.
- Preserve all UI copy/layout, width-adaptive compact/expanded shell, `SecureWindowEffect`, and `GET /changes` long-poll/backoff/403/404 semantics.
- No `OrientationGuard` is added or restored (removed by #110; AGENTS forbids orientation locks).
- Delete obsolete code completely (no private 50-parameter composer, no pass-through seam, no old `AppContainer` sign-out collector).
- JVM unit tests only; do not add `src/androidTest` or Compose UI tests.
- Link to `docs/superpowers/specs/2026-12-30-android-app-coordinator-design.md` §3–5 when a detail is unclear.

## Review Focus

1. `blind_shift_count` toggling ON via a `features` refresh clears `ShiftDetailStore` in the same collection cycle; toggling OFF while the `SHIFT` tab is active refreshes it again; fail-closed unloaded features never load detail.
2. A `403` on `/changes` retries with backoff while `SessionManager.refresh()` leaves `AuthState.Active`; it stops only when the session becomes `Locked`/`SignedOut`/`Checking`.
3. Foreground stop, server change, lock, or app-scope cancellation cancels an in-flight `/changes` long poll and its child topic refreshes — no leaked polling.
4. `SignedOut` runs every registered store reset in `appStoreResets` (including `ShiftDetailStore`) and resets `AppUiState`; a newly registered reset is invoked without touching coordinator code.
5. Cancelling a Compose-style caller waiting on `openTable`/`addItem`/`closeOrder`/`setQuantity` never cancels the write; the write still completes and updates store/coordinator state on the app scope.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/android/app/src/main/java/com/laffy/openpos/core/command/AppCommands.kt` | Modify | Extract `runOnAppScope(scope, block)`; `AppCommands.run` delegates |
| `apps/android/app/src/main/java/com/laffy/openpos/app/AppCoordinator.kt` | Create | Pure-Kotlin coordinator: UI/server state, sync loop, topic fan-out, detail policy, auth teardown, action dispatch |
| `apps/android/app/src/main/java/com/laffy/openpos/app/AppResets.kt` | Create | `AppResets` registry + `appStoreResets(...)` factory |
| `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt` | Modify | Build reset registry, construct `coordinator`, remove old sign-out collector |
| `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` | Modify | Declarative routing/overlays/`SecureWindowEffect`; remove 50-param composer and Compose-scope writes; add `WorkspaceHost` |
| `apps/android/app/src/test/java/com/laffy/openpos/core/command/AppCommandsTest.kt` | Modify | Cover `runOnAppScope` caller-cancel semantics |
| `apps/android/app/src/test/java/com/laffy/openpos/app/AppCoordinatorTest.kt` | Create | Coordinator behavior + lifecycle + dispatch tests |
| `apps/android/app/src/test/java/com/laffy/openpos/app/AppResetsTest.kt` | Create | Registry ordering + every-store reset test |
| `docs/superpowers/specs/2026-12-30-android-app-coordinator-design.md` | Create | Design doc |
| `docs/superpowers/plans/2026-12-30-android-app-coordinator.md` | Create | This plan |

---

### Task 1: Shared non-cancellable app-scope execution helper

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/command/AppCommands.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/command/AppCommandsTest.kt`

**Interfaces:**
- Produces: `suspend fun <T> runOnAppScope(scope: CoroutineScope, block: suspend () -> T): T` in `core/command/AppCommands.kt`.
- Consumes: existing `AppCommands.run(block)` semantics (caller cancellation cancels await only; `CancellationException` still propagates).

- [ ] **Step 1: Add a failing test** in `AppCommandsTest.kt`: `runOnAppScopeKeepsBlockRunningWhenCallerIsCancelled` — launch a caller calling `runOnAppScope(backgroundScope) { gate.await(); "done" }`, cancel the caller after the block starts, release the gate, assert the block completed (flag true) and the caller got `CancellationException`.
- [ ] **Step 2: Run RED:** `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.core.command.AppCommandsTest"` — expected compile error: `runOnAppScope` unresolved.
- [ ] **Step 3: Implement** `runOnAppScope` by moving the existing body of `AppCommands.run` (CompletableDeferred + `scope.launch` + `invokeOnCompletion` + `job.join()` + `outcome.await()`), and make `AppCommands.run(block)` delegate: `= runOnAppScope(scope, block)`.
- [ ] **Step 4: Run GREEN:** same narrow test command; expected PASS.
- [ ] **Step 5: Commit:** `git add` the two files; `git commit -m "refactor(android/command): share non-cancellable app-scope execution helper"`.

### Task 2: `AppResets` registry and coordinator core

**Review:** per-task — concurrency, security (session teardown)

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/app/AppResets.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/app/AppCoordinator.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/app/AppResetsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/app/AppCoordinatorTest.kt`

**Interfaces:**
- Consumes: `runChangeLoop(fetch, onTopics, setConnected, pause, onForbidden)` and `ALL_TOPICS` from `feature/sales/ChangeLoop.kt`; `SaleStore.TOPIC_SHIFT`, `SaleStore.TOPIC_FEATURES`, `SaleStore.refresh(topics, includeShift)`, `SaleStore.setConnected`, `SaleStore.applyShift` (via `ShiftStore`); `ShiftStore(api, commands, detailStore, features, onShiftChanged)`; `ShiftDetailStore.refresh/clear`; `StoreFeaturesStore.refresh/state`; `SessionManager.state/refresh/signIn/unlock/signOut/lock`; `ServiceSessionCommands`; `CheckoutController`; `PendingOrdersController`; `PosTab` (`ui/components/PosTopBar.kt`).
- Produces:
  - `data class AppUiState(val activeTab: PosTab = PosTab.SALES, val completedSale: CompletedSale? = null)`
  - `class AppCoordinator(scope, prefs, sessionManager, changes: () -> ChangesApi, saleStore, shiftStore, shiftDetailStore, storeFeaturesStore, sessionCommands, checkoutController, pendingOrdersController, resetAllStores: () -> Unit, pause: suspend (Long) -> Unit = { delay(it) })` with:
    - `val uiState: StateFlow<AppUiState>`, `val serverUrl: StateFlow<String?>`
    - `fun setForeground(Boolean)`, `fun onHostResumed()`, `fun refreshAuth()`, `fun onServerConnected()`, `fun onChangeServer()`, `fun selectTab(PosTab)`, `fun enterSession(String)`, `fun leaveToFloor()`, `fun dismissCompletedSale()`
    - suspend/fire-and-forget action methods from spec §4: `signIn`, `unlock`, `signOut`, `lock`, `addItem`, `editLine`, `setQuantity`, `removeLine`, `abandon`, `abandonTable`, `clearDraft`, `closeOrder`, `switchMode`, `sendToBar`, `setTables`, `openTable`, `mergeInto`, `withdrawRound`, `cancelUnit`, `setOrderNote`, `applyManualDiscount`, `removeManualDiscount`, `confirmZero`, `submitActiveOrder`, `prepareQr`, `confirmPayment`, `resubmitPayment`, `fulfillUnits`, `closePendingSession`.
  - `class AppResets { fun register(reset: () -> Unit); fun resetAll() }`
  - `fun appStoreResets(saleStore, shiftStore, shiftDetailStore, checkoutController, sessionCommands, storeFeaturesStore, pendingOrdersController): AppResets` registering, in order: `saleStore.clearInMemoryState`, `shiftStore.reset`, `shiftDetailStore.clear`, `checkoutController.reset`, `sessionCommands.reset`, `storeFeaturesStore.reset`, `pendingOrdersController.reset`.

- [ ] **Step 1: Write failing tests** in `AppResetsTest.kt` (register order + `resetAll` invokes every callback; `appStoreResets` resets seeded real stores) and `AppCoordinatorTest.kt` with a harness:
  - harness builds `FakePosApi`, `FakeAppPrefs(serverUrl = "http://192.168.1.10:8080", token = "tok-1")`, `SessionManager(api = { api }, prefs, nowMs = { 0L }, scope = backgroundScope)`; a `ChangeFeed` whose `fetch` awaits a `CompletableDeferred<ChangeSignal>` per poll and records cursors; `SaleStore`, `ServiceSessionCommands`, `CheckoutController`, `StoreFeaturesStore`, `ShiftDetailStore(api, features::refresh)`, `ShiftStore(api, saleStore.commands, detail, features, saleStore::applyShift)`, `PendingOrdersController`, `appStoreResets(...)`; `AppCoordinator(scope = backgroundScope, ..., resetAllStores = resets::resetAll)`; helper `activate()` sets `api.onAuthSession = { authenticated session }`, calls `sessionManager.refresh()`, `coordinator.setForeground(true)`, `runCurrent()`.
  - Tests (assert exact observable behavior, using `runCurrent()`/`advanceTimeBy` only):
    1. `shiftTopicRefreshesShiftAndUpdatesSaleStore` — initial `currentShift = null`; emit `ChangeSignal(cursor = "c1", topics = listOf("shift"), reset = false)` after setting `onCurrentShift = { openShift("sh-1") }`; `runCurrent()`; assert `shiftStore.state.value.shift == openShift`, `saleStore.state.value.shiftOpen == true`, `saleStore.state.value.shiftState == "OPEN"`.
    2. `featuresBlindOnImmediatelyClearsLoadedShiftDetail` — `onFeatures = { mapOf("blind_shift_count" to false) }`, `onCurrentShift = { openShift("sh-1") }`, `onShiftDetail = { detail(it) }`; activate; `selectTab(PosTab.SHIFT)`; `runCurrent()`; assert detail loaded; set `onFeatures = { mapOf("blind_shift_count" to true) }`; emit `topics = listOf("features")`; `runCurrent()`; assert `shiftDetailStore.state.value == ShiftDetailState()`. Then toggle blind OFF, emit `features`, `runCurrent()`, assert detail reloaded.
    3. `forbiddenChangesRetriesWhileActiveAndStopsWhenSessionLeavesActive` — `onChanges` throws `PosApiException(403, "FORBIDDEN", "locked")`; `onAuthSession` returns authenticated until a flag flips to `locked`; activate; `runCurrent()` → first 403 → `authSession` called → still active → backoff; `advanceTimeBy(1_000)` → second 403 retried (changes count ≥ 2); flip `onAuthSession` to `AuthSession(state = "locked", ...)`; `advanceTimeBy(1_000)`; `runCurrent()`; assert `sessionManager.state.value is AuthState.Locked` and `advanceTimeBy(10_000)` no further `changes` calls.
    4. `signedOutResetsEveryStoreAndUiState` — seed sale/shift/detail/features/pending/checkout/session UI state, set coordinator tab `SHIFT` and `completedSale` (via `closeOrder` or fixture); trigger `sessionManager.signOut()` (or authSession signed_out + refresh) and `runCurrent()`; assert all stores back to defaults, `coordinator.uiState.value == AppUiState()`.
    5. `tabDrivenShiftDetailLoadingAndGating` — blind off + OPEN shift: `selectTab(SHIFT)` loads detail; `selectTab(SALES)` does not clear cached detail; returning to `SHIFT` reloads (`shiftDetail` call count increments); blind ON or CLOSING/null shift clears and never calls `shiftDetail`; feature unloaded (blind fail-closed) blocks loading.
    6. `foregroundStopAndScopeCancellationCancelLongPoll` — `onChanges` records start and cancellation; `setForeground(true)` + active → fetch started; `setForeground(false)` + `runCurrent()` → cancel flag set; restart then cancel a coordinator built with a cancellable child scope (`CoroutineScope(SupervisorJob() + StandardTestDispatcher(testScheduler))`) → fetch cancelled and no further calls.
    7. `serverConnectAndChangeResetUiAndRestartSync` — `selectTab(TABLES)`, `onServerConnected()` resets tab to SALES and starts a fresh sync; `onChangeServer()` sets `serverUrl` null, resets UI and stops sync (`changes` no longer called).
    8. `appScopeWriteSurvivesCallerCancellation` — seed takeaway session + `prefs.activeSessionId`; gate `onSetQuantity` with `CompletableDeferred`; launch caller `{ coordinator.addItem(session, config) }` (or `openTable`) in a test-scope job, wait until API called, cancel caller, release gate, `runCurrent()`; assert API completed and store projection updated. Fire-and-forget `coordinator.setQuantity(line, 2)` from a cancelled Compose-like scope also completes.
    9. `closeOrderSetsCompletedSaleAndDismissSwitchesTabOnlyForDineInWithTables` — `onClose` returns takeaway sale → `coordinator.closeOrder()`; `runCurrent()` → `uiState.completedSale == sale`; `dismissCompletedSale()` clears and keeps SALES. Dine-in sale with `tableNames = listOf("Bàn 1")` → dismiss switches tab to TABLES.
  - Run RED: `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.app.*"` — expected compile errors (missing `AppResets`, `AppCoordinator`).
- [ ] **Step 2: Implement `AppResets.kt` and `AppCoordinator.kt`** per spec §3.1–3.6, including:
  - init collectors in `scope`: auth observer (`SignedOut` → `resetAllStores()` + `_uiState.value = AppUiState()`, then `updateSync()`) and detail-policy `combine` (auth Active, server configured, activeTab, shift id/state, blind flag) calling `shiftDetailStore.clear()` / `scope.launch { shiftDetailStore.refresh(shiftId) }`;
  - `updateSync`/`restartSync` starting one `scope.launch { coroutineScope { launch initial refreshes; runChangeLoop(...) } }`;
  - `dispatchTopics` preserving the old branch order and conditions, launching refresh children of the sync `coroutineScope`;
  - `onForbidden = { sessionManager.refresh(); sessionManager.state.value !is AuthState.Active }`;
  - `onHostResumed`/`refreshAuth` cancelling the previous `authRefreshJob`;
  - awaiting action methods via `runOnAppScope(scope)`, fire-and-forget via `scope.launch`, sync pointer updates direct.
- [ ] **Step 3: Run GREEN:** `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.app.*" --tests "com.laffy.openpos.core.command.AppCommandsTest"` — expected PASS.
- [ ] **Step 4: Commit:** `git add` the new/changed files and docs; `git commit -m "refactor(android/app): add app coordinator and sign-out reset registry"`.

### Task 3: Wire `AppContainer` and shrink `OpenPosApp`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`

**Interfaces:**
- Consumes Task 2 `AppCoordinator`, `AppResets`, `appStoreResets`; `runOnAppScope`.
- Produces:
  - `AppContainer.coordinator: AppCoordinator`; `AppContainer.resets` built via `appStoreResets(...)`; old `init { scope.launch { sessionManager.state.collect ... } }` removed.
  - `OpenPosApp(container, modifier)` routing only; private `HostLifecycleEffect(coordinator)` forwarding `ON_START/ON_STOP/ON_RESUME`; private `WorkspaceHost(container, authState, onManagerApprovalVisibleChanged)` collecting workspace states and building `SalesActions` with coordinator method references; overlays hosted inside `WorkspaceHost`; `SecureWindowEffect`, `CheckingScreen`, `SecureWindowEffect`/`findActivity` kept.

- [ ] **Step 1: Rewrite `AppContainer`** per spec §3.6: construct stores, build `resets = appStoreResets(...)`, construct `coordinator = AppCoordinator(scope = scope, prefs = prefs, sessionManager = sessionManager, changes = { api() }, saleStore = saleStore, shiftStore = shiftStore, shiftDetailStore = shiftDetailStore, storeFeaturesStore = storeFeaturesStore, sessionCommands = sessionCommands, checkoutController = checkoutController, pendingOrdersController = pendingOrdersController, resetAllStores = resets::resetAll)`; remove the old `init` collector.
- [ ] **Step 2: Rewrite `OpenPosApp.kt`** per spec §3.7:
  - public `OpenPosApp` collects `coordinator.serverUrl`, `sessionManager.state`, `sessionManager.refreshError`; `remember(serverUrl) { ConnectController(container.prefs, container::probeHealth) }`; `HostLifecycleEffect(coordinator)`; `SecureWindowEffect(enabled = serverUrl != null && (authState is SignedOut || authState is Locked || managerApprovalVisible))`; `CompositionLocalProvider(LocalUserActivity provides container.sessionManager::onUserTouch)`; route to `ConnectScreen(onConnected = coordinator::onServerConnected)`, `CheckingScreen(onRetry = coordinator::refreshAuth, onChangeServer = coordinator::onChangeServer)`, `SignInScreen(onSignIn = coordinator::signIn, onChangeServer = coordinator::onChangeServer)`, or `WorkspaceHost`.
  - `WorkspaceHost` collects `coordinator.uiState`, `coordinator.serverUrl`, `saleStore`, `shiftStore`, `shiftDetailStore`, `sessionCommands.uiState`, `checkoutController`, `storeFeaturesStore`, `pendingOrdersController`; keeps Compose-local `closedShiftSummary`, `lastActive`, and builds `SalesActions` once with `remember(container, coordinator)`; preserves every existing UI copy/layout/overlay condition and uses coordinator methods for all write callbacks; no `rememberCoroutineScope` or `container.scope.launch` remains.
  - Delete the private 50-parameter `OpenPosApp(...)` overload.
- [ ] **Step 3: Compile + narrow tests** — `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.app.*"` then full verification below.
- [ ] **Step 4: Commit:** `git add` AppContainer/OpenPosApp; `git commit -m "refactor(android/app): shrink OpenPosApp to declarative shell over AppCoordinator"`.

### Task 4: Full Android verification

- [ ] **Step 1:** `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- [ ] **Step 2:** `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- [ ] **Step 3:** `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- [ ] **Step 4:** `git diff --check`
- [ ] **Step 5: Grep proofs** (from repo root):
  - `rg -n 'runChangeLoop|repeatOnLifecycle|REFRESH_TOPICS|rememberCoroutineScope|container\.scope|private fun OpenPosApp' apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` → no hits (`LaunchedEffect` remains only for `lastActive` identity retention in `WorkspaceHost`; no runtime policy).
  - `rg -n 'shiftDetailStore\.(clear|refresh)|runChangeLoop' apps/android/app/src/main/java/com/laffy/openpos/app` → only `AppCoordinator.kt` (OpenPosApp only collects `shiftDetailStore.state`).
  - `rg -n "AuthState.SignedOut" apps/android/app/src/main/java/com/laffy/openpos/app` → the teardown branch only in `AppCoordinator.kt`; `OpenPosApp.kt` uses `SignedOut` only for routing, `SecureWindowEffect`, and the `lastActive` reset.
- [ ] **Step 6:** Verify `git status` clean after commits; update docs if any implementation detail diverged from spec.

### Task 5: Push, PR, CI, merge

- [ ] **Step 1:** `git push -u origin HEAD`
- [ ] **Step 2:** Open PR against `master` with `Closes #106`, summary, spec/plan links, key decisions, exact test/build/lint evidence (body file outside the worktree).
- [ ] **Step 3:** Watch CI (`gh pr checks <pr> --repo Mirai3103/open-pos --watch`); fix failures caused by the change and re-push.
- [ ] **Step 4:** Squash-merge when green (`gh pr merge <pr> --repo Mirai3103/open-pos --squash`), verify issue #106 closed and record PR URL + merge SHA.
