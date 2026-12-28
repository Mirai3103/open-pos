package com.laffy.openpos.feature.auth

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertWidthIsAtLeast
import androidx.compose.ui.test.click
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.unit.dp
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Rule
import org.junit.Test

class LockScreenTest {
    @get:Rule
    val composeRule = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun backDoesNotLeaveLockScreen() {
        composeRule.setContent {
            OpenPosTheme {
                LockScreen(
                    displayName = "Thu ngân 01",
                    loginCode = "TH01",
                    onUnlock = { null },
                    onSignOut = {},
                )
            }
        }

        composeRule.onNodeWithText("Màn hình đang khóa").assertIsDisplayed()
        composeRule.onNodeWithText("Thu ngân 01").assertIsDisplayed()

        composeRule.runOnIdle {
            composeRule.activity.onBackPressedDispatcher.onBackPressed()
        }

        assertFalse(composeRule.activity.isFinishing)
        composeRule.onNodeWithText("Màn hình đang khóa").assertIsDisplayed()
        composeRule.onNodeWithText("Mở khóa").assertIsDisplayed()
    }

    @Test
    fun contentBehindLockScreenIsNotClickable() {
        var behindClicks by mutableIntStateOf(0)
        var behindButtonCenter: Offset? = null

        composeRule.setContent {
            OpenPosTheme {
                Box(modifier = Modifier.fillMaxSize().testTag("root")) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .clearAndSetSemantics {},
                        contentAlignment = Alignment.Center,
                    ) {
                        Button(
                            onClick = { behindClicks += 1 },
                            modifier = Modifier.onGloballyPositioned { coords ->
                                behindButtonCenter = coords.boundsInRoot().center
                            },
                        ) {
                            Text("Thu tiền")
                        }
                    }

                    LockScreen(
                        displayName = "Thu ngân 01",
                        loginCode = "TH01",
                        onUnlock = { null },
                        onSignOut = {},
                    )
                }
            }
        }

        composeRule.waitForIdle()
        val tapTarget = behindButtonCenter
        assertNotNull(tapTarget)

        composeRule.onNodeWithText("Thu tiền").assertDoesNotExist()
        composeRule.onNodeWithTag("root").performTouchInput {
            click(tapTarget!!)
        }
        composeRule.waitForIdle()

        assertEquals(0, behindClicks)
        composeRule.onNodeWithText("Màn hình đang khóa").assertIsDisplayed()
    }

    @Test
    fun wrongPinClearsDotsShowsMessageAndKeysAreLargeEnough() {
        composeRule.setContent {
            OpenPosTheme {
                LockScreen(
                    displayName = "Thu ngân 01",
                    loginCode = "TH01",
                    onUnlock = { PosApiException(401, "UNAUTHORIZED", "bad pin") },
                    onSignOut = {},
                )
            }
        }

        for (digit in 0..9) {
            composeRule.onNodeWithContentDescription("Số $digit")
                .assertWidthIsAtLeast(64.dp)
                .assertHeightIsAtLeast(64.dp)
        }

        composeRule.onNodeWithContentDescription("Số 1").performClick()
        composeRule.onNodeWithContentDescription("Số 2").performClick()
        composeRule.onNodeWithContentDescription("Số 3").performClick()
        composeRule.onNodeWithContentDescription("Số 4").performClick()

        composeRule.onNodeWithContentDescription("4 chữ số đã nhập").assertIsDisplayed()
        composeRule.onNodeWithText("1234").assertDoesNotExist()

        composeRule.onNodeWithText("Mở khóa").performClick()
        composeRule.waitForIdle()

        composeRule.onNodeWithContentDescription("0 chữ số đã nhập").assertIsDisplayed()
        composeRule.onNodeWithText("Phiên đăng nhập không hợp lệ hoặc đã hết hạn.").assertIsDisplayed()
    }
}
