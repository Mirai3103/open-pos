package com.laffy.openpos.core.state

import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

/** Epoch + generation snapshot of one in-flight read, issued by [RefreshGate] or [CommandGate]. */
data class RefreshTicket(val epoch: Long, val generation: Long)

/**
 * Tier-1 in-process epoch/generation gate for read-only stores.
 *
 * [begin] starts a new read generation; only the latest generation of the current
 * epoch is accepted by [isCurrent]. [advanceEpoch] invalidates every in-flight read
 * on clear/reset/sign-out.
 */
class RefreshGate {
    private val epoch = AtomicLong(0L)
    private val generation = AtomicLong(0L)

    fun epoch(): Long = epoch.get()

    fun begin(): RefreshTicket {
        val epochAtStart = epoch.get()
        return RefreshTicket(epochAtStart, generation.incrementAndGet())
    }

    fun isCurrent(ticket: RefreshTicket): Boolean =
        epoch.get() == ticket.epoch && generation.get() == ticket.generation

    fun isLatest(ticket: RefreshTicket): Boolean =
        generation.get() == ticket.generation

    fun isEpochCurrent(epochAtStart: Long): Boolean = epoch.get() == epochAtStart

    fun advanceEpoch() {
        epoch.incrementAndGet()
        generation.incrementAndGet()
    }
}

/** Result of a completed [CommandGate.runCommand] call: the command value plus the epoch it started in. */
data class CommandRun<T>(val value: T, val epoch: Long)

/**
 * Tier-2 in-process gate for stores with serialized commands and coalesced deferred
 * refreshes.
 *
 * - Refreshes start through [beginRefresh] and only apply while
 *   [isRefreshCurrent]; a refresh arriving during a command stores its payload via
 *   [deferRefresh] instead of reading.
 * - [runCommand] enforces single-flight command execution and bumps
 *   [commandVersion] for stale-read detection.
 * - Deferred payloads are merged by the constructor's `mergeDeferred` and handed to
 *   `onDeferred` after the command releases, only when the epoch captured at command
 *   acquisition is still current. [reset] advances the epoch, so a sign-out/reset
 *   mid-command drops its deferred refresh.
 */
class CommandGate<D : Any>(
    private val mergeDeferred: (existing: D?, incoming: D) -> D,
) {
    private val refresh = RefreshGate()
    private val commandInFlight = AtomicBoolean(false)
    private val commandVersion = AtomicLong(0L)
    private val deferredLock = Any()
    private var deferred: D? = null

    fun epoch(): Long = refresh.epoch()

    fun beginRefresh(): RefreshTicket = refresh.begin()

    fun isLatestRefresh(ticket: RefreshTicket): Boolean = refresh.isLatest(ticket)

    fun isRefreshCurrent(ticket: RefreshTicket): Boolean = refresh.isCurrent(ticket)

    fun isEpochCurrent(epochAtStart: Long): Boolean = refresh.isEpochCurrent(epochAtStart)

    fun isCommandInFlight(): Boolean = commandInFlight.get()

    fun commandVersion(): Long = commandVersion.get()

    fun isCommandVersionCurrent(versionAtStart: Long): Boolean =
        commandVersion.get() == versionAtStart

    fun deferRefresh(payload: D) {
        synchronized(deferredLock) {
            deferred = mergeDeferred(deferred, payload)
        }
    }

    /** Advances the epoch and discards any pending deferred refresh (reset/sign-out). */
    fun reset() {
        refresh.advanceEpoch()
        synchronized(deferredLock) {
            deferred = null
        }
    }

    /**
     * Runs one command at a time. Returns `null` without invoking callbacks or [block]
     * when another command is already in flight.
     *
     * The command lock is always released in `finally`; exceptions (including
     * [kotlinx.coroutines.CancellationException]) propagate unchanged and skip the
     * deferred drain. After a normal completion, the merged deferred payload is drained
     * only if the epoch captured at acquisition is still current.
     */
    suspend fun <T> runCommand(
        onAcquired: () -> Unit = {},
        onReleased: () -> Unit = {},
        block: suspend (epochAtStart: Long) -> T,
        onDeferred: suspend (D) -> Unit,
    ): CommandRun<T>? {
        if (!commandInFlight.compareAndSet(false, true)) return null
        val epochAtStart = refresh.epoch()
        commandVersion.incrementAndGet()
        val value: T
        try {
            onAcquired()
            value = block(epochAtStart)
        } finally {
            commandVersion.incrementAndGet()
            commandInFlight.set(false)
            onReleased()
        }
        val pending = if (refresh.isEpochCurrent(epochAtStart)) takeDeferred() else discardDeferred()
        if (pending != null) {
            onDeferred(pending)
        }
        return CommandRun(value, epochAtStart)
    }

    private fun takeDeferred(): D? = synchronized(deferredLock) {
        val pending = deferred
        deferred = null
        pending
    }

    private fun discardDeferred(): D? = synchronized(deferredLock) {
        deferred = null
        null
    }
}
