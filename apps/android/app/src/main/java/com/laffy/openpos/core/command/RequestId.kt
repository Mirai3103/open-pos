package com.laffy.openpos.core.command

import java.security.SecureRandom
import java.util.UUID

private val random = SecureRandom()

/** Generates a time-ordered UUIDv7 string (RFC 9562) for idempotent POS commands. */
fun newRequestId(nowMs: Long = System.currentTimeMillis()): String {
    val randA = random.nextLong() and 0x0FFFL
    val randB = random.nextLong() and 0x3FFFFFFFFFFFFFFFL
    val msb = ((nowMs and 0xFFFFFFFFFFFFL) shl 16) or (0x7L shl 12) or randA
    val lsb = (0x2L shl 62) or randB
    return UUID(msb, lsb).toString()
}
