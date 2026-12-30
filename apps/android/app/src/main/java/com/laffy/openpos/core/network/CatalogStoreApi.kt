package com.laffy.openpos.core.network

/** Catalog, floor overview, store profile, and store feature switches. */
interface CatalogStoreApi {
    suspend fun sellableMenu(): List<MenuCategory>
    suspend fun tablesOverview(): List<TableOverviewRow>
    suspend fun storeProfile(): StoreProfile
    suspend fun features(): Map<String, Boolean>
}
