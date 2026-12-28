package com.laffy.openpos.feature.pending

import androidx.activity.compose.BackHandler
import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.sales.rules.PendingOrder
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.countReadyToClose
import com.laffy.openpos.feature.sales.rules.minutesSince
import com.laffy.openpos.feature.sales.ui.ORDER_PANEL_WIDTH
import com.laffy.openpos.ui.components.PosDialogHeader
import com.laffy.openpos.ui.components.PosScrim
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall
import kotlinx.coroutines.delay

private const val AGE_TICK_MILLIS = 60_000L

@Composable
fun PendingOrdersSheet(
    orders: List<PendingOrder>,
    activeSessionId: String?,
    onSelect: (String) -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    nowMs: () -> Long = System::currentTimeMillis,
) {
    BackHandler(onBack = onDismiss)

    val currentNowMs by rememberUpdatedState(nowMs)
    var now by remember { mutableLongStateOf(currentNowMs()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(AGE_TICK_MILLIS)
            now = currentNowMs()
        }
    }

    val scrimLabel = stringResource(R.string.pending_dismiss_scrim)
    val readyCount = remember(orders) { countReadyToClose(orders) }

    Box(modifier = modifier.fillMaxSize()) {
        PosScrim(onDismiss = onDismiss, contentDescription = scrimLabel)

        Row(
            modifier = Modifier
                .align(Alignment.CenterEnd)
                .width(ORDER_PANEL_WIDTH)
                .fillMaxHeight(),
        ) {
            VerticalDivider()
            Surface(
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                shadowElevation = 6.dp,
                modifier = Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .pointerInput(Unit) { detectTapGestures {} },
            ) {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .windowInsetsPadding(
                            WindowInsets.systemBars.only(
                                WindowInsetsSides.Vertical + WindowInsetsSides.End,
                            ),
                        ),
                ) {
                    PosDialogHeader(
                        title = stringResource(R.string.pending_title),
                        subtitle = if (readyCount > 0) {
                            stringResource(R.string.pending_ready_count, readyCount)
                        } else {
                            null
                        },
                        onClose = onDismiss,
                        closeContentDescription = stringResource(R.string.pending_close),
                    )

                    HorizontalDivider()

                    if (orders.isEmpty()) {
                        Box(
                            contentAlignment = Alignment.Center,
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxWidth()
                                .padding(PosSpacing.xl),
                        ) {
                            Text(
                                text = stringResource(R.string.pending_empty),
                                style = MaterialTheme.typography.bodyMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                textAlign = TextAlign.Center,
                            )
                        }
                    } else {
                        LazyColumn(
                            contentPadding = PaddingValues(PosSpacing.md),
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxWidth(),
                        ) {
                            items(items = orders, key = { it.sessionId }) { order ->
                                PendingOrderRow(
                                    order = order,
                                    isActive = order.sessionId == activeSessionId,
                                    nowMs = now,
                                    onClick = {
                                        onSelect(order.sessionId)
                                        onDismiss()
                                    },
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun PendingOrderRow(
    order: PendingOrder,
    isActive: Boolean,
    nowMs: Long,
    onClick: () -> Unit,
) {
    val numberText = if (order.serviceNumber.isNotBlank()) {
        stringResource(R.string.pending_order_number, order.serviceNumber)
    } else {
        stringResource(R.string.pending_order_number_blank)
    }
    val totalText = if (order.isEstimate) {
        stringResource(R.string.pending_estimate_total, formatVnd(order.totalVnd))
    } else {
        formatVnd(order.totalVnd)
    }
    val minutes = remember(order.createdAt, nowMs) {
        minutesSince(order.createdAt, nowMs)
    }
    val ageText = if (minutes < 1L) {
        stringResource(R.string.pending_age_just_now)
    } else {
        stringResource(R.string.pending_age_minutes, minutes)
    }
    val itemSummary = pendingItemSummary(order.itemNames)
    val (chipBg, chipFg) = when (order.phase) {
        PosPhase.READY_TO_CLOSE ->
            PosTheme.status.successContainer to PosTheme.status.onSuccessContainer
        PosPhase.AWAITING_SUBMIT, PosPhase.AWAITING_PAYMENT ->
            PosTheme.status.warningContainer to PosTheme.status.onWarningContainer
        PosPhase.IN_PREPARATION ->
            PosTheme.status.infoContainer to PosTheme.status.onInfoContainer
        PosPhase.DRAFTING, PosPhase.NO_SESSION ->
            MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant
    }

    Surface(
        onClick = onClick,
        shape = MaterialTheme.shapes.medium,
        color = if (isActive) {
            MaterialTheme.colorScheme.secondaryContainer
        } else {
            MaterialTheme.colorScheme.surfaceContainerLowest
        },
        contentColor = if (isActive) {
            MaterialTheme.colorScheme.onSecondaryContainer
        } else {
            MaterialTheme.colorScheme.onSurface
        },
        border = BorderStroke(
            width = if (isActive) 1.5.dp else 1.dp,
            color = if (isActive) {
                MaterialTheme.colorScheme.primary
            } else {
                MaterialTheme.colorScheme.outlineVariant
            },
        ),
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = PosSpacing.touchTarget)
            .semantics { selected = isActive },
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(6.dp),
            modifier = Modifier.padding(horizontal = 14.dp, vertical = PosSpacing.md),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = numberText,
                    style = MaterialTheme.typography.monoTitleMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
                if (isActive) {
                    Text(
                        text = stringResource(R.string.pending_current_order),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.primary,
                        maxLines = 1,
                    )
                }
                Box(modifier = Modifier.weight(1f))
                Surface(
                    shape = MaterialTheme.shapes.small,
                    color = chipBg,
                    contentColor = chipFg,
                ) {
                    Text(
                        text = stringResource(phaseLabelRes(order.phase)),
                        style = MaterialTheme.typography.labelMedium,
                        maxLines = 1,
                        modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                    )
                }
            }

            val isDineInOrder = order.tableLabel != null
            Surface(
                shape = MaterialTheme.shapes.small,
                color = if (isDineInOrder) {
                    MaterialTheme.colorScheme.secondaryContainer
                } else {
                    MaterialTheme.colorScheme.surfaceContainerHighest
                },
                contentColor = if (isDineInOrder) {
                    MaterialTheme.colorScheme.onSecondaryContainer
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant
                },
            ) {
                Text(
                    text = order.tableLabel ?: stringResource(R.string.pending_mode_takeaway),
                    style = MaterialTheme.typography.labelMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                )
            }

            Text(
                text = itemSummary,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )

            if (order.progress.total > 0) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(
                            R.string.pending_progress,
                            order.progress.done,
                            order.progress.total,
                        ),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                    LinearProgressIndicator(
                        progress = {
                            order.progress.done.toFloat() / order.progress.total.toFloat()
                        },
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = totalText,
                    style = MaterialTheme.typography.monoTitleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
                Text(
                    text = ageText,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun pendingItemSummary(names: List<String>): String {
    if (names.isEmpty()) return stringResource(R.string.pending_item_summary_empty)
    val head = names.take(2).joinToString(", ")
    return if (names.size > 2) {
        stringResource(R.string.pending_item_summary_more, head, names.size - 2)
    } else {
        head
    }
}

@StringRes
private fun phaseLabelRes(phase: PosPhase): Int = when (phase) {
    PosPhase.NO_SESSION -> R.string.pending_phase_no_session
    PosPhase.DRAFTING -> R.string.pending_phase_drafting
    PosPhase.AWAITING_PAYMENT -> R.string.pending_phase_awaiting_payment
    PosPhase.AWAITING_SUBMIT -> R.string.pending_phase_awaiting_submit
    PosPhase.IN_PREPARATION -> R.string.pending_phase_in_preparation
    PosPhase.READY_TO_CLOSE -> R.string.pending_phase_ready_to_close
}
