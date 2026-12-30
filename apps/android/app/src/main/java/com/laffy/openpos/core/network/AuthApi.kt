package com.laffy.openpos.core.network

/** Authentication, Staff Access Session, and connectivity endpoints. */
interface AuthApi {
    suspend fun health(): HealthStatus
    suspend fun signIn(loginCode: String, pin: String): SignInResult
    suspend fun declareCashier()
    suspend fun authSession(): AuthSession
    suspend fun unlock(pin: String)
    suspend fun lock()
    suspend fun signOut()
    suspend fun activity()
}
