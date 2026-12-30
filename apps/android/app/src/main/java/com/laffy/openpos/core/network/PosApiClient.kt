package com.laffy.openpos.core.network

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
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
 * Core POS HTTP client. The server is authoritative: this client never queues
 * writes offline (CONTEXT.md: Supported POS Client). [baseUrl] is the staff-LAN server
 * address, e.g. `http://192.168.1.10:8080`.
 */
class PosApiClient(
    baseUrl: String,
    private val token: () -> String? = { null },
    private val onAuthFailure: (token: String?, error: PosApiException) -> Unit = { _, _ -> },
    private val httpClient: OkHttpClient = defaultHttpClient(),
    private val json: Json = defaultJson,
    private val ioDispatcher: CoroutineDispatcher = Dispatchers.IO,
) : PosApi {
    private val baseUrl = baseUrl.trimEnd('/')
    private val apiRoot: HttpUrl = "${this.baseUrl}/api/v1".toHttpUrl()
    private val longPollClient: OkHttpClient by lazy {
        httpClient.newBuilder()
            .readTimeout(15, TimeUnit.SECONDS)
            .callTimeout(20, TimeUnit.SECONDS)
            .build()
    }

    /** `GET /health` readiness probe; unauthenticated on the server. */
    override suspend fun health(): HealthStatus {
        val request = Request.Builder().url("$baseUrl/health").get().build()
        return executeCall(httpClient, request) { response, body ->
            if (!response.isSuccessful) {
                throw PosApiException(
                    statusCode = response.code,
                    code = "HTTP_${response.code}",
                    message = "GET /health failed with HTTP ${response.code}",
                )
            }
            decodeBody(HealthStatus.serializer(), body, response.code, "GET /health")
        }
    }

    override suspend fun signIn(loginCode: String, pin: String): SignInResult = post(
        url = apiUrl("auth", "sign-in"),
        body = json.encodeToString(SignInBody.serializer(), SignInBody(loginCode, pin)),
        dataSerializer = SignInResult.serializer(),
        authenticate = false,
    )

    override suspend fun declareCashier() {
        postUnit(
            url = apiUrl("auth", "workspace"),
            body = json.encodeToString(DeclareWorkspaceBody.serializer(), DeclareWorkspaceBody("cashier")),
        )
    }

    override suspend fun authSession(): AuthSession = get(
        url = apiUrl("auth", "session"),
        dataSerializer = AuthSession.serializer(),
    )

    override suspend fun unlock(pin: String) {
        postUnit(
            url = apiUrl("auth", "unlock"),
            body = json.encodeToString(UnlockBody.serializer(), UnlockBody(pin)),
        )
    }

    override suspend fun lock() {
        postUnit(url = apiUrl("auth", "lock"), body = EMPTY_JSON_BODY)
    }

    override suspend fun signOut() {
        postUnit(url = apiUrl("auth", "sign-out"), body = EMPTY_JSON_BODY)
    }

    override suspend fun activity() {
        postUnit(url = apiUrl("auth", "activity"), body = EMPTY_JSON_BODY)
    }

    override suspend fun sellableMenu(): List<MenuCategory> = get(
        url = apiUrl("catalog", "menu", "sellable"),
        dataSerializer = SellableMenuResponse.serializer(),
    ).categories

    override suspend fun currentShift(): CurrentShift? = getNullable(
        url = apiUrl("shifts", "current"),
        dataSerializer = CurrentShift.serializer(),
    )

    override suspend fun openShift(
        openingFloatVnd: Long,
        requestId: String,
    ): SalesShiftOpened = post(
        url = apiUrl("shifts"),
        body = json.encodeToString(
            OpenShiftBody.serializer(),
            OpenShiftBody(
                requestId = requestId,
                openingFloatVnd = openingFloatVnd,
            ),
        ),
        dataSerializer = SalesShiftOpened.serializer(),
    )

    override suspend fun recordCashMovement(
        shiftId: String,
        method: String,
        amountVnd: Long,
        reason: String,
        note: String?,
        approverLoginCode: String,
        managerPin: String,
        requestId: String,
    ): CashMovementResult = post(
        url = apiUrl("shifts", shiftId, "cash-movements"),
        body = json.encodeToString(
            RecordCashMovementBody.serializer(),
            RecordCashMovementBody(
                requestId = requestId,
                method = method,
                amountVnd = amountVnd,
                reason = reason,
                note = note?.ifBlank { null },
                approverLoginCode = approverLoginCode,
                managerPin = managerPin,
            ),
        ),
        dataSerializer = CashMovementResult.serializer(),
    )

    override suspend fun startReconciliation(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): CurrentShift = post(
        url = apiUrl("shifts", shiftId, "reconciliation"),
        body = json.encodeToString(
            CashCountBody.serializer(),
            CashCountBody(
                requestId = requestId,
                countedCashVnd = countedCashVnd,
            ),
        ),
        dataSerializer = CurrentShift.serializer(),
    )

    override suspend fun recordCashCount(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): CashCountResult = post(
        url = apiUrl("shifts", shiftId, "reconciliation", "cash-counts"),
        body = json.encodeToString(
            CashCountBody.serializer(),
            CashCountBody(
                requestId = requestId,
                countedCashVnd = countedCashVnd,
            ),
        ),
        dataSerializer = CashCountResult.serializer(),
    )

    override suspend fun recordQrObservation(
        shiftId: String,
        observedReceivedVnd: Long,
        observedRefundedVnd: Long,
        requestId: String,
    ): QrObservationResult = post(
        url = apiUrl("shifts", shiftId, "reconciliation", "qr-observations"),
        body = json.encodeToString(
            QrObservationBody.serializer(),
            QrObservationBody(
                requestId = requestId,
                observedReceivedVnd = observedReceivedVnd,
                observedRefundedVnd = observedRefundedVnd,
            ),
        ),
        dataSerializer = QrObservationResult.serializer(),
    )

    override suspend fun closeShift(
        shiftId: String,
        finalCashCountId: String,
        finalQrObservationId: String,
        discrepancies: List<ShiftDiscrepancyInput>,
        approverLoginCode: String?,
        managerPin: String?,
        requestId: String,
    ): ClosedShiftDetail = post(
        url = apiUrl("shifts", shiftId, "close"),
        body = json.encodeToString(
            CloseShiftBody.serializer(),
            CloseShiftBody(
                requestId = requestId,
                finalCashCountId = finalCashCountId,
                finalQrObservationId = finalQrObservationId,
                discrepancies = discrepancies.map { it.copy(note = it.note?.ifBlank { null }) },
                approverLoginCode = approverLoginCode?.ifBlank { null },
                managerPin = managerPin?.ifBlank { null },
            ),
        ),
        dataSerializer = ClosedShiftDetail.serializer(),
    )

    override suspend fun shiftDetail(shiftId: String): ShiftDetail = get(
        url = apiUrl("reports", "shifts", shiftId, "detail"),
        dataSerializer = ShiftDetail.serializer(),
    )

    override suspend fun completedSale(completedSaleId: String): CompletedSale = get(
        url = apiUrl("sales", "completed-sales", completedSaleId),
        dataSerializer = CompletedSale.serializer(),
    )

    override suspend fun tablesOverview(): List<TableOverviewRow> = get(
        url = apiUrl("tables", "overview"),
        dataSerializer = ListSerializer(TableOverviewRow.serializer()),
    )

    override suspend fun storeProfile(): StoreProfile = get(
        url = apiUrl("store", "profile"),
        dataSerializer = StoreProfile.serializer(),
    )

    override suspend fun features(): Map<String, Boolean> = get(
        url = apiUrl("features"),
        dataSerializer = MapSerializer(String.serializer(), Boolean.serializer()),
    )

    override suspend fun sessions(): List<ServiceSession> = get(
        url = apiUrl("sales", "service-sessions"),
        dataSerializer = ListSerializer(ServiceSession.serializer()),
    )

    override suspend fun session(id: String): ServiceSession = get(
        url = apiUrl("sales", "service-sessions", id),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun startTakeaway(requestId: String): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", "takeaway"),
        body = json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun startDineIn(
        tableIds: List<String>,
        requestId: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", "dine-in"),
        body = json.encodeToString(
            TableIdsBody.serializer(),
            TableIdsBody(requestId = requestId, tableIds = tableIds),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setSessionTables(
        sessionId: String,
        tableIds: List<String>,
        requestId: String,
    ): ServiceSession = put(
        url = apiUrl("sales", "service-sessions", sessionId, "tables"),
        body = json.encodeToString(
            TableIdsBody.serializer(),
            TableIdsBody(requestId = requestId, tableIds = tableIds),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setServiceMode(
        sessionId: String,
        serviceMode: String,
        requestId: String,
    ): ServiceSession = put(
        url = apiUrl("sales", "service-sessions", sessionId, "service-mode"),
        body = json.encodeToString(
            SetServiceModeBody.serializer(),
            SetServiceModeBody(requestId = requestId, serviceMode = serviceMode),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun addItem(
        sessionId: String,
        item: NewDraftItem,
        requestId: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items"),
        body = json.encodeToString(
            AddDraftItemBody.serializer(),
            AddDraftItemBody(
                requestId = requestId,
                menuItemId = item.menuItemId,
                sizeId = item.sizeId,
                preparationNote = item.note.ifBlank { null },
                modifierOptionIds = item.optionIds,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setQuantity(
        sessionId: String,
        itemId: String,
        quantity: Int,
        requestId: String,
    ): ServiceSession = patch(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "quantity"),
        body = json.encodeToString(
            SetQuantityBody.serializer(),
            SetQuantityBody(requestId = requestId, quantity = quantity),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setModifiers(
        sessionId: String,
        itemId: String,
        optionIds: List<String>,
        requestId: String,
    ): ServiceSession = patch(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "modifiers"),
        body = json.encodeToString(
            SetModifiersBody.serializer(),
            SetModifiersBody(requestId = requestId, modifierOptionIds = optionIds),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setNote(
        sessionId: String,
        itemId: String,
        note: String,
        requestId: String,
    ): ServiceSession = patch(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "preparation-note"),
        body = json.encodeToString(
            SetNoteBody.serializer(),
            SetNoteBody(requestId = requestId, preparationNote = note.ifBlank { null }),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setSize(
        sessionId: String,
        itemId: String,
        sizeId: String?,
        requestId: String,
    ): ServiceSession = patch(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "size"),
        body = json.encodeToString(
            SetSizeBody.serializer(),
            SetSizeBody(requestId = requestId, sizeId = sizeId),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun removeItem(
        sessionId: String,
        itemId: String,
        requestId: String,
    ): ServiceSession = deleteWithRequestId(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun commit(
        sessionId: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "commit"),
        body = json.encodeToString(
            CommitBody.serializer(),
            CommitBody(
                requestId = requestId,
                confirmZero = if (confirmZero) true else null,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setOrderNote(
        sessionId: String,
        note: String,
        requestId: String,
    ): ServiceSession = put(
        url = apiUrl("sales", "service-sessions", sessionId, "note"),
        body = json.encodeToString(
            SetOrderNoteBody.serializer(),
            SetOrderNoteBody(requestId = requestId, note = note),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setDraftItemDiscount(
        sessionId: String,
        itemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession = put(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "discount"),
        body = json.encodeToString(
            ManualDiscountBody.serializer(),
            ManualDiscountBody(
                requestId = requestId,
                kind = kind,
                value = value,
                reason = reason,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun removeDraftItemDiscount(
        sessionId: String,
        itemId: String,
        requestId: String,
    ): ServiceSession = deleteWithRequestId(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "discount"),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setDraftBillDiscount(
        sessionId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession = put(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "discount"),
        body = json.encodeToString(
            ManualDiscountBody.serializer(),
            ManualDiscountBody(
                requestId = requestId,
                kind = kind,
                value = value,
                reason = reason,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun removeDraftBillDiscount(
        sessionId: String,
        requestId: String,
    ): ServiceSession = deleteWithRequestId(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "discount"),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession = put(
        url = apiUrl("sales", "service-sessions", sessionId, "committed-items", committedItemId, "discount"),
        body = json.encodeToString(
            ManualDiscountBody.serializer(),
            ManualDiscountBody(
                requestId = requestId,
                kind = kind,
                value = value,
                reason = reason,
                confirmZero = if (confirmZero) true else null,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun removeCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        requestId: String,
    ): ServiceSession = deleteWithRequestId(
        url = apiUrl("sales", "service-sessions", sessionId, "committed-items", committedItemId, "discount"),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setCheckDiscount(
        checkId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession = put(
        url = apiUrl("sales", "checks", checkId, "discount"),
        body = json.encodeToString(
            ManualDiscountBody.serializer(),
            ManualDiscountBody(
                requestId = requestId,
                kind = kind,
                value = value,
                reason = reason,
                confirmZero = if (confirmZero) true else null,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun removeCheckDiscount(
        checkId: String,
        requestId: String,
    ): ServiceSession = deleteWithRequestId(
        url = apiUrl("sales", "checks", checkId, "discount"),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun startNewDraft(sessionId: String, requestId: String): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "draft"),
        body = json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun clearDraft(sessionId: String, requestId: String): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "draft", "clear"),
        body = json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun withdrawRound(
        sessionId: String,
        reason: String,
        note: String?,
        requestId: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "withdraw-round"),
        body = json.encodeToString(
            WithdrawRoundBody.serializer(),
            WithdrawRoundBody(
                requestId = requestId,
                reason = reason,
                note = note?.ifBlank { null },
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun mergeSessions(
        absorbedSessionId: String,
        intoSessionId: String,
        requestId: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", absorbedSessionId, "merge"),
        body = json.encodeToString(
            MergeSessionsBody.serializer(),
            MergeSessionsBody(
                requestId = requestId,
                intoServiceSessionId = intoSessionId,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun payCash(
        checkId: String,
        appliedVnd: Long,
        tenderedVnd: Long,
        requestId: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "checks", checkId, "payments", "cash"),
        body = json.encodeToString(
            PayCashBody.serializer(),
            PayCashBody(
                requestId = requestId,
                appliedAmountVnd = appliedVnd,
                cashTenderedVnd = tenderedVnd,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun payManualQr(
        checkId: String,
        appliedVnd: Long,
        requestId: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "checks", checkId, "payments", "manual-qr"),
        body = json.encodeToString(
            PayManualQrBody.serializer(),
            PayManualQrBody(
                requestId = requestId,
                appliedAmountVnd = appliedVnd,
                receiptObservedInBankApp = true,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun submit(sessionId: String, requestId: String): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "submit"),
        body = json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun fulfillPreparationUnits(
        unitIds: List<String>,
        requestId: String,
    ): FulfillUnitsResult = post(
        url = apiUrl("preparation", "units", "fulfill"),
        body = json.encodeToString(
            FulfillPreparationUnitsBody.serializer(),
            FulfillPreparationUnitsBody(
                requestId = requestId,
                preparationUnitIds = unitIds,
            ),
        ),
        dataSerializer = FulfillUnitsResult.serializer(),
    )

    override suspend fun cancelPreparationUnit(
        unitId: String,
        reason: String,
        note: String?,
        requestId: String,
    ) {
        postUnit(
            url = apiUrl("preparation", "units", "cancel"),
            body = json.encodeToString(
                CancelPreparationUnitsBody.serializer(),
                CancelPreparationUnitsBody(
                    requestId = requestId,
                    preparationUnitIds = listOf(unitId),
                    kind = WireValues.ADJUSTMENT_KIND_CANCELLATION,
                    reason = reason,
                    note = note?.ifBlank { null },
                ),
            ),
        )
    }

    override suspend fun abandon(
        sessionId: String,
        requestId: String,
        reason: String,
    ): ServiceSession = post(
        url = apiUrl("sales", "service-sessions", sessionId, "abandon"),
        body = json.encodeToString(
            AbandonBody.serializer(),
            AbandonBody(requestId = requestId, reason = reason),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun close(sessionId: String, requestId: String): CompletedSale = post(
        url = apiUrl("sales", "service-sessions", sessionId, "close"),
        body = json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = CompletedSale.serializer(),
    )

    override suspend fun changes(since: String?): ChangeSignal {
        val url = apiUrl("changes").newBuilder().apply {
            if (!since.isNullOrBlank()) {
                addQueryParameter("since", since)
            }
        }.build()
        val (request, tokenUsed) = buildRequest(url, authenticate = true) { get() }
        return executeEnvelope(longPollClient, request, ChangeSignal.serializer(), tokenUsed)
    }

    private fun apiUrl(vararg segments: String): HttpUrl =
        apiRoot.newBuilder().apply {
            for (segment in segments) {
                addPathSegment(segment)
            }
        }.build()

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

    private fun jsonBody(raw: String): RequestBody = raw.toRequestBody(JSON_MEDIA_TYPE)

    private suspend fun <T> get(
        url: HttpUrl,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { get() }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }

    private suspend fun <T> getNullable(
        url: HttpUrl,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
    ): T? {
        val (request, tokenUsed) = buildRequest(url, authenticate) { get() }
        return executeNullableEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }

    private suspend fun <T> post(
        url: HttpUrl,
        body: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { post(jsonBody(body)) }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }

    private suspend fun postUnit(
        url: HttpUrl,
        body: String,
        authenticate: Boolean = true,
    ) {
        val (request, tokenUsed) = buildRequest(url, authenticate) { post(jsonBody(body)) }
        executeCall(httpClient, request, tokenUsed) { response, rawBody ->
            if (!response.isSuccessful) {
                throw apiError(response.code, rawBody, request.url.encodedPath, tokenUsed)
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

    private suspend fun <T> patch(
        url: HttpUrl,
        body: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { patch(jsonBody(body)) }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }

    private suspend fun <T> put(
        url: HttpUrl,
        body: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
    ): T {
        val (request, tokenUsed) = buildRequest(url, authenticate) { put(jsonBody(body)) }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }

    private suspend fun <T> deleteWithRequestId(
        url: HttpUrl,
        requestId: String,
        dataSerializer: KSerializer<T>,
        authenticate: Boolean = true,
    ): T {
        val deleteUrl = url.newBuilder()
            .addQueryParameter("request_id", requestId)
            .build()
        val (request, tokenUsed) = buildRequest(deleteUrl, authenticate) { delete() }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }

    private suspend fun <T> executeEnvelope(
        client: OkHttpClient,
        request: Request,
        dataSerializer: KSerializer<T>,
        tokenUsed: String?,
    ): T = executeCall(client, request, tokenUsed) { response, body ->
        decodeEnvelopeData(response.code, body, request, dataSerializer, tokenUsed)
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
    ): T? = executeCall(client, request, tokenUsed) { response, body ->
        decodeEnvelopeData(response.code, body, request, dataSerializer, tokenUsed)
    }

    private fun <T> decodeEnvelopeData(
        statusCode: Int,
        body: String,
        request: Request,
        dataSerializer: KSerializer<T>,
        tokenUsed: String?,
    ): T? {
        if (statusCode !in 200..299) {
            throw apiError(statusCode, body, request.url.encodedPath, tokenUsed)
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
        path: String,
        tokenUsed: String?,
    ): PosApiException {
        val envelope = decodeOptionalEnvelope(rawBody, JsonElement.serializer())
        val code = envelope?.error?.code?.takeIf { it.isNotBlank() } ?: "HTTP_$statusCode"
        val message = envelope?.error?.message?.takeIf { it.isNotBlank() } ?: "HTTP $statusCode"
        val error = PosApiException(statusCode = statusCode, code = code, message = message)
        val skipAuthFailure = path in SKIP_AUTH_FAILURE_PATHS ||
            (
                statusCode == 403 &&
                    (code == ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE || code == ServerErrorCodes.FEATURE_DISABLED)
            )
        if ((statusCode == 401 || statusCode == 403) && !skipAuthFailure) {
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

    private fun <T> decodeBody(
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

    private suspend fun <T> executeCall(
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

    @Serializable
    private data class RequestIdBody(
        @SerialName("request_id") val requestId: String,
    )

    @Serializable
    private data class CommitBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("confirm_zero") val confirmZero: Boolean? = null,
    )

    @Serializable
    private data class SetOrderNoteBody(
        @SerialName("request_id") val requestId: String,
        val note: String,
    )

    @Serializable
    private data class ManualDiscountBody(
        @SerialName("request_id") val requestId: String,
        val kind: String,
        val value: Long,
        val reason: String,
        @SerialName("confirm_zero") val confirmZero: Boolean? = null,
    )

    @Serializable
    private data class TableIdsBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("table_ids") val tableIds: List<String>,
    )

    @Serializable
    private data class SetServiceModeBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("service_mode") val serviceMode: String,
    )

    @Serializable
    private data class WithdrawRoundBody(
        @SerialName("request_id") val requestId: String,
        val reason: String,
        val note: String? = null,
    )

    @Serializable
    private data class MergeSessionsBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("into_service_session_id") val intoServiceSessionId: String,
    )

    @Serializable
    private data class PayManualQrBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("applied_amount_vnd") val appliedAmountVnd: Long,
        @SerialName("receipt_observed_in_bank_app") val receiptObservedInBankApp: Boolean,
    )

    @Serializable
    private data class FulfillPreparationUnitsBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("preparation_unit_ids") val preparationUnitIds: List<String>,
    )

    @Serializable
    private data class CancelPreparationUnitsBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("preparation_unit_ids") val preparationUnitIds: List<String>,
        val kind: String,
        val reason: String,
        val note: String? = null,
    )

    @Serializable
    private data class AddDraftItemBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("menu_item_id") val menuItemId: String,
        @SerialName("size_id") val sizeId: String? = null,
        @SerialName("preparation_note") val preparationNote: String? = null,
        @SerialName("modifier_option_ids") val modifierOptionIds: List<String>,
    )

    @Serializable
    private data class SetQuantityBody(
        @SerialName("request_id") val requestId: String,
        val quantity: Int,
    )

    @Serializable
    private data class SetModifiersBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("modifier_option_ids") val modifierOptionIds: List<String>,
    )

    @Serializable
    private data class SetNoteBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("preparation_note") val preparationNote: String? = null,
    )

    @Serializable
    private data class SetSizeBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("size_id") val sizeId: String? = null,
    )

    @Serializable
    private data class PayCashBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("applied_amount_vnd") val appliedAmountVnd: Long,
        @SerialName("cash_tendered_vnd") val cashTenderedVnd: Long,
    )

    @Serializable
    private data class AbandonBody(
        @SerialName("request_id") val requestId: String,
        val reason: String,
    )

    @Serializable
    private data class OpenShiftBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("opening_float_vnd") val openingFloatVnd: Long,
    )

    @Serializable
    private data class RecordCashMovementBody(
        @SerialName("request_id") val requestId: String,
        val method: String,
        @SerialName("amount_vnd") val amountVnd: Long,
        val reason: String,
        val note: String? = null,
        @SerialName("approver_login_code") val approverLoginCode: String,
        @SerialName("manager_pin") val managerPin: String,
    )

    @Serializable
    private data class CashCountBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("counted_cash_vnd") val countedCashVnd: Long,
    )

    @Serializable
    private data class QrObservationBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("observed_received_vnd") val observedReceivedVnd: Long,
        @SerialName("observed_refunded_vnd") val observedRefundedVnd: Long,
    )

    @Serializable
    private data class CloseShiftBody(
        @SerialName("request_id") val requestId: String,
        @SerialName("final_cash_count_id") val finalCashCountId: String,
        @SerialName("final_qr_observation_id") val finalQrObservationId: String,
        val discrepancies: List<ShiftDiscrepancyInput>,
        @SerialName("approver_login_code") val approverLoginCode: String? = null,
        @SerialName("manager_pin") val managerPin: String? = null,
    )

    companion object {
        private val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()
        private const val EMPTY_JSON_BODY = "{}"
        private val SKIP_AUTH_FAILURE_PATHS = setOf(
            "/api/v1/auth/unlock",
            "/api/v1/auth/sign-in",
        )

        private val defaultJson = Json {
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
