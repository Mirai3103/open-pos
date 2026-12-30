package com.laffy.openpos.core.network

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import okhttp3.Request

internal class AuthApiClient(
    private val transport: PosHttpTransport,
) : AuthApi {
    /** `GET /health` readiness probe; unauthenticated on the server. */
    override suspend fun health(): HealthStatus {
        val request = Request.Builder().url("${transport.baseUrl}/health").get().build()
        return transport.executeCall(transport.httpClient, request) { response, body ->
            if (!response.isSuccessful) {
                throw PosApiException(
                    statusCode = response.code,
                    code = "HTTP_${response.code}",
                    message = "GET /health failed with HTTP ${response.code}",
                )
            }
            transport.decodeBody(HealthStatus.serializer(), body, response.code, "GET /health")
        }
    }

    override suspend fun signIn(loginCode: String, pin: String): SignInResult = transport.post(
        url = transport.apiUrl("auth", "sign-in"),
        body = transport.json.encodeToString(SignInBody.serializer(), SignInBody(loginCode, pin)),
        dataSerializer = SignInResult.serializer(),
        authenticate = false,
        authFailurePolicy = AuthFailurePolicy.Silent,
    )

    override suspend fun declareCashier() {
        transport.postUnit(
            url = transport.apiUrl("auth", "workspace"),
            body = transport.json.encodeToString(
                DeclareWorkspaceBody.serializer(),
                DeclareWorkspaceBody(WireValues.WORKSPACE_CASHIER),
            ),
        )
    }

    override suspend fun authSession(): AuthSession = transport.get(
        url = transport.apiUrl("auth", "session"),
        dataSerializer = AuthSession.serializer(),
    )

    override suspend fun unlock(pin: String) {
        transport.postUnit(
            url = transport.apiUrl("auth", "unlock"),
            body = transport.json.encodeToString(UnlockBody.serializer(), UnlockBody(pin)),
            authFailurePolicy = AuthFailurePolicy.Silent,
        )
    }

    override suspend fun lock() {
        transport.postUnit(url = transport.apiUrl("auth", "lock"), body = PosHttpTransport.EMPTY_JSON_BODY)
    }

    override suspend fun signOut() {
        transport.postUnit(url = transport.apiUrl("auth", "sign-out"), body = PosHttpTransport.EMPTY_JSON_BODY)
    }

    override suspend fun activity() {
        transport.postUnit(url = transport.apiUrl("auth", "activity"), body = PosHttpTransport.EMPTY_JSON_BODY)
    }

    @Serializable
    private data class SignInBody(
        @SerialName("login_code") val loginCode: String,
        val pin: String,
    )

    @Serializable
    private data class DeclareWorkspaceBody(
        val workspace: String,
    )

    @Serializable
    private data class UnlockBody(
        val pin: String,
    )
}
