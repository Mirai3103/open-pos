package com.laffy.openpos.feature.shift.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailCashMovement
import com.laffy.openpos.core.network.ShiftDetailDrawer
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.core.network.ShiftDetailOrderRow
import com.laffy.openpos.core.network.ShiftDetailSalesSummary
import com.laffy.openpos.core.network.ShiftStaffSummary
import com.laffy.openpos.feature.shift.ShiftDetailState
import com.laffy.openpos.ui.components.PosChoiceTile
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosPrimaryButton
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoBodySmall
import com.laffy.openpos.ui.theme.monoTitleLarge
import com.laffy.openpos.ui.theme.monoTitleMedium
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale

private val SHIFT_SHORT_TIMESTAMP_FORMATTER: DateTimeFormatter =
    DateTimeFormatter.ofPattern("HH:mm dd/MM", Locale.ROOT)

private const val PLACEHOLDER_DASH = "—"

private enum class OpenShiftActivityTab {
    ORDERS,
    MOVEMENTS,
}

/**
 * Active `OPEN` shift workspace.
 *
 * When [blindCountOn] is `true`, renders the single-column blind view without disclosing
 * opening float, expected cash, movement totals, or revenue. When `false`, switches to
 * the live two-column dashboard backed by [detailState].
 */
@Composable
fun OpenShiftView(
    shift: CurrentShift,
    connected: Boolean,
    busy: Boolean,
    onPayInClick: () -> Unit,
    onPayOutClick: () -> Unit,
    onStartReconciliationClick: () -> Unit,
    modifier: Modifier = Modifier,
    blindCountOn: Boolean = true,
    detailState: ShiftDetailState = ShiftDetailState(),
    onOpenDetailClick: () -> Unit = {},
    onOrderClick: (String) -> Unit = {},
    onRetryDetailClick: () -> Unit = {},
) {
    if (blindCountOn) {
        BlindOpenShiftContent(
            shift = shift,
            connected = connected,
            busy = busy,
            onPayInClick = onPayInClick,
            onPayOutClick = onPayOutClick,
            onStartReconciliationClick = onStartReconciliationClick,
            modifier = modifier,
        )
    } else {
        LiveOpenShiftContent(
            shift = shift,
            connected = connected,
            busy = busy,
            detailState = detailState,
            onPayInClick = onPayInClick,
            onPayOutClick = onPayOutClick,
            onStartReconciliationClick = onStartReconciliationClick,
            onOpenDetailClick = onOpenDetailClick,
            onOrderClick = onOrderClick,
            onRetryDetailClick = onRetryDetailClick,
            modifier = modifier,
        )
    }
}

@Composable
private fun BlindOpenShiftContent(
    shift: CurrentShift,
    connected: Boolean,
    busy: Boolean,
    onPayInClick: () -> Unit,
    onPayOutClick: () -> Unit,
    onStartReconciliationClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val shortShiftId = shift.id.take(8)
    val openedAtText = remember(shift.openedAt) { formatShiftShortTimestamp(shift.openedAt) }
    val openerName = shift.opener?.displayName?.takeIf { it.isNotBlank() } ?: PLACEHOLDER_DASH
    val openerCode = shift.opener?.loginCode?.takeIf { it.isNotBlank() }
    val actionsEnabled = connected && !busy
    val compact = rememberCompactWidth()

    Box(
        contentAlignment = Alignment.TopCenter,
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(PosSpacing.xl),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
            modifier = Modifier
                .widthIn(max = 960.dp)
                .fillMaxWidth(),
        ) {
            Surface(
                shape = MaterialTheme.shapes.large,
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                ) {
                    OpenShiftHeaderRow(shortShiftId = shortShiftId)

                    if (compact) {
                        Column(
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            OpenShiftInfoTile(
                                label = stringResource(R.string.shift_opener_label),
                                value = openerName,
                                secondaryValue = openerCode,
                                valueIsMono = false,
                                modifier = Modifier.fillMaxWidth(),
                            )
                            OpenShiftInfoTile(
                                label = stringResource(R.string.shift_opened_at_label),
                                value = openedAtText,
                                secondaryValue = null,
                                valueIsMono = true,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            OpenShiftInfoTile(
                                label = stringResource(R.string.shift_opener_label),
                                value = openerName,
                                secondaryValue = openerCode,
                                valueIsMono = false,
                                modifier = Modifier.weight(1f),
                            )
                            OpenShiftInfoTile(
                                label = stringResource(R.string.shift_opened_at_label),
                                value = openedAtText,
                                secondaryValue = null,
                                valueIsMono = true,
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }

                    HorizontalDivider()

                    if (compact) {
                        Column(
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Row(
                                horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                ShiftPayInButton(
                                    onClick = onPayInClick,
                                    enabled = actionsEnabled,
                                    modifier = Modifier
                                        .weight(1f)
                                        .heightIn(min = 56.dp),
                                )
                                ShiftPayOutButton(
                                    onClick = onPayOutClick,
                                    enabled = actionsEnabled,
                                    modifier = Modifier
                                        .weight(1f)
                                        .heightIn(min = 56.dp),
                                )
                            }
                            PosPrimaryButton(
                                text = stringResource(R.string.shift_action_start_reconciliation),
                                onClick = onStartReconciliationClick,
                                enabled = actionsEnabled,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            ShiftPayInButton(
                                onClick = onPayInClick,
                                enabled = actionsEnabled,
                                modifier = Modifier
                                    .widthIn(min = 140.dp)
                                    .heightIn(min = 56.dp),
                            )
                            ShiftPayOutButton(
                                onClick = onPayOutClick,
                                enabled = actionsEnabled,
                                modifier = Modifier
                                    .widthIn(min = 140.dp)
                                    .heightIn(min = 56.dp),
                            )
                            PosPrimaryButton(
                                text = stringResource(R.string.shift_action_start_reconciliation),
                                onClick = onStartReconciliationClick,
                                enabled = actionsEnabled,
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
            }

            PosNoticeBanner(
                title = stringResource(R.string.shift_blind_notice_title),
                body = stringResource(R.string.shift_blind_notice_body),
                tone = PosNoticeTone.Info,
                showWarningIcon = false,
            )
        }
    }
}

@Composable
private fun ShiftPayInButton(
    onClick: () -> Unit,
    enabled: Boolean,
    modifier: Modifier = Modifier,
) {
    FilledTonalButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier,
    ) {
        Text(
            text = stringResource(R.string.shift_action_pay_in),
            style = MaterialTheme.typography.titleMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun ShiftPayOutButton(
    onClick: () -> Unit,
    enabled: Boolean,
    modifier: Modifier = Modifier,
) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier,
    ) {
        Text(
            text = stringResource(R.string.shift_action_pay_out),
            style = MaterialTheme.typography.titleMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun LiveOpenShiftContent(
    shift: CurrentShift,
    connected: Boolean,
    busy: Boolean,
    detailState: ShiftDetailState,
    onPayInClick: () -> Unit,
    onPayOutClick: () -> Unit,
    onStartReconciliationClick: () -> Unit,
    onOpenDetailClick: () -> Unit,
    onOrderClick: (String) -> Unit,
    onRetryDetailClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val shortShiftId = shift.id.take(8).uppercase(Locale.ROOT)
    val openedAtText = remember(shift.openedAt) { formatShiftShortTimestamp(shift.openedAt) }
    val openerName = shift.opener?.displayName?.takeIf { it.isNotBlank() } ?: PLACEHOLDER_DASH
    val openerCode = shift.opener?.loginCode?.takeIf { it.isNotBlank() }
    val actionsEnabled = connected && !busy
    val scopedDetailState = if (detailState.shiftId == null || detailState.shiftId == shift.id) {
        detailState
    } else {
        ShiftDetailState(shiftId = shift.id, loading = true)
    }
    val detail = scopedDetailState.detail
    var activeTab by remember(shift.id) { mutableStateOf(OpenShiftActivityTab.ORDERS) }
    val compact = rememberCompactWidth()
    val expectedCashText = detail?.drawer?.expectedCashVnd?.let(::formatVnd) ?: PLACEHOLDER_DASH
    val netRevenueText = detail?.salesSummary?.netRevenueVnd?.let(::formatVnd) ?: PLACEHOLDER_DASH

    Box(
        contentAlignment = Alignment.TopCenter,
        modifier = modifier
            .fillMaxSize()
            .padding(PosSpacing.lg),
    ) {
        if (compact) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .widthIn(max = 1280.dp)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                LiveSummaryCard(
                    shortShiftId = shortShiftId,
                    openerName = openerName,
                    openerCode = openerCode,
                    openedAtText = openedAtText,
                    expectedCashText = expectedCashText,
                    netRevenueText = netRevenueText,
                    actionsEnabled = actionsEnabled,
                    busy = busy,
                    compact = true,
                    onOpenDetailClick = onOpenDetailClick,
                    onPayInClick = onPayInClick,
                    onPayOutClick = onPayOutClick,
                    onStartReconciliationClick = onStartReconciliationClick,
                    modifier = Modifier.fillMaxWidth(),
                )

                LiveActivityPanel(
                    detailState = scopedDetailState,
                    activeTab = activeTab,
                    onSelectTab = { activeTab = it },
                    onOrderClick = onOrderClick,
                    onRetryDetailClick = onRetryDetailClick,
                    modifier = Modifier
                        .height(360.dp)
                        .fillMaxWidth(),
                )
            }
        } else {
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg),
                modifier = Modifier
                    .widthIn(max = 1280.dp)
                    .fillMaxSize(),
            ) {
                Column(
                    modifier = Modifier
                        .weight(0.42f)
                        .fillMaxHeight()
                        .verticalScroll(rememberScrollState()),
                ) {
                    LiveSummaryCard(
                        shortShiftId = shortShiftId,
                        openerName = openerName,
                        openerCode = openerCode,
                        openedAtText = openedAtText,
                        expectedCashText = expectedCashText,
                        netRevenueText = netRevenueText,
                        actionsEnabled = actionsEnabled,
                        busy = busy,
                        compact = false,
                        onOpenDetailClick = onOpenDetailClick,
                        onPayInClick = onPayInClick,
                        onPayOutClick = onPayOutClick,
                        onStartReconciliationClick = onStartReconciliationClick,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }

                LiveActivityPanel(
                    detailState = scopedDetailState,
                    activeTab = activeTab,
                    onSelectTab = { activeTab = it },
                    onOrderClick = onOrderClick,
                    onRetryDetailClick = onRetryDetailClick,
                    modifier = Modifier
                        .weight(0.58f)
                        .fillMaxHeight(),
                )
            }
        }
    }
}

@Composable
private fun LiveSummaryCard(
    shortShiftId: String,
    openerName: String,
    openerCode: String?,
    openedAtText: String,
    expectedCashText: String,
    netRevenueText: String,
    actionsEnabled: Boolean,
    busy: Boolean,
    compact: Boolean,
    onOpenDetailClick: () -> Unit,
    onPayInClick: () -> Unit,
    onPayOutClick: () -> Unit,
    onStartReconciliationClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerLow,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .fillMaxWidth()
                .padding(PosSpacing.lg),
        ) {
            OpenShiftHeaderRow(shortShiftId = shortShiftId)

            Column(verticalArrangement = Arrangement.spacedBy(PosSpacing.xs)) {
                LiveMetadataRow(
                    label = stringResource(R.string.shift_opener_label),
                    value = if (openerCode != null) "$openerName ($openerCode)" else openerName,
                    valueIsMono = false,
                )
                LiveMetadataRow(
                    label = stringResource(R.string.shift_opened_at_label),
                    value = openedAtText,
                    valueIsMono = true,
                )
            }

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(IntrinsicSize.Min),
            ) {
                LiveHighlightTile(
                    label = stringResource(R.string.shift_live_expected_cash_label),
                    value = expectedCashText,
                    emphasized = true,
                    compact = compact,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
                LiveHighlightTile(
                    label = stringResource(R.string.shift_live_net_revenue_label),
                    value = netRevenueText,
                    emphasized = false,
                    compact = compact,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                )
            }

            FilledTonalButton(
                onClick = onOpenDetailClick,
                enabled = !busy,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 52.dp),
            ) {
                Text(
                    text = stringResource(R.string.shift_action_detail),
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }

            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                ShiftPayInButton(
                    onClick = onPayInClick,
                    enabled = actionsEnabled,
                    modifier = Modifier
                        .weight(1f)
                        .heightIn(min = 52.dp),
                )
                ShiftPayOutButton(
                    onClick = onPayOutClick,
                    enabled = actionsEnabled,
                    modifier = Modifier
                        .weight(1f)
                        .heightIn(min = 52.dp),
                )
            }

            PosPrimaryButton(
                text = stringResource(R.string.shift_action_start_reconciliation_live),
                onClick = onStartReconciliationClick,
                enabled = actionsEnabled,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun LiveActivityPanel(
    detailState: ShiftDetailState,
    activeTab: OpenShiftActivityTab,
    onSelectTab: (OpenShiftActivityTab) -> Unit,
    onOrderClick: (String) -> Unit,
    onRetryDetailClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val detail = detailState.detail
    val ordersCount = detail?.orders?.size ?: 0
    val movementsCount = detail?.cashMovements?.size ?: 0

    Surface(
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier,
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .selectableGroup()
                    .padding(PosSpacing.md),
            ) {
                PosChoiceTile(
                    selected = activeTab == OpenShiftActivityTab.ORDERS,
                    enabled = true,
                    role = Role.Tab,
                    minHeight = PosSpacing.touchTarget,
                    onClick = { onSelectTab(OpenShiftActivityTab.ORDERS) },
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        text = stringResource(R.string.shift_activity_tab_orders, ordersCount),
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                PosChoiceTile(
                    selected = activeTab == OpenShiftActivityTab.MOVEMENTS,
                    enabled = true,
                    role = Role.Tab,
                    minHeight = PosSpacing.touchTarget,
                    onClick = { onSelectTab(OpenShiftActivityTab.MOVEMENTS) },
                    modifier = Modifier.weight(1f),
                ) {
                    Text(
                        text = stringResource(R.string.shift_activity_tab_movements, movementsCount),
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            if (detailState.refreshing && detail != null) {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
            } else {
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }

            val errorRes = detailState.errorRes
            if (errorRes != null && detail != null) {
                PosNoticeBanner(
                    tone = PosNoticeTone.Error,
                    fullBleed = true,
                ) {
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
                        Icon(
                            painter = painterResource(R.drawable.ic_warning),
                            contentDescription = null,
                            modifier = Modifier.size(20.dp),
                        )
                        Text(
                            text = stringResource(errorRes),
                            style = MaterialTheme.typography.bodySmall,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        TextButton(
                            onClick = onRetryDetailClick,
                            colors = ButtonDefaults.textButtonColors(
                                contentColor = MaterialTheme.colorScheme.onErrorContainer,
                            ),
                            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(
                                text = stringResource(R.string.shift_retry),
                                style = MaterialTheme.typography.labelLarge,
                                maxLines = 1,
                            )
                        }
                    }
                }
            }

            when {
                detail == null && errorRes != null -> {
                    Box(
                        contentAlignment = Alignment.Center,
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                            .padding(PosSpacing.xl),
                    ) {
                        PosNoticeBanner(
                            title = stringResource(R.string.shift_activity_refresh_failed),
                            body = stringResource(errorRes),
                            tone = PosNoticeTone.Error,
                            showWarningIcon = true,
                            action = {
                                OutlinedButton(
                                    onClick = onRetryDetailClick,
                                    colors = ButtonDefaults.outlinedButtonColors(
                                        contentColor = MaterialTheme.colorScheme.onErrorContainer,
                                    ),
                                    border = BorderStroke(
                                        1.dp,
                                        MaterialTheme.colorScheme.onErrorContainer.copy(alpha = 0.5f),
                                    ),
                                    modifier = Modifier
                                        .padding(top = PosSpacing.xs)
                                        .heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    Text(
                                        text = stringResource(R.string.shift_retry),
                                        style = MaterialTheme.typography.labelLarge,
                                        maxLines = 1,
                                    )
                                }
                            },
                        )
                    }
                }
                detail == null -> {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md, Alignment.CenterVertically),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                            .padding(PosSpacing.xl),
                    ) {
                        CircularProgressIndicator()
                        Text(
                            text = stringResource(R.string.shift_activity_loading),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                activeTab == OpenShiftActivityTab.ORDERS -> {
                    ShiftOrdersList(
                        orders = detail.orders,
                        onOrderClick = onOrderClick,
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth(),
                    )
                }
                else -> {
                    ShiftCashMovementsList(
                        movements = detail.cashMovements,
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth(),
                    )
                }
            }
        }
    }
}

@Composable
private fun OpenShiftHeaderRow(shortShiftId: String) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Surface(
            shape = MaterialTheme.shapes.small,
            color = PosTheme.status.successContainer,
            contentColor = PosTheme.status.onSuccessContainer,
        ) {
            Text(
                text = stringResource(R.string.shift_status_open),
                style = MaterialTheme.typography.labelLarge,
                maxLines = 1,
                modifier = Modifier.padding(
                    horizontal = PosSpacing.md,
                    vertical = PosSpacing.xs,
                ),
            )
        }

        if (shortShiftId.isNotBlank()) {
            Text(
                text = stringResource(R.string.shift_id_short, shortShiftId),
                style = MaterialTheme.typography.monoTitleMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun LiveMetadataRow(
    label: String,
    value: String,
    valueIsMono: Boolean,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            modifier = Modifier.weight(1f),
        )
        Text(
            text = value,
            style = if (valueIsMono) {
                MaterialTheme.typography.monoBodySmall
            } else {
                MaterialTheme.typography.bodyMedium
            },
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun LiveHighlightTile(
    label: String,
    value: String,
    emphasized: Boolean,
    compact: Boolean,
    modifier: Modifier = Modifier,
) {
    val containerColor = if (emphasized) {
        MaterialTheme.colorScheme.primaryContainer
    } else {
        MaterialTheme.colorScheme.surfaceContainerLowest
    }
    val borderColor = if (emphasized) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.outlineVariant
    }
    val labelColor = if (emphasized) {
        MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.8f)
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    val valueColor = if (emphasized) {
        MaterialTheme.colorScheme.onPrimaryContainer
    } else {
        MaterialTheme.colorScheme.onSurface
    }

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = containerColor,
        border = BorderStroke(1.dp, borderColor),
        modifier = modifier,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.md, vertical = PosSpacing.md),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium,
                color = labelColor,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (compact) {
                Text(
                    text = value,
                    style = MaterialTheme.typography.monoTitleMedium,
                    color = valueColor,
                    maxLines = 2,
                )
            } else {
                Text(
                    text = value,
                    style = MaterialTheme.typography.monoTitleLarge,
                    color = valueColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun OpenShiftInfoTile(
    label: String,
    value: String,
    secondaryValue: String?,
    valueIsMono: Boolean,
    modifier: Modifier = Modifier,
) {
    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = modifier,
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = value,
                style = if (valueIsMono) {
                    MaterialTheme.typography.monoTitleMedium
                } else {
                    MaterialTheme.typography.titleMedium
                },
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (!secondaryValue.isNullOrBlank()) {
                Text(
                    text = secondaryValue,
                    style = MaterialTheme.typography.monoBodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

internal fun formatShiftShortTimestamp(
    iso: String?,
    zoneId: ZoneId = ZoneId.systemDefault(),
): String {
    if (iso.isNullOrBlank()) return PLACEHOLDER_DASH
    return try {
        OffsetDateTime.parse(iso).atZoneSameInstant(zoneId).format(SHIFT_SHORT_TIMESTAMP_FORMATTER)
    } catch (_: DateTimeParseException) {
        iso
    }
}

@Preview(showBackground = true, widthDp = 960, heightDp = 600)
@Composable
private fun OpenShiftViewPreview() {
    BlindOpenShiftPreviewContent()
}

@Preview(showBackground = true, widthDp = 360, heightDp = 800)
@Composable
private fun CompactBlindOpenShiftViewPreview() {
    BlindOpenShiftPreviewContent()
}

@Composable
private fun BlindOpenShiftPreviewContent() {
    OpenPosTheme {
        OpenShiftView(
            shift = CurrentShift(
                id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                state = "OPEN",
                openedAt = "2026-12-28T08:00:00+07:00",
                opener = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01"),
            ),
            connected = true,
            busy = false,
            onPayInClick = {},
            onPayOutClick = {},
            onStartReconciliationClick = {},
        )
    }
}

@Preview(showBackground = true, widthDp = 1080, heightDp = 640)
@Composable
private fun LiveOpenShiftViewPreview() {
    LiveOpenShiftPreviewContent()
}

@Preview(showBackground = true, widthDp = 360, heightDp = 800)
@Composable
private fun CompactLiveOpenShiftViewPreview() {
    LiveOpenShiftPreviewContent()
}

@Preview(showBackground = true, widthDp = 360, heightDp = 640)
@Composable
private fun CompactLiveOpenShiftSmallViewPreview() {
    LiveOpenShiftPreviewContent()
}

@Composable
private fun LiveOpenShiftPreviewContent() {
    OpenPosTheme {
        val opener = ShiftStaffSummary("s1", "Nguyễn Thu Ngân", "TH01")
        val manager = ShiftStaffSummary("m1", "Trần Quản Lý", "QL01")
        OpenShiftView(
            shift = CurrentShift(
                id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                state = "OPEN",
                openedAt = "2026-12-28T08:00:00+07:00",
                opener = opener,
            ),
            connected = true,
            busy = false,
            blindCountOn = false,
            detailState = ShiftDetailState(
                shiftId = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                detail = ShiftDetail(
                    shift = ShiftDetailHeader(
                        id = "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
                        state = "OPEN",
                        openedAt = "2026-12-28T08:00:00+07:00",
                        opener = opener,
                    ),
                    salesSummary = ShiftDetailSalesSummary(
                        completedSalesCount = 12,
                        netRevenueVnd = 1_450_000L,
                    ),
                    drawer = ShiftDetailDrawer(
                        openingFloatVnd = 1_000_000L,
                        expectedCashVnd = 2_150_000L,
                    ),
                    orders = listOf(
                        ShiftDetailOrderRow(
                            completedSaleId = "cs-1",
                            serviceSessionId = "ss-1",
                            serviceNumber = "S00012",
                            serviceMode = "DINE_IN",
                            tableNames = listOf("Bàn 3"),
                            netTotalVnd = 95_000L,
                            postSaleCompVnd = 10_000L,
                            paymentMethods = listOf("CASH"),
                            completedAt = "2026-12-28T09:42:00+07:00",
                        ),
                        ShiftDetailOrderRow(
                            completedSaleId = "cs-2",
                            serviceSessionId = "ss-2",
                            serviceNumber = "S00011",
                            serviceMode = "TAKEAWAY",
                            netTotalVnd = 55_000L,
                            paymentMethods = listOf("MANUAL_QR"),
                            completedAt = "2026-12-28T09:20:00+07:00",
                        ),
                    ),
                    cashMovements = listOf(
                        ShiftDetailCashMovement(
                            id = "cm-1",
                            occurredAt = "2026-12-28T08:30:00+07:00",
                            method = "PAY_IN",
                            amountVnd = 200_000L,
                            reason = "ADD_CHANGE_FUND",
                            note = "Tiền 10k",
                            initiatedBy = opener,
                            approvedBy = manager,
                        ),
                    ),
                ),
            ),
            onPayInClick = {},
            onPayOutClick = {},
            onStartReconciliationClick = {},
        )
    }
}
