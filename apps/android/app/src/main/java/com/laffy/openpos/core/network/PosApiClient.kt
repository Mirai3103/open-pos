package com.laffy.openpos.core.network

import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import okhttp3.Call
import okhttp3.Callback
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

@Serializable
data class HealthStatus(
    val status: String,
    val database: String,
    val version: String,
    val time: String,
)

class PosApiException(
    val statusCode: Int?,
    message: String,
    cause: Throwable? = null,
) : IOException(message, cause)

/**
 * Minimal Core POS HTTP client. The server is authoritative: this client never queues
 * writes offline (CONTEXT.md: Supported POS Client). [baseUrl] is the staff-LAN server
 * address, e.g. `http://192.168.1.10:8080`.
 */
class PosApiClient(
    baseUrl: String,
    private val httpClient: OkHttpClient = defaultHttpClient(),
    private val json: Json = defaultJson,
) {
    private val baseUrl = baseUrl.trimEnd('/')

    /** `GET /health` readiness probe; unauthenticated on the server. */
    suspend fun health(): HealthStatus {
        val request = Request.Builder().url("$baseUrl/health").get().build()
        return httpClient.newCall(request).await().use { response ->
            val body = response.body.string()
            if (!response.isSuccessful) {
                throw PosApiException(
                    statusCode = response.code,
                    message = "GET /health failed with HTTP ${response.code}",
                )
            }
            try {
                json.decodeFromString(HealthStatus.serializer(), body)
            } catch (error: SerializationException) {
                throw PosApiException(
                    statusCode = response.code,
                    message = "GET /health returned an unexpected response body",
                    cause = error,
                )
            } catch (error: IllegalArgumentException) {
                throw PosApiException(
                    statusCode = response.code,
                    message = "GET /health returned an unexpected response body",
                    cause = error,
                )
            }
        }
    }

    private suspend fun Call.await(): Response = suspendCancellableCoroutine { continuation ->
        continuation.invokeOnCancellation { cancel() }
        enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) {
                if (continuation.isActive) continuation.resumeWithException(e)
            }

            override fun onResponse(call: Call, response: Response) {
                if (continuation.isActive) {
                    continuation.resume(response) { _, _, _ -> response.close() }
                } else {
                    response.close()
                }
            }
        })
    }

    companion object {
        private val defaultJson = Json {
            ignoreUnknownKeys = true
            explicitNulls = false
        }

        fun defaultHttpClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(3, TimeUnit.SECONDS)
            .readTimeout(5, TimeUnit.SECONDS)
            .callTimeout(10, TimeUnit.SECONDS)
            .build()
    }
}
