package com.laffy.openpos.feature.vietqr

private const val NAPAS_GUID = "A000000727"
private const val SERVICE_TO_ACCOUNT = "QRIBFTTA"

private fun field(id: String, value: String): String {
    require(value.length <= 99) { "VietQR field $id is longer than 99 characters" }
    return id + value.length.toString().padStart(2, '0') + value
}

/** CRC-16/CCITT-FALSE over the UTF-8 bytes, as 4 uppercase hex digits. */
fun crc16Ccitt(input: String): String {
    var crc = 0xFFFF
    for (byte in input.toByteArray(Charsets.UTF_8)) {
        crc = crc xor ((byte.toInt() and 0xFF) shl 8)
        repeat(8) {
            crc = if ((crc and 0x8000) != 0) {
                ((crc shl 1) xor 0x1021) and 0xFFFF
            } else {
                (crc shl 1) and 0xFFFF
            }
        }
    }
    return crc.toString(16).uppercase().padStart(4, '0')
}

/**
 * Builds an EMVCo / NAPAS VietQR payload for a bank transfer to the cafe's
 * account so the QR works offline without Internet (ADR-069).
 */
fun buildVietQrPayload(
    bin: String,
    accountNumber: String,
    amountVnd: Long,
    reference: String,
): String {
    require(amountVnd > 0L) { "VietQR amount must be a positive whole number of VND" }
    val beneficiary = field("00", bin) + field("01", accountNumber)
    val merchant = field("00", NAPAS_GUID) + field("01", beneficiary) + field("02", SERVICE_TO_ACCOUNT)
    val body = field("00", "01") +
        field("01", "12") +
        field("38", merchant) +
        field("53", "704") +
        field("54", amountVnd.toString()) +
        field("58", "VN") +
        field("62", field("08", reference)) +
        "6304"
    return body + crc16Ccitt(body)
}
