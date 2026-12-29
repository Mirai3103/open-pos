# Android POS, Part 3C: Configurable Blind Shift Count, Live Shift Detail, and Guided Closing Reconciliation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver configurable `blind_shift_count` support, live two-column open-shift dashboard with full Shift Detail & read-only Completed Sale Detail dialogs, and guided closing reconciliation ("Điền bằng dự kiến" / "Điền theo dự kiến") in the native Android POS client (`apps/android`).

**Architecture:** Extend `StoreFeaturesStore` with fail-closed `blind_shift_count`, add `PosApi.shiftDetail` and `PosApi.completedSale` DTOs/clients, introduce a dedicated app-scoped `ShiftDetailStore` (preserving `ShiftStore`'s blind-count boundary), add pure Kotlin rules for guided reconciliation and shift formatting, and build the Compose Material 3 tablet UI (`OpenShiftView` 2-column mode, `ShiftDetailDialog` with 4 internal views, read-only `CompletedSaleDetailDialog`, and guided `CashCountDialog` / `QrObservationDialog`).

**Tech Stack:** Kotlin, Jetpack Compose, Material 3, Kotlinx Serialization, OkHttp, Coroutines/StateFlow, JUnit 4 + `kotlinx-coroutines-test` (`./gradlew.bat testDebugUnitTest assembleDebug`).

**Spec:** [`docs/superpowers/specs/2026-12-29-android-pos-part-3c-shift-detail-blind-count-design.md`](../specs/2026-12-29-android-pos-part-3c-shift-detail-blind-count-design.md)

## Global Constraints

- **Zero server changes:** Do not modify anything under `apps/server/`.
- **Zero new dependencies:** Do not add Gradle dependencies (`apps/android/gradle/libs.versions.toml` and `build.gradle.kts` stay untouched); use only existing libraries and tiny inline vector drawables if needed.
- **Fail-closed `blind_shift_count`:** `isBlindShiftCountEnabled(features)` returns `true` whenever `features == null`, key is absent, or value is `true`; returns `false` only when the server explicitly returns `"blind_shift_count": false`. Never call `GET /api/v1/reports/shifts/{id}/detail` or display shift monetary figures while `blind_shift_count` is `true` or loading.
- **`ShiftStore` invariant:** `ShiftStore` must never hold Opening Float, Expected Cash, Cash Movement totals, or revenue while `shift.state == "OPEN"`. All live detail state belongs in `ShiftDetailStore`.
- **Parity with web `/shift`:** Live two-column dashboard and **"Chi tiết ca"** appear only on `OPEN` shifts when `blind_shift_count == false`. `CLOSING` focuses on reconciliation + guided fill. No `"Xem danh sách ca"` button and no mutation/audit/print buttons in `CompletedSaleDetailDialog`.
- **Place label rule:** `TAKEAWAY` → `"Mang về"`; non-empty `tableNames` → joined `", "`; `DINE_IN` with empty `tableNames` → `"Tại chỗ"` (never `"—"`).
- **Money & typography:** All VND amounts are whole `Long` formatted with `formatVnd(...)` using `MaterialTheme.typography.mono*` styles; all interactive controls have `>= 48.dp` (`PosSpacing.touchTarget`) touch targets.
- **Gradle commands on Windows PowerShell:** Run Gradle from `apps/android` using `.\gradlew.bat ...`.

---

## File Map

- **Task 1 (Feature flag + API models & client):**
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt`
  - Modify: `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt`
  - Modify: `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt`
  - Modify: `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`
- **Task 2 (`ShiftDetailStore`):**
  - Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt`
  - Create: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftDetailStoreTest.kt`
- **Task 3 (Pure rules & formatters):**
  - Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliation.kt`
  - Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormatting.kt`
  - Create: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliationTest.kt`
  - Create: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormattingTest.kt`
- **Task 4 (Strings, icons, reusable sections, live 2-column `OpenShiftView`):**
  - Create: `apps/android/app/src/main/res/drawable/ic_arrow_back.xml`
  - Create: `apps/android/app/src/main/res/drawable/ic_chevron_right.xml`
  - Create: `apps/android/app/src/main/res/drawable/ic_refresh.xml`
  - Modify: `apps/android/app/src/main/res/values/strings.xml`
  - Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`
- **Task 5 (`ShiftDetailDialog` & `CompletedSaleDetailDialog`):**
  - Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt`
  - Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CompletedSaleDetailDialog.kt`
- **Task 6 (Guided closing reconciliation dialogs):**
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`
- **Task 7 (App wiring, `ROADMAP.md`, full verification):**
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
  - Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
  - Modify: `ROADMAP.md`

---

### Task 1: Store Feature `blind_shift_count` + API Models, `PosApi`, `PosApiClient`, `FakePosApi`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt`
- Modify: `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`

**Interfaces:**
- Consumes: existing `StoreFeaturesStore`, `ShiftStaffSummary`, `CompletedSale`, `CompletedSaleCheck`, `CheckDiscount`, `ChargeAdjustment`, `Payment`, `PaymentVoid`, `Refund`, `RefundCompletion`, `PosApi`, `PosApiClient.get(...)`.
- Produces:
  - `FEATURE_BLIND_SHIFT_COUNT = "blind_shift_count"`
  - `isBlindShiftCountEnabled(features: Map<String, Boolean>?): Boolean`
  - `StoreFeaturesState.blindShiftCountEnabled: Boolean`
  - `ShiftDetail`, `ShiftDetailHeader`, `ShiftDetailSalesSummary`, `ShiftDetailDrawer`, `ShiftPaymentMethodBreakdown`, `ShiftServiceModeBreakdown`, `ShiftCategoryBreakdown`, `ShiftCategoryItemRow`, `ShiftPromotionsSummary`, `ShiftPromotionRow`, `ShiftManualDiscountStaffRow`, `ShiftDetailCashMovement`, `ShiftDetailOrderRow`, `ShiftUnpaidSummary`, `ShiftUnpaidSessionRow`, `ShiftUnpaidItemRow`
  - Extended `CompletedSale`, `CompletedSaleCheck`, `ChargeAdjustment`, `PaymentVoid`, `RefundCompletion`, plus `PostSaleCorrection`, `PostSaleComp`
  - `PosApi.shiftDetail(shiftId: String): ShiftDetail`
  - `PosApi.completedSale(completedSaleId: String): CompletedSale`
  - `FakePosApi.onShiftDetail` and `FakePosApi.onCompletedSale`

- [ ] **Step 1: Write failing tests in `StoreFeaturesStoreTest.kt` and `PosApiClientTest.kt`**

Add to `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt`:

```kotlin
    @Test
    fun isBlindShiftCountEnabledFailsClosedUntilExplicitFalse() {
        assertTrue(isBlindShiftCountEnabled(null))
        assertTrue(isBlindShiftCountEnabled(emptyMap()))
        assertTrue(isBlindShiftCountEnabled(mapOf(FEATURE_KDS to false)))
        assertTrue(isBlindShiftCountEnabled(mapOf(FEATURE_BLIND_SHIFT_COUNT to true)))
        assertFalse(isBlindShiftCountEnabled(mapOf(FEATURE_BLIND_SHIFT_COUNT to false)))
    }

    @Test
    fun refreshUpdatesBlindShiftCountAndResetFailsClosed() = runTest {
        val api = FakePosApi()
        api.onFeatures = { mapOf(FEATURE_KDS to true, FEATURE_BLIND_SHIFT_COUNT to false) }
        val store = StoreFeaturesStore(api = { api })

        assertTrue(store.state.value.blindShiftCountEnabled)

        store.refresh()
        assertFalse(store.state.value.blindShiftCountEnabled)

        api.onFeatures = { mapOf(FEATURE_KDS to true, FEATURE_BLIND_SHIFT_COUNT to true) }
        store.refresh()
        assertTrue(store.state.value.blindShiftCountEnabled)

        api.onFeatures = { mapOf(FEATURE_KDS to true, FEATURE_BLIND_SHIFT_COUNT to false) }
        store.refresh()
        assertFalse(store.state.value.blindShiftCountEnabled)

        store.reset()
        assertTrue(store.state.value.blindShiftCountEnabled)
    }
```

Add to `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`:

```kotlin
    @Test
    fun shiftDetailGetsReportEndpointAndParsesFullPayload() {
        val captured = serveCapture(
            "/api/v1/reports/shifts/sh-1/detail",
            200,
            """
            {
              "success": true,
              "data": {
                "shift": {
                  "id": "sh-1",
                  "state": "OPEN",
                  "opened_at": "2026-12-29T08:00:00+07:00",
                  "closed_at": null,
                  "opener": {"id": "u-1", "display_name": "Lan", "login_code": "TH01"},
                  "closer": null,
                  "approver": null
                },
                "sales_summary": {
                  "completed_sales_count": 2,
                  "units_sold": 3,
                  "gross_sales_vnd": 120000,
                  "discount_vnd": 10000,
                  "comp_vnd": 0,
                  "prior_shift_comp_vnd": 5000,
                  "cancelled_vnd": 25000,
                  "refunded_vnd": 0,
                  "net_revenue_vnd": 110000,
                  "average_order_value_vnd": 55000,
                  "cancelled_units": 1,
                  "wasted_units": 0,
                  "remake_units": 0
                },
                "drawer": {
                  "opening_float_vnd": 1000000,
                  "pay_in_vnd": 200000,
                  "pay_out_vnd": 50000,
                  "cash_payment_vnd": 70000,
                  "cash_payment_void_vnd": 0,
                  "cash_refund_vnd": 0,
                  "expected_cash_vnd": 1220000,
                  "observed_cash_vnd": null,
                  "cash_difference_vnd": null,
                  "manual_qr_payment_vnd": 40000,
                  "manual_qr_payment_void_vnd": 0,
                  "expected_manual_qr_received_vnd": 40000,
                  "observed_manual_qr_received_vnd": null,
                  "manual_qr_received_difference_vnd": null,
                  "manual_qr_refund_vnd": 0,
                  "observed_manual_qr_refunded_vnd": null,
                  "manual_qr_refunded_difference_vnd": null
                },
                "payment_methods": [
                  {"method": "CASH", "received_vnd": 70000, "received_count": 1, "refunded_vnd": 0, "refunded_count": 0, "net_collected_vnd": 70000, "share_pct": 63.6},
                  {"method": "MANUAL_QR", "received_vnd": 40000, "received_count": 1, "refunded_vnd": 0, "refunded_count": 0, "net_collected_vnd": 40000, "share_pct": 36.4}
                ],
                "service_modes": [
                  {"service_mode": "DINE_IN", "sales_count": 1, "units_sold": 2, "net_revenue_vnd": 70000, "average_order_value_vnd": 70000, "share_pct": 63.6},
                  {"service_mode": "TAKEAWAY", "sales_count": 1, "units_sold": 1, "net_revenue_vnd": 40000, "average_order_value_vnd": 40000, "share_pct": 36.4}
                ],
                "categories": [
                  {
                    "category_name": "Cà phê",
                    "units_sold": 3,
                    "gross_revenue_vnd": 120000,
                    "discount_vnd": 10000,
                    "comp_vnd": 0,
                    "net_revenue_vnd": 110000,
                    "share_pct": 100.0,
                    "items": [
                      {"item_name": "Bạc xỉu", "units_sold": 2, "gross_revenue_vnd": 80000, "discount_vnd": 10000, "comp_vnd": 0, "net_revenue_vnd": 70000}
                    ]
                  }
                ],
                "promotions": {
                  "promotions": [
                    {"promotion_id": "p-1", "promotion_name": "Giờ vàng", "bill_count": 1, "discount_vnd": 5000}
                  ],
                  "no_promotion_sales_count": 1,
                  "no_promotion_net_revenue_vnd": 40000
                },
                "manual_discounts": [
                  {"staff_identity_id": "u-1", "display_name": "Lan", "bill_count": 1, "discount_vnd": 5000}
                ],
                "cash_movements": [
                  {
                    "id": "cm-1",
                    "occurred_at": "2026-12-29T09:00:00+07:00",
                    "method": "PAY_IN",
                    "amount_vnd": 200000,
                    "reason": "ADD_CHANGE_FUND",
                    "note": "Đổi tiền lẻ",
                    "initiated_by": {"id": "u-1", "display_name": "Lan", "login_code": "TH01"},
                    "approved_by": {"id": "u-2", "display_name": "Minh", "login_code": "QL01"}
                  }
                ],
                "orders": [
                  {
                    "completed_sale_id": "sale-1",
                    "service_session_id": "sess-1",
                    "service_number": "S00012",
                    "service_mode": "DINE_IN",
                    "table_names": ["Bàn 2"],
                    "net_total_vnd": 70000,
                    "post_sale_comp_vnd": 0,
                    "payment_methods": ["CASH"],
                    "completed_at": "2026-12-29T09:15:00+07:00"
                  }
                ],
                "unpaid": {
                  "sessions_count": 1,
                  "items_count": 2,
                  "unpaid_total_vnd": 65000,
                  "sessions": [
                    {
                      "service_session_id": "sess-9",
                      "service_number": "S00015",
                      "service_mode": "DINE_IN",
                      "table_names": ["Bàn 4"],
                      "opened_at": "2026-12-29T09:20:00+07:00",
                      "unpaid_total_vnd": 65000,
                      "items_count": 2,
                      "items": [
                        {"item_name": "Trà đào", "size_name": "L", "quantity": 2, "line_total_vnd": 65000}
                      ]
                    }
                  ]
                }
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val detail = runBlocking { client.shiftDetail("sh-1") }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/reports/shifts/sh-1/detail", captured[0].path)
        assertEquals("OPEN", detail.shift.state)
        assertEquals(1_220_000L, detail.drawer.expectedCashVnd)
        assertEquals(55_000L, detail.salesSummary.averageOrderValueVnd)
        assertEquals(5_000L, detail.salesSummary.priorShiftCompVnd)
        assertEquals(1, detail.categories.size)
        assertEquals("Bạc xỉu", detail.categories[0].items[0].itemName)
        assertEquals(1, detail.manualDiscounts.size)
        assertEquals("Lan", detail.manualDiscounts[0].displayName)
        assertEquals(1, detail.orders.size)
        assertEquals("sale-1", detail.orders[0].completedSaleId)
        assertEquals(1, detail.unpaid.sessionsCount)
        assertEquals("Trà đào", detail.unpaid.sessions[0].items[0].itemName)
    }

    @Test
    fun shiftDetailHandlesEmptyShiftAndNullAverageOrderValue() {
        serveCapture(
            "/api/v1/reports/shifts/sh-empty/detail",
            200,
            """
            {
              "success": true,
              "data": {
                "shift": {"id": "sh-empty", "state": "OPEN", "opened_at": "2026-12-29T08:00:00+07:00", "opener": {"id": "u-1", "display_name": "Lan", "login_code": "TH01"}},
                "sales_summary": {"completed_sales_count": 0, "net_revenue_vnd": 0, "average_order_value_vnd": null},
                "drawer": {"opening_float_vnd": 500000, "expected_cash_vnd": 500000},
                "payment_methods": [],
                "service_modes": [],
                "categories": [],
                "promotions": {"promotions": [], "no_promotion_sales_count": 0, "no_promotion_net_revenue_vnd": 0},
                "manual_discounts": [],
                "cash_movements": [],
                "orders": [],
                "unpaid": {"sessions_count": 0, "items_count": 0, "unpaid_total_vnd": 0, "sessions": []}
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val detail = runBlocking { client.shiftDetail("sh-empty") }

        assertNull(detail.salesSummary.averageOrderValueVnd)
        assertTrue(detail.orders.isEmpty())
        assertTrue(detail.manualDiscounts.isEmpty())
        assertTrue(detail.unpaid.sessions.isEmpty())
    }

    @Test
    fun completedSaleGetsReadOnlyDetailEndpointAndParsesCorrections() {
        val captured = serveCapture(
            "/api/v1/sales/completed-sales/sale-1",
            200,
            """
            {
              "success": true,
              "data": {
                "id": "sale-1",
                "state": "COMPLETED",
                "service_session_id": "sess-1",
                "service_number": "S00012",
                "service_mode": "TAKEAWAY",
                "order_note": "Ít đá toàn bộ",
                "table_names": [],
                "completed_by_display_name": "Lan",
                "completed_at": "2026-12-29T09:15:00+07:00",
                "checks": [
                  {
                    "id": "chk-1",
                    "state": "SETTLED",
                    "base_charge_vnd": 50000,
                    "discount_vnd": 5000,
                    "discounts": [
                      {"id": "d-1", "promotion_name": "Giảm tay: Khách quen", "scope": "BILL", "source": "MANUAL", "amount_vnd": 5000}
                    ],
                    "charge_vnd": 45000,
                    "charge_adjustments": [
                      {"id": "adj-1", "kind": "COMP", "scope": "LIVE", "amount_vnd": 0, "reason": "BARISTA_ERROR", "note": "Làm nhầm"}
                    ],
                    "allocations": [
                      {"id": "al-1", "name": "Cà phê sữa", "allocated_quantity": 1, "amount_vnd": 50000, "size_name": "M"}
                    ],
                    "payments": [
                      {"id": "pay-1", "method": "CASH", "applied_amount_vnd": 45000, "void": {"id": "v-1", "amount_vnd": 45000, "reason": "WRONG_METHOD", "note": "Nhập nhầm"}}
                    ],
                    "refunds": [
                      {"id": "ref-1", "amount_vnd": 10000, "method": "MANUAL_QR", "state": "COMPLETED", "reason": "POST_SALE_COMP", "completion": {"id": "rc-1", "transaction_reference": "TX123"}}
                    ]
                  }
                ],
                "post_sale_corrections": [
                  {
                    "adjustment": {"id": "adj-2", "kind": "COMP", "scope": "POST_SALE", "amount_vnd": 10000},
                    "comp": {"id": "cmp-1", "amount_vnd": 10000, "reason": "CUSTOMER_COMPLAINT", "note": "Đồ nguội", "occurred_at": "2026-12-29T09:30:00+07:00"},
                    "refunds": [],
                    "outstanding_refund_vnd": 10000
                  }
                ]
              }
            }
            """.trimIndent(),
        )
        val client = authenticatedClient()

        val sale = runBlocking { client.completedSale("sale-1") }

        assertEquals(1, captured.size)
        assertEquals("GET", captured[0].method)
        assertEquals("/api/v1/sales/completed-sales/sale-1", captured[0].path)
        assertEquals("Lan", sale.completedByName)
        assertEquals("Ít đá toàn bộ", sale.orderNote)
        assertEquals(1, sale.checks[0].discounts.size)
        assertEquals("Nhập nhầm", sale.checks[0].payments[0].void?.note)
        assertEquals("TX123", sale.checks[0].refunds[0].completion?.transactionReference)
        assertEquals(1, sale.postSaleCorrections.size)
        assertEquals(10_000L, sale.postSaleCorrections[0].outstandingRefundVnd)
    }
```

- [ ] **Step 2: Run tests to confirm compilation failure**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest --tests "com.laffy.openpos.core.features.StoreFeaturesStoreTest" --tests "com.laffy.openpos.core.network.PosApiClientTest"
```
Expected: FAIL with unresolved references (`FEATURE_BLIND_SHIFT_COUNT`, `isBlindShiftCountEnabled`, `shiftDetail`, `completedSale`).

- [ ] **Step 3: Implement `blind_shift_count` in `StoreFeaturesStore.kt`**

Edit `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`:

```kotlin
const val FEATURE_KDS = "kds"
const val FEATURE_BLIND_SHIFT_COUNT = "blind_shift_count"

/** Fail-closed: KDS is treated as enabled until the server explicitly returns `false`. */
fun isKdsEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_KDS) != false

/** Fail-closed: blind shift count stays ON until the server explicitly returns `false`. */
fun isBlindShiftCountEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_BLIND_SHIFT_COUNT) != false

data class StoreFeaturesState(
    val features: Map<String, Boolean>? = null,
    val loaded: Boolean = false,
) {
    val kdsEnabled: Boolean
        get() = isKdsEnabled(features)

    val blindShiftCountEnabled: Boolean
        get() = isBlindShiftCountEnabled(features)
}
```

- [ ] **Step 4: Add DTOs in `ApiModels.kt` and methods in `PosApi.kt`, `PosApiClient.kt`, `FakePosApi.kt`**

In `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`:

1. Extend `ChargeAdjustment`, `PaymentVoid`, `RefundCompletion`, `CompletedSale`, `CompletedSaleCheck` additively:

```kotlin
@Serializable
data class ChargeAdjustment(
    val id: String,
    val kind: String = "",
    val scope: String = "",
    @SerialName("charge_allocation_id") val chargeAllocationId: String? = null,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
    val note: String? = null,
)
```

```kotlin
@Serializable
data class PaymentVoid(
    val id: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
    val note: String? = null,
)
```

```kotlin
@Serializable
data class RefundCompletion(
    val id: String,
    @SerialName("completed_at") val completedAt: String? = null,
    @SerialName("transaction_reference") val transactionReference: String? = null,
)
```

```kotlin
@Serializable
data class PostSaleComp(
    val id: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
    val note: String? = null,
    @SerialName("occurred_at") val occurredAt: String? = null,
)

@Serializable
data class PostSaleCorrection(
    val adjustment: ChargeAdjustment,
    val comp: PostSaleComp,
    val refunds: List<Refund> = emptyList(),
    @SerialName("outstanding_refund_vnd") val outstandingRefundVnd: Long = 0,
)

@Serializable
data class CompletedSale(
    val id: String? = null,
    @SerialName("service_session_id") val serviceSessionId: String? = null,
    @SerialName("service_number") val serviceNumber: String? = null,
    @SerialName("service_mode") val serviceMode: String? = null,
    val state: String? = null,
    @SerialName("order_note") val orderNote: String? = null,
    @SerialName("service_session_opened_at") val serviceSessionOpenedAt: String? = null,
    @SerialName("completed_by_display_name") val completedByName: String? = null,
    @SerialName("completed_at") val completedAt: String? = null,
    val checks: List<CompletedSaleCheck> = emptyList(),
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
    @SerialName("post_sale_corrections") val postSaleCorrections: List<PostSaleCorrection> = emptyList(),
)

@Serializable
data class CompletedSaleCheck(
    val id: String,
    val state: String? = null,
    @SerialName("charge_vnd") val chargeVnd: Long = 0,
    @SerialName("base_charge_vnd") val baseChargeVnd: Long? = null,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    val discounts: List<CheckDiscount> = emptyList(),
    @SerialName("total_applied_vnd") val totalAppliedVnd: Long = 0,
    @SerialName("total_voided_vnd") val totalVoidedVnd: Long = 0,
    @SerialName("total_refunded_vnd") val totalRefundedVnd: Long = 0,
    @SerialName("effective_received_vnd") val effectiveReceivedVnd: Long = 0,
    @SerialName("balance_vnd") val balanceVnd: Long = 0,
    @SerialName("pending_refund_vnd") val pendingRefundVnd: Long = 0,
    val allocations: List<Allocation> = emptyList(),
    val payments: List<Payment> = emptyList(),
    @SerialName("charge_adjustments") val chargeAdjustments: List<ChargeAdjustment> = emptyList(),
    val refunds: List<Refund> = emptyList(),
)
```

2. Add the `ShiftDetail` family right below `ClosedShiftDetail` in `ApiModels.kt`:

```kotlin
@Serializable
data class ShiftDetailHeader(
    val id: String,
    val state: String,
    @SerialName("opened_at") val openedAt: String? = null,
    @SerialName("closed_at") val closedAt: String? = null,
    val opener: ShiftStaffSummary? = null,
    val closer: ShiftStaffSummary? = null,
    val approver: ShiftStaffSummary? = null,
)

@Serializable
data class ShiftDetailSalesSummary(
    @SerialName("completed_sales_count") val completedSalesCount: Long = 0,
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("gross_sales_vnd") val grossSalesVnd: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("comp_vnd") val compVnd: Long = 0,
    @SerialName("prior_shift_comp_vnd") val priorShiftCompVnd: Long = 0,
    @SerialName("cancelled_vnd") val cancelledVnd: Long = 0,
    @SerialName("refunded_vnd") val refundedVnd: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
    @SerialName("average_order_value_vnd") val averageOrderValueVnd: Long? = null,
    @SerialName("cancelled_units") val cancelledUnits: Long = 0,
    @SerialName("wasted_units") val wastedUnits: Long = 0,
    @SerialName("remake_units") val remakeUnits: Long = 0,
)

@Serializable
data class ShiftDetailDrawer(
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0,
    @SerialName("pay_in_vnd") val payInVnd: Long = 0,
    @SerialName("pay_out_vnd") val payOutVnd: Long = 0,
    @SerialName("cash_payment_vnd") val cashPaymentVnd: Long = 0,
    @SerialName("cash_payment_void_vnd") val cashPaymentVoidVnd: Long = 0,
    @SerialName("cash_refund_vnd") val cashRefundVnd: Long = 0,
    @SerialName("expected_cash_vnd") val expectedCashVnd: Long = 0,
    @SerialName("observed_cash_vnd") val observedCashVnd: Long? = null,
    @SerialName("cash_difference_vnd") val cashDifferenceVnd: Long? = null,
    @SerialName("manual_qr_payment_vnd") val manualQrPaymentVnd: Long = 0,
    @SerialName("manual_qr_payment_void_vnd") val manualQrPaymentVoidVnd: Long = 0,
    @SerialName("expected_manual_qr_received_vnd") val expectedManualQrReceivedVnd: Long = 0,
    @SerialName("observed_manual_qr_received_vnd") val observedManualQrReceivedVnd: Long? = null,
    @SerialName("manual_qr_received_difference_vnd") val manualQrReceivedDifferenceVnd: Long? = null,
    @SerialName("manual_qr_refund_vnd") val manualQrRefundVnd: Long = 0,
    @SerialName("observed_manual_qr_refunded_vnd") val observedManualQrRefundedVnd: Long? = null,
    @SerialName("manual_qr_refunded_difference_vnd") val manualQrRefundedDifferenceVnd: Long? = null,
)

@Serializable
data class ShiftPaymentMethodBreakdown(
    val method: String = "",
    @SerialName("received_vnd") val receivedVnd: Long = 0,
    @SerialName("received_count") val receivedCount: Long = 0,
    @SerialName("refunded_vnd") val refundedVnd: Long = 0,
    @SerialName("refunded_count") val refundedCount: Long = 0,
    @SerialName("net_collected_vnd") val netCollectedVnd: Long = 0,
    @SerialName("share_pct") val sharePct: Double? = null,
)

@Serializable
data class ShiftServiceModeBreakdown(
    @SerialName("service_mode") val serviceMode: String = "",
    @SerialName("sales_count") val salesCount: Long = 0,
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
    @SerialName("average_order_value_vnd") val averageOrderValueVnd: Long? = null,
    @SerialName("share_pct") val sharePct: Double? = null,
)

@Serializable
data class ShiftCategoryItemRow(
    @SerialName("item_name") val itemName: String = "",
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("gross_revenue_vnd") val grossRevenueVnd: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("comp_vnd") val compVnd: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
)

@Serializable
data class ShiftCategoryBreakdown(
    @SerialName("category_name") val categoryName: String = "",
    @SerialName("units_sold") val unitsSold: Long = 0,
    @SerialName("gross_revenue_vnd") val grossRevenueVnd: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
    @SerialName("comp_vnd") val compVnd: Long = 0,
    @SerialName("net_revenue_vnd") val netRevenueVnd: Long = 0,
    @SerialName("share_pct") val sharePct: Double? = null,
    val items: List<ShiftCategoryItemRow> = emptyList(),
)

@Serializable
data class ShiftPromotionRow(
    @SerialName("promotion_id") val promotionId: String = "",
    @SerialName("promotion_name") val promotionName: String = "",
    @SerialName("bill_count") val billCount: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
)

@Serializable
data class ShiftPromotionsSummary(
    val promotions: List<ShiftPromotionRow> = emptyList(),
    @SerialName("no_promotion_sales_count") val noPromotionSalesCount: Long = 0,
    @SerialName("no_promotion_net_revenue_vnd") val noPromotionNetRevenueVnd: Long = 0,
)

@Serializable
data class ShiftManualDiscountStaffRow(
    @SerialName("staff_identity_id") val staffIdentityId: String = "",
    @SerialName("display_name") val displayName: String = "",
    @SerialName("bill_count") val billCount: Long = 0,
    @SerialName("discount_vnd") val discountVnd: Long = 0,
)

@Serializable
data class ShiftDetailCashMovement(
    val id: String = "",
    @SerialName("occurred_at") val occurredAt: String? = null,
    val method: String = "",
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String = "",
    val note: String? = null,
    @SerialName("initiated_by") val initiatedBy: ShiftStaffSummary? = null,
    @SerialName("approved_by") val approvedBy: ShiftStaffSummary? = null,
)

@Serializable
data class ShiftDetailOrderRow(
    @SerialName("completed_sale_id") val completedSaleId: String = "",
    @SerialName("service_session_id") val serviceSessionId: String = "",
    @SerialName("service_number") val serviceNumber: String = "",
    @SerialName("service_mode") val serviceMode: String = "",
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
    @SerialName("net_total_vnd") val netTotalVnd: Long = 0,
    @SerialName("post_sale_comp_vnd") val postSaleCompVnd: Long = 0,
    @SerialName("payment_methods") val paymentMethods: List<String> = emptyList(),
    @SerialName("completed_at") val completedAt: String? = null,
)

@Serializable
data class ShiftUnpaidItemRow(
    @SerialName("item_name") val itemName: String = "",
    @SerialName("size_name") val sizeName: String? = null,
    val quantity: Long = 0,
    @SerialName("line_total_vnd") val lineTotalVnd: Long = 0,
)

@Serializable
data class ShiftUnpaidSessionRow(
    @SerialName("service_session_id") val serviceSessionId: String = "",
    @SerialName("service_number") val serviceNumber: String = "",
    @SerialName("service_mode") val serviceMode: String = "",
    @SerialName("table_names") val tableNames: List<String> = emptyList(),
    @SerialName("opened_at") val openedAt: String? = null,
    @SerialName("unpaid_total_vnd") val unpaidTotalVnd: Long = 0,
    @SerialName("items_count") val itemsCount: Long = 0,
    val items: List<ShiftUnpaidItemRow> = emptyList(),
)

@Serializable
data class ShiftUnpaidSummary(
    @SerialName("sessions_count") val sessionsCount: Long = 0,
    @SerialName("items_count") val itemsCount: Long = 0,
    @SerialName("unpaid_total_vnd") val unpaidTotalVnd: Long = 0,
    val sessions: List<ShiftUnpaidSessionRow> = emptyList(),
)

@Serializable
data class ShiftDetail(
    val shift: ShiftDetailHeader,
    @SerialName("sales_summary") val salesSummary: ShiftDetailSalesSummary = ShiftDetailSalesSummary(),
    val drawer: ShiftDetailDrawer = ShiftDetailDrawer(),
    @SerialName("payment_methods") val paymentMethods: List<ShiftPaymentMethodBreakdown> = emptyList(),
    @SerialName("service_modes") val serviceModes: List<ShiftServiceModeBreakdown> = emptyList(),
    val categories: List<ShiftCategoryBreakdown> = emptyList(),
    val promotions: ShiftPromotionsSummary = ShiftPromotionsSummary(),
    @SerialName("manual_discounts") val manualDiscounts: List<ShiftManualDiscountStaffRow> = emptyList(),
    @SerialName("cash_movements") val cashMovements: List<ShiftDetailCashMovement> = emptyList(),
    val orders: List<ShiftDetailOrderRow> = emptyList(),
    val unpaid: ShiftUnpaidSummary = ShiftUnpaidSummary(),
)
```

3. Add to `PosApi.kt`:

```kotlin
    suspend fun shiftDetail(shiftId: String): ShiftDetail
    suspend fun completedSale(completedSaleId: String): CompletedSale
```

4. Add to `PosApiClient.kt`:

```kotlin
    override suspend fun shiftDetail(shiftId: String): ShiftDetail = get(
        url = apiUrl("reports", "shifts", shiftId, "detail"),
        dataSerializer = ShiftDetail.serializer(),
    )

    override suspend fun completedSale(completedSaleId: String): CompletedSale = get(
        url = apiUrl("sales", "completed-sales", completedSaleId),
        dataSerializer = CompletedSale.serializer(),
    )
```

5. Add to `FakePosApi.kt` (import `ShiftDetail`, add handlers and overrides):

```kotlin
    var onShiftDetail: suspend (shiftId: String) -> ShiftDetail = { id ->
        unscripted("shiftDetail $id")
    }
    var onCompletedSale: suspend (completedSaleId: String) -> CompletedSale = { id ->
        unscripted("completedSale $id")
    }
```

```kotlin
    override suspend fun shiftDetail(shiftId: String): ShiftDetail {
        calls += "shiftDetail $shiftId"
        return onShiftDetail(shiftId)
    }

    override suspend fun completedSale(completedSaleId: String): CompletedSale {
        calls += "completedSale $completedSaleId"
        return onCompletedSale(completedSaleId)
    }
```

- [ ] **Step 5: Run tests to verify pass**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest --tests "com.laffy.openpos.core.features.StoreFeaturesStoreTest" --tests "com.laffy.openpos.core.network.PosApiClientTest"
```
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt
git commit -m "feat(android): add blind_shift_count feature flag and shift detail / completed sale API models"
```

---

### Task 2: `ShiftDetailStore` (Read-Only Projection Owner & Fail-Closed Lifecycle)

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftDetailStoreTest.kt`

**Interfaces:**
- Consumes: `PosApi.shiftDetail(shiftId)`, `PosApiException`, `messageRes(Throwable)`.
- Produces:
  - `ShiftDetailState(shiftId: String? = null, detail: ShiftDetail? = null, loading: Boolean = false, refreshing: Boolean = false, @StringRes errorRes: Int? = null)`
  - `ShiftDetailStore(api: () -> PosApi, onForbidden: suspend () -> Unit = {})`
    - `val state: StateFlow<ShiftDetailState>`
    - `suspend fun refresh(shiftId: String)`
    - `fun clear()`
    - `ShiftDetailStore.REFRESH_TOPICS: Set<String> = setOf("sales", "shift", "tables")`

- [ ] **Step 1: Write failing tests in `ShiftDetailStoreTest.kt`**

Create `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftDetailStoreTest.kt`:

```kotlin
package com.laffy.openpos.feature.shift

import com.laffy.openpos.R
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ShiftDetail
import com.laffy.openpos.core.network.ShiftDetailDrawer
import com.laffy.openpos.core.network.ShiftDetailHeader
import com.laffy.openpos.core.network.ShiftDetailSalesSummary
import com.laffy.openpos.testing.FakePosApi
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ShiftDetailStoreTest {
    private fun detail(shiftId: String, expectedCash: Long, netRevenue: Long = 0L) = ShiftDetail(
        shift = ShiftDetailHeader(id = shiftId, state = "OPEN"),
        salesSummary = ShiftDetailSalesSummary(netRevenueVnd = netRevenue),
        drawer = ShiftDetailDrawer(expectedCashVnd = expectedCash),
    )

    @Test
    fun refreshLoadsDetailAndBackgroundRefreshKeepsCachedDataOnError() = runTest {
        val api = FakePosApi()
        api.onShiftDetail = { id -> detail(id, expectedCash = 1_500_000L, netRevenue = 500_000L) }
        val store = ShiftDetailStore(api = { api })

        store.refresh("sh-1")

        assertEquals("sh-1", store.state.value.shiftId)
        assertEquals(1_500_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertNull(store.state.value.errorRes)

        api.onShiftDetail = { throw PosApiException(null, "NETWORK_ERROR", "offline") }
        store.refresh("sh-1")

        assertEquals(1_500_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertFalse(store.state.value.loading)
        assertFalse(store.state.value.refreshing)
        assertNotNull(store.state.value.errorRes)
    }

    @Test
    fun switchingShiftIdClearsPreviousShiftDetailBeforeLoadingNewOne() = runTest {
        val gate = CompletableDeferred<ShiftDetail>()
        val api = FakePosApi()
        api.onShiftDetail = { id ->
            if (id == "sh-1") detail(id, expectedCash = 1_000_000L) else gate.await()
        }
        val store = ShiftDetailStore(api = { api })

        store.refresh("sh-1")
        assertEquals("sh-1", store.state.value.detail?.shift?.id)

        val job = async { store.refresh("sh-2") }
        testScheduler.runCurrent()

        assertEquals("sh-2", store.state.value.shiftId)
        assertNull(store.state.value.detail)
        assertTrue(store.state.value.loading)

        gate.complete(detail("sh-2", expectedCash = 2_000_000L))
        job.await()

        assertEquals("sh-2", store.state.value.detail?.shift?.id)
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)
        assertFalse(store.state.value.loading)
    }

    @Test
    fun staleResponseIsDiscardedWhenSupersededOrCleared() = runTest {
        val firstGate = CompletableDeferred<ShiftDetail>()
        val secondGate = CompletableDeferred<ShiftDetail>()
        var call = 0
        val api = FakePosApi()
        api.onShiftDetail = {
            call += 1
            if (call == 1) firstGate.await() else secondGate.await()
        }
        val store = ShiftDetailStore(api = { api })

        val first = async { store.refresh("sh-1") }
        val second = async { store.refresh("sh-1") }
        testScheduler.runCurrent()

        secondGate.complete(detail("sh-1", expectedCash = 2_000_000L))
        second.await()
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        firstGate.complete(detail("sh-1", expectedCash = 1_000_000L))
        first.await()
        assertEquals(2_000_000L, store.state.value.detail?.drawer?.expectedCashVnd)

        store.clear()
        assertNull(store.state.value.shiftId)
        assertNull(store.state.value.detail)
        assertFalse(store.state.value.loading)
        assertNull(store.state.value.errorRes)
    }

    @Test
    fun clearDropsInFlightResultWhenBlindCountTurnsOnMidFetch() = runTest {
        val gate = CompletableDeferred<ShiftDetail>()
        val api = FakePosApi()
        api.onShiftDetail = { gate.await() }
        val store = ShiftDetailStore(api = { api })

        val job = async { store.refresh("sh-1") }
        testScheduler.runCurrent()

        store.clear()
        gate.complete(detail("sh-1", expectedCash = 9_999_000L))
        job.await()

        assertNull(store.state.value.detail)
        assertNull(store.state.value.shiftId)
        assertFalse(store.state.value.loading)
    }

    @Test
    fun forbidden403ClearsCachedDetailAndTriggersOnForbiddenCallback() = runTest {
        val api = FakePosApi()
        api.onShiftDetail = { id -> detail(id, expectedCash = 1_500_000L) }
        var forbiddenCalls = 0
        val store = ShiftDetailStore(
            api = { api },
            onForbidden = { forbiddenCalls += 1 },
        )

        store.refresh("sh-1")
        assertNotNull(store.state.value.detail)

        api.onShiftDetail = { throw PosApiException(403, "FORBIDDEN", "blind count active") }
        store.refresh("sh-1")

        assertNull(store.state.value.detail)
        assertNull(store.state.value.shiftId)
        assertNull(store.state.value.errorRes)
        assertEquals(1, forbiddenCalls)
    }

    @Test
    fun initialFailureSetsErrorResWithoutDetail() = runTest {
        val api = FakePosApi()
        api.onShiftDetail = { throw PosApiException(500, "INTERNAL_ERROR", "boom") }
        val store = ShiftDetailStore(api = { api })

        store.refresh("sh-1")

        assertNull(store.state.value.detail)
        assertEquals(R.string.error_generic, store.state.value.errorRes)
        assertFalse(store.state.value.loading)
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest --tests "com.laffy.openpos.feature.shift.ShiftDetailStoreTest"
```
Expected: FAIL with unresolved `ShiftDetailStore`.

- [ ] **Step 3: Implement `ShiftDetailStore.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt`:

```kotlin
package com.laffy.openpos.feature.shift

import androidx.annotation.StringRes
import com.laffy.openpos.core.error.messageRes
import com.laffy.openpos.core.network.PosApi
import com.laffy.openpos.core.network.PosApiException
import com.laffy.openpos.core.network.ShiftDetail
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.util.concurrent.atomic.AtomicLong

data class ShiftDetailState(
    val shiftId: String? = null,
    val detail: ShiftDetail? = null,
    val loading: Boolean = false,
    val refreshing: Boolean = false,
    @StringRes val errorRes: Int? = null,
)

/**
 * Single owner of the live `GET /api/v1/reports/shifts/{id}/detail` read projection
 * shown while a shift is `OPEN` and `blind_shift_count` is OFF.
 *
 * Kept separate from [ShiftStore] so [ShiftStore] never retains financial figures
 * while a shift is `OPEN`. Guards against out-of-order responses via [epoch] and
 * [refreshGeneration], drops cached data immediately on [clear], and revalidates
 * store features via [onForbidden] if the server returns `403 FORBIDDEN`.
 */
class ShiftDetailStore(
    private val api: () -> PosApi,
    private val onForbidden: suspend () -> Unit = {},
) {
    private val _state = MutableStateFlow(ShiftDetailState())
    val state: StateFlow<ShiftDetailState> = _state.asStateFlow()

    private val epoch = AtomicLong(0L)
    private val refreshGeneration = AtomicLong(0L)

    suspend fun refresh(shiftId: String) {
        val epochAtStart = epoch.get()
        val generation = refreshGeneration.incrementAndGet()

        _state.update { current ->
            val sameShift = current.shiftId == shiftId && current.detail != null
            if (sameShift) {
                current.copy(
                    loading = false,
                    refreshing = true,
                )
            } else {
                ShiftDetailState(
                    shiftId = shiftId,
                    detail = null,
                    loading = true,
                    refreshing = false,
                    errorRes = null,
                )
            }
        }

        val result = try {
            Result.success(api().shiftDetail(shiftId))
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            Result.failure(e)
        }

        if (epoch.get() != epochAtStart) return
        if (refreshGeneration.get() != generation) return

        val fetched = result.getOrNull()
        if (fetched != null) {
            _state.value = ShiftDetailState(
                shiftId = shiftId,
                detail = fetched,
                loading = false,
                refreshing = false,
                errorRes = null,
            )
            return
        }

        val error = result.exceptionOrNull()!!
        if (error is PosApiException && error.statusCode == HTTP_FORBIDDEN) {
            clear()
            onForbidden()
            return
        }

        _state.update { current ->
            if (current.shiftId != shiftId) {
                current
            } else {
                current.copy(
                    loading = false,
                    refreshing = false,
                    errorRes = messageRes(error),
                )
            }
        }
    }

    fun clear() {
        epoch.incrementAndGet()
        refreshGeneration.incrementAndGet()
        _state.value = ShiftDetailState()
    }

    companion object {
        private const val HTTP_FORBIDDEN = 403
        val REFRESH_TOPICS: Set<String> = setOf("sales", "shift", "tables")
    }
}
```

- [ ] **Step 4: Run test to verify pass**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest --tests "com.laffy.openpos.feature.shift.ShiftDetailStoreTest"
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftDetailStoreTest.kt
git commit -m "feat(android): add ShiftDetailStore with fail-closed clear and 403 defense-in-depth"
```

---

### Task 3: Pure Rules — `GuidedReconciliation.kt` & `ShiftDetailFormatting.kt`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliation.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormatting.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliationTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormattingTest.kt`

**Interfaces:**
- Consumes: `CashInputMode` (from `feature/shift/ui/CashAmountEditor.kt` — keep `CashInputMode` referenced cleanly, OR move/alias? Actually `CashAmountEditor.kt` is in `feature.shift.ui`, so importing `CashInputMode` from `feature.shift.ui` in `rules` would invert layer direction! Better: define `GuidedCashInputMode` or keep `CashInputMode` in `feature.shift.rules` and re-export/import it in `CashAmountEditor.kt`? No, check existing usages of `CashInputMode` first — let's check if anything outside `feature.shift.ui` uses `CashInputMode`. Defining `enum class CashInputMode { DENOMINATION, DIRECT }` in `feature.shift.rules` or `GuidedReconciliation.kt`? Wait: `OpenShiftDialog.kt`, `CashCountDialog.kt`, `CashAmountEditor.kt` are all in `feature.shift.ui`. To avoid touching `OpenShiftDialog.kt`, define `enum class GuidedCashMode { DENOMINATION, DIRECT }` in `GuidedReconciliation.kt` — zero coupling to UI package, trivial 2-line mapping in `CashCountDialog.kt`!).
- Produces:
  - `GuidedCashMode { DENOMINATION, DIRECT }`
  - `GuidedCashCountState(mode: GuidedCashMode, directAmountVnd: Long = 0L, counts: Map<Long, Int> = emptyMap(), countsDirty: Boolean = false)`
  - `ExpectedCashDiffTone { MATCH, OVER, SHORT }`
  - `ExpectedCashDiff(differenceVnd: Long, tone: ExpectedCashDiffTone)`
  - `initialGuidedCashCountState(showGuided: Boolean): GuidedCashCountState`
  - `effectiveCashCountTotal(state: GuidedCashCountState): Long`
  - `switchGuidedCashMode(state: GuidedCashCountState, nextMode: GuidedCashMode): GuidedCashCountState`
  - `updateGuidedDirectAmount(state: GuidedCashCountState, amountVnd: Long): GuidedCashCountState`
  - `updateGuidedDenominationCounts(state: GuidedCashCountState, counts: Map<Long, Int>): GuidedCashCountState`
  - `quickFillExpectedCash(state: GuidedCashCountState, expectedCashVnd: Long): GuidedCashCountState`
  - `applyCashGuidedChange(state: GuidedCashCountState, nextShowGuided: Boolean): GuidedCashCountState`
  - `computeExpectedCashDiff(countedVnd: Long, expectedCashVnd: Long): ExpectedCashDiff`
  - `clampGuidedAmount(amountVnd: Long?): Long`
  - `formatShiftPlaceLabel(serviceMode: String?, tableNames: List<String>, takeawayLabel: String, dineInLabel: String): String`
  - `formatOrderNumber(serviceNumber: String?): String`
  - `formatMovementReasonText(baseLabel: String, reasonCode: String?, note: String?): String`
  - `formatShiftTimeOnly(iso: String?, zoneId: ZoneId = ZoneId.systemDefault()): String`

- [ ] **Step 1: Write failing unit tests in `GuidedReconciliationTest.kt` and `ShiftDetailFormattingTest.kt`**

Create `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliationTest.kt`:

```kotlin
package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GuidedReconciliationTest {
    @Test
    fun initialModeIsDirectWhenGuidedAndDenominationWhenBlind() {
        val guided = initialGuidedCashCountState(showGuided = true)
        assertEquals(GuidedCashMode.DIRECT, guided.mode)
        assertEquals(0L, effectiveCashCountTotal(guided))

        val blind = initialGuidedCashCountState(showGuided = false)
        assertEquals(GuidedCashMode.DENOMINATION, blind.mode)
        assertEquals(0L, effectiveCashCountTotal(blind))
    }

    @Test
    fun switchingDenominationToDirectCarriesOverTotalOnlyWhenCountsDirty() {
        var state = initialGuidedCashCountState(showGuided = true)
        state = updateGuidedDirectAmount(state, 350_000L)
        state = switchGuidedCashMode(state, GuidedCashMode.DENOMINATION)
        // Counts were never modified, so switching back preserves existing directAmountVnd.
        val backWithoutEdit = switchGuidedCashMode(state, GuidedCashMode.DIRECT)
        assertEquals(350_000L, backWithoutEdit.directAmountVnd)

        // Modifying denomination counts marks countsDirty and carries the computed total into DIRECT.
        val counted = updateGuidedDenominationCounts(state, mapOf(500_000L to 2, 50_000L to 1))
        assertTrue(counted.countsDirty)
        assertEquals(1_050_000L, effectiveCashCountTotal(counted))

        val carried = switchGuidedCashMode(counted, GuidedCashMode.DIRECT)
        assertEquals(GuidedCashMode.DIRECT, carried.mode)
        assertEquals(1_050_000L, carried.directAmountVnd)
        assertFalse(carried.countsDirty)
    }

    @Test
    fun quickFillSetsExactOddWholeVndAmountAndClampsBounds() {
        val initial = initialGuidedCashCountState(showGuided = false)
        val odd = quickFillExpectedCash(initial, 1_234_567L)
        assertEquals(GuidedCashMode.DIRECT, odd.mode)
        assertEquals(1_234_567L, odd.directAmountVnd)
        assertEquals(1_234_567L, effectiveCashCountTotal(odd))

        assertEquals(0L, quickFillExpectedCash(initial, -50_000L).directAmountVnd)
        assertEquals(MAX_SHIFT_AMOUNT_VND, clampGuidedAmount(MAX_SHIFT_AMOUNT_VND + 100L))
        assertEquals(0L, clampGuidedAmount(null))
        assertEquals(0L, clampGuidedAmount(-1L))
    }

    @Test
    fun blindTurnedOnMidDialogFailsClosedClearingDirectWhilePreservingCounts() {
        var state = initialGuidedCashCountState(showGuided = true)
        state = updateGuidedDenominationCounts(state, mapOf(100_000L to 3))
        state = quickFillExpectedCash(state, 1_500_000L)

        val locked = applyCashGuidedChange(state, nextShowGuided = false)
        assertEquals(GuidedCashMode.DENOMINATION, locked.mode)
        assertEquals(0L, locked.directAmountVnd)
        assertEquals(mapOf(100_000L to 3), locked.counts)
        assertFalse(locked.countsDirty)

        // Turning guided back ON never overwrites what the cashier already entered.
        val reopened = applyCashGuidedChange(locked, nextShowGuided = true)
        assertEquals(locked, reopened)
    }

    @Test
    fun computeExpectedCashDiffClassifiesMatchOverAndShort() {
        val match = computeExpectedCashDiff(countedVnd = 500_000L, expectedCashVnd = 500_000L)
        assertEquals(0L, match.differenceVnd)
        assertEquals(ExpectedCashDiffTone.MATCH, match.tone)

        val over = computeExpectedCashDiff(countedVnd = 520_000L, expectedCashVnd = 500_000L)
        assertEquals(20_000L, over.differenceVnd)
        assertEquals(ExpectedCashDiffTone.OVER, over.tone)

        val short = computeExpectedCashDiff(countedVnd = 485_000L, expectedCashVnd = 500_000L)
        assertEquals(-15_000L, short.differenceVnd)
        assertEquals(ExpectedCashDiffTone.SHORT, short.tone)
    }
}
```

Create `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormattingTest.kt`:

```kotlin
package com.laffy.openpos.feature.shift.rules

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.ZoneId

class ShiftDetailFormattingTest {
    @Test
    fun formatShiftPlaceLabelObeysTakeawayTablesAndDineInWithoutTableRules() {
        assertEquals(
            "Mang về",
            formatShiftPlaceLabel("TAKEAWAY", listOf("Bàn 1"), "Mang về", "Tại chỗ"),
        )
        assertEquals(
            "Bàn 1, Bàn 2",
            formatShiftPlaceLabel("DINE_IN", listOf(" Bàn 1 ", "", "Bàn 2"), "Mang về", "Tại chỗ"),
        )
        assertEquals(
            "Tại chỗ",
            formatShiftPlaceLabel("DINE_IN", emptyList(), "Mang về", "Tại chỗ"),
        )
        assertEquals(
            "—",
            formatShiftPlaceLabel(null, emptyList(), "Mang về", "Tại chỗ"),
        )
    }

    @Test
    fun formatOrderNumberNormalizesHashPrefixAndBlankFallback() {
        assertEquals("#S00012", formatOrderNumber("S00012"))
        assertEquals("#S00012", formatOrderNumber("#S00012"))
        assertEquals("#—", formatOrderNumber("   "))
        assertEquals("#—", formatOrderNumber(null))
    }

    @Test
    fun formatMovementReasonTextHandlesOtherAndOptionalNote() {
        assertEquals(
            "Bổ sung tiền thối lẻ",
            formatMovementReasonText("Bổ sung tiền thối lẻ", "ADD_CHANGE_FUND", null),
        )
        assertEquals(
            "Bổ sung tiền thối lẻ (Tiền 10k)",
            formatMovementReasonText("Bổ sung tiền thối lẻ", "ADD_CHANGE_FUND", " Tiền 10k "),
        )
        assertEquals(
            "Mua đá viên",
            formatMovementReasonText("Lý do khác", "OTHER", "Mua đá viên"),
        )
        assertEquals(
            "Lý do khác",
            formatMovementReasonText("Lý do khác", "OTHER", "   "),
        )
    }

    @Test
    fun formatShiftTimeOnlyFormatsInTargetTimezoneAndHandlesBlank() {
        val vn = ZoneId.of("Asia/Ho_Chi_Minh")
        assertEquals("09:15", formatShiftTimeOnly("2026-12-29T02:15:00Z", vn))
        assertEquals("—", formatShiftTimeOnly(null, vn))
        assertEquals("bad", formatShiftTimeOnly("bad", vn))
    }
}
```

- [ ] **Step 2: Run tests to confirm failure**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest --tests "com.laffy.openpos.feature.shift.rules.GuidedReconciliationTest" --tests "com.laffy.openpos.feature.shift.rules.ShiftDetailFormattingTest"
```
Expected: FAIL with unresolved symbols.

- [ ] **Step 3: Implement `GuidedReconciliation.kt` and `ShiftDetailFormatting.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliation.kt`:

```kotlin
package com.laffy.openpos.feature.shift.rules

enum class GuidedCashMode { DENOMINATION, DIRECT }

data class GuidedCashCountState(
    val mode: GuidedCashMode,
    val directAmountVnd: Long = 0L,
    val counts: Map<Long, Int> = emptyMap(),
    val countsDirty: Boolean = false,
)

enum class ExpectedCashDiffTone { MATCH, OVER, SHORT }

data class ExpectedCashDiff(
    val differenceVnd: Long,
    val tone: ExpectedCashDiffTone,
)

fun clampGuidedAmount(amountVnd: Long?): Long =
    (amountVnd ?: 0L).coerceIn(0L, MAX_SHIFT_AMOUNT_VND)

fun initialGuidedCashCountState(showGuided: Boolean): GuidedCashCountState =
    GuidedCashCountState(
        mode = if (showGuided) GuidedCashMode.DIRECT else GuidedCashMode.DENOMINATION,
    )

fun effectiveCashCountTotal(state: GuidedCashCountState): Long = when (state.mode) {
    GuidedCashMode.DENOMINATION -> calculateDenominationTotal(state.counts)
    GuidedCashMode.DIRECT -> state.directAmountVnd.coerceAtLeast(0L)
}

fun updateGuidedDirectAmount(
    state: GuidedCashCountState,
    amountVnd: Long,
): GuidedCashCountState = state.copy(
    directAmountVnd = clampGuidedAmount(amountVnd),
)

fun updateGuidedDenominationCounts(
    state: GuidedCashCountState,
    counts: Map<Long, Int>,
): GuidedCashCountState = state.copy(
    counts = counts,
    countsDirty = true,
)

fun switchGuidedCashMode(
    state: GuidedCashCountState,
    nextMode: GuidedCashMode,
): GuidedCashCountState {
    if (nextMode == GuidedCashMode.DIRECT && state.mode == GuidedCashMode.DENOMINATION && state.countsDirty) {
        return state.copy(
            mode = GuidedCashMode.DIRECT,
            directAmountVnd = clampGuidedAmount(calculateDenominationTotal(state.counts)),
            countsDirty = false,
        )
    }
    return state.copy(mode = nextMode)
}

fun quickFillExpectedCash(
    state: GuidedCashCountState,
    expectedCashVnd: Long,
): GuidedCashCountState = state.copy(
    mode = GuidedCashMode.DIRECT,
    directAmountVnd = clampGuidedAmount(expectedCashVnd),
    countsDirty = false,
)

/**
 * Handles a live `showGuided` toggle while the cash-count dialog is open:
 * - `true -> false`: fails closed by clearing [GuidedCashCountState.directAmountVnd]
 *   and switching back to [GuidedCashMode.DENOMINATION] while preserving any
 *   in-progress denomination bill counts.
 * - `false -> true`: preserves the cashier's in-progress input unchanged.
 */
fun applyCashGuidedChange(
    state: GuidedCashCountState,
    nextShowGuided: Boolean,
): GuidedCashCountState {
    if (nextShowGuided) return state
    return state.copy(
        mode = GuidedCashMode.DENOMINATION,
        directAmountVnd = 0L,
        countsDirty = false,
    )
}

fun computeExpectedCashDiff(
    countedVnd: Long,
    expectedCashVnd: Long,
): ExpectedCashDiff {
    val diff = countedVnd - expectedCashVnd
    val tone = when {
        diff == 0L -> ExpectedCashDiffTone.MATCH
        diff > 0L -> ExpectedCashDiffTone.OVER
        else -> ExpectedCashDiffTone.SHORT
    }
    return ExpectedCashDiff(differenceVnd = diff, tone = tone)
}
```

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormatting.kt`:

```kotlin
package com.laffy.openpos.feature.shift.rules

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
```

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest --tests "com.laffy.openpos.feature.shift.rules.GuidedReconciliationTest" --tests "com.laffy.openpos.feature.shift.rules.ShiftDetailFormattingTest"
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliation.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormatting.kt apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliationTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormattingTest.kt
git commit -m "feat(android): add pure guided reconciliation and shift detail formatting rules"
```

---

### Task 4: Strings, Vector Icons, `ShiftDetailSections.kt` & Live Two-Column `OpenShiftView`

**Files:**
- Create: `apps/android/app/src/main/res/drawable/ic_arrow_back.xml`
- Create: `apps/android/app/src/main/res/drawable/ic_chevron_right.xml`
- Create: `apps/android/app/src/main/res/drawable/ic_refresh.xml`
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`

**Interfaces:**
- Consumes: `ShiftDetail`, `ShiftDetailState`, `ShiftDetailOrderRow`, `ShiftDetailCashMovement`, `ShiftPaymentMethodBreakdown`, `ShiftCategoryBreakdown`, `ShiftServiceModeBreakdown`, `ShiftPromotionsSummary`, `ShiftManualDiscountStaffRow`, `ShiftUnpaidSummary`, `formatShiftPlaceLabel`, `formatOrderNumber`, `formatMovementReasonText`, `formatShiftTimeOnly`, `formatVnd`.
- Produces:
  - Reusable composables in `ShiftDetailSections.kt`:
    - `ShiftOrdersList(orders, onOrderClick, modifier)`
    - `ShiftCashMovementsList(movements, filterMethod, modifier)`
    - `ShiftDetailKpiGrid(detail, onSelectPayIn, onSelectPayOut, modifier)`
    - `ShiftPaymentMethodsCard(paymentMethods, modifier)`
    - `ShiftCategoriesTable(categories, modifier)`
    - `ShiftServiceModesCard(serviceModes, modifier)`
    - `ShiftPromotionsCard(promotions, modifier)`
    - `ShiftManualDiscountsCard(manualDiscounts, modifier)`
    - `ShiftUnpaidPanel(unpaid, onEnterSession, modifier)`
    - `shiftStaffDisplayName(staff: ShiftStaffSummary?): String`
    - `shiftPaymentMethodLabelRes(method: String?): Int?`
    - `shiftServiceModeLabelRes(mode: String?): Int?`
    - `shiftMovementReasonLabelRes(reason: String?): Int?`
  - Updated `OpenShiftView(...)` accepting `blindCountOn: Boolean`, `detailState: ShiftDetailState`, `onOpenDetailClick: () -> Unit`, `onOrderClick: (String) -> Unit`, `onRetryDetailClick: () -> Unit` (with defaults preserving existing previews/callers until Task 7 wires `ShiftScreen`).

- [ ] **Step 1: Add vector drawables `ic_arrow_back.xml`, `ic_chevron_right.xml`, `ic_refresh.xml`**

Create `apps/android/app/src/main/res/drawable/ic_arrow_back.xml`:

```xml
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M20,11H7.83l5.59,-5.59L12,4l-8,8 8,8 1.41,-1.41L7.83,13H20v-2z" />
</vector>
```

Create `apps/android/app/src/main/res/drawable/ic_chevron_right.xml`:

```xml
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M10,6L8.59,7.41 13.17,12l-4.58,4.59L10,18l6,-6z" />
</vector>
```

Create `apps/android/app/src/main/res/drawable/ic_refresh.xml`:

```xml
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="24"
    android:viewportHeight="24">
    <path
        android:fillColor="#FF000000"
        android:pathData="M17.65,6.35A7.958,7.958 0,0 0,12 4c-4.42,0 -7.99,3.58 -7.99,8s3.57,8 7.99,8c3.73,0 6.84,-2.55 7.73,-6h-2.08A5.99,5.99 0,0 1,12 18c-3.31,0 -6,-2.69 -6,-6s2.69,-6 6,-6c1.66,0 3.14,0.69 4.22,1.78L13,11h7V4l-2.35,2.35z" />
</vector>
```

- [ ] **Step 2: Add all Part 3C Vietnamese strings to `apps/android/app/src/main/res/values/strings.xml`**

Insert before `</resources>`:

```xml
    <string name="shift_live_expected_cash_label">Tiền trong két (dự kiến)</string>
    <string name="shift_live_net_revenue_label">Doanh thu thuần</string>
    <string name="shift_action_detail">Chi tiết ca</string>
    <string name="shift_action_start_reconciliation_live">Kiểm tiền &amp; Đóng ca</string>
    <string name="shift_activity_tab_orders">Danh sách đơn hàng (%1$d)</string>
    <string name="shift_activity_tab_movements">Thu / Chi (%1$d)</string>
    <string name="shift_activity_loading">Đang tải hoạt động trong ca…</string>
    <string name="shift_activity_refresh_failed">Không thể làm mới dữ liệu ca.</string>
    <string name="shift_orders_empty">Chưa có hóa đơn hoàn tất trong ca này.</string>
    <string name="shift_orders_post_sale_comp">-%1$s miễn phí sau bán</string>
    <string name="shift_movements_empty">Chưa có giao dịch thu / chi trong ca này.</string>
    <string name="shift_movement_pay_in_badge">Thu thêm</string>
    <string name="shift_movement_pay_out_badge">Chi ra</string>
    <string name="shift_movement_actors">Lập: %1$s · Duyệt: %2$s</string>
    <string name="shift_detail_title">Chi tiết ca #%1$s</string>
    <string name="shift_detail_subtitle">Mở bởi %1$s · %2$s</string>
    <string name="shift_detail_refresh">Làm mới</string>
    <string name="shift_detail_loading">Đang tải chi tiết ca…</string>
    <string name="shift_detail_back_overview">Quay lại tổng quan</string>
    <string name="shift_detail_drill_pay_in">Chi tiết khoản Thu</string>
    <string name="shift_detail_drill_pay_out">Chi tiết khoản Chi</string>
    <string name="shift_detail_drill_unpaid">Món chưa thanh toán</string>
    <string name="shift_detail_kpi_opening">Số dư đầu</string>
    <string name="shift_detail_kpi_gross">Doanh thu gộp (Gross)</string>
    <string name="shift_detail_kpi_discount">Giảm giá</string>
    <string name="shift_detail_kpi_comp">Miễn tính tiền</string>
    <string name="shift_detail_kpi_prior_comp_hint">Ca trước: %1$s</string>
    <string name="shift_detail_kpi_refund">Hoàn tiền / Hủy</string>
    <string name="shift_detail_kpi_cancelled_hint">Hủy món: %1$s</string>
    <string name="shift_detail_kpi_net">Doanh thu thuần (NET)</string>
    <string name="shift_detail_kpi_sales_count">Số hóa đơn</string>
    <string name="shift_detail_kpi_aov">Trung bình hóa đơn</string>
    <string name="shift_detail_kpi_pay_in">Thu</string>
    <string name="shift_detail_kpi_pay_out">Chi</string>
    <string name="shift_detail_kpi_drawer">Tiền trong két</string>
    <string name="shift_detail_kpi_expected_hint">Dự kiến</string>
    <string name="shift_detail_unpaid_title">Món chưa thanh toán</string>
    <string name="shift_detail_unpaid_none">Không có</string>
    <string name="shift_detail_unpaid_summary">%1$d món · %2$s</string>
    <string name="shift_detail_unpaid_empty">Không có món chưa thanh toán trong ca hiện tại.</string>
    <string name="shift_detail_unpaid_opened_at">Mở lúc %1$s</string>
    <string name="shift_detail_unpaid_open_session">Mở đơn</string>
    <string name="shift_detail_payment_methods_title">Phương thức thanh toán</string>
    <string name="shift_detail_payment_method_row">%1$s (%2$d)</string>
    <string name="shift_detail_payment_refund_hint">Hoàn %1$d · %2$s</string>
    <string name="shift_detail_categories_title">Món và Nhóm món</string>
    <string name="shift_detail_categories_col_name">Nhóm món / Món</string>
    <string name="shift_detail_categories_col_qty">SL</string>
    <string name="shift_detail_categories_col_revenue">Doanh thu</string>
    <string name="shift_detail_categories_empty">Chưa có món nào được bán trong ca.</string>
    <string name="shift_detail_service_modes_title">Nguồn đơn hàng</string>
    <string name="shift_detail_service_mode_row">%1$s (%2$d)</string>
    <string name="shift_detail_promotions_title">Chương trình khuyến mãi</string>
    <string name="shift_detail_promotions_none">Không có CTKM</string>
    <string name="shift_detail_bill_count">%1$d HĐ</string>
    <string name="shift_detail_manual_discounts_title">Giảm giá thủ công</string>
    <string name="shift_service_mode_dine_in">Tại chỗ</string>
    <string name="shift_service_mode_takeaway">Mang về</string>
    <string name="shift_payment_method_cash">Tiền mặt</string>
    <string name="shift_payment_method_manual_qr">VietQR</string>
    <string name="shift_guided_expected_cash_label">Tiền mặt dự kiến trong két</string>
    <string name="shift_guided_fill_cash">Điền bằng dự kiến</string>
    <string name="shift_guided_diff_match">Khớp dự kiến</string>
    <string name="shift_guided_diff_over">Thừa +%1$s</string>
    <string name="shift_guided_diff_short">Thiếu -%1$s</string>
    <string name="shift_guided_qr_hint_bar">Gợi ý theo số hệ thống</string>
    <string name="shift_guided_fill_qr">Điền theo dự kiến</string>
    <string name="shift_guided_expected_inline">Dự kiến: %1$s</string>
    <string name="sale_detail_title">Hóa đơn %1$s</string>
    <string name="sale_detail_loading">Đang tải chi tiết hóa đơn…</string>
    <string name="sale_detail_cashier">Thu ngân: %1$s</string>
    <string name="sale_detail_completed_at">Hoàn tất: %1$s</string>
    <string name="sale_detail_check_heading">Phiếu #%1$d</string>
    <string name="sale_detail_items_section">Món đã gọi</string>
    <string name="sale_detail_summary_section">Tổng kết tiền</string>
    <string name="sale_detail_payments_section">Thanh toán</string>
    <string name="sale_detail_refunds_section">Hoàn tiền</string>
    <string name="sale_detail_corrections_section">Điều chỉnh sau bán</string>
    <string name="sale_detail_comp_label">Miễn phí</string>
    <string name="sale_detail_payment_voided">Đã hủy thanh toán</string>
    <string name="sale_detail_tx_ref">Mã GD: %1$s</string>
    <string name="sale_detail_refund_row">Hoàn tiền · %1$s</string>
    <string name="sale_detail_refund_completed">Đã hoàn</string>
    <string name="sale_detail_refund_pending">Chưa hoàn</string>
    <string name="sale_detail_outstanding_refund">Còn phải hoàn: %1$s</string>
    <string name="sale_detail_close">Đóng</string>
```

- [ ] **Step 3: Create `ShiftDetailSections.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt` implementing:
- Helper lookups: `shiftStaffDisplayName`, `shiftPaymentMethodLabelRes`, `shiftServiceModeLabelRes`, `shiftMovementReasonLabelRes`.
- `ShiftOrdersList(orders, onOrderClick, modifier)` — `LazyColumn` (or `Column` variant `ShiftOrdersColumn` when nested inside a scrollable container) with `minHeight = 60.dp` clickable rows, service mode pill, `#S000xx`, `formatShiftPlaceLabel`, `formatShiftTimeOnly`, payment pills, `formatVnd(netTotalVnd)`, optional `postSaleCompVnd` hint, empty state.
- `ShiftCashMovementsList(movements, filterMethod: String? = null, modifier)` — filters when `filterMethod != null`, renders badge (`Thu thêm` / `Chi ra`), `formatMovementReasonText`, actors, time, signed VND (`+` / `-`), empty state.
- `ShiftDetailKpiGrid(detail, onSelectPayIn, onSelectPayOut, modifier)` — Row 1 (2×3 revenue/opening tiles) and Row 2 (5 activity/drawer tiles with clickable `Thu >` and `Chi >` chevron tiles).
- `ShiftPaymentMethodsCard(paymentMethods, modifier)`
- `ShiftCategoriesTable(categories, modifier)` — remembers `collapsedCategories: Set<String>` (empty by default so all categories start expanded), tapping a category header toggles its items cleanly, aligned 3-column layout (`Nhóm món / Món` | `SL` | `Doanh thu`).
- `ShiftServiceModesCard(serviceModes, modifier)`
- `ShiftPromotionsCard(promotions, modifier)`
- `ShiftManualDiscountsCard(manualDiscounts, modifier)` (returns early if `manualDiscounts.isEmpty()`)
- `ShiftUnpaidPanel(unpaid, onEnterSession, modifier)` — lists unpaid sessions with their committed items and a `48.dp+` **"Mở đơn"** button calling `onEnterSession(session.serviceSessionId)`.

- [ ] **Step 4: Update `OpenShiftView.kt` with live two-column mode**

Edit `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`:
- Add parameters with safe defaults so existing previews stay working:
  - `blindCountOn: Boolean = true`
  - `detailState: ShiftDetailState = ShiftDetailState()`
  - `onOpenDetailClick: () -> Unit = {}`
  - `onOrderClick: (String) -> Unit = {}`
  - `onRetryDetailClick: () -> Unit = {}`
- When `blindCountOn` is `true`, render the exact existing blind single-column `BlindOpenShiftContent(...)`.
- When `blindCountOn` is `false`, render `LiveOpenShiftContent(...)`:
  - `BoxWithConstraints` / `Row(horizontalArrangement = Arrangement.spacedBy(PosSpacing.lg))` capped at `maxWidth = 1280.dp`:
    - Left column (`Modifier.weight(0.42f).fillMaxHeight().verticalScroll(...)`): Shift Control Card with status pill, `#SHORTID`, Opener & OpenedAt rows, 2-tile Live Highlight Strip (`Tiền trong két (dự kiến)` & `Doanh thu thuần`), **"Chi tiết ca"** button, `Nộp quỹ` | `Rút quỹ` row, **"Kiểm tiền & Đóng ca"** primary button.
    - Right column (`Modifier.weight(0.58f).fillMaxHeight()`): Surface card with segmented 2-tab bar (`Danh sách đơn hàng (N)` / `Thu / Chi (M)`), loading / initial-error / background-error strip, and `ShiftOrdersList` or `ShiftCashMovementsList` filling `Modifier.weight(1f)`.

- [ ] **Step 5: Verify compilation and existing unit tests**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest compileDebugKotlin
```
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/res/drawable/ic_arrow_back.xml apps/android/app/src/main/res/drawable/ic_chevron_right.xml apps/android/app/src/main/res/drawable/ic_refresh.xml apps/android/app/src/main/res/values/strings.xml apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt
git commit -m "feat(android): add live two-column OpenShiftView and reusable ShiftDetailSections"
```

---

### Task 5: `ShiftDetailDialog` & Read-Only `CompletedSaleDetailDialog`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CompletedSaleDetailDialog.kt`

**Interfaces:**
- Consumes: `ShiftDetailState`, `ShiftDetail`, `CompletedSale`, `ShiftDetailSections` composables, `PosInTreeDialog`, `PosDialogHeader`, `PosDialogFooter`, `PosNoticeBanner`, `PosPrimaryButton`, `formatVnd`, `formatShiftPlaceLabel`, `formatOrderNumber`, `formatShiftShortTimestamp`.
- Produces:
  - `ShiftDetailDialog(shiftId: String, state: ShiftDetailState, onRefresh: () -> Unit, onEnterSession: (String) -> Unit, onDismiss: () -> Unit)`
  - `CompletedSaleDetailDialog(completedSaleId: String, loadSale: suspend (String) -> CompletedSale, onDismiss: () -> Unit)`

- [ ] **Step 1: Create `ShiftDetailDialog.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt`:
- Internal enum `private enum class ShiftDetailView { OVERVIEW, PAY_IN, PAY_OUT, UNPAID }`.
- `var activeView by remember(shiftId) { mutableStateOf(ShiftDetailView.OVERVIEW) }`.
- Uses `PosInTreeDialog(onDismiss = onDismiss, maxWidth = 1040.dp, maxHeight = 820.dp)`.
- Fixed header row:
  - Title `stringResource(R.string.shift_detail_title, shiftId.take(8).uppercase())` + state pill (`Đang mở`).
  - Subtitle `Mở bởi <opener> · <HH:mm dd/MM>`.
  - Refresh `IconButton` (`R.drawable.ic_refresh`, `sizeIn(minWidth = 48.dp, minHeight = 48.dp)`, disabled when `state.loading || state.refreshing`, or shows small `CircularProgressIndicator(18.dp)` while refreshing) + Close `IconButton` (`R.drawable.ic_close`).
- Body:
  - Loading (`state.loading && state.detail == null`) → centered `CircularProgressIndicator` + `shift_detail_loading`.
  - Error without detail (`state.errorRes != null && state.detail == null`) → `PosNoticeBanner(Error)` + **"Thử lại"** (`onRefresh`).
  - Detail present:
    - If `state.errorRes != null`, show a compact warning/error strip at top (`shift_activity_refresh_failed` + **"Thử lại"**).
    - If `activeView != OVERVIEW`: render top drill-down bar (`OutlinedButton` with `ic_arrow_back` + `Quay lại tổng quan`, plus drill-down title) and:
      - `PAY_IN` → `ShiftCashMovementsList(detail.cashMovements, filterMethod = "PAY_IN")`
      - `PAY_OUT` → `ShiftCashMovementsList(detail.cashMovements, filterMethod = "PAY_OUT")`
      - `UNPAID` → `ShiftUnpaidPanel(detail.unpaid, onEnterSession = { id -> onDismiss(); onEnterSession(id) })`
    - If `activeView == OVERVIEW`: vertically scrollable `Column` containing:
      1. `ShiftDetailKpiGrid(detail, onSelectPayIn = { activeView = PAY_IN }, onSelectPayOut = { activeView = PAY_OUT })`
      2. 2-column Row: clickable **Món chưa thanh toán >** summary card (`weight(1f)`) + `ShiftPaymentMethodsCard(detail.paymentMethods, Modifier.weight(1f))`
      3. 2-column Row: `ShiftCategoriesTable(detail.categories, Modifier.weight(0.58f))` + stacked `Column(Modifier.weight(0.42f))` with `ShiftServiceModesCard`, `ShiftPromotionsCard`, and `ShiftManualDiscountsCard`.

- [ ] **Step 2: Create `CompletedSaleDetailDialog.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CompletedSaleDetailDialog.kt`:
- Local state keyed on `completedSaleId`:
  - `var sale by remember(completedSaleId) { mutableStateOf<CompletedSale?>(null) }`
  - `var loading by remember(completedSaleId) { mutableStateOf(true) }`
  - `var errorRes by remember(completedSaleId) { mutableStateOf<Int?>(null) }`
  - `var reloadTick by remember(completedSaleId) { mutableIntStateOf(0) }`
- `LaunchedEffect(completedSaleId, reloadTick)` calls `loadSale(completedSaleId)` inside `try / catch (CancellationException -> rethrow; Throwable -> errorRes = messageRes(e))`.
- Uses `PosInTreeDialog(onDismiss = onDismiss, maxWidth = 680.dp, maxHeight = 760.dp)`.
- Header: `PosDialogHeader` with `Hóa đơn #S000xx` (or `Chi tiết hóa đơn` while loading) and subtitle `<place> · <completedAt>`.
- Loaded body (vertically scrollable):
  1. Metadata strip: Thu ngân (`completedByName`) + Hoàn tất (`formatShiftShortTimestamp(completedAt)`).
  2. Order Note strip (when `!sale.orderNote.isNullOrBlank()`).
  3. Per-check card (`sale.checks.forEachIndexed`):
     - Optional heading `Phiếu #N` when `sale.checks.size > 1`.
     - **Món đã gọi (`allocations`):** item name + optional `sizeName`, joined modifier option names, optional `preparationNote`, quantity, per-allocation item discount shares from `check.discounts` (`scope == "ITEM"`), and `formatVnd(allocation.amountVnd)`.
     - **Tổng kết tiền:** Tạm tính (`baseChargeVnd` or sum of allocations), each `check.discounts` line (`-formatVnd(amountVnd)`), live `check.chargeAdjustments` (`amountVnd > 0`, comp label + reason/note + `-formatVnd`), and emphasized **Thành tiền (`chargeVnd`)**.
     - **Thanh toán (`payments`):** method label + `formatVnd(appliedAmountVnd)` + optional `transactionReference`; struck through + `Đã hủy thanh toán` + reason/note if `payment.void != null`.
     - **Hoàn tiền (`refunds`, when non-empty):** `Hoàn tiền · <method>`, `formatVnd(amountVnd)`, completed/pending status, optional `completion.transactionReference`.
  4. **Điều chỉnh sau bán (`postSaleCorrections`, when non-empty):** each `comp` (`amountVnd`, reason/note), linked `refunds`, and `Còn phải hoàn` when `outstandingRefundVnd > 0`.
- Footer: `PosDialogFooter(divider = true)` with a single full-width `PosPrimaryButton` (**"Đóng"**).

- [ ] **Step 3: Verify compilation**

Run (from `apps/android`):
```powershell
.\gradlew.bat compileDebugKotlin testDebugUnitTest
```
Expected: PASS.

- [ ] **Step 4: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CompletedSaleDetailDialog.kt
git commit -m "feat(android): add ShiftDetailDialog and read-only CompletedSaleDetailDialog"
```

---

### Task 6: Guided Closing Reconciliation in `CashCountDialog` & `QrObservationDialog`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`

**Interfaces:**
- Consumes: `GuidedCashMode`, `GuidedCashCountState`, `ExpectedCashDiffTone`, `initialGuidedCashCountState`, `effectiveCashCountTotal`, `switchGuidedCashMode`, `updateGuidedDirectAmount`, `updateGuidedDenominationCounts`, `quickFillExpectedCash`, `applyCashGuidedChange`, `computeExpectedCashDiff`, `clampGuidedAmount`, `formatVnd`.
- Produces:
  - Updated `CashCountDialog(shiftId, mode, store, onDismiss, guided: Boolean = false, expectedCashVnd: Long? = null)`
  - Updated `QrObservationDialog(shiftId, initialReceivedVnd, initialRefundedVnd, store, onDismiss, guided: Boolean = false, expectedReceivedVnd: Long? = null, expectedRefundedVnd: Long? = null)`

- [ ] **Step 1: Update `CashCountDialog.kt` with guided mode**

Edit `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`:
- Add `guided: Boolean = false` and `expectedCashVnd: Long? = null`.
- Compute `val showGuided = guided && expectedCashVnd != null`.
- Replace raw `inputMode`, `directAmountVnd`, `counts` state vars with a single `var cashState by remember(shiftId, mode) { mutableStateOf(initialGuidedCashCountState(showGuided)) }`.
- Handle live `showGuided` transitions via `LaunchedEffect(showGuided) { cashState = applyCashGuidedChange(cashState, showGuided) }`.
- Map `cashState.mode` ↔ `CashInputMode` cleanly (`GuidedCashMode.DENOMINATION <-> CashInputMode.DENOMINATION`, `GuidedCashMode.DIRECT <-> CashInputMode.DIRECT`).
- Compute `val totalVnd = effectiveCashCountTotal(cashState)`.
- Inside the scrollable content column:
  - Keep existing `shift_start_reconciliation_subtitle` info banner for `START_RECONCILIATION`.
  - When `showGuided`:
    - Render expected-cash guidance card (`primaryContainer` tint / primary border) with `Tiền mặt dự kiến trong két`, `formatVnd(expectedCashVnd)`, and `OutlinedButton` **"Điền bằng dự kiến"** (`minHeight = PosSpacing.touchTarget`) calling `cashState = quickFillExpectedCash(cashState, expectedCashVnd); clearError()`.
  - Render `CashAmountEditor` wired to `switchGuidedCashMode`, `updateGuidedDirectAmount`, `updateGuidedDenominationCounts`.
  - When `showGuided`:
    - Compute `val diff = computeExpectedCashDiff(totalVnd, expectedCashVnd)`.
    - Render compact live discrepancy strip below `CashAmountEditor`:
      - `MATCH` → `shift_guided_diff_match` (`PosTheme.status.successContainer` / `onSuccessContainer`)
      - `OVER` → `shift_guided_diff_over` (`PosTheme.status.warningContainer` / `onWarningContainer`)
      - `SHORT` → `shift_guided_diff_short` (`PosTheme.status.warningContainer` / `onWarningContainer`)

- [ ] **Step 2: Update `QrObservationDialog.kt` with guided mode**

Edit `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`:
- Add `guided: Boolean = false`, `expectedReceivedVnd: Long? = null`, `expectedRefundedVnd: Long? = null`.
- Compute `val showGuided = guided && expectedReceivedVnd != null && expectedRefundedVnd != null`.
- When `showGuided`:
  - At top of left column, render guidance strip: `Gợi ý theo số hệ thống` + `OutlinedButton` **"Điền theo dự kiến"** (`minHeight = PosSpacing.touchTarget`) that sets:
    ```kotlin
    receivedVnd = clampGuidedAmount(expectedReceivedVnd)
    refundedVnd = clampGuidedAmount(expectedRefundedVnd)
    clearError()
    ```
  - Pass `expectedHintVnd = if (showGuided) expectedReceivedVnd else null` to the Received `QrAmountCard` and `expectedHintVnd = if (showGuided) expectedRefundedVnd else null` to the Refunded `QrAmountCard`, rendering a subtle `monoBodySmall` line `Dự kiến: <formatVnd>` when non-null.

- [ ] **Step 3: Verify compilation and unit tests**

Run (from `apps/android`):
```powershell
.\gradlew.bat compileDebugKotlin testDebugUnitTest
```
Expected: PASS.

- [ ] **Step 4: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt
git commit -m "feat(android): add guided cash count and VietQR observation quick-fill modes"
```

---

### Task 7: Wiring (`CashMovementDialog`, `ShiftScreen`, `AppContainer`, `OpenPosApp`) + `ROADMAP.md` & Full Verification Gate

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- Modify: `ROADMAP.md`

**Interfaces:**
- Consumes: `ShiftDetailStore`, `ShiftDetailState`, `StoreFeaturesState.blindShiftCountEnabled`, `OpenShiftView`, `ShiftDetailDialog`, `CompletedSaleDetailDialog`, `CashCountDialog`, `QrObservationDialog`, `PosApi.completedSale`.
- Produces: Complete end-to-end Android Part 3C integration and updated `ROADMAP.md`.

- [ ] **Step 1: Add `onRecorded: () -> Unit = {}` to `CashMovementDialog.kt`**

In `CashMovementDialog.kt`, add `onRecorded: () -> Unit = {}` parameter and invoke `onRecorded()` right before `onDismiss()` in the `is ShiftCommandResult.Success` branch of `ManagerApprovalDialog.onSubmit`.

- [ ] **Step 2: Wire `ShiftDetailStore`, dialogs, and guided mode in `ShiftScreen.kt`**

Update `ShiftScreen.kt`:
- Extend `ShiftDialog` sealed interface:
  ```kotlin
  data class ShiftDetail(val shiftId: String) : ShiftDialog
  data class CompletedSaleDetail(val shiftId: String, val completedSaleId: String) : ShiftDialog
  ```
- Add parameters to `ShiftScreen`:
  - `detailState: ShiftDetailState`
  - `blindCountOn: Boolean`
  - `onRefreshDetail: (String) -> Unit`
  - `onLoadCompletedSale: suspend (String) -> CompletedSale`
  - `onEnterSession: (String) -> Unit`
- Add `LaunchedEffect(blindCountOn)` so turning `blindCountOn` to `true` immediately dismisses `ShiftDialog.ShiftDetail` and `ShiftDialog.CompletedSaleDetail`.
- Gate `validDialog`:
  - `is ShiftDialog.ShiftDetail -> !blindCountOn && shiftId == dialog.shiftId && shiftState == SHIFT_STATE_OPEN`
  - `is ShiftDialog.CompletedSaleDetail -> !blindCountOn && shiftId == dialog.shiftId && shiftState == SHIFT_STATE_OPEN`
- Pass `blindCountOn`, `detailState`, `onOpenDetailClick = { if (!blindCountOn) activeDialog = ShiftDialog.ShiftDetail(shift.id) }`, `onOrderClick = { saleId -> if (!blindCountOn) activeDialog = ShiftDialog.CompletedSaleDetail(shift.id, saleId) }`, and `onRetryDetailClick = { onRefreshDetail(shift.id) }` to `OpenShiftView`.
- Pass `onRecorded = { if (!blindCountOn) onRefreshDetail(validDialog.shiftId) }` to `CashMovementDialog`.
- Pass guided props to `CashCountDialog`:
  - `START_RECONCILIATION`: `guided = !blindCountOn`, `expectedCashVnd = if (!blindCountOn && detailState.shiftId == validDialog.shiftId) detailState.detail?.drawer?.expectedCashVnd else null`
  - `RECOUNT`: `guided = !blindCountOn`, `expectedCashVnd = if (!blindCountOn) shift?.reconciliation?.expectedCashVnd else null`
- Pass guided props to `QrObservationDialog`:
  - `guided = !blindCountOn`, `expectedReceivedVnd = shift?.reconciliation?.expectedManualQrReceivedVnd`, `expectedRefundedVnd = shift?.reconciliation?.manualQrRefundVnd`
- Render `ShiftDetailDialog` and `CompletedSaleDetailDialog` branches inside `if (dialogsEnabled && validDialog != null)`.

- [ ] **Step 3: Wire `shiftDetailStore` in `AppContainer.kt` and `OpenPosApp.kt`**

In `AppContainer.kt`:
- Instantiate `val shiftDetailStore: ShiftDetailStore = ShiftDetailStore(api = ::api, onForbidden = storeFeaturesStore::refresh)`.
- Call `shiftDetailStore.clear()` inside the `AuthState.SignedOut` collector in `init`.

In `OpenPosApp.kt`:
- Collect `val shiftDetailState by container.shiftDetailStore.state.collectAsStateWithLifecycle()`.
- Track `val latestActiveTab by rememberUpdatedState(activeTab)` so `runChangeLoop.onTopics` always sees the live tab without restarting the long-poll loop.
- Add lifecycle effects in `OpenPosApp(container)`:
  ```kotlin
  val blindCountOn = storeFeaturesState.blindShiftCountEnabled
  val currentShiftId = shiftState.shift?.id
  val currentShiftState = shiftState.shift?.state

  LaunchedEffect(isActiveCashier, currentShiftId, currentShiftState, blindCountOn) {
      if (!isActiveCashier || currentShiftId == null || currentShiftState != SHIFT_STATE_OPEN || blindCountOn) {
          container.shiftDetailStore.clear()
      }
  }

  LaunchedEffect(isActiveCashier, activeTab, currentShiftId, currentShiftState, blindCountOn) {
      if (isActiveCashier &&
          activeTab == PosTab.SHIFT &&
          currentShiftId != null &&
          currentShiftState == SHIFT_STATE_OPEN &&
          !blindCountOn
      ) {
          container.shiftDetailStore.refresh(currentShiftId)
      }
  }
  ```
- Inside `runChangeLoop.onTopics`:
  ```kotlin
  val activeShift = container.shiftStore.state.value.shift
  if (latestActiveTab == PosTab.SHIFT &&
      activeShift != null &&
      activeShift.state == SHIFT_STATE_OPEN &&
      !container.storeFeaturesStore.state.value.blindShiftCountEnabled &&
      topics.any { it in ShiftDetailStore.REFRESH_TOPICS }
  ) {
      launch { container.shiftDetailStore.refresh(activeShift.id) }
  }
  ```
- Pass `shiftDetailState`, `blindCountOn`, `onRefreshShiftDetail = { id -> scope.launch { container.shiftDetailStore.refresh(id) } }`, `onLoadCompletedSale = { id -> container.api().completedSale(id) }`, and existing `onEnterSession` down into `ShiftScreen`.

- [ ] **Step 4: Update `ROADMAP.md`**

In `ROADMAP.md`, update the **3C** row in the Native Android POS Client table:

```markdown
| **3C** | Configurable blind shift count (`blind_shift_count = false`), live Shift Detail view (sales, orders, cash movements), and guided closing reconciliation ("Điền theo dự kiến") | Delivered (manual device UAT pending) | [spec](docs/superpowers/specs/2026-12-29-android-pos-part-3c-shift-detail-blind-count-design.md) |
```

- [ ] **Step 5: Run full Android verification gate**

Run (from `apps/android`):
```powershell
.\gradlew.bat testDebugUnitTest assembleDebug
```
Expected: All unit tests PASS and `assembleDebug` succeeds with exit code 0.

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt ROADMAP.md
git commit -m "feat(android): wire Part 3C shift detail, blind shift count toggle, and guided closing"
```
