package com.laffy.openpos.core.command

import com.laffy.openpos.core.network.PosApiException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

@OptIn(ExperimentalCoroutinesApi::class)
class AppCommandsTest {
    private val slotA = CommandSlot<String>("a")
    private val slotB = CommandSlot<String>("b")
    private val independentSlot = CommandSlot<String>("independent", sessionScoped = false)

    private fun counter(prefix: String = "id-"): () -> String {
        var n = 0
        return { "$prefix${++n}" }
    }

    private fun commands(
        scope: CoroutineScope,
        prefix: String = "id-",
    ): AppCommands = AppCommands(scope, counter(prefix))

    @Test
    fun identicalIntentReusesRequestIdAndIntentChangeMintsFresh() = runTest {
        val commands = commands(backgroundScope)

        val first = commands.request(slotA, "intent-1")
        val same = commands.request(slotA, "intent-1")
        assertEquals(first.requestId, same.requestId)
        assertEquals("id-1", first.requestId)

        val changed = commands.request(slotA, "intent-2")
        assertNotEquals(first.requestId, changed.requestId)
        assertEquals("id-2", changed.requestId)
    }

    @Test
    fun succeedClearsSlotSoIdenticalIntentMintsFreshAndStaleTicketDoesNotClearNewerTicket() = runTest {
        val commands = commands(backgroundScope)

        val first = commands.request(slotA, "intent-1")
        commands.succeed(first)
        val afterSuccess = commands.request(slotA, "intent-1")
        assertEquals("id-2", afterSuccess.requestId)
        assertNotEquals(first.requestId, afterSuccess.requestId)

        // A stale completion for an older intent must not clear the newer ticket.
        val newer = commands.request(slotA, "intent-2")
        commands.succeed(afterSuccess)
        assertEquals(newer.requestId, commands.request(slotA, "intent-2").requestId)

        commands.succeed(newer)
        assertEquals("id-4", commands.request(slotA, "intent-2").requestId)
    }

    @Test
    fun failKeepsIdForUnknownAndTransientErrorsAndClearsForPermanent4xx() = runTest {
        val commands = commands(backgroundScope, prefix = "req-")

        val unknown = commands.request(slotA, "intent")
        commands.fail(unknown, PosApiException(null, "NETWORK_ERROR", "timeout"))
        assertEquals("req-1", commands.request(slotA, "intent").requestId)

        val gateway = commands.request(slotA, "intent")
        commands.fail(gateway, PosApiException(504, "GATEWAY_TIMEOUT", "timeout"))
        assertEquals("req-1", commands.request(slotA, "intent").requestId)

        val server = commands.request(slotA, "intent")
        commands.fail(server, PosApiException(500, "INTERNAL_ERROR", "boom"))
        assertEquals("req-1", commands.request(slotA, "intent").requestId)

        val io = commands.request(slotA, "intent")
        commands.fail(io, IOException("socket closed"))
        assertEquals("req-1", commands.request(slotA, "intent").requestId)

        for (status in listOf(400, 403, 404, 409, 422)) {
            val before = commands.request(slotA, "intent")
            val after = commands.request(slotB, "other")
            commands.fail(before, PosApiException(status, "REJECTED", "rejected"))
            val fresh = commands.request(slotA, "intent")
            assertNotEquals(before.requestId, fresh.requestId)
            assertEquals(fresh.requestId, commands.request(slotA, "intent").requestId)
            assertTrue(after.requestId.isNotEmpty())
        }
    }

    @Test
    fun bindServiceSessionClearsSessionScopedSlotsAndKeepsSessionIndependentSlots() = runTest {
        val commands = commands(backgroundScope)
        commands.bindServiceSession("s-1")

        val scoped = commands.request(slotA, "intent")
        val independent = commands.request(independentSlot, "intent")

        // Same session keeps both ids.
        commands.bindServiceSession("s-1")
        assertEquals(scoped.requestId, commands.request(slotA, "intent").requestId)
        assertEquals(independent.requestId, commands.request(independentSlot, "intent").requestId)

        // Switching session forgets the session-scoped id but keeps the independent one.
        commands.bindServiceSession("s-2")
        val scopedAfterSwitch = commands.request(slotA, "intent")
        assertNotEquals(scoped.requestId, scopedAfterSwitch.requestId)
        assertEquals(independent.requestId, commands.request(independentSlot, "intent").requestId)

        // Closing/clearing the session also forgets the session-scoped id.
        commands.bindServiceSession(null)
        assertNotEquals(scopedAfterSwitch.requestId, commands.request(slotA, "intent").requestId)
    }

    @Test
    fun clearAndClearAllForgetTickets() = runTest {
        val commands = commands(backgroundScope)
        val first = commands.request(slotA, "intent")
        commands.clear(slotA)
        assertNotEquals(first.requestId, commands.request(slotA, "intent").requestId)

        commands.bindServiceSession("s-1")
        val scoped = commands.request(slotA, "intent")
        val independent = commands.request(independentSlot, "intent")
        commands.clearAll()
        assertNotEquals(scoped.requestId, commands.request(slotA, "intent").requestId)
        assertNotEquals(independent.requestId, commands.request(independentSlot, "intent").requestId)
    }

    @Test
    fun freshIdReturnsANewMintEveryCall() = runTest {
        val commands = commands(backgroundScope, prefix = "fresh-")
        assertEquals("fresh-1", commands.freshId())
        assertEquals("fresh-2", commands.freshId())
    }

    @Test
    fun runExecutesBlockOnAppScopeAndReturnsResult() = runTest {
        val commands = commands(backgroundScope)
        val result = commands.run { "value" }
        assertEquals("value", result)
    }

    @Test
    fun runKeepsCommandRunningOnAppScopeWhenCallerIsCancelled() = runTest {
        val commands = commands(backgroundScope)
        val started = CompletableDeferred<Unit>()
        val gate = CompletableDeferred<Unit>()
        val finished = CompletableDeferred<String>()

        val caller = launch {
            val result = commands.run {
                started.complete(Unit)
                gate.await()
                if (!finished.complete("done")) error("already completed")
                "done"
            }
            if (result != "done") error("unexpected result $result")
        }
        started.await()
        caller.cancel()
        caller.join()

        assertTrue(caller.isCancelled)
        assertFalse(finished.isCompleted)

        gate.complete(Unit)
        runCurrent()
        assertEquals("done", finished.await())
    }

    @Test
    fun runPropagatesBlockCancellationToCaller() = runTest {
        val commands = commands(backgroundScope)
        val error = runCatching {
            commands.run { throw CancellationException("cancelled") }
        }.exceptionOrNull()
        assertTrue(error is CancellationException)
    }

    @Test
    fun runOnCancelledAppScopePropagatesCancellationAndReleasesCallerFinally() = runTest {
        val cancelledScope = CoroutineScope(Job().apply { cancel() })
        val commands = commands(cancelledScope)
        var released = false
        val error = runCatching {
            try {
                commands.run { error("must not run") }
            } finally {
                released = true
            }
        }.exceptionOrNull()
        assertTrue(error is CancellationException)
        assertTrue(released)
    }

    @Test
    fun runOnAppScopeKeepsBlockRunningWhenCallerIsCancelled() = runTest {
        val started = CompletableDeferred<Unit>()
        val gate = CompletableDeferred<Unit>()
        val finished = CompletableDeferred<String>()

        val caller = launch {
            runOnAppScope(backgroundScope) {
                started.complete(Unit)
                gate.await()
                finished.complete("done")
            }
        }
        started.await()
        caller.cancel()
        caller.join()

        assertTrue(caller.isCancelled)
        assertFalse(finished.isCompleted)

        gate.complete(Unit)
        runCurrent()
        assertEquals("done", finished.await())
    }
}
