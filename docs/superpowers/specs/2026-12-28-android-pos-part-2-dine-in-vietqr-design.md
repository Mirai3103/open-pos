# Android POS, part 2: dine-in floor, multi-round service, and offline VietQR

Date: 2026-12-28
Status: proposed (awaiting owner review)
Predecessor: [`2026-12-28-android-pos-part-1-takeaway-design.md`](2026-12-28-android-pos-part-1-takeaway-design.md)
Web & backend references:
- [`2026-09-27-web-slice-7-tables-dine-in-design.md`](2026-09-27-web-slice-7-tables-dine-in-design.md)
- [`2026-12-08-ba-2-store-profile-vietqr-design.md`](2026-12-08-ba-2-store-profile-vietqr-design.md)
- [`2026-12-12-ba-5-service-session-operations-design.md`](2026-12-12-ba-5-service-session-operations-design.md)

Items marked **[call]** were decided by the author during design rather than stated upfront.
Everything else was stated or confirmed by the owner during brainstorming.

## 1. Intent

Part 1 proved the native Android cashier client on takeaway cash sales. Part 2 brings the
client to full cashier parity with the web POS for daily service:

1. **Dine-in service:** a floor view of tables, multi-table sessions, dine-in without a table
   and mode switching, ordering in rounds sent to the bar before payment, table changes,
   merging two dine-in sessions, clearing a round or abandoning an empty table, withdrawing a
   stuck unsubmitted round, and cancelling unpaid `QUEUED` preparation units.
2. **Offline VietQR payment:** generating standard EMVCo/NAPAS dynamic QR codes on the
   tablet with zero Internet calls, for both takeaway and dine-in, then recording confirmed
   Manual QR Payments.

All Android development stays on the `Mirai3103/android-app` branch until the Android client
parts are finished and ready to merge to `master`.

## 2. Scope

### Goals of part 2

- A cashier can serve dine-in tables end to end on the Android tablet, matching the web POS
  cashier workflow.
- A cashier can collect payment by Cash or offline VietQR for both takeaway and dine-in
  orders, with idempotent retry safety.
- Zero changes to the Go Core POS server: every required endpoint and `/changes` topic
  already ships on `apps/server`.

### Non-goals of part 2

- **Check split and Check merge** (agreed with owner: match current web behavior). The Go
  API supports them, but Part 2 stays single-open-check per Session; if a Session carries
  multiple open Checks, the panel shows the same warning as the web and refuses collection.
- **Table administration** (creating, renaming, or toggling table availability for
  `tables.administer`). Administration stays permanently on the web.
- **Guest QR ordering / inbox / table QR printing** — outside the cashier app.
- **Sales Shift management** (opening, closing, cash counts, cash movements) — Part 3.
- **Peripherals and printing** (pre-check bills, receipts, kitchen tickets, cup labels, cash
  drawer) — Part 4.
- **Refunds, Payment Voids, Comps, or abandoning a takeaway that already holds money.**

### Anti-goals

- Calling `api.vietqr.io` or any Internet service to render a QR code or resolve a bank name.
- Queueing writes offline or inventing a client-side dine-in state machine that diverges from
  the server projection.
- Recording a Manual QR Payment twice on a lost response, or accidentally confirming a QR
  before the customer has had a chance to scan.
- Bloating `SaleStore` into an unmaintainable monolith or breaking the low-RAM (< 250 MB PSS)
  and `minSdk 24` budgets.

## 3. Constraints

- `apps/android/AGENTS.md` remains binding: Kotlin, Compose + Material 3 Expressive only,
  `minSdk 24`, `targetSdk 37`, no Google Play Services, no reflection DI, 48dp touch targets,
  Vietnamese copy in `res/values/strings.xml`, offline bundled fonts (`BeVietnamPro` +
  `JetBrainsMono`), theme strictly via `MaterialTheme` / `PosTheme` tokens.
- **One new dependency:** `io.nayuki:qrcodegen` (~20 KB pure Java, MIT license, zero
  dependencies, API 24+ compatible, JVM-testable) to generate ISO/IEC 18004 QR matrices
  without allocating bitmaps in RAM. Release R8 minification (`task android:release`) must
  pass cleanly with it.
- **Testing policy (`apps/android/AGENTS.md`):** JVM unit tests only (`:app:testDebugUnitTest`).
  No instrumented/Compose UI tests or automated E2E runners; UI and hardware checks are
  verified manually on an emulator/device.
- **No server change.** Every command and read uses existing `/api/v1` endpoints.

## 4. Approaches Considered

### 4.1 State and flow architecture

- **Approach A (chosen): Split by responsibility.**
  - `SaleStore` remains the single authoritative server-projection hub (`menu`, `shiftOpen`,
    `tables`, `storeProfile`, `sessions` → `pending` and `unassigned`, active `session`,
    idle `preferredMode`, `preferredPaymentMethod`, `followNotice`), serialized command runner,
    and `/changes` refresh coordinator.
  - A new `DineInController` owns multi-step dine-in commands (`sendToBar`, `clearDraft`,
    `abandonTable`, `setTables`, `mergeSessions`, `withdrawRound`, `cancelUnit`), running
    every API call through `SaleStore.command()` with retryable `request_id`s.
  - `CheckoutController` and `PaymentDialog` are extended into one unified payment flow for
    both Takeaway and Dine-in, Cash and VietQR.
  - Pure business logic lives in unit-tested Kotlin files (`DineIn`, `DineInIds`,
    `SessionActions`, `WithdrawRound`, `Floor`, `Unassigned`, `VietQr`, `PaymentQr`,
    `QrConfirm`).
- **Approach B (rejected):** Putting all dine-in operations into `SaleStore` and creating a
  second payment dialog for dine-in. This bloats `SaleStore` past 1,200 lines and duplicates
  retry, VietQR, and balance-drift logic across two UIs.

### 4.2 Offline QR rendering

- **Option 1 (chosen): `io.nayuki:qrcodegen` + Compose `Canvas`.** ~20 KB pure Java, zero
  Android/Play dependencies, direct module drawing on `Canvas` with no `Bitmap` heap
  allocation, JVM-testable.
- **Option 2 (rejected): `com.google.zxing:core`.** Pure Java and API 24 compatible, but
  ~530 KB bundling 15+ unused barcode formats.
- **Option 3 (rejected): Hand-written Reed-Solomon QR encoder in Kotlin.** Unnecessary
  maintenance and scanner-compatibility risk.

## 5. Behaviour

### 5.1 Top navigation and shared chrome

The 64dp top bar from Part 1 is extracted into a shared `PosTopBar` used across both top-level
tabs:

- **Left:** two primary tabs — **`Bán hàng`** and **`Bàn`** (showing occupied count when > 0,
  e.g. `Bàn (3)`). Active tab uses `secondaryContainer` pill styling.
- **Right:** **`Đơn chờ (n)`**, staff display name, and **`Khóa máy`** (unchanged).
- A lost connection shows the full-bleed `PosNoticeBanner` directly below `PosTopBar` on both
  tabs. `OrientationGuard` and `LockScreen` preserve the current tab, active Session, and any
  open dialog (including a live VietQR code) underneath.

### 5.2 Floor view (`TablesScreen`)

Reads `GET /tables/overview` and `GET /sales/service-sessions`, refreshed automatically when
`GET /changes` signals `"tables"` or `"sales"`. No table administration controls are shown.

- **KPI strip** (`floorStats`): counts of **Trống**, **Đang ngồi**, **Tạm ngưng**, and
  **Công suất** (`occupied / total` percentage).
- **No-shift banner:** when no Sales Shift is open, shows a warning banner explaining that a
  shift must be opened on the web. The floor stays readable and occupied tables can still be
  entered; opening a new table session is disabled.
- **Unassigned dine-in strip (`UnassignedOrdersStrip`):** shown above the grid whenever one
  or more `ACTIVE` `DINE_IN` sessions hold zero tables, ordered oldest first (`#service_number ·
  X phút`). Tapping an item opens that Session on the `Bán hàng` tab.
- **Table grid** (`LazyVerticalGrid`, adaptive 3–5 columns for 960–1280dp+): each card derives
  its state via pure `tableCardState`:
  - `FREE` (`available && occupants.isEmpty()`): `"Trống"`, tappable when shift is open.
  - `OCCUPIED` (`occupants.isNotEmpty()`): `"Có khách"`, lists occupant `#service_number`s; if
    `!available`, shows a secondary `"Tạm ngưng"` marker while remaining enterable.
  - `UNAVAILABLE` (`!available && occupants.isEmpty()`): `"Tạm ngưng"`, dimmed, not tappable.
- **Tapping a table:**
  - `FREE` (shift open) → `OpenTableDialog`: tapped table preselected, other `FREE` tables
    toggleable for a multi-table party. Confirm posts `POST /sales/service-sessions/dine-in`
    with a single retryable `request_id` for the dialog's opening, opens the Session, and
    switches to `Bán hàng`.
  - `OCCUPIED` with 1 Session → opens that Session and switches to `Bán hàng`.
  - `OCCUPIED` with ≥ 2 Sessions → `SessionPickerDialog`: lists each occupant Session plus
    `"Mở phiên mới tại bàn này"` (enabled only when shift is open and table is `available`),
    which transitions into `OpenTableDialog` for that table.

### 5.3 Service mode switch and dine-in without a table

- At the top of the right-hand order panel sits a 2-segment switch: **`Tại chỗ | Mang về`**.
- **Locked rule (`canSwitchMode`):** switching is allowed only when `session == null`, or when
  the Session is `ACTIVE` with zero Checks and zero Orders. Once locked, the opposite segment
  is disabled.
- **When `session == null`:** switching updates an in-memory `preferredMode` (defaults to
  `TAKEAWAY`). Tapping the first menu item starts `POST /sales/service-sessions/takeaway` (for
  `TAKEAWAY`) or `POST /sales/service-sessions/dine-in` with `table_ids = []` (for `DINE_IN`).
  In idle `DINE_IN` mode, the header shows `"Chọn bàn"` so the cashier can open a seated
  Session before picking items.
- **When an uncommitted `session` exists:** switching calls
  `PUT /sales/service-sessions/{id}/service-mode` with a retryable `request_id`.
- **Action beside the switch:**
  - In Takeaway drafting: **`Hủy đơn`** (enabled when `canAbandon`; disabled with the hint
    `"Hoàn tiền cho khách trước khi hủy đơn"` when `holdsMoneyWithoutOrder`).
  - In Dine-in with an active Session: **`Đơn mới`** (calls `hold()` — leaves the Session
    active on the server and clears the right panel for the next customer).

### 5.4 Dine-in lifecycle on the Sales screen (`DineInPanel`)

Dine-in status is derived from the server projection by pure `deriveDineInStatus(session)`:
`draftItemCount`, `hasEditableDraft`, `hasUnsubmittedWork`, `openCheck`,
`hasMultipleOpenChecks`, `progress`, `canClose`, and `canOrder`.

- **Header (`DineInHeader`):**
  - Table button showing assigned table names joined by `", "` or `"Chưa có bàn"` → opens
    `ChangeTablesDialog`.
  - Subtitle `"#{serviceNumber} · Khách dùng tại chỗ"`.
  - **`Gộp bàn`** button → opens `MergeSessionDialog`.
- **Section 1 — `Lượt đang gọi`:**
  - Adding an item when `needsNewRound(session)` is true (`draft?.state != "EDITABLE"` and
    `!hasUnsubmittedWork`) automatically calls `POST /sales/service-sessions/{id}/draft`
    before `addItem`. On `NEW_ORDER_DRAFT_NOT_AVAILABLE`, re-reads the Session and retries
    `addItem` once.
  - While `!canOrder` (a committed round has not been submitted yet), the menu grid is
    disabled and the panel shows `"Gửi bếp lượt trước để gọi thêm"`.
  - When the editable draft has items, shows **`Hủy đơn`** (confirm `"Xóa các món đang soạn?"`
    → `POST /sales/service-sessions/{id}/draft/clear`, keeping the table and all sent rounds).
  - Shows draft subtotal and server estimate discounts/projected bill charge just as on the web.
- **Section 2 — `Đã gửi bếp`:**
  - Lists all `submitted` Charge Allocations across live Checks (quantity, name, price and
    applied discounts) plus preparation progress `done/total món xong`.
  - Lists unpaid `QUEUED` Preparation Units eligible under `selectCancellableQueuedUnits` (any
    `QUEUED` unit whose owning live Check(s) have `effective_received_vnd == 0` and
    `pending_refund_vnd == 0`) with a **`Hủy món`** action → opens `CancelUnitDialog`.
- **Alerts and recovery:**
  - `hasMultipleOpenChecks`: error banner matching the web (`"Phiên này có nhiều hóa đơn đang
    mở. Chức năng tách hóa đơn chưa hỗ trợ ở phiên bản này, vui lòng báo quản lý."`), `Thu tiền`
    hidden.
  - Failed send-to-bar after commit (`canWithdrawRound`: `isDineIn && sendError != null &&
    orders.isNotEmpty() && hasUnsubmittedWork`): shows the send error banner and
    **`Bỏ đợt chưa gửi bếp`** → opens `WithdrawRoundDialog`.
- **Financial summary:** live Checks' `base_charge_vnd`, discount lines, `charge_vnd`, and
  `Còn phải thu` (`sum(balance_vnd)`).
- **Action bar (`DineInActions`):** shows every applicable action; the first enabled in
  priority order `Gửi bếp → Thu tiền → Hoàn tất` gets primary styling:
  1. **`Gửi bếp`** (shown when `draftItemCount > 0 || hasUnsubmittedWork`): commits the draft
     if `draftItemCount > 0`, then submits to the bar, reusing `commitId` and `submitId` across
     retries. Commit validation failures (`COMMIT_FAILURE_CODES`) clear `commitId` and surface
     the reason so the cashier can fix the draft. If commit succeeds and submit fails, the next
     tap retries submit only. `NOTHING_TO_SUBMIT` counts as done.
  2. **`Thu tiền`** (shown when `openCheck != null && !hasMultipleOpenChecks`): disabled while
     `draftItemCount > 0` with helper text `"Gửi bếp hoặc xóa món đang soạn trước khi thu
     tiền"`. Opens `PaymentDialog` for `openCheck.balanceVnd` (collect only; never commits or
     submits).
  3. **`Hoàn tất`** (shown when `canClose`): calls `close`, opens `CompletedSaleDialog`
     (showing table names when present alongside service number and total). Dismissing
     `CompletedSaleDialog` returns to the `Bàn` tab if the closed Session held tables, or stays
     on `Bán hàng` with an empty panel otherwise.
  4. **`Hủy bàn` / `Hủy cả đơn`** (shown when `canAbandon(session)` — no Orders and no money):
     label is `"Hủy bàn"` when the Session holds tables and `"Hủy cả đơn"` when unassigned.
     Confirming calls `abandon(sessionId, "CUSTOMER_REQUEST")` and returns to `Bàn` (if it held
     tables) or clears the panel.
  5. **`Về sơ đồ bàn`** (always shown for dine-in): clears the active pointer (`hold()`) and
     switches to the `Bàn` tab.

### 5.5 Dine-in dialogs and `MERGED` follow

- **`ChangeTablesDialog` (`Chọn bàn` / `Đổi bàn`):**
  - Lists the Session's currently held tables (selected) plus every `available` table (showing
    other occupants' `#service_number`s, since table sharing is legal).
  - Requires at least 1 selected table (`selected.isNotEmpty()`).
  - Saves via `PUT /sales/service-sessions/{id}/tables` (or `POST /sales/service-sessions/dine-in`
    when opened from idle `DINE_IN` mode with `session == null`), holding one retryable
    `request_id` per opening. On `409`, resets the `request_id` and refreshes tables overview.
- **`MergeSessionDialog` (`Gộp bàn`):**
  - Lists every other `ACTIVE` `DINE_IN` Session from `SaleStore`'s active sessions list as
    `"{tableLabel} · {rounds} đợt · {openTotalVnd}"` (`mergeCandidates`).
  - Tapping a candidate reveals the guard line: `"Gộp {from} ({r1} đợt · {t1}) vào {into}
    ({r2} đợt · {t2})?"` and enables **`Xác nhận gộp`**.
  - Confirming calls `POST /sales/service-sessions/{id}/merge` with `{ into_service_session_id,
    request_id }`. On success, applies the returned survivor projection, updates
    `prefs.activeSessionId` to the survivor, refreshes sessions and tables, and closes the
    dialog. On error, keeps the dialog open and shows the Vietnamese error message.
- **Following a `MERGED` Session:**
  - When a refresh or a `409` reread sees the active Session with `state == "MERGED"` and a
    non-null `merged_into_service_session_id`, `SaleStore` updates `prefs.activeSessionId` to
    the survivor, tracks the absorbed table label/ids (`TableSnapshot` / `extendFollow`), and
    shows a dismissible one-shot info banner once the survivor loads:
    `"{fromLabel} đã gộp vào {intoLabel}"` (excluding the absorbed table ids from `intoLabel`
    so Bàn 4 merged into Bàn 3 reads `"Bàn 4 đã gộp vào Bàn 3"`, matching web `followNotice`).
  - If `addItem` encounters a `409` because another terminal just merged the active Session,
    `SaleStore` follows the survivor and retries the add once (matching web `survivor-retry`).
- **`WithdrawRoundDialog` (`Bỏ đợt chưa gửi bếp`):**
  - Shows a warning banner `"Đợt này đã thu tiền. Sau khi bỏ, cần hoàn tiền cho khách."` when
    `withdrawRoundIsPaid(session)` is true.
  - Radio list for `WITHDRAW_REASONS`: `SYSTEM_FAILURE` ("Lỗi gửi bếp", default),
    `CUSTOMER_REQUEST` ("Khách yêu cầu"), `CUSTOMER_LEFT` ("Khách đã rời đi"), `OTHER` ("Khác").
  - `OTHER` requires a trimmed non-blank note up to 500 Unicode code points (`canConfirmWithdraw`).
  - Calls `POST /sales/service-sessions/{id}/withdraw-round`; on success clears `sendError`
    and closes; on error keeps the dialog open so the note is not lost.
- **`CancelUnitDialog` (`Hủy món đã gửi bếp`):**
  - Displays the unit's `item_name` (and `size_name` if present).
  - Radio list for `CANCEL_UNIT_REASONS`: `CUSTOMER_REQUEST` ("Khách yêu cầu", default),
    `ORDER_ENTRY_ERROR` ("Lỗi nhập đơn"), `ITEM_UNAVAILABLE` ("Món không có sẵn"), `OTHER`
    ("Lý do khác", requires non-blank note up to 500 chars).
  - Calls `POST /preparation/units/cancel` with `kind = "CANCELLATION"`,
    `preparation_unit_ids = [unit.id]`, `reason`, `note`, then refreshes the active Session and
    sessions list.

### 5.6 Unified payment dialog & offline VietQR

- **Store Profile (`GET /store/profile`):** fetched on initial sign-in refresh, foreground /
  reconnect recovery, and lazily when opening `PaymentDialog` if `storeProfile == null` (since
  `store` does not emit a `/changes` topic) **[call]**.
- **Takeaway draft panel switch:** adds a 2-option toggle **`Tiền mặt | VietQR`** above
  `Lưu chờ / Thu tiền`, stored in memory (`preferredPaymentMethod`, default `CASH`), selecting
  the initial tab when `PaymentDialog` opens.
- **`PaymentDialog` (shared by Takeaway and Dine-in):**
  - Header: `"Thanh toán"`, subtitle `"{Đơn mang về | Tại chỗ} #{serviceNumber}"` (plus
    `" · Đã chốt đơn"` when committed).
  - Zero-bill takeaway drafts (`totalVnd == 0L`) keep Part 1's single confirmation flow without
    Cash/VietQR tabs.
  - Otherwise shows a 2-tab switch **`Tiền mặt | VietQR`** (disabled while `working` or
    `outcomeUnknown`).
  - **Cash tab:** preserves Part 1's 2-column landscape layout (summary + quick tenders left,
    `PosNumericKeypad` right).
  - **VietQR tab** driven by pure `buildPaymentQr(beneficiary, check, isCommitted)`:
    1. `Unconfigured` (`vietqr == null`): notice `"Chưa cấu hình VietQR"` with guidance to
       configure it on the web (*Quản lý → Thông tin Quán & VietQR*); confirm disabled.
    2. `NeedsCommit` (Takeaway draft not yet committed): explains that committing freezes the
       exact amount and generates the Transfer Reference; primary button
       **`"Chốt đơn & tạo mã QR"`** runs `commit` only (reusing `commitId`), then immediately
       transitions the dialog to `Ready` with the committed Check's authoritative `balanceVnd`
       and `transfer_reference`. (If commit returns a 0 đ settled Check with unsubmitted work,
       proceeds directly to submit and the zero-bill result screen.)
    3. `Ready` (committed Check with `balanceVnd > 0` and non-blank `transfer_reference`):
       - 2-column landscape layout inside the 820dp dialog:
         - **Left:** `VietQrCode` composable rendering `buildVietQrPayload(...)` via
           `io.nayuki:qrcodegen` (`Ecc.MEDIUM`) on Compose `Canvas` (optical black modules on a
           pure white surface with 4-module quiet zone, independent of Light/Dark theme).
         - **Right:** **Tổng cộng**, `bankShortName`, `accountNumber` (monospace),
           `accountName`, and a prominent **Nội dung chuyển khoản** card showing
           `transfer_reference` in large `JetBrainsMono` plus the table label (or `"Đơn #..."`).
       - **1-second confirm guard (`QR_CONFIRM_GUARD_MS = 1000L`):** keyed by `qr.payload`
         (restarts whenever the QR payload changes). Keeps **`"Đã nhận tiền"`** disabled for
         1 second after the QR appears so a double-tap cannot falsely attest receipt.
       - Tapping **`"Đã nhận tiền"`** calls `POST /sales/checks/{checkId}/payments/manual-qr`
         with `applied_amount_vnd = balanceVnd`, `receipt_observed_in_bank_app = true`, and the
         method-scoped `payRequestId`.
- **Takeaway vs Dine-in checkout semantics:**
  - **Takeaway:**
    - Cash: `commit` (if drafting) → verify committed balance matches displayed total →
      `payCash` → `submit` → Paid screen (change due + submit status + `"Gửi bếp lại"` on
      submit error + `"Khách tiếp theo"`).
    - VietQR: `"Chốt đơn & tạo mã QR"` (`commit`) → 1s guard → `"Đã nhận tiền"` (`payManualQr`)
      → `submit` → Paid screen (`"Đã nhận chuyển khoản"` + paid amount + submit status +
      `"Gửi bếp lại"` on submit error + `"Khách tiếp theo"`).
  - **Dine-in:**
    - Opens only on an existing `openCheck` (`isCommitted = true`). Never calls `commit` and
      never calls `submit`.
    - Captures `PaymentSnapshot(checkId, balanceVnd)` on open and renders the total and QR
      from `withSnapshotAmount(openCheck, snapshot.balanceVnd)` so background refreshes never
      silently redraw the QR under a customer mid-scan. On confirm, `isPaymentSnapshotStale`
      compares the snapshot against the live `openCheck`: if the Check changed or its balance
      drifted, confirmation is refused, entered cash is cleared, the snapshot/QR updates to
      the live Check (restarting the 1s QR guard), and the dialog displays `"Số tiền cần thu
      đã thay đổi, vui lòng thử lại."`.
    - Paid screen shows `"Đã thu tiền"` + change due (Cash) or `"Đã nhận chuyển khoản"` +
      applied amount (VietQR), omits submit status, and offers **`"Xong"`** to close the dialog
      and stay on the dine-in Session.
- **Per-method `request_id` safety:**
  - `payRequestId` is scoped to `(checkId, paymentMethod, payload)`. Switching tabs from Cash
    to VietQR (or back) mints a fresh `request_id` (`nextPayRequestId`) so the server never
    rejects the second method with `REQUEST_CONFLICT`.
  - Retrying the **same** method after `outcomeUnknown` (network drop/timeout) reuses the exact
    `request_id` and payload. If a background reread shows the Check is already `SETTLED` with a
    Payment, the controller recovers straight to the Paid screen (and runs `submit` if
    takeaway).

### 5.7 Pending orders (`PendingOrdersSheet`)

- Drops Part 1's `TAKEAWAY`-only filter; lists both takeaway and dine-in `ACTIVE` Sessions.
- Dine-in phase derives from `dineInPhase(deriveDineInStatus(session))` and sorts into the same
  buckets as takeaway (`READY_TO_CLOSE` → `AWAITING_SUBMIT` → others by age).
- Dine-in rows show `sessionTableLabel(session)` (table names or `"Chưa có bàn"`) where
  takeaway rows show `"Mang về"`.
- Tapping any row closes the sheet, opens that Session, and switches to the `Bán hàng` tab.

### 5.8 Live updates

- `SaleStore.refresh(topics)` handles `"tables"` alongside `"sales"`, `"preparation"`,
  `"shift"`, and `"catalog"`:
  - `"tables"` or `"sales"` refreshes `GET /tables/overview`.
  - `"sales"` or `"preparation"` refreshes `GET /sales/service-sessions` and the active Session.
  - Full refreshes (`ALL_TOPICS`, sign-in, reconnect recovery) also refresh `GET /store/profile`.

## 6. Correctness & Architecture

### 6.1 New API surface (zero server changes)

Extend `PosApi` and `PosApiClient` with:

| Method | Endpoint | Purpose |
| --- | --- | --- |
| `tablesOverview()` | `GET /tables/overview` | Floor table list + occupants |
| `storeProfile()` | `GET /store/profile` | Store profile & VietQR beneficiary |
| `startDineIn(tableIds, requestId)` | `POST /sales/service-sessions/dine-in` | Open dine-in Session (0 or more tables) |
| `setSessionTables(sessionId, tableIds, requestId)` | `PUT /sales/service-sessions/{id}/tables` | Assign or change tables |
| `setServiceMode(sessionId, serviceMode, requestId)` | `PUT /sales/service-sessions/{id}/service-mode` | Switch uncommitted mode |
| `startNewDraft(sessionId, requestId)` | `POST /sales/service-sessions/{id}/draft` | Open next dine-in round |
| `clearDraft(sessionId, requestId)` | `POST /sales/service-sessions/{id}/draft/clear` | Empty editable draft |
| `withdrawRound(sessionId, reason, note, requestId)` | `POST /sales/service-sessions/{id}/withdraw-round` | Withdraw stuck unsubmitted round |
| `mergeSessions(absorbedId, intoId, requestId)` | `POST /sales/service-sessions/{id}/merge` | Merge two dine-in Sessions |
| `payManualQr(checkId, appliedVnd, requestId)` | `POST /sales/checks/{id}/payments/manual-qr` | Record Manual QR Payment (`receipt_observed_in_bank_app = true`) |
| `cancelPreparationUnit(unitId, reason, note, requestId)` | `POST /preparation/units/cancel` | Cancel 1 `QUEUED` unit (`kind = "CANCELLATION"`) |

`abandon(sessionId, reason, requestId)` is widened to take `reason: String` (`"CUSTOMER_REQUEST"`
for takeaway drafting and dine-in `Hủy bàn`, `"CUSTOMER_LEFT"` for takeaway committed-unpaid).

### 6.2 `ApiModels.kt` additions

- New DTOs: `TableOverviewRow`, `TableOccupant`, `StoreProfile`, `VietQrBeneficiary`.
- Existing DTOs extended to match Go `apps/server/internal/sales/dto.go`:
  - `Allocation`: `committedItemId` (`committed_item_id`).
  - `PreparationUnit`: `orderItemId` (`order_item_id`).
  - `Payment`: `void` (`PaymentVoid?`), `transactionReference` (`transaction_reference`).
  - `Refund`: `completion` (`RefundCompletion?`).
  - `Check`: `discounts` (`List<CheckDiscount>`), `chargeAdjustments` (`List<ChargeAdjustment>`).
  - `CompletedSale`: `tableNames` (`table_names`).

### 6.3 Package layout

- `core/network/`: `PosApi`, `PosApiClient`, `ApiModels`.
- `core/error/ErrorMessages.kt`: add Vietnamese messages matching `apps/web/src/lib/error-messages.ts`
  for all table, dine-in, service-mode, merge, withdraw-round, manual-QR, and unit-cancel codes.
- `feature/sales/`:
  - `SaleStore.kt`: unified server projections (`tables`, `storeProfile`, `sessions`, active
    `session`), `preferredMode`, `preferredPaymentMethod`, `followNotice`, `ensureDraft()`,
    `MERGED` pointer follow, `survivor-retry` on 409 add, `TOPIC_TABLES` refresh.
  - `rules/`: `DineIn.kt`, `DineInIds.kt`, `SessionActions.kt`, `WithdrawRound.kt`,
    `CancelUnit.kt`, updated `PendingOrders.kt` and `CheckoutIds.kt`.
- `feature/tables/`: `rules/Floor.kt`, `rules/Unassigned.kt`, `ui/TablesScreen.kt`,
  `ui/TableCard.kt`, `ui/OpenTableDialog.kt`, `ui/SessionPickerDialog.kt`.
- `feature/dinein/`: `DineInController.kt`, `ui/DineInHeader.kt`, `ui/DineInPanel.kt`,
  `ui/ChangeTablesDialog.kt`, `ui/MergeSessionDialog.kt`, `ui/WithdrawRoundDialog.kt`,
  `ui/CancelUnitDialog.kt`.
- `feature/vietqr/`: `VietQr.kt`, `PaymentQr.kt`, `QrConfirm.kt`, `VietQrCode.kt`.
- `feature/checkout/`: updated `CheckoutController.kt` and `PaymentDialog.kt`.
- `ui/components/PosTopBar.kt` and `ui/theme/PosColors.kt` (optical QR foreground/background
  tokens).

### 6.4 Concurrency, staleness, and dialog binding

- Every mutation across floor, dine-in, and checkout goes through `SaleStore.command()`,
  guaranteeing single-command serialization and refresh staleness protection (`commandVersion`,
  `epoch`).
- Action dialogs (`ChangeTablesDialog`, `MergeSessionDialog`, `WithdrawRoundDialog`,
  `CancelUnitDialog`, cancel confirmation) bind to the `sessionId` they were opened on; if the
  active Session changes (e.g. merged or closed by another terminal), stale dialogs dismiss
  automatically so confirmation can never target a different Session.
- `SaleStore.isSessionGone()` permits both `TAKEAWAY` and `DINE_IN` active sessions, and
  routes `MERGED` to the follow handler rather than dropping to empty.

## 7. Low-RAM Rules

- `VietQrCode` draws modules directly on Compose `Canvas` from `QrCode.getModule(x, y)` — zero
  offscreen `Bitmap` allocation.
- `TablesScreen` uses `LazyVerticalGrid` with stable `table.id` keys; `DineInPanel` uses lazy
  or compact bounded lists with stable keys.
- No extra polling timers are introduced: all live updates ride on the existing foreground
  `GET /changes` long-poll loop.

## 8. Testing and Acceptance

### 8.1 Automated JVM unit tests (`task android:test`)

- **Pure rules:**
  - `DineInTest`: `deriveDineInStatus`, `dineInPhase`, `planSendToBar`, `canCollect`,
    `needsNewRound`, `canSwitchMode`, `sessionTableLabel`, `sessionName`, `paymentTableLabel`.
  - `DineInIdsTest`: commit/submit/pay `request_id` preservation, draft failure reset,
    per-Check and per-method `payId` transitions, session change reset.
  - `SessionActionsTest`: `canAbandon`, `holdsMoneyWithoutOrder`, `cancelActionFor`,
    `canWithdrawRound`, `withdrawRoundIsPaid`, `selectCancellableQueuedUnits`,
    `mergeCandidates`, `mergeConfirmLine`, `nextSessionPointer`, `extendFollow`, `followNotice`.
  - `WithdrawRoundTest` and `CancelUnitTest`: reason validation and 500-code-point note caps.
  - `FloorTest` and `UnassignedTest`: `tableCardState`, `floorStats`, `toggleSelection`,
    `unassignedOrders` ordering and age calculation.
  - `PendingOrdersTest`: mixed takeaway + dine-in rows, labels, totals, and sorting.
  - `VietQrTest`: CRC-16/CCITT-FALSE known vectors, exact EMVCo/NAPAS payload bytes matching
    `apps/web/src/lib/vietqr.test.ts`, positive integer guard.
  - `PaymentQrTest` and `QrConfirmTest`: unconfigured / needs-commit / ready states,
    `withSnapshotAmount`, 1s guard decision table.
- **Stores, controllers, and API:**
  - `PosApiClientTest`: fake HTTP server tests for all 11 new endpoints, request payloads,
    `receipt_observed_in_bank_app = true`, and error code mapping.
  - `SaleStoreTest`: `"tables"` topic refresh, `storeProfile` refresh, mode switching,
    `ensureDraft` + `NEW_ORDER_DRAFT_NOT_AVAILABLE` retry, `MERGED` pointer follow +
    `followNotice`, 409 `survivor-retry`.
  - `DineInControllerTest`: send-to-bar commit→submit with preserved ids, commit draft failure,
    submit-only retry, `NOTHING_TO_SUBMIT`, clear draft, abandon table, change tables, merge,
    withdraw round, cancel `QUEUED` unit.
  - `CheckoutControllerTest`: all 4 combinations (Takeaway/Dine-in × Cash/VietQR), takeaway
    `"Chốt đơn & tạo mã QR"` → `"Đã nhận tiền"` → submit, dine-in never commits/submits,
    switching Cash ↔ VietQR mints new `payRequestId`, `outcomeUnknown` retry with preserved id,
    settled-Check recovery, balance drift reset.

### 8.2 Build & lint gates

- `task android:test` passes with 0 failures.
- `task android:lint` passes with 0 errors.
- `task android:release` passes with R8 minification and resource shrinking enabled.

### 8.3 Manual acceptance on real seeded server (release build)

Run on a 2 GB RAM emulator (plus API 24 and API 37 smoke checks):

1. **Floor & full dine-in lifecycle:** open a multi-table Session (Bàn 1 + Bàn 2) → add drinks
   → `Gửi bếp` → add round 2 (`Thu tiền` disabled until sent) → `Gửi bếp` → `Đổi bàn` to Bàn 5
   → open a second Session at Bàn 5 from `SessionPickerDialog` → `Gộp bàn` into one Session →
   cancel 1 `QUEUED` drink → collect via **VietQR** (scan the rendered QR with a real banking
   app to verify exact amount, beneficiary name, and Transfer Reference) → fulfill remaining
   units on KDS → `Hoàn tất` and return to floor.
2. **Dine-in without table & mode switch:** toggle `Tại chỗ` on an empty panel, add a drink
   (opens unassigned dine-in), switch back to `Mang về` before commit and back to `Tại chỗ`,
   leave it, reopen from `UnassignedOrdersStrip` on `Bàn`, assign a table via `Chọn bàn`.
3. **Takeaway VietQR:** choose `VietQR` on the draft panel → `Thu tiền` → `"Chốt đơn & tạo mã
   QR"` → verify `"Đã nhận tiền"` stays disabled for ~1 second → confirm → verify automatic
   submit and `"Đã nhận chuyển khoản"` result screen.
4. **Lost response on Manual QR:** drop the connection mid-`payManualQr`, restore network, tap
   retry, and verify the server recorded exactly one Payment with the same `request_id`.
5. **Stuck round recovery:** trigger a failed submit on a dine-in round after an earlier Order,
   verify `Bỏ đợt chưa gửi bếp` withdraws the round and lets the Session order again and close.
6. **Orientation, lock, and memory:** rotate to portrait while a VietQR code is displayed (and
   lock/unlock mid-dine-in) verifying state stays intact; verify PSS memory stays under 250 MB
   after 15 minutes of mixed takeaway/dine-in use.

## 9. Left to the Builder

- Exact composable decomposition and internal helper naming within the packages in §6.3.
- Exact spacing, card elevation, and M3 component variants within `OpenPosTheme` and
  `ui/components/` primitives.
- Updating `apps/android/AGENTS.md` and `ROADMAP.md` alongside the implementation.
