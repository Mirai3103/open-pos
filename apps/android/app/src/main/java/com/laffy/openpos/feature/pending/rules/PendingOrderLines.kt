package com.laffy.openpos.feature.pending.rules

import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.core.network.WireValues
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.Progress
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.hasUnsubmittedWork
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.selectOpenCheck
import com.laffy.openpos.feature.sales.rules.toPendingOrders
import java.util.Locale

enum class PendingOrderLineItemKind {
    SUBMITTED,
    UNSUBMITTED,
    DRAFT,
}

data class PendingOrderLineItem(
    val id: String,
    val kind: PendingOrderLineItemKind,
    val orderItemId: String? = null,
    val roundNumber: Int? = null,
    val itemName: String,
    val quantity: Int,
    val totalUnitCount: Int = 0,
    val sizeName: String? = null,
    val modifiers: List<String> = emptyList(),
    val preparationNote: String? = null,
    val stationName: String? = null,
    val isRemake: Boolean = false,
    val activeUnitIds: List<String> = emptyList(),
    val queuedCount: Int = 0,
    val inPrepCount: Int = 0,
    val readyCount: Int = 0,
    val fulfilledCount: Int = 0,
    val cancelledCount: Int = 0,
    val wastedCount: Int = 0,
    val allFulfilled: Boolean = false,
    val allCancelled: Boolean = false,
    val allWasted: Boolean = false,
    val hasPartialRemoval: Boolean = false,
)

enum class PendingOrderStatusBadge {
    READY_TO_CLOSE,
    IN_PREPARATION,
    AWAITING_PAYMENT,
    AWAITING_SUBMIT,
    DRAFTING,
}

enum class PendingOrderModeFilter {
    ALL,
    TAKEAWAY,
    DINE_IN,
}

enum class PendingOrderStatusFilter {
    ALL,
    IN_PREPARATION,
    READY_TO_CLOSE,
    AWAITING_PAYMENT,
    OTHER,
}

data class PendingOrderCardModel(
    val sessionId: String,
    val serviceNumber: String,
    val serviceMode: ServiceMode,
    val createdAt: String,
    val phase: PosPhase,
    val progress: Progress,
    val totalVnd: Long,
    val isEstimate: Boolean,
    val tableLabel: String?,
    val roundCount: Int,
    val badges: List<PendingOrderStatusBadge>,
    val lineItems: List<PendingOrderLineItem>,
    val allActiveUnitIds: List<String>,
    val hasActiveUnits: Boolean,
    val hasOpenCheck: Boolean,
    val hasUnsubmittedWork: Boolean,
    val hasEditableDraft: Boolean,
    val draftItemCount: Int,
    val orderNote: String?,
)

private val ACTIVE_UNIT_STATES = setOf(WireStates.QUEUED, WireStates.IN_PREPARATION, WireStates.READY)
private val VI_LOCALE: Locale = Locale.forLanguageTag("vi")

private data class OrderItemPosition(
    val roundNumber: Int,
    val sequence: Int,
)

private data class UnitGroup(
    val key: String,
    val orderItemId: String?,
    val isRemake: Boolean,
    val firstSeenIndex: Int,
    val units: MutableList<PreparationUnit>,
)

private fun buildOrderItemPositions(
    session: ServiceSession,
): Pair<Map<String, OrderItemPosition>, Int> {
    val indexed = session.orders.mapIndexed { index, order -> index to order }
        .sortedWith { (aIndex, aOrder), (bIndex, bOrder) ->
            val aTime = aOrder.submittedAt.orEmpty()
            val bTime = bOrder.submittedAt.orEmpty()
            if (aTime != bTime) aTime.compareTo(bTime) else aIndex.compareTo(bIndex)
        }

    val positions = LinkedHashMap<String, OrderItemPosition>()
    var sequence = 0
    indexed.forEachIndexed { sortedIndex, (_, order) ->
        val roundNumber = sortedIndex + 1
        for (item in order.items) {
            if (item.id.isNotBlank() && item.id !in positions) {
                positions[item.id] = OrderItemPosition(roundNumber = roundNumber, sequence = sequence)
                sequence += 1
            }
        }
    }
    return positions to session.orders.size
}

private fun toSubmittedLineItem(
    group: UnitGroup,
    positions: Map<String, OrderItemPosition>,
    roundCount: Int,
): PendingOrderLineItem {
    val first = group.units.first()
    var queuedCount = 0
    var inPrepCount = 0
    var readyCount = 0
    var fulfilledCount = 0
    var cancelledCount = 0
    var wastedCount = 0
    val activeUnitIds = ArrayList<String>()

    for (unit in group.units) {
        when (unit.state) {
            WireStates.QUEUED -> queuedCount += 1
            WireStates.IN_PREPARATION -> inPrepCount += 1
            WireStates.READY -> readyCount += 1
            WireStates.FULFILLED -> fulfilledCount += 1
            WireStates.CANCELLED -> cancelledCount += 1
            WireStates.WASTED -> wastedCount += 1
        }
        if (unit.state in ACTIVE_UNIT_STATES && unit.id.isNotBlank()) {
            activeUnitIds += unit.id
        }
    }

    val totalUnitCount = group.units.size
    val nonRemovedCount = totalUnitCount - cancelledCount - wastedCount
    val pos = group.orderItemId?.let { positions[it] }

    return PendingOrderLineItem(
        id = group.key,
        kind = PendingOrderLineItemKind.SUBMITTED,
        orderItemId = group.orderItemId,
        roundNumber = if (roundCount > 1) pos?.roundNumber else null,
        itemName = first.itemName.orEmpty(),
        quantity = if (nonRemovedCount > 0) nonRemovedCount else totalUnitCount,
        totalUnitCount = totalUnitCount,
        sizeName = first.sizeName?.takeIf { it.isNotBlank() },
        modifiers = first.modifiers.map { it.optionName }.filter { it.isNotBlank() },
        preparationNote = first.preparationNote?.trim()?.takeIf { it.isNotEmpty() },
        stationName = first.stationName?.trim()?.takeIf { it.isNotEmpty() },
        isRemake = group.isRemake,
        activeUnitIds = activeUnitIds,
        queuedCount = queuedCount,
        inPrepCount = inPrepCount,
        readyCount = readyCount,
        fulfilledCount = fulfilledCount,
        cancelledCount = cancelledCount,
        wastedCount = wastedCount,
        allFulfilled = nonRemovedCount > 0 && fulfilledCount == nonRemovedCount,
        allCancelled = totalUnitCount > 0 && cancelledCount == totalUnitCount,
        allWasted = totalUnitCount > 0 && wastedCount == totalUnitCount,
        hasPartialRemoval = nonRemovedCount > 0 && (cancelledCount > 0 || wastedCount > 0),
    )
}

/**
 * Projects an active Service Session into full display line items:
 * 1. Submitted preparation units grouped by `(order_item_id, REMAKE vs NORMAL)`.
 * 2. Unsubmitted committed allocations (`!submitted && !withdrawn`).
 * 3. Editable draft items (`draft.state == "EDITABLE"`).
 */
fun projectSessionLineItems(session: ServiceSession): List<PendingOrderLineItem> {
    val (positions, roundCount) = buildOrderItemPositions(session)
    val groups = LinkedHashMap<String, UnitGroup>()

    session.preparationUnits.forEachIndexed { index, unit ->
        val isRemake = unit.priority == WireValues.PRIORITY_REMAKE
        val orderItemId = unit.orderItemId?.takeIf { it.isNotBlank() }
        val baseId = orderItemId ?: unit.id.ifBlank { "unit-$index" }
        val key = "$baseId::${if (isRemake) WireValues.PRIORITY_REMAKE else "NORMAL"}"
        val existing = groups[key]
        if (existing != null) {
            existing.units += unit
        } else {
            groups[key] = UnitGroup(
                key = key,
                orderItemId = orderItemId,
                isRemake = isRemake,
                firstSeenIndex = index,
                units = mutableListOf(unit),
            )
        }
    }

    val submitted = groups.values
        .sortedWith { a, b ->
            val aSeq = a.orderItemId?.let { positions[it]?.sequence }
            val bSeq = b.orderItemId?.let { positions[it]?.sequence }
            when {
                aSeq != null && bSeq != null && aSeq != bSeq -> aSeq.compareTo(bSeq)
                aSeq != null && bSeq == null -> -1
                aSeq == null && bSeq != null -> 1
                a.isRemake != b.isRemake -> if (a.isRemake) 1 else -1
                else -> a.firstSeenIndex.compareTo(b.firstSeenIndex)
            }
        }
        .map { toSubmittedLineItem(it, positions, roundCount) }

    val unsubmitted = ArrayList<PendingOrderLineItem>()
    for (check in listLiveChecks(session)) {
        check.allocations.forEachIndexed { idx, allocation ->
            if (allocation.submitted || allocation.withdrawn) return@forEachIndexed
            val quantity = maxOf(1, allocation.allocatedQuantity ?: allocation.committedQuantity ?: 1)
            unsubmitted += PendingOrderLineItem(
                id = "unsubmitted-${allocation.id ?: "${check.id}-$idx"}",
                kind = PendingOrderLineItemKind.UNSUBMITTED,
                itemName = allocation.name,
                quantity = quantity,
                sizeName = allocation.sizeName?.takeIf { it.isNotBlank() },
                modifiers = allocation.modifiers.map { it.optionName }.filter { it.isNotBlank() },
                preparationNote = allocation.preparationNote?.trim()?.takeIf { it.isNotEmpty() },
            )
        }
    }

    val draft = ArrayList<PendingOrderLineItem>()
    if (session.draft?.state == WireStates.EDITABLE) {
        session.draft.items.forEachIndexed { idx, item ->
            draft += PendingOrderLineItem(
                id = "draft-${item.id.ifBlank { idx.toString() }}",
                kind = PendingOrderLineItemKind.DRAFT,
                itemName = item.name,
                quantity = maxOf(1, item.quantity),
                sizeName = item.sizeName?.takeIf { it.isNotBlank() },
                modifiers = item.selectedOptions.map { it.name }.filter { it.isNotBlank() },
                preparationNote = item.preparationNote?.trim()?.takeIf { it.isNotEmpty() },
            )
        }
    }

    return submitted + unsubmitted + draft
}

private fun deriveBadges(
    phase: PosPhase,
    hasActiveUnits: Boolean,
    hasOpenCheck: Boolean,
    hasUnsubmittedWork: Boolean,
    hasEditableDraft: Boolean,
    draftItemCount: Int,
    hasNoOrdersOrChecks: Boolean,
): List<PendingOrderStatusBadge> {
    if (phase == PosPhase.READY_TO_CLOSE) {
        return listOf(PendingOrderStatusBadge.READY_TO_CLOSE)
    }
    val badges = ArrayList<PendingOrderStatusBadge>(4)
    if (hasActiveUnits) badges += PendingOrderStatusBadge.IN_PREPARATION
    if (hasOpenCheck) badges += PendingOrderStatusBadge.AWAITING_PAYMENT
    if (hasUnsubmittedWork) badges += PendingOrderStatusBadge.AWAITING_SUBMIT
    if (hasEditableDraft && (draftItemCount > 0 || hasNoOrdersOrChecks)) {
        badges += PendingOrderStatusBadge.DRAFTING
    }
    return badges
}

/**
 * Builds sorted card models for the dedicated Pending Orders screen, preserving
 * `toPendingOrders` priority while exposing orthogonal badges for dine-in sessions.
 */
fun buildPendingOrderCards(sessions: List<ServiceSession>): List<PendingOrderCardModel> {
    val sessionsById = sessions.associateBy { it.id }
    return toPendingOrders(sessions).mapNotNull { order ->
        val session = sessionsById[order.sessionId] ?: return@mapNotNull null
        val lineItems = projectSessionLineItems(session)
        val allActiveUnitIds = lineItems.flatMap { it.activeUnitIds }
        val hasActiveUnits = allActiveUnitIds.isNotEmpty()
        val hasOpenCheck = selectOpenCheck(session) != null
        val unsubmittedWork = hasUnsubmittedWork(session)
        val hasEditableDraft = session.draft?.state == WireStates.EDITABLE
        val draftItemCount = if (hasEditableDraft) session.draft.items.size else 0
        val hasNoOrdersOrChecks = session.orders.isEmpty() && session.checks.isEmpty()

        PendingOrderCardModel(
            sessionId = order.sessionId,
            serviceNumber = order.serviceNumber,
            serviceMode = if (isDineIn(session)) ServiceMode.DINE_IN else ServiceMode.TAKEAWAY,
            createdAt = order.createdAt,
            phase = order.phase,
            progress = order.progress,
            totalVnd = order.totalVnd,
            isEstimate = order.isEstimate,
            tableLabel = order.tableLabel,
            roundCount = session.orders.size,
            badges = deriveBadges(
                phase = order.phase,
                hasActiveUnits = hasActiveUnits,
                hasOpenCheck = hasOpenCheck,
                hasUnsubmittedWork = unsubmittedWork,
                hasEditableDraft = hasEditableDraft,
                draftItemCount = draftItemCount,
                hasNoOrdersOrChecks = hasNoOrdersOrChecks,
            ),
            lineItems = lineItems,
            allActiveUnitIds = allActiveUnitIds,
            hasActiveUnits = hasActiveUnits,
            hasOpenCheck = hasOpenCheck,
            hasUnsubmittedWork = unsubmittedWork,
            hasEditableDraft = hasEditableDraft,
            draftItemCount = draftItemCount,
            orderNote = session.orderNote?.trim()?.takeIf { it.isNotEmpty() },
        )
    }
}

private fun matchesStatusFilter(
    card: PendingOrderCardModel,
    status: PendingOrderStatusFilter,
): Boolean = when (status) {
    PendingOrderStatusFilter.ALL -> true
    PendingOrderStatusFilter.IN_PREPARATION -> card.hasActiveUnits
    PendingOrderStatusFilter.READY_TO_CLOSE -> card.phase == PosPhase.READY_TO_CLOSE
    PendingOrderStatusFilter.AWAITING_PAYMENT -> card.hasOpenCheck
    PendingOrderStatusFilter.OTHER ->
        PendingOrderStatusBadge.AWAITING_SUBMIT in card.badges ||
            PendingOrderStatusBadge.DRAFTING in card.badges
}

fun filterPendingOrderCards(
    cards: List<PendingOrderCardModel>,
    mode: PendingOrderModeFilter,
    status: PendingOrderStatusFilter,
    query: String,
): List<PendingOrderCardModel> {
    val normalizedQuery = query.trim().lowercase(VI_LOCALE)
    return cards.filter { card ->
        val modeMatches = when (mode) {
            PendingOrderModeFilter.ALL -> true
            PendingOrderModeFilter.TAKEAWAY -> card.serviceMode == ServiceMode.TAKEAWAY
            PendingOrderModeFilter.DINE_IN -> card.serviceMode == ServiceMode.DINE_IN
        }
        if (!modeMatches) return@filter false
        if (!matchesStatusFilter(card, status)) return@filter false
        if (normalizedQuery.isEmpty()) return@filter true

        card.serviceNumber.lowercase(VI_LOCALE).contains(normalizedQuery) ||
            card.tableLabel.orEmpty().lowercase(VI_LOCALE).contains(normalizedQuery) ||
            card.lineItems.any { it.itemName.lowercase(VI_LOCALE).contains(normalizedQuery) }
    }
}

fun countByStatusFilter(
    cards: List<PendingOrderCardModel>,
): Map<PendingOrderStatusFilter, Int> = mapOf(
    PendingOrderStatusFilter.ALL to cards.size,
    PendingOrderStatusFilter.IN_PREPARATION to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.IN_PREPARATION) },
    PendingOrderStatusFilter.READY_TO_CLOSE to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.READY_TO_CLOSE) },
    PendingOrderStatusFilter.AWAITING_PAYMENT to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.AWAITING_PAYMENT) },
    PendingOrderStatusFilter.OTHER to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.OTHER) },
)
