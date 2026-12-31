package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.core.command.CommandSlot
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.ServiceMode

internal data class StartSessionIntent(val mode: ServiceMode)

internal data class OrderNoteIntent(val sessionId: String, val note: String)

internal data class AbandonIntent(val sessionId: String, val reason: String)

internal data class DiscountApplyIntent(
    val target: ManualDiscountTarget,
    val kind: String,
    val value: Long,
    val reason: String,
    val confirmZero: Boolean,
)

internal data class SendCommitIntent(val sessionId: String, val confirmZero: Boolean)

internal data class SendSubmitIntent(val sessionId: String)

internal data class MergeIntent(val absorbedSessionId: String, val intoSessionId: String)

internal data class WithdrawIntent(val sessionId: String, val reason: String, val note: String?)

internal data class CancelUnitIntent(
    val sessionId: String,
    val unitId: String,
    val reason: String,
    val note: String?,
)

internal data class OpenTableIntent(val tableIds: List<String>)

internal data class SetTablesIntent(val sessionId: String, val tableIds: List<String>)

internal data class CommitIntent(val sessionId: String, val confirmZero: Boolean)

internal data class SubmitIntent(val sessionId: String)

internal data class PayPayload(
    val method: PaymentMethod,
    val checkId: String,
    val appliedVnd: Long,
    val tenderedVnd: Long = 0L,
)

/** Every Service Session command position; retries reuse an id only for identical intents. */
internal object SessionSlots {
    val start = CommandSlot<StartSessionIntent>("sale.start")
    val orderNote = CommandSlot<OrderNoteIntent>("sale.order_note")
    val abandon = CommandSlot<AbandonIntent>("sale.abandon")
    val close = CommandSlot<String>("session.close", sessionScoped = false)
    val discountApply = CommandSlot<DiscountApplyIntent>("discount.apply")
    val discountRemove = CommandSlot<ManualDiscountTarget>("discount.remove")
    val sendCommit = CommandSlot<SendCommitIntent>("dinein.send_commit")
    val sendSubmit = CommandSlot<SendSubmitIntent>("dinein.send_submit")
    val clearDraft = CommandSlot<String>("dinein.clear_draft")
    val merge = CommandSlot<MergeIntent>("dinein.merge")
    val withdraw = CommandSlot<WithdrawIntent>("dinein.withdraw")
    val cancelUnit = CommandSlot<CancelUnitIntent>("dinein.cancel_unit")
    val openTable = CommandSlot<OpenTableIntent>("dinein.open_table")
    val setTables = CommandSlot<SetTablesIntent>("dinein.set_tables")
    val commit = CommandSlot<CommitIntent>("checkout.commit")
    val submit = CommandSlot<SubmitIntent>("checkout.submit")
    val pay = CommandSlot<PayPayload>("checkout.pay", sessionScoped = false)
}
