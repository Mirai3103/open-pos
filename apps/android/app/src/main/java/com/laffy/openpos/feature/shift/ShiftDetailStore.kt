package com.laffy.openpos.feature.shift

import androidx.annotation.StringRes
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ShiftApi
import com.laffy.openpos.core.network.ShiftDetail
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.concurrent.atomic.AtomicLong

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
 * while a shift is `OPEN`. Guards against out-of-order responses via [epoch] and
 * [refreshGeneration], drops cached data immediately on [clear], and revalidates
 * store features via [onForbidden] if the server returns `403 FORBIDDEN`.
 */
class ShiftDetailStore(
    private val api: () -> ShiftApi,
    private val onForbidden: suspend () -> Unit = {},
) {
    private val _state = MutableStateFlow(ShiftDetailState())
    val state: StateFlow<ShiftDetailState> = _state.asStateFlow()

    private val epoch = AtomicLong(0L)
    private val refreshGeneration = AtomicLong(0L)

    suspend fun refresh(shiftId: String) {
        val epochAtStart = epoch.get()
        val generation = refreshGeneration.incrementAndGet()

        _state.update { current ->
            if (epoch.get() != epochAtStart || refreshGeneration.get() != generation) {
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
            if (epoch.get() == epochAtStart && refreshGeneration.get() == generation) {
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

        if (epoch.get() != epochAtStart) return
        if (refreshGeneration.get() != generation) return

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
        epoch.incrementAndGet()
        refreshGeneration.incrementAndGet()
        _state.value = ShiftDetailState()
    }

    companion object {
        private const val HTTP_FORBIDDEN = 403
        val REFRESH_TOPICS: Set<String> = setOf("sales", "shift", "tables")
    }
}
