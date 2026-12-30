# Android Network Seams: Domain Sub-ports, Shared HTTP Transport, Wire Constants, and Test Doubles

Date: 2026-12-30
Status: implemented
Issue: #109

Items marked **[call]** were decided by the author during design rather than stated upfront.

## 1. Intent

The Android client's `core/network/PosApi` had grown into one flat 55-method seam
(the issue measured 62 at `5d40cd0c`; `health` and subdivision shrank that list to 55
on current `master`). Every store, controller, and test double depended on the whole seam
even when it called one endpoint, and six different problems fell out of that coupling:

- **Flat port**: `StoreFeaturesStore`, `ShiftDetailStore`, `SessionManager`, `ShiftStore`,
  and `PendingOrdersController` each used one domain of `PosApi` but accepted the entire
  interface (and `FakePosApi` had to implement all 55 methods).
- **Hardcoded 403 exclusion leak**: `PosApiClient.apiError` skipped `onAuthFailure` only for
  `MANAGER_APPROVAL_UNAVAILABLE` and `FEATURE_DISABLED`, and skipped auth failures by URL path
  for `/auth/unlock` and `/auth/sign-in`. A `403 FORBIDDEN` from `shiftDetail` (returned to
  cashiers when `blind_shift_count` is ON) therefore fired `SessionManager.onAuthFailure`,
  which re-fetched `/auth/session` even though `ShiftDetailStore` already owns the 403
  revalidation path.
- **Scattered wire contract**: `"OPEN"` / `"CLOSING"` in six files, `"EDITABLE"` in nine
  files, `"MANAGER_APPROVAL_UNAVAILABLE"` in four files, `"DISCOUNT_ZERO_UNCONFIRMED"`
  imported from `feature.discount.ManualDiscountController` by checkout and dine-in
  controllers, and the full server error-code catalog duplicated between
  `core/error/ErrorMessages.kt` and feature checks.
- **Duplicate `AppPrefs` test fakes**: six private fakes repeated in `SessionManagerTest`,
  `CheckoutControllerTest`, `ConnectControllerTest`, `DineInControllerTest`,
  `ManualDiscountControllerTest`, and `SaleStoreTest`.
- **Dual legacy `FakePosApi` hooks**: `onCommit` / `onCommitWithConfirmZero` and
  `onAbandon` / `onAbandonWithReason` forced tests to pick a hook based on whether the
  newer parameter was present.

This change makes the seams explicit without changing any business behavior, server
contract, or feature logic.

## 2. Goals, Non-goals, Constraints

### Goals

- Split `PosApi` into five domain-aligned ports — `AuthApi`, `ShiftApi`, `SalesApi`,
  `CatalogStoreApi`, `ChangesApi` — composed back into `PosApi`.
- Extract one shared `PosHttpTransport` that owns OkHttp calls, bearer header,
  envelope/error decoding, `PosApiException` construction, long-poll client, and the single
  `onAuthFailure` dispatch point; the per-domain adapters contain only endpoint mapping.
- Make auth-failure reporting an explicit per-request transport policy:
  - `shiftDetail` `403` never invokes `onAuthFailure`; `ShiftDetailStore` keeps handling it
    via `clear()` + `onForbidden` (which revalidates `StoreFeaturesStore`).
  - `401` on `shiftDetail` and ordinary `403`s on other endpoints still notify.
  - `MANAGER_APPROVAL_UNAVAILABLE` (cash movement, shift close), `FEATURE_DISABLED`
    (`features`), and `/auth/sign-in` + `/auth/unlock` exceptions stay behavior-compatible
    but are declared at the call site instead of in a global path/code list.
- Centralize server wire states, wire enum values, and server error codes in one
  `core/network/ServerContract.kt` module, with zero cross-feature error-code imports.
- Replace the six `AppPrefs` test fakes with one `testing/FakeAppPrefs`.
- Collapse `FakePosApi`'s commit and abandon hooks to one handler each.

### Non-goals

- No feature business-logic, Compose UI, navigation, or copy changes.
- No server, web, guest, desktop, or launcher changes.
- No Gradle, dependency, minSdk, manifest, or R8 changes.
- No refactor of #103 (shift orchestration), #104 (request ids), #105 (Sales Session
  consolidation), or #107 (concurrency/state gates).
- No behavior change to `PosApiClient` HTTP/serialization/timeout behavior beyond the
  explicit 403 policy above.

### Constraints

- `apps/android/AGENTS.md` is binding: minSdk 24, no Google Play Services, no new
  dependencies, no offline write queue, PINs never stored/logged, JVM unit tests only.
- Preserve existing auth-recovery semantics: wrong `/auth/unlock` PIN does not sign the
  cashier out; `403 FORBIDDEN` on cash movement still refreshes the session; `403
  MANAGER_APPROVAL_UNAVAILABLE` keeps the Manager Approval dialog open; `403
  FEATURE_DISABLED` never signs out.
- Scope stays in `apps/android/**` plus the two `docs/superpowers/` files.

## 3. Decisions and Approaches

### 3.1 Port split **[call]**

Options considered:

1. **Per-endpoint micro-interfaces** (e.g. `FeaturesApi`, `ShiftDetailApi`, …): rejected —
   proliferation of ~30 one-method interfaces makes imports and wiring noisier than the
   problem being solved.
2. **Keep flat `PosApi`, only extract transport**: rejected — narrow stores would still
   compile against all 55 methods, and `FakePosApi` would still be forced to implement every
   endpoint.
3. **Five domain-aligned ports composed by `PosApi`** (chosen):
   - `AuthApi` — `health`, `signIn`, `declareCashier`, `authSession`, `unlock`, `lock`,
     `signOut`, `activity` (8).
   - `ShiftApi` — `currentShift`, `openShift`, `recordCashMovement`, `startReconciliation`,
     `recordCashCount`, `recordQrObservation`, `closeShift`, `shiftDetail`, `completedSale`
     (9). `completedSale` lives here because it is the read-only drill-down for
     `ShiftDetailDialog`; `health` lives in `AuthApi` because it is the unauthenticated
     connectivity/session bootstrap probe and does not justify a sixth port. **[call]**
   - `SalesApi` — the 33 session/draft/check/discount/payment/preparation commands.
   - `CatalogStoreApi` — `sellableMenu`, `tablesOverview`, `storeProfile`, `features` (4).
   - `ChangesApi` — `changes` (1).
   - `PosApi : AuthApi, ShiftApi, SalesApi, CatalogStoreApi, ChangesApi` remains the
     composite used by stores/controllers that genuinely span domains (`SaleStore`,
     `CheckoutController`, `DineInController`, `OpenPosApp`). Existing call sites and
     `FakePosApi` keep compiling against the composite.

Narrow consumers take only their port: `SessionManager` → `() -> AuthApi`,
`StoreFeaturesStore` → `() -> CatalogStoreApi`, `ShiftDetailStore` → `() -> ShiftApi`,
`ShiftStore` → `() -> ShiftApi`, `PendingOrdersController` → `() -> SalesApi`, and
`ManualDiscountController.executeApply` → `SalesApi`. **[call]**

### 3.2 Shared transport and adapter layout **[call]**

- `PosHttpTransport` holds `baseUrl`, `apiRoot`, the shared `OkHttpClient`, the lazy
  15s/20s `longPollClient`, `Json`, `ioDispatcher`, bearer-token lookup, envelope decoding,
  HTTP-error mapping, and the sole `onAuthFailure` callback invocation.
- One small internal adapter per port (`AuthApiClient`, `ShiftApiClient`,
  `SalesApiClient`, `CatalogStoreApiClient`, `ChangesApiClient`) owns only URL/body
  serialization and endpoint methods. Their request-body `@Serializable` classes move
  next to the adapter that uses them.
- `PosApiClient` keeps its exact public constructor (adding no parameters) and implements
  `PosApi` by delegating to a `CompositePosApi` that composes the five adapters over one
  transport instance. `PosApiClient.defaultHttpClient()` stays available for
  `AppContainer` and tests.
- No OkHttp call, envelope decode, or `PosApiException` creation is duplicated in an
  adapter.

### 3.3 Explicit auth-failure policy **[call]**

`PosHttpTransport` never inspects URL paths or a global error-code blocklist. Every
transport helper accepts `authFailurePolicy: AuthFailurePolicy = AuthFailurePolicy.Default`:

```kotlin
class AuthFailurePolicy(
    val notifyOnUnauthorized: Boolean = true,
    val notifyOnForbidden: Boolean = true,
    val ignoredForbiddenCodes: Set<String> = emptySet(),
) {
    companion object {
        val Default = AuthFailurePolicy()
        val Silent = AuthFailurePolicy(notifyOnUnauthorized = false, notifyOnForbidden = false)
        fun ignoreForbiddenCodes(vararg codes: String): AuthFailurePolicy =
            AuthFailurePolicy(ignoredForbiddenCodes = codes.toSet())
    }
}
```

Call-site policy:

| Endpoint | Policy | Preserved behavior |
| --- | --- | --- |
| `shiftDetail` | `AuthFailurePolicy(notifyOnForbidden = false)` | Any `403` (including `FORBIDDEN` when `blind_shift_count` is ON) reaches `ShiftDetailStore.onForbidden` without `SessionManager.onAuthFailure`; `401` still notifies. |
| `recordCashMovement`, `closeShift` | `AuthFailurePolicy.ignoreForbiddenCodes(ServerErrorCodes.MANAGER_APPROVAL_UNAVAILABLE)` | Wrong Manager PIN stays inline in the dialog; `403 FORBIDDEN` still notifies. |
| `features` | `AuthFailurePolicy.ignoreForbiddenCodes(ServerErrorCodes.FEATURE_DISABLED)` | Existing `FEATURE_DISABLED` behavior stays. |
| `signIn`, `unlock` | `AuthFailurePolicy.Silent` | Replaces `SKIP_AUTH_FAILURE_PATHS`; wrong PIN / bad credentials never report auth failure. |
| everything else | `AuthFailurePolicy.Default` | `401`/`403` notify as today. |

The path exclusion list and the `MANAGER_APPROVAL_UNAVAILABLE` / `FEATURE_DISABLED`
hardcoded 403 exclusion are deleted.

### 3.4 Wire constants module **[call]**

One file `core/network/ServerContract.kt` with three top-level objects:

- `WireStates` — server state strings: `ACTIVE`, `OPEN`, `CLOSING`, `CLOSED`, `EDITABLE`,
  `SETTLED`, `MERGED`, `COMPLETED`, `QUEUED`, `IN_PREPARATION`, `READY`, `FULFILLED`,
  `CANCELLED`, `WASTED`, `FAILED`, plus auth-session states `AUTHENTICATED` (`"authenticated"`),
  `LOCKED` (`"locked"`), `SIGNED_OUT` (`"signed_out"`).
- `WireValues` — non-state wire enum strings shared across features: service modes
  (`DINE_IN`, `TAKEAWAY`), payment methods (`CASH`, `MANUAL_QR`), shift movement methods
  (`PAY_IN`, `PAY_OUT`), abandon/withdraw reasons (`CUSTOMER_REQUEST`, `CUSTOMER_LEFT`),
  `PRIORITY_REMAKE`, `ROLE_MANAGER`, `WORKSPACE_CASHIER`, discount scope/source
  (`ITEM`, `BILL`, `MANUAL`), adjustment kinds (`CANCELLATION`, `COMP`, `WITHDRAWAL`).
- `ServerErrorCodes` — transport/client codes (`NETWORK_ERROR`, `INVALID_RESPONSE`,
  `EMPTY_RESPONSE`) and every server error code used by `ErrorMessages` plus the
  unavailable-reason code `MODIFIER_OPTION_INVALID` used by `DraftItemWarning`.

All production usages move to these objects. `ErrorMessages` becomes a
`ServerErrorCodes.* → @StringRes` map, `ManualDiscountController.CODE_DISCOUNT_ZERO_UNCONFIRMED`
is deleted, and checkout/dine-in controllers reference
`ServerErrorCodes.DISCOUNT_ZERO_UNCONFIRMED` directly (zero feature-to-feature error-code
imports). Raw JSON payload literals inside tests remain literal because they simulate the
server wire format; assertions/exception constructors in feature tests are updated where
they referenced removed constants.

### 3.5 Test doubles **[call]**

- `testing/FakeAppPrefs.kt` is the single fake with all-null defaults:
  `class FakeAppPrefs(override var serverUrl: String? = null, override var token: String? = null, override var lastLoginCode: String? = null, override var activeSessionId: String? = null) : AppPrefs`.
  The six private fakes (`FakeAppPrefs` in SessionManagerTest/ConnectControllerTest,
  `FakeCheckoutPrefs`, `FakeDineInPrefs`, `FakeDiscountPrefs`, `FakeSalePrefs`) are deleted.
- `FakePosApi` exposes one commit handler
  `var onCommit: suspend (sessionId: String, requestId: String, confirmZero: Boolean) -> ServiceSession`
  and one abandon handler
  `var onAbandon: suspend (sessionId: String, requestId: String, reason: String) -> ServiceSession`.
  Call recording strings stay identical (`commit <id> <reqId>[ confirmZero]`,
  `abandon <id> <reqId> <reason>`), so existing assertion strings stay valid.

## 4. Interfaces

```kotlin
package com.laffy.openpos.core.network

interface PosApi : AuthApi, ShiftApi, SalesApi, CatalogStoreApi, ChangesApi

interface AuthApi {
    suspend fun health(): HealthStatus
    suspend fun signIn(loginCode: String, pin: String): SignInResult
    suspend fun declareCashier()
    suspend fun authSession(): AuthSession
    suspend fun unlock(pin: String)
    suspend fun lock()
    suspend fun signOut()
    suspend fun activity()
}

interface CatalogStoreApi {
    suspend fun sellableMenu(): List<MenuCategory>
    suspend fun tablesOverview(): List<TableOverviewRow>
    suspend fun storeProfile(): StoreProfile
    suspend fun features(): Map<String, Boolean>
}

interface ChangesApi {
    suspend fun changes(since: String?): ChangeSignal
}
```

`ShiftApi` and `SalesApi` carry the method signatures moved verbatim from the old flat
`PosApi` (including default parameters `commit(..., confirmZero: Boolean = false)` and
`abandon(..., reason: String = WireValues.ABANDON_REASON_CUSTOMER_REQUEST)`).

Narrow store constructors after migration:

```kotlin
class SessionManager(private val api: () -> AuthApi, ...)
class StoreFeaturesStore(private val api: () -> CatalogStoreApi)
class ShiftDetailStore(private val api: () -> ShiftApi, private val onForbidden: suspend () -> Unit = {})
class ShiftStore(private val api: () -> ShiftApi, ...)
class PendingOrdersController(private val api: () -> SalesApi, ...)
```

## 5. Implementation

Files created:

- `core/network/ServerContract.kt`
- `core/network/AuthApi.kt`, `ShiftApi.kt`, `SalesApi.kt`, `CatalogStoreApi.kt`, `ChangesApi.kt`
- `core/network/PosHttpTransport.kt` (transport + `AuthFailurePolicy`)
- `core/network/AuthApiClient.kt`, `ShiftApiClient.kt`, `SalesApiClient.kt`,
  `CatalogStoreApiClient.kt`, `ChangesApiClient.kt`
- `app/src/test/java/com/laffy/openpos/testing/FakeAppPrefs.kt`

Files changed:

- `core/network/PosApi.kt` (composite interface), `core/network/PosApiClient.kt`
  (facade + `PosApiException` + `defaultHttpClient`/`defaultJson` + composite delegation)
- `core/error/ErrorMessages.kt` (codes via `ServerErrorCodes`)
- `feature/auth/SessionManager.kt`, `SignInScreen.kt`
- `core/features/StoreFeaturesStore.kt`
- `feature/shift/ShiftDetailStore.kt`, `ShiftStore.kt`, `rules/ShiftDetailFormatting.kt`,
  `ui/ShiftDetailDialog.kt`, `ui/ShiftScreen.kt`, `ui/CashMovementDialog.kt`,
  `ui/CloseShiftDialog.kt`, `ui/ShiftDetailSections.kt`, `ui/CompletedSaleDetailDialog.kt`
- `feature/sales/SaleStore.kt`, `rules/CompactOrderSummary.kt`, `rules/DineIn.kt`,
  `rules/ManualDiscounts.kt`, `rules/Phase.kt`, `rules/SessionActions.kt`,
  `rules/PendingOrders.kt`, `rules/Discounts.kt`, `rules/DraftItemWarning.kt`,
  `ui/OrderPanel.kt`, `ui/SalesScreen.kt`
- `feature/pending/PendingOrdersController.kt`, `rules/PendingOrderLines.kt`
- `feature/tables/rules/Unassigned.kt`
- `feature/checkout/CheckoutController.kt`, `feature/dinein/DineInController.kt`,
  `feature/dinein/ui/DineInPanel.kt`, `feature/discount/ManualDiscountController.kt`
- `feature/connect/ConnectController.kt`, `app/OpenPosApp.kt`
- `app/src/test/.../testing/FakePosApi.kt` and the six `AppPrefs`-fake test files plus
  `CheckoutControllerTest`, `DineInControllerTest`, `SaleStoreTest` hook updates
- `app/src/test/.../core/network/PosApiClientTest.kt` (new 403 test)
- `apps/android/AGENTS.md` (document seams, constants module, and 403 policy)

## 6. Test Strategy

- **RED then GREEN for the 403 rule**: add
  `PosApiClientTest.shiftDetailForbiddenDoesNotInvokeOnAuthFailure` exercising
  `GET /api/v1/reports/shifts/{id}/detail` → `403 FORBIDDEN` (asserts the exception still
  propagates with code `FORBIDDEN` and `authFailures == 0`) and a true auth failure
  (`403 FORBIDDEN` on `/api/v1/shifts/current`, plus `401` on `shiftDetail`) still invoking
  `onAuthFailure`. Run it against the current client to confirm it fails before the
  transport refactor.
- **Existing auth tests lock behavior**: `PosApiTest.wrongUnlockPinDoesNotReportAuthFailure`,
  `otherAuthErrorsReportAuthFailure`, `authFailureReportsTheTokenUsedByTheRequest`, and
  `PosApiClientTest.managerApprovalUnavailableDoesNotInvokeOnAuthFailure` /
  `featureDisabled403DoesNotTriggerAuthFailure`.
- **Client parity**: `PosApiClientTest` (request bodies, paths, decoding) and `PosApiTest`
  (server round-trips, timeouts, auth) must pass unchanged after adapters move.
- **Store/controller tests**: `ShiftDetailStoreTest` (`forbidden403ClearsCachedDetailAndTriggersOnForbiddenCallback`),
  `SessionManagerTest`, `StoreFeaturesStoreTest`, `ShiftStoreTest`,
  `PendingOrdersControllerTest`, `ManualDiscountControllerTest`, `SaleStoreTest`,
  `CheckoutControllerTest`, `DineInControllerTest`, `ConnectControllerTest`.
- **Constants**: `ErrorMessagesTest` and feature tests verify wire codes/values resolve
  identically after centralization.
- **Full Android verification**: `:app:testDebugUnitTest`, `:app:assembleDebug`,
  `:app:lintDebug`, `git diff --check`.

## 7. Verification

From `apps/android`:

```bat
gradlew.bat --console=plain :app:testDebugUnitTest
gradlew.bat --console=plain :app:assembleDebug
gradlew.bat --console=plain :app:lintDebug
```

From the repo root:

```bat
git diff --check
```

Done-when checklist from #109:

1. `PosApi` composed of the five domain seams backed by one `PosHttpTransport`;
   `StoreFeaturesStore`, `ShiftDetailStore`, and `SessionManager` depend only on their
   sub-port. Verified by source signatures and compilation.
2. `shiftDetail` `403` under `blind_shift_count` no longer triggers
   `SessionManager.onAuthFailure`; covered by the new `PosApiClientTest` case plus existing
   `ShiftDetailStoreTest`.
3. Wire states and server error codes live in `core/network/ServerContract.kt` with zero
   cross-feature error-code imports. Verified by grep for cross-feature `CODE_*` imports
   and production wire/error literals.
4. Six `AppPrefs` fakes replaced by `testing/FakeAppPrefs`; dual legacy `FakePosApi` hooks
   removed and tests migrated to single `onCommit` / `onAbandon` handlers.
