package com.laffy.openpos.feature.pending

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.width
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CompletedSaleCheck
import com.laffy.openpos.feature.sales.rules.PendingOrder
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.Progress
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import java.time.Instant

class PendingOrdersTest {
    @get:Rule
    val composeRule = createComposeRule()

    private val baseNowMs: Long = Instant.parse("2026-12-28T07:05:00Z").toEpochMilli()

    @Test
    fun rowShowsStateTotalAgeAndProgress() {
        val order = PendingOrder(
            sessionId = "sess-11",
            serviceNumber = "011",
            phase = PosPhase.IN_PREPARATION,
            progress = Progress(done = 1, total = 3),
            totalVnd = 141_000L,
            isEstimate = false,
            itemSummary = "Cà phê sữa đá, Trà đào +1 món",
            createdAt = "2026-12-28T07:00:00Z",
        )

        composeRule.setContent {
            OpenPosTheme {
                PendingOrdersSheet(
                    orders = listOf(order),
                    activeSessionId = null,
                    onSelect = {},
                    onDismiss = {},
                    nowMs = { baseNowMs },
                )
            }
        }

        composeRule.onNodeWithText("#011").assertIsDisplayed()
        composeRule.onNodeWithText("Đang pha chế").assertIsDisplayed()
        composeRule.onNodeWithText("1/3 món xong").assertIsDisplayed()
        composeRule.onNodeWithText("141.000 đ").assertIsDisplayed()
        composeRule.onNodeWithText("5 phút trước").assertIsDisplayed()
        composeRule.onNodeWithText("Cà phê sữa đá, Trà đào +1 món").assertIsDisplayed()
    }

    @Test
    fun draftRowSaysTamTinh() {
        val draft = PendingOrder(
            sessionId = "sess-draft",
            serviceNumber = "012",
            phase = PosPhase.DRAFTING,
            progress = Progress(done = 0, total = 0),
            totalVnd = 71_000L,
            isEstimate = true,
            itemSummary = "Cà phê đen đá",
            createdAt = "2026-12-28T07:04:30Z",
        )
        val committed = PendingOrder(
            sessionId = "sess-committed",
            serviceNumber = "013",
            phase = PosPhase.AWAITING_PAYMENT,
            progress = Progress(done = 0, total = 0),
            totalVnd = 85_000L,
            isEstimate = false,
            itemSummary = "Trà sữa",
            createdAt = "2026-12-28T07:02:00Z",
        )

        composeRule.setContent {
            OpenPosTheme {
                PendingOrdersSheet(
                    orders = listOf(draft, committed),
                    activeSessionId = null,
                    onSelect = {},
                    onDismiss = {},
                    nowMs = { baseNowMs },
                )
            }
        }

        composeRule.onNodeWithText("Tạm tính 71.000 đ").assertIsDisplayed()
        composeRule.onNodeWithText("85.000 đ").assertIsDisplayed()
        composeRule.onAllNodesWithText("Tạm tính", substring = true).assertCountEquals(1)
    }

    @Test
    fun tappingARowOpensItAndClosesTheList() {
        val order = PendingOrder(
            sessionId = "sess-11",
            serviceNumber = "011",
            phase = PosPhase.READY_TO_CLOSE,
            progress = Progress(done = 2, total = 2),
            totalVnd = 90_000L,
            isEstimate = false,
            itemSummary = "Latte nóng",
            createdAt = "2026-12-28T07:00:00Z",
        )
        var open by mutableStateOf(true)
        var selectedSessionId: String? = null
        var dismissed = false

        composeRule.setContent {
            OpenPosTheme {
                if (open) {
                    PendingOrdersSheet(
                        orders = listOf(order),
                        activeSessionId = null,
                        onSelect = { selectedSessionId = it },
                        onDismiss = {
                            dismissed = true
                            open = false
                        },
                        nowMs = { baseNowMs },
                    )
                }
            }
        }

        composeRule.onNodeWithText("#011").performClick()
        composeRule.waitForIdle()

        assertEquals("sess-11", selectedSessionId)
        assertTrue(dismissed)
        composeRule.onAllNodesWithText("#011").assertCountEquals(0)
    }

    @Test
    fun emptyListSaysSo() {
        composeRule.setContent {
            OpenPosTheme {
                PendingOrdersSheet(
                    orders = emptyList(),
                    activeSessionId = null,
                    onSelect = {},
                    onDismiss = {},
                    nowMs = { baseNowMs },
                )
            }
        }

        composeRule.onNodeWithText("Không có đơn nào đang chờ.").assertIsDisplayed()
    }

    @Test
    fun agesTickAfterOneMinuteWhileOpen() {
        var fakeNow = baseNowMs
        val order = PendingOrder(
            sessionId = "sess-tick",
            serviceNumber = "015",
            phase = PosPhase.IN_PREPARATION,
            progress = Progress(done = 0, total = 1),
            totalVnd = 35_000L,
            isEstimate = false,
            itemSummary = "Bạc xỉu",
            createdAt = "2026-12-28T07:04:30Z",
        )

        composeRule.mainClock.autoAdvance = false
        composeRule.setContent {
            OpenPosTheme {
                PendingOrdersSheet(
                    orders = listOf(order),
                    activeSessionId = null,
                    onSelect = {},
                    onDismiss = {},
                    nowMs = { fakeNow },
                )
            }
        }

        composeRule.mainClock.advanceTimeByFrame()
        composeRule.onNodeWithText("Vừa xong").assertIsDisplayed()

        fakeNow = baseNowMs + 60_000L
        composeRule.mainClock.advanceTimeBy(61_000L)
        composeRule.mainClock.advanceTimeByFrame()
        composeRule.onNodeWithText("1 phút trước").assertIsDisplayed()
    }

    @Test
    fun completedSaleDialogShowsNumberTotalAndCloses() {
        val sale = CompletedSale(
            id = "sale-10",
            serviceSessionId = "sess-10",
            serviceNumber = "010",
            checks = listOf(
                CompletedSaleCheck(id = "chk-1", chargeVnd = 71_000L),
                CompletedSaleCheck(id = "chk-2", chargeVnd = 29_000L),
            ),
        )
        var dismissed = false

        composeRule.setContent {
            OpenPosTheme {
                CompletedSaleDialog(
                    sale = sale,
                    onDismiss = { dismissed = true },
                )
            }
        }

        composeRule.onNodeWithText("Đã hoàn tất đơn #010").assertIsDisplayed()
        composeRule.onNodeWithText("100.000 đ").assertIsDisplayed()
        composeRule.onNodeWithText("Đóng").performClick()
        assertTrue(dismissed)
    }

    @Test
    fun completedSaleDialogWidthIsCappedAt420dp() {
        val sale = CompletedSale(
            id = "sale-10",
            serviceSessionId = "sess-10",
            serviceNumber = "010",
            checks = listOf(CompletedSaleCheck(id = "chk-1", chargeVnd = 100_000L)),
        )

        composeRule.setContent {
            OpenPosTheme {
                CompletedSaleDialog(
                    sale = sale,
                    onDismiss = {},
                )
            }
        }

        val buttonWidth = composeRule.onNodeWithText("Đóng").getUnclippedBoundsInRoot().width
        val dialogSurfaceWidth = buttonWidth + 48.dp
        assertTrue(
            "Expected CompletedSaleDialog width <= 420.dp, got $dialogSurfaceWidth",
            dialogSurfaceWidth <= 421.dp,
        )
    }
}
