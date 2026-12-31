# Android State Gates Design

Date: 2026-12-30
Status: implemented
Issue: #107

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

Five Android stores hand-roll epoch counters, refresh generations, single-flight
command locks, and coalesced deferred refreshes. At `de1d4621` (after #104 and
#109 landed) the duplication and drift are:

- `feature/sales/SaleStore.kt` keeps `commandInFlight`, `commandVersion`,
  `epoch`, `refreshGeneration`, a synchronized deferred topic set, and its own
  `readCatching`; `clearInMemoryState()` advances epoch/generation and clears
  deferred topics.
- `feature/shift/ShiftStore.kt` keeps the same five primitives with a boolean
  `deferredRefresh`, and drains it after a command **without** the epoch check
  `SaleStore` performs (`SaleStore.kt:448` vs `ShiftStore.kt:430`). On sign-out
  (`reset()`), an old in-flight command finishing later can therefore trigger a
  refresh that repopulates shift state for the signed-out session.
- `feature/shift/ShiftDetailStore.kt` and
  `core/features/StoreFeaturesStore.kt` each duplicate `epoch` +
  `refreshGeneration` stale-response discarding with hand-written checks.
- `feature/pending/PendingOrdersController.kt` keeps a custom synchronized
  `epoch` + close-token lock.

The goal is one compact, in-process two-tier gate in `core/state/` so the four
stores delegate stale-response dropping, single-flight command locking,
deferred-refresh coalescing, and the epoch guard for post-command refresh
draining. Observable state, errors, retry behavior, and existing request-id
semantics must not change, except the documented `ShiftStore` sign-out guard
fix.

## 2. Goals, Non-goals, Constraints

### Goals

1. `core/state/RefreshGate` owns epoch + generation for read-only refresh
   stores (`StoreFeaturesStore`, `ShiftDetailStore`) without forcing them to
   carry command/deferred-refresh machinery.
2. `core/state/CommandGate<D>` owns single-flight command state, command
   version, refresh generation/epoch, and coalesced deferred refresh for
   `SaleStore` and `ShiftStore`. It keeps `CancellationException` propagation
   and drains a deferred refresh only when the command's captured epoch is
   still current.
3. Fix the `ShiftStore` drift: `reset()` during a command discards that stale
   command's deferred refresh (same epoch guard as `SaleStore`), closing the
   sign-out race.
4. Centralize `readCatching` (read failure capture that always rethrows
   `CancellationException`) in `core/state`.
5. One dedicated JVM concurrency test suite covers overlapping
   refresh/command interleavings, stale-response drop, `CancellationException`
   propagation, and mid-command `reset()`.

### Non-goals

- No UI changes, dialogs, shift workflow (#103), Service Session consolidation
  (#105), realtime/app coordinator (#106), or request-id semantics (#104).
- No `PendingOrdersController` behavior change (see 3.6).
- No server/web/guest/desktop/launcher edits, no Gradle/dependency changes, no
  new dependencies.

### Constraints

- `apps/android/AGENTS.md` is binding: minSdk 24, no Play Services, no offline
  write queue, PINs never stored/logged, JVM unit tests only.
- Existing invariants: preserve every `StateFlow` projection, error notice,
  retry/idempotency rule, and `AppCommands` behavior.
- Scope: `apps/android/**` plus this spec and its plan.

## 3. Decisions and Approaches

### 3.1 Two-tier split **[call]**

- **Tier 1 `RefreshGate`**: epoch + generation only. `begin()` captures the
  epoch and bumps generation; `isCurrent(ticket)` accepts a result only when
  both are unchanged; `advanceEpoch()` invalidates everything (clear/reset).
  `StoreFeaturesStore` and `ShiftDetailStore` use only this.
- **Tier 2 `CommandGate<D>`**: composes a tier-1 gate with
  `commandInFlight`, `commandVersion`, and a deferred payload slot. It owns
  `runCommand(...)` so both stores share the exact same acquire/release/drain
  sequence and cannot drift again.

Alternatives rejected:
- One mega-gate for all four stores: read-only stores would pay for
  command/deferred concepts they never use.
- Keep per-store loops and only extract a bag of `AtomicLong`s: the
  `ShiftStore` drift came from callers re-implementing the protocol; a
  primitive bag would leave the same risk.

### 3.2 Refresh protocol inside `CommandGate` **[call]**

A refresh loop remains in the store because read fan-out and apply logic are
store-specific, but every concurrency decision goes through the gate:
`beginRefresh()`, `isLatestRefresh(ticket)`, `isCommandInFlight()`,
`commandVersion()`, `isCommandVersionCurrent(versionAtStart)`,
`isEpochCurrent(epochAtStart)`, `isRefreshCurrent(ticket)`, and
`deferRefresh(payload)`. This preserves the existing loop semantics:

- superseded generations exit immediately;
- a refresh arriving during a command (or a command starting during a read)
  records its payload through the merge function and returns;
- a command version change without an in-flight command re-runs the read
  (`continue`);
- `coroutineContext.ensureActive()` remains at the top of each loop so caller
  cancellation is honored.

### 3.3 `runCommand` contract **[call]**

```kotlin
suspend fun <T> runCommand(
    onAcquired: () -> Unit = {},
    onReleased: () -> Unit = {},
    block: suspend (epochAtStart: Long) -> T,
    onDeferred: suspend (D) -> Unit,
): CommandRun<T>?
```

- Single-flight: returns `null` without running callbacks or `block` when a
  command is already in flight.
- On acquisition: captures the epoch, bumps `commandVersion`, calls
  `onAcquired` (busy state / self-close bookkeeping).
- Runs `block(epochAtStart)` with the command lock held. `block` exceptions
  propagate unchanged after `finally` bumps `commandVersion`, releases the
  lock, and calls `onReleased`. In particular `CancellationException`
  propagates, and no deferred drain runs.
- After normal completion and release, if the acquired epoch is still current,
  the merged deferred payload (if any) is taken and passed to `onDeferred`.
  If `reset()` advanced the epoch during the command, the deferred payload is
  discarded and `onDeferred` is not called — this is the sign-out guard.
- `reset()` advances epoch + generation and clears any pending deferred
  payload ([call]: discard, rather than carry a stale payload into a future
  command).

### 3.4 Coalescing payloads stay store-specific **[call]**

`CommandGate<D>` takes `mergeDeferred: (existing: D?, incoming: D) -> D`.

- `SaleStore` uses `D = DeferredRefresh(topics: Set<String>, includeShift:
  Boolean, activeOnly: Boolean)`. Merge is topic-set union; `includeShift` is
  true only if an existing payload requested it or the incoming payload
  requests it while containing `TOPIC_SHIFT`; `activeOnly` is OR-ed. This
  matches the previous `deferredTopics`/`deferredIncludeShift`/
  `deferredActiveRefresh` rules on drain. `onDeferred` calls
  `refresh(topics, includeShift)` or `refreshActiveSession()` exactly as
  before.
- `ShiftStore` uses `D = Unit` with `{ _, _ -> Unit }`. Any deferral coalesces
  to one pending refresh. `onDeferred` calls `refresh()`.

The gate never interprets the payload, so `SaleStore`'s topic-set semantics
and `ShiftStore`'s boolean semantics stay intact without a bloated
abstraction.

### 3.5 `ShiftStore` sign-out fix **[call]**

`ShiftStore.reset()` now calls `gate.reset()`. The old command finishing after
`reset()` sees a stale epoch and therefore does **not** run the deferred
`refresh()`; previously it did, allowing a signed-out store to fetch and
apply `currentShift` again. The existing test
`deferredRefreshAfterResetStillDrainsWhenOldCommandFinishes` pinned the bug
and is rewritten to assert the refresh is dropped (state stays reset,
`onShiftChanged` is not invoked). A matching `SaleStore` sign-out deferred
refresh test is added to the dedicated suite.

### 3.6 `PendingOrdersController` stays as-is **[call]**

It is intentionally not migrated. Its synchronized `epoch` guards ref-counted
`inFlightCounts`, a single-flight close session with a close token, and
per-operation `synchronized(lock)` updates; it has no refresh generation or
deferred-refresh coalescing. Adopting only an epoch wrapper would either
duplicate locking or expose an awkward hybrid, and Service Session
consolidation (#105) owns its fulfill/close lifecycle. Leaving it unchanged
keeps this refactor scoped to the four stores named in the issue's Done-when
list and does not preempt #105.

### 3.7 `readCatching` **[call]**

Move the identical `readCatching` from `SaleStore` and `ShiftStore` into
`core/state/ReadCatching.kt` as a top-level `suspend fun <T> readCatching(...)`.
`StoreFeaturesStore` uses it too (same semantics: capture non-cancellation
failures, rethrow `CancellationException`).

## 4. Interface

```kotlin
package com.laffy.openpos.core.state

data class RefreshTicket(val epoch: Long, val generation: Long)

class RefreshGate {
    fun epoch(): Long
    fun begin(): RefreshTicket
    fun isCurrent(ticket: RefreshTicket): Boolean
    fun isLatest(ticket: RefreshTicket): Boolean
    fun isEpochCurrent(epochAtStart: Long): Boolean
    fun advanceEpoch()
}

data class CommandRun<T>(val value: T, val epoch: Long)

class CommandGate<D : Any>(
    private val mergeDeferred: (existing: D?, incoming: D) -> D,
) {
    fun epoch(): Long
    fun beginRefresh(): RefreshTicket
    fun isLatestRefresh(ticket: RefreshTicket): Boolean
    fun isRefreshCurrent(ticket: RefreshTicket): Boolean
    fun isEpochCurrent(epochAtStart: Long): Boolean
    fun isCommandInFlight(): Boolean
    fun commandVersion(): Long
    fun isCommandVersionCurrent(versionAtStart: Long): Boolean
    fun deferRefresh(payload: D)
    fun reset()
    suspend fun <T> runCommand(
        onAcquired: () -> Unit = {},
        onReleased: () -> Unit = {},
        block: suspend (epochAtStart: Long) -> T,
        onDeferred: suspend (D) -> Unit,
    ): CommandRun<T>?
}

suspend fun <T> readCatching(block: suspend () -> T): Result<T>
```

## 5. Implementation

- Create `core/state/StateGates.kt` (gates + tickets) and
  `core/state/ReadCatching.kt`.
- `StoreFeaturesStore`: replace `epoch`/`refreshGeneration` with
  `RefreshGate`; `refresh()` uses `begin`/`isCurrent` + `readCatching`;
  `reset()` calls `advanceEpoch()` then clears state.
- `ShiftDetailStore`: replace counters with `RefreshGate`; all state updates,
  cancellation cleanup, success/error apply, and 403 check use `isCurrent`;
  `clear()` calls `advanceEpoch()`.
- `ShiftStore`: replace five primitives with `CommandGate<Unit>` + merge
  `{ _, _ -> Unit }`; refresh loop uses gate primitives + `deferRefresh(Unit)`;
  `runSerializedCommandInScope` uses `gate.runCommand` (busy on/off hooks);
  `reset()` calls `gate.reset()`; command-body epoch checks use
  `gate.isEpochCurrent`; `refreshCurrentShiftLocked` guards on
  `gate.isEpochCurrent`; delete private `readCatching`.
- `SaleStore`: replace counters + deferred lock/fields with
  `CommandGate<DeferredRefresh>`; `executeRefresh` uses gate primitives;
  `runCommandWithEpoch` runs through `gate.runCommand` and keeps
  `selfClosingSessionId` cleanup only when this call acquired the command;
  `clearInMemoryState()` calls `gate.reset()`; `refreshStoreProfile`,
  `applyActiveIfMatches`, `rereadActiveSessionReturning`,
  `followMergedSession` (passes `RefreshTicket?`), and command blocks use
  `gate.isEpochCurrent`/`isRefreshCurrent`; delete private `readCatching`,
  `recordDeferred`, `drainDeferred`.
- `PendingOrdersController`: unchanged.

Callers/observables stay unchanged; no constructor signature changes.

## 6. Test Strategy

- New `app/src/test/java/com/laffy/openpos/core/state/StateGatesTest.kt`: the
  one dedicated JVM concurrency suite for this issue, covering:
  - `RefreshGate` stale generation/epoch invalidation;
  - `CommandGate` single-flight, deferred merge, post-command drain, and
    drop on mid-command `reset()`;
  - `CancellationException` propagation and lock release;
  - store interleavings: `SaleStore` refresh/command overlap and sign-out
    deferred drop, `ShiftStore` refresh/command overlap and sign-out deferred
    drop, `ShiftDetailStore` stale response/cancellation/clear,
    `StoreFeaturesStore` stale response/reset.
- Existing store/controller tests remain green; the one `ShiftStoreTest`
  test pinning the buggy post-reset drain is updated to the fixed behavior.

## 7. Verification

- `cd apps/android && ./gradlew.bat --console=plain :app:testDebugUnitTest`
- `cd apps/android && ./gradlew.bat --console=plain :app:assembleDebug`
- `cd apps/android && ./gradlew.bat --console=plain :app:lintDebug`
- `git diff --check`
- Grep proof: no `AtomicLong`/`AtomicBoolean`/`deferredLock`/`deferredRefresh`
  /`commandInFlight`/`refreshGeneration` in `SaleStore`, `ShiftStore`,
  `ShiftDetailStore`, `StoreFeaturesStore`; `ShiftDetailStore` and
  `StoreFeaturesStore` import `core.state.RefreshGate`; `SaleStore` and
  `ShiftStore` use `core.state.CommandGate`.
