package com.laffy.openpos.feature.shift.rules

import com.laffy.openpos.core.network.CompletedSaleCheck
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale

private val SHIFT_TIME_ONLY_FORMATTER: DateTimeFormatter =
    DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT)

private const val PLACEHOLDER_DASH = "—"
private const val SERVICE_MODE_TAKEAWAY = "TAKEAWAY"
private const val SERVICE_MODE_DINE_IN = "DINE_IN"
private const val MOVEMENT_REASON_OTHER = "OTHER"

/**
 * Omits empty 0 đ source check shells left behind when dine-in sessions are merged.
 * Falls back to [checks] unchanged if every check in the list is empty.
 */
fun visibleCompletedSaleChecks(checks: List<CompletedSaleCheck>): List<CompletedSaleCheck> {
    if (checks.size <= 1) return checks
    val nonEmpty = checks.filter { check ->
        check.allocations.any { !it.withdrawn } ||
            check.chargeVnd > 0L ||
            (check.baseChargeVnd ?: 0L) > 0L ||
            check.payments.isNotEmpty() ||
            check.refunds.isNotEmpty() ||
            check.discounts.any { it.amountVnd > 0L } ||
            check.chargeAdjustments.any { it.amountVnd > 0L }
    }
    return nonEmpty.ifEmpty { checks }
}

/**
 * Formats an order or session place label matching web `formatShiftPlaceLabel`:
 * - `TAKEAWAY` -> [takeawayLabel] ("Mang về")
 * - non-empty table names -> joined with `", "`
 * - `DINE_IN` with no tables -> [dineInLabel] ("Tại chỗ"), never `"—"`
 */
fun formatShiftPlaceLabel(
    serviceMode: String?,
    tableNames: List<String>,
    takeawayLabel: String,
    dineInLabel: String,
): String {
    if (serviceMode == SERVICE_MODE_TAKEAWAY) return takeawayLabel
    val cleaned = tableNames.map { it.trim() }.filter { it.isNotEmpty() }
    if (cleaned.isNotEmpty()) return cleaned.joinToString(", ")
    if (serviceMode == SERVICE_MODE_DINE_IN) return dineInLabel
    return PLACEHOLDER_DASH
}

fun formatOrderNumber(serviceNumber: String?): String {
    val trimmed = serviceNumber?.trim().orEmpty()
    if (trimmed.isEmpty()) return "#$PLACEHOLDER_DASH"
    return if (trimmed.startsWith("#")) trimmed else "#$trimmed"
}

fun formatMovementReasonText(
    baseLabel: String,
    reasonCode: String?,
    note: String?,
): String {
    val trimmedNote = note?.trim().orEmpty()
    if (trimmedNote.isEmpty()) return baseLabel
    return if (reasonCode == MOVEMENT_REASON_OTHER) trimmedNote else "$baseLabel ($trimmedNote)"
}

fun formatShiftTimeOnly(
    iso: String?,
    zoneId: ZoneId = ZoneId.systemDefault(),
): String {
    if (iso.isNullOrBlank()) return PLACEHOLDER_DASH
    return try {
        OffsetDateTime.parse(iso).atZoneSameInstant(zoneId).format(SHIFT_TIME_ONLY_FORMATTER)
    } catch (_: DateTimeParseException) {
        iso
    }
}
