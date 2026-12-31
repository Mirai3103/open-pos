package com.laffy.openpos.feature.sales.ui

import com.laffy.openpos.R
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.ServiceMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SalesDialogStateTest {
    private val addPicker = SalesDialog.Picker(
        PickerTarget.Add(MenuItem(id = "m-1", name = "Trà sữa", priceVnd = 30_000L)),
    )
    private val changeTables = SalesDialog.ChangeTables("s-1")
    private val merge = SalesDialog.Merge("s-1")
    private val withdraw = SalesDialog.WithdrawRound("s-1")
    private val cancelUnit = SalesDialog.CancelUnit(CancelUnitTarget("s-1", PreparationUnit(id = "u-1")))
    private val orderNote = SalesDialog.OrderNote("s-1")

    private fun session(id: String) = ServiceSession(id = id, serviceMode = "DINE_IN", state = "ACTIVE")

    @Test
    fun openResetsBusyAndError() {
        val state = SalesDialogState(dialog = merge, busy = true, errorRes = R.string.error_conflict)
        val next = state.open(changeTables)
        assertEquals(changeTables, next.dialog)
        assertFalse(next.busy)
        assertNull(next.errorRes)
    }

    @Test
    fun submitSuccessFailureAndCancelAreIdentityGuarded() {
        val idle = SalesDialogState.Idle.open(changeTables)
        val submitting = idle.submitting(changeTables)
        assertTrue(submitting.busy)
        assertNull(submitting.errorRes)

        // A second submit while busy is a no-op.
        assertEquals(submitting, submitting.submitting(changeTables))

        // Stale completions for a different dialog are ignored.
        assertEquals(submitting, submitting.failed(merge, R.string.error_generic))
        assertEquals(submitting, submitting.succeeded(merge))
        assertEquals(submitting, submitting.cancelled(merge))

        val failed = submitting.failed(changeTables, R.string.error_conflict)
        assertFalse(failed.busy)
        assertEquals(R.string.error_conflict, failed.errorRes)

        val resubmitting = failed.submitting(changeTables)
        assertTrue(resubmitting.busy)
        assertNull(resubmitting.errorRes)

        val cancelled = resubmitting.cancelled(changeTables)
        assertFalse(cancelled.busy)
        assertEquals(changeTables, cancelled.dialog)

        val succeeded = resubmitting.succeeded(changeTables)
        assertEquals(SalesDialogState.Idle, succeeded)
    }

    @Test
    fun dismissClearsIdleDialogOnly() {
        val idle = SalesDialogState.Idle.open(merge)
        assertEquals(SalesDialogState.Idle, idle.dismissed(merge))
        assertEquals(idle, idle.dismissed(changeTables))

        val busy = idle.submitting(merge)
        assertEquals(busy, busy.dismissed(merge))
    }

    @Test
    fun sessionSwitchClearsSessionDialogsButKeepsAddPicker() {
        val sessionDialogs = listOf(
            changeTables,
            merge,
            withdraw,
            cancelUnit,
            orderNote,
            SalesDialog.ConfirmCancel(ConfirmCancelRequest("s-1", ConfirmCancelKind.CLEAR_DRAFT)),
            SalesDialog.Discount(
                DiscountDialogRequest(
                    sessionId = "s-1",
                    target = com.laffy.openpos.feature.discount.ManualDiscountTarget.DraftBill("s-1"),
                    current = null,
                ),
            ),
        )
        for (dialog in sessionDialogs) {
            val reset = SalesDialogState(dialog = dialog, busy = true, errorRes = R.string.error_generic)
                .resetOnSessionChange("s-2")
            assertEquals(SalesDialogState.Idle, reset)
        }

        assertEquals(
            SalesDialogState(dialog = addPicker),
            SalesDialogState(dialog = addPicker, busy = true, errorRes = R.string.error_generic)
                .resetOnSessionChange("s-2"),
        )

        val line = com.laffy.openpos.core.network.DraftItem(
            id = "l-1",
            menuItemId = "m-1",
            name = "Trà sữa",
        )
        val opened = MenuItem(id = "m-1", name = "Trà sữa", priceVnd = 30_000L)
        val editPicker = SalesDialog.Picker(
            PickerTarget.Edit(
                sessionId = "s-1",
                line = line,
                opened = opened,
                edit = com.laffy.openpos.feature.sales.rules.openDraftLine(opened, line),
            ),
        )
        assertEquals(
            SalesDialogState.Idle,
            SalesDialogState(dialog = editPicker).resetOnSessionChange("s-2"),
        )
    }

    @Test
    fun sessionSwitchClearsOpenTableIdleForNonNullSessionOnly() {
        val idle = SalesDialogState(dialog = SalesDialog.OpenTableIdle)
        assertEquals(SalesDialogState.Idle, idle.resetOnSessionChange("s-1"))
        assertEquals(SalesDialogState(dialog = SalesDialog.OpenTableIdle), idle.resetOnSessionChange(null))
    }

    @Test
    fun visibleDialogMatchesCurrentSessionAndPreferredMode() {
        val current = session("s-1")
        assertEquals(changeTables, SalesDialogState(dialog = changeTables).visibleDialog(current, "s-1", ServiceMode.DINE_IN))
        assertNull(SalesDialogState(dialog = changeTables).visibleDialog(current, "s-2", ServiceMode.DINE_IN))
        assertNull(SalesDialogState(dialog = changeTables).visibleDialog(null, "s-1", ServiceMode.DINE_IN))
        assertEquals(addPicker, SalesDialogState(dialog = addPicker).visibleDialog(null, null, ServiceMode.TAKEAWAY))
        assertEquals(
            SalesDialog.OpenTableIdle,
            SalesDialogState(dialog = SalesDialog.OpenTableIdle).visibleDialog(null, null, ServiceMode.DINE_IN),
        )
        assertNull(
            SalesDialogState(dialog = SalesDialog.OpenTableIdle).visibleDialog(null, null, ServiceMode.TAKEAWAY),
        )
        assertNull(
            SalesDialogState(dialog = SalesDialog.OpenTableIdle).visibleDialog(current, "s-1", ServiceMode.DINE_IN),
        )
    }
}
