package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.feature.sales.SaleState

enum class CompactOrderTitleKind { NEW_ORDER, TAKEAWAY, SERVICE_NUMBER, DINE_IN_NO_TABLE, TABLE }

data class CompactOrderSummary(
    val titleKind: CompactOrderTitleKind,
    val serviceNumber: String?,
    val tableLabel: String?,
    val itemCount: Int,
    val mainTotalVnd: Long,
    val unbilledDraftVnd: Long,
)

private const val DRAFT_EDITABLE = "EDITABLE"
private const val CHECK_OPEN = "OPEN"

fun compactOrderSummary(state: SaleState): CompactOrderSummary {
    val session = state.session
    val liveChecks = listLiveChecks(session)
    val draft = session?.draft?.takeIf { it.state == DRAFT_EDITABLE }
    val draftItems = draft?.items.orEmpty()

    val draftValue = if (draft != null && draftItems.isNotEmpty()) {
        draft.estimate?.addedChargeVnd ?: draftSubtotal(draftItems)
    } else {
        0L
    }

    val baseCharge = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }
    val totalCharge = liveChecks.sumOf { it.chargeVnd }
    val totalApplied = liveChecks.sumOf { it.totalAppliedVnd }
    val owed = liveChecks.filter { it.state == CHECK_OPEN }.sumOf { it.balanceVnd }
    val billedValue = baseCharge > 0L || totalApplied > 0L
    val nothingBilledYet = draftItems.isNotEmpty() && baseCharge == 0L && totalApplied == 0L

    val mainTotalVnd = when {
        nothingBilledYet -> draftValue
        liveChecks.isNotEmpty() -> when {
            isPostPaymentPhase(state.phase) -> totalCharge
            totalApplied > 0L -> totalCharge
            else -> owed
        }
        else -> 0L
    }

    val unbilledDraftVnd = if (billedValue && draftItems.isNotEmpty()) draftValue else 0L

    val billedItemCount = liveChecks.sumOf { check ->
        check.allocations
            .filter { !it.withdrawn }
            .sumOf { maxOf(1, it.allocatedQuantity ?: 1) }
    }
    val draftItemCount = if (draft != null) draftItems.sumOf { maxOf(1, it.quantity) } else 0

    val titleKind: CompactOrderTitleKind
    val serviceNumber: String?
    val tableLabel: String?
    when {
        session == null -> {
            titleKind = if (state.preferredMode == ServiceMode.DINE_IN) {
                CompactOrderTitleKind.DINE_IN_NO_TABLE
            } else {
                CompactOrderTitleKind.NEW_ORDER
            }
            serviceNumber = null
            tableLabel = null
        }
        !session.serviceNumber.isNullOrBlank() -> {
            titleKind = CompactOrderTitleKind.SERVICE_NUMBER
            serviceNumber = session.serviceNumber
            tableLabel = null
        }
        isDineIn(session) -> {
            if (session.tables.any { it.name.isNotBlank() }) {
                titleKind = CompactOrderTitleKind.TABLE
                tableLabel = sessionTableLabel(session)
            } else {
                titleKind = CompactOrderTitleKind.DINE_IN_NO_TABLE
                tableLabel = null
            }
            serviceNumber = null
        }
        else -> {
            titleKind = CompactOrderTitleKind.TAKEAWAY
            serviceNumber = null
            tableLabel = null
        }
    }

    return CompactOrderSummary(
        titleKind = titleKind,
        serviceNumber = serviceNumber,
        tableLabel = tableLabel,
        itemCount = billedItemCount + draftItemCount,
        mainTotalVnd = mainTotalVnd,
        unbilledDraftVnd = unbilledDraftVnd,
    )
}
