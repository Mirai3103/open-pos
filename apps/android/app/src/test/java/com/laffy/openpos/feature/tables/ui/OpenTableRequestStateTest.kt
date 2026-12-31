package com.laffy.openpos.feature.tables.ui

import com.laffy.openpos.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class OpenTableRequestStateTest {
    @Test
    fun submitClearsPriorErrorAndFailureClearsBusy() {
        val idle = OpenTableRequestState(errorRes = R.string.error_conflict)
        val submitting = idle.submitting()
        assertTrue(submitting.submitting)
        assertEquals(null, submitting.errorRes)

        val failed = submitting.failed(R.string.error_conflict)
        assertFalse(failed.submitting)
        assertEquals(R.string.error_conflict, failed.errorRes)

        val cancelled = submitting.cancelled()
        assertFalse(cancelled.submitting)
        assertEquals(null, cancelled.errorRes)

        assertEquals(OpenTableRequestState(), failed.cleared())
    }
}
