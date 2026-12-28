package com.laffy.openpos.feature.sales

import android.content.res.Configuration
import androidx.activity.ComponentActivity
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.laffy.openpos.app.OrientationGuard
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.MenuSize
import com.laffy.openpos.core.network.ModifierGroup
import com.laffy.openpos.core.network.ModifierOption
import com.laffy.openpos.core.network.SelectedOption
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.openDraftLine
import com.laffy.openpos.feature.sales.ui.ItemPickerDialog
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Rule
import org.junit.Test

class ItemPickerTest {
    @get:Rule
    val composeRule = createAndroidComposeRule<ComponentActivity>()

    private fun caPheDenDa(): MenuItem = MenuItem(
        id = "item-den-da",
        name = "Cà phê đen đá",
        sizes = listOf(
            MenuSize(id = "size-s", name = "Size S", priceVnd = 25_000),
            MenuSize(id = "size-m", name = "Size M", priceVnd = 29_000),
            MenuSize(id = "size-l", name = "Size L", priceVnd = 35_000),
        ),
        modifierGroups = listOf(
            ModifierGroup(
                id = "grp-sugar",
                name = "Mức đường",
                minSelections = 1,
                maxSelections = 1,
                defaultOptionIds = listOf("opt-sugar-100"),
                options = listOf(
                    ModifierOption(id = "opt-sugar-100", name = "100% đường", surchargeVnd = 0),
                    ModifierOption(id = "opt-sugar-50", name = "50% đường", surchargeVnd = 0),
                ),
            ),
            ModifierGroup(
                id = "grp-topping",
                name = "Topping thêm",
                minSelections = 0,
                maxSelections = 3,
                defaultOptionIds = emptyList(),
                options = listOf(
                    ModifierOption(id = "opt-tc", name = "Trân châu trắng", surchargeVnd = 5_000),
                    ModifierOption(id = "opt-nd", name = "Thạch nha đam", surchargeVnd = 5_000),
                    ModifierOption(id = "opt-pm", name = "Kem phô mai", surchargeVnd = 10_000),
                    ModifierOption(id = "opt-flan", name = "Bánh flan", surchargeVnd = 10_000),
                ),
            ),
        ),
    )

    @Test
    fun preselectsFirstSizeAndDefaultsWithLineTotal() {
        val item = caPheDenDa()
        var confirmed: PickerConfig? = null

        composeRule.setContent {
            OpenPosTheme {
                ItemPickerDialog(
                    opened = item,
                    live = item,
                    edit = null,
                    enabled = true,
                    onConfirm = { confirmed = it },
                    onDismiss = {},
                )
            }
        }

        composeRule.onNodeWithText("Size S", substring = true).assertIsSelected()
        composeRule.onNodeWithText("100% đường", substring = true).assertIsSelected()
        composeRule.onNodeWithText("Thêm vào đơn, 25.000 đ").assertIsDisplayed().assertIsEnabled()

        composeRule.onNodeWithText("Size M", substring = true).performClick()
        composeRule.onNodeWithText("Trân châu trắng", substring = true).performClick()
        composeRule.onNodeWithContentDescription("Tăng số lượng").performClick()
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Thêm vào đơn, 68.000 đ").assertIsDisplayed().performClick()
        val result = requireNotNull(confirmed)
        assertEquals("size-m", result.sizeId)
        assertEquals(2, result.quantity)
        assertEquals(setOf("opt-sugar-100", "opt-tc"), result.optionIds.toSet())
    }

    @Test
    fun soldOutChoiceIsNamedAndBlocksConfirm() {
        val opened = caPheDenDa()
        val withoutSizeM = opened.copy(sizes = opened.sizes.filterNot { it.id == "size-m" })
        var live by mutableStateOf<MenuItem?>(opened)

        composeRule.setContent {
            OpenPosTheme {
                ItemPickerDialog(
                    opened = opened,
                    live = live,
                    edit = null,
                    enabled = true,
                    onConfirm = {},
                    onDismiss = {},
                )
            }
        }

        composeRule.onNodeWithText("Size M", substring = true).performClick()
        composeRule.waitForIdle()
        composeRule.runOnIdle { live = withoutSizeM }
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Size M vừa hết", substring = true).assertIsDisplayed()
        composeRule.onNodeWithText("Thêm vào đơn", substring = true).assertIsNotEnabled()

        composeRule.onNodeWithText("Size S", substring = true).performClick()
        composeRule.waitForIdle()
        composeRule.onNodeWithText("Thêm vào đơn, 25.000 đ").assertIsEnabled()
    }

    @Test
    fun itemGoneBlocksConfirm() {
        val opened = caPheDenDa()

        composeRule.setContent {
            OpenPosTheme {
                ItemPickerDialog(
                    opened = opened,
                    live = null,
                    edit = null,
                    enabled = true,
                    onConfirm = {},
                    onDismiss = {},
                )
            }
        }

        composeRule.onNodeWithText("Món này vừa hết hoặc ngừng bán.").assertIsDisplayed()
        composeRule.onNodeWithText("Thêm vào đơn", substring = true).assertIsNotEnabled()
    }

    @Test
    fun editingShowsDroppedChoicesByName() {
        val live = caPheDenDa().copy(
            sizes = caPheDenDa().sizes.filterNot { it.id == "size-l" },
        )
        val line = DraftItem(
            id = "line-1",
            menuItemId = live.id,
            name = live.name,
            sizeId = "size-l",
            sizeName = "Size L",
            sizeTemporarilyUnavailable = true,
            priceVnd = 35_000,
            quantity = 1,
            selectedOptions = listOf(
                SelectedOption(id = "opt-sugar-100", groupId = "grp-sugar", name = "100% đường"),
                SelectedOption(
                    id = "opt-old-topping",
                    groupId = "grp-topping",
                    name = "Pudding trứng",
                    surchargeVnd = 8_000,
                    temporarilyUnavailable = false,
                ),
            ),
        )
        val edit = openDraftLine(live, line)

        composeRule.setContent {
            OpenPosTheme {
                ItemPickerDialog(
                    opened = live,
                    live = live,
                    edit = edit,
                    enabled = true,
                    onConfirm = {},
                    onDismiss = {},
                )
            }
        }

        composeRule.onNodeWithText("“Pudding trứng” không còn bán. Vui lòng chọn lại.").assertIsDisplayed()
        composeRule.onNodeWithText("“Size L” tạm hết. Vui lòng chọn lại.").assertIsDisplayed()
        composeRule.onNodeWithText("Cập nhật", substring = true).assertIsNotEnabled()
    }

    @Test
    fun fourthToppingIsRefusedAtMaxThree() {
        val item = caPheDenDa()

        composeRule.setContent {
            OpenPosTheme {
                ItemPickerDialog(
                    opened = item,
                    live = item,
                    edit = null,
                    enabled = true,
                    onConfirm = {},
                    onDismiss = {},
                )
            }
        }

        composeRule.onNodeWithText("Trân châu trắng", substring = true).performClick()
        composeRule.onNodeWithText("Thạch nha đam", substring = true).performClick()
        composeRule.onNodeWithText("Kem phô mai", substring = true).performClick()
        composeRule.onNodeWithText("Bánh flan", substring = true).performClick()
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Trân châu trắng", substring = true).assertIsSelected()
        composeRule.onNodeWithText("Thạch nha đam", substring = true).assertIsSelected()
        composeRule.onNodeWithText("Kem phô mai", substring = true).assertIsSelected()
        composeRule.onNodeWithText("Bánh flan", substring = true).assertIsNotSelected()
    }

    @Test
    fun portraitCoverHidesItemPickerAndPreservesSelection() {
        val item = caPheDenDa()
        var dismissCount = 0
        var config by mutableStateOf(
            Configuration().apply {
                orientation = Configuration.ORIENTATION_LANDSCAPE
                screenWidthDp = 1280
                screenHeightDp = 800
            },
        )

        composeRule.setContent {
            OpenPosTheme {
                CompositionLocalProvider(LocalConfiguration provides config) {
                    OrientationGuard {
                        ItemPickerDialog(
                            opened = item,
                            live = item,
                            edit = null,
                            enabled = true,
                            onConfirm = {},
                            onDismiss = { dismissCount += 1 },
                        )
                    }
                }
            }
        }

        composeRule.onNodeWithText("Size M", substring = true).performClick()
        composeRule.onNodeWithText("Trân châu trắng", substring = true).performClick()
        composeRule.onNodeWithText("Thêm vào đơn, 34.000 đ").assertIsDisplayed()

        composeRule.runOnIdle {
            config = Configuration().apply {
                orientation = Configuration.ORIENTATION_PORTRAIT
                screenWidthDp = 800
                screenHeightDp = 1280
            }
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertIsDisplayed()
        composeRule.onNodeWithText("Thêm vào đơn, 34.000 đ").assertDoesNotExist()
        composeRule.onNodeWithText("Size M", substring = true).assertDoesNotExist()

        composeRule.runOnIdle {
            composeRule.activity.onBackPressedDispatcher.onBackPressed()
        }
        assertFalse(composeRule.activity.isFinishing)
        assertEquals(0, dismissCount)
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertIsDisplayed()

        composeRule.runOnIdle {
            config = Configuration().apply {
                orientation = Configuration.ORIENTATION_LANDSCAPE
                screenWidthDp = 1280
                screenHeightDp = 800
            }
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("Size M", substring = true).assertIsSelected()
        composeRule.onNodeWithText("Trân châu trắng", substring = true).assertIsSelected()
        composeRule.onNodeWithText("Thêm vào đơn, 34.000 đ").assertIsDisplayed()
        assertEquals(0, dismissCount)
    }
}
