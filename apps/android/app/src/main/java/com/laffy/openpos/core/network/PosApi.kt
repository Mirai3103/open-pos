package com.laffy.openpos.core.network

/**
 * Composite Core POS API surface used by stores and controllers that span several
 * domains. Narrow consumers depend only on the matching domain port: [AuthApi],
 * [ShiftApi], [SalesApi], [CatalogStoreApi], or [ChangesApi].
 */
interface PosApi : AuthApi, ShiftApi, SalesApi, CatalogStoreApi, ChangesApi
