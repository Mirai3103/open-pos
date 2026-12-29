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
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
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
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.ClosedShiftDetail
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.feature.shift.ShiftDetailState
import com.laffy.openpos.feature.shift.ShiftState
import com.laffy.openpos.feature.shift.ShiftStore
import com.laffy.openpos.feature.shift.rules.CashMovementMethod
import com.laffy.openpos.ui.components.PosCenteredCard
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.theme.PosSpacing
import kotlinx.coroutines.launch

private const val SHIFT_STATE_OPEN = "OPEN"
private const val SHIFT_STATE_CLOSING = "CLOSING"

private sealed interface ShiftDialog {
    data object OpenShift : ShiftDialog
    data class CashMovement(val shiftId: String, val method: CashMovementMethod) : ShiftDialog
    data class CashCount(val shiftId: String, val mode: CashCountMode) : ShiftDialog
    data class QrObservation(val shiftId: String) : ShiftDialog
    data class CloseShift(val shiftId: String) : ShiftDialog
    data class ShiftDetail(val shiftId: String) : ShiftDialog
    data class CompletedSaleDetail(val shiftId: String, val completedSaleId: String) : ShiftDialog
}

/**
 * Main Sales Shift workspace tab. Routes between initial loading/error states,
 * [NoActiveShiftView], [OpenShiftView], and [ClosingReconciliationView], and hosts
 * shift action dialogs with automatic dismissal when the shift identity or state changes.
 */
@Composable
fun ShiftScreen(
    state: ShiftState,
    store: ShiftStore,
    detailState: ShiftDetailState,
    blindCountOn: Boolean,
    connected: Boolean,
    managerPrefillCode: String,
    dialogsEnabled: Boolean,
    onApprovalVisibleChanged: (Boolean) -> Unit,
    onShowClosedSummary: (ClosedShiftDetail) -> Unit,
    onRefreshDetail: (String) -> Unit,
    onLoadCompletedSale: suspend (String) -> CompletedSale,
    onEnterSession: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val scope = rememberCoroutineScope()
    var activeDialog by remember { mutableStateOf<ShiftDialog?>(null) }

    val shift = state.shift
    val shiftId = shift?.id
    val shiftState = shift?.state

    LaunchedEffect(shiftId, shiftState) {
        activeDialog = null
        onApprovalVisibleChanged(false)
    }

    LaunchedEffect(blindCountOn) {
        if (blindCountOn &&
            (activeDialog is ShiftDialog.ShiftDetail || activeDialog is ShiftDialog.CompletedSaleDetail)
        ) {
            activeDialog = null
        }
    }

    val validDialog = activeDialog?.takeIf { dialog ->
        when (dialog) {
            ShiftDialog.OpenShift -> shift == null
            is ShiftDialog.CashMovement -> shiftId == dialog.shiftId && shiftState == SHIFT_STATE_OPEN
            is ShiftDialog.CashCount -> when (dialog.mode) {
                CashCountMode.START_RECONCILIATION ->
                    shiftId == dialog.shiftId && shiftState == SHIFT_STATE_OPEN
                CashCountMode.RECOUNT ->
                    shiftId == dialog.shiftId && shiftState == SHIFT_STATE_CLOSING
            }
            is ShiftDialog.QrObservation ->
                shiftId == dialog.shiftId && shiftState == SHIFT_STATE_CLOSING
            is ShiftDialog.CloseShift ->
                shiftId == dialog.shiftId &&
                    shiftState == SHIFT_STATE_CLOSING &&
                    shift.reconciliation != null
            is ShiftDialog.ShiftDetail ->
                !blindCountOn && shiftId == dialog.shiftId && shiftState == SHIFT_STATE_OPEN
            is ShiftDialog.CompletedSaleDetail ->
                !blindCountOn && shiftId == dialog.shiftId && shiftState == SHIFT_STATE_OPEN
        }
    }
    val overlayOpen = dialogsEnabled && validDialog != null
    val currentShiftDetailState = if (shiftId != null && detailState.shiftId == shiftId) {
        detailState
    } else {
        ShiftDetailState()
    }

    Box(modifier = modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .then(if (overlayOpen) Modifier.clearAndSetSemantics {} else Modifier),
        ) {
            when {
                !state.loaded && state.loadError == null -> {
                    ShiftLoadingState(modifier = Modifier.fillMaxSize())
                }
                !state.loaded && state.loadError != null -> {
                    ShiftLoadErrorState(
                        errorText = stringResource(state.loadError),
                        busy = state.busy,
                        onRetry = { scope.launch { store.refresh() } },
                        modifier = Modifier.fillMaxSize(),
                    )
                }
                else -> {
                    val noticeRes = state.notice
                    if (noticeRes != null) {
                        PosNoticeBanner(
                            text = stringResource(noticeRes),
                            tone = PosNoticeTone.Success,
                            fullBleed = true,
                            onDismiss = store::dismissNotice,
                            dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
                        )
                    }

                    val lastClosed = state.lastClosedShift
                    if (state.closedBannerVisible && shift == null && lastClosed != null) {
                        ClosedShiftNoticeBanner(
                            onViewSummary = { onShowClosedSummary(lastClosed) },
                            onDismiss = store::dismissClosedBanner,
                        )
                    }

                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth(),
                    ) {
                        when {
                            shift == null -> {
                                NoActiveShiftView(
                                    connected = connected,
                                    busy = state.busy,
                                    blindCountOn = blindCountOn,
                                    onOpenShiftClick = {
                                        store.dismissNotice()
                                        activeDialog = ShiftDialog.OpenShift
                                    },
                                )
                            }
                            shift.state == SHIFT_STATE_OPEN -> {
                                OpenShiftView(
                                    shift = shift,
                                    connected = connected,
                                    busy = state.busy,
                                    blindCountOn = blindCountOn,
                                    detailState = currentShiftDetailState,
                                    onPayInClick = {
                                        store.dismissNotice()
                                        activeDialog = ShiftDialog.CashMovement(
                                            shiftId = shift.id,
                                            method = CashMovementMethod.PAY_IN,
                                        )
                                    },
                                    onPayOutClick = {
                                        store.dismissNotice()
                                        activeDialog = ShiftDialog.CashMovement(
                                            shiftId = shift.id,
                                            method = CashMovementMethod.PAY_OUT,
                                        )
                                    },
                                    onStartReconciliationClick = {
                                        store.dismissNotice()
                                        activeDialog = ShiftDialog.CashCount(
                                            shiftId = shift.id,
                                            mode = CashCountMode.START_RECONCILIATION,
                                        )
                                    },
                                    onOpenDetailClick = {
                                        if (!blindCountOn) {
                                            activeDialog = ShiftDialog.ShiftDetail(shift.id)
                                        }
                                    },
                                    onOrderClick = { saleId ->
                                        if (!blindCountOn) {
                                            activeDialog = ShiftDialog.CompletedSaleDetail(
                                                shiftId = shift.id,
                                                completedSaleId = saleId,
                                            )
                                        }
                                    },
                                    onRetryDetailClick = {
                                        if (!blindCountOn) {
                                            onRefreshDetail(shift.id)
                                        }
                                    },
                                )
                            }
                            shift.state == SHIFT_STATE_CLOSING -> {
                                val reconciliation = shift.reconciliation
                                if (reconciliation != null) {
                                    ClosingReconciliationView(
                                        shift = shift,
                                        reconciliation = reconciliation,
                                        connected = connected,
                                        busy = state.busy,
                                        onRecountCashClick = {
                                            activeDialog = ShiftDialog.CashCount(
                                                shiftId = shift.id,
                                                mode = CashCountMode.RECOUNT,
                                            )
                                        },
                                        onUpdateQrClick = {
                                            activeDialog = ShiftDialog.QrObservation(shiftId = shift.id)
                                        },
                                        onCloseShiftClick = {
                                            activeDialog = ShiftDialog.CloseShift(shiftId = shift.id)
                                        },
                                    )
                                } else {
                                    ShiftLoadErrorState(
                                        errorText = stringResource(R.string.shift_closing_missing_reconciliation),
                                        busy = state.busy,
                                        onRetry = { scope.launch { store.refresh() } },
                                        modifier = Modifier.fillMaxSize(),
                                    )
                                }
                            }
                            else -> {
                                ShiftLoadErrorState(
                                    errorText = stringResource(R.string.error_generic),
                                    busy = state.busy,
                                    onRetry = { scope.launch { store.refresh() } },
                                    modifier = Modifier.fillMaxSize(),
                                )
                            }
                        }
                    }
                }
            }
        }

        if (dialogsEnabled && validDialog != null) {
            when (validDialog) {
                ShiftDialog.OpenShift -> {
                    OpenShiftDialog(
                        store = store,
                        onDismiss = { activeDialog = null },
                    )
                }
                is ShiftDialog.CashMovement -> {
                    CashMovementDialog(
                        shiftId = validDialog.shiftId,
                        initialMethod = validDialog.method,
                        managerPrefillCode = managerPrefillCode,
                        store = store,
                        onApprovalVisibleChanged = onApprovalVisibleChanged,
                        onDismiss = { activeDialog = null },
                        onRecorded = {
                            if (!blindCountOn) {
                                onRefreshDetail(validDialog.shiftId)
                            }
                        },
                    )
                }
                is ShiftDialog.CashCount -> {
                    val expectedCashVnd = when (validDialog.mode) {
                        CashCountMode.START_RECONCILIATION ->
                            if (!blindCountOn && detailState.shiftId == validDialog.shiftId) {
                                detailState.detail?.drawer?.expectedCashVnd
                            } else {
                                null
                            }
                        CashCountMode.RECOUNT ->
                            if (!blindCountOn) {
                                shift?.reconciliation?.expectedCashVnd
                            } else {
                                null
                            }
                    }
                    CashCountDialog(
                        shiftId = validDialog.shiftId,
                        mode = validDialog.mode,
                        store = store,
                        guided = !blindCountOn,
                        expectedCashVnd = expectedCashVnd,
                        onDismiss = { activeDialog = null },
                    )
                }
                is ShiftDialog.QrObservation -> {
                    val latestQr = shift?.reconciliation?.qrObservations?.lastOrNull()
                    QrObservationDialog(
                        shiftId = validDialog.shiftId,
                        initialReceivedVnd = latestQr?.observedReceivedVnd ?: 0L,
                        initialRefundedVnd = latestQr?.observedRefundedVnd ?: 0L,
                        store = store,
                        guided = !blindCountOn,
                        expectedReceivedVnd = if (!blindCountOn) {
                            shift?.reconciliation?.expectedManualQrReceivedVnd
                        } else {
                            null
                        },
                        expectedRefundedVnd = if (!blindCountOn) {
                            shift?.reconciliation?.manualQrRefundVnd
                        } else {
                            null
                        },
                        onDismiss = { activeDialog = null },
                    )
                }
                is ShiftDialog.CloseShift -> {
                    val reconciliation = shift?.reconciliation
                    if (reconciliation != null) {
                        CloseShiftDialog(
                            shiftId = validDialog.shiftId,
                            reconciliation = reconciliation,
                            managerPrefillCode = managerPrefillCode,
                            store = store,
                            onApprovalVisibleChanged = onApprovalVisibleChanged,
                            onClosed = { detail ->
                                activeDialog = null
                                onShowClosedSummary(detail)
                            },
                            onDismiss = { activeDialog = null },
                        )
                    }
                }
                is ShiftDialog.ShiftDetail -> {
                    ShiftDetailDialog(
                        shiftId = validDialog.shiftId,
                        state = currentShiftDetailState,
                        onRefresh = { onRefreshDetail(validDialog.shiftId) },
                        onEnterSession = { sessionId ->
                            activeDialog = null
                            onEnterSession(sessionId)
                        },
                        onDismiss = { activeDialog = null },
                    )
                }
                is ShiftDialog.CompletedSaleDetail -> {
                    CompletedSaleDetailDialog(
                        completedSaleId = validDialog.completedSaleId,
                        loadSale = onLoadCompletedSale,
                        onDismiss = { activeDialog = null },
                    )
                }
            }
        }
    }
}

@Composable
private fun ShiftLoadingState(modifier: Modifier = Modifier) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier.padding(PosSpacing.xl),
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
        ) {
            CircularProgressIndicator()
            Text(
                text = stringResource(R.string.shift_loading),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun ShiftLoadErrorState(
    errorText: String,
    busy: Boolean,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier.padding(PosSpacing.xl),
    ) {
        PosCenteredCard(maxWidth = 520.dp) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(PosSpacing.xxl),
            ) {
                PosNoticeBanner(
                    text = errorText,
                    tone = PosNoticeTone.Error,
                    showWarningIcon = true,
                )
                PosPrimaryButton(
                    text = stringResource(R.string.shift_retry),
                    onClick = onRetry,
                    enabled = !busy,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Composable
private fun ClosedShiftNoticeBanner(
    onViewSummary: () -> Unit,
    onDismiss: () -> Unit,
) {
    PosNoticeBanner(
        tone = PosNoticeTone.Success,
        fullBleed = true,
    ) {
        val contentColor = LocalContentColor.current
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier
                .fillMaxWidth()
                .padding(
                    start = PosSpacing.lg,
                    end = PosSpacing.xs,
                    top = PosSpacing.xs,
                    bottom = PosSpacing.xs,
                ),
        ) {
            Text(
                text = stringResource(R.string.shift_closed_banner_text),
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.weight(1f),
            )
            OutlinedButton(
                onClick = onViewSummary,
                colors = ButtonDefaults.outlinedButtonColors(contentColor = contentColor),
                border = BorderStroke(1.dp, contentColor),
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(R.string.shift_closed_banner_view_summary),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                )
            }
            IconButton(
                onClick = onDismiss,
                modifier = Modifier.sizeIn(
                    minWidth = PosSpacing.touchTarget,
                    minHeight = PosSpacing.touchTarget,
                ),
            ) {
                Icon(
                    painter = painterResource(R.drawable.ic_close),
                    contentDescription = stringResource(R.string.sales_dismiss_notice),
                    modifier = Modifier.size(18.dp),
                )
            }
        }
    }
}
