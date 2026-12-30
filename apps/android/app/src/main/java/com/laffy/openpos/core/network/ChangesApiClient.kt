package com.laffy.openpos.core.network

internal class ChangesApiClient(
    private val transport: PosHttpTransport,
) : ChangesApi {
    override suspend fun changes(since: String?): ChangeSignal {
        val url = transport.apiUrl("changes").newBuilder().apply {
            if (!since.isNullOrBlank()) {
                addQueryParameter("since", since)
            }
        }.build()
        return transport.getLongPoll(url, ChangeSignal.serializer())
    }
}
