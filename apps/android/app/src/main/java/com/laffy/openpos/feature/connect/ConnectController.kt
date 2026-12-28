package com.laffy.openpos.feature.connect

import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.storage.AppPrefs
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.serialization.SerializationException
import java.io.IOException

enum class ConnectProblem {
    INVALID_ADDRESS,
    PERMISSION_DENIED,
    NO_ANSWER,
    NOT_OPEN_POS,
    NOT_READY,
}

data class ConnectState(
    val address: String = "",
    val checking: Boolean = false,
    val problem: ConnectProblem? = null,
)

class ConnectController(
    private val prefs: AppPrefs,
    private val probe: suspend (baseUrl: String) -> HealthStatus,
) {
    private val _state = MutableStateFlow(ConnectState(address = prefs.serverUrl.orEmpty()))
    val state: StateFlow<ConnectState> = _state.asStateFlow()

    fun onAddressChange(value: String) {
        _state.update { current ->
            if (current.checking) current else current.copy(address = value, problem = null)
        }
    }

    fun clearProblem() {
        _state.update { current -> current.copy(problem = null) }
    }

    suspend fun connect(input: String, permissionGranted: Boolean): Boolean {
        val normalized = normalizeServerAddress(input)
        if (normalized == null) {
            _state.value = ConnectState(
                address = input,
                checking = false,
                problem = ConnectProblem.INVALID_ADDRESS,
            )
            return false
        }

        if (!permissionGranted) {
            _state.value = ConnectState(
                address = input,
                checking = false,
                problem = ConnectProblem.PERMISSION_DENIED,
            )
            return false
        }

        _state.value = ConnectState(address = input, checking = true, problem = null)

        val health = try {
            probe(normalized)
        } catch (error: CancellationException) {
            throw error
        } catch (error: PosApiException) {
            val problem = when {
                error.statusCode == null -> ConnectProblem.NO_ANSWER
                error.statusCode == 503 -> ConnectProblem.NOT_READY
                error.statusCode == 404 || error.code == "INVALID_RESPONSE" -> ConnectProblem.NOT_OPEN_POS
                error.statusCode in 200..499 -> ConnectProblem.NOT_OPEN_POS
                else -> ConnectProblem.NOT_READY
            }
            _state.value = ConnectState(address = input, checking = false, problem = problem)
            return false
        } catch (_: SerializationException) {
            _state.value = ConnectState(
                address = input,
                checking = false,
                problem = ConnectProblem.NOT_OPEN_POS,
            )
            return false
        } catch (_: IOException) {
            _state.value = ConnectState(
                address = input,
                checking = false,
                problem = ConnectProblem.NO_ANSWER,
            )
            return false
        }

        if (health.status != "healthy") {
            _state.value = ConnectState(
                address = input,
                checking = false,
                problem = ConnectProblem.NOT_READY,
            )
            return false
        }

        if (prefs.serverUrl != normalized) {
            prefs.token = null
            prefs.activeSessionId = null
        }
        prefs.serverUrl = normalized

        _state.value = ConnectState(address = normalized, checking = false, problem = null)
        return true
    }
}
