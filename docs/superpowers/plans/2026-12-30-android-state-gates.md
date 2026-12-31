# Android State Gates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Centralize epoch/generation stale-response gating and single-flight command/deferred-refresh gating in `core/state/`, fix `ShiftStore`'s missing sign-out epoch guard, and prove the concurrency behavior with one dedicated JVM test suite.

**Architecture:** Two tiers: `RefreshGate` (epoch + generation) for `StoreFeaturesStore`/`ShiftDetailStore`, and `CommandGate<D>` (single-flight command + command version + epoch/generation + coalesced deferred payload) for `SaleStore`/`ShiftStore`. `readCatching` shared alongside. `PendingOrdersController` stays unchanged until #105.

**Tech Stack:** Kotlin 2.5, kotlinx.coroutines 1.11, JUnit 4, Gradle 9.6 / AGP 9.5.

**Spec:** `docs/superpowers/specs/2026-12-30-android-state-gates-design.md`

## Global Constraints

- Edit only `apps/android/**` and the two `docs/superpowers/` files; no server/web/guest/desktop/launcher changes.
- minSdk 24, no Play Services, no new dependencies, no Gradle/version/R8 changes.
- Never queue writes offline; PINs never stored/logged; JVM unit tests only.
- Preserve all existing observable StateFlows, notices, retry/request-id semantics, and `AppCommands` behavior.
- Delete obsolete symbols completely; no shims or re-exports.
- Only `ShiftStore` behavior changes: post-command deferred refresh is dropped when `reset()` advanced the epoch mid-command.

## Review Focus

1. A refresh arriving during a command defers and coalesces (SaleStore topic union/includeShift/activeOnly; ShiftStore boolean), then runs after the command; a refresh superseded by a newer generation or reset is discarded.
2. `ShiftStore` sign-out (`reset()`) mid-command drops the stale command's deferred refresh instead of fetching `currentShift` after sign-out (matching SaleStore).
3. Cancellation: `readCatching` and gate `runCommand`/refresh loops propagate `CancellationException`; `runCommand` always releases command single-flight/busy state in `finally`; caller cancellation in SaleStore unwedges the store; `ShiftStore` commands still run on `AppCommands.scope`.
4. Double-tap/self-close bookkeeping: a busier second close returns without acquiring and never clears the first command's `selfClosedSessionId`; error reread/follow logic sees the same epoch guards.
5. `ShiftDetailStore` cancellation cleanup and stale 403 notification only apply when the ticket is still current; `clear()` drops in-flight results; `StoreFeaturesStore` reset fails closed.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `app/src/main/java/com/laffy/openpos/core/state/StateGates.kt` | Create | `RefreshTicket`, `RefreshGate`, `CommandRun`, `CommandGate<D>` |
| `app/src/main/java/com/laffy/openpos/core/state/ReadCatching.kt` | Create | Shared `readCatching` preserving cancellation |
| `app/src/test/java/com/laffy/openpos/core/state/StateGatesTest.kt` | Create | Dedicated JVM concurrency suite |
| `feature/shift/ShiftDetailStore.kt` | Modify | Delegate stale-response/clear gating to `RefreshGate` |
| `core/features/StoreFeaturesStore.kt` | Modify | Delegate stale-response/reset gating to `RefreshGate` |
| `feature/shift/ShiftStore.kt` | Modify | Delegate to `CommandGate<Unit>`; fix post-reset deferred drain |
| `feature/sales/SaleStore.kt` | Modify | Delegate to `CommandGate<DeferredRefresh>`; remove duplicated primitives |
| `feature/shift/ShiftStoreTest.kt` | Modify | Rewrite post-reset deferred refresh test to assert drop |
| `docs/superpowers/specs/2026-12-30-android-state-gates-design.md` | Create | Design doc |
| `docs/superpowers/plans/2026-12-30-android-state-gates.md` | Create | This plan |

---

### Task 1: `core/state` gates and `readCatching`

**Review:** per-task — concurrency

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/core/state/StateGates.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/core/state/ReadCatching.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/state/StateGatesTest.kt`

**Interfaces:**
- Produces `RefreshTicket(epoch, generation)`, `RefreshGate` (`epoch`, `begin`, `isCurrent`, `isLatest`, `isEpochCurrent`, `advanceEpoch`), `CommandRun<T>(value, epoch)`, `CommandGate<D : Any>(mergeDeferred)` with `epoch`, `beginRefresh`, `isLatestRefresh`, `isRefreshCurrent`, `isEpochCurrent`, `isCommandInFlight`, `commandVersion`, `isCommandVersionCurrent`, `deferRefresh`, `reset`, `runCommand(onAcquired, onReleased, block, onDeferred): CommandRun<T>?`; top-level `readCatching`.

- [ ] **Step 1: Write failing `StateGatesTest` gate cases**
  - `RefreshGate`: two `begin()` tickets; only latest `isCurrent`; `advanceEpoch()` invalidates; new ticket epoch advanced.
  - `CommandGate`: second `runCommand` while first suspended returns null without running block/callbacks; `deferRefresh` merge is applied before `onDeferred` after release; reset mid-command drops deferred and `onDeferred` is not invoked; `CancellationException` from block propagates, `onReleased` runs, next command acquires, deferred not drained.
- [ ] **Step 2: Run `:app:testDebugUnitTest --tests "*StateGatesTest"` and confirm RED (unresolved `core.state` symbols).**
- [ ] **Step 3: Implement `StateGates.kt` and `ReadCatching.kt` per spec §4/§3.3.**
- [ ] **Step 4: Run `StateGatesTest` and confirm GREEN.**
- [ ] **Step 5: Commit** (`feat(android/state): add refresh and command gates`).

### Task 2: `StoreFeaturesStore` and `ShiftDetailStore` delegation

**Review:** per-task — concurrency

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt`
- Test: extend `StateGatesTest` with store stale-response/cancellation/clear cases

**Interfaces:**
- Consumes `RefreshGate`, `readCatching` from Task 1.
- Produces unchanged constructor/state contracts; no raw `AtomicLong` counters.

- [ ] **Step 1: Add failing store cases to `StateGatesTest`** (or rely on existing `StoreFeaturesStoreTest`/`ShiftDetailStoreTest` plus add interleaving cases here): stale refresh superseded, clear drops in-flight fetch, cancellation cleanup does not clobber newer refresh.
- [ ] **Step 2: Replace counters with `RefreshGate`** in both stores (`begin`/`isCurrent`/`advanceEpoch`; `StoreFeaturesStore.refresh` uses `readCatching`).
- [ ] **Step 3: Run `StateGatesTest`, `StoreFeaturesStoreTest`, `ShiftDetailStoreTest`; confirm GREEN.**
- [ ] **Step 4: Commit** (`refactor(android/state): delegate read-store epochs to RefreshGate`).

### Task 3: `SaleStore` and `ShiftStore` command gate delegation + sign-out fix

**Review:** per-task — concurrency

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt`
- Modify: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftStoreTest.kt`
- Test: extend `StateGatesTest` with SaleStore/ShiftStore overlap and sign-out deferred drop cases

**Interfaces:**
- Consumes `CommandGate<D>`, `RefreshTicket`, `readCatching` from Task 1.
- Produces unchanged store constructors/methods/results; `SaleStore` uses `CommandGate<DeferredRefresh>` with topic-union merge; `ShiftStore` uses `CommandGate<Unit>`.

- [ ] **Step 1: Add failing concurrency cases to `StateGatesTest`**:
  - SaleStore: refresh started before command defers and runs after command; mid-command `clearInMemoryState()` drops deferred refresh and command result handling.
  - ShiftStore: mid-command `reset()` then post-reset refresh defers; old command finishes → no `currentShift` read, state stays `ShiftState()`, `onShiftChanged` not called.
- [ ] **Step 2: Rewrite `ShiftStoreTest.deferredRefreshAfterResetStillDrainsWhenOldCommandFinishes`** to expect drop (`refreshCalls == 0`, state reset) and rename to `deferredRefreshAfterResetIsDroppedWhenOldCommandFinishes`.
- [ ] **Step 3: Implement `SaleStore` migration** per spec §5: `CommandGate<DeferredRefresh>` merge matching old topic/includeShift/activeOnly rules; `executeRefresh` loop via gate; `runCommandWithEpoch` via `gate.runCommand` with acquired-only `selfClosedSessionId` cleanup; `followMergedSession` takes `RefreshTicket?`; `clearInMemoryState()` calls `gate.reset()`; all epoch checks via gate; delete `recordDeferred`/`drainDeferred`/private `readCatching`.
- [ ] **Step 4: Implement `ShiftStore` migration** per spec §5: `CommandGate<Unit>`; refresh loop via gate; `runSerializedCommandInScope` via `gate.runCommand`; `reset()` calls `gate.reset()`; epoch checks via gate; delete private `readCatching`.
- [ ] **Step 5: Run narrow tests (`*StateGatesTest`, `*SaleStoreTest`, `*ShiftStoreTest`, `*ShiftDetailStoreTest`, `*StoreFeaturesStoreTest`, `*PendingOrdersControllerTest`) and confirm GREEN before editing further.**
- [ ] **Step 6: Commit** (`refactor(android/state): centralize command and deferred-refresh gates`).

### Task 4: Verification and delivery

- [ ] **Step 1: Grep proof** — no `AtomicLong`/`AtomicBoolean`/`deferredLock`/`deferredRefresh`/`commandInFlight`/`refreshGeneration` left in the four stores; `PendingOrdersController` untouched.
- [ ] **Step 2: Run after last edit**:
  - `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
  - `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
  - `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
  - `git diff --check`
- [ ] **Step 3: Verify every issue #107 Done-when checkbox; commit docs/any final updates; push; open PR with `Closes #107`; wait for green CI; squash merge; verify issue closed.**
