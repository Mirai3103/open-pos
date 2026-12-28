# Android POS Part 2 (Dine-in Floor, Multi-Round Service, Offline VietQR) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver full cashier dine-in service (floor view, multi-table sessions, dine-in without table and mode switching, multi-round ordering, table changes, session merge, draft clear, table abandon, stuck-round withdrawal, unpaid `QUEUED` unit cancellation) and offline EMVCo/NAPAS VietQR payments on the native Android POS client.

**Architecture:** Extend `SaleStore` as the single authoritative server-projection hub (adding `tables`, `storeProfile`, `preferredMode`, `preferredPaymentMethod`, `unassigned`, mixed takeaway+dine-in `pending`, `"tables"` `/changes` refresh, and `MERGED` pointer following). Isolate multi-step dine-in commands into a new `DineInController`, unify Cash and offline VietQR (via `io.nayuki:qrcodegen` on Compose `Canvas`) inside `CheckoutController` + `PaymentDialog` for both takeaway and dine-in, and keep all domain logic in pure JVM-tested Kotlin rules.

**Tech Stack:** Kotlin 2.5.0, Jetpack Compose (BOM 2026.12.00) + Material 3 Expressive 1.5.0, OkHttp 5.5.1, kotlinx.serialization 1.13.0, kotlinx.coroutines 1.11.0, Coil 3.7.0, `io.nayuki:qrcodegen:1.8.0`, JUnit 4 + `kotlinx-coroutines-test` (JVM unit tests only).

**Spec:** [`docs/superpowers/specs/2026-12-28-android-pos-part-2-dine-in-vietqr-design.md`](../specs/2026-12-28-android-pos-part-2-dine-in-vietqr-design.md)

## Global Constraints

- `apps/android/AGENTS.md` is binding: Kotlin, Compose + Material 3 Expressive only, `minSdk 24`, `targetSdk 37`, `compileSdk 37.1`, no Google Play Services, no reflection DI, no `material-icons-extended`, no remote fonts or Internet QR calls.
- Theme strictly through `MaterialTheme` / `PosTheme` / `PosSpacing` / `Typography.mono*` tokens; keep literal `Color(...)`, `RoundedCornerShape`, and `copy(alpha = ...)` inside `ui/theme/`.
- Every shared component in `ui/components/` keeps a `@Preview`.
- All user-facing Vietnamese copy lives in `apps/android/app/src/main/res/values/strings.xml` with full diacritics. Money is whole VND (`Long`) formatted via `formatVnd` in `JetBrainsMono`.
- Touch targets >= 48dp; WCAG AA contrast; zero offscreen `Bitmap` allocation for QR rendering.
- **JVM unit tests only (`:app:testDebugUnitTest`).** Never add `src/androidTest/` or Compose UI / Espresso / E2E tests.
- All Android development stays on branch `Mirai3103/android-app`. No changes to `apps/server`.
- Commands run from repo root (`E:\Program Data\orca\workspaces\pos-cafe\android-app`) or `apps/android`:
  - `task android:test` (or `cd apps/android; .\gradlew.bat :app:testDebugUnitTest`)
  - Single test class: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.<Class>"`
  - `task android:lint`
  - `task android:release` (must pass with R8 minify + resource shrink enabled)

---

## File Map

### Modified Files
- `apps/android/gradle/libs.versions.toml` — add `qrcodegen = "1.8.0"`.
- `apps/android/app/build.gradle.kts` — add `implementation(libs.qrcodegen)`.
- `apps/android/app/src/main/java/com/laffy/openpos/ui/theme/PosColors.kt` — add `PosQrColors` optical black/white tokens + `PosTheme.qr`.
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt` — add Table, StoreProfile/VietQR, Discount, ChargeAdjustment, PaymentVoid, RefundCompletion DTOs and missing fields (`committed_item_id`, `order_item_id`, `table_names`).
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt` — add 11 API methods and widen `abandon` with `reason`.
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt` — implement all 11 endpoints + `put(...)` helper.
- `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt` — map all new dine-in, table, merge, withdraw, manual-QR, service-mode, and unit-cancel error codes.
- `apps/android/app/src/main/res/values/strings.xml` — add Vietnamese copy for all Part 2 screens, dialogs, and errors.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Phase.kt` — tighten `canAbandon` refund completion check.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CheckoutIds.kt` — track per-`(checkId, method, payload)` `payRequestId`.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/PendingOrders.kt` — include dine-in sessions with `tableLabel` and `dineInPhase`.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt` — tables/storeProfile refresh, mode switch, `ensureDraft`, `MERGED` follow + `followNotice`, 409 survivor retry.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/CheckoutController.kt` — unified Takeaway + Dine-in, Cash + VietQR controller.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt` — 2-tab Cash | VietQR dialog with 1s QR confirm guard.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt` — mode switch, dine-in dispatch, takeaway payment-method toggle, `holdsMoneyWithoutOrder` hint.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt` — remove inline top bar, wire dine-in & follow-notice UI and session-bound dialogs.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersSheet.kt` — render `tableLabel` on dine-in rows.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/CompletedSaleDialog.kt` — display `tableNames` when present.
- `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt` — wire `DineInController`, updated `SaleStore` and `CheckoutController`.
- `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` — 2-tab (`Bán hàng` / `Bàn`) navigation shell with `PosTopBar`, `TablesScreen`, `SalesScreen`.
- `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt` — add test double handlers for all 11 new methods.
- `apps/android/AGENTS.md` and `ROADMAP.md` — document Part 2 architecture and completion status.

### Created Files
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/rules/Floor.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/rules/Unassigned.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/DineIn.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/DineInIds.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/SessionActions.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/WithdrawRound.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CancelUnit.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/VietQr.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/PaymentQr.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/QrConfirm.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/VietQrCode.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/DineInController.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TableCard.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/OpenTableDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/SessionPickerDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/ServiceModeSwitch.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInHeader.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInPanel.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/ChangeTablesDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/MergeSessionDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/WithdrawRoundDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/CancelUnitDialog.kt`
- Unit tests under `apps/android/app/src/test/java/com/laffy/openpos/`:
  - `feature/tables/rules/FloorTest.kt`, `UnassignedTest.kt`
  - `feature/sales/rules/DineInTest.kt`, `DineInIdsTest.kt`, `SessionActionsTest.kt`, `WithdrawRoundTest.kt`, `CancelUnitTest.kt`
  - `feature/vietqr/VietQrTest.kt`, `PaymentQrTest.kt`, `QrConfirmTest.kt`
  - `feature/dinein/DineInControllerTest.kt`
  - Expanded `core/network/PosApiClientTest.kt`, `core/error/ErrorMessagesTest.kt`, `feature/sales/rules/PendingOrdersTest.kt`, `feature/sales/rules/CheckoutIdsTest.kt`, `feature/sales/rules/PhaseTest.kt`, `feature/sales/SaleStoreTest.kt`, `feature/checkout/CheckoutControllerTest.kt`.

---

### Task 1: Dependency (`qrcodegen`), QR Theme Tokens, API Models, `PosApiClient`, and Error Messages

**Files:**
- Modify: `apps/android/gradle/libs.versions.toml`
- Modify: `apps/android/app/build.gradle.kts`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/ui/theme/PosColors.kt`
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
  - `PosTheme.qr: PosQrColors(foreground: Color, background: Color)`
  - `ApiModels`: `TableOverviewRow`, `TableOccupant`, `StoreProfile`, `VietQrBeneficiary`, `PaymentVoid`, `RefundCompletion`, `CheckDiscount`, `CheckDiscountShare`, `ChargeAdjustment`; updated `Allocation.committedItemId`, `PreparationUnit.orderItemId`, `Payment.void`, `Payment.transactionReference`, `Refund.completion`, `Check.discounts`, `Check.chargeAdjustments`, `CompletedSale.tableNames`.
  - `PosApi`:
    - `tablesOverview(): List<TableOverviewRow>`
    - `storeProfile(): StoreProfile`
    - `startDineIn(tableIds: List<String>, requestId: String): ServiceSession`
    - `setSessionTables(sessionId: String, tableIds: List<String>, requestId: String): ServiceSession`
    - `setServiceMode(sessionId: String, serviceMode: String, requestId: String): ServiceSession`
    - `startNewDraft(sessionId: String, requestId: String): ServiceSession`
    - `clearDraft(sessionId: String, requestId: String): ServiceSession`
    - `withdrawRound(sessionId: String, reason: String, note: String?, requestId: String): ServiceSession`
    - `mergeSessions(absorbedSessionId: String, intoSessionId: String, requestId: String): ServiceSession`
    - `payManualQr(checkId: String, appliedVnd: Long, requestId: String): ServiceSession`
    - `cancelPreparationUnit(unitId: String, reason: String, note: String?, requestId: String)`
    - `abandon(sessionId: String, requestId: String, reason: String = "CUSTOMER_REQUEST"): ServiceSession`

- [ ] **Step 1: Add `io.nayuki:qrcodegen:1.8.0` to Gradle catalog and module build**

In `apps/android/gradle/libs.versions.toml`, add under `[versions]`:
```toml
qrcodegen = "1.8.0"
```
and under `[libraries]`:
```toml
qrcodegen = { group = "io.nayuki", name = "qrcodegen", version.ref = "qrcodegen" }
```
In `apps/android/app/build.gradle.kts`, add inside `dependencies { ... }`:
```kotlin
    implementation(libs.qrcodegen)
```

- [ ] **Step 2: Add `PosQrColors` optical tokens to `ui/theme/PosColors.kt`**

Add to `PosColors.kt`:
```kotlin
/**
 * High-contrast optical colours for scannable VietQR codes. Kept pure dark-on-white
 * regardless of Light/Dark theme so Vietnamese bank scanners always decode reliably.
 */
@Immutable
data class PosQrColors(
    val foreground: Color,
    val background: Color,
)

private val DefaultQrColors = PosQrColors(
    foreground = Color(0xFF000000),
    background = Color(0xFFFFFFFF),
)
```
And expose on `PosTheme`:
```kotlin
    val qr: PosQrColors
        @Composable @ReadOnlyComposable get() = DefaultQrColors
```

- [ ] **Step 3: Write failing tests for new `PosApiClient` endpoints and `ErrorMessages` codes**

Add tests to `PosApiClientTest.kt` (using the existing `HttpServer` fake-server harness in that file) asserting exact HTTP method, path, JSON request body, and parsed response for:
- `GET /api/v1/tables/overview` -> `List<TableOverviewRow>` (with `current_service_sessions`)
- `GET /api/v1/store/profile` -> `StoreProfile` (both with `vietqr` populated and `vietqr: null`)
- `POST /api/v1/sales/service-sessions/dine-in` with `{"request_id":...,"table_ids":["t1","t2"]}` and empty `table_ids: []`
- `PUT /api/v1/sales/service-sessions/{id}/tables` with `{"request_id":...,"table_ids":["t3"]}`
- `PUT /api/v1/sales/service-sessions/{id}/service-mode` with `{"request_id":...,"service_mode":"DINE_IN"}`
- `POST /api/v1/sales/service-sessions/{id}/draft` with `{"request_id":...}`
- `POST /api/v1/sales/service-sessions/{id}/draft/clear` with `{"request_id":...}`
- `POST /api/v1/sales/service-sessions/{id}/withdraw-round` with `{"request_id":...,"reason":"OTHER","note":"Khach doi mon"}`
- `POST /api/v1/sales/service-sessions/{id}/merge` with `{"request_id":...,"into_service_session_id":"s2"}`
- `POST /api/v1/sales/checks/{id}/payments/manual-qr` verifying `"receipt_observed_in_bank_app":true` and `"applied_amount_vnd":45000`
- `POST /api/v1/preparation/units/cancel` verifying `"kind":"CANCELLATION"`, `"preparation_unit_ids":["u1"]`, `"reason":"CUSTOMER_REQUEST"`
- `POST /api/v1/sales/service-sessions/{id}/abandon` with explicit `"reason":"CUSTOMER_LEFT"`

Add assertions to `ErrorMessagesTest.kt` verifying all new Part 2 error codes map to distinct non-generic string resources (`TABLE_NOT_FOUND`, `DINE_IN_TABLE_SELECTION_DUPLICATE`, `DINE_IN_TABLE_NOT_FOUND`, `DINE_IN_TABLE_UNAVAILABLE`, `TAKEAWAY_TABLE_ASSIGNMENT_NOT_AVAILABLE`, `SERVICE_MODE_LOCKED`, `NEW_ORDER_DRAFT_NOT_AVAILABLE`, `NOTHING_TO_WITHDRAW`, `SESSION_MERGE_SAME_SESSION`, `SESSION_MERGE_DINE_IN_ONLY`, `SESSION_MERGE_DRAFT_PENDING`, `SESSION_MERGE_ROUND_UNSUBMITTED`, `SESSION_MERGE_RECOVERY_PENDING`, `SESSION_MERGE_OPEN_CHECK_PAID`, `MANUAL_QR_RECEIPT_CONFIRMATION_REQUIRED`, `PREPARATION_UNIT_NOT_FOUND`, `INVALID_TRANSITION`, `INVALID_PREPARATION_REASON`).

- [ ] **Step 4: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.PosApiClientTest" --tests "com.laffy.openpos.core.error.ErrorMessagesTest"`
Expected: FAIL with unresolved symbols on `PosApi` / `ApiModels` / `R.string.error_*`.

- [ ] **Step 5: Implement `ApiModels.kt`, `PosApi.kt`, `PosApiClient.kt`, `FakePosApi.kt`, `ErrorMessages.kt`, and error strings in `strings.xml`**

In `ApiModels.kt`, add:
```kotlin
@Serializable
data class TableOccupant(
    @SerialName("service_session_id") val serviceSessionId: String,
    @SerialName("service_number") val serviceNumber: String = "",
)

@Serializable
data class TableOverviewRow(
    val id: String,
    val name: String,
    val available: Boolean = true,
    @SerialName("current_service_sessions") val currentServiceSessions: List<TableOccupant> = emptyList(),
)

@Serializable
data class VietQrBeneficiary(
    @SerialName("bank_bin") val bankBin: String,
    @SerialName("bank_short_name") val bankShortName: String = "",
    @SerialName("account_number") val accountNumber: String,
    @SerialName("account_name") val accountName: String = "",
)

@Serializable
data class StoreProfile(
    @SerialName("store_name") val storeName: String,
    val address: String = "",
    val hotline: String = "",
    @SerialName("transfer_prefix") val transferPrefix: String = "",
    val vietqr: VietQrBeneficiary? = null,
)

@Serializable
data class PaymentVoid(
    val id: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val reason: String? = null,
)

@Serializable
data class RefundCompletion(
    val id: String,
    @SerialName("completed_at") val completedAt: String? = null,
)

@Serializable
data class CheckDiscountShare(
    @SerialName("charge_allocation_id") val chargeAllocationId: String,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
)

@Serializable
data class CheckDiscount(
    val id: String,
    @SerialName("promotion_name") val promotionName: String = "",
    val scope: String = "",
    @SerialName("amount_vnd") val amountVnd: Long = 0,
    val allocations: List<CheckDiscountShare> = emptyList(),
)

@Serializable
data class ChargeAdjustment(
    val id: String,
    val kind: String = "",
    val scope: String = "",
    @SerialName("charge_allocation_id") val chargeAllocationId: String? = null,
    @SerialName("amount_vnd") val amountVnd: Long = 0,
)
```
Update existing DTOs in `ApiModels.kt`:
- `Allocation`: add `@SerialName("committed_item_id") val committedItemId: String? = null`
- `PreparationUnit`: add `@SerialName("order_item_id") val orderItemId: String? = null`
- `Payment`: add `@SerialName("transaction_reference") val transactionReference: String? = null`, `val void: PaymentVoid? = null`
- `Refund`: add `val completion: RefundCompletion? = null`
- `Check`: add `val discounts: List<CheckDiscount> = emptyList()`, `@SerialName("charge_adjustments") val chargeAdjustments: List<ChargeAdjustment> = emptyList()`
- `CompletedSale`: add `@SerialName("table_names") val tableNames: List<String> = emptyList()`

In `PosApiClient.kt`, add private `put(...)` helper (mirroring `post(...)`), all 11 new endpoint methods with private `@Serializable` request body classes, and update `abandon` to pass `reason` (default `"CUSTOMER_REQUEST"`). Keep `encodeDefaults = true` or pass `receiptObservedInBankApp: Boolean = true` explicitly so `PayManualQrBody` ALWAYS serializes `"receipt_observed_in_bank_app": true` (important: `defaultJson` does NOT have `encodeDefaults = true`, so mark `@Required` or declare without default value: `val receiptObservedInBankApp: Boolean`!).
Similarly, declare `val tableIds: List<String>` without default value on `StartDineInBody` and `SetSessionTablesBody`, and `val kind: String` without default on `CancelUnitsBody`, so kotlinx.serialization always emits `"table_ids": []` and `"kind": "CANCELLATION"`.

In `ErrorMessages.kt` and `strings.xml`, add all 18 error codes with exact Vietnamese copy from `apps/web/src/lib/error-messages.ts` (plus `MANUAL_QR_RECEIPT_CONFIRMATION_REQUIRED` -> `"Cần xác nhận đã thấy tiền vào tài khoản trước khi ghi nhận VietQR."`).

Update `FakePosApi.kt` with all 11 new handlers and updated `abandon` signature.

- [ ] **Step 6: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.*" --tests "com.laffy.openpos.core.error.*"`
Expected: PASS

- [ ] **Step 7: Commit**

```powershell
git add apps/android/gradle/libs.versions.toml apps/android/app/build.gradle.kts apps/android/app/src/main/java/com/laffy/openpos/ui/theme/PosColors.kt apps/android/app/src/main/java/com/laffy/openpos/core/ apps/android/app/src/main/res/values/strings.xml apps/android/app/src/test/java/com/laffy/openpos/
git commit -m "feat(android): add Part 2 API endpoints, models, error messages, and qrcodegen dep"
```

---

### Task 2: Pure Rules — Floor, Unassigned Orders, Dine-in Status, Dine-in Request IDs, and Mixed Pending Orders

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/rules/Floor.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/rules/Unassigned.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/DineIn.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/DineInIds.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/PendingOrders.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/tables/rules/FloorTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/tables/rules/UnassignedTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/DineInTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/DineInIdsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/PendingOrdersTest.kt`

**Interfaces:**
- Consumes: `ApiModels` (`TableOverviewRow`, `ServiceSession`, `Check`), `Phase.kt` (`PosPhase`, `Progress`, `listLiveChecks`, `selectOpenCheck`, `hasUnsubmittedWork`, `preparationProgress`, `derivePosPhase`, `parseInstant`).
- Produces:
  - `Floor.kt`: `enum class TableCardState { FREE, OCCUPIED, UNAVAILABLE }`, `FloorOccupant(sessionId, serviceNumber)`, `FloorTable(id, name, available, occupants, state)`, `FloorStats(total, free, occupied, unavailable, occupancyPercent)`, `tableCardState(row)`, `toFloorTables(rows)`, `floorStats(tables)`, `toggleSelection(ids, id)`.
  - `Unassigned.kt`: `UnassignedOrder(sessionId, serviceNumber, minutes)`, `unassignedOrders(sessions, nowMs)`.
  - `DineIn.kt`: `enum class ServiceMode { TAKEAWAY, DINE_IN }`, `enum class PaymentMethod { CASH, MANUAL_QR }`, `DineInStatus(draftItemCount, hasEditableDraft, hasUnsubmittedWork, openCheck, hasMultipleOpenChecks, progress, canClose, canOrder)`, `SendPlan(commit, submit)`, `isDineIn(session)`, `hasMultipleOpenChecks(session)`, `canSwitchMode(session)`, `deriveDineInStatus(session)`, `dineInPhase(status)`, `planSendToBar(status)`, `canCollect(status)`, `needsNewRound(session)`, `sessionTableLabel(session)`, `sessionName(session)`, `paymentTableLabel(session)`.
  - `DineInIds.kt`: `DineInIds` (commit/submit/pay-by-check-and-method id state machine matching `apps/web/src/features/pos/lib/dine-in-ids.ts`), `PayRequestState(id, method)`, `nextPayRequestId(state, method, mint)`.
  - `PendingOrders.kt`: `PendingOrder` gains `val tableLabel: String? = null` (`null` for takeaway, `"Bàn 1, Bàn 2"` or `"Chưa có bàn"` for dine-in); `toPendingOrders` includes both takeaway and dine-in.

- [ ] **Step 1: Write failing unit tests for `Floor`, `Unassigned`, `DineIn`, `DineInIds`, and `PendingOrders`**

Create:
- `FloorTest.kt`: tests `FREE`, `OCCUPIED` (available & unavailable-with-occupants), `UNAVAILABLE`, `floorStats` counts & occupancy percentage (including 0 tables -> 0%), `toggleSelection`.
- `UnassignedTest.kt`: filters only `ACTIVE` `DINE_IN` with empty `tables`, sorts oldest-first by `createdAt`, computes `minutes` clamped >= 0.
- `DineInTest.kt`: `deriveDineInStatus` across fresh session, drafting, committed-unsubmitted, submitted-unpaid, paid-in-preparation, ready-to-close (including pending refund blocking close), multiple open checks; `dineInPhase` precedence; `planSendToBar`; `canCollect` blocked when draft has items or multiple open checks; `needsNewRound`; `canSwitchMode`; `sessionTableLabel` / `sessionName` / `paymentTableLabel`.
- `DineInIdsTest.kt`: commit id reused until `commitDone` or draft failure; submit id reused until `submitDone`; `payForCheck` keeps id for same check and mints fresh for new check; `payId` keeps id for same method and mints fresh when switching `CASH <-> MANUAL_QR`; `finishPayment` clears only pay ids; `sessionChanged` clears all.
- Update `PendingOrdersTest.kt`: update existing "filters out dine-in" assertion to verify dine-in sessions ARE included, labelled with `tableLabel` (`"Bàn 3"` or `"Chưa có bàn"`), mapped through `dineInPhase`, and sorted into the same priority buckets.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.tables.rules.*" --tests "com.laffy.openpos.feature.sales.rules.*"`
Expected: FAIL (missing new files and `tableLabel` property).

- [ ] **Step 3: Implement `Floor.kt`, `Unassigned.kt`, `DineIn.kt`, `DineInIds.kt`, and update `PendingOrders.kt`**

Implement `Floor.kt`:
```kotlin
package com.laffy.openpos.feature.tables.rules

import com.laffy.openpos.core.network.TableOverviewRow

enum class TableCardState { FREE, OCCUPIED, UNAVAILABLE }

data class FloorOccupant(
    val sessionId: String,
    val serviceNumber: String,
)

data class FloorTable(
    val id: String,
    val name: String,
    val available: Boolean,
    val occupants: List<FloorOccupant>,
    val state: TableCardState,
)

data class FloorStats(
    val total: Int,
    val free: Int,
    val occupied: Int,
    val unavailable: Int,
) {
    val occupancyPercent: Int
        get() = if (total > 0) (occupied * 100 + total / 2) / total else 0
}

fun tableCardState(row: TableOverviewRow): TableCardState = when {
    row.currentServiceSessions.isNotEmpty() -> TableCardState.OCCUPIED
    row.available -> TableCardState.FREE
    else -> TableCardState.UNAVAILABLE
}

fun toFloorTables(rows: List<TableOverviewRow>): List<FloorTable> =
    rows.filter { it.id.isNotBlank() }.map { row ->
        FloorTable(
            id = row.id,
            name = row.name,
            available = row.available,
            occupants = row.currentServiceSessions
                .filter { it.serviceSessionId.isNotBlank() }
                .map { FloorOccupant(it.serviceSessionId, it.serviceNumber) },
            state = tableCardState(row),
        )
    }

fun floorStats(tables: List<FloorTable>): FloorStats = FloorStats(
    total = tables.size,
    free = tables.count { it.state == TableCardState.FREE },
    occupied = tables.count { it.state == TableCardState.OCCUPIED },
    unavailable = tables.count { it.state == TableCardState.UNAVAILABLE },
)

fun toggleSelection(ids: List<String>, id: String): List<String> =
    if (id in ids) ids.filterNot { it == id } else ids + id
```

Implement `Unassigned.kt`, `DineIn.kt`, `DineInIds.kt`, and update `PendingOrders.kt` mirroring `apps/web/src/features/pos/lib/dine-in.ts`, `dine-in-ids.ts`, `pending-orders.ts`, and `apps/web/src/features/tables/lib/unassigned.ts`.

Note: In `DineIn.kt`, `sessionTableLabel(session)` returns `names.joinToString(", ")` when non-empty, or `null` — wait: keep pure string constant or return `names.joinToString(", ").ifEmpty { UNASSIGNED_TABLE_LABEL }` (`"Chưa có bàn"`), and keep `paymentTableLabel(session): String?` returning `null` when no tables are assigned (so `PaymentDialog` falls back to `R.string.sales_order_number` cleanly).

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.tables.rules.*" --tests "com.laffy.openpos.feature.sales.rules.*"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/tables/rules/ apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/ apps/android/app/src/test/java/com/laffy/openpos/feature/tables/rules/ apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/
git commit -m "feat(android): add floor, dine-in status, dine-in ids, and mixed pending rules"
```

---

### Task 3: Pure Rules — Session Actions, Withdraw Round, Cancel Unit, and `MERGED` Follow

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/SessionActions.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/WithdrawRound.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CancelUnit.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/Phase.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/SessionActionsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/WithdrawRoundTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CancelUnitTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/PhaseTest.kt`

**Interfaces:**
- Consumes: `ApiModels` (`ServiceSession`, `Check`, `PreparationUnit`), `Phase.kt`, `DineIn.kt` (`isDineIn`, `sessionName`).
- Produces:
  - `SessionActions.kt`:
    - `enum class CancelAction { ABANDON_TAKEAWAY, CLEAR_DRAFT, ABANDON_TABLE }`
    - `enum class CancelSurface { DRAFT, CHECK, DINE_IN_PANEL }`
    - `holdsMoneyWithoutOrder(session): Boolean`
    - `cancelActionFor(session, surface): CancelAction?`
    - `canWithdrawRound(session, hasSendError): Boolean`
    - `withdrawRoundIsPaid(session): Boolean`
    - `selectCancellableQueuedUnits(session): List<PreparationUnit>`
    - `MergeCandidate(sessionId, tableLabel, rounds, openTotalVnd)`, `toMergeCandidate(session)`, `mergeCandidates(self, active)`
    - `sealed interface SessionPointerAction { data object Keep; data object Drop; data class Follow(val sessionId: String) }`
    - `nextSessionPointer(session, isNotFoundError, hasAnyError): SessionPointerAction`
    - `TableSnapshot(label, tableIds)`, `tableSnapshot(session)`
    - `PendingFollow(fromLabel, absorbedTableIds, intoSessionId)`, `extendFollow(current, absorbed, intoSessionId)`
    - `mergedSurvivorId(session): String?`
    - `FollowNoticeData(fromLabel: String?, intoLabel: String)`, `resolveFollowNotice(fromLabel, into, absorbedTableIds): FollowNoticeData?`
  - `WithdrawRound.kt`: `WITHDRAW_REASONS`, `DEFAULT_WITHDRAW_REASON`, `WITHDRAW_REASON_OTHER`, `WITHDRAW_NOTE_MAX_LENGTH`, `withdrawNoteLength(note)`, `canConfirmWithdraw(reason, note)`.
  - `CancelUnit.kt`: `CANCEL_UNIT_REASONS`, `DEFAULT_CANCEL_UNIT_REASON`, `CANCEL_UNIT_REASON_OTHER`, `CANCEL_UNIT_NOTE_MAX_LENGTH`, `canConfirmCancelUnit(reason, note)`.

- [ ] **Step 1: Write failing unit tests for `SessionActions`, `WithdrawRound`, `CancelUnit`, and updated `canAbandon`**

Create:
- `SessionActionsTest.kt`:
  - `holdsMoneyWithoutOrder` true for takeaway with `effectiveReceivedVnd > 0` or `pendingRefundVnd > 0` and no orders; false for dine-in or when orders exist.
  - `cancelActionFor` matrix across all 3 surfaces × takeaway/dine-in × empty/draft/committed/ordered.
  - `canWithdrawRound` and `withdrawRoundIsPaid`.
  - `selectCancellableQueuedUnits`: returns `QUEUED` units whose owning live check holds no money; excludes `IN_PROGRESS`/`FULFILLED`/`CANCELLED` units; excludes units on checks with `effectiveReceivedVnd > 0` or `pendingRefundVnd > 0`; falls back to checking all live checks when `orderItemId` is absent.
  - `mergeCandidates`: excludes self, non-active, and takeaway sessions; sums open checks' `balanceVnd`.
  - `nextSessionPointer`, `extendFollow` (chained merges accumulate `absorbedTableIds` and keep original `fromLabel`), `resolveFollowNotice` (excludes absorbed tables from survivor label so Bàn 4 merged into Bàn 3 yields `fromLabel = "Bàn 4"`, `intoLabel = "Bàn 3"`).
- `WithdrawRoundTest.kt`: all 4 reasons, `OTHER` requires 1..500 code points (including surrogate-pair emoji check via `String.codePointCount`), non-`OTHER` allows empty note.
- `CancelUnitTest.kt`: all 4 reasons, `OTHER` requires 1..500 code points.
- `PhaseTest.kt`: add case where a `Refund` has `completion != null` (even if `state` is null) vs `completion == null && state == "PENDING"`.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.rules.*"`
Expected: FAIL (missing `SessionActions`, `WithdrawRound`, `CancelUnit`).

- [ ] **Step 3: Implement `SessionActions.kt`, `WithdrawRound.kt`, `CancelUnit.kt`, and update `Phase.kt`**

Update `Phase.kt`'s `canAbandon`:
```kotlin
fun canAbandon(session: ServiceSession?): Boolean {
    if (session == null || session.state != SESSION_ACTIVE) return false
    if (session.orders.isNotEmpty()) return false

    return session.checks.all { check ->
        check.effectiveReceivedVnd == 0L &&
            check.pendingRefundVnd == 0L &&
            check.refunds.all { refund ->
                refund.completion != null || refund.state == REFUND_COMPLETED
            }
    }
}
```
Implement `SessionActions.kt`, `WithdrawRound.kt`, and `CancelUnit.kt` with exact parity to `apps/web/src/features/pos/lib/session-actions.ts`, `withdraw-round.ts`, and `CANCEL_UNIT_REASONS`.
Use `trimmed.codePointCount(0, trimmed.length)` for Unicode code-point counting on JVM/Android 24+.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.rules.*"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/ apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/
git commit -m "feat(android): add session action, withdraw round, cancel unit, and merge follow rules"
```

---

### Task 4: Offline VietQR Engine & Compose `Canvas` Renderer

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/VietQr.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/PaymentQr.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/QrConfirm.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/VietQrCode.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/vietqr/VietQrTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/vietqr/PaymentQrTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/vietqr/QrConfirmTest.kt`

**Interfaces:**
- Consumes: `ApiModels` (`VietQrBeneficiary`, `Check`), `io.nayuki.qrcodegen.QrCode`, `PosTheme.qr`.
- Produces:
  - `VietQr.kt`: `crc16Ccitt(input: String): String`, `buildVietQrPayload(bin: String, accountNumber: String, amountVnd: Long, reference: String): String`
  - `PaymentQr.kt`:
    ```kotlin
    sealed interface PaymentQr {
        data object Unconfigured : PaymentQr
        data object NeedsCommit : PaymentQr
        data class Ready(
            val payload: String,
            val bankShortName: String,
            val accountNumber: String,
            val accountName: String,
            val reference: String,
            val amountVnd: Long,
        ) : PaymentQr
    }
    fun buildPaymentQr(beneficiary: VietQrBeneficiary?, check: Check?, isCommitted: Boolean): PaymentQr
    fun withSnapshotAmount(check: Check?, snapshotVnd: Long): Check?
    ```
  - `QrConfirm.kt`: `const val QR_CONFIRM_GUARD_MS = 1_000L`, `enum class QrAction { PREPARE, CONFIRM, IGNORE }`, `decideQrAction(qr: PaymentQr, isCommitted: Boolean, guarded: Boolean): QrAction`
  - `VietQrCode.kt`: `@Composable fun VietQrCode(payload: String, size: Dp = 208.dp, modifier: Modifier = Modifier)`

- [ ] **Step 1: Write failing unit tests for `VietQr`, `PaymentQr`, and `QrConfirm`**

Create `VietQrTest.kt` with exact verified vectors from `apps/web/src/lib/vietqr.test.ts`:
```kotlin
@Test fun crc16CcittMatchesCheckValue() {
    assertEquals("29B1", crc16Ccitt("123456789"))
    assertEquals("FFFF", crc16Ccitt(""))
}

@Test fun buildsMbBankPayload() {
    assertEquals(
        "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
        buildVietQrPayload("970422", "0987654321", 45_000L, "MAY7K3QX9"),
    )
}

@Test fun buildsVietcombankPayload() {
    assertEquals(
        "00020101021238570010A00000072701270006970436011312345678901230208QRIBFTTA5303704540710000005802VN62120808QMABCDEF6304D318",
        buildVietQrPayload("970436", "1234567890123", 1_000_000L, "QMABCDEF"),
    )
}

@Test fun nayukiEncodesPayloadIntoQrMatrix() {
    val payload = buildVietQrPayload("970422", "0987654321", 45_000L, "MAY7K3QX9")
    val qr = QrCode.encodeText(payload, QrCode.Ecc.MEDIUM)
    assertTrue(qr.size >= 21)
}
```
Plus non-positive amount throws `IllegalArgumentException`, `PaymentQrTest` (unconfigured, needs-commit when uncommitted/zero/missing ref, ready payload, `withSnapshotAmount`), and `QrConfirmTest` (prepare/confirm/ignore matrix with `guarded = true/false`).

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.vietqr.*"`
Expected: FAIL (missing files).

- [ ] **Step 3: Implement `VietQr.kt`, `PaymentQr.kt`, `QrConfirm.kt`, and `VietQrCode.kt`**

Implement `VietQr.kt`:
```kotlin
package com.laffy.openpos.feature.vietqr

private const val NAPAS_GUID = "A000000727"
private const val SERVICE_TO_ACCOUNT = "QRIBFTTA"

private fun field(id: String, value: String): String {
    require(value.length <= 99) { "VietQR field $id is longer than 99 characters" }
    return id + value.length.toString().padStart(2, '0') + value
}

fun crc16Ccitt(input: String): String {
    var crc = 0xFFFF
    for (byte in input.toByteArray(Charsets.UTF_8)) {
        crc = crc xor ((byte.toInt() and 0xFF) shl 8)
        repeat(8) {
            crc = if ((crc and 0x8000) != 0) {
                ((crc shl 1) xor 0x1021) and 0xFFFF
            } else {
                (crc shl 1) and 0xFFFF
            }
        }
    }
    return crc.toString(16).uppercase().padStart(4, '0')
}

fun buildVietQrPayload(
    bin: String,
    accountNumber: String,
    amountVnd: Long,
    reference: String,
): String {
    require(amountVnd > 0L) { "VietQR amount must be a positive whole number of VND" }
    val beneficiary = field("00", bin) + field("01", accountNumber)
    val merchant = field("00", NAPAS_GUID) + field("01", beneficiary) + field("02", SERVICE_TO_ACCOUNT)
    val body = field("00", "01") +
        field("01", "12") +
        field("38", merchant) +
        field("53", "704") +
        field("54", amountVnd.toString()) +
        field("58", "VN") +
        field("62", field("08", reference)) +
        "6304"
    return body + crc16Ccitt(body)
}
```
Implement `PaymentQr.kt`, `QrConfirm.kt`, and `VietQrCode.kt`:
- `VietQrCode.kt` remembers `QrCode.encodeText(payload, QrCode.Ecc.MEDIUM)` keyed by `payload`, draws pure white background (`PosTheme.qr.background`), computes `quietZone = 4`, `totalModules = qr.size + quietZone * 2`, `moduleSize = canvasMinDim / totalModules`, and draws each dark module with `drawRect(color = fg, topLeft = ..., size = ...)` using `PosTheme.qr.foreground`. No `Bitmap` created.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.vietqr.*"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/vietqr/ apps/android/app/src/test/java/com/laffy/openpos/feature/vietqr/
git commit -m "feat(android): add offline VietQR payload engine and Canvas renderer"
```

---

### Task 5: `SaleStore` Evolution — Tables, Store Profile, Mode Switch, `ensureDraft`, and `MERGED` Follow

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt`

**Interfaces:**
- Consumes: `PosApi` (all Task 1 methods), `Floor.kt` (`FloorTable`, `toFloorTables`), `Unassigned.kt` (`UnassignedOrder`, `unassignedOrders`), `DineIn.kt` (`ServiceMode`, `PaymentMethod`, `isDineIn`, `needsNewRound`, `canSwitchMode`), `SessionActions.kt` (`FollowNoticeData`, `PendingFollow`, `TableSnapshot`, `tableSnapshot`, `extendFollow`, `mergedSurvivorId`, `resolveFollowNotice`).
- Produces on `SaleState`:
  - `tables: List<FloorTable> = emptyList()`
  - `tablesLoaded: Boolean = false`
  - `storeProfile: StoreProfile? = null`
  - `sessions: List<ServiceSession> = emptyList()` (raw active sessions for `mergeCandidates`)
  - `unassigned: List<UnassignedOrder> = emptyList()`
  - `preferredMode: ServiceMode = ServiceMode.TAKEAWAY`
  - `preferredPaymentMethod: PaymentMethod = PaymentMethod.CASH`
  - `followNotice: FollowNoticeData? = null`
  - `val activeMode: ServiceMode get() = if (session != null) (if (isDineIn(session)) ServiceMode.DINE_IN else ServiceMode.TAKEAWAY) else preferredMode`
- Produces on `SaleStore`:
  - `setPreferredPaymentMethod(method: PaymentMethod)`
  - `suspend fun switchMode(mode: ServiceMode): Boolean`
  - `suspend fun ensureStoreProfile()`
  - `suspend fun refreshTablesAndSessions()`
  - `fun openMergedSurvivor(survivor: ServiceSession)` (sets active pointer + updates state immediately)
  - `fun applySession(session: ServiceSession)` (now handles `MERGED` follow!)
  - `fun dismissFollowNotice()`
  - `suspend fun abandon(reason: String = "CUSTOMER_REQUEST"): Boolean`
  - `addItem(...)` starts takeaway or unassigned dine-in according to `preferredMode`, calls `startNewDraft` when `needsNewRound(session)` (retrying once on `NEW_ORDER_DRAFT_NOT_AVAILABLE`), and retries once on survivor when `409` indicates `MERGED`.

- [ ] **Step 1: Write failing tests in `SaleStoreTest.kt`**

Add unit tests covering:
1. `refresh(setOf("tables"))` fetches `tablesOverview()` and populates `state.tables` without refetching `sellableMenu`.
2. `refresh(ALL_TOPICS)` fetches `storeProfile()` alongside menu/shift/sessions/tables, and populates `unassigned` from unassigned dine-in sessions.
3. `switchMode(ServiceMode.DINE_IN)` when idle updates `preferredMode`; subsequent `addItem` calls `startDineIn(emptyList(), reqId)` instead of `startTakeaway`.
4. `switchMode(ServiceMode.DINE_IN)` when an uncommitted takeaway session exists calls `setServiceMode(id, "DINE_IN", reqId)`.
5. `addItem` on a dine-in session with `draft = null` (between rounds) calls `startNewDraft` first, then `addItem`. If `startNewDraft` returns `409 NEW_ORDER_DRAFT_NOT_AVAILABLE`, re-reads the session and retries `addItem` once.
6. Active dine-in session stays alive (not dropped by `isSessionGone`) across refreshes.
7. When refresh or 409 reread returns `state = "MERGED"` with `mergedInto = "s2"`, `SaleStore` updates `prefs.activeSessionId = "s2"`, fetches `"s2"`, and sets `followNotice = FollowNoticeData(fromLabel = "Bàn 4", intoLabel = "Bàn 3")` (excluding Bàn 4 from the survivor's label).
8. When `addItem` gets `409` because another terminal merged the session, `SaleStore` follows the survivor and retries `addItem` once on the survivor.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.SaleStoreTest"`
Expected: FAIL.

- [ ] **Step 3: Implement `SaleStore.kt` updates**

Key details to get right in `SaleStore.kt`:
- Inject `private val nowMs: () -> Long = System::currentTimeMillis` (with default parameter so existing callers/tests compile without breakage) for `unassignedOrders(sessions, nowMs())`.
- `refresh(topics)`:
  - `readTables = TOPIC_TABLES in topics || TOPIC_SALES in topics`
  - `readProfile = topics == ALL_TOPICS` (initial load, foreground, reconnect recovery)
  - `ensureStoreProfile()` fetches `storeProfile()` if `_state.value.storeProfile == null`, guarded by `epoch`.
- Track `lastActiveSnapshot: TableSnapshot?` whenever `_state.value.session` is `ACTIVE`, and `pendingFollow: PendingFollow?`.
- Replace `isSessionGone(session)`:
  - `MERGED` with non-blank `mergedInto` -> trigger `followMergedSession(mergedSession, epochAtStart)`: update `pendingFollow = extendFollow(pendingFollow, lastActiveSnapshot, intoId)`, set `prefs.activeSessionId = intoId`, clear pending ids for old id, fetch survivor `api().session(intoId)` and when `ACTIVE`, compute `resolveFollowNotice(pendingFollow.fromLabel, survivor, pendingFollow.absorbedTableIds)` and clear `pendingFollow`.
  - Otherwise gone iff `session.state != "ACTIVE"` (drop the Part 1 `serviceMode != TAKEAWAY` rejection!).
- In `addItem`:
  - If `session == null`: use `startDineIn(emptyList(), reqId)` when `preferredMode == ServiceMode.DINE_IN`, else `startTakeaway(reqId)`.
  - If existing session has `needsNewRound(currentSession)`: call `client.startNewDraft(sessionId, newId())`; if it throws `PosApiException` with `code == "NEW_ORDER_DRAFT_NOT_AVAILABLE"`, re-read `client.session(sessionId)` and proceed to `addItem` once if editable draft now exists.
  - On `409` during `addItem` / `startNewDraft`, check `rereadActiveSessionAfterError`: if the active pointer followed a `MERGED` survivor (different `currentActiveSessionId()`), retry adding the item once on the survivor session!
- Update `clearInMemoryState()` to reset `lastActiveSnapshot = null` and `pendingFollow = null`.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.SaleStoreTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt
git commit -m "feat(android): extend SaleStore for tables, store profile, dine-in rounds, and merge follow"
```

---

### Task 6: `DineInController` — Send to Bar, Tables, Merge, Clear Draft, Withdraw Round, Cancel Unit

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/DineInController.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/dinein/DineInControllerTest.kt`

**Interfaces:**
- Consumes: `SaleStore` (`state`, `command`, `applySession`, `openMergedSurvivor`, `refreshTablesAndSessions`, `showNotice`, `dismissNotice`, `abandon`), `DineIn.kt`, `DineInIds.kt`, `CheckoutController.COMMIT_FAILURE_CODES`, `CheckoutController.SUBMIT_ALREADY_DONE_CODES`.
- Produces:
  ```kotlin
  data class DineInUiState(
      val sending: Boolean = false,
      @StringRes val sendError: Int? = null,
      val mutating: Boolean = false,
  )

  class DineInController(
      private val store: SaleStore,
      private val newId: () -> String,
      private val scope: CoroutineScope,
  ) {
      val state: StateFlow<DineInUiState>
      suspend fun sendToBar(): Boolean
      fun clearSendError()
      suspend fun openTable(tableIds: List<String>, requestId: String): Result<ServiceSession>
      suspend fun setTables(sessionId: String, tableIds: List<String>, requestId: String): Result<ServiceSession>
      suspend fun clearDraft(): Boolean
      suspend fun abandonTable(): Boolean
      suspend fun mergeInto(intoSessionId: String): Result<ServiceSession>
      suspend fun withdrawRound(reason: String, note: String?): Result<ServiceSession>
      suspend fun cancelUnit(unitId: String, reason: String, note: String?): Result<Unit>
      fun reset()
  }
  ```

- [ ] **Step 1: Write failing tests in `DineInControllerTest.kt`**

Test cases:
1. `sendToBar()` with editable draft calls `commit` then `submit`, preserves `commitId` on network retry, clears `commitId` on `COMMIT_FAILURE_CODES` and surfaces error via `store.state.value.notice` (not `sendError`).
2. `sendToBar()` when `commit` succeeds and `submit` fails sets `state.sendError`, keeps `submitId`, and next `sendToBar()` retries `submit` ONLY with the same `submitId`!
3. `sendToBar()` treats `NOTHING_TO_SUBMIT` as success and clears `sendError` and `submitId`.
4. `withdrawRound(reason, note)` sends `request_id` (reused on retry of same fingerprint, minted fresh if reason/note changes), clears `sendError` on success, keeps `sendError` on failure.
5. `mergeInto(intoSessionId)` calls `mergeSessions`, reuses `request_id` on retry for same target, updates active pointer to survivor via `store.openMergedSurvivor(survivor)`, and refreshes tables/sessions.
6. `clearDraft()` calls `clearDraft` with retryable `request_id` and updates active session.
7. `cancelUnit(unitId, reason, note)` calls `cancelPreparationUnit` with retryable `request_id` and refreshes active session + sessions.
8. Switching active session resets `DineInIds` and clears `sendError`.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.dinein.DineInControllerTest"`
Expected: FAIL (missing `DineInController`).

- [ ] **Step 3: Implement `DineInController.kt`**

Key details:
- Collect `store.state` on `scope` with `CoroutineStart.UNDISPATCHED` so changing `session?.id` immediately resets `ids = sessionChanged()`, clears `sendError`, and clears per-command retryable fingerprints (`clearDraft`, `withdraw`, `merge`, `cancelUnit`).
- Use a small private `RetryableRequestId(newId)` helper keyed by command fingerprint (`"$sessionId|$reason|${note.orEmpty()}"`), identical to Web's `createRequestIds()`.
- Every API call goes through `store.command { api -> ... }`; when `command` returns `null` (another command already running), return failure / false without mutating ids.
- After `openTable`, `setTables`, `mergeInto`, `abandonTable`, `cancelUnit`: launch `store.refreshTablesAndSessions()` so `TablesScreen` and `PendingOrdersSheet` update immediately even before the next `/changes` wakeup.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.dinein.DineInControllerTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/DineInController.kt apps/android/app/src/test/java/com/laffy/openpos/feature/dinein/DineInControllerTest.kt
git commit -m "feat(android): add DineInController for rounds, tables, merge, withdraw, and unit cancel"
```

---

### Task 7: Unified `CheckoutController` (Takeaway + Dine-in, Cash + Offline VietQR)

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CheckoutIds.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/CheckoutController.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CheckoutIdsTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/checkout/CheckoutControllerTest.kt`

**Interfaces:**
- Consumes: `SaleStore`, `DineIn.kt` (`isDineIn`, `deriveDineInStatus`, `canCollect`, `PaymentMethod`, `paymentTableLabel`), `PaymentQr.kt` (`PaymentQr`, `buildPaymentQr`, `withSnapshotAmount`), `CheckoutIds.kt`.
- Produces:
  ```kotlin
  data class PaymentSnapshot(val checkId: String, val balanceVnd: Long)
  fun isPaymentSnapshotStale(captured: PaymentSnapshot?, current: Check?): Boolean

  sealed interface CheckoutState {
      data object Closed : CheckoutState
      data class Collecting(
          val isDineIn: Boolean,
          val serviceNumber: String?,
          val tableLabel: String?,
          val method: PaymentMethod,
          val isCommitted: Boolean,
          val totalVnd: Long,
          val tenderedVnd: Long,
          val qr: PaymentQr,
          val working: Boolean,
          val outcomeUnknown: Boolean,
          @StringRes val message: Int?,
      ) : CheckoutState
      data class Paid(
          val isDineIn: Boolean,
          val method: PaymentMethod,
          val appliedVnd: Long,
          val changeVnd: Long,
          val submit: SubmitStatus?, // null for dine-in
          @StringRes val submitError: Int?,
      ) : CheckoutState
  }
  ```
  Methods on `CheckoutController`:
  - `open(initialMethod: PaymentMethod = store.state.value.preferredPaymentMethod)`
  - `selectMethod(method: PaymentMethod)`
  - `setTender(vnd: Long)`
  - `suspend fun prepareQr()` (Takeaway drafting explicit commit-only for VietQR)
  - `suspend fun confirm()` (dispatches Cash vs Manual QR based on current `method`)
  - `suspend fun resubmit()` (Takeaway submit retry)
  - `suspend fun submitActiveOrder()`
  - `close()`, `nextCustomer()`, `reset()`

- [ ] **Step 1: Write failing tests in `CheckoutIdsTest.kt` and `CheckoutControllerTest.kt`**

In `CheckoutIdsTest.kt`:
- Switching `PayPayload` from `PaymentMethod.CASH` to `PaymentMethod.MANUAL_QR` for the same `checkId` and `appliedVnd` mints a NEW `request_id`.
- Retrying the same `(method, checkId, appliedVnd, tenderedVnd)` returns the SAME `request_id`.

In `CheckoutControllerTest.kt`, keep all existing takeaway cash tests passing (updating state constructors if needed) AND add new tests for:
1. Takeaway VietQR flow: `open(MANUAL_QR)` starts in `NeedsCommit`; `prepareQr()` runs ONLY `commit` and updates `qr` to `PaymentQr.Ready` with valid EMVCo payload & transfer reference; `confirm()` runs `payManualQr` (NOT `commit` again!) → `submit` → `CheckoutState.Paid(isDineIn = false, method = MANUAL_QR, appliedVnd = 45_000, changeVnd = 0, submit = SENT)`.
2. Takeaway VietQR `prepareQr()` when commit settles at 0 đ skips QR/payment and runs `submit` → `Paid(appliedVnd = 0)`.
3. Takeaway VietQR `outcomeUnknown` (network error mid-`payManualQr`): retrying `confirm()` resends the EXACT SAME `payRequestId`; if a background refresh reveals Check settled, recovers to `Paid` and runs `submit`.
4. Switching Cash ↔ VietQR on a committed Check mints a fresh `payRequestId` so `payManualQr` after a failed `payCash` never collides with `REQUEST_CONFLICT`.
5. Dine-in Cash flow: `open()` captures `PaymentSnapshot`, `confirm()` runs ONLY `payCash` (never `commit`, never `submit`) → `Paid(isDineIn = true, method = CASH, submit = null)`.
6. Dine-in VietQR flow: `open(MANUAL_QR)` starts directly in `PaymentQr.Ready` using `withSnapshotAmount`; `confirm()` runs ONLY `payManualQr` → `Paid(isDineIn = true, method = MANUAL_QR, submit = null)`.
7. Dine-in stale snapshot (`isPaymentSnapshotStale`): if another terminal adds a round changing `openCheck.balanceVnd` while the dialog is open, routine background refresh does NOT redraw `totalVnd`/`qr` mid-scan; when cashier taps `confirm()`, controller refuses payment, clears `tenderedVnd`, updates `totalVnd` and `qr` to the new balance, and sets `message = R.string.checkout_dine_in_total_changed`.
8. `open()` triggers lazy `store.ensureStoreProfile()` when `storeProfile == null`, updating `qr` from `Unconfigured` to `Ready`/`NeedsCommit` once loaded.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.rules.CheckoutIdsTest" --tests "com.laffy.openpos.feature.checkout.CheckoutControllerTest"`
Expected: FAIL.

- [ ] **Step 3: Update `CheckoutIds.kt` and `CheckoutController.kt`**

Update `PayPayload` in `CheckoutIds.kt`:
```kotlin
data class PayPayload(
    val method: PaymentMethod = PaymentMethod.CASH,
    val checkId: String,
    val appliedVnd: Long,
    val tenderedVnd: Long = 0L,
)
```
Update `CheckoutController.kt`:
- Store `private var dineInSnapshot: PaymentSnapshot? = null` (non-null only when opened for a dine-in Session).
- `onSaleStateChanged`:
  - Keep existing session-change reset.
  - When `Collecting` and `!working && !inFlight`:
    - If `storeProfile` arrived/changed, rebuild `qr` with the new beneficiary (keeping `dineInSnapshot` amount for dine-in!).
    - For Takeaway, keep the Part 1 live total-change check.
    - For Dine-in, DO NOT overwrite `totalVnd` / `qr` on routine refreshes (preserving `withSnapshotAmount` stability under a scanning customer); only close if `session == null` or `openCheck == null` (unless `outcomeUnknown` recovery sees settled payment!).
- `prepareQr()`:
  - Guarded by `inFlight`, takeaway `DRAFTING` only.
  - Runs `commit` with `ids.commitId()`, applies committed session, handles 0 đ zero-bill auto-submit, otherwise updates `Collecting` with `isCommitted = true`, `totalVnd = openCheck.balanceVnd`, `qr = buildPaymentQr(...)`.
- `confirm()`:
  - If `method == PaymentMethod.MANUAL_QR`:
    - If `!isCommitted && !isDineIn`: delegate to `prepareQr()`.
    - Otherwise validate dine-in snapshot (`isPaymentSnapshotStale` → update snapshot, clear tender, set `R.string.checkout_dine_in_total_changed`, return) and run `executePay(PayPayload(MANUAL_QR, checkId, balanceVnd, 0L), ...)`.
  - If `method == PaymentMethod.CASH`:
    - Takeaway: existing `commit` (if drafting) → balance drift check → `executePay(CASH)`.
    - Dine-in: validate `isPaymentSnapshotStale` → `executePay(CASH)` (never commit, never submit!).
- In `executePay`: dispatch `api.payCash(...)` vs `api.payManualQr(...)` based on `payload.method`; for dine-in, transition directly to `CheckoutState.Paid(isDineIn = true, method = payload.method, appliedVnd = ..., changeVnd = ..., submit = null, submitError = null)` without calling `runSubmit`.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.rules.CheckoutIdsTest" --tests "com.laffy.openpos.feature.checkout.CheckoutControllerTest"`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CheckoutIds.kt apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/CheckoutController.kt apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CheckoutIdsTest.kt apps/android/app/src/test/java/com/laffy/openpos/feature/checkout/CheckoutControllerTest.kt
git commit -m "feat(android): unify CheckoutController for takeaway/dine-in and cash/VietQR"
```

---

### Task 8: Shared `PosTopBar`, Floor UI (`TablesScreen` & Dialogs), Pending & Completed Sale Polish

**Files:**
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TableCard.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/OpenTableDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/SessionPickerDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersSheet.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/CompletedSaleDialog.kt`

**Interfaces:**
- Consumes: `Floor.kt`, `Unassigned.kt`, `PendingOrders.kt`, `PosModalDialog` / `PosChoiceTile` / `PosNoticeBanner` / `PosPrimaryButton` / `PosTheme` / `PosSpacing`.
- Produces:
  - `enum class PosTab { SALES, TABLES }`
  - `PosTopBar(activeTab, occupiedTableCount, pendingCount, staffName, onSelectTab, onOpenPending, onLock)` + `@Preview`
  - `TablesScreen(tables, tablesLoaded, unassigned, shiftOpen, connected, busy, onOpenTable, onEnterSession)`
  - `OpenTableDialog(initialTableId, tables, busy, errorRes, onConfirm, onDismiss)`
  - `SessionPickerDialog(table, canOpenNew, onPickSession, onOpenNew, onDismiss)`

- [ ] **Step 1: Add all remaining Part 2 Vietnamese strings to `res/values/strings.xml`**

Add strings for:
- Top bar: `sales_tab_tables` (`"Bàn"`), `sales_tab_tables_count` (`"Bàn (%1$d)"`)
- Floor screen: `tables_title` (`"Sơ đồ bàn"`), `tables_kpi_free` (`"Trống: %1$d"`), `tables_kpi_occupied` (`"Đang ngồi: %1$d"`), `tables_kpi_unavailable` (`"Tạm ngưng: %1$d"`), `tables_kpi_occupancy` (`"Công suất: %1$d%% (%2$d/%3$d)"`), `tables_no_shift_banner` (`"Chưa có ca bán hàng mở. Mở ca trên web để nhận khách tại bàn."`), `tables_empty` (`"Chưa có bàn nào."`), `tables_loading` (`"Đang tải sơ đồ bàn…"`), `tables_status_free` (`"Trống"`), `tables_status_occupied` (`"Có khách"`), `tables_status_unavailable` (`"Tạm ngưng"`), `tables_unassigned_title` (`"Đơn chưa có bàn (%1$d)"`), `tables_unassigned_chip` (`"#%1$s · %2$d phút"`), `tables_unassigned_chip_now` (`"#%1$s · Vừa xong"`), `tables_open_title` (`"Mở bàn"`), `tables_open_subtitle` (`"Chọn bàn khách ngồi. Có thể chọn thêm bàn trống để ghép."`), `tables_open_confirm` (`"Mở bàn (%1$d)"`), `tables_picker_title` (`"%1$s đang có %2$d phiên"`), `tables_picker_open_new` (`"Mở phiên mới tại bàn này"`).
- Dine-in panel & dialogs: `mode_dine_in` (`"Tại chỗ"`), `mode_takeaway` (`"Mang về"`), `mode_locked_hint`, `sales_action_new_order` (`"Đơn mới"`), `dine_in_select_table` (`"Chọn bàn"`), `dine_in_change_table` (`"Đổi bàn"`), `dine_in_no_table` (`"Chưa có bàn"`), `dine_in_subtitle` (`"#%1$s · Khách dùng tại chỗ"`), `dine_in_merge` (`"Gộp bàn"`), `dine_in_round_drafting` (`"Lượt đang gọi"`), `dine_in_round_sent` (`"Đã gửi bếp"`), `dine_in_send_first_hint` (`"Gửi bếp lượt trước để gọi thêm"`), `dine_in_empty_round` (`"Chọn món để bắt đầu lượt mới"`), `dine_in_clear_draft_title` (`"Xóa các món đang soạn?"`), `dine_in_abandon_table` (`"Hủy bàn"`), `dine_in_abandon_session` (`"Hủy cả đơn"`), `dine_in_abandon_table_title` (`"Hủy %1$s? Bàn sẽ được trả trống."`), `dine_in_abandon_unassigned_title` (`"Hủy đơn #%1$s?"`), `dine_in_back_to_floor` (`"Về sơ đồ bàn"`), `dine_in_collect_blocked_by_draft` (`"Gửi bếp hoặc xóa món đang soạn trước khi thu tiền"`), `dine_in_multiple_open_checks` (`"Phiên này có nhiều hóa đơn đang mở. Chức năng tách hóa đơn chưa hỗ trợ ở phiên bản này, vui lòng báo quản lý."`), `dine_in_owed_label` (`"Còn phải thu"`), `dine_in_projected_bill` (`"Bill sau khi thêm món"`), `dine_in_refund_first_hint` (`"Hoàn tiền cho khách trước khi hủy đơn"`), `dine_in_follow_notice` (`"%1$s đã gộp vào %2$s"`), `dine_in_follow_notice_generic` (`"Bàn đã được gộp vào %1$s"`), `change_tables_subtitle` (`"Chọn các bàn khách đang ngồi. Cần ít nhất một bàn."`), `change_tables_save` (`"Lưu"`), `merge_title` (`"Gộp %1$s vào bàn nào?"`), `merge_empty` (`"Không có bàn nào khác đang phục vụ."`), `merge_candidate_row` (`"%1$s · %2$d đợt · %3$s"`), `merge_confirm_sentence` (`"Gộp %1$s (%2$d đợt · %3$s) vào %4$s (%5$d đợt · %6$s)?"`), `merge_confirm_button` (`"Xác nhận gộp"`), `withdraw_title` (`"Bỏ đợt chưa gửi bếp"`), `withdraw_paid_warning` (`"Đợt này đã thu tiền. Sau khi bỏ, cần hoàn tiền cho khách."`), `withdraw_confirm` (`"Bỏ đợt"`), `withdraw_reason_system_failure` (`"Lỗi gửi bếp"`), `withdraw_reason_customer_request` (`"Khách yêu cầu"`), `withdraw_reason_customer_left` (`"Khách đã rời đi"`), `withdraw_reason_other` (`"Khác"`), `withdraw_note_placeholder` (`"Ghi chú lý do"`), `cancel_unit_button` (`"Hủy món"`), `cancel_unit_title` (`"Hủy món đã gửi bếp"`), `cancel_unit_confirm` (`"Xác nhận hủy"`), `cancel_unit_reason_customer_request` (`"Khách yêu cầu"`), `cancel_unit_reason_order_entry_error` (`"Lỗi nhập đơn"`), `cancel_unit_reason_item_unavailable` (`"Món không có sẵn"`), `cancel_unit_reason_other` (`"Lý do khác"`), `cancel_unit_note_placeholder` (`"Nhập lý do hủy món (bắt buộc)"`).
- VietQR & PaymentDialog: `payment_method_cash` (`"Tiền mặt"`), `payment_method_vietqr` (`"VietQR"`), `checkout_title_generic` (`"Thanh toán"`), `checkout_subtitle_takeaway` (`"Đơn mang về #%1$s"`), `checkout_subtitle_takeaway_plain` (`"Đơn mang về"`), `checkout_subtitle_dine_in` (`"Tại chỗ #%1$s"`), `checkout_subtitle_committed` (`"%1$s · Đã chốt đơn"`), `checkout_dine_in_total_changed` (`"Số tiền cần thu đã thay đổi, vui lòng thử lại."`), `checkout_qr_unconfigured_title` (`"Chưa cấu hình VietQR"`), `checkout_qr_unconfigured_body` (`"Cấu hình tài khoản nhận chuyển khoản trên bản Web (Quản lý → Thông tin Quán & VietQR)."`), `checkout_qr_needs_commit_body` (`"Chốt đơn để tạo mã QR với đúng số tiền và mã chuyển khoản."`), `checkout_qr_prepare` (`"Chốt đơn & tạo mã QR"`), `checkout_qr_confirm` (`"Đã nhận tiền"`), `checkout_qr_transfer_content` (`"Nội dung chuyển khoản"`), `checkout_qr_paid_title` (`"Đã nhận chuyển khoản"`), `checkout_done` (`"Xong"`), `pending_mode_takeaway` (`"Mang về"`), `completed_sale_tables` (`"Bàn: %1$s"`).

- [ ] **Step 2: Create `PosTopBar.kt` (with `@Preview`)**

Build `ui/components/PosTopBar.kt` following the existing 64dp top bar layout from `SalesScreen.kt`, with two 48dp+ pill tabs (`Bán hàng` and `Bàn` / `Bàn (n)`), `Đơn chờ (n)`, staff name, and `Khóa máy`. Add a `@Preview` composable.

- [ ] **Step 3: Create `TableCard.kt`, `TablesScreen.kt`, `OpenTableDialog.kt`, `SessionPickerDialog.kt`**

- `TableCard.kt`: strictly uses `MaterialTheme.colorScheme` and `PosTheme.status` tokens, `minHeight = 136.dp`, displays table name, status chip (`Trống` / `Có khách` / `Tạm ngưng`), secondary `"Tạm ngưng"` chip when occupied-but-unavailable, and occupant `#serviceNumber` tags in `JetBrainsMono`.
- `TablesScreen.kt`: KPI strip (`Trống`, `Đang ngồi`, `Tạm ngưng`, `Công suất`), no-shift `PosNoticeBanner`, `UnassignedOrdersStrip` (`LazyRow` of 48dp+ chips), `LazyVerticalGrid(GridCells.Adaptive(minSize = 200.dp))` with `key = { it.id }`.
- `OpenTableDialog.kt`: uses `PosModalDialog`, `PosDialogHeader`, `PosChoiceTile` grid of free available tables with `initialTableId` preselected, holds one `requestId` remembered per dialog opening (reset on 409), confirms via `onConfirm(selectedIds, requestId)`.
- `SessionPickerDialog.kt`: lists occupant sessions (`#serviceNumber`) as 48dp+ buttons plus `"Mở phiên mới tại bàn này"` when `canOpenNew && table.available`.

- [ ] **Step 4: Update `PendingOrdersSheet.kt` and `CompletedSaleDialog.kt`**

- In `PendingOrdersSheet.kt`: display a mode/table label chip or subtitle (`order.tableLabel ?: stringResource(R.string.pending_mode_takeaway)`) on each row.
- In `CompletedSaleDialog.kt`: when `sale.tableNames.isNotEmpty()`, show `stringResource(R.string.completed_sale_tables, sale.tableNames.joinToString(", "))` under the title.

- [ ] **Step 5: Verify compilation and lint**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin :app:testDebugUnitTest`
Expected: PASS

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/res/values/strings.xml apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/ apps/android/app/src/main/java/com/laffy/openpos/feature/pending/
git commit -m "feat(android): add PosTopBar, floor TablesScreen, and dine-in pending/completed UI"
```

---

### Task 9: Dine-in Sales UI (`DineInPanel` + 4 Dialogs) and Unified 2-Tab `PaymentDialog`

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/ServiceModeSwitch.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInHeader.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/DineInPanel.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/ChangeTablesDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/MergeSessionDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/WithdrawRoundDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/CancelUnitDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt`

**Interfaces:**
- Consumes: `SaleState`, `DineInUiState`, `CheckoutState`, `VietQrCode`, `QR_CONFIRM_GUARD_MS`, `decideQrAction`, `DineIn.kt`, `SessionActions.kt`, `WithdrawRound.kt`, `CancelUnit.kt`, `PosModalDialog`, `PosChoiceTile`, `PosNoticeBanner`, `PosPrimaryButton`.
- Produces:
  - `OrderPanel` dispatches between takeaway and `DineInPanel`, renders `ServiceModeSwitch` at the top, and renders takeaway `Tiền mặt | VietQR` toggle in footer (defaulting new optional callbacks to no-ops so `SalesScreen` compiles cleanly until Task 10 wires them).
  - `PaymentDialog(state, onSetTender, onConfirm, onResubmit, onClose, onNextCustomer, onSelectMethod = {}, onPrepareQr = {})` (defaulting new callbacks so `OpenPosApp` compiles cleanly until Task 10 wires them).

- [ ] **Step 1: Create `ServiceModeSwitch.kt`, `DineInHeader.kt`, and `DineInPanel.kt`**

- `ServiceModeSwitch.kt`: 2-segment toggle (`Tại chỗ` | `Mang về`) using `PosChoiceTile` (min 48dp height), disables opposite segment when `locked`, plus trailing slot for `Hủy đơn` (takeaway) or `Đơn mới` (dine-in).
- `DineInHeader.kt`: `ServiceModeSwitch` + `Đơn mới`, then row with `Chọn bàn / Đổi bàn` button (showing `sessionTableLabel`), `#serviceNumber · Khách dùng tại chỗ`, and `Gộp bàn` button.
- `DineInPanel.kt`:
  - `LazyColumn(weight = 1f)` with Section 1 (`Lượt đang gọi`: draft items editable via picker/stepper, `Hủy đơn` to clear draft, `!canOrder` warning, draft estimate summary) and Section 2 (`Đã gửi bếp`: submitted allocations + progress `done/total món xong` + `selectCancellableQueuedUnits` list with `Hủy món` button).
  - Alerts: `hasMultipleOpenChecks` error banner, `dineInState.sendError` warning banner, `canWithdrawRound` destructive `Bỏ đợt chưa gửi bếp` button.
  - Financial summary (`baseCharge`, discounts, `Còn phải thu`) and `DineInActions` (`Gửi bếp`, `Thu tiền` + draft-blocking hint, `Hoàn tất`, `Hủy bàn`/`Hủy cả đơn`, `Về sơ đồ bàn`) with primary emphasis on the highest-priority enabled action (`Gửi bếp -> Thu tiền -> Hoàn tất`).

- [ ] **Step 2: Create the 4 dine-in dialogs (`ChangeTablesDialog`, `MergeSessionDialog`, `WithdrawRoundDialog`, `CancelUnitDialog`)**

- Every dialog uses `PosModalDialog`, `PosDialogHeader`, `PosDialogFooter`, `PosChoiceTile`, `PosTextField` — zero raw `Color(...)` or non-token styling, all touch targets >= 48dp.
- `ChangeTablesDialog`: holds `selected: List<String>`, shows held + `available` tables with other occupants' `#serviceNumber`, disables Save when `selected.isEmpty()`, remembers retryable `requestId` per opening.
- `MergeSessionDialog`: lists `mergeCandidates`, tapping a candidate reveals the guard sentence and `Xác nhận gộp`.
- `WithdrawRoundDialog`: shows paid-round warning when `isPaid`, radio `PosChoiceTile`s for `WITHDRAW_REASONS`, `PosTextField` + counter (`codePointCount / 500`) when `OTHER`.
- `CancelUnitDialog`: displays unit name (+ size), radio `PosChoiceTile`s for `CANCEL_UNIT_REASONS`, required `PosTextField` when `OTHER`.

- [ ] **Step 3: Update `OrderPanel.kt` and `PaymentDialog.kt`**

- `OrderPanel.kt`:
  - If `session != null && isDineIn(session)` -> render `DineInPanel`.
  - Otherwise render takeaway panel with `ServiceModeSwitch` at top; if `session == null && preferredMode == DINE_IN`, show `"Chọn bàn"` button in header; if `holdsMoneyWithoutOrder(session)`, keep `Hủy đơn` disabled and show `R.string.dine_in_refund_first_hint` banner; in takeaway `DRAFTING` footer, add 2-option `Tiền mặt | VietQR` toggle bound to `state.preferredPaymentMethod`.
- `PaymentDialog.kt`:
  - Header shows `"Thanh toán"` + contextual subtitle (`Đơn mang về #...` / `Tại chỗ #...` + ` · Đã chốt đơn`).
  - For non-zero bills, show 2-tab `Tiền mặt | VietQR` switch (disabled when `working || outcomeUnknown`).
  - Cash tab keeps existing 2-column summary + `PosNumericKeypad`.
  - VietQR tab implements all 3 `PaymentQr` states:
    - `Unconfigured`: `PosNoticeBanner` with setup instructions on Web.
    - `NeedsCommit`: explanation + primary button `"Chốt đơn & tạo mã QR"` calling `onPrepareQr()`.
    - `Ready`: 2-column landscape layout (`VietQrCode(payload, size = 220.dp)` on left; total, bank short name, account number, account holder, Transfer Reference card + table/order label on right).
    - 1-second guard: `var settledQrPayload by remember { mutableStateOf<String?>(null) }` with `LaunchedEffect(readyPayload) { settledQrPayload = null; if (readyPayload != null) { delay(QR_CONFIRM_GUARD_MS); settledQrPayload = readyPayload } }`. Primary button `"Đã nhận tiền"` is disabled while `guarded` (unless `outcomeUnknown`, where it shows `"Thử lại"`).
  - `PaidContent`:
    - Cash -> `"Đã thu tiền"` + large change due.
    - VietQR -> `"Đã nhận chuyển khoản"` + large `appliedVnd` (no change due label).
    - Zero bill -> `"Đã chốt đơn 0 đ"` + `0 đ`.
    - Shows submit status block ONLY when `state.submit != null` (takeaway).
    - Primary button: `"Khách tiếp theo"` for takeaway (`onNextCustomer`), `"Xong"` for dine-in (`onClose`).

- [ ] **Step 4: Compile and run unit tests**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin :app:testDebugUnitTest`
Expected: PASS

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/ apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt
git commit -m "feat(android): add dine-in sales UI, dialogs, and unified Cash/VietQR PaymentDialog"
```

---

### Task 10: App Wiring (`SalesScreen`, `AppContainer`, `OpenPosApp`), Docs Update, and Full Verification Gate

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- Modify: `apps/android/AGENTS.md`
- Modify: `ROADMAP.md`

**Interfaces:**
- Consumes: `SaleStore`, `DineInController`, `CheckoutController`, `PosTopBar`, `TablesScreen`, `OrderPanel`, `DineInPanel`, 4 dine-in dialogs, `PaymentDialog`, `PendingOrdersSheet`, `CompletedSaleDialog`.
- Produces: complete working Part 2 app with 2-tab navigation, full lifecycle reset on sign-out, and release-verified APK.

- [ ] **Step 1: Update `SalesScreen.kt` for dine-in workspace & session-bound dialogs**

- Remove the inline top bar and disconnected banner (lifted to `OpenPosApp` so both tabs share them).
- Accept `dineInState: DineInUiState` and expanded `SalesActions` (mode switch, payment method preference, send-to-bar, clear draft, abandon with reason, change tables, open table from idle dine-in, merge, withdraw round, cancel unit, leave to floor, dismiss follow notice).
- Show `followNotice` info banner (dismissible, auto-dismissed after 5s via `LaunchedEffect`).
- Bind every dialog (`confirmCancelRequest`, `changeTablesOpen`, `mergeOpen`, `withdrawOpen`, `cancelUnitTarget`) to the `sessionId` it opened on; drop immediately if `state.session?.id` changes.
- Menu `canPickFromMenu`: `state.canSell && (if (isDineIn(state.session)) dineInStatus.canOrder else state.phase == NO_SESSION || state.phase == DRAFTING)`.
- Menu `quantitiesByItemId`: count `session?.draft?.items` whenever `session?.draft?.state == "EDITABLE"` (both takeaway and dine-in).

- [ ] **Step 2: Wire `DineInController` into `AppContainer.kt`**

Add:
```kotlin
    val dineInController: DineInController = DineInController(
        store = saleStore,
        newId = ::newRequestId,
        scope = scope,
    )
```
And inside the `sessionManager.state.collect` sign-out handler, also call `dineInController.reset()`.

- [ ] **Step 3: Wire 2-tab shell (`Bán hàng` / `Bàn`), `PosTopBar`, `TablesScreen`, `SalesScreen`, and updated `PaymentDialog` into `OpenPosApp.kt`**

- Hold `var activeTab by remember(serverUrl) { mutableStateOf(PosTab.SALES) }`, reset to `PosTab.SALES` on `AuthState.SignedOut`.
- Render one shared `Column` inside `Scaffold`:
  1. `PosTopBar(activeTab, occupiedTableCount = saleState.tables.count { it.state == TableCardState.OCCUPIED }, pendingCount = saleState.pending.size, staffName = activeIdentity.displayName, ...)`
  2. Disconnected `PosNoticeBanner` when `!saleState.connected`
  3. Content area (`Modifier.weight(1f)`): `SalesScreen(...)` when `activeTab == PosTab.SALES`, or `TablesScreen(...)` when `activeTab == PosTab.TABLES`.
- Selecting a table/session on `TablesScreen` or selecting an order in `PendingOrdersSheet` opens that session and sets `activeTab = PosTab.SALES`.
- Leaving a dine-in session (`onLeaveToFloor`) calls `saleStore.hold()` and sets `activeTab = PosTab.TABLES`.
- Abandoning a seated table (`abandonTable()` when session held tables) or dismissing `CompletedSaleDialog` when `sale.serviceMode == "DINE_IN" && sale.tableNames.isNotEmpty()` sets `activeTab = PosTab.TABLES`.
- Wire `PaymentDialog` with `onSelectMethod = container.checkoutController::selectMethod`, `onPrepareQr = { container.scope.launch { container.checkoutController.prepareQr() } }`, `onConfirm = { container.scope.launch { container.checkoutController.confirm() } }`.

- [ ] **Step 4: Update `apps/android/AGENTS.md` and `ROADMAP.md`**

- `apps/android/AGENTS.md`: update "What this app is", Toolchain (`io.nayuki:qrcodegen 1.8.0`), Layout table (new `feature/tables/`, `feature/dinein/`, `feature/vietqr/`, `PosTopBar.kt`), and Networking summary.
- `ROADMAP.md`: update Android Part 2 row status to `Delivered` (matching Part 1's style, noting spec link and manual acceptance status).

- [ ] **Step 5: Run full automated verification gate (unit tests + lint + R8 release build)**

Run:
```powershell
cd apps/android
.\gradlew.bat :app:testDebugUnitTest :app:lintDebug :app:assembleRelease
```
Expected:
- `:app:testDebugUnitTest` — 0 failures (all Part 1 + Part 2 JVM tests pass).
- `:app:lintDebug` — 0 errors.
- `:app:assembleRelease` — BUILD SUCCESSFUL with R8 minification & resource shrinking (verify `io.nayuki.qrcodegen` needs no missing ProGuard keep rules; add keep rules to `proguard-rules.pro` only if R8 warns/fails).

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt apps/android/app/src/main/java/com/laffy/openpos/app/ apps/android/AGENTS.md ROADMAP.md
git commit -m "feat(android): wire Part 2 navigation, dine-in, and VietQR into OpenPosApp"
```

---

## Manual Acceptance Checklist (Post-Implementation Gate)

Before declaring Part 2 closed, run the release APK against a real seeded Core POS server (2 GB RAM emulator + API 24 + API 37):

1. Floor -> open multi-table session (Bàn 1 + Bàn 2) -> send round 1 -> add round 2 (`Thu tiền` disabled until sent) -> send round 2 -> `Đổi bàn` to Bàn 5 -> open second session at Bàn 5 -> `Gộp bàn` -> cancel 1 `QUEUED` unit -> collect via **VietQR** (scan with a real banking app to confirm amount, beneficiary, and Transfer Reference) -> KDS fulfill -> `Hoàn tất` returns to floor.
2. Idle `Tại chỗ` mode switch -> add item (unassigned dine-in) -> switch `Mang về` / `Tại chỗ` -> leave -> reopen from `Đơn chưa có bàn` on `Bàn` -> assign table.
3. Takeaway VietQR: switch to VietQR on draft panel -> `Chốt đơn & tạo mã QR` -> verify 1s confirm guard -> `Đã nhận tiền` -> verify automatic submit and `"Đã nhận chuyển khoản"` screen.
4. Network drop mid-`payManualQr` -> restore -> retry -> verify exactly 1 Payment recorded on server.
5. Stuck round submit failure -> `Bỏ đợt chưa gửi bếp` -> order again and close.
6. Portrait rotation during live VietQR display and lock/unlock mid-dine-in; PSS memory < 250 MB.
