package com.laffy.openpos.feature.pending.ui

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.pending.PendingOrdersUiState
import com.laffy.openpos.feature.pending.rules.PendingOrderModeFilter
import com.laffy.openpos.feature.pending.rules.PendingOrderStatusFilter
import com.laffy.openpos.feature.pending.rules.buildPendingOrderCards
import com.laffy.openpos.feature.pending.rules.countByStatusFilter
import com.laffy.openpos.feature.pending.rules.filterPendingOrderCards
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosSearchField
import com.laffy.openpos.ui.layout.rememberCompactWidth
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import kotlinx.coroutines.delay

private const val AGE_TICK_MILLIS = 60_000L
private const val NOTICE_DISMISS_SUCCESS_MS = 5_000L
private const val NOTICE_DISMISS_ERROR_MS = 6_000L

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PendingOrdersScreen(
    sessions: List<ServiceSession>,
    activeSessionId: String?,
    kdsEnabled: Boolean,
    connected: Boolean,
    uiState: PendingOrdersUiState,
    onFulfillUnits: (unitIds: List<String>) -> Unit,
    onCloseSession: (sessionId: String, serviceNumber: String) -> Unit,
    onOpenOnPos: (sessionId: String) -> Unit,
    onDismissNotice: () -> Unit,
    modifier: Modifier = Modifier,
    nowMs: () -> Long = System::currentTimeMillis,
) {
    var modeFilter by remember { mutableStateOf(PendingOrderModeFilter.ALL) }
    var statusFilter by remember { mutableStateOf(PendingOrderStatusFilter.ALL) }
    var searchQuery by remember { mutableStateOf("") }
    val compact = rememberCompactWidth()

    val currentNowMs by rememberUpdatedState(nowMs)
    var now by remember { mutableLongStateOf(currentNowMs()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(AGE_TICK_MILLIS)
            now = currentNowMs()
        }
    }

    val currentOnDismissNotice by rememberUpdatedState(onDismissNotice)
    val currentNotice = uiState.notice
    LaunchedEffect(currentNotice) {
        if (currentNotice == null) return@LaunchedEffect
        val timeout = if (currentNotice.tone == PosNoticeTone.Error) {
            NOTICE_DISMISS_ERROR_MS
        } else {
            NOTICE_DISMISS_SUCCESS_MS
        }
        delay(timeout)
        currentOnDismissNotice()
    }

    val allCards = remember(sessions) { buildPendingOrderCards(sessions) }
    val readyCount = remember(allCards) { allCards.count { it.phase == PosPhase.READY_TO_CLOSE } }
    val modeScopedCards = remember(allCards, modeFilter) {
        when (modeFilter) {
            PendingOrderModeFilter.ALL -> allCards
            PendingOrderModeFilter.TAKEAWAY -> allCards.filter { it.serviceMode == ServiceMode.TAKEAWAY }
            PendingOrderModeFilter.DINE_IN -> allCards.filter { it.serviceMode == ServiceMode.DINE_IN }
        }
    }
    val statusCounts = remember(modeScopedCards) { countByStatusFilter(modeScopedCards) }
    val visibleCards = remember(allCards, modeFilter, statusFilter, searchQuery) {
        filterPendingOrderCards(
            cards = allCards,
            mode = modeFilter,
            status = statusFilter,
            query = searchQuery,
        )
    }

    Column(modifier = modifier.fillMaxSize()) {
        // Header toolbar
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            ) {
                if (compact) {
                    Column(
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PendingOrdersHeaderTitle(
                            totalCount = allCards.size,
                            readyCount = readyCount,
                            kdsEnabled = kdsEnabled,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        PendingOrdersSearchField(
                            value = searchQuery,
                            onValueChange = { searchQuery = it },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                } else {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PendingOrdersHeaderTitle(
                            totalCount = allCards.size,
                            readyCount = readyCount,
                            kdsEnabled = kdsEnabled,
                            modifier = Modifier.weight(1f),
                        )
                        PendingOrdersSearchField(
                            value = searchQuery,
                            onValueChange = { searchQuery = it },
                            modifier = Modifier.widthIn(min = 240.dp, max = 320.dp),
                        )
                    }
                }

                // Mode & Status filter strip
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState()),
                ) {
                    PendingFilterChip(
                        label = stringResource(R.string.pending_filter_all),
                        selected = modeFilter == PendingOrderModeFilter.ALL,
                        onClick = { modeFilter = PendingOrderModeFilter.ALL },
                    )
                    PendingFilterChip(
                        label = stringResource(R.string.pending_filter_takeaway),
                        selected = modeFilter == PendingOrderModeFilter.TAKEAWAY,
                        onClick = { modeFilter = PendingOrderModeFilter.TAKEAWAY },
                    )
                    PendingFilterChip(
                        label = stringResource(R.string.pending_filter_dine_in),
                        selected = modeFilter == PendingOrderModeFilter.DINE_IN,
                        onClick = { modeFilter = PendingOrderModeFilter.DINE_IN },
                    )

                    Text(
                        text = "|",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.outlineVariant,
                        modifier = Modifier
                            .padding(horizontal = PosSpacing.xs)
                            .clearAndSetSemantics {},
                    )

                    PendingFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_all,
                            statusCounts[PendingOrderStatusFilter.ALL] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.ALL,
                        onClick = { statusFilter = PendingOrderStatusFilter.ALL },
                    )
                    PendingFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_in_prep,
                            statusCounts[PendingOrderStatusFilter.IN_PREPARATION] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.IN_PREPARATION,
                        onClick = { statusFilter = PendingOrderStatusFilter.IN_PREPARATION },
                    )
                    PendingFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_ready,
                            statusCounts[PendingOrderStatusFilter.READY_TO_CLOSE] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.READY_TO_CLOSE,
                        onClick = { statusFilter = PendingOrderStatusFilter.READY_TO_CLOSE },
                    )
                    PendingFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_unpaid,
                            statusCounts[PendingOrderStatusFilter.AWAITING_PAYMENT] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.AWAITING_PAYMENT,
                        onClick = { statusFilter = PendingOrderStatusFilter.AWAITING_PAYMENT },
                    )
                    PendingFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_other,
                            statusCounts[PendingOrderStatusFilter.OTHER] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.OTHER,
                        onClick = { statusFilter = PendingOrderStatusFilter.OTHER },
                    )
                }
            }
        }

        HorizontalDivider()

        if (currentNotice != null) {
            val noticeText = if (currentNotice.args.isEmpty()) {
                stringResource(currentNotice.messageRes)
            } else {
                stringResource(currentNotice.messageRes, *currentNotice.args.toTypedArray())
            }
            PosNoticeBanner(
                text = noticeText,
                tone = currentNotice.tone,
                fullBleed = true,
                onDismiss = onDismissNotice,
                dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
            )
        }

        when {
            allCards.isEmpty() -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                ) {
                    Text(
                        text = stringResource(R.string.pending_empty),
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            }

            visibleCards.isEmpty() -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    ) {
                        Text(
                            text = stringResource(R.string.pending_empty_filtered),
                            style = MaterialTheme.typography.bodyLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            textAlign = TextAlign.Center,
                        )
                        OutlinedButton(
                            onClick = {
                                modeFilter = PendingOrderModeFilter.ALL
                                statusFilter = PendingOrderStatusFilter.ALL
                                searchQuery = ""
                            },
                            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(stringResource(R.string.pending_clear_filters))
                        }
                    }
                }
            }

            else -> {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(minSize = 360.dp),
                    contentPadding = PaddingValues(PosSpacing.lg),
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    items(items = visibleCards, key = { it.sessionId }) { card ->
                        PendingOrderCard(
                            card = card,
                            isActiveOnPos = card.sessionId == activeSessionId,
                            kdsEnabled = kdsEnabled,
                            connected = connected,
                            pendingUnitIds = uiState.pendingUnitIds,
                            closingSessionId = uiState.closingSessionId,
                            nowMs = now,
                            onFulfillUnits = onFulfillUnits,
                            onCloseSession = { onCloseSession(card.sessionId, card.serviceNumber) },
                            onOpenOnPos = { onOpenOnPos(card.sessionId) },
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PendingOrdersHeaderTitle(
    totalCount: Int,
    readyCount: Int,
    kdsEnabled: Boolean,
    modifier: Modifier = Modifier,
) {
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        itemVerticalAlignment = Alignment.CenterVertically,
        modifier = modifier,
    ) {
        Text(
            text = stringResource(R.string.pending_title),
            style = MaterialTheme.typography.titleLarge,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (totalCount > 0) {
            Surface(
                shape = MaterialTheme.shapes.small,
                color = MaterialTheme.colorScheme.surfaceContainerHighest,
                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
            ) {
                Text(
                    text = totalCount.toString(),
                    style = MaterialTheme.typography.labelMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                )
            }
        }
        if (readyCount > 0) {
            Surface(
                shape = MaterialTheme.shapes.small,
                color = PosTheme.status.successContainer,
                contentColor = PosTheme.status.onSuccessContainer,
            ) {
                Text(
                    text = stringResource(R.string.pending_ready_count, readyCount),
                    style = MaterialTheme.typography.labelMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                )
            }
        }
        if (!kdsEnabled) {
            Surface(
                shape = MaterialTheme.shapes.small,
                color = PosTheme.status.infoContainer,
                contentColor = PosTheme.status.onInfoContainer,
            ) {
                Text(
                    text = stringResource(R.string.pending_direct_mode_chip),
                    style = MaterialTheme.typography.labelMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                )
            }
        }
    }
}

@Composable
private fun PendingOrdersSearchField(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    PosSearchField(
        value = value,
        onValueChange = onValueChange,
        placeholder = stringResource(R.string.pending_search_placeholder),
        clearContentDescription = stringResource(R.string.pending_search_clear),
        modifier = modifier,
    )
}

@Composable
private fun PendingFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    FilterChip(
        selected = selected,
        onClick = onClick,
        label = { Text(text = label, maxLines = 1) },
        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
    )
}
