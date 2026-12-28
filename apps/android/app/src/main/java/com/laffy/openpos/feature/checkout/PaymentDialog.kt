package com.laffy.openpos.feature.checkout

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.sales.rules.appendTenderKey
import com.laffy.openpos.feature.sales.rules.changeDue
import com.laffy.openpos.feature.sales.rules.isTenderSufficient
import com.laffy.openpos.feature.sales.rules.suggestTenders
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosNumericKeypad
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoDisplayLarge
import com.laffy.openpos.ui.theme.monoHeadlineLarge
import com.laffy.openpos.ui.theme.monoHeadlineSmall
import com.laffy.openpos.ui.theme.monoTitleSmall

@Composable
fun PaymentDialog(
    state: CheckoutState,
    onSetTender: (Long) -> Unit,
    onConfirm: () -> Unit,
    onResubmit: () -> Unit,
    onClose: () -> Unit,
    onNextCustomer: () -> Unit,
) {
    if (state is CheckoutState.Closed) return

    val canDismiss = when (state) {
        is CheckoutState.Collecting -> !state.working && !state.outcomeUnknown
        is CheckoutState.Paid -> state.submit != SubmitStatus.SENDING
        CheckoutState.Closed -> true
    }
    val dismissOnOutsideClick = state is CheckoutState.Collecting && canDismiss

    PosModalDialog(
        onDismiss = { if (canDismiss) onClose() },
        dismissOnBackPress = canDismiss,
        dismissOnClickOutside = dismissOnOutsideClick,
        maxWidth = if (state is CheckoutState.Collecting && state.totalVnd > 0L) 820.dp else 560.dp,
        maxHeight = 720.dp,
    ) {
        when (state) {
            is CheckoutState.Collecting -> CollectingContent(
                state = state,
                onSetTender = onSetTender,
                onConfirm = onConfirm,
                onClose = onClose,
            )

            is CheckoutState.Paid -> PaidContent(
                state = state,
                onResubmit = onResubmit,
                onClose = onClose,
                onNextCustomer = onNextCustomer,
            )

            CheckoutState.Closed -> Unit
        }
    }
}

@Composable
private fun CollectingContent(
    state: CheckoutState.Collecting,
    onSetTender: (Long) -> Unit,
    onConfirm: () -> Unit,
    onClose: () -> Unit,
) {
    val editable = !state.working && !state.outcomeUnknown
    val isZeroBill = state.totalVnd == 0L
    val changeVnd = changeDue(state.tenderedVnd, state.totalVnd)
    val confirmEnabled = when {
        state.working -> false
        state.outcomeUnknown -> true
        isZeroBill -> true
        else -> isTenderSufficient(state.tenderedVnd, state.totalVnd)
    }
    val confirmLabel = when {
        state.outcomeUnknown -> stringResource(R.string.checkout_retry)
        isZeroBill -> stringResource(R.string.checkout_confirm_zero)
        else -> stringResource(R.string.checkout_confirm_paid, formatVnd(state.totalVnd))
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        PosDialogHeader(
            title = stringResource(R.string.checkout_title),
            onClose = onClose,
            closeEnabled = editable,
            closeContentDescription = stringResource(R.string.picker_close),
        )
        HorizontalDivider()

        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            modifier = Modifier
                .weight(1f, fill = false)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
        ) {
            if (isZeroBill) {
                Text(
                    text = stringResource(R.string.checkout_zero_bill),
                    style = MaterialTheme.typography.titleLarge,
                    color = MaterialTheme.colorScheme.onSurface,
                    textAlign = TextAlign.Center,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = PosSpacing.xl),
                )
            } else {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.xl),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.weight(1f),
                    ) {
                        PosSummaryRow(
                            label = stringResource(R.string.checkout_total_label),
                            value = formatVnd(state.totalVnd),
                            labelStyle = MaterialTheme.typography.titleMedium,
                            valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                        )
                        PosSummaryRow(
                            label = stringResource(R.string.checkout_tendered_label),
                            value = formatVnd(state.tenderedVnd),
                            labelStyle = MaterialTheme.typography.titleMedium,
                            valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                        )
                        HorizontalDivider()
                        PosSummaryRow(
                            label = stringResource(R.string.checkout_change_label),
                            value = formatVnd(changeVnd),
                            labelStyle = MaterialTheme.typography.titleMedium,
                            labelColor = MaterialTheme.colorScheme.onSurface,
                            valueStyle = MaterialTheme.typography.monoHeadlineLarge,
                            valueColor = PosTheme.status.onSuccessContainer,
                        )

                        Spacer(modifier = Modifier.heightIn(min = PosSpacing.xs))
                        Text(
                            text = stringResource(R.string.checkout_quick_tenders),
                            style = MaterialTheme.typography.titleSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        QuickTenderGrid(
                            suggestions = suggestTenders(state.totalVnd),
                            selectedVnd = state.tenderedVnd,
                            enabled = editable,
                            onSelect = onSetTender,
                        )
                    }

                    PosNumericKeypad(
                        onDigit = { digit -> onSetTender(appendTenderKey(state.tenderedVnd, digit.toString())) },
                        onBottomLeft = { onSetTender(appendTenderKey(state.tenderedVnd, "000")) },
                        onBackspace = { onSetTender(appendTenderKey(state.tenderedVnd, "back")) },
                        bottomLeftLabel = "000",
                        backspaceContentDescription = stringResource(R.string.checkout_key_backspace),
                        digitsEnabled = editable,
                        keyHeight = 68.dp,
                        keySpacing = PosSpacing.sm,
                        modifier = Modifier.weight(1f),
                    )
                }
            }

            if (state.outcomeUnknown) {
                PosNoticeBanner(
                    text = stringResource(R.string.checkout_unknown_outcome),
                    tone = PosNoticeTone.Error,
                    showWarningIcon = true,
                )
            } else if (state.message != null) {
                PosNoticeBanner(
                    text = stringResource(state.message),
                    tone = PosNoticeTone.Error,
                    showWarningIcon = true,
                )
            }
        }

        PosDialogFooter(divider = true) {
            PosPrimaryButton(
                text = confirmLabel,
                loadingText = stringResource(R.string.checkout_working),
                onClick = onConfirm,
                enabled = confirmEnabled,
                loading = state.working,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun PaidContent(
    state: CheckoutState.Paid,
    onResubmit: () -> Unit,
    onClose: () -> Unit,
    onNextCustomer: () -> Unit,
) {
    val isZeroBill = state.appliedVnd == 0L
    val isSending = state.submit == SubmitStatus.SENDING

    Column(modifier = Modifier.fillMaxWidth()) {
        PosDialogHeader(
            title = stringResource(
                if (isZeroBill) R.string.checkout_paid_zero_title else R.string.checkout_paid_title,
            ),
            onClose = onClose,
            closeEnabled = !isSending,
            closeContentDescription = stringResource(R.string.picker_close),
        )
        HorizontalDivider()
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .weight(1f, fill = false)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.xl),
        ) {
            Text(
                text = stringResource(R.string.checkout_change_label),
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = formatVnd(state.changeVnd),
                style = MaterialTheme.typography.monoDisplayLarge,
                color = PosTheme.status.onSuccessContainer,
                textAlign = TextAlign.Center,
            )
            Text(
                text = if (isZeroBill) {
                    stringResource(R.string.checkout_zero_bill)
                } else {
                    stringResource(R.string.checkout_paid_applied, formatVnd(state.appliedVnd))
                },
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            Spacer(modifier = Modifier.heightIn(min = PosSpacing.xs))

            when (state.submit) {
                SubmitStatus.SENDING -> {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    ) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(20.dp),
                            strokeWidth = 2.dp,
                        )
                        Text(
                            text = stringResource(R.string.checkout_submitting),
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }

                SubmitStatus.SENT -> {
                    PosNoticeBanner(
                        text = stringResource(R.string.checkout_submitted),
                        tone = PosNoticeTone.Success,
                    )
                }

                SubmitStatus.FAILED -> {
                    PosNoticeBanner(
                        title = stringResource(R.string.checkout_submit_failed),
                        body = state.submitError?.let { stringResource(it) },
                        tone = PosNoticeTone.Error,
                        action = {
                            OutlinedButton(
                                onClick = onResubmit,
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                Text(stringResource(R.string.checkout_resubmit))
                            }
                        },
                    )
                }
            }
        }

        PosDialogFooter(divider = true) {
            PosPrimaryButton(
                text = stringResource(R.string.checkout_next_customer),
                onClick = onNextCustomer,
                enabled = !isSending,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun QuickTenderGrid(
    suggestions: List<Long>,
    selectedVnd: Long,
    enabled: Boolean,
    onSelect: (Long) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
        suggestions.chunked(2).forEach { rowAmounts ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                rowAmounts.forEach { amount ->
                    PosChoiceTile(
                        selected = selectedVnd == amount,
                        enabled = enabled,
                        role = Role.RadioButton,
                        minHeight = 52.dp,
                        onClick = { onSelect(amount) },
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = formatVnd(amount),
                            style = MaterialTheme.typography.monoTitleSmall,
                            maxLines = 1,
                        )
                    }
                }
                if (rowAmounts.size == 1) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}
