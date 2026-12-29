package com.laffy.openpos.feature.shift.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.command.newRequestId
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.shift.ShiftCommandResult
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.CashMovementIntent
import com.laffy.openpos.feature.shift.rules.CashMovementMethod
import com.laffy.openpos.feature.shift.rules.CashMovementReason
import com.laffy.openpos.feature.shift.rules.CashMovementValidationError
import com.laffy.openpos.feature.shift.rules.MAX_SHIFT_NOTE_LENGTH
import com.laffy.openpos.feature.shift.rules.RetryableIntentId
import com.laffy.openpos.feature.shift.rules.appendShiftAmountDigit
import com.laffy.openpos.feature.shift.rules.appendTripleZero
import com.laffy.openpos.feature.shift.rules.codePointLength
import com.laffy.openpos.feature.shift.rules.defaultReasonForCashMovementMethod
import com.laffy.openpos.feature.shift.rules.normalizeShiftNote
import com.laffy.openpos.feature.shift.rules.reasonsForCashMovementMethod
import com.laffy.openpos.feature.shift.rules.validateCashMovementInput
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosNumericKeypad
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.monoHeadlineLarge
import com.laffy.openpos.ui.theme.monoLabelSmall
import com.laffy.openpos.ui.theme.monoTitleSmall

private val CASH_MOVEMENT_QUICK_AMOUNTS = listOf(50_000L, 100_000L, 200_000L, 500_000L)
private const val ERROR_MANAGER_APPROVAL_UNAVAILABLE = "MANAGER_APPROVAL_UNAVAILABLE"

/**
 * Dialog for recording mid-shift cash drawer pay-in or pay-out movements.
 * Validates inputs locally, then overlays [ManagerApprovalDialog] to authorize
 * and submit the movement without losing parent form inputs on non-PIN errors.
 */
@Composable
fun CashMovementDialog(
    shiftId: String,
    initialMethod: CashMovementMethod,
    managerPrefillCode: String,
    store: ShiftStore,
    onApprovalVisibleChanged: (Boolean) -> Unit,
    onDismiss: () -> Unit,
    onRecorded: () -> Unit = {},
) {
    val ids = remember(shiftId) { RetryableIntentId<CashMovementIntent>(::newRequestId) }

    var method by remember(shiftId, initialMethod) { mutableStateOf(initialMethod) }
    var amountVnd by remember(shiftId) { mutableLongStateOf(0L) }
    var reason by remember(shiftId, initialMethod) {
        mutableStateOf(defaultReasonForCashMovementMethod(initialMethod))
    }
    val availableReasons = remember(method) { reasonsForCashMovementMethod(method) }
    var note by remember(shiftId) { mutableStateOf("") }
    var errorRes by remember(shiftId) { mutableStateOf<Int?>(null) }
    var outcomeUnknown by remember(shiftId) { mutableStateOf(false) }
    var showApproval by remember(shiftId) { mutableStateOf(false) }

    val noteLength = codePointLength(note)
    val isOtherReason = reason == CashMovementReason.OTHER
    val titleRes = if (method == CashMovementMethod.PAY_IN) {
        R.string.shift_cash_movement_pay_in_title
    } else {
        R.string.shift_cash_movement_pay_out_title
    }

    fun clearError() {
        errorRes = null
        outcomeUnknown = false
    }

    fun requestApproval() {
        when (validateCashMovementInput(amountVnd, reason, note)) {
            CashMovementValidationError.AMOUNT_INVALID -> {
                outcomeUnknown = false
                errorRes = R.string.shift_cash_movement_amount_required
            }
            CashMovementValidationError.NOTE_REQUIRED -> {
                outcomeUnknown = false
                errorRes = R.string.shift_cash_movement_note_required
            }
            CashMovementValidationError.NOTE_TOO_LONG -> {
                outcomeUnknown = false
                errorRes = R.string.shift_note_too_long
            }
            null -> {
                clearError()
                showApproval = true
            }
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        PosInTreeDialog(
            onDismiss = onDismiss,
            dismissEnabled = !showApproval,
            maxWidth = 840.dp,
            modifier = if (showApproval) Modifier.clearAndSetSemantics {} else Modifier,
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                PosDialogHeader(
                    title = stringResource(titleRes),
                    onClose = onDismiss,
                    closeEnabled = !showApproval,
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
                            .weight(1.25f)
                            .verticalScroll(rememberScrollState()),
                    ) {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            PosChoiceTile(
                                selected = method == CashMovementMethod.PAY_IN,
                                enabled = !showApproval,
                                role = Role.RadioButton,
                                minHeight = PosSpacing.touchTarget,
                                onClick = {
                                    if (method != CashMovementMethod.PAY_IN) {
                                        method = CashMovementMethod.PAY_IN
                                        if (reason !in reasonsForCashMovementMethod(CashMovementMethod.PAY_IN)) {
                                            reason = defaultReasonForCashMovementMethod(CashMovementMethod.PAY_IN)
                                        }
                                    }
                                    clearError()
                                },
                                modifier = Modifier.weight(1f),
                            ) {
                                Text(
                                    text = stringResource(R.string.shift_action_pay_in),
                                    style = MaterialTheme.typography.titleSmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            PosChoiceTile(
                                selected = method == CashMovementMethod.PAY_OUT,
                                enabled = !showApproval,
                                role = Role.RadioButton,
                                minHeight = PosSpacing.touchTarget,
                                onClick = {
                                    if (method != CashMovementMethod.PAY_OUT) {
                                        method = CashMovementMethod.PAY_OUT
                                        if (reason !in reasonsForCashMovementMethod(CashMovementMethod.PAY_OUT)) {
                                            reason = defaultReasonForCashMovementMethod(CashMovementMethod.PAY_OUT)
                                        }
                                    }
                                    clearError()
                                },
                                modifier = Modifier.weight(1f),
                            ) {
                                Text(
                                    text = stringResource(R.string.shift_action_pay_out),
                                    style = MaterialTheme.typography.titleSmall,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }

                        Surface(
                            shape = MaterialTheme.shapes.medium,
                            color = MaterialTheme.colorScheme.surfaceContainerLowest,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(
                                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(PosSpacing.md),
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Text(
                                        text = stringResource(R.string.shift_cash_movement_amount_label),
                                        style = MaterialTheme.typography.labelLarge,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        modifier = Modifier.weight(1f),
                                    )
                                    OutlinedButton(
                                        onClick = {
                                            amountVnd = 0L
                                            clearError()
                                        },
                                        enabled = !showApproval && amountVnd > 0L,
                                        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                    ) {
                                        Text(
                                            text = stringResource(R.string.shift_amount_clear),
                                            style = MaterialTheme.typography.labelLarge,
                                            maxLines = 1,
                                        )
                                    }
                                }
                                Text(
                                    text = formatVnd(amountVnd),
                                    style = MaterialTheme.typography.monoHeadlineLarge,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }

                        Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.sm)) {
                            CASH_MOVEMENT_QUICK_AMOUNTS.chunked(2).forEach { rowAmounts ->
                                Row(
                                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    rowAmounts.forEach { preset ->
                                        PosChoiceTile(
                                            selected = amountVnd == preset,
                                            enabled = !showApproval,
                                            role = Role.RadioButton,
                                            minHeight = PosSpacing.touchTarget,
                                            onClick = {
                                                amountVnd = preset
                                                clearError()
                                            },
                                            modifier = Modifier.weight(1f),
                                        ) {
                                            Text(
                                                text = formatVnd(preset),
                                                style = MaterialTheme.typography.monoTitleSmall,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        }
                                    }
                                    if (rowAmounts.size == 1) {
                                        Spacer(modifier = Modifier.weight(1f))
                                    }
                                }
                            }
                        }

                        Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                            Text(
                                text = stringResource(R.string.shift_cash_movement_reason_label),
                                style = MaterialTheme.typography.labelLarge,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            availableReasons.forEach { option ->
                                PosChoiceTile(
                                    selected = reason == option,
                                    enabled = !showApproval,
                                    role = Role.RadioButton,
                                    minHeight = PosSpacing.touchTarget,
                                    onClick = {
                                        reason = option
                                        clearError()
                                    },
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Text(
                                        text = stringResource(cashMovementReasonLabelRes(option)),
                                        style = MaterialTheme.typography.titleSmall,
                                        textAlign = TextAlign.Start,
                                        modifier = Modifier.fillMaxWidth(),
                                    )
                                }
                            }
                        }

                        Column(
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            PosOutlinedTextField(
                                value = note,
                                onValueChange = { next ->
                                    note = next
                                    clearError()
                                },
                                enabled = !showApproval,
                                singleLine = false,
                                isError = noteLength > MAX_SHIFT_NOTE_LENGTH ||
                                    errorRes == R.string.shift_cash_movement_note_required,
                                label = {
                                    Text(stringResource(R.string.shift_cash_movement_note_label))
                                },
                                placeholder = {
                                    Text(
                                        stringResource(
                                            if (isOtherReason) {
                                                R.string.shift_cash_movement_note_required_placeholder
                                            } else {
                                                R.string.shift_cash_movement_note_optional_placeholder
                                            },
                                        ),
                                    )
                                },
                            )
                            Text(
                                text = stringResource(
                                    R.string.picker_note_counter,
                                    noteLength,
                                    MAX_SHIFT_NOTE_LENGTH,
                                ),
                                style = MaterialTheme.typography.monoLabelSmall,
                                color = if (noteLength > MAX_SHIFT_NOTE_LENGTH) {
                                    MaterialTheme.colorScheme.error
                                } else {
                                    MaterialTheme.colorScheme.onSurfaceVariant
                                },
                                modifier = Modifier.align(Alignment.End),
                            )
                        }
                    }

                    PosNumericKeypad(
                        onDigit = { digit ->
                            amountVnd = appendShiftAmountDigit(amountVnd, digit)
                            clearError()
                        },
                        onBottomLeft = {
                            amountVnd = appendTripleZero(amountVnd)
                            clearError()
                        },
                        onBackspace = {
                            amountVnd /= 10L
                            clearError()
                        },
                        bottomLeftLabel = "000",
                        backspaceContentDescription = stringResource(R.string.shift_amount_backspace),
                        digitsEnabled = !showApproval,
                        bottomLeftEnabled = !showApproval && amountVnd > 0L,
                        backspaceEnabled = !showApproval && amountVnd > 0L,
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
                            enabled = !showApproval,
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
                                if (outcomeUnknown) {
                                    R.string.shift_retry
                                } else {
                                    R.string.shift_cash_movement_confirm
                                },
                            ),
                            onClick = ::requestApproval,
                            enabled = !showApproval,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
        }

        if (showApproval) {
            ManagerApprovalDialog(
                title = stringResource(R.string.manager_approval_title),
                description = stringResource(R.string.manager_approval_cash_movement_subtitle),
                confirmLabel = stringResource(R.string.manager_approval_confirm),
                initialLoginCode = managerPrefillCode,
                onVisibleChanged = onApprovalVisibleChanged,
                onDismiss = { showApproval = false },
                onSubmit = { approverCode, pin ->
                    val normalizedNote = normalizeShiftNote(note)
                    val intent = CashMovementIntent(
                        shiftId = shiftId,
                        method = method,
                        amountVnd = amountVnd,
                        reason = reason,
                        note = normalizedNote,
                        approverLoginCode = approverCode,
                    )
                    val requestId = ids.idFor(intent)
                    when (
                        val result = store.recordCashMovement(
                            shiftId = shiftId,
                            method = method.name,
                            amountVnd = amountVnd,
                            reason = reason.name,
                            note = normalizedNote,
                            approverLoginCode = approverCode,
                            managerPin = pin,
                            requestId = requestId,
                        )
                    ) {
                        is ShiftCommandResult.Success -> {
                            ids.reset()
                            showApproval = false
                            onRecorded()
                            onDismiss()
                            ManagerApprovalOutcome.Approved
                        }
                        is ShiftCommandResult.Failure -> {
                            if (result.error?.code == ERROR_MANAGER_APPROVAL_UNAVAILABLE) {
                                ManagerApprovalOutcome.RetryInDialog(result.messageRes)
                            } else {
                                val isUnknown = result.error?.isOutcomeUnknown == true
                                val msgRes = if (isUnknown) {
                                    R.string.shift_unknown_outcome
                                } else {
                                    result.messageRes
                                }
                                outcomeUnknown = isUnknown
                                errorRes = msgRes
                                ManagerApprovalOutcome.DismissWithError(msgRes)
                            }
                        }
                    }
                },
            )
        }
    }
}

@StringRes
private fun cashMovementReasonLabelRes(reason: CashMovementReason): Int = when (reason) {
    CashMovementReason.ADD_CHANGE_FUND -> R.string.shift_cash_movement_reason_add_change_fund
    CashMovementReason.REMOVE_EXCESS_FLOAT -> R.string.shift_cash_movement_reason_remove_excess_float
    CashMovementReason.SAFE_DROP -> R.string.shift_cash_movement_reason_safe_drop
    CashMovementReason.OTHER -> R.string.shift_cash_movement_reason_other
}
