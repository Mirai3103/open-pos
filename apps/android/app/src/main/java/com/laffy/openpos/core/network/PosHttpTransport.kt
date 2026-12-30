package com.laffy.openpos.core.network

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * Per-request auth-failure policy. The transport never inspects URL paths or a
 * global error-code blocklist; every endpoint adapter declares its exceptions.
 */
internal class AuthFailurePolicy(
    val notifyOnUnauthorized: Boolean = true,
    val notifyOnForbidden: Boolean = true,
    val ignoredForbiddenCodes: Set<String> = emptySet(),
) {
    fun shouldNotify(statusCode: Int, code: String): Boolean = when (statusCode) {
        401 -> notifyOnUnauthorized
        403 -> notifyOnForbidden && code !in ignoredForbiddenCodes
        else -> false
    }

    companion object {
        val Default = AuthFailurePolicy()
        val Silent = AuthFailurePolicy(notifyOnUnauthorized = false, notifyOnForbidden = false)
        fun ignoreForbiddenCodes(vararg codes: String): AuthFailurePolicy =
            AuthFailurePolicy(ignoredForbiddenCodes = codes.toSet())
    }
}

/**
 * Single shared HTTP transport for all Core POS API seams. Owns OkHttp calls,
 * bearer header construction, envelope/error decoding, [PosApiException]
 * construction, long-poll client timeouts, and the sole `onAuthFailure` dispatch.
 */
internal class PosHttpTransport(
    baseUrl: String,
    private val token: () -> String?,
    private val onAuthFailure: (token: String?, error: PosApiException) -> Unit,
    val httpClient: OkHttpClient,
    val json: Json,
    private val ioDispatcher: CoroutineDispatcher,
) {
    val baseUrl: String = baseUrl.trimEnd('/')
    private val apiRoot: HttpUrl = "${this.baseUrl}/api/v1".toHttpUrl()
    private val longPollClient: OkHttpClient by lazy {
        httpClient.newBuilder()
            .readTimeout(15, TimeUnit.SECONDS)
            .callTimeout(20, TimeUnit.SECONDS)
            .build()
    }

    fun apiUrl(vararg segments: String): HttpUrl =
        apiRoot.newBuilder().apply {
            for (segment in segments) {
                addPathSegment(segment)
            }
        }.build()

    fun jsonBody(raw: String): RequestBody = raw.toRequestBody(JSON_MEDIA_TYPE)

    private fun buildRequest(
        url: HttpUrl,
        authenticate: Boolean,
        configure: Request.Builder.() -> Request.Builder,
    ): Pair<Request, String?> {
        val tokenUsed = if (authenticate) token()?.takeIf { it.isNotBlank() } else null
        val builder = Request.Builder().url(url)
        if (tokenUsed != null) {
            builder.header("Authorization", "Bearer $tokenUsed")
        }
        return builder.configure().build() to tokenUsed
    }

    suspend fun <T> get(
        url: HttpUrl,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { get() }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    suspend fun <T> getNullable(
        url: HttpUrl,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T? {
        val (request, tokenUsed) = buildRequest(url, authenticate) { get() }
        return executeNullableEnvelope(httpClient, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    suspend fun getLongPoll(
        url: HttpUrl,
        dataSerializer: KSerializer<ChangeSignal>,
    ): ChangeSignal {
        val (request, tokenUsed) = buildRequest(url, authenticate = true) { get() }
        return executeEnvelope(longPollClient, request, dataSerializer, tokenUsed)
    }

    suspend fun <T> post(
        url: HttpUrl,
        body: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { post(jsonBody(body)) }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    suspend fun postUnit(
        url: HttpUrl,
        body: String,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ) {
        val (request, tokenUsed) = buildRequest(url, authenticate) { post(jsonBody(body)) }
        executeCall(httpClient, request, tokenUsed) { response, rawBody ->
            if (!response.isSuccessful) {
                throw apiError(response.code, rawBody, tokenUsed, authFailurePolicy)
            }
            if (rawBody.isNotBlank()) {
                val envelope = decodeBody(
                    ApiEnvelope.serializer(JsonElement.serializer()),
                    rawBody,
                    response.code,
                    "${request.method} ${request.url.encodedPath}",
                )
                if (!envelope.success) {
                    throw PosApiException(
                        statusCode = response.code,
                        code = envelope.error?.code?.takeIf { it.isNotBlank() } ?: ServerErrorCodes.INVALID_RESPONSE,
                        message = envelope.error?.message?.takeIf { it.isNotBlank() }
                            ?: "${request.method} ${request.url.encodedPath} failed",
                    )
                }
            }
        }
    }

    suspend fun <T> patch(
        url: HttpUrl,
        body: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { patch(jsonBody(body)) }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    suspend fun <T> put(
        url: HttpUrl,
        body: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { put(jsonBody(body)) }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    suspend fun <T> deleteWithRequestId(
        url: HttpUrl,
        requestId: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T {
        val deleteUrl = url.newBuilder()
            .addQueryParameter("request_id", requestId)
            .build()
        val (request, tokenUsed) = buildRequest(deleteUrl, authenticate) { delete() }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    suspend fun <T> executeEnvelope(
        client: OkHttpClient,
        request: Request,
        dataSerializer: KSerializer<T>,
        tokenUsed: String?,
        authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default,
    ): T = executeCall(client, request, tokenUsed) { response, body ->
        decodeEnvelopeData(response.code, body, request, dataSerializer, tokenUsed, authFailurePolicy)
            ?: throw PosApiException(
                statusCode = response.code,
                code = ServerErrorCodes.EMPTY_RESPONSE,
                message = "${request.method} ${request.url.encodedPath} returned empty data",
            )
    }

    private suspend fun <T> executeNullableEnvelope(
        client: OkHttpClient,
        request: Request,
        dataSerializer: KSerializer<T>,
        tokenUsed: String?,
        authFailurePolicy: AuthFailurePolicy,
    ): T? = executeCall(client, request, tokenUsed) { response, body ->
        decodeEnvelopeData(response.code, body, request, dataSerializer, tokenUsed, authFailurePolicy)
    }

    private fun <T> decodeEnvelopeData(
        statusCode: Int,
        body: String,
        request: Request,
        dataSerializer: KSerializer<T>,
        tokenUsed: String?,
        authFailurePolicy: AuthFailurePolicy,
    ): T? {
        if (statusCode !in 200..299) {
            throw apiError(statusCode, body, tokenUsed, authFailurePolicy)
        }
        val envelope = decodeBody(
            ApiEnvelope.serializer(dataSerializer),
            body,
            statusCode,
            "${request.method} ${request.url.encodedPath}",
        )
        if (!envelope.success) {
            throw PosApiException(
                statusCode = statusCode,
                code = envelope.error?.code?.takeIf { it.isNotBlank() } ?: ServerErrorCodes.INVALID_RESPONSE,
                message = envelope.error?.message?.takeIf { it.isNotBlank() }
                    ?: "${request.method} ${request.url.encodedPath} failed",
            )
        }
        return envelope.data
    }

    private fun apiError(
        statusCode: Int,
        rawBody: String,
        tokenUsed: String?,
        authFailurePolicy: AuthFailurePolicy,
    ): PosApiException {
        val envelope = decodeOptionalEnvelope(rawBody, JsonElement.serializer())
        val code = envelope?.error?.code?.takeIf { it.isNotBlank() } ?: "HTTP_$statusCode"
        val message = envelope?.error?.message?.takeIf { it.isNotBlank() } ?: "HTTP $statusCode"
        val error = PosApiException(statusCode = statusCode, code = code, message = message)
        if (authFailurePolicy.shouldNotify(statusCode, code)) {
            onAuthFailure(tokenUsed, error)
        }
        return error
    }

    private fun <T> decodeOptionalEnvelope(
        rawBody: String,
        dataSerializer: KSerializer<T>,
    ): ApiEnvelope<T>? {
        if (rawBody.isBlank()) return null
        return try {
            json.decodeFromString(ApiEnvelope.serializer(dataSerializer), rawBody)
        } catch (_: SerializationException) {
            null
        } catch (_: IllegalArgumentException) {
            null
        }
    }

    fun <T> decodeBody(
        serializer: KSerializer<T>,
        body: String,
        statusCode: Int,
        label: String,
    ): T = try {
        json.decodeFromString(serializer, body)
    } catch (error: SerializationException) {
        throw PosApiException(
            statusCode = statusCode,
            code = ServerErrorCodes.INVALID_RESPONSE,
            message = "$label returned an unexpected response body",
            cause = error,
        )
    } catch (error: IllegalArgumentException) {
        throw PosApiException(
            statusCode = statusCode,
            code = ServerErrorCodes.INVALID_RESPONSE,
            message = "$label returned an unexpected response body",
            cause = error,
        )
    }

    suspend fun <T> executeCall(
        client: OkHttpClient,
        request: Request,
        tokenUsed: String? = null,
        block: (Response, String) -> T,
    ): T = withContext(ioDispatcher) {
        val response = try {
            client.newCall(request).await()
        } catch (error: IOException) {
            throw PosApiException(
                statusCode = null,
                code = ServerErrorCodes.NETWORK_ERROR,
                message = error.message ?: "Network error",
                cause = error,
            )
        }
        response.use { res ->
            val body = try {
                res.body.string()
            } catch (error: IOException) {
                throw PosApiException(
                    statusCode = null,
                    code = ServerErrorCodes.NETWORK_ERROR,
                    message = error.message ?: "Network error",
                    cause = error,
                )
            }
            block(res, body)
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
        private val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()
        const val EMPTY_JSON_BODY = "{}"
    }
}
