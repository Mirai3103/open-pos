package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Payment
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import java.time.Instant
import java.time.OffsetDateTime
import java.time.format.DateTimeParseException

enum class PosPhase {
    NO_SESSION,
    DRAFTING,
    AWAITING_PAYMENT,
    AWAITING_SUBMIT,
    IN_PREPARATION,
    READY_TO_CLOSE,
}

data class Progress(
    val done: Int,
    val total: Int,
)

private const val SESSION_ACTIVE = "ACTIVE"
private const val DRAFT_EDITABLE = "EDITABLE"
private const val CHECK_OPEN = "OPEN"
private const val CHECK_MERGED = "MERGED"
private const val REFUND_COMPLETED = "COMPLETED"

private val TERMINAL_UNIT_STATES = setOf("FULFILLED", "CANCELLED", "WASTED")
private val POST_PAYMENT_PHASES = setOf(
    PosPhase.AWAITING_SUBMIT,
    PosPhase.IN_PREPARATION,
    PosPhase.READY_TO_CLOSE,
)

internal fun parseInstant(iso: String?): Instant? {
    if (iso.isNullOrBlank()) return null
    return try {
        OffsetDateTime.parse(iso).toInstant()
    } catch (_: DateTimeParseException) {
        null
    }
}

fun listLiveChecks(session: ServiceSession?): List<Check> {
    return session?.checks.orEmpty().filter { check ->
        check.state != CHECK_MERGED && check.mergedInto.isNullOrEmpty()
    }
}

fun selectOpenCheck(session: ServiceSession?): Check? {
    val open = listLiveChecks(session).filter { it.state == CHECK_OPEN }
    if (open.isEmpty()) return null

    return open.reduce { oldest, candidate ->
        val oldestAt = parseInstant(oldest.createdAt)
        val candidateAt = parseInstant(candidate.createdAt)
        if (candidateAt != null && (oldestAt == null || candidateAt.isBefore(oldestAt))) {
            candidate
        } else {
            oldest
        }
    }
}

fun findCheckById(session: ServiceSession?, checkId: String): Check? {
    return listLiveChecks(session).firstOrNull { it.id == checkId }
}

fun isTerminalUnit(unit: PreparationUnit): Boolean {
    return unit.state in TERMINAL_UNIT_STATES
}

fun preparationProgress(session: ServiceSession?): Progress {
    val units = session?.preparationUnits.orEmpty()
    return Progress(
        done = units.count(::isTerminalUnit),
        total = units.size,
    )
}

fun hasUnsubmittedWork(session: ServiceSession?): Boolean {
    return listLiveChecks(session).any { check ->
        check.allocations.any { allocation -> !allocation.submitted && !allocation.withdrawn }
    }
}

fun isPostPaymentPhase(phase: PosPhase): Boolean {
    return phase in POST_PAYMENT_PHASES
}

fun derivePosPhase(session: ServiceSession?): PosPhase {
    if (session == null) return PosPhase.NO_SESSION

    if (session.draft?.state == DRAFT_EDITABLE) return PosPhase.DRAFTING

    val checks = listLiveChecks(session)
    if (checks.isEmpty()) return PosPhase.NO_SESSION

    if (selectOpenCheck(session) != null) return PosPhase.AWAITING_PAYMENT

    if (hasUnsubmittedWork(session)) return PosPhase.AWAITING_SUBMIT

    val progress = preparationProgress(session)
    if (progress.done < progress.total) return PosPhase.IN_PREPARATION

    return PosPhase.READY_TO_CLOSE
}

fun latestPayment(session: ServiceSession?): Payment? {
    val payments = listLiveChecks(session).flatMap { it.payments }
    if (payments.isEmpty()) return null

    return payments.reduce { latest, candidate ->
        val latestAt = parseInstant(latest.receivedAt)
        val candidateAt = parseInstant(candidate.receivedAt)
        if (candidateAt != null && (latestAt == null || candidateAt.isAfter(latestAt))) {
            candidate
        } else {
            latest
        }
    }
}

fun canAbandon(session: ServiceSession?): Boolean {
    if (session == null || session.state != SESSION_ACTIVE) return false
    if (session.orders.isNotEmpty()) return false

    return session.checks.all { check ->
        check.effectiveReceivedVnd == 0L &&
            check.pendingRefundVnd == 0L &&
            check.refunds.all { refund ->
                refund.completion != null || refund.state == REFUND_COMPLETED
            }
    }
}

fun draftSubtotal(items: List<DraftItem>): Long {
    var total = 0L
    for (item in items) {
        val base = item.priceVnd ?: 0L
        var surcharges = 0L
        for (option in item.selectedOptions) {
            surcharges += option.surchargeVnd
        }
        val unitPrice = base + surcharges
        val quantity = maxOf(1, item.quantity)
        total += unitPrice * quantity
    }
    return total
}

fun amountDue(session: ServiceSession?): Long {
    if (session == null) return 0L
    selectOpenCheck(session)?.let { return it.balanceVnd }
    val draft = session.draft ?: return 0L
    if (draft.state != DRAFT_EDITABLE) return 0L
    draft.estimate?.let { return it.addedChargeVnd }
    return draftSubtotal(draft.items)
}
