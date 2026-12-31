package com.laffy.openpos.app

import com.laffy.openpos.core.features.StoreFeaturesStore
import com.laffy.openpos.feature.checkout.CheckoutController
import com.laffy.openpos.feature.pending.PendingOrdersController
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.session.ServiceSessionCommands
import com.laffy.openpos.feature.shift.ShiftDetailStore
import com.laffy.openpos.feature.shift.ShiftStore

/**
 * Ordered sign-out teardown registry. Every store registers its reset once in
 * [appStoreResets] so a newly added store cannot be forgotten on `SignedOut`.
 */
class AppResets {
    private val actions = mutableListOf<() -> Unit>()

    fun register(reset: () -> Unit) {
        actions += reset
    }

    fun resetAll() {
        actions.forEach { it() }
    }
}

/** Registers every in-memory store reset in the order the app has always used. */
fun appStoreResets(
    saleStore: SaleStore,
    shiftStore: ShiftStore,
    shiftDetailStore: ShiftDetailStore,
    checkoutController: CheckoutController,
    sessionCommands: ServiceSessionCommands,
    storeFeaturesStore: StoreFeaturesStore,
    pendingOrdersController: PendingOrdersController,
): AppResets = AppResets().apply {
    register(saleStore::clearInMemoryState)
    register(shiftStore::reset)
    register(shiftDetailStore::clear)
    register(checkoutController::reset)
    register(sessionCommands::reset)
    register(storeFeaturesStore::reset)
    register(pendingOrdersController::reset)
}
