package com.laffy.openpos.feature.tables.rules

import com.laffy.openpos.core.network.TableOverviewRow

enum class TableCardState { FREE, OCCUPIED, UNAVAILABLE }

data class FloorOccupant(
    val sessionId: String,
    val serviceNumber: String,
)

data class FloorTable(
    val id: String,
    val name: String,
    val available: Boolean,
    val occupants: List<FloorOccupant>,
    val state: TableCardState,
)

data class FloorStats(
    val total: Int,
    val free: Int,
    val occupied: Int,
    val unavailable: Int,
) {
    val occupancyPercent: Int
        get() = if (total > 0) (occupied * 100 + total / 2) / total else 0
}

/** A table still serving a party stays occupied even after being switched off. */
fun tableCardState(row: TableOverviewRow): TableCardState = when {
    row.currentServiceSessions.isNotEmpty() -> TableCardState.OCCUPIED
    row.available -> TableCardState.FREE
    else -> TableCardState.UNAVAILABLE
}

fun toFloorTables(rows: List<TableOverviewRow>): List<FloorTable> =
    rows.filter { it.id.isNotBlank() }.map { row ->
        FloorTable(
            id = row.id,
            name = row.name,
            available = row.available,
            occupants = row.currentServiceSessions
                .filter { it.serviceSessionId.isNotBlank() }
                .map { FloorOccupant(it.serviceSessionId, it.serviceNumber) },
            state = tableCardState(row),
        )
    }

fun floorStats(tables: List<FloorTable>): FloorStats = FloorStats(
    total = tables.size,
    free = tables.count { it.state == TableCardState.FREE },
    occupied = tables.count { it.state == TableCardState.OCCUPIED },
    unavailable = tables.count { it.state == TableCardState.UNAVAILABLE },
)

fun toggleSelection(ids: List<String>, id: String): List<String> =
    if (id in ids) ids.filterNot { it == id } else ids + id
