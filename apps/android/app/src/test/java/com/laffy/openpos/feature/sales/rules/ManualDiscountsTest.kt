package com.laffy.openpos.feature.sales.rules

import com.laffy.openpos.R
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.Payment
import com.laffy.openpos.core.network.ServiceSession
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ManualDiscountsTest {
    @Test
    fun constantsAndQuickPresetsMatchContract() {
        assertEquals("PERCENT", ManualDiscountKind.PERCENT.wireValue)
        assertEquals("FIXED", ManualDiscountKind.FIXED.wireValue)
        assertEquals(200, MAX_MANUAL_DISCOUNT_REASON_LENGTH)
        assertEquals(200, MAX_ORDER_NOTE_LENGTH)
        assertEquals(listOf(10L, 20L, 50L, 100L), QUICK_PERCENT_PRESETS)
        assertEquals(listOf(ManualDiscountScope.ITEM, ManualDiscountScope.BILL), ManualDiscountScope.entries)
    }

    @Test
    fun validateManualDiscountAcceptsValidPercentAndFixed() {
        assertEquals(
            ManualDiscountValidation.Valid(value = 20L, reason = "Khách quen"),
            validateManualDiscount(ManualDiscountKind.PERCENT, " 20 ", "  Khách quen  "),
        )
        assertEquals(
            ManualDiscountValidation.Valid(value = 100L, reason = "Mời"),
            validateManualDiscount(ManualDiscountKind.PERCENT, "100", "Mời"),
        )
        assertEquals(
            ManualDiscountValidation.Valid(value = 15_000L, reason = "Ưu đãi khai trương"),
            validateManualDiscount(ManualDiscountKind.FIXED, "15000", "Ưu đãi khai trương"),
        )
    }

    @Test
    fun validateManualDiscountValidatesReasonBeforeValueAndCountsCodePoints() {
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_reason_required),
            validateManualDiscount(ManualDiscountKind.PERCENT, "", "   "),
        )

        val emoji = "\uD83D\uDE00" // 2 UTF-16 code units, 1 code point
        assertEquals(
            ManualDiscountValidation.Valid(value = 10L, reason = emoji.repeat(200)),
            validateManualDiscount(ManualDiscountKind.PERCENT, "10", emoji.repeat(200)),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_reason_too_long),
            validateManualDiscount(ManualDiscountKind.PERCENT, "10", emoji.repeat(201)),
        )
    }

    @Test
    fun validateManualDiscountRejectsInvalidValues() {
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_value_required),
            validateManualDiscount(ManualDiscountKind.PERCENT, "  ", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_percent_format),
            validateManualDiscount(ManualDiscountKind.PERCENT, "10.5", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_fixed_format),
            validateManualDiscount(ManualDiscountKind.FIXED, "10.000", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_fixed_format),
            validateManualDiscount(ManualDiscountKind.FIXED, "-5000", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_percent_format),
            validateManualDiscount(ManualDiscountKind.PERCENT, "\u0661\u0660", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_percent_range),
            validateManualDiscount(ManualDiscountKind.PERCENT, "0", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_percent_range),
            validateManualDiscount(ManualDiscountKind.PERCENT, "101", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_percent_range),
            validateManualDiscount(ManualDiscountKind.PERCENT, "99999999999999999999999", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_fixed_positive),
            validateManualDiscount(ManualDiscountKind.FIXED, "0", "Lý do"),
        )
        assertEquals(
            ManualDiscountValidation.Invalid(R.string.manual_discount_error_fixed_positive),
            validateManualDiscount(ManualDiscountKind.FIXED, "99999999999999999999999", "Lý do"),
        )
    }

    @Test
    fun validateManualDiscountValueChecksValueIndependentlyOfReason() {
        assertNull(validateManualDiscountValue(ManualDiscountKind.PERCENT, "10"))
        assertNull(validateManualDiscountValue(ManualDiscountKind.FIXED, "5000"))
        assertEquals(
            R.string.manual_discount_error_percent_range,
            validateManualDiscountValue(ManualDiscountKind.PERCENT, "101"),
        )
        assertEquals(
            R.string.manual_discount_error_fixed_positive,
            validateManualDiscountValue(ManualDiscountKind.FIXED, "0"),
        )
        assertEquals(
            R.string.manual_discount_error_value_required,
            validateManualDiscountValue(ManualDiscountKind.PERCENT, " "),
        )
    }

    @Test
    fun validateOrderNoteAllowsBlankTrimsAndCountsCodePoints() {
        assertEquals(OrderNoteValidation.Valid(""), validateOrderNote("   "))
        assertEquals(OrderNoteValidation.Valid("Không lấy ống hút"), validateOrderNote("  Không lấy ống hút  "))

        val ice = "\uD83E\uDDCA" // 1 code point, 2 UTF-16 chars
        assertEquals(OrderNoteValidation.Valid(ice.repeat(200)), validateOrderNote(ice.repeat(200)))
        assertEquals(
            OrderNoteValidation.Invalid(R.string.order_note_error_too_long),
            validateOrderNote(ice.repeat(201)),
        )
    }

    @Test
    fun formatManualDiscountSummaryFormatsPercentFixedAndEmpty() {
        assertEquals("", formatManualDiscountSummary(null))
        assertEquals("", formatManualDiscountSummary(ManualDiscount("PERCENT", 0L, "Lý do")))
        assertEquals("", formatManualDiscountSummary(ManualDiscount("FIXED", -1000L, "Lý do")))
        assertEquals("20%", formatManualDiscountSummary(ManualDiscount("PERCENT", 20L, "Khách quen")))
        assertEquals("35.000 đ", formatManualDiscountSummary(ManualDiscount("FIXED", 35_000L, "Phiếu giảm")))
    }

    @Test
    fun isCheckDiscountsLockedCoversNullStateFlagReceivedAndPayments() {
        assertTrue(isCheckDiscountsLocked(null))
        assertFalse(isCheckDiscountsLocked(Check(id = "c-1", state = "OPEN")))
        assertTrue(isCheckDiscountsLocked(Check(id = "c-1", state = "SETTLED")))
        assertTrue(isCheckDiscountsLocked(Check(id = "c-1", state = "OPEN", discountsLocked = true)))
        assertTrue(isCheckDiscountsLocked(Check(id = "c-1", state = "OPEN", effectiveReceivedVnd = 10_000L)))
        assertTrue(
            isCheckDiscountsLocked(
                Check(id = "c-1", state = "OPEN", payments = listOf(Payment(id = "p-1", appliedAmountVnd = 0L))),
            ),
        )
    }

    @Test
    fun latestOpenCheckSelectsNewestCreatedAtIgnoringMergedAndHandlingTiesAndMissingTimestamps() {
        assertNull(latestOpenCheck(null))
        assertNull(latestOpenCheck(ServiceSession(id = "s-1")))

        val older = Check(id = "c-old", state = "OPEN", createdAt = "2026-12-29T01:00:00Z")
        val newer = Check(id = "c-new", state = "OPEN", createdAt = "2026-12-29T02:00:00Z")
        val merged = Check(id = "c-merged", state = "MERGED", createdAt = "2026-12-29T03:00:00Z")
        val settled = Check(id = "c-settled", state = "SETTLED", createdAt = "2026-12-29T04:00:00Z")
        val missing = Check(id = "c-missing", state = "OPEN", createdAt = null)
        val tieA = Check(id = "c-tie-a", state = "OPEN", createdAt = "2026-12-29T02:00:00Z")
        val tieB = Check(id = "c-tie-b", state = "OPEN", createdAt = "2026-12-29T02:00:00Z")

        val session = ServiceSession(
            id = "s-1",
            checks = listOf(newer, older, merged, settled, missing),
        )
        assertEquals("c-new", latestOpenCheck(session)?.id)

        val tied = ServiceSession(id = "s-2", checks = listOf(tieA, tieB))
        assertEquals("c-tie-b", latestOpenCheck(tied)?.id)

        val missingFirst = ServiceSession(id = "s-3", checks = listOf(missing, older))
        assertEquals("c-old", latestOpenCheck(missingFirst)?.id)

        val bothMissing = ServiceSession(
            id = "s-4",
            checks = listOf(
                Check(id = "c-1", state = "OPEN", createdAt = null),
                Check(id = "c-2", state = "OPEN", createdAt = "not-a-timestamp"),
            ),
        )
        assertEquals("c-2", latestOpenCheck(bothMissing)?.id)
    }

    @Test
    fun resolveBillDiscountTargetAndStrandedDraftDiscount() {
        assertEquals(BillDiscountTarget.None, resolveBillDiscountTarget(null))
        assertEquals(BillDiscountTarget.None, resolveBillDiscountTarget(ServiceSession(id = "s-0")))

        val draftDiscount = ManualDiscount("PERCENT", 10L, "Nháp")
        val checkDiscount = ManualDiscount("FIXED", 5_000L, "Hóa đơn")

        val newCheckDraft = ServiceSession(
            id = "s-1",
            draft = Draft(state = "EDITABLE", checkTarget = "NEW_CHECK", manualDiscount = draftDiscount),
            checks = listOf(Check(id = "c-open", state = "OPEN", manualDiscount = checkDiscount)),
        )
        assertEquals(
            BillDiscountTarget.DraftTarget("s-1", draftDiscount),
            resolveBillDiscountTarget(newCheckDraft),
        )
        assertNull(strandedDraftDiscount(newCheckDraft))

        val currentUnpaidWithOpenCheck = ServiceSession(
            id = "s-2",
            draft = Draft(state = "EDITABLE", checkTarget = "CURRENT_UNPAID", manualDiscount = draftDiscount),
            checks = listOf(Check(id = "c-open", state = "OPEN", manualDiscount = checkDiscount)),
        )
        assertEquals(
            BillDiscountTarget.CheckTarget("c-open", checkDiscount),
            resolveBillDiscountTarget(currentUnpaidWithOpenCheck),
        )
        assertEquals(draftDiscount, strandedDraftDiscount(currentUnpaidWithOpenCheck))

        val defaultCheckTargetWithLockedCheck = ServiceSession(
            id = "s-3",
            draft = Draft(state = "EDITABLE", checkTarget = null, manualDiscount = draftDiscount),
            checks = listOf(Check(id = "c-locked", state = "OPEN", discountsLocked = true)),
        )
        assertEquals(BillDiscountTarget.Locked, resolveBillDiscountTarget(defaultCheckTargetWithLockedCheck))
        assertEquals(draftDiscount, strandedDraftDiscount(defaultCheckTargetWithLockedCheck))

        val draftWithNoOpenCheck = ServiceSession(
            id = "s-4",
            draft = Draft(state = "EDITABLE", checkTarget = "CURRENT_UNPAID", manualDiscount = draftDiscount),
            checks = listOf(Check(id = "c-settled", state = "SETTLED")),
        )
        assertEquals(
            BillDiscountTarget.DraftTarget("s-4", draftDiscount),
            resolveBillDiscountTarget(draftWithNoOpenCheck),
        )
        assertNull(strandedDraftDiscount(draftWithNoOpenCheck))

        val noDraftWithOpenCheck = ServiceSession(
            id = "s-5",
            checks = listOf(Check(id = "c-open", state = "OPEN", manualDiscount = checkDiscount)),
        )
        assertEquals(
            BillDiscountTarget.CheckTarget("c-open", checkDiscount),
            resolveBillDiscountTarget(noDraftWithOpenCheck),
        )
        assertNull(strandedDraftDiscount(noDraftWithOpenCheck))

        val nonEditableDraftWithOpenCheck = ServiceSession(
            id = "s-6",
            draft = Draft(state = "COMMITTED", checkTarget = "NEW_CHECK", manualDiscount = draftDiscount),
            checks = listOf(Check(id = "c-open", state = "OPEN")),
        )
        assertEquals(
            BillDiscountTarget.CheckTarget("c-open", null),
            resolveBillDiscountTarget(nonEditableDraftWithOpenCheck),
        )
        assertNull(strandedDraftDiscount(nonEditableDraftWithOpenCheck))
    }

    @Test
    fun zeroConfirmCheckForItemPrefersExclusiveActiveAllocationCheck() {
        val sharedCheck = Check(
            id = "c-shared",
            state = "OPEN",
            allocations = listOf(
                Allocation(id = "a-1", name = "Cà phê", committedItemId = "ci-1"),
                Allocation(id = "a-2", name = "Trà", committedItemId = "ci-2"),
            ),
        )
        val exclusiveCheck = Check(
            id = "c-exclusive",
            state = "OPEN",
            allocations = listOf(
                Allocation(id = "a-3", name = "Cà phê", committedItemId = "ci-1"),
                Allocation(id = "a-4", name = "Bánh", committedItemId = "ci-3", withdrawn = true),
            ),
        )
        val session = ServiceSession(id = "s-1", checks = listOf(sharedCheck, exclusiveCheck))
        assertEquals("c-exclusive", zeroConfirmCheckForItem(session, "ci-1")?.id)
        assertEquals("c-shared", zeroConfirmCheckForItem(session, "ci-2")?.id)
        assertNull(zeroConfirmCheckForItem(session, "ci-missing"))
    }

    @Test
    fun zeroConfirmDiscountAmountVndUsesTargetCheckThenDraftEstimate() {
        val check = Check(id = "c-1", state = "OPEN", chargeVnd = 35_000L, discountVnd = 10_000L)
        assertEquals(45_000L, zeroConfirmDiscountAmountVnd(null, check))

        val negativeCheck = Check(id = "c-2", state = "OPEN", chargeVnd = 0L, discountVnd = -5_000L)
        assertEquals(0L, zeroConfirmDiscountAmountVnd(null, negativeCheck))

        val sessionWithEstimate = ServiceSession(
            id = "s-1",
            draft = Draft(
                state = "EDITABLE",
                estimate = Estimate(draftSubtotalVnd = 50_000L, addedChargeVnd = 12_000L),
            ),
        )
        assertEquals(38_000L, zeroConfirmDiscountAmountVnd(sessionWithEstimate))
        assertEquals(0L, zeroConfirmDiscountAmountVnd(ServiceSession(id = "s-empty")))
    }
}
