package com.laffy.openpos.feature.sales.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class CheckoutIdsTest {
    private fun counter(): () -> String {
        var n = 0
        return { "id-${++n}" }
    }

    @Test
    fun commitAndSubmitIdsSurviveRetries() {
        val ids = CheckoutIds(counter())

        val commit1 = ids.commitId()
        val commit2 = ids.commitId()
        assertEquals("id-1", commit1)
        assertEquals(commit1, commit2)

        val submit1 = ids.submitId()
        val submit2 = ids.submitId()
        assertEquals("id-2", submit1)
        assertEquals(submit1, submit2)

        // paymentDone clears commit (and pay) while keeping an unlanded submit id
        ids.paymentDone()
        assertEquals(submit1, ids.submitId())
        val commitAfterDone = ids.commitId()
        assertNotEquals(commit1, commitAfterDone)
        assertEquals("id-3", commitAfterDone)

        // submitDone clears submit so the next submit mints a fresh id
        ids.submitDone()
        val submitAfterDone = ids.submitId()
        assertNotEquals(submit1, submitAfterDone)
        assertEquals("id-4", submitAfterDone)
    }

    @Test
    fun payIdFollowsItsPayload() {
        val ids = CheckoutIds(counter())

        val firstPayload = PayPayload(checkId = "c1", appliedVnd = 100_000L, tenderedVnd = 200_000L)
        val p1 = ids.payId(firstPayload)
        val p2 = ids.payId(firstPayload)
        assertEquals("id-1", p1)
        assertEquals(p1, p2)

        // Changing tendered amount mints a new id
        val changedTender = firstPayload.copy(tenderedVnd = 500_000L)
        val p3 = ids.payId(changedTender)
        assertEquals("id-2", p3)
        assertNotEquals(p1, p3)

        // Changing applied amount mints a new id
        val p4 = ids.payId(changedTender.copy(appliedVnd = 120_000L))
        assertEquals("id-3", p4)

        // Changing checkId mints a new id
        val p5 = ids.payId(changedTender.copy(checkId = "c2", appliedVnd = 120_000L))
        assertEquals("id-4", p5)

        // paymentDone clears the pay id as well
        ids.paymentDone()
        assertEquals("id-5", ids.payId(firstPayload))
    }

    @Test
    fun payIdMintsFreshWhenMethodSwitchesAndReusesOnRetry() {
        val ids = CheckoutIds(counter())

        val cashPayload = PayPayload(
            method = PaymentMethod.CASH,
            checkId = "c1",
            appliedVnd = 45_000L,
            tenderedVnd = 0L,
        )
        val qrPayload = PayPayload(
            method = PaymentMethod.MANUAL_QR,
            checkId = "c1",
            appliedVnd = 45_000L,
            tenderedVnd = 0L,
        )

        val cashId1 = ids.payId(cashPayload)
        val cashId2 = ids.payId(cashPayload)
        assertEquals("id-1", cashId1)
        assertEquals(cashId1, cashId2)

        val qrId1 = ids.payId(qrPayload)
        val qrId2 = ids.payId(qrPayload)
        assertEquals("id-2", qrId1)
        assertNotEquals(cashId1, qrId1)
        assertEquals(qrId1, qrId2)
    }

    @Test
    fun resetForgetsEveryId() {
        val ids = CheckoutIds(counter())
        val payload = PayPayload(checkId = "c1", appliedVnd = 50_000L, tenderedVnd = 50_000L)

        val commit = ids.commitId()
        val pay = ids.payId(payload)
        val submit = ids.submitId()

        ids.reset()

        assertNotEquals(commit, ids.commitId())
        assertNotEquals(pay, ids.payId(payload))
        assertNotEquals(submit, ids.submitId())
    }

    @Test
    fun resetCommitIdMintsNewCommitIdAndLeavesSubmitIdUntouched() {
        val ids = CheckoutIds(counter())

        val commit1 = ids.commitId()
        val submit1 = ids.submitId()

        ids.resetCommitId()

        val commit2 = ids.commitId()
        assertNotEquals(commit1, commit2)
        assertEquals(submit1, ids.submitId())
    }

    @Test
    fun commitIdReusesSameConfirmZeroFlagAndMintsFreshWhenFlagDiffers() {
        val ids = CheckoutIds(counter())

        val unconfirmed1 = ids.commitId(confirmZero = false)
        val unconfirmed2 = ids.commitId(confirmZero = false)
        assertEquals("id-1", unconfirmed1)
        assertEquals(unconfirmed1, unconfirmed2)

        val confirmed1 = ids.commitId(confirmZero = true)
        val confirmed2 = ids.commitId(confirmZero = true)
        assertEquals("id-2", confirmed1)
        assertNotEquals(unconfirmed1, confirmed1)
        assertEquals(confirmed1, confirmed2)

        // Switching back to confirmZero = false must mint a fresh id to avoid 409 REQUEST_CONFLICT
        val unconfirmedAfter = ids.commitId(confirmZero = false)
        assertEquals("id-3", unconfirmedAfter)
        assertNotEquals(confirmed1, unconfirmedAfter)

        // Reset clears confirmZero state too
        ids.commitId(confirmZero = true)
        ids.resetCommitId()
        assertEquals("id-5", ids.commitId(confirmZero = true))
    }
}
