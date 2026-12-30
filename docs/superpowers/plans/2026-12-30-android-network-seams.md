# Android Network Seams Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Partition `PosApi` into five domain sub-ports backed by one shared `PosHttpTransport` with explicit per-request auth-failure handling for `shiftDetail`, centralize server wire constants/error codes in `core/network/ServerContract.kt`, replace six `AppPrefs` test fakes with one shared `FakeAppPrefs`, and collapse duplicate `FakePosApi` hooks.

**Architecture:** `AuthApi`, `ShiftApi`, `SalesApi`, `CatalogStoreApi`, and `ChangesApi` are the narrow ports; `PosApi` composes them for multi-domain callers. `PosHttpTransport` owns OkHttp, serialization, envelope decoding, timeout clients, and the single `onAuthFailure` dispatch with an explicit `AuthFailurePolicy` per transport call. Five small internal adapters map endpoints onto the transport; `PosApiClient` keeps its public constructor and implements `PosApi` by delegating to a composite of the adapters over one transport. `ServerContract.kt` is the only production home for wire states/values/error codes.

**Tech Stack:** Kotlin 2.5.0, kotlinx.serialization, OkHttp 5.5.1, kotlinx.coroutines, JUnit 4 (`:app:testDebugUnitTest`), Gradle via `apps/android/gradlew.bat`.

**Spec:** [`docs/superpowers/specs/2026-12-30-android-network-seams-design.md`](../specs/2026-12-30-android-network-seams-design.md)

## Global Constraints

- `apps/android/AGENTS.md` is binding: minSdk 24, no Google Play Services, no new dependencies, no offline write queue, PINs never stored/logged, JVM unit tests only (`src/androidTest` forbidden).
- No Gradle, version catalog, manifest, or R8 changes.
- Preserve `PosApiClient` HTTP/serialization/timeout behavior and auth-recovery semantics except the required `shiftDetail` 403 policy.
- Do not edit `apps/server/**`, `apps/web/**`, `apps/guest/**`, desktop, or launcher; only `apps/android/**` and the two `docs/superpowers/` files.
- Commands run from `apps/android` via `./gradlew.bat --console=plain <task>`; narrow tests with `--tests "<fqcn>"` while iterating, full unit suite at the end.
- Production code changes must keep existing tests green; feature tests updated only for changed test-double signatures/constants.

## Review Focus

Most likely failure classes the spec implies and tests must pin, most likely first:

1. **`shiftDetail` 403 still propagates but does not report auth failure** — `PosApiClientTest.shiftDetailForbiddenDoesNotInvokeOnAuthFailure` asserts `PosApiException(403, FORBIDDEN)` and `authFailures == 0`, while `401` on `shiftDetail` and `403` on `currentShift` still increment `authFailures` (Task 2).
2. **Manager Approval / Feature disabled / wrong unlock PIN exclusions survive the policy refactor** — existing `managerApprovalUnavailableDoesNotInvokeOnAuthFailure`, `featureDisabled403DoesNotTriggerAuthFailure`, and `wrongUnlockPinDoesNotReportAuthFailure` must stay green; true `403 FORBIDDEN` on cash movement still notifies (Task 2).
3. **Endpoint request parity** — every adapter keeps exact method/path/query/body/decoding (including `changes` 10s long-poll and `health` 404 mapping) as pinned by `PosApiClientTest` and `PosApiTest` (Task 2).
4. **Error-code mapping unchanged after centralization** — `ErrorMessagesTest` and controller tests (`DISCOUNT_ZERO_UNCONFIRMED`, `MANAGER_APPROVAL_UNAVAILABLE`, commit failure codes) still resolve and branch identically (Task 1).
5. **Test-double signature updates preserve assertions** — `FakePosApi` recording strings (`commit <id> <reqId>[ confirmZero]`, `abandon <id> <reqId> <reason>`) and `FakeAppPrefs` field semantics keep `SaleStoreTest`, `CheckoutControllerTest`, `DineInControllerTest`, `SessionManagerTest`, `ConnectControllerTest`, `ManualDiscountControllerTest` green (Tasks 4 and 5).

---

## File Structure Map

| File | Action | Responsibility |
| --- | --- | --- |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/ServerContract.kt` | Create | `WireStates`, `WireValues`, `ServerErrorCodes` |
| `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt` | Modify | Error-code map keys via `ServerErrorCodes.*` |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt` | Modify | `PosApi : AuthApi, ShiftApi, SalesApi, CatalogStoreApi, ChangesApi` |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/AuthApi.kt`, `ShiftApi.kt`, `SalesApi.kt`, `CatalogStoreApi.kt`, `ChangesApi.kt` | Create | Narrow port interfaces |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosHttpTransport.kt` | Create | Shared transport, `AuthFailurePolicy`, envelope/error/auth dispatch |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/AuthApiClient.kt`, `ShiftApiClient.kt`, `SalesApiClient.kt`, `CatalogStoreApiClient.kt`, `ChangesApiClient.kt` | Create | Endpoint adapters + request body serializers |
| `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt` | Modify | Facade, composite delegation, `PosApiException`, defaults |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SessionManager.kt` | Modify | `api: () -> AuthApi`, auth-session wire constants |
| `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt` | Modify | `api: () -> CatalogStoreApi` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt` | Modify | `api: () -> ShiftApi` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftStore.kt` | Modify | `api: () -> ShiftApi`, error-code constants |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/PendingOrdersController.kt` | Modify | `api: () -> SalesApi`, constants |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ManualDiscountController.kt` | Modify | `executeApply(api: SalesApi)`, drop cross-feature code const |
| Feature files listed in spec §5 | Modify | Wire/error constants migration |
| `apps/android/app/src/test/java/com/laffy/openpos/testing/FakeAppPrefs.kt` | Create | Shared `AppPrefs` fake |
| `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt` | Modify | Remove duplicate commit/abandon hooks |
| `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt` | Modify | New `shiftDetail` 403 test |
| Six `AppPrefs` test files + three hook-using controller/store tests | Modify | Use shared fake and single hooks |
| `apps/android/AGENTS.md` | Modify | Document seam layout and 403 policy |

---

### Task 1: Centralize server wire contract and error codes

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/core/network/ServerContract.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/core/error/ErrorMessages.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/**` wire/error constant sites listed in spec §3.4/§5 (SessionManager, SignInScreen, StoreFeaturesStore none, ShiftDetailDialog, ShiftScreen, DineInPanel, CompactOrderSummary, DineIn, ManualDiscounts, Phase, SessionActions, OrderPanel, SalesScreen, PendingOrders, PendingOrderLines, PendingOrdersController, Unassigned, Discounts, DraftItemWarning, CompletedSaleDetailDialog, ShiftDetailFormatting, ShiftDetailSections, ShiftStore, CheckoutController, DineInController, ManualDiscountController, ConnectController, OpenPosApp, SaleStore, CashMovementDialog, CloseShiftDialog, PosApiClient constants)
- Test: existing `core/error/ErrorMessagesTest`, plus full `:app:testDebugUnitTest` later

**Interfaces:**
- Produces: `WireStates.*`, `WireValues.*`, `ServerErrorCodes.*` in `com.laffy.openpos.core.network`.
- Consumes: nothing new.

- [ ] **Step 1: Create `ServerContract.kt`**

```kotlin
object WireStates {
    const val ACTIVE = "ACTIVE"
    const val OPEN = "OPEN"
    const val CLOSING = "CLOSING"
    const val CLOSED = "CLOSED"
    const val EDITABLE = "EDITABLE"
    const val SETTLED = "SETTLED"
    const val MERGED = "MERGED"
    const val COMPLETED = "COMPLETED"
    const val QUEUED = "QUEUED"
    const val IN_PREPARATION = "IN_PREPARATION"
    const val READY = "READY"
    const val FULFILLED = "FULFILLED"
    const val CANCELLED = "CANCELLED"
    const val WASTED = "WASTED"
    const val FAILED = "FAILED"
    const val AUTHENTICATED = "authenticated"
    const val LOCKED = "locked"
    const val SIGNED_OUT = "signed_out"
}

object WireValues {
    const val SERVICE_MODE_DINE_IN = "DINE_IN"
    const val SERVICE_MODE_TAKEAWAY = "TAKEAWAY"
    const val PAYMENT_METHOD_CASH = "CASH"
    const val PAYMENT_METHOD_MANUAL_QR = "MANUAL_QR"
    const val MOVEMENT_METHOD_PAY_IN = "PAY_IN"
    const val MOVEMENT_METHOD_PAY_OUT = "PAY_OUT"
    const val ABANDON_REASON_CUSTOMER_REQUEST = "CUSTOMER_REQUEST"
    const val ABANDON_REASON_CUSTOMER_LEFT = "CUSTOMER_LEFT"
    const val PRIORITY_REMAKE = "REMAKE"
    const val ROLE_MANAGER = "MANAGER"
    const val WORKSPACE_CASHIER = "cashier"
    const val DISCOUNT_SCOPE_ITEM = "ITEM"
    const val DISCOUNT_SCOPE_BILL = "BILL"
    const val DISCOUNT_SOURCE_MANUAL = "MANUAL"
    const val ADJUSTMENT_KIND_CANCELLATION = "CANCELLATION"
    const val ADJUSTMENT_KIND_COMP = "COMP"
    const val ADJUSTMENT_KIND_WITHDRAWAL = "WITHDRAWAL"
}

object ServerErrorCodes {
    const val NETWORK_ERROR = "NETWORK_ERROR"
    const val INVALID_RESPONSE = "INVALID_RESPONSE"
    const val EMPTY_RESPONSE = "EMPTY_RESPONSE"
    const val UNAUTHORIZED = "UNAUTHORIZED"
    const val FORBIDDEN = "FORBIDDEN"
    // ... every key of ERROR_CODE_RESOURCES (100 codes) plus MODIFIER_OPTION_INVALID = "MODIFIER_OPTION_INVALID"
}
```

- [ ] **Step 2: Migrate `ErrorMessages.kt` keys to `ServerErrorCodes.*` and `"NETWORK_ERROR"` comparison**

Every map key `"CODE"` becomes `ServerErrorCodes.CODE`; `error.code == "NETWORK_ERROR"` becomes `error.code == ServerErrorCodes.NETWORK_ERROR`. Preserve map values and ordering.

- [ ] **Step 3: Migrate production wire/error literals to constants**

Replace local `private const val SHIFT_STATE_OPEN = "OPEN"` style constants and literal comparisons/branches in feature/app files with `WireStates.*`, `WireValues.*`, `ServerErrorCodes.*` (including `ManualDiscountController.CODE_DISCOUNT_ZERO_UNCONFIRMED` removal and checkout/dine-in controller imports). Keep preview fixture literals if they are display-only; all production state/error checks use constants.

- [ ] **Step 4: Verify compile and existing tests**

Run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.core.error.ErrorMessagesTest" --tests "com.laffy.openpos.feature.sales.rules.*"`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/android/app/src/main apps/android/app/src/test
git commit -m "refactor(android/network): centralize server wire states and error codes"
```

---

### Task 2: Split `PosApi` seams, extract shared transport, fix `shiftDetail` 403 auth failure

**Review:** per-task — authentication

**Files:**
- Create: `AuthApi.kt`, `ShiftApi.kt`, `SalesApi.kt`, `CatalogStoreApi.kt`, `ChangesApi.kt`, `PosHttpTransport.kt`, `AuthApiClient.kt`, `ShiftApiClient.kt`, `SalesApiClient.kt`, `CatalogStoreApiClient.kt`, `ChangesApiClient.kt` under `core/network/`
- Modify: `core/network/PosApi.kt`, `core/network/PosApiClient.kt`
- Test: `app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`

**Interfaces:**
- Consumes: `ServerErrorCodes`, `WireValues` from Task 1.
- Produces: `PosApi : AuthApi, ShiftApi, SalesApi, CatalogStoreApi, ChangesApi`; `class PosApiClient(baseUrl, token, onAuthFailure, httpClient, json, ioDispatcher) : PosApi` with identical constructor; internal `PosHttpTransport`, `AuthFailurePolicy`.

- [ ] **Step 1: Write failing test `shiftDetailForbiddenDoesNotInvokeOnAuthFailure` in `PosApiClientTest`**

```kotlin
@Test
fun shiftDetailForbiddenDoesNotInvokeOnAuthFailure() {
    // 403 FORBIDDEN on /api/v1/reports/shifts/sh-blind/detail -> exception, 0 auth failures
    // 401 UNAUTHORIZED on /api/v1/reports/shifts/sh-expired/detail -> exception, 1 auth failure
    // 403 FORBIDDEN on /api/v1/shifts/current -> exception, 2 auth failures
    // use manual server.createContext(...) registration then server.start() once
}
```

Assert `shiftErr.statusCode == 403`, `shiftErr.code == "FORBIDDEN"`, `authFailures == 0` after `shiftDetail("sh-blind")`; then `401` on `shiftDetail("sh-expired")` makes `authFailures == 1`; then `403 FORBIDDEN` on `currentShift()` makes `authFailures == 2`.

- [ ] **Step 2: Run the test to verify it fails**

Run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.PosApiClientTest.shiftDetailForbiddenDoesNotInvokeOnAuthFailure"`
Expected: FAIL — current client invokes `onAuthFailure` for the `shiftDetail` 403 (`authFailures` 1 instead of 0).

- [ ] **Step 3: Write the five port interfaces and composite `PosApi`**

Move method signatures verbatim from `PosApi.kt` into the domain files per spec §3.1; `PosApi.kt` becomes `interface PosApi : AuthApi, ShiftApi, SalesApi, CatalogStoreApi, ChangesApi`. Keep defaults on `commit` and `abandon` (using `WireValues.ABANDON_REASON_CUSTOMER_REQUEST`).

- [ ] **Step 4: Implement `PosHttpTransport` and `AuthFailurePolicy`**

Move `apiUrl`, `buildRequest`, `jsonBody`, `get`, `getNullable`, `post`, `postUnit`, `put`, `patch`, `deleteWithRequestId`, `executeEnvelope`, `executeNullableEnvelope`, `decodeEnvelopeData`, `apiError`, `decodeOptionalEnvelope`, `decodeBody`, `executeCall`, `Call.await`, `JSON_MEDIA_TYPE`, `EMPTY_JSON_BODY`, `defaultJson` shape, `defaultHttpClient` shape, long-poll client into transport (`defaultJson`/`defaultHttpClient` stay in `PosApiClient` companion as today). Thread `authFailurePolicy` through request/execute helpers; `apiError` decides notification via `policy`:

```kotlin
val notify = policy.shouldNotify(statusCode, code)
if (notify) onAuthFailure(tokenUsed, error)
```

No `SKIP_AUTH_FAILURE_PATHS` and no global `MANAGER_APPROVAL_UNAVAILABLE` / `FEATURE_DISABLED` check remain.

- [ ] **Step 5: Implement five adapters and delegate from `PosApiClient`**

- `AuthApiClient`: `health` (unchanged 404/`HTTP_${code}` behavior), `signIn`/`unlock` with `AuthFailurePolicy.Silent`, remaining auth calls default.
- `ShiftApiClient`: `shiftDetail` with `AuthFailurePolicy(notifyOnForbidden = false)`; `recordCashMovement` and `closeShift` with `AuthFailurePolicy.ignoreForbiddenCodes(ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE)`; others default.
- `CatalogStoreApiClient`: `features` with `AuthFailurePolicy.ignoreForbiddenCodes(ServerErrorCodes.FEATURE_DISABLED)`; others default.
- `SalesApiClient`: all sales/session/draft/discount/payment/preparation methods default policy; `abandon` default reason from `WireValues`.
- `ChangesApiClient`: `changes` via transport long-poll client.
- `PosApiClient` keeps constructor `(baseUrl, token, onAuthFailure, httpClient, json, ioDispatcher)`, implements `PosApi by composite` where composite delegates five adapters over one `PosHttpTransport`. Keep `PosApiException` and `defaultHttpClient()` available as before (existing callers/tests).

- [ ] **Step 6: Run client tests and new test**

Run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.core.network.*"`
Expected: PASS (new 403 test + existing `PosApiClientTest`/`PosApiTest` auth tests).

- [ ] **Step 7: Commit**

```bash
git add apps/android/app/src/main apps/android/app/src/test
git commit -m "refactor(android/network): split PosApi seams over shared HTTP transport"
```

---

### Task 3: Narrow store/controller dependencies to their ports

**Review:** per-task — authentication

**Files:**
- Modify: `feature/auth/SessionManager.kt`, `core/features/StoreFeaturesStore.kt`, `feature/shift/ShiftDetailStore.kt`, `feature/shift/ShiftStore.kt`, `feature/pending/PendingOrdersController.kt`, `feature/discount/ManualDiscountController.kt`, `app/AppContainer.kt` (only if a reference does not adapt via function covariance)

**Interfaces:**
- Consumes: `AuthApi`, `CatalogStoreApi`, `ShiftApi`, `SalesApi` from Task 2.
- Produces: constructor signatures in spec §4 (`SessionManager(api: () -> AuthApi, ...)`, `StoreFeaturesStore(api: () -> CatalogStoreApi)`, `ShiftDetailStore(api: () -> ShiftApi, ...)`, `ShiftStore(api: () -> ShiftApi, ...)`, `PendingOrdersController(api: () -> SalesApi, ...)`, `ManualDiscountController.executeApply(api: SalesApi, ...)`).

- [ ] **Step 1: Update constructor parameter types and imports**

Change `api: () -> PosApi` to each narrow `() -> XApi`; change `ManualDiscountController.executeApply(api: PosApi, ...)` to `SalesApi`. `AppContainer` passes `::api` (`PosApi` is a subtype of every port; function return types are covariant). Verify compilation; if Kotlin rejects a callable reference, use `{ api() }` at that call site.

- [ ] **Step 2: Run affected store/controller tests**

Run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.feature.auth.SessionManagerTest" --tests "com.laffy.openpos.core.features.StoreFeaturesStoreTest" --tests "com.laffy.openpos.feature.shift.ShiftDetailStoreTest" --tests "com.laffy.openpos.feature.shift.ShiftStoreTest" --tests "com.laffy.openpos.feature.pending.PendingOrdersControllerTest" --tests "com.laffy.openpos.feature.discount.ManualDiscountControllerTest"`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add apps/android/app/src/main
git commit -m "refactor(android/network): depend narrow stores on domain ports"
```

---

### Task 4: Extract one shared `FakeAppPrefs`

**Files:**
- Create: `apps/android/app/src/test/java/com/laffy/openpos/testing/FakeAppPrefs.kt`
- Modify: `SessionManagerTest.kt`, `CheckoutControllerTest.kt`, `ConnectControllerTest.kt`, `DineInControllerTest.kt`, `ManualDiscountControllerTest.kt`, `SaleStoreTest.kt`

**Interfaces:**
- Produces: `class FakeAppPrefs(override var serverUrl: String? = null, override var token: String? = null, override var lastLoginCode: String? = null, override var activeSessionId: String? = null) : AppPrefs` in `com.laffy.openpos.testing`.

- [ ] **Step 1: Create `FakeAppPrefs.kt`**

Implement the four `AppPrefs` properties as constructor-supplied mutable fields with `null` defaults.

- [ ] **Step 2: Delete six private fakes and update references**

Remove `private class FakeAppPrefs`, `FakeCheckoutPrefs`, `FakeDineInPrefs`, `FakeDiscountPrefs`, `FakeSalePrefs`; add `import com.laffy.openpos.testing.FakeAppPrefs` and replace usages with `FakeAppPrefs(...)`. Preserve each test's explicit `activeSessionId` constructor argument; defaults are all null (none of the non-SessionManager tests asserts `serverUrl`/`token`/`lastLoginCode` defaults). Update/remove now-unused `AppPrefs` imports.

- [ ] **Step 3: Run the six test classes**

Run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.feature.auth.SessionManagerTest" --tests "com.laffy.openpos.feature.checkout.CheckoutControllerTest" --tests "com.laffy.openpos.feature.connect.ConnectControllerTest" --tests "com.laffy.openpos.feature.dinein.DineInControllerTest" --tests "com.laffy.openpos.feature.discount.ManualDiscountControllerTest" --tests "com.laffy.openpos.feature.sales.SaleStoreTest"`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/android/app/src/test
git commit -m "test(android/testing): share one FakeAppPrefs across tests"
```

---

### Task 5: Collapse duplicate `FakePosApi` commit/abandon hooks

**Files:**
- Modify: `apps/android/app/src/test/java/com/laffy/openpos/testing/FakePosApi.kt`
- Modify: `CheckoutControllerTest.kt`, `DineInControllerTest.kt`, `SaleStoreTest.kt`

**Interfaces:**
- Produces: `var onCommit: suspend (sessionId: String, requestId: String, confirmZero: Boolean) -> ServiceSession`; `var onAbandon: suspend (sessionId: String, requestId: String, reason: String) -> ServiceSession`. Recording strings unchanged.

- [ ] **Step 1: Replace hook pairs in `FakePosApi`**

Remove `onCommitWithConfirmZero` and `onAbandonWithReason`; `onCommit` takes `confirmZero`, `onAbandon` takes `reason`; overrides record calls as before and invoke the single handlers.

- [ ] **Step 2: Update test lambdas**

All `api.onCommit = { _, _ -> ... }` → add third `_`; all `api.onCommitWithConfirmZero = { ... }` → `api.onCommit = { ... }`; `api.onAbandon = { _, _ -> ... }` → add third `_`; `api.onAbandonWithReason = { ... }` → `api.onAbandon = { ... }`.

- [ ] **Step 3: Run affected tests**

Run: `./gradlew.bat --console=plain :app:testDebugUnitTest --tests "com.laffy.openpos.feature.checkout.CheckoutControllerTest" --tests "com.laffy.openpos.feature.dinein.DineInControllerTest" --tests "com.laffy.openpos.feature.sales.SaleStoreTest"`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/android/app/src/test
git commit -m "test(android/testing): collapse duplicate FakePosApi hooks"
```

---

### Task 6: Documentation and final Android verification

**Files:**
- Modify: `apps/android/AGENTS.md` (network layer layout + auth-failure policy notes)

- [ ] **Step 1: Update `apps/android/AGENTS.md` network bullet/paragraph**

Mention five domain ports + shared transport + `ServerContract.kt`, and that `shiftDetail` `403` is handled by the store revalidation without `onAuthFailure`.

- [ ] **Step 2: Run full Android verification**

```bat
cd apps/android
gradlew.bat --console=plain :app:testDebugUnitTest
gradlew.bat --console=plain :app:assembleDebug
gradlew.bat --console=plain :app:lintDebug
cd ../..
git diff --check
```

Expected: all PASS; lint 0 errors (report any clearly pre-existing unrelated failure instead of fixing unrelated code).

- [ ] **Step 3: Confirm done-when checklist**

Re-read spec §7 checklist; verify `git grep -n "ManualDiscountController.CODE_DISCOUNT_ZERO_UNCONFIRMED"` and production wire/error literal duplicates return nothing outside `ServerContract.kt`; confirm `StoreFeaturesStore`, `ShiftDetailStore`, `SessionManager` signatures use narrow ports.

- [ ] **Step 4: Commit docs and push/PR**

```bash
git add apps/android/AGENTS.md docs/superpowers/specs/2026-12-30-android-network-seams-design.md docs/superpowers/plans/2026-12-30-android-network-seams.md
git commit -m "docs(android): document network seams and 403 auth policy"
git push -u origin HEAD
```

Open PR against `master` with `Closes #109`, wait for green CI, squash-merge, verify issue closed.
