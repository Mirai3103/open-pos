package com.laffy.openpos.feature.shift.rules

const val MAX_SHIFT_AMOUNT_VND: Long = 2_147_483_647L
const val MAX_SHIFT_NOTE_LENGTH: Int = 500

val VND_DENOMINATIONS: List<Long> = listOf(
    500_000L,
    200_000L,
    100_000L,
    50_000L,
    20_000L,
    10_000L,
    5_000L,
    2_000L,
    1_000L,
)

fun calculateDenominationTotal(counts: Map<Long, Int>): Long {
    var total = 0L
    for ((denom, rawCount) in counts) {
        if (denom <= 0L || rawCount <= 0) continue
        total += denom * rawCount.toLong()
    }
    return total
}

fun adjustDenominationCount(
    counts: Map<Long, Int>,
    denom: Long,
    delta: Int,
): Map<Long, Int> {
    if (denom !in VND_DENOMINATIONS) return counts
    val current = (counts[denom] ?: 0).coerceAtLeast(0)
    val nextLong = (current.toLong() + delta.toLong()).coerceIn(0L, Int.MAX_VALUE.toLong())
    val next = nextLong.toInt()
    if (next == current) return counts
    val candidate = counts.toMutableMap().apply {
        if (next == 0) remove(denom) else put(denom, next)
    }
    return if (calculateDenominationTotal(candidate) <= MAX_SHIFT_AMOUNT_VND) candidate else counts
}

fun isValidShiftAmount(amountVnd: Long, allowZero: Boolean = true): Boolean {
    val min = if (allowZero) 0L else 1L
    return amountVnd in min..MAX_SHIFT_AMOUNT_VND
}

fun appendShiftAmountDigit(current: Long, digit: Int): Long {
    if (digit !in 0..9) return current
    val safe = current.coerceAtLeast(0L)
    if (safe > (MAX_SHIFT_AMOUNT_VND - digit) / 10L) return safe
    return safe * 10L + digit
}

fun appendTripleZero(current: Long): Long {
    val safe = current.coerceAtLeast(0L)
    if (safe == 0L) return 0L
    if (safe > MAX_SHIFT_AMOUNT_VND / 1_000L) return safe
    return safe * 1_000L
}
