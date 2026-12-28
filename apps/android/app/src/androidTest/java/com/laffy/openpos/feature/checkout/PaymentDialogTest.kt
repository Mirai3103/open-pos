package com.laffy.openpos.feature.checkout

import android.content.res.Configuration
import android.os.SystemClock
import android.view.KeyEvent
import android.view.MotionEvent
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.test.espresso.Espresso
import androidx.test.platform.app.InstrumentationRegistry
import com.laffy.openpos.R
import com.laffy.openpos.app.OrientationGuard
import com.laffy.openpos.ui.theme.OpenPosTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

class PaymentDialogTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun testConfig(orientation: Int): Configuration =
        Configuration().apply {
            this.orientation = orientation
            screenWidthDp = if (orientation == Configuration.ORIENTATION_LANDSCAPE) 1280 else 800
            screenHeightDp = if (orientation == Configuration.ORIENTATION_LANDSCAPE) 800 else 1280
        }

    private fun tapOutsideDialog() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val dm = instrumentation.targetContext.resources.displayMetrics
        val x = dm.widthPixels * 0.05f
        val y = dm.heightPixels * 0.5f
        val now = SystemClock.uptimeMillis()
        val down = MotionEvent.obtain(now, now, MotionEvent.ACTION_DOWN, x, y, 0)
        val up = MotionEvent.obtain(now, now + 50, MotionEvent.ACTION_UP, x, y, 0)
        instrumentation.sendPointerSync(down)
        instrumentation.sendPointerSync(up)
        down.recycle()
        up.recycle()
        composeRule.waitForIdle()
    }

    private fun pressSystemBack() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        instrumentation.sendKeyDownUpSync(KeyEvent.KEYCODE_BACK)
        composeRule.waitForIdle()
    }

    @Test
    fun shortTenderDisablesConfirm() {
        var state by mutableStateOf(
            CheckoutState.Collecting(
                totalVnd = 166_000L,
                tenderedVnd = 0L,
                working = false,
                outcomeUnknown = false,
                message = null,
            ),
        )
        var confirmed = false

        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = state,
                    onSetTender = { state = state.copy(tenderedVnd = it) },
                    onConfirm = { confirmed = true },
                    onResubmit = {},
                    onClose = {},
                    onNextCustomer = {},
                )
            }
        }

        composeRule.onNodeWithText("Xác nhận đã thu 166.000 đ").assertIsDisplayed().assertIsNotEnabled()

        composeRule.runOnIdle { state = state.copy(tenderedVnd = 100_000L) }
        composeRule.onNodeWithText("Xác nhận đã thu 166.000 đ").assertIsNotEnabled()

        composeRule.runOnIdle { state = state.copy(tenderedVnd = 166_000L) }
        composeRule.onNodeWithText("Xác nhận đã thu 166.000 đ").assertIsEnabled().performClick()
        assertTrue(confirmed)
    }

    @Test
    fun quickTenderShowsChangeAndEnablesConfirm() {
        var state by mutableStateOf(
            CheckoutState.Collecting(
                totalVnd = 166_000L,
                tenderedVnd = 0L,
                working = false,
                outcomeUnknown = false,
                message = null,
            ),
        )

        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = state,
                    onSetTender = { state = state.copy(tenderedVnd = it) },
                    onConfirm = {},
                    onResubmit = {},
                    onClose = {},
                    onNextCustomer = {},
                )
            }
        }

        composeRule.onNodeWithText("200.000 đ").performClick()
        composeRule.waitForIdle()

        assertEquals(200_000L, state.tenderedVnd)
        composeRule.onNodeWithText("34.000 đ").assertIsDisplayed()
        composeRule.onNodeWithText("Xác nhận đã thu 166.000 đ").assertIsEnabled()
    }

    @Test
    fun keypadAndBackspaceUpdateTender() {
        var state by mutableStateOf(
            CheckoutState.Collecting(
                totalVnd = 166_000L,
                tenderedVnd = 0L,
                working = false,
                outcomeUnknown = false,
                message = null,
            ),
        )

        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = state,
                    onSetTender = { state = state.copy(tenderedVnd = it) },
                    onConfirm = {},
                    onResubmit = {},
                    onClose = {},
                    onNextCustomer = {},
                )
            }
        }

        composeRule.onNodeWithText("2").performClick()
        composeRule.onNodeWithText("0").performClick()
        composeRule.onNodeWithText("0").performClick()
        composeRule.onNodeWithText("000").performClick()
        composeRule.waitForIdle()
        assertEquals(200_000L, state.tenderedVnd)

        composeRule.onNodeWithContentDescription("Xóa một số").performClick()
        composeRule.waitForIdle()
        assertEquals(20_000L, state.tenderedVnd)
    }

    @Test
    fun zeroBillShowsZeroMessageAndConfirmAndSubmit() {
        var confirmed = false
        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = CheckoutState.Collecting(
                        totalVnd = 0L,
                        tenderedVnd = 0L,
                        working = false,
                        outcomeUnknown = false,
                        message = null,
                    ),
                    onSetTender = {},
                    onConfirm = { confirmed = true },
                    onResubmit = {},
                    onClose = {},
                    onNextCustomer = {},
                )
            }
        }

        composeRule.onNodeWithText("Đơn 0 đ, không cần thu tiền.").assertIsDisplayed()
        composeRule.onNodeWithText("Xác nhận và gửi bếp").assertIsEnabled().performClick()
        assertTrue(confirmed)
    }

    @Test
    fun cannotDismissWhileWorking() {
        var dismissed = false
        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = CheckoutState.Collecting(
                        totalVnd = 166_000L,
                        tenderedVnd = 200_000L,
                        working = true,
                        outcomeUnknown = false,
                        message = null,
                    ),
                    onSetTender = {},
                    onConfirm = {},
                    onResubmit = {},
                    onClose = { dismissed = true },
                    onNextCustomer = {},
                )
            }
        }

        tapOutsideDialog()
        pressSystemBack()
        Espresso.pressBackUnconditionally()
        composeRule.waitForIdle()

        assertFalse(dismissed)
        composeRule.onNodeWithContentDescription("Đóng").assertIsNotEnabled()
        composeRule.onNodeWithText("Đang xử lý…").assertIsDisplayed()
    }

    @Test
    fun cannotDismissWhileOutcomeUnknown() {
        var dismissed = false
        var retried = false
        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = CheckoutState.Collecting(
                        totalVnd = 166_000L,
                        tenderedVnd = 200_000L,
                        working = false,
                        outcomeUnknown = true,
                        message = R.string.checkout_unknown_outcome,
                    ),
                    onSetTender = {},
                    onConfirm = { retried = true },
                    onResubmit = {},
                    onClose = { dismissed = true },
                    onNextCustomer = {},
                )
            }
        }

        tapOutsideDialog()
        pressSystemBack()
        composeRule.waitForIdle()

        assertFalse(dismissed)
        composeRule.onNodeWithContentDescription("Đóng").assertIsNotEnabled()
        composeRule.onNodeWithText(
            "Chưa rõ máy chủ đã ghi nhận tiền chưa. Bấm Thử lại, tiền sẽ không bị ghi hai lần.",
        ).assertIsDisplayed()
        composeRule.onNodeWithText("Thử lại").assertIsEnabled().performClick()
        assertTrue(retried)
    }

    @Test
    fun paidFailedSubmitShowsRetryWithoutFailingPayment() {
        var resubmitted = false
        var nextTapped = false
        composeRule.setContent {
            OpenPosTheme {
                PaymentDialog(
                    state = CheckoutState.Paid(
                        appliedVnd = 166_000L,
                        changeVnd = 34_000L,
                        submit = SubmitStatus.FAILED,
                        submitError = R.string.error_internal_error,
                    ),
                    onSetTender = {},
                    onConfirm = {},
                    onResubmit = { resubmitted = true },
                    onClose = {},
                    onNextCustomer = { nextTapped = true },
                )
            }
        }

        composeRule.onNodeWithText("34.000 đ").assertIsDisplayed()
        composeRule.onNodeWithText("Đã thu tiền nhưng chưa gửi được bếp.").assertIsDisplayed()
        composeRule.onNodeWithText("Gửi bếp lại").assertIsEnabled().performClick()
        assertTrue(resubmitted)
        composeRule.onNodeWithText("Khách tiếp theo").assertIsEnabled().performClick()
        assertTrue(nextTapped)
    }

    @Test
    fun rotatingToPortraitAndBackKeepsTender() {
        var config by mutableStateOf(testConfig(Configuration.ORIENTATION_LANDSCAPE))
        var state by mutableStateOf(
            CheckoutState.Collecting(
                totalVnd = 166_000L,
                tenderedVnd = 0L,
                working = false,
                outcomeUnknown = false,
                message = null,
            ),
        )

        composeRule.setContent {
            OpenPosTheme {
                CompositionLocalProvider(LocalConfiguration provides config) {
                    val isLandscape = LocalConfiguration.current.orientation != Configuration.ORIENTATION_PORTRAIT
                    OrientationGuard {
                        if (isLandscape) {
                            PaymentDialog(
                                state = state,
                                onSetTender = { state = state.copy(tenderedVnd = it) },
                                onConfirm = {},
                                onResubmit = {},
                                onClose = {},
                                onNextCustomer = {},
                            )
                        }
                    }
                }
            }
        }

        composeRule.onNodeWithText("200.000 đ").performClick()
        composeRule.waitForIdle()
        composeRule.onNodeWithText("34.000 đ").assertIsDisplayed()

        composeRule.runOnIdle {
            config = testConfig(Configuration.ORIENTATION_PORTRAIT)
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertIsDisplayed()
        composeRule.onNodeWithText("Thu tiền, đơn mang về").assertDoesNotExist()

        composeRule.runOnIdle {
            config = testConfig(Configuration.ORIENTATION_LANDSCAPE)
        }
        composeRule.onNodeWithText("Xoay ngang máy để bán hàng").assertDoesNotExist()
        composeRule.onNodeWithText("Thu tiền, đơn mang về").assertIsDisplayed()
        composeRule.onNodeWithText("34.000 đ").assertIsDisplayed()
    }
}
