package com.laffy.openpos.feature.sales.session

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.ManualDiscount
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.SelectedOption
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.feature.sales.rules.DraftLineEdit
import com.laffy.openpos.feature.sales.rules.FollowNoticeData
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

internal fun takeawaySession(
    id: String = "s-1",
    state: String = "ACTIVE",
    items: List<DraftItem> = emptyList(),
    draftState: String? = "EDITABLE",
    orderNote: String? = null,
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = "TAKEAWAY",
    state = state,
    createdAt = "2026-12-28T06:00:00Z",
    orderNote = orderNote,
    draft = if (draftState != null) Draft(id = "d-1", state = draftState, items = items) else null,
)

internal fun dineInSession(
    id: String = "d-1",
    serviceNumber: String = "B01",
    state: String = "ACTIVE",
    mergedInto: String? = null,
    tables: List<SessionTable> = emptyList(),
    items: List<DraftItem> = emptyList(),
    draftState: String? = "EDITABLE",
    createdAt: String = "2026-12-28T06:00:00Z",
) = ServiceSession(
    id = id,
    serviceNumber = serviceNumber,
    serviceMode = "DINE_IN",
    state = state,
    createdAt = createdAt,
    mergedInto = mergedInto,
    tables = tables,
    draft = if (draftState != null) Draft(id = "draft-$id", state = draftState, items = items) else null,
)

internal fun sampleItem(
    id: String = "item-1",
    name: String = "Cà phê sữa đá",
) = MenuItem(
    id = id,
    name = name,
    priceVnd = 29_000L,
)

internal fun sampleCategory() = MenuCategory(
    id = "cat-1",
    name = "Cà phê Việt",
    items = listOf(sampleItem()),
)

@OptIn(ExperimentalCoroutinesApi::class)
class ServiceSessionCommandsTest {
    private class Harness(
        val api: FakePosApi,
        val prefs: FakeAppPrefs,
        val store: SaleStore,
        val session: ServiceSessionCommands,
    )

    private fun idSequence(): () -> String {
        var n = 0
        return { "req-${++n}" }
    }

    private fun buildHarness(
        api: FakePosApi = FakePosApi(),
        prefs: FakeAppPrefs = FakeAppPrefs(),
        scope: CoroutineScope,
    ): Harness {
        val store = SaleStore(api = { api }, prefs = prefs, scope = scope, newId = idSequence())
        return Harness(api, prefs, store, ServiceSessionCommands(store))
    }

    @Test
    fun firstItemStartsTakeawayThenAdds() = runTest {
        val h = buildHarness(scope = backgroundScope)
        val addedSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        h.api.onStartTakeaway = { takeawaySession(id = "s-1") }
        h.api.onAddItem = { _, _, _ -> addedSession }

        val ok = h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1))

        assertTrue(ok)
        assertEquals(listOf("startTakeaway req-1", "addItem s-1 item-1 req-2"), h.api.calls)
        assertEquals("s-1", h.prefs.activeSessionId)
        assertEquals(addedSession, h.store.state.value.session)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun lostStartAnswerReusesTheRequestId() = runTest {
        val h = buildHarness(scope = backgroundScope)
        val startIds = mutableListOf<String>()
        var attempts = 0
        h.api.onStartTakeaway = { reqId ->
            startIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "timeout")
            takeawaySession(id = "s-1")
        }
        h.api.onAddItem = { _, _, _ ->
            takeawaySession(
                id = "s-1",
                items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)),
            )
        }

        assertFalse(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertTrue(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals(startIds[0], startIds[1])
        assertEquals("s-1", h.prefs.activeSessionId)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun quantityAboveOneAddsThenSetsQuantityOnMatchingLine() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        val added = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        h.api.onAddItem = { _, _, _ -> added }
        h.api.onSetQuantity = { _, itemId, qty, _ ->
            assertEquals("line-1", itemId)
            assertEquals(3, qty)
            added.copy(draft = added.draft!!.copy(items = listOf(added.draft.items.single().copy(quantity = 3))))
        }

        assertTrue(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 3)))
        assertEquals(listOf("addItem s-1 item-1 req-1", "setQuantity s-1 line-1 3 req-2"), h.api.calls)
    }

    @Test
    fun addItemWithQuantityTwoTargetsNewUndiscountedLineWhenDiscountedLineExists() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val discountedLine = DraftItem(
            id = "line-disc",
            menuItemId = "item-1",
            name = "Cà phê sữa đá",
            sizeId = "size-m",
            quantity = 3,
            preparationNote = "Ít đá",
            selectedOptions = listOf(SelectedOption(id = "opt-1", name = "Trân châu")),
            manualDiscount = ManualDiscount(kind = "PERCENT", value = 20L, reason = "Khách quen"),
        )
        val newLine = DraftItem(
            id = "line-new",
            menuItemId = "item-1",
            name = "Cà phê sữa đá",
            sizeId = "size-m",
            quantity = 1,
            preparationNote = "Ít đá",
            selectedOptions = listOf(SelectedOption(id = "opt-1", name = "Trân châu")),
        )
        h.store.applySession(takeawaySession(id = "s-1", items = listOf(discountedLine)))
        h.api.onAddItem = { _, _, _ -> takeawaySession(id = "s-1", items = listOf(discountedLine, newLine)) }
        h.api.onSetQuantity = { _, itemId, qty, _ ->
            assertEquals("line-new", itemId)
            assertEquals(2, qty)
            takeawaySession(id = "s-1", items = listOf(discountedLine, newLine.copy(quantity = qty)))
        }

        assertTrue(
            h.session.addItem(
                sampleItem(),
                PickerConfig(sizeId = "size-m", optionIds = listOf("opt-1"), note = "  Ít đá  ", quantity = 2),
            ),
        )
        assertEquals(listOf("addItem s-1 item-1 req-1", "setQuantity s-1 line-new 2 req-2"), h.api.calls)
        assertEquals(3, h.store.state.value.session?.draft?.items?.first { it.id == "line-disc" }?.quantity)
        assertEquals(2, h.store.state.value.session?.draft?.items?.first { it.id == "line-new" }?.quantity)
    }

    @Test
    fun editSendsChangesSizeLast() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1, sizeId = "size-s")
        val session = takeawaySession(id = "s-1", items = listOf(line))
        h.store.applySession(session)
        val updated = session.copy(
            draft = session.draft!!.copy(items = listOf(line.copy(quantity = 2, sizeId = "size-l", preparationNote = "Ít đá"))),
        )
        h.api.onSetQuantity = { _, _, qty, _ ->
            assertEquals(2, qty)
            updated
        }
        h.api.onSetNote = { _, _, note, _ ->
            assertEquals("Ít đá", note)
            updated
        }
        h.api.onSetSize = { _, _, sizeId, _ ->
            assertEquals("size-l", sizeId)
            updated
        }
        val edit = DraftLineEdit(
            stored = PickerConfig(sizeId = "size-s", optionIds = emptyList(), note = "", quantity = 1),
            prefill = PickerConfig(sizeId = "size-l", optionIds = emptyList(), note = "Ít đá", quantity = 2),
            gone = emptyList(),
            temporary = emptyList(),
        )

        assertTrue(
            h.session.editLine(
                line,
                edit,
                PickerConfig(sizeId = "size-l", optionIds = emptyList(), note = "Ít đá", quantity = 2),
            ),
        )
        assertEquals(
            listOf(
                "setQuantity s-1 line-1 2 req-1",
                "setNote s-1 line-1 req-2",
                "setSize s-1 line-1 size-l req-3",
            ),
            h.api.calls,
        )
    }

    @Test
    fun zeroQuantityRemovesTheLine() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        h.store.applySession(takeawaySession(id = "s-1", items = listOf(line)))
        h.api.onRemoveItem = { _, itemId, _ ->
            assertEquals("line-1", itemId)
            takeawaySession(id = "s-1", items = emptyList())
        }

        assertTrue(h.session.setQuantity(line, 0))
        assertEquals(listOf("removeItem s-1 line-1 req-1"), h.api.calls)
        assertTrue(h.store.state.value.session?.draft?.items.isNullOrEmpty())
    }

    @Test
    fun secondCommandWhileBusyIsNotSent() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        val gate = CompletableDeferred<Unit>()
        h.api.onAddItem = { _, _, _ ->
            gate.await()
            takeawaySession(id = "s-1")
        }
        val first = async { h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)) }
        runCurrent()
        assertTrue(h.store.state.value.busy)
        assertFalse(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        gate.complete(Unit)
        assertTrue(first.await())
        assertEquals(1, h.api.calls.count { it.startsWith("addItem ") })
        assertFalse(h.store.state.value.busy)
    }

    @Test
    fun addItemBetweenDineInRoundsCallsStartNewDraftFirst() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "d-1"
        val betweenRounds = dineInSession(id = "d-1", tables = listOf(SessionTable("t-1", "Bàn 1")), draftState = null)
        val withNewDraft = betweenRounds.copy(draft = Draft(id = "draft-2", state = "EDITABLE"))
        val afterAdd = withNewDraft.copy(
            draft = Draft(
                id = "draft-2",
                state = "EDITABLE",
                items = listOf(DraftItem(id = "line-2", menuItemId = "item-1", name = "Cà phê", quantity = 1)),
            ),
        )
        h.store.applySession(betweenRounds)
        h.api.onStartNewDraft = { _, _ -> withNewDraft }
        h.api.onAddItem = { _, _, _ -> afterAdd }

        assertTrue(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals(listOf("startNewDraft d-1 req-1", "addItem d-1 item-1 req-2"), h.api.calls)
        assertEquals(afterAdd, h.store.state.value.session)
    }

    @Test
    fun addItemRetriesAfterNewOrderDraftNotAvailable() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "d-1"
        val betweenRounds = dineInSession(id = "d-1", tables = listOf(SessionTable("t-1", "Bàn 1")), draftState = null)
        val alreadyOpenedElsewhere = betweenRounds.copy(draft = Draft(id = "draft-2", state = "EDITABLE"))
        val afterAdd = alreadyOpenedElsewhere.copy(
            draft = Draft(
                id = "draft-2",
                state = "EDITABLE",
                items = listOf(DraftItem(id = "line-2", menuItemId = "item-1", name = "Cà phê", quantity = 1)),
            ),
        )
        h.store.applySession(betweenRounds)
        h.api.onStartNewDraft = { _, _ ->
            throw PosApiException(409, ServerErrorCodes.NEW_ORDER_DRAFT_NOT_AVAILABLE, "already open")
        }
        h.api.onSession = { alreadyOpenedElsewhere }
        h.api.onAddItem = { _, _, _ -> afterAdd }

        assertTrue(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals(listOf("startNewDraft d-1 req-1", "session d-1", "addItem d-1 item-1 req-2"), h.api.calls)
        assertEquals(afterAdd, h.store.state.value.session)
    }

    @Test
    fun addItemFollowsMergedSessionAndRetriesOnceOnSurvivor() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s1"
        val activeBeforeMerge = dineInSession(id = "s1", tables = listOf(SessionTable("t-4", "Bàn 4")))
        val merged = dineInSession(id = "s1", state = "MERGED", mergedInto = "s2", tables = emptyList(), draftState = null)
        val survivor = dineInSession(
            id = "s2",
            tables = listOf(SessionTable("t-3", "Bàn 3"), SessionTable("t-4", "Bàn 4")),
            draftState = "EDITABLE",
        )
        val survivorAfterAdd = survivor.copy(
            draft = Draft(
                id = "draft-s2",
                state = "EDITABLE",
                items = listOf(DraftItem(id = "line-9", menuItemId = "item-1", name = "Cà phê", quantity = 1)),
            ),
        )
        h.store.applySession(activeBeforeMerge)
        h.api.onAddItem = { sessionId, _, _ ->
            if (sessionId == "s1") throw PosApiException(409, "CONFLICT", "session merged")
            survivorAfterAdd
        }
        h.api.onSession = { id -> if (id == "s1") merged else survivor }

        assertTrue(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals(
            listOf("addItem s1 item-1 req-1", "session s1", "session s2", "addItem s2 item-1 req-2"),
            h.api.calls,
        )
        assertEquals("s2", h.prefs.activeSessionId)
        assertEquals(survivorAfterAdd, h.store.state.value.session)
        assertEquals(FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 3"), h.store.state.value.followNotice)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun addItemReturnsFalseWhenAddItemReturnsClosedSession() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        h.api.onAddItem = { _, _, _ -> takeawaySession(id = "s-1", state = "CLOSED", draftState = null) }

        assertFalse(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)
        assertEquals(R.string.sale_order_gone, h.store.state.value.notice)
    }

    @Test
    fun unknownOutcomeRereadsBeforeEnabling() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val serverSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        val rereadStarted = CompletableDeferred<Unit>()
        val allowReread = CompletableDeferred<Unit>()
        h.api.onAddItem = { _, _, _ -> throw PosApiException(null, "NETWORK_ERROR", "timeout") }
        h.api.onSession = {
            rereadStarted.complete(Unit)
            allowReread.await()
            serverSession
        }

        val addJob = async { h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)) }
        rereadStarted.await()
        assertTrue(h.store.state.value.busy)
        allowReread.complete(Unit)
        assertFalse(addJob.await())
        assertFalse(h.store.state.value.busy)
        assertEquals(serverSession, h.store.state.value.session)
        assertEquals(listOf("addItem s-1 item-1 req-1", "session s-1"), h.api.calls)
    }

    @Test
    fun unknownOutcomeWithFailedRereadTurnsDisconnected() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.setConnected(true)
        h.store.applySession(takeawaySession(id = "s-1"))
        h.api.onAddItem = { _, _, _ -> throw PosApiException(504, "GATEWAY_TIMEOUT", "timeout") }
        h.api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        assertFalse(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertFalse(h.store.state.value.connected)
        assertFalse(h.store.state.value.canSell)
        assertFalse(h.store.state.value.busy)
    }

    @Test
    fun conflictRereads() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        val refreshed = takeawaySession(id = "s-1", items = listOf(line.copy(quantity = 4)))
        h.store.applySession(takeawaySession(id = "s-1", items = listOf(line)))
        h.api.onSetQuantity = { _, _, _, _ -> throw PosApiException(409, "CONFLICT", "conflict") }
        h.api.onSession = { refreshed }

        assertFalse(h.session.setQuantity(line, 2))
        assertEquals(listOf("setQuantity s-1 line-1 2 req-1", "session s-1"), h.api.calls)
        assertEquals(4, h.store.state.value.session?.draft?.items?.single()?.quantity)
        assertEquals(R.string.error_conflict, h.store.state.value.notice)
    }

    @Test
    fun cancellationDuringRereadUnwedgesStore() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        h.store.applySession(takeawaySession(id = "s-1", items = listOf(line)))
        val rereadStarted = CompletableDeferred<Unit>()
        val allowReread = CompletableDeferred<Unit>()
        h.api.onSetQuantity = { _, _, _, _ -> throw PosApiException(409, "CONFLICT", "conflict") }
        h.api.onSession = {
            rereadStarted.complete(Unit)
            allowReread.await()
            takeawaySession(id = "s-1", items = listOf(line))
        }

        val firstJob = launch { h.session.setQuantity(line, 2) }
        rereadStarted.await()
        assertTrue(h.store.state.value.busy)
        firstJob.cancel()
        firstJob.join()
        assertFalse(h.store.state.value.busy)

        h.api.onSetQuantity = { _, _, qty, _ ->
            takeawaySession(id = "s-1", items = listOf(line.copy(quantity = qty)))
        }
        assertTrue(h.session.setQuantity(line, 3))
        assertEquals(3, h.store.state.value.session?.draft?.items?.single()?.quantity)
    }

    @Test
    fun nonSession404KeepsActiveOrderAndShowsSpecificNotice() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        val session = takeawaySession(id = "s-1", items = listOf(line))
        h.store.applySession(session)

        h.api.onSetQuantity = { _, _, _, _ ->
            throw PosApiException(404, "DRAFT_ITEM_NOT_FOUND", "draft item missing")
        }
        assertFalse(h.session.setQuantity(line, 2))
        assertEquals("s-1", h.prefs.activeSessionId)
        assertEquals(session, h.store.state.value.session)
        assertEquals(R.string.error_draft_item_not_found, h.store.state.value.notice)

        h.api.onAddItem = { _, _, _ -> throw PosApiException(404, "MENU_ITEM_NOT_FOUND", "menu item missing") }
        assertFalse(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals("s-1", h.prefs.activeSessionId)
        assertEquals(session, h.store.state.value.session)
        assertEquals(R.string.error_menu_item_not_found, h.store.state.value.notice)
    }

    @Test
    fun signOutDuringCommandDoesNotLeakUnauthorizedNotice() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        h.store.applySession(takeawaySession(id = "s-1", items = listOf(line)))
        h.api.onSetQuantity = { _, _, _, _ ->
            h.store.clearInMemoryState()
            h.session.reset()
            throw PosApiException(401, "UNAUTHORIZED", "expired")
        }

        assertFalse(h.session.setQuantity(line, 2))
        assertNull(h.store.state.value.notice)
        assertNull(h.store.state.value.session)
        assertEquals("s-1", h.prefs.activeSessionId)
    }

    @Test
    fun setOrderNoteTrimsInputUpdatesSessionAndMintsFreshIdAfterSuccess() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        val recorded = mutableListOf<Pair<String, String>>()
        h.api.onSetOrderNote = { sessionId, note, reqId ->
            recorded += note to reqId
            takeawaySession(id = sessionId, orderNote = note.ifEmpty { null })
        }

        assertTrue(h.session.setOrderNote("  Ít đường cả bàn  ").isSuccess)
        assertEquals("Ít đường cả bàn", h.store.state.value.session?.orderNote)
        assertNull(h.store.state.value.notice)
        assertTrue(h.session.setOrderNote("Ít đường cả bàn").isSuccess)
        assertEquals(2, recorded.size)
        assertEquals("Ít đường cả bàn", recorded[0].first)
        assertEquals("Ít đường cả bàn", recorded[1].first)
        assertEquals("req-1", recorded[0].second)
        assertEquals("req-2", recorded[1].second)
    }

    @Test
    fun setOrderNoteReusesRequestIdOnRetryAndDoesNotSetNoticeOnFailure() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        val requestIds = mutableListOf<String>()
        var attempts = 0
        h.api.onSetOrderNote = { sessionId, note, reqId ->
            requestIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "connection reset")
            takeawaySession(id = sessionId, orderNote = note)
        }
        h.api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        assertTrue(h.session.setOrderNote("  Giao quầy trước  ").isFailure)
        assertNull(h.store.state.value.notice)
        assertTrue(h.session.setOrderNote("Giao quầy trước").isSuccess)
        assertEquals("Giao quầy trước", h.store.state.value.session?.orderNote)
        assertEquals(2, requestIds.size)
        assertEquals(requestIds[0], requestIds[1])
        assertTrue(h.session.setOrderNote("Không ống hút").isSuccess)
        assertFalse(requestIds[2] == requestIds[1])
    }

    @Test
    fun switchModeDineInWhenIdleUpdatesPreferredModeAndStartsDineIn() = runTest {
        val h = buildHarness(scope = backgroundScope)
        val started = dineInSession(id = "d-10", tables = emptyList())
        val afterAdd = dineInSession(
            id = "d-10",
            tables = emptyList(),
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        h.api.onStartDineIn = { tableIds, _ ->
            assertTrue(tableIds.isEmpty())
            started
        }
        h.api.onAddItem = { _, _, _ -> afterAdd }

        assertTrue(h.session.switchMode(ServiceMode.DINE_IN))
        assertTrue(h.api.calls.isEmpty())
        assertEquals(ServiceMode.DINE_IN, h.store.state.value.preferredMode)
        assertEquals(ServiceMode.DINE_IN, h.store.state.value.activeMode)
        assertTrue(h.session.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals(listOf("startDineIn [] req-1", "addItem d-10 item-1 req-2"), h.api.calls)
        assertEquals("d-10", h.prefs.activeSessionId)
        assertEquals(afterAdd, h.store.state.value.session)
    }

    @Test
    fun switchModeDineInOnUncommittedTakeawayCallsSetServiceMode() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val takeaway = takeawaySession(id = "s-1")
        val converted = dineInSession(id = "s-1", serviceNumber = "M01", tables = emptyList())
        h.store.applySession(takeaway)
        h.api.onSetServiceMode = { sessionId, mode, _ ->
            assertEquals("s-1", sessionId)
            assertEquals("DINE_IN", mode)
            converted
        }

        assertTrue(h.session.switchMode(ServiceMode.DINE_IN))
        assertEquals(listOf("setServiceMode s-1 DINE_IN req-1"), h.api.calls)
        assertEquals(converted, h.store.state.value.session)
        assertEquals(ServiceMode.DINE_IN, h.store.state.value.activeMode)
    }

    @Test
    fun abandonSendsReasonAndClearsActivePointer() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s1"
        val survivor = dineInSession(
            id = "s2",
            tables = listOf(SessionTable("t-3", "Bàn 3"), SessionTable("t-4", "Bàn 4")),
        )
        h.store.applySession(dineInSession(id = "s1", tables = listOf(SessionTable("t-4", "Bàn 4"))))
        h.store.applySession(dineInSession(id = "s1", state = "MERGED", mergedInto = "s2", tables = emptyList()))
        h.api.onSession = { survivor }
        runCurrent()
        advanceUntilIdle()
        h.api.calls.clear()
        h.api.onAbandon = { _, _, reason ->
            assertEquals("WRONG_TABLE", reason)
            survivor.copy(state = "ABANDONED", draft = null)
        }

        assertTrue(h.session.abandon(reason = "WRONG_TABLE"))
        assertEquals(listOf("abandon s2 req-1 WRONG_TABLE"), h.api.calls)
        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun lostAbandonAnswerReusesTheRequestId() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        val abandonIds = mutableListOf<String>()
        var attempts = 0
        h.api.onAbandon = { _, reqId, _ ->
            abandonIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "lost")
            takeawaySession(id = "s-1", state = "ABANDONED", draftState = null)
        }
        h.api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        assertFalse(h.session.abandon())
        runCurrent()
        assertTrue(h.session.abandon())
        assertEquals(abandonIds[0], abandonIds[1])
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun ownCloseShowsNoNoticeAndClearsActivePointer() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1", draftState = null))
        val expectedSale = CompletedSale(id = "sale-1", serviceSessionId = "s-1", serviceNumber = "M01")
        h.api.onClose = { _, _ -> expectedSale }

        assertEquals(expectedSale, h.session.close())
        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun lostCloseAnswerReusesTheRequestId() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1", draftState = null))
        val closeIds = mutableListOf<String>()
        var attempts = 0
        val expectedSale = CompletedSale(id = "sale-1", serviceSessionId = "s-1", serviceNumber = "010")
        h.api.onClose = { _, reqId ->
            closeIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "lost")
            expectedSale
        }
        h.api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        assertNull(h.session.close())
        runCurrent()
        assertEquals(expectedSale, h.session.close())
        assertEquals(2, closeIds.size)
        assertEquals(closeIds[0], closeIds[1])
        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun closeRefusalKeepsTheOrder() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val active = takeawaySession(id = "s-1", draftState = null)
        h.store.applySession(active)
        h.api.onClose = { _, _ ->
            throw PosApiException(409, "UNFULFILLED_PREPARATION_FOR_CLOSURE", "items not done")
        }
        h.api.onSession = { active }

        assertNull(h.session.close())
        assertEquals("s-1", h.prefs.activeSessionId)
        assertEquals(active, h.store.state.value.session)
        assertEquals(R.string.error_unfulfilled_preparation_for_closure, h.store.state.value.notice)
    }

    @Test
    fun doubleTapCloseDoesNotShowOrderGoneNoticeOnOwnClose() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1", draftState = null))
        val closeStarted = CompletableDeferred<Unit>()
        val allowClose = CompletableDeferred<Unit>()
        val rereadStarted = CompletableDeferred<Unit>()
        val allowReread = CompletableDeferred<Unit>()

        h.api.onClose = { _, _ ->
            closeStarted.complete(Unit)
            allowClose.await()
            throw PosApiException(null, "NETWORK_ERROR", "lost response after commit")
        }
        h.api.onSession = {
            rereadStarted.complete(Unit)
            allowReread.await()
            takeawaySession(id = "s-1", state = "CLOSED", draftState = null)
        }

        val firstClose = async { h.session.close() }
        closeStarted.await()
        assertNull(h.session.close())
        allowClose.complete(Unit)
        rereadStarted.await()
        allowReread.complete(Unit)
        assertNull(firstClose.await())

        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
    }

    @Test
    fun closeSessionClearsActiveSessionWithoutGoneNoticeAndSharedPathSerializes() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "sess-1"
        val activeSession = takeawaySession(id = "sess-1", draftState = null)
        h.store.applySession(activeSession)
        val closeIds = mutableListOf<String>()
        h.api.onClose = { sessionId, reqId ->
            closeIds += reqId
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "101")
        }

        val result = h.session.closeSession("sess-1")
        assertTrue(result?.isSuccess == true)
        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)
        assertNull(h.store.state.value.notice)
        assertEquals(1, closeIds.size)

        // Retrying an already-closed session mints a fresh id after the 409 clear.
        h.api.onClose = { _, reqId ->
            closeIds += reqId
            throw PosApiException(409, ServerErrorCodes.SERVICE_SESSION_ALREADY_CLOSED, "already closed")
        }
        assertTrue(h.session.closeSession("sess-1")?.isFailure == true)
        assertNotEquals(closeIds[0], closeIds[1])
    }

    @Test
    fun closeSessionFromOtherSurfaceDoesNotClearDifferentActiveSession() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        h.api.onClose = { sessionId, _ ->
            CompletedSale(id = "sale-2", serviceSessionId = sessionId, serviceNumber = "202")
        }

        assertTrue(h.session.closeSession("s-2")?.isSuccess == true)
        assertEquals("s-1", h.prefs.activeSessionId)
        assertEquals("s-1", h.store.state.value.session?.id)
    }

    @Test
    fun holdAndOpenDelegateToProjectionPointer() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        h.store.applySession(takeawaySession(id = "s-1"))
        h.session.hold()
        assertTrue(h.api.calls.isEmpty())
        assertNull(h.prefs.activeSessionId)
        assertNull(h.store.state.value.session)

        val target = takeawaySession(id = "s-5")
        h.api.onSession = { id ->
            assertEquals("s-5", id)
            target
        }
        h.session.open("s-5")
        runCurrent()
        assertEquals("s-5", h.prefs.activeSessionId)
        assertEquals(target, h.store.state.value.session)
        assertEquals(listOf("session s-5"), h.api.calls)
    }

    @Test
    fun outOfOrderEditDoesNothingWhenNoFieldsChanged() = runTest {
        val h = buildHarness(scope = backgroundScope)
        h.prefs.activeSessionId = "s-1"
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        h.store.applySession(takeawaySession(id = "s-1", items = listOf(line)))
        val config = PickerConfig(null, emptyList(), "", 1)
        val edit = DraftLineEdit(stored = config, prefill = config, gone = emptyList(), temporary = emptyList())
        assertTrue(h.session.editLine(line, edit, config))
        assertTrue(h.api.calls.isEmpty())
    }
}
