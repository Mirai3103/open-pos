package com.laffy.openpos.feature.sales

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CurrentShift
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.MenuCategory
import com.laffy.openpos.core.network.MenuItem
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ServerErrorCodes
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.core.network.StoreProfile
import com.laffy.openpos.core.network.TableOccupant
import com.laffy.openpos.core.network.TableOverviewRow
import com.laffy.openpos.core.network.VietQrBeneficiary
import com.laffy.openpos.feature.sales.rules.FollowNoticeData
import com.laffy.openpos.feature.tables.rules.TableCardState
import com.laffy.openpos.testing.FakeAppPrefs
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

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

private fun dineInSession(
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

private fun sampleItem(
    id: String = "item-1",
    name: String = "Cà phê sữa đá",
) = MenuItem(
    id = id,
    name = name,
    priceVnd = 29_000L,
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
    fun refreshTablesFetchesTablesOverviewWithoutRefetchingMenu() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        api.onTablesOverview = {
            listOf(
                TableOverviewRow(id = "t-1", name = "Bàn 1", available = true),
                TableOverviewRow(
                    id = "t-2",
                    name = "Bàn 2",
                    available = true,
                    currentServiceSessions = listOf(TableOccupant("s-2", "B02")),
                ),
            )
        }
        api.onSellableMenu = { throw AssertionError("sellableMenu must not be fetched") }

        store.refresh(setOf("tables"))

        assertEquals(listOf("tablesOverview"), api.calls)
        assertTrue(store.state.value.tablesLoaded)
        assertEquals(2, store.state.value.tables.size)
        assertEquals(TableCardState.FREE, store.state.value.tables[0].state)
        assertEquals(TableCardState.OCCUPIED, store.state.value.tables[1].state)
        assertTrue(store.state.value.connected)
    }

    @Test
    fun refreshAllTopicsFetchesStoreProfileAndPopulatesUnassigned() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val fixedNowMs = java.time.Instant.parse("2026-12-28T06:15:00Z").toEpochMilli()
        val store = SaleStore(
            api = { api },
            prefs = prefs,
            scope = backgroundScope,
            newId = idSequence(),
            nowMs = { fixedNowMs },
        )
        val profile = StoreProfile(
            storeName = "Quán Mẫu",
            transferPrefix = "QM",
            vietqr = VietQrBeneficiary(
                bankBin = "970436",
                bankShortName = "VCB",
                accountNumber = "0123456789",
                accountName = "QUAN MAU",
            ),
        )
        val unassignedOlder = dineInSession(
            id = "u-1",
            serviceNumber = "B01",
            tables = emptyList(),
            createdAt = "2026-12-28T06:00:00Z",
        )
        val unassignedNewer = dineInSession(
            id = "u-2",
            serviceNumber = "B02",
            tables = emptyList(),
            createdAt = "2026-12-28T06:10:00Z",
        )
        val seated = dineInSession(
            id = "d-3",
            serviceNumber = "B03",
            tables = listOf(SessionTable("t-3", "Bàn 3")),
            createdAt = "2026-12-28T06:05:00Z",
        )
        val takeaway = takeawaySession(id = "t-1")

        api.onSellableMenu = { listOf(sampleCategory()) }
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "OPEN") }
        api.onTablesOverview = { listOf(TableOverviewRow(id = "t-3", name = "Bàn 3", available = true)) }
        api.onStoreProfile = { profile }
        api.onSessions = { listOf(unassignedNewer, seated, takeaway, unassignedOlder) }

        store.refresh(ALL_TOPICS)

        assertEquals(
            setOf("sellableMenu", "currentShift", "tablesOverview", "storeProfile", "sessions"),
            api.calls.toSet(),
        )
        assertEquals(profile, store.state.value.storeProfile)
        assertTrue(store.state.value.tablesLoaded)
        assertEquals(listOf(unassignedNewer, seated, takeaway, unassignedOlder), store.state.value.sessions)
        assertEquals(listOf("u-1", "u-2"), store.state.value.unassigned.map { it.sessionId })
        assertEquals(15L, store.state.value.unassigned[0].minutes)
        assertEquals(5L, store.state.value.unassigned[1].minutes)
        assertTrue(store.state.value.connected)
    }

    @Test
    fun topicsMapToExpectedReads() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        api.onSession = { takeawaySession(id = "s-1") }
        api.onSessions = { emptyList() }
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "OPEN") }
        api.onSellableMenu = { emptyList() }

        store.refresh(setOf("sales"))
        assertEquals(setOf("sessions", "tablesOverview", "session s-1"), api.calls.toSet())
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
        assertEquals(listOf("tablesOverview"), api.calls)
    }

    @Test
    fun applySessionIgnoresDifferentOrder() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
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
        val prefs = FakeAppPrefs(activeSessionId = "s-77")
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
        assertEquals(0, store.state.value.pendingCount)
    }

    @Test
    fun restartReopensTheStoredOrder() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-42")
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
    fun orderClosedElsewhereClearsThePanelWithNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())

        prefs.activeSessionId = "s-1"
        store.applySession(takeawaySession(id = "s-1"))
        api.onSession = { takeawaySession(id = "s-1", state = "CLOSED") }
        api.onSessions = { emptyList() }
        store.refresh(setOf("sales"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(R.string.sale_order_gone, store.state.value.notice)

        store.dismissNotice()
        prefs.activeSessionId = "s-2"
        store.applySession(takeawaySession(id = "s-2"))
        api.onSession = { takeawaySession(id = "s-2", state = "ABANDONED") }
        store.refresh(setOf("sales"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(R.string.sale_order_gone, store.state.value.notice)

        store.dismissNotice()
        prefs.activeSessionId = "s-3"
        store.applySession(takeawaySession(id = "s-3"))
        api.onSession = { throw PosApiException(404, ServerErrorCodes.SERVICE_SESSION_NOT_FOUND, "gone") }
        store.refresh(setOf("sales"))
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.session)
        assertEquals(R.string.sale_order_gone, store.state.value.notice)
    }

    @Test
    fun refreshComputesPendingCountFromNonBlankSessionIdsAndKeepsItOnFailedSessionsRead() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        api.onSessions = {
            listOf(
                takeawaySession(id = "s-1"),
                takeawaySession(id = "s-2"),
                takeawaySession(id = "   "),
                takeawaySession(id = "s-3"),
            )
        }

        store.refresh(setOf("sales"))
        assertEquals(3, store.state.value.pendingCount)

        api.onSessions = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh(setOf("sales"))
        assertEquals(3, store.state.value.pendingCount)
    }

    @Test
    fun failedReadKeepsWhatIsOnScreen() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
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
    fun olderRefreshDoesNotOverwriteNewerRefresh() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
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
    fun staleRefetchDoesNotOverwriteACommand() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s-1")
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
    fun activeDineInSessionStaysAliveAcrossRefreshes() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "d-1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val activeDineIn = dineInSession(
            id = "d-1",
            tables = listOf(SessionTable("t-4", "Bàn 4")),
        )
        store.applySession(activeDineIn)
        api.onSession = { activeDineIn }
        api.onSessions = { listOf(activeDineIn) }
        api.onTablesOverview = { emptyList() }

        store.refresh(setOf("sales"))

        assertEquals("d-1", prefs.activeSessionId)
        assertEquals(activeDineIn, store.state.value.session)
        assertNull(store.state.value.notice)
    }

    @Test
    fun refreshFollowsMergedSessionAndSetsFollowNoticeExcludingAbsorbedTable() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val activeBeforeMerge = dineInSession(
            id = "s1",
            tables = listOf(SessionTable("t-4", "Bàn 4")),
        )
        val merged = dineInSession(
            id = "s1",
            state = "MERGED",
            mergedInto = "s2",
            tables = emptyList(),
            draftState = null,
        )
        val survivor = dineInSession(
            id = "s2",
            tables = listOf(SessionTable("t-3", "Bàn 3"), SessionTable("t-4", "Bàn 4")),
            draftState = null,
        )
        store.applySession(activeBeforeMerge)
        api.onSessions = { listOf(survivor) }
        api.onTablesOverview = { emptyList() }
        api.onSession = { id -> if (id == "s1") merged else survivor }

        store.refresh(setOf("sales"))

        assertEquals("s2", prefs.activeSessionId)
        assertEquals(survivor, store.state.value.session)
        assertEquals(FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 3"), store.state.value.followNotice)
        assertNull(store.state.value.notice)

        store.dismissFollowNotice()
        assertNull(store.state.value.followNotice)
    }

    @Test
    fun applySessionHandlesMergedFollow() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = this, newId = idSequence())
        val activeBeforeMerge = dineInSession(id = "s1", tables = listOf(SessionTable("t-4", "Bàn 4")))
        val merged = dineInSession(id = "s1", state = "MERGED", mergedInto = "s2", tables = emptyList())
        val survivor = dineInSession(
            id = "s2",
            tables = listOf(SessionTable("t-3", "Bàn 3"), SessionTable("t-4", "Bàn 4")),
        )
        store.applySession(activeBeforeMerge)
        api.onSession = { survivor }

        store.applySession(merged)
        advanceUntilIdle()

        assertEquals("s2", prefs.activeSessionId)
        assertEquals(survivor, store.state.value.session)
        assertEquals(FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 3"), store.state.value.followNotice)
    }

    @Test
    fun ensureStoreProfileFetchesOnceWhenMissing() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs(activeSessionId = "s1")
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val profile = StoreProfile(storeName = "Quán A")
        api.onStoreProfile = { profile }

        store.ensureStoreProfile()
        store.ensureStoreProfile()
        assertEquals(listOf("storeProfile"), api.calls)
        assertEquals(profile, store.state.value.storeProfile)
    }

    @Test
    fun refreshTablesAndSessionsUpdatesBoth() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        api.onTablesOverview = { listOf(TableOverviewRow(id = "t-1", name = "Bàn 1")) }
        api.onSessions = { listOf(dineInSession(id = "u-1", tables = emptyList())) }

        store.refreshTablesAndSessions()

        assertEquals(setOf("tablesOverview", "sessions"), api.calls.toSet())
        assertTrue(store.state.value.tablesLoaded)
        assertEquals(1, store.state.value.tables.size)
        assertEquals(1, store.state.value.unassigned.size)
    }

    @Test
    fun refreshAllTopicsKeepsConnectedWhenStoreProfileFailsAndRetriesLazily() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val profile = StoreProfile(storeName = "Quán Mẫu")

        api.onSellableMenu = { listOf(sampleCategory()) }
        api.onCurrentShift = { CurrentShift(id = "shift-1", state = "OPEN") }
        api.onTablesOverview = { listOf(TableOverviewRow(id = "t-1", name = "Bàn 1", available = true)) }
        api.onSessions = { emptyList() }
        api.onStoreProfile = { throw PosApiException(500, "INTERNAL_ERROR", "profile down") }

        store.refresh(ALL_TOPICS)

        assertTrue(store.state.value.connected)
        assertTrue(store.state.value.canSell)
        assertNull(store.state.value.storeProfile)

        api.onStoreProfile = { profile }
        store.ensureStoreProfile()
        assertEquals(profile, store.state.value.storeProfile)
    }

    @Test
    fun applyShiftUpdatesShiftOpenAndShiftClosing() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())

        store.applyShift(null)
        assertEquals(false, store.state.value.shiftOpen)
        assertNull(store.state.value.shiftState)
        assertFalse(store.state.value.shiftClosing)

        store.applyShift(CurrentShift(id = "sh-1", state = "OPEN"))
        assertEquals(true, store.state.value.shiftOpen)
        assertEquals("OPEN", store.state.value.shiftState)
        assertFalse(store.state.value.shiftClosing)

        store.applyShift(CurrentShift(id = "sh-1", state = "CLOSING"))
        assertEquals(false, store.state.value.shiftOpen)
        assertEquals("CLOSING", store.state.value.shiftState)
        assertTrue(store.state.value.shiftClosing)

        store.applyShift(null)
        assertEquals(false, store.state.value.shiftOpen)
        assertNull(store.state.value.shiftState)
        assertFalse(store.state.value.shiftClosing)
    }

    @Test
    fun refreshWithIncludeShiftFalseSkipsCurrentShiftAndStillReadsStoreProfile() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())
        val profile = StoreProfile(storeName = "Quán Mẫu")

        api.onSellableMenu = { listOf(sampleCategory()) }
        api.onCurrentShift = { throw AssertionError("currentShift must not be called when includeShift = false") }
        api.onTablesOverview = { listOf(TableOverviewRow(id = "t-1", name = "Bàn 1", available = true)) }
        api.onSessions = { emptyList() }
        api.onStoreProfile = { profile }

        store.refresh(ALL_TOPICS, includeShift = false)

        assertEquals(
            setOf("sellableMenu", "tablesOverview", "storeProfile", "sessions"),
            api.calls.toSet(),
        )
        assertEquals(profile, store.state.value.storeProfile)
        assertTrue(store.state.value.connected)

        api.calls.clear()
        store.refresh(setOf(SaleStore.TOPIC_SHIFT), includeShift = false)
        assertTrue(api.calls.isEmpty())
    }

    @Test
    fun refreshShiftTopicUpdatesAndClearsShiftState() = runTest {
        val api = FakePosApi()
        val prefs = FakeAppPrefs()
        val store = SaleStore(api = { api }, prefs = prefs, scope = backgroundScope, newId = idSequence())

        api.onCurrentShift = { CurrentShift(id = "sh-1", state = "CLOSING") }
        store.refresh(setOf(SaleStore.TOPIC_SHIFT))
        assertEquals(false, store.state.value.shiftOpen)
        assertEquals("CLOSING", store.state.value.shiftState)
        assertTrue(store.state.value.shiftClosing)

        api.onCurrentShift = { null }
        store.refresh(setOf(SaleStore.TOPIC_SHIFT))
        assertEquals(false, store.state.value.shiftOpen)
        assertNull(store.state.value.shiftState)
        assertFalse(store.state.value.shiftClosing)
    }

    @Test
    fun setPreferredPaymentMethodUpdatesState() = runTest {
        val api = FakePosApi()
        val store = SaleStore(api = { api }, prefs = FakeAppPrefs(), scope = backgroundScope, newId = idSequence())
        store.setPreferredPaymentMethod(
            com.laffy.openpos.feature.sales.rules.PaymentMethod.MANUAL_QR,
        )
        assertEquals(
            com.laffy.openpos.feature.sales.rules.PaymentMethod.MANUAL_QR,
            store.state.value.preferredPaymentMethod,
        )
    }
}
