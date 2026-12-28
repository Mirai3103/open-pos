package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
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
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.ReconciliationDimension
import com.laffy.openpos.core.network.ShiftDiscrepancyInput
import com.laffy.openpos.core.network.ShiftReconciliation
import com.laffy.openpos.feature.shift.ShiftCommandResult
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.CloseShiftIntent
import com.laffy.openpos.feature.shift.rules.DiscrepancyBuildResult
import com.laffy.openpos.feature.shift.rules.DiscrepancyDimension
import com.laffy.openpos.feature.shift.rules.DiscrepancyReason
import com.laffy.openpos.feature.shift.rules.MAX_SHIFT_NOTE_LENGTH
import com.laffy.openpos.feature.shift.rules.RetryableIntentId
import com.laffy.openpos.feature.shift.rules.allowedReasonsForDimension
import com.laffy.openpos.feature.shift.rules.buildDiscrepancyInputs
import com.laffy.openpos.feature.shift.rules.codePointLength
import com.laffy.openpos.feature.shift.rules.defaultReasonForDimension
import com.laffy.openpos.feature.shift.rules.evaluateCloseReadiness
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosDialogFooter
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosInTreeDialog
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosOutlinedTextField
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoLabelSmall
import com.laffy.openpos.ui.theme.monoTitleMedium
import kotlinx.coroutines.launch

private const val ERROR_MANAGER_APPROVAL_UNAVAILABLE = "MANAGER_APPROVAL_UNAVAILABLE"

private data class PendingDiscrepancyClose(
    val finalCashCountId: String,
    val finalQrObservationId: String,
    val discrepancies: List<ShiftDiscrepancyInput>,
)

/**
 * Dialog for finalizing a sales shift after cash counts and VietQR observations.
 * Supports direct one-tap close when all 3 dimensions match exactly, or discrepancy
 * reason/note explanation followed by [ManagerApprovalDialog] when any dimension differs.
 */
@Composable
fun CloseShiftDialog(
    shiftId: String,
    reconciliation: ShiftReconciliation,
    managerPrefillCode: String,
    store: ShiftStore,
    onApprovalVisibleChanged: (Boolean) -> Unit,
    onClosed: (ClosedShiftDetail) -> Unit,
    onDismiss: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val ids = remember(shiftId) { RetryableIntentId<CloseShiftIntent>(::newRequestId) }
    val latestReconciliation by rememberUpdatedState(reconciliation)
    val readiness = remember(reconciliation) { evaluateCloseReadiness(reconciliation) }

    var reasons by remember(shiftId) { mutableStateOf<Map<String, DiscrepancyReason>>(emptyMap()) }
    var notes by remember(shiftId) { mutableStateOf<Map<String, String>>(emptyMap()) }
    var submitting by remember(shiftId) { mutableStateOf(false) }
    var errorRes by remember(shiftId) { mutableStateOf<Int?>(null) }
    var errorDimension by remember(shiftId) { mutableStateOf<String?>(null) }
    var outcomeUnknown by remember(shiftId) { mutableStateOf(false) }
    var showApproval by remember(shiftId) { mutableStateOf(false) }
    var pendingClose by remember(shiftId) { mutableStateOf<PendingDiscrepancyClose?>(null) }

    LaunchedEffect(readiness.nonZeroDimensions) {
        val activeKeys = readiness.nonZeroDimensions.map { it.dimension }.toSet()
        reasons = buildMap {
            for (dim in readiness.nonZeroDimensions) {
                val parsed = DiscrepancyDimension.entries.firstOrNull { it.name == dim.dimension }
                val allowed = parsed?.let(::allowedReasonsForDimension)
                    ?: listOf(DiscrepancyReason.UNEXPLAINED, DiscrepancyReason.OTHER)
                val fallback = parsed?.let(::defaultReasonForDimension) ?: DiscrepancyReason.UNEXPLAINED
                val existing = reasons[dim.dimension]
                put(dim.dimension, if (existing != null && existing in allowed) existing else fallback)
            }
        }
        notes = notes.filterKeys { it in activeKeys }
        if (errorDimension != null && errorDimension !in activeKeys) {
            errorDimension = null
        }
    }

    val finalCashCountId = reconciliation.cashCounts.lastOrNull()?.id
    val finalQrObservationId = reconciliation.qrObservations.lastOrNull()?.id
    val canConfirm = readiness.canProceed &&
        !submitting &&
        !showApproval &&
        finalCashCountId != null &&
        finalQrObservationId != null

    val titleRes = if (readiness.hasDiscrepancy) {
        R.string.shift_discrepancy_title
    } else {
        R.string.shift_closing_close_exact_button
    }

    fun clearError() {
        errorRes = null
        errorDimension = null
        outcomeUnknown = false
    }

    fun submitExactClose() {
        val cashId = finalCashCountId ?: return
        val qrId = finalQrObservationId ?: return
        if (!canConfirm) return
        submitting = true
        clearError()
        scope.launch {
            val intent = CloseShiftIntent(
                shiftId = shiftId,
                finalCashCountId = cashId,
                finalQrObservationId = qrId,
                discrepancies = emptyList(),
            )
            val requestId = ids.idFor(intent)
            when (
                val result = store.closeShift(
                    shiftId = shiftId,
                    finalCashCountId = cashId,
                    finalQrObservationId = qrId,
                    discrepancies = emptyList(),
                    approverLoginCode = null,
                    managerPin = null,
                    requestId = requestId,
                )
            ) {
                is ShiftCommandResult.Success -> {
                    ids.reset()
                    submitting = false
                    onClosed(result.data)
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

    fun requestDiscrepancyApproval() {
        val cashId = finalCashCountId ?: return
        val qrId = finalQrObservationId ?: return
        if (!canConfirm) return
        when (val built = buildDiscrepancyInputs(readiness.nonZeroDimensions, reasons, notes)) {
            is DiscrepancyBuildResult.NoteRequired -> {
                outcomeUnknown = false
                errorDimension = built.dimension
                errorRes = R.string.shift_discrepancy_note_required
            }
            is DiscrepancyBuildResult.NoteTooLong -> {
                outcomeUnknown = false
                errorDimension = built.dimension
                errorRes = R.string.shift_note_too_long
            }
            is DiscrepancyBuildResult.Valid -> {
                clearError()
                pendingClose = PendingDiscrepancyClose(
                    finalCashCountId = cashId,
                    finalQrObservationId = qrId,
                    discrepancies = built.inputs,
                )
                showApproval = true
            }
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        val approvalOverlayOpen = showApproval || pendingClose != null
        PosInTreeDialog(
            onDismiss = onDismiss,
            dismissEnabled = !submitting && !showApproval,
            maxWidth = 760.dp,
            modifier = if (approvalOverlayOpen) Modifier.clearAndSetSemantics {} else Modifier,
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                PosDialogHeader(
                    title = stringResource(titleRes),
                    onClose = onDismiss,
                    closeEnabled = !submitting && !showApproval,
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
                    if (readiness.missingCashCount) {
                        PosNoticeBanner(
                            text = stringResource(R.string.shift_close_missing_cash_hint),
                            tone = PosNoticeTone.Warning,
                            showWarningIcon = true,
                        )
                    }
                    if (readiness.missingQrObservation) {
                        PosNoticeBanner(
                            text = stringResource(R.string.shift_closing_waiting_qr_hint),
                            tone = PosNoticeTone.Warning,
                            showWarningIcon = true,
                        )
                    }
                    if (readiness.needsCashRecount) {
                        PosNoticeBanner(
                            text = stringResource(R.string.error_shift_cash_recount_required),
                            tone = PosNoticeTone.Warning,
                            showWarningIcon = true,
                        )
                    }
                    if (readiness.needsQrRecheck) {
                        PosNoticeBanner(
                            text = stringResource(R.string.error_shift_qr_recheck_required),
                            tone = PosNoticeTone.Warning,
                            showWarningIcon = true,
                        )
                    }

                    if (!readiness.hasDiscrepancy && readiness.canProceed) {
                        PosNoticeBanner(
                            title = stringResource(R.string.shift_close_exact_title),
                            body = stringResource(R.string.shift_close_exact_body),
                            tone = PosNoticeTone.Success,
                            showWarningIcon = false,
                        )
                    } else if (readiness.hasDiscrepancy) {
                        readiness.nonZeroDimensions.forEach { dim ->
                            val parsed = DiscrepancyDimension.entries.firstOrNull { it.name == dim.dimension }
                            val allowed = parsed?.let(::allowedReasonsForDimension)
                                ?: listOf(DiscrepancyReason.UNEXPLAINED, DiscrepancyReason.OTHER)
                            val fallback = parsed?.let(::defaultReasonForDimension)
                                ?: DiscrepancyReason.UNEXPLAINED
                            val selectedReason = reasons[dim.dimension]?.takeIf { it in allowed }
                                ?: fallback
                            val noteValue = notes[dim.dimension].orEmpty()

                            DiscrepancyDimensionCard(
                                dimension = dim,
                                allowedReasons = allowed,
                                selectedReason = selectedReason,
                                note = noteValue,
                                noteHasError = errorDimension == dim.dimension,
                                enabled = !submitting && !showApproval,
                                onReasonSelected = { nextReason ->
                                    reasons = reasons + (dim.dimension to nextReason)
                                    clearError()
                                },
                                onNoteChanged = { nextNote ->
                                    notes = notes + (dim.dimension to nextNote)
                                    clearError()
                                },
                            )
                        }
                    }
                }

                PosDialogFooter(divider = true) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        OutlinedButton(
                            onClick = onDismiss,
                            enabled = !submitting && !showApproval,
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
                                when {
                                    outcomeUnknown -> R.string.shift_retry
                                    readiness.hasDiscrepancy -> R.string.shift_discrepancy_confirm
                                    else -> R.string.shift_close_exact_confirm
                                },
                            ),
                            loadingText = stringResource(R.string.shift_close_working),
                            onClick = {
                                if (readiness.hasDiscrepancy) {
                                    requestDiscrepancyApproval()
                                } else {
                                    submitExactClose()
                                }
                            },
                            enabled = canConfirm,
                            loading = submitting,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
        }

        if (showApproval) {
            ManagerApprovalDialog(
                title = stringResource(R.string.manager_approval_title),
                description = stringResource(R.string.manager_approval_close_discrepancy_subtitle),
                confirmLabel = stringResource(R.string.manager_approval_confirm),
                initialLoginCode = managerPrefillCode,
                onVisibleChanged = onApprovalVisibleChanged,
                onDismiss = {
                    showApproval = false
                    pendingClose = null
                },
                onSubmit = { approverCode, pin ->
                    val snapshot = pendingClose
                    val currentRec = latestReconciliation
                    val currentCashId = currentRec.cashCounts.lastOrNull()?.id
                    val currentQrId = currentRec.qrObservations.lastOrNull()?.id
                    if (
                        snapshot == null ||
                        currentCashId != snapshot.finalCashCountId ||
                        currentQrId != snapshot.finalQrObservationId
                    ) {
                        pendingClose = null
                        outcomeUnknown = false
                        errorRes = R.string.error_shift_reconciliation_stale
                        ManagerApprovalOutcome.DismissWithError(R.string.error_shift_reconciliation_stale)
                    } else {
                        val intent = CloseShiftIntent(
                            shiftId = shiftId,
                            finalCashCountId = snapshot.finalCashCountId,
                            finalQrObservationId = snapshot.finalQrObservationId,
                            discrepancies = snapshot.discrepancies,
                        )
                        val requestId = ids.idFor(intent)
                        when (
                            val result = store.closeShift(
                                shiftId = shiftId,
                                finalCashCountId = snapshot.finalCashCountId,
                                finalQrObservationId = snapshot.finalQrObservationId,
                                discrepancies = snapshot.discrepancies,
                                approverLoginCode = approverCode,
                                managerPin = pin,
                                requestId = requestId,
                            )
                        ) {
                            is ShiftCommandResult.Success -> {
                                ids.reset()
                                pendingClose = null
                                showApproval = false
                                onClosed(result.data)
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
                                    pendingClose = null
                                    outcomeUnknown = isUnknown
                                    errorRes = msgRes
                                    ManagerApprovalOutcome.DismissWithError(msgRes)
                                }
                            }
                        }
                    }
                },
            )
        }
    }
}

@Composable
private fun DiscrepancyDimensionCard(
    dimension: ReconciliationDimension,
    allowedReasons: List<DiscrepancyReason>,
    selectedReason: DiscrepancyReason,
    note: String,
    noteHasError: Boolean,
    enabled: Boolean,
    onReasonSelected: (DiscrepancyReason) -> Unit,
    onNoteChanged: (String) -> Unit,
) {
    val label = shiftDimensionLabelRes(dimension.dimension)?.let { stringResource(it) }
        ?: dimension.dimension
    val differenceVnd = dimension.differenceVnd ?: 0L
    val observedVnd = dimension.observedVnd ?: 0L
    val noteLength = codePointLength(note)

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = label,
                    style = MaterialTheme.typography.titleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = PosTheme.status.warningContainer,
                    contentColor = PosTheme.status.onWarningContainer,
                ) {
                    Text(
                        text = formatSignedVnd(differenceVnd),
                        style = MaterialTheme.typography.monoTitleMedium,
                        maxLines = 1,
                        modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                    )
                }
            }

            Text(
                text = stringResource(
                    R.string.shift_close_dimension_comparison,
                    formatVnd(dimension.expectedVnd),
                    formatVnd(observedVnd),
                ),
                style = MaterialTheme.typography.monoBodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            Text(
                text = stringResource(R.string.shift_discrepancy_reason_label),
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )

            allowedReasons.forEach { reasonOption ->
                val reasonLabel = shiftDiscrepancyReasonLabelRes(reasonOption.name)
                    ?.let { stringResource(it) }
                    ?: reasonOption.name
                PosChoiceTile(
                    selected = selectedReason == reasonOption,
                    enabled = enabled,
                    role = Role.RadioButton,
                    minHeight = PosSpacing.touchTarget,
                    onClick = { onReasonSelected(reasonOption) },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = reasonLabel,
                        style = MaterialTheme.typography.titleSmall,
                        textAlign = TextAlign.Start,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }

            if (selectedReason == DiscrepancyReason.OTHER) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    PosOutlinedTextField(
                        value = note,
                        onValueChange = onNoteChanged,
                        enabled = enabled,
                        singleLine = false,
                        isError = noteHasError || noteLength > MAX_SHIFT_NOTE_LENGTH,
                        placeholder = {
                            Text(stringResource(R.string.shift_discrepancy_note_placeholder))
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
        }
    }
}
