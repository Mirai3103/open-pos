package com.laffy.openpos.testing

import com.laffy.openpos.core.network.AuthSession
import com.laffy.openpos.core.network.CashCountResult
import com.laffy.openpos.core.network.CashMovementResult
import com.laffy.openpos.core.network.ChangeSignal
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.FulfillUnitsResult
import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.NewDraftItem
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.QrObservationResult
import com.laffy.openpos.core.network.SalesShiftOpened
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import com.laffy.openpos.core.network.SignInResult
import com.laffy.openpos.core.network.StoreProfile
import com.laffy.openpos.core.network.TableOverviewRow

/**
 * Reusable test double for [PosApi]. Records every call in order in [calls]
 * and delegates responses to configurable handler lambdas.
 */
class FakePosApi : PosApi {
    val calls: MutableList<String> = mutableListOf()

    var onHealth: suspend () -> HealthStatus = { unscripted("health") }
    var onSignIn: suspend (loginCode: String, pin: String) -> SignInResult = { code, _ ->
        unscripted("signIn $code")
    }
    var onDeclareCashier: suspend () -> Unit = {}
    var onAuthSession: suspend () -> AuthSession = { unscripted("authSession") }
    var onUnlock: suspend (pin: String) -> Unit = {}
    var onLock: suspend () -> Unit = {}
    var onSignOut: suspend () -> Unit = {}
    var onActivity: suspend () -> Unit = {}
    var onSellableMenu: suspend () -> List<MenuCategory> = { emptyList() }
    var onCurrentShift: suspend () -> CurrentShift? = { null }
    var onOpenShift: suspend (openingFloatVnd: Long, requestId: String) -> SalesShiftOpened =
        { amount, reqId -> unscripted("openShift $amount $reqId") }
    var onRecordCashMovement: suspend (
        shiftId: String,
        method: String,
        amountVnd: Long,
        reason: String,
        note: String?,
        approverLoginCode: String,
        managerPin: String,
        requestId: String,
    ) -> CashMovementResult = { shiftId, method, amount, reason, _, _, _, reqId ->
        unscripted("recordCashMovement $shiftId $method $amount $reason $reqId")
    }
    var onStartReconciliation: suspend (
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ) -> CurrentShift = { shiftId, counted, reqId ->
        unscripted("startReconciliation $shiftId $counted $reqId")
    }
    var onRecordCashCount: suspend (
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ) -> CashCountResult = { shiftId, counted, reqId ->
        unscripted("recordCashCount $shiftId $counted $reqId")
    }
    var onRecordQrObservation: suspend (
        shiftId: String,
        observedReceivedVnd: Long,
        observedRefundedVnd: Long,
        requestId: String,
    ) -> QrObservationResult = { shiftId, received, refunded, reqId ->
        unscripted("recordQrObservation $shiftId $received $refunded $reqId")
    }
    var onCloseShift: suspend (
        shiftId: String,
        finalCashCountId: String,
        finalQrObservationId: String,
        discrepancies: List<ShiftDiscrepancyInput>,
        approverLoginCode: String?,
        managerPin: String?,
        requestId: String,
    ) -> ClosedShiftDetail = { shiftId, cashId, qrId, _, _, _, reqId ->
        unscripted("closeShift $shiftId $cashId $qrId $reqId")
    }
    var onShiftDetail: suspend (shiftId: String) -> ShiftDetail = { id ->
        unscripted("shiftDetail $id")
    }
    var onCompletedSale: suspend (completedSaleId: String) -> CompletedSale = { id ->
        unscripted("completedSale $id")
    }
    var onTablesOverview: suspend () -> List<TableOverviewRow> = { emptyList() }
    var onStoreProfile: suspend () -> StoreProfile = { StoreProfile(storeName = "") }
    var onFeatures: suspend () -> Map<String, Boolean> = { mapOf("kds" to true) }
    var onSessions: suspend () -> List<ServiceSession> = { emptyList() }
    var onSession: suspend (id: String) -> ServiceSession = { id -> unscripted("session $id") }
    var onStartTakeaway: suspend (requestId: String) -> ServiceSession = { reqId ->
        unscripted("startTakeaway $reqId")
    }
    var onStartDineIn: suspend (tableIds: List<String>, requestId: String) -> ServiceSession =
        { tableIds, reqId -> unscripted("startDineIn $tableIds $reqId") }
    var onSetSessionTables: suspend (sessionId: String, tableIds: List<String>, requestId: String) -> ServiceSession =
        { sessionId, tableIds, reqId -> unscripted("setSessionTables $sessionId $tableIds $reqId") }
    var onSetServiceMode: suspend (sessionId: String, serviceMode: String, requestId: String) -> ServiceSession =
        { sessionId, serviceMode, reqId -> unscripted("setServiceMode $sessionId $serviceMode $reqId") }
    var onAddItem: suspend (sessionId: String, item: NewDraftItem, requestId: String) -> ServiceSession =
        { sessionId, item, reqId -> unscripted("addItem $sessionId ${item.menuItemId} $reqId") }
    var onSetQuantity: suspend (sessionId: String, itemId: String, quantity: Int, requestId: String) -> ServiceSession =
        { sessionId, itemId, qty, reqId -> unscripted("setQuantity $sessionId $itemId $qty $reqId") }
    var onSetModifiers: suspend (sessionId: String, itemId: String, optionIds: List<String>, requestId: String) -> ServiceSession =
        { sessionId, itemId, _, reqId -> unscripted("setModifiers $sessionId $itemId $reqId") }
    var onSetNote: suspend (sessionId: String, itemId: String, note: String, requestId: String) -> ServiceSession =
        { sessionId, itemId, _, reqId -> unscripted("setNote $sessionId $itemId $reqId") }
    var onSetSize: suspend (sessionId: String, itemId: String, sizeId: String?, requestId: String) -> ServiceSession =
        { sessionId, itemId, sizeId, reqId -> unscripted("setSize $sessionId $itemId $sizeId $reqId") }
    var onRemoveItem: suspend (sessionId: String, itemId: String, requestId: String) -> ServiceSession =
        { sessionId, itemId, reqId -> unscripted("removeItem $sessionId $itemId $reqId") }
    var onCommit: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("commit $sessionId $reqId")
    }
    var onCommitWithConfirmZero: (
        suspend (sessionId: String, requestId: String, confirmZero: Boolean) -> ServiceSession
    )? = null
    var onSetOrderNote: suspend (sessionId: String, note: String, requestId: String) -> ServiceSession =
        { sessionId, note, reqId -> unscripted("setOrderNote $sessionId $note $reqId") }
    var onSetDraftItemDiscount: suspend (
        sessionId: String,
        itemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ) -> ServiceSession = { sessionId, itemId, kind, value, _, reqId ->
        unscripted("setDraftItemDiscount $sessionId $itemId $kind $value $reqId")
    }
    var onRemoveDraftItemDiscount: suspend (
        sessionId: String,
        itemId: String,
        requestId: String,
    ) -> ServiceSession = { sessionId, itemId, reqId ->
        unscripted("removeDraftItemDiscount $sessionId $itemId $reqId")
    }
    var onSetDraftBillDiscount: suspend (
        sessionId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ) -> ServiceSession = { sessionId, kind, value, _, reqId ->
        unscripted("setDraftBillDiscount $sessionId $kind $value $reqId")
    }
    var onRemoveDraftBillDiscount: suspend (
        sessionId: String,
        requestId: String,
    ) -> ServiceSession = { sessionId, reqId ->
        unscripted("removeDraftBillDiscount $sessionId $reqId")
    }
    var onSetCommittedItemDiscount: suspend (
        sessionId: String,
        committedItemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ) -> ServiceSession = { sessionId, committedItemId, kind, value, _, reqId, confirmZero ->
        unscripted("setCommittedItemDiscount $sessionId $committedItemId $kind $value $reqId $confirmZero")
    }
    var onRemoveCommittedItemDiscount: suspend (
        sessionId: String,
        committedItemId: String,
        requestId: String,
    ) -> ServiceSession = { sessionId, committedItemId, reqId ->
        unscripted("removeCommittedItemDiscount $sessionId $committedItemId $reqId")
    }
    var onSetCheckDiscount: suspend (
        checkId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ) -> ServiceSession = { checkId, kind, value, _, reqId, confirmZero ->
        unscripted("setCheckDiscount $checkId $kind $value $reqId $confirmZero")
    }
    var onRemoveCheckDiscount: suspend (
        checkId: String,
        requestId: String,
    ) -> ServiceSession = { checkId, reqId ->
        unscripted("removeCheckDiscount $checkId $reqId")
    }
    var onStartNewDraft: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("startNewDraft $sessionId $reqId")
    }
    var onClearDraft: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("clearDraft $sessionId $reqId")
    }
    var onWithdrawRound: suspend (sessionId: String, reason: String, note: String?, requestId: String) -> ServiceSession =
        { sessionId, reason, _, reqId -> unscripted("withdrawRound $sessionId $reason $reqId") }
    var onMergeSessions: suspend (absorbedSessionId: String, intoSessionId: String, requestId: String) -> ServiceSession =
        { absorbed, into, reqId -> unscripted("mergeSessions $absorbed $into $reqId") }
    var onPayCash: suspend (checkId: String, appliedVnd: Long, tenderedVnd: Long, requestId: String) -> ServiceSession =
        { checkId, applied, tendered, reqId -> unscripted("payCash $checkId $applied $tendered $reqId") }
    var onPayManualQr: suspend (checkId: String, appliedVnd: Long, requestId: String) -> ServiceSession =
        { checkId, applied, reqId -> unscripted("payManualQr $checkId $applied $reqId") }
    var onSubmit: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("submit $sessionId $reqId")
    }
    var onFulfillPreparationUnits: suspend (List<String>, String) -> FulfillUnitsResult = { ids, _ ->
        FulfillUnitsResult(
            outcomes = ids.map { FulfillUnitOutcome(preparationUnitId = it, status = "FULFILLED") },
        )
    }
    var onCancelPreparationUnit: suspend (unitId: String, reason: String, note: String?, requestId: String) -> Unit =
        { unitId, reason, _, reqId -> unscripted("cancelPreparationUnit $unitId $reason $reqId") }
    var onAbandon: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("abandon $sessionId $reqId")
    }
    var onAbandonWithReason: (suspend (sessionId: String, requestId: String, reason: String) -> ServiceSession)? = null
    var onClose: suspend (sessionId: String, requestId: String) -> CompletedSale = { sessionId, reqId ->
        unscripted("close $sessionId $reqId")
    }
    var onChanges: suspend (since: String?) -> ChangeSignal = { ChangeSignal() }

    override suspend fun health(): HealthStatus {
        calls += "health"
        return onHealth()
    }

    override suspend fun signIn(loginCode: String, pin: String): SignInResult {
        calls += "signIn $loginCode"
        return onSignIn(loginCode, pin)
    }

    override suspend fun declareCashier() {
        calls += "declareCashier"
        onDeclareCashier()
    }

    override suspend fun authSession(): AuthSession {
        calls += "authSession"
        return onAuthSession()
    }

    override suspend fun unlock(pin: String) {
        calls += "unlock"
        onUnlock(pin)
    }

    override suspend fun lock() {
        calls += "lock"
        onLock()
    }

    override suspend fun signOut() {
        calls += "signOut"
        onSignOut()
    }

    override suspend fun activity() {
        calls += "activity"
        onActivity()
    }

    override suspend fun sellableMenu(): List<MenuCategory> {
        calls += "sellableMenu"
        return onSellableMenu()
    }

    override suspend fun currentShift(): CurrentShift? {
        calls += "currentShift"
        return onCurrentShift()
    }

    override suspend fun openShift(openingFloatVnd: Long, requestId: String): SalesShiftOpened {
        calls += "openShift $openingFloatVnd $requestId"
        return onOpenShift(openingFloatVnd, requestId)
    }

    override suspend fun recordCashMovement(
        shiftId: String,
        method: String,
        amountVnd: Long,
        reason: String,
        note: String?,
        approverLoginCode: String,
        managerPin: String,
        requestId: String,
    ): CashMovementResult {
        calls += "recordCashMovement $shiftId $method $amountVnd $reason $requestId"
        return onRecordCashMovement(
            shiftId,
            method,
            amountVnd,
            reason,
            note,
            approverLoginCode,
            managerPin,
            requestId,
        )
    }

    override suspend fun startReconciliation(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): CurrentShift {
        calls += "startReconciliation $shiftId $countedCashVnd $requestId"
        return onStartReconciliation(shiftId, countedCashVnd, requestId)
    }

    override suspend fun recordCashCount(
        shiftId: String,
        countedCashVnd: Long,
        requestId: String,
    ): CashCountResult {
        calls += "recordCashCount $shiftId $countedCashVnd $requestId"
        return onRecordCashCount(shiftId, countedCashVnd, requestId)
    }

    override suspend fun recordQrObservation(
        shiftId: String,
        observedReceivedVnd: Long,
        observedRefundedVnd: Long,
        requestId: String,
    ): QrObservationResult {
        calls += "recordQrObservation $shiftId $observedReceivedVnd $observedRefundedVnd $requestId"
        return onRecordQrObservation(shiftId, observedReceivedVnd, observedRefundedVnd, requestId)
    }

    override suspend fun closeShift(
        shiftId: String,
        finalCashCountId: String,
        finalQrObservationId: String,
        discrepancies: List<ShiftDiscrepancyInput>,
        approverLoginCode: String?,
        managerPin: String?,
        requestId: String,
    ): ClosedShiftDetail {
        calls += "closeShift $shiftId $finalCashCountId $finalQrObservationId $requestId"
        return onCloseShift(
            shiftId,
            finalCashCountId,
            finalQrObservationId,
            discrepancies,
            approverLoginCode,
            managerPin,
            requestId,
        )
    }

    override suspend fun shiftDetail(shiftId: String): ShiftDetail {
        calls += "shiftDetail $shiftId"
        return onShiftDetail(shiftId)
    }

    override suspend fun completedSale(completedSaleId: String): CompletedSale {
        calls += "completedSale $completedSaleId"
        return onCompletedSale(completedSaleId)
    }

    override suspend fun tablesOverview(): List<TableOverviewRow> {
        calls += "tablesOverview"
        return onTablesOverview()
    }

    override suspend fun storeProfile(): StoreProfile {
        calls += "storeProfile"
        return onStoreProfile()
    }

    override suspend fun features(): Map<String, Boolean> {
        calls += "features"
        return onFeatures()
    }

    override suspend fun sessions(): List<ServiceSession> {
        calls += "sessions"
        return onSessions()
    }

    override suspend fun session(id: String): ServiceSession {
        calls += "session $id"
        return onSession(id)
    }

    override suspend fun startTakeaway(requestId: String): ServiceSession {
        calls += "startTakeaway $requestId"
        return onStartTakeaway(requestId)
    }

    override suspend fun startDineIn(tableIds: List<String>, requestId: String): ServiceSession {
        calls += "startDineIn $tableIds $requestId"
        return onStartDineIn(tableIds, requestId)
    }

    override suspend fun setSessionTables(
        sessionId: String,
        tableIds: List<String>,
        requestId: String,
    ): ServiceSession {
        calls += "setSessionTables $sessionId $tableIds $requestId"
        return onSetSessionTables(sessionId, tableIds, requestId)
    }

    override suspend fun setServiceMode(
        sessionId: String,
        serviceMode: String,
        requestId: String,
    ): ServiceSession {
        calls += "setServiceMode $sessionId $serviceMode $requestId"
        return onSetServiceMode(sessionId, serviceMode, requestId)
    }

    override suspend fun addItem(sessionId: String, item: NewDraftItem, requestId: String): ServiceSession {
        calls += "addItem $sessionId ${item.menuItemId} $requestId"
        return onAddItem(sessionId, item, requestId)
    }

    override suspend fun setQuantity(
        sessionId: String,
        itemId: String,
        quantity: Int,
        requestId: String,
    ): ServiceSession {
        calls += "setQuantity $sessionId $itemId $quantity $requestId"
        return onSetQuantity(sessionId, itemId, quantity, requestId)
    }

    override suspend fun setModifiers(
        sessionId: String,
        itemId: String,
        optionIds: List<String>,
        requestId: String,
    ): ServiceSession {
        calls += "setModifiers $sessionId $itemId $requestId"
        return onSetModifiers(sessionId, itemId, optionIds, requestId)
    }

    override suspend fun setNote(
        sessionId: String,
        itemId: String,
        note: String,
        requestId: String,
    ): ServiceSession {
        calls += "setNote $sessionId $itemId $requestId"
        return onSetNote(sessionId, itemId, note, requestId)
    }

    override suspend fun setSize(
        sessionId: String,
        itemId: String,
        sizeId: String?,
        requestId: String,
    ): ServiceSession {
        calls += "setSize $sessionId $itemId $sizeId $requestId"
        return onSetSize(sessionId, itemId, sizeId, requestId)
    }

    override suspend fun removeItem(sessionId: String, itemId: String, requestId: String): ServiceSession {
        calls += "removeItem $sessionId $itemId $requestId"
        return onRemoveItem(sessionId, itemId, requestId)
    }

    override suspend fun commit(
        sessionId: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession {
        calls += if (confirmZero) "commit $sessionId $requestId confirmZero" else "commit $sessionId $requestId"
        return onCommitWithConfirmZero?.invoke(sessionId, requestId, confirmZero)
            ?: onCommit(sessionId, requestId)
    }

    override suspend fun setOrderNote(
        sessionId: String,
        note: String,
        requestId: String,
    ): ServiceSession {
        calls += "setOrderNote $sessionId $note $requestId"
        return onSetOrderNote(sessionId, note, requestId)
    }

    override suspend fun setDraftItemDiscount(
        sessionId: String,
        itemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession {
        calls += "setDraftItemDiscount $sessionId $itemId $kind $value $requestId"
        return onSetDraftItemDiscount(sessionId, itemId, kind, value, reason, requestId)
    }

    override suspend fun removeDraftItemDiscount(
        sessionId: String,
        itemId: String,
        requestId: String,
    ): ServiceSession {
        calls += "removeDraftItemDiscount $sessionId $itemId $requestId"
        return onRemoveDraftItemDiscount(sessionId, itemId, requestId)
    }

    override suspend fun setDraftBillDiscount(
        sessionId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession {
        calls += "setDraftBillDiscount $sessionId $kind $value $requestId"
        return onSetDraftBillDiscount(sessionId, kind, value, reason, requestId)
    }

    override suspend fun removeDraftBillDiscount(
        sessionId: String,
        requestId: String,
    ): ServiceSession {
        calls += "removeDraftBillDiscount $sessionId $requestId"
        return onRemoveDraftBillDiscount(sessionId, requestId)
    }

    override suspend fun setCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession {
        calls += if (confirmZero) {
            "setCommittedItemDiscount $sessionId $committedItemId $kind $value $requestId confirmZero"
        } else {
            "setCommittedItemDiscount $sessionId $committedItemId $kind $value $requestId"
        }
        return onSetCommittedItemDiscount(
            sessionId,
            committedItemId,
            kind,
            value,
            reason,
            requestId,
            confirmZero,
        )
    }

    override suspend fun removeCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        requestId: String,
    ): ServiceSession {
        calls += "removeCommittedItemDiscount $sessionId $committedItemId $requestId"
        return onRemoveCommittedItemDiscount(sessionId, committedItemId, requestId)
    }

    override suspend fun setCheckDiscount(
        checkId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean,
    ): ServiceSession {
        calls += if (confirmZero) {
            "setCheckDiscount $checkId $kind $value $requestId confirmZero"
        } else {
            "setCheckDiscount $checkId $kind $value $requestId"
        }
        return onSetCheckDiscount(checkId, kind, value, reason, requestId, confirmZero)
    }

    override suspend fun removeCheckDiscount(
        checkId: String,
        requestId: String,
    ): ServiceSession {
        calls += "removeCheckDiscount $checkId $requestId"
        return onRemoveCheckDiscount(checkId, requestId)
    }

    override suspend fun startNewDraft(sessionId: String, requestId: String): ServiceSession {
        calls += "startNewDraft $sessionId $requestId"
        return onStartNewDraft(sessionId, requestId)
    }

    override suspend fun clearDraft(sessionId: String, requestId: String): ServiceSession {
        calls += "clearDraft $sessionId $requestId"
        return onClearDraft(sessionId, requestId)
    }

    override suspend fun withdrawRound(
        sessionId: String,
        reason: String,
        note: String?,
        requestId: String,
    ): ServiceSession {
        calls += "withdrawRound $sessionId $reason $requestId"
        return onWithdrawRound(sessionId, reason, note, requestId)
    }

    override suspend fun mergeSessions(
        absorbedSessionId: String,
        intoSessionId: String,
        requestId: String,
    ): ServiceSession {
        calls += "mergeSessions $absorbedSessionId $intoSessionId $requestId"
        return onMergeSessions(absorbedSessionId, intoSessionId, requestId)
    }

    override suspend fun payCash(
        checkId: String,
        appliedVnd: Long,
        tenderedVnd: Long,
        requestId: String,
    ): ServiceSession {
        calls += "payCash $checkId $appliedVnd $tenderedVnd $requestId"
        return onPayCash(checkId, appliedVnd, tenderedVnd, requestId)
    }

    override suspend fun payManualQr(
        checkId: String,
        appliedVnd: Long,
        requestId: String,
    ): ServiceSession {
        calls += "payManualQr $checkId $appliedVnd $requestId"
        return onPayManualQr(checkId, appliedVnd, requestId)
    }

    override suspend fun submit(sessionId: String, requestId: String): ServiceSession {
        calls += "submit $sessionId $requestId"
        return onSubmit(sessionId, requestId)
    }

    override suspend fun fulfillPreparationUnits(
        unitIds: List<String>,
        requestId: String,
    ): FulfillUnitsResult {
        calls += "fulfillPreparationUnits ${unitIds.joinToString(",")} $requestId"
        return onFulfillPreparationUnits(unitIds, requestId)
    }

    override suspend fun cancelPreparationUnit(
        unitId: String,
        reason: String,
        note: String?,
        requestId: String,
    ) {
        calls += "cancelPreparationUnit $unitId $reason $requestId"
        onCancelPreparationUnit(unitId, reason, note, requestId)
    }

    override suspend fun abandon(sessionId: String, requestId: String, reason: String): ServiceSession {
        calls += "abandon $sessionId $requestId $reason"
        return onAbandonWithReason?.invoke(sessionId, requestId, reason) ?: onAbandon(sessionId, requestId)
    }

    override suspend fun close(sessionId: String, requestId: String): CompletedSale {
        calls += "close $sessionId $requestId"
        return onClose(sessionId, requestId)
    }

    override suspend fun changes(since: String?): ChangeSignal {
        calls += "changes ${since.orEmpty()}"
        return onChanges(since)
    }

    private fun unscripted(call: String): Nothing {
        throw AssertionError("Unscripted FakePosApi call: $call")
    }
}
