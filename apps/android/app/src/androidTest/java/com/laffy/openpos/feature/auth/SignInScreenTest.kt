package com.laffy.openpos.feature.auth

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Rule
import org.junit.Test

class SignInScreenTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun enterFourDigitPin() {
        composeRule.onNodeWithContentDescription("Số 1").performClick()
        composeRule.onNodeWithContentDescription("Số 2").performClick()
        composeRule.onNodeWithContentDescription("Số 3").performClick()
        composeRule.onNodeWithContentDescription("Số 4").performClick()
    }

    @Test
    fun declareCashier403ShowsNoCashierNoticeWithoutForbiddenFlash() {
        var notice by mutableStateOf<Int?>(null)

        composeRule.setContent {
            OpenPosTheme {
                SignInScreen(
                    serverUrl = "http://192.168.1.10:8080",
                    initialLoginCode = "TH01",
                    notice = notice,
                    onSignIn = { _, _ ->
                        notice = R.string.auth_no_cashier
                        PosApiException(403, "FORBIDDEN", "no cashier role")
                    },
                    onChangeServer = {},
                )
            }
        }

        enterFourDigitPin()
        composeRule.onNodeWithText("Đăng nhập").performClick()
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Tài khoản này không có quyền thu ngân.").assertIsDisplayed()
        composeRule.onNodeWithText("Bạn không có quyền thực hiện thao tác này.").assertDoesNotExist()
        composeRule.onNodeWithContentDescription("0 chữ số đã nhập").assertIsDisplayed()
    }

    @Test
    fun signIn403WithPriorNoticeStillDisplaysError() {
        var notice by mutableStateOf<Int?>(R.string.auth_no_cashier)

        composeRule.setContent {
            OpenPosTheme {
                SignInScreen(
                    serverUrl = "http://192.168.1.10:8080",
                    initialLoginCode = "TH01",
                    notice = notice,
                    onSignIn = { _, _ ->
                        notice = null
                        PosApiException(403, "FORBIDDEN", "disabled account")
                    },
                    onChangeServer = {},
                )
            }
        }

        composeRule.onNodeWithText("Tài khoản này không có quyền thu ngân.").assertIsDisplayed()
        enterFourDigitPin()
        composeRule.onNodeWithText("Đăng nhập").performClick()
        composeRule.waitForIdle()

        composeRule.onNodeWithText("Bạn không có quyền thực hiện thao tác này.").assertIsDisplayed()
        composeRule.onNodeWithText("Tài khoản này không có quyền thu ngân.").assertDoesNotExist()
        composeRule.onNodeWithContentDescription("0 chữ số đã nhập").assertIsDisplayed()
    }
}
