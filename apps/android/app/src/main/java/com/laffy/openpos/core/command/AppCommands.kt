package com.laffy.openpos.core.command

import com.laffy.openpos.core.network.PosApiException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import java.io.IOException

/**
 * One named command position whose retries share a UUIDv7 `request_id` while the
 * intent is identical. Slots are declared by the feature that owns the command.
 *
 * @param sessionScoped when `true` (default), switching the active Service Session
 * forgets this slot's ticket.
 */
class CommandSlot<K : Any>(
    val name: String,
    val sessionScoped: Boolean = true,
) {
    override fun toString(): String = "CommandSlot($name)"
}

/** A request id issued for one slot + intent pair. Complete it with [AppCommands.succeed]/[AppCommands.fail]. */
class CommandTicket<K : Any> internal constructor(
    internal val slot: CommandSlot<K>,
    internal val intent: K,
    val requestId: String,
)

enum class CommandFailureKind { Retryable, Permanent }

/**
 * Classifies a failed command:
 * - permanent 4xx (including 409): the server rejected it, so the next attempt mints a new id;
 * - unknown outcomes (no response, 502/503/504), other 5xx, and IO failures: keep the id
 *   so an identical retry is deduplicated by the server;
 * - any other error: treat as permanent.
 */
fun classifyCommandFailure(error: Throwable): CommandFailureKind = when (error) {
    is PosApiException -> {
        val status = error.statusCode
        if (status != null && status in 400..499) CommandFailureKind.Permanent else CommandFailureKind.Retryable
    }
    is IOException -> CommandFailureKind.Retryable
    else -> CommandFailureKind.Permanent
}

/**
 * Unified command runtime: intent-keyed UUIDv7 request id preservation, failure and
 * Service Session reset rules, and non-cancellable execution on the application [scope].
 */
class AppCommands(
    val scope: CoroutineScope,
    private val newId: () -> String = ::newRequestId,
) {
    private val lock = Any()
    private var sessionBound = false
    private var serviceSessionId: String? = null
    private val intents = HashMap<CommandSlot<*>, Any>()
    private val ids = HashMap<CommandSlot<*>, String>()

    /** Returns a ticket reusing the slot's request id while [intent] matches, or mints a new one. */
    fun <K : Any> request(slot: CommandSlot<K>, intent: K): CommandTicket<K> = synchronized(lock) {
        val existing = ids[slot]
        if (existing != null && intents[slot] == intent) {
            return CommandTicket(slot, intent, existing)
        }
        val minted = newId()
        intents[slot] = intent
        ids[slot] = minted
        CommandTicket(slot, intent, minted)
    }

    /** The command completed: the next identical intent must mint fresh. */
    fun <K : Any> succeed(ticket: CommandTicket<K>) {
        synchronized(lock) {
            if (
                intents[ticket.slot] == ticket.intent &&
                ids[ticket.slot] == ticket.requestId
            ) {
                intents.remove(ticket.slot)
                ids.remove(ticket.slot)
            }
        }
    }

    /** Applies the failure reset rule: permanent 4xx/409 clears the slot; transient/unknown keeps it. */
    fun <K : Any> fail(ticket: CommandTicket<K>, error: Throwable) {
        if (classifyCommandFailure(error) == CommandFailureKind.Permanent) {
            succeed(ticket)
        }
    }

    /** Forgets [slot] unconditionally (explicit reset/dismiss). */
    fun <K : Any> clear(slot: CommandSlot<K>) {
        synchronized(lock) {
            intents.remove(slot)
            ids.remove(slot)
        }
    }

    /** A brand-new id for one-shot commands that do not preserve retries. */
    fun freshId(): String = newId()

    /**
     * Tracks the active Service Session. Whenever it changes (opened, switched,
     * merged, closed, or cleared) every session-scoped slot is forgotten; slots that
     * opt out with `sessionScoped = false` keep their tickets.
     */
    fun bindServiceSession(sessionId: String?) {
        synchronized(lock) {
            if (sessionBound && sessionId == serviceSessionId) return
            sessionBound = true
            serviceSessionId = sessionId
            val iterator = ids.keys.iterator()
            while (iterator.hasNext()) {
                val slot = iterator.next()
                if (slot.sessionScoped) {
                    iterator.remove()
                    intents.remove(slot)
                }
            }
        }
    }

    /** Forgets every ticket (sign-out). */
    fun clearAll() {
        synchronized(lock) {
            intents.clear()
            ids.clear()
        }
    }

    /**
     * Runs [block] on the application [scope] and awaits its value in the caller.
     * Cancelling the caller cancels only this await: the app-scope command keeps running
     * to completion. [CancellationException] still propagates to the caller, including
     * when the app scope itself is cancelled or [block] throws it.
     */
    suspend fun <T> run(block: suspend () -> T): T = runOnAppScope(scope, block)
}

/**
 * Runs [block] on the application [scope] and awaits its value in the caller.
 * Cancelling the caller cancels only this await: the app-scope command keeps running
 * to completion. [CancellationException] still propagates to the caller, including
 * when the app scope itself is cancelled or [block] throws it.
 */
suspend fun <T> runOnAppScope(scope: CoroutineScope, block: suspend () -> T): T {
    val outcome = CompletableDeferred<T>()
    val job = scope.launch {
        try {
            outcome.complete(block())
        } catch (e: CancellationException) {
            outcome.completeExceptionally(e)
            throw e
        } catch (e: Throwable) {
            outcome.completeExceptionally(e)
        }
    }
    job.invokeOnCompletion { cause ->
        if (!outcome.isCompleted) {
            outcome.completeExceptionally(cause ?: CancellationException("Command cancelled"))
        }
    }
    job.join()
    return outcome.await()
}
