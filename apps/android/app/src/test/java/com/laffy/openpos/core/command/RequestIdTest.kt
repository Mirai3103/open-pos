package com.laffy.openpos.core.command

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.UUID

class RequestIdTest {
    @Test
    fun isVersion7AndOrdersByTime() {
        val first = newRequestId(1000L)
        val second = newRequestId(2000L)

        val uuid = UUID.fromString(first)
        assertEquals(7, uuid.version())
        assertEquals(2, uuid.variant())
        assertTrue("Expected $first < $second", first < second)
    }
}
