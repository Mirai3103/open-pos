package com.laffy.openpos.core.network

/** Core POS server API surface used by the Android POS client. */
interface PosApi {
    suspend fun health(): HealthStatus
    suspend fun signIn(loginCode: String, pin: String): SignInResult
    suspend fun declareCashier()
    suspend fun authSession(): AuthSession
    suspend fun unlock(pin: String)
    suspend fun lock()
    suspend fun signOut()
    suspend fun activity()
    suspend fun sellableMenu(): List<MenuCategory>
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
    suspend fun tablesOverview(): List<TableOverviewRow>
    suspend fun storeProfile(): StoreProfile
    suspend fun features(): Map<String, Boolean>
    suspend fun sessions(): List<ServiceSession>
    suspend fun session(id: String): ServiceSession
    suspend fun startTakeaway(requestId: String): ServiceSession
    suspend fun startDineIn(tableIds: List<String>, requestId: String): ServiceSession
    suspend fun setSessionTables(sessionId: String, tableIds: List<String>, requestId: String): ServiceSession
    suspend fun setServiceMode(sessionId: String, serviceMode: String, requestId: String): ServiceSession
    suspend fun addItem(sessionId: String, item: NewDraftItem, requestId: String): ServiceSession
    suspend fun setQuantity(sessionId: String, itemId: String, quantity: Int, requestId: String): ServiceSession
    suspend fun setModifiers(sessionId: String, itemId: String, optionIds: List<String>, requestId: String): ServiceSession
    suspend fun setNote(sessionId: String, itemId: String, note: String, requestId: String): ServiceSession
    suspend fun setSize(sessionId: String, itemId: String, sizeId: String?, requestId: String): ServiceSession
    suspend fun removeItem(sessionId: String, itemId: String, requestId: String): ServiceSession
    suspend fun commit(sessionId: String, requestId: String, confirmZero: Boolean = false): ServiceSession
    suspend fun setOrderNote(sessionId: String, note: String, requestId: String): ServiceSession
    suspend fun setDraftItemDiscount(
        sessionId: String,
        itemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession
    suspend fun removeDraftItemDiscount(sessionId: String, itemId: String, requestId: String): ServiceSession
    suspend fun setDraftBillDiscount(
        sessionId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession
    suspend fun removeDraftBillDiscount(sessionId: String, requestId: String): ServiceSession
    suspend fun setCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean = false,
    ): ServiceSession
    suspend fun removeCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        requestId: String,
    ): ServiceSession
    suspend fun setCheckDiscount(
        checkId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean = false,
    ): ServiceSession
    suspend fun removeCheckDiscount(checkId: String, requestId: String): ServiceSession
    suspend fun startNewDraft(sessionId: String, requestId: String): ServiceSession
    suspend fun clearDraft(sessionId: String, requestId: String): ServiceSession
    suspend fun withdrawRound(sessionId: String, reason: String, note: String?, requestId: String): ServiceSession
    suspend fun mergeSessions(absorbedSessionId: String, intoSessionId: String, requestId: String): ServiceSession
    suspend fun payCash(checkId: String, appliedVnd: Long, tenderedVnd: Long, requestId: String): ServiceSession
    suspend fun payManualQr(checkId: String, appliedVnd: Long, requestId: String): ServiceSession
    suspend fun submit(sessionId: String, requestId: String): ServiceSession
    suspend fun fulfillPreparationUnits(unitIds: List<String>, requestId: String): FulfillUnitsResult
    suspend fun cancelPreparationUnit(unitId: String, reason: String, note: String?, requestId: String)
    suspend fun abandon(sessionId: String, requestId: String, reason: String = WireValues.ABANDON_REASON_CUSTOMER_REQUEST): ServiceSession
    suspend fun close(sessionId: String, requestId: String): CompletedSale
    suspend fun changes(since: String?): ChangeSignal
}
