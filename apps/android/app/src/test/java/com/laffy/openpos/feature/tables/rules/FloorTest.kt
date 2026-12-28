package com.laffy.openpos.feature.tables.rules

import com.laffy.openpos.core.network.TableOccupant
import com.laffy.openpos.core.network.TableOverviewRow
import org.junit.Assert.assertEquals
import org.junit.Test

class FloorTest {
    private val occupant = TableOccupant(serviceSessionId = "s1", serviceNumber = "012")

    @Test
    fun tableCardStateIsFreeWhenAvailableAndUnoccupied() {
        assertEquals(
            TableCardState.FREE,
            tableCardState(TableOverviewRow(id = "t", name = "Bàn 1", available = true, currentServiceSessions = emptyList())),
        )
    }

    @Test
    fun tableCardStateIsOccupiedWheneverASessionSitsThereAvailableOrNot() {
        assertEquals(
            TableCardState.OCCUPIED,
            tableCardState(TableOverviewRow(id = "t", name = "Bàn 1", available = true, currentServiceSessions = listOf(occupant))),
        )
        assertEquals(
            TableCardState.OCCUPIED,
            tableCardState(TableOverviewRow(id = "t", name = "Bàn 1", available = false, currentServiceSessions = listOf(occupant))),
        )
    }

    @Test
    fun tableCardStateIsUnavailableWhenSwitchedOffAndEmpty() {
        assertEquals(
            TableCardState.UNAVAILABLE,
            tableCardState(TableOverviewRow(id = "t", name = "Bàn 1", available = false)),
        )
    }

    @Test
    fun toFloorTablesMapsRowsDropsBlankIdsAndKeepsOrder() {
        val tables = toFloorTables(
            listOf(
                TableOverviewRow(
                    id = "t2",
                    name = "Bàn 2",
                    available = true,
                    currentServiceSessions = listOf(
                        occupant,
                        TableOccupant(serviceSessionId = "", serviceNumber = "999"),
                    ),
                ),
                TableOverviewRow(id = "", name = "no id"),
                TableOverviewRow(id = "t1", name = "Bàn 1", available = true),
            ),
        )

        assertEquals(listOf("t2", "t1"), tables.map { it.id })
        assertEquals(
            FloorTable(
                id = "t2",
                name = "Bàn 2",
                available = true,
                occupants = listOf(FloorOccupant(sessionId = "s1", serviceNumber = "012")),
                state = TableCardState.OCCUPIED,
            ),
            tables[0],
        )
        assertEquals(TableCardState.FREE, tables[1].state)
    }

    @Test
    fun toFloorTablesReturnsEmptyForEmptyInput() {
        assertEquals(emptyList<FloorTable>(), toFloorTables(emptyList()))
    }

    @Test
    fun floorStatsCountsStatesAndComputesOccupancyPercent() {
        val tables = toFloorTables(
            listOf(
                TableOverviewRow(id = "a", name = "A", available = true),
                TableOverviewRow(id = "b", name = "B", available = true, currentServiceSessions = listOf(occupant)),
                TableOverviewRow(id = "c", name = "C", available = false),
            ),
        )
        val stats = floorStats(tables)
        assertEquals(FloorStats(total = 3, free = 1, occupied = 1, unavailable = 1), stats)
        assertEquals(33, stats.occupancyPercent)

        val twoOfThree = toFloorTables(
            listOf(
                TableOverviewRow(id = "a", name = "A", available = true, currentServiceSessions = listOf(occupant)),
                TableOverviewRow(id = "b", name = "B", available = true, currentServiceSessions = listOf(occupant)),
                TableOverviewRow(id = "c", name = "C", available = true),
            ),
        )
        assertEquals(67, floorStats(twoOfThree).occupancyPercent)

        val emptyStats = floorStats(emptyList())
        assertEquals(FloorStats(total = 0, free = 0, occupied = 0, unavailable = 0), emptyStats)
        assertEquals(0, emptyStats.occupancyPercent)
    }

    @Test
    fun toggleSelectionAddsMissingIdAndRemovesPresentOne() {
        assertEquals(listOf("a", "b"), toggleSelection(listOf("a"), "b"))
        assertEquals(listOf("b"), toggleSelection(listOf("a", "b"), "a"))
    }
}
