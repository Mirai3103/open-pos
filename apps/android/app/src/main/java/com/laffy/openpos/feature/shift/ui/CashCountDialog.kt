package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.command.newRequestId
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.shift.ShiftCommandResult
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.CashCountIntent
import com.laffy.openpos.feature.shift.rules.ExpectedCashDiffTone
import com.laffy.openpos.feature.shift.rules.GuidedCashMode
import com.laffy.openpos.feature.shift.rules.RetryableIntentId
import com.laffy.openpos.feature.shift.rules.StartReconciliationIntent
import com.laffy.openpos.feature.shift.rules.applyCashGuidedChange
import com.laffy.openpos.feature.shift.rules.computeExpectedCashDiff
import com.laffy.openpos.feature.shift.rules.effectiveCashCountTotal
import com.laffy.openpos.feature.shift.rules.initialGuidedCashCountState
import com.laffy.openpos.feature.shift.rules.isValidShiftAmount
import com.laffy.openpos.feature.shift.rules.quickFillExpectedCash
import com.laffy.openpos.feature.shift.rules.switchGuidedCashMode
import com.laffy.openpos.feature.shift.rules.updateGuidedDenominationCounts
import com.laffy.openpos.feature.shift.rules.updateGuidedDirectAmount
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall
import kotlinx.coroutines.launch

enum class CashCountMode { START_RECONCILIATION, RECOUNT }

/**
 * Dialog for entering a physical cash drawer count either to start reconciliation
 * ([CashCountMode.START_RECONCILIATION]) or to submit a recount during closing
 * ([CashCountMode.RECOUNT]). When [guided] is `true` and [expectedCashVnd] is
 * provided, shows the system expected drawer balance, quick-fill action, and a live
 * discrepancy strip.
 */
@Composable
fun CashCountDialog(
    shiftId: String,
    mode: CashCountMode,
    store: ShiftStore,
    onDismiss: () -> Unit,
    guided: Boolean = false,
    expectedCashVnd: Long? = null,
) {
    val scope = rememberCoroutineScope()
    val startIds = remember(shiftId) { RetryableIntentId<StartReconciliationIntent>(::newRequestId) }
    val recountIds = remember(shiftId) { RetryableIntentId<CashCountIntent>(::newRequestId) }
    val nextAttemptNumber = remember(shiftId, mode) {
        val counts = store.state.value.shift?.reconciliation?.cashCounts.orEmpty()
        (counts.lastOrNull()?.sequence ?: counts.size.coerceAtLeast(1)) + 1
    }

    val guidedExpectedCash = expectedCashVnd
    val showGuided = guided && guidedExpectedCash != null

    var cashState by remember(shiftId, mode) {
        mutableStateOf(initialGuidedCashCountState(showGuided))
    }
    var submitting by remember(shiftId, mode) { mutableStateOf(false) }
    var errorRes by remember(shiftId, mode) { mutableStateOf<Int?>(null) }
    var outcomeUnknown by remember(shiftId, mode) { mutableStateOf(false) }

    LaunchedEffect(showGuided) {
        cashState = applyCashGuidedChange(cashState, showGuided)
    }

    val totalVnd = effectiveCashCountTotal(cashState)
    val canConfirm = !submitting && isValidShiftAmount(totalVnd, allowZero = true)

    val title = when (mode) {
        CashCountMode.START_RECONCILIATION -> stringResource(
            if (showGuided) {
                R.string.shift_start_reconciliation_guided_title
            } else {
                R.string.shift_start_reconciliation_title
            },
        )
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

                if (showGuided) {
                    GuidedExpectedCashBanner(
                        expectedCashVnd = guidedExpectedCash,
                        enabled = !submitting,
                        onFillClick = {
                            cashState = quickFillExpectedCash(cashState, guidedExpectedCash)
                            clearError()
                        },
                    )
                }

                CashAmountEditor(
                    mode = cashState.mode.toUiMode(),
                    onModeChange = { nextMode ->
                        cashState = switchGuidedCashMode(cashState, nextMode.toGuidedMode())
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
                    totalLabel = stringResource(R.string.shift_amount_total_label),
                    enabled = !submitting,
                    showTotalBanner = !(showGuided && cashState.mode == GuidedCashMode.DIRECT),
                )
            }

            PosDialogFooter(divider = true) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (showGuided) {
                        GuidedCashDiffStrip(
                            countedVnd = totalVnd,
                            expectedCashVnd = guidedExpectedCash,
                        )
                    }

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
}

@Composable
private fun GuidedExpectedCashBanner(
    expectedCashVnd: Long,
    enabled: Boolean,
    onFillClick: () -> Unit,
) {
    val compact = rememberCompactWidth()
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.primaryContainer,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (compact) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(R.string.shift_guided_expected_cash_label),
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.85f),
                    )
                    Text(
                        text = formatVnd(expectedCashVnd),
                        style = MaterialTheme.typography.monoTitleMedium,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                        maxLines = 2,
                    )
                }

                GuidedFillCashButton(
                    enabled = enabled,
                    onFillClick = onFillClick,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        } else {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        text = stringResource(R.string.shift_guided_expected_cash_label),
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.85f),
                    )
                    Text(
                        text = formatVnd(expectedCashVnd),
                        style = MaterialTheme.typography.monoTitleMedium,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }

                GuidedFillCashButton(
                    enabled = enabled,
                    onFillClick = onFillClick,
                )
            }
        }
    }
}

@Composable
private fun GuidedFillCashButton(
    enabled: Boolean,
    onFillClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OutlinedButton(
        onClick = onFillClick,
        enabled = enabled,
        colors = ButtonDefaults.outlinedButtonColors(
            contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
        ),
        border = BorderStroke(
            1.dp,
            MaterialTheme.colorScheme.primary.copy(alpha = 0.5f),
        ),
        modifier = modifier.heightIn(min = PosSpacing.touchTarget),
    ) {
        Text(
            text = stringResource(R.string.shift_guided_fill_cash),
            style = MaterialTheme.typography.labelLarge,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun GuidedCashDiffStrip(
    countedVnd: Long,
    expectedCashVnd: Long,
) {
    val diff = computeExpectedCashDiff(countedVnd, expectedCashVnd)
    val (containerColor, contentColor, label) = when (diff.tone) {
        ExpectedCashDiffTone.MATCH -> Triple(
            PosTheme.status.successContainer,
            PosTheme.status.onSuccessContainer,
            stringResource(R.string.shift_guided_diff_match),
        )
        ExpectedCashDiffTone.OVER -> Triple(
            PosTheme.status.warningContainer,
            PosTheme.status.onWarningContainer,
            stringResource(R.string.shift_guided_diff_over, formatVnd(diff.differenceVnd)),
        )
        ExpectedCashDiffTone.SHORT -> Triple(
            PosTheme.status.warningContainer,
            PosTheme.status.onWarningContainer,
            stringResource(R.string.shift_guided_diff_short, formatVnd(-diff.differenceVnd)),
        )
    }
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = containerColor,
        contentColor = contentColor,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.monoTitleSmall,
            color = contentColor,
            modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        )
    }
}

private fun GuidedCashMode.toUiMode(): CashInputMode = when (this) {
    GuidedCashMode.DENOMINATION -> CashInputMode.DENOMINATION
    GuidedCashMode.DIRECT -> CashInputMode.DIRECT
}

private fun CashInputMode.toGuidedMode(): GuidedCashMode = when (this) {
    CashInputMode.DENOMINATION -> GuidedCashMode.DENOMINATION
    CashInputMode.DIRECT -> GuidedCashMode.DIRECT
}
