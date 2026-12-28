package com.laffy.openpos.testing

import com.laffy.openpos.core.network.AuthSession
import com.laffy.openpos.core.network.ChangeSignal
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.NewDraftItem
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SignInResult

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
    var onSessions: suspend () -> List<ServiceSession> = { emptyList() }
    var onSession: suspend (id: String) -> ServiceSession = { id -> unscripted("session $id") }
    var onStartTakeaway: suspend (requestId: String) -> ServiceSession = { reqId ->
        unscripted("startTakeaway $reqId")
    }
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
    var onPayCash: suspend (checkId: String, appliedVnd: Long, tenderedVnd: Long, requestId: String) -> ServiceSession =
        { checkId, applied, tendered, reqId -> unscripted("payCash $checkId $applied $tendered $reqId") }
    var onSubmit: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("submit $sessionId $reqId")
    }
    var onAbandon: suspend (sessionId: String, requestId: String) -> ServiceSession = { sessionId, reqId ->
        unscripted("abandon $sessionId $reqId")
    }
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

    override suspend fun commit(sessionId: String, requestId: String): ServiceSession {
        calls += "commit $sessionId $requestId"
        return onCommit(sessionId, requestId)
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

    override suspend fun submit(sessionId: String, requestId: String): ServiceSession {
        calls += "submit $sessionId $requestId"
        return onSubmit(sessionId, requestId)
    }

    override suspend fun abandon(sessionId: String, requestId: String): ServiceSession {
        calls += "abandon $sessionId $requestId"
        return onAbandon(sessionId, requestId)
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
