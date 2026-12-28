# Android POS Part 1 (Takeaway Cash Sales) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A cashier can connect an Android tablet to the Core POS server, sign in, and sell a takeaway order for cash from first item to completion.

**Architecture:** One `:app` module, hand-wired through an `AppContainer`. Pure rules (phase, selection, request ids, search) are plain Kotlin ported from `apps/web` with their tests. One `SaleStore` holds server projections, serialises commands and applies refetches; Compose screens render its `StateFlow` and never own sale state.

**Tech Stack:** Kotlin 2.5.0, Compose Material 3, OkHttp 5.5.1, kotlinx.serialization, coroutines, Coil 3.7.0 (new), JUnit 4.

**Spec:** `docs/superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md`. Read it with this plan. `apps/android/AGENTS.md` is binding.

## Global Constraints

- No server or web change. Any needed server change means stop and ask.
- minSdk 24, targetSdk 37, JDK 17. No Google services, no reflection DI, no `material-icons-extended`, no navigation or DI library.
- New dependencies allowed: `io.coil-kt.coil3:coil-compose:3.7.0`, `io.coil-kt.coil3:coil-network-okhttp:3.7.0`, `kotlinx-coroutines-test:1.11.0` (test only). Nothing else.
- Compose only. Colors, type, shapes and motion come from `MaterialTheme`. Touch targets at least 48dp. Icons are vector drawables with a content description.
- User-facing text is Vietnamese in `res/values/strings.xml`. Money is whole VND in `Long`, shown with `formatVnd` in `JetBrainsMono`.
- Never queue a write to send later. Never retry a command automatically; the cashier retries.
- The PIN is never stored or logged. The token is never logged.
- Not shown in part 1: "Tại chỗ", "Bàn", "Ca làm", VietQR, printing, refunds.
- One commit per task, conventional message, **no `Co-Authored-By` and no AI attribution**. Do not push or open a PR.
- Main sources live in `apps/android/app/src/main/java/com/laffy/openpos/` (written `M/` below), JVM tests in `apps/android/app/src/test/java/com/laffy/openpos/` (`T/`), device tests in `apps/android/app/src/androidTest/java/com/laffy/openpos/` (`A/`). Web sources are `apps/web/src/` (`W/`).

Commands, run from `apps/android`:

```powershell
./gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.<Class>"   # JTEST <Class>
./gradlew.bat :app:connectedDebugAndroidTest                               # ATEST, needs the emulator
./gradlew.bat :app:lintDebug
```

Emulator: AVD `Medium_Tablet` (1280x800dp, about 2 GB RAM). From it, a server on this PC is `10.0.2.2:8080`.

**Porting rule:** where a step says "port", translate the named TypeScript function *and every case of its named test file* to Kotlin with the same inputs and expected values, except cases the step excludes. Do not redesign the rule.

## Review Focus

1. **The pay response is lost, then a refresh already shows the order as paid.** The dialog must show the server's change and send the order to the bar, not offer to collect again. (Task 8)
2. **Impatient double taps** on an item, "Thêm vào đơn" or "Xác nhận". Only one command is sent. (Tasks 6 and 8)
3. **Another device finishes, cancels, or turns the open order into dine-in.** The panel clears with a notice instead of staying on a dead order. (Task 6)
4. **Large system font on a 960x600dp screen.** The total and "Thu tiền" stay visible; only the line list scrolls. (Task 7)
5. **Address typed the way people type it:** no port, a trailing path, or spaces. (Task 2)

---

### Task 1: API client, errors, and request ids

**Files:**
- Modify: `M/core/network/PosApiClient.kt`, `T/core/network/PosApiClientTest.kt`
- Create: `M/core/network/ApiModels.kt`, `M/core/network/PosApi.kt`, `M/core/command/RequestId.kt`, `M/core/error/ErrorMessages.kt`, `app/src/main/res/values/strings.xml` (written `strings.xml` below)
- Test: `T/core/network/PosApiTest.kt`, `T/core/command/RequestIdTest.kt`, `T/core/error/ErrorMessagesTest.kt`

**Interfaces — Produces:**

```kotlin
class PosApiException(val statusCode: Int?, val code: String, message: String, cause: Throwable? = null) : IOException(message, cause) {
    /** No answer, or 502/503/504: the command may or may not have been applied. */
    val isOutcomeUnknown: Boolean
}
fun newRequestId(nowMs: Long = System.currentTimeMillis()): String   // UUIDv7, SecureRandom
@StringRes fun messageRes(error: Throwable): Int

interface PosApi {
    suspend fun health(): HealthStatus
    suspend fun signIn(loginCode: String, pin: String): SignInResult          // token, staff
    suspend fun declareCashier()
    suspend fun authSession(): AuthSession                                    // state, displayName, loginCode, workspace
    suspend fun unlock(pin: String)
    suspend fun lock()
    suspend fun signOut()
    suspend fun activity()
    suspend fun sellableMenu(): List<MenuCategory>
    suspend fun currentShift(): CurrentShift?                                 // state: "OPEN" | "CLOSING"; data:null means none
    suspend fun sessions(): List<ServiceSession>
    suspend fun session(id: String): ServiceSession
    suspend fun startTakeaway(requestId: String): ServiceSession
    suspend fun addItem(sessionId: String, item: NewDraftItem, requestId: String): ServiceSession
    suspend fun setQuantity(sessionId: String, itemId: String, quantity: Int, requestId: String): ServiceSession
    suspend fun setModifiers(sessionId: String, itemId: String, optionIds: List<String>, requestId: String): ServiceSession
    suspend fun setNote(sessionId: String, itemId: String, note: String, requestId: String): ServiceSession
    suspend fun setSize(sessionId: String, itemId: String, sizeId: String?, requestId: String): ServiceSession
    suspend fun removeItem(sessionId: String, itemId: String, requestId: String): ServiceSession
    suspend fun commit(sessionId: String, requestId: String): ServiceSession
    suspend fun payCash(checkId: String, appliedVnd: Long, tenderedVnd: Long, requestId: String): ServiceSession
    suspend fun submit(sessionId: String, requestId: String): ServiceSession
    suspend fun abandon(sessionId: String, requestId: String): ServiceSession // reason "CUSTOMER_REQUEST", as the web sends
    suspend fun close(sessionId: String, requestId: String): CompletedSale    // serviceNumber, checks[].chargeVnd
    suspend fun changes(since: String?): ChangeSignal                         // cursor, topics, reset
}
data class NewDraftItem(val menuItemId: String, val sizeId: String?, val optionIds: List<String>, val note: String)
class PosApiClient(baseUrl: String, token: () -> String?, onAuthFailure: (PosApiException) -> Unit, httpClient: OkHttpClient) : PosApi
```

Models are `@Serializable` with `@SerialName` for the snake_case names in `apps/server/api/openapi/swagger.json` (definitions `catalog.Sellable*`, `sales.ServiceSessionResponse`, `sales.CompletedSaleResponse`, `changes.SignalResponse`). Names later tasks use: `MenuCategory(id, name, items)`, `MenuItem(id, name, imageUrl, priceVnd, sizes, modifierGroups)`, `MenuSize(id, name, priceVnd)`, `ModifierGroup(id, name, minSelections, maxSelections, defaultOptionIds, options)`, `ModifierOption(id, name, surchargeVnd)`, `ServiceSession(id, serviceNumber, serviceMode, state, createdAt, mergedInto, draft, checks, orders, preparationUnits)`, `Draft(state, items, estimate)`, `DraftItem(id, menuItemId, name, sizeId, sizeName, sizeTemporarilyUnavailable, priceVnd, quantity, preparationNote, selectedOptions, available, unavailableReason)`, `Estimate(draftSubtotalVnd, addedChargeVnd, discounts, items)`, `Check(id, state, mergedInto, createdAt, balanceVnd, chargeVnd, effectiveReceivedVnd, pendingRefundVnd, allocations, payments, refunds)`, `Allocation(name, submitted, withdrawn)`, `Payment(receivedAt, appliedAmountVnd, changeDueVnd)`, `PreparationUnit(id, state)`. Every list defaults to empty (the server also omits them); optional scalars are nullable.

- [ ] **Step 1: Write the failing tests.** Reuse the `com.sun.net.httpserver` style of the existing test.

```kotlin
// PosApiTest
@Test fun sendsBearerTokenAndUnwrapsData()                  // Authorization == "Bearer t"; path == "/api/v1/sales/service-sessions/s1"
@Test fun errorEnvelopeBecomesExceptionWithCode()           // 409 {"success":false,"error":{"code":"CHECK_NOT_OPEN","message":"x"}} -> statusCode 409, code "CHECK_NOT_OPEN", isOutcomeUnknown false
@Test fun noAnswerIsNetworkErrorWithUnknownOutcome()        // server closes the socket without answering -> statusCode null, code "NETWORK_ERROR", isOutcomeUnknown true
@Test fun gatewayStatusIsUnknownOutcome()                   // 503 -> true; 500 -> false
@Test fun nullShiftDataIsNoShift()                          // {"success":true,"data":null} -> null
@Test fun missingAndNullListsParseAsEmpty()                 // session JSON {"id":"s1"} and {"id":"s1","checks":null}
@Test fun payCashSendsExactBody()                           // {"request_id":"r1","applied_amount_vnd":166000,"cash_tendered_vnd":200000}
@Test fun changesSurvivesATenSecondHold()                   // handler sleeps 10_500 ms, call succeeds; since=c1 is in the query
@Test fun wrongUnlockPinDoesNotReportAuthFailure()          // 401 on /auth/unlock: throws, onAuthFailure not called
@Test fun otherAuthErrorsReportAuthFailure()                // 401 and 403 on /shifts/current: onAuthFailure called once each
// RequestIdTest
@Test fun isVersion7AndOrdersByTime()                       // UUID.fromString(id).version() == 7, variant 2, newRequestId(1000) < newRequestId(2000)
// ErrorMessagesTest
@Test fun knownCodeUsesWebWording()                         // INSUFFICIENT_CASH_TENDERED -> R.string.error_insufficient_cash_tendered
@Test fun unknownCodeNeverShowsServerText()                 // code "SOMETHING_NEW" 400 -> R.string.error_generic
@Test fun networkAndServerErrorsHaveTheirOwnText()          // NETWORK_ERROR/503 -> error_network, 500 with unknown code -> error_server
```

- [ ] **Step 2: Run** `JTEST core.*`. Expected: compile failure for the missing types.
- [ ] **Step 3: Implement.** Business paths are under `/api/v1`, `/health` is at the root. JSON config: `ignoreUnknownKeys`, `coerceInputValues`, `explicitNulls = false`; null lists need a small list serializer or nullable backing field. `changes` uses `httpClient.newBuilder()` with read timeout 15s and call timeout 20s; everything else keeps 3/5/10s. Release-safe: no HTTP logging.
- [ ] **Step 4: Port the wording.** In `strings.xml`, copy text verbatim from `W/lib/error-messages.ts` for: every code from `UNAUTHORIZED` to `EMPTY_RESPONSE`, `OPEN_SALES_SHIFT_REQUIRED`, `SERVICE_SESSION_*`, `EDITABLE_DRAFT_NOT_FOUND`, `DRAFT_ITEM_NOT_FOUND`, `MENU_ITEM_*`, `SIZE_*`, `MODIFIER_*`, `INVALID_PREPARATION_NOTE`, `INVALID_QUANTITY`, `EMPTY_DRAFT`, `COMMIT_*`, `CHECK_*`, `PAYMENT_EXCEEDS_CHECK_BALANCE`, `INSUFFICIENT_CASH_TENDERED`, `REQUEST_CONFLICT`, `NOTHING_TO_SUBMIT`, `*_FOR_CLOSURE`, `INVALID_STORED_RESULT`. Plus `error_network` and `error_server` from the constants in that file, and `error_generic` = "Không thực hiện được. Thử lại hoặc báo quản lý.". Resource name is `error_` plus the lowercased code.
- [ ] **Step 5: Run** `JTEST core.*`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(android): Core POS API client, error wording and request ids`

---

### Task 2: Server address, network permission, and app root

**Files:**
- Create: `M/core/storage/AppPrefs.kt`, `M/app/AppContainer.kt`, `M/app/OpenPosApp.kt` (root composable), `M/feature/connect/ServerAddress.kt`, `M/feature/connect/ConnectController.kt`, `M/feature/connect/ConnectScreen.kt`, `M/feature/connect/LocalNetworkPermission.kt`
- Modify: `M/MainActivity.kt`, `app/src/main/AndroidManifest.xml`, `strings.xml`
- Test: `T/feature/connect/ServerAddressTest.kt`, `T/feature/connect/ConnectControllerTest.kt`, `A/app/OrientationTest.kt`

**Interfaces — Produces:**

```kotlin
interface AppPrefs { var serverUrl: String?; var token: String?; var lastLoginCode: String?; var activeSessionId: String? }
class SharedAppPrefs(context: Context) : AppPrefs                 // private SharedPreferences "open_pos"
fun normalizeServerAddress(input: String): String?                // null when it cannot be an address
enum class ConnectProblem { INVALID_ADDRESS, PERMISSION_DENIED, NO_ANSWER, NOT_OPEN_POS, NOT_READY }
class ConnectController(prefs: AppPrefs, probe: suspend (baseUrl: String) -> HealthStatus) {
    val state: StateFlow<ConnectState>                            // address, checking, problem
    suspend fun connect(input: String, permissionGranted: Boolean): Boolean
}
class AppContainer(context: Context) { val prefs: AppPrefs; val scope: CoroutineScope; fun api(): PosApi }
```

- [ ] **Step 1: Write the failing tests.**

```kotlin
@Test fun normalizes() {
    assertEquals("http://192.168.1.10:8080", normalizeServerAddress(" 192.168.1.10:8080/ "))
    assertEquals("http://192.168.1.10:8080", normalizeServerAddress("192.168.1.10"))          // server default port
    assertEquals("http://192.168.1.10:8080", normalizeServerAddress("http://192.168.1.10:8080/auth/login"))
    assertEquals("http://pos.lan", normalizeServerAddress("http://pos.lan"))                  // typed scheme: port untouched
    assertEquals("https://pos.quan.vn", normalizeServerAddress("https://pos.quan.vn"))
    assertNull(normalizeServerAddress("")); assertNull(normalizeServerAddress("ftp://x")); assertNull(normalizeServerAddress("bàn 1"))
}
@Test fun savesOnlyAfterAHealthyAnswer()        // status "healthy" -> true, prefs.serverUrl set
@Test fun mapsFailures()                        // no answer -> NO_ANSWER; 200 non-JSON or 404 -> NOT_OPEN_POS; 503 -> NOT_READY; prefs.serverUrl stays null
@Test fun deniedPermissionIsNotAnAddressProblem() // permissionGranted=false -> PERMISSION_DENIED, probe never called
@Test fun changingServerDropsTokenAndActiveOrder() // new url: token and activeSessionId null; same url keeps both
```

- [ ] **Step 2: Run** `JTEST feature.connect.*`. Expected: compile failure.
- [ ] **Step 3: Implement the non-UI types.** Parse with `HttpUrl`. A missing scheme gets `http://`, and `:8080` when no port was typed.
- [ ] **Step 4: Run** `JTEST feature.connect.*`. Expected: PASS.
- [ ] **Step 5: Implement the permission.** Declare `android.permission.ACCESS_LOCAL_NETWORK`. On `SDK_INT >= 37` request it when "Kết nối" is tapped, and re-check on every start and resume; below 37 it counts as granted. Copy: "Ứng dụng cần quyền truy cập mạng nội bộ để kết nối máy chủ của quán." When denied: "Chưa có quyền truy cập mạng nội bộ." with button "Mở cài đặt".
- [ ] **Step 6: Build `ConnectScreen` and the root.** One text field ("Địa chỉ máy chủ", placeholder `192.168.1.10:8080`, URI keyboard) and "Kết nối". Problem copy: "Địa chỉ không hợp lệ.", "Không có máy nào trả lời ở địa chỉ này. Kiểm tra địa chỉ và Wi-Fi.", "Địa chỉ này không phải máy chủ Open POS.", "Máy chủ đang chạy nhưng chưa sẵn sàng. Thử lại sau giây lát.". `OpenPosApp` picks the screen from state. Set `screenOrientation="sensorLandscape"`; when height exceeds width, draw a full-screen cover "Xoay ngang máy để bán hàng" **over** the content so state below survives. The keyboard shrinking the window must not trigger the cover: compare `LocalConfiguration` orientation, not measured size.
- [ ] **Step 7: Write `OrientationTest`:** portrait configuration shows the cover, and text typed underneath is still there after returning to landscape. Run ATEST. Expected: PASS.
- [ ] **Step 8: Commit** `feat(android): connect to the staff-LAN server`

---

### Task 3: Sign-in, lock, and activity

**Files:**
- Create: `M/feature/auth/SessionManager.kt`, `M/feature/auth/PinPad.kt`, `M/feature/auth/SignInScreen.kt`, `M/feature/auth/LockScreen.kt`
- Modify: `M/app/AppContainer.kt`, `M/app/OpenPosApp.kt`, `M/MainActivity.kt`, `strings.xml`
- Test: `T/feature/auth/SessionManagerTest.kt`, `T/testing/FakePosApi.kt`, `A/feature/auth/LockScreenTest.kt`

**Interfaces:**
- Consumes: `PosApi`, `PosApiException`, `AppPrefs`.
- Produces:

```kotlin
sealed interface AuthState {
    data object Checking : AuthState                      // token present, server not read yet
    data class SignedOut(@StringRes val notice: Int? = null) : AuthState
    data class Active(val displayName: String, val loginCode: String) : AuthState
    data class Locked(val displayName: String, val loginCode: String) : AuthState
}
class SessionManager(api: () -> PosApi, prefs: AppPrefs, nowMs: () -> Long, scope: CoroutineScope) {
    val state: StateFlow<AuthState>
    suspend fun refresh()                                 // start and resume
    suspend fun signIn(code: String, pin: String): PosApiException?
    suspend fun unlock(pin: String): PosApiException?
    suspend fun lock(); suspend fun signOut()
    fun onUserTouch()
    fun onAuthFailure(error: PosApiException)             // wired to PosApiClient
}
```

`FakePosApi` implements `PosApi`, records calls in order as strings, and lets a test script each answer; later tasks reuse it.

- [ ] **Step 1: Write the failing tests.**

```kotlin
@Test fun signInUppercasesCodeDeclaresCashierAndStoresToken()  // " th01 " -> calls ["signIn TH01","declareCashier"], Active, prefs.token set, lastLoginCode "TH01"
@Test fun refusedWorkspaceSignsOutWithNotice()                 // declareCashier 403 -> signOut called, token null, SignedOut(R.string.auth_no_cashier)
@Test fun wrongPinKeepsSignedOut()                             // 401 -> returns error, state SignedOut
@Test fun refreshMapsServerStates()                            // authenticated/locked/signed_out
@Test fun refreshDeclaresCashierWhenWorkspaceIsMissing()
@Test fun refreshOffline_keepsTokenAndStaysChecking()          // no answer: token kept, a later refresh succeeds
@Test fun wrongUnlockPinStaysLocked()                          // unlock 401, authSession locked -> Locked, token kept
@Test fun unlockOnDeadSessionGoesToSignIn()                    // unlock 401, authSession signed_out -> SignedOut
@Test fun signOutWhileLockedDropsTokenEvenWhenServerRefuses()  // signOut 403 -> SignedOut, token null
@Test fun forbiddenReadsSession()                              // 403 + locked -> Locked; 403 + authenticated -> stays Active
@Test fun touchesPingAtMostEvery30Seconds()                    // touches at 0, 10_000, 29_999, 30_000 -> 2 pings; none while Locked
@Test fun signOutKeepsActiveSessionId()                        // the order survives
```

- [ ] **Step 2: Run** `JTEST feature.auth.*`. Expected: compile failure.
- [ ] **Step 3: Implement `SessionManager`.** The token leaves prefs only on sign-out, a signed-out answer, or a server change. `auth_no_cashier` = "Tài khoản này không có quyền thu ngân.".
- [ ] **Step 4: Run** `JTEST feature.auth.*`. Expected: PASS.
- [ ] **Step 5: Build the screens.** `PinPad(length, onDigit, onBackspace, onClear, enabled)`: 0 to 9 keys of at least 64dp, dots only, never digits, 4 to 8 digits. Sign-in: "Mã nhân viên" (prefilled from `lastLoginCode`), pad, "Đăng nhập", the server address and "Đổi máy chủ". Lock: name and code, pad, "Mở khóa", "Đăng xuất"; it covers everything and swallows Back. A wrong PIN clears the dots and shows the message. `Checking` shows progress, and after a failed read the network message with "Thử lại". Call `onUserTouch` from `MainActivity.dispatchTouchEvent` and `refresh` on resume. Set `FLAG_SECURE` only while a PIN screen shows.
- [ ] **Step 6: Write `LockScreenTest`:** Back does not leave the lock screen, and content behind it is not clickable. Run ATEST. Expected: PASS.
- [ ] **Step 7: Commit** `feat(android): PIN sign-in, lock and activity`

---

### Task 4: Sale rules

**Files:**
- Create: `M/feature/sales/rules/Phase.kt`, `M/feature/sales/rules/CheckoutIds.kt`, `M/feature/sales/rules/Tender.kt`, `M/feature/sales/rules/PendingOrders.kt`
- Test: matching `*Test.kt` under `T/feature/sales/rules/`

**Interfaces — Produces:**

```kotlin
enum class PosPhase { NO_SESSION, DRAFTING, AWAITING_PAYMENT, AWAITING_SUBMIT, IN_PREPARATION, READY_TO_CLOSE }
fun derivePosPhase(session: ServiceSession?): PosPhase
fun selectOpenCheck(session: ServiceSession?): Check?
fun hasUnsubmittedWork(session: ServiceSession?): Boolean
fun preparationProgress(session: ServiceSession?): Progress           // done, total
fun latestPayment(session: ServiceSession?): Payment?                 // newest receivedAt over live Checks
fun canAbandon(session: ServiceSession?): Boolean
fun draftSubtotal(items: List<DraftItem>): Long
fun amountDue(session: ServiceSession?): Long                         // open Check balance, else estimate.addedChargeVnd, else draftSubtotal

data class PayPayload(val checkId: String, val appliedVnd: Long, val tenderedVnd: Long)
class CheckoutIds(mint: () -> String) {
    fun commitId(): String; fun payId(payload: PayPayload): String; fun submitId(): String
    fun submitDone(); fun paymentDone(); fun reset()
}
fun suggestTenders(totalVnd: Long): List<Long>
fun appendTenderKey(current: Long, key: String): Long                 // "0".."9", "000", "back"; capped at 999_999_999
fun changeDue(tenderedVnd: Long, totalVnd: Long): Long

data class PendingOrder(val sessionId: String, val serviceNumber: String, val phase: PosPhase, val progress: Progress,
                        val totalVnd: Long, val isEstimate: Boolean, val itemSummary: String, val createdAt: String)
fun toPendingOrders(sessions: List<ServiceSession>): List<PendingOrder>
fun formatAge(createdAt: String, nowMs: Long): String
```

- [ ] **Step 1: Port the failing tests** from `W/features/pos/lib/`: `phase.test.ts` (all but the multiple-open-Checks case), `payment.test.ts`, `pending-orders.test.ts` (all but the dine-in and Table-label cases), and the `canAbandon` cases of `session-actions.test.ts`. Add:

```kotlin
@Test fun dineInSessionsAreLeftOut()                     // DINE_IN + TAKEAWAY -> one row
@Test fun draftRowIsAnEstimateCommittedRowIsNot()        // isEstimate true / false
@Test fun amountDuePrefersCheckThenEstimateThenSubtotal()
@Test fun commitAndSubmitIdsSurviveRetries()             // same id until paymentDone / submitDone
@Test fun payIdFollowsItsPayload()                       // same payload -> same id; tendered 200000 -> 500000 -> new id
@Test fun resetForgetsEveryId()
@Test fun tenderKeys()                                   // 16 + "000" -> 16000; back(16000) -> 1600; "000" on 0 -> 0; cap holds
```

- [ ] **Step 2: Run** `JTEST feature.sales.rules.*`. Expected: compile failure.
- [ ] **Step 3: Implement** by porting `phase.ts`, `payment.ts`, `pending-orders.ts`, `pricing.ts` and `canAbandon`. Parse timestamps with desugared `java.time`.
- [ ] **Step 4: Run** `JTEST feature.sales.rules.*`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(android): sale phase, tender and pending order rules`

---

### Task 5: Menu and picker rules

**Files:**
- Create: `M/feature/sales/rules/MenuSearch.kt`, `M/feature/sales/rules/Selection.kt`, `M/feature/sales/rules/DraftEdit.kt`, `M/feature/sales/rules/DraftItemWarning.kt`
- Test: matching `*Test.kt` under `T/feature/sales/rules/`

**Interfaces — Produces:**

```kotlin
fun normalizeVietnamese(text: String): String
fun visibleItems(menu: List<MenuCategory>, categoryId: String?, query: String): List<MenuItem>
fun startingPrice(item: MenuItem): Long

data class PickerConfig(val sizeId: String?, val optionIds: List<String>, val note: String, val quantity: Int)
fun needsPicker(item: MenuItem): Boolean                       // has sizes or modifier groups
fun initialConfig(item: MenuItem): PickerConfig
fun toggleOption(group: ModifierGroup, optionId: String, selected: List<String>): List<String>
fun isSelectionValid(item: MenuItem, config: PickerConfig): Boolean
fun normalizeNote(note: String): String                        // trim, 200 code points
fun unitPrice(item: MenuItem, config: PickerConfig): Long
data class LostSelection(val sizeName: String?, val options: List<ModifierOption>) { val isEmpty: Boolean }
fun findLostSelection(opened: MenuItem, live: MenuItem, config: PickerConfig): LostSelection
fun matchesDraftItem(line: DraftItem, menuItemId: String, config: PickerConfig): Boolean
data class DraftLineEdit(val stored: PickerConfig, val prefill: PickerConfig, val gone: List<String>, val temporary: List<String>)
fun openDraftLine(item: MenuItem, line: DraftItem): DraftLineEdit
sealed interface LineChange { Quantity(value), Modifiers(ids), Note(text), Size(id: String?) }
fun lineChanges(stored: PickerConfig, config: PickerConfig): List<LineChange>   // this order; Size always last
data class LineWarning(@StringRes val badge: Int, @StringRes val hint: Int?, val mustRemove: Boolean)
fun lineWarning(line: DraftItem, canEdit: Boolean): LineWarning?
```

- [ ] **Step 1: Port the failing tests:** `W/lib/search.test.ts`, the normalise, acronym and match cases of `W/features/pos/lib/search.test.ts`, `selection.test.ts`, `draft-edit.test.ts`, `draft-item-status.test.ts`. Add:

```kotlin
@Test fun searchCoversTheWholeMenuWhateverCategoryIsSelected()  // category "Trà sữa" selected, query "cfsd" -> Cà phê sữa đá
@Test fun blankQueryShowsTheSelectedCategory()
@Test fun selectedCategoryThatLeftTheMenuFallsBackToTheFirst()
```

- [ ] **Step 2: Run** `JTEST feature.sales.rules.*`. Expected: compile failure.
- [ ] **Step 3: Implement** by porting `search.ts`, `selection.ts`, `draft-edit.ts`, `draft-item-status.ts`. Warning copy goes verbatim into `strings.xml`.
- [ ] **Step 4: Run** `JTEST feature.sales.rules.*`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(android): menu search and item selection rules`

---

### Task 6: SaleStore: projections, commands, live updates

**Files:**
- Create: `M/feature/sales/SaleStore.kt`, `M/feature/sales/ChangeLoop.kt`
- Modify: `M/app/AppContainer.kt`, `M/app/OpenPosApp.kt`
- Test: `T/feature/sales/SaleStoreTest.kt`, `T/feature/sales/ChangeLoopTest.kt`

**Interfaces:**
- Consumes: Tasks 1, 3, 4, 5.
- Produces:

```kotlin
data class SaleState(
    val menu: List<MenuCategory>?, val shiftOpen: Boolean?, val session: ServiceSession?,
    val pending: List<PendingOrder>, val connected: Boolean, val busy: Boolean, @StringRes val notice: Int?,
) { val phase: PosPhase; val canSell: Boolean }   // canSell = connected && !busy && shiftOpen == true
class SaleStore(api: () -> PosApi, prefs: AppPrefs, scope: CoroutineScope, newId: () -> String) {
    val state: StateFlow<SaleState>
    suspend fun refresh(topics: Set<String> = ALL_TOPICS)
    suspend fun <T> command(block: suspend (PosApi) -> T): Result<T>?      // null when another command is running
    fun applySession(session: ServiceSession)
    suspend fun addItem(item: MenuItem, config: PickerConfig): Boolean
    suspend fun editLine(line: DraftItem, edit: DraftLineEdit, config: PickerConfig): Boolean
    suspend fun setQuantity(line: DraftItem, quantity: Int): Boolean       // 0 removes the line
    suspend fun removeLine(line: DraftItem): Boolean
    fun hold()                                                             // clears the pointer only
    fun open(sessionId: String)
    suspend fun abandon(): Boolean
    suspend fun close(): CompletedSale?
    fun dismissNotice()
}
suspend fun runChangeLoop(fetch: suspend (String?) -> ChangeSignal, onTopics: suspend (Set<String>) -> Unit,
                          setConnected: (Boolean) -> Unit, pause: suspend (Long) -> Unit)
```

Rules the types do not show:
- `command` sets `busy`, and every refetch notes a counter that `command` increments at start and end. A refetch whose counter is stale is dropped and repeated after the command, so it cannot overwrite a newer result.
- After a `409` or an unknown outcome, re-read the active session before `busy` clears. If that read fails too, `connected` turns false, which keeps selling disabled until recovery.
- `applySession` ignores a session that is not the active one.
- Topic to reads: `sales`, `preparation` → sessions and the active session; `shift` → shift; `catalog` → menu and the active session; others → nothing.
- Drop the active pointer when the active session answers 404, is `CLOSED` or `MERGED` or abandoned (state other than `ACTIVE`), or is no longer `TAKEAWAY`. Set notice `sale_order_gone` = "Đơn này đã được xử lý ở máy khác." unless this device just closed or abandoned it.
- `addItem` starts a takeaway session when there is none (keeping that request id until it succeeds), adds the item, then sets the quantity when it is above 1: the existing matching line's quantity plus the chosen one, as in `W/features/pos/hooks/use-draft-editor.ts` `addConfiguredItem`.

- [ ] **Step 1: Write the failing tests** with `runTest` and `FakePosApi`.

```kotlin
@Test fun firstItemStartsTakeawayThenAdds()                  // calls: startTakeaway, addItem; prefs.activeSessionId set
@Test fun lostStartAnswerReusesTheRequestId()                // first startTakeaway throws unknown; the retry carries the same id
@Test fun quantityAboveOneAddsToTheMatchingLine()            // line has 2, add 3 -> setQuantity 5
@Test fun secondCommandWhileBusyIsNotSent()                  // two addItem calls at once -> one addItem recorded, second returns false
@Test fun editSendsOnlyChangesSizeLast()
@Test fun zeroQuantityRemovesTheLine()
@Test fun staleRefetchDoesNotOverwriteACommand()             // session read starts, command finishes with a newer session, read returns old -> newer kept, then read again
@Test fun unknownOutcomeRereadsBeforeEnabling()              // addItem throws unknown, session(id) shows the line -> line shown, not added twice
@Test fun conflictRereads()
@Test fun orderClosedElsewhereClearsThePanelWithNotice()     // CLOSED; also DINE_IN; also 404
@Test fun ownCloseShowsNoNotice()
@Test fun failedReadKeepsWhatIsOnScreen()                    // network error: session and menu stay, connected=false, canSell=false
@Test fun holdKeepsTheServerDraft()                          // no API call, pointer cleared
@Test fun restartReopensTheStoredOrder()
// ChangeLoopTest
@Test fun passesTheCursorAndTopics()
@Test fun resetMeansAllTopics()
@Test fun recoveryRefreshesEverythingEvenWithoutTopics()     // failure, then an answer with no topics -> onTopics(ALL)
@Test fun backsOff()                                         // pauses 1000, 2000, 5000, 10000, 10000, then 200 after a success
@Test fun cancellationIsNotAFailure()                        // setConnected(false) not called
```

- [ ] **Step 2: Run** `JTEST feature.sales.SaleStoreTest` and `ChangeLoopTest`. Expected: compile failure.
- [ ] **Step 3: Implement** both, using `W/features/realtime/lib/change-loop.ts` for the loop. Stop the loop on `401`/`403`; `SessionManager` already decides what those mean.
- [ ] **Step 4: Wire it up:** the loop and first refresh run only while `AuthState.Active` and the activity is started. Sign-out clears in-memory state but not `prefs.activeSessionId`.
- [ ] **Step 5: Run** both tests. Expected: PASS.
- [ ] **Step 6: Commit** `feat(android): sale store with live updates`

---

### Task 7: Sales screen and item picker

**Files:**
- Create: `M/feature/sales/ui/SalesScreen.kt`, `MenuPane.kt`, `OrderPanel.kt`, `ItemPickerDialog.kt`, `QuantityStepper.kt` (all in that folder), `M/core/image/MenuImages.kt`, vector drawables as needed
- Modify: `gradle/libs.versions.toml`, `app/build.gradle.kts`, `M/app/AppContainer.kt`, `M/app/OpenPosApp.kt`, `strings.xml`
- Test: `A/feature/sales/SalesScreenTest.kt`, `A/feature/sales/ItemPickerTest.kt`

**Interfaces:**
- Consumes: `SaleStore`, Task 4 and 5 rules, `SessionManager.lock`.
- Produces: `SalesScreen(state: SaleState, staffName: String, actions: SalesActions)`, where `SalesActions` is a class of lambdas including `onCheckout: () -> Unit`, `onOpenPending: () -> Unit`, `onSubmit: () -> Unit`, `onClose: () -> Unit`; `ItemPickerDialog(opened: MenuItem, live: MenuItem?, edit: DraftLineEdit?, enabled: Boolean, onConfirm: (PickerConfig) -> Unit, onDismiss: () -> Unit)`; `menuImageLoader(context, httpClient): ImageLoader`.

- [ ] **Step 1: Write the failing UI tests** (screens take plain state, so no server is needed).

```kotlin
// SalesScreenTest
@Test fun noShiftKeepsMenuButExplains()             // "Chưa có ca bán hàng mở" shown, items visible, tapping one calls nothing
@Test fun disconnectedShowsBannerAndDisablesSelling()
@Test fun typingSearchClearsCategoryHighlightAndCategoryTapClearsSearch()
@Test fun checkoutStaysVisibleAt960x600WithFontScale13()   // 12 lines, fontScale 1.3f: total and "Thu tiền" are displayed
@Test fun panelOffersOnlyTheActionOfItsPhase()      // DRAFTING: Lưu chờ + Thu tiền; AWAITING_PAYMENT: Thu tiền; AWAITING_SUBMIT: Gửi bếp; IN_PREPARATION: progress only; READY_TO_CLOSE: Hoàn tất
@Test fun futureFeaturesAreAbsent()                 // no node "Tại chỗ", "Bàn", "Ca làm", "VietQR"
// ItemPickerTest
@Test fun preselectsFirstSizeAndDefaultsWithLineTotal()   // Cà phê đen đá S, 100% đường -> "Thêm vào đơn, 25.000 đ"; M + Trân châu trắng, qty 2 -> 68.000 đ
@Test fun soldOutChoiceIsNamedAndBlocksConfirm()          // live item without size M -> "Size M vừa hết", confirm disabled until another size is picked
@Test fun itemGoneBlocksConfirm()                         // live = null
@Test fun editingShowsDroppedChoicesByName()
@Test fun fourthToppingIsRefusedAtMaxThree()
```

- [ ] **Step 2: Run** ATEST. Expected: compile failure.
- [ ] **Step 3: Implement the menu pane.** 176dp category column (`LazyColumn`), then the search field and a two-column `LazyVerticalGrid` with item id keys: 96dp square image, name (two lines at most), price ("Từ …" when sized), quantity badge. Tapping calls `needsPicker` to add directly or open the picker.
- [ ] **Step 4: Implement images.** Coil with the shared `OkHttpClient`, image size fixed to the 96dp square, memory cache capped at 24 MB, disk cache at 50 MB, `RGB_565` allowed, crossfade off. Resolve `/media/...` against the server URL. No token on image requests. Missing or failed images show a cup drawable.
- [ ] **Step 5: Implement the order panel** (372dp): header with number and "Hủy đơn" (visible only when `canAbandon`), scrolling lines with name, choices, note, warning, line net price and stepper, then a fixed footer with discount lines, total and actions. Tapping a line opens the picker with `openDraftLine`. "Hủy đơn" asks "Hủy đơn #012?" with "Giữ lại" and "Hủy đơn".
- [ ] **Step 6: Implement the picker** as in the approved mockup: size, groups with "Bắt buộc chọn 1" / "Tùy chọn (tối đa 3)", note with a counter to 200, stepper, confirm. It scrolls; the confirm row stays fixed. Lost-choice copy follows `PickerStockNotice` and `DroppedSelectionNotice` in `W/features/pos/components/item-picker-dialog.tsx`. Close only after the command succeeds; otherwise keep the choices and show the message.
- [ ] **Step 7: Run** ATEST and `:app:lintDebug`. Expected: PASS, no new lint errors.
- [ ] **Step 8: Try it** on `Medium_Tablet` against a seeded dev server (`task seed` **resets the dev database: ask the owner first**). Add a sized item with a topping, edit it, remove it. Attach a screenshot to the task report.
- [ ] **Step 9: Commit** `feat(android): sales screen and item picker`

---

### Task 8: Cash checkout

**Files:**
- Create: `M/feature/checkout/CheckoutController.kt`, `M/feature/checkout/PaymentDialog.kt`
- Modify: `M/app/AppContainer.kt`, `M/app/OpenPosApp.kt`, `strings.xml`
- Test: `T/feature/checkout/CheckoutControllerTest.kt`, `A/feature/checkout/PaymentDialogTest.kt`

**Interfaces:**
- Consumes: `SaleStore.command/applySession/state`, `CheckoutIds`, tender rules.
- Produces:

```kotlin
enum class SubmitStatus { SENDING, SENT, FAILED }
sealed interface CheckoutState {
    data object Closed : CheckoutState
    data class Collecting(val totalVnd: Long, val tenderedVnd: Long, val working: Boolean,
                          val outcomeUnknown: Boolean, @StringRes val message: Int?) : CheckoutState
    data class Paid(val appliedVnd: Long, val changeVnd: Long, val submit: SubmitStatus, @StringRes val submitError: Int?) : CheckoutState
}
class CheckoutController(store: SaleStore, ids: CheckoutIds, scope: CoroutineScope) {
    val state: StateFlow<CheckoutState>
    fun open(); fun setTender(vnd: Long); suspend fun confirm(); suspend fun resubmit(); fun close(); fun nextCustomer()
}
```

Rules:
- `confirm` runs commit (only while `DRAFTING`), pay, submit, and stops between commit and pay when the balance differs from the total shown.
- Any change of the amount due while `Collecting` updates the total, clears the tender and shows "Số tiền đã thay đổi sau khi chốt đơn. Vui lòng kiểm tra và xác nhận lại.".
- **Unknown pay outcome:** set `outcomeUnknown`, keep the payload and its id, disable tender editing and closing, and offer "Thử lại". If a session read then shows no open Check and a payment, go to `Paid` with the server's change and submit; do not pay again. A read that still shows the Check open changes nothing: only a retry with the same id settles it.
- A definite pay refusal re-enables editing.
- Commit refusals listed in `COMMIT_FAILURE_CODES` (`W/features/pos/api/use-checkout.ts`) close the dialog and show the reason on the order.
- `NOTHING_TO_SUBMIT` counts as sent.
- Ids reset when the active session changes.

- [ ] **Step 1: Write the failing tests.**

```kotlin
@Test fun paysAndSubmits()                              // total 166000, tender 200000 -> commit, payCash(166000,200000), submit; Paid(166000, 34000, SENT)
@Test fun changeComesFromTheServer()                    // server change 34000 even if the local sum differs
@Test fun changedBalanceStopsBeforePaying()             // estimate 166000, committed 170000 -> no payCash, total 170000, tender 0, message
@Test fun zeroBillSkipsPayment()                        // commit settles at 0 -> no payCash, submit, Paid(0, 0, SENT)
@Test fun awaitingPaymentSkipsCommit()
@Test fun lostPayAnswerRetriesWithTheSameId()           // payCash unknown, read shows Check open, confirm again -> both ids equal, one commit
@Test fun lostPayAnswerThenPaidReadShowsResult()        // payCash unknown, read shows settled + change 34000 -> Paid, payCash called once, submit called
@Test fun unknownOutcomeFreezesTenderAndClose()
@Test fun refusedPayAllowsANewTender()                  // 409 INSUFFICIENT_CASH_TENDERED, new tender -> new pay id
@Test fun doubleConfirmPaysOnce()                       // two concurrent confirm()
@Test fun failedSubmitIsNotAFailedPayment()             // Paid(..., FAILED); resubmit uses the same id -> SENT
@Test fun nothingToSubmitCountsAsSent()
@Test fun commitRefusalReturnsToTheOrder()              // COMMIT_SIZE_UNAVAILABLE -> Closed, store notice set
@Test fun nextCustomerClearsPanelAndIds()
```

- [ ] **Step 2: Run** `JTEST feature.checkout.*`. Expected: compile failure.
- [ ] **Step 3: Implement `CheckoutController`** on the app-level scope, so leaving the screen mid-payment cannot cancel it. All API calls go through `store.command`.
- [ ] **Step 4: Run** `JTEST feature.checkout.*`. Expected: PASS.
- [ ] **Step 5: Build `PaymentDialog`** as in the approved mockup without method tabs: total, "Khách đưa", "Tiền thối", "Khách đưa nhanh", pad with `000` and backspace, "Xác nhận đã thu 166.000 đ" enabled only when the tender covers the total. Zero bill: "Đơn 0 đ, không cần thu tiền." with "Xác nhận và gửi bếp". Unknown outcome: "Chưa rõ máy chủ đã ghi nhận tiền chưa. Bấm Thử lại, tiền sẽ không bị ghi hai lần.". Result: change in `displayLarge`, "Đã gửi bếp" or "Đã thu tiền nhưng chưa gửi được bếp." with "Gửi bếp lại", and "Khách tiếp theo".
- [ ] **Step 6: Write `PaymentDialogTest`:** short tender disables confirm; quick tender 200.000 shows change 34.000 đ; tapping outside or Back does not dismiss while working or unknown; rotating to portrait and back keeps the tender. Run ATEST. Expected: PASS.
- [ ] **Step 7: Commit** `feat(android): cash checkout`

---

### Task 9: Pending orders and completion

**Files:**
- Create: `M/feature/pending/PendingOrdersSheet.kt`, `M/feature/pending/CompletedSaleDialog.kt`
- Modify: `M/app/OpenPosApp.kt`, `M/feature/sales/ui/SalesScreen.kt`, `strings.xml`
- Test: `A/feature/pending/PendingOrdersTest.kt`, extend `T/feature/sales/SaleStoreTest.kt`

**Interfaces — Consumes:** `SaleState.pending`, `SaleStore.open/hold/abandon/close`, `CompletedSale`.

- [ ] **Step 1: Write the failing tests.**

```kotlin
// SaleStoreTest
@Test fun lostCloseAnswerReusesTheRequestId()
@Test fun closeRefusalKeepsTheOrder()                // UNFULFILLED_PREPARATION_FOR_CLOSURE -> null, session still active
@Test fun openingAnotherOrderKeepsTheCurrentDraft()  // open(s2) sends no write
// PendingOrdersTest
@Test fun rowShowsStateTotalAgeAndProgress()         // "#011", "Đang pha chế", "1/3 món xong", "141.000 đ"
@Test fun draftRowSaysTamTinh()                      // "Tạm tính 71.000 đ"; committed row has no "Tạm tính"
@Test fun tappingARowOpensItAndClosesTheList()
@Test fun emptyListSaysSo()                          // "Không có đơn nào đang chờ."
```

- [ ] **Step 2: Run** `JTEST feature.sales.SaleStoreTest` and ATEST. Expected: FAIL.
- [ ] **Step 3: Implement.** The top bar button reads "Đơn chờ (n)". The list opens as a side sheet over the order panel, `LazyColumn` keyed by session id, state labels verbatim from `PENDING_PHASE_LABELS`. Ages update once a minute only while the list is open. "Hoàn tất" closes the session and shows "Đã hoàn tất đơn #010" with the total and "Đóng", then clears the panel.
- [ ] **Step 4: Run** both again. Expected: PASS.
- [ ] **Step 5: Commit** `feat(android): pending takeaway orders and completion`

---

### Task 10: Documentation, release build, and acceptance

**Files:**
- Modify: `CONTEXT.md` (Supported POS Client), `spec/decisions.md` (append), `apps/android/AGENTS.md`, `ROADMAP.md`
- Create: `docs/reports/android-part-1-acceptance.md`

- [ ] **Step 1: Glossary and ADR.** Change "A browser device" to "A browser or the native Android POS app, running on a device" and keep the rest of the definition. Append the next free ADR number (102 if still free), "A native Android client for the cashier": why native (low RAM, peripherals), no offline queue, no server change, cashier scope only, web keeps everything else, rejected: WebView wrapper.
- [ ] **Step 2: Update `AGENTS.md`** (current state, layout table, Coil, long-poll timeouts, local network permission, orientation) and `ROADMAP.md` (part 1 delivered, parts 2 to 4 remaining, link the spec).
- [ ] **Step 3: Full check:** `:app:testDebugUnitTest :app:lintDebug :app:assembleRelease`, then ATEST. Expected: all pass.
- [ ] **Step 4: Acceptance on a release build.** Sign it locally with the debug key through a command-line property; do not commit signing config. On `Medium_Tablet`, run spec section 8 steps 1 to 5. For step 3 of that list, stop the server between "Xác nhận" and the answer, restart it, retry, then confirm on the web history that exactly one payment exists. On `Medium_Phone_API_37.0`, run step 6 (permission and rotation only; its layout is not judged).
- [ ] **Step 5: Android 7.** No API 24 image is installed. **Ask the owner before downloading** `system-images;android-24;default;x86_64`, then connect, sign in, and complete one sale. If declined, record it as not tested.
- [ ] **Step 6: Memory.** `adb shell dumpsys meminfo com.laffy.openpos` at launch, after 5 and after 15 minutes of browsing and selling. Total PSS stays under 250 MB with no steady growth. `adb shell dumpsys gfxinfo com.laffy.openpos` after scrolling the menu; record the janky frame percentage.
- [ ] **Step 7: Write the report** with each step's actual result, the numbers, screenshots, and anything not tested. A failed step is reported as failed.
- [ ] **Step 8: Commit** `docs(android): record the native client decision and part 1 acceptance`
