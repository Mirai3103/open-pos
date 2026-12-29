package com.laffy.openpos.feature.discount

import com.laffy.openpos.R
import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Estimate
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.ManualDiscountKind
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

private class FakeDiscountPrefs(
    override var serverUrl: String? = "http://192.168.1.10:8080",
    override var token: String? = "tok-1",
    override var lastLoginCode: String? = "TH01",
    override var activeSessionId: String? = "s-1",
) : AppPrefs

private fun discountSession(
    id: String = "s-1",
    draftItemDiscount: ManualDiscount? = null,
    draftBillDiscount: ManualDiscount? = null,
    checkChargeVnd: Long = 50_000L,
    checkDiscountVnd: Long = 0L,
    checkManualDiscount: ManualDiscount? = null,
    itemManualDiscount: ManualDiscount? = null,
    extraAllocations: List<Allocation> = emptyList(),
): ServiceSession = ServiceSession(
    id = id,
    serviceNumber = "D01",
    serviceMode = "DINE_IN",
    state = "ACTIVE",
    draft = Draft(
        id = "d-1",
        state = "EDITABLE",
        manualDiscount = draftBillDiscount,
        items = listOf(
            DraftItem(
                id = "di-1",
                menuItemId = "m-1",
                name = "Trà đào",
                quantity = 1,
                manualDiscount = draftItemDiscount,
            ),
        ),
        estimate = Estimate(draftSubtotalVnd = 30_000L, addedChargeVnd = 30_000L),
    ),
    checks = listOf(
        Check(
            id = "c-1",
            state = "OPEN",
            chargeVnd = checkChargeVnd,
            discountVnd = checkDiscountVnd,
            balanceVnd = checkChargeVnd,
            manualDiscount = checkManualDiscount,
            allocations = listOf(
                Allocation(
                    id = "a-1",
                    committedItemId = "ci-1",
                    name = "Cà phê sữa",
                    allocatedQuantity = 1,
                    amountVnd = checkChargeVnd,
                    manualDiscount = itemManualDiscount,
                ),
            ) + extraAllocations,
        ),
    ),
)

@OptIn(ExperimentalCoroutinesApi::class)
class ManualDiscountControllerTest {
    private fun idSequence(): () -> String {
        var n = 0
        return { "req-${++n}" }
    }

    private data class Harness(
        val api: FakePosApi,
        val prefs: FakeDiscountPrefs,
        val store: SaleStore,
        val controller: ManualDiscountController,
    )

    private suspend fun setup(
        scope: CoroutineScope,
        initialSession: ServiceSession = discountSession(),
        api: FakePosApi = FakePosApi(),
    ): Harness {
        val prefs = FakeDiscountPrefs(activeSessionId = initialSession.id)
        api.onCurrentShift = { CurrentShift(id = "sh-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }
        api.onSessions = { listOf(initialSession) }
        api.onTablesOverview = { emptyList() }
        api.onSession = { initialSession }
        val mint = idSequence()
        val store = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = mint)
        store.refresh()
        api.calls.clear()
        val controller = ManualDiscountController(store = store, newId = mint, scope = scope)
        return Harness(api = api, prefs = prefs, store = store, controller = controller)
    }

    @Test
    fun applyDiscountSucceedsForAllFourTargetsAndUpdatesStore() = runTest {
        val h = setup(backgroundScope)
        val md = ManualDiscount(kind = "PERCENT", value = 10L, reason = "Khách quen")

        val draftItemUpdated = discountSession(draftItemDiscount = md)
        h.api.onSetDraftItemDiscount = { sessionId, itemId, kind, value, reason, _ ->
            assertEquals("s-1", sessionId)
            assertEquals("di-1", itemId)
            assertEquals("PERCENT", kind)
            assertEquals(10L, value)
            assertEquals("Khách quen", reason)
            draftItemUpdated
        }
        assertEquals(
            ManualDiscountOutcome.Applied,
            h.controller.applyDiscount(
                ManualDiscountTarget.DraftItem("s-1", "di-1"),
                ManualDiscountKind.PERCENT,
                10L,
                "Khách quen",
            ),
        )
        assertEquals(md, h.store.state.value.session?.draft?.items?.single()?.manualDiscount)

        val draftBillUpdated = discountSession(draftBillDiscount = ManualDiscount("FIXED", 5_000L, "Ưu đãi"))
        h.api.onSetDraftBillDiscount = { sessionId, kind, value, reason, _ ->
            assertEquals("s-1", sessionId)
            assertEquals("FIXED", kind)
            assertEquals(5_000L, value)
            assertEquals("Ưu đãi", reason)
            draftBillUpdated
        }
        assertEquals(
            ManualDiscountOutcome.Applied,
            h.controller.applyDiscount(
                ManualDiscountTarget.DraftBill("s-1"),
                ManualDiscountKind.FIXED,
                5_000L,
                "Ưu đãi",
            ),
        )
        assertEquals(5_000L, h.store.state.value.session?.draft?.manualDiscount?.value)

        val committedUpdated = discountSession(itemManualDiscount = md)
        h.api.onSetCommittedItemDiscount = { sessionId, committedItemId, kind, value, reason, _, confirmZero ->
            assertEquals("s-1", sessionId)
            assertEquals("ci-1", committedItemId)
            assertEquals("PERCENT", kind)
            assertEquals(10L, value)
            assertEquals("Khách quen", reason)
            assertFalse(confirmZero)
            committedUpdated
        }
        assertEquals(
            ManualDiscountOutcome.Applied,
            h.controller.applyDiscount(
                ManualDiscountTarget.CommittedItem("s-1", "ci-1"),
                ManualDiscountKind.PERCENT,
                10L,
                "Khách quen",
            ),
        )
        assertEquals(md, h.store.state.value.session?.checks?.single()?.allocations?.single()?.manualDiscount)

        val checkUpdated = discountSession(checkManualDiscount = md)
        h.api.onSetCheckDiscount = { checkId, kind, value, reason, _, confirmZero ->
            assertEquals("c-1", checkId)
            assertEquals("PERCENT", kind)
            assertEquals(10L, value)
            assertEquals("Khách quen", reason)
            assertFalse(confirmZero)
            checkUpdated
        }
        assertEquals(
            ManualDiscountOutcome.Applied,
            h.controller.applyDiscount(
                ManualDiscountTarget.CheckBill("s-1", "c-1"),
                ManualDiscountKind.PERCENT,
                10L,
                "Khách quen",
            ),
        )
        assertEquals(md, h.store.state.value.session?.checks?.single()?.manualDiscount)
        assertFalse(h.controller.state.value.mutating)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun applyDiscountZeroUnconfirmedOnCheckAndCommittedItemSetsPendingZeroConfirm() = runTest {
        val h = setup(backgroundScope, discountSession(checkChargeVnd = 40_000L, checkDiscountVnd = 10_000L))
        h.api.onSetCheckDiscount = { _, _, _, _, _, _ ->
            throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
        }

        val checkOutcome = h.controller.applyDiscount(
            ManualDiscountTarget.CheckBill("s-1", "c-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )
        assertEquals(ManualDiscountOutcome.NeedsZeroConfirm(50_000L), checkOutcome)
        assertEquals(
            PendingZeroDiscountConfirm(
                target = ManualDiscountTarget.CheckBill("s-1", "c-1"),
                kind = ManualDiscountKind.PERCENT,
                value = 100L,
                reason = "Mời bạn",
                discountAmountVnd = 50_000L,
            ),
            h.controller.state.value.pendingZeroConfirm,
        )
        assertNull(h.controller.state.value.zeroConfirmErrorRes)
        assertNull(h.store.state.value.notice)

        h.controller.dismissZeroConfirm()
        assertNull(h.controller.state.value.pendingZeroConfirm)

        h.api.onSetCommittedItemDiscount = { _, _, _, _, _, _, _ ->
            throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
        }
        val itemOutcome = h.controller.applyDiscount(
            ManualDiscountTarget.CommittedItem("s-1", "ci-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )
        assertEquals(ManualDiscountOutcome.NeedsZeroConfirm(50_000L), itemOutcome)
        assertEquals(
            ManualDiscountTarget.CommittedItem("s-1", "ci-1"),
            h.controller.state.value.pendingZeroConfirm?.target,
        )
        assertEquals(50_000L, h.controller.state.value.pendingZeroConfirm?.discountAmountVnd)
    }

    @Test
    fun confirmZeroDiscountUsesFreshRequestIdClearsPendingAndUpdatesStore() = runTest {
        val h = setup(backgroundScope, discountSession(checkChargeVnd = 50_000L))
        val attempts = mutableListOf<Pair<String, Boolean>>()
        val zeroedSession = discountSession(
            checkChargeVnd = 0L,
            checkDiscountVnd = 50_000L,
            checkManualDiscount = ManualDiscount("PERCENT", 100L, "Mời bạn"),
        )
        h.api.onSetCheckDiscount = { _, _, _, _, reqId, confirmZero ->
            attempts += reqId to confirmZero
            if (!confirmZero) {
                throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
            }
            zeroedSession
        }
        h.store.showNotice(R.string.error_conflict)

        val outcome = h.controller.applyDiscount(
            ManualDiscountTarget.CheckBill("s-1", "c-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )
        assertEquals(ManualDiscountOutcome.NeedsZeroConfirm(50_000L), outcome)
        assertNotNull(h.controller.state.value.pendingZeroConfirm)

        h.controller.confirmZeroDiscount()

        assertEquals(2, attempts.size)
        assertFalse(attempts[0].second)
        assertTrue(attempts[1].second)
        assertNotEquals(attempts[0].first, attempts[1].first)
        assertNull(h.controller.state.value.pendingZeroConfirm)
        assertNull(h.controller.state.value.zeroConfirmErrorRes)
        assertEquals(0L, h.store.state.value.session?.checks?.single()?.chargeVnd)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun confirmZeroDiscountTransientErrorKeepsPendingSetsErrorAndReusesConfirmedRequestId() = runTest {
        val h = setup(backgroundScope, discountSession(checkChargeVnd = 50_000L))
        val confirmedIds = mutableListOf<String>()
        val zeroedSession = discountSession(checkChargeVnd = 0L, checkDiscountVnd = 50_000L)
        h.api.onSetCheckDiscount = { _, _, _, _, reqId, confirmZero ->
            if (!confirmZero) {
                throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
            }
            confirmedIds += reqId
            when (confirmedIds.size) {
                1 -> throw IOException("socket closed")
                2 -> throw PosApiException(504, "GATEWAY_TIMEOUT", "timeout")
                else -> zeroedSession
            }
        }
        h.api.onSession = { throw IOException("offline") }

        h.controller.applyDiscount(
            ManualDiscountTarget.CheckBill("s-1", "c-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )

        h.controller.confirmZeroDiscount()
        assertNotNull(h.controller.state.value.pendingZeroConfirm)
        assertEquals(R.string.error_network, h.controller.state.value.zeroConfirmErrorRes)
        assertNull(h.store.state.value.notice)

        h.controller.confirmZeroDiscount()
        assertNotNull(h.controller.state.value.pendingZeroConfirm)
        assertEquals(R.string.error_network, h.controller.state.value.zeroConfirmErrorRes)

        h.controller.confirmZeroDiscount()
        assertNull(h.controller.state.value.pendingZeroConfirm)
        assertNull(h.controller.state.value.zeroConfirmErrorRes)
        assertEquals(3, confirmedIds.size)
        assertEquals(confirmedIds[0], confirmedIds[1])
        assertEquals(confirmedIds[1], confirmedIds[2])
        assertEquals(0L, h.store.state.value.session?.checks?.single()?.chargeVnd)
    }

    @Test
    fun confirmZeroDiscountDefinitiveErrorClearsPendingAndShowsNotice() = runTest {
        val h = setup(backgroundScope, discountSession(checkChargeVnd = 50_000L))
        h.api.onSetCheckDiscount = { _, _, _, _, _, confirmZero ->
            if (!confirmZero) {
                throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
            }
            throw PosApiException(409, "CHECK_DISCOUNTS_LOCKED", "locked")
        }

        h.controller.applyDiscount(
            ManualDiscountTarget.CheckBill("s-1", "c-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )
        assertNotNull(h.controller.state.value.pendingZeroConfirm)

        h.controller.confirmZeroDiscount()

        assertNull(h.controller.state.value.pendingZeroConfirm)
        assertNull(h.controller.state.value.zeroConfirmErrorRes)
        assertEquals(R.string.error_check_discounts_locked, h.store.state.value.notice)
    }

    @Test
    fun dismissZeroConfirmClearsPendingAndError() = runTest {
        val h = setup(backgroundScope, discountSession(checkChargeVnd = 50_000L))
        h.api.onSetCheckDiscount = { _, _, _, _, _, confirmZero ->
            if (!confirmZero) {
                throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
            }
            throw IOException("lost")
        }
        h.api.onSession = { throw IOException("offline") }

        h.controller.applyDiscount(
            ManualDiscountTarget.CheckBill("s-1", "c-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )
        h.controller.confirmZeroDiscount()
        assertNotNull(h.controller.state.value.pendingZeroConfirm)
        assertNotNull(h.controller.state.value.zeroConfirmErrorRes)

        h.controller.dismissZeroConfirm()
        assertNull(h.controller.state.value.pendingZeroConfirm)
        assertNull(h.controller.state.value.zeroConfirmErrorRes)
    }

    @Test
    fun removeDiscountCallsMatchingDeleteEndpointForAllFourTargetsAndUpdatesStore() = runTest {
        val h = setup(backgroundScope)
        val cleared = discountSession()

        h.api.onRemoveDraftItemDiscount = { sessionId, itemId, _ ->
            assertEquals("s-1", sessionId)
            assertEquals("di-1", itemId)
            cleared
        }
        assertTrue(h.controller.removeDiscount(ManualDiscountTarget.DraftItem("s-1", "di-1")).isSuccess)

        h.api.onRemoveDraftBillDiscount = { sessionId, _ ->
            assertEquals("s-1", sessionId)
            cleared
        }
        assertTrue(h.controller.removeDiscount(ManualDiscountTarget.DraftBill("s-1")).isSuccess)

        h.api.onRemoveCommittedItemDiscount = { sessionId, committedItemId, _ ->
            assertEquals("s-1", sessionId)
            assertEquals("ci-1", committedItemId)
            cleared
        }
        assertTrue(h.controller.removeDiscount(ManualDiscountTarget.CommittedItem("s-1", "ci-1")).isSuccess)

        h.api.onRemoveCheckDiscount = { checkId, _ ->
            assertEquals("c-1", checkId)
            cleared
        }
        assertTrue(h.controller.removeDiscount(ManualDiscountTarget.CheckBill("s-1", "c-1")).isSuccess)

        assertEquals(
            listOf(
                "removeDraftItemDiscount s-1 di-1 req-1",
                "removeDraftBillDiscount s-1 req-2",
                "removeCommittedItemDiscount s-1 ci-1 req-3",
                "removeCheckDiscount c-1 req-4",
            ),
            h.api.calls,
        )
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun applyDiscountNonZeroErrorReturnsFailedWithoutSettingNoticeAndHandlesRetryId() = runTest {
        val h = setup(backgroundScope)
        val ids = mutableListOf<String>()
        h.api.onSetDraftBillDiscount = { _, _, _, _, reqId ->
            ids += reqId
            when (ids.size) {
                1 -> throw IOException("network drop")
                2 -> throw PosApiException(409, "DRAFT_DISCOUNT_TARGETS_CHECK", "targets check")
                else -> discountSession()
            }
        }
        h.api.onSession = { discountSession() }

        val first = h.controller.applyDiscount(
            ManualDiscountTarget.DraftBill("s-1"),
            ManualDiscountKind.FIXED,
            10_000L,
            "Ưu đãi",
        )
        assertEquals(ManualDiscountOutcome.Failed(R.string.error_network), first)
        assertNull(h.store.state.value.notice)

        // Transient error preserves request_id for retry
        val second = h.controller.applyDiscount(
            ManualDiscountTarget.DraftBill("s-1"),
            ManualDiscountKind.FIXED,
            10_000L,
            "Ưu đãi",
        )
        assertEquals(ManualDiscountOutcome.Failed(R.string.error_draft_discount_targets_check), second)
        assertEquals(ids[0], ids[1])
        assertNull(h.store.state.value.notice)

        // Definitive error clears request_id so next attempt mints a fresh one
        val third = h.controller.applyDiscount(
            ManualDiscountTarget.DraftBill("s-1"),
            ManualDiscountKind.FIXED,
            10_000L,
            "Ưu đãi",
        )
        assertEquals(ManualDiscountOutcome.Applied, third)
        assertNotEquals(ids[1], ids[2])
    }

    @Test
    fun singleFlightGuardRejectsOverlapAndSessionSwitchAndResetClearStateAndIds() = runTest {
        val h = setup(backgroundScope)
        val callStarted = CompletableDeferred<Unit>()
        val allowCall = CompletableDeferred<Unit>()
        val reqIds = mutableListOf<String>()
        h.api.onSetCheckDiscount = { _, _, _, _, reqId, confirmZero ->
            reqIds += reqId
            if (!confirmZero && reqIds.size == 1) {
                callStarted.complete(Unit)
                allowCall.await()
                throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
            }
            discountSession()
        }

        val firstJob = async {
            h.controller.applyDiscount(
                ManualDiscountTarget.CheckBill("s-1", "c-1"),
                ManualDiscountKind.PERCENT,
                100L,
                "Mời bạn",
            )
        }
        callStarted.await()
        assertTrue(h.controller.state.value.mutating)

        val overlapApply = h.controller.applyDiscount(
            ManualDiscountTarget.CheckBill("s-1", "c-1"),
            ManualDiscountKind.PERCENT,
            100L,
            "Mời bạn",
        )
        assertTrue(overlapApply is ManualDiscountOutcome.Failed)

        val overlapRemove = h.controller.removeDiscount(ManualDiscountTarget.CheckBill("s-1", "c-1"))
        assertTrue(overlapRemove.isFailure)

        allowCall.complete(Unit)
        assertTrue(firstJob.await() is ManualDiscountOutcome.NeedsZeroConfirm)
        assertNotNull(h.controller.state.value.pendingZeroConfirm)

        // Switching sessions clears pending zero confirm and retryable IDs
        val otherSession = discountSession(id = "s-2")
        h.prefs.activeSessionId = "s-2"
        h.store.applySession(otherSession)
        runCurrent()
        assertNull(h.controller.state.value.pendingZeroConfirm)
        assertNull(h.controller.state.value.zeroConfirmErrorRes)

        // Recreate pending state with transient error, then reset() must clear state and retryable ID
        h.api.onSetDraftItemDiscount = { _, _, _, _, _, reqId ->
            reqIds += reqId
            throw IOException("lost")
        }
        h.api.onSession = { otherSession }
        h.controller.applyDiscount(
            ManualDiscountTarget.DraftItem("s-2", "di-1"),
            ManualDiscountKind.FIXED,
            5_000L,
            "Test",
        )
        val idBeforeReset = reqIds.last()

        h.controller.reset()
        assertNull(h.controller.state.value.pendingZeroConfirm)
        assertNull(h.controller.state.value.zeroConfirmErrorRes)
        assertFalse(h.controller.state.value.mutating)

        h.controller.applyDiscount(
            ManualDiscountTarget.DraftItem("s-2", "di-1"),
            ManualDiscountKind.FIXED,
            5_000L,
            "Test",
        )
        assertNotEquals(idBeforeReset, reqIds.last())
    }

    @Test
    fun inFlightMutationsCompletingAfterSignOutDoNotResurrectSession() = runTest {
        // 1. applyDiscount
        run {
            val h = setup(backgroundScope)
            val started = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            h.api.onSetDraftItemDiscount = { _, _, _, _, _, _ ->
                started.complete(Unit)
                release.await()
                discountSession(draftItemDiscount = ManualDiscount("PERCENT", 10L, "Khách quen"))
            }

            val job = async {
                h.controller.applyDiscount(
                    ManualDiscountTarget.DraftItem("s-1", "di-1"),
                    ManualDiscountKind.PERCENT,
                    10L,
                    "Khách quen",
                )
            }
            started.await()
            h.store.clearInMemoryState()
            h.controller.reset()
            release.complete(Unit)
            job.await()

            assertEquals("s-1", h.prefs.activeSessionId)
            assertNull(h.store.state.value.session)
            assertNull(h.controller.state.value.pendingZeroConfirm)
        }

        // 2. confirmZeroDiscount
        run {
            val h = setup(backgroundScope, discountSession(checkChargeVnd = 50_000L))
            val started = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            h.api.onSetCheckDiscount = { _, _, _, _, _, confirmZero ->
                if (!confirmZero) {
                    throw PosApiException(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero")
                }
                started.complete(Unit)
                release.await()
                discountSession(checkChargeVnd = 0L, checkDiscountVnd = 50_000L)
            }

            h.controller.applyDiscount(
                ManualDiscountTarget.CheckBill("s-1", "c-1"),
                ManualDiscountKind.PERCENT,
                100L,
                "Mời bạn",
            )
            assertNotNull(h.controller.state.value.pendingZeroConfirm)

            val job = async { h.controller.confirmZeroDiscount() }
            started.await()
            h.store.clearInMemoryState()
            h.controller.reset()
            release.complete(Unit)
            job.await()

            assertEquals("s-1", h.prefs.activeSessionId)
            assertNull(h.store.state.value.session)
            assertNull(h.controller.state.value.pendingZeroConfirm)
        }

        // 3. removeDiscount
        run {
            val h = setup(backgroundScope)
            val started = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            h.api.onRemoveCheckDiscount = { _, _ ->
                started.complete(Unit)
                release.await()
                discountSession()
            }

            val job = async { h.controller.removeDiscount(ManualDiscountTarget.CheckBill("s-1", "c-1")) }
            started.await()
            h.store.clearInMemoryState()
            h.controller.reset()
            release.complete(Unit)
            job.await()

            assertEquals("s-1", h.prefs.activeSessionId)
            assertNull(h.store.state.value.session)
        }
    }

    @Test
    fun oppositeMutationSuccessClearsBothApplyAndRemoveRetryIds() = runTest {
        val h = setup(backgroundScope)
        val applyIds = mutableListOf<String>()
        val removeIds = mutableListOf<String>()
        val target = ManualDiscountTarget.CheckBill("s-1", "c-1")

        h.api.onSetCheckDiscount = { _, _, _, _, reqId, _ ->
            applyIds += reqId
            if (applyIds.size == 1) {
                throw IOException("timeout after server applied")
            }
            discountSession(checkManualDiscount = ManualDiscount("PERCENT", 10L, "VIP"))
        }
        h.api.onRemoveCheckDiscount = { _, reqId ->
            removeIds += reqId
            if (removeIds.size == 2) {
                throw IOException("timeout after server removed")
            }
            discountSession()
        }
        h.api.onSession = { discountSession() }

        // 1. Apply times out (keeps applyId) -> remove succeeds (must clear applyId) -> re-apply same discount mints fresh id
        assertTrue(
            h.controller.applyDiscount(target, ManualDiscountKind.PERCENT, 10L, "VIP") is ManualDiscountOutcome.Failed,
        )
        assertTrue(h.controller.removeDiscount(target).isSuccess)
        assertEquals(
            ManualDiscountOutcome.Applied,
            h.controller.applyDiscount(target, ManualDiscountKind.PERCENT, 10L, "VIP"),
        )
        assertEquals(2, applyIds.size)
        assertNotEquals(applyIds[0], applyIds[1])

        // 2. Remove times out (keeps removeId) -> apply succeeds (must clear removeId) -> remove again mints fresh id
        assertTrue(h.controller.removeDiscount(target).isFailure)
        assertEquals(
            ManualDiscountOutcome.Applied,
            h.controller.applyDiscount(target, ManualDiscountKind.PERCENT, 20L, "VIP"),
        )
        assertTrue(h.controller.removeDiscount(target).isSuccess)
        assertEquals(3, removeIds.size)
        assertNotEquals(removeIds[1], removeIds[2])
    }
}
