# Android POS, part 3A: Store Features (`kds`), Dedicated Pending Orders Screen, and Direct Counter Fulfillment

Date: 2026-12-28
Status: proposed (awaiting owner review)
Predecessor: [`2026-12-28-android-pos-part-3-sales-shift-design.md`](2026-12-28-android-pos-part-3-sales-shift-design.md)
Web & backend references:
- [`2026-12-28-kds-feature-and-pending-orders-screen-design.md`](2026-12-28-kds-feature-and-pending-orders-screen-design.md)
- [`apps/web/src/features/pending-orders/lib/line-items.ts`](../../../apps/web/src/features/pending-orders/lib/line-items.ts)

Items marked **[call]** were decided by the author during design rather than stated upfront.
Everything else was stated or confirmed by the owner during brainstorming.

## 1. Intent

PR #88 on `master` introduced a store-wide Manager switch **`kds`** (*Bếp KDS*, default `true`).
When a small cafe turns `kds` OFF, every KDS-only route returns `403 FEATURE_DISABLED` and no
barista display exists to advance `PreparationUnit`s through `QUEUED → IN_PREPARATION → READY →
FULFILLED`. However, `CloseServiceSession` still requires every `PreparationUnit` to reach a
terminal state before a Service Session can close into a `CompletedSale`.

On Android today, the client does not read `GET /api/v1/features`, ignores the `"features"`
realtime topic, and only exposes a narrow `PendingOrdersSheet` slide-over drawer with a
truncated 1-line summary and zero fulfillment or close controls. As a result, when a store
turns `kds` OFF, an Android cashier tablet cannot fulfill items or close any order.

Part 3A resolves that operational blocker and brings Android to full parity with the web
`/orders` screen:

1. **Store Features Store (`core/features`):** fetch `GET /api/v1/features`, subscribe to the
   `"features"` realtime change topic, and expose fail-closed feature helpers (`isKdsEnabled`,
   default `true`) ready for reuse in Part 3C (`blind_shift_count`) and Part 4 (printing).
2. **Dedicated Pending Orders Tab (`Đơn chờ`):** promote pending orders from the right-hand
   drawer (`PendingOrdersSheet`) to the 4th top-level tab in `PosTopBar`, showing full line
   items (quantity, round tag, remake tag, size, modifiers, preparation note, station name),
   orthogonal status badges, read-only `order_note`, search, and mode/status filters.
3. **Direct Counter Fulfillment & Quick Close:** when `kds` is OFF, reveal 1-tap
   **"Đã giao khách"** (per line item) and **"Giao hết món"** (per order) backed by
   `POST /api/v1/preparation/units/fulfill`, plus 1-tap **"Hoàn thành"** whenever a session is
   `READY_TO_CLOSE` (in both KDS ON and KDS OFF modes) with a non-blocking confirmation banner.

All Android development stays on the `Mirai3103/android-app` branch until ready to merge.

## 2. Scope

### Goals of part 3A

- Read `GET /api/v1/features` and refresh automatically on the `"features"` topic from
  `GET /api/v1/changes` (and on `reset = true` full refreshes).
- Replace the `PendingOrdersSheet` slide-over drawer and duplicate top-bar button with a
  dedicated **`Đơn chờ (N)`** tab (`PosTab.ORDERS`) in `PosTopBar`.
- Render every active Service Session as a rich order card with complete line-item projections
  (submitted preparation units grouped by `order_item_id` with `REMAKE` separation, unsubmitted
  committed allocations, and editable draft items) and read-only `order_note` display.
- Support direct counter fulfillment (`POST /api/v1/preparation/units/fulfill`) with automatic
  50-unit batch chunking, per-unit in-flight tracking, `409 KDS_MODE_ACTIVE` recovery, and
  silent refresh when another terminal already transitioned all targeted units.
- Support direct session closure (`POST /api/v1/sales/service-sessions/{id}/close`) on
  `READY_TO_CLOSE` cards with preserved idempotent `request_id` per session, `SaleStore`
  self-close coordination, and a non-blocking success banner.
- Zero changes to `apps/server`; zero new third-party dependencies.

### Non-goals of part 3A

- **Order Note editing or manual discounts** — deferred to Part 3B.
- **Dine-in unsent draft total footer parity** — deferred to Part 3B.
- **Direct fulfillment controls inside `OrderPanel` / `DineInPanel`** — intentionally excluded;
  direct fulfillment lives exclusively on the dedicated `Đơn chờ` tab to keep the sales panel
  uncluttered (matching web).
- **Operational/receipt reprint controls on `PendingOrderCard`** — deferred to Part 4
  (Peripherals).
- **Batch production ("Nấu mẻ") UI** — Inventory stays permanently on the web app (ADR-103).
- **Blind shift count toggle UI (`blind_shift_count`)** — deferred to Part 3C (though
  `StoreFeaturesStore` is designed so Part 3C plugs directly into it).

### Anti-goals

- Triggering `onAuthFailure` (logging out the cashier) on `403 FEATURE_DISABLED`.
- Flashing **"Đã giao khách"** / **"Giao hết món"** buttons before `GET /api/v1/features`
  resolves (must fail closed to `kds = true`).
- Blocking direct fulfillment when a Sales Shift is `CLOSING` — the server intentionally
  permits fulfilling in-flight units while closing a shift so open orders can finish and close.
- Showing a false *"order closed on another device"* notice in `SaleStore` when the cashier
  closes the currently active POS session from the `Đơn chờ` tab.
- Growing `SaleStore` (already > 1,200 lines) with feature flags or pending-order command state.

## 3. Constraints

- `apps/android/AGENTS.md` remains binding: Kotlin, Compose + Material 3 Expressive only,
  `minSdk 24`, `targetSdk 37`, no Google Play Services, no reflection DI, ≥ 48dp touch targets,
  Vietnamese UI copy with full diacritics in `res/values/strings.xml`, offline bundled fonts
  (`BeVietnamPro` + `JetBrainsMono`), theme strictly via `MaterialTheme` / `PosTheme` tokens.
- **No new dependencies.** Reuse `PosTopBar`, `PosNoticeBanner`, `PosPrimaryButton`,
  `PosTextField`, and `PosTheme` primitives.
- **Testing policy (`apps/android/AGENTS.md`):** JVM unit tests only (`:app:testDebugUnitTest`).
  No instrumented/Compose UI tests or automated E2E runners; UI verification is manual on an
  emulator or physical tablet.
- **No server change.** Every read and mutation uses existing `/api/v1` routes already merged
  from `master`.

## 4. Approaches Considered

### Approach A (selected): Dedicated `StoreFeaturesStore` + `PendingOrdersController`

- **`core/features/StoreFeaturesStore`** owns `GET /api/v1/features`, subscribes to the
  `"features"` realtime topic from `OpenPosApp`, and exposes fail-closed pure helpers
  (`isKdsEnabled`). Part 3C (`blind_shift_count`) and Part 4 (printing features) read the same
  store directly without creating cross-feature dependencies on `SaleStore`.
- **`feature/pending/PendingOrdersController`** runs on the app-level `CoroutineScope` (like
  `DineInController` and `CheckoutController`), owning `fulfillUnits`, `closeSession`,
  per-unit in-flight tracking, preserved close `request_id`s, and non-blocking banner notices.
  Multiple line-item fulfill taps can proceed independently without contending with
  `SaleStore.commandInFlight`.
- **`feature/pending/rules/PendingOrderLines.kt`** ports the pure line-item projection,
  orthogonal badge derivation, filtering, and counting logic from web `line-items.ts` with 100%
  JVM unit-test coverage.
- **Trade-off:** adds two coordinated classes wired in `AppContainer` and reset on sign-out, in
  exchange for clean module boundaries, zero bloat on `SaleStore`, and reusable feature-flag
  infrastructure for Parts 3C and 4.

### Approach B (rejected): Fold features, fulfill, and quick-close into `SaleStore`

- Adds `features`, `pendingUnitIds`, `closingSessionId`, and pending notices to `SaleState`.
- **Why rejected:** `SaleStore.kt` is already 1,203 lines; Part 3C's `ShiftStore` would have
  to depend on `SaleStore` to read `blind_shift_count`; sharing `SaleStore.commandInFlight`
  would serialize unrelated line-item fulfill taps behind active-order mutations.

## 5. Architecture & Data Layer

### 5.1 API Client & Error Handling (`core/network`, `core/error`)

1. **`PosApi` & `PosApiClient`:**
   - Add `suspend fun features(): Map<String, Boolean>` targeting `GET /api/v1/features`
     (decoding `ApiEnvelope<Map<String, Boolean>>`).
   - Add `suspend fun fulfillPreparationUnits(unitIds: List<String>, requestId: String): FulfillUnitsResult`
     targeting `POST /api/v1/preparation/units/fulfill` with body:
     ```json
     { "request_id": "<uuidv7>", "preparation_unit_ids": ["<uuid>", ...] }
     ```
   - **[call]** In `PosApiClient.apiError()`, extend `skipAuthFailure` to skip `onAuthFailure`
     when `statusCode == 403 && code == "FEATURE_DISABLED"` (alongside
     `MANAGER_APPROVAL_UNAVAILABLE`), preventing any mid-shift feature toggle from logging out
     the cashier.

2. **DTO Extensions (`ApiModels.kt`) — all defaults backward-compatible:**
   - Add `UnitModifier`:
     ```kotlin
     @Serializable
     data class UnitModifier(
         @SerialName("group_name") val groupName: String = "",
         @SerialName("option_name") val optionName: String = "",
     )
     ```
     Matches both `UnitModifierResponse` (`preparation_units[].modifiers`) and
     `CommittedModifierResponse` (`allocations[].modifiers`) via `ignoreUnknownKeys = true`.
   - Extend `ServiceSession` with:
     - `@SerialName("order_note") val orderNote: String? = null`
   - Extend `PreparationUnit` with:
     - `val modifiers: List<UnitModifier> = emptyList()`
     - `@SerialName("preparation_note") val preparationNote: String? = null`
     - `val priority: String? = null` (`"STANDARD"` or `"REMAKE"`)
     - `@SerialName("station_name") val stationName: String? = null`
   - Extend `Allocation` with:
     - `@SerialName("committed_quantity") val committedQuantity: Int? = null`
     - `val modifiers: List<UnitModifier> = emptyList()`
   - Add fulfillment response models:
     ```kotlin
     @Serializable
     data class FulfillUnitOutcome(
         @SerialName("preparation_unit_id") val preparationUnitId: String,
         val status: String, // "FULFILLED" or "FAILED"
         val code: String? = null, // "UNIT_NOT_FOUND" or "INVALID_TRANSITION"
     )

     @Serializable
     data class FulfillUnitsResult(
         val outcomes: List<FulfillUnitOutcome> = emptyList(),
     )
     ```

3. **Error Codes (`ErrorMessages.kt` & `strings.xml`):**
   - `"KDS_MODE_ACTIVE"` → `R.string.error_kds_mode_active`
     (*"Bếp KDS đang bật — vui lòng xử lý món trên màn hình Bếp KDS."*)
   - `"FEATURE_DISABLED"` → `R.string.error_feature_disabled`
     (*"Tính năng cửa hàng này hiện chưa được bật."*)

### 5.2 `StoreFeaturesStore` (`core/features/StoreFeaturesStore.kt`)

```kotlin
data class StoreFeaturesState(
    val features: Map<String, Boolean>? = null,
    val loaded: Boolean = false,
)

const val FEATURE_KDS = "kds"

/** Fail-closed: returns true until the server explicitly reports kds = false. */
fun isKdsEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_KDS) != false
```

- **Concurrency & staleness guard:** tracks `epoch` and `refreshGeneration` (`AtomicLong`),
  mirroring `ShiftStore.refresh()`. If `reset()` runs or a newer `refresh()` supersedes an
  in-flight fetch, stale results are discarded. Failed refreshes leave the previous `features`
  map intact (or `null`, which safely resolves to `kds = true`).
- **Lifecycle wiring (`OpenPosApp.kt` & `AppContainer.kt`):**
  - `AppContainer` instantiates `StoreFeaturesStore(api = ::api)` and resets it alongside
    `SaleStore`, `ShiftStore`, `DineInController`, `CheckoutController`, and
    `PendingOrdersController` on sign-out and server URL change.
  - Inside `OpenPosApp`'s `LaunchedEffect(lifecycleOwner, isActiveCashier, serverUrl, connectionEpoch)`:
    - Launch `container.storeFeaturesStore.refresh()` on start alongside `saleStore.refresh`
      and `shiftStore.refresh`.
    - Inside `runChangeLoop`'s `onTopics`: when `SaleStore.TOPIC_FEATURES` (`"features"`) is in
      `topics`, launch `container.storeFeaturesStore.refresh()`.
    - Ensure `ALL_TOPICS` in `feature/sales/ChangeLoop.kt` (used on `ChangeSignal.reset == true`
      and recovery reconnects) includes `"features"` so reconnects after a server restart or
      missed cursor always re-sync feature flags.

### 5.3 `SaleStore` Coordination

- Add `SaleStore.markSessionClosed(sessionId: String)`:
  - Sets `selfClosedSessionId = sessionId`.
  - If `currentActiveSessionId() == sessionId`, clears the active session pointer
    (`prefs.activeSessionId = null`, clears `state.session`, resets follow-notice tracking) so
    the cashier never sees a stale session or false *"closed on another device"* notice when
    returning to `PosTab.SALES`.
  - Called by `PendingOrdersController.closeSession` immediately after `api.close(...)`
    succeeds, before `saleStore.refreshTablesAndSessions()`.

## 6. Domain Rules & Controller (`feature/pending`)

### 6.1 Pure Line-Item Projection & Filters (`feature/pending/rules/PendingOrderLines.kt`)

All functions are pure Kotlin over `ServiceSession` / `PendingOrderCardModel` with zero
Android framework imports, matching `apps/web/src/features/pending-orders/lib/line-items.ts`:

- **Models:**
  - `enum class PendingOrderLineItemKind { SUBMITTED, UNSUBMITTED, DRAFT }`
  - `data class PendingOrderLineItem(...)`: `id`, `kind`, `orderItemId`, `roundNumber`,
    `itemName`, `quantity`, `totalUnitCount`, `sizeName`, `modifiers`, `preparationNote`,
    `stationName`, `isRemake`, `activeUnitIds`, `queuedCount`, `inPrepCount`, `readyCount`,
    `fulfilledCount`, `cancelledCount`, `wastedCount`, `allFulfilled`, `allCancelled`,
    `allWasted`, `hasPartialRemoval`.
  - `enum class PendingOrderStatusBadge { READY_TO_CLOSE, IN_PREPARATION, AWAITING_PAYMENT, AWAITING_SUBMIT, DRAFTING }`
  - `enum class PendingOrderModeFilter { ALL, TAKEAWAY, DINE_IN }`
  - `enum class PendingOrderStatusFilter { ALL, IN_PREPARATION, READY_TO_CLOSE, AWAITING_PAYMENT, OTHER }`
  - `data class PendingOrderCardModel(...)`: `sessionId`, `serviceNumber`, `serviceMode`,
    `createdAt`, `phase`, `progress`, `totalVnd`, `tableLabel`, `roundCount`, `badges`,
    `lineItems`, `allActiveUnitIds`, `hasActiveUnits`, `hasOpenCheck`, `hasUnsubmittedWork`,
    `hasEditableDraft`, `draftItemCount`, `orderNote`.

- **Projection rules (`projectSessionLineItems(session)`):**
  1. Sort `session.orders` by `submittedAt` ascending (tie-breaking by original index) to assign
     1-based `roundNumber` and global `sequence` to each `order.items[].id`. Populate
     `roundNumber` on lines only when `session.orders.size > 1`.
  2. Group `session.preparationUnits` by `"${unit.orderItemId ?: unit.id}::${if (isRemake) "REMAKE" else "NORMAL"}"`
     where `isRemake = unit.priority == "REMAKE"`.
  3. Sort submitted groups by `sequence` ascending (known `orderItemId` before unknown, original
     before remake, then first-seen index).
  4. For each submitted group: count each state, collect `activeUnitIds` for states in
     `{"QUEUED", "IN_PREPARATION", "READY"}`, compute `nonRemoved = totalUnitCount - cancelledCount - wastedCount`,
     set `quantity = if (nonRemoved > 0) nonRemoved else totalUnitCount`, and derive
     `allFulfilled`, `allCancelled`, `allWasted`, `hasPartialRemoval`.
  5. Append unsubmitted allocations from `listLiveChecks(session)` where `!submitted && !withdrawn`
     with `quantity = allocatedQuantity ?: committedQuantity ?: 1`.
  6. Append draft items when `session.draft?.state == "EDITABLE"`.

- **Card building, orthogonal badges & filters (`buildPendingOrderCards`):**
  - Preserves exact sorting from `toPendingOrders(sessions)` (`READY_TO_CLOSE` first, then
    `AWAITING_SUBMIT`, then oldest `createdAt` ascending).
  - Derives orthogonal `badges`:
    - If `phase == PosPhase.READY_TO_CLOSE` → `[READY_TO_CLOSE]`.
    - Otherwise include every applicable badge: `IN_PREPARATION` (`hasActiveUnits`),
      `AWAITING_PAYMENT` (`hasOpenCheck`), `AWAITING_SUBMIT` (`hasUnsubmittedWork`), and
      `DRAFTING` (`hasEditableDraft && (draftItemCount > 0 || (orders.isEmpty() && checks.isEmpty()))`).
  - `filterPendingOrderCards(cards, mode, status, query)`:
    - Mode filter matches `ALL` or exact `serviceMode`.
    - Status filter:
      - `ALL` → true
      - `IN_PREPARATION` → `card.hasActiveUnits`
      - `READY_TO_CLOSE` → `card.phase == PosPhase.READY_TO_CLOSE`
      - `AWAITING_PAYMENT` → `card.hasOpenCheck`
      - `OTHER` → `AWAITING_SUBMIT in card.badges || DRAFTING in card.badges`
    - Query filter: trimmed lowercase (`Locale.forLanguageTag("vi")`) substring match against
      `serviceNumber`, `tableLabel`, or any `lineItem.itemName`.
  - `countByStatusFilter(cards)` computes counts for each `PendingOrderStatusFilter`; the UI
    passes mode-scoped cards (`mode == ALL` or `card.serviceMode == mode`) so status pill
    counts always match the selected service mode (matching web `PendingOrdersView`).

### 6.2 `PendingOrdersController` (`feature/pending/PendingOrdersController.kt`)

Runs mutations on the app-level `CoroutineScope` so screen switches or lifecycle changes cannot
cancel in-flight requests.

```kotlin
sealed interface PendingOrdersNotice {
    val tone: PosNoticeTone

    data class Resource(
        override val tone: PosNoticeTone,
        @StringRes val messageRes: Int,
        val args: List<Any> = emptyList(),
    ) : PendingOrdersNotice
}

data class PendingOrdersUiState(
    val pendingUnitIds: Set<String> = emptySet(),
    val closingSessionId: String? = null,
    val notice: PendingOrdersNotice? = null,
)
```

- **`fulfillUnits(unitIds: List<String>, sessionId: String)`:**
  - Deduplicates non-blank IDs. Returns immediately if empty.
  - Tracks per-unit ref-counts (`inFlightCounts: Map<String, Int>`) protected by a lock so
    overlapping taps on different lines never unlock a still-in-flight unit early; exposes
    `pendingUnitIds = inFlightCounts.keys`.
  - Splits `uniqueIds` into chunks of at most **50** (`FULFILL_BATCH_SIZE = 50`). Each chunk
    gets a fresh UUIDv7 `requestId = newId()` and calls `api().fulfillPreparationUnits(batch, requestId)`.
    (Re-tapping a failed line later generates a new request ID because `fulfill` transitions
    idempotently by current unit state — already-fulfilled units return `INVALID_TRANSITION`
    without side effects.)
  - Outcome mapping (matching web `resolveFulfillNotice`):
    - On `PosApiException` with `statusCode == 409 && code == "KDS_MODE_ACTIVE"`: launch
      `storeFeaturesStore.refresh()` and set `notice = Info(R.string.error_kds_mode_active)`.
    - On other errors: set `notice = Error(messageRes(error))`.
    - On success:
      - `fulfilledCount = outcomes.count { it.status == "FULFILLED" }`
      - `failedCount = outcomes.count { it.status == "FAILED" }`
      - `invalidTransitionCount = outcomes.count { it.status == "FAILED" && it.code == "INVALID_TRANSITION" }`
      - If `fulfilledCount == 0 && outcomes.isNotEmpty() && invalidTransitionCount == outcomes.size`
        (`alreadyHandled`): set no error notice (silent refresh).
      - Else if `failedCount > 0 && fulfilledCount == 0`: set
        `notice = Error(R.string.pending_fulfill_failed)`.
      - Else if `failedCount > 0`: set
        `notice = Info(R.string.pending_fulfill_partial, listOf(fulfilledCount, failedCount))`.
      - Else (all fulfilled): clear any previous error notice.
  - Always launches `saleStore.refreshTablesAndSessions()` in `finally` (guarded by `epoch` so
    sign-out cancels stale refreshes).

- **`closeSession(sessionId: String, serviceNumber: String)`:**
  - Single-flight guard: if `closingSessionId != null`, ignore tap (no concurrent closes).
  - Preserves one UUIDv7 `requestId` per `sessionId` in `closeRequestIds` across retries until
    closing succeeds (or `reset()` / session no longer exists), guaranteeing safe retry on
    network error / unknown outcome.
  - Calls `api().close(sessionId, requestId)`:
    - On success: remove `sessionId` from `closeRequestIds`, call
      `saleStore.markSessionClosed(sessionId)`, launch `saleStore.refreshTablesAndSessions()`,
      and set non-blocking `notice = Success(R.string.pending_close_success, listOf(serviceNumber.ifBlank { "—" }))`.
    - On `PosApiException` with `statusCode == 409`: if `code == "SERVICE_SESSION_ALREADY_CLOSED"`,
      clear `closeRequestIds[sessionId]` and refresh; on other `409` conflicts, refresh
      `saleStore.refreshTablesAndSessions()` and show `Error(messageRes(error))`.
    - On network/other errors: keep `closeRequestIds[sessionId]` for safe retry and show
      `Error(messageRes(error))`.

- **`dismissNotice()`** clears `notice`. **`reset()`** increments `epoch`, clears
  `closeRequestIds`, `inFlightCounts`, and resets `_state` to `PendingOrdersUiState()`.

## 7. Navigation & UI Design

### 7.1 `PosTopBar` (`ui/components/PosTopBar.kt`) & `OpenPosApp.kt`

- Update `PosTab`:
  ```kotlin
  enum class PosTab { SALES, TABLES, ORDERS, SHIFT }
  ```
- Left pill group renders 4 tabs in order:
  1. `Bán hàng` (`PosTab.SALES`)
  2. `Bàn` / `Bàn (N)` (`PosTab.TABLES`)
  3. `Đơn chờ` / `Đơn chờ (N)` (`PosTab.ORDERS`) — shows count when `pendingCount > 0`.
  4. `Ca làm việc` / shift status label (`PosTab.SHIFT`)
- Remove the right-hand `OutlinedButton` (`Đơn chờ (N)`) and `onOpenPending` callback from
  `PosTopBar`. Keep `staffName` (with ellipsis truncation) and `Khóa` on the right so narrow
  800dp landscape tablets remain spacious and never duplicate "Đơn chờ".
- Update `PosTopBar` `@Preview` functions (`960dp`, `800dp` narrow landscape, `ShiftClosing`)
  to verify all 4 tabs fit without clipping.
- Remove `PendingOrdersSheet.kt` and `pendingOpen` overlay state from `OpenPosApp.kt`. Keep
  `CompletedSaleDialog.kt` (used when closing from `PosTab.SALES`).

### 7.2 `PendingOrdersScreen` (`feature/pending/ui/PendingOrdersScreen.kt`)

- **Top toolbar (single compact row on wide tablets, wraps cleanly on narrow 800dp):**
  - Left: title `"Đơn đang chờ"`, active count pill, `"N sẵn sàng hoàn tất"` success pill (when
    `readyCount > 0`), and when `!kdsEnabled`, subtle info pill `"Chế độ giao món trực tiếp"`.
  - Right: compact search field (`PosTextField` or `OutlinedTextField` styled with theme tokens,
    placeholder `"Tìm mã đơn, bàn, tên món..."`, 48dp clear button when non-empty).
- **Filter strip (horizontal scrollable `Row`):**
  - Mode group: `Tất cả` · `Mang về` · `Tại chỗ` (`PosChoiceTile` or M3 `FilterChip`, ≥ 48dp
    touch height).
  - Visual divider / spacing (`PosSpacing.md`).
  - Status group: `Tất cả (N)` · `Đang pha chế (N)` · `Sẵn sàng hoàn tất (N)` ·
    `Chờ thu tiền (N)` · `Khác (N)`.
- **Non-blocking notice banner:**
  - When `uiState.notice != null`, render full-bleed `PosNoticeBanner` with dismiss button.
  - Auto-dismiss via `LaunchedEffect(uiState.notice)` after **5s** for `Success`/`Info` and
    **6s** for `Error` (matching web cadence while remaining manually dismissible).
- **Order cards grid:**
  - `LazyVerticalGrid(columns = GridCells.Adaptive(minSize = 360.dp))` with `PosSpacing.md`
    padding and gutters (2 columns on 800–1024dp landscape tablets, 3 columns on 1280dp+).
  - 60-second `LaunchedEffect` ticker updates relative age (`Vừa xong` / `N phút trước`).
  - **Empty states:**
    - No active sessions: centered card/message *"Hiện chưa có đơn đang chờ."*
    - Active sessions exist but filters match none: *"Không tìm thấy đơn phù hợp bộ lọc."* +
      48dp `OutlinedButton` *"Xóa bộ lọc"*.

### 7.3 `PendingOrderCard` (`feature/pending/ui/PendingOrderCard.kt`)

- **Card container:** `Surface` with `MaterialTheme.shapes.medium`, `surfaceContainerLowest`,
  `1.dp` border (`outlineVariant`, or `PosTheme.status.onSuccessContainer` tint when
  `READY_TO_CLOSE` so ready orders stand out immediately).
- **Header:**
  - Row 1: `#serviceNumber` (`monoTitleMedium`), mode/table chip (`Mang về` in
    `surfaceContainerHighest` or table label / `Chưa có bàn` in `secondaryContainer`), spacer,
    relative age (`bodySmall`, `onSurfaceVariant`).
  - Row 2 (`FlowRow` of orthogonal `PendingOrderStatusBadge` chips):
    - `READY_TO_CLOSE` → `PosTheme.status.successContainer` / `onSuccessContainer` (*"Sẵn sàng hoàn tất"*)
    - `IN_PREPARATION` → `PosTheme.status.infoContainer` / `onInfoContainer` (*"Đang pha chế"*)
    - `AWAITING_PAYMENT` → `PosTheme.status.warningContainer` / `onWarningContainer` (*"Chờ thu tiền"*)
    - `AWAITING_SUBMIT` → `PosTheme.status.warningContainer` / `onWarningContainer` (*"Chờ gửi bếp"*)
    - `DRAFTING` → `surfaceContainerHighest` / `onSurfaceVariant` (*"Đang soạn"*)
- **Order Note strip (optional, read-only):**
  - When `card.orderNote != null`, render a compact `surfaceContainerLow` strip with
    *"Ghi chú đơn: {orderNote}"*.
- **Line items list (`card.lineItems`):**
  - Separated by thin `HorizontalDivider`.
  - Left column (`weight(1f)`):
    - Primary line: `"{quantity} × {itemName}"` (`titleSmall`; struck-through / muted when
      `allCancelled || allWasted`) plus inline compact badges for `Lượt {roundNumber}` (when
      present) and `Làm lại` (warning tone, when `isRemake`).
    - Secondary line (when non-blank): `sizeName` and `modifiers` joined by `" · "` (`bodySmall`,
      `onSurfaceVariant`), plus `stationName` tag if present.
    - Note line (when `preparationNote` non-blank): *"Ghi chú: {note}"* (`bodySmall`,
      `onSurfaceVariant`).
    - Partial removal hint (when `hasPartialRemoval`): muted note indicating cancelled/wasted
      unit count (e.g., *"Đã hủy 1"* / *"Hỏng 1"*).
  - Right column (status / direct action):
    - **`SUBMITTED` when `!kdsEnabled`:**
      - If `activeUnitIds.isNotEmpty()`:
        - Optional partial chip (`"{fulfilledCount}/{quantity} đã giao"`) when `fulfilledCount > 0`.
        - 48dp-tall tonal/filled **`Đã giao khách`** button (`enabled = connected && !lineInFlight && !cardClosing`; shows compact inline `CircularProgressIndicator` when `lineInFlight`).
      - Else if `allFulfilled`: success chip *"✓ Đã giao"*.
      - Else if `allCancelled`: muted chip *"Đã hủy"*.
      - Else if `allWasted`: error-container chip *"Hỏng"*.
    - **`SUBMITTED` when `kdsEnabled`:**
      - No fulfill button. Render live KDS status chip(s) (`Chờ pha`, `Đang pha`, `Đã xong`,
        `✓ Đã giao`, `Đã hủy`, `Hỏng` — prefixing counts when units within one line span
        multiple states, e.g., `"1 Chờ pha"`, `"1 Đã xong"`).
    - **`UNSUBMITTED`:** warning chip *"Chờ gửi bếp"*.
    - **`DRAFT`:** muted chip *"Đang soạn"*.
- **Card footer:**
  - Progress strip when `card.progress.total > 0`: `"{done}/{total} món xong"` +
    `LinearProgressIndicator`.
  - Bottom action row:
    - Left: `formatVnd(card.totalVnd)` (`monoTitleSmall`).
    - Right:
      - Secondary 48dp `OutlinedButton` **`Mở POS`** (omitted when primary button is already
        `Mở POS`); selects the session in `SaleStore` and switches to `PosTab.SALES`.
      - Primary 48dp button (contextual priority):
        1. `card.phase == PosPhase.READY_TO_CLOSE` → **`Hoàn thành`** (`PosPrimaryButton` /
           filled button, `enabled = connected && !anyClosing && !cardFulfilling`, loading
           indicator while `closingSessionId == card.sessionId`).
        2. `!kdsEnabled && card.allActiveUnitIds.isNotEmpty()` → **`Giao hết món`**
           (`enabled = connected && !cardFulfilling && !cardClosing`, loading indicator while
           any unit on the card is in-flight).
        3. `card.phase == PosPhase.AWAITING_PAYMENT` → **`Thu tiền`** (selects session in
           `SaleStore` and switches to `PosTab.SALES`).
        4. Otherwise (`AWAITING_SUBMIT` / `DRAFTING`) → **`Mở POS`** (selects session in
           `SaleStore` and switches to `PosTab.SALES`).

## 8. Edge Cases & Verification

### Edge Cases Covered

1. **Mid-shift `kds` toggled OFF:** `"features"` realtime topic triggers
   `StoreFeaturesStore.refresh()`; `PendingOrdersScreen` immediately shows `"Chế độ giao món
   trực tiếp"` and `"Đã giao khách"` / `"Giao hết món"` buttons, including for units already in
   `IN_PREPARATION` or `READY`.
2. **Mid-shift `kds` toggled ON:** `"features"` topic hides direct fulfill buttons; if a
   cashier taps a stale button before the signal arrives, `409 KDS_MODE_ACTIVE` triggers
   `StoreFeaturesStore.refresh()` and shows an informational notice without logging the cashier
   out.
3. **Unpaid dine-in fulfilled before payment:** fulfilling all drinks moves every unit to
   `FULFILLED` while the Check stays `OPEN`. `badges` updates from `[Đang pha chế, Chờ thu tiền]`
   to `[Chờ thu tiền]`, primary footer button switches to **`Thu tiền`**, and `Hoàn thành` does
   not appear until payment settles the Check.
4. **Partial unit cancellation + fulfill:** if 1 of 2 units was cancelled on POS, `activeUnitIds`
   contains only the remaining active unit and `quantity` reflects non-removed units (`1`);
   fulfilling it marks the line `✓ Đã giao`.
5. **Large order (> 50 active units):** `PendingOrdersController.fulfillUnits` chunks into
   50-unit batches, each with its own UUIDv7 `request_id`, and aggregates all outcomes.
6. **Concurrent fulfillment from two terminals:** when all requested units return
   `FAILED / INVALID_TRANSITION`, the controller refreshes silently without showing an error
   banner.
7. **Closing the currently active POS session from `Đơn chờ`:** `SaleStore.markSessionClosed`
   clears the active session pointer before refreshing so returning to `Bán hàng` starts cleanly
   without a false *"closed elsewhere"* notice.
8. **Closing while offline or on transient network failure:** `closeRequestIds[sessionId]`
   preserves the same UUIDv7 `request_id` for safe idempotent retry.

### Automated Verification (JVM Unit Tests Only)

- `StoreFeaturesStoreTest`: default-`true` fail-closed behavior before load and on missing key,
  explicit `kds = false` / `kds = true`, stale refresh discard, `reset()`, failure preserves
  last known map.
- `PendingOrderLinesTest`: grouping by `order_item_id`, `REMAKE` separation, multi-round
  ordering & `roundNumber`, partial fulfillment & partial cancellation/waste counts,
  unsubmitted allocations & editable draft items, orthogonal badges for unpaid dine-in orders,
  mode/status/Vietnamese search filters, and `countByStatusFilter`.
- `PendingOrdersControllerTest`: single & > 50-unit chunked fulfillment, `409 KDS_MODE_ACTIVE`
  triggers feature refresh + info notice, all-`INVALID_TRANSITION` silent refresh, partial
  failure info notice, `closeSession` preserved `request_id` retry, single-flight close guard,
  `SaleStore.markSessionClosed` invocation, and `reset()`.
- `PosApiClientTest`: `GET /features` decoding, `POST /preparation/units/fulfill` request/response
  contract, `403 FEATURE_DISABLED` does not trigger `onAuthFailure`, extended `ServiceSession` /
  `PreparationUnit` / `Allocation` JSON deserialization.
- `ErrorMessagesTest`: `KDS_MODE_ACTIVE` and `FEATURE_DISABLED` mappings.
- Build & lint gates: `task android:test`, `task android:lint`, `task android:release`.

### Manual Device / Emulator Verification Checklist

- Toggle `kds` OFF/ON from web `Quản lý > Cài đặt > Tính năng cửa hàng` while Android is open on
  `Đơn chờ` and confirm live UI update via `/changes` `"features"` topic.
- Takeaway order with `kds = false`: pay cash → open `Đơn chờ` → tap `Đã giao khách` per item
  (or `Giao hết món`) → tap `Hoàn thành` → confirm non-blocking banner and clean removal from
  list (and no false notice on `Bán hàng`).
- Dine-in order with `kds = false`: send 2 rounds → confirm `Lượt 1` / `Lượt 2` tags and dual
  badges `Đang pha chế` + `Chờ thu tiền` → fulfill drinks before payment → confirm switch to
  `Thu tiền` → pay on POS → close from `Đơn chờ`.
- Verify 4-tab `PosTopBar` layout on both 800dp narrow landscape and 1024dp+ tablet widths
  with zero text clipping or touch targets below 48dp.
