package com.laffy.openpos.feature.vietqr

import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.VietQrBeneficiary

sealed interface PaymentQr {
    data object Unconfigured : PaymentQr
    data object NeedsCommit : PaymentQr
    data class Ready(
        val payload: String,
        val bankShortName: String,
        val accountNumber: String,
        val accountName: String,
        val reference: String,
        val amountVnd: Long,
    ) : PaymentQr
}

/**
 * Resolves what the VietQR panel shows. A QR is drawn only from a committed
 * Check: its balance is the server's figure and its Transfer Reference exists
 * only after Commit.
 */
fun buildPaymentQr(
    beneficiary: VietQrBeneficiary?,
    check: Check?,
    isCommitted: Boolean,
): PaymentQr {
    if (beneficiary == null || beneficiary.bankBin.isBlank() || beneficiary.accountNumber.isBlank()) {
        return PaymentQr.Unconfigured
    }
    val amountVnd = check?.balanceVnd ?: 0L
    val reference = check?.transferReference.orEmpty()
    if (!isCommitted || check == null || check.id.isBlank() || amountVnd <= 0L || reference.isBlank()) {
        return PaymentQr.NeedsCommit
    }
    return PaymentQr.Ready(
        payload = buildVietQrPayload(
            bin = beneficiary.bankBin,
            accountNumber = beneficiary.accountNumber,
            amountVnd = amountVnd,
            reference = reference,
        ),
        bankShortName = beneficiary.bankShortName,
        accountNumber = beneficiary.accountNumber,
        accountName = beneficiary.accountName,
        reference = reference,
        amountVnd = amountVnd,
    )
}

/**
 * Returns [check] with its balance replaced by the dialog's captured snapshot
 * total so the QR and the displayed total stay in lockstep while the dialog is open.
 */
fun withSnapshotAmount(check: Check?, snapshotVnd: Long): Check? =
    check?.copy(balanceVnd = snapshotVnd)
