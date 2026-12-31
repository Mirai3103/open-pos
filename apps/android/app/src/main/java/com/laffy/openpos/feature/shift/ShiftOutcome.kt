package com.laffy.openpos.feature.shift

import androidx.annotation.StringRes

/**
 * Typed result of one Sales Shift write command.
 *
 * - [Approved]: the server accepted the command and [data] is its projection.
 * - [RetryApproval]: Manager approval failed (for example a wrong or missing
 *   Manager PIN) without rejecting the command intent; the dialog keeps the
 *   same intent and retry preserves its `request_id`.
 * - [OutcomeUnknown]: no response or a gateway failure; the command may have
 *   been applied, so an identical retry must preserve its `request_id`.
 * - [Rejected]: the server or local gate rejected the command permanently
 *   (4xx/409 or a single-flight conflict); the next attempt mints a fresh id.
 */
sealed interface ShiftOutcome<out T> {
    data class Approved<out T>(val data: T) : ShiftOutcome<T>

    sealed interface Failure : ShiftOutcome<Nothing> {
        @get:StringRes
        val messageRes: Int
    }

    data class RetryApproval(@get:StringRes override val messageRes: Int) : Failure
    data class OutcomeUnknown(@get:StringRes override val messageRes: Int) : Failure
    data class Rejected(@get:StringRes override val messageRes: Int) : Failure
}
