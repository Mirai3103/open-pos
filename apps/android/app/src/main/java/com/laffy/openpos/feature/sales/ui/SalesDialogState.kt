package com.laffy.openpos.feature.sales.ui

import androidx.annotation.StringRes
import androidx.compose.runtime.Immutable
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.discount.ManualDiscountTarget
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.takeawayAbandonReason

internal sealed interface PickerTarget {
    val opened: MenuItem

    data class Add(override val opened: MenuItem) : PickerTarget

    data class Edit(
        val sessionId: String?,
        val line: DraftItem,
        override val opened: MenuItem,
        val edit: DraftLineEdit,
    ) : PickerTarget
}

internal enum class ConfirmCancelKind {
    ABANDON_TAKEAWAY,
    CLEAR_DRAFT,
    ABANDON_TABLE,
}

internal data class ConfirmCancelRequest(
    val sessionId: String,
    val kind: ConfirmCancelKind,
    val reason: String = takeawayAbandonReason(PosPhase.DRAFTING),
)

internal data class CancelUnitTarget(
    val sessionId: String,
    val unit: PreparationUnit,
)

internal data class DiscountDialogRequest(
    val sessionId: String,
    val target: ManualDiscountTarget,
    val current: ManualDiscount?,
)

internal sealed interface SalesDialog {
    data class Picker(val target: PickerTarget) : SalesDialog
    data class ConfirmCancel(val request: ConfirmCancelRequest) : SalesDialog
    data class ChangeTables(val sessionId: String) : SalesDialog
    data class Merge(val sessionId: String) : SalesDialog
    data class WithdrawRound(val sessionId: String) : SalesDialog
    data class CancelUnit(val target: CancelUnitTarget) : SalesDialog
    data object OpenTableIdle : SalesDialog
    data class Discount(val request: DiscountDialogRequest) : SalesDialog
    data class OrderNote(val sessionId: String) : SalesDialog
}

@Immutable
internal data class SalesDialogState(
    val dialog: SalesDialog? = null,
    val busy: Boolean = false,
    @StringRes val errorRes: Int? = null,
) {
    companion object {
        val Idle = SalesDialogState()
    }
}

internal fun SalesDialogState.open(dialog: SalesDialog): SalesDialogState =
    SalesDialogState(dialog = dialog)

internal fun SalesDialogState.submitting(dialog: SalesDialog): SalesDialogState =
    if (this.dialog == dialog && !busy) copy(busy = true, errorRes = null) else this

internal fun SalesDialogState.succeeded(dialog: SalesDialog): SalesDialogState =
    if (this.dialog == dialog) SalesDialogState.Idle else this

internal fun SalesDialogState.failed(dialog: SalesDialog, @StringRes errorRes: Int): SalesDialogState =
    if (this.dialog == dialog) copy(busy = false, errorRes = errorRes) else this

internal fun SalesDialogState.cancelled(dialog: SalesDialog): SalesDialogState =
    if (this.dialog == dialog) copy(busy = false) else this

internal fun SalesDialogState.dismissed(dialog: SalesDialog): SalesDialogState =
    if (this.dialog == dialog && !busy) SalesDialogState.Idle else this

internal fun SalesDialogState.resetOnSessionChange(currentSessionId: String?): SalesDialogState {
    val kept = when (val active = dialog) {
        is SalesDialog.Picker -> active.takeIf { it.target !is PickerTarget.Edit }
        SalesDialog.OpenTableIdle -> active.takeIf { currentSessionId == null }
        else -> null
    }
    return SalesDialogState(dialog = kept)
}

internal fun SalesDialogState.visibleDialog(
    session: ServiceSession?,
    currentSessionId: String?,
    preferredMode: ServiceMode,
): SalesDialog? {
    val active = dialog ?: return null
    return active.takeIf { candidate ->
        when (candidate) {
            is SalesDialog.Picker ->
                candidate.target !is PickerTarget.Edit || candidate.target.sessionId == currentSessionId
            is SalesDialog.ConfirmCancel -> session != null && candidate.request.sessionId == currentSessionId
            is SalesDialog.ChangeTables -> session != null && candidate.sessionId == currentSessionId
            is SalesDialog.Merge -> session != null && candidate.sessionId == currentSessionId
            is SalesDialog.WithdrawRound -> session != null && candidate.sessionId == currentSessionId
            is SalesDialog.CancelUnit -> session != null && candidate.target.sessionId == currentSessionId
            is SalesDialog.Discount -> session != null && candidate.request.sessionId == currentSessionId
            is SalesDialog.OrderNote -> session != null && candidate.sessionId == currentSessionId
            SalesDialog.OpenTableIdle -> session == null && preferredMode == ServiceMode.DINE_IN
        }
    }
}
