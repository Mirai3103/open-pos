package com.laffy.openpos.feature.sales

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.MenuSize
import com.laffy.openpos.core.network.ModifierGroup
import com.laffy.openpos.core.network.ModifierOption
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.SelectedOption
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.storage.AppPrefs
import com.laffy.openpos.feature.sales.rules.PickerConfig
import com.laffy.openpos.feature.sales.rules.openDraftLine
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeSalePrefs(
    override var serverUrl: String? = "http://192.168.1.10:8080",
    override var token: String? = "tok-1",
    override var lastLoginCode: String? = "TH01",
    override var activeSessionId: String? = null,
) : AppPrefs

private fun takeawaySession(
    id: String = "s-1",
    state: String = "ACTIVE",
    serviceMode: String = "TAKEAWAY",
    items: List<DraftItem> = emptyList(),
    draftState: String? = "EDITABLE",
) = ServiceSession(
    id = id,
    serviceNumber = "M01",
    serviceMode = serviceMode,
    state = state,
    createdAt = "2026-12-28T06:00:00Z",
    draft = if (draftState != null) Draft(id = "d-1", state = draftState, items = items) else null,
)

private fun sampleItem(
    id: String = "item-1",
    name: String = "Cà phê sữa đá",
    sizes: List<MenuSize> = emptyList(),
    modifierGroups: List<ModifierGroup> = emptyList(),
) = MenuItem(
    id = id,
    name = name,
    priceVnd = 29_000L,
    sizes = sizes,
    modifierGroups = modifierGroups,
)

private fun sampleCategory() = MenuCategory(
    id = "cat-1",
    name = "Cà phê Việt",
    items = listOf(sampleItem()),
)

@OptIn(ExperimentalCoroutinesApi::class)
class SaleStoreTest {
    private fun idSequence(): () -> String {
        var n = 0
        return { "req-${++n}" }
    }

    @Test
    fun firstItemStartsTakeawayThenAdds() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val addedSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        api.onStartTakeaway = { takeawaySession(id = "s-1") }
        api.onAddItem = { _, _, _ -> addedSession }

        val ok = store.addItem(sampleItem(), PickerConfig(sizeId = null, optionIds = emptyList(), note = "", quantity = 1))

        assertTrue(ok)
        assertEquals(listOf("startTakeaway req-1", "addItem s-1 item-1 req-2"), api.calls)
        assertEquals("s-1", prefs.activeSessionId)
        assertEquals(addedSession, store.state.value.session)
        assertNull(store.state.value.notice)
    }

    @Test
    fun lostStartAnswerReusesTheRequestId() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        var attempt = 0
        val startIds = mutableListOf<String>()
        api.onStartTakeaway = { reqId ->
            startIds += reqId
            attempt += 1
            if (attempt == 1) {
                throw PosApiException(null, "NETWORK_ERROR", "connection reset")
            }
            takeawaySession(id = "s-9")
        }
        api.onAddItem = { _, _, _ -> takeawaySession(id = "s-9") }

        val first = store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1))
        assertFalse(first)
        assertNull(prefs.activeSessionId)

        val second = store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1))
        assertTrue(second)
        assertEquals("s-9", prefs.activeSessionId)
        assertEquals(2, startIds.size)
        assertEquals(startIds[0], startIds[1])
    }

    @Test
    fun quantityAboveOneAddsToTheMatchingLine() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val existingLine = DraftItem(
            id = "line-1",
            menuItemId = "item-1",
            name = "Cà phê sữa đá",
            sizeId = "size-m",
            quantity = 2,
            preparationNote = "Ít đá",
            selectedOptions = listOf(SelectedOption(id = "opt-1", name = "Trân châu")),
        )
        val initialSession = takeawaySession(id = "s-1", items = listOf(existingLine))
        val afterAdd = takeawaySession(id = "s-1", items = listOf(existingLine.copy(quantity = 3)))
        val afterSetQty = takeawaySession(id = "s-1", items = listOf(existingLine.copy(quantity = 5)))
        store.applySession(initialSession)
        api.onAddItem = { _, _, _ -> afterAdd }
        api.onSetQuantity = { _, _, qty, _ ->
            assertEquals(5, qty)
            afterSetQty
        }

        val ok = store.addItem(
            sampleItem(),
            PickerConfig(sizeId = "size-m", optionIds = listOf("opt-1"), note = "  Ít đá  ", quantity = 3),
        )

        assertTrue(ok)
        assertEquals(
            listOf(
                "addItem s-1 item-1 req-1",
                "setQuantity s-1 line-1 5 req-2",
            ),
            api.calls,
        )
        assertEquals(5, store.state.value.session?.draft?.items?.single()?.quantity)
    }

    @Test
    fun secondCommandWhileBusyIsNotSent() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val addStarted = CompletableDeferred<Unit>()
        val allowAdd = CompletableDeferred<Unit>()
        api.onAddItem = { _, _, _ ->
            addStarted.complete(Unit)
            allowAdd.await()
            takeawaySession(id = "s-1")
        }

        val firstJob = async { store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)) }
        addStarted.await()
        assertTrue(store.state.value.busy)

        val secondResult = store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1))
        assertFalse(secondResult)
        assertEquals(listOf("addItem s-1 item-1 req-1"), api.calls)

        allowAdd.complete(Unit)
        assertTrue(firstJob.await())
        assertFalse(store.state.value.busy)
    }

    @Test
    fun editSendsOnlyChangesSizeLast() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val item = sampleItem(
            sizes = listOf(MenuSize("size-m", "M", 29_000L), MenuSize("size-l", "L", 35_000L)),
            modifierGroups = listOf(
                ModifierGroup(
                    id = "g-1",
                    name = "Topping",
                    maxSelections = 2,
                    options = listOf(ModifierOption("opt-1", "Trân châu"), ModifierOption("opt-2", "Thạch")),
                ),
            ),
        )
        val line = DraftItem(
            id = "line-1",
            menuItemId = "item-1",
            name = "Cà phê sữa đá",
            sizeId = "size-m",
            quantity = 1,
            preparationNote = "Ít ngọt",
            selectedOptions = listOf(SelectedOption("opt-1", name = "Trân châu")),
        )
        val edit = openDraftLine(item, line)
        val session = takeawaySession(id = "s-1", items = listOf(line))
        api.onSetModifiers = { _, _, ids, _ ->
            assertEquals(listOf("opt-1", "opt-2"), ids)
            session
        }
        api.onSetNote = { _, _, note, _ ->
            assertEquals("Không đường", note)
            session
        }
        api.onSetSize = { _, _, sizeId, _ ->
            assertEquals("size-l", sizeId)
            session
        }

        val ok = store.editLine(
            line = line,
            edit = edit,
            config = PickerConfig(
                sizeId = "size-l",
                optionIds = listOf("opt-1", "opt-2"),
                note = "Không đường",
                quantity = 1, // unchanged
            ),
        )

        assertTrue(ok)
        assertEquals(
            listOf(
                "setModifiers s-1 line-1 req-1",
                "setNote s-1 line-1 req-2",
                "setSize s-1 line-1 size-l req-3",
            ),
            api.calls,
        )
    }

    @Test
    fun zeroQuantityRemovesTheLine() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        api.onRemoveItem = { _, _, _ -> takeawaySession(id = "s-1", items = emptyList()) }

        val ok = store.setQuantity(line, 0)

        assertTrue(ok)
        assertEquals(listOf("removeItem s-1 line-1 req-1"), api.calls)
        assertTrue(store.state.value.session?.draft?.items.orEmpty().isEmpty())
    }

    @Test
    fun staleRefetchDoesNotOverwriteACommand() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())

        val oldSession = takeawaySession(id = "s-1", items = emptyList())
        val newerSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-new", menuItemId = "item-1", name = "Mới", quantity = 1)),
        )
        val firstReadStarted = CompletableDeferred<Unit>()
        val releaseFirstRead = CompletableDeferred<Unit>()
        var sessionReads = 0

        api.onSessions = { listOf(oldSession) }
        api.onSession = {
            sessionReads += 1
            if (sessionReads == 1) {
                firstReadStarted.complete(Unit)
                releaseFirstRead.await()
                oldSession
            } else {
                newerSession
            }
        }

        val refreshJob = launch { store.refresh(setOf("sales")) }
        firstReadStarted.await()

        val cmdResult = store.command {
            store.applySession(newerSession)
            newerSession
        }
        assertNotNull(cmdResult)
        assertEquals(newerSession, store.state.value.session)

        releaseFirstRead.complete(Unit)
        refreshJob.join()

        assertEquals(2, sessionReads)
        assertEquals(newerSession, store.state.value.session)
    }

    @Test
    fun olderRefreshDoesNotOverwriteNewerRefresh() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val olderSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-old", menuItemId = "item-1", name = "Cũ", quantity = 1)),
        )
        val newerSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-new", menuItemId = "item-1", name = "Mới", quantity = 1)),
        )
        val firstReadStarted = CompletableDeferred<Unit>()
        val releaseFirstRead = CompletableDeferred<Unit>()
        var sessionReads = 0

        api.onSession = {
            sessionReads += 1
            if (sessionReads == 1) {
                firstReadStarted.complete(Unit)
                releaseFirstRead.await()
                olderSession
            } else {
                newerSession
            }
        }

        val firstRefresh = launch { store.refresh(setOf("sales")) }
        firstReadStarted.await()
        store.refresh(setOf("sales"))
        assertEquals(newerSession, store.state.value.session)

        releaseFirstRead.complete(Unit)
        firstRefresh.join()

        assertEquals(newerSession, store.state.value.session)
    }

    @Test
    fun unknownOutcomeRereadsBeforeEnabling() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val serverSession = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        val rereadStarted = CompletableDeferred<Unit>()
        val allowReread = CompletableDeferred<Unit>()

        api.onAddItem = { _, _, _ -> throw PosApiException(null, "NETWORK_ERROR", "timeout") }
        api.onSession = {
            rereadStarted.complete(Unit)
            allowReread.await()
            serverSession
        }

        val addJob = async { store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)) }
        rereadStarted.await()

        // busy stays true until the re-read finishes
        assertTrue(store.state.value.busy)

        allowReread.complete(Unit)
        val ok = addJob.await()

        assertFalse(ok)
        assertFalse(store.state.value.busy)
        assertEquals(serverSession, store.state.value.session)
        assertEquals(listOf("addItem s-1 item-1 req-1", "session s-1"), api.calls)
    }

    @Test
    fun unknownOutcomeWithFailedRereadTurnsDisconnected() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        store.setConnected(true)
        api.onAddItem = { _, _, _ -> throw PosApiException(504, "GATEWAY_TIMEOUT", "timeout") }
        api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        val ok = store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1))

        assertFalse(ok)
        assertFalse(store.state.value.connected)
        assertFalse(store.state.value.canSell)
        assertFalse(store.state.value.busy)
    }

    @Test
    fun conflictRereads() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        val refreshed = takeawaySession(id = "s-1", items = listOf(line.copy(quantity = 4)))
        api.onSetQuantity = { _, _, _, _ -> throw PosApiException(409, "CONFLICT", "conflict") }
        api.onSession = { refreshed }

        val ok = store.setQuantity(line, 2)

        assertFalse(ok)
        assertEquals(listOf("setQuantity s-1 line-1 2 req-1", "session s-1"), api.calls)
        assertEquals(4, store.state.value.session?.draft?.items?.single()?.quantity)
        assertEquals(R.string.error_conflict, store.state.value.notice)
    }

    @Test
    fun orderClosedElsewhereClearsThePanelWithNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())

        // Case 1: CLOSED
        prefs.activeSessionId = "s-1"
        store.applySession(takeawaySession(id = "s-1"))
        api.onSession = { takeawaySession(id = "s-1", state = "CLOSED") }
        api.onSessions = { emptyList() }
        store.refresh(setOf("sales"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(R.string.sale_order_gone, store.state.value.notice)

        // Case 2: DINE_IN
        store.dismissNotice()
        prefs.activeSessionId = "s-2"
        store.applySession(takeawaySession(id = "s-2"))
        api.onSession = { takeawaySession(id = "s-2", state = "ACTIVE", serviceMode = "DINE_IN") }
        store.refresh(setOf("sales"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(R.string.sale_order_gone, store.state.value.notice)

        // Case 3: 404
        store.dismissNotice()
        prefs.activeSessionId = "s-3"
        store.applySession(takeawaySession(id = "s-3"))
        api.onSession = { throw PosApiException(404, "SERVICE_SESSION_NOT_FOUND", "gone") }
        store.refresh(setOf("sales"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(R.string.sale_order_gone, store.state.value.notice)
    }

    @Test
    fun ownCloseShowsNoNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        store.applySession(takeawaySession(id = "s-1", draftState = null))
        val expectedSale = CompletedSale(id = "sale-1", serviceSessionId = "s-1", serviceNumber = "M01")
        api.onClose = { _, _ -> expectedSale }

        val sale = store.close()

        assertEquals(expectedSale, sale)
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.notice)
    }

    @Test
    fun failedReadKeepsWhatIsOnScreen() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val menu = listOf(sampleCategory())
        val session = takeawaySession(id = "s-1")
        api.onSellableMenu = { menu }
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "OPEN") }
        api.onSessions = { listOf(session) }
        api.onSession = { session }

        store.refresh()
        assertTrue(store.state.value.connected)
        assertTrue(store.state.value.canSell)
        assertEquals(menu, store.state.value.menu)
        assertEquals(session, store.state.value.session)

        api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh(setOf("sales"))

        assertFalse(store.state.value.connected)
        assertFalse(store.state.value.canSell)
        assertEquals(menu, store.state.value.menu)
        assertEquals(session, store.state.value.session)
        assertEquals(true, store.state.value.shiftOpen)
    }

    @Test
    fun holdKeepsTheServerDraft() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        store.applySession(takeawaySession(id = "s-1"))

        store.hold()

        assertTrue(api.calls.isEmpty())
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
    }

    @Test
    fun restartReopensTheStoredOrder() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-42")
        val stored = takeawaySession(
            id = "s-42",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Trà sữa", quantity = 2)),
        )
        api.onSession = { id ->
            assertEquals("s-42", id)
            stored
        }
        api.onSessions = { listOf(stored) }
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "OPEN") }
        api.onSellableMenu = { listOf(sampleCategory()) }

        val restartedStore = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        restartedStore.refresh()

        assertEquals(stored, restartedStore.state.value.session)
        assertTrue(api.calls.contains("session s-42"))
    }

    @Test
    fun topicsMapToExpectedReads() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        api.onSession = { takeawaySession(id = "s-1") }
        api.onSessions = { emptyList() }
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }

        store.refresh(setOf("sales"))
        assertEquals(setOf("sessions", "session s-1"), api.calls.toSet())
        api.calls.clear()

        store.refresh(setOf("preparation"))
        assertEquals(setOf("sessions", "session s-1"), api.calls.toSet())
        api.calls.clear()

        store.refresh(setOf("shift"))
        assertEquals(listOf("currentShift"), api.calls)
        api.calls.clear()

        store.refresh(setOf("catalog"))
        assertEquals(setOf("sellableMenu", "session s-1"), api.calls.toSet())
        api.calls.clear()

        store.refresh(setOf("guest_orders", "tables"))
        assertTrue(api.calls.isEmpty())
    }

    @Test
    fun applySessionIgnoresDifferentOrder() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val active = takeawaySession(id = "s-1")
        val other = takeawaySession(id = "s-2")

        store.applySession(active)
        store.applySession(other)

        assertEquals(active, store.state.value.session)
    }

    @Test
    fun clearInMemoryStateKeepsActiveSessionId() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-77")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        store.applySession(takeawaySession(id = "s-77"))
        store.showNotice(R.string.error_conflict)
        store.setConnected(true)

        store.clearInMemoryState()

        assertEquals("s-77", prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.menu)
        assertNull(store.state.value.shiftOpen)
        assertNull(store.state.value.notice)
        assertFalse(store.state.value.connected)
        assertTrue(store.state.value.pending.isEmpty())
    }

    @Test
    fun openLoadsSelectedSession() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = this, newId = idSequence())
        val target = takeawaySession(id = "s-5")
        api.onSession = { id ->
            assertEquals("s-5", id)
            target
        }

        store.open("s-5")
        advanceUntilIdle()

        assertEquals("s-5", prefs.activeSessionId)
        assertEquals(target, store.state.value.session)
        assertEquals(listOf("session s-5"), api.calls)
    }

    @Test
    fun closingShiftDisablesSelling() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "CLOSING") }

        store.refresh(setOf("shift"))

        assertEquals(false, store.state.value.shiftOpen)
        assertFalse(store.state.value.canSell)
    }

    @Test
    fun ownAbandonShowsNoNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        store.applySession(takeawaySession(id = "s-1"))
        api.onAbandon = { _, _ -> takeawaySession(id = "s-1", state = "ABANDONED", draftState = null) }

        val ok = store.abandon()

        assertTrue(ok)
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.notice)
    }

    @Test
    fun lostAbandonAnswerReusesTheRequestId() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = this, newId = idSequence())
        store.applySession(takeawaySession(id = "s-1"))
        val abandonIds = mutableListOf<String>()
        var attempts = 0
        api.onAbandon = { _, reqId ->
            abandonIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "lost")
            takeawaySession(id = "s-1", state = "ABANDONED", draftState = null)
        }
        api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        assertFalse(store.abandon())
        runCurrent()
        assertTrue(store.abandon())
        assertEquals(abandonIds[0], abandonIds[1])
        assertNull(store.state.value.notice)
    }

    @Test
    fun cancellationDuringRereadUnwedgesStore() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        val rereadStarted = CompletableDeferred<Unit>()
        val allowReread = CompletableDeferred<Unit>()
        api.onSetQuantity = { _, _, _, _ -> throw PosApiException(409, "CONFLICT", "conflict") }
        api.onSession = {
            rereadStarted.complete(Unit)
            allowReread.await()
            takeawaySession(id = "s-1", items = listOf(line))
        }

        val firstJob = launch { store.setQuantity(line, 2) }
        rereadStarted.await()
        assertTrue(store.state.value.busy)

        firstJob.cancel()
        firstJob.join()

        assertFalse(store.state.value.busy)

        api.onSetQuantity = { _, _, qty, _ -> takeawaySession(id = "s-1", items = listOf(line.copy(quantity = qty))) }
        val secondOk = store.setQuantity(line, 3)
        assertTrue(secondOk)
        assertEquals(3, store.state.value.session?.draft?.items?.single()?.quantity)
    }

    @Test
    fun nonSession404KeepsActiveOrderAndShowsSpecificNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        val session = takeawaySession(id = "s-1", items = listOf(line))
        store.applySession(session)

        api.onSetQuantity = { _, _, _, _ ->
            throw PosApiException(404, "DRAFT_ITEM_NOT_FOUND", "draft item missing")
        }
        assertFalse(store.setQuantity(line, 2))
        assertEquals("s-1", prefs.activeSessionId)
        assertEquals(session, store.state.value.session)
        assertEquals(R.string.error_draft_item_not_found, store.state.value.notice)

        api.onAddItem = { _, _, _ ->
            throw PosApiException(404, "MENU_ITEM_NOT_FOUND", "menu item missing")
        }
        assertFalse(store.addItem(sampleItem(), PickerConfig(null, emptyList(), "", 1)))
        assertEquals("s-1", prefs.activeSessionId)
        assertEquals(session, store.state.value.session)
        assertEquals(R.string.error_menu_item_not_found, store.state.value.notice)
    }

    @Test
    fun doubleTapCloseDoesNotShowOrderGoneNoticeOnOwnClose() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        store.applySession(takeawaySession(id = "s-1", draftState = null))
        val closeStarted = CompletableDeferred<Unit>()
        val allowClose = CompletableDeferred<Unit>()
        val rereadStarted = CompletableDeferred<Unit>()
        val allowReread = CompletableDeferred<Unit>()

        api.onClose = { _, _ ->
            closeStarted.complete(Unit)
            allowClose.await()
            throw PosApiException(null, "NETWORK_ERROR", "lost response after commit")
        }
        api.onSession = {
            rereadStarted.complete(Unit)
            allowReread.await()
            takeawaySession(id = "s-1", state = "CLOSED", draftState = null)
        }

        val firstClose = async { store.close() }
        closeStarted.await()

        // Second tap arrives while the first close is in flight and must not clear selfClosedSessionId.
        val secondClose = store.close()
        assertNull(secondClose)

        allowClose.complete(Unit)
        rereadStarted.await()
        allowReread.complete(Unit)
        assertNull(firstClose.await())

        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.notice)
    }

    @Test
    fun signOutDuringCommandDoesNotLeakUnauthorizedNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val line = DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê", quantity = 1)
        store.applySession(takeawaySession(id = "s-1", items = listOf(line)))

        api.onSetQuantity = { _, _, _, _ ->
            // Simulate PosApiClient -> sessionManager.onAuthFailure(401) -> AppContainer collector.
            store.clearInMemoryState()
            throw PosApiException(401, "UNAUTHORIZED", "expired")
        }

        val ok = store.setQuantity(line, 2)

        assertFalse(ok)
        assertNull(store.state.value.notice)
        assertNull(store.state.value.session)
        assertEquals("s-1", prefs.activeSessionId)
    }

    @Test
    fun lostCloseAnswerReusesTheRequestId() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = this, newId = idSequence())
        store.applySession(takeawaySession(id = "s-1", draftState = null))
        val closeIds = mutableListOf<String>()
        var attempts = 0
        val expectedSale = CompletedSale(id = "sale-1", serviceSessionId = "s-1", serviceNumber = "010")
        api.onClose = { _, reqId ->
            closeIds += reqId
            attempts += 1
            if (attempts == 1) throw PosApiException(null, "NETWORK_ERROR", "lost")
            expectedSale
        }
        api.onSession = { throw PosApiException(null, "NETWORK_ERROR", "offline") }

        assertNull(store.close())
        runCurrent()
        val sale = store.close()
        assertEquals(expectedSale, sale)
        assertEquals(2, closeIds.size)
        assertEquals(closeIds[0], closeIds[1])
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertNull(store.state.value.notice)
    }

    @Test
    fun closeRefusalKeepsTheOrder() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val active = takeawaySession(id = "s-1", draftState = null)
        store.applySession(active)
        api.onClose = { _, _ ->
            throw PosApiException(409, "UNFULFILLED_PREPARATION_FOR_CLOSURE", "items not done")
        }
        api.onSession = { active }

        val sale = store.close()

        assertNull(sale)
        assertEquals("s-1", prefs.activeSessionId)
        assertEquals(active, store.state.value.session)
        assertEquals(R.string.error_unfulfilled_preparation_for_closure, store.state.value.notice)
    }

    @Test
    fun openingAnotherOrderKeepsTheCurrentDraft() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = this, newId = idSequence())
        val draft = takeawaySession(
            id = "s-1",
            items = listOf(DraftItem(id = "line-1", menuItemId = "item-1", name = "Cà phê sữa đá", quantity = 1)),
        )
        val other = takeawaySession(id = "s-2", draftState = null)
        store.applySession(draft)
        api.onSession = { id ->
            assertEquals("s-2", id)
            other
        }

        store.open("s-2")
        advanceUntilIdle()

        assertEquals(listOf("session s-2"), api.calls)
        assertEquals("s-2", prefs.activeSessionId)
        assertEquals(other, store.state.value.session)
        assertNull(store.state.value.notice)
    }
}
