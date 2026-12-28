package com.laffy.openpos.app

import android.content.res.Configuration
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.width
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import com.laffy.openpos.core.network.HealthStatus
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.connect.ConnectController
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Rule
import org.junit.Test

private class InMemoryAppPrefs : AppPrefs {
    override var serverUrl: String? = null
    override var token: String? = null
    override var lastLoginCode: String? = null
    override var activeSessionId: String? = null
}

class OrientationTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun testConfig(orientation: Int): Configuration =
        Configuration().apply {
            this.orientation = orientation
            screenWidthDp = if (orientation == Configuration.ORIENTATION_LANDSCAPE) 1280 else 800
            screenHeightDp = if (orientation == Configuration.ORIENTATION_LANDSCAPE) 800 else 1280
        }

    private fun newController(): ConnectController = ConnectController(InMemoryAppPrefs()) {
        HealthStatus("healthy", "up", "1.0.0", "2026-12-28T00:00:00Z")
    }

    @Test
    fun portraitShowsCoverAndPreservesTypedText() {
        var config by mutableStateOf(testConfig(Configuration.ORIENTATION_LANDSCAPE))
        val controller = newController()

        composeRule.setContent {
            OpenPosTheme {
                CompositionLocalProvider(LocalConfiguration provides config) {
                    OpenPosApp(
                        serverUrl = null,
                        connectController = controller,
                        onConnected = {},
                        onChangeServer = {},
                    )
                }
            }
        }

        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("Địa chỉ máy chủ").performTextInput("192.168.1.10:8080")
        composeRule.onNodeWithText("192.168.1.10:8080").assertIsDisplayed()

        composeRule.runOnIdle {
            config = testConfig(Configuration.ORIENTATION_PORTRAIT)
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertIsDisplayed()
        composeRule.onNodeWithText("Địa chỉ máy chủ").assertDoesNotExist()

        composeRule.runOnIdle {
            config = testConfig(Configuration.ORIENTATION_LANDSCAPE)
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("192.168.1.10:8080").assertIsDisplayed()
    }

    @Test
    fun landscapeWithTallMeasuredBoxDoesNotShowCover() {
        val controller = newController()

        composeRule.setContent {
            OpenPosTheme {
                CompositionLocalProvider(
                    LocalConfiguration provides testConfig(Configuration.ORIENTATION_LANDSCAPE),
                ) {
                    Box(modifier = Modifier.width(300.dp).height(600.dp)) {
                        OpenPosApp(
                            serverUrl = null,
                            connectController = controller,
                            onConnected = {},
                            onChangeServer = {},
                        )
                    }
                }
            }
        }

        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("Địa chỉ máy chủ").assertIsDisplayed()
    }

    @Test
    fun portraitCoverPreservesComposeLocalState() {
        var config by mutableStateOf(testConfig(Configuration.ORIENTATION_LANDSCAPE))

        composeRule.setContent {
            OpenPosTheme {
                CompositionLocalProvider(LocalConfiguration provides config) {
                    OrientationGuard {
                        var typed by remember { mutableStateOf("") }
                        OutlinedTextField(
                            value = typed,
                            onValueChange = { typed = it },
                            label = { Text("Ghi chú tạm") },
                        )
                    }
                }
            }
        }

        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("Ghi chú tạm").performTextInput("Ít đường")
        composeRule.onNodeWithText("Ít đường").assertIsDisplayed()

        composeRule.runOnIdle {
            config = testConfig(Configuration.ORIENTATION_PORTRAIT)
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertIsDisplayed()
        composeRule.onNodeWithText("Ghi chú tạm").assertDoesNotExist()

        composeRule.runOnIdle {
            config = testConfig(Configuration.ORIENTATION_LANDSCAPE)
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("Ít đường").assertIsDisplayed()
    }
}
