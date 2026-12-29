# Android POS, part 3C: Configurable Blind Shift Count, Live Shift Detail, and Guided Closing Reconciliation

Date: 2026-12-29
Status: proposed (awaiting owner review)
Predecessor: [`2026-12-29-android-pos-part-3b-manual-discount-order-note-design.md`](2026-12-29-android-pos-part-3b-manual-discount-order-note-design.md)
Web & backend references:
- [`spec/decisions.md`](../../../spec/decisions.md) — ADR-049 (amended for configurable `blind_shift_count`), ADR-103 (Android cashier-only boundary)
- [`2026-12-28-shift-detail-and-blind-count-toggle-design.md`](2026-12-28-shift-detail-and-blind-count-toggle-design.md)
- [`apps/server/internal/reports/dto.go`](../../../apps/server/internal/reports/dto.go) — `ShiftDetailResponse` (including `manual_discounts`)
- [`apps/server/internal/sales/dto.go`](../../../apps/server/internal/sales/dto.go) — `CompletedSaleResponse`
- [`apps/web/src/features/shift/components/open-shift-dashboard.tsx`](../../../apps/web/src/features/shift/components/open-shift-dashboard.tsx)
- [`apps/web/src/features/reports/components/shift-detail-modal.tsx`](../../../apps/web/src/features/reports/components/shift-detail-modal.tsx)
- [`apps/web/src/features/shift/components/cash-count-dialog.tsx`](../../../apps/web/src/features/shift/components/cash-count-dialog.tsx)
- [`apps/web/src/features/shift/components/qr-observation-dialog.tsx`](../../../apps/web/src/features/shift/components/qr-observation-dialog.tsx)

Items marked **[call]** were decided by the author during design rather than stated upfront.
Everything else was stated or confirmed by the owner during brainstorming.

## 1. Intent

The backend and web client support a store-wide Manager feature switch, `blind_shift_count`
(default `true`, fail-closed). When a store disables `blind_shift_count`, trusted cashiers do not
have to operate blind during an open shift: `/shift` turns into a live two-column shift workspace
with expected drawer cash, net revenue, completed orders, cash movements, a full **Chi tiết ca**
modal (with Pay-In, Pay-Out, and Unpaid session drill-downs), and guided closing reconciliation
(**"Điền bằng dự kiến"** / **"Điền theo dự kiến"**) across cash counting and VietQR observation.

On Android (`apps/android`) today:
- `StoreFeaturesStore` only reads `kds` and does not expose `blind_shift_count`.
- `PosApi` / `PosApiClient` do not call `GET /api/v1/reports/shifts/{shiftId}/detail` or
  `GET /api/v1/sales/completed-sales/{completedSaleId}`.
- `OpenShiftView` always renders the single-column blind view even when the store has turned
  `blind_shift_count` off.
- `CashCountDialog` and `QrObservationDialog` have no guided mode, expected reference values,
  quick-fill controls, or live discrepancy preview.

Part 3C brings the Android Shift workspace to full cashier parity with web `/shift`:
1. **Fail-closed `blind_shift_count` support** in `StoreFeaturesStore` wired to the existing
   realtime `features` topic.
2. **Dedicated `ShiftDetailStore`** owning live `ShiftDetail` reads with strict blind-count
   clearing and `403 FORBIDDEN` defense-in-depth revalidation, keeping `ShiftStore` completely
   free of financial figures during `OPEN`.
3. **Live two-column `OpenShiftView`** (when `OPEN` and `blind_shift_count = false`), a full
   **`ShiftDetailDialog`** (with internal drill-downs for Thu, Chi, and Món chưa thanh toán + jump
   to active POS session), and a read-only **`CompletedSaleDetailDialog`** when tapping an order.
4. **Guided closing reconciliation** in `CashCountDialog` (both `START_RECONCILIATION` and
   `RECOUNT`) and `QrObservationDialog` when `blind_shift_count = false`, while keeping all
   append-only reconciliation attempts, recount requirements, and Manager PIN discrepancy rules
   intact.

All Android development stays on `Mirai3103/android-app` until ready to merge.

## 2. Scope

### Goals of part 3C

- Extend `StoreFeaturesStore` with `FEATURE_BLIND_SHIFT_COUNT = "blind_shift_count"` and
  fail-closed `isBlindShiftCountEnabled(features)` (`features?.get("blind_shift_count") != false`).
- Add `PosApi.shiftDetail(shiftId)` (`GET /api/v1/reports/shifts/{shiftId}/detail`) and
  `PosApi.completedSale(completedSaleId)` (`GET /api/v1/sales/completed-sales/{completedSaleId}`)
  with full Kotlinx Serialization models matching `ShiftDetailResponse` (including
  `manual_discounts`) and `CompletedSaleResponse` (read-only detail fields).
- Add app-scoped `ShiftDetailStore` (wired in `AppContainer`, cleared on `SignedOut`, shift
  leaving `OPEN`, `blind_shift_count` turning `true`, or `403 FORBIDDEN`).
- Upgrade `OpenShiftView` to switch cleanly between:
  - **Blind ON (or features not loaded):** exact existing single-column blind view.
  - **Blind OFF:** two-column landscape layout (left: Shift Control Card with live highlight strip,
    **"Chi tiết ca"**, Nộp/Rút, **"Kiểm tiền & Đóng ca"**; right: tabbed **Danh sách đơn hàng**
    and **Thu / Chi** panels).
- Add `ShiftDetailDialog` (`PosInTreeDialog`, `maxWidth = 1040.dp`) with 4 internal views
  (`OVERVIEW`, `PAY_IN`, `PAY_OUT`, `UNPAID`), KPI grids, payment methods, nested categories/items
  (expandable/collapsible), service modes, promotions, manual discounts by staff, and **Mở đơn**
  navigation from unpaid sessions directly into `PosTab.SALES`.
- Add read-only `CompletedSaleDetailDialog` (`PosInTreeDialog`, `maxWidth = 680.dp`) opened by
  tapping any completed order row in the active shift's order list.
- Upgrade `CashCountDialog` and `QrObservationDialog` with guided mode when
  `blind_shift_count = false`, backed by pure state-transition helpers in
  `feature/shift/rules/GuidedReconciliation.kt`.
- Zero changes to `apps/server`; zero new third-party dependencies.

### Non-goals of part 3C

- **No Manager Reports, Shift History list, or Active Shift peek when `blind_shift_count = true`**
  — Android matches web `/shift` 100%: live dashboard and **"Chi tiết ca"** appear only on `OPEN`
  when `blind_shift_count = false`; `CLOSING` focuses on reconciliation + guided fill. Manager
  Reports remain permanently on web (ADR-103).
- **No post-sale mutations or audit inspection inside `CompletedSaleDetailDialog`** — no refunds,
  comps, payment voids, audit logs, or receipt printing (printing is Part 4).
- **No `"Xem danh sách ca"` button on `OpenShiftView`** — there is no reports screen on Android.
- **No thermal / handover slip printing** — deferred to Part 4 (Peripherals).
- **No 1-click blindless shift closure** — all existing reconciliation invariants (cash count
  attempt, QR observation attempt, recount on mismatch, Manager PIN on discrepancy close) remain
  mandatory.

### Anti-goals

- Fetching `GET /api/v1/reports/shifts/{id}/detail` or displaying any shift monetary total while
  `blind_shift_count` is `true`, loading, or missing from `/features`.
- Keeping stale `ShiftDetail`, `ShiftDetailDialog`, `CompletedSaleDetailDialog`, or guided
  quick-fill amounts visible after a Manager switches `blind_shift_count` back to `true` mid-shift.
- Storing `OPEN`-shift financial figures inside `ShiftStore` (violating `ShiftStore`'s documented
  blind-count boundary).
- Computing shift KPIs, breakdowns, or expected drawer cash on the client from order rows (the
  server's repeatable-read `ShiftDetailResponse` is the sole authority).
- Displaying `"—"` for a dine-in order/session without assigned tables (must display `"Tại chỗ"`,
  matching web `formatShiftPlaceLabel`).

## 3. Architecture & Data Ownership

### 3.1 Selected Approach: Dedicated `ShiftDetailStore` + Local Dialog Loader

We keep `ShiftStore` strictly responsible for `CurrentShift` and serialized shift write commands,
and introduce a dedicated `ShiftDetailStore` for the read-only `ShiftDetail` projection:

- `ShiftStore` never stores Opening Float, Expected Cash, Cash Movement totals, or revenue while
  the shift is `OPEN`.
- `ShiftDetailStore` (in `feature/shift/ShiftDetailStore.kt`) owns `StateFlow<ShiftDetailState>`
  and is created once in `AppContainer`. It survives `PosTab.SALES ↔ PosTab.SHIFT` tab switches
  without losing cached data or flashing loading indicators, while remaining completely isolated
  from `ShiftStore` writes.
- `CompletedSaleDetailDialog` loads `GET /api/v1/sales/completed-sales/{id}` on demand via
  `LaunchedEffect(completedSaleId)` using a suspend loader lambda (`suspend (String) -> CompletedSale`),
  cancelling automatically when dismissed or when `blind_shift_count` turns ON.

### 3.2 Feature Switch (`StoreFeaturesStore.kt`)

Extend `com.laffy.openpos.core.features`:

```kotlin
const val FEATURE_BLIND_SHIFT_COUNT = "blind_shift_count"

/** Fail-closed: blind shift count stays ON until the server explicitly returns `false`. */
fun isBlindShiftCountEnabled(features: Map<String, Boolean>?): Boolean =
    features?.get(FEATURE_BLIND_SHIFT_COUNT) != false
```

Expose `val blindShiftCountEnabled: Boolean get() = isBlindShiftCountEnabled(features)` on
`StoreFeaturesState`. Because `StoreFeaturesStore` already refreshes on app startup and whenever
the realtime `features` topic fires in `OpenPosApp`, toggling `blind_shift_count` in web Settings
propagates to Android automatically.

### 3.3 API Contract & Models (`PosApi`, `PosApiClient`, `ApiModels`)

Add two read-only methods to `PosApi`:

```kotlin
suspend fun shiftDetail(shiftId: String): ShiftDetail
suspend fun completedSale(completedSaleId: String): CompletedSale
```

`PosApiClient` mappings:
- `shiftDetail(shiftId)` → `GET apiUrl("reports", "shifts", shiftId, "detail")`
- `completedSale(completedSaleId)` → `GET apiUrl("sales", "completed-sales", completedSaleId)`

#### `ShiftDetail` Models (`ApiModels.kt`)

Mirror `apps/server/internal/reports/dto.go` verbatim (all list fields default to `emptyList()`,
nullable fields default to `null`, unknown JSON keys ignored by `defaultJson`):

- `ShiftDetail`:
  - `shift: ShiftDetailHeader` (`id`, `state`, `openedAt`, `closedAt`, `opener: ShiftStaffSummary`,
    `closer: ShiftStaffSummary?`, `approver: ShiftStaffSummary?`)
  - `salesSummary: ShiftDetailSalesSummary` (`completedSalesCount`, `unitsSold`, `grossSalesVnd`,
    `discountVnd`, `compVnd`, `priorShiftCompVnd`, `cancelledVnd`, `refundedVnd`, `netRevenueVnd`,
    `averageOrderValueVnd: Long?`, `cancelledUnits`, `wastedUnits`, `remakeUnits`)
  - `drawer: ShiftDetailDrawer` (`openingFloatVnd`, `payInVnd`, `payOutVnd`, `cashPaymentVnd`,
    `cashPaymentVoidVnd`, `cashRefundVnd`, `expectedCashVnd`, `observedCashVnd: Long?`,
    `cashDifferenceVnd: Long?`, `manualQrPaymentVnd`, `manualQrPaymentVoidVnd`,
    `expectedManualQrReceivedVnd`, `observedManualQrReceivedVnd: Long?`,
    `manualQrReceivedDifferenceVnd: Long?`, `manualQrRefundVnd`,
    `observedManualQrRefundedVnd: Long?`, `manualQrRefundedDifferenceVnd: Long?`)
  - `paymentMethods: List<ShiftPaymentMethodBreakdown>` (`method`, `receivedVnd`, `receivedCount`,
    `refundedVnd`, `refundedCount`, `netCollectedVnd`, `sharePct: Double?`)
  - `serviceModes: List<ShiftServiceModeBreakdown>` (`serviceMode`, `salesCount`, `unitsSold`,
    `netRevenueVnd`, `averageOrderValueVnd: Long?`, `sharePct: Double?`)
  - `categories: List<ShiftCategoryBreakdown>` (`categoryName`, `unitsSold`, `grossRevenueVnd`,
    `discountVnd`, `compVnd`, `netRevenueVnd`, `sharePct: Double?`,
    `items: List<ShiftCategoryItemRow>`)
  - `promotions: ShiftPromotionsSummary` (`promotions: List<ShiftPromotionRow>`,
    `noPromotionSalesCount`, `noPromotionNetRevenueVnd`)
  - `manualDiscounts: List<ShiftManualDiscountStaffRow>` (`staffIdentityId`, `displayName`,
    `billCount`, `discountVnd`)
  - `cashMovements: List<ShiftDetailCashMovement>` (`id`, `occurredAt`, `method`, `amountVnd`,
    `reason`, `note`, `initiatedBy: ShiftStaffSummary`, `approvedBy: ShiftStaffSummary`)
  - `orders: List<ShiftDetailOrderRow>` (`completedSaleId`, `serviceSessionId`, `serviceNumber`,
    `serviceMode`, `tableNames`, `netTotalVnd`, `postSaleCompVnd`, `paymentMethods`, `completedAt`)
  - `unpaid: ShiftUnpaidSummary` (`sessionsCount`, `itemsCount`, `unpaidTotalVnd`,
    `sessions: List<ShiftUnpaidSessionRow>` with `items: List<ShiftUnpaidItemRow>`)

#### `CompletedSale` Additive Read Fields (`ApiModels.kt`)

Extend existing `CompletedSale`, `CompletedSaleCheck`, `ChargeAdjustment`, `PaymentVoid`, and
`RefundCompletion` additively (preserving full backward compatibility with `POST .../close`):
- `CompletedSale`: add `serviceSessionOpenedAt: String? = null`,
  `completedByName: String? = null` (`@SerialName("completed_by_display_name")`),
  `postSaleCorrections: List<PostSaleCorrection> = emptyList()`.
- `CompletedSaleCheck`: add `discounts: List<CheckDiscount> = emptyList()`,
  `chargeAdjustments: List<ChargeAdjustment> = emptyList()`,
  `totalAppliedVnd: Long = 0`, `totalVoidedVnd: Long = 0`, `totalRefundedVnd: Long = 0`.
- `ChargeAdjustment`: add `reason: String? = null`, `note: String? = null`.
- `PaymentVoid`: add `note: String? = null`.
- `RefundCompletion`: add `transactionReference: String? = null`.
- New `PostSaleCorrection` (`adjustment: ChargeAdjustment`, `comp: PostSaleComp`,
  `refunds: List<Refund>`, `outstandingRefundVnd: Long`) and `PostSaleComp` (`id`, `amountVnd`,
  `reason`, `note`, `occurredAt`).

### 3.4 `ShiftDetailStore` Lifecycle & Concurrency

```kotlin
data class ShiftDetailState(
    val shiftId: String? = null,
    val detail: ShiftDetail? = null,
    val loading: Boolean = false,
    val refreshing: Boolean = false,
    @StringRes val errorRes: Int? = null,
)
```

`ShiftDetailStore(api: () -> PosApi, onForbidden: suspend () -> Unit = {})` uses `AtomicLong`
`epoch` and `refreshGeneration` (matching `StoreFeaturesStore` and `ShiftStore`):

1. **`refresh(shiftId: String)`:**
   - Captures `epochAtStart` and increments `refreshGeneration`.
   - If the store currently holds a different `shiftId`, resets `detail = null`, sets
     `shiftId = shiftId`, `loading = true`, `refreshing = false`, `errorRes = null`.
   - If the store already holds `detail != null` for the same `shiftId`, keeps `detail` visible
     and sets `refreshing = true` (no flicker). Otherwise sets `loading = true`, `errorRes = null`.
   - Calls `api().shiftDetail(shiftId)`.
   - Discards the result silently if `epoch` or `refreshGeneration` changed while in flight.
   - On success: updates `detail`, clears `loading`, `refreshing`, `errorRes`.
   - On `PosApiException` with `statusCode == 403`: calls `clear()` immediately and invokes
     `onForbidden()` (wired in `AppContainer` to `storeFeaturesStore.refresh()`). **[call]**
     Note that `PosApiClient` still calls `SessionManager.onAuthFailure` on `403`, which safely
     probes `GET /auth/session` and only locks/signs out if the access session is truly locked or
     revoked, while leaving an active cashier session untouched.
   - On any other non-cancellation error: preserves any existing `detail` for the same `shiftId`,
     sets `loading = false`, `refreshing = false`, `errorRes = messageRes(error)`.
2. **`clear()`:**
   - Increments `epoch` and `refreshGeneration` so any in-flight HTTP response is dropped.
   - Resets state to `ShiftDetailState()`.
3. **Refresh & clear triggers in `OpenPosApp` / `AppContainer`:**
   - `AuthState.SignedOut` → `shiftDetailStore.clear()` (in `AppContainer` init collector).
   - `LaunchedEffect(isActiveCashier, shiftId, shiftState, blindCountOn)`:
     - Whenever `!isActiveCashier || shiftId == null || shiftState != "OPEN" || blindCountOn` →
       call `shiftDetailStore.clear()`.
   - `LaunchedEffect(isActiveCashier, activeTab, shiftId, shiftState, blindCountOn)`:
     - Whenever `isActiveCashier && activeTab == PosTab.SHIFT && shiftId != null && shiftState == "OPEN" && !blindCountOn` →
       call `shiftDetailStore.refresh(shiftId)`.
   - **Realtime updates in `runChangeLoop.onTopics`:** **[call]**
     - Only refresh `shiftDetailStore` when `activeTab == PosTab.SHIFT`, `shift.state == "OPEN"`,
       `!storeFeaturesStore.state.value.blindShiftCountEnabled`, and `topics` intersects
       `setOf("sales", "shift", "tables")` — avoiding unnecessary report queries while the cashier
       is taking orders on `SALES` or `TABLES`.
   - **After `CashMovementDialog` succeeds:** **[call]**
     - Invoke `onCashMovementRecorded` callback in `ShiftScreen` which refreshes `shiftDetailStore`
       when `!blindCountOn` so `Tiền trong két (dự kiến)` and the `Thu / Chi` list update
       immediately without waiting for the next change-poll tick.

## 4. UI & Interaction Design

All screens and dialogs follow the existing Android tablet Material 3 design system (`PosSpacing`,
`PosTheme.status`, `mono*` tabular styles for monetary and quantity figures, `>= 48.dp` touch
targets, `PosInTreeDialog` so lock-screen overlays and semantics work consistently).

### 4.1 `OpenShiftView` (Blind ON vs Live Two-Column Dashboard)

`OpenShiftView` accepts `blindCountOn: Boolean`, `detailState: ShiftDetailState`,
`onOpenDetailClick: () -> Unit`, `onOrderClick: (completedSaleId: String) -> Unit`, and
`onRetryDetailClick: () -> Unit` in addition to its existing callbacks.

- **When `blindCountOn == true`:** renders the exact existing single-column blind layout
  unchanged (zero financial data, blind-count notice banner).
- **When `blindCountOn == false`:** renders a two-column landscape layout filling the workspace
  height (with `PosSpacing.lg` padding and `PosSpacing.lg` column gap; `widthIn(max = 1280.dp)`
  centered on ultra-wide tablets):
  - **Left column (`weight(0.42f)`, independently scrollable) — Shift Control Card:**
    1. Header row: status pill **"Ca đang hoạt động"** (`successContainer`) + short code
       `#<id.take(8).uppercase()>` (`monoTitleMedium`).
    2. Compact metadata rows: Người mở ca (`opener.displayName`), Bắt đầu lúc (`HH:mm dd/MM`).
    3. **Live Highlight Strip (2 side-by-side cards):**
       - *Tiền trong két (dự kiến)* (`primaryContainer` subtle tint / primary border):
         `detail?.drawer?.expectedCashVnd?.let(::formatVnd) ?: "—"` (`monoTitleLarge`).
       - *Doanh thu thuần* (`surfaceContainerLowest`):
         `detail?.salesSummary?.netRevenueVnd?.let(::formatVnd) ?: "—"` (`monoTitleLarge`).
    4. Full-width **"Chi tiết ca"** button (`FilledTonalButton`, `minHeight = 52.dp`, enabled when
       `!busy`).
    5. Horizontal pair (`minHeight = 52.dp`, enabled when `connected && !busy`):
       - **Nộp quỹ** (`FilledTonalButton`)
       - **Rút quỹ** (`OutlinedButton`)
    6. Full-width primary button (`PosPrimaryButton`, `minHeight = 56.dp`, enabled when
       `connected && !busy`): **"Kiểm tiền & Đóng ca"**.
  - **Right column (`weight(0.58f)`, fixed header + `LazyColumn` list) — Tabbed Activity Panel:**
    - Top segmented tab bar (`2` equal `PosChoiceTile` tabs, `minHeight = 48.dp`):
      - **Danh sách đơn hàng (N)** (default active tab)
      - **Thu / Chi (M)**
    - Inline error handling:
      - If `detailState.loading && detail == null`: centered `CircularProgressIndicator` +
        *"Đang tải hoạt động trong ca…"*.
      - If `detailState.errorRes != null && detail == null`: error banner + **"Thử lại"** button.
      - If `detailState.errorRes != null && detail != null`: compact warning/error strip above the
        cached list with a **"Thử lại"** action (never blanks out cached rows).
    - **Danh sách đơn hàng tab:**
      - `LazyColumn` of clickable rows (`minHeight = 60.dp`, divider between rows):
        - Left: service mode badge (`Tại chỗ` / `Mang về`), `#S000xx` (`monoTitleSmall`), place
          label (`formatShiftPlaceLabel(serviceMode, tableNames)`), completion time (`HH:mm`).
        - Right: payment method pill(s) (`Tiền mặt`, `VietQR`), billed total
          `formatVnd(order.netTotalVnd)` (`monoTitleMedium`), and optional muted line
          `"-${formatVnd(order.postSaleCompVnd)} miễn phí sau bán"` when `postSaleCompVnd > 0`.
      - Empty state: *"Chưa có hóa đơn hoàn tất trong ca này"*.
    - **Thu / Chi tab:**
      - Reuses `ShiftCashMovementsList` (`LazyColumn`), showing badge (`Thu thêm` in
        `successContainer` / `Chi ra` in `errorContainer`), reason + optional note,
        `initiatedBy · approvedBy`, `HH:mm`, and signed VND amount (`+200.000đ` / `-100.000đ`).
      - Empty state: *"Chưa có giao dịch thu / chi trong ca này"*.

### 4.2 `ShiftDetailDialog` (Modal Chi Tiết Ca)

Hosted in `ShiftScreen` via `PosInTreeDialog(maxWidth = 1040.dp)` when `!blindCountOn`:

- **Fixed Header:**
  - Title: `Chi tiết ca #<shortId>` + state pill (`Đang mở`).
  - Subtitle: `Mở bởi <opener> · <HH:mm dd/MM>`.
  - Trailing actions (`48.dp` touch targets): **Làm mới** (`IconButton`, disabled while
    `refreshing` / `loading`) and **Đóng** (`IconButton`).
- **Internal 4-view navigation (`ShiftDetailView`: `OVERVIEW`, `PAY_IN`, `PAY_OUT`, `UNPAID`):**
  - Resets to `OVERVIEW` when dialog opens or `shiftId` changes.
  - Drill-down views (`PAY_IN`, `PAY_OUT`, `UNPAID`) display a top bar with
    **"← Quay lại tổng quan"** (`OutlinedButton`, `minHeight = 48.dp`) + section title:
    - `PAY_IN` / `PAY_OUT`: renders `ShiftCashMovementsList` filtered by `method`.
    - `UNPAID`: renders `ShiftUnpaidPanel`:
      - If `unpaid.sessions.isEmpty()`: *"Không có món chưa thanh toán"*.
      - Otherwise lists each unpaid active session card (`#S000xx`, place label, `Mở lúc HH:mm`,
        unpaid total `formatVnd(unpaidTotalVnd)`, committed item rows `qty × itemName (sizeName)` →
        `lineTotalVnd`) with a **"Mở đơn"** button (`minHeight = 48.dp`) that closes
        `ShiftDetailDialog` and calls `onEnterSession(session.serviceSessionId)` to open that
        session on `PosTab.SALES`.
- **`OVERVIEW` body (vertically scrollable):**
  1. **Row 1 — Revenue & Opening KPIs (2 rows × 3 equal cards on landscape tablet):**
     - `Số dư đầu` (`drawer.openingFloatVnd`)
     - `Doanh thu gộp (Gross)` (`salesSummary.grossSalesVnd`)
     - `Giảm giá` (`salesSummary.discountVnd`)
     - `Miễn tính tiền` (`salesSummary.compVnd`; hint if `priorShiftCompVnd > 0`)
     - `Hoàn tiền / Hủy` (`salesSummary.refundedVnd`; hint if `cancelledVnd > 0`)
     - `Doanh thu thuần (NET)` (`salesSummary.netRevenueVnd`, emphasized primary container)
  2. **Row 2 — Activity & Drawer KPIs (5 cards; 5 columns on `>= 900.dp`, 3 + 2 on narrower
     landscape):**
     - `Số hóa đơn` (`salesSummary.completedSalesCount`)
     - `Trung bình hóa đơn` (`salesSummary.averageOrderValueVnd?.let(::formatVnd) ?: "—"`)
     - `Thu >` (`drawer.payInVnd`, clickable → `PAY_IN`)
     - `Chi >` (`drawer.payOutVnd`, clickable → `PAY_OUT`)
     - `Tiền trong két` (`drawer.expectedCashVnd`, emphasized primary container, subtitle `Dự kiến`)
  3. **Row 3 — 2-column strip (`Unpaid` | `Payment Methods`):**
     - Left: clickable card **"Món chưa thanh toán >"** showing
       `if (unpaid.sessionsCount == 0) "Không có" else "${unpaid.itemsCount} món · ${formatVnd(unpaid.unpaidTotalVnd)}"`
       → navigates to `UNPAID`.
     - Right: **Phương thức thanh toán** card listing `Tiền mặt (N)` → `netCollectedVnd` and
       `VietQR (N)` → `netCollectedVnd` (with muted sub-line `"Hoàn ${refundedCount} · ${formatVnd(refundedVnd)}"`
       when `refundedCount > 0`).
  4. **Row 4 — 2-column breakdowns (`weight(0.58f)` left | `weight(0.42f)` right):**
     - Left: **Món và Nhóm món** table (`Nhóm món / Món` | `SL` | `Doanh thu`). Category rows are
       bold on a subtle container tint and expanded by default, tapping a category header toggles
       its nested indented item rows. Empty state when `categories.isEmpty()`.
     - Right (stacked cards):
       - **Nguồn đơn hàng:** `Tại chỗ (N)` → `netRevenueVnd`, `Mang về (N)` → `netRevenueVnd`.
       - **Chương trình khuyến mãi:** each applied promotion (`promotionName`, `billCount HĐ`,
         `-${formatVnd(discountVnd)}`) plus `Không có CTKM` (`noPromotionSalesCount HĐ`,
         `formatVnd(noPromotionNetRevenueVnd)`).
       - **Giảm giá thủ công:** rendered when `manualDiscounts.isNotEmpty()`, listing each staff
         member (`displayName`, `billCount HĐ`, `-${formatVnd(discountVnd)}`).

### 4.3 `CompletedSaleDetailDialog` (Read-Only Order Detail)

Hosted in `ShiftScreen` via `PosInTreeDialog(maxWidth = 680.dp)` when `!blindCountOn`:

- Loads `completedSale(completedSaleId)` inside `LaunchedEffect(completedSaleId, reloadTick)`.
- Loading state (`CircularProgressIndicator`), Error state (`PosNoticeBanner` + **"Thử lại"**),
  and Loaded state (scrollable):
  1. **Header:** `Hóa đơn #<serviceNumber>` + place badge (`formatShiftPlaceLabel`) + completion
     timestamp (`HH:mm dd/MM`) + cashier name (`completedByName`).
  2. **Order Note** (`orderNote?.takeIf { it.isNotBlank() }`): subtle info strip
     `"Ghi chú đơn: ..."`.
  3. **Per-Check breakdown** (one card per check; shows `"Phiếu #1"`, `"Phiếu #2"` header when
     `checks.size > 1`):
     - **Line items (`allocations`):** item name + optional size, modifier list, preparation note,
       quantity, item discount share(s) (computed via existing `Discounts.kt` rules where
       applicable), and `amountVnd`.
     - **Financial summary:** Tạm tính (`baseChargeVnd`), each `discounts` entry (promotion or
       manual discount label + `-amountVnd`), live `chargeAdjustments` (comp label + reason/note +
       `-amountVnd`), and **Thành tiền (`chargeVnd`)**.
     - **Payments & Refunds:** each `Payment` (`Tiền mặt` / `VietQR`, applied amount, optional
       transaction reference; struck through with void reason if `payment.void != null`), and each
       `Refund` (`Hoàn tiền · <method>`, amount, state, reason).
  4. **Post-sale corrections (`postSaleCorrections`, when non-empty):** read-only summary card
     listing each post-sale comp (`comp.amountVnd`, reason/note), its linked refunds, and any
     `outstandingRefundVnd`.
- Footer: single full-width **"Đóng"** button (`minHeight = 52.dp`). No mutation, audit, or print
  controls.

### 4.4 Guided Closing Reconciliation (`CashCountDialog` & `QrObservationDialog`)

#### Pure State Rules (`feature/shift/rules/GuidedReconciliation.kt`)

Extract pure, unit-testable state transitions mirroring web `cash-count-dialog.tsx` and
`qr-observation-dialog.tsx`:

```kotlin
data class GuidedCashCountState(
    val inputMode: CashInputMode,
    val directAmountVnd: Long = 0L,
    val counts: Map<Long, Int> = emptyMap(),
    val countsDirty: Boolean = false,
)

enum class ExpectedCashDiffTone { MATCH, OVER, SHORT }

data class ExpectedCashDiff(
    val differenceVnd: Long,
    val tone: ExpectedCashDiffTone,
)
```

Rules:
- `initialGuidedCashCountState(showGuided: Boolean)`:
  - `showGuided = true` → `inputMode = CashInputMode.DIRECT`
  - `showGuided = false` → `inputMode = CashInputMode.DENOMINATION`
- `effectiveCashCountTotal(state)`: returns `directAmountVnd.coerceAtLeast(0L)` in `DIRECT` mode
  and `calculateDenominationTotal(counts)` in `DENOMINATION` mode.
- `switchCashInputMode(state, nextMode)`: if switching `DENOMINATION -> DIRECT` while
  `countsDirty == true`, copies `calculateDenominationTotal(counts)` into `directAmountVnd` and
  clears `countsDirty` so the cashier's count is never lost.
- `quickFillExpectedCash(state, expectedCashVnd)`: sets `inputMode = DIRECT`,
  `directAmountVnd = clampGuidedAmount(expectedCashVnd)`, `countsDirty = false`.
- `onCashGuidedChanged(state, nextShowGuided)`:
  - `true -> false` (blind count turned ON mid-dialog): fail closed — sets
    `inputMode = DENOMINATION`, `directAmountVnd = 0L`, `countsDirty = false` while **preserving**
    in-progress denomination `counts`.
  - `false -> true`: returns `state` unchanged (does not overwrite digits the cashier is typing).
- `computeExpectedCashDiff(countedVnd, expectedCashVnd)`: returns `MATCH` (`0`), `OVER` (`> 0`),
  or `SHORT` (`< 0`).
- `clampGuidedAmount(amountVnd: Long?): Long`: clamps to `0L..MAX_SHIFT_AMOUNT_VND`.

#### `CashCountDialog` Updates

- Parameters added: `guided: Boolean = false`, `expectedCashVnd: Long? = null`.
  - `ShiftScreen` passes:
    - For `START_RECONCILIATION`: `guided = !blindCountOn`,
      `expectedCashVnd = if (!blindCountOn) shiftDetailState.detail?.drawer?.expectedCashVnd else null`.
    - For `RECOUNT`: `guided = !blindCountOn`,
      `expectedCashVnd = if (!blindCountOn) shift.reconciliation?.expectedCashVnd else null`.
- `val showGuided = guided && expectedCashVnd != null`.
- When `showGuided == false`: exact existing blind UI (no expected banner, no quick-fill, no diff
  preview; starts in `DENOMINATION`).
- When `showGuided == true`:
  - Renders a primary-tinted guidance banner at the top of the scroll content:
    - Left: `Tiền mặt dự kiến trong két` + `formatVnd(expectedCashVnd)` (`monoTitleMedium`).
    - Right: `OutlinedButton` **"Điền bằng dự kiến"** (`minHeight = 48.dp`) → calls
      `quickFillExpectedCash`.
  - Starts in `CashInputMode.DIRECT` while keeping the `Đếm mệnh giá / Nhập số trực tiếp` mode
    switcher in `CashAmountEditor`.
  - Below `CashAmountEditor`'s total strip, renders a live discrepancy preview strip:
    - `MATCH`: `Khớp dự kiến` (`successContainer` / `onSuccessContainer`)
    - `OVER`: `Thừa +${formatVnd(diff)}` (`warningContainer` / `onWarningContainer`)
    - `SHORT`: `Thiếu -${formatVnd(-diff)}` (`warningContainer` / `onWarningContainer`)

#### `QrObservationDialog` Updates

- Parameters added: `guided: Boolean = false`, `expectedReceivedVnd: Long? = null`,
  `expectedRefundedVnd: Long? = null`.
  - `ShiftScreen` passes `guided = !blindCountOn`,
    `expectedReceivedVnd = reconciliation.expectedManualQrReceivedVnd`,
    `expectedRefundedVnd = reconciliation.manualQrRefundVnd`.
- When `guided == false`: exact existing Part 3 UI.
- When `guided == true`:
  - Renders a top guidance strip: `Gợi ý theo số hệ thống` + `OutlinedButton` **"Điền theo dự kiến"**
    (`minHeight = 48.dp`) that fills both `receivedVnd = clampGuidedAmount(expectedReceivedVnd)` and
    `refundedVnd = clampGuidedAmount(expectedRefundedVnd)`.
  - Each `QrAmountCard` shows an additional subtle mono line: `Dự kiến: <formatVnd>`.
- Mid-dialog `guided: true -> false` hides the banner and hints immediately without losing digits
  already typed (the `CLOSING` reconciliation view already shows system expected figures; hiding
  quick-fill preserves the blind-ON anti-rubber-stamp rule).

## 5. Error Handling & Edge Cases

| Scenario | Behavior |
| :--- | :--- |
| App boots / `/features` still loading or failed | `blindShiftCountEnabled == true` (fail-closed). Zero calls to `/reports/shifts/:id/detail`; blind `OpenShiftView` shown. |
| Manager turns `blind_shift_count` ON mid-shift (realtime `features` fires) | `StoreFeaturesStore` updates to `true` → `OpenPosApp` calls `shiftDetailStore.clear()` → `ShiftScreen` immediately dismisses `ShiftDetailDialog` & `CompletedSaleDetailDialog` → `OpenShiftView` reverts to blind layout → open `CashCountDialog` clears `directAmountVnd` and hides guidance. |
| Manager turns `blind_shift_count` ON while realtime poll is delayed | Next `shiftDetail()` receives `403 FORBIDDEN` → `ShiftDetailStore` calls `clear()` + `storeFeaturesStore.refresh()`, reverting UI to blind mode cleanly. |
| Cashier switches `OPEN -> CLOSING` or shift closes on another terminal | `shiftState != "OPEN"` triggers `shiftDetailStore.clear()`; `ShiftScreen`'s `LaunchedEffect(shiftId, shiftState)` dismisses all shift dialogs. |
| `ShiftDetail` initial load fails (network / 5xx) | Right-column activity panel & `ShiftDetailDialog` show `PosNoticeBanner(Error)` + **"Thử lại"**; left-column shift actions (Nộp/Rút/Kiểm tiền) remain usable (falling back to blind `CashCountDialog` since `expectedCashVnd == null`). |
| Background `ShiftDetail` refresh fails after valid data loaded | Keep existing `detail` visible; show a compact retryable error strip instead of wiping the screen. |
| Cashier taps **"Mở đơn"** on an unpaid session that was already closed/merged | `onEnterSession(sessionId)` navigates to `PosTab.SALES` and `SaleStore.open(sessionId)` handles refresh/missing-session recovery using existing Part 2 logic. |
| Empty shift (`completed_sales_count == 0`, empty lists) | `averageOrderValueVnd == null` displays `"—"`, empty lists show localized empty-state copy, `unpaid` shows `"Không có"`. |
| Odd expected cash (e.g. `1_234_500đ` or `1_234_567đ`) | `DIRECT` mode and **"Điền bằng dự kiến"** preserve exact whole-VND integers without rounding to `1.000đ`. |

## 6. File Layout

### Modified files
- `apps/android/app/src/main/java/com/laffy/openpos/core/features/StoreFeaturesStore.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/ApiModels.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApi.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/core/network/PosApiClient.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/app/AppContainer.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftScreen.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`
- `apps/android/app/src/main/res/values/strings.xml`
- `apps/android/app/src/test/java/com/laffy/openpos/fakes/FakePosApi.kt`
- `apps/android/app/src/test/java/com/laffy/openpos/core/features/StoreFeaturesStoreTest.kt`
- `apps/android/app/src/test/java/com/laffy/openpos/core/network/PosApiClientTest.kt`

### New files
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ShiftDetailStore.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliation.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormatting.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt`
- `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CompletedSaleDetailDialog.kt`
- `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/ShiftDetailStoreTest.kt`
- `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/GuidedReconciliationTest.kt`
- `apps/android/app/src/test/java/com/laffy/openpos/feature/shift/rules/ShiftDetailFormattingTest.kt`

*(Also update `ROADMAP.md` when Part 3C implementation lands.)*

## 7. Testing & Verification

1. **`StoreFeaturesStoreTest`:** verify `isBlindShiftCountEnabled` fail-closed semantics (`null`,
   missing key, `true`, `false`), realtime toggle `true -> false -> true`, and `reset()`.
2. **`ShiftDetailStoreTest`:** verify successful load, background refresh without blanking cached
   detail, out-of-order response suppression (`epoch` & `refreshGeneration`), `clear()` on blind
   toggle / shift transition / sign-out, `403 FORBIDDEN` immediate `clear()` + `onForbidden()`
   trigger, and error preservation on background refresh failure.
3. **`GuidedReconciliationTest`:** verify initial mode (`DIRECT` when guided, `DENOMINATION` when
   blind), `DENOMINATION -> DIRECT` count carryover only when `countsDirty`, exact odd-VND
   quick-fill & clamping, `guided true -> false` clearing `directAmountVnd` while preserving
   denomination `counts`, `false -> true` non-overwrite, `computeExpectedCashDiff` (`MATCH` /
   `OVER` / `SHORT`), and `clampGuidedAmount` for QR observation.
4. **`ShiftDetailFormattingTest`:** verify `formatShiftPlaceLabel` (`TAKEAWAY`, `DINE_IN` with
   tables, `DINE_IN` without tables → `"Tại chỗ"`), movement reason formatting, and signed diff
   formatting.
5. **`PosApiClientTest`:** verify HTTP paths & JSON deserialization for
   `GET /api/v1/reports/shifts/{id}/detail` (including `manual_discounts`, nested
   `categories[].items`, `promotions`, `orders`, `unpaid`, and `average_order_value_vnd: null`)
   and `GET /api/v1/sales/completed-sales/{id}` (including `discounts`, `charge_adjustments`,
   `post_sale_corrections`, `completed_by_display_name`, `order_note`).
6. **Build & Test Gate:** run `.\gradlew.bat testDebugUnitTest assembleDebug` inside
   `apps/android` and confirm zero test failures and clean APK assembly.

## 8. Left to the Builder

- Exact Compose card padding, divider cadence, and icon choices consistent with existing
  `apps/android` Material 3 components (`ic_*` vector drawables).
- Whether `ShiftDetailSections.kt` splits cleanly into `ShiftDetailSections.kt` and
  `ShiftActivityLists.kt` if file length exceeds ~400 lines.
- Exact string resource keys in `res/values/strings.xml` following the existing `shift_*` naming
  prefix.
