package com.laffy.openpos.feature.vietqr

import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.VietQrBeneficiary
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PaymentQrTest {
    private val beneficiary = VietQrBeneficiary(
        bankBin = "970422",
        bankShortName = "MBBank",
        accountNumber = "0987654321",
        accountName = "NGUYEN THU NGAN",
    )

    private val check = Check(
        id = "c1",
        balanceVnd = 45_000L,
        transferReference = "MAY7K3QX9",
    )

    @Test
    fun unconfiguredWhenBeneficiaryIsMissingOrBlank() {
        assertEquals(PaymentQr.Unconfigured, buildPaymentQr(null, check, isCommitted = true))
        assertEquals(
            PaymentQr.Unconfigured,
            buildPaymentQr(beneficiary.copy(bankBin = ""), check, isCommitted = true),
        )
        assertEquals(
            PaymentQr.Unconfigured,
            buildPaymentQr(beneficiary.copy(accountNumber = "  "), check, isCommitted = true),
        )
    }

    @Test
    fun needsCommitWhenCheckMissingOrNotCommitted() {
        assertEquals(PaymentQr.NeedsCommit, buildPaymentQr(beneficiary, null, isCommitted = false))
        assertEquals(PaymentQr.NeedsCommit, buildPaymentQr(beneficiary, check, isCommitted = false))
    }

    @Test
    fun needsCommitWhenCommittedCheckHasNoBalanceOrReferenceOrId() {
        assertEquals(
            PaymentQr.NeedsCommit,
            buildPaymentQr(beneficiary, check.copy(balanceVnd = 0L), isCommitted = true),
        )
        assertEquals(
            PaymentQr.NeedsCommit,
            buildPaymentQr(beneficiary, check.copy(balanceVnd = -1_000L), isCommitted = true),
        )
        assertEquals(
            PaymentQr.NeedsCommit,
            buildPaymentQr(beneficiary, check.copy(transferReference = null), isCommitted = true),
        )
        assertEquals(
            PaymentQr.NeedsCommit,
            buildPaymentQr(beneficiary, check.copy(transferReference = "   "), isCommitted = true),
        )
        assertEquals(
            PaymentQr.NeedsCommit,
            buildPaymentQr(beneficiary, check.copy(id = ""), isCommitted = true),
        )
    }

    @Test
    fun readyWithPayloadAndBeneficiaryDetailsWhenCommitted() {
        assertEquals(
            PaymentQr.Ready(
                payload = "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
                bankShortName = "MBBank",
                accountNumber = "0987654321",
                accountName = "NGUYEN THU NGAN",
                reference = "MAY7K3QX9",
                amountVnd = 45_000L,
            ),
            buildPaymentQr(beneficiary, check, isCommitted = true),
        )
    }

    @Test
    fun encodesDiscountedBalanceRatherThanBaseCharge() {
        val discounted = Check(
            id = "c-disc",
            baseChargeVnd = 200_000L,
            discountVnd = 38_000L,
            chargeVnd = 162_000L,
            balanceVnd = 162_000L,
            transferReference = "MAY7K3QX9",
        )
        val qr = buildPaymentQr(beneficiary, discounted, isCommitted = true) as PaymentQr.Ready
        assertEquals(162_000L, qr.amountVnd)
        assertTrue(qr.payload.contains("5406162000"))
        assertFalse(qr.payload.contains("200000"))
    }

    @Test
    fun withSnapshotAmountReplacesBalanceAndPassesNullThrough() {
        assertEquals(check.copy(balanceVnd = 10_000L), withSnapshotAmount(check, 10_000L))
        assertNull(withSnapshotAmount(null, 10_000L))

        val live = check.copy(balanceVnd = 60_000L)
        val qr = buildPaymentQr(beneficiary, withSnapshotAmount(live, 45_000L), isCommitted = true)
        assertEquals(45_000L, (qr as PaymentQr.Ready).amountVnd)
    }
}
