package com.laffy.openpos.core.network

import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer

internal class CatalogStoreApiClient(
    private val transport: PosHttpTransport,
) : CatalogStoreApi {
    override suspend fun sellableMenu(): List<MenuCategory> = transport.get(
        url = transport.apiUrl("catalog", "menu", "sellable"),
        dataSerializer = SellableMenuResponse.serializer(),
    ).categories

    override suspend fun tablesOverview(): List<TableOverviewRow> = transport.get(
        url = transport.apiUrl("tables", "overview"),
        dataSerializer = ListSerializer(TableOverviewRow.serializer()),
    )

    override suspend fun storeProfile(): StoreProfile = transport.get(
        url = transport.apiUrl("store", "profile"),
        dataSerializer = StoreProfile.serializer(),
    )

    override suspend fun features(): Map<String, Boolean> = transport.get(
        url = transport.apiUrl("features"),
        dataSerializer = MapSerializer(String.serializer(), Boolean.serializer()),
        authFailurePolicy = AuthFailurePolicy.ignoreForbiddenCodes(ServerErrorCodes.FEATURE_DISABLED),
    )
}
