package com.laffy.openpos.app

import android.content.Context
import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiClient
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.core.storage.SharedAppPrefs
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

    private var cachedBaseUrl: String? = null
    private var cachedApi: PosApi? = null

    fun api(): PosApi {
        val baseUrl = checkNotNull(prefs.serverUrl) { "Server URL is not configured" }
        val current = cachedApi
        if (current != null && cachedBaseUrl == baseUrl) {
            return current
        }
        val client = PosApiClient(
            baseUrl = baseUrl,
            token = { prefs.token },
            onAuthFailure = {},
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
    }
}
