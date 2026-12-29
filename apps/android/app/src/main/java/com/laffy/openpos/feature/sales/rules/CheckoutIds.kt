package com.laffy.openpos.feature.sales.rules

data class PayPayload(
    val method: PaymentMethod = PaymentMethod.CASH,
    val checkId: String,
    val appliedVnd: Long,
    val tenderedVnd: Long = 0L,
)

class CheckoutIds(private val mint: () -> String) {
    private var commit: String? = null
    private var commitConfirmZero: Boolean = false
    private var submit: String? = null
    private var pay: String? = null
    private var payPayload: PayPayload? = null

    fun commitId(confirmZero: Boolean = false): String {
        val existing = commit
        if (existing != null && commitConfirmZero == confirmZero) return existing
        return mint().also {
            commit = it
            commitConfirmZero = confirmZero
        }
    }

    fun payId(payload: PayPayload): String {
        val existing = pay
        if (existing != null && payPayload == payload) return existing
        return mint().also {
            pay = it
            payPayload = payload
        }
    }

    fun submitId(): String {
        return submit ?: mint().also { submit = it }
    }

    fun resetCommitId() {
        commit = null
        commitConfirmZero = false
    }

    fun submitDone() {
        submit = null
    }

    fun paymentDone() {
        commit = null
        commitConfirmZero = false
        pay = null
        payPayload = null
    }

    fun reset() {
        commit = null
        commitConfirmZero = false
        submit = null
        pay = null
        payPayload = null
    }
}
