package com.laffy.openpos.feature.shift

import androidx.annotation.StringRes
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ShiftApi
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.state.RefreshGate
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class ShiftDetailState(
    val shiftId: String? = null,
    val detail: ShiftDetail? = null,
    val loading: Boolean = false,
    val refreshing: Boolean = false,
    @StringRes val errorRes: Int? = null,
)

/**
 * Single owner of the live `GET /api/v1/reports/shifts/{id}/detail` read projection
 * shown while a shift is `OPEN` and `blind_shift_count` is OFF.
 *
 * Kept separate from [ShiftStore] so [ShiftStore] never retains financial figures
 * while a shift is `OPEN`. Delegates out-of-order response gating to [RefreshGate],
 * drops cached data immediately on [clear], and revalidates store features via
 * [onForbidden] if the server returns `403 FORBIDDEN`.
 */
class ShiftDetailStore(
    private val api: () -> ShiftApi,
    private val onForbidden: suspend () -> Unit = {},
) {
    private val _state = MutableStateFlow(ShiftDetailState())
    val state: StateFlow<ShiftDetailState> = _state.asStateFlow()

    private val gate = RefreshGate()

    suspend fun refresh(shiftId: String) {
        val ticket = gate.begin()

        _state.update { current ->
            if (!gate.isCurrent(ticket)) {
                return@update current
            }
            val sameShift = current.shiftId == shiftId && current.detail != null
            if (sameShift) {
                current.copy(
                    loading = false,
                    refreshing = true,
                )
            } else {
                ShiftDetailState(
                    shiftId = shiftId,
                    detail = null,
                    loading = true,
                    refreshing = false,
                    errorRes = null,
                )
            }
        }

        val result = try {
            Result.success(api().shiftDetail(shiftId))
        } catch (e: CancellationException) {
            if (gate.isCurrent(ticket)) {
                _state.update { current ->
                    if (current.shiftId != shiftId) {
                        current
                    } else {
                        current.copy(
                            loading = false,
                            refreshing = false,
                        )
                    }
                }
            }
            throw e
        } catch (e: Throwable) {
            Result.failure(e)
        }

        if (!gate.isCurrent(ticket)) return

        val fetched = result.getOrNull()
        if (fetched != null) {
            _state.value = ShiftDetailState(
                shiftId = shiftId,
                detail = fetched,
                loading = false,
                refreshing = false,
                errorRes = null,
            )
            return
        }

        val error = result.exceptionOrNull() ?: return
        if (error is PosApiException && error.statusCode == HTTP_FORBIDDEN) {
            clear()
            onForbidden()
            return
        }

        _state.update { current ->
            if (current.shiftId != shiftId) {
                current
            } else {
                current.copy(
                    loading = false,
                    refreshing = false,
                    errorRes = messageRes(error),
                )
            }
        }
    }

    fun clear() {
        gate.advanceEpoch()
        _state.value = ShiftDetailState()
    }

    companion object {
        private const val HTTP_FORBIDDEN = 403
        val REFRESH_TOPICS: Set<String> = setOf("sales", "shift", "tables")
    }
}
