package com.laffy.openpos.feature.vietqr

import org.junit.Assert.assertEquals
import org.junit.Test

class QrConfirmTest {
    private val readyQr = PaymentQr.Ready(
        payload = "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
        bankShortName = "MBBank",
        accountNumber = "0987654321",
        accountName = "NGUYEN THU NGAN",
        reference = "MAY7K3QX9",
        amountVnd = 45_000L,
    )

    @Test
    fun guardsForOneSecond() {
        assertEquals(1_000L, QR_CONFIRM_GUARD_MS)
    }

    @Test
    fun preparesFromUncommittedDraft() {
        assertEquals(QrAction.PREPARE, decideQrAction(PaymentQr.NeedsCommit, isCommitted = false, guarded = false))
        assertEquals(QrAction.PREPARE, decideQrAction(PaymentQr.NeedsCommit, isCommitted = false, guarded = true))
    }

    @Test
    fun ignoresConfirmWhileGuarded() {
        assertEquals(QrAction.IGNORE, decideQrAction(readyQr, isCommitted = true, guarded = true))
    }

    @Test
    fun confirmsOnceGuardExpires() {
        assertEquals(QrAction.CONFIRM, decideQrAction(readyQr, isCommitted = true, guarded = false))
    }

    @Test
    fun ignoresUnconfiguredAndCommittedNeedsCommit() {
        assertEquals(QrAction.IGNORE, decideQrAction(PaymentQr.Unconfigured, isCommitted = false, guarded = false))
        assertEquals(QrAction.IGNORE, decideQrAction(PaymentQr.Unconfigured, isCommitted = true, guarded = false))
        assertEquals(QrAction.IGNORE, decideQrAction(PaymentQr.NeedsCommit, isCommitted = true, guarded = false))
        assertEquals(QrAction.IGNORE, decideQrAction(PaymentQr.NeedsCommit, isCommitted = true, guarded = true))
    }
}
