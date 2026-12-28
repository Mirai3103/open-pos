package com.laffy.openpos.core.network

/** Core POS server API surface used by the Android takeaway client. */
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
    suspend fun sessions(): List<ServiceSession>
    suspend fun session(id: String): ServiceSession
    suspend fun startTakeaway(requestId: String): ServiceSession
    suspend fun addItem(sessionId: String, item: NewDraftItem, requestId: String): ServiceSession
    suspend fun setQuantity(sessionId: String, itemId: String, quantity: Int, requestId: String): ServiceSession
    suspend fun setModifiers(sessionId: String, itemId: String, optionIds: List<String>, requestId: String): ServiceSession
    suspend fun setNote(sessionId: String, itemId: String, note: String, requestId: String): ServiceSession
    suspend fun setSize(sessionId: String, itemId: String, sizeId: String?, requestId: String): ServiceSession
    suspend fun removeItem(sessionId: String, itemId: String, requestId: String): ServiceSession
    suspend fun commit(sessionId: String, requestId: String): ServiceSession
    suspend fun payCash(checkId: String, appliedVnd: Long, tenderedVnd: Long, requestId: String): ServiceSession
    suspend fun submit(sessionId: String, requestId: String): ServiceSession
    suspend fun abandon(sessionId: String, requestId: String): ServiceSession
    suspend fun close(sessionId: String, requestId: String): CompletedSale
    suspend fun changes(since: String?): ChangeSignal
}
