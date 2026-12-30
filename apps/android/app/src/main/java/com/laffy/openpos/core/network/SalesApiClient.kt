package com.laffy.openpos.core.network

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer

internal class SalesApiClient(
    private val transport: PosHttpTransport,
) : SalesApi {
    override suspend fun sessions(): List<ServiceSession> = transport.get(
        url = transport.apiUrl("sales", "service-sessions"),
        dataSerializer = ListSerializer(ServiceSession.serializer()),
    )

    override suspend fun session(id: String): ServiceSession = transport.get(
        url = transport.apiUrl("sales", "service-sessions", id),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun startTakeaway(requestId: String): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", "takeaway"),
        body = transport.json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun startDineIn(
        tableIds: List<String>,
        requestId: String,
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", "dine-in"),
        body = transport.json.encodeToString(
            TableIdsBody.serializer(),
            TableIdsBody(requestId = requestId, tableIds = tableIds),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setSessionTables(
        sessionId: String,
        tableIds: List<String>,
        requestId: String,
    ): ServiceSession = transport.put(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "tables"),
        body = transport.json.encodeToString(
            TableIdsBody.serializer(),
            TableIdsBody(requestId = requestId, tableIds = tableIds),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setServiceMode(
        sessionId: String,
        serviceMode: String,
        requestId: String,
    ): ServiceSession = transport.put(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "service-mode"),
        body = transport.json.encodeToString(
            SetServiceModeBody.serializer(),
            SetServiceModeBody(requestId = requestId, serviceMode = serviceMode),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun addItem(
        sessionId: String,
        item: NewDraftItem,
        requestId: String,
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.patch(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "quantity"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.patch(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "modifiers"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.patch(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "preparation-note"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.patch(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "size"),
        body = transport.json.encodeToString(
            SetSizeBody.serializer(),
            SetSizeBody(requestId = requestId, sizeId = sizeId),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun removeItem(
        sessionId: String,
        itemId: String,
        requestId: String,
    ): ServiceSession = transport.deleteWithRequestId(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun commit(
        sessionId: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "commit"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.put(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "note"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.put(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "discount"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.deleteWithRequestId(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "items", itemId, "discount"),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun setDraftBillDiscount(
        sessionId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession = transport.put(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "discount"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.deleteWithRequestId(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "discount"),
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
    ): ServiceSession = transport.put(
        url = transport.apiUrl(
            "sales",
            "service-sessions",
            sessionId,
            "committed-items",
            committedItemId,
            "discount",
        ),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.deleteWithRequestId(
        url = transport.apiUrl(
            "sales",
            "service-sessions",
            sessionId,
            "committed-items",
            committedItemId,
            "discount",
        ),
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
    ): ServiceSession = transport.put(
        url = transport.apiUrl("sales", "checks", checkId, "discount"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.deleteWithRequestId(
        url = transport.apiUrl("sales", "checks", checkId, "discount"),
        requestId = requestId,
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun startNewDraft(sessionId: String, requestId: String): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft"),
        body = transport.json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun clearDraft(sessionId: String, requestId: String): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "draft", "clear"),
        body = transport.json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun withdrawRound(
        sessionId: String,
        reason: String,
        note: String?,
        requestId: String,
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "withdraw-round"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", absorbedSessionId, "merge"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "checks", checkId, "payments", "cash"),
        body = transport.json.encodeToString(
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
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "checks", checkId, "payments", "manual-qr"),
        body = transport.json.encodeToString(
            PayManualQrBody.serializer(),
            PayManualQrBody(
                requestId = requestId,
                appliedAmountVnd = appliedVnd,
                receiptObservedInBankApp = true,
            ),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun submit(sessionId: String, requestId: String): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "submit"),
        body = transport.json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun fulfillPreparationUnits(
        unitIds: List<String>,
        requestId: String,
    ): FulfillUnitsResult = transport.post(
        url = transport.apiUrl("preparation", "units", "fulfill"),
        body = transport.json.encodeToString(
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
        transport.postUnit(
            url = transport.apiUrl("preparation", "units", "cancel"),
            body = transport.json.encodeToString(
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
    ): ServiceSession = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "abandon"),
        body = transport.json.encodeToString(
            AbandonBody.serializer(),
            AbandonBody(requestId = requestId, reason = reason),
        ),
        dataSerializer = ServiceSession.serializer(),
    )

    override suspend fun close(sessionId: String, requestId: String): CompletedSale = transport.post(
        url = transport.apiUrl("sales", "service-sessions", sessionId, "close"),
        body = transport.json.encodeToString(RequestIdBody.serializer(), RequestIdBody(requestId)),
        dataSerializer = CompletedSale.serializer(),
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
}
