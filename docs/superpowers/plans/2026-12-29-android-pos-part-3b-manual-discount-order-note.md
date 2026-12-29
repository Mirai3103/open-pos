# Android POS Part 3B (Manual Discounts, Order Note, Dine-in Draft Total Parity) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bring the native Android POS cashier client (`apps/android`) to full parity with `master` PR #89 (ADR-102 manual line/bill discounts with mandatory reason and zero-bill confirmation, plus Service Session `order_note` editing) and commit `cb19a7a6` (dine-in unsent draft total footer parity).

**Architecture:** Extend the existing network/model/error layer with the 9 new `/api/v1/sales/*` endpoints and `confirm_zero` on `commit`, port pure discount and order-note rules into `feature/sales/rules/`, add `SaleStore.setOrderNote` alongside a dedicated app-scoped `ManualDiscountController` (sibling to `DineInController` and `CheckoutController`), wire zero-bill confirmation (`409 DISCOUNT_ZERO_UNCONFIRMED`) and `DRAFT_DISCOUNT_CONFLICT` recovery into all three controllers with fresh `request_id`s on confirm, and build Material 3 Expressive dialogs (`ManualDiscountDialog`, `ZeroDiscountConfirmDialog`, `OrderNoteDialog`) and updated `OrderPanel`/`DineInPanel`/`CompletedSaleDialog` surfaces.

**Tech Stack:** Kotlin 2.5.0, Jetpack Compose (BOM 2026.12.00) + Material 3 Expressive 1.5.0, OkHttp 5.5.1, kotlinx.serialization 1.13.0, kotlinx.coroutines 1.11.0, JUnit 4 + MockWebServer + kotlinx-coroutines-test (`:app:testDebugUnitTest`).

**Spec:** [`docs/superpowers/specs/2026-12-29-android-pos-part-3b-manual-discount-order-note-design.md`](../specs/2026-12-29-android-pos-part-3b-manual-discount-order-note-design.md)

## Global Constraints

- `minSdk 24`, `targetSdk 37`, `compileSdk 37` (+ `minorApiLevel = 1`), JDK 17.
- Zero changes to `apps/server/`; zero new third-party dependencies; no Google Play Services.
- Compose + Material 3 Expressive tokens only (`MaterialTheme.colorScheme`, `PosTheme.status`, `PosTheme.state`, `MaterialTheme.typography` + `mono*`, `MaterialTheme.shapes`, `PosSpacing`). Never put literal `Color(...)`, `TextStyle`/`fontSize`/`fontWeight` overrides, or `RoundedCornerShape` in feature UI.
- Touch targets ≥ `48.dp` (`PosSpacing.touchTarget`); Vietnamese UI copy with full diacritics in `res/values/strings.xml`; no orphaned unused string resources (`:app:lintDebug` must report 0 errors and 0 `UnusedResources`).
- Never compute discounts or bill totals from catalog data (ADR-053); server `Estimate`, `Check`, and `CheckDiscount` projections are authoritative.
- **JVM unit tests only (`:app:testDebugUnitTest`).** Never add `src/androidTest`, Compose UI tests, Espresso, Robolectric, or E2E runners.
- Release build (`:app:assembleRelease`) must pass with R8 minify & resource shrinking enabled.
- Windows PowerShell 5.1 shell: run Gradle via `cd apps/android; .\gradlew.bat ...` (or `task android:test` / `task android:lint` / `task android:release` from repo root). Never use `&&` or `||`.

---

## File Structure Map

| File | Action | Responsibility |
| --- | --- | --- |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt` | Modify | Add `ManualDiscount`; extend `Draft`, `DraftItem`, `Discount`, `EstimateItem`, `Check`, `CheckDiscount`, `Allocation`, `CompletedSale` |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt` | Modify | Add `confirmZero: Boolean = false` on `commit`; add `setOrderNote` and 8 manual discount `PUT`/`DELETE` methods |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt` | Modify | Implement the 9 new routes + `confirm_zero` body on `commit`; add internal request body DTOs |
| `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt` | Modify | Map 8 new server error codes to Vietnamese string resources |
| `apps/android/app/src/main/res/values/strings.xml` | Modify | Add Vietnamese copy for error messages, validation messages, discount labels, dialogs, and order note; remove replaced `sales_line_discount` |
| `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt` | Modify | Add handlers/recording for `commit(..., confirmZero)`, `setOrderNote`, and 8 manual discount methods |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Selection.kt` | Modify | Update `matchesDraftItem` to return `false` when `line.manualDiscount != null` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/ManualDiscounts.kt` | Create | Pure rules for manual discount & order note validation, summary formatting, lock check, `latestOpenCheck`, `resolveBillDiscountTarget`, `strandedDraftDiscount`, zero-confirm amount/check helpers |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Discounts.kt` | Create | Pure display projection helpers: `itemDiscounts`, `itemDiscountVnd`, `summaryDeductions`, `checkHasDiscounts`, `isEstimateFreshForLine` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt` | Modify | Add `setOrderNote(note: String): Result<ServiceSession>` with retryable `request_id` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ManualDiscountController.kt` | Create | App-scoped controller owning all 4 manual discount targets, `409 DISCOUNT_ZERO_UNCONFIRMED` flow with fresh `request_id`, transient network retry, single-flight guard, and session/sign-out reset |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CheckoutIds.kt` | Modify | Add `resetCommitId()` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/CheckoutController.kt` | Modify | Add `pendingZeroConfirmVnd`, `DRAFT_DISCOUNT_CONFLICT` in `COMMIT_FAILURE_CODES`, `confirmZeroCommit()`, `dismissZeroCommit()`, zero-confirm interception on cash & `prepareQr` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/DineInController.kt` | Modify | Add `pendingZeroConfirmVnd`, `sendToBar()` zero-confirm interception, `confirmZeroSend()`, `dismissZeroSend()` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ManualDiscountDialog.kt` | Create | Shared M3 dialog (`%` / `đ` toggle, `%` quick chips `10/20/50/100`, numeric field, mandatory reason with `x/200` counter, `Bỏ giảm giá`) |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ZeroDiscountConfirmDialog.kt` | Create | Shared zero-bill settlement confirmation dialog with optional inline retry error banner |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteRow.kt` | Create | Compact order-note summary row with `+ Thêm` / `Sửa` button |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteDialog.kt` | Create | Dialog for adding, editing, or clearing `order_note` with `x/200` code-point counter and inline error banner |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt` | Modify | Add `OrderNoteRow`, `StrandedDraftDiscountRow`, line/bill manual discount controls, fresh-estimate & `summaryDeductions` rendering on `DraftOrderLineRow`, `AllocationLineRow`, and Takeaway footers |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInPanel.kt` | Modify | Add `OrderNoteRow`, item & bill manual discount controls, `StrandedDraftDiscountRow`, and `cb19a7a6` `Dự kiến phải trả` unsent draft total footer parity |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/CompletedSaleDialog.kt` | Modify | Display `sale.orderNote` when present |
| `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt` | Modify | Wire `manualDiscountController` and call `reset()` on `SignedOut` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt` | Modify | Extend `SalesActions`, host `ManualDiscountDialog`, `OrderNoteDialog`, and `ZeroDiscountConfirmDialog` (manual discount & dine-in), session-switch auto-dismiss |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt` | Modify | Block dismiss/input interactions while `state.pendingZeroConfirmVnd != null` |
| `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` | Modify | Wire `manualDiscountController`, `saleStore::setOrderNote`, `checkoutController` zero-confirm callbacks, and overlay `ZeroDiscountConfirmDialog` above `PaymentDialog` |
| `apps/android/AGENTS.md` & `ROADMAP.md` | Modify | Document Part 3B architecture and mark Part 3B delivered (manual device UAT pending) |

---

### Task 1: Network Models, API Endpoints, Error Mapping & `FakePosApi`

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
- Consumes: existing `PosApiClient` helpers (`put`, `post`, `delete`, `apiUrl`, `executeEnvelope`, `defaultJson`), `PosApiException`.
- Produces:
  - `data class ManualDiscount(val kind: String, val value: Long, val reason: String)`
  - Extended `Draft.manualDiscount`, `DraftItem.manualDiscount`, `Discount.source`, `EstimateItem.manualDiscountVnd`, `Check.discountsLocked`, `Check.manualDiscount`, `CheckDiscount.source`, `Allocation.manualDiscount`, `CompletedSale.orderNote`
  - `PosApi.commit(sessionId: String, requestId: String, confirmZero: Boolean = false): ServiceSession`
  - `PosApi.setOrderNote(sessionId: String, note: String, requestId: String): ServiceSession`
  - `PosApi.setDraftItemDiscount(sessionId: String, itemId: String, kind: String, value: Long, reason: String, requestId: String): ServiceSession`
  - `PosApi.removeDraftItemDiscount(sessionId: String, itemId: String, requestId: String): ServiceSession`
  - `PosApi.setDraftBillDiscount(sessionId: String, kind: String, value: Long, reason: String, requestId: String): ServiceSession`
  - `PosApi.removeDraftBillDiscount(sessionId: String, requestId: String): ServiceSession`
  - `PosApi.setCommittedItemDiscount(sessionId: String, committedItemId: String, kind: String, value: Long, reason: String, requestId: String, confirmZero: Boolean = false): ServiceSession`
  - `PosApi.removeCommittedItemDiscount(sessionId: String, committedItemId: String, requestId: String): ServiceSession`
  - `PosApi.setCheckDiscount(checkId: String, kind: String, value: Long, reason: String, requestId: String, confirmZero: Boolean = false): ServiceSession`
  - `PosApi.removeCheckDiscount(checkId: String, requestId: String): ServiceSession`
  - 8 new error code mappings in `ErrorMessages.kt`.

- [ ] **Step 1: Write failing tests in `PosApiClientTest.kt` and `ErrorMessagesTest.kt`**

Add tests to `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt` covering:
1. `commit` with `confirmZero = true` sends `"confirm_zero":true` and with default `confirmZero = false` omits `"confirm_zero"`.
2. `setOrderNote` sends `PUT /api/v1/sales/service-sessions/{id}/note` with `{ "request_id", "note" }` and decodes `ServiceSession.orderNote`.
3. `setDraftItemDiscount` (`PUT .../draft/items/{item_id}/discount`), `removeDraftItemDiscount` (`DELETE .../draft/items/{item_id}/discount?request_id=...`), `setDraftBillDiscount` (`PUT .../draft/discount`), `removeDraftBillDiscount` (`DELETE .../draft/discount?request_id=...`), `setCommittedItemDiscount` (`PUT .../committed-items/{committed_item_id}/discount` with `confirm_zero`), `removeCommittedItemDiscount` (`DELETE .../committed-items/{committed_item_id}/discount?request_id=...`), `setCheckDiscount` (`PUT /api/v1/sales/checks/{check_id}/discount` with `confirm_zero`), `removeCheckDiscount` (`DELETE /api/v1/sales/checks/{check_id}/discount?request_id=...`).
4. Full JSON deserialization of `Draft.manualDiscount`, `DraftItem.manualDiscount`, `Discount.source`, `EstimateItem.manualDiscountVnd`, `Check.discountsLocked`, `Check.manualDiscount`, `CheckDiscount.source`, `Allocation.manualDiscount`, and `CompletedSale.orderNote`.

Example test block for `PosApiClientTest.kt`:

```kotlin
    @Test
    fun `setOrderNote puts note and decodes manual discount fields on session`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody(
                    """
                    {
                      "success": true,
                      "data": {
                        "id": "s-1",
                        "order_note": "Ít đường cả bàn",
                        "draft": {
                          "id": "d-1",
                          "state": "EDITABLE",
                          "manual_discount": { "kind": "PERCENT", "value": 10, "reason": "Khách quen" },
                          "items": [
                            {
                              "id": "i-1",
                              "menu_item_id": "m-1",
                              "name": "Trà đào",
                              "quantity": 2,
                              "manual_discount": { "kind": "FIXED", "value": 5000, "reason": "Ưu đãi" }
                            }
                          ],
                          "estimate": {
                            "draft_subtotal_vnd": 70000,
                            "added_charge_vnd": 54000,
                            "discounts": [
                              { "source": "MANUAL", "promotion_name": "Chiết khấu đơn", "scope": "BILL", "amount_vnd": 6000 }
                            ],
                            "items": [
                              { "draft_item_id": "i-1", "discount_vnd": 0, "manual_discount_vnd": 10000, "net_vnd": 60000 }
                            ]
                          }
                        },
                        "checks": [
                          {
                            "id": "c-1",
                            "state": "OPEN",
                            "discounts_locked": true,
                            "manual_discount": { "kind": "PERCENT", "value": 20, "reason": "Bạn chủ quán" },
                            "discounts": [
                              { "id": "cd-1", "source": "MANUAL", "promotion_name": "Chiết khấu đơn", "scope": "BILL", "amount_vnd": 12000 }
                            ],
                            "allocations": [
                              {
                                "id": "a-1",
                                "name": "Trà đào",
                                "amount_vnd": 70000,
                                "committed_item_id": "ci-1",
                                "manual_discount": { "kind": "FIXED", "value": 5000, "reason": "Ưu đãi" }
                              }
                            ]
                          }
                        ]
                      }
                    }
                    """.trimIndent(),
                ),
        )

        val session = client().setOrderNote("s-1", "Ít đường cả bàn", "req-note-1")
        val req = server.takeRequest()
        assertEquals("PUT", req.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/note", req.path)
        assertTrue(req.body.readUtf8().contains(""""note":"Ít đường cả bàn""""))
        assertEquals("Ít đường cả bàn", session.orderNote)
        assertEquals(ManualDiscount("PERCENT", 10L, "Khách quen"), session.draft?.manualDiscount)
        assertEquals(ManualDiscount("FIXED", 5000L, "Ưu đãi"), session.draft?.items?.first()?.manualDiscount)
        assertEquals("MANUAL", session.draft?.estimate?.discounts?.first()?.source)
        assertEquals(10000L, session.draft?.estimate?.items?.first()?.manualDiscountVnd)
        assertEquals(true, session.checks.first().discountsLocked)
        assertEquals(ManualDiscount("PERCENT", 20L, "Bạn chủ quán"), session.checks.first().manualDiscount)
        assertEquals("MANUAL", session.checks.first().discounts.first().source)
        assertEquals(ManualDiscount("FIXED", 5000L, "Ưu đãi"), session.checks.first().allocations.first().manualDiscount)
    }

    @Test
    fun `commit sends confirm_zero only when true`() = runTest {
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true,"data":{"id":"s-1"}}"""))
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true,"data":{"id":"s-1"}}"""))

        client().commit("s-1", "req-c1")
        val firstBody = server.takeRequest().body.readUtf8()
        assertFalse(firstBody.contains("confirm_zero"))

        client().commit("s-1", "req-c2", confirmZero = true)
        val secondBody = server.takeRequest().body.readUtf8()
        assertTrue(secondBody.contains(""""confirm_zero":true"""))
    }

    @Test
    fun `manual discount put and delete endpoints hit expected routes and params`() = runTest {
        repeat(8) {
            server.enqueue(MockResponse().setResponseCode(200).setBody("""{"success":true,"data":{"id":"s-1"}}"""))
        }
        val api = client()
        api.setDraftItemDiscount("s-1", "di-1", "PERCENT", 15L, "Khách quen", "r1")
        api.removeDraftItemDiscount("s-1", "di-1", "r2")
        api.setDraftBillDiscount("s-1", "FIXED", 10000L, "Ưu đãi", "r3")
        api.removeDraftBillDiscount("s-1", "r4")
        api.setCommittedItemDiscount("s-1", "ci-1", "PERCENT", 100L, "Mời bạn", "r5", confirmZero = true)
        api.removeCommittedItemDiscount("s-1", "ci-1", "r6")
        api.setCheckDiscount("c-1", "PERCENT", 100L, "Mời bạn", "r7", confirmZero = true)
        api.removeCheckDiscount("c-1", "r8")

        val r1 = server.takeRequest()
        assertEquals("PUT", r1.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/items/di-1/discount", r1.path)
        assertTrue(r1.body.readUtf8().contains(""""kind":"PERCENT""""))

        val r2 = server.takeRequest()
        assertEquals("DELETE", r2.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/items/di-1/discount?request_id=r2", r2.path)

        val r3 = server.takeRequest()
        assertEquals("PUT", r3.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/discount", r3.path)
        assertTrue(r3.body.readUtf8().contains(""""value":10000"""))

        val r4 = server.takeRequest()
        assertEquals("DELETE", r4.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/draft/discount?request_id=r4", r4.path)

        val r5 = server.takeRequest()
        assertEquals("PUT", r5.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/committed-items/ci-1/discount", r5.path)
        assertTrue(r5.body.readUtf8().contains(""""confirm_zero":true"""))

        val r6 = server.takeRequest()
        assertEquals("DELETE", r6.method)
        assertEquals("/api/v1/sales/service-sessions/s-1/committed-items/ci-1/discount?request_id=r6", r6.path)

        val r7 = server.takeRequest()
        assertEquals("PUT", r7.method)
        assertEquals("/api/v1/sales/checks/c-1/discount", r7.path)
        assertTrue(r7.body.readUtf8().contains(""""confirm_zero":true"""))

        val r8 = server.takeRequest()
        assertEquals("DELETE", r8.method)
        assertEquals("/api/v1/sales/checks/c-1/discount?request_id=r8", r8.path)
    }

    @Test
    fun `close decodes completed sale order_note`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"success":true,"data":{"id":"sale-1","order_note":"Giao quầy trước"}}"""),
        )
        val sale = client().close("s-1", "req-close-1")
        assertEquals("Giao quầy trước", sale.orderNote)
    }
```

And in `apps/android/app/src/test/java/com/laffy/openpos/core/error/ErrorMessagesTest.kt`, assert all 8 new codes (`INVALID_ORDER_NOTE`, `DISCOUNT_ZERO_UNCONFIRMED`, `DRAFT_DISCOUNT_CONFLICT`, `CHECK_DISCOUNTS_LOCKED`, `INVALID_MANUAL_DISCOUNT`, `DISCOUNT_REASON_REQUIRED`, `DRAFT_DISCOUNT_TARGETS_CHECK`, `DISCOUNT_WOULD_CLOSE_PENDING_BILL`).

- [ ] **Step 2: Run unit tests to verify they fail**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*PosApiClientTest" --tests "*ErrorMessagesTest"`
Expected: FAIL (compile errors for missing `ManualDiscount`, API methods, and string resources).

- [ ] **Step 3: Implement model extensions, API methods, error mappings, strings, and `FakePosApi`**

1. In `ApiModels.kt`, add `ManualDiscount` and extend `Draft`, `DraftItem`, `Discount`, `EstimateItem`, `Check`, `CheckDiscount`, `Allocation`, `CompletedSale`:

```kotlin
@Serializable
data class ManualDiscount(
    val kind: String,
    val value: Long,
    val reason: String,
)
```
Add `@SerialName("manual_discount") val manualDiscount: ManualDiscount? = null` to `Draft`, `DraftItem`, `Check`, `Allocation`; `val source: String? = null` to `Discount`; `@SerialName("manual_discount_vnd") val manualDiscountVnd: Long = 0` to `EstimateItem`; `@SerialName("discounts_locked") val discountsLocked: Boolean = false` to `Check`; `val source: String = ""` to `CheckDiscount`; `@SerialName("order_note") val orderNote: String? = null` to `CompletedSale`.

2. In `PosApi.kt`:
- Change `suspend fun commit(sessionId: String, requestId: String): ServiceSession` to `suspend fun commit(sessionId: String, requestId: String, confirmZero: Boolean = false): ServiceSession`.
- Add:
```kotlin
    suspend fun setOrderNote(sessionId: String, note: String, requestId: String): ServiceSession
    suspend fun setDraftItemDiscount(
        sessionId: String,
        itemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession
    suspend fun removeDraftItemDiscount(sessionId: String, itemId: String, requestId: String): ServiceSession
    suspend fun setDraftBillDiscount(
        sessionId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
    ): ServiceSession
    suspend fun removeDraftBillDiscount(sessionId: String, requestId: String): ServiceSession
    suspend fun setCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean = false,
    ): ServiceSession
    suspend fun removeCommittedItemDiscount(
        sessionId: String,
        committedItemId: String,
        requestId: String,
    ): ServiceSession
    suspend fun setCheckDiscount(
        checkId: String,
        kind: String,
        value: Long,
        reason: String,
        requestId: String,
        confirmZero: Boolean = false,
    ): ServiceSession
    suspend fun removeCheckDiscount(checkId: String, requestId: String): ServiceSession
```

3. In `PosApiClient.kt`:
- Add a private `deleteWithRequestId` helper to keep `removeItem` and all 4 discount deletes DRY:
```kotlin
    private suspend fun <T> deleteWithRequestId(
        url: HttpUrl,
        requestId: String,
        dataSerializer: KSerializer<T>,
    ): T {
        val withQuery = url.newBuilder()
            .addQueryParameter("request_id", requestId)
            .build()
        val (request, tokenUsed) = buildRequest(withQuery, authenticate = true) { delete() }
        return executeEnvelope(httpClient, request, dataSerializer, tokenUsed)
    }
```
- Update `commit` to serialize `CommitDraftBody(requestId = requestId, confirmZero = if (confirmZero) true else null)` (since `explicitNulls = false` omits `null` fields cleanly!).
- Implement `setOrderNote` (`SetOrderNoteBody(requestId, note)`), `setDraftItemDiscount` (`SetManualDiscountBody(requestId, kind, value, reason)`), `removeDraftItemDiscount`, `setDraftBillDiscount`, `removeDraftBillDiscount`, `setCommittedItemDiscount` (`SetCheckManualDiscountBody(requestId, kind, value, reason, confirmZero = if (confirmZero) true else null)`), `removeCommittedItemDiscount`, `setCheckDiscount`, `removeCheckDiscount`.

4. In `ErrorMessages.kt` and `strings.xml`, add all 8 error mappings and strings verbatim from Spec §3.3.
5. In `FakePosApi.kt`, add `onCommitWithConfirmZero`, `onSetOrderNote`, and the 8 discount handler lambdas (preserving existing `onCommit` fallback so no existing tests break).

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*PosApiClientTest" --tests "*ErrorMessagesTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt apps/android/app/src/main/res/values/strings.xml apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt apps/android/app/src/test/java/com/laffy/openpos/core/error/ErrorMessagesTest.kt
git commit -m "feat(android): add manual discount and order note API models, endpoints, and error mappings"
```

---

### Task 2: Pure Rules (`ManualDiscounts.kt`, `Discounts.kt`) & `Selection.matchesDraftItem` Fix

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Selection.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/ManualDiscounts.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Discounts.kt`
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/ManualDiscountsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/DiscountsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/SelectionTest.kt`

**Interfaces:**
- Consumes: `ManualDiscount`, `DraftItem`, `EstimateItem`, `Check`, `CheckDiscount`, `ServiceSession`, `formatVnd`, `listLiveChecks`, `parseInstant`.
- Produces:
  - `ManualDiscountKind(wireValue)`, `ManualDiscountScope`, `MAX_MANUAL_DISCOUNT_REASON_LENGTH`, `MAX_ORDER_NOTE_LENGTH`, `QUICK_PERCENT_PRESETS`
  - `ManualDiscountValidation` (`Valid(value, reason)` | `Invalid(@StringRes errorRes)`), `validateManualDiscount(kind, rawValue, reason)`
  - `OrderNoteValidation` (`Valid(note)` | `Invalid(@StringRes errorRes)`), `validateOrderNote(raw)`
  - `formatManualDiscountSummary(discount: ManualDiscount?): String`
  - `isCheckDiscountsLocked(check: Check?): Boolean`
  - `latestOpenCheck(session: ServiceSession?): Check?`
  - `BillDiscountTarget` (`CheckTarget(checkId, current)` | `DraftTarget(sessionId, current)` | `Locked` | `None`), `resolveBillDiscountTarget(session: ServiceSession?): BillDiscountTarget`
  - `strandedDraftDiscount(session: ServiceSession?): ManualDiscount?`
  - `zeroConfirmCheckForItem(session: ServiceSession?, committedItemId: String): Check?`
  - `zeroConfirmDiscountAmountVnd(session: ServiceSession?, targetCheck: Check? = null): Long`
  - `DiscountDisplayLine(label, labelRes, amountVnd, isAdjustment)`
  - `itemDiscounts(check, allocationId)`, `itemDiscountVnd(check, allocationId)`, `summaryDeductions(checks)`, `checkHasDiscounts(check)`, `isEstimateFreshForLine(line, estimateItem)`
  - Updated `matchesDraftItem(line, menuItemId, config)` returning `false` when `line.manualDiscount != null`.

- [ ] **Step 1: Write failing unit tests (`ManualDiscountsTest.kt`, `DiscountsTest.kt`, and `SelectionTest.kt` addition)**

Create `ManualDiscountsTest.kt` testing:
- `validateManualDiscount`: valid percent (1, 100), valid fixed (15000), blank reason, reason > 200 code points (including surrogate-pair emoji & Vietnamese combining characters), blank value, non-digit value (`"10.5"`, `"-5"`, `"abc"`), zero value, percent > 100, `Long` overflow (`"99999999999999999999999"`).
- `validateOrderNote`: blank trims to `""`, valid 200 code points, 201 code points fails.
- `formatManualDiscountSummary`: `PERCENT` -> `"20%"`, `FIXED` -> `"15.000 đ"`, null/0 -> `""`.
- `isCheckDiscountsLocked`: null, non-OPEN, `discountsLocked = true`, `effectiveReceivedVnd > 0`, non-empty `payments`, open unlocked check -> `false`.
- `latestOpenCheck`: selects latest `createdAt` among live OPEN checks (ignores MERGED/SETTLED).
- `resolveBillDiscountTarget`: editable draft without open check -> `DraftTarget`; editable draft targeting `CURRENT_UNPAID` with open unlocked check -> `CheckTarget`; locked open check -> `Locked`; `NEW_CHECK` draft target -> `DraftTarget`; no session -> `None`.
- `strandedDraftDiscount`: returns draft's `manualDiscount` when draft is editable and target resolves to `CheckTarget` or `Locked`; null when target is `DraftTarget`.
- `zeroConfirmCheckForItem`: prefers check holding only that item (ignoring withdrawn allocations); falls back to first holding check.
- `zeroConfirmDiscountAmountVnd`: uses `chargeVnd + discountVnd` for check; `draftSubtotalVnd - addedChargeVnd` for draft estimate; floors at 0.

Create `DiscountsTest.kt` testing:
- `itemDiscounts` & `itemDiscountVnd`: aggregates ITEM-scope shares for matching `allocationId`, ignores BILL discounts and other allocations.
- `summaryDeductions`: orders automatic ITEM sum (`sales_discount_item_auto`), manual ITEM grouped by `promotionName`, each BILL discount, then CANCELLATION / COMP / WITHDRAWAL adjustments; drops zero-amount rows.
- `checkHasDiscounts`: true iff any check discount has `amountVnd > 0L`.
- `isEstimateFreshForLine`: true when `netVnd + discountVnd + manualDiscountVnd == (base + surcharges) * qty`; false when stale or null.

Add test to `SelectionTest.kt`:
```kotlin
    @Test
    fun `matchesDraftItem returns false when draft line carries a manual discount`() {
        val line = DraftItem(
            id = "d-1",
            menuItemId = "m-1",
            name = "Trà đào",
            sizeId = "sz-m",
            quantity = 1,
            manualDiscount = ManualDiscount(kind = "PERCENT", value = 10L, reason = "Khách quen"),
        )
        val config = PickerConfig(sizeId = "sz-m", optionIds = emptyList(), note = "", quantity = 2)
        assertFalse(matchesDraftItem(line, "m-1", config))
    }
```

- [ ] **Step 2: Run unit tests to verify they fail**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*ManualDiscountsTest" --tests "*DiscountsTest" --tests "*SelectionTest"`
Expected: FAIL.

- [ ] **Step 3: Implement `Selection.kt`, `ManualDiscounts.kt`, `Discounts.kt`, and validation/label strings**

1. In `Selection.kt`, add at the top of `matchesDraftItem`:
```kotlin
    if (line.manualDiscount != null) return false
```

2. Add required strings to `strings.xml`:
```xml
    <string name="manual_discount_error_reason_required">Vui lòng nhập lý do giảm giá.</string>
    <string name="manual_discount_error_reason_too_long">Lý do giảm giá tối đa 200 ký tự.</string>
    <string name="manual_discount_error_value_required">Vui lòng nhập giá trị giảm giá.</string>
    <string name="manual_discount_error_percent_format">Phần trăm giảm giá phải là số nguyên từ 1 đến 100.</string>
    <string name="manual_discount_error_percent_range">Phần trăm giảm giá phải từ 1 đến 100.</string>
    <string name="manual_discount_error_fixed_format">Số tiền giảm giá phải là số nguyên dương (VNĐ).</string>
    <string name="manual_discount_error_fixed_positive">Số tiền giảm giá phải lớn hơn 0.</string>
    <string name="order_note_error_too_long">Ghi chú đơn tối đa 200 ký tự.</string>
    <string name="sales_discount_item_auto">Giảm giá món</string>
    <string name="sales_discount_manual_item_default">Giảm giá</string>
    <string name="sales_adjustment_cancellation">Hủy món</string>
    <string name="sales_adjustment_comp">Miễn tính tiền</string>
    <string name="sales_adjustment_withdrawal">Bỏ đợt chưa gửi bếp</string>
```

3. Implement `ManualDiscounts.kt` and `Discounts.kt` strictly matching Spec §4.1 and §4.2. Note in `ManualDiscounts.kt`:
```kotlin
fun validateManualDiscount(
    kind: ManualDiscountKind,
    rawValue: String,
    reason: String,
): ManualDiscountValidation {
    val trimmedReason = reason.trim()
    if (trimmedReason.isEmpty()) {
        return ManualDiscountValidation.Invalid(R.string.manual_discount_error_reason_required)
    }
    if (trimmedReason.codePointCount(0, trimmedReason.length) > MAX_MANUAL_DISCOUNT_REASON_LENGTH) {
        return ManualDiscountValidation.Invalid(R.string.manual_discount_error_reason_too_long)
    }
    val trimmedValue = rawValue.trim()
    if (trimmedValue.isEmpty()) {
        return ManualDiscountValidation.Invalid(R.string.manual_discount_error_value_required)
    }
    if (!trimmedValue.all { it in '0'..'9' }) {
        return ManualDiscountValidation.Invalid(
            if (kind == ManualDiscountKind.PERCENT) {
                R.string.manual_discount_error_percent_format
            } else {
                R.string.manual_discount_error_fixed_format
            },
        )
    }
    val parsed = trimmedValue.toLongOrNull()
    if (parsed == null || parsed <= 0L) {
        return ManualDiscountValidation.Invalid(
            if (kind == ManualDiscountKind.PERCENT) {
                R.string.manual_discount_error_percent_range
            } else {
                R.string.manual_discount_error_fixed_positive
            },
        )
    }
    if (kind == ManualDiscountKind.PERCENT && parsed > 100L) {
        return ManualDiscountValidation.Invalid(R.string.manual_discount_error_percent_range)
    }
    return ManualDiscountValidation.Valid(value = parsed, reason = trimmedReason)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*ManualDiscountsTest" --tests "*DiscountsTest" --tests "*SelectionTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Selection.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/ManualDiscounts.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Discounts.kt apps/android/app/src/main/res/values/strings.xml apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/ManualDiscountsTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/DiscountsTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/SelectionTest.kt
git commit -m "feat(android): add pure manual discount and order note rules and fix draft merge matching"
```

---

### Task 3: `SaleStore.setOrderNote` & App-Scoped `ManualDiscountController`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ManualDiscountController.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/discount/ManualDiscountControllerTest.kt`

**Interfaces:**
- Consumes: `PosApi` discount & order-note methods, `SaleStore.command`, `SaleStore.applySession`, `SaleStore.showNotice`, `SaleStore.dismissNotice`, `ManualDiscounts.kt` helpers.
- Produces:
  - `SaleStore.setOrderNote(note: String): Result<ServiceSession>`
  - `ManualDiscountTarget` (`DraftItem`, `DraftBill`, `CommittedItem`, `CheckBill`)
  - `PendingZeroDiscountConfirm(target, kind, value, reason, discountAmountVnd)`
  - `ManualDiscountUiState(mutating, pendingZeroConfirm, zeroConfirmErrorRes)`
  - `ManualDiscountOutcome` (`Applied`, `NeedsZeroConfirm`, `Failed`)
  - `ManualDiscountController(store, newId, scope)` with `state: StateFlow<ManualDiscountUiState>`, `applyDiscount(...)`, `confirmZeroDiscount()`, `dismissZeroConfirm()`, `removeDiscount(target)`, `reset()`.

- [ ] **Step 1: Write failing tests in `SaleStoreTest.kt` and `ManualDiscountControllerTest.kt`**

Add tests to `SaleStoreTest.kt`:
1. `setOrderNote` trims input, calls `api.setOrderNote`, updates `state.value.session.orderNote`, and clears retryable `request_id` on success.
2. `setOrderNote` reuses the same `request_id` when retrying the same `(sessionId, note)` after a network failure, and does **not** set `SaleState.notice` on failure (returns `Result.failure`).
3. `addItem` with `quantity = 2` when an identical draft line carrying `manualDiscount != null` already exists targets the new undiscounted line with `quantity = 2` (NOT `prevQty + 2`).

Create `ManualDiscountControllerTest.kt` testing:
1. `applyDiscount` succeeds for all 4 targets (`DraftItem`, `DraftBill`, `CommittedItem`, `CheckBill`) and applies updated `ServiceSession`.
2. `applyDiscount` on `CheckBill` / `CommittedItem` receiving `409 DISCOUNT_ZERO_UNCONFIRMED` returns `NeedsZeroConfirm(discountAmountVnd)` and sets `state.pendingZeroConfirm`.
3. `confirmZeroDiscount()` sends `confirmZero = true` with a **fresh** `request_id` distinct from the unconfirmed attempt, clears `pendingZeroConfirm`, and updates `SaleStore`.
4. `confirmZeroDiscount()` on transient `IOException` / `isOutcomeUnknown` keeps `pendingZeroConfirm` and sets `zeroConfirmErrorRes`, and retrying `confirmZeroDiscount()` reuses the **same** confirmed `request_id`.
5. `confirmZeroDiscount()` on definitive `409 CHECK_DISCOUNTS_LOCKED` clears `pendingZeroConfirm` and calls `store.showNotice(R.string.error_check_discounts_locked)`.
6. `dismissZeroConfirm()` clears `pendingZeroConfirm` and `zeroConfirmErrorRes`.
7. `removeDiscount` calls the matching `DELETE` endpoint for all 4 targets and updates `SaleStore`.
8. Single-flight guard rejects overlapping calls cleanly; session switch and `reset()` clear `pendingZeroConfirm`, `zeroConfirmErrorRes`, and retryable IDs.

- [ ] **Step 2: Run unit tests to verify they fail**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*SaleStoreTest" --tests "*ManualDiscountControllerTest"`
Expected: FAIL.

- [ ] **Step 3: Implement `SaleStore.setOrderNote` and `ManualDiscountController.kt`**

1. In `SaleStore.kt`:
- Add volatile fields `pendingOrderNoteSessionId`, `pendingOrderNoteValue`, `pendingOrderNoteRequestId` and clear them in `clearPendingOrderIds()` and `clearPendingOrderIdsFor(sessionId)`.
- Implement `setOrderNote`:
```kotlin
    suspend fun setOrderNote(note: String): Result<ServiceSession> {
        val sessionId = currentActiveSessionId()
            ?: return Result.failure(IllegalStateException("No active session"))
        val trimmed = note.trim()
        val outcome = runCommandWithEpoch { client, epochAtStart ->
            val reqId = pendingOrderNoteRequestId?.takeIf {
                pendingOrderNoteSessionId == sessionId && pendingOrderNoteValue == trimmed
            } ?: newId().also {
                pendingOrderNoteSessionId = sessionId
                pendingOrderNoteValue = trimmed
                pendingOrderNoteRequestId = it
            }
            val updated = client.setOrderNote(sessionId, trimmed, reqId)
            if (epoch.get() == epochAtStart) {
                pendingOrderNoteSessionId = null
                pendingOrderNoteValue = null
                pendingOrderNoteRequestId = null
                applyActiveIfMatches(sessionId, updated, epochAtStart)
            }
            updated
        } ?: return Result.failure(IllegalStateException("Another command is already running"))
        val (result, epochAtStart) = outcome
        if (epoch.get() != epochAtStart) {
            return Result.failure(CancellationException("Session reset"))
        }
        return result
    }
```

2. Create `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ManualDiscountController.kt`:
- Use `inFlight = AtomicBoolean(false)`, `stateLock = Any()`, `RetryableRequestId(newId)` for `applyIds` and `removeIds`, and `scope.launch(start = CoroutineStart.UNDISPATCHED) { store.state.collect(::onSaleStateChanged) }`.
- Follow Spec §5.2 verbatim:
  - `applyDiscount` runs inside `scope.launch` + `job.join()` so caller cancellation never aborts an in-flight HTTP write.
  - On `PosApiException` with `code == CODE_DISCOUNT_ZERO_UNCONFIRMED` for `CheckBill` or `CommittedItem`: compute `targetCheck`, compute `zeroConfirmDiscountAmountVnd(session, targetCheck)`, clear `applyIds` under `stateLock`, store `PendingZeroDiscountConfirm` if still on `target.sessionId`, return `ManualDiscountOutcome.NeedsZeroConfirm`.
  - `confirmZeroDiscount()` uses fingerprint `"$target|${kind.wireValue}|$value|$reason|true"` so the confirmed `request_id` is always fresh relative to the `"|false"` attempt and preserved across network retries.
  - Check `isTransientError(error) = (error is PosApiException && error.isOutcomeUnknown) || error is IOException`: on transient error keep `pendingZeroConfirm` + `applyIds` and set `zeroConfirmErrorRes = messageRes(error)`; on definitive error clear `pendingZeroConfirm` + `zeroConfirmErrorRes` + `applyIds` and call `store.showNotice(messageRes(error))`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*SaleStoreTest" --tests "*ManualDiscountControllerTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ManualDiscountController.kt apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/discount/ManualDiscountControllerTest.kt
git commit -m "feat(android): add SaleStore.setOrderNote and app-scoped ManualDiscountController"
```

---

### Task 4: Zero-Bill Confirmation & `DRAFT_DISCOUNT_CONFLICT` in `CheckoutController` & `DineInController`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CheckoutIds.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/CheckoutController.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/DineInController.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CheckoutIdsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/checkout/CheckoutControllerTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/dinein/DineInControllerTest.kt`

**Interfaces:**
- Consumes: `PosApi.commit(sessionId, requestId, confirmZero)`, `zeroConfirmDiscountAmountVnd`.
- Produces:
  - `CheckoutIds.resetCommitId()`
  - `CheckoutState.Collecting.pendingZeroConfirmVnd: Long? = null`
  - `CheckoutController.confirmZeroCommit()`, `CheckoutController.dismissZeroCommit()`
  - `"DRAFT_DISCOUNT_CONFLICT"` in `CheckoutController.COMMIT_FAILURE_CODES`
  - `DineInUiState.pendingZeroConfirmVnd: Long? = null`
  - `DineInController.confirmZeroSend(): Boolean`, `DineInController.dismissZeroSend()`

- [ ] **Step 1: Write failing tests in `CheckoutIdsTest.kt`, `CheckoutControllerTest.kt`, and `DineInControllerTest.kt`**

1. `CheckoutIdsTest`: `resetCommitId()` mints a new commit id while leaving `submitId` untouched.
2. `CheckoutControllerTest`:
   - Takeaway cash confirm hitting `409 DISCOUNT_ZERO_UNCONFIRMED` sets `Collecting.pendingZeroConfirmVnd = 70_000L` (from draft estimate), keeps dialog open with `working = false, message = null`. Calling `confirmZeroCommit()` mints a **new** commit `request_id`, calls `commit(..., confirmZero = true)`, transitions to `Paid(appliedVnd = 0L, changeVnd = 0L, submit = SENT)`, and submits to bar.
   - Takeaway `prepareQr()` hitting `409 DISCOUNT_ZERO_UNCONFIRMED` sets `pendingZeroConfirmVnd`, and `confirmZeroCommit()` settles at 0₫ (`method = MANUAL_QR, appliedVnd = 0L`) and submits without requiring QR scan.
   - `dismissZeroCommit()` clears `pendingZeroConfirmVnd`.
   - `409 DRAFT_DISCOUNT_CONFLICT` during cash confirm or `prepareQr()` closes `PaymentDialog` and surfaces `R.string.error_draft_discount_conflict` in `SaleStore.state.notice`.
3. `DineInControllerTest`:
   - `sendToBar()` hitting `409 DISCOUNT_ZERO_UNCONFIRMED` on commit sets `DineInUiState.pendingZeroConfirmVnd` without setting `sendError` or `SaleStore.notice`. Calling `confirmZeroSend()` mints a **new** commit `request_id`, calls `commit(..., confirmZero = true)`, then calls `submit(...)` and returns `true`.
   - `dismissZeroSend()` clears `pendingZeroConfirmVnd`.
   - Switching session clears `pendingZeroConfirmVnd`.
   - `409 DRAFT_DISCOUNT_CONFLICT` during `sendToBar()` clears commit id and surfaces `R.string.error_draft_discount_conflict` in `SaleStore.state.notice` (not `sendError`).

- [ ] **Step 2: Run unit tests to verify they fail**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*CheckoutIdsTest" --tests "*CheckoutControllerTest" --tests "*DineInControllerTest"`
Expected: FAIL.

- [ ] **Step 3: Implement updates in `CheckoutIds.kt`, `CheckoutController.kt`, and `DineInController.kt`**

1. In `CheckoutIds.kt`, add:
```kotlin
    fun resetCommitId() {
        commit = null
    }
```

2. In `CheckoutController.kt`:
- Add `val pendingZeroConfirmVnd: Long? = null` to `CheckoutState.Collecting`.
- Add private `sealed interface PendingZeroMode { data class Cash(val tenderedVnd: Long) : PendingZeroMode; data object PrepareQr : PendingZeroMode }` and `@Volatile private var pendingZeroMode: PendingZeroMode? = null`. Clear `pendingZeroMode = null` in `clearTransientState()`.
- Guard `selectMethod`, `setTender`, `close`, `nextCustomer`, `prepareQr`, and `confirm` against `current.pendingZeroConfirmVnd != null`.
- In `onSaleStateChanged`, when `totalChanged` on takeaway, also clear `pendingZeroMode = null` and `pendingZeroConfirmVnd = null`.
- Pass `confirmZero: Boolean = false` into `executePrepareQr` and `executeConfirmCash`.
- On `commit` error: if `error is PosApiException && error.code == CODE_DISCOUNT_ZERO_UNCONFIRMED && !confirmZero`, compute `discountAmountVnd = zeroConfirmDiscountAmountVnd(session)`, record `pendingZeroMode`, and set `_state.value = initial.copy(working = false, pendingZeroConfirmVnd = discountAmountVnd, message = null)` before returning.
- Add `suspend fun confirmZeroCommit()` (acquires `inFlight`, calls `ids.resetCommitId()`, clears `pendingZeroMode` & `pendingZeroConfirmVnd`, invokes `executeConfirmCash` or `executePrepareQr` with `confirmZero = true`) and `fun dismissZeroCommit()`.
- Add `"DRAFT_DISCOUNT_CONFLICT"` to `COMMIT_FAILURE_CODES`.

3. In `DineInController.kt`:
- Add `val pendingZeroConfirmVnd: Long? = null` to `DineInUiState`.
- Refactor `sendToBar()` to delegate to private `executeSendToBar(confirmZero: Boolean): Boolean`:
  - If `confirmZero`, clear `ids = commitDone(ids)` under `stateLock` before `obtainCommitId(sessionId)` so a fresh `request_id` is minted.
  - Pass `confirmZero` to `api.commit(sessionId, reqId, confirmZero)`.
  - On commit error: if `error is PosApiException && error.code == CODE_DISCOUNT_ZERO_UNCONFIRMED && !confirmZero`, clear `ids = commitDone(ids)` under `stateLock`, and if `isCurrentSession(sessionId)` set `_state.update { it.copy(pendingZeroConfirmVnd = zeroConfirmDiscountAmountVnd(session)) }` and return without error banner.
- Add `suspend fun confirmZeroSend(): Boolean` (clears `pendingZeroConfirmVnd` and calls `executeSendToBar(confirmZero = true)`) and `fun dismissZeroSend()`.
- Clear `pendingZeroConfirmVnd = null` in `onSaleStateChanged` and `reset()`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "*CheckoutIdsTest" --tests "*CheckoutControllerTest" --tests "*DineInControllerTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CheckoutIds.kt apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/CheckoutController.kt apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/DineInController.kt apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CheckoutIdsTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/checkout/CheckoutControllerTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/dinein/DineInControllerTest.kt
git commit -m "feat(android): handle zero-bill confirmation and draft discount conflict in checkout and dine-in controllers"
```

---

### Task 5: Discount & Order Note Dialogs + `OrderPanel`, `DineInPanel` (`cb19a7a6` Parity), and `CompletedSaleDialog` UI

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ManualDiscountDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ZeroDiscountConfirmDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteRow.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInPanel.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/CompletedSaleDialog.kt`
- Modify: `apps/android/app/src/main/res/values/strings.xml`

**Interfaces:**
- Consumes: `ManualDiscounts.kt`, `Discounts.kt`, `PosModalDialog`, `PosInTreeDialog`, `PosDialogHeader`, `PosDialogFooter`, `PosOutlinedTextField`, `PosChoiceTile`, `PosPrimaryButton`, `PosNoticeBanner`, `PosSummaryRow`.
- Produces:
  - `ManualDiscountDialog(scope, current, busy, errorRes, onSubmit, onRemove, onDismiss)`
  - `ZeroDiscountConfirmDialog(discountAmountVnd, busy, errorRes, onConfirm, onDismiss)`
  - `OrderNoteRow(note, enabled, onEditClick, modifier)`
  - `OrderNoteDialog(initialNote, busy, errorRes, onSave, onDismiss)`
  - `StrandedDraftDiscountRow(discount, enabled, onRemove, modifier)` (in `OrderPanel.kt`, `internal`)
  - Extended `OrderPanel` and `DineInPanel` parameters (all new callbacks defaulted to `{}` so callers compile smoothly while Task 6 wires `SalesScreen`/`OpenPosApp`):
    - `onEditOrderNoteClick: () -> Unit = {}`
    - `onEditDraftItemDiscount: (DraftItem) -> Unit = {}`
    - `onRemoveDraftItemDiscount: (DraftItem) -> Unit = {}`
    - `onEditCommittedItemDiscount: (committedItemId: String, current: ManualDiscount?) -> Unit = { _, _ -> }`
    - `onRemoveCommittedItemDiscount: (committedItemId: String) -> Unit = {}`
    - `onEditBillDiscount: () -> Unit = {}`
    - `onRemoveBillDiscount: () -> Unit = {}`
    - `onRemoveStrandedDraftDiscount: () -> Unit = {}`
    - `discountBusy: Boolean = false`

- [ ] **Step 1: Add Part 3B UI strings to `res/values/strings.xml` and remove replaced `sales_line_discount`**

Remove `<string name="sales_line_discount">Giảm %1$s</string>` (no longer used once `DraftOrderLineRow` splits promo and manual discount rows) and add:

```xml
    <string name="manual_discount_title_item">Giảm tay</string>
    <string name="manual_discount_title_bill">Chiết khấu đơn</string>
    <string name="manual_discount_kind_percent">%</string>
    <string name="manual_discount_kind_fixed">đ</string>
    <string name="manual_discount_percent_chip">%1$d%%</string>
    <string name="manual_discount_value_label_percent">Phần trăm giảm (1–100%)</string>
    <string name="manual_discount_value_label_fixed">Số tiền giảm (VNĐ)</string>
    <string name="manual_discount_value_placeholder_percent">Ví dụ: 20</string>
    <string name="manual_discount_value_placeholder_fixed">Ví dụ: 15000</string>
    <string name="manual_discount_reason_label">Lý do giảm giá (bắt buộc)</string>
    <string name="manual_discount_reason_placeholder">Ví dụ: Bạn chủ quán, khách quen…</string>
    <string name="manual_discount_close">Đóng</string>
    <string name="manual_discount_apply">Áp dụng</string>
    <string name="manual_discount_saving">Đang lưu…</string>
    <string name="manual_discount_remove">Bỏ giảm giá</string>
    <string name="manual_discount_action_add">+ Giảm giá</string>
    <string name="manual_discount_action_edit">Sửa</string>
    <string name="manual_discount_action_remove">Bỏ</string>
    <string name="manual_discount_item_summary">Giảm tay %1$s</string>
    <string name="manual_discount_bill_summary">Chiết khấu đơn %1$s</string>
    <string name="manual_discount_stranded_label">Chiết khấu đơn (món chưa gửi) %1$s</string>
    <string name="zero_discount_title">Xác nhận giảm giá về 0đ</string>
    <string name="zero_discount_body">Hóa đơn sẽ được giảm %1$s. Số tiền còn phải thanh toán: %2$s.</string>
    <string name="zero_discount_irreversible">Sau khi tất toán ở mức 0đ, hóa đơn không thể mở lại.</string>
    <string name="zero_discount_cancel">Hủy</string>
    <string name="zero_discount_confirm">Xác nhận</string>
    <string name="zero_discount_working">Đang xử lý…</string>
    <string name="order_note_title">Ghi chú đơn</string>
    <string name="order_note_add">+ Thêm</string>
    <string name="order_note_edit">Sửa</string>
    <string name="order_note_placeholder">Nhập ghi chú cho toàn đơn (để trống để xóa)…</string>
    <string name="order_note_cancel">Hủy</string>
    <string name="order_note_save">Lưu</string>
    <string name="order_note_clear">Xóa ghi chú</string>
    <string name="sales_subtotal_label">Tạm tính</string>
    <string name="sales_expected_total_label">Dự kiến phải trả</string>
    <string name="sales_payable_label">Phải trả</string>
    <string name="sales_paid_label">Đã thu</string>
    <string name="sales_change_label">Tiền thối</string>
```

- [ ] **Step 2: Create `ManualDiscountDialog.kt` and `ZeroDiscountConfirmDialog.kt`**

1. `ManualDiscountDialog.kt` (`PosModalDialog`, `maxWidth = 440.dp`):
   - `PosDialogHeader` with title `manual_discount_title_bill` or `manual_discount_title_item`, `closeEnabled = !busy`.
   - 2-column `PosChoiceTile` row for `%` and `đ` (`minHeight = PosSpacing.touchTarget`, `Role.RadioButton`).
   - When `kind == ManualDiscountKind.PERCENT`: 4-column `Row` of `PosChoiceTile` (`QUICK_PERCENT_PRESETS`: `10%`, `20%`, `50%`, `100%`, `minHeight = PosSpacing.touchTarget`), selecting fills `rawValue = preset.toString()` and sets `touched = true`.
   - `PosOutlinedTextField` for value (`KeyboardType.Number`, `monoTitleMedium` text style).
   - `PosOutlinedTextField` for reason (`singleLine = false`, `minLines` via height or default multi-line, code-point counter row `"${reason.codePointCount(0, reason.length)}/200"` using `R.string.picker_note_counter` styled in `error` when `> 200`).
   - Inline validation error text when `touched && validation is Invalid`; `PosNoticeBanner(tone = PosNoticeTone.Error)` when `errorRes != null`.
   - Footer: `OutlinedButton` ("Đóng") + `PosPrimaryButton` ("Áp dụng", `loading = busy`, enabled when `validation is Valid && !busy`); when `current != null`, full-width destructive `OutlinedButton` ("Bỏ giảm giá", `minHeight = PosSpacing.touchTarget`).
   - Make body `verticalScroll(rememberScrollState())` inside `Modifier.weight(1f, fill = false)` so small 800dp screens with IME open stay scrollable!

2. `ZeroDiscountConfirmDialog.kt` (`PosModalDialog`, `maxWidth = 440.dp`, `dismissOnBackPress = !busy`, `dismissOnClickOutside = !busy`):
   - Header row with warning icon (`R.drawable.ic_warning`) inside `PosTheme.status.warningContainer` box + `R.string.zero_discount_title`.
   - Body with `stringResource(R.string.zero_discount_body, formatVnd(discountAmountVnd), formatVnd(0L))` and `stringResource(R.string.zero_discount_irreversible)` in `MaterialTheme.colorScheme.error`.
   - Optional `PosNoticeBanner(text = stringResource(errorRes), tone = PosNoticeTone.Error)` when `errorRes != null`.
   - 2-column footer: `OutlinedButton` ("Hủy", `enabled = !busy`) + `Button` ("Xác nhận" / "Đang xử lý…", `enabled = !busy`, `ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error, contentColor = MaterialTheme.colorScheme.onError)`, `heightIn(min = PosSpacing.touchTarget)`).

- [ ] **Step 3: Create `OrderNoteRow.kt` and `OrderNoteDialog.kt`**

1. `OrderNoteRow.kt`:
   - Compact `Surface` card (`MaterialTheme.shapes.small`, `BorderStroke(1.dp, ...)`): when `trimmed.isNotEmpty()` uses `PosTheme.status.warningContainer` / `onWarningContainer`; when empty uses `MaterialTheme.colorScheme.surfaceContainerLow` / `outlineVariant`.
   - Left column (`Modifier.weight(1f)`): label `R.string.order_note_title` + optional note text (`maxLines = 3`, `TextOverflow.Ellipsis`).
   - Trailing `TextButton` (`heightIn(min = PosSpacing.touchTarget)`): `R.string.order_note_edit` ("Sửa") or `R.string.order_note_add` ("+ Thêm").

2. `OrderNoteDialog.kt` (`PosModalDialog`, `maxWidth = 440.dp`, `dismissOnBackPress = !busy`, `dismissOnClickOutside = !busy`):
   - `PosDialogHeader` (`R.string.order_note_title`), scrollable body with `PosOutlinedTextField` (`singleLine = false`), live code-point counter (`R.string.picker_note_counter`), inline validation error when `> 200`, `PosNoticeBanner(Error)` when `errorRes != null`.
   - Footer: `OutlinedButton` ("Hủy") + `PosPrimaryButton` ("Lưu", enabled when `validation is Valid && !busy`, `loading = busy`). When `initialNote.trim().isNotEmpty()`, add a secondary destructive `TextButton`/`OutlinedButton` ("Xóa ghi chú", `heightIn(min = PosSpacing.touchTarget)`) that calls `onSave("")`.

- [ ] **Step 4: Update `OrderPanel.kt`, `DineInPanel.kt`, and `CompletedSaleDialog.kt`**

1. **`OrderPanel.kt`:**
   - Add `internal fun StrandedDraftDiscountRow(discount: ManualDiscount, enabled: Boolean, onRemove: () -> Unit, modifier: Modifier = Modifier)` showing `R.string.manual_discount_stranded_label` + 48dp destructive `"Bỏ"` `TextButton`.
   - Add `internal fun BillDiscountControlRow(current: ManualDiscount?, enabled: Boolean, onEdit: () -> Unit, onRemove: () -> Unit, modifier: Modifier = Modifier)` shared by Takeaway `OrderPanel` and `DineInPanel` (zero duplication!).
   - Add `internal fun DiscountDisplayRows(lines: List<DiscountDisplayLine>)` rendering each `DiscountDisplayLine` via `PosSummaryRow` (`PosTheme.status.onSuccessContainer` for discounts, `onSurfaceVariant` for adjustments).
   - Update `DraftOrderLineRow`:
     - Use `isEstimateFreshForLine(line, estimateItem)` to extract `promoDiscountVnd` and `manualDiscountVnd`.
     - When `promoDiscountVnd + manualDiscountVnd > 0L`, render struck-through `fallbackTotal` (`TextDecoration.LineThrough`, `onSurfaceVariant`) beside/above `lineNetPrice`.
     - Render promo row (`R.string.sales_discount_item_auto` + `-${formatVnd(promoDiscountVnd)}`) if `promoDiscountVnd > 0L`.
     - Render manual discount row: if `line.manualDiscount != null`, show `manual_discount_item_summary`, optional `-${formatVnd(manualDiscountVnd)}`, and 48dp `Sửa` / `Bỏ` `TextButton`s; else if `canEditDiscount && warning?.mustRemove != true`, show `manual_discount_title_item` + 48dp `+ Giảm giá` `TextButton`.
   - Update `AllocationLineRow`:
     - Add optional parameters `check: Check? = null`, `canEditDiscount: Boolean = false`, `onEditDiscount: () -> Unit = {}`, `onRemoveDiscount: () -> Unit = {}`.
     - Compute `lineDiscounts = if (check != null && allocation.id != null) itemDiscounts(check, allocation.id) else emptyList()` and `lineDiscountTotal = lineDiscounts.sumOf { it.amountVnd }`.
     - Show struck-through `allocation.amountVnd` + net `maxOf(0L, allocation.amountVnd - lineDiscountTotal)` when `lineDiscountTotal > 0L`, list `lineDiscounts`, and show `Giảm tay` controls when `canEditDiscount && allocation.committedItemId != null`.
   - Update `TakeawayOrderPanelContent`:
     - Insert `OrderNoteRow` as first `LazyColumn` item whenever `session != null` (`enabled = state.canSell && !discountBusy`).
     - Pass `check` and `canEditDiscount = !hasMultipleOpenChecks(session) && !isCheckDiscountsLocked(check) && state.canSell && !discountBusy` to `AllocationLineRow` in post-commit phases.
     - Update `OrderPanelFooter`:
       - In `DRAFTING`: render `Tạm tính` (`draftSubtotalVnd`), `StrandedDraftDiscountRow` (if any), `BillDiscountControlRow` (when `billTarget !is BillDiscountTarget.Locked && (draftItems.isNotEmpty() || billManualDiscount != null)`), server `estimate.discounts` rows, and `Dự kiến phải trả` / `Tổng cộng` (+ `Bill sau khi thêm món` when `checkChargeVnd != addedChargeVnd`).
       - In post-commit phases: render `BillDiscountControlRow` when `canEditCheckDiscounts`; when `deductions.isNotEmpty()` render `Tạm tính` + `DiscountDisplayRows(deductions)`; render `Phải trả` / `Còn phải thu` (or `Phải trả` / `Đã thu` / `Tiền thối` when settled).

2. **`DineInPanel.kt`:**
   - Include `discountBusy` in `busy = state.busy || dineInState.sending || dineInState.mutating || discountBusy`.
   - Insert `OrderNoteRow` as first item in `LazyColumn` (`enabled = canMutateDraft`).
   - Pass item manual discount callbacks to `DraftOrderLineRow` and `AllocationLineRow` (carrying each allocation's owning `check` via `liveChecks.flatMap { c -> c.allocations.filter { it.submitted && !it.withdrawn }.map { c to it } }`).
   - Update `DraftEstimateSummary` to show `Tạm tính` (`estimate.draftSubtotalVnd`), server `discounts`, `Dự kiến phải trả` (`estimate.addedChargeVnd`), and `Bill sau khi thêm món` (`estimate.checkChargeVnd` when `!= addedChargeVnd`).
   - Update footer with `StrandedDraftDiscountRow`, `BillDiscountControlRow`, `summaryDeductions(liveChecks)`, and **`cb19a7a6` parity**:
     - `nothingBilledYet = draftItems.isNotEmpty() && baseChargeVnd == 0L && totalAppliedVnd == 0L`
     - When `hasAnyCheckDiscounts || deductions.isNotEmpty()`: `Tạm tính`, `DiscountDisplayRows(deductions)`, `Phải trả`, and `Còn phải thu` (when `totalAppliedVnd > 0L`).
     - Else when `nothingBilledYet`: `PosSummaryRow(label = stringResource(R.string.sales_expected_total_label), value = formatVnd(addedChargeVnd), valueColor = PosTheme.status.onSuccessContainer, ...)`.
     - Else when `liveChecks.isNotEmpty()`: `Còn phải thu` (`owedVnd`).

3. **`CompletedSaleDialog.kt`:**
   - If `!sale.orderNote.isNullOrBlank()`, render a `Surface(shape = MaterialTheme.shapes.small, color = MaterialTheme.colorScheme.surfaceContainerLowest)` displaying `stringResource(R.string.pending_order_note_label, sale.orderNote.trim())` below the total card.

- [ ] **Step 5: Compile & run debug unit tests + lint**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest :app:lintDebug`
Expected: PASS (note: newly created dialogs not yet referenced until Task 6 may be unused Kotlin classes, which is fine — verify zero compile errors and zero `UnusedResources` once Task 6 lands, or check compile now with `:app:compileDebugKotlin :app:testDebugUnitTest`).

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteRow.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInPanel.kt apps/android/app/src/main/java/com/laffy/openpos/feature/pending/CompletedSaleDialog.kt apps/android/app/src/main/res/values/strings.xml
git commit -m "feat(android): add manual discount, zero-confirm, order note UI and dine-in draft total parity"
```

---

### Task 6: App Wiring (`AppContainer`, `SalesScreen`, `PaymentDialog`, `OpenPosApp`), Docs & Full Verification Gates

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- Modify: `apps/android/AGENTS.md`
- Modify: `ROADMAP.md`

**Interfaces:**
- Consumes: `ManualDiscountController`, `ManualDiscountUiState`, `ManualDiscountTarget`, `ManualDiscountOutcome`, `SaleStore.setOrderNote`, `CheckoutController.confirmZeroCommit` / `dismissZeroCommit`, `DineInController.confirmZeroSend` / `dismissZeroSend`, `ManualDiscountDialog`, `ZeroDiscountConfirmDialog`, `OrderNoteDialog`.
- Produces: Complete end-to-end wired Part 3B experience and updated documentation (`apps/android/AGENTS.md`, `ROADMAP.md`).

- [ ] **Step 1: Wire `ManualDiscountController` in `AppContainer.kt`**

Add in `AppContainer`:
```kotlin
    val manualDiscountController: ManualDiscountController = ManualDiscountController(
        store = saleStore,
        newId = ::newRequestId,
        scope = scope,
    )
```
And inside `init` when `auth is AuthState.SignedOut`:
```kotlin
    manualDiscountController.reset()
```

- [ ] **Step 2: Update `SalesScreen.kt`**

1. Extend `SalesActions` with:
```kotlin
    val onSaveOrderNote: suspend (String) -> Result<ServiceSession> =
        { Result.failure(IllegalStateException("Not wired")) },
    val onApplyManualDiscount: suspend (
        target: ManualDiscountTarget,
        kind: ManualDiscountKind,
        value: Long,
        reason: String,
    ) -> ManualDiscountOutcome = { _, _, _, _ -> ManualDiscountOutcome.Failed(R.string.error_generic) },
    val onRemoveManualDiscount: suspend (ManualDiscountTarget) -> Result<ServiceSession> =
        { Result.failure(IllegalStateException("Not wired")) },
    val onConfirmZeroManualDiscount: () -> Unit = {},
    val onDismissZeroManualDiscount: () -> Unit = {},
    val onConfirmZeroSend: () -> Unit = {},
    val onDismissZeroSend: () -> Unit = {},
    val onShowNotice: (Int) -> Unit = {},
```
2. Pass `manualDiscountState: ManualDiscountUiState = ManualDiscountUiState()` into `SalesScreen`.
3. Add session-scoped dialog states (cleared in `LaunchedEffect(currentSessionId)`):
   - `discountDialogRequest: DiscountDialogRequest?` (`sessionId`, `target: ManualDiscountTarget`, `current: ManualDiscount?`) + `discountDialogErrorRes: Int?` + `discountDialogBusy: Boolean`.
   - `orderNoteDialogSessionId: String?` + `orderNoteErrorRes: Int?` + `orderNoteBusy: Boolean`.
4. Include `manualDiscountState.mutating` in `canPickFromMenu` and `dialogBusy`, and include active discount/order-note/zero-confirm dialogs in `overlayOpen` (for `clearAndSetSemantics`).
5. Wire `OrderPanel` callbacks:
   - `onEditOrderNoteClick`: opens `OrderNoteDialog` for `currentSessionId`.
   - `onEditDraftItemDiscount`: opens `ManualDiscountDialog` with `ManualDiscountTarget.DraftItem(id, line.id)` and `line.manualDiscount`.
   - `onRemoveDraftItemDiscount`: calls `onRemoveManualDiscount(DraftItem)`; on failure calls `actions.onShowNotice(messageRes(err))`.
   - `onEditCommittedItemDiscount`: opens `ManualDiscountDialog` with `ManualDiscountTarget.CommittedItem(id, committedItemId)` and `current`.
   - `onRemoveCommittedItemDiscount`: calls `onRemoveManualDiscount(CommittedItem)`; on failure calls `actions.onShowNotice(messageRes(err))`.
   - `onEditBillDiscount`: resolves `resolveBillDiscountTarget(session)`:
     - `CheckTarget(checkId, current)` → `ManualDiscountTarget.CheckBill(id, checkId)`
     - `DraftTarget(sessionId, current)` → `ManualDiscountTarget.DraftBill(sessionId)`
   - `onRemoveBillDiscount`: resolves `resolveBillDiscountTarget(session)` and calls `onRemoveManualDiscount(...)`.
   - `onRemoveStrandedDraftDiscount`: calls `onRemoveManualDiscount(ManualDiscountTarget.DraftBill(id))`.
6. Host the dialogs inside `SalesScreen`:
   - `ManualDiscountDialog`: on submit calls `actions.onApplyManualDiscount(...)` -> on `Applied` or `NeedsZeroConfirm` closes `ManualDiscountDialog`; on `Failed(res)` keeps dialog open with `discountDialogErrorRes = res`. On remove calls `actions.onRemoveManualDiscount(req.target)` -> on success closes; on failure sets `discountDialogErrorRes`.
   - `OrderNoteDialog`: on save calls `actions.onSaveOrderNote(note)` -> on success closes; on failure sets `orderNoteErrorRes = messageRes(error)`.
   - `ZeroDiscountConfirmDialog`:
     - When `manualDiscountState.pendingZeroConfirm != null`: shows with `discountAmountVnd = pending.discountAmountVnd`, `busy = manualDiscountState.mutating`, `errorRes = manualDiscountState.zeroConfirmErrorRes`, `onConfirm = actions.onConfirmZeroManualDiscount`, `onDismiss = actions.onDismissZeroManualDiscount`.
     - Else when `dineInState.pendingZeroConfirmVnd != null`: shows with `discountAmountVnd = dineInState.pendingZeroConfirmVnd`, `busy = dineInState.sending`, `errorRes = null`, `onConfirm = actions.onConfirmZeroSend`, `onDismiss = actions.onDismissZeroSend`.

- [ ] **Step 3: Update `PaymentDialog.kt` & `OpenPosApp.kt`**

1. In `PaymentDialog.kt`:
   - Update `canDismiss` for `CheckoutState.Collecting`: `!state.working && !state.outcomeUnknown && state.pendingZeroConfirmVnd == null`.
   - Update `editable` in `CollectingContent`: `!state.working && !state.outcomeUnknown && state.pendingZeroConfirmVnd == null`.

2. In `OpenPosApp.kt`:
   - Collect `manualDiscountState by container.manualDiscountController.state.collectAsStateWithLifecycle()`.
   - Wire new `SalesActions` callbacks (`onSaveOrderNote = container.saleStore::setOrderNote`, `onApplyManualDiscount = container.manualDiscountController::applyDiscount`, `onRemoveManualDiscount = container.manualDiscountController::removeDiscount`, `onConfirmZeroManualDiscount = { container.scope.launch { container.manualDiscountController.confirmZeroDiscount() } }`, `onDismissZeroManualDiscount = container.manualDiscountController::dismissZeroConfirm`, `onConfirmZeroSend = { container.scope.launch { container.dineInController.confirmZeroSend() } }`, `onDismissZeroSend = container.dineInController::dismissZeroSend`, `onShowNotice = container.saleStore::showNotice`).
   - Pass `manualDiscountState` into `SalesScreen`, and include `manualDiscountState.mutating` in `TablesScreen`'s `busy` prop.
   - Render `ZeroDiscountConfirmDialog` right after `PaymentDialog` when `isPaymentOpen && checkoutState is CheckoutState.Collecting && checkoutState.pendingZeroConfirmVnd != null` with `onConfirm = { container.scope.launch { container.checkoutController.confirmZeroCommit() } }` and `onDismiss = container.checkoutController::dismissZeroCommit`.

- [ ] **Step 4: Update `apps/android/AGENTS.md` and `ROADMAP.md`**

- In `apps/android/AGENTS.md`: document Part 3B in the summary and layout table (`feature/discount/`, `ManualDiscounts`, `Discounts`, `OrderNoteRow`/`OrderNoteDialog`, updated `Networking` list).
- In `ROADMAP.md`: update Part 3B row status to `Delivered (manual device UAT pending)` and link `[spec](docs/superpowers/specs/2026-12-29-android-pos-part-3b-manual-discount-order-note-design.md)`.

- [ ] **Step 5: Run all verification gates**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest :app:lintDebug :app:assembleRelease
```
Expected:
- `:app:testDebugUnitTest`: 100% PASS (0 failures, 0 errors, 0 skipped).
- `:app:lintDebug`: 0 errors, 0 `UnusedResources`, 0 new warnings.
- `:app:assembleRelease`: BUILD SUCCESSFUL (R8 minify + resource shrink + `lintVitalRelease` pass).

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt apps/android/AGENTS.md ROADMAP.md
git commit -m "feat(android): wire Part 3B manual discounts, order note, and zero-bill confirmation into app shell"
```
