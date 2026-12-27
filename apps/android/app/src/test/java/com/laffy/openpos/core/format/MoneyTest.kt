package com.laffy.openpos.core.format

import org.junit.Assert.assertEquals
import org.junit.Test

class MoneyTest {
    @Test
    fun formatsWholeVndWithDotSeparators() {
        assertEquals("0 đ", formatVnd(0))
        assertEquals("999 đ", formatVnd(999))
        assertEquals("1.000 đ", formatVnd(1_000))
        assertEquals("35.000 đ", formatVnd(35_000))
        assertEquals("105.000 đ", formatVnd(105_000))
        assertEquals("1.234.567 đ", formatVnd(1_234_567))
    }

    @Test
    fun keepsNegativeSign() {
        assertEquals("-5.000 đ", formatVnd(-5_000))
        assertEquals("-9.223.372.036.854.775.808 đ", formatVnd(Long.MIN_VALUE))
    }
}
