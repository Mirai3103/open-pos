package com.laffy.openpos.feature.sales.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DineInIdsTest {
    private fun counter(): () -> String {
        var n = 0
        return { "id-${++n}" }
    }

    @Test
    fun startsEmpty() {
        assertEquals(
            DineInIds(commit = null, submit = null, pay = DineInPayState(id = null, method = null, checkId = null)),
            EMPTY_DINE_IN_IDS,
        )
    }

    @Test
    fun commitIdKeepsItsIdUntilCommitDone() {
        val mint = counter()
        val a = commitId(EMPTY_DINE_IN_IDS, mint)
        assertEquals("id-1", a.id)
        val b = commitId(a.ids, mint)
        assertEquals("id-1", b.id)
        assertNull(commitDone(b.ids).commit)
    }

    @Test
    fun sendFailedDraftClearsCommitWhileRetryAndDoneKeepIt() {
        val ids = DineInIds(
            commit = "c",
            submit = "s",
            pay = DineInPayState(id = "p", method = PaymentMethod.CASH, checkId = "k"),
        )
        assertEquals(ids.copy(commit = null), sendFailed(ids, SendFailureKind.DRAFT))
        assertEquals(ids, sendFailed(ids, SendFailureKind.RETRY))
        assertEquals(ids, sendFailed(ids, SendFailureKind.DONE))
    }

    @Test
    fun submitIdKeepsItsIdUntilSubmitDone() {
        val mint = counter()
        val a = submitId(EMPTY_DINE_IN_IDS, mint)
        assertEquals("id-1", a.id)
        val b = submitId(a.ids, mint)
        assertEquals("id-1", b.id)
        val done = submitDone(b.ids)
        assertNull(done.submit)
        assertEquals("id-2", submitId(done, mint).id)
    }

    @Test
    fun commitDoneAndSubmitDoneClearBothCommitAndSubmitWhileKeepingPay() {
        val ids = DineInIds(
            commit = "c",
            commitConfirmZero = true,
            submit = "s",
            pay = DineInPayState(id = "p", method = PaymentMethod.CASH, checkId = "k"),
        )
        val expected = ids.copy(commit = null, commitConfirmZero = false, submit = null)
        assertEquals(expected, commitDone(ids))
        assertEquals(expected, submitDone(ids))
    }

    @Test
    fun payForCheckOnEmptyStateMintsAndRecordsCheck() {
        val next = payForCheck(EMPTY_DINE_IN_IDS, "c1", counter())
        assertEquals(DineInPayState(id = "id-1", method = null, checkId = "c1"), next.pay)
    }

    @Test
    fun payForCheckForSameCheckKeepsIdAndMethod() {
        val mint = counter()
        val opened = payForCheck(EMPTY_DINE_IN_IDS, "c1", mint)
        val paid = payId(opened, PaymentMethod.CASH, mint).ids
        val again = payForCheck(paid, "c1", mint)
        assertEquals(DineInPayState(id = "id-2", method = PaymentMethod.CASH, checkId = "c1"), again.pay)
        assertEquals("id-3", mint())
    }

    @Test
    fun payForCheckForAnotherCheckMintsNewIdAndForgetsMethod() {
        val mint = counter()
        val paid = payId(payForCheck(EMPTY_DINE_IN_IDS, "c1", mint), PaymentMethod.CASH, mint).ids
        val next = payForCheck(paid, "c2", mint)
        assertEquals(DineInPayState(id = "id-3", method = null, checkId = "c2"), next.pay)
    }

    @Test
    fun payForCheckWithNullCheckMintsOnceAndKeepsIdOnRepeat() {
        val mint = counter()
        val a = payForCheck(EMPTY_DINE_IN_IDS, null, mint)
        assertEquals(DineInPayState(id = "id-1", method = null, checkId = null), a.pay)
        assertEquals("id-1", payForCheck(a, null, mint).pay.id)
    }

    @Test
    fun payIdKeepsSameMethodAndMintsFreshWhenSwitchingCashAndManualQr() {
        val mint = counter()
        val opened = payForCheck(EMPTY_DINE_IN_IDS, "c1", mint)
        val cash = payId(opened, PaymentMethod.CASH, mint)
        assertEquals("id-2", cash.id)
        assertEquals(DineInPayState(id = "id-2", method = PaymentMethod.CASH, checkId = "c1"), cash.ids.pay)

        val cashAgain = payId(cash.ids, PaymentMethod.CASH, mint)
        assertEquals("id-2", cashAgain.id)

        val qr = payId(cashAgain.ids, PaymentMethod.MANUAL_QR, mint)
        assertEquals("id-3", qr.id)
        assertEquals(DineInPayState(id = "id-3", method = PaymentMethod.MANUAL_QR, checkId = "c1"), qr.ids.pay)

        val backToCash = payId(qr.ids, PaymentMethod.CASH, mint)
        assertEquals("id-4", backToCash.id)
        assertEquals(DineInPayState(id = "id-4", method = PaymentMethod.CASH, checkId = "c1"), backToCash.ids.pay)
    }

    @Test
    fun nextPayRequestIdReusesOnlyWhenMethodMatchesAndIdPresent() {
        val mint = counter()
        val first = nextPayRequestId(PayRequestState(), PaymentMethod.CASH, mint)
        assertEquals(PayRequestIdResult(id = "id-1", method = PaymentMethod.CASH), first)

        val same = nextPayRequestId(PayRequestState(id = first.id, method = first.method), PaymentMethod.CASH, mint)
        assertEquals(first, same)

        val switched = nextPayRequestId(PayRequestState(id = first.id, method = first.method), PaymentMethod.MANUAL_QR, mint)
        assertEquals(PayRequestIdResult(id = "id-2", method = PaymentMethod.MANUAL_QR), switched)
    }

    @Test
    fun finishPaymentClearsPayAndKeepsCommitAndSubmit() {
        val ids = DineInIds(
            commit = "c",
            submit = "s",
            pay = DineInPayState(id = "p", method = PaymentMethod.CASH, checkId = "k"),
        )
        assertEquals(
            DineInIds(commit = "c", submit = "s", pay = DineInPayState(id = null, method = null, checkId = null)),
            finishPayment(ids),
        )
    }

    @Test
    fun sessionChangedEqualsEmptyState() {
        assertEquals(EMPTY_DINE_IN_IDS, sessionChanged())
    }

    @Test
    fun commitIdTracksConfirmZeroAndResetsFlagWhenCleared() {
        val mint = counter()
        val unconfirmed1 = commitId(EMPTY_DINE_IN_IDS, mint, confirmZero = false)
        assertEquals("id-1", unconfirmed1.id)
        assertEquals(false, unconfirmed1.ids.commitConfirmZero)

        val unconfirmed2 = commitId(unconfirmed1.ids, mint, confirmZero = false)
        assertEquals("id-1", unconfirmed2.id)

        val confirmed1 = commitId(unconfirmed2.ids, mint, confirmZero = true)
        assertEquals("id-2", confirmed1.id)
        assertEquals(true, confirmed1.ids.commitConfirmZero)

        val confirmed2 = commitId(confirmed1.ids, mint, confirmZero = true)
        assertEquals("id-2", confirmed2.id)

        // Replaying with confirmZero = false after confirmZero = true mints a fresh id
        val unconfirmedAfter = commitId(confirmed2.ids, mint, confirmZero = false)
        assertEquals("id-3", unconfirmedAfter.id)
        assertEquals(false, unconfirmedAfter.ids.commitConfirmZero)

        val clearedByDone = commitDone(confirmed2.ids)
        assertNull(clearedByDone.commit)
        assertEquals(false, clearedByDone.commitConfirmZero)

        val clearedByDraftFail = sendFailed(confirmed2.ids, SendFailureKind.DRAFT)
        assertNull(clearedByDraftFail.commit)
        assertEquals(false, clearedByDraftFail.commitConfirmZero)
    }
}
