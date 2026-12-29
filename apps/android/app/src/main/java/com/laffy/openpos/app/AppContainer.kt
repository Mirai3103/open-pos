package com.laffy.openpos.app

import android.content.Context
import android.os.SystemClock
import coil3.ImageLoader
import com.laffy.openpos.core.command.newRequestId
import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.core.image.menuImageLoader
import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiClient
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.core.storage.SharedAppPrefs
import com.laffy.openpos.feature.auth.AuthState
import com.laffy.openpos.feature.auth.SessionManager
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.dinein.DineInController
import com.laffy.openpos.feature.discount.ManualDiscountController
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.CheckoutIds
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient

class AppContainer(context: Context) {
    private val appContext: Context = context.applicationContext
    val prefs: AppPrefs = SharedAppPrefs(appContext)
    val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    /** Shared OkHttpClient so later tasks (e.g. Coil image loading) reuse the connection pool. */
    val httpClient: OkHttpClient = PosApiClient.defaultHttpClient()

    val imageLoader: ImageLoader = menuImageLoader(appContext, httpClient)

    val sessionManager: SessionManager = SessionManager(
        api = ::api,
        prefs = prefs,
        nowMs = SystemClock::elapsedRealtime,
        scope = scope,
    )

    val saleStore: SaleStore = SaleStore(
        api = ::api,
        prefs = prefs,
        scope = scope,
        newId = ::newRequestId,
    )

    val shiftStore: ShiftStore = ShiftStore(
        api = ::api,
        onShiftChanged = saleStore::applyShift,
    )

    val checkoutController: CheckoutController = CheckoutController(
        store = saleStore,
        ids = CheckoutIds(::newRequestId),
        scope = scope,
    )

    val dineInController: DineInController = DineInController(
        store = saleStore,
        newId = ::newRequestId,
        scope = scope,
    )

    val manualDiscountController: ManualDiscountController = ManualDiscountController(
        store = saleStore,
        newId = ::newRequestId,
        scope = scope,
    )

    val storeFeaturesStore: StoreFeaturesStore = StoreFeaturesStore(
        api = ::api,
    )

    val shiftDetailStore: ShiftDetailStore = ShiftDetailStore(
        api = ::api,
        onForbidden = storeFeaturesStore::refresh,
    )

    val pendingOrdersController: PendingOrdersController = PendingOrdersController(
        api = ::api,
        onRefreshFeatures = storeFeaturesStore::refresh,
        onRefreshSessions = saleStore::refreshTablesAndSessions,
        onSessionClosed = saleStore::markSessionClosed,
        newId = ::newRequestId,
        scope = scope,
    )

    init {
        scope.launch {
            sessionManager.state.collect { auth ->
                if (auth is AuthState.SignedOut) {
                    saleStore.clearInMemoryState()
                    shiftStore.reset()
                    shiftDetailStore.clear()
                    checkoutController.reset()
                    dineInController.reset()
                    manualDiscountController.reset()
                    storeFeaturesStore.reset()
                    pendingOrdersController.reset()
                }
            }
        }
    }

    private var cachedBaseUrl: String? = null
    private var cachedApi: PosApi? = null

    @Synchronized
    fun api(): PosApi {
        val baseUrl = checkNotNull(prefs.serverUrl) { "Server URL is not configured" }
        val current = cachedApi
        if (current != null && cachedBaseUrl == baseUrl) {
            return current
        }
        val client = PosApiClient(
            baseUrl = baseUrl,
            token = { prefs.token },
            onAuthFailure = sessionManager::onAuthFailure,
            httpClient = httpClient,
        )
        cachedBaseUrl = baseUrl
        cachedApi = client
        return client
    }

    suspend fun probeHealth(baseUrl: String): HealthStatus =
        PosApiClient(baseUrl = baseUrl, httpClient = httpClient).health()

    fun close() {
        scope.cancel()
        imageLoader.shutdown()
        httpClient.connectionPool.evictAll()
        httpClient.dispatcher.executorService.shutdown()
    }
}
