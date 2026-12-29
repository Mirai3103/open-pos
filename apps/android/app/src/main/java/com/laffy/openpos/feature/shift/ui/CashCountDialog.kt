package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.command.newRequestId
import com.laffy.openpos.feature.shift.ShiftCommandResult
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.CashCountIntent
import com.laffy.openpos.feature.shift.rules.RetryableIntentId
import com.laffy.openpos.feature.shift.rules.StartReconciliationIntent
import com.laffy.openpos.feature.shift.rules.calculateDenominationTotal
import com.laffy.openpos.feature.shift.rules.isValidShiftAmount
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import kotlinx.coroutines.launch

enum class CashCountMode { START_RECONCILIATION, RECOUNT }

/**
 * Dialog for entering a physical cash drawer count either to start blind
 * reconciliation ([CashCountMode.START_RECONCILIATION]) or to submit a recount
 * during closing ([CashCountMode.RECOUNT]).
 */
@Composable
fun CashCountDialog(
    shiftId: String,
    mode: CashCountMode,
    store: ShiftStore,
    onDismiss: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val startIds = remember(shiftId) { RetryableIntentId<StartReconciliationIntent>(::newRequestId) }
    val recountIds = remember(shiftId) { RetryableIntentId<CashCountIntent>(::newRequestId) }
    val nextAttemptNumber = remember(shiftId, mode) {
        val counts = store.state.value.shift?.reconciliation?.cashCounts.orEmpty()
        (counts.lastOrNull()?.sequence ?: counts.size.coerceAtLeast(1)) + 1
    }

    var inputMode by remember(shiftId, mode) { mutableStateOf(CashInputMode.DENOMINATION) }
    var directAmountVnd by remember(shiftId, mode) { mutableLongStateOf(0L) }
    var counts by remember(shiftId, mode) { mutableStateOf<Map<Long, Int>>(emptyMap()) }
    var submitting by remember(shiftId, mode) { mutableStateOf(false) }
    var errorRes by remember(shiftId, mode) { mutableStateOf<Int?>(null) }
    var outcomeUnknown by remember(shiftId, mode) { mutableStateOf(false) }

    val totalVnd = when (inputMode) {
        CashInputMode.DENOMINATION -> calculateDenominationTotal(counts)
        CashInputMode.DIRECT -> directAmountVnd.coerceAtLeast(0L)
    }
    val canConfirm = !submitting && isValidShiftAmount(totalVnd, allowZero = true)

    val title = when (mode) {
        CashCountMode.START_RECONCILIATION -> stringResource(R.string.shift_start_reconciliation_title)
        CashCountMode.RECOUNT -> stringResource(R.string.shift_closing_cash_recount_title, nextAttemptNumber)
    }
    val confirmLabel = when {
        outcomeUnknown -> stringResource(R.string.shift_retry)
        mode == CashCountMode.START_RECONCILIATION ->
            stringResource(R.string.shift_start_reconciliation_confirm)
        else -> stringResource(R.string.shift_closing_cash_recount_confirm)
    }

    fun clearError() {
        errorRes = null
        outcomeUnknown = false
    }

    fun submit() {
        if (!canConfirm) return
        val amount = totalVnd
        submitting = true
        clearError()
        scope.launch {
            val result: ShiftCommandResult<*> = when (mode) {
                CashCountMode.START_RECONCILIATION -> {
                    val requestId = startIds.idFor(StartReconciliationIntent(shiftId, amount))
                    store.startReconciliation(shiftId, amount, requestId)
                }
                CashCountMode.RECOUNT -> {
                    val requestId = recountIds.idFor(CashCountIntent(shiftId, amount))
                    store.recordCashCount(shiftId, amount, requestId)
                }
            }
            when (result) {
                is ShiftCommandResult.Success -> {
                    when (mode) {
                        CashCountMode.START_RECONCILIATION -> startIds.reset()
                        CashCountMode.RECOUNT -> recountIds.reset()
                    }
                    submitting = false
                    onDismiss()
                }
                is ShiftCommandResult.Failure -> {
                    submitting = false
                    val isUnknown = result.error?.isOutcomeUnknown == true
                    outcomeUnknown = isUnknown
                    errorRes = if (isUnknown) R.string.shift_unknown_outcome else result.messageRes
                }
            }
        }
    }

    PosInTreeDialog(
        onDismiss = onDismiss,
        dismissEnabled = !submitting,
        maxWidth = 820.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = title,
                onClose = onDismiss,
                closeEnabled = !submitting,
            )
            HorizontalDivider()

            val currentError = errorRes
            if (currentError != null) {
                PosNoticeBanner(
                    text = stringResource(currentError),
                    tone = if (outcomeUnknown) PosNoticeTone.Warning else PosNoticeTone.Error,
                    showWarningIcon = true,
                    modifier = Modifier.padding(
                        start = PosSpacing.xl,
                        end = PosSpacing.xl,
                        top = PosSpacing.md,
                    ),
                )
            }

            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            ) {
                if (mode == CashCountMode.START_RECONCILIATION) {
                    PosNoticeBanner(
                        text = stringResource(R.string.shift_start_reconciliation_subtitle),
                        tone = PosNoticeTone.Info,
                    )
                }

                CashAmountEditor(
                    mode = inputMode,
                    onModeChange = { nextMode ->
                        inputMode = nextMode
                        clearError()
                    },
                    directAmountVnd = directAmountVnd,
                    onDirectAmountChange = { nextAmount ->
                        directAmountVnd = nextAmount
                        clearError()
                    },
                    counts = counts,
                    onCountsChange = { nextCounts ->
                        counts = nextCounts
                        clearError()
                    },
                    totalLabel = stringResource(R.string.shift_amount_total_label),
                    enabled = !submitting,
                )
            }

            PosDialogFooter(divider = true) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    OutlinedButton(
                        onClick = onDismiss,
                        enabled = !submitting,
                        modifier = Modifier
                            .widthIn(min = 112.dp)
                            .heightIn(min = 56.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.shift_cancel),
                            style = MaterialTheme.typography.titleMedium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }

                    PosPrimaryButton(
                        text = confirmLabel,
                        loadingText = stringResource(R.string.checkout_working),
                        onClick = ::submit,
                        enabled = canConfirm,
                        loading = submitting,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}
