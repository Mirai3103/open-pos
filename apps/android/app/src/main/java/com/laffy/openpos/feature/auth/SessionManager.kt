package com.laffy.openpos.feature.auth

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.AuthSession
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.storage.AppPrefs
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.Locale
import java.util.concurrent.atomic.AtomicInteger

sealed interface AuthState {
    data object Checking : AuthState                      // token present, server not read yet
    data class SignedOut(@StringRes val notice: Int? = null) : AuthState
    data class Active(
        val displayName: String,
        val loginCode: String,
        val roles: List<String> = emptyList(),
    ) : AuthState
    data class Locked(
        val displayName: String,
        val loginCode: String,
        val roles: List<String> = emptyList(),
    ) : AuthState
}

/**
 * Owns authentication, lock state, and throttled human-activity pings.
 *
 * The token leaves [prefs] only on sign-out, a signed-out/401 server answer,
 * a refused cashier workspace, or a server change (handled by ConnectController).
 * The PIN is never stored or logged.
 */
class SessionManager(
    private val api: () -> PosApi,
    private val prefs: AppPrefs,
    private val nowMs: () -> Long,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow<AuthState>(
        if (prefs.token.isNullOrBlank()) AuthState.SignedOut() else AuthState.Checking,
    )
    val state: StateFlow<AuthState> = _state.asStateFlow()

    private val _refreshError = MutableStateFlow<Int?>(null)
    val refreshError: StateFlow<Int?> = _refreshError.asStateFlow()

    private val authMutex = Mutex()
    private val activeAuthOps = AtomicInteger(0)

    @Volatile
    private var lastPingMs: Long? = null

    suspend fun refresh() = runAuthOp {
        refreshLocked()
    }

    private suspend fun refreshLocked() {
        val token = currentToken()
        if (token == null) {
            _refreshError.value = null
            lastPingMs = null
            if (_state.value !is AuthState.SignedOut) {
                _state.value = AuthState.SignedOut()
            }
            return
        }

        _refreshError.value = null
        val session = try {
            api().authSession()
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            if (!isCurrentToken(token)) return
            if (e.statusCode == HTTP_UNAUTHORIZED) {
                dropTokenAndSignOut(R.string.error_unauthorized)
            } else if (_state.value is AuthState.Checking) {
                _refreshError.value = messageRes(e)
            }
            return
        }

        if (!isCurrentToken(token)) return
        applySession(
            session = session,
            fallbackName = currentName(),
            fallbackCode = currentCode(),
            fallbackRoles = currentRoles(),
        )
    }

    suspend fun signIn(code: String, pin: String): PosApiException? = runAuthOp {
        val normalizedCode = code.trim().uppercase(Locale.ROOT)
        val result = try {
            api().signIn(normalizedCode, pin)
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            _state.value = AuthState.SignedOut()
            return@runAuthOp e
        }

        prefs.token = result.token
        try {
            api().declareCashier()
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            bestEffortSignOut()
            val notice = when (e.statusCode) {
                HTTP_FORBIDDEN -> R.string.auth_no_cashier
                HTTP_UNAUTHORIZED -> R.string.error_unauthorized
                else -> null
            }
            dropTokenAndSignOut(notice)
            return@runAuthOp e
        }

        val loginCode = result.staff.loginCode.ifBlank { normalizedCode }
        prefs.lastLoginCode = normalizedCode
        _refreshError.value = null
        lastPingMs = null
        _state.value = AuthState.Active(
            displayName = result.staff.displayName,
            loginCode = loginCode,
            roles = result.staff.roles,
        )
        null
    }

    suspend fun unlock(pin: String): PosApiException? = runAuthOp {
        val prevName = currentName()
        val prevCode = currentCode()
        val prevRoles = currentRoles()
        val token = currentToken()
        try {
            api().unlock(pin)
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            if (e.statusCode == HTTP_UNAUTHORIZED) {
                reconcileAfterUnauthorizedUnlock(prevName, prevCode, prevRoles)
            }
            return@runAuthOp e
        }

        if (token == null || !isCurrentToken(token)) return@runAuthOp null
        _refreshError.value = null
        lastPingMs = null
        val current = _state.value
        if (current is AuthState.Locked) {
            _state.value = AuthState.Active(current.displayName, current.loginCode, current.roles)
        } else {
            refreshSessionInternal(prevName, prevCode, prevRoles)
        }
        null
    }

    suspend fun lock(): PosApiException? = runAuthOp {
        val current = _state.value
        if (current !is AuthState.Active) return@runAuthOp null
        val token = currentToken() ?: return@runAuthOp null
        try {
            api().lock()
            if (!isCurrentToken(token)) return@runAuthOp null
            _state.value = AuthState.Locked(current.displayName, current.loginCode, current.roles)
            null
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            if (!isCurrentToken(token)) return@runAuthOp null
            when (e.statusCode) {
                HTTP_UNAUTHORIZED -> {
                    dropTokenAndSignOut(R.string.error_unauthorized)
                    null
                }
                HTTP_FORBIDDEN -> {
                    refreshSessionInternal(current.displayName, current.loginCode, current.roles)
                    if (_state.value is AuthState.Active) e else null
                }
                else -> {
                    if (e.isOutcomeUnknown) {
                        refreshSessionInternal(current.displayName, current.loginCode, current.roles)
                    }
                    if (_state.value is AuthState.Active) e else null
                }
            }
        }
    }

    suspend fun signOut() = runAuthOp {
        bestEffortSignOut()
        dropTokenAndSignOut(notice = null)
    }

    fun onUserTouch() {
        if (_state.value !is AuthState.Active) return
        if (prefs.token.isNullOrBlank()) return
        val now = nowMs()
        val last = lastPingMs
        if (last != null && now - last in 0 until ACTIVITY_PING_INTERVAL_MS) return
        lastPingMs = now
        scope.launch {
            try {
                api().activity()
            } catch (e: CancellationException) {
                throw e
            } catch (_: PosApiException) {
                // 401/403 are handled via onAuthFailure; ignore transient ping errors.
            }
        }
    }

    fun onAuthFailure(failingToken: String?, error: PosApiException) {
        if (activeAuthOps.get() > 0) return
        if (failingToken.isNullOrBlank() || !isCurrentToken(failingToken)) return
        if (_state.value is AuthState.SignedOut) return

        when (error.statusCode) {
            HTTP_UNAUTHORIZED -> {
                scope.launch {
                    reconcileForUnauthorized(failingToken)
                }
            }
            HTTP_FORBIDDEN -> {
                scope.launch {
                    refreshForForbidden(failingToken)
                }
            }
        }
    }

    private suspend fun reconcileForUnauthorized(failingToken: String) = runAuthOp {
        if (prefs.token != failingToken || _state.value is AuthState.SignedOut) return@runAuthOp
        val session = try {
            api().authSession()
        } catch (e: CancellationException) {
            throw e
        } catch (_: PosApiException) {
            if (isCurrentToken(failingToken)) {
                dropTokenAndSignOut(R.string.error_unauthorized)
            }
            return@runAuthOp
        }
        if (!isCurrentToken(failingToken)) return@runAuthOp
        when (session.state) {
            STATE_LOCKED -> {
                _refreshError.value = null
                _state.value = AuthState.Locked(
                    displayName = session.displayName ?: currentName(),
                    loginCode = session.loginCode ?: currentCode(),
                    roles = session.roles.ifEmpty { currentRoles() },
                )
            }
            STATE_AUTHENTICATED -> {
                applySession(
                    session = session,
                    fallbackName = currentName(),
                    fallbackCode = currentCode(),
                    fallbackRoles = currentRoles(),
                )
            }
            else -> {
                dropTokenAndSignOut(R.string.error_unauthorized)
            }
        }
    }

    private suspend fun refreshForForbidden(failingToken: String) = runAuthOp {
        if (prefs.token != failingToken || _state.value is AuthState.SignedOut) return@runAuthOp
        refreshLocked()
    }

    private suspend fun reconcileAfterUnauthorizedUnlock(
        prevName: String,
        prevCode: String,
        prevRoles: List<String>,
    ) {
        refreshSessionInternal(prevName, prevCode, prevRoles)
    }

    private suspend fun refreshSessionInternal(
        fallbackName: String,
        fallbackCode: String,
        fallbackRoles: List<String>,
    ) {
        val token = currentToken() ?: return
        val session = try {
            api().authSession()
        } catch (e: CancellationException) {
            throw e
        } catch (e: PosApiException) {
            if (!isCurrentToken(token)) return
            if (e.statusCode == HTTP_UNAUTHORIZED) {
                dropTokenAndSignOut(R.string.error_unauthorized)
            }
            return
        }
        if (!isCurrentToken(token)) return
        applySession(session, fallbackName, fallbackCode, fallbackRoles)
    }

    private suspend fun applySession(
        session: AuthSession,
        fallbackName: String,
        fallbackCode: String,
        fallbackRoles: List<String>,
    ) {
        val token = currentToken() ?: return
        when (session.state) {
            STATE_AUTHENTICATED -> {
                if (session.workspace != WORKSPACE_CASHIER) {
                    try {
                        api().declareCashier()
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: PosApiException) {
                        if (!isCurrentToken(token)) return
                        when (e.statusCode) {
                            HTTP_FORBIDDEN -> {
                                bestEffortSignOut()
                                dropTokenAndSignOut(R.string.auth_no_cashier)
                            }
                            HTTP_UNAUTHORIZED -> {
                                dropTokenAndSignOut(R.string.error_unauthorized)
                            }
                            else -> {
                                if (_state.value is AuthState.Checking) {
                                    _refreshError.value = messageRes(e)
                                }
                            }
                        }
                        return
                    }
                }
                if (!isCurrentToken(token)) return
                _refreshError.value = null
                _state.value = AuthState.Active(
                    displayName = session.displayName ?: fallbackName,
                    loginCode = session.loginCode ?: fallbackCode,
                    roles = session.roles.ifEmpty { fallbackRoles },
                )
            }

            STATE_LOCKED -> {
                if (!isCurrentToken(token)) return
                _refreshError.value = null
                _state.value = AuthState.Locked(
                    displayName = session.displayName ?: fallbackName,
                    loginCode = session.loginCode ?: fallbackCode,
                    roles = session.roles.ifEmpty { fallbackRoles },
                )
            }

            STATE_SIGNED_OUT -> {
                if (!isCurrentToken(token)) return
                dropTokenAndSignOut(notice = null)
            }

            else -> {
                if (!isCurrentToken(token)) return
                if (_state.value is AuthState.Checking) {
                    _refreshError.value = R.string.error_generic
                }
            }
        }
    }

    private suspend fun bestEffortSignOut() {
        try {
            api().signOut()
        } catch (e: CancellationException) {
            throw e
        } catch (_: PosApiException) {
            // The server refuses /auth/sign-out for locked sessions (403); drop the token locally anyway.
        }
    }

    private fun currentToken(): String? = prefs.token?.takeIf { it.isNotBlank() }

    private fun isCurrentToken(token: String): Boolean = prefs.token == token

    private fun dropTokenAndSignOut(@StringRes notice: Int?) {
        prefs.token = null
        _refreshError.value = null
        lastPingMs = null
        _state.value = AuthState.SignedOut(notice)
    }

    private fun currentName(): String = when (val current = _state.value) {
        is AuthState.Active -> current.displayName
        is AuthState.Locked -> current.displayName
        else -> ""
    }

    private fun currentCode(): String = when (val current = _state.value) {
        is AuthState.Active -> current.loginCode
        is AuthState.Locked -> current.loginCode
        else -> ""
    }

    private fun currentRoles(): List<String> = when (val current = _state.value) {
        is AuthState.Active -> current.roles
        is AuthState.Locked -> current.roles
        else -> emptyList()
    }

    private suspend inline fun <T> runAuthOp(block: () -> T): T = authMutex.withLock {
        activeAuthOps.incrementAndGet()
        try {
            block()
        } finally {
            activeAuthOps.decrementAndGet()
        }
    }

    companion object {
        const val ACTIVITY_PING_INTERVAL_MS = 30_000L
        const val MIN_PIN_LENGTH = 4
        const val MAX_PIN_LENGTH = 8

        private const val HTTP_UNAUTHORIZED = 401
        private const val HTTP_FORBIDDEN = 403
        private const val STATE_AUTHENTICATED = "authenticated"
        private const val STATE_LOCKED = "locked"
        private const val STATE_SIGNED_OUT = "signed_out"
        private const val WORKSPACE_CASHIER = "cashier"
    }
}
