package com.laffy.openpos.feature.tables.ui

import androidx.compose.foundation.BorderStroke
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
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.tables.rules.FloorOccupant
import com.laffy.openpos.feature.tables.rules.FloorStats
import com.laffy.openpos.feature.tables.rules.FloorTable
import com.laffy.openpos.feature.tables.rules.TableCardState
import com.laffy.openpos.feature.tables.rules.UnassignedOrder
import com.laffy.openpos.feature.tables.rules.floorStats
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.theme.JetBrainsMono
import com.laffy.openpos.ui.theme.OpenPosTheme
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import kotlinx.coroutines.launch

/**
 * Dine-in floor view displaying KPI summary, no-shift warning, unassigned dine-in orders,
 * and an adaptive grid of tables with open-table and session-picker dialogs.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TablesScreen(
    tables: List<FloorTable>,
    tablesLoaded: Boolean,
    unassigned: List<UnassignedOrder>,
    shiftOpen: Boolean?,
    connected: Boolean,
    busy: Boolean,
    onOpenTable: suspend (tableIds: List<String>, requestId: String) -> Result<ServiceSession>,
    onEnterSession: (sessionId: String) -> Unit,
    modifier: Modifier = Modifier,
    dialogsEnabled: Boolean = true,
    shiftClosing: Boolean = false,
    onGoToShift: () -> Unit = {},
) {
    val scope = rememberCoroutineScope()
    val stats = remember(tables) { floorStats(tables) }
    val canOpenNew = shiftOpen == true && !shiftClosing && connected && !busy

    var openTableTargetId by remember { mutableStateOf<String?>(null) }
    var openErrorRes by remember { mutableStateOf<Int?>(null) }
    var openRequestIdResetKey by remember { mutableIntStateOf(0) }
    var opening by remember { mutableStateOf(false) }
    var pickerTableId by remember { mutableStateOf<String?>(null) }

    val pickerTable = remember(tables, pickerTableId) {
        pickerTableId?.let { id -> tables.firstOrNull { it.id == id && it.occupants.isNotEmpty() } }
    }
    LaunchedEffect(pickerTableId, pickerTable) {
        if (pickerTableId != null && pickerTable == null) {
            pickerTableId = null
        }
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
    ) {
        FloorHeader(stats = stats)

        if (shiftClosing || shiftOpen == false) {
            TablesShiftBanner(
                shiftClosing = shiftClosing,
                onGoToShift = onGoToShift,
            )
        }

        if (unassigned.isNotEmpty()) {
            UnassignedOrdersStrip(
                orders = unassigned,
                enabled = !busy,
                onSelect = onEnterSession,
            )
        }

        when {
            !tablesLoaded && tables.isEmpty() -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    ) {
                        CircularProgressIndicator()
                        Text(
                            text = stringResource(R.string.tables_loading),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
            tables.isEmpty() -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(R.string.tables_empty),
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            }
            else -> {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(minSize = 200.dp),
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    contentPadding = PaddingValues(bottom = PosSpacing.lg),
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    items(items = tables, key = { it.id }) { table ->
                        val cardEnabled = when (table.state) {
                            TableCardState.FREE -> canOpenNew
                            TableCardState.OCCUPIED -> !busy
                            TableCardState.UNAVAILABLE -> false
                        }
                        TableCard(
                            table = table,
                            enabled = cardEnabled,
                            onClick = {
                                when (table.state) {
                                    TableCardState.FREE -> {
                                        if (canOpenNew) {
                                            openErrorRes = null
                                            openTableTargetId = table.id
                                        }
                                    }
                                    TableCardState.OCCUPIED -> {
                                        if (table.occupants.size == 1) {
                                            onEnterSession(table.occupants.first().sessionId)
                                        } else if (table.occupants.size >= 2) {
                                            pickerTableId = table.id
                                        }
                                    }
                                    TableCardState.UNAVAILABLE -> Unit
                                }
                            },
                        )
                    }
                }
            }
        }
    }

    val targetTableId = openTableTargetId
    if (dialogsEnabled && targetTableId != null) {
        OpenTableDialog(
            initialTableId = targetTableId,
            tables = tables,
            busy = busy || opening,
            errorRes = openErrorRes,
            requestIdResetKey = openRequestIdResetKey,
            onConfirm = { selectedIds, requestId ->
                if (opening || busy || selectedIds.isEmpty()) return@OpenTableDialog
                opening = true
                openErrorRes = null
                scope.launch {
                    val result = try {
                        onOpenTable(selectedIds, requestId)
                    } finally {
                        opening = false
                    }
                    result.fold(
                        onSuccess = {
                            openTableTargetId = null
                            openErrorRes = null
                            openRequestIdResetKey = 0
                        },
                        onFailure = { error ->
                            openErrorRes = messageRes(error)
                            if (error is PosApiException && error.statusCode == HTTP_CONFLICT) {
                                openRequestIdResetKey += 1
                            }
                        },
                    )
                }
            },
            onDismiss = {
                if (!opening) {
                    openTableTargetId = null
                    openErrorRes = null
                }
            },
        )
    }

    if (dialogsEnabled && pickerTable != null) {
        SessionPickerDialog(
            table = pickerTable,
            canOpenNew = canOpenNew,
            onPickSession = { sessionId ->
                pickerTableId = null
                onEnterSession(sessionId)
            },
            onOpenNew = {
                val id = pickerTable.id
                pickerTableId = null
                openErrorRes = null
                openTableTargetId = id
            },
            onDismiss = { pickerTableId = null },
        )
    }
}

private const val HTTP_CONFLICT = 409

@Composable
private fun TablesShiftBanner(
    shiftClosing: Boolean,
    onGoToShift: () -> Unit,
) {
    val titleRes = if (shiftClosing) {
        R.string.sales_shift_closing_title
    } else {
        R.string.sales_no_shift_title
    }
    val bodyRes = if (shiftClosing) {
        R.string.sales_shift_closing_body
    } else {
        R.string.tables_no_shift_banner
    }
    val buttonRes = if (shiftClosing) {
        R.string.shift_go_to_tab_action
    } else {
        R.string.shift_open_action
    }

    PosNoticeBanner(tone = PosNoticeTone.Warning) {
        val contentColor = LocalContentColor.current
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
        ) {
            Icon(
                painter = painterResource(R.drawable.ic_warning),
                contentDescription = null,
                modifier = Modifier.size(20.dp),
            )
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                modifier = Modifier.weight(1f),
            ) {
                Text(
                    text = stringResource(titleRes),
                    style = MaterialTheme.typography.titleSmall,
                )
                Text(
                    text = stringResource(bodyRes),
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
            OutlinedButton(
                onClick = onGoToShift,
                colors = ButtonDefaults.outlinedButtonColors(contentColor = contentColor),
                border = BorderStroke(1.dp, contentColor),
                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
            ) {
                Text(
                    text = stringResource(buttonRes),
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FloorHeader(stats: FloorStats) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = stringResource(R.string.tables_title),
            style = MaterialTheme.typography.headlineSmall,
            color = MaterialTheme.colorScheme.onSurface,
        )
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.weight(1f),
        ) {
            KpiChip(
                text = stringResource(R.string.tables_kpi_free, stats.free),
                containerColor = PosTheme.status.successContainer,
                contentColor = PosTheme.status.onSuccessContainer,
            )
            KpiChip(
                text = stringResource(R.string.tables_kpi_occupied, stats.occupied),
                containerColor = PosTheme.status.infoContainer,
                contentColor = PosTheme.status.onInfoContainer,
            )
            KpiChip(
                text = stringResource(R.string.tables_kpi_unavailable, stats.unavailable),
                containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            KpiChip(
                text = stringResource(
                    R.string.tables_kpi_occupancy,
                    stats.occupancyPercent,
                    stats.occupied,
                    stats.total,
                ),
                containerColor = MaterialTheme.colorScheme.secondaryContainer,
                contentColor = MaterialTheme.colorScheme.onSecondaryContainer,
            )
        }
    }
}

@Composable
private fun KpiChip(
    text: String,
    containerColor: Color,
    contentColor: Color,
) {
    Surface(
        shape = MaterialTheme.shapes.small,
        color = containerColor,
        contentColor = contentColor,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelLarge,
            maxLines = 1,
            modifier = Modifier.padding(horizontal = PosSpacing.md, vertical = PosSpacing.xs),
        )
    }
}

@Preview(showBackground = true, widthDp = 360, heightDp = 640)
@Composable
private fun TablesScreenCompactPreview() {
    OpenPosTheme {
        TablesScreen(
            tables = listOf(
                FloorTable(
                    id = "table-1",
                    name = "Bàn 01",
                    available = true,
                    occupants = emptyList(),
                    state = TableCardState.FREE,
                ),
                FloorTable(
                    id = "table-2",
                    name = "Bàn 02",
                    available = true,
                    occupants = listOf(FloorOccupant(sessionId = "session-1", serviceNumber = "A12")),
                    state = TableCardState.OCCUPIED,
                ),
                FloorTable(
                    id = "table-3",
                    name = "Bàn 03",
                    available = true,
                    occupants = emptyList(),
                    state = TableCardState.UNAVAILABLE,
                ),
            ),
            tablesLoaded = true,
            unassigned = listOf(
                UnassignedOrder(sessionId = "session-2", serviceNumber = "A13", minutes = 12L),
            ),
            shiftOpen = true,
            connected = true,
            busy = false,
            onOpenTable = { _, _ -> Result.failure(IllegalStateException("preview")) },
            onEnterSession = {},
        )
    }
}

@Composable
private fun UnassignedOrdersStrip(
    orders: List<UnassignedOrder>,
    enabled: Boolean,
    onSelect: (String) -> Unit,
) {
    Column(
        verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Text(
            text = stringResource(R.string.tables_unassigned_title, orders.size),
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        LazyRow(
            horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
            modifier = Modifier.fillMaxWidth(),
        ) {
            items(items = orders, key = { it.sessionId }) { order ->
                val number = order.serviceNumber.ifBlank { "—" }
                val rawLabel = if (order.minutes < 1L) {
                    stringResource(R.string.tables_unassigned_chip_now, number)
                } else {
                    stringResource(R.string.tables_unassigned_chip, number, order.minutes)
                }
                val token = "#$number"
                val label = buildAnnotatedString {
                    val idx = rawLabel.indexOf(token)
                    if (idx >= 0) {
                        append(rawLabel.substring(0, idx))
                        withStyle(SpanStyle(fontFamily = JetBrainsMono)) {
                            append(token)
                        }
                        append(rawLabel.substring(idx + token.length))
                    } else {
                        append(rawLabel)
                    }
                }
                Surface(
                    onClick = { onSelect(order.sessionId) },
                    enabled = enabled,
                    shape = MaterialTheme.shapes.medium,
                    color = PosTheme.status.warningContainer,
                    contentColor = PosTheme.status.onWarningContainer,
                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                ) {
                    Box(
                        contentAlignment = Alignment.Center,
                        modifier = Modifier.padding(horizontal = PosSpacing.lg),
                    ) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.labelLarge,
                            maxLines = 1,
                        )
                    }
                }
            }
        }
    }
}
