package com.laffy.openpos.feature.auth

import com.laffy.openpos.R
import com.laffy.openpos.core.network.AuthSession
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.SignInResult
import com.laffy.openpos.core.network.StaffProfile
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeAppPrefs(
    override var serverUrl: String? = "http://192.168.1.10:8080",
    override var token: String? = null,
    override var lastLoginCode: String? = null,
    override var activeSessionId: String? = null,
) : AppPrefs

private fun signInResult(
    token: String = "tok-1",
    displayName: String = "Thu ngân 01",
    loginCode: String = "TH01",
    roles: List<String> = emptyList(),
) = SignInResult(
    token = token,
    staff = StaffProfile(
        id = "staff-1",
        displayName = displayName,
        loginCode = loginCode,
        roles = roles,
    ),
)

@OptIn(ExperimentalCoroutinesApi::class)
class SessionManagerTest {
    @Test
    fun signInUppercasesCodeDeclaresCashierAndStoresToken() = runTest {
        val api = FakePosApi()
        api.onSignIn = { _, _ -> signInResult(token = "tok-abc", displayName = "Thu ngân 01", loginCode = "TH01") }
        val prefs = FakeAppPrefs()
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)

        val error = manager.signIn(" th01 ", "1234")

        assertNull(error)
        assertEquals(listOf("signIn TH01", "declareCashier"), api.calls)
        assertEquals(AuthState.Active("Thu ngân 01", "TH01"), manager.state.value)
        assertEquals("tok-abc", prefs.token)
        assertEquals("TH01", prefs.lastLoginCode)
    }

    @Test
    fun refusedWorkspaceSignsOutWithNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        api.onSignIn = { _, _ -> signInResult(token = "tok-denied") }
        api.onDeclareCashier = {
            val error = PosApiException(403, "FORBIDDEN", "no cashier role")
            manager.onAuthFailure("tok-denied", error)
            throw error
        }

        val error = manager.signIn("TH01", "1234")

        assertNotNull(error)
        assertEquals(403, error!!.statusCode)
        assertTrue(api.calls.contains("signOut"))
        assertNull(prefs.token)
        assertEquals(AuthState.SignedOut(R.string.auth_no_cashier), manager.state.value)
    }

    @Test
    fun wrongPinKeepsSignedOut() = runTest {
        val api = FakePosApi()
        api.onSignIn = { _, _ -> throw PosApiException(401, "UNAUTHORIZED", "bad pin") }
        val prefs = FakeAppPrefs()
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)

        val error = manager.signIn("TH01", "0000")

        assertNotNull(error)
        assertEquals(401, error!!.statusCode)
        assertNull(prefs.token)
        assertTrue(manager.state.value is AuthState.SignedOut)
    }

    @Test
    fun refreshMapsServerStates() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        assertEquals(AuthState.Checking, manager.state.value)

        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        manager.refresh()
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)
        assertEquals("tok-1", prefs.token)

        api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        manager.refresh()
        assertEquals(AuthState.Locked("Lan", "TH01"), manager.state.value)
        assertEquals("tok-1", prefs.token)

        api.onAuthSession = { AuthSession(state = "signed_out") }
        manager.refresh()
        assertTrue(manager.state.value is AuthState.SignedOut)
        assertNull(prefs.token)
    }

    @Test
    fun refreshDeclaresCashierWhenWorkspaceIsMissing() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = null)
        }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)

        manager.refresh()

        assertEquals(listOf("authSession", "declareCashier"), api.calls)
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)
    }

    @Test
    fun refreshOffline_keepsTokenAndStaysChecking() = runTest {
        val api = FakePosApi()
        api.onAuthSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)

        manager.refresh()

        assertEquals("tok-1", prefs.token)
        assertEquals(AuthState.Checking, manager.state.value)
        assertEquals(R.string.error_network, manager.refreshError.value)

        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        manager.refresh()

        assertEquals("tok-1", prefs.token)
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)
        assertNull(manager.refreshError.value)
    }

    @Test
    fun wrongUnlockPinStaysLocked() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        api.onUnlock = { throw PosApiException(401, "UNAUTHORIZED", "wrong pin") }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        manager.refresh()

        val error = manager.unlock("9999")

        assertNotNull(error)
        assertEquals(401, error!!.statusCode)
        assertEquals("tok-1", prefs.token)
        assertEquals(AuthState.Locked("Lan", "TH01"), manager.state.value)
    }

    @Test
    fun unlockOnDeadSessionGoesToSignIn() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        manager.refresh()

        api.onUnlock = { throw PosApiException(401, "UNAUTHORIZED", "expired") }
        api.onAuthSession = { AuthSession(state = "signed_out") }

        val error = manager.unlock("1234")

        assertNotNull(error)
        assertNull(prefs.token)
        assertTrue(manager.state.value is AuthState.SignedOut)
    }

    @Test
    fun signOutWhileLockedDropsTokenEvenWhenServerRefuses() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        api.onSignOut = { throw PosApiException(403, "FORBIDDEN", "cannot sign out locked") }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        manager.refresh()

        manager.signOut()

        assertTrue(api.calls.contains("signOut"))
        assertNull(prefs.token)
        assertTrue(manager.state.value is AuthState.SignedOut)
    }

    @Test
    fun forbiddenReadsSession() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = this)
        manager.refresh()

        api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        manager.onAuthFailure("tok-1", PosApiException(403, "FORBIDDEN", "locked"))
        advanceUntilIdle()
        assertEquals(AuthState.Locked("Lan", "TH01"), manager.state.value)

        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        manager.refresh()
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)

        manager.onAuthFailure("tok-1", PosApiException(403, "FORBIDDEN", "missing cap"))
        advanceUntilIdle()
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)
    }

    @Test
    fun touchesPingAtMostEvery30Seconds() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        var now = 0L
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { now }, scope = this)
        manager.refresh()
        api.calls.clear()

        now = 0L
        manager.onUserTouch()
        now = 10_000L
        manager.onUserTouch()
        now = 29_999L
        manager.onUserTouch()
        now = 30_000L
        manager.onUserTouch()
        advanceUntilIdle()

        assertEquals(listOf("activity", "activity"), api.calls)

        manager.lock()
        assertEquals(AuthState.Locked("Lan", "TH01"), manager.state.value)
        api.calls.clear()

        now = 60_000L
        manager.onUserTouch()
        advanceUntilIdle()
        assertTrue(api.calls.isEmpty())
    }

    @Test
    fun signOutKeepsActiveSessionId() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        val prefs = FakeAppPrefs(token = "tok-1", activeSessionId = "order-42", lastLoginCode = "TH01")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        manager.refresh()

        manager.signOut()

        assertNull(prefs.token)
        assertEquals("order-42", prefs.activeSessionId)
        assertEquals("TH01", prefs.lastLoginCode)
        assertTrue(manager.state.value is AuthState.SignedOut)
    }

    @Test
    fun staleUnauthorizedCallbackKeepsNewerToken() = runTest {
        val api = FakePosApi()
        api.onAuthSession = { AuthSession(state = "signed_out") }
        val prefs = FakeAppPrefs(token = "tok-new")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = this)

        manager.onAuthFailure("tok-old", PosApiException(401, "UNAUTHORIZED", "stale"))
        advanceUntilIdle()

        assertEquals("tok-new", prefs.token)
        assertEquals(AuthState.Checking, manager.state.value)

        manager.onAuthFailure("tok-new", PosApiException(401, "UNAUTHORIZED", "current"))
        advanceUntilIdle()

        assertNull(prefs.token)
        assertEquals(AuthState.SignedOut(R.string.error_unauthorized), manager.state.value)
    }

    @Test
    fun unauthorizedReconcilesLockedSessionToLockScreenInsteadOfSigningOut() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = this)
        manager.refresh()
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)

        // Simulate in-flight command receiving 401 from reloadAuthority after idle/manual lock
        api.onAuthSession = {
            AuthSession(state = "locked", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        manager.onAuthFailure("tok-1", PosApiException(401, "UNAUTHORIZED", "session locked"))
        advanceUntilIdle()

        assertEquals("tok-1", prefs.token)
        assertEquals(AuthState.Locked("Lan", "TH01"), manager.state.value)
    }

    @Test
    fun unauthorizedWhenAuthSessionFailsStillSignsOutWithNotice() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = this)
        manager.refresh()

        api.onAuthSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        manager.onAuthFailure("tok-1", PosApiException(401, "UNAUTHORIZED", "expired"))
        advanceUntilIdle()

        assertNull(prefs.token)
        assertEquals(AuthState.SignedOut(R.string.error_unauthorized), manager.state.value)
    }

    @Test
    fun refreshDoesNotApplyWhenTokenChangesInFlight() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(token = "tok-old")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        val gate = CompletableDeferred<Unit>()
        api.onAuthSession = {
            gate.await()
            AuthSession(state = "authenticated", displayName = "Old", loginCode = "OLD", workspace = "cashier")
        }

        val job = launch { manager.refresh() }
        runCurrent()
        prefs.token = "tok-new"
        gate.complete(Unit)
        job.join()

        assertEquals("tok-new", prefs.token)
        assertEquals(AuthState.Checking, manager.state.value)
    }

    @Test
    fun lockNetworkErrorReturnsErrorAndKeepsSession() = runTest {
        val api = FakePosApi()
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }
        api.onLock = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        manager.refresh()

        val error = manager.lock()

        assertNotNull(error)
        assertEquals("tok-1", prefs.token)
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)
        assertEquals(2, api.calls.count { it == "authSession" })
    }

    @Test
    fun lockUnknownOutcomeReconcilesLocked() = runTest {
        val api = FakePosApi()
        var lockedOnServer = false
        api.onAuthSession = {
            AuthSession(
                state = if (lockedOnServer) "locked" else "authenticated",
                displayName = "Lan",
                loginCode = "TH01",
                workspace = "cashier",
            )
        }
        api.onLock = {
            lockedOnServer = true
            throw PosApiException(null, "NETWORK_ERROR", "response lost")
        }
        val prefs = FakeAppPrefs(token = "tok-1")
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        manager.refresh()

        val error = manager.lock()

        assertNull(error)
        assertEquals(AuthState.Locked("Lan", "TH01"), manager.state.value)
    }

    @Test
    fun concurrentRefreshWaitsForSignInToFinish() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = this)
        val declareStarted = CompletableDeferred<Unit>()
        val allowDeclare = CompletableDeferred<Unit>()

        api.onSignIn = { _, _ -> signInResult(token = "tok-provisional", displayName = "Lan", loginCode = "TH01") }
        api.onDeclareCashier = {
            declareStarted.complete(Unit)
            allowDeclare.await()
        }
        api.onAuthSession = {
            AuthSession(state = "authenticated", displayName = "Lan", loginCode = "TH01", workspace = "cashier")
        }

        val signInJob = async { manager.signIn("TH01", "1234") }
        declareStarted.await()

        val refreshJob = launch { manager.refresh() }
        runCurrent()

        // refresh() must wait behind signIn() and must not probe authSession mid-transition.
        assertEquals(listOf("signIn TH01", "declareCashier"), api.calls)
        assertTrue(refreshJob.isActive)

        allowDeclare.complete(Unit)
        assertNull(signInJob.await())
        refreshJob.join()

        assertEquals(listOf("signIn TH01", "declareCashier", "authSession"), api.calls)
        assertEquals(AuthState.Active("Lan", "TH01"), manager.state.value)
        assertEquals("tok-provisional", prefs.token)
    }

    @Test
    fun rolesArePreservedAcrossSignInRefreshLockAndUnlock() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val manager = SessionManager(api = { api }, prefs = prefs, nowMs = { 0L }, scope = backgroundScope)
        val managerRoles = listOf("CASHIER", "MANAGER")

        api.onSignIn = { _, _ ->
            signInResult(
                token = "tok-mgr",
                displayName = "Quản lý Lan",
                loginCode = "QL01",
                roles = managerRoles,
            )
        }
        assertNull(manager.signIn("ql01", "1234"))
        assertEquals(AuthState.Active("Quản lý Lan", "QL01", managerRoles), manager.state.value)

        // Lock preserves roles in memory
        assertNull(manager.lock())
        assertEquals(AuthState.Locked("Quản lý Lan", "QL01", managerRoles), manager.state.value)

        // Unlock preserves roles in memory
        assertNull(manager.unlock("1234"))
        assertEquals(AuthState.Active("Quản lý Lan", "QL01", managerRoles), manager.state.value)

        // Refresh with empty roles falls back to existing roles
        api.onAuthSession = {
            AuthSession(
                state = "authenticated",
                displayName = "Quản lý Lan",
                loginCode = "QL01",
                roles = emptyList(),
                workspace = "cashier",
            )
        }
        manager.refresh()
        assertEquals(AuthState.Active("Quản lý Lan", "QL01", managerRoles), manager.state.value)

        // Refresh with explicit roles replaces fallback roles in both locked and active states
        api.onAuthSession = {
            AuthSession(
                state = "locked",
                displayName = "Quản lý Lan",
                loginCode = "QL01",
                roles = listOf("CASHIER"),
                workspace = "cashier",
            )
        }
        manager.refresh()
        assertEquals(AuthState.Locked("Quản lý Lan", "QL01", listOf("CASHIER")), manager.state.value)

        api.onAuthSession = {
            AuthSession(
                state = "authenticated",
                displayName = "Quản lý Lan",
                loginCode = "QL01",
                roles = listOf("CASHIER", "MANAGER"),
                workspace = "cashier",
            )
        }
        manager.refresh()
        assertEquals(AuthState.Active("Quản lý Lan", "QL01", managerRoles), manager.state.value)
    }
}
