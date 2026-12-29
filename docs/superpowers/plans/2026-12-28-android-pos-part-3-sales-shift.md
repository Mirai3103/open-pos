# Android POS Part 3 (Sales Shift Management) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver complete Sales Shift management (open shift, Manager-approved Pay In / Pay Out cash movements, blind initial cash count, cash recount, Manual QR observation, exact and Manager-approved discrepant close, and read-only handover summary) directly on the native Android POS client.

**Architecture:** Introduce a dedicated `ShiftStore` inside `feature/shift` as the single owner of `CurrentShift` (both redacted `OPEN` and frozen `CLOSING` reconciliation projections) and all six shift commands, pushing every shift update into `SaleStore.applyShift(...)` so `SaleStore` stays focused on sales/floor state without duplicating `GET /shifts/current` calls. Keep all domain validation, denomination arithmetic, discrepancy readiness checks, and server-fingerprint-aligned `RetryableIntentId` logic in pure JVM-tested Kotlin rules, and expose a third `Ca làm việc` tab on `PosTopBar` with `FLAG_SECURE` active during Manager PIN entry.

**Tech Stack:** Kotlin 2.5.0, Jetpack Compose (BOM 2026.12.00) + Material 3 Expressive 1.5.0, OkHttp 5.5.1, kotlinx.serialization 1.13.0, kotlinx.coroutines 1.11.0, JUnit 4 + `kotlinx-coroutines-test` (JVM unit tests only). Zero new dependencies.

**Spec:** [`docs/superpowers/specs/2026-12-28-android-pos-part-3-sales-shift-design.md`](../specs/2026-12-28-android-pos-part-3-sales-shift-design.md)

## Global Constraints

- `apps/android/AGENTS.md` is binding: Kotlin, Compose + Material 3 Expressive only, `minSdk 24`, `targetSdk 37`, `compileSdk 37.1`, no Google Play Services, no reflection DI, no `material-icons-extended`, no remote fonts, zero new third-party dependencies.
- Theme strictly through `MaterialTheme` / `PosTheme` / `PosSpacing` / `Typography.mono*` tokens; keep literal `Color(...)`, `RoundedCornerShape`, and `copy(alpha = ...)` inside `ui/theme/`.
- Every shared component in `ui/components/` keeps a `@Preview`.
- All user-facing Vietnamese copy lives in `apps/android/app/src/main/res/values/strings.xml` with full diacritics. Money is whole VND (`Long`) formatted via `formatVnd` in `JetBrainsMono`.
- Touch targets >= 48dp; WCAG AA contrast; zero offscreen `Bitmap` allocations; no extra polling timers (reuse existing foreground `GET /changes` loop).
- Blind-count boundary: never disclose Opening Float, Expected Cash, Cash Movement totals, or revenue while a Shift is `OPEN`.
- Never persist, log, or include a Manager PIN in any idempotency key; enable `FLAG_SECURE` whenever `ManagerApprovalDialog` is visible.
- **JVM unit tests only (`:app:testDebugUnitTest`).** Never add `src/androidTest/` or Compose UI / Espresso / E2E tests.
- All Android development stays on branch `Mirai3103/android-app`. Zero changes to `apps/server`.
- Verification commands (PowerShell, run from repo root `E:\Program Data\orca\workspaces\pos-cafe\android-app` or `apps/android`):
  - Full unit test suite: `task android:test` (or `cd apps/android; .\gradlew.bat :app:testDebugUnitTest`)
  - Single test class: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.<Class>"`
  - Lint: `task android:lint`
  - Release R8 build: `task android:release`

---

## File Map

### Modified Files
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt` — extend `CurrentShift` with `reconciliation: ShiftReconciliation? = null` and add shift DTOs (`SalesShiftOpened`, `CashMovement`, `CashMovementResult`, `CashCountAttempt`, `CashCountResult`, `QrObservationAttempt`, `QrObservationResult`, `ReconciliationDimension`, `ReconciliationPreview`, `ShiftReconciliation`, `ShiftDiscrepancyInput`, `ShiftDiscrepancy`, `ClosedShiftDetail`).
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt` — add 6 shift command methods.
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt` — implement the 6 shift endpoints, serialize `discrepancies: []` unconditionally on close, and skip `onAuthFailure` for `403 MANAGER_APPROVAL_UNAVAILABLE`.
- `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt` — map all 20 shift error codes.
- `apps/android/app/src/main/res/values/strings.xml` — add Vietnamese strings for all Part 3 screens, dialogs, statuses, and errors; update no-shift banner copy on `SalesScreen` and `TablesScreen`.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SessionManager.kt` — add `roles: List<String> = emptyList()` to `AuthState.Active` and `AuthState.Locked`.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt` — add `shiftState: String? = null` (`shiftClosing` derived property) and `applyShift(shift: CurrentShift?)`; allow `OpenPosApp` to route `TOPIC_SHIFT` to `ShiftStore` instead of duplicating `currentShift()` fetches.
- `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt` — add `PosTab.SHIFT` with shift status cue (`Chưa mở` / `Kết ca`).
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt` — add `onGoToShift: () -> Unit = {}` CTA on no-shift / closing-shift banners.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt` — forward `onGoToShift` to `OrderPanel`.
- `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt` — accept `shiftClosing: Boolean = false` and `onGoToShift: () -> Unit = {}` to render direct shift action on the warning banner.
- `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt` — instantiate `ShiftStore`, wire `onShiftChanged = saleStore::applyShift`, and reset `ShiftStore` on sign-out.
- `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` — wire `PosTab.SHIFT`, `ShiftScreen`, `ClosedShiftSummaryDialog`, `ManagerApprovalDialog` `FLAG_SECURE` signal, and `"shift"` `/changes` routing.
- `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt` — add test double handlers for the 6 shift commands.
- `apps/android/AGENTS.md` and `ROADMAP.md` — update Part 3 architecture notes and delivery status.

### Created Files
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/Denomination.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/CashMovementRules.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDiscrepancy.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftCommands.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/DenominationGrid.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashAmountEditor.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ManagerApprovalDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosedShiftSummaryDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CloseShiftDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/NoActiveShiftView.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosingReconciliationView.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt`
- Unit tests under `apps/android/app/src/test/java/com/laffy/openpos/`:
  - `feature/shift/rules/DenominationTest.kt`
  - `feature/shift/rules/CashMovementRulesTest.kt`
  - `feature/shift/rules/ShiftDiscrepancyTest.kt`
  - `feature/shift/rules/ShiftCommandsTest.kt`
  - `feature/shift/ShiftStoreTest.kt`
  - Expanded `core/network/PosApiClientTest.kt`, `core/error/ErrorMessagesTest.kt`, `feature/auth/SessionManagerTest.kt`, `feature/sales/SaleStoreTest.kt`.

---

### Task 1: Shift API Models, `PosApi`, `PosApiClient`, Error Messages, Strings, and `FakePosApi`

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
  - `CurrentShift(id, state, openedAt, opener, reconciliation: ShiftReconciliation? = null)`
  - `SalesShiftOpened`, `CashMovement`, `CashMovementResult`, `CashCountAttempt`, `CashCountResult`, `QrObservationAttempt`, `QrObservationResult`, `ReconciliationDimension`, `ReconciliationPreview`, `ShiftReconciliation`, `ShiftDiscrepancyInput`, `ShiftDiscrepancy`, `ClosedShiftDetail`
  - `PosApi`:
    - `openShift(openingFloatVnd: Long, requestId: String): SalesShiftOpened`
    - `recordCashMovement(shiftId: String, method: String, amountVnd: Long, reason: String, note: String?, approverLoginCode: String, managerPin: String, requestId: String): CashMovementResult`
    - `startReconciliation(shiftId: String, countedCashVnd: Long, requestId: String): CurrentShift`
    - `recordCashCount(shiftId: String, countedCashVnd: Long, requestId: String): CashCountResult`
    - `recordQrObservation(shiftId: String, observedReceivedVnd: Long, observedRefundedVnd: Long, requestId: String): QrObservationResult`
    - `closeShift(shiftId: String, finalCashCountId: String, finalQrObservationId: String, discrepancies: List<ShiftDiscrepancyInput>, approverLoginCode: String?, managerPin: String?, requestId: String): ClosedShiftDetail`
  - `ErrorMessages`: maps all 20 shift error codes (`SALES_SHIFT_ALREADY_OPEN`, `SALES_SHIFT_ALREADY_CLOSING`, `SALES_SHIFT_ALREADY_CLOSED`, `SALES_SHIFT_NOT_FOUND`, `SHIFT_RECONCILIATION_NOT_STARTED`, `SHIFT_UNSETTLED_CHECK`, `SHIFT_PENDING_REFUND`, `SHIFT_UNRESOLVED_CORRECTION`, `SHIFT_AWAITING_SUBMISSION`, `SHIFT_ACTIVE_SERVICE_SESSION`, `SHIFT_RECONCILIATION_STALE`, `SHIFT_RECONCILIATION_SOURCE_CHANGED`, `SHIFT_CASH_RECOUNT_REQUIRED`, `SHIFT_QR_RECHECK_REQUIRED`, `SHIFT_DISCREPANCY_REASON_REQUIRED`, `SHIFT_DISCREPANCY_REASON_UNEXPECTED`, `SHIFT_RECONCILIATION_ATTEMPT_NOT_FOUND`, `SHIFT_RECONCILIATION_CALCULATION_FAILED`, `MANAGER_APPROVAL_UNAVAILABLE`, `INVALID_INPUT`).

- [ ] **Step 1: Add failing tests to `PosApiClientTest.kt` and `ErrorMessagesTest.kt`**

Add tests in `PosApiClientTest.kt` covering:
1. `currentShift()` parses `CLOSING` shift with full `reconciliation` snapshot (`cash_counts`, `qr_observations`, `preview.dimensions`, `preview.can_close`).
2. `openShift(1_000_000L, "req-open")` POSTs `/api/v1/shifts` with `request_id` & `opening_float_vnd` and decodes `SalesShiftOpened`.
3. `recordCashMovement(...)` POSTs `/api/v1/shifts/sh-1/cash-movements` with `method`, `amount_vnd`, `reason`, `note`, `approver_login_code`, `manager_pin`, `request_id`.
4. `startReconciliation("sh-1", 1_500_000L, "req-rec")` POSTs `/api/v1/shifts/sh-1/reconciliation` and decodes `CurrentShift` (`state == "CLOSING"`).
5. `recordCashCount("sh-1", 1_500_000L, "req-cc")` POSTs `/api/v1/shifts/sh-1/reconciliation/cash-counts` and decodes `CashCountResult`.
6. `recordQrObservation("sh-1", 300_000L, 0L, "req-qr")` POSTs `/api/v1/shifts/sh-1/reconciliation/qr-observations` with explicit zero `observed_refunded_vnd` and decodes `QrObservationResult`.
7. `closeShift(...)` POSTs `/api/v1/shifts/sh-1/close` with `"discrepancies":[]` present in JSON for exact close (never omitted or null) and decodes `ClosedShiftDetail`; discrepant close includes `discrepancies`, `approver_login_code`, and `manager_pin`.
8. `403 MANAGER_APPROVAL_UNAVAILABLE` on `/shifts/sh-1/cash-movements` and `/shifts/sh-1/close` throws `PosApiException(403, "MANAGER_APPROVAL_UNAVAILABLE", ...)` and does **not** invoke `onAuthFailure`.

Add a test in `ErrorMessagesTest.kt` verifying every one of the 20 shift error codes resolves to its dedicated Vietnamese string resource (not `R.string.error_generic`).

- [ ] **Step 2: Run targeted tests to verify they fail**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.PosApiClientTest" --tests "com.laffy.openpos.core.error.ErrorMessagesTest"
```
Expected: FAIL (missing DTOs / methods / error mappings).

- [ ] **Step 3: Implement DTOs in `ApiModels.kt`**

In `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`, extend `CurrentShift` and add the shift DTOs matching `apps/server/internal/shift/dto.go`:

```kotlin
@Serializable
data class CurrentShift(
    val id: String,
    val state: String,
    @SerialName("opened_at") val openedAt: String? = null,
    val opener: ShiftStaffSummary? = null,
    val reconciliation: ShiftReconciliation? = null,
)

@Serializable
data class SalesShiftOpened(
    val id: String,
    val state: String,
    @SerialName("opened_at") val openedAt: String? = null,
    val opener: ShiftStaffSummary? = null,
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0L,
)

@Serializable
data class CashMovement(
    val id: String,
    @SerialName("sales_shift_id") val salesShiftId: String,
    val method: String,
    @SerialName("amount_vnd") val amountVnd: Long,
    val reason: String,
    val note: String? = null,
    val initiator: ShiftStaffSummary? = null,
    val approver: ShiftStaffSummary? = null,
    @SerialName("occurred_at") val occurredAt: String? = null,
)

@Serializable
data class CashMovementResult(
    val movement: CashMovement,
)

@Serializable
data class CashCountAttempt(
    val id: String,
    val sequence: Int,
    @SerialName("counted_cash_vnd") val countedCashVnd: Long,
    @SerialName("counted_by") val countedBy: ShiftStaffSummary? = null,
    @SerialName("counted_at") val countedAt: String? = null,
)

@Serializable
data class CashCountResult(
    @SerialName("cash_count") val cashCount: CashCountAttempt,
    val preview: ReconciliationPreview,
)

@Serializable
data class QrObservationAttempt(
    val id: String,
    val sequence: Int,
    @SerialName("observed_received_vnd") val observedReceivedVnd: Long,
    @SerialName("observed_refunded_vnd") val observedRefundedVnd: Long,
    @SerialName("observed_by") val observedBy: ShiftStaffSummary? = null,
    @SerialName("observed_at") val observedAt: String? = null,
)

@Serializable
data class QrObservationResult(
    @SerialName("qr_observation") val qrObservation: QrObservationAttempt,
    val preview: ReconciliationPreview,
)

@Serializable
data class ReconciliationDimension(
    val dimension: String,
    @SerialName("expected_vnd") val expectedVnd: Long = 0L,
    @SerialName("observed_vnd") val observedVnd: Long? = null,
    @SerialName("difference_vnd") val differenceVnd: Long? = null,
    @SerialName("recheck_required") val recheckRequired: Boolean = false,
)

@Serializable
data class ReconciliationPreview(
    val dimensions: List<ReconciliationDimension> = emptyList(),
    @SerialName("can_close") val canClose: Boolean = false,
)

@Serializable
data class ShiftReconciliation(
    val id: String,
    val starter: ShiftStaffSummary? = null,
    @SerialName("started_at") val startedAt: String? = null,
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0L,
    @SerialName("pay_in_vnd") val payInVnd: Long = 0L,
    @SerialName("pay_out_vnd") val payOutVnd: Long = 0L,
    @SerialName("cash_payment_vnd") val cashPaymentVnd: Long = 0L,
    @SerialName("cash_payment_void_vnd") val cashPaymentVoidVnd: Long = 0L,
    @SerialName("cash_refund_vnd") val cashRefundVnd: Long = 0L,
    @SerialName("expected_cash_vnd") val expectedCashVnd: Long = 0L,
    @SerialName("manual_qr_payment_vnd") val manualQrPaymentVnd: Long = 0L,
    @SerialName("manual_qr_payment_void_vnd") val manualQrPaymentVoidVnd: Long = 0L,
    @SerialName("expected_manual_qr_received_vnd") val expectedManualQrReceivedVnd: Long = 0L,
    @SerialName("manual_qr_refund_vnd") val manualQrRefundVnd: Long = 0L,
    @SerialName("pending_manual_qr_refund_vnd") val pendingManualQrRefundVnd: Long = 0L,
    @SerialName("pending_refund_vnd") val pendingRefundVnd: Long = 0L,
    @SerialName("unresolved_post_sale_adjustment_vnd") val unresolvedPostSaleAdjustmentVnd: Long = 0L,
    @SerialName("cash_counts") val cashCounts: List<CashCountAttempt> = emptyList(),
    @SerialName("qr_observations") val qrObservations: List<QrObservationAttempt> = emptyList(),
    val preview: ReconciliationPreview = ReconciliationPreview(),
)

@Serializable
data class ShiftDiscrepancyInput(
    val dimension: String,
    val reason: String,
    val note: String? = null,
)

@Serializable
data class ShiftDiscrepancy(
    val dimension: String,
    @SerialName("expected_vnd") val expectedVnd: Long = 0L,
    @SerialName("observed_vnd") val observedVnd: Long = 0L,
    @SerialName("difference_vnd") val differenceVnd: Long = 0L,
    val reason: String,
    val note: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
)

@Serializable
data class ClosedShiftDetail(
    val id: String,
    val opener: ShiftStaffSummary? = null,
    val closer: ShiftStaffSummary? = null,
    val starter: ShiftStaffSummary? = null,
    val approver: ShiftStaffSummary? = null,
    @SerialName("opened_at") val openedAt: String? = null,
    @SerialName("closed_at") val closedAt: String? = null,
    @SerialName("opening_float_vnd") val openingFloatVnd: Long = 0L,
    @SerialName("pay_in_vnd") val payInVnd: Long = 0L,
    @SerialName("pay_out_vnd") val payOutVnd: Long = 0L,
    @SerialName("expected_cash_vnd") val expectedCashVnd: Long = 0L,
    @SerialName("observed_cash_vnd") val observedCashVnd: Long = 0L,
    @SerialName("cash_difference_vnd") val cashDifferenceVnd: Long = 0L,
    @SerialName("expected_manual_qr_received_vnd") val expectedManualQrReceivedVnd: Long = 0L,
    @SerialName("observed_manual_qr_received_vnd") val observedManualQrReceivedVnd: Long = 0L,
    @SerialName("manual_qr_received_difference_vnd") val manualQrReceivedDifferenceVnd: Long = 0L,
    @SerialName("expected_manual_qr_refunded_vnd") val expectedManualQrRefundedVnd: Long = 0L,
    @SerialName("observed_manual_qr_refunded_vnd") val observedManualQrRefundedVnd: Long = 0L,
    @SerialName("manual_qr_refunded_difference_vnd") val manualQrRefundedDifferenceVnd: Long = 0L,
    @SerialName("has_discrepancy") val hasDiscrepancy: Boolean = false,
    val discrepancies: List<ShiftDiscrepancy> = emptyList(),
)
```

- [ ] **Step 4: Add the 6 methods to `PosApi.kt`, `PosApiClient.kt`, and `FakePosApi.kt`**

In `PosApi.kt`, declare:
```kotlin
    suspend fun openShift(openingFloatVnd: Long, requestId: String): SalesShiftOpened
    suspend fun recordCashMovement(
        shiftId: String,
        method: String,
        amountVnd: Long,
        reason: String,
        note: String?,
        approverLoginCode: String,
        managerPin: String,
        requestId: String,
    ): CashMovementResult
    suspend fun startReconciliation(shiftId: String, countedCashVnd: Long, requestId: String): CurrentShift
    suspend fun recordCashCount(shiftId: String, countedCashVnd: Long, requestId: String): CashCountResult
    suspend fun recordQrObservation(
        shiftId: String,
        observedReceivedVnd: Long,
        observedRefundedVnd: Long,
        requestId: String,
    ): QrObservationResult
    suspend fun closeShift(
        shiftId: String,
        finalCashCountId: String,
        finalQrObservationId: String,
        discrepancies: List<ShiftDiscrepancyInput>,
        approverLoginCode: String?,
        managerPin: String?,
        requestId: String,
    ): ClosedShiftDetail
```

In `PosApiClient.kt`:
1. Implement all 6 methods using private `@Serializable` request body classes:
   - `OpenShiftBody(request_id, opening_float_vnd)` — no default on `openingFloatVnd` so `0L` is always serialized.
   - `RecordCashMovementBody(request_id, method, amount_vnd, reason, note = null, approver_login_code, manager_pin)`.
   - `CashCountBody(request_id, counted_cash_vnd)` — no default on `countedCashVnd` so `0L` is always serialized.
   - `QrObservationBody(request_id, observed_received_vnd, observed_refunded_vnd)` — no defaults so `0L` is always serialized.
   - `CloseShiftBody(request_id, final_cash_count_id, final_qr_observation_id, discrepancies, approver_login_code = null, manager_pin = null)` — **no default on `discrepancies`** so `emptyList()` always serializes as `"discrepancies":[]`.
2. In `apiError(...)`, skip `onAuthFailure` when `statusCode == 403 && code == CODE_MANAGER_APPROVAL_UNAVAILABLE`:
```kotlin
        val skipAuthFailure = path in SKIP_AUTH_FAILURE_PATHS ||
            (statusCode == 403 && code == CODE_MANAGER_APPROVAL_UNAVAILABLE)
        if ((statusCode == 401 || statusCode == 403) && !skipAuthFailure) {
            onAuthFailure(tokenUsed, error)
        }
```
3. Add the 6 `var on...` lambdas and overrides to `FakePosApi.kt`.

- [ ] **Step 5: Add shift error mappings to `ErrorMessages.kt` and all Part 3 Vietnamese copy to `strings.xml`**

Add all 20 shift error codes to `ERROR_CODE_RESOURCES` in `ErrorMessages.kt` and add their Vietnamese strings plus all Part 3 UI strings (tab label/badges, no-shift/closing banners, Open/Closing views, cash amount editor, denomination grid, cash movement reasons, discrepancy dimensions/reasons, Manager approval dialog, closed shift summary dialog) to `apps/android/app/src/main/res/values/strings.xml`.

- [ ] **Step 6: Run tests to verify they pass**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.PosApiClientTest" --tests "com.laffy.openpos.core.error.ErrorMessagesTest"
```
Expected: PASS.

- [ ] **Step 7: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/core/ apps/android/app/src/main/res/values/strings.xml apps/android/app/src/test/java/com/laffy/openpos/
git commit -m "feat(android): add Part 3 shift API client, DTOs, and error messages"
```

---

### Task 2: Pure Shift Rules (`Denomination`, `CashMovementRules`, `ShiftDiscrepancy`, `ShiftCommands`)

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/Denomination.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/CashMovementRules.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDiscrepancy.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftCommands.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/DenominationTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/CashMovementRulesTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftDiscrepancyTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftCommandsTest.kt`

**Interfaces:**
- Consumes: `ShiftReconciliation`, `ReconciliationDimension`, `ShiftDiscrepancyInput` (Task 1)
- Produces:
  - `MAX_SHIFT_AMOUNT_VND: Long = 2_147_483_647L`
  - `MAX_SHIFT_NOTE_LENGTH: Int = 500`
  - `VND_DENOMINATIONS: List<Long>` (9 bills: 500k down to 1k)
  - `calculateDenominationTotal(counts: Map<Long, Int>): Long`
  - `adjustDenominationCount(counts: Map<Long, Int>, denom: Long, delta: Int): Map<Long, Int>`
  - `isValidShiftAmount(amountVnd: Long, allowZero: Boolean = true): Boolean`
  - `appendShiftAmountDigit(current: Long, digit: Int): Long`, `appendTripleZero(current: Long): Long`
  - `CashMovementMethod` (`PAY_IN`, `PAY_OUT`), `CashMovementReason` (`ADD_CHANGE_FUND`, `REMOVE_EXCESS_FLOAT`, `SAFE_DROP`, `OTHER`)
  - `CashMovementValidationError` enum (`AMOUNT_INVALID`, `NOTE_REQUIRED`, `NOTE_TOO_LONG`)
  - `normalizeShiftNote(raw: String?): String?`
  - `validateCashMovementInput(amountVnd: Long, reason: CashMovementReason, rawNote: String?): CashMovementValidationError?`
  - `DiscrepancyDimension` (`CASH`, `MANUAL_QR_RECEIVED`, `MANUAL_QR_REFUNDED`), `DiscrepancyReason` (`CASH_COUNT_DIFFERENCE`, `QR_OBSERVATION_DIFFERENCE`, `UNEXPLAINED`, `OTHER`)
  - `allowedReasonsForDimension(dimension: DiscrepancyDimension): List<DiscrepancyReason>`
  - `defaultReasonForDimension(dimension: DiscrepancyDimension): DiscrepancyReason`
  - `nonZeroDimensions(dimensions: List<ReconciliationDimension>): List<ReconciliationDimension>`
  - `CloseReadiness(missingCashCount, missingQrObservation, needsCashRecount, needsQrRecheck, nonZeroDimensions)` with `val canProceed: Boolean` and `val hasDiscrepancy: Boolean`
  - `evaluateCloseReadiness(reconciliation: ShiftReconciliation): CloseReadiness`
  - `buildDiscrepancyInputs(nonZero: List<ReconciliationDimension>, reasons: Map<String, DiscrepancyReason>, notes: Map<String, String>): DiscrepancyBuildResult` (`Valid(List<ShiftDiscrepancyInput>)` | `NoteRequired(dimension)` | `NoteTooLong(dimension)`)
  - `RetryableIntentId<K>(newId: () -> String)` with `idFor(intent: K): String` and `reset()`
  - Intent key data classes: `OpenShiftIntent`, `CashMovementIntent`, `StartReconciliationIntent`, `CashCountIntent`, `QrObservationIntent`, `CloseShiftIntent`

- [ ] **Step 1: Write failing unit tests for all 4 rule files**

Write:
- `DenominationTest.kt`: 9 banknotes descending, sum calculation, negative counts ignored, `adjustDenominationCount` clamps at `0` and refuses increments that would exceed `MAX_SHIFT_AMOUNT_VND`, `appendShiftAmountDigit` / `appendTripleZero` clamp at `MAX_SHIFT_AMOUNT_VND`, `isValidShiftAmount` checks `0..MAX` vs `1..MAX`.
- `CashMovementRulesTest.kt`: rejects `0`, negative, and `> MAX_SHIFT_AMOUNT_VND`; accepts optional blank/non-blank note for `ADD_CHANGE_FUND`; requires non-blank note for `OTHER`; enforces 500 Unicode code points (including Vietnamese diacritics and surrogate-pair emoji).
- `ShiftDiscrepancyTest.kt`:
  - `allowedReasonsForDimension` and `defaultReasonForDimension` for all 3 dimensions.
  - `evaluateCloseReadiness` for: (a) missing QR observation (`qrObservations` empty), (b) exact match (`canProceed == true`, `hasDiscrepancy == false`), (c) cash mismatch with sequence 1 (`needsCashRecount == true`), (d) cash mismatch with sequence 2 (`needsCashRecount == false`, `canProceed == true`, `hasDiscrepancy == true`), (e) QR mismatch with sequence 1 (`needsQrRecheck == true`), (f) QR mismatch with sequence 2 (`needsQrRecheck == false`), (g) `recheckRequired == true` flag from server preview.
  - `buildDiscrepancyInputs`: forces `note = null` for non-`OTHER` reasons even if user previously typed a note; requires trimmed non-blank note ≤ 500 code points for `OTHER`.
- `ShiftCommandsTest.kt`:
  - `RetryableIntentId` returns same UUID for repeated identical `OpenShiftIntent`, `CashMovementIntent`, `CloseShiftIntent`; mints fresh UUID when amount, note, or `CashMovementIntent.approverLoginCode` changes; `reset()` forces fresh UUID on next call.
  - Confirms `CashMovementIntent` normalizes `approverLoginCode` (trimmed uppercase) and note (trimmed / null), and contains no PIN field.
  - Confirms `CloseShiftIntent` contains no approver or PIN field.

- [ ] **Step 2: Run the 4 test classes to verify they fail**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.shift.rules.*"
```
Expected: FAIL (unresolved symbols).

- [ ] **Step 3: Implement `Denomination.kt`, `CashMovementRules.kt`, `ShiftDiscrepancy.kt`, and `ShiftCommands.kt`**

Write concise, pure Kotlin implementations (zero Android framework imports so they run fast on JVM):
- `Denomination.kt`:
```kotlin
package com.laffy.openpos.feature.shift.rules

const val MAX_SHIFT_AMOUNT_VND: Long = 2_147_483_647L
const val MAX_SHIFT_NOTE_LENGTH: Int = 500

val VND_DENOMINATIONS: List<Long> = listOf(
    500_000L,
    200_000L,
    100_000L,
    50_000L,
    20_000L,
    10_000L,
    5_000L,
    2_000L,
    1_000L,
)

fun calculateDenominationTotal(counts: Map<Long, Int>): Long {
    var total = 0L
    for ((denom, rawCount) in counts) {
        if (denom <= 0L || rawCount <= 0) continue
        total += denom * rawCount.toLong()
    }
    return total
}

fun adjustDenominationCount(
    counts: Map<Long, Int>,
    denom: Long,
    delta: Int,
): Map<Long, Int> {
    if (denom !in VND_DENOMINATIONS) return counts
    val current = (counts[denom] ?: 0).coerceAtLeast(0)
    val next = (current + delta).coerceAtLeast(0)
    if (next == current) return counts
    val candidate = counts.toMutableMap().apply {
        if (next == 0) remove(denom) else put(denom, next)
    }
    return if (calculateDenominationTotal(candidate) <= MAX_SHIFT_AMOUNT_VND) candidate else counts
}

fun isValidShiftAmount(amountVnd: Long, allowZero: Boolean = true): Boolean {
    val min = if (allowZero) 0L else 1L
    return amountVnd in min..MAX_SHIFT_AMOUNT_VND
}

fun appendShiftAmountDigit(current: Long, digit: Int): Long {
    if (digit !in 0..9) return current
    val safe = current.coerceAtLeast(0L)
    val next = safe * 10L + digit
    return if (next in 0L..MAX_SHIFT_AMOUNT_VND) next else safe
}

fun appendTripleZero(current: Long): Long {
    val safe = current.coerceAtLeast(0L)
    if (safe == 0L) return 0L
    val next = safe * 1_000L
    return if (next in 0L..MAX_SHIFT_AMOUNT_VND) next else safe
}
```
- `CashMovementRules.kt`: `CashMovementMethod`, `CashMovementReason`, `CashMovementValidationError`, `normalizeShiftNote`, `codePointLength`, `validateCashMovementInput`.
- `ShiftDiscrepancy.kt`: `DiscrepancyDimension`, `DiscrepancyReason`, `allowedReasonsForDimension`, `defaultReasonForDimension`, `nonZeroDimensions`, `CloseReadiness`, `evaluateCloseReadiness`, `DiscrepancyBuildResult`, `buildDiscrepancyInputs`.
- `ShiftCommands.kt`: `RetryableIntentId<K>` and the 6 intent key data classes (`OpenShiftIntent`, `CashMovementIntent`, `StartReconciliationIntent`, `CashCountIntent`, `QrObservationIntent`, `CloseShiftIntent`).

- [ ] **Step 4: Run tests to verify they pass**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.shift.rules.*"
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/
git commit -m "feat(android): add pure shift rules for denominations, cash movements, discrepancies, and intents"
```

---

### Task 3: Auth Roles (`SessionManager`), `SaleStore.applyShift`, and `ShiftStore`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SessionManager.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/auth/SessionManagerTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/SaleStoreTest.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftStoreTest.kt`

**Interfaces:**
- Consumes: `PosApi`, `CurrentShift`, `SalesShiftOpened`, `CashMovementResult`, `CashCountResult`, `QrObservationResult`, `ClosedShiftDetail`, `ShiftDiscrepancyInput` (Task 1)
- Produces:
  - `AuthState.Active(displayName: String, loginCode: String, roles: List<String> = emptyList())`
  - `AuthState.Locked(displayName: String, loginCode: String, roles: List<String> = emptyList())`
  - `SaleState`: adds `val shiftState: String? = null` and `val shiftClosing: Boolean get() = shiftState == "CLOSING"`
  - `SaleStore.applyShift(shift: CurrentShift?)`, `SaleStore.refresh(topics: Set<String> = ALL_TOPICS, includeShift: Boolean = true)`, and `SaleStore.TOPIC_SHIFT`
  - `ShiftState(shift: CurrentShift? = null, loaded: Boolean = false, @StringRes loadError: Int? = null, busy: Boolean = false, @StringRes notice: Int? = null, lastClosedShift: ClosedShiftDetail? = null, closedBannerVisible: Boolean = false)`
  - `ShiftCommandResult<T>` (`Success(data: T)` | `Failure(error: PosApiException?, @StringRes messageRes: Int)`)
  - `ShiftStore(api: () -> PosApi, onShiftChanged: (CurrentShift?) -> Unit = {})`:
    - `val state: StateFlow<ShiftState>`
    - `suspend fun refresh()`
    - `suspend fun openShift(openingFloatVnd: Long, requestId: String): ShiftCommandResult<CurrentShift>`
    - `suspend fun recordCashMovement(shiftId: String, method: String, amountVnd: Long, reason: String, note: String?, approverLoginCode: String, managerPin: String, requestId: String): ShiftCommandResult<CashMovementResult>`
    - `suspend fun startReconciliation(shiftId: String, countedCashVnd: Long, requestId: String): ShiftCommandResult<CurrentShift>`
    - `suspend fun recordCashCount(shiftId: String, countedCashVnd: Long, requestId: String): ShiftCommandResult<CashCountResult>`
    - `suspend fun recordQrObservation(shiftId: String, observedReceivedVnd: Long, observedRefundedVnd: Long, requestId: String): ShiftCommandResult<QrObservationResult>`
    - `suspend fun closeShift(shiftId: String, finalCashCountId: String, finalQrObservationId: String, discrepancies: List<ShiftDiscrepancyInput>, approverLoginCode: String?, managerPin: String?, requestId: String): ShiftCommandResult<ClosedShiftDetail>`
    - `fun dismissNotice()`
    - `fun dismissClosedBanner()`
    - `fun reset()`

- [ ] **Step 1: Write failing tests in `SessionManagerTest.kt`, `SaleStoreTest.kt`, and `ShiftStoreTest.kt`**

1. In `SessionManagerTest.kt`: assert `roles` from `SignInResult.staff.roles` and `AuthSession.roles` are preserved across sign-in, refresh, lock, and unlock.
2. In `SaleStoreTest.kt`: assert `applyShift(null)` sets `shiftOpen = false, shiftClosing = false`, `applyShift(OPEN)` sets `shiftOpen = true, shiftClosing = false`, `applyShift(CLOSING)` sets `shiftOpen = false, shiftClosing = true`.
3. Create `ShiftStoreTest.kt` testing:
   - Initial `refresh()` success (`null`, `OPEN`, `CLOSING`) sets `loaded = true`, `loadError = null`, and invokes `onShiftChanged`.
   - Initial `refresh()` failure sets `loaded = false`, `loadError != null`; subsequent `refresh()` clears `loadError`.
   - `openShift(...)` updates `shift` to `OPEN`, clears `lastClosedShift` & `closedBannerVisible`, and notifies `onShiftChanged`.
   - `recordCashMovement(...)` succeeds without altering blind-count `OPEN` metadata and sets confirmation notice (`R.string.shift_pay_in_recorded` / `R.string.shift_pay_out_recorded`).
   - `startReconciliation(...)` transitions `shift` to `CLOSING` with frozen `reconciliation` and notifies `onShiftChanged` (`shiftOpen == false`, `shiftClosing == true`).
   - `recordCashCount(...)` appends the returned `CashCountAttempt` and replaces `preview` in memory (and refreshes if shift state is missing).
   - `recordQrObservation(...)` appends the returned `QrObservationAttempt` and replaces `preview` in memory.
   - `closeShift(...)` clears `shift = null`, sets `lastClosedShift = detail`, `closedBannerVisible = true`, and notifies `onShiftChanged(null)`.
   - `closeShift(...)` returning `409 SHIFT_RECONCILIATION_STALE` automatically calls `api().currentShift()` to update `state.shift` before returning `Failure`.
   - `reset()` clears all in-memory state (`shift`, `loaded`, `loadError`, `busy`, `notice`, `lastClosedShift`, `closedBannerVisible`) and cancels stale refreshes via `epoch`.

- [ ] **Step 2: Run targeted tests to verify they fail**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.auth.SessionManagerTest" --tests "com.laffy.openpos.feature.sales.SaleStoreTest" --tests "com.laffy.openpos.feature.shift.ShiftStoreTest"
```
Expected: FAIL.

- [ ] **Step 3: Update `SessionManager.kt` and `SaleStore.kt`**

1. In `SessionManager.kt`:
   - Add `val roles: List<String> = emptyList()` to `AuthState.Active` and `AuthState.Locked`.
   - Preserve `roles` in `signIn`, `lock`, `unlock`, and `applySession` (using `session.roles.ifEmpty { fallbackRoles }`).
2. In `SaleStore.kt`:
   - Add `val shiftState: String? = null` to `SaleState` and `val shiftClosing: Boolean get() = shiftState == SHIFT_CLOSING`.
   - In `executeRefresh`, update both `shiftOpen` and `shiftState` when `results.shift` is present.
   - Add:
```kotlin
    fun applyShift(shift: CurrentShift?) {
        _state.update { current ->
            current.copy(
                shiftOpen = shift?.state == SHIFT_OPEN,
                shiftState = shift?.state,
            )
        }
    }
```
   - Update `refresh(topics: Set<String> = ALL_TOPICS, includeShift: Boolean = true)` so `val readShift = includeShift && TOPIC_SHIFT in topics` while keeping `val readProfile = topics == ALL_TOPICS` intact (and default `includeShift = true` keeps all existing `SaleStoreTest` cases green).
   - Expose `const val TOPIC_SHIFT = "shift"` in `SaleStore.Companion`.

- [ ] **Step 4: Implement `ShiftStore.kt`**

Create `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt`:
- Uses `AtomicBoolean` `commandInFlight`, `AtomicLong` `epoch` & `refreshGeneration`, and deferred-refresh flag (`deferredRefresh: AtomicBoolean`) so a refresh arriving during a mutation runs right after the mutation completes without overwriting fresh mutation results.
- Never stores or logs `managerPin`.
- When `openShift` succeeds, converts `SalesShiftOpened` into redacted `CurrentShift(id, state, openedAt, opener, reconciliation = null)` so the Opening Float is never held in `ShiftState.shift` while `OPEN`.
- When `recordCashCount` / `recordQrObservation` succeeds, merges the new attempt (deduplicating by `id` on idempotent replay!) and updates `reconciliation.preview` immediately.
- When `closeShift` fails with `error.code == "SHIFT_RECONCILIATION_STALE"` or `error.code == "SALES_SHIFT_ALREADY_CLOSED"`, runs a silent `refreshCurrentShiftLocked()` before returning `ShiftCommandResult.Failure`.

- [ ] **Step 5: Run tests to verify they pass**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.auth.SessionManagerTest" --tests "com.laffy.openpos.feature.sales.SaleStoreTest" --tests "com.laffy.openpos.feature.shift.ShiftStoreTest"
```
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SessionManager.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/SaleStore.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt apps/android/app/src/test/java/com/laffy/openpos/
git commit -m "feat(android): add ShiftStore, auth roles, and SaleStore shift sync"
```

---

### Task 4: Shared Shift UI Components (`DenominationGrid`, `CashAmountEditor`, `ManagerApprovalDialog`, `ClosedShiftSummaryDialog`)

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/DenominationGrid.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashAmountEditor.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ManagerApprovalDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosedShiftSummaryDialog.kt`

**Interfaces:**
- Consumes: `VND_DENOMINATIONS`, `calculateDenominationTotal`, `adjustDenominationCount`, `appendShiftAmountDigit`, `appendTripleZero` (Task 2); `ClosedShiftDetail` (Task 1); `PinEntryPad`, `PosNumericKeypad`, `PosInTreeDialog`, `PosDialogHeader`, `PosDialogFooter`, `PosNoticeBanner`, `PosSummaryRow`, `PosTextField`, `PosChoiceTile`, `formatVnd`, `PosTheme`, `PosSpacing`.
- Produces:
  - `enum class CashInputMode { DENOMINATION, DIRECT }`
  - `DenominationGrid(counts: Map<Long, Int>, onCountsChange: (Map<Long, Int>) -> Unit, enabled: Boolean, modifier: Modifier)`
  - `CashAmountEditor(mode: CashInputMode, onModeChange: (CashInputMode) -> Unit, directAmountVnd: Long, onDirectAmountChange: (Long) -> Unit, counts: Map<Long, Int>, onCountsChange: (Map<Long, Int>) -> Unit, totalLabel: String, enabled: Boolean, quickPresets: List<Long> = emptyList(), modifier: Modifier)`
  - `sealed interface ManagerApprovalOutcome { data object Approved : ManagerApprovalOutcome; data class RetryInDialog(@StringRes val messageRes: Int) : ManagerApprovalOutcome; data class DismissWithError(@StringRes val messageRes: Int) : ManagerApprovalOutcome }`
  - `ManagerApprovalDialog(title: String, description: String, confirmLabel: String, initialLoginCode: String, onSubmit: suspend (approverLoginCode: String, managerPin: String) -> ManagerApprovalOutcome, onDismiss: () -> Unit, onVisibleChanged: (Boolean) -> Unit)`
  - `ClosedShiftSummaryDialog(detail: ClosedShiftDetail, onDismiss: () -> Unit)`

- [ ] **Step 1: Create `DenominationGrid.kt`**

Implement a 2-column landscape grid of all 9 VND bills (`500.000`, `200.000`, `100.000`, `50.000`, `20.000` on the left column; `10.000`, `5.000`, `2.000`, `1.000` + `"Xóa trắng"` button on the right column):
- Each row shows bill denomination (`JetBrainsMono`), `−` button (48dp touch target, disabled when qty == 0), count badge (`JetBrainsMono`), `+` button (48dp touch target), and row subtotal (`formatVnd(denom * qty)`).
- Calls `adjustDenominationCount(counts, denom, ±1)` so totals can never overflow `MAX_SHIFT_AMOUNT_VND`.

- [ ] **Step 2: Create `CashAmountEditor.kt`**

Implement the mode toggle (`Bảng kê mệnh giá | Nhập trực tiếp` via `PosChoiceTile` or M3 segmented buttons) + active input surface:
- In `CashInputMode.DENOMINATION`: renders `DenominationGrid`.
- In `CashInputMode.DIRECT`: 2-column landscape layout — left side shows the current amount card in large `JetBrainsMono`, clear button, and optional `quickPresets` chips (`0 đ`, `500k`, `1.000k`, `2.000k`); right side renders `PosNumericKeypad` (`bottomLeftLabel = "000"`, `onDigit` → `appendShiftAmountDigit`, `onBottomLeft` → `appendTripleZero`, `onBackspace` → `current / 10L`).
- Bottom summary strip shows `totalLabel` and `formatVnd(effectiveTotal)` using `PosTheme.status.successContainer` / `onSuccessContainer`.

- [ ] **Step 3: Create `ManagerApprovalDialog.kt`**

Implement `ManagerApprovalDialog` using `PosInTreeDialog(maxWidth = 760.dp)`:
- Uses `DisposableEffect(Unit)` to call `onVisibleChanged(true)` on entry and `onVisibleChanged(false)` on dispose so `OpenPosApp` activates `FLAG_SECURE` while this dialog is shown.
- 2-column landscape layout:
  - Left column: `title` + `description`, `PosTextField` for **Mã đăng nhập Quản lý** (pre-filled with `initialLoginCode`, auto-uppercased, editable), inline error `PosNoticeBanner` when `errorRes != null`, and `Cancel` / `confirmLabel` buttons (confirm enabled when `loginCode.isNotBlank() && pin.length >= SessionManager.MIN_PIN_LENGTH && !submitting`).
  - Right column: `PinEntryPad(pin = pin, onPinChange = { pin = it; errorRes = null }, enabled = !submitting)`.
- On submit: launches coroutine invoking `onSubmit(loginCode.trim().uppercase(), pin)`:
  - `Approved` → clears `pin` and closes (caller handles dialog dismissal).
  - `RetryInDialog(msg)` → clears `pin = ""`, sets `errorRes = msg`, keeps dialog open.
  - `DismissWithError(_)` → clears `pin = ""`, closes dialog (parent displays the error).

- [ ] **Step 4: Create `ClosedShiftSummaryDialog.kt`**

Implement `ClosedShiftSummaryDialog` using `PosInTreeDialog(maxWidth = 720.dp)`:
- Header: `"Biên bản bàn giao ca"` + subtitle with short shift ID (`detail.id.take(8)`).
- Scrollable body showing:
  - Metadata grid: **Mở ca** (`openedAt` + `opener.displayName`), **Đóng ca** (`closedAt` + `closer.displayName`), **Quản lý duyệt** (`approver.displayName` if non-null), **Tiền đầu ca** (`formatVnd(openingFloatVnd)`).
  - 3-dimension summary table (`Tiền mặt`, `VietQR Đã Nhận`, `VietQR Hoàn Tiền`): `Kỳ vọng`, `Thực tế`, and signed `Chênh lệch` (colored `PosTheme.status.onSuccessContainer` when 0, `PosTheme.status.onWarningContainer` when nonzero).
  - When `detail.discrepancies.isNotEmpty()`: lists each discrepancy's dimension label, Vietnamese reason label, and optional note.
- Footer: single primary **`Hoàn tất`** button calling `onDismiss`.

- [ ] **Step 5: Verify compilation and unit tests**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:compileDebugKotlin :app:testDebugUnitTest
```
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/DenominationGrid.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashAmountEditor.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ManagerApprovalDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosedShiftSummaryDialog.kt
git commit -m "feat(android): add cash amount editor, denomination grid, manager approval, and handover summary dialogs"
```

---

### Task 5: Shift Action Dialogs (`OpenShiftDialog`, `CashMovementDialog`, `CashCountDialog`, `QrObservationDialog`, `CloseShiftDialog`)

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CloseShiftDialog.kt`

**Interfaces:**
- Consumes: `ShiftStore`, `ShiftCommandResult` (Task 3); `CashAmountEditor`, `CashInputMode`, `ManagerApprovalDialog`, `ManagerApprovalOutcome` (Task 4); all pure rules in `feature/shift/rules/` (Task 2); `newRequestId`.
- Produces:
  - `OpenShiftDialog(store: ShiftStore, onDismiss: () -> Unit)`
  - `CashMovementDialog(shiftId: String, initialMethod: CashMovementMethod, managerPrefillCode: String, store: ShiftStore, onApprovalVisibleChanged: (Boolean) -> Unit, onDismiss: () -> Unit)`
  - `enum class CashCountMode { START_RECONCILIATION, RECOUNT }`
  - `CashCountDialog(shiftId: String, mode: CashCountMode, store: ShiftStore, onDismiss: () -> Unit)`
  - `QrObservationDialog(shiftId: String, initialReceivedVnd: Long, initialRefundedVnd: Long, store: ShiftStore, onDismiss: () -> Unit)`
  - `CloseShiftDialog(shiftId: String, reconciliation: ShiftReconciliation, managerPrefillCode: String, store: ShiftStore, onApprovalVisibleChanged: (Boolean) -> Unit, onClosed: (ClosedShiftDetail) -> Unit, onDismiss: () -> Unit)`

- [ ] **Step 1: Create `OpenShiftDialog.kt`**

- Uses `PosInTreeDialog(maxWidth = 820.dp)` and `CashAmountEditor(mode = CashInputMode.DIRECT, quickPresets = listOf(0L, 500_000L, 1_000_000L, 2_000_000L))`.
- Holds `remember { RetryableIntentId<OpenShiftIntent>(::newRequestId) }`.
- Confirm calls `store.openShift(totalVnd, ids.idFor(OpenShiftIntent(totalVnd)))`; on `Success`, resets `ids` and calls `onDismiss()`; on `Failure`, displays `PosNoticeBanner` inline.

- [ ] **Step 2: Create `CashMovementDialog.kt`**

- Uses `PosInTreeDialog(maxWidth = 840.dp)` with a 2-column landscape body:
  - Left column (scrollable): `PAY_IN` / `PAY_OUT` toggle, amount display card + quick chips (`50k`, `100k`, `200k`, `500k`), `CashMovementReason` radio list (`PosChoiceTile`), `PosTextField` for note (labelled required when `OTHER`, optional otherwise, showing `count/500`), and inline error banner.
  - Right column: `PosNumericKeypad` editing `amountVnd` (`000` key, clamped to `MAX_SHIFT_AMOUNT_VND`).
- Holds `remember(shiftId) { RetryableIntentId<CashMovementIntent>(::newRequestId) }`.
- Confirm validates via `validateCashMovementInput(...)`; if valid, opens `ManagerApprovalDialog`:
  - `onSubmit(approverCode, pin)` builds `CashMovementIntent(shiftId, method, amountVnd, reason, normalizeShiftNote(note), approverCode.trim().uppercase())`, calls `store.recordCashMovement(...)` with `ids.idFor(intent)`:
    - `Success` → `ids.reset()`, dismisses approval & parent dialog, returns `Approved`.
    - `Failure` with `error?.code == "MANAGER_APPROVAL_UNAVAILABLE"` → returns `RetryInDialog(failure.messageRes)` (preserving `request_id`).
    - Any other `Failure` → sets parent `errorRes = failure.messageRes`, closes approval dialog, returns `DismissWithError(failure.messageRes)`.

- [ ] **Step 3: Create `CashCountDialog.kt`**

- Uses `PosInTreeDialog(maxWidth = 820.dp)` and `CashAmountEditor(mode = CashInputMode.DENOMINATION)`.
- Holds `remember(shiftId, mode) { RetryableIntentId<Long>(::newRequestId) }`.
- Dispatches `store.startReconciliation(shiftId, totalVnd, requestId)` in `START_RECONCILIATION` mode or `store.recordCashCount(shiftId, totalVnd, requestId)` in `RECOUNT` mode.
- Surfaces blocker/validation errors (e.g. `SHIFT_ACTIVE_SERVICE_SESSION`, `SHIFT_UNSETTLED_CHECK`) inline via `PosNoticeBanner`.

- [ ] **Step 4: Create `QrObservationDialog.kt`**

- Uses `PosInTreeDialog(maxWidth = 760.dp)` with a 2-column landscape layout:
  - Left column: 2 selectable `PosChoiceTile`-styled amount cards (**Tổng tiền VietQR đã nhận** and **Tổng tiền VietQR đã hoàn trả**), initialized once on open with `initialReceivedVnd` and `initialRefundedVnd`, plus inline error banner.
  - Right column: shared `PosNumericKeypad` editing whichever card is currently selected.
- Holds `remember(shiftId) { RetryableIntentId<QrObservationIntent>(::newRequestId) }`.
- Confirm calls `store.recordQrObservation(shiftId, receivedVnd, refundedVnd, ids.idFor(QrObservationIntent(shiftId, receivedVnd, refundedVnd)))`.

- [ ] **Step 5: Create `CloseShiftDialog.kt`**

- Uses `PosInTreeDialog(maxWidth = 760.dp)`.
- Evaluates `val readiness = remember(reconciliation) { evaluateCloseReadiness(reconciliation) }`.
- Renders blocking warning banners when `missingCashCount`, `missingQrObservation`, `needsCashRecount`, or `needsQrRecheck` is true, and disables the confirm button.
- When `readiness.hasDiscrepancy == false` and `readiness.canProceed`: renders a `PosNoticeTone.Success` confirmation card (*"Số liệu khớp 100%"*) and **`Kết ca ngay`** button calling `store.closeShift(..., discrepancies = emptyList(), approverLoginCode = null, managerPin = null, requestId = ids.idFor(intent))`.
- When `readiness.hasDiscrepancy`: renders a scrollable list of each nonzero dimension with signed difference, allowed `DiscrepancyReason` selector, and required note `PosTextField` (visible only when `OTHER`).
  - Confirm calls `buildDiscrepancyInputs(...)`; if valid, opens `ManagerApprovalDialog`:
    - `onSubmit(approverCode, pin)` calls `store.closeShift(...)` with `ids.idFor(CloseShiftIntent(shiftId, finalCashId, finalQrId, inputs))` (PIN & approver excluded from intent key!).
    - `Success` → `ids.reset()`, calls `onClosed(result.data)`, returns `Approved`.
    - `MANAGER_APPROVAL_UNAVAILABLE` → returns `RetryInDialog(failure.messageRes)`.
    - Other failure (including `SHIFT_RECONCILIATION_STALE`) → sets parent `errorRes`, returns `DismissWithError(failure.messageRes)`.

- [ ] **Step 6: Verify compilation and unit tests**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:compileDebugKotlin :app:testDebugUnitTest
```
Expected: PASS.

- [ ] **Step 7: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CloseShiftDialog.kt
git commit -m "feat(android): add Part 3 shift operation dialogs"
```

---

### Task 6: Shift Screens (`NoActiveShiftView`, `OpenShiftView`, `ClosingReconciliationView`, `ShiftScreen`), `PosTopBar` 3rd Tab, and Sales/Tables Shift Banners

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/NoActiveShiftView.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosingReconciliationView.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt`

**Interfaces:**
- Consumes: `ShiftStore`, `ShiftState` (Task 3); all Task 4 & 5 dialogs; `formatVnd`, `PosTheme`, `PosSpacing`.
- Produces:
  - `enum class PosTab { SALES, TABLES, SHIFT }`
  - `enum class ShiftTabStatus { UNKNOWN, CLOSED, OPEN, CLOSING }`
  - `PosTopBar(..., shiftStatus: ShiftTabStatus = ShiftTabStatus.UNKNOWN, ...)`
  - `ShiftScreen(state: ShiftState, store: ShiftStore, connected: Boolean, managerPrefillCode: String, dialogsEnabled: Boolean, onApprovalVisibleChanged: (Boolean) -> Unit, onShowClosedSummary: (ClosedShiftDetail) -> Unit, modifier: Modifier)`
  - `SalesActions` / `OrderPanel` / `TablesScreen` accept `onGoToShift: () -> Unit` (and `TablesScreen` accepts `shiftClosing: Boolean = false`).

- [ ] **Step 1: Create `NoActiveShiftView.kt`, `OpenShiftView.kt`, and `ClosingReconciliationView.kt`**

1. `NoActiveShiftView.kt`: centered card (`maxWidth = 560.dp`) explaining the blind-count boundary + primary `Mở ca làm việc` button (disabled while `!connected || busy`).
2. `OpenShiftView.kt`: scrollable landscape layout (`maxWidth = 960.dp`):
   - Top status card: success pill `"Ca đang hoạt động"`, short shift id (`shift.id.take(8)` in `JetBrainsMono`), opener display name, formatted local `openedAt` (`HH:mm dd/MM`), and 3 action buttons: **`Nộp quỹ`** (tonal/outlined), **`Rút quỹ`** (outlined), and primary **`Kiểm tiền & Kết ca`**.
   - Bottom info card: *"Nguyên tắc kiểm đếm mù"* notice explaining why Opening Float and Expected Cash stay hidden while `OPEN`.
3. `ClosingReconciliationView.kt`: scrollable landscape layout (`maxWidth = 1040.dp`):
   - Header card: warning badge `"Đang đối soát kết ca"`, short shift id, reconciliation start time + starter display name, and primary close button (**`Kết ca chính xác (Khớp 100%)`** when `reconciliation.preview.canClose` else **`Kết ca có chênh lệch`**).
   - 4 frozen KPI metric cards in a horizontal row (`Tiền đầu ca`, `Nộp thêm`, `Rút chi`, `Thu VietQR hệ thống`) using `JetBrainsMono`.
   - 3-dimension comparison card (`Bảng đối soát 3 chiều`):
     - Header with attempt counter (`Đếm tiền: N lần · Đối soát QR: M lần`), **`Đếm lại tiền mặt`** button, and **`Cập nhật QR`** button.
     - 3 rows (`CASH`, `MANUAL_QR_RECEIVED`, `MANUAL_QR_REFUNDED`) showing `Kỳ vọng`, `Thực tế` (or `"Chưa ghi nhận"`), signed `Chênh lệch`, status pill (`Khớp` / `Lệch` / `Chưa kiểm`), and inline `"Cần kiểm lại lần 2"` hint when `recheckRequired`.

- [ ] **Step 2: Create `ShiftScreen.kt`**

- Routes between:
  1. Initial loading (`!state.loaded && state.loadError == null`)
  2. Initial load error (`!state.loaded && state.loadError != null`) with `Thử lại` button launching `store.refresh()`
  3. Active view:
     - Optional `PosNoticeBanner` for `state.notice` (e.g., *"Đã ghi nhận nộp quỹ"*) with dismiss button.
     - Optional green closed-shift banner when `state.closedBannerVisible && state.shift == null`: *"Ca làm việc đã đóng thành công"* + **`Xem lại biên bản`** button (calling `onShowClosedSummary(lastClosedShift)`) + dismiss button.
     - `NoActiveShiftView`, `OpenShiftView`, or `ClosingReconciliationView` based on `state.shift?.state`.
- Manages dialog state bound to `(shiftId, shiftState)` with `LaunchedEffect(state.shift?.id, state.shift?.state)` that auto-dismisses stale dialogs whenever the shift id or state changes remotely (and resets `onApprovalVisibleChanged(false)`).
- Gates rendering dialogs on `dialogsEnabled` (so portrait guard / lock screen / pending sheet never collide with shift dialogs).

- [ ] **Step 3: Update `PosTopBar.kt`, `OrderPanel.kt`, `SalesScreen.kt`, and `TablesScreen.kt`**

1. In `PosTopBar.kt`:
   - Add `SHIFT` to `PosTab` and `enum class ShiftTabStatus { UNKNOWN, CLOSED, OPEN, CLOSING }`.
   - Add `shiftStatus: ShiftTabStatus = ShiftTabStatus.UNKNOWN` parameter to `PosTopBar`.
   - Render a 3rd `TopBarTabPill` labelled:
     - `CLOSED` → `stringResource(R.string.shift_tab_closed)` (`"Ca làm việc · Chưa mở"`)
     - `CLOSING` → `stringResource(R.string.shift_tab_closing)` (`"Ca làm việc · Kết ca"`)
     - `OPEN` / `UNKNOWN` → `stringResource(R.string.shift_tab_label)` (`"Ca làm việc"`)
   - Keep `@Preview` updated.
2. In `OrderPanel.kt` & `SalesScreen.kt`:
   - Add `onGoToShift: () -> Unit = {}` to `SalesActions` and `OrderPanel`.
   - Update `EmptyOrderState` and active-session no-shift banner:
     - When `state.shiftClosing`: title `"Ca đang đối soát kết ca"`, body `"Hoàn tất đối soát kết ca để mở ca mới và tiếp tục bán hàng."`, action button **`Đi tới Ca làm việc`** calling `onGoToShift`.
     - When `state.shiftOpen == false && !state.shiftClosing`: title `"Chưa có ca bán hàng mở"`, body `"Mở ca bán hàng trên tab Ca làm việc để bắt đầu nhận đơn."`, action button **`Mở ca làm việc`** calling `onGoToShift`.
3. In `TablesScreen.kt`:
   - Add `shiftClosing: Boolean = false` and `onGoToShift: () -> Unit = {}`.
   - Replace the old web-only warning banner with a `PosNoticeBanner` showing the appropriate no-shift / closing-shift copy and a **`Mở ca làm việc`** / **`Đi tới Ca làm việc`** button calling `onGoToShift`.

- [ ] **Step 4: Verify compilation and unit tests**

Run:
```powershell
cd apps/android; .\gradlew.bat :app:compileDebugKotlin :app:testDebugUnitTest
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/ apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/
git commit -m "feat(android): add ShiftScreen views, PosTopBar shift tab, and shift banner actions"
```

---

### Task 7: App Wiring (`AppContainer`, `OpenPosApp`), Docs, and Full Release Verification

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- Modify: `apps/android/AGENTS.md`
- Modify: `ROADMAP.md`

**Interfaces:**
- Consumes: `ShiftStore` (Task 3), `ShiftScreen`, `ClosedShiftSummaryDialog`, `PosTab.SHIFT`, `ShiftTabStatus` (Tasks 4–6), `SaleStore.TOPIC_SHIFT`, `SaleStore.refresh(topics, includeShift = false)` & `SaleStore.applyShift` (Task 3), `AuthState.Active.roles` (Task 3).
- Produces: Complete end-to-end Android POS Part 3 integrated into `OpenPosApp`.

- [ ] **Step 1: Wire `ShiftStore` into `AppContainer.kt`**

In `AppContainer.kt`:
- Add:
```kotlin
    val shiftStore: ShiftStore = ShiftStore(
        api = ::api,
        onShiftChanged = saleStore::applyShift,
    )
```
- In the `init` sign-out collector, call `shiftStore.reset()` alongside `saleStore.clearInMemoryState()`, `checkoutController.reset()`, and `dineInController.reset()`.

- [ ] **Step 2: Wire `PosTab.SHIFT`, `ShiftScreen`, `ClosedShiftSummaryDialog`, `FLAG_SECURE`, and `/changes` routing in `OpenPosApp.kt`**

In `OpenPosApp.kt`:
1. Collect `val shiftState by container.shiftStore.state.collectAsStateWithLifecycle()`.
2. Add `var closedShiftSummary by remember(serverUrl) { mutableStateOf<ClosedShiftDetail?>(null) }` and `var managerApprovalVisible by remember(serverUrl) { mutableStateOf(false) }`.
3. Update `isPinScreenVisible` for `SecureWindowEffect`:
```kotlin
    val isPinScreenVisible = serverUrl != null &&
        (authState is AuthState.SignedOut || authState is AuthState.Locked || managerApprovalVisible)
```
4. Reset `closedShiftSummary = null` and `managerApprovalVisible = false` when `authState is AuthState.SignedOut`.
5. Update the `LaunchedEffect(lifecycleOwner, isActiveCashier, serverUrl, connectionEpoch)` refresh and `runChangeLoop`:
   - Initial refresh: launch `container.saleStore.refresh(includeShift = false)` and `container.shiftStore.refresh()`.
   - `onTopics`: if `SaleStore.TOPIC_SHIFT in topics`, launch `container.shiftStore.refresh()`, and call `container.saleStore.refresh(topics, includeShift = false)` (so `topics == SaleStore.ALL_TOPICS` still triggers `storeProfile` refresh on reconnect without duplicating `GET /shifts/current`).
6. Compute `shiftTabStatus`:
```kotlin
    val shiftTabStatus = when {
        !shiftState.loaded -> ShiftTabStatus.UNKNOWN
        shiftState.shift == null -> ShiftTabStatus.CLOSED
        shiftState.shift.state == "CLOSING" -> ShiftTabStatus.CLOSING
        else -> ShiftTabStatus.OPEN
    }
```
7. Pass `shiftStatus = shiftTabStatus` to `PosTopBar`, `onGoToShift = { activeTab = PosTab.SHIFT }` to `SalesActions` and `TablesScreen` (with `shiftClosing = saleState.shiftClosing`), and add `PosTab.SHIFT -> ShiftScreen(...)` inside the `when (activeTab)` switch.
   - `managerPrefillCode = if ("MANAGER" in activeIdentity.roles) activeIdentity.loginCode else ""`
8. Render `ClosedShiftSummaryDialog` in the top-level overlay `Box` when `!isLocked && isLandscape && closedShiftSummary != null`.

- [ ] **Step 3: Update `apps/android/AGENTS.md` and `ROADMAP.md`**

- In `apps/android/AGENTS.md`: update "What this app is", the `Layout` table (add `feature/shift/`), and the `Networking` section to document Part 3 shift management.
- In `ROADMAP.md`: mark Android Part 3 status as `Delivered (manual device UAT pending)` and link `[spec](docs/superpowers/specs/2026-12-28-android-pos-part-3-sales-shift-design.md)`.

- [ ] **Step 4: Run all verification gates (`test`, `lint`, `release`)**

Run from repo root:
```powershell
task android:test; if ($LASTEXITCODE -eq 0) { task android:lint }; if ($LASTEXITCODE -eq 0) { task android:release }
```
Expected:
- `:app:testDebugUnitTest` passes with 0 failures.
- `:app:lintDebug` passes with 0 errors.
- `:app:assembleRelease` passes with R8 minification and resource shrinking enabled.

- [ ] **Step 5: Commit**

```powershell
git add apps/android/app/src/main/java/com/laffy/openpos/app/ apps/android/AGENTS.md ROADMAP.md
git commit -m "feat(android): wire Part 3 sales shift tab, live sync, and release verification"
```

---

## Self-Review Coverage Check

- **Spec §5.1 (3rd tab `Ca làm việc`, status cue, updated Sales/Tables banners):** Task 6 & Task 7.
- **Spec §5.2 (`AuthState.roles`, Manager login pre-fill, `FLAG_SECURE` on `ManagerApprovalDialog`):** Task 3, Task 4, Task 7.
- **Spec §5.3 (`ShiftScreen` loading/error/closed banner/NoActiveShift/OpenShift/ClosingReconciliation):** Task 6.
- **Spec §5.4 (`CashAmountEditor`, `DenominationGrid`, direct keypad toggle, `0..2_147_483_647L`):** Task 2, Task 4.
- **Spec §5.5 (All 7 dialogs + stale shift-id auto-dismiss + wrong Manager PIN inline retry):** Task 4, Task 5, Task 6.
- **Spec §5.6 (`GET /changes` `"shift"` topic routed to `ShiftStore` → `SaleStore.applyShift` without duplicate fetches):** Task 3, Task 7.
- **Spec §6.1–6.4 (6 endpoints, DTOs, `discrepancies: []`, `403 MANAGER_APPROVAL_UNAVAILABLE` skipping `onAuthFailure`, `RetryableIntentId`, 20 shift error codes):** Task 1, Task 2, Task 3.
- **Spec §7 & §8 (Low-RAM, JVM unit tests only, `test`, `lint`, `release` gates):** Tasks 1–7.
