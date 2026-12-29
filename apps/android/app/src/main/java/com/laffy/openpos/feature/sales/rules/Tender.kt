package com.laffy.openpos.feature.sales.rules

private const val MAX_TENDER_SUGGESTIONS = 4
private const val MAX_TENDER_VND = 999_999_999L

private val VND_DENOMINATIONS_ASC = longArrayOf(
    1_000L,
    2_000L,
    5_000L,
    10_000L,
    20_000L,
    50_000L,
    100_000L,
    200_000L,
    500_000L,
)

fun changeDue(tenderedVnd: Long, totalVnd: Long): Long {
    return maxOf(0L, tenderedVnd - totalVnd)
}

fun isTenderSufficient(tenderedVnd: Long, totalVnd: Long): Boolean {
    if (totalVnd <= 0L) return false
    return tenderedVnd >= totalVnd
}

fun suggestTenders(totalVnd: Long): List<Long> {
    if (totalVnd <= 0L) return emptyList()

    val suggestions = mutableListOf(totalVnd)
    for (note in VND_DENOMINATIONS_ASC) {
        if (suggestions.size >= MAX_TENDER_SUGGESTIONS) break
        if (note > totalVnd) suggestions.add(note)
    }
    return suggestions
}

fun appendTenderKey(current: Long, key: String): Long {
    val base = current.coerceIn(0L, MAX_TENDER_VND)
    return when {
        key == "back" -> base / 10L
        key == "000" -> {
            if (base == 0L || base > MAX_TENDER_VND / 1_000L) base else base * 1_000L
        }
        key.length == 1 && key[0] in '0'..'9' -> {
            val digit = (key[0] - '0').toLong()
            if (base == 0L) {
                digit
            } else {
                val next = base * 10L + digit
                if (next > MAX_TENDER_VND) base else next
            }
        }
        else -> base
    }
}
