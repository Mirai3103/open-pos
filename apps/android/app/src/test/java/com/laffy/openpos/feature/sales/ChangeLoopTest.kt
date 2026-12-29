package com.laffy.openpos.feature.sales

import com.laffy.openpos.core.network.ChangeSignal
import com.laffy.openpos.core.network.PosApiException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class ChangeLoopTest {
    @Test
    fun passesTheCursorAndTopics() = runTest {
        val seenCursors = mutableListOf<String?>()
        val seenTopics = mutableListOf<Set<String>>()
        val connectedStates = mutableListOf<Boolean>()
        val responses = ArrayDeque(
            listOf(
                ChangeSignal(cursor = "c1", topics = listOf("sales", "shift"), reset = false),
                ChangeSignal(cursor = "c2", topics = listOf("catalog"), reset = false),
            ),
        )

        try {
            runChangeLoop(
                fetch = { cursor ->
                    seenCursors += cursor
                    responses.removeFirstOrNull() ?: throw CancellationException("done")
                },
                onTopics = { topics -> seenTopics += topics },
                setConnected = { connectedStates += it },
                pause = {},
            )
        } catch (_: CancellationException) {
        }

        assertEquals(listOf(null, "c1", "c2"), seenCursors)
        assertEquals(listOf(setOf("sales", "shift"), setOf("catalog")), seenTopics)
        assertEquals(listOf(true, true), connectedStates)
    }

    @Test
    fun resetMeansAllTopics() = runTest {
        val seenTopics = mutableListOf<Set<String>>()
        var called = 0

        try {
            runChangeLoop(
                fetch = {
                    called += 1
                    if (called == 1) {
                        ChangeSignal(cursor = "c10", topics = listOf("shift"), reset = true)
                    } else {
                        throw CancellationException("done")
                    }
                },
                onTopics = { topics -> seenTopics += topics },
                setConnected = {},
                pause = {},
            )
        } catch (_: CancellationException) {
        }

        assertEquals(listOf(ALL_TOPICS), seenTopics)
    }

    @Test
    fun recoveryRefreshesEverythingEvenWithoutTopics() = runTest {
        val seenTopics = mutableListOf<Set<String>>()
        val connectedStates = mutableListOf<Boolean>()
        var step = 0

        try {
            runChangeLoop(
                fetch = {
                    step += 1
                    when (step) {
                        1 -> throw PosApiException(null, "NETWORK_ERROR", "offline")
                        2 -> ChangeSignal(cursor = "c5", topics = emptyList(), reset = false)
                        else -> throw CancellationException("done")
                    }
                },
                onTopics = { topics -> seenTopics += topics },
                setConnected = { connectedStates += it },
                pause = {},
            )
        } catch (_: CancellationException) {
        }

        assertEquals(listOf(false, true), connectedStates)
        assertEquals(listOf(ALL_TOPICS), seenTopics)
    }

    @Test
    fun backsOff() = runTest {
        val pauses = mutableListOf<Long>()
        var step = 0

        try {
            runChangeLoop(
                fetch = {
                    step += 1
                    when (step) {
                        in 1..5 -> throw PosApiException(null, "NETWORK_ERROR", "offline")
                        6 -> ChangeSignal(cursor = "c1", topics = emptyList(), reset = false)
                        else -> throw CancellationException("done")
                    }
                },
                onTopics = {},
                setConnected = {},
                pause = { ms -> pauses += ms },
            )
        } catch (_: CancellationException) {
        }

        assertEquals(listOf(1_000L, 2_000L, 5_000L, 10_000L, 10_000L, 200L), pauses)
    }

    @Test
    fun cancellationIsNotAFailure() = runTest {
        val connectedStates = mutableListOf<Boolean>()

        val job = launch {
            runChangeLoop(
                fetch = {
                    throw CancellationException("cancelled")
                },
                onTopics = {},
                setConnected = { connectedStates += it },
                pause = {},
            )
        }
        runCurrent()
        job.join()

        assertTrue(connectedStates.isEmpty())
    }

    @Test
    fun stopsOn401And403() = runTest {
        for (status in listOf(401, 403)) {
            var calls = 0
            val connectedStates = mutableListOf<Boolean>()

            runChangeLoop(
                fetch = {
                    calls += 1
                    throw PosApiException(status, "HTTP_$status", "auth failed")
                },
                onTopics = {},
                setConnected = { connectedStates += it },
                pause = {},
            )

            assertEquals(1, calls)
            assertEquals(listOf(false), connectedStates)
        }
    }

    @Test
    fun oldServer404Waits60Seconds() = runTest {
        val pauses = mutableListOf<Long>()
        var calls = 0

        try {
            runChangeLoop(
                fetch = {
                    calls += 1
                    if (calls == 1) {
                        throw PosApiException(404, "NOT_FOUND", "missing")
                    } else {
                        throw CancellationException("done")
                    }
                },
                onTopics = {},
                setConnected = {},
                pause = { ms -> pauses += ms },
            )
        } catch (_: CancellationException) {
        }

        assertEquals(listOf(60_000L), pauses)
        assertFalse(pauses.isEmpty())
    }

    @Test
    fun retries403WhenSessionStillUsableAndStopsWhenUnusable() = runTest {
        val pauses = mutableListOf<Long>()
        val connectedStates = mutableListOf<Boolean>()
        var calls = 0

        runChangeLoop(
            fetch = {
                calls += 1
                when (calls) {
                    1 -> throw PosApiException(403, "FORBIDDEN", "temporary capability refusal")
                    2 -> ChangeSignal(cursor = "c2", topics = listOf("sales"), reset = false)
                    else -> throw PosApiException(403, "FORBIDDEN", "session locked")
                }
            },
            onTopics = {},
            setConnected = { connectedStates += it },
            pause = { ms -> pauses += ms },
            onForbidden = { calls >= 3 },
        )

        assertEquals(3, calls)
        assertEquals(listOf(false, true, false), connectedStates)
        assertEquals(listOf(1_000L, 200L), pauses)
    }
}
