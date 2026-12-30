package com.laffy.openpos.core.network

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import java.io.IOException
import java.util.concurrent.TimeUnit

class PosApiException(
    val statusCode: Int?,
    val code: String,
    override val message: String,
    cause: Throwable? = null,
) : IOException(message, cause) {
    /** No answer, or 502/503/504: the command may or may not have been applied. */
    val isOutcomeUnknown: Boolean
        get() = statusCode == null || statusCode in GATEWAY_STATUSES

    companion object {
        private val GATEWAY_STATUSES = setOf(502, 503, 504)
    }
}

/**
 * Core POS HTTP client: composes the five domain API seams over one shared
 * [PosHttpTransport]. The server is authoritative: this client never queues
 * writes offline (CONTEXT.md: Supported POS Client). [baseUrl] is the staff-LAN server
 * address, e.g. `http://192.168.1.10:8080`.
 */
class PosApiClient(
    baseUrl: String,
    token: () -> String? = { null },
    onAuthFailure: (token: String?, error: PosApiException) -> Unit = { _, _ -> },
    httpClient: OkHttpClient = defaultHttpClient(),
    json: Json = defaultJson,
    ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
) : PosApi by CompositePosApi(
    PosHttpTransport(
        baseUrl = baseUrl,
        token = token,
        onAuthFailure = onAuthFailure,
        httpClient = httpClient,
        json = json,
        ioDispatcher = ioDispatcher,
    ),
) {
    companion object {
        internal val defaultJson = Json {
            ignoreUnknownKeys = true
            coerceInputValues = true
            explicitNulls = false
        }

        fun defaultHttpClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(3, TimeUnit.SECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .callTimeout(10, TimeUnit.SECONDS)
            .build()
    }
}

private class CompositePosApi(transport: PosHttpTransport) : PosApi,
    AuthApi by AuthApiClient(transport),
    ShiftApi by ShiftApiClient(transport),
    SalesApi by SalesApiClient(transport),
    CatalogStoreApi by CatalogStoreApiClient(transport),
    ChangesApi by ChangesApiClient(transport)
