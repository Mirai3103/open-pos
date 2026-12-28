# Shift Detail, Configurable Blind Shift Count & Upgraded Handover Slip — Design Specification

- **Date:** 2026-12-28
- **Status:** Draft (pending review & approval)
- **Scope:** Store Feature toggle (`blind_shift_count`), unified Shift Detail read API (`GET /api/v1/reports/shifts/:shiftId/detail`), upgraded Shift Handover Slip API & printout (`GET /api/v1/reports/shifts/:shiftId/handover` + `buildShiftHandoverDocument`), upgraded `/shift` live dashboard & quick-fill reconciliation, and upgraded Reports shift detail views.

---

## 1. Intent & Why

Currently, the app enforces strict blind shift counting (ADR-049) unconditionally: while a shift is `OPEN`, `/shift` hides all financial figures, cash movements, and orders until the cashier commits a blind initial cash count. In addition, both the Manager's shift detail drawer in **Báo cáo > Ca làm việc** and the printed **Phiếu kết ca** (Shift Handover Slip) focus mainly on drawer reconciliation and lack operational breakdowns common in cafe POS workflows (inspired by iPOS): order count, average order value, payment methods with transaction counts, nested **Món và Nhóm món** (categories and items sold), order sources (**Nguồn đơn hàng**: dine-in vs takeaway), promotion usage (**Chương trình khuyến mãi**), the shift's completed order list, and live unpaid items.

For small cafes where staff are trusted, mandatory blind counting adds friction without operational benefit. Operators want:
1. A **store-wide Manager toggle** to turn blind shift counting ON or OFF depending on store policy.
2. When blind counting is **OFF**, a practical **Shift Management (`/shift`)** screen with the shift's orders, cash movements, a comprehensive **Chi tiết ca** (Shift Detail) view, and faster reconciliation with expected amounts shown as guidance.
3. Consistent, rich **Chi tiết ca** visibility for **Managers** in **Báo cáo > Ca làm việc** — both for the currently active shift (even when blind counting is ON at the counter) and for closed shifts.
4. An upgraded printed **Phiếu kết ca** (80mm thermal & A4) that includes **Phương thức thanh toán (kèm số lượt)**, **Món và Nhóm món** (category totals + items beneath each category), **Nguồn đơn hàng**, and **Chương trình khuyến mãi**.

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
- Add a Manager-controlled Store Feature **`blind_shift_count`** (default `true` for backward compatibility) in **Quản lý > Cài đặt > Tính năng cửa hàng**.
- Provide one point-in-time consistent read API **`GET /api/v1/reports/shifts/:shiftId/detail`** serving `OPEN`, `CLOSING`, and `CLOSED` shifts with strict server-side authorization.
- Extend **`GET /api/v1/reports/shifts/:shiftId/handover`** and **`buildShiftHandoverDocument`** (80mm & A4) using the same shift-scoped breakdown queries to print:
  - **Phương thức thanh toán** (with transaction counts and net collected amounts).
  - **Món và Nhóm món** (category header with total qty & revenue, followed by each item in that category with qty & revenue).
  - **Nguồn đơn hàng** (`Tại chỗ`, `Mang về` with order count & revenue).
  - **Chương trình khuyến mãi** (promotions applied with bill count & discount amount, plus `Không có CTKM` for orders without promotion).
- Upgrade `/shift` when `blind_shift_count` is **OFF**:
  - Two-column layout: active shift card + actions on the left; **Danh sách đơn hàng** and **Thu / Chi** tabs on the right.
  - Full **Chi tiết ca** modal showing only metrics backed by real domain data (no always-zero placeholder fields).
  - Guided reconciliation: show expected cash & VietQR amounts beside the count inputs with a quick **"Điền theo dự kiến"** action while preserving immutable reconciliation & discrepancy records.
- Allow **Managers (`reports.view`)** to inspect **Chi tiết ca** of the currently active shift from **Báo cáo > Ca làm việc** regardless of `blind_shift_count`.
- Upgrade **Báo cáo > Ca làm việc > Chi tiết ca đã đóng** (`ShiftDetailDrawer`) to display the same rich breakdowns (order count, AOV, payment methods, categories & items, service modes, promotions, shift order list).

### Non-Goals
- Do **not** add domain concepts that do not exist in the POS today: VAT, service fee, delivery fee, partner commission, guest headcount, or customer debt / credit payment slips (*Phiếu thanh toán nợ*).
- Do **not** remove the reconciliation step or introduce 1-click blindless closing without recording cash count / QR observation attempts.
- Do **not** change `GET /api/v1/shifts/current` payload shape or weaken its blind-count contract.
- Do **not** include the full completed-orders list or live unpaid items inside the printed **Phiếu kết ca** (`ShiftHandoverResponse`) — keep the printed receipt concise and focused on summaries.

### Anti-Goals (Failure Conditions)
- **Leaking shift aggregates when blind count is ON:** A Cashier calling shift or report endpoints while `blind_shift_count = true` and the shift is `OPEN` must never receive opening float, expected cash, shift revenue aggregates, cash movements, or shift-level summaries (including during initial client page load before `/features` finishes fetching — fail closed). *(Note: existing `/history` — `GET /api/v1/sales/completed-sales` — stays untouched so Cashiers can still look up individual bills to reprint customer receipts or process post-sale refunds, matching current shipped ADR-049 behavior.)*
- **Inconsistent numbers within one view or between screen and receipt:** KPIs, payment method totals, category/item sums, promotion totals, order list totals, and the printed handover slip disagreeing with each other or disagreeing with the frozen reconciliation/closure snapshot on `CLOSING`/`CLOSED` shifts.
- **Breaking existing slice boundaries:** Importing `internal/sales` or `internal/catalog` into `internal/shift` (violating ADR-012 / ADR-046).

---

## 3. Constraints & Architectural Alignment

- **ADR-046 / ADR-012 (Slice Isolation):** `internal/shift` owns shift lifecycle commands and drawer reconciliation; `internal/reports` owns cross-table read projections over `sales_shifts`, `completed_sales`, `payments`, `refunds`, `charge_adjustments`, `preparation_units`, `check_discounts`, and `cash_movements`.
- **ADR-049 (Amended by this design):** Blind-count enforcement for `OPEN` shifts becomes configurable via Store Feature `blind_shift_count` (default `true`). `GET /api/v1/shifts/current` remains redacted while `OPEN`; live financial visibility is mediated solely through `GET /api/v1/reports/shifts/:shiftId/detail`.
- **ADR-095 (Shared Money Views):** Reuse `valid_payments`, `completed_refunds`, `billable_preparation_units`, `check_financials`, `effective_check_discounts`, and `preparation_unit_discounts(UUID[])` rather than re-deriving money predicates.
- **ADR-097 (Authorize Before Parse & Audit Denials):** Both `ShiftDetail` and `ShiftHandover` run inside `command.ExecuteRead` with `AuditReadDenials`, authorizing capabilities and shift/feature visibility before returning data and auditing every denial as `reports.authorization_denied`. For non-Managers, a non-existent or unauthorized shift ID returns `403 Forbidden` (never `404`) so shift existence is not disclosed.
- **Existing Sale Detail Reuse:** `GET /api/v1/sales/completed-sales/:id` already authorizes `sales.operate`, so both Cashiers and Managers can click any order in the shift order list to open the existing `SaleDetailSheet`.
- **Thermal & A4 Print Compatibility:** `buildShiftHandoverDocument` must stay transport-agnostic using `PrintDocument` blocks (`PrintBlock` in `apps/web/src/lib/printing/types.ts`) so both 80mm thermal (browser + ESC/POS) and A4 printing remain clean without overflowing narrow 80mm paper widths.

---

## 4. Approaches Considered

### Approach A — Dedicated `GET /api/v1/reports/shifts/:shiftId/detail` + Shared Breakdown Queries in `ShiftHandover` + `blind_shift_count` Store Feature *(Selected)*
- Add Store Feature `blind_shift_count` (seeded `true`).
- Add shared shift-scoped breakdown loaders in `internal/reports` (payment methods, service modes, categories with nested items, promotions).
- Add one new repeatable-read endpoint `GET /api/v1/reports/shifts/:shiftId/detail` in `internal/reports` (includes the shared breakdowns + live `OPEN` drawer calculation + orders list + unpaid items).
- Add only the 4 compact summary breakdowns (`payment_methods`, `service_modes`, `categories`, `promotions`) to `GET /api/v1/reports/shifts/:shiftId/handover` for the printed **Phiếu kết ca** (no bulky orders list or unpaid items).
- Leave `GET /api/v1/shifts/current` completely untouched.
- Reuse one frontend Shift Detail component set across `/shift` (when blind count is OFF), Reports active-shift peek (Manager), and Reports closed-shift drawer.
- **Trade-offs:** `/shift` makes one extra cached query (`detail`) alongside `current` when blind count is OFF; in exchange, zero existing blind-count contracts break, slice boundaries stay clean, screen and printed handover slip share identical math from repeatable-read snapshots, and the handover slip payload stays lightweight for printing.

### Approach B — Extend `GET /api/v1/shifts/current` and Pack Everything Into `ShiftHandover` *(Rejected)*
- Conditionally expose money in `GET /shifts/current` and pack orders + unpaid items into `handover`.
- **Why rejected:** Forces `internal/shift` to query sales/catalog tables (violating ADR-046), bloats thermal receipt handover responses with UI-only lists, and breaks existing `GET /shifts/current` contract tests and generated union types.

### Approach C — Split Summary Endpoint + Paginated Sales Endpoint + Active Sessions Endpoint *(Rejected)*
- Fetch KPIs from `reports`, shift orders from an extended `GET /sales/completed-sales?shift_id=...`, and unpaid items from `GET /sales/service-sessions`.
- **Why rejected:** Requires 3–4 parallel client requests with potential point-in-time skew between KPIs and lists, plus cross-slice changes in `internal/sales`, without real benefit at cafe shift volumes (typically tens to a few hundred orders per shift).

---

## 5. Detailed Design

### 5.1 Store Feature: `blind_shift_count`

- **Database migration** (`000038_add_blind_shift_count_feature.sql`):
  ```sql
  INSERT INTO store_features (key, enabled)
  VALUES ('blind_shift_count', TRUE)
  ON CONFLICT (key) DO NOTHING;
  ```
- **Fail-closed semantics (critical):**
  - Unlike opt-in features (`inventory`, `guest_qr_order`) where missing = `false`, `blind_shift_count` is a control boundary that defaults to `true`.
  - **Backend helper:** In `internal/platform/features`, provide `EnabledOrDefault(ctx, q, key, defaultVal)` (reading `GetStoreFeatureEnabled` and returning `defaultVal` on `sql.ErrNoRows`), called with `defaultVal = true` for `blind_shift_count`.
  - **Frontend helper:** Add `BLIND_SHIFT_COUNT_FEATURE = "blind_shift_count"` and `isBlindShiftCountOn(map)`:
    - Returns `true` when `map === undefined` (still loading / failed fetch) or `map[BLIND_SHIFT_COUNT_FEATURE] !== false`.
    - Only returns `false` when the server has explicitly reported `blind_shift_count: false`.
    - This guarantees `/shift` never flashes money or fires a doomed `403` detail fetch before `/features` resolves.
- **Settings UI (`StoreFeaturesSection` in `Quản lý > Cài đặt > Tính năng cửa hàng`):**
  - Label: `Kiểm đếm mù trong ca`
  - Hint: `Áp dụng cho toàn cửa hàng. Khi bật: ẩn doanh thu, tiền trong két và danh sách đơn trên màn hình ca đang mở cho tới khi nhân viên kiểm đếm tiền mặt kết ca. Khi tắt: hiển thị chi tiết ca trực tiếp và gợi ý số dự kiến khi đóng ca.`
  - Off warning (shown in existing `TurnOffPanel` confirmation modal when Manager switches it OFF):
    `Khi tắt, thu ngân sẽ thấy trực tiếp doanh thu, tiền trong két dự kiến, thu/chi và danh sách đơn ngay trong ca đang mở, cũng như số dự kiến lúc kiểm tiền đóng ca. Quản lý vẫn luôn xem được chi tiết ca trong Báo cáo.`
- **Realtime toggle effect *(design call)*:** Extend the existing realtime change-signal bus (`internal/platform/changes`) with a `features` topic, emit it from `featuresSlices` on `PUT /features/:key` (wired in `cmd/api/main.go`), and map `features` → `getGetFeaturesQueryKey()` in `apps/web/src/features/realtime/lib/change-topics.ts`. In addition, as a defense-in-depth fallback if SSE drops, a `403` response from `useShiftDetail` invalidates `GET /features` and clears cached detail data. Thus, if a Manager switches `blind_shift_count` **ON** mid-shift, connected `/shift` terminals immediately revert to the redacted blind view.

---

### 5.2 Backend Shared Breakdowns & APIs (`internal/reports`)

#### Shared Breakdown DTOs (used by BOTH `ShiftDetailResponse` and `ShiftHandoverResponse`)

All slice fields serialize as `[]`, never `null`.

```go
// ShiftCategoryItemRow is one menu item's sales inside a shift category.
type ShiftCategoryItemRow struct {
    ItemName        string `json:"item_name"`
    UnitsSold       int64  `json:"units_sold"`
    GrossRevenueVND int64  `json:"gross_revenue_vnd"`
    DiscountVND     int64  `json:"discount_vnd"`
    CompVND         int64  `json:"comp_vnd"`
    NetRevenueVND   int64  `json:"net_revenue_vnd"`
}

// ShiftCategoryBreakdown is one category's shift sales with its nested items.
type ShiftCategoryBreakdown struct {
    CategoryName    string                 `json:"category_name"`
    UnitsSold       int64                  `json:"units_sold"`
    GrossRevenueVND int64                  `json:"gross_revenue_vnd"`
    DiscountVND     int64                  `json:"discount_vnd"`
    CompVND         int64                  `json:"comp_vnd"`
    NetRevenueVND   int64                  `json:"net_revenue_vnd"`
    SharePct        *float64               `json:"share_pct"`
    Items           []ShiftCategoryItemRow `json:"items"`
}

// ShiftPromotionRow is one promotion's usage in the shift.
type ShiftPromotionRow struct {
    PromotionID   uuid.UUID `json:"promotion_id"`
    PromotionName string    `json:"promotion_name"`
    BillCount     int64     `json:"bill_count"`
    DiscountVND   int64     `json:"discount_vnd"`
}

// ShiftPromotionsSummary summarizes promotion usage and non-promotion orders in the shift.
type ShiftPromotionsSummary struct {
    Promotions               []ShiftPromotionRow `json:"promotions"`
    NoPromotionSalesCount    int64               `json:"no_promotion_sales_count"`
    NoPromotionNetRevenueVND int64               `json:"no_promotion_net_revenue_vnd"`
}
```

Shared breakdown query semantics (all attributed to `shift_id` inside the caller's repeatable-read transaction) *(accounting rules settled as design call)*:
- **Completed-sale boundary for `sales_summary`, `categories`, and `service_modes`:** All revenue, discount, and comp figures in `sales_summary`, `categories`, and `service_modes` filter exclusively to `completed_sales` whose `service_sessions.sales_shift_id = shift_id`.
  - Update `ReportsGetShiftSalesSummary`'s `comp_vnd` subquery to join `completed_sales` on `cs.service_session_id = ss.id` (identical results for `CLOSING`/`CLOSED` shifts where zero active sessions exist, and prevents live comps on unclosed `ACTIVE` tables from producing negative `net_revenue_vnd` on `OPEN` shifts).
  - Cross-shift post-sale comps continue to be reported separately in `sales_summary.prior_shift_comp_vnd` and are **excluded** from `sales_summary.net_revenue_vnd`, `categories`, and `service_modes`.
  - This guarantees the exact invariant across `OPEN`, `CLOSING`, and `CLOSED` shifts: `SUM(categories[].net_revenue_vnd) == SUM(service_modes[].net_revenue_vnd) == sales_summary.net_revenue_vnd`, and for each category `SUM(category.items[].net_revenue_vnd) == category.net_revenue_vnd`.
1. **`payment_methods` (`[]PaymentMethodBreakdown`):**
   - Always emits both `CASH` and `MANUAL_QR` rows (even if `0`), ordered `CASH`, `MANUAL_QR`.
   - Filtered by `sales_shift_id = shift_id` on `valid_payments` and `completed_refunds`: `received_count`, `received_vnd`, `refunded_count`, `refunded_vnd`, `net_collected_vnd`, `share_pct`.
2. **`service_modes` (`[]ServiceModeBreakdown`):**
   - Always emits `DINE_IN` and `TAKEAWAY` rows (even if `0`).
   - Completed sales where `service_sessions.sales_shift_id = shift_id`, computing `sales_count`, `units_sold`, `net_revenue_vnd`, `average_order_value_vnd`, `share_pct` (same-shift completed comps only; never subtracting `prior_shift_comp_vnd`).
3. **`categories` (`[]ShiftCategoryBreakdown`):**
   - Completed billable units (`billable_preparation_units` joined through `completed_sales` & `service_sessions` where `ss.sales_shift_id = shift_id`), grouped by snapshotted `(pu.category_name, pu.item_name)`.
   - `discount_vnd` comes from `preparation_unit_discounts(ARRAY[...])`; `comp_vnd` comes from `charge_adjustments` (`kind = 'COMP'`) on those completed sessions' units where `ca.sales_shift_id = shift_id` (both live comps on the now-completed sale and same-shift post-sale comps, excluding `prior_shift_comp_vnd`).
   - `net_revenue_vnd = gross_revenue_vnd - discount_vnd - comp_vnd`.
   - Categories ordered by `net_revenue_vnd DESC, units_sold DESC, category_name ASC`; items within each category ordered by `net_revenue_vnd DESC, units_sold DESC, item_name ASC`. Only items/categories with `units_sold > 0` are emitted.
4. **`promotions` (`ShiftPromotionsSummary`):**
   - `promotions`: uses `effective_check_discounts` joined with `check_discounts`, `checks`, `completed_sales`, `service_sessions` (`ss.sales_shift_id = shift_id`), and `promotions`, where `e.amount_vnd > 0`, grouped by `(promotion_id, promotion_name)`, ordered by `discount_vnd DESC, promotion_name ASC, promotion_id ASC`.
   - `no_promotion_sales_count` & `no_promotion_net_revenue_vnd`: completed sales in the shift (`ss.sales_shift_id = shift_id`) that have **no** `effective_check_discounts` row with `amount_vnd > 0`, with their count and total net revenue (using the same completed-sale net revenue rule).

---

#### API 1: `GET /api/v1/reports/shifts/:shiftId/detail` (New)

Mounted in `internal/reports/slices.go` beside `/reports/shifts/:shiftId/handover` (auth middleware only; capability + ownership + feature check inside `command.ExecuteRead` per ADR-097).

##### Authorization Matrix (evaluated inside one repeatable-read transaction)

| Caller Capabilities | Shift State | `blind_shift_count` | Allowed? | Error on Denial |
|---|---|---|---|---|
| `reports.view` (Manager) | `OPEN` / `CLOSING` / `CLOSED` | `true` or `false` | **Yes** | `404` if shift UUID not found |
| `sales_shift.operate` only (Cashier) | `OPEN` | `false` | **Yes** (any Cashier operating the active shift) | — |
| `sales_shift.operate` only (Cashier) | `OPEN` | `true` | **No** | `403 FORBIDDEN` (audited) |
| `sales_shift.operate` only (Cashier) | `CLOSING` or `CLOSED` | `true` or `false` | **Yes** only if actor opened, started reconciling, or closed the shift (matches `ShiftHandover`) | `403 FORBIDDEN` (audited) |
| `sales_shift.operate` only (Cashier) | Shift not found | any | **No** | `403 FORBIDDEN` (audited, never `404`) |
| Neither capability | any | any | **No** | `403 FORBIDDEN` (audited before UUID parsing) |

*UUID validation order (ADR-097):* Verify `isManager || canOperateShift` first, then parse `shiftId` UUID (`400 INVALID_INPUT` if malformed), then load the shift and evaluate the matrix above.

##### Response Payload (`ShiftDetailResponse`)

```go
type ShiftDetailSalesSummary struct {
    HandoverSalesSummary
    AverageOrderValueVND *int64 `json:"average_order_value_vnd"`
}

type ShiftOrderRow struct {
    CompletedSaleID  uuid.UUID `json:"completed_sale_id"`
    ServiceSessionID uuid.UUID `json:"service_session_id"`
    ServiceNumber    string    `json:"service_number"`
    ServiceMode      string    `json:"service_mode"`
    TableNames       []string  `json:"table_names"`
    NetTotalVND      int64     `json:"net_total_vnd"`
    PostSaleCompVND  int64     `json:"post_sale_comp_vnd"`
    PaymentMethods   []string  `json:"payment_methods"`
    CompletedAt      time.Time `json:"completed_at"`
}

type ShiftUnpaidItemRow struct {
    ItemName     string  `json:"item_name"`
    SizeName     *string `json:"size_name"`
    Quantity     int64   `json:"quantity"`
    LineTotalVND int64   `json:"line_total_vnd"`
}

type ShiftUnpaidSessionRow struct {
    ServiceSessionID uuid.UUID            `json:"service_session_id"`
    ServiceNumber    string               `json:"service_number"`
    ServiceMode      string               `json:"service_mode"`
    TableNames       []string             `json:"table_names"`
    OpenedAt         time.Time            `json:"opened_at"`
    UnpaidTotalVND   int64                `json:"unpaid_total_vnd"`
    ItemsCount       int64                `json:"items_count"`
    Items            []ShiftUnpaidItemRow `json:"items"`
}

type ShiftUnpaidSummary struct {
    SessionsCount  int64                   `json:"sessions_count"`
    ItemsCount     int64                   `json:"items_count"`
    UnpaidTotalVND int64                   `json:"unpaid_total_vnd"`
    Sessions       []ShiftUnpaidSessionRow `json:"sessions"`
}

type ShiftDetailResponse struct {
    Shift          HandoverShiftInfo        `json:"shift"`
    SalesSummary   ShiftDetailSalesSummary  `json:"sales_summary"`
    Drawer         HandoverReconciliation   `json:"drawer"`
    PaymentMethods []PaymentMethodBreakdown `json:"payment_methods"`
    ServiceModes   []ServiceModeBreakdown   `json:"service_modes"`
    Categories     []ShiftCategoryBreakdown `json:"categories"`
    Promotions     ShiftPromotionsSummary   `json:"promotions"`
    CashMovements  []HandoverCashMovement   `json:"cash_movements"`
    Orders         []ShiftOrderRow          `json:"orders"`
    Unpaid         ShiftUnpaidSummary       `json:"unpaid"`
}
```

Authoritative rules for `ShiftDetailResponse`:
- **`sales_summary.average_order_value_vnd`:** `nil` when `completed_sales_count == 0`, otherwise integer-rounded `net_revenue_vnd / completed_sales_count` (matching `OverviewTotals`).
- **`drawer` (`HandoverReconciliation`):**
  - `CLOSED`: frozen columns from `shift_closures`.
  - `CLOSING`: frozen columns from `shift_reconciliations` + latest attempt evidence.
  - `OPEN`: computed live in the same repeatable-read transaction from `sales_shifts.opening_float_vnd`, `cash_movements`, `payments`, `payment_voids`, and `completed_refunds` filtered by `sales_shift_id = shift_id`:
    - `expected_cash_vnd = opening_float_vnd + cash_payment_vnd - cash_payment_void_vnd - cash_refund_vnd + pay_in_vnd - pay_out_vnd`
    - `expected_manual_qr_received_vnd = manual_qr_payment_vnd - manual_qr_payment_void_vnd`
    - All `observed_*` and `*_difference_vnd` pointers are `nil`.
- **`orders` (`[]ShiftOrderRow`):** Completed sales where `ss.sales_shift_id = shift_id`, ordered newest-first (`cs.completed_at DESC, cs.id DESC`). *(Design call)* `net_total_vnd` is the closed Check's billed total (`base_charge - discount - live_adjustment`, matching `ListCompletedSaleSummaries` and `SaleDetailSheet` so clicking a row shows the identical bill total), while `post_sale_comp_vnd` carries any same-shift `POST_SALE` comp against that sale (`SUM(orders[].net_total_vnd - orders[].post_sale_comp_vnd) == sales_summary.net_revenue_vnd`). `payment_methods` lists distinct standing (`valid_payments`) methods used across the session's checks (sorted: `CASH`, `MANUAL_QR`).
- **`unpaid` (`ShiftUnpaidSummary`):** Populated **only when `shift.state == "OPEN"`**; returns `{sessions_count: 0, items_count: 0, unpaid_total_vnd: 0, sessions: []}` for `CLOSING` and `CLOSED`. For `OPEN`, queries `ACTIVE` service sessions with remaining unpaid balance on `OPEN` checks via `check_financials`:
  - `unpaid_check_vnd = GREATEST(base_charge_vnd - discount_vnd - live_adjustment_vnd - valid_payment_vnd + completed_live_refund_vnd, 0)`
  - Includes committed billable items allocated to those `OPEN` checks (grouped by `(item_name, size_name)` within each session). Only sessions with `unpaid_total_vnd > 0` or `items_count > 0` on open checks are listed, ordered oldest-first (`ss.opened_at ASC`).

---

#### API 2: `GET /api/v1/reports/shifts/:shiftId/handover` (Extended — Additive Only)

Keep existing authorization (`CLOSING` / `CLOSED`, Manager or participating Cashier) and all existing fields intact. Add the 4 compact breakdown fields to `ShiftHandoverResponse`:
- `payment_methods []PaymentMethodBreakdown`
- `service_modes []ServiceModeBreakdown`
- `categories []ShiftCategoryBreakdown`
- `promotions ShiftPromotionsSummary`

Also add `average_order_value_vnd *int64` to `HandoverSalesSummary` (additive optional field).

---

### 5.3 Frontend Design

#### A. `/shift` — Open Shift View (`OpenShiftDashboard`)

- Reads `useStoreFeatures()` using fail-closed `isBlindShiftCountOn(map)`.
- **When `blind_shift_count` is ON (or loading):**
  - Renders the exact existing blind `OpenShiftDashboard` (metadata, Nộp quỹ, Rút quỹ, Kiểm tiền & Kết ca, blind-count notice). Does **not** call `GET /reports/shifts/:shiftId/detail`.
- **When `blind_shift_count` is OFF:**
  - Fetches `useShiftDetail(shift.id)` (polling aligned with `signalInterval`, plus invalidated after recording cash movements).
  - **2-column responsive layout** (stacks vertically on narrow screens):
    - **Left column (Shift Control Card):**
      - Active shift badge + short code (`#<ID slice 0..8 uppercase>`), Opener, Opened time, Status (`Đang mở`).
      - Compact live highlight strip: **Tiền trong két (dự kiến)** and **Doanh thu thuần**.
      - Prominent **"Chi tiết ca"** button (opens `ShiftDetailModal`).
      - Action buttons: **Nộp quỹ**, **Rút quỹ**, **Kiểm tiền & Đóng ca**.
      - If caller holds `reports.view` (Manager): secondary button **"Xem danh sách ca"** navigating to `/manage/reports/shifts`.
    - **Right column (Tabbed Activity Panel):**
      - Tab 1: **Danh sách đơn hàng (`orders.length`)** — newest-first rows showing service mode badge (`Tại chỗ` / `Mang về`), `#S000xx`, net total VND, table label (or `Mang về`), payment method pill(s), completion time. Clicking an order opens the existing `SaleDetailSheet`.
      - Tab 2: **Thu / Chi (`cash_movements.length`)** — Pay In / Pay Out list with method badge, reason/note, initiator/approver, timestamp, signed VND amount, plus quick Nộp/Rút triggers.

#### B. Shared `ShiftDetailModal` & Reusable Detail Sections

Used from **two** entry points for live/any shifts, and its inner sections are shared with `ShiftDetailDrawer`:
1. Clicking **"Chi tiết ca"** on `/shift` (when `blind_shift_count` is OFF).
2. Clicking **"Xem chi tiết ca"** on the Active Shift Banner in **Báo cáo > Ca làm việc** (for Managers, works whether `blind_shift_count` is ON or OFF).

Layout (responsive card grid matching iPOS clarity, adapted to app design tokens):
- **Header:** `Chi tiết ca #<SHORT_ID>` + state badge (`Đang mở` / `Đang đối soát` / `Đã đóng`) + Opener / Opened time + refresh button + close button.
- **Row 1 — Revenue & Opening KPIs (6 cards on wide screens, 2–3 cols on smaller):**
  - `Số dư đầu` (`drawer.opening_float_vnd`)
  - `Doanh thu gộp (Gross)` (`sales_summary.gross_sales_vnd`)
  - `Giảm giá` (`sales_summary.discount_vnd`)
  - `Miễn tính tiền` (`sales_summary.comp_vnd`)
  - `Hoàn tiền / Hủy` (`sales_summary.refunded_vnd` + hint if `cancelled_vnd > 0`)
  - `Doanh thu thuần (NET)` (`sales_summary.net_revenue_vnd`, emphasized)
- **Row 2 — Activity & Drawer KPIs (5 cards):**
  - `Số hóa đơn` (`sales_summary.completed_sales_count`)
  - `Trung bình hóa đơn` (`sales_summary.average_order_value_vnd` or `—`)
  - `Thu` (`drawer.pay_in_vnd`, clickable `>` → drill-down to Pay-In movements list)
  - `Chi` (`drawer.pay_out_vnd`, clickable `>` → drill-down to Pay-Out movements list)
  - `Tiền trong két` (`drawer.expected_cash_vnd`, emphasized; subtitle: `Dự kiến` when `OPEN`)
- **Row 3 — Unpaid & Payment Methods (2 cards):**
  - `Món chưa thanh toán` (shown for `OPEN` shifts, clickable `>`): displays `{unpaid.items_count} món · {formatVND(unpaid.unpaid_total_vnd)}` (or `Không có`). Clicking shows each unpaid active session with its items and a shortcut to open that session on POS/Tables.
  - `Phương thức thanh toán`: lists `Tiền mặt ({received_count})` → `{net_collected_vnd}` and `VietQR ({received_count})` → `{net_collected_vnd}` (showing refunded sub-note when `refunded_count > 0`).
- **Row 4 — Breakdown Tables (2 columns):**
  - Left (wider): **Món và Nhóm món** table (`Nhóm món / Món` | `SL` | `Doanh thu`) showing each category row with expandable (or nested) item rows beneath it.
  - Right (stacked cards):
    - **Nguồn đơn hàng** (`Tại chỗ ({sales_count})` → `{net_revenue_vnd}`, `Mang về ({sales_count})` → `{net_revenue_vnd}`).
    - **Chương trình khuyến mãi** (each applied promotion with `Số HĐ` & `-Tiền giảm`, plus `Không có CTKM` with `no_promotion_sales_count` & `no_promotion_net_revenue_vnd`).

#### C. Guided Closing / Reconciliation Flow (`blind_shift_count` OFF)

- **Start Reconciliation Modal (in `OpenShiftDashboard`):**
  - When `blind_shift_count` is **ON**: unchanged — denomination calculator only, no expected cash shown.
  - When `blind_shift_count` is **OFF**:
    - Shows a reference banner at the top: `Tiền mặt dự kiến trong két: <formatVND(expected_cash_vnd)>`.
    - Adds a 2-mode switcher: **Nhập tổng nhanh** (default when blind is OFF — single numeric VND input + 1-tap button **"Điền bằng dự kiến"**) and **Đếm theo mệnh giá** (`DenominationCalculator`).
    - Shows live difference preview (`Khớp dự kiến` / `Thừa +X` / `Thiếu -X`) before confirming.
    - Submitting calls the exact same `POST /shifts/:shiftId/reconciliation` with `counted_cash_vnd` (supporting any exact integer VND amount, including amounts not divisible by 1,000đ).
- **Closing Reconciliation View (`CashCountDialog` & `QRObservationDialog`) *(design call)*:**
  - `ClosingReconciliationView` reads `isBlindShiftCountOn(map)` from `useStoreFeatures()`.
  - When `blind_shift_count` is **ON**: keep `CashCountDialog` (denomination calculator only, no 1-tap auto-fill) and `QRObservationDialog` (manual bank-app entry, no 1-tap auto-fill) strictly as today so staff cannot rubber-stamp recounts or first-time VietQR observations.
  - When `blind_shift_count` is **OFF**:
    - Pass `expectedCashVnd` to `CashCountDialog` to enable quick-total input + 1-tap **"Điền bằng dự kiến"** (with `DenominationCalculator` still switchable).
    - Pass `expectedReceivedVnd` & `expectedRefundedVnd` to `QRObservationDialog` to show expected reference hints + 1-tap **"Điền theo dự kiến"**.
  - All existing reconciliation guarantees stay intact in both modes: recount required on mismatch, Manager PIN required on discrepancy close, append-only attempt logs preserved.

#### D. Reports — `Báo cáo > Ca làm việc`

- **Active Shift Banner (`ShiftsPanel` in `shifts-view.tsx`):**
  - Add a **"Xem chi tiết ca"** button beside **"Mở màn hình ca"**.
  - Clicking opens `ShiftDetailModal` for `activeShift.id` (works for Managers even when `blind_shift_count` is ON).
- **Closed Shift Drawer (`ShiftDetailDrawer` in `shift-detail-drawer.tsx`):**
  - Fetch `useShiftDetail(shiftId)` alongside `useGetShiftsShiftId(shiftId)` (replacing the separate handover fetch for sales summary + cash movements, while keeping `PrintHandoverButton` fetching `/handover` on demand).
  - Display the shared Shift Detail sections:
    - Upgraded Sales Summary (Gross, Discount, Comp, Refunded/Cancelled, Net, Order Count, Average Order Value).
    - **Phương thức thanh toán**, **Nguồn đơn hàng**, and **Chương trình khuyến mãi**.
    - **Món và Nhóm món** breakdown table.
    - **Danh sách đơn hàng trong ca** (scrollable/collapsible list; clicking any row opens `SaleDetailSheet`).
  - Retain all existing immutable audit/reconciliation sections: Reconciliation table (Expected / Observed / Difference), Drawer source scalars, Cash Count attempts, QR Observation attempts, Cash Movements, Discrepancies, and Print Handover button.

#### E. Upgraded Printed Handover Slip (`buildShiftHandoverDocument`)

Update `apps/web/src/lib/printing/builders/shift-handover.ts` to include the new sections from `ShiftHandoverResponse` (formatted cleanly for both 80mm thermal and A4 paper, matching iPOS structure):

1. Existing **Header**, **Meta** (Mã ca, Trạng thái, Giờ mở/đóng, Người mở/đóng/duyệt), and **Tổng quan bán hàng trong ca** (add `Trung bình hóa đơn` row when available).
2. **Phương thức thanh toán** (`kv` block):
   - `+Tiền mặt (<received_count>)` → `formatVND(net_collected_vnd)`
   - `+VietQR (<received_count>)` → `formatVND(net_collected_vnd)`
3. Existing **Đối soát quỹ tiền mặt** (including `Tiền mặt dự kiến` / thực kiểm / chênh lệch) and **Đối soát chuyển khoản VietQR**.
4. **Món và Nhóm món** (printed when `categories.length > 0`, `table` block with 3 columns: `Tên` [left], `SL` [right], `Doanh thu` [right]):
   - For each category:
     - Category subtotal row: `[category_name.toUpperCase(), String(units_sold), formatVND(net_revenue_vnd)]`
     - Followed by each item row indented: `["  " + item.item_name, String(item.units_sold), formatVND(item.net_revenue_vnd)]`
   - *(Note: On 80mm thermal paper, 3 columns `Tên | SL | Doanh thu` with compact VND formatting fit cleanly without wrapping issues.)*
5. **Nguồn đơn hàng** (`table` block with 3 columns: `Tên` [left], `Số HĐ` [right], `Doanh thu` [right]):
   - `Tại chỗ` | `sales_count` | `formatVND(net_revenue_vnd)`
   - `Mang về` | `sales_count` | `formatVND(net_revenue_vnd)`
6. **Chương trình khuyến mãi** (`table` block with 3 columns: `Tên` [left], `Số HĐ` [right], `Giá trị` [right]):
   - Each applied promotion: `[promotion_name, String(bill_count), "-" + formatVND(discount_vnd)]`
   - If `no_promotion_sales_count > 0` (or no promotions applied): `["Không có CTKM", String(no_promotion_sales_count), formatVND(no_promotion_net_revenue_vnd)]`
7. Existing **Thu / Chi trong ca** (when non-empty), **Ghi chú chênh lệch** (when non-empty), **Signatures**, and **Footer**.

---

## 6. Testing & Verification Requirements

- **Backend Integration Tests (`internal/reports`):**
  - Authorization matrix for `ShiftDetail`: Manager reads `OPEN`/`CLOSING`/`CLOSED` with `blind_shift_count` both `true` and `false`; Cashier denied (`403` + audited `reports.authorization_denied`) on `OPEN` shift when `blind_shift_count = true`; Cashier allowed on `OPEN` shift when `blind_shift_count = false`; Cashier denied (`403`, never `404`) on non-existent shift ID or other staff's `CLOSED` shift.
  - Accuracy tests for `ShiftDetail` & `ShiftHandover`: `OPEN` shift live drawer calculation, `CLOSING`/`CLOSED` shift uses frozen snapshot, nested `categories[].items` totals equal category totals and match `sales_summary.net_revenue_vnd`, `service_modes`, `payment_methods`, `promotions` (both applied promos and `no_promotion_*` counts), `orders` list, and `unpaid` items match ground truth; empty shift returns `[]` and `average_order_value_vnd: null`.
  - Regression: Existing `internal/shift` blind-count tests continue passing unchanged (`GET /shifts/current` still redacts `OPEN` shift).
- **API Generation:** Regenerate Swagger (`swag`) and frontend Orval client/models.
- **Frontend Tests:**
  - `store-features.test.ts`: fail-closed `isBlindShiftCountOn` behavior (`undefined` → `true`, `{ blind_shift_count: true }` → `true`, `{ blind_shift_count: false }` → `false`).
  - `shift-handover.test.ts` (print builder): verifies `Phương thức thanh toán`, nested `Món và Nhóm món`, `Nguồn đơn hàng`, and `Chương trình khuyến mãi` (with promotions and with `Không có CTKM`) blocks in `buildShiftHandoverDocument`.
  - `shift-components.test.ts` / new tests: `/shift` renders blind view when `blind_shift_count` is ON (and does not call detail hook), renders 2-column dashboard + Shift Detail modal + quick-fill reconciliation when OFF.
  - `reports-views.test.tsx`: Active shift banner triggers Shift Detail modal; `ShiftDetailDrawer` renders categories/items, service modes, payment methods, promotions, and orders list.

---

## 7. Left to the Builder

- Exact Tailwind spacing, breakpoints, and icon choices consistent with existing `apps/web` design tokens.
- Whether `ShiftDetailModal` drill-downs (`Thu >`, `Chi >`, `Món chưa thanh toán >`) render as an inline view switch inside the modal or a nested drawer/panel.
- Whether category rows in `ShiftDetailModal` / `ShiftDetailDrawer` are expanded by default or toggleable accordion rows.
- Exact visual emphasis (e.g., bolding category header rows in thermal/HTML table renderer if supported, or clean uppercase/indentation using existing `PrintTableBlock`).
- SQL query structuring (single CTE vs 4–5 small sqlc queries inside the same repeatable-read transaction — whichever is clearest and easiest to maintain).
- Recording the ADR-049 amendment in `spec/decisions.md` documenting `blind_shift_count`.
