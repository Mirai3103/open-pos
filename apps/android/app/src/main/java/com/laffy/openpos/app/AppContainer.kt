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
import com.laffy.openpos.feature.auth.SessionManager
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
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

    val sessionCommands: ServiceSessionCommands = ServiceSessionCommands(
        store = saleStore,
    )
    val checkoutController: CheckoutController = CheckoutController(
        store = saleStore,
        sessionCommands = sessionCommands,
    )

    val storeFeaturesStore: StoreFeaturesStore = StoreFeaturesStore(
        api = ::api,
    )

    val shiftDetailStore: ShiftDetailStore = ShiftDetailStore(
        api = ::api,
        onForbidden = storeFeaturesStore::refresh,
    )

    val shiftStore: ShiftStore = ShiftStore(
        api = ::api,
        commands = saleStore.commands,
        detailStore = shiftDetailStore,
        features = storeFeaturesStore,
        onShiftChanged = saleStore::applyShift,
    )

    val pendingOrdersController: PendingOrdersController = PendingOrdersController(
        api = ::api,
        sessionCommands = sessionCommands,
        onRefreshFeatures = storeFeaturesStore::refresh,
        onRefreshSessions = saleStore::refreshTablesAndSessions,
        newId = ::newRequestId,
        scope = scope,
    )

    private val resets: AppResets = appStoreResets(
        saleStore = saleStore,
        shiftStore = shiftStore,
        shiftDetailStore = shiftDetailStore,
        checkoutController = checkoutController,
        sessionCommands = sessionCommands,
        storeFeaturesStore = storeFeaturesStore,
        pendingOrdersController = pendingOrdersController,
    )

    val coordinator: AppCoordinator = AppCoordinator(
        scope = scope,
        prefs = prefs,
        sessionManager = sessionManager,
        changes = { api() },
        saleStore = saleStore,
        shiftStore = shiftStore,
        shiftDetailStore = shiftDetailStore,
        storeFeaturesStore = storeFeaturesStore,
        sessionCommands = sessionCommands,
        checkoutController = checkoutController,
        pendingOrdersController = pendingOrdersController,
        resetAllStores = resets::resetAll,
    )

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
