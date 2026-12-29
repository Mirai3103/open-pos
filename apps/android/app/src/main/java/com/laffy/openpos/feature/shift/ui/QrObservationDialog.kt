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
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.command.newRequestId
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.shift.ShiftCommandResult
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.QrObservationIntent
import com.laffy.openpos.feature.shift.rules.RetryableIntentId
import com.laffy.openpos.feature.shift.rules.appendShiftAmountDigit
import com.laffy.openpos.feature.shift.rules.appendTripleZero
import com.laffy.openpos.feature.shift.rules.clampGuidedAmount
import com.laffy.openpos.feature.shift.rules.isValidShiftAmount
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosNumericKeypad
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoHeadlineSmall
import kotlinx.coroutines.launch

private enum class QrObservationField { RECEIVED, REFUNDED }

/**
 * Dialog for recording observed VietQR totals (received and refunded) from the
 * store's banking app during shift reconciliation. When [guided] is `true` and
 * [expectedReceivedVnd] / [expectedRefundedVnd] are provided, shows expected hints
 * and a quick-fill action.
 *
 * Local amount fields are initialized once per [shiftId] on open so background
 * polling refreshes never overwrite digits the cashier is typing.
 */
@Composable
fun QrObservationDialog(
    shiftId: String,
    initialReceivedVnd: Long,
    initialRefundedVnd: Long,
    store: ShiftStore,
    onDismiss: () -> Unit,
    guided: Boolean = false,
    expectedReceivedVnd: Long? = null,
    expectedRefundedVnd: Long? = null,
) {
    val scope = rememberCoroutineScope()
    val ids = remember(shiftId) { RetryableIntentId<QrObservationIntent>(::newRequestId) }
    val nextAttemptNumber = remember(shiftId) {
        val observations = store.state.value.shift?.reconciliation?.qrObservations.orEmpty()
        (observations.lastOrNull()?.sequence ?: observations.size) + 1
    }

    val guidedExpectedReceived = expectedReceivedVnd
    val guidedExpectedRefunded = expectedRefundedVnd
    val showGuided = guided && guidedExpectedReceived != null && guidedExpectedRefunded != null

    var receivedVnd by remember(shiftId) {
        mutableLongStateOf(clampGuidedAmount(initialReceivedVnd))
    }
    var refundedVnd by remember(shiftId) {
        mutableLongStateOf(clampGuidedAmount(initialRefundedVnd))
    }
    var activeField by remember(shiftId) { mutableStateOf(QrObservationField.RECEIVED) }
    var submitting by remember(shiftId) { mutableStateOf(false) }
    var errorRes by remember(shiftId) { mutableStateOf<Int?>(null) }
    var outcomeUnknown by remember(shiftId) { mutableStateOf(false) }

    val activeAmountVnd = when (activeField) {
        QrObservationField.RECEIVED -> receivedVnd
        QrObservationField.REFUNDED -> refundedVnd
    }
    val canConfirm = !submitting &&
        isValidShiftAmount(receivedVnd, allowZero = true) &&
        isValidShiftAmount(refundedVnd, allowZero = true)

    fun clearError() {
        errorRes = null
        outcomeUnknown = false
    }

    fun updateActiveAmount(nextValue: Long) {
        when (activeField) {
            QrObservationField.RECEIVED -> receivedVnd = nextValue
            QrObservationField.REFUNDED -> refundedVnd = nextValue
        }
        clearError()
    }

    fun submit() {
        if (!canConfirm) return
        val received = receivedVnd
        val refunded = refundedVnd
        submitting = true
        clearError()
        scope.launch {
            val requestId = ids.idFor(QrObservationIntent(shiftId, received, refunded))
            when (
                val result = store.recordQrObservation(
                    shiftId = shiftId,
                    observedReceivedVnd = received,
                    observedRefundedVnd = refunded,
                    requestId = requestId,
                )
            ) {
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
        maxWidth = 760.dp,
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            PosDialogHeader(
                title = stringResource(R.string.shift_closing_qr_dialog_title, nextAttemptNumber),
                onClose = onDismiss,
                closeEnabled = !submitting,
            )
            HorizontalDivider()

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.xl),
                verticalAlignment = Alignment.Top,
                modifier = Modifier
                    .weight(1f, fill = false)
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.xl, vertical = PosSpacing.lg),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .weight(1.1f)
                        .verticalScroll(rememberScrollState()),
                ) {
                    if (showGuided) {
                        GuidedQrHintBar(
                            enabled = !submitting,
                            onFillClick = {
                                receivedVnd = clampGuidedAmount(guidedExpectedReceived)
                                refundedVnd = clampGuidedAmount(guidedExpectedRefunded)
                                clearError()
                            },
                        )
                    }

                    QrAmountCard(
                        label = stringResource(R.string.shift_closing_qr_received_label),
                        amountVnd = receivedVnd,
                        expectedHintVnd = if (showGuided) guidedExpectedReceived else null,
                        selected = activeField == QrObservationField.RECEIVED,
                        enabled = !submitting,
                        onClick = { activeField = QrObservationField.RECEIVED },
                    )

                    QrAmountCard(
                        label = stringResource(R.string.shift_closing_qr_refunded_label),
                        amountVnd = refundedVnd,
                        expectedHintVnd = if (showGuided) guidedExpectedRefunded else null,
                        selected = activeField == QrObservationField.REFUNDED,
                        enabled = !submitting,
                        onClick = { activeField = QrObservationField.REFUNDED },
                    )

                    OutlinedButton(
                        onClick = { updateActiveAmount(0L) },
                        enabled = !submitting && activeAmountVnd > 0L,
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = PosSpacing.touchTarget),
                    ) {
                        Text(
                            text = stringResource(R.string.shift_amount_clear),
                            style = MaterialTheme.typography.titleSmall,
                            maxLines = 1,
                        )
                    }

                    val currentError = errorRes
                    if (currentError != null) {
                        PosNoticeBanner(
                            text = stringResource(currentError),
                            tone = if (outcomeUnknown) PosNoticeTone.Warning else PosNoticeTone.Error,
                            showWarningIcon = true,
                        )
                    }
                }

                PosNumericKeypad(
                    onDigit = { digit ->
                        updateActiveAmount(appendShiftAmountDigit(activeAmountVnd, digit))
                    },
                    onBottomLeft = {
                        updateActiveAmount(appendTripleZero(activeAmountVnd))
                    },
                    onBackspace = {
                        updateActiveAmount(activeAmountVnd / 10L)
                    },
                    bottomLeftLabel = "000",
                    backspaceContentDescription = stringResource(R.string.shift_amount_backspace),
                    digitsEnabled = !submitting,
                    bottomLeftEnabled = !submitting && activeAmountVnd > 0L,
                    backspaceEnabled = !submitting && activeAmountVnd > 0L,
                    keyHeight = 60.dp,
                    keySpacing = PosSpacing.sm,
                    modifier = Modifier.weight(0.95f),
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
                            if (outcomeUnknown) R.string.shift_retry else R.string.shift_closing_qr_confirm,
                        ),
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

@Composable
private fun GuidedQrHintBar(
    enabled: Boolean,
    onFillClick: () -> Unit,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.primaryContainer,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.sm),
        ) {
            Text(
                text = stringResource(R.string.shift_guided_qr_hint_bar),
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onPrimaryContainer,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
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
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(R.string.shift_guided_fill_qr),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun QrAmountCard(
    label: String,
    amountVnd: Long,
    expectedHintVnd: Long?,
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
) {
    PosChoiceTile(
        selected = selected,
        enabled = enabled,
        role = Role.RadioButton,
        minHeight = 84.dp,
        onClick = onClick,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = PosSpacing.xs),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelLarge,
                color = if (selected) {
                    LocalContentColor.current
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant
                },
            )
            Text(
                text = formatVnd(amountVnd),
                style = MaterialTheme.typography.monoHeadlineSmall,
                color = LocalContentColor.current,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (expectedHintVnd != null) {
                Text(
                    text = stringResource(
                        R.string.shift_guided_expected_inline,
                        formatVnd(expectedHintVnd),
                    ),
                    style = MaterialTheme.typography.monoBodySmall,
                    color = if (selected) {
                        LocalContentColor.current.copy(alpha = 0.8f)
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}
