package com.laffy.openpos.ui.layout

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WindowLayoutTest {
    @Test
    fun `phone portrait widths are compact`() {
        listOf(320, 360, 420, 599).forEach { assertTrue("width $it", isCompactWidth(it)) }
    }

    @Test
    fun `tablet landscape widths are expanded`() {
        listOf(600, 800, 960, 1280).forEach { assertFalse("width $it", isCompactWidth(it)) }
    }
}
