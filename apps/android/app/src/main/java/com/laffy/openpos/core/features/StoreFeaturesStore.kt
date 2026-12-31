package com.laffy.openpos.core.features

import com.laffy.openpos.core.network.CatalogStoreApi
import com.laffy.openpos.core.state.RefreshGate
import com.laffy.openpos.core.state.readCatching
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

const val FEATURE_KDS = "kds"
const val FEATURE_BLIND_SHIFT_COUNT = "blind_shift_count"

/** Fail-closed: KDS is treated as enabled until the server explicitly returns `false`. */
fun isKdsEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_KDS) != false

/** Fail-closed: blind shift count stays ON until the server explicitly returns `false`. */
fun isBlindShiftCountEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_BLIND_SHIFT_COUNT) != false

data class StoreFeaturesState(
    val features: Map<String, Boolean>? = null,
    val loaded: Boolean = false,
) {
    val kdsEnabled: Boolean
        get() = isKdsEnabled(features)

    val blindShiftCountEnabled: Boolean
        get() = isBlindShiftCountEnabled(features)
}

/**
 * Single owner of store-wide feature switches fetched from `GET /api/v1/features`.
 * Guards against out-of-order refreshes and preserves the last known map on transient failures.
 */
class StoreFeaturesStore(
    private val api: () -> CatalogStoreApi,
) {
    private val _state = MutableStateFlow(StoreFeaturesState())
    val state: StateFlow<StoreFeaturesState> = _state.asStateFlow()

    private val gate = RefreshGate()

    suspend fun refresh() {
        val ticket = gate.begin()
        val result = readCatching { api().features() }
        if (!gate.isCurrent(ticket)) return
        val fetched = result.getOrNull() ?: return
        _state.update {
            StoreFeaturesState(
                features = fetched.toMap(),
                loaded = true,
            )
        }
    }

    fun reset() {
        gate.advanceEpoch()
        _state.value = StoreFeaturesState()
    }
}
