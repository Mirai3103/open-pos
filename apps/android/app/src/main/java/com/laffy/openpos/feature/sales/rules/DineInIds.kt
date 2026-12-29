package com.laffy.openpos.feature.sales.rules

data class PayRequestState(
    val id: String? = null,
    val method: PaymentMethod? = null,
)

data class PayRequestIdResult(
    val id: String,
    val method: PaymentMethod,
)

/** Reuses the pay request id for retries of the same method; mints fresh when switching methods. */
fun nextPayRequestId(
    state: PayRequestState,
    method: PaymentMethod,
    mint: () -> String,
): PayRequestIdResult {
    if (state.method == method && !state.id.isNullOrEmpty()) {
        return PayRequestIdResult(id = state.id, method = method)
    }
    return PayRequestIdResult(id = mint(), method = method)
}

data class DineInPayState(
    val id: String? = null,
    val method: PaymentMethod? = null,
    val checkId: String? = null,
)

enum class SendFailureKind { DRAFT, DONE, RETRY }

/** Request ids held across retries for a seated party's commit, submit, and pay intents. */
data class DineInIds(
    val commit: String? = null,
    val commitConfirmZero: Boolean = false,
    val submit: String? = null,
    val pay: DineInPayState = DineInPayState(),
)

data class DineInIdResult(
    val ids: DineInIds,
    val id: String,
)

val EMPTY_DINE_IN_IDS = DineInIds()

fun commitId(
    ids: DineInIds,
    mint: () -> String,
    confirmZero: Boolean = false,
): DineInIdResult {
    val existing = ids.commit?.takeIf { it.isNotEmpty() }
    if (existing != null && ids.commitConfirmZero == confirmZero) {
        return DineInIdResult(ids = ids, id = existing)
    }
    val id = mint()
    return DineInIdResult(
        ids = ids.copy(commit = id, commitConfirmZero = confirmZero),
        id = id,
    )
}

fun commitDone(ids: DineInIds): DineInIds =
    ids.copy(commit = null, commitConfirmZero = false, submit = null)

fun submitId(ids: DineInIds, mint: () -> String): DineInIdResult {
    val id = ids.submit?.takeIf { it.isNotEmpty() } ?: mint()
    return DineInIdResult(ids = ids.copy(submit = id), id = id)
}

fun submitDone(ids: DineInIds): DineInIds =
    ids.copy(commit = null, commitConfirmZero = false, submit = null)

/** Clears commit on draft failures so editing starts a fresh intent; keeps ids for retries. */
fun sendFailed(ids: DineInIds, kind: SendFailureKind): DineInIds =
    if (kind == SendFailureKind.DRAFT) ids.copy(commit = null, commitConfirmZero = false) else ids

/** Pins pay request state to `checkId`, minting fresh and clearing method when the check changes. */
fun payForCheck(ids: DineInIds, checkId: String?, mint: () -> String): DineInIds {
    if (ids.pay.checkId != checkId) {
        return ids.copy(pay = DineInPayState(id = mint(), method = null, checkId = checkId))
    }
    val keptId = ids.pay.id?.takeIf { it.isNotEmpty() } ?: mint()
    return ids.copy(pay = ids.pay.copy(id = keptId))
}

fun payId(ids: DineInIds, method: PaymentMethod, mint: () -> String): DineInIdResult {
    val next = nextPayRequestId(
        state = PayRequestState(id = ids.pay.id, method = ids.pay.method),
        method = method,
        mint = mint,
    )
    return DineInIdResult(
        ids = ids.copy(pay = ids.pay.copy(id = next.id, method = next.method)),
        id = next.id,
    )
}

fun finishPayment(ids: DineInIds): DineInIds = ids.copy(pay = DineInPayState())

fun sessionChanged(): DineInIds = EMPTY_DINE_IN_IDS
