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
import com.laffy.openpos.feature.shift.rules.GuidedCashCountState
import com.laffy.openpos.feature.shift.rules.GuidedCashMode
import com.laffy.openpos.feature.shift.rules.OpenShiftIntent
import com.laffy.openpos.feature.shift.rules.RetryableIntentId
import com.laffy.openpos.feature.shift.rules.effectiveCashCountTotal
import com.laffy.openpos.feature.shift.rules.isValidShiftAmount
import com.laffy.openpos.feature.shift.rules.switchGuidedCashMode
import com.laffy.openpos.feature.shift.rules.updateGuidedDenominationCounts
import com.laffy.openpos.feature.shift.rules.updateGuidedDirectAmount
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import kotlinx.coroutines.launch

private val OPEN_SHIFT_QUICK_PRESETS = listOf(0L, 500_000L, 1_000_000L, 2_000_000L)

/**
 * Dialog for opening a new sales shift by entering the opening cash float via
 * direct numeric entry or bill denomination counting.
 */
@Composable
fun OpenShiftDialog(
    store: ShiftStore,
    onDismiss: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val ids = remember { RetryableIntentId<OpenShiftIntent>(::newRequestId) }

    var cashState by remember {
        mutableStateOf(GuidedCashCountState(mode = GuidedCashMode.DIRECT))
    }
    var submitting by remember { mutableStateOf(false) }
    var errorRes by remember { mutableStateOf<Int?>(null) }
    var outcomeUnknown by remember { mutableStateOf(false) }

    val totalVnd = effectiveCashCountTotal(cashState)
    val canConfirm = !submitting && isValidShiftAmount(totalVnd, allowZero = true)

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
            val requestId = ids.idFor(OpenShiftIntent(amount))
            when (val result = store.openShift(amount, requestId)) {
                is ShiftCommandResult.Success -> {
                    ids.reset()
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
                title = stringResource(R.string.shift_open_title),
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
                CashAmountEditor(
                    mode = if (cashState.mode == GuidedCashMode.DIRECT) {
                        CashInputMode.DIRECT
                    } else {
                        CashInputMode.DENOMINATION
                    },
                    onModeChange = { nextMode ->
                        val targetMode = if (nextMode == CashInputMode.DIRECT) {
                            GuidedCashMode.DIRECT
                        } else {
                            GuidedCashMode.DENOMINATION
                        }
                        cashState = switchGuidedCashMode(cashState, targetMode)
                        clearError()
                    },
                    directAmountVnd = cashState.directAmountVnd,
                    onDirectAmountChange = { nextAmount ->
                        cashState = updateGuidedDirectAmount(cashState, nextAmount)
                        clearError()
                    },
                    counts = cashState.counts,
                    onCountsChange = { nextCounts ->
                        cashState = updateGuidedDenominationCounts(cashState, nextCounts)
                        clearError()
                    },
                    totalLabel = stringResource(R.string.shift_open_float_label),
                    enabled = !submitting,
                    quickPresets = OPEN_SHIFT_QUICK_PRESETS,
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
                        text = stringResource(
                            if (outcomeUnknown) R.string.shift_retry else R.string.shift_open_confirm,
                        ),
                        loadingText = stringResource(R.string.shift_opening),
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
