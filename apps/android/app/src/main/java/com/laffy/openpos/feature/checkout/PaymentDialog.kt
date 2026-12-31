package com.laffy.openpos.feature.checkout

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.sales.rules.PaymentMethod
import com.laffy.openpos.feature.sales.rules.appendTenderKey
import com.laffy.openpos.feature.sales.rules.changeDue
import com.laffy.openpos.feature.sales.rules.isTenderSufficient
import com.laffy.openpos.feature.sales.rules.suggestTenders
import com.laffy.openpos.feature.vietqr.PaymentQr
import com.laffy.openpos.feature.vietqr.QR_CONFIRM_GUARD_MS
import com.laffy.openpos.feature.vietqr.QrAction
import com.laffy.openpos.feature.vietqr.VietQrCode
import com.laffy.openpos.feature.vietqr.decideQrAction
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosModalDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosNumericKeypad
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.components.PosSummaryRow
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoDisplayLarge
import com.laffy.openpos.ui.theme.monoHeadlineLarge
import com.laffy.openpos.ui.theme.monoHeadlineSmall
import com.laffy.openpos.ui.theme.monoTitleLarge
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall
import kotlinx.coroutines.delay

@Composable
fun PaymentDialog(
    state: CheckoutState,
    busy: Boolean,
    zeroPending: Boolean,
    onSetTender: (Long) -> Unit,
    onConfirm: () -> Unit,
    onResubmit: () -> Unit,
    onClose: () -> Unit,
    onNextCustomer: () -> Unit,
    onSelectMethod: (PaymentMethod) -> Unit = {},
    onPrepareQr: () -> Unit = {},
) {
    if (state is CheckoutState.Closed) return

    val canDismiss = when (state) {
        is CheckoutState.Collecting ->
            !busy && !state.outcomeUnknown && !zeroPending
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
                busy = busy,
                zeroPending = zeroPending,
                onSelectMethod = onSelectMethod,
                onSetTender = onSetTender,
                onPrepareQr = onPrepareQr,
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
    busy: Boolean,
    zeroPending: Boolean,
    onSelectMethod: (PaymentMethod) -> Unit,
    onSetTender: (Long) -> Unit,
    onPrepareQr: () -> Unit,
    onConfirm: () -> Unit,
    onClose: () -> Unit,
) {
    val compact = rememberCompactWidth()
    val editable = !busy && !state.outcomeUnknown && !zeroPending
    val isZeroBill = state.totalVnd == 0L
    val isQrTab = !isZeroBill && state.method == PaymentMethod.MANUAL_QR

    val readyQr = state.qr as? PaymentQr.Ready
    val readyPayload = if (isQrTab) readyQr?.payload else null
    var settledQrPayload by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(readyPayload) {
        settledQrPayload = null
        if (readyPayload != null) {
            delay(QR_CONFIRM_GUARD_MS)
            settledQrPayload = readyPayload
        }
    }
    val guarded = readyPayload != null && settledQrPayload != readyPayload
    val qrAction = decideQrAction(
        qr = state.qr,
        isCommitted = state.isCommitted,
        guarded = guarded,
    )

    val baseSubtitle = if (state.isDineIn) {
        val number = state.serviceNumber?.takeIf { it.isNotBlank() } ?: "—"
        stringResource(R.string.checkout_subtitle_dine_in, number)
    } else if (!state.serviceNumber.isNullOrBlank()) {
        stringResource(R.string.checkout_subtitle_takeaway, state.serviceNumber)
    } else {
        stringResource(R.string.checkout_subtitle_takeaway_plain)
    }
    val subtitle = if (state.isCommitted) {
        stringResource(R.string.checkout_subtitle_committed, baseSubtitle)
    } else {
        baseSubtitle
    }

    val changeVnd = changeDue(state.tenderedVnd, state.totalVnd)
    val showFooter = when {
        state.outcomeUnknown || isZeroBill || !isQrTab -> true
        else -> state.qr !is PaymentQr.Unconfigured
    }
    val confirmEnabled = when {
        busy -> false
        state.outcomeUnknown -> true
        isZeroBill -> true
        isQrTab -> qrAction == QrAction.PREPARE || qrAction == QrAction.CONFIRM
        else -> isTenderSufficient(state.tenderedVnd, state.totalVnd)
    }
    val confirmLabel = when {
        state.outcomeUnknown -> stringResource(R.string.checkout_retry)
        isZeroBill -> stringResource(R.string.checkout_confirm_zero)
        isQrTab && state.qr is PaymentQr.NeedsCommit -> stringResource(R.string.checkout_qr_prepare)
        isQrTab -> stringResource(R.string.checkout_qr_confirm)
        else -> stringResource(R.string.checkout_confirm_paid, formatVnd(state.totalVnd))
    }
    val handleConfirm = {
        when {
            state.outcomeUnknown || isZeroBill || !isQrTab -> onConfirm()
            qrAction == QrAction.PREPARE -> onPrepareQr()
            qrAction == QrAction.CONFIRM -> onConfirm()
        }
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        PosDialogHeader(
            title = stringResource(R.string.checkout_title_generic),
            subtitle = subtitle,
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
            if (!isZeroBill) {
                PaymentMethodSwitch(
                    selected = state.method,
                    enabled = editable,
                    onSelect = onSelectMethod,
                )
            }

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
            } else if (isQrTab) {
                VietQrTabContent(
                    state = state,
                )
            } else if (compact) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    CashSummary(
                        state = state,
                        changeVnd = changeVnd,
                        editable = editable,
                        onSetTender = onSetTender,
                        compact = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    CashKeypad(
                        state = state,
                        editable = editable,
                        onSetTender = onSetTender,
                        keyHeight = 56.dp,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            } else {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.xl),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    CashSummary(
                        state = state,
                        changeVnd = changeVnd,
                        editable = editable,
                        onSetTender = onSetTender,
                        compact = false,
                        modifier = Modifier.weight(1f),
                    )
                    CashKeypad(
                        state = state,
                        editable = editable,
                        onSetTender = onSetTender,
                        keyHeight = 68.dp,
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

        if (showFooter) {
            PosDialogFooter(divider = true) {
                PosPrimaryButton(
                    text = confirmLabel,
                    loadingText = stringResource(R.string.checkout_working),
                    onClick = handleConfirm,
                    enabled = confirmEnabled,
                    loading = busy,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Composable
private fun CashSummary(
    state: CheckoutState.Collecting,
    changeVnd: Long,
    editable: Boolean,
    onSetTender: (Long) -> Unit,
    compact: Boolean,
    modifier: Modifier = Modifier,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = modifier,
    ) {
        if (compact) {
            CompactSummaryRow(
                label = stringResource(R.string.checkout_total_label),
                value = formatVnd(state.totalVnd),
                valueStyle = MaterialTheme.typography.monoHeadlineSmall,
            )
            CompactSummaryRow(
                label = stringResource(R.string.checkout_tendered_label),
                value = formatVnd(state.tenderedVnd),
                valueStyle = MaterialTheme.typography.monoHeadlineSmall,
            )
            HorizontalDivider()
            CompactSummaryRow(
                label = stringResource(R.string.checkout_change_label),
                value = formatVnd(changeVnd),
                labelColor = MaterialTheme.colorScheme.onSurface,
                valueStyle = MaterialTheme.typography.monoHeadlineLarge,
                valueColor = PosTheme.status.onSuccessContainer,
            )
        } else {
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
        }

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
            compact = compact,
        )
    }
}

@Composable
private fun CompactSummaryRow(
    label: String,
    value: String,
    valueStyle: TextStyle,
    labelColor: Color = MaterialTheme.colorScheme.onSurfaceVariant,
    valueColor: Color = MaterialTheme.colorScheme.onSurface,
) {
    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
        Text(
            text = label,
            style = MaterialTheme.typography.titleSmall,
            color = labelColor,
        )
        Text(
            text = value,
            style = valueStyle,
            color = valueColor,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
private fun CashKeypad(
    state: CheckoutState.Collecting,
    editable: Boolean,
    onSetTender: (Long) -> Unit,
    keyHeight: Dp,
    modifier: Modifier = Modifier,
) {
    PosNumericKeypad(
        onDigit = { digit -> onSetTender(appendTenderKey(state.tenderedVnd, digit.toString())) },
        onBottomLeft = { onSetTender(appendTenderKey(state.tenderedVnd, "000")) },
        onBackspace = { onSetTender(appendTenderKey(state.tenderedVnd, "back")) },
        bottomLeftLabel = "000",
        backspaceContentDescription = stringResource(R.string.checkout_key_backspace),
        digitsEnabled = editable,
        keyHeight = keyHeight,
        keySpacing = PosSpacing.sm,
        modifier = modifier,
    )
}

@Composable
private fun PaymentMethodSwitch(
    selected: PaymentMethod,
    enabled: Boolean,
    onSelect: (PaymentMethod) -> Unit,
) {
    Row(
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier.fillMaxWidth(),
    ) {
        MethodSegmentTile(
            label = stringResource(R.string.payment_method_cash),
            selected = selected == PaymentMethod.CASH,
            enabled = enabled,
            onClick = { onSelect(PaymentMethod.CASH) },
            modifier = Modifier.weight(1f),
        )
        MethodSegmentTile(
            label = stringResource(R.string.payment_method_vietqr),
            selected = selected == PaymentMethod.MANUAL_QR,
            enabled = enabled,
            onClick = { onSelect(PaymentMethod.MANUAL_QR) },
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
private fun MethodSegmentTile(
    label: String,
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    PosChoiceTile(
        selected = selected,
        enabled = enabled,
        role = Role.RadioButton,
        minHeight = PosSpacing.touchTarget,
        onClick = onClick,
        modifier = modifier,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.titleSmall,
            color = if (!enabled && !selected) {
                PosTheme.state.disabledContent
            } else {
                MaterialTheme.colorScheme.let { if (selected) it.onPrimary else it.onSurface }
            },
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun VietQrTabContent(
    state: CheckoutState.Collecting,
) {
    val compact = rememberCompactWidth()
    when (val qr = state.qr) {
        PaymentQr.Unconfigured -> {
            PosNoticeBanner(
                title = stringResource(R.string.checkout_qr_unconfigured_title),
                body = stringResource(R.string.checkout_qr_unconfigured_body),
                tone = PosNoticeTone.Warning,
                showWarningIcon = true,
            )
        }

        PaymentQr.NeedsCommit -> {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                horizontalAlignment = Alignment.CenterHorizontally,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = PosSpacing.xl),
            ) {
                PosSummaryRow(
                    label = stringResource(R.string.checkout_total_label),
                    value = formatVnd(state.totalVnd),
                    labelStyle = MaterialTheme.typography.titleMedium,
                    valueStyle = MaterialTheme.typography.monoHeadlineSmall,
                )
                Text(
                    text = stringResource(R.string.checkout_qr_needs_commit_body),
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                )
            }
        }

        is PaymentQr.Ready -> {
            val orderLabel = when {
                !state.tableLabel.isNullOrBlank() -> state.tableLabel
                !state.serviceNumber.isNullOrBlank() ->
                    stringResource(R.string.pending_order_number, state.serviceNumber)
                else -> null
            }
            if (compact) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    VietQrCode(
                        payload = qr.payload,
                        size = 200.dp,
                    )
                    QrTransferInfo(
                        state = state,
                        qr = qr,
                        orderLabel = orderLabel,
                        compact = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            } else {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.xl),
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    VietQrCode(
                        payload = qr.payload,
                        size = 220.dp,
                    )
                    QrTransferInfo(
                        state = state,
                        qr = qr,
                        orderLabel = orderLabel,
                        compact = false,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}

/**
 * Transfer amount, bank and content beneath the VietQR code. On compact width the
 * amount stacks above its value so money wraps instead of clipping.
 */
@Composable
private fun QrTransferInfo(
    state: CheckoutState.Collecting,
    qr: PaymentQr.Ready,
    orderLabel: String?,
    compact: Boolean,
    modifier: Modifier = Modifier,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = modifier,
    ) {
        if (compact) {
            Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                Text(
                    text = stringResource(R.string.checkout_total_label),
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = formatVnd(qr.amountVnd),
                    style = MaterialTheme.typography.monoHeadlineLarge,
                    color = MaterialTheme.colorScheme.onSurface,
                )
            }
        } else {
            PosSummaryRow(
                label = stringResource(R.string.checkout_total_label),
                value = formatVnd(qr.amountVnd),
                labelStyle = MaterialTheme.typography.titleMedium,
                valueStyle = MaterialTheme.typography.monoHeadlineLarge,
            )
        }
        if (orderLabel != null) {
            Text(
                text = orderLabel,
                style = if (!state.tableLabel.isNullOrBlank()) {
                    MaterialTheme.typography.titleMedium
                } else {
                    MaterialTheme.typography.monoTitleMedium
                },
                color = MaterialTheme.colorScheme.onSurface,
            )
        }
        HorizontalDivider()
        if (qr.bankShortName.isNotBlank()) {
            Text(
                text = qr.bankShortName,
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Text(
            text = qr.accountNumber,
            style = MaterialTheme.typography.monoTitleMedium,
            color = MaterialTheme.colorScheme.onSurface,
        )
        if (qr.accountName.isNotBlank()) {
            Text(
                text = qr.accountName,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Surface(
            shape = MaterialTheme.shapes.medium,
            color = MaterialTheme.colorScheme.secondaryContainer,
            contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = PosSpacing.xs),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                modifier = Modifier.padding(
                    horizontal = PosSpacing.md,
                    vertical = PosSpacing.sm,
                ),
            ) {
                Text(
                    text = stringResource(R.string.checkout_qr_transfer_content),
                    style = MaterialTheme.typography.labelMedium,
                )
                Text(
                    text = qr.reference,
                    style = MaterialTheme.typography.monoTitleLarge,
                )
            }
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
    val compact = rememberCompactWidth()
    val isZeroBill = state.appliedVnd == 0L
    val isQr = !isZeroBill && state.method == PaymentMethod.MANUAL_QR
    val isSending = state.submit == SubmitStatus.SENDING
    val amountStyle = if (compact) {
        MaterialTheme.typography.monoHeadlineLarge
    } else {
        MaterialTheme.typography.monoDisplayLarge
    }
    val headerTitleRes = when {
        isZeroBill -> R.string.checkout_paid_zero_title
        isQr -> R.string.checkout_qr_paid_title
        else -> R.string.checkout_paid_title
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        PosDialogHeader(
            title = stringResource(headerTitleRes),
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
            when {
                isZeroBill -> {
                    Text(
                        text = formatVnd(0L),
                        style = amountStyle,
                        color = PosTheme.status.onSuccessContainer,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Text(
                        text = stringResource(R.string.checkout_zero_bill),
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                isQr -> {
                    Text(
                        text = formatVnd(state.appliedVnd),
                        style = amountStyle,
                        color = PosTheme.status.onSuccessContainer,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                else -> {
                    Text(
                        text = stringResource(R.string.checkout_change_label),
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Text(
                        text = formatVnd(state.changeVnd),
                        style = amountStyle,
                        color = PosTheme.status.onSuccessContainer,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Text(
                        text = stringResource(R.string.checkout_paid_applied, formatVnd(state.appliedVnd)),
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }

            if (state.submit != null) {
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
        }

        PosDialogFooter(divider = true) {
            PosPrimaryButton(
                text = stringResource(
                    if (state.isDineIn) R.string.checkout_done else R.string.checkout_next_customer,
                ),
                onClick = if (state.isDineIn) onClose else onNextCustomer,
                enabled = !isSending,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun QuickTenderGrid(
    suggestions: List<Long>,
    selectedVnd: Long,
    enabled: Boolean,
    onSelect: (Long) -> Unit,
    compact: Boolean = false,
) {
    if (compact) {
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            suggestions.forEach { amount ->
                QuickTenderTile(
                    amount = amount,
                    selected = selectedVnd == amount,
                    enabled = enabled,
                    onSelect = onSelect,
                )
            }
        }
        return
    }
    Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
        suggestions.chunked(2).forEach { rowAmounts ->
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                rowAmounts.forEach { amount ->
                    QuickTenderTile(
                        amount = amount,
                        selected = selectedVnd == amount,
                        enabled = enabled,
                        onSelect = onSelect,
                        modifier = Modifier.weight(1f),
                    )
                }
                if (rowAmounts.size == 1) {
                    Spacer(modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun QuickTenderTile(
    amount: Long,
    selected: Boolean,
    enabled: Boolean,
    onSelect: (Long) -> Unit,
    modifier: Modifier = Modifier,
) {
    PosChoiceTile(
        selected = selected,
        enabled = enabled,
        role = Role.RadioButton,
        minHeight = 52.dp,
        onClick = { onSelect(amount) },
        modifier = modifier,
    ) {
        Text(
            text = formatVnd(amount),
            style = MaterialTheme.typography.monoTitleSmall,
            maxLines = 1,
        )
    }
}
