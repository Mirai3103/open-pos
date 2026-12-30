package com.laffy.openpos.core.network

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

internal class ShiftApiClient(
    private val transport: PosHttpTransport,
) : ShiftApi {
    override suspend fun currentShift(): CurrentShift? = transport.getNullable(
        url = transport.apiUrl("shifts", "current"),
        dataSerializer = CurrentShift.serializer(),
    )

    override suspend fun openShift(
        openingFloatVnd: Long,
        requestId: String,
    ): SalesShiftOpened = transport.post(
        url = transport.apiUrl("shifts"),
        body = transport.json.encodeToString(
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
    ): CashMovementResult = transport.post(
        url = transport.apiUrl("shifts", shiftId, "cash-movements"),
        body = transport.json.encodeToString(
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
        authFailurePolicy = AuthFailurePolicy.ignoreForbiddenCodes(
            ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE,
        ),
    )

    override suspend fun startReconciliation(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): CurrentShift = transport.post(
        url = transport.apiUrl("shifts", shiftId, "reconciliation"),
        body = transport.json.encodeToString(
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
    ): CashCountResult = transport.post(
        url = transport.apiUrl("shifts", shiftId, "reconciliation", "cash-counts"),
        body = transport.json.encodeToString(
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
    ): QrObservationResult = transport.post(
        url = transport.apiUrl("shifts", shiftId, "reconciliation", "qr-observations"),
        body = transport.json.encodeToString(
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
    ): ClosedShiftDetail = transport.post(
        url = transport.apiUrl("shifts", shiftId, "close"),
        body = transport.json.encodeToString(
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
        authFailurePolicy = AuthFailurePolicy.ignoreForbiddenCodes(
            ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE,
        ),
    )

    /**
     * Cashiers reading an OPEN shift while `blind_shift_count` is ON get
     * `403 FORBIDDEN`; [ShiftDetailStore] owns that revalidation, so it must not
     * propagate into `SessionManager.onAuthFailure`. A `401` still notifies.
     */
    override suspend fun shiftDetail(shiftId: String): ShiftDetail = transport.get(
        url = transport.apiUrl("reports", "shifts", shiftId, "detail"),
        dataSerializer = ShiftDetail.serializer(),
        authFailurePolicy = AuthFailurePolicy(notifyOnForbidden = false),
    )

    override suspend fun completedSale(completedSaleId: String): CompletedSale = transport.get(
        url = transport.apiUrl("sales", "completed-sales", completedSaleId),
        dataSerializer = CompletedSale.serializer(),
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
}
