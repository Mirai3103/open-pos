package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.discount.ManualDiscountOutcome
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.ServiceMode
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/**
 * One deep Service Session module: every Service Session mutation, the one busy
 * state (through [SaleStore.state]'s `busy`), and the one
 * `DISCOUNT_ZERO_UNCONFIRMED` confirmation gate live behind this interface.
 */
class ServiceSessionCommands internal constructor(
    private val store: SaleStore,
) {
    private val runtime = SessionRuntime(store)
    private val ui = SessionUiController()
    private val draft = DraftSessionCommands(runtime, ui)
    private val dineIn = DineInSessionCommands(runtime, ui, draft)
    private val discount = ManualDiscountCommands(runtime, ui)
    private val closer = SessionCloser(runtime)
    internal val checkout = CheckoutSessionCommands()

    val uiState: StateFlow<SessionUiState> = ui.state

    private var lastSessionId: String? = store.state.value.session?.id

    init {
        val scope = store.commands.scope
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            store.state
                .map { it.session?.id }
                .distinctUntilChanged()
                .collect { currentSessionId ->
                    if (currentSessionId != lastSessionId) {
                        lastSessionId = currentSessionId
                        ui.clearOnSessionSwitch()
                    }
                }
        }
    }

    // Lifecycle / active-session pointer

    fun open(sessionId: String) {
        store.openSession(sessionId)
        store.commands.clear(SessionSlots.start)
    }

    fun hold() {
        store.holdSession()
    }

    fun applySession(session: ServiceSession) {
        store.applySession(session)
    }

    fun clearSendError() {
        draft.clearSendError()
    }

    /** Sign-out reset: clears pending prompt/send error and every session command slot. */
    fun reset() {
        draft.clearSlots()
        dineIn.clearSlots()
        discount.clearSlots()
        closer.clearSlots()
        checkout.clearAll(store.commands)
        ui.reset()
        lastSessionId = store.state.value.session?.id
    }

    // Draft editing and session basics

    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean =
        draft.addItem(item, config)

    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean =
        draft.editLine(line, edit, config)

    suspend fun setQuantity(line: DraftItem, quantity: Int): Boolean =
        draft.setQuantity(line, quantity)

    suspend fun removeLine(line: DraftItem): Boolean =
        draft.removeLine(line)

    suspend fun setOrderNote(note: String): Result<ServiceSession> =
        draft.setOrderNote(note)

    suspend fun switchMode(mode: ServiceMode): Boolean =
        draft.switchMode(mode)

    suspend fun abandon(
        reason: String = com.laffy.openpos.core.network.WireValues.ABANDON_REASON_CUSTOMER_REQUEST,
    ): Boolean = draft.abandon(reason)

    // Dine-in

    suspend fun sendToBar(): Boolean = dineIn.sendToBar()

    suspend fun openTable(tableIds: List<String>): Result<ServiceSession> =
        dineIn.openTable(tableIds)

    suspend fun setTables(sessionId: String, tableIds: List<String>): Result<ServiceSession> =
        dineIn.setTables(sessionId, tableIds)

    suspend fun clearDraft(): Boolean = dineIn.clearDraft()

    suspend fun abandonTable(): Boolean = dineIn.abandonTable()

    suspend fun mergeInto(intoSessionId: String): Result<ServiceSession> =
        dineIn.mergeInto(intoSessionId)

    suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession> =
        dineIn.withdrawRound(reason, note)

    suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit> =
        dineIn.cancelUnit(unitId, reason, note)

    // Manual discounts

    suspend fun applyDiscount(
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ): ManualDiscountOutcome = discount.applyDiscount(target, kind, value, reason)

    suspend fun removeDiscount(target: ManualDiscountTarget): Result<ServiceSession> =
        discount.removeDiscount(target)

    // Close (shared serialized path)

    suspend fun close(): CompletedSale? = closer.close()

    suspend fun closeSession(sessionId: String): Result<CompletedSale>? =
        closer.closeSession(sessionId)

    // Unified zero-bill confirmation gate

    suspend fun confirmZero(): Boolean {
        val pending = ui.pendingZero() ?: return false
        if (pending.sessionId != store.state.value.session?.id) {
            ui.clearZero(pending.kind)
            return false
        }
        return ui.confirmZero()
    }

    fun dismissZero() {
        val pending = ui.pendingZero() ?: return
        if (pending.sessionId != store.state.value.session?.id) {
            ui.clearZero(pending.kind)
            return
        }
        ui.dismissZero()
    }

    // Internal checkout support (Payment dialog only)

    internal suspend fun <T> checkoutFlow(block: suspend SessionCommandScope.() -> T): SessionCommandRun<T>? =
        runtime.appCommand { block() }

    internal fun promptCheckoutZero(
        sessionId: String,
        amountVnd: Long,
        confirm: suspend () -> Boolean,
        dismiss: () -> Unit,
    ) {
        ui.showZero(
            PendingZero(
                kind = ZeroConfirmKind.CHECKOUT,
                sessionId = sessionId,
                amountVnd = amountVnd,
                confirm = confirm,
                dismiss = dismiss,
            ),
        )
    }

    internal fun clearCheckoutZero(): Boolean = ui.clearZero(ZeroConfirmKind.CHECKOUT)

    internal fun checkoutZeroPending(): Boolean =
        ui.pendingZero()?.kind == ZeroConfirmKind.CHECKOUT

    internal fun clearCheckoutSlots() {
        checkout.clearAll(store.commands)
    }

    internal fun currentSessionId(): String? = store.currentSessionId()

    internal fun isBusy(): Boolean = store.state.value.busy
}
