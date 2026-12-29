package com.laffy.openpos.feature.connect

import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.storage.AppPrefs
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

private class FakeAppPrefs(
    override var serverUrl: String? = null,
    override var token: String? = null,
    override var lastLoginCode: String? = null,
    override var activeSessionId: String? = null,
) : AppPrefs

private fun healthy() = HealthStatus(
    status = "healthy",
    database = "up",
    version = "1.0.0",
    time = "2026-12-28T00:00:00Z",
)

class ConnectControllerTest {
    @Test
    fun savesOnlyAfterAHealthyAnswer() = runTest {
        val prefs = FakeAppPrefs()
        var probedUrl: String? = null
        val controller = ConnectController(prefs) { url ->
            probedUrl = url
            healthy()
        }

        val ok = controller.connect(" 192.168.1.10 ", permissionGranted = true)

        assertTrue(ok)
        assertEquals("http://192.168.1.10:8080", probedUrl)
        assertEquals("http://192.168.1.10:8080", prefs.serverUrl)
        assertFalse(controller.state.value.checking)
        assertNull(controller.state.value.problem)
    }

    @Test
    fun mapsFailures() = runTest {
        val cases = listOf(
            "no answer" to (
                suspend { _: String ->
                    throw PosApiException(null, "NETWORK_ERROR", "timeout")
                } to ConnectProblem.NO_ANSWER
            ),
            "io exception" to (
                suspend { _: String ->
                    throw IOException("connection refused")
                } to ConnectProblem.NO_ANSWER
            ),
            "200 non-JSON" to (
                suspend { _: String ->
                    throw PosApiException(200, "INVALID_RESPONSE", "not json")
                } to ConnectProblem.NOT_OPEN_POS
            ),
            "404" to (
                suspend { _: String ->
                    throw PosApiException(404, "HTTP_404", "not found")
                } to ConnectProblem.NOT_OPEN_POS
            ),
            "503" to (
                suspend { _: String ->
                    throw PosApiException(503, "HTTP_503", "unavailable")
                } to ConnectProblem.NOT_READY
            ),
            "200 unhealthy status" to (
                suspend { _: String ->
                    HealthStatus(status = "degraded", database = "down", version = "1.0.0", time = "2026-12-28T00:00:00Z")
                } to ConnectProblem.NOT_READY
            ),
        )

        for ((label, pair) in cases) {
            val (probe, expectedProblem) = pair
            val prefs = FakeAppPrefs()
            val controller = ConnectController(prefs, probe)

            val ok = controller.connect("192.168.1.10:8080", permissionGranted = true)

            assertFalse(label, ok)
            assertNull(label, prefs.serverUrl)
            assertEquals(label, expectedProblem, controller.state.value.problem)
            assertEquals(label, "192.168.1.10:8080", controller.state.value.address)
            assertFalse(label, controller.state.value.checking)
        }
    }

    @Test
    fun rejectsInvalidAddressWithoutProbing() = runTest {
        val prefs = FakeAppPrefs()
        var called = false
        val controller = ConnectController(prefs) {
            called = true
            healthy()
        }

        val ok = controller.connect("bàn 1", permissionGranted = true)

        assertFalse(ok)
        assertFalse(called)
        assertNull(prefs.serverUrl)
        assertEquals(ConnectProblem.INVALID_ADDRESS, controller.state.value.problem)
    }

    @Test
    fun deniedPermissionIsNotAnAddressProblem() = runTest {
        val prefs = FakeAppPrefs()
        var called = false
        val controller = ConnectController(prefs) {
            called = true
            healthy()
        }

        val ok = controller.connect("192.168.1.10:8080", permissionGranted = false)

        assertFalse(ok)
        assertFalse(called)
        assertNull(prefs.serverUrl)
        assertEquals(ConnectProblem.PERMISSION_DENIED, controller.state.value.problem)
    }

    @Test
    fun changingServerDropsTokenAndActiveOrder() = runTest {
        val prefs = FakeAppPrefs(
            serverUrl = "http://192.168.1.10:8080",
            token = "tok-1",
            activeSessionId = "sess-1",
        )
        val controller = ConnectController(prefs) { healthy() }

        val sameOk = controller.connect("192.168.1.10:8080/", permissionGranted = true)
        assertTrue(sameOk)
        assertEquals("http://192.168.1.10:8080", prefs.serverUrl)
        assertEquals("tok-1", prefs.token)
        assertEquals("sess-1", prefs.activeSessionId)

        val changedOk = controller.connect("192.168.1.20:8080", permissionGranted = true)
        assertTrue(changedOk)
        assertEquals("http://192.168.1.20:8080", prefs.serverUrl)
        assertNull(prefs.token)
        assertNull(prefs.activeSessionId)
    }

    @Test
    fun cancellationClearsChecking() = runTest {
        val prefs = FakeAppPrefs()
        val started = CompletableDeferred<Unit>()
        val gate = CompletableDeferred<HealthStatus>()
        val controller = ConnectController(prefs) {
            started.complete(Unit)
            gate.await()
        }

        val job = launch(start = CoroutineStart.UNDISPATCHED) {
            controller.connect("192.168.1.10:8080", permissionGranted = true)
        }
        started.await()
        assertTrue(controller.state.value.checking)

        job.cancel()
        job.join()

        assertFalse(controller.state.value.checking)
        controller.onAddressChange("192.168.1.20:8080")
        assertEquals("192.168.1.20:8080", controller.state.value.address)
    }

    @Test
    fun concurrentConnectIgnoresSecondCall() = runTest {
        val prefs = FakeAppPrefs()
        val started = CompletableDeferred<Unit>()
        val gate = CompletableDeferred<HealthStatus>()
        var probeCalls = 0
        val controller = ConnectController(prefs) {
            probeCalls += 1
            started.complete(Unit)
            gate.await()
        }

        val first = async(start = CoroutineStart.UNDISPATCHED) {
            controller.connect("192.168.1.10:8080", permissionGranted = true)
        }
        started.await()
        assertTrue(controller.state.value.checking)
        assertEquals(1, probeCalls)

        val secondResult = controller.connect("192.168.1.20:8080", permissionGranted = true)
        assertFalse(secondResult)
        assertEquals(1, probeCalls)
        assertTrue(controller.state.value.checking)
        assertEquals("192.168.1.10:8080", controller.state.value.address)

        gate.complete(healthy())
        assertTrue(first.await())
        assertEquals("http://192.168.1.10:8080", prefs.serverUrl)
        assertFalse(controller.state.value.checking)
    }
}
