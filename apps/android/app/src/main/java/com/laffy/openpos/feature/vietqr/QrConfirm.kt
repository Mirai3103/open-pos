package com.laffy.openpos.feature.vietqr

/**
 * How long the manual QR receipt confirmation stays disabled after a QR first
 * appears so an accidental double-tap that committed the order cannot also
 * record the transfer before the customer scans.
 */
const val QR_CONFIRM_GUARD_MS = 1_000L

enum class QrAction { PREPARE, CONFIRM, IGNORE }

/**
 * Decides what a confirm tap does for the current VietQR state.
 */
fun decideQrAction(
    qr: PaymentQr,
    isCommitted: Boolean,
    guarded: Boolean,
): QrAction = when {
    qr is PaymentQr.NeedsCommit && !isCommitted -> QrAction.PREPARE
    qr is PaymentQr.Ready && !guarded -> QrAction.CONFIRM
    else -> QrAction.IGNORE
}
