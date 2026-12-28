package com.laffy.openpos.feature.sales

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.EstimateItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.MenuSize
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.ui.SalesActions
import com.laffy.openpos.feature.sales.ui.SalesScreen
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

class SalesScreenTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun sampleMenu(): List<MenuCategory> = listOf(
        MenuCategory(
            id = "cat-vn",
            name = "Cà phê Việt",
            items = listOf(
                MenuItem(
                    id = "item-den-da",
                    name = "Cà phê đen đá",
                    categoryId = "cat-vn",
                    priceVnd = 25_000,
                    sizes = listOf(
                        MenuSize(id = "size-s", name = "Size S", priceVnd = 25_000),
                        MenuSize(id = "size-m", name = "Size M", priceVnd = 29_000),
                    ),
                ),
                MenuItem(
                    id = "item-tra-nong",
                    name = "Trà nóng",
                    categoryId = "cat-vn",
                    priceVnd = 20_000,
                ),
            ),
        ),
        MenuCategory(
            id = "cat-tea",
            name = "Trà sữa",
            items = listOf(
                MenuItem(
                    id = "item-ts",
                    name = "Trà sữa truyền thống",
                    categoryId = "cat-tea",
                    priceVnd = 35_000,
                ),
            ),
        ),
    )

    private fun draftingSession(lineCount: Int = 1): ServiceSession {
        val items = (1..lineCount).map { idx ->
            DraftItem(
                id = "line-$idx",
                menuItemId = "item-den-da",
                name = "Cà phê sữa đá $idx",
                sizeId = "size-s",
                sizeName = "Size S",
                priceVnd = 25_000,
                quantity = 1,
                available = true,
            )
        }
        val total = 25_000L * lineCount
        return ServiceSession(
            id = "sess-1",
            serviceNumber = "012",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            draft = Draft(
                id = "draft-1",
                state = "EDITABLE",
                items = items,
                estimate = Estimate(
                    draftSubtotalVnd = total,
                    addedChargeVnd = total,
                    items = items.map { EstimateItem(it.id, 0, 25_000) },
                ),
            ),
        )
    }

    @Test
    fun noShiftKeepsMenuButExplains() {
        var addedCalls = 0
        composeRule.setContent {
            OpenPosTheme {
                SalesScreen(
                    state = SaleState(
                        menu = sampleMenu(),
                        shiftOpen = false,
                        connected = true,
                    ),
                    staffName = "Thu ngân 01",
                    actions = SalesActions(
                        onAddItem = { _, _ ->
                            addedCalls += 1
                            true
                        },
                    ),
                )
            }
        }

        composeRule.onNodeWithText("Chưa có ca bán hàng mở").assertIsDisplayed()
        composeRule.onNodeWithText("Trà nóng").assertIsDisplayed()
        composeRule.onNodeWithText("Trà nóng").performClick()
        composeRule.waitForIdle()
        assertEquals(0, addedCalls)
    }

    @Test
    fun disconnectedShowsBannerAndDisablesSelling() {
        var addedCalls = 0
        composeRule.setContent {
            OpenPosTheme {
                SalesScreen(
                    state = SaleState(
                        menu = sampleMenu(),
                        shiftOpen = true,
                        connected = false,
                        session = draftingSession(1),
                    ),
                    staffName = "Thu ngân 01",
                    actions = SalesActions(
                        onAddItem = { _, _ ->
                            addedCalls += 1
                            true
                        },
                    ),
                )
            }
        }

        composeRule.onNodeWithText("Mất kết nối máy chủ", substring = true).assertIsDisplayed()
        composeRule.onNodeWithText("Trà nóng").performClick()
        composeRule.waitForIdle()
        assertEquals(0, addedCalls)
        composeRule.onNodeWithText("Thu tiền").assertIsNotEnabled()
    }

    @Test
    fun typingSearchClearsCategoryHighlightAndCategoryTapClearsSearch() {
        composeRule.setContent {
            OpenPosTheme {
                SalesScreen(
                    state = SaleState(
                        menu = sampleMenu(),
                        shiftOpen = true,
                        connected = true,
                    ),
                    staffName = "Thu ngân 01",
                    actions = SalesActions(),
                )
            }
        }

        composeRule.onNodeWithText("Cà phê Việt").assertIsSelected()
        composeRule.onNodeWithText("Tìm món theo tên hoặc chữ cái đầu").performTextInput("ts")
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Cà phê Việt").assertIsNotSelected()
        composeRule.onNodeWithText("Trà sữa").assertIsNotSelected()
        composeRule.onNodeWithText("Trà sữa truyền thống").assertIsDisplayed()

        composeRule.onNodeWithText("Cà phê Việt").performClick()
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Cà phê Việt").assertIsSelected()
        composeRule.onNodeWithText("Trà nóng").assertIsDisplayed()
    }

    @Test
    fun checkoutStaysVisibleAt960x600WithFontScale13() {
        composeRule.setContent {
            OpenPosTheme {
                val baseDensity = LocalDensity.current
                CompositionLocalProvider(
                    LocalDensity provides Density(density = baseDensity.density, fontScale = 1.3f),
                ) {
                    Box(modifier = Modifier.requiredSize(960.dp, 600.dp)) {
                        SalesScreen(
                            state = SaleState(
                                menu = sampleMenu(),
                                shiftOpen = true,
                                connected = true,
                                session = draftingSession(12),
                            ),
                            staffName = "Thu ngân 01",
                            actions = SalesActions(),
                        )
                    }
                }
            }
        }

        composeRule.onNodeWithText("300.000 đ").assertIsDisplayed()
        composeRule.onNodeWithText("Thu tiền").assertIsDisplayed()
    }

    @Test
    fun panelOffersOnlyTheActionOfItsPhase() {
        val awaitingPayment = ServiceSession(
            id = "s-pay",
            serviceNumber = "013",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            checks = listOf(
                Check(
                    id = "chk-1",
                    state = "OPEN",
                    chargeVnd = 50_000,
                    balanceVnd = 50_000,
                    allocations = listOf(Allocation(id = "a1", name = "Bạc xỉu", allocatedQuantity = 1, amountVnd = 50_000)),
                ),
            ),
        )
        val awaitingSubmit = ServiceSession(
            id = "s-sub",
            serviceNumber = "014",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            checks = listOf(
                Check(
                    id = "chk-2",
                    state = "SETTLED",
                    chargeVnd = 50_000,
                    balanceVnd = 0,
                    allocations = listOf(Allocation(id = "a2", name = "Bạc xỉu", allocatedQuantity = 1, amountVnd = 50_000, submitted = false)),
                ),
            ),
        )
        val inPreparation = ServiceSession(
            id = "s-prep",
            serviceNumber = "015",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            checks = listOf(
                Check(
                    id = "chk-3",
                    state = "SETTLED",
                    chargeVnd = 50_000,
                    balanceVnd = 0,
                    allocations = listOf(Allocation(id = "a3", name = "Bạc xỉu", allocatedQuantity = 2, amountVnd = 50_000, submitted = true)),
                ),
            ),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", state = "FULFILLED", itemName = "Bạc xỉu"),
                PreparationUnit(id = "u2", state = "IN_PROGRESS", itemName = "Bạc xỉu"),
            ),
        )
        val readyToClose = ServiceSession(
            id = "s-ready",
            serviceNumber = "016",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            checks = listOf(
                Check(
                    id = "chk-4",
                    state = "SETTLED",
                    chargeVnd = 50_000,
                    balanceVnd = 0,
                    allocations = listOf(Allocation(id = "a4", name = "Bạc xỉu", allocatedQuantity = 1, amountVnd = 50_000, submitted = true)),
                ),
            ),
            preparationUnits = listOf(
                PreparationUnit(id = "u1", state = "FULFILLED", itemName = "Bạc xỉu"),
            ),
        )

        var currentSession by mutableStateOf(draftingSession(1))
        composeRule.setContent {
            OpenPosTheme {
                SalesScreen(
                    state = SaleState(
                        menu = sampleMenu(),
                        shiftOpen = true,
                        connected = true,
                        session = currentSession,
                    ),
                    staffName = "Thu ngân 01",
                    actions = SalesActions(),
                )
            }
        }

        // DRAFTING: Lưu chờ + Thu tiền
        composeRule.onNodeWithText("Lưu chờ").assertIsDisplayed()
        composeRule.onNodeWithText("Thu tiền").assertIsDisplayed()
        composeRule.onNodeWithText("Gửi bếp").assertDoesNotExist()
        composeRule.onNodeWithText("Hoàn tất").assertDoesNotExist()

        // AWAITING_PAYMENT: Thu tiền only
        composeRule.runOnIdle { currentSession = awaitingPayment }
        composeRule.onNodeWithText("Thu tiền").assertIsDisplayed()
        composeRule.onAllNodesWithText("50.000 đ").assertCountEquals(2)
        composeRule.onNodeWithText("0 đ").assertDoesNotExist()
        composeRule.onNodeWithText("Lưu chờ").assertDoesNotExist()
        composeRule.onNodeWithText("Gửi bếp").assertDoesNotExist()
        composeRule.onNodeWithText("Hoàn tất").assertDoesNotExist()

        // AWAITING_SUBMIT: Gửi bếp only, footer shows settled check charge (50.000 đ, not 0 đ)
        composeRule.runOnIdle { currentSession = awaitingSubmit }
        composeRule.onNodeWithText("Gửi bếp").assertIsDisplayed()
        composeRule.onAllNodesWithText("50.000 đ").assertCountEquals(2)
        composeRule.onNodeWithText("0 đ").assertDoesNotExist()
        composeRule.onNodeWithText("Lưu chờ").assertDoesNotExist()
        composeRule.onNodeWithText("Thu tiền").assertDoesNotExist()
        composeRule.onNodeWithText("Hoàn tất").assertDoesNotExist()

        // IN_PREPARATION: progress only, footer shows settled check charge (50.000 đ, not 0 đ)
        composeRule.runOnIdle { currentSession = inPreparation }
        composeRule.onNodeWithText("1/2", substring = true).assertIsDisplayed()
        composeRule.onAllNodesWithText("50.000 đ").assertCountEquals(2)
        composeRule.onNodeWithText("0 đ").assertDoesNotExist()
        composeRule.onNodeWithText("Lưu chờ").assertDoesNotExist()
        composeRule.onNodeWithText("Thu tiền").assertDoesNotExist()
        composeRule.onNodeWithText("Gửi bếp").assertDoesNotExist()
        composeRule.onNodeWithText("Hoàn tất").assertDoesNotExist()

        // READY_TO_CLOSE: Hoàn tất only, footer shows settled check charge (50.000 đ, not 0 đ)
        composeRule.runOnIdle { currentSession = readyToClose }
        composeRule.onNodeWithText("Hoàn tất").assertIsDisplayed()
        composeRule.onAllNodesWithText("50.000 đ").assertCountEquals(2)
        composeRule.onNodeWithText("0 đ").assertDoesNotExist()
        composeRule.onNodeWithText("Lưu chờ").assertDoesNotExist()
        composeRule.onNodeWithText("Thu tiền").assertDoesNotExist()
        composeRule.onNodeWithText("Gửi bếp").assertDoesNotExist()
    }

    @Test
    fun menuDisabledAndBadgesHiddenOutsideDrafting() {
        var addedCalls = 0
        val committedSession = ServiceSession(
            id = "s-committed",
            serviceNumber = "017",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            // Stale non-editable draft attached to a committed session must not populate badges
            draft = Draft(
                id = "draft-stale",
                state = "COMMITTED",
                items = listOf(
                    DraftItem(
                        id = "line-stale",
                        menuItemId = "item-den-da",
                        name = "Cà phê đen đá",
                        sizeId = "size-s",
                        sizeName = "Size S",
                        priceVnd = 25_000,
                        quantity = 2,
                    ),
                ),
            ),
            checks = listOf(
                Check(
                    id = "chk-1",
                    state = "OPEN",
                    chargeVnd = 50_000,
                    balanceVnd = 50_000,
                    allocations = listOf(
                        Allocation(
                            id = "a1",
                            name = "Cà phê đen đá",
                            allocatedQuantity = 2,
                            amountVnd = 50_000,
                        ),
                    ),
                ),
            ),
        )

        composeRule.setContent {
            OpenPosTheme {
                SalesScreen(
                    state = SaleState(
                        menu = sampleMenu(),
                        shiftOpen = true,
                        connected = true,
                        session = committedSession,
                    ),
                    staffName = "Thu ngân 01",
                    actions = SalesActions(
                        onAddItem = { _, _ ->
                            addedCalls += 1
                            true
                        },
                    ),
                )
            }
        }

        composeRule.onNodeWithContentDescription("2 trong đơn").assertDoesNotExist()
        composeRule.onNodeWithText("Trà nóng").performClick()
        composeRule.onNodeWithText("Cà phê đen đá").performClick()
        composeRule.waitForIdle()

        assertEquals(0, addedCalls)
        composeRule.onNodeWithText("Thêm vào đơn", substring = true).assertDoesNotExist()
    }

    @Test
    fun futureFeaturesAreAbsent() {
        composeRule.setContent {
            OpenPosTheme {
                SalesScreen(
                    state = SaleState(
                        menu = sampleMenu(),
                        shiftOpen = true,
                        connected = true,
                        session = draftingSession(1),
                    ),
                    staffName = "Thu ngân 01",
                    actions = SalesActions(),
                )
            }
        }

        composeRule.onNodeWithText("Tại chỗ", substring = true).assertDoesNotExist()
        composeRule.onNodeWithText("Bàn", substring = true).assertDoesNotExist()
        composeRule.onNodeWithText("Ca làm", substring = true).assertDoesNotExist()
        composeRule.onNodeWithText("VietQR", substring = true).assertDoesNotExist()
    }
}
