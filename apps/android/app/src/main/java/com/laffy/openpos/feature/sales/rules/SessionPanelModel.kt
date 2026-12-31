package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.WireStates
import com.laffy.openpos.feature.sales.SaleState

enum class OrderPanelTitleKind { DINE_IN_NO_TABLE, TAKEAWAY, SERVICE_NUMBER }

/** Allocation row plus the pre-resolved per-row Check Discount control visibility. */
data class PanelAllocationRow(
    val check: Check,
    val allocation: Allocation,
    val showDiscountControls: Boolean,
)

data class PanelBillDiscountControl(
    val visible: Boolean,
    val current: ManualDiscount?,
    val enabled: Boolean,
)

data class PanelDiscountRow(
    val promotionName: String?,
    val amountVnd: Long,
)

data class PanelMoneySummary(
    val baseChargeVnd: Long,
    val totalChargeVnd: Long,
    val totalAppliedVnd: Long,
    val owedVnd: Long,
    val deductions: List<DiscountDisplayLine>,
)

data class DraftFooterSummary(
    val showSubtotal: Boolean,
    val subtotalVnd: Long,
    val strandedDiscount: ManualDiscount?,
    val billDiscountControl: PanelBillDiscountControl,
    val discountRows: List<PanelDiscountRow>,
    val showEstimate: Boolean,
    val expectedTotalVnd: Long,
    val projectedBillVnd: Long?,
    val showTotalRow: Boolean,
    val totalVnd: Long,
)

data class CheckFooterSummary(
    val billDiscountControl: PanelBillDiscountControl,
    val showSubtotal: Boolean,
    val baseChargeVnd: Long,
    val deductions: List<DiscountDisplayLine>,
    val payableVnd: Long,
    val showPaidRow: Boolean,
    val paidVnd: Long,
    val showChangeRow: Boolean,
    val changeVnd: Long,
    val showOwedRow: Boolean,
    val owedVnd: Long,
)

data class TakeawayFooterModel(
    val phase: PosPhase,
    val preferredPaymentMethod: PaymentMethod,
    val paymentMethodEnabled: Boolean,
    val effectiveBusy: Boolean,
    val canAct: Boolean,
    val draft: DraftFooterSummary?,
    val check: CheckFooterSummary?,
    val showHoldButton: Boolean,
    val holdEnabled: Boolean,
    val showCheckoutButton: Boolean,
    val checkoutEnabled: Boolean,
    val showSubmitButton: Boolean,
    val submitEnabled: Boolean,
    val progress: Progress?,
    val showCloseButton: Boolean,
    val closeEnabled: Boolean,
)

/**
 * One pre-resolved projection of the active takeaway or dine-in panel. Both panels
 * render visibility, enablement, money, and Check Discount state from this value
 * instead of invoking sales rules during composition.
 */
sealed interface SessionPanelModel {
    val activeMode: ServiceMode
    val effectiveBusy: Boolean
    val connected: Boolean
    val canAct: Boolean
    val modeLocked: Boolean
    val modeSwitchEnabled: Boolean
    val shiftOpen: Boolean?
    val shiftClosing: Boolean
    val inlineNoticeRes: Int?

    data class Takeaway(
        override val activeMode: ServiceMode,
        override val effectiveBusy: Boolean,
        override val connected: Boolean,
        override val canAct: Boolean,
        override val modeLocked: Boolean,
        override val modeSwitchEnabled: Boolean,
        override val shiftOpen: Boolean?,
        override val shiftClosing: Boolean,
        override val inlineNoticeRes: Int?,
        val phase: PosPhase,
        val showAbandon: Boolean,
        val abandonEnabled: Boolean,
        val showSelectTableButton: Boolean,
        val titleKind: OrderPanelTitleKind,
        val serviceNumber: String?,
        val totalItemCount: Int,
        val showOrderNoteAdd: Boolean,
        val orderNote: String?,
        val shiftBannerVisible: Boolean,
        val showEmptyDraft: Boolean,
        val showRefundFirstHint: Boolean,
        val draftItems: List<DraftItem>,
        val estimateByLineId: Map<String, EstimateItem>,
        val allocationRows: List<PanelAllocationRow>,
        val footer: TakeawayFooterModel?,
    ) : SessionPanelModel

    data class DineIn(
        override val activeMode: ServiceMode,
        override val effectiveBusy: Boolean,
        override val connected: Boolean,
        override val canAct: Boolean,
        override val modeLocked: Boolean,
        override val modeSwitchEnabled: Boolean,
        override val shiftOpen: Boolean?,
        override val shiftClosing: Boolean,
        override val inlineNoticeRes: Int?,
        val serviceNumber: String?,
        val tableLabel: String,
        val hasNamedTables: Boolean,
        val abandonUsesTableLabel: Boolean,
        val orderNote: String?,
        val showOrderNoteAdd: Boolean,
        val showClearDraft: Boolean,
        val showAbandonTable: Boolean,
        val showWithdrawRound: Boolean,
        val sendErrorRes: Int?,
        val withdrawEnabled: Boolean,
        val showCannotOrderWarning: Boolean,
        val showMultipleOpenChecksWarning: Boolean,
        val shiftBannerVisible: Boolean,
        val progress: Progress,
        val draftItems: List<DraftItem>,
        val estimateByLineId: Map<String, EstimateItem>,
        val draftEstimate: Estimate?,
        val showDraftEstimateSummary: Boolean,
        val unsubmittedAllocationRows: List<PanelAllocationRow>,
        val submittedAllocationRows: List<PanelAllocationRow>,
        val cancellableUnits: List<PreparationUnit>,
        val showSentSection: Boolean,
        val showEmptyRound: Boolean,
        val strandedDiscount: ManualDiscount?,
        val billDiscountControl: PanelBillDiscountControl,
        val hasAnyCheckDiscounts: Boolean,
        val money: PanelMoneySummary,
        val showExpectedTotal: Boolean,
        val expectedTotalVnd: Long,
        val showOwedSummary: Boolean,
        val showOwedRowInCheckSummary: Boolean,
        val showSend: Boolean,
        val canSend: Boolean,
        val sending: Boolean,
        val showCollect: Boolean,
        val canCollect: Boolean,
        val showCollectBlockedHint: Boolean,
        val showClose: Boolean,
        val canClose: Boolean,
        val abandonEnabled: Boolean,
        val backEnabled: Boolean,
    ) : SessionPanelModel
}

fun deriveSessionPanelModel(
    state: SaleState,
    sendErrorRes: Int? = null,
    discountBusy: Boolean = false,
    showInlineNotice: Boolean = true,
): SessionPanelModel {
    val session = state.session
    return if (session != null && isDineIn(session)) {
        deriveDineInPanelModel(
            state = state,
            session = session,
            sendErrorRes = sendErrorRes,
            discountBusy = discountBusy,
            showInlineNotice = showInlineNotice,
        )
    } else {
        deriveTakeawayPanelModel(
            state = state,
            discountBusy = discountBusy,
            showInlineNotice = showInlineNotice,
        )
    }
}

private fun deriveTakeawayPanelModel(
    state: SaleState,
    discountBusy: Boolean,
    showInlineNotice: Boolean,
): SessionPanelModel.Takeaway {
    val session = state.session
    val phase = state.phase
    val effectiveBusy = state.busy || discountBusy
    val canAct = state.canSell && !discountBusy
    val modeLocked = !canSwitchMode(session)
    val draftItems = if (phase == PosPhase.DRAFTING) session?.draft?.items.orEmpty() else emptyList()
    val draftEstimate = if (phase == PosPhase.DRAFTING) session?.draft?.estimate else null
    val estimateByLineId = draftEstimate?.items.orEmpty().associateBy { it.draftItemId }
    val draftDiscounts = if (phase == PosPhase.DRAFTING) {
        draftEstimate?.discounts.orEmpty().filter { it.amountVnd > 0L }
    } else {
        emptyList()
    }
    val liveChecks = listLiveChecks(session)
    val multipleOpenChecks = hasMultipleOpenChecks(session)
    val allocationRows = if (phase != PosPhase.DRAFTING && phase != PosPhase.NO_SESSION) {
        liveChecks.flatMap { check ->
            val showDiscounts = !multipleOpenChecks && !isCheckDiscountsLocked(check)
            check.allocations.filter { !it.withdrawn }.map { allocation ->
                PanelAllocationRow(
                    check = check,
                    allocation = allocation,
                    showDiscountControls = showDiscounts,
                )
            }
        }
    } else {
        emptyList()
    }
    val totalItemCount = when (phase) {
        PosPhase.DRAFTING -> draftItems.sumOf { maxOf(1, it.quantity) }
        PosPhase.NO_SESSION -> 0
        else -> allocationRows.sumOf { maxOf(1, it.allocation.allocatedQuantity ?: 1) }
    }
    val hasWarningLine = draftItems.any { lineWarning(it) != null }
    val blockedRefund = holdsMoneyWithoutOrder(session)
    val showAbandon = canAbandon(session) || blockedRefund
    val abandonEnabled = state.connected && !effectiveBusy && !blockedRefund
    val showSelectTableButton = session == null && state.preferredMode == ServiceMode.DINE_IN
    val titleKind = when {
        showSelectTableButton -> OrderPanelTitleKind.DINE_IN_NO_TABLE
        session == null -> OrderPanelTitleKind.TAKEAWAY
        !session.serviceNumber.isNullOrBlank() -> OrderPanelTitleKind.SERVICE_NUMBER
        else -> OrderPanelTitleKind.TAKEAWAY
    }
    val showEmptyDraft = phase == PosPhase.DRAFTING && draftItems.isEmpty()
    val shiftBannerVisible = (state.shiftClosing || state.shiftOpen == false) &&
        session != null &&
        !showEmptyDraft

    val footer = if (phase == PosPhase.NO_SESSION) {
        null
    } else {
        deriveTakeawayFooter(
            state = state,
            session = session,
            phase = phase,
            draftItems = draftItems,
            draftEstimate = draftEstimate,
            draftDiscounts = draftDiscounts,
            liveChecks = liveChecks,
            effectiveBusy = effectiveBusy,
            canAct = canAct,
            hasWarningLine = hasWarningLine,
        )
    }

    return SessionPanelModel.Takeaway(
        activeMode = state.activeMode,
        effectiveBusy = effectiveBusy,
        connected = state.connected,
        canAct = canAct,
        modeLocked = modeLocked,
        modeSwitchEnabled = state.connected && !effectiveBusy,
        shiftOpen = state.shiftOpen,
        shiftClosing = state.shiftClosing,
        inlineNoticeRes = state.notice.takeIf { showInlineNotice },
        phase = phase,
        showAbandon = showAbandon,
        abandonEnabled = abandonEnabled,
        showSelectTableButton = showSelectTableButton,
        titleKind = titleKind,
        serviceNumber = session?.serviceNumber,
        totalItemCount = totalItemCount,
        showOrderNoteAdd = session != null && session.orderNote.isNullOrBlank(),
        orderNote = session?.orderNote,
        shiftBannerVisible = shiftBannerVisible,
        showEmptyDraft = showEmptyDraft,
        showRefundFirstHint = blockedRefund,
        draftItems = draftItems,
        estimateByLineId = estimateByLineId,
        allocationRows = allocationRows,
        footer = footer,
    )
}

private fun deriveTakeawayFooter(
    state: SaleState,
    session: ServiceSession?,
    phase: PosPhase,
    draftItems: List<DraftItem>,
    draftEstimate: Estimate?,
    draftDiscounts: List<com.laffy.openpos.core.network.Discount>,
    liveChecks: List<Check>,
    effectiveBusy: Boolean,
    canAct: Boolean,
    hasWarningLine: Boolean,
): TakeawayFooterModel {
    val billTarget = resolveBillDiscountTarget(session)
    val billManualDiscount = when (billTarget) {
        is BillDiscountTarget.CheckTarget -> billTarget.current
        is BillDiscountTarget.DraftTarget -> billTarget.current
        BillDiscountTarget.Locked, BillDiscountTarget.None -> null
    }
    val strandedDiscount = strandedDraftDiscount(session)
    val isDrafting = phase == PosPhase.DRAFTING
    val postPayment = isPostPaymentPhase(phase)
    val footerTotalVnd = if (postPayment) {
        liveChecks.sumOf { it.chargeVnd }
    } else {
        amountDue(session)
    }

    val draftSummary = if (isDrafting) {
        val showEstimate = draftEstimate != null && (
            draftDiscounts.isNotEmpty() ||
                (draftEstimate.checkChargeVnd != null && draftEstimate.checkChargeVnd != draftEstimate.addedChargeVnd)
            )
        val showDraftBill = billTarget !is BillDiscountTarget.Locked &&
            billTarget !is BillDiscountTarget.None &&
            (draftItems.isNotEmpty() || billManualDiscount != null)
        val showSubtotal = draftItems.isNotEmpty() ||
            showEstimate ||
            billManualDiscount != null ||
            strandedDiscount != null
        DraftFooterSummary(
            showSubtotal = showSubtotal,
            subtotalVnd = draftEstimate?.draftSubtotalVnd ?: draftSubtotal(draftItems),
            strandedDiscount = strandedDiscount,
            billDiscountControl = PanelBillDiscountControl(
                visible = showDraftBill,
                current = billManualDiscount,
                enabled = canAct,
            ),
            discountRows = draftDiscounts.map { PanelDiscountRow(it.promotionName, it.amountVnd) },
            showEstimate = showEstimate,
            expectedTotalVnd = draftEstimate?.addedChargeVnd ?: 0L,
            projectedBillVnd = if (showEstimate) {
                draftEstimate.checkChargeVnd?.takeIf { it != draftEstimate.addedChargeVnd }
            } else {
                null
            },
            showTotalRow = !showEstimate,
            totalVnd = footerTotalVnd,
        )
    } else {
        null
    }

    val checkSummary = if (!isDrafting) {
        val multipleOpenChecks = hasMultipleOpenChecks(session)
        val activeCheck = latestOpenCheck(session) ?: liveChecks.lastOrNull()
        val showCheckBillDiscount = activeCheck != null &&
            !multipleOpenChecks &&
            !isCheckDiscountsLocked(activeCheck)
        val baseChargeVnd = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }
        val totalChargeVnd = liveChecks.sumOf { it.chargeVnd }
        val totalAppliedVnd = liveChecks.sumOf { it.totalAppliedVnd }
        val owedVnd = liveChecks.filter { it.state == WireStates.OPEN }.sumOf { it.balanceVnd }
        val changeDueVnd = liveChecks
            .flatMap { it.payments }
            .filter { it.void == null }
            .sumOf { it.changeDueVnd ?: 0L }
        val deductions = summaryDeductions(liveChecks)
        CheckFooterSummary(
            billDiscountControl = PanelBillDiscountControl(
                visible = showCheckBillDiscount,
                current = if (showCheckBillDiscount) activeCheck.manualDiscount else null,
                enabled = canAct,
            ),
            showSubtotal = deductions.isNotEmpty(),
            baseChargeVnd = baseChargeVnd,
            deductions = deductions,
            payableVnd = if (postPayment) {
                totalChargeVnd
            } else if (totalAppliedVnd > 0L) {
                totalChargeVnd
            } else {
                owedVnd
            },
            showPaidRow = postPayment,
            paidVnd = totalAppliedVnd,
            showChangeRow = postPayment && changeDueVnd > 0L,
            changeVnd = changeDueVnd,
            showOwedRow = !postPayment && totalAppliedVnd > 0L,
            owedVnd = owedVnd,
        )
    } else {
        null
    }

    return TakeawayFooterModel(
        phase = phase,
        preferredPaymentMethod = state.preferredPaymentMethod,
        paymentMethodEnabled = !effectiveBusy,
        effectiveBusy = effectiveBusy,
        canAct = canAct,
        draft = draftSummary,
        check = checkSummary,
        showHoldButton = isDrafting,
        holdEnabled = !effectiveBusy,
        showCheckoutButton = isDrafting || phase == PosPhase.AWAITING_PAYMENT,
        checkoutEnabled = if (isDrafting) {
            canAct && draftItems.isNotEmpty() && !hasWarningLine
        } else {
            canAct
        },
        showSubmitButton = phase == PosPhase.AWAITING_SUBMIT,
        submitEnabled = canAct,
        progress = if (phase == PosPhase.IN_PREPARATION) preparationProgress(session) else null,
        showCloseButton = phase == PosPhase.READY_TO_CLOSE,
        closeEnabled = state.connected && !effectiveBusy,
    )
}

private fun deriveDineInPanelModel(
    state: SaleState,
    session: ServiceSession,
    sendErrorRes: Int?,
    discountBusy: Boolean,
    showInlineNotice: Boolean,
): SessionPanelModel.DineIn {
    val effectiveBusy = state.busy || discountBusy
    val canAct = state.canSell && !discountBusy
    val status = deriveDineInStatus(session)
    val sendPlan = planSendToBar(status)
    val modeLocked = !canSwitchMode(session)

    val draftItems = if (status.hasEditableDraft) session.draft?.items.orEmpty() else emptyList()
    val draftEstimate = if (status.hasEditableDraft) session.draft?.estimate else null
    val estimateByLineId = draftEstimate?.items.orEmpty().associateBy { it.draftItemId }
    val hasWarningLine = draftItems.any { lineWarning(it) != null }

    val liveChecks = listLiveChecks(session)
    val unsubmittedAllocationRows = liveChecks.flatMap { check ->
        check.allocations.filter { !it.submitted && !it.withdrawn }.map { allocation ->
            PanelAllocationRow(
                check = check,
                allocation = allocation,
                showDiscountControls = false,
            )
        }
    }
    val submittedAllocationRows = liveChecks.flatMap { check ->
        val showDiscounts = !isCheckDiscountsLocked(check) && !status.hasMultipleOpenChecks
        check.allocations.filter { it.submitted && !it.withdrawn }.map { allocation ->
            PanelAllocationRow(
                check = check,
                allocation = allocation,
                showDiscountControls = showDiscounts,
            )
        }
    }
    val cancellableUnits = selectCancellableQueuedUnits(session)

    val showClearDraft = cancelActionFor(session, CancelSurface.DRAFT) == CancelAction.CLEAR_DRAFT
    val showAbandonTable = cancelActionFor(session, CancelSurface.DINE_IN_PANEL) == CancelAction.ABANDON_TABLE
    val showWithdrawRound = canWithdrawRound(session, hasSendError = sendErrorRes != null)

    val baseChargeVnd = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }
    val totalChargeVnd = liveChecks.sumOf { it.chargeVnd }
    val totalAppliedVnd = liveChecks.sumOf { it.totalAppliedVnd }
    val owedVnd = liveChecks.filter { it.state == WireStates.OPEN }.sumOf { it.balanceVnd }
    val deductions = summaryDeductions(liveChecks)
    val hasAnyCheckDiscounts = liveChecks.any(::checkHasDiscounts) || deductions.isNotEmpty()
    val nothingBilledYet = draftItems.isNotEmpty() && baseChargeVnd == 0L && totalAppliedVnd == 0L
    val addedChargeVnd = draftEstimate?.addedChargeVnd ?: draftSubtotal(draftItems)
    val strandedDiscount = strandedDraftDiscount(session)
    val billTarget = resolveBillDiscountTarget(session)
    val billDiscountCurrent = when (billTarget) {
        is BillDiscountTarget.CheckTarget -> billTarget.current
        is BillDiscountTarget.DraftTarget -> billTarget.current
        BillDiscountTarget.Locked, BillDiscountTarget.None -> null
    }
    val showBillDiscountControl = when (billTarget) {
        is BillDiscountTarget.CheckTarget -> !status.hasMultipleOpenChecks
        is BillDiscountTarget.DraftTarget -> draftItems.isNotEmpty() || billTarget.current != null
        BillDiscountTarget.Locked, BillDiscountTarget.None -> false
    }

    val canSend = canAct && sendPlan.submit && !(sendPlan.commit && hasWarningLine)
    val canPay = canAct && canCollect(status)
    val canFinish = state.connected && !effectiveBusy && status.canClose
    val showCollectBlockedHint =
        status.openCheck != null && !status.hasMultipleOpenChecks && status.draftItemCount > 0

    val showDraftEstimateSummary = draftEstimate != null &&
        draftItems.isNotEmpty() &&
        (
            draftEstimate.discounts.any { it.amountVnd > 0L } ||
                (draftEstimate.checkChargeVnd != null && draftEstimate.checkChargeVnd != draftEstimate.addedChargeVnd) ||
                !nothingBilledYet
            )
    val showSentSection = submittedAllocationRows.isNotEmpty() ||
        status.progress.total > 0 ||
        cancellableUnits.isNotEmpty()

    return SessionPanelModel.DineIn(
        activeMode = ServiceMode.DINE_IN,
        effectiveBusy = effectiveBusy,
        connected = state.connected,
        canAct = canAct,
        modeLocked = modeLocked,
        modeSwitchEnabled = state.connected && !effectiveBusy,
        shiftOpen = state.shiftOpen,
        shiftClosing = state.shiftClosing,
        inlineNoticeRes = state.notice.takeIf { showInlineNotice },
        serviceNumber = session.serviceNumber,
        tableLabel = sessionTableLabel(session),
        hasNamedTables = session.tables.any { it.name.isNotBlank() },
        abandonUsesTableLabel = session.tables.isNotEmpty(),
        orderNote = session.orderNote,
        showOrderNoteAdd = session.orderNote.isNullOrBlank(),
        showClearDraft = showClearDraft,
        showAbandonTable = showAbandonTable,
        showWithdrawRound = showWithdrawRound,
        sendErrorRes = sendErrorRes,
        withdrawEnabled = state.connected && !effectiveBusy,
        showCannotOrderWarning = !status.canOrder,
        showMultipleOpenChecksWarning = status.hasMultipleOpenChecks,
        shiftBannerVisible = state.shiftClosing || state.shiftOpen == false,
        progress = status.progress,
        draftItems = draftItems,
        estimateByLineId = estimateByLineId,
        draftEstimate = draftEstimate,
        showDraftEstimateSummary = showDraftEstimateSummary,
        unsubmittedAllocationRows = unsubmittedAllocationRows,
        submittedAllocationRows = submittedAllocationRows,
        cancellableUnits = cancellableUnits,
        showSentSection = showSentSection,
        showEmptyRound = draftItems.isEmpty() && unsubmittedAllocationRows.isEmpty(),
        strandedDiscount = strandedDiscount,
        billDiscountControl = PanelBillDiscountControl(
            visible = showBillDiscountControl,
            current = if (showBillDiscountControl) billDiscountCurrent else null,
            enabled = canAct,
        ),
        hasAnyCheckDiscounts = hasAnyCheckDiscounts,
        money = PanelMoneySummary(
            baseChargeVnd = baseChargeVnd,
            totalChargeVnd = totalChargeVnd,
            totalAppliedVnd = totalAppliedVnd,
            owedVnd = owedVnd,
            deductions = deductions,
        ),
        showExpectedTotal = !hasAnyCheckDiscounts && nothingBilledYet,
        expectedTotalVnd = addedChargeVnd,
        showOwedSummary = !hasAnyCheckDiscounts && !nothingBilledYet && liveChecks.isNotEmpty(),
        showOwedRowInCheckSummary = hasAnyCheckDiscounts && totalAppliedVnd > 0L,
        showSend = sendPlan.submit,
        canSend = canSend,
        sending = state.busy,
        showCollect = status.openCheck != null && !status.hasMultipleOpenChecks,
        canCollect = canPay,
        showCollectBlockedHint = showCollectBlockedHint,
        showClose = status.canClose,
        canClose = canFinish,
        abandonEnabled = state.connected && !effectiveBusy,
        backEnabled = !state.busy,
    )
}
