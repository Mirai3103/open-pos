package com.laffy.openpos.core.format

/**
 * Formats whole Vietnamese dong with dot thousands separators, e.g. 35000 -> "35.000 đ".
 * Negative amounts keep the sign; [Long.MIN_VALUE] is handled without overflow.
 */
fun formatVnd(amount: Long): String {
    val digits = amount.toString().removePrefix("-")
    val grouped = buildString(digits.length + digits.length / 3) {
        for (index in digits.indices) {
            if (index > 0 && (digits.length - index) % 3 == 0) append('.')
            append(digits[index])
        }
    }
    return if (amount < 0) "-$grouped đ" else "$grouped đ"
}
