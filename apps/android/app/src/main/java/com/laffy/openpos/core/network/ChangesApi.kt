package com.laffy.openpos.core.network

/** Live change-signal long-poll endpoint. */
interface ChangesApi {
    suspend fun changes(since: String?): ChangeSignal
}
