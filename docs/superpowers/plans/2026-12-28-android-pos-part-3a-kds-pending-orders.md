# Android POS Part 3A: Store Features (`kds`), Dedicated Pending Orders Screen & Direct Fulfillment Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enable Android cashier terminals to read store features (`kds` via `GET /api/v1/features` + `"features"` realtime topic), replace the narrow `PendingOrdersSheet` drawer with a dedicated 4th tab **`Đơn chờ`** displaying complete line items and orthogonal status badges, and support 1-tap counter fulfillment (`POST /api/v1/preparation/units/fulfill`) and quick session closure (`POST /api/v1/sales/service-sessions/{id}/close`) when KDS is OFF.

**Architecture:** Introduce a dedicated `core/features/StoreFeaturesStore` (reusable in Parts 3C and 4) and an app-scoped `feature/pending/PendingOrdersController` alongside pure Kotlin rules (`feature/pending/rules/PendingOrderLines.kt`) ported 1:1 from web `line-items.ts`. Keep `SaleStore` focused on active-session and catalog projections (adding only `TOPIC_FEATURES` and `markSessionClosed(sessionId)`), and promote pending orders into `PosTab.ORDERS` on `PosTopBar`.

**Tech Stack:** Kotlin 2.5.0, Jetpack Compose (BOM 2026.12.00, Material 3 Expressive 1.5.0), OkHttp 5.5.1, kotlinx.serialization 1.13.0, kotlinx.coroutines 1.11.0, JUnit 4 JVM unit tests.

**Spec:** [`docs/superpowers/specs/2026-12-28-android-pos-part-3a-kds-pending-orders-design.md`](../specs/2026-12-28-android-pos-part-3a-kds-pending-orders-design.md)

## Global Constraints

- `minSdk 24` (Android 7.0), `targetSdk 37`, `compileSdk 37` (+ minorApiLevel 1), JDK 17.
- **No Google Services** and **no new third-party dependencies**.
- **Compose only**, Material 3 Expressive tokens only (`MaterialTheme.colorScheme`, `PosTheme.status`, `PosTheme.state`, `PosSpacing`, `MaterialTheme.typography`, `mono*`, `MaterialTheme.shapes`). No literal `Color(...)` or `TextStyle`/`fontSize`/`fontWeight` overrides in feature UI.
- **Touch targets ≥ 48dp** (`PosSpacing.touchTarget`), WCAG AA contrast, Vietnamese UI copy with full diacritics in `res/values/strings.xml`.
- **Every shared component in `ui/components/` keeps `@Preview` functions.**
- **JVM unit tests only (`:app:testDebugUnitTest`).** Never add `src/androidTest`, Compose UI tests, Espresso, Robolectric, or E2E runners.
- **No server changes.** All commands and reads use existing `/api/v1` endpoints.
- **Command runner:** Run Gradle from `apps/android` via `.\gradlew.bat :app:testDebugUnitTest` (or `task android:test` / `task android:lint` / `task android:release` from repo root).

---

## File Structure

| Action | Path | Responsibility |
| --- | --- | --- |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt` | Add `UnitModifier`, `FulfillUnitOutcome`, `FulfillUnitsResult`; extend `ServiceSession`, `PreparationUnit`, `Allocation` |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt` | Add `features()` and `fulfillPreparationUnits(unitIds, requestId)` |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt` | Implement `GET /features`, `POST /preparation/units/fulfill`, skip `onAuthFailure` on `403 FEATURE_DISABLED` |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt` | Map `KDS_MODE_ACTIVE` and `FEATURE_DISABLED` |
| Modify | `apps/android/app/src/main/res/values/strings.xml` | Add Vietnamese strings for errors, top-bar tab, pending screen, filters, badges, and notices |
| Modify | `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt` | Add fake handlers for `features()` and `fulfillPreparationUnits(...)` |
| Modify | `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt` | Unit tests for `features()`, `fulfillPreparationUnits()`, `403 FEATURE_DISABLED`, extended DTO decoding |
| Modify | `apps/android/app/src/test/java/com/laffy/openpos/core/error/ErrorMessagesTest.kt` | Unit test for `KDS_MODE_ACTIVE` and `FEATURE_DISABLED` |
| Create | `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt` | Fail-closed `isKdsEnabled` + staleness-guarded `StoreFeaturesStore` |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ChangeLoop.kt` | Add `"features"` to `ALL_TOPICS` |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt` | Export `TOPIC_FEATURES = "features"` and add `markSessionClosed(sessionId)` |
| Create | `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt` | Unit tests for `isKdsEnabled`, `StoreFeaturesStore.refresh()`, staleness, failure, `reset()` |
| Create | `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/rules/PendingOrderLines.kt` | Pure line-item projection, orthogonal badges, mode/status/Vietnamese search filters, counts |
| Create | `apps/android/app/src/test/java/com/laffy/openpos/feature/pending/rules/PendingOrderLinesTest.kt` | Comprehensive JVM unit tests for `PendingOrderLines.kt` |
| Create | `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersController.kt` | App-scoped controller for 50-unit chunked fulfillment, preserved-ID quick close, non-blocking notices |
| Create | `apps/android/app/src/test/java/com/laffy/openpos/feature/pending/PendingOrdersControllerTest.kt` | JVM unit tests for chunking, `409 KDS_MODE_ACTIVE`, silent `INVALID_TRANSITION`, close retry & `markSessionClosed` |
| Create | `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrderCard.kt` | Order card composable with header, orthogonal badges, read-only order note, line items, direct fulfill & contextual footer |
| Create | `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrdersScreen.kt` | Full-screen `Đơn chờ` tab with toolbar, search, mode/status filter pills, notice banner, adaptive grid, empty states |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt` | Add `PosTab.ORDERS`, remove right-side pending button & `onOpenPending`, update `@Preview`s |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt` | Wire `storeFeaturesStore` and `pendingOrdersController`, reset on `AuthState.SignedOut` |
| Modify | `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` | Route `PosTab.ORDERS`, refresh features on start and `"features"` topic, remove `PendingOrdersSheet` & `pendingOpen` |
| Delete | `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersSheet.kt` | Replaced by dedicated `PendingOrdersScreen` tab |
| Modify | `apps/android/AGENTS.md` | Document `core/features/`, `PosTab.ORDERS`, and `PendingOrdersScreen`/`PendingOrdersController` |
| Modify | `ROADMAP.md` | Mark Part 3A as delivered (manual device UAT pending) and link the Part 3A spec |

---

### Task 1: Network Models, `PosApi` Endpoints, Error Messages & `FakePosApi`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt`
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Modify: `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/error/ErrorMessagesTest.kt`

**Interfaces:**
- Produces:
  - `UnitModifier(groupName: String = "", optionName: String = "")`
  - `FulfillUnitOutcome(preparationUnitId: String, status: String, code: String? = null)`
  - `FulfillUnitsResult(outcomes: List<FulfillUnitOutcome> = emptyList())`
  - `ServiceSession.orderNote: String?`
  - `PreparationUnit.modifiers: List<UnitModifier>`, `preparationNote: String?`, `priority: String?`, `stationName: String?`
  - `Allocation.committedQuantity: Int?`, `modifiers: List<UnitModifier>`
  - `PosApi.features(): Map<String, Boolean>`
  - `PosApi.fulfillPreparationUnits(unitIds: List<String>, requestId: String): FulfillUnitsResult`
  - `ErrorMessages`: `"KDS_MODE_ACTIVE"` → `R.string.error_kds_mode_active`, `"FEATURE_DISABLED"` → `R.string.error_feature_disabled`

- [ ] **Step 1: Add failing unit tests in `PosApiClientTest.kt` and `ErrorMessagesTest.kt`**

Append to `apps/android/app/src/test/java/com/laffy/openpos/core/error/ErrorMessagesTest.kt`:

```kotlin
    @Test
    fun part3AFeatureAndKdsErrorCodesMapToDistinctNonGenericResources() {
        val kdsRes = messageRes(PosApiException(409, "KDS_MODE_ACTIVE", "raw"))
        val disabledRes = messageRes(PosApiException(403, "FEATURE_DISABLED", "raw"))

        assertEquals(R.string.error_kds_mode_active, kdsRes)
        assertEquals(R.string.error_feature_disabled, disabledRes)
        assertNotEquals(kdsRes, disabledRes)
        assertNotEquals(R.string.error_generic, kdsRes)
        assertNotEquals(R.string.error_generic, disabledRes)
    }
```

Append to `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`:

```kotlin
    @Test
    fun featuresFetchesStoreFeatureMap() {
        val captured = serveCapture(
            "/api/v1/features",
            200,
            """{"success":true,"data":{"kds":false,"blind_shift_count":true}}""",
        )

        val features = runBlocking { authenticatedClient().features() }

        assertEquals(mapOf("kds" to false, "blind_shift_count" to true), features)
        assertEquals("GET", captured.single().method)
        assertEquals("Bearer tok-123", captured.single().authHeader)
    }

    @Test
    fun fulfillPreparationUnitsPostsBodyAndParsesOutcomes() {
        val captured = serveCapture(
            "/api/v1/preparation/units/fulfill",
            200,
            """{"success":true,"data":{"outcomes":[
                {"preparation_unit_id":"u-1","status":"FULFILLED"},
                {"preparation_unit_id":"u-2","status":"FAILED","code":"INVALID_TRANSITION"}
            ]}}""",
        )

        val result = runBlocking {
            authenticatedClient().fulfillPreparationUnits(
                unitIds = listOf("u-1", "u-2"),
                requestId = "req-1",
            )
        }

        assertEquals("POST", captured.single().method)
        assertTrue(captured.single().body.contains(""""request_id":"req-1""""))
        assertTrue(captured.single().body.contains(""""preparation_unit_ids":["u-1","u-2"]"""))
        assertEquals(2, result.outcomes.size)
        assertEquals(FulfillUnitOutcome("u-1", "FULFILLED", null), result.outcomes[0])
        assertEquals(FulfillUnitOutcome("u-2", "FAILED", "INVALID_TRANSITION"), result.outcomes[1])
    }

    @Test
    fun featureDisabled403DoesNotTriggerAuthFailure() {
        serve(
            "/api/v1/features",
            403,
            """{"success":false,"error":{"code":"FEATURE_DISABLED","message":"off"}}""",
        )
        var authFailures = 0
        val client = PosApiClient(
            baseUrl = baseUrl(),
            token = { "tok-123" },
            onAuthFailure = { _, _ -> authFailures += 1 },
        )

        val error = assertThrows(PosApiException::class.java) {
            runBlocking { client.features() }
        }

        assertEquals(403, error.statusCode)
        assertEquals("FEATURE_DISABLED", error.code)
        assertEquals(0, authFailures)
    }

    @Test
    fun sessionDecodesOrderNoteAndPreparationUnitDetails() {
        serve(
            "/api/v1/sales/service-sessions/s-1",
            200,
            """{"success":true,"data":{
                "id":"s-1",
                "service_number":"105",
                "service_mode":"DINE_IN",
                "state":"ACTIVE",
                "order_note":"Khách ngồi ngoài sân",
                "checks":[{"id":"c-1","state":"OPEN","allocations":[{
                    "id":"a-1","name":"Trà đào","committed_quantity":2,"allocated_quantity":2,
                    "amount_vnd":70000,"submitted":false,"withdrawn":false,
                    "modifiers":[{"group_name":"Đá","option_name":"Ít đá"}]
                }]}],
                "preparation_units":[{
                    "id":"u-1","order_item_id":"oi-1","unit_number":1,"state":"QUEUED",
                    "item_name":"Cà phê sữa","size_name":"Lớn","priority":"REMAKE",
                    "station_name":"Quầy pha chế","preparation_note":"Ít ngọt",
                    "modifiers":[{"group_name":"Topping","option_name":"Kem muối"}]
                }]
            }}""",
        )

        val session = runBlocking { authenticatedClient().session("s-1") }

        assertEquals("Khách ngồi ngoài sân", session.orderNote)
        val alloc = session.checks.single().allocations.single()
        assertEquals(2, alloc.committedQuantity)
        assertEquals(listOf(UnitModifier("Đá", "Ít đá")), alloc.modifiers)
        val unit = session.preparationUnits.single()
        assertEquals("REMAKE", unit.priority)
        assertEquals("Quầy pha chế", unit.stationName)
        assertEquals("Ít ngọt", unit.preparationNote)
        assertEquals(listOf(UnitModifier("Topping", "Kem muối")), unit.modifiers)
    }
```

- [ ] **Step 2: Run tests to verify compilation fails before implementation**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.PosApiClientTest" --tests "com.laffy.openpos.core.error.ErrorMessagesTest"`
Expected: FAIL (unresolved symbols `features`, `fulfillPreparationUnits`, `UnitModifier`, `FulfillUnitOutcome`, `error_kds_mode_active`, `error_feature_disabled`).

- [ ] **Step 3: Implement DTO extensions, API endpoints, error mappings, strings, and `FakePosApi`**

1. In `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`:
   - Add `@SerialName("order_note") val orderNote: String? = null` to `ServiceSession`.
   - Add `UnitModifier`:
     ```kotlin
     @Serializable
     data class UnitModifier(
         @SerialName("group_name") val groupName: String = "",
         @SerialName("option_name") val optionName: String = "",
     )
     ```
   - Extend `Allocation` with:
     ```kotlin
     @SerialName("committed_quantity") val committedQuantity: Int? = null,
     val modifiers: List<UnitModifier> = emptyList(),
     ```
   - Extend `PreparationUnit` with:
     ```kotlin
     val modifiers: List<UnitModifier> = emptyList(),
     @SerialName("preparation_note") val preparationNote: String? = null,
     val priority: String? = null,
     @SerialName("station_name") val stationName: String? = null,
     ```
   - Add `FulfillUnitOutcome` and `FulfillUnitsResult`:
     ```kotlin
     @Serializable
     data class FulfillUnitOutcome(
         @SerialName("preparation_unit_id") val preparationUnitId: String,
         val status: String,
         val code: String? = null,
     )

     @Serializable
     data class FulfillUnitsResult(
         val outcomes: List<FulfillUnitOutcome> = emptyList(),
     )
     ```

2. In `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt`:
   Add:
   ```kotlin
   suspend fun features(): Map<String, Boolean>
   suspend fun fulfillPreparationUnits(unitIds: List<String>, requestId: String): FulfillUnitsResult
   ```

3. In `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt`:
   - Import `kotlinx.serialization.builtins.MapSerializer` and `kotlinx.serialization.builtins.serializer`.
   - Implement:
     ```kotlin
     override suspend fun features(): Map<String, Boolean> = get(
         url = apiUrl("features"),
         dataSerializer = MapSerializer(String.serializer(), Boolean.serializer()),
     )

     override suspend fun fulfillPreparationUnits(
         unitIds: List<String>,
         requestId: String,
     ): FulfillUnitsResult = post(
         url = apiUrl("preparation", "units", "fulfill"),
         body = json.encodeToString(
             FulfillPreparationUnitsBody.serializer(),
             FulfillPreparationUnitsBody(
                 requestId = requestId,
                 preparationUnitIds = unitIds,
             ),
         ),
         dataSerializer = FulfillUnitsResult.serializer(),
     )
     ```
   - Add private body DTO:
     ```kotlin
     @Serializable
     private data class FulfillPreparationUnitsBody(
         @SerialName("request_id") val requestId: String,
         @SerialName("preparation_unit_ids") val preparationUnitIds: List<String>,
     )
     ```
   - Update `apiError()` and `companion object`:
     ```kotlin
     private const val CODE_FEATURE_DISABLED = "FEATURE_DISABLED"
     ```
     ```kotlin
     val skipAuthFailure = path in SKIP_AUTH_FAILURE_PATHS ||
         (statusCode == 403 && (code == CODE_MANAGER_APPROVAL_UNAVAILABLE || code == CODE_FEATURE_DISABLED))
     ```

4. In `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt`:
   Add to `ERROR_CODE_RESOURCES`:
   ```kotlin
   "KDS_MODE_ACTIVE" to R.string.error_kds_mode_active,
   "FEATURE_DISABLED" to R.string.error_feature_disabled,
   ```

5. In `apps/android/app/src/main/res/values/strings.xml` (right after `error_invalid_input`):
   ```xml
   <string name="error_kds_mode_active">Bếp KDS đang bật — vui lòng xử lý món trên màn hình Bếp KDS.</string>
   <string name="error_feature_disabled">Tính năng cửa hàng này hiện chưa được bật.</string>
   ```

6. In `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt`:
   Add handler lambdas + overrides:
   ```kotlin
   var onFeatures: suspend () -> Map<String, Boolean> = { mapOf("kds" to true) }
   var onFulfillPreparationUnits: suspend (List<String>, String) -> FulfillUnitsResult = { ids, _ ->
       FulfillUnitsResult(
           outcomes = ids.map { FulfillUnitOutcome(preparationUnitId = it, status = "FULFILLED") },
       )
   }
   ```
   ```kotlin
   override suspend fun features(): Map<String, Boolean> {
       calls += "features"
       return onFeatures()
   }

   override suspend fun fulfillPreparationUnits(
       unitIds: List<String>,
       requestId: String,
   ): FulfillUnitsResult {
       calls += "fulfillPreparationUnits ${unitIds.joinToString(",")} $requestId"
       return onFulfillPreparationUnits(unitIds, requestId)
   }
   ```

- [ ] **Step 4: Run tests to verify everything passes**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.PosApiClientTest" --tests "com.laffy.openpos.core.error.ErrorMessagesTest"`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/core/network/ apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt apps/android/app/src/main/res/values/strings.xml apps/android/app/src/test/java/com/laffy/openpos/
git commit -m "feat(android): add store features and direct fulfill API models, client, and error codes"
```

---

### Task 2: `StoreFeaturesStore`, `"features"` Realtime Topic & `SaleStore.markSessionClosed`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ChangeLoop.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt`

**Interfaces:**
- Consumes: `PosApi.features(): Map<String, Boolean>` (Task 1)
- Produces:
  - `FEATURE_KDS = "kds"`
  - `isKdsEnabled(features: Map<String, Boolean>?): Boolean`
  - `StoreFeaturesState(features: Map<String, Boolean>? = null, loaded: Boolean = false)`
  - `StoreFeaturesStore(api: () -> PosApi)` with `state: StateFlow<StoreFeaturesState>`, `suspend fun refresh()`, `fun reset()`
  - `ALL_TOPICS` in `ChangeLoop.kt` containing `"features"`
  - `SaleStore.TOPIC_FEATURES = "features"`
  - `SaleStore.markSessionClosed(sessionId: String)`

- [ ] **Step 1: Write failing tests for `StoreFeaturesStore` and `SaleStore.markSessionClosed`**

Create `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt`:

```kotlin
package com.laffy.openpos.core.features

import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.feature.sales.ALL_TOPICS
import com.laffy.openpos.feature.sales.SaleStore
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class StoreFeaturesStoreTest {
    @Test
    fun isKdsEnabledFailsClosedUntilExplicitFalse() {
        assertTrue(isKdsEnabled(null))
        assertTrue(isKdsEnabled(emptyMap()))
        assertTrue(isKdsEnabled(mapOf("blind_shift_count" to false)))
        assertTrue(isKdsEnabled(mapOf(FEATURE_KDS to true)))
        assertFalse(isKdsEnabled(mapOf(FEATURE_KDS to false)))
    }

    @Test
    fun allTopicsIncludesFeaturesTopic() {
        assertTrue(SaleStore.TOPIC_FEATURES in ALL_TOPICS)
    }

    @Test
    fun refreshLoadsFeaturesAndFailurePreservesPreviousState() = runTest {
        val api = FakePosApi()
        api.onFeatures = { mapOf(FEATURE_KDS to false) }
        val store = StoreFeaturesStore(api = { api })

        assertFalse(store.state.value.loaded)
        assertTrue(isKdsEnabled(store.state.value.features))

        store.refresh()

        assertTrue(store.state.value.loaded)
        assertFalse(isKdsEnabled(store.state.value.features))

        api.onFeatures = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh()

        assertTrue(store.state.value.loaded)
        assertEquals(mapOf(FEATURE_KDS to false), store.state.value.features)
    }

    @Test
    fun staleRefreshIsDiscardedWhenSupersededOrReset() = runTest {
        val firstGate = CompletableDeferred<Map<String, Boolean>>()
        val secondGate = CompletableDeferred<Map<String, Boolean>>()
        var call = 0
        val api = FakePosApi()
        api.onFeatures = {
            call += 1
            if (call == 1) firstGate.await() else secondGate.await()
        }
        val store = StoreFeaturesStore(api = { api })

        val first = async { store.refresh() }
        val second = async { store.refresh() }
        testScheduler.runCurrent()

        secondGate.complete(mapOf(FEATURE_KDS to false))
        second.await()
        assertFalse(isKdsEnabled(store.state.value.features))

        firstGate.complete(mapOf(FEATURE_KDS to true))
        first.await()
        assertFalse(isKdsEnabled(store.state.value.features))

        store.reset()
        assertFalse(store.state.value.loaded)
        assertNull(store.state.value.features)
    }
}
```

Also append a test to `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt` verifying `markSessionClosed(sessionId)` clears the active session pointer and suppresses any gone-session notice on subsequent `refresh`:

```kotlin
    @Test
    fun markSessionClosedClearsActiveSessionWithoutGoneNotice() = runTest {
        val api = FakePosApi()
        val prefs = FakeSalePrefs()
        val activeSession = ServiceSession(
            id = "sess-1",
            serviceNumber = "101",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
        )
        api.onSessions = { listOf(activeSession) }
        api.onSession = { activeSession }
        val store = SaleStore(
            api = { api },
            prefs = prefs,
            scope = backgroundScope,
            newId = { "req-1" },
        )

        store.open("sess-1")
        store.refresh()
        assertEquals("sess-1", store.state.value.session?.id)

        store.markSessionClosed("sess-1")
        assertNull(store.state.value.session)
        assertNull(prefs.activeSessionId)
        assertNull(store.state.value.notice)

        api.onSessions = { emptyList() }
        api.onSession = { throw PosApiException(404, "SERVICE_SESSION_NOT_FOUND", "gone") }
        store.refresh()
        assertNull(store.state.value.notice)
    }
```

- [ ] **Step 2: Run tests to verify failure**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.features.StoreFeaturesStoreTest" --tests "com.laffy.openpos.feature.sales.SaleStoreTest"`
Expected: FAIL (`StoreFeaturesStore`, `TOPIC_FEATURES`, `markSessionClosed` unresolved).

- [ ] **Step 3: Implement `StoreFeaturesStore.kt`, update `ChangeLoop.kt` and `SaleStore.kt`**

1. Create `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`:

```kotlin
package com.laffy.openpos.core.features

import com.laffy.openpos.core.network.PosApi
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.concurrent.atomic.AtomicLong

const val FEATURE_KDS = "kds"

/** Fail-closed: KDS is treated as enabled until the server explicitly returns `false`. */
fun isKdsEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_KDS) != false

data class StoreFeaturesState(
    val features: Map<String, Boolean>? = null,
    val loaded: Boolean = false,
) {
    val kdsEnabled: Boolean
        get() = isKdsEnabled(features)
}

/**
 * Single owner of store-wide feature switches fetched from `GET /api/v1/features`.
 * Guards against out-of-order refreshes and preserves the last known map on transient failures.
 */
class StoreFeaturesStore(
    private val api: () -> PosApi,
) {
    private val _state = MutableStateFlow(StoreFeaturesState())
    val state: StateFlow<StoreFeaturesState> = _state.asStateFlow()

    private val epoch = AtomicLong(0L)
    private val refreshGeneration = AtomicLong(0L)

    suspend fun refresh() {
        val epochAtStart = epoch.get()
        val generation = refreshGeneration.incrementAndGet()
        val result = try {
            Result.success(api().features())
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            Result.failure(e)
        }
        if (epoch.get() != epochAtStart) return
        if (refreshGeneration.get() != generation) return
        val fetched = result.getOrNull() ?: return
        _state.update {
            StoreFeaturesState(
                features = fetched.toMap(),
                loaded = true,
            )
        }
    }

    fun reset() {
        epoch.incrementAndGet()
        refreshGeneration.incrementAndGet()
        _state.value = StoreFeaturesState()
    }
}
```

2. In `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ChangeLoop.kt`:
   Add `"features"` to `ALL_TOPICS`:
   ```kotlin
   val ALL_TOPICS: Set<String> = setOf(
       "sales",
       "preparation",
       "guest_orders",
       "tables",
       "shift",
       "catalog",
       "features",
   )
   ```

3. In `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`:
   - Add `const val TOPIC_FEATURES = "features"` in `companion object` next to `TOPIC_SHIFT`.
   - Add method right next to `applyShift`:
     ```kotlin
     /** Clears the active session cleanly when closed from another workspace tab (e.g. Pending Orders). */
     fun markSessionClosed(sessionId: String) {
         selfClosedSessionId = sessionId
         if (currentActiveSessionId() == sessionId) {
             dropActivePointer(showGoneNotice = false, clearNotice = true)
         }
     }
     ```

- [ ] **Step 4: Run tests to verify pass**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.features.StoreFeaturesStoreTest" --tests "com.laffy.openpos.feature.sales.SaleStoreTest" --tests "com.laffy.openpos.feature.sales.ChangeLoopTest"`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/core/features/ apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ChangeLoop.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt apps/android/app/src/test/java/com/laffy/openpos/core/features/ apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt
git commit -m "feat(android): add StoreFeaturesStore, features realtime topic, and SaleStore self-close sync"
```

---

### Task 3: Pure Pending Order Line-Item Projection, Orthogonal Badges & Filters

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/rules/PendingOrderLines.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/pending/rules/PendingOrderLinesTest.kt`

**Interfaces:**
- Consumes: `ServiceSession`, `PreparationUnit`, `Allocation`, `DraftItem`, `UnitModifier` (Task 1), `toPendingOrders`, `listLiveChecks`, `selectOpenCheck`, `hasUnsubmittedWork`, `PosPhase`, `Progress` (`feature/sales/rules`)
- Produces:
  - `PendingOrderLineItemKind` (`SUBMITTED`, `UNSUBMITTED`, `DRAFT`)
  - `PendingOrderLineItem`
  - `PendingOrderStatusBadge` (`READY_TO_CLOSE`, `IN_PREPARATION`, `AWAITING_PAYMENT`, `AWAITING_SUBMIT`, `DRAFTING`)
  - `PendingOrderModeFilter` (`ALL`, `TAKEAWAY`, `DINE_IN`)
  - `PendingOrderStatusFilter` (`ALL`, `IN_PREPARATION`, `READY_TO_CLOSE`, `AWAITING_PAYMENT`, `OTHER`)
  - `PendingOrderCardModel`
  - `projectSessionLineItems(session: ServiceSession): List<PendingOrderLineItem>`
  - `buildPendingOrderCards(sessions: List<ServiceSession>): List<PendingOrderCardModel>`
  - `filterPendingOrderCards(cards: List<PendingOrderCardModel>, mode: PendingOrderModeFilter, status: PendingOrderStatusFilter, query: String): List<PendingOrderCardModel>`
  - `countByStatusFilter(cards: List<PendingOrderCardModel>): Map<PendingOrderStatusFilter, Int>`

- [ ] **Step 1: Write comprehensive failing unit tests in `PendingOrderLinesTest.kt`**

Create `apps/android/app/src/test/java/com/laffy/openpos/feature/pending/rules/PendingOrderLinesTest.kt`:

```kotlin
package com.laffy.openpos.feature.pending.rules

import com.laffy.openpos.core.network.Allocation
import com.laffy.openpos.core.network.Check
import com.laffy.openpos.core.network.Draft
import com.laffy.openpos.core.network.DraftItem
import com.laffy.openpos.core.network.Order
import com.laffy.openpos.core.network.OrderItem
import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.SelectedOption
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.core.network.SessionTable
import com.laffy.openpos.core.network.UnitModifier
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PendingOrderLinesTest {
    @Test
    fun groupsUnitsByOrderItemSeparatingRemakeAndAssigningRounds() {
        val session = ServiceSession(
            id = "s-1",
            serviceNumber = "105",
            serviceMode = "DINE_IN",
            state = "ACTIVE",
            createdAt = "2026-12-28T10:00:00Z",
            orders = listOf(
                Order(
                    id = "o-2",
                    submittedAt = "2026-12-28T10:10:00Z",
                    items = listOf(OrderItem(id = "oi-2")),
                ),
                Order(
                    id = "o-1",
                    submittedAt = "2026-12-28T10:01:00Z",
                    items = listOf(OrderItem(id = "oi-1")),
                ),
            ),
            preparationUnits = listOf(
                PreparationUnit(
                    id = "u-2",
                    orderItemId = "oi-2",
                    state = "QUEUED",
                    itemName = "Trà đào",
                    sizeName = "M",
                    modifiers = listOf(UnitModifier("Đá", "Ít đá")),
                    preparationNote = "Không ống hút",
                    stationName = "Quầy trà",
                    priority = "STANDARD",
                ),
                PreparationUnit(
                    id = "u-1a",
                    orderItemId = "oi-1",
                    state = "WASTED",
                    itemName = "Cà phê sữa",
                    priority = "STANDARD",
                ),
                PreparationUnit(
                    id = "u-1b",
                    orderItemId = "oi-1",
                    state = "FULFILLED",
                    itemName = "Cà phê sữa",
                    priority = "STANDARD",
                ),
                PreparationUnit(
                    id = "u-1r",
                    orderItemId = "oi-1",
                    state = "IN_PREPARATION",
                    itemName = "Cà phê sữa",
                    priority = "REMAKE",
                ),
            ),
        )

        val lines = projectSessionLineItems(session)

        assertEquals(3, lines.size)
        // Round 1 original comes before Round 1 remake, then Round 2
        val original = lines[0]
        assertEquals(1, original.roundNumber)
        assertFalse(original.isRemake)
        assertEquals(1, original.quantity) // 2 total - 1 wasted
        assertEquals(1, original.fulfilledCount)
        assertEquals(1, original.wastedCount)
        assertTrue(original.allFulfilled)
        assertTrue(original.hasPartialRemoval)
        assertTrue(original.activeUnitIds.isEmpty())

        val remake = lines[1]
        assertEquals(1, remake.roundNumber)
        assertTrue(remake.isRemake)
        assertEquals(listOf("u-1r"), remake.activeUnitIds)
        assertEquals(1, remake.inPrepCount)

        val round2 = lines[2]
        assertEquals(2, round2.roundNumber)
        assertEquals("Trà đào", round2.itemName)
        assertEquals(listOf("Ít đá"), round2.modifiers)
        assertEquals("Không ống hút", round2.preparationNote)
        assertEquals("Quầy trà", round2.stationName)
        assertEquals(listOf("u-2"), round2.activeUnitIds)
    }

    @Test
    fun includesUnsubmittedAllocationsAndEditableDraftItemsAfterSubmitted() {
        val session = ServiceSession(
            id = "s-2",
            serviceNumber = "106",
            serviceMode = "DINE_IN",
            state = "ACTIVE",
            checks = listOf(
                Check(
                    id = "c-1",
                    state = "OPEN",
                    allocations = listOf(
                        Allocation(
                            id = "a-1",
                            name = "Bánh mì",
                            committedQuantity = 2,
                            allocatedQuantity = null,
                            submitted = false,
                            withdrawn = false,
                            modifiers = listOf(UnitModifier("Sốt", "Thêm pate")),
                        ),
                        Allocation(
                            id = "a-withdrawn",
                            name = "Bỏ qua",
                            allocatedQuantity = 1,
                            submitted = false,
                            withdrawn = true,
                        ),
                    ),
                ),
            ),
            draft = Draft(
                state = "EDITABLE",
                items = listOf(
                    DraftItem(
                        id = "d-1",
                        menuItemId = "m-1",
                        name = "Matcha đá xay",
                        sizeName = "L",
                        quantity = 3,
                        preparationNote = "Ít đá",
                        selectedOptions = listOf(SelectedOption(id = "o-1", name = "Trân châu")),
                    ),
                ),
            ),
        )

        val lines = projectSessionLineItems(session)

        assertEquals(2, lines.size)
        assertEquals(PendingOrderLineItemKind.UNSUBMITTED, lines[0].kind)
        assertEquals(2, lines[0].quantity)
        assertEquals(listOf("Thêm pate"), lines[0].modifiers)
        assertEquals(PendingOrderLineItemKind.DRAFT, lines[1].kind)
        assertEquals(3, lines[1].quantity)
        assertEquals(listOf("Trân châu"), lines[1].modifiers)
        assertNull(lines[1].roundNumber)
    }

    @Test
    fun unpaidDineInWithActiveUnitsEmitsDualBadgesAndMatchesBothFilters() {
        val dineInBoth = ServiceSession(
            id = "s-dine",
            serviceNumber = "201",
            serviceMode = "DINE_IN",
            state = "ACTIVE",
            createdAt = "2026-12-28T10:00:00Z",
            orderNote = "  Bàn gần cửa sổ  ",
            tables = listOf(SessionTable("t-1", "Bàn 3")),
            orders = listOf(Order(id = "o-1", submittedAt = "2026-12-28T10:01:00Z", items = listOf(OrderItem("oi-1")))),
            checks = listOf(Check(id = "c-1", state = "OPEN", chargeVnd = 45_000L, balanceVnd = 45_000L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u-1", orderItemId = "oi-1", state = "QUEUED", itemName = "Bạc xỉu"),
            ),
        )
        val takeawayReady = ServiceSession(
            id = "s-ready",
            serviceNumber = "202",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            createdAt = "2026-12-28T10:05:00Z",
            orders = listOf(Order(id = "o-2", submittedAt = "2026-12-28T10:05:00Z", items = listOf(OrderItem("oi-2")))),
            checks = listOf(Check(id = "c-2", state = "SETTLED", chargeVnd = 35_000L, balanceVnd = 0L)),
            preparationUnits = listOf(
                PreparationUnit(id = "u-2", orderItemId = "oi-2", state = "FULFILLED", itemName = "Cà phê đen"),
            ),
        )

        val cards = buildPendingOrderCards(listOf(dineInBoth, takeawayReady))

        // READY_TO_CLOSE sorts first
        assertEquals(listOf("s-ready", "s-dine"), cards.map { it.sessionId })
        assertEquals(listOf(PendingOrderStatusBadge.READY_TO_CLOSE), cards[0].badges)
        assertEquals(PosPhase.READY_TO_CLOSE, cards[0].phase)

        val dineCard = cards[1]
        assertEquals(ServiceMode.DINE_IN, dineCard.serviceMode)
        assertEquals("Bàn gần cửa sổ", dineCard.orderNote)
        assertEquals(
            listOf(PendingOrderStatusBadge.IN_PREPARATION, PendingOrderStatusBadge.AWAITING_PAYMENT),
            dineCard.badges,
        )

        val counts = countByStatusFilter(cards)
        assertEquals(2, counts[PendingOrderStatusFilter.ALL])
        assertEquals(1, counts[PendingOrderStatusFilter.IN_PREPARATION])
        assertEquals(1, counts[PendingOrderStatusFilter.READY_TO_CLOSE])
        assertEquals(1, counts[PendingOrderStatusFilter.AWAITING_PAYMENT])
        assertEquals(0, counts[PendingOrderStatusFilter.OTHER])

        assertEquals(
            listOf("s-dine"),
            filterPendingOrderCards(cards, PendingOrderModeFilter.DINE_IN, PendingOrderStatusFilter.IN_PREPARATION, "bạc xỉu")
                .map { it.sessionId },
        )
        assertEquals(
            listOf("s-dine"),
            filterPendingOrderCards(cards, PendingOrderModeFilter.ALL, PendingOrderStatusFilter.AWAITING_PAYMENT, "bàn 3")
                .map { it.sessionId },
        )
    }

    @Test
    fun allCancelledLineKeepsTotalCountAndNoActiveUnits() {
        val session = ServiceSession(
            id = "s-cancel",
            serviceNumber = "203",
            serviceMode = "TAKEAWAY",
            state = "ACTIVE",
            preparationUnits = listOf(
                PreparationUnit(id = "u-1", orderItemId = "oi-1", state = "CANCELLED", itemName = "Trà sen"),
                PreparationUnit(id = "u-2", orderItemId = "oi-1", state = "CANCELLED", itemName = "Trà sen"),
            ),
        )

        val line = projectSessionLineItems(session).single()
        assertEquals(2, line.quantity)
        assertTrue(line.allCancelled)
        assertFalse(line.allFulfilled)
        assertFalse(line.hasPartialRemoval)
        assertTrue(line.activeUnitIds.isEmpty())
    }
}
```

- [ ] **Step 2: Run test to verify failure**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.pending.rules.PendingOrderLinesTest"`
Expected: FAIL (unresolved package/classes).

- [ ] **Step 3: Implement `PendingOrderLines.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/rules/PendingOrderLines.kt`:

```kotlin
package com.laffy.openpos.feature.pending.rules

import com.laffy.openpos.core.network.PreparationUnit
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.Progress
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.hasUnsubmittedWork
import com.laffy.openpos.feature.sales.rules.isDineIn
import com.laffy.openpos.feature.sales.rules.listLiveChecks
import com.laffy.openpos.feature.sales.rules.selectOpenCheck
import com.laffy.openpos.feature.sales.rules.toPendingOrders
import java.util.Locale

enum class PendingOrderLineItemKind {
    SUBMITTED,
    UNSUBMITTED,
    DRAFT,
}

data class PendingOrderLineItem(
    val id: String,
    val kind: PendingOrderLineItemKind,
    val orderItemId: String? = null,
    val roundNumber: Int? = null,
    val itemName: String,
    val quantity: Int,
    val totalUnitCount: Int = 0,
    val sizeName: String? = null,
    val modifiers: List<String> = emptyList(),
    val preparationNote: String? = null,
    val stationName: String? = null,
    val isRemake: Boolean = false,
    val activeUnitIds: List<String> = emptyList(),
    val queuedCount: Int = 0,
    val inPrepCount: Int = 0,
    val readyCount: Int = 0,
    val fulfilledCount: Int = 0,
    val cancelledCount: Int = 0,
    val wastedCount: Int = 0,
    val allFulfilled: Boolean = false,
    val allCancelled: Boolean = false,
    val allWasted: Boolean = false,
    val hasPartialRemoval: Boolean = false,
)

enum class PendingOrderStatusBadge {
    READY_TO_CLOSE,
    IN_PREPARATION,
    AWAITING_PAYMENT,
    AWAITING_SUBMIT,
    DRAFTING,
}

enum class PendingOrderModeFilter {
    ALL,
    TAKEAWAY,
    DINE_IN,
}

enum class PendingOrderStatusFilter {
    ALL,
    IN_PREPARATION,
    READY_TO_CLOSE,
    AWAITING_PAYMENT,
    OTHER,
}

data class PendingOrderCardModel(
    val sessionId: String,
    val serviceNumber: String,
    val serviceMode: ServiceMode,
    val createdAt: String,
    val phase: PosPhase,
    val progress: Progress,
    val totalVnd: Long,
    val isEstimate: Boolean,
    val tableLabel: String?,
    val roundCount: Int,
    val badges: List<PendingOrderStatusBadge>,
    val lineItems: List<PendingOrderLineItem>,
    val allActiveUnitIds: List<String>,
    val hasActiveUnits: Boolean,
    val hasOpenCheck: Boolean,
    val hasUnsubmittedWork: Boolean,
    val hasEditableDraft: Boolean,
    val draftItemCount: Int,
    val orderNote: String?,
)

private const val DRAFT_EDITABLE = "EDITABLE"
private const val PRIORITY_REMAKE = "REMAKE"
private val ACTIVE_UNIT_STATES = setOf("QUEUED", "IN_PREPARATION", "READY")
private val VI_LOCALE: Locale = Locale.forLanguageTag("vi")

private data class OrderItemPosition(
    val roundNumber: Int,
    val sequence: Int,
)

private data class UnitGroup(
    val key: String,
    val orderItemId: String?,
    val isRemake: Boolean,
    val firstSeenIndex: Int,
    val units: MutableList<PreparationUnit>,
)

private fun buildOrderItemPositions(
    session: ServiceSession,
): Pair<Map<String, OrderItemPosition>, Int> {
    val indexed = session.orders.mapIndexed { index, order -> index to order }
        .sortedWith { (aIndex, aOrder), (bIndex, bOrder) ->
            val aTime = aOrder.submittedAt.orEmpty()
            val bTime = bOrder.submittedAt.orEmpty()
            if (aTime != bTime) aTime.compareTo(bTime) else aIndex.compareTo(bIndex)
        }

    val positions = LinkedHashMap<String, OrderItemPosition>()
    var sequence = 0
    indexed.forEachIndexed { sortedIndex, (_, order) ->
        val roundNumber = sortedIndex + 1
        for (item in order.items) {
            if (item.id.isNotBlank() && item.id !in positions) {
                positions[item.id] = OrderItemPosition(roundNumber = roundNumber, sequence = sequence)
                sequence += 1
            }
        }
    }
    return positions to session.orders.size
}

private fun toSubmittedLineItem(
    group: UnitGroup,
    positions: Map<String, OrderItemPosition>,
    roundCount: Int,
): PendingOrderLineItem {
    val first = group.units.first()
    var queuedCount = 0
    var inPrepCount = 0
    var readyCount = 0
    var fulfilledCount = 0
    var cancelledCount = 0
    var wastedCount = 0
    val activeUnitIds = ArrayList<String>()

    for (unit in group.units) {
        when (unit.state) {
            "QUEUED" -> queuedCount += 1
            "IN_PREPARATION" -> inPrepCount += 1
            "READY" -> readyCount += 1
            "FULFILLED" -> fulfilledCount += 1
            "CANCELLED" -> cancelledCount += 1
            "WASTED" -> wastedCount += 1
        }
        if (unit.state in ACTIVE_UNIT_STATES && unit.id.isNotBlank()) {
            activeUnitIds += unit.id
        }
    }

    val totalUnitCount = group.units.size
    val nonRemovedCount = totalUnitCount - cancelledCount - wastedCount
    val pos = group.orderItemId?.let { positions[it] }

    return PendingOrderLineItem(
        id = group.key,
        kind = PendingOrderLineItemKind.SUBMITTED,
        orderItemId = group.orderItemId,
        roundNumber = if (roundCount > 1) pos?.roundNumber else null,
        itemName = first.itemName.orEmpty(),
        quantity = if (nonRemovedCount > 0) nonRemovedCount else totalUnitCount,
        totalUnitCount = totalUnitCount,
        sizeName = first.sizeName?.takeIf { it.isNotBlank() },
        modifiers = first.modifiers.map { it.optionName }.filter { it.isNotBlank() },
        preparationNote = first.preparationNote?.trim()?.takeIf { it.isNotEmpty() },
        stationName = first.stationName?.trim()?.takeIf { it.isNotEmpty() },
        isRemake = group.isRemake,
        activeUnitIds = activeUnitIds,
        queuedCount = queuedCount,
        inPrepCount = inPrepCount,
        readyCount = readyCount,
        fulfilledCount = fulfilledCount,
        cancelledCount = cancelledCount,
        wastedCount = wastedCount,
        allFulfilled = nonRemovedCount > 0 && fulfilledCount == nonRemovedCount,
        allCancelled = totalUnitCount > 0 && cancelledCount == totalUnitCount,
        allWasted = totalUnitCount > 0 && wastedCount == totalUnitCount,
        hasPartialRemoval = nonRemovedCount > 0 && (cancelledCount > 0 || wastedCount > 0),
    )
}

/**
 * Projects an active Service Session into full display line items:
 * 1. Submitted preparation units grouped by `(order_item_id, REMAKE vs NORMAL)`.
 * 2. Unsubmitted committed allocations (`!submitted && !withdrawn`).
 * 3. Editable draft items (`draft.state == "EDITABLE"`).
 */
fun projectSessionLineItems(session: ServiceSession): List<PendingOrderLineItem> {
    val (positions, roundCount) = buildOrderItemPositions(session)
    val groups = LinkedHashMap<String, UnitGroup>()

    session.preparationUnits.forEachIndexed { index, unit ->
        val isRemake = unit.priority == PRIORITY_REMAKE
        val orderItemId = unit.orderItemId?.takeIf { it.isNotBlank() }
        val baseId = orderItemId ?: unit.id.ifBlank { "unit-$index" }
        val key = "$baseId::${if (isRemake) "REMAKE" else "NORMAL"}"
        val existing = groups[key]
        if (existing != null) {
            existing.units += unit
        } else {
            groups[key] = UnitGroup(
                key = key,
                orderItemId = orderItemId,
                isRemake = isRemake,
                firstSeenIndex = index,
                units = mutableListOf(unit),
            )
        }
    }

    val submitted = groups.values
        .sortedWith { a, b ->
            val aSeq = a.orderItemId?.let { positions[it]?.sequence }
            val bSeq = b.orderItemId?.let { positions[it]?.sequence }
            when {
                aSeq != null && bSeq != null && aSeq != bSeq -> aSeq.compareTo(bSeq)
                aSeq != null && bSeq == null -> -1
                aSeq == null && bSeq != null -> 1
                a.isRemake != b.isRemake -> if (a.isRemake) 1 else -1
                else -> a.firstSeenIndex.compareTo(b.firstSeenIndex)
            }
        }
        .map { toSubmittedLineItem(it, positions, roundCount) }

    val unsubmitted = ArrayList<PendingOrderLineItem>()
    for (check in listLiveChecks(session)) {
        check.allocations.forEachIndexed { idx, allocation ->
            if (allocation.submitted || allocation.withdrawn) return@forEachIndexed
            val quantity = maxOf(1, allocation.allocatedQuantity ?: allocation.committedQuantity ?: 1)
            unsubmitted += PendingOrderLineItem(
                id = "unsubmitted-${allocation.id ?: "${check.id}-$idx"}",
                kind = PendingOrderLineItemKind.UNSUBMITTED,
                itemName = allocation.name,
                quantity = quantity,
                sizeName = allocation.sizeName?.takeIf { it.isNotBlank() },
                modifiers = allocation.modifiers.map { it.optionName }.filter { it.isNotBlank() },
                preparationNote = allocation.preparationNote?.trim()?.takeIf { it.isNotEmpty() },
            )
        }
    }

    val draft = ArrayList<PendingOrderLineItem>()
    if (session.draft?.state == DRAFT_EDITABLE) {
        session.draft.items.forEachIndexed { idx, item ->
            draft += PendingOrderLineItem(
                id = "draft-${item.id.ifBlank { idx.toString() }}",
                kind = PendingOrderLineItemKind.DRAFT,
                itemName = item.name,
                quantity = maxOf(1, item.quantity),
                sizeName = item.sizeName?.takeIf { it.isNotBlank() },
                modifiers = item.selectedOptions.map { it.name }.filter { it.isNotBlank() },
                preparationNote = item.preparationNote?.trim()?.takeIf { it.isNotEmpty() },
            )
        }
    }

    return submitted + unsubmitted + draft
}

private fun deriveBadges(
    phase: PosPhase,
    hasActiveUnits: Boolean,
    hasOpenCheck: Boolean,
    hasUnsubmittedWork: Boolean,
    hasEditableDraft: Boolean,
    draftItemCount: Int,
    hasNoOrdersOrChecks: Boolean,
): List<PendingOrderStatusBadge> {
    if (phase == PosPhase.READY_TO_CLOSE) {
        return listOf(PendingOrderStatusBadge.READY_TO_CLOSE)
    }
    val badges = ArrayList<PendingOrderStatusBadge>(4)
    if (hasActiveUnits) badges += PendingOrderStatusBadge.IN_PREPARATION
    if (hasOpenCheck) badges += PendingOrderStatusBadge.AWAITING_PAYMENT
    if (hasUnsubmittedWork) badges += PendingOrderStatusBadge.AWAITING_SUBMIT
    if (hasEditableDraft && (draftItemCount > 0 || hasNoOrdersOrChecks)) {
        badges += PendingOrderStatusBadge.DRAFTING
    }
    return badges
}

/**
 * Builds sorted card models for the dedicated Pending Orders screen, preserving
 * `toPendingOrders` priority while exposing orthogonal badges for dine-in sessions.
 */
fun buildPendingOrderCards(sessions: List<ServiceSession>): List<PendingOrderCardModel> {
    val sessionsById = sessions.associateBy { it.id }
    return toPendingOrders(sessions).mapNotNull { order ->
        val session = sessionsById[order.sessionId] ?: return@mapNotNull null
        val lineItems = projectSessionLineItems(session)
        val allActiveUnitIds = lineItems.flatMap { it.activeUnitIds }
        val hasActiveUnits = allActiveUnitIds.isNotEmpty()
        val hasOpenCheck = selectOpenCheck(session) != null
        val unsubmittedWork = hasUnsubmittedWork(session)
        val hasEditableDraft = session.draft?.state == DRAFT_EDITABLE
        val draftItemCount = if (hasEditableDraft) session.draft?.items?.size ?: 0 else 0
        val hasNoOrdersOrChecks = session.orders.isEmpty() && session.checks.isEmpty()

        PendingOrderCardModel(
            sessionId = order.sessionId,
            serviceNumber = order.serviceNumber,
            serviceMode = if (isDineIn(session)) ServiceMode.DINE_IN else ServiceMode.TAKEAWAY,
            createdAt = order.createdAt,
            phase = order.phase,
            progress = order.progress,
            totalVnd = order.totalVnd,
            isEstimate = order.isEstimate,
            tableLabel = order.tableLabel,
            roundCount = session.orders.size,
            badges = deriveBadges(
                phase = order.phase,
                hasActiveUnits = hasActiveUnits,
                hasOpenCheck = hasOpenCheck,
                hasUnsubmittedWork = unsubmittedWork,
                hasEditableDraft = hasEditableDraft,
                draftItemCount = draftItemCount,
                hasNoOrdersOrChecks = hasNoOrdersOrChecks,
            ),
            lineItems = lineItems,
            allActiveUnitIds = allActiveUnitIds,
            hasActiveUnits = hasActiveUnits,
            hasOpenCheck = hasOpenCheck,
            hasUnsubmittedWork = unsubmittedWork,
            hasEditableDraft = hasEditableDraft,
            draftItemCount = draftItemCount,
            orderNote = session.orderNote?.trim()?.takeIf { it.isNotEmpty() },
        )
    }
}

private fun matchesStatusFilter(
    card: PendingOrderCardModel,
    status: PendingOrderStatusFilter,
): Boolean = when (status) {
    PendingOrderStatusFilter.ALL -> true
    PendingOrderStatusFilter.IN_PREPARATION -> card.hasActiveUnits
    PendingOrderStatusFilter.READY_TO_CLOSE -> card.phase == PosPhase.READY_TO_CLOSE
    PendingOrderStatusFilter.AWAITING_PAYMENT -> card.hasOpenCheck
    PendingOrderStatusFilter.OTHER ->
        PendingOrderStatusBadge.AWAITING_SUBMIT in card.badges ||
            PendingOrderStatusBadge.DRAFTING in card.badges
}

fun filterPendingOrderCards(
    cards: List<PendingOrderCardModel>,
    mode: PendingOrderModeFilter,
    status: PendingOrderStatusFilter,
    query: String,
): List<PendingOrderCardModel> {
    val normalizedQuery = query.trim().lowercase(VI_LOCALE)
    return cards.filter { card ->
        val modeMatches = when (mode) {
            PendingOrderModeFilter.ALL -> true
            PendingOrderModeFilter.TAKEAWAY -> card.serviceMode == ServiceMode.TAKEAWAY
            PendingOrderModeFilter.DINE_IN -> card.serviceMode == ServiceMode.DINE_IN
        }
        if (!modeMatches) return@filter false
        if (!matchesStatusFilter(card, status)) return@filter false
        if (normalizedQuery.isEmpty()) return@filter true

        card.serviceNumber.lowercase(VI_LOCALE).contains(normalizedQuery) ||
            card.tableLabel.orEmpty().lowercase(VI_LOCALE).contains(normalizedQuery) ||
            card.lineItems.any { it.itemName.lowercase(VI_LOCALE).contains(normalizedQuery) }
    }
}

fun countByStatusFilter(
    cards: List<PendingOrderCardModel>,
): Map<PendingOrderStatusFilter, Int> = mapOf(
    PendingOrderStatusFilter.ALL to cards.size,
    PendingOrderStatusFilter.IN_PREPARATION to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.IN_PREPARATION) },
    PendingOrderStatusFilter.READY_TO_CLOSE to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.READY_TO_CLOSE) },
    PendingOrderStatusFilter.AWAITING_PAYMENT to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.AWAITING_PAYMENT) },
    PendingOrderStatusFilter.OTHER to cards.count { matchesStatusFilter(it, PendingOrderStatusFilter.OTHER) },
)
```

- [ ] **Step 4: Run tests to verify pass**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.pending.rules.PendingOrderLinesTest"`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/pending/rules/ apps/android/app/src/test/java/com/laffy/openpos/feature/pending/rules/
git commit -m "feat(android): add pure pending orders line-item projection, orthogonal badges, and filters"
```

---

### Task 4: `PendingOrdersController`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersController.kt`
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/pending/PendingOrdersControllerTest.kt`

**Interfaces:**
- Consumes: `PosApi.fulfillPreparationUnits`, `PosApi.close` (Task 1), `StoreFeaturesStore.refresh()`, `SaleStore.markSessionClosed`, `SaleStore.refreshTablesAndSessions` (Task 2)
- Produces:
  - `PendingOrdersNotice` (`tone: PosNoticeTone`, `@StringRes messageRes: Int`, `args: List<Any>`)
  - `PendingOrdersUiState(pendingUnitIds: Set<String>, closingSessionId: String?, notice: PendingOrdersNotice?)`
  - `PendingOrdersController(api, onRefreshFeatures, onRefreshSessions, onSessionClosed, newId, scope)` with `state: StateFlow<PendingOrdersUiState>`, `suspend fun fulfillUnits(unitIds: List<String>, sessionId: String)`, `suspend fun closeSession(sessionId: String, serviceNumber: String)`, `fun dismissNotice()`, `fun reset()`

- [ ] **Step 1: Add notice strings to `strings.xml` and write failing unit tests**

In `apps/android/app/src/main/res/values/strings.xml` (inside the pending orders section):

```xml
    <string name="pending_fulfill_failed">Không thể cập nhật trạng thái món. Vui lòng thử lại.</string>
    <string name="pending_fulfill_partial">Đã giao %1$d món. %2$d món đã đổi trạng thái trước đó.</string>
    <string name="pending_close_success">Đã hoàn thành đơn #%1$s.</string>
    <string name="pending_close_success_plain">Đã hoàn thành đơn.</string>
```

Create `apps/android/app/src/test/java/com/laffy/openpos/feature/pending/PendingOrdersControllerTest.kt`:

```kotlin
package com.laffy.openpos.feature.pending

import com.laffy.openpos.R
import com.laffy.openpos.core.network.CompletedSale
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.FulfillUnitsResult
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.testing.FakePosApi
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PendingOrdersControllerTest {
    @Test
    fun fulfillUnitsChunksOverFiftyAndRefreshesSessions() = runTest {
        val api = FakePosApi()
        val batches = mutableListOf<Pair<List<String>, String>>()
        api.onFulfillPreparationUnits = { ids, reqId ->
            batches += ids to reqId
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FULFILLED") })
        }
        var sessionRefreshes = 0
        var idCounter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-${++idCounter}" },
            scope = backgroundScope,
        )

        val unitIds = (1..55).map { "u-$it" } + listOf("u-1", "")
        controller.fulfillUnits(unitIds, sessionId = "s-1")

        assertEquals(2, batches.size)
        assertEquals(50, batches[0].first.size)
        assertEquals(5, batches[1].first.size)
        assertEquals("req-1", batches[0].second)
        assertEquals("req-2", batches[1].second)
        assertTrue(controller.state.value.pendingUnitIds.isEmpty())
        assertNull(controller.state.value.notice)
        assertEquals(1, sessionRefreshes)
    }

    @Test
    fun fulfillUnitsOn409KdsModeActiveRefreshesFeaturesAndShowsInfoNotice() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { _, _ ->
            throw PosApiException(409, "KDS_MODE_ACTIVE", "kds on")
        }
        var featureRefreshes = 0
        var sessionRefreshes = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = { featureRefreshes += 1 },
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1"), sessionId = "s-1")

        assertEquals(1, featureRefreshes)
        assertEquals(1, sessionRefreshes)
        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Info, notice.tone)
        assertEquals(R.string.error_kds_mode_active, notice.messageRes)
    }

    @Test
    fun fulfillUnitsAllInvalidTransitionRefreshesSilentlyWithoutNotice() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { ids, _ ->
            FulfillUnitsResult(ids.map { FulfillUnitOutcome(it, "FAILED", "INVALID_TRANSITION") })
        }
        var sessionRefreshes = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1", "u-2"), sessionId = "s-1")

        assertNull(controller.state.value.notice)
        assertEquals(1, sessionRefreshes)
    }

    @Test
    fun fulfillUnitsPartialFailureShowsInfoNoticeWithCounts() = runTest {
        val api = FakePosApi()
        api.onFulfillPreparationUnits = { _, _ ->
            FulfillUnitsResult(
                listOf(
                    FulfillUnitOutcome("u-1", "FULFILLED"),
                    FulfillUnitOutcome("u-2", "FAILED", "INVALID_TRANSITION"),
                ),
            )
        }
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = {},
            onSessionClosed = {},
            newId = { "req-1" },
            scope = backgroundScope,
        )

        controller.fulfillUnits(listOf("u-1", "u-2"), sessionId = "s-1")

        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Info, notice.tone)
        assertEquals(R.string.pending_fulfill_partial, notice.messageRes)
        assertEquals(listOf(1, 1), notice.args)
    }

    @Test
    fun closeSessionPreservesRequestIdOnNetworkRetryAndMarksClosedOnSuccess() = runTest {
        val api = FakePosApi()
        val seenIds = mutableListOf<String>()
        var attempts = 0
        api.onClose = { sessionId, reqId ->
            attempts += 1
            seenIds += reqId
            if (attempts == 1) {
                throw PosApiException(null, "NETWORK_ERROR", "timeout")
            }
            CompletedSale(id = "sale-1", serviceSessionId = sessionId, serviceNumber = "105")
        }
        val closedSessions = mutableListOf<String>()
        var sessionRefreshes = 0
        var counter = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = { closedSessions += it },
            newId = { "close-${++counter}" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)
        assertEquals(R.string.error_network, controller.state.value.notice?.messageRes)
        assertTrue(closedSessions.isEmpty())

        controller.closeSession("s-1", "105")
        assertEquals(listOf("close-1", "close-1"), seenIds)
        assertEquals(listOf("s-1"), closedSessions)
        assertEquals(1, sessionRefreshes)
        val notice = controller.state.value.notice!!
        assertEquals(PosNoticeTone.Success, notice.tone)
        assertEquals(R.string.pending_close_success, notice.messageRes)
        assertEquals(listOf("105"), notice.args)
    }

    @Test
    fun closeSessionOnConflictRefreshesSessionsAndShowsErrorNotice() = runTest {
        val api = FakePosApi()
        api.onClose = { _, _ ->
            throw PosApiException(409, "UNFULFILLED_PREPARATION_FOR_CLOSURE", "not ready")
        }
        var sessionRefreshes = 0
        val controller = PendingOrdersController(
            api = { api },
            onRefreshFeatures = {},
            onRefreshSessions = { sessionRefreshes += 1 },
            onSessionClosed = {},
            newId = { "close-1" },
            scope = backgroundScope,
        )

        controller.closeSession("s-1", "105")

        assertEquals(1, sessionRefreshes)
        assertEquals(PosNoticeTone.Error, controller.state.value.notice?.tone)
        assertEquals(R.string.error_unfulfilled_preparation_for_closure, controller.state.value.notice?.messageRes)
    }
}
```

- [ ] **Step 2: Run test to verify failure**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.pending.PendingOrdersControllerTest"`
Expected: FAIL (`PendingOrdersController` unresolved).

- [ ] **Step 3: Implement `PendingOrdersController.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersController.kt`:

```kotlin
package com.laffy.openpos.feature.pending

import androidx.annotation.StringRes
import com.laffy.openpos.R
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.FulfillUnitOutcome
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.ui.components.PosNoticeTone
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicLong

data class PendingOrdersNotice(
    val tone: PosNoticeTone,
    @StringRes val messageRes: Int,
    val args: List<Any> = emptyList(),
)

data class PendingOrdersUiState(
    val pendingUnitIds: Set<String> = emptySet(),
    val closingSessionId: String? = null,
    val notice: PendingOrdersNotice? = null,
)

/**
 * Coordinates direct counter fulfillment (`POST /preparation/units/fulfill`) and
 * direct session closure (`POST /sales/service-sessions/{id}/close`) on the
 * app-level [scope] so tab switches or configuration changes cannot cancel an
 * in-flight command.
 */
class PendingOrdersController(
    private val api: () -> PosApi,
    private val onRefreshFeatures: suspend () -> Unit,
    private val onRefreshSessions: suspend () -> Unit,
    private val onSessionClosed: (String) -> Unit,
    private val newId: () -> String,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow(PendingOrdersUiState())
    val state: StateFlow<PendingOrdersUiState> = _state.asStateFlow()

    private val lock = Any()
    private val epoch = AtomicLong(0L)
    private val inFlightCounts = LinkedHashMap<String, Int>()
    private val closeRequestIds = LinkedHashMap<String, String>()
    private var activeCloseSessionId: String? = null

    suspend fun fulfillUnits(unitIds: List<String>, sessionId: String) {
        val uniqueIds = unitIds.asSequence().filter { it.isNotBlank() }.distinct().toList()
        if (uniqueIds.isEmpty()) return

        val epochAtStart = epoch.get()
        val job = scope.launch {
            addInFlightUnits(uniqueIds, epochAtStart)
            try {
                val outcomes = ArrayList<FulfillUnitOutcome>(uniqueIds.size)
                for (batch in uniqueIds.chunked(FULFILL_BATCH_SIZE)) {
                    val result = api().fulfillPreparationUnits(
                        unitIds = batch,
                        requestId = newId(),
                    )
                    outcomes += result.outcomes
                }

                if (epoch.get() != epochAtStart) return@launch
                val fulfilledCount = outcomes.count { it.status == STATUS_FULFILLED }
                val failedCount = outcomes.count { it.status == STATUS_FAILED }
                val invalidTransitionCount = outcomes.count {
                    it.status == STATUS_FAILED && it.code == CODE_INVALID_TRANSITION
                }
                val alreadyHandled = fulfilledCount == 0 &&
                    outcomes.isNotEmpty() &&
                    invalidTransitionCount == outcomes.size

                when {
                    alreadyHandled -> Unit
                    failedCount > 0 && fulfilledCount == 0 -> setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Error,
                            messageRes = R.string.pending_fulfill_failed,
                        ),
                    )
                    failedCount > 0 -> setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Info,
                            messageRes = R.string.pending_fulfill_partial,
                            args = listOf(fulfilledCount, failedCount),
                        ),
                    )
                    else -> clearErrorNotice(epochAtStart)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                if (epoch.get() == epochAtStart) {
                    val kdsActive = e is PosApiException &&
                        e.statusCode == HTTP_CONFLICT &&
                        e.code == CODE_KDS_MODE_ACTIVE
                    if (kdsActive) {
                        scope.launch { onRefreshFeatures() }
                    }
                    setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = if (kdsActive) PosNoticeTone.Info else PosNoticeTone.Error,
                            messageRes = messageRes(e),
                        ),
                    )
                }
            } finally {
                removeInFlightUnits(uniqueIds, epochAtStart)
                if (epoch.get() == epochAtStart) {
                    onRefreshSessions()
                }
            }
        }
        job.join()
    }

    suspend fun closeSession(sessionId: String, serviceNumber: String) {
        if (sessionId.isBlank()) return
        val epochAtStart = epoch.get()
        val requestId = synchronized(lock) {
            if (activeCloseSessionId != null) return
            activeCloseSessionId = sessionId
            closeRequestIds.getOrPut(sessionId) { newId() }
        }
        _state.update { it.copy(closingSessionId = sessionId) }

        val job = scope.launch {
            try {
                api().close(sessionId, requestId)
                if (epoch.get() != epochAtStart) return@launch
                synchronized(lock) { closeRequestIds.remove(sessionId) }
                onSessionClosed(sessionId)
                onRefreshSessions()
                val trimmedNumber = serviceNumber.trim()
                val notice = if (trimmedNumber.isNotEmpty()) {
                    PendingOrdersNotice(
                        tone = PosNoticeTone.Success,
                        messageRes = R.string.pending_close_success,
                        args = listOf(trimmedNumber),
                    )
                } else {
                    PendingOrdersNotice(
                        tone = PosNoticeTone.Success,
                        messageRes = R.string.pending_close_success_plain,
                    )
                }
                setNotice(epochAtStart, notice)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Throwable) {
                if (epoch.get() == epochAtStart) {
                    if (e is PosApiException && e.statusCode == HTTP_CONFLICT) {
                        if (e.code == CODE_SESSION_ALREADY_CLOSED) {
                            synchronized(lock) { closeRequestIds.remove(sessionId) }
                            onSessionClosed(sessionId)
                        }
                        onRefreshSessions()
                    }
                    setNotice(
                        epochAtStart,
                        PendingOrdersNotice(
                            tone = PosNoticeTone.Error,
                            messageRes = messageRes(e),
                        ),
                    )
                }
            } finally {
                synchronized(lock) {
                    if (activeCloseSessionId == sessionId) {
                        activeCloseSessionId = null
                    }
                }
                if (epoch.get() == epochAtStart) {
                    _state.update { current ->
                        if (current.closingSessionId == sessionId) {
                            current.copy(closingSessionId = null)
                        } else {
                            current
                        }
                    }
                }
            }
        }
        job.join()
    }

    fun dismissNotice() {
        _state.update { it.copy(notice = null) }
    }

    fun reset() {
        epoch.incrementAndGet()
        synchronized(lock) {
            inFlightCounts.clear()
            closeRequestIds.clear()
            activeCloseSessionId = null
        }
        _state.value = PendingOrdersUiState()
    }

    private fun addInFlightUnits(unitIds: List<String>, epochAtStart: Long) {
        val snapshot = synchronized(lock) {
            if (epoch.get() != epochAtStart) return
            for (id in unitIds) {
                inFlightCounts[id] = (inFlightCounts[id] ?: 0) + 1
            }
            inFlightCounts.keys.toSet()
        }
        _state.update { it.copy(pendingUnitIds = snapshot) }
    }

    private fun removeInFlightUnits(unitIds: List<String>, epochAtStart: Long) {
        val snapshot = synchronized(lock) {
            if (epoch.get() != epochAtStart) return
            for (id in unitIds) {
                val next = (inFlightCounts[id] ?: 0) - 1
                if (next <= 0) {
                    inFlightCounts.remove(id)
                } else {
                    inFlightCounts[id] = next
                }
            }
            inFlightCounts.keys.toSet()
        }
        _state.update { it.copy(pendingUnitIds = snapshot) }
    }

    private fun setNotice(epochAtStart: Long, notice: PendingOrdersNotice) {
        if (epoch.get() != epochAtStart) return
        _state.update { it.copy(notice = notice) }
    }

    private fun clearErrorNotice(epochAtStart: Long) {
        if (epoch.get() != epochAtStart) return
        _state.update { current ->
            if (current.notice?.tone == PosNoticeTone.Error) current.copy(notice = null) else current
        }
    }

    companion object {
        const val FULFILL_BATCH_SIZE = 50
        private const val STATUS_FULFILLED = "FULFILLED"
        private const val STATUS_FAILED = "FAILED"
        private const val CODE_INVALID_TRANSITION = "INVALID_TRANSITION"
        private const val CODE_KDS_MODE_ACTIVE = "KDS_MODE_ACTIVE"
        private const val CODE_SESSION_ALREADY_CLOSED = "SERVICE_SESSION_ALREADY_CLOSED"
        private const val HTTP_CONFLICT = 409
    }
}
```

- [ ] **Step 4: Run tests to verify pass**

Run from `apps/android`:
`.\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.pending.PendingOrdersControllerTest"`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersController.kt apps/android/app/src/main/res/values/strings.xml apps/android/app/src/test/java/com/laffy/openpos/feature/pending/PendingOrdersControllerTest.kt
git commit -m "feat(android): add PendingOrdersController for direct fulfillment and quick close"
```

---

### Task 5: `PendingOrdersScreen` & `PendingOrderCard` UI

**Files:**
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrderCard.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrdersScreen.kt`

**Interfaces:**
- Consumes: `PendingOrderCardModel`, `PendingOrderLineItem`, `PendingOrderLineItemKind`, `PendingOrderStatusBadge`, `PendingOrderModeFilter`, `PendingOrderStatusFilter`, `buildPendingOrderCards`, `filterPendingOrderCards`, `countByStatusFilter` (Task 3); `PendingOrdersUiState` (Task 4); `PosSearchField`, `PosNoticeBanner`, `PosPrimaryButton`, `PosChoiceTile`, `PosTheme`, `PosSpacing`, `mono*`
- Produces:
  - `PendingOrdersScreen(sessions, activeSessionId, kdsEnabled, connected, uiState, onFulfillUnits, onCloseSession, onOpenOnPos, onDismissNotice, modifier, nowMs)`

- [ ] **Step 1: Add Vietnamese strings for Pending Orders UI to `strings.xml`**

Add to `apps/android/app/src/main/res/values/strings.xml`:

```xml
    <string name="sales_tab_orders">Đơn chờ</string>
    <string name="sales_tab_orders_count">Đơn chờ (%1$d)</string>
    <string name="pending_direct_mode_chip">Chế độ giao món trực tiếp</string>
    <string name="pending_search_placeholder">Tìm mã đơn, bàn, tên món…</string>
    <string name="pending_search_clear">Xóa tìm kiếm</string>
    <string name="pending_filter_all">Tất cả</string>
    <string name="pending_filter_takeaway">Mang về</string>
    <string name="pending_filter_dine_in">Tại chỗ</string>
    <string name="pending_filter_status_all">Tất cả (%1$d)</string>
    <string name="pending_filter_status_in_prep">Đang pha chế (%1$d)</string>
    <string name="pending_filter_status_ready">Sẵn sàng hoàn tất (%1$d)</string>
    <string name="pending_filter_status_unpaid">Chờ thu tiền (%1$d)</string>
    <string name="pending_filter_status_other">Khác (%1$d)</string>
    <string name="pending_empty_filtered">Không có đơn nào phù hợp bộ lọc.</string>
    <string name="pending_clear_filters">Xóa bộ lọc</string>
    <string name="pending_order_note_label">Ghi chú đơn: %1$s</string>
    <string name="pending_line_qty_name">%1$d × %2$s</string>
    <string name="pending_line_round">Lượt %1$d</string>
    <string name="pending_line_remake">Làm lại</string>
    <string name="pending_line_partial_delivered">%1$d/%2$d đã giao</string>
    <string name="pending_line_partial_cancelled">Đã hủy %1$d</string>
    <string name="pending_line_partial_wasted">Hỏng %1$d</string>
    <string name="pending_action_deliver_line">Đã giao khách</string>
    <string name="pending_action_deliver_all">Giao hết món</string>
    <string name="pending_action_complete">Hoàn thành</string>
    <string name="pending_action_collect">Thu tiền</string>
    <string name="pending_action_open_pos">Mở POS</string>
    <string name="pending_unit_queued">Chờ pha</string>
    <string name="pending_unit_in_prep">Đang pha</string>
    <string name="pending_unit_ready">Đã xong</string>
    <string name="pending_unit_fulfilled">✓ Đã giao</string>
    <string name="pending_unit_cancelled">Đã hủy</string>
    <string name="pending_unit_wasted">Hỏng</string>
    <string name="pending_unit_count_label">%1$d %2$s</string>
```

- [ ] **Step 2: Create `PendingOrderCard.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrderCard.kt`:

```kotlin
package com.laffy.openpos.feature.pending.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.format.formatVnd
import com.laffy.openpos.feature.pending.rules.PendingOrderCardModel
import com.laffy.openpos.feature.pending.rules.PendingOrderLineItem
import com.laffy.openpos.feature.pending.rules.PendingOrderLineItemKind
import com.laffy.openpos.feature.pending.rules.PendingOrderStatusBadge
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.feature.sales.rules.minutesSince
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import com.laffy.openpos.ui.theme.monoTitleMedium
import com.laffy.openpos.ui.theme.monoTitleSmall

private enum class CardPrimaryAction {
    COMPLETE,
    DELIVER_ALL,
    COLLECT,
    OPEN_POS,
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PendingOrderCard(
    card: PendingOrderCardModel,
    isActiveOnPos: Boolean,
    kdsEnabled: Boolean,
    connected: Boolean,
    pendingUnitIds: Set<String>,
    closingSessionId: String?,
    nowMs: Long,
    onFulfillUnits: (List<String>) -> Unit,
    onCloseSession: () -> Unit,
    onOpenOnPos: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val numberText = if (card.serviceNumber.isNotBlank()) {
        stringResource(R.string.pending_order_number, card.serviceNumber)
    } else {
        stringResource(R.string.pending_order_number_blank)
    }
    val minutes = remember(card.createdAt, nowMs) { minutesSince(card.createdAt, nowMs) }
    val ageText = if (minutes < 1L) {
        stringResource(R.string.pending_age_just_now)
    } else {
        stringResource(R.string.pending_age_minutes, minutes)
    }
    val totalText = if (card.isEstimate) {
        stringResource(R.string.pending_estimate_total, formatVnd(card.totalVnd))
    } else {
        formatVnd(card.totalVnd)
    }
    val cardClosing = closingSessionId == card.sessionId
    val anyClosing = closingSessionId != null
    val cardFulfilling = card.allActiveUnitIds.any { it in pendingUnitIds }

    val primaryAction = when {
        card.phase == PosPhase.READY_TO_CLOSE -> CardPrimaryAction.COMPLETE
        !kdsEnabled && card.allActiveUnitIds.isNotEmpty() -> CardPrimaryAction.DELIVER_ALL
        card.phase == PosPhase.AWAITING_PAYMENT -> CardPrimaryAction.COLLECT
        else -> CardPrimaryAction.OPEN_POS
    }

    val borderColor = when {
        card.phase == PosPhase.READY_TO_CLOSE -> PosTheme.status.onSuccessContainer
        isActiveOnPos -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.outlineVariant
    }

    Surface(
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        border = BorderStroke(
            width = if (card.phase == PosPhase.READY_TO_CLOSE || isActiveOnPos) 1.5.dp else 1.dp,
            color = borderColor,
        ),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // Header
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = numberText,
                        style = MaterialTheme.typography.monoTitleMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                    )
                    val isDineIn = card.serviceMode == ServiceMode.DINE_IN
                    StatusChip(
                        text = card.tableLabel ?: stringResource(R.string.pending_mode_takeaway),
                        containerColor = if (isDineIn) {
                            MaterialTheme.colorScheme.secondaryContainer
                        } else {
                            MaterialTheme.colorScheme.surfaceContainerHighest
                        },
                        contentColor = if (isDineIn) {
                            MaterialTheme.colorScheme.onSecondaryContainer
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant
                        },
                    )
                    if (isActiveOnPos) {
                        Text(
                            text = stringResource(R.string.pending_current_order),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.primary,
                            maxLines = 1,
                        )
                    }
                    Spacer(modifier = Modifier.weight(1f))
                    Text(
                        text = ageText,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                    )
                }

                if (card.badges.isNotEmpty()) {
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                    ) {
                        for (badge in card.badges) {
                            val (bg, fg) = badgeColors(badge)
                            StatusChip(
                                text = stringResource(badgeLabelRes(badge)),
                                containerColor = bg,
                                contentColor = fg,
                            )
                        }
                    }
                }
            }

            if (card.orderNote != null) {
                Surface(
                    color = MaterialTheme.colorScheme.surfaceContainerLow,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = stringResource(R.string.pending_order_note_label, card.orderNote),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
                    )
                }
            }

            HorizontalDivider()

            // Line items
            if (card.lineItems.isEmpty()) {
                Text(
                    text = stringResource(R.string.pending_item_summary_empty),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                )
            } else {
                Column(modifier = Modifier.fillMaxWidth()) {
                    card.lineItems.forEachIndexed { index, line ->
                        PendingLineItemRow(
                            line = line,
                            kdsEnabled = kdsEnabled,
                            connected = connected,
                            lineInFlight = line.activeUnitIds.any { it in pendingUnitIds },
                            cardClosing = cardClosing,
                            onFulfillLine = { onFulfillUnits(line.activeUnitIds) },
                        )
                        if (index < card.lineItems.lastIndex) {
                            HorizontalDivider()
                        }
                    }
                }
            }

            HorizontalDivider()

            // Footer
            Surface(
                color = MaterialTheme.colorScheme.surfaceContainerLow,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Column(
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
                ) {
                    if (card.progress.total > 0) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = stringResource(
                                    R.string.pending_progress,
                                    card.progress.done,
                                    card.progress.total,
                                ),
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        LinearProgressIndicator(
                            progress = { card.progress.done.toFloat() / card.progress.total.toFloat() },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = totalText,
                            style = MaterialTheme.typography.monoTitleSmall,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )

                        if (primaryAction != CardPrimaryAction.OPEN_POS) {
                            OutlinedButton(
                                onClick = onOpenOnPos,
                                enabled = !cardClosing,
                                contentPadding = PaddingValues(horizontal = PosSpacing.md),
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                Text(
                                    text = stringResource(R.string.pending_action_open_pos),
                                    maxLines = 1,
                                )
                            }
                        }

                        when (primaryAction) {
                            CardPrimaryAction.COMPLETE -> {
                                Button(
                                    onClick = onCloseSession,
                                    enabled = connected && !anyClosing && !cardFulfilling,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    if (cardClosing) {
                                        CircularProgressIndicator(
                                            strokeWidth = 2.dp,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    } else {
                                        Text(
                                            text = stringResource(R.string.pending_action_complete),
                                            maxLines = 1,
                                        )
                                    }
                                }
                            }

                            CardPrimaryAction.DELIVER_ALL -> {
                                Button(
                                    onClick = { onFulfillUnits(card.allActiveUnitIds) },
                                    enabled = connected && !cardFulfilling && !cardClosing,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    if (cardFulfilling) {
                                        CircularProgressIndicator(
                                            strokeWidth = 2.dp,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    } else {
                                        Text(
                                            text = stringResource(R.string.pending_action_deliver_all),
                                            maxLines = 1,
                                        )
                                    }
                                }
                            }

                            CardPrimaryAction.COLLECT -> {
                                Button(
                                    onClick = onOpenOnPos,
                                    enabled = !cardClosing,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    Text(
                                        text = stringResource(R.string.pending_action_collect),
                                        maxLines = 1,
                                    )
                                }
                            }

                            CardPrimaryAction.OPEN_POS -> {
                                FilledTonalButton(
                                    onClick = onOpenOnPos,
                                    enabled = !cardClosing,
                                    contentPadding = PaddingValues(horizontal = PosSpacing.lg),
                                    modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                                ) {
                                    Text(
                                        text = stringResource(R.string.pending_action_open_pos),
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PendingLineItemRow(
    line: PendingOrderLineItem,
    kdsEnabled: Boolean,
    connected: Boolean,
    lineInFlight: Boolean,
    cardClosing: Boolean,
    onFulfillLine: () -> Unit,
) {
    val isRemoved = line.allCancelled || line.allWasted
    val detailText = buildList {
        line.sizeName?.let(::add)
        addAll(line.modifiers)
    }.joinToString(" · ")

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.sm),
    ) {
        Column(
            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            modifier = Modifier.weight(1f),
        ) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
            ) {
                Text(
                    text = stringResource(R.string.pending_line_qty_name, line.quantity, line.itemName),
                    style = MaterialTheme.typography.titleSmall,
                    color = if (isRemoved) {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    } else {
                        MaterialTheme.colorScheme.onSurface
                    },
                    textDecoration = if (isRemoved) TextDecoration.LineThrough else TextDecoration.None,
                )
                if (line.roundNumber != null) {
                    StatusChip(
                        text = stringResource(R.string.pending_line_round, line.roundNumber),
                        containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                        contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (line.isRemake) {
                    StatusChip(
                        text = stringResource(R.string.pending_line_remake),
                        containerColor = PosTheme.status.warningContainer,
                        contentColor = PosTheme.status.onWarningContainer,
                    )
                }
            }

            if (detailText.isNotEmpty() || line.stationName != null) {
                val combined = buildList {
                    if (detailText.isNotEmpty()) add(detailText)
                    line.stationName?.let(::add)
                }.joinToString(" · ")
                Text(
                    text = combined,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            if (line.preparationNote != null) {
                Text(
                    text = stringResource(R.string.sales_line_note, line.preparationNote),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            if (line.hasPartialRemoval) {
                val removalSummary = buildList {
                    if (line.cancelledCount > 0) {
                        add(stringResource(R.string.pending_line_partial_cancelled, line.cancelledCount))
                    }
                    if (line.wastedCount > 0) {
                        add(stringResource(R.string.pending_line_partial_wasted, line.wastedCount))
                    }
                }.joinToString(" · ")
                if (removalSummary.isNotEmpty()) {
                    Text(
                        text = removalSummary,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        LineStatusOrAction(
            line = line,
            kdsEnabled = kdsEnabled,
            connected = connected,
            lineInFlight = lineInFlight,
            cardClosing = cardClosing,
            onFulfillLine = onFulfillLine,
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun LineStatusOrAction(
    line: PendingOrderLineItem,
    kdsEnabled: Boolean,
    connected: Boolean,
    lineInFlight: Boolean,
    cardClosing: Boolean,
    onFulfillLine: () -> Unit,
) {
    when (line.kind) {
        PendingOrderLineItemKind.UNSUBMITTED -> {
            StatusChip(
                text = stringResource(R.string.pending_phase_awaiting_submit),
                containerColor = PosTheme.status.warningContainer,
                contentColor = PosTheme.status.onWarningContainer,
            )
        }

        PendingOrderLineItemKind.DRAFT -> {
            StatusChip(
                text = stringResource(R.string.pending_phase_drafting),
                containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        PendingOrderLineItemKind.SUBMITTED -> {
            if (!kdsEnabled) {
                when {
                    line.activeUnitIds.isNotEmpty() -> {
                        Column(
                            horizontalAlignment = Alignment.End,
                            verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
                        ) {
                            if (line.fulfilledCount > 0) {
                                StatusChip(
                                    text = stringResource(
                                        R.string.pending_line_partial_delivered,
                                        line.fulfilledCount,
                                        line.quantity,
                                    ),
                                    containerColor = PosTheme.status.infoContainer,
                                    contentColor = PosTheme.status.onInfoContainer,
                                )
                            }
                            FilledTonalButton(
                                onClick = onFulfillLine,
                                enabled = connected && !lineInFlight && !cardClosing,
                                contentPadding = PaddingValues(horizontal = PosSpacing.md),
                                modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                            ) {
                                if (lineInFlight) {
                                    CircularProgressIndicator(
                                        strokeWidth = 2.dp,
                                        modifier = Modifier.size(18.dp),
                                    )
                                } else {
                                    Text(
                                        text = stringResource(R.string.pending_action_deliver_line),
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                    }

                    line.allFulfilled -> {
                        StatusChip(
                            text = stringResource(R.string.pending_unit_fulfilled),
                            containerColor = PosTheme.status.successContainer,
                            contentColor = PosTheme.status.onSuccessContainer,
                        )
                    }

                    line.allCancelled -> {
                        StatusChip(
                            text = stringResource(R.string.pending_unit_cancelled),
                            containerColor = MaterialTheme.colorScheme.surfaceContainerHighest,
                            contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }

                    line.allWasted -> {
                        StatusChip(
                            text = stringResource(R.string.pending_unit_wasted),
                            containerColor = MaterialTheme.colorScheme.errorContainer,
                            contentColor = MaterialTheme.colorScheme.onErrorContainer,
                        )
                    }
                }
            } else {
                KdsLineStatusChips(line = line)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun KdsLineStatusChips(line: PendingOrderLineItem) {
    val entries = buildList {
        if (line.queuedCount > 0) {
            add(Triple(line.queuedCount, R.string.pending_unit_queued, MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant))
        }
        if (line.inPrepCount > 0) {
            add(Triple(line.inPrepCount, R.string.pending_unit_in_prep, PosTheme.status.infoContainer to PosTheme.status.onInfoContainer))
        }
        if (line.readyCount > 0) {
            add(Triple(line.readyCount, R.string.pending_unit_ready, PosTheme.status.warningContainer to PosTheme.status.onWarningContainer))
        }
        if (line.fulfilledCount > 0) {
            add(Triple(line.fulfilledCount, R.string.pending_unit_fulfilled, PosTheme.status.successContainer to PosTheme.status.onSuccessContainer))
        }
        if (line.allCancelled) {
            add(Triple(line.cancelledCount, R.string.pending_unit_cancelled, MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant))
        }
        if (line.allWasted) {
            add(Triple(line.wastedCount, R.string.pending_unit_wasted, MaterialTheme.colorScheme.errorContainer to MaterialTheme.colorScheme.onErrorContainer))
        }
    }
    val showCounts = entries.size > 1
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(PosSpacing.xs),
        verticalArrangement = Arrangement.spacedBy(PosSpacing.xs),
    ) {
        for ((count, labelRes, colors) in entries) {
            val label = stringResource(labelRes)
            val text = if (showCounts) {
                stringResource(R.string.pending_unit_count_label, count, label)
            } else {
                label
            }
            StatusChip(
                text = text,
                containerColor = colors.first,
                contentColor = colors.second,
            )
        }
    }
}

@Composable
private fun StatusChip(
    text: String,
    containerColor: Color,
    contentColor: Color,
) {
    Surface(
        shape = MaterialTheme.shapes.small,
        color = containerColor,
        contentColor = contentColor,
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
        )
    }
}

@Composable
private fun badgeColors(badge: PendingOrderStatusBadge): Pair<Color, Color> = when (badge) {
    PendingOrderStatusBadge.READY_TO_CLOSE ->
        PosTheme.status.successContainer to PosTheme.status.onSuccessContainer
    PendingOrderStatusBadge.IN_PREPARATION ->
        PosTheme.status.infoContainer to PosTheme.status.onInfoContainer
    PendingOrderStatusBadge.AWAITING_PAYMENT, PendingOrderStatusBadge.AWAITING_SUBMIT ->
        PosTheme.status.warningContainer to PosTheme.status.onWarningContainer
    PendingOrderStatusBadge.DRAFTING ->
        MaterialTheme.colorScheme.surfaceContainerHighest to MaterialTheme.colorScheme.onSurfaceVariant
}

@StringRes
private fun badgeLabelRes(badge: PendingOrderStatusBadge): Int = when (badge) {
    PendingOrderStatusBadge.READY_TO_CLOSE -> R.string.pending_phase_ready_to_close
    PendingOrderStatusBadge.IN_PREPARATION -> R.string.pending_phase_in_preparation
    PendingOrderStatusBadge.AWAITING_PAYMENT -> R.string.pending_phase_awaiting_payment
    PendingOrderStatusBadge.AWAITING_SUBMIT -> R.string.pending_phase_awaiting_submit
    PendingOrderStatusBadge.DRAFTING -> R.string.pending_phase_drafting
}
```

- [ ] **Step 3: Create `PendingOrdersScreen.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrdersScreen.kt`:

```kotlin
package com.laffy.openpos.feature.pending.ui

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.laffy.openpos.R
import com.laffy.openpos.core.network.ServiceSession
import com.laffy.openpos.feature.pending.PendingOrdersUiState
import com.laffy.openpos.feature.pending.rules.PendingOrderModeFilter
import com.laffy.openpos.feature.pending.rules.PendingOrderStatusFilter
import com.laffy.openpos.feature.pending.rules.buildPendingOrderCards
import com.laffy.openpos.feature.pending.rules.countByStatusFilter
import com.laffy.openpos.feature.pending.rules.filterPendingOrderCards
import com.laffy.openpos.feature.sales.rules.PosPhase
import com.laffy.openpos.feature.sales.rules.ServiceMode
import com.laffy.openpos.ui.components.PosNoticeBanner
import com.laffy.openpos.ui.components.PosNoticeTone
import com.laffy.openpos.ui.components.PosSearchField
import com.laffy.openpos.ui.theme.PosSpacing
import com.laffy.openpos.ui.theme.PosTheme
import kotlinx.coroutines.delay

private const val AGE_TICK_MILLIS = 60_000L
private const val NOTICE_DISMISS_SUCCESS_MS = 5_000L
private const val NOTICE_DISMISS_ERROR_MS = 6_000L

@Composable
fun PendingOrdersScreen(
    sessions: List<ServiceSession>,
    activeSessionId: String?,
    kdsEnabled: Boolean,
    connected: Boolean,
    uiState: PendingOrdersUiState,
    onFulfillUnits: (unitIds: List<String>, sessionId: String) -> Unit,
    onCloseSession: (sessionId: String, serviceNumber: String) -> Unit,
    onOpenOnPos: (sessionId: String) -> Unit,
    onDismissNotice: () -> Unit,
    modifier: Modifier = Modifier,
    nowMs: () -> Long = System::currentTimeMillis,
) {
    var modeFilter by remember { mutableStateOf(PendingOrderModeFilter.ALL) }
    var statusFilter by remember { mutableStateOf(PendingOrderStatusFilter.ALL) }
    var searchQuery by remember { mutableStateOf("") }

    val currentNowMs by rememberUpdatedState(nowMs)
    var now by remember { mutableLongStateOf(currentNowMs()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(AGE_TICK_MILLIS)
            now = currentNowMs()
        }
    }

    val currentNotice = uiState.notice
    LaunchedEffect(currentNotice) {
        if (currentNotice == null) return@LaunchedEffect
        val timeout = if (currentNotice.tone == PosNoticeTone.Error) {
            NOTICE_DISMISS_ERROR_MS
        } else {
            NOTICE_DISMISS_SUCCESS_MS
        }
        delay(timeout)
        onDismissNotice()
    }

    val allCards = remember(sessions) { buildPendingOrderCards(sessions) }
    val readyCount = remember(allCards) { allCards.count { it.phase == PosPhase.READY_TO_CLOSE } }
    val modeScopedCards = remember(allCards, modeFilter) {
        when (modeFilter) {
            PendingOrderModeFilter.ALL -> allCards
            PendingOrderModeFilter.TAKEAWAY -> allCards.filter { it.serviceMode == ServiceMode.TAKEAWAY }
            PendingOrderModeFilter.DINE_IN -> allCards.filter { it.serviceMode == ServiceMode.DINE_IN }
        }
    }
    val statusCounts = remember(modeScopedCards) { countByStatusFilter(modeScopedCards) }
    val visibleCards = remember(allCards, modeFilter, statusFilter, searchQuery) {
        filterPendingOrderCards(
            cards = allCards,
            mode = modeFilter,
            status = statusFilter,
            query = searchQuery,
        )
    }

    Column(modifier = modifier.fillMaxSize()) {
        // Header toolbar
        Surface(
            color = MaterialTheme.colorScheme.surfaceContainerLowest,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                verticalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = PosSpacing.lg, vertical = PosSpacing.md),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                        modifier = Modifier.weight(1f),
                    ) {
                        Text(
                            text = stringResource(R.string.pending_title),
                            style = MaterialTheme.typography.titleLarge,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        if (readyCount > 0) {
                            Surface(
                                shape = MaterialTheme.shapes.small,
                                color = PosTheme.status.successContainer,
                                contentColor = PosTheme.status.onSuccessContainer,
                            ) {
                                Text(
                                    text = stringResource(R.string.pending_ready_count, readyCount),
                                    style = MaterialTheme.typography.labelMedium,
                                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                                )
                            }
                        }
                        if (!kdsEnabled) {
                            Surface(
                                shape = MaterialTheme.shapes.small,
                                color = PosTheme.status.infoContainer,
                                contentColor = PosTheme.status.onInfoContainer,
                            ) {
                                Text(
                                    text = stringResource(R.string.pending_direct_mode_chip),
                                    style = MaterialTheme.typography.labelMedium,
                                    modifier = Modifier.padding(horizontal = PosSpacing.sm, vertical = PosSpacing.xs),
                                )
                            }
                        }
                    }

                    PosSearchField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        placeholder = stringResource(R.string.pending_search_placeholder),
                        clearContentDescription = stringResource(R.string.pending_search_clear),
                        modifier = Modifier.widthIn(min = 240.dp, max = 340.dp),
                    )
                }

                // Mode & Status filter strip
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm),
                    modifier = Modifier
                        .fillMaxWidth()
                        .horizontalScroll(rememberScrollState()),
                ) {
                    ModeFilterChip(
                        label = stringResource(R.string.pending_filter_all),
                        selected = modeFilter == PendingOrderModeFilter.ALL,
                        onClick = { modeFilter = PendingOrderModeFilter.ALL },
                    )
                    ModeFilterChip(
                        label = stringResource(R.string.pending_filter_takeaway),
                        selected = modeFilter == PendingOrderModeFilter.TAKEAWAY,
                        onClick = { modeFilter = PendingOrderModeFilter.TAKEAWAY },
                    )
                    ModeFilterChip(
                        label = stringResource(R.string.pending_filter_dine_in),
                        selected = modeFilter == PendingOrderModeFilter.DINE_IN,
                        onClick = { modeFilter = PendingOrderModeFilter.DINE_IN },
                    )

                    Text(
                        text = "|",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.outlineVariant,
                        modifier = Modifier.padding(horizontal = PosSpacing.xs),
                    )

                    StatusFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_all,
                            statusCounts[PendingOrderStatusFilter.ALL] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.ALL,
                        onClick = { statusFilter = PendingOrderStatusFilter.ALL },
                    )
                    StatusFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_in_prep,
                            statusCounts[PendingOrderStatusFilter.IN_PREPARATION] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.IN_PREPARATION,
                        onClick = { statusFilter = PendingOrderStatusFilter.IN_PREPARATION },
                    )
                    StatusFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_ready,
                            statusCounts[PendingOrderStatusFilter.READY_TO_CLOSE] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.READY_TO_CLOSE,
                        onClick = { statusFilter = PendingOrderStatusFilter.READY_TO_CLOSE },
                    )
                    StatusFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_unpaid,
                            statusCounts[PendingOrderStatusFilter.AWAITING_PAYMENT] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.AWAITING_PAYMENT,
                        onClick = { statusFilter = PendingOrderStatusFilter.AWAITING_PAYMENT },
                    )
                    StatusFilterChip(
                        label = stringResource(
                            R.string.pending_filter_status_other,
                            statusCounts[PendingOrderStatusFilter.OTHER] ?: 0,
                        ),
                        selected = statusFilter == PendingOrderStatusFilter.OTHER,
                        onClick = { statusFilter = PendingOrderStatusFilter.OTHER },
                    )
                }
            }
        }

        HorizontalDivider()

        if (currentNotice != null) {
            val noticeText = if (currentNotice.args.isEmpty()) {
                stringResource(currentNotice.messageRes)
            } else {
                stringResource(currentNotice.messageRes, *currentNotice.args.toTypedArray())
            }
            PosNoticeBanner(
                text = noticeText,
                tone = currentNotice.tone,
                fullBleed = true,
                onDismiss = onDismissNotice,
                dismissContentDescription = stringResource(R.string.sales_dismiss_notice),
            )
        }

        when {
            allCards.isEmpty() -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                ) {
                    Text(
                        text = stringResource(R.string.pending_empty),
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            }

            visibleCards.isEmpty() -> {
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(PosSpacing.xl),
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    ) {
                        Text(
                            text = stringResource(R.string.pending_empty_filtered),
                            style = MaterialTheme.typography.bodyLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            textAlign = TextAlign.Center,
                        )
                        OutlinedButton(
                            onClick = {
                                modeFilter = PendingOrderModeFilter.ALL
                                statusFilter = PendingOrderStatusFilter.ALL
                                searchQuery = ""
                            },
                            modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
                        ) {
                            Text(stringResource(R.string.pending_clear_filters))
                        }
                    }
                }
            }

            else -> {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(minSize = 360.dp),
                    contentPadding = PaddingValues(PosSpacing.lg),
                    horizontalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    verticalArrangement = Arrangement.spacedBy(PosSpacing.md),
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth(),
                ) {
                    items(items = visibleCards, key = { it.sessionId }) { card ->
                        PendingOrderCard(
                            card = card,
                            isActiveOnPos = card.sessionId == activeSessionId,
                            kdsEnabled = kdsEnabled,
                            connected = connected,
                            pendingUnitIds = uiState.pendingUnitIds,
                            closingSessionId = uiState.closingSessionId,
                            nowMs = now,
                            onFulfillUnits = { ids -> onFulfillUnits(ids, card.sessionId) },
                            onCloseSession = { onCloseSession(card.sessionId, card.serviceNumber) },
                            onOpenOnPos = { onOpenOnPos(card.sessionId) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun ModeFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    FilterChip(
        selected = selected,
        onClick = onClick,
        label = { Text(text = label, maxLines = 1) },
        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
    )
}

@Composable
private fun StatusFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    FilterChip(
        selected = selected,
        onClick = onClick,
        label = { Text(text = label, maxLines = 1) },
        modifier = Modifier.heightIn(min = PosSpacing.touchTarget),
    )
}
```

- [ ] **Step 4: Compile and lint to verify UI code builds cleanly**

Run from `apps/android`:
`.\gradlew.bat :app:compileDebugKotlin :app:lintDebug`
Expected: BUILD SUCCESSFUL, 0 lint errors.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/ apps/android/app/src/main/res/values/strings.xml
git commit -m "feat(android): add PendingOrdersScreen and PendingOrderCard UI"
```

---

### Task 6: `PosTopBar` 4-Tab Promotion, `AppContainer` & `OpenPosApp` Wiring, Cleanup & Full Verification

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- Delete: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersSheet.kt`
- Modify: `apps/android/AGENTS.md`
- Modify: `ROADMAP.md`

**Interfaces:**
- Consumes: `StoreFeaturesStore` (Task 2), `PendingOrdersController` (Task 4), `PendingOrdersScreen` (Task 5)
- Produces: Complete 4-tab `Bán hàng` / `Bàn` / `Đơn chờ` / `Ca làm việc` Android POS app wired end-to-end with live `"features"` updates.

- [ ] **Step 1: Update `PosTopBar.kt` to 4 tabs and remove duplicate pending button**

In `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt`:
- Update enum: `enum class PosTab { SALES, TABLES, ORDERS, SHIFT }`
- Remove `onOpenPending: () -> Unit` parameter from `PosTopBar`.
- Compute `ordersLabel`:
  ```kotlin
  val ordersLabel = if (pendingCount > 0) {
      stringResource(R.string.sales_tab_orders_count, pendingCount)
  } else {
      stringResource(R.string.sales_tab_orders)
  }
  ```
- Render 4 `TopBarTabPill`s in order: `SALES`, `TABLES`, `ORDERS`, `SHIFT`.
- Remove the right-side `OutlinedButton(onClick = onOpenPending)` (keep `staffName` with `weight(1f, fill = false)` and `widthIn(max = 220.dp)` + `Khóa` `TextButton`).
- Remove `onOpenPending = {}` from all 3 `@Preview` functions (`PosTopBarPreview`, `PosTopBarNarrowLandscapePreview`, `PosTopBarShiftClosingPreview`) and remove unused `OutlinedButton` import.

- [ ] **Step 2: Wire `StoreFeaturesStore` and `PendingOrdersController` in `AppContainer.kt`**

In `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`:
- Add fields:
  ```kotlin
  val storeFeaturesStore: StoreFeaturesStore = StoreFeaturesStore(
      api = ::api,
  )

  val pendingOrdersController: PendingOrdersController = PendingOrdersController(
      api = ::api,
      onRefreshFeatures = storeFeaturesStore::refresh,
      onRefreshSessions = saleStore::refreshTablesAndSessions,
      onSessionClosed = saleStore::markSessionClosed,
      newId = ::newRequestId,
      scope = scope,
  )
  ```
- In `init`'s `AuthState.SignedOut` reset block, add:
  ```kotlin
  storeFeaturesStore.reset()
  pendingOrdersController.reset()
  ```

- [ ] **Step 3: Wire `PosTab.ORDERS` & realtime `"features"` in `OpenPosApp.kt` and delete `PendingOrdersSheet.kt`**

In `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`:
- Collect:
  ```kotlin
  val storeFeaturesState by container.storeFeaturesStore.state.collectAsStateWithLifecycle()
  val pendingOrdersState by container.pendingOrdersController.state.collectAsStateWithLifecycle()
  ```
- Remove `var pendingOpen` state, `isPendingOpen`, `onOpenPending`, `onPendingSelect`, `onPendingDismiss`, and the `if (isPendingOpen) { PendingOrdersSheet(...) }` overlay block + its import.
- Inside `LaunchedEffect(lifecycleOwner, isActiveCashier, serverUrl, connectionEpoch)`:
  - Add `launch { container.storeFeaturesStore.refresh() }` alongside `saleStore.refresh` and `shiftStore.refresh`.
  - In `runChangeLoop`'s `onTopics`:
    ```kotlin
    if (SaleStore.TOPIC_SHIFT in topics) {
        launch { container.shiftStore.refresh() }
    }
    if (SaleStore.TOPIC_FEATURES in topics) {
        launch { container.storeFeaturesStore.refresh() }
    }
    container.saleStore.refresh(topics, includeShift = false)
    ```
- Pass `kdsEnabled = storeFeaturesState.kdsEnabled`, `pendingOrdersState = pendingOrdersState`, `onFulfillUnits = { ids, sessionId -> scope.launch { container.pendingOrdersController.fulfillUnits(ids, sessionId) } }`, `onClosePendingSession = { sessionId, num -> scope.launch { container.pendingOrdersController.closeSession(sessionId, num) } }`, and `onDismissPendingNotice = container.pendingOrdersController::dismissNotice` to the private `OpenPosApp` composable.
- In `when (activeTab)`, add:
  ```kotlin
  PosTab.ORDERS -> {
      PendingOrdersScreen(
          sessions = saleState.sessions,
          activeSessionId = saleState.session?.id,
          kdsEnabled = kdsEnabled,
          connected = saleState.connected,
          uiState = pendingOrdersState,
          onFulfillUnits = onFulfillUnits,
          onCloseSession = onClosePendingSession,
          onOpenOnPos = onEnterSession,
          onDismissNotice = onDismissPendingNotice,
      )
  }
  ```
- Delete `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersSheet.kt`.
- Remove the 4 now-unused strings from `apps/android/app/src/main/res/values/strings.xml` (`sales_pending_button`, `pending_close`, `pending_dismiss_scrim`, `pending_item_summary_more`) so `:app:lintDebug` has zero new `UnusedResources` warnings.

- [ ] **Step 4: Update `apps/android/AGENTS.md` and `ROADMAP.md`**

- In `apps/android/AGENTS.md`:
  - Mention Part 3A (`StoreFeaturesStore`, 4-tab `Bán hàng`/`Bàn`/`Đơn chờ`/`Ca làm việc` shell, `PendingOrdersScreen` & `PendingOrdersController` with direct counter fulfillment when `kds` is OFF, `"features"` realtime topic).
  - Add `core/features/` row and update `app/` and `feature/pending/` rows in the Layout table.
- In `ROADMAP.md`:
  - Update the Part **3A** row status to `Delivered (manual device UAT pending)` and link `[spec](docs/superpowers/specs/2026-12-28-android-pos-part-3a-kds-pending-orders-design.md)`.

- [ ] **Step 5: Run full verification gates**

Run from `apps/android`:
1. `.\gradlew.bat :app:testDebugUnitTest --console=plain` — Expected: ALL unit tests PASS.
2. `.\gradlew.bat :app:lintDebug --console=plain` — Expected: 0 lint errors.
3. `.\gradlew.bat :app:assembleRelease --console=plain` — Expected: BUILD SUCCESSFUL with R8 minification & resource shrinking.

- [ ] **Step 6: Commit**

```powershell
git add apps/android/ ROADMAP.md
git commit -m "feat(android): implement Part 3A store features and dedicated pending orders screen"
```
