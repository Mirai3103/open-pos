package com.laffy.openpos.core.network

/** Sales Shift lifecycle, cash movements, reconciliation, and shift reporting. */
interface ShiftApi {
    suspend fun currentShift(): CurrentShift?
    suspend fun openShift(openingFloatVnd: Long, requestId: String): SalesShiftOpened
    suspend fun recordCashMovement(
        shiftId: String,
        method: String,
        amountVnd: Long,
        reason: String,
        note: String?,
        approverLoginCode: String,
        managerPin: String,
        requestId: String,
    ): CashMovementResult
    suspend fun startReconciliation(shiftId: String, countedCashVnd: Long, requestId: String): CurrentShift
    suspend fun recordCashCount(shiftId: String, countedCashVnd: Long, requestId: String): CashCountResult
    suspend fun recordQrObservation(
        shiftId: String,
        observedReceivedVnd: Long,
        observedRefundedVnd: Long,
        requestId: String,
    ): QrObservationResult
    suspend fun closeShift(
        shiftId: String,
        finalCashCountId: String,
        finalQrObservationId: String,
        discrepancies: List<ShiftDiscrepancyInput>,
        approverLoginCode: String?,
        managerPin: String?,
        requestId: String,
    ): ClosedShiftDetail
    suspend fun shiftDetail(shiftId: String): ShiftDetail
    suspend fun completedSale(completedSaleId: String): CompletedSale
}
