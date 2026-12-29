# Android POS, part 3: Sales Shift management (open, cash movements, blind reconciliation, close)

Date: 2026-12-28
Status: proposed (awaiting owner review)
Predecessor: [`2026-12-28-android-pos-part-2-dine-in-vietqr-design.md`](2026-12-28-android-pos-part-2-dine-in-vietqr-design.md)
Web & backend references:
- [`2026-09-13-shift-slice-design.md`](2026-09-13-shift-slice-design.md)
- [`2026-09-18-shift-closure-reconciliation-design.md`](2026-09-18-shift-closure-reconciliation-design.md)

Items marked **[call]** were decided by the author during design rather than stated upfront.
Everything else was stated or confirmed by the owner during brainstorming.

## 1. Intent

Parts 1 and 2 delivered daily takeaway and dine-in service on the Android tablet, but cashiers
still had to walk to the web app to open a Sales Shift, record mid-shift cash movements, or
close and reconcile the drawer at end of shift. Part 3 completes the self-sufficient daily
cashier lifecycle on Android:

1. **Open Shift:** count or enter the Opening Float and open a Sales Shift directly from the
   tablet.
2. **In-Shift Cash Movements:** record Manager-approved Pay In (*Nộp quỹ*) and Pay Out
   (*Rút quỹ*) movements while preserving the blind-count boundary.
3. **Blind Reconciliation & Close:** transition an open shift into `CLOSING` with a blind
   initial cash count, inspect the frozen 3-dimension reconciliation preview (`CASH`,
   `MANUAL_QR_RECEIVED`, `MANUAL_QR_REFUNDED`), record cash recounts and Manual QR bank-app
   observations, close exact or with Manager-approved discrepancy reasons, and review a
   read-only handover summary dialog.

All Android development stays on the `Mirai3103/android-app` branch until the Android client
parts are finished and ready to merge to `master`.

## 2. Scope

### Goals of part 3

- A cashier can run the complete Sales Shift lifecycle (open, pay in/out with Manager PIN
  approval, blind cash count, recount, Manual QR observation, exact or discrepant close, and
  handover review) directly on the Android tablet.
- Zero changes to the Go Core POS server: all six Sales Shift mutation endpoints,
  `GET /shifts/current`, and the `"shift"` `/changes` topic already ship on `apps/server`.
- Zero new third-party dependencies.

### Non-goals of part 3

- **Handover slip printing** (`PrintHandoverButton`) — deferred to Part 4 (Peripherals).
- **Closed shift history browsing** (`GET /shifts`, `GET /shifts/{id}` requiring
  `audit.inspect`) — stays permanently on the web admin/reports app.
- **Cash drawer kick** on open/movement/close — deferred to Part 4 (Peripherals).
- **Post-shift corrections or Manager-only audit inspection** — stays on the web app.

### Anti-goals

- Revealing the Opening Float, Expected Cash, Cash Movement totals, or revenue while a Shift
  is `OPEN` (violating the blind-count boundary).
- Storing, logging, or including a Manager's PIN in an idempotency key or fingerprint.
- Triggering a false cashier sign-out/session-refresh hook when a Manager mistypes their
  approval PIN (`403 MANAGER_APPROVAL_UNAVAILABLE`).
- Growing `SaleStore` (already > 1,100 lines) with unrelated shift reconciliation state, or
  duplicating `GET /shifts/current` requests across two stores.

## 3. Constraints

- `apps/android/AGENTS.md` remains binding: Kotlin, Compose + Material 3 Expressive only,
  `minSdk 24`, `targetSdk 37`, no Google Play Services, no reflection DI, ≥ 48dp touch targets,
  Vietnamese copy in `res/values/strings.xml`, offline bundled fonts (`BeVietnamPro` +
  `JetBrainsMono`), theme strictly via `MaterialTheme` / `PosTheme` tokens.
- **No new dependencies.** Reuse `PosDialog`, `PosNumericKeypad`, `PosNoticeBanner`,
  `PosChoiceTile`, `PinPad`, and `PosTheme` primitives.
- **Testing policy (`apps/android/AGENTS.md`):** JVM unit tests only (`:app:testDebugUnitTest`).
  No instrumented/Compose UI tests or automated E2E runners; UI and hardware checks are
  verified manually on an emulator/device.
- **No server change.** Every command and read uses existing `/api/v1/shifts/*` endpoints.

## 4. Approaches Considered

- **Approach A (chosen): Dedicated `ShiftStore` inside `feature/shift`, single owner of
  `CurrentShift` and all shift commands, syncing `shiftOpen` to `SaleStore`.**
  - `ShiftStore` owns `ShiftState` (`shift: CurrentShift?`, `loaded`, `loadError`, `busy`,
    `lastClosedShift`, `closedBannerVisible`) and executes all 6 shift commands with serialized
    execution and staleness protection.
  - Whenever `ShiftStore` refreshes or mutates the shift, it invokes `onShiftChanged(shift)`
    wired in `AppContainer` to `saleStore.applyShift(shift)`, updating `SaleStore.shiftOpen`
    synchronously in memory without duplicate `GET /shifts/current` calls.
  - Keeps `SaleStore` focused on sales/floor projections and keeps `ShiftStore` small,
    cohesive, and independently unit-testable.
- **Approach B (rejected): Store `CurrentShift` inside `SaleStore` and add a thin
  `ShiftController` running through `SaleStore.command()`.**
  - Bloats `SaleStore` further past 1,200 lines and couples shift reconciliation errors,
    closed-shift summary state, and shift commands to unrelated sales refreshes.
- **Approach C (rejected): Local state inside `ShiftScreen`, fetched on tab entry.**
  - Flashes loading on tab switches, cannot drive a live Shift status indicator on `PosTopBar`,
    and leaves `SalesScreen` / `TablesScreen` out of sync until the next `/changes` poll.

## 5. Behaviour

### 5.1 Top navigation, shift status cue, and no-shift banners

- **`PosTab` expands to three tabs:** `SALES` (**`Bán hàng`**), `TABLES` (**`Bàn`**), and
  `SHIFT` (**`Ca làm việc`**) in `PosTopBar`.
- **Shift status cue on the `Ca làm việc` tab pill [call]:**
  - When `shiftStore.state.loaded`:
    - `shift == null` → shows `"Ca làm việc · Chưa mở"` so a cashier immediately sees why
      selling is disabled.
    - `shift.state == "CLOSING"` → shows `"Ca làm việc · Kết ca"`.
    - `shift.state == "OPEN"` (or not yet loaded) → clean `"Ca làm việc"` label (no visual
      noise during normal service).
- **Updated banners on `SalesScreen` and `TablesScreen`:**
  - Replace the Part 1/2 copy (*"mở ca trên trang web quản trị"*) with direct Android actions:
    - When `shift == null`: *"Chưa có ca bán hàng mở"* + button **`Mở ca làm việc`** that
      switches `activeTab` to `PosTab.SHIFT`.
    - When `shift?.state == "CLOSING"`: *"Ca đang đối soát kết ca. Hoàn tất kết ca để mở ca
      mới."* + button **`Đi tới Ca làm việc`** that switches `activeTab` to `PosTab.SHIFT`.

### 5.2 Auth roles and `FLAG_SECURE`

- `AuthState.Active` and `AuthState.Locked` in `SessionManager` carry
  `roles: List<String> = emptyList()` populated from `SignInResult.staff.roles` and
  `AuthSession.roles`.
- `ManagerApprovalDialog` pre-fills the Manager login code with the signed-in user's
  `loginCode` when `"MANAGER" in roles`, while keeping the field editable so another Manager
  can step in to approve **[call]**.
- `SecureWindowEffect` (`WindowManager.LayoutParams.FLAG_SECURE`) is active whenever
  `SignInScreen`, `LockScreen`, **or `ManagerApprovalDialog`** is visible, preventing
  screenshots/screen recording while a Manager enters their PIN.

### 5.3 `ShiftScreen` state router

`ShiftScreen` renders strictly from `ShiftState` (driven by `ShiftStore`):

1. **Initial loading (`!loaded && loadError == null`):** centered progress indicator and
   `"Đang tải thông tin ca làm việc…"`.
2. **Initial load error (`!loaded && loadError != null`):** error notice (`loadError`) +
   **`Thử lại`** button calling `shiftStore.refresh()`.
3. **Closed-shift success banner:** when `closedBannerVisible && shift == null`, shows a
   `PosNoticeBanner` (`PosNoticeTone.Success`) at the top: `"Ca làm việc đã đóng thành công"`,
   with a **`Xem lại biên bản`** button (re-opens `ClosedShiftSummaryDialog` for
   `lastClosedShift`) and a dismiss button.
4. **No active shift (`shift == null`):** `NoActiveShiftView` explaining the blind-count
   boundary and offering the primary button **`Mở ca làm việc`** → opens `OpenShiftDialog`.
5. **Active open shift (`shift.state == "OPEN"`):** `OpenShiftView` with two clear landscape
   cards:
   - **Shift status card:** success badge `"Ca đang hoạt động"`, short shift id (first 8
     chars in `JetBrainsMono`), opener display name, opened timestamp (`HH:mm dd/MM` in local
     time), and three ≥ 48dp action buttons: **`Nộp quỹ`** (`PAY_IN`), **`Rút quỹ`**
     (`PAY_OUT`), and primary **`Kiểm tiền & Kết ca`**.
   - **Blind-count boundary card:** explains that opening float, expected cash, and revenue
     stay hidden until blind reconciliation starts.
6. **Closing reconciliation (`shift.state == "CLOSING"` and `shift.reconciliation != null`):**
   `ClosingReconciliationView`:
   - **Header card:** warning badge `"Đang đối soát kết ca"`, short shift id, reconciliation
     start time & starter display name, and primary button:
     - When `reconciliation.preview.canClose` is true: **`Kết ca chính xác (Khớp 100%)`**
       (primary styling).
     - Otherwise: **`Kết ca có chênh lệch`** (warning/tonal emphasis) — still tappable so the
       cashier can enter discrepancy reasons or inspect the exact missing-step notice inside
       `CloseShiftDialog`.
   - **Frozen snapshot metrics row (4 cards, `JetBrainsMono`):**
     - **Tiền đầu ca** (`openingFloatVnd`)
     - **Nộp thêm** (`+payInVnd`, success color)
     - **Rút chi** (`-payOutVnd`, error color)
     - **Thu VietQR hệ thống** (`expectedManualQrReceivedVnd`)
   - **3-dimension comparison card (`Bảng đối soát 3 chiều`):**
     - Header actions: **`Đếm lại tiền mặt`** (opens `CashCountDialog` in recount mode) and
       **`Cập nhật QR`** (opens `QrObservationDialog`), plus subtle attempt count badges
       (`Đếm tiền: N lần · Đối soát QR: M lần`) **[call]**.
     - Three rows matching `preview.dimensions`:
       - `CASH` → **Tiền mặt**
       - `MANUAL_QR_RECEIVED` → **VietQR Đã Nhận**
       - `MANUAL_QR_REFUNDED` → **VietQR Hoàn Tiền**
     - Each row displays `Kỳ vọng`, `Thực tế` (or `"Chưa ghi nhận"` when `observedVnd == null`),
       signed `Chênh lệch` (`+` / `-` in `JetBrainsMono`), status badge (**`Khớp`**, **`Lệch`**,
       or **`Chưa kiểm`**), and an inline hint `"Cần kiểm lại lần 2"` whenever
       `recheckRequired == true`.

### 5.4 Reusable cash entry (`CashAmountEditor` & `DenominationGrid`)

Shared across `OpenShiftDialog`, `CashCountDialog` (initial blind count), and `CashCountDialog`
(recount):

- **Mode toggle:** 2-segment toggle **`Bảng kê mệnh giá | Nhập trực tiếp`**.
  - Default mode:
    - `OpenShiftDialog`: **`Nhập trực tiếp`** (with quick presets `0 đ`, `500k`, `1.000k`,
      `2.000k` and `PosNumericKeypad`), switchable to **`Bảng kê mệnh giá`**.
    - `CashCountDialog` (initial blind count & recount): **`Bảng kê mệnh giá`**, switchable to
      **`Nhập trực tiếp`** (`PosNumericKeypad`) when the cashier has already counted manually.
- **Denomination grid (`DenominationGrid`):** lists all 9 Vietnamese banknotes in descending
  order (`500.000`, `200.000`, `100.000`, `50.000`, `20.000`, `10.000`, `5.000`, `2.000`,
  `1.000` đ) in a 2-column landscape layout (5 large notes left, 4 small notes right) with
  ≥ 48dp `−` / quantity / `+` controls, a quick `"Xóa trắng"` reset button, and per-row
  `JetBrainsMono` subtotals.
- **Bounds:** enforces `0 .. 2_147_483_647L` (`MAX_SHIFT_AMOUNT_VND`, matching Go
  `shift.MaxAmountVND`). Zero is valid for opening float and cash counts.
- **Total bar:** prominently displays the active mode's computed total in `JetBrainsMono`
  before confirmation.

### 5.5 Shift dialogs

Every shift dialog binds to the `shiftId` (or `null` for `OpenShiftDialog`) it was opened on.
If the shift's id or state changes underneath (for example, another terminal started
reconciliation or closed the shift), stale dialogs dismiss automatically so confirmation can
never target the wrong shift state.

1. **`OpenShiftDialog`:**
   - Uses `CashAmountEditor` (default direct input initialized to `0 đ`, editable via
     `PosNumericKeypad` or quick presets `0 đ`, `500k`, `1.000k`, `2.000k`).
   - Confirm calls `shiftStore.openShift(amountVnd, requestId)`.
2. **`CashMovementDialog`:**
   - 2-segment toggle **`Nộp tiền` (`PAY_IN`) | `Rút tiền` (`PAY_OUT`)**, initialized from the
     tapped button.
   - Amount input driven by `PosNumericKeypad` (landscape 2-column layout: form left, keypad
     right) + quick buttons `50k`, `100k`, `200k`, `500k`; requires `1 .. 2_147_483_647L`.
   - Reason selector (`PosChoiceTile` radio list):
     - `ADD_CHANGE_FUND` — *"Bổ sung tiền thối lẻ"*
     - `REMOVE_EXCESS_FLOAT` — *"Rút bớt tiền mặt dư thừa"*
     - `SAFE_DROP` — *"Chuyển tiền vào két an toàn"*
     - `OTHER` — *"Lý do khác (bắt buộc ghi chú)"*
   - Note text field: required when `reason == OTHER`, optional otherwise, trimmed max 500
     Unicode code points (`String.codePointCount`).
   - Tapping **`Yêu cầu Quản lý duyệt`** validates locally, then opens `ManagerApprovalDialog`.
     On approval submit, calls `shiftStore.recordCashMovement(...)`. On success, closes both
     dialogs and shows a short confirmation notice (`"Đã ghi nhận nộp quỹ"` /
     `"Đã ghi nhận rút quỹ"`). On `MANAGER_APPROVAL_UNAVAILABLE`, `ManagerApprovalDialog` stays
     open, clears PIN dots, and displays the error inline for immediate retry; on any other
     business/network error, `ManagerApprovalDialog` dismisses and surfaces the error inline on
     `CashMovementDialog` while keeping all form inputs intact.
3. **`CashCountDialog` (Start Reconciliation & Recount):**
   - Two modes sharing one UI:
     - `START_RECONCILIATION`: title `"Bắt đầu kiểm tiền đối soát"`, calls
       `POST /shifts/{id}/reconciliation`. On blocker errors (`SHIFT_ACTIVE_SERVICE_SESSION`,
       `SHIFT_UNSETTLED_CHECK`, `SHIFT_PENDING_REFUND`, `SHIFT_AWAITING_SUBMISSION`,
       `SHIFT_UNRESOLVED_CORRECTION`), displays the Vietnamese blocker message inline so the
       cashier knows what to finish on `Bán hàng` / `Bàn`.
     - `RECOUNT`: title `"Đếm lại tiền mặt"`, calls
       `POST /shifts/{id}/reconciliation/cash-counts`.
   - Uses `CashAmountEditor` (default denomination grid).
4. **`QrObservationDialog`:**
   - 2-column landscape layout:
     - **Left:** two selectable amount cards — **Tổng tiền VietQR đã nhận (VND)** and
       **Tổng tiền VietQR đã hoàn trả (VND)** — pre-populated once on open from the latest QR
       observation (or `0 đ` if none yet) so background refreshes never clobber typed digits.
     - **Right:** shared `PosNumericKeypad` editing the currently selected card (no soft
       keyboard popup covering the tablet screen) **[call]**.
   - Both fields accept `0 .. 2_147_483_647L` (explicit zero is valid).
   - Confirm calls `shiftStore.recordQrObservation(receivedVnd, refundedVnd, requestId)`.
5. **`CloseShiftDialog`:**
   - Evaluates readiness via pure `evaluateCloseReadiness(reconciliation)`:
     - `missingCashCount`: `cashCounts.isEmpty()`
     - `missingQrObservation`: `qrObservations.isEmpty()`
     - `needsCashRecount`: `CASH` has nonzero difference and
       `(cashCounts.size < 2 || latestCashCount.sequence < 2 || cashDim.recheckRequired)`
     - `needsQrRecheck`: either QR dimension has nonzero difference and
       `(qrObservations.size < 2 || latestQr.sequence < 2 || qrDim.recheckRequired)`
   - Displays blocking warning banners and disables the confirm button whenever any of the four
     conditions above is true.
   - **Exact close (`nonZeroDimensions.isEmpty()`):** shows green confirmation card
     (*"Số liệu khớp 100%"*) and primary button **`Kết ca ngay`** → calls
     `shiftStore.closeShift(finalCashCountId, finalQrObservationId, emptyList(), null, null, requestId)`.
   - **Discrepant close (`nonZeroDimensions.isNotEmpty()`):**
     - Lists each nonzero dimension with its signed difference and a reason selector restricted
       by `allowedReasonsForDimension(dimension)`:
       - `CASH`: `CASH_COUNT_DIFFERENCE` (default), `UNEXPLAINED`, `OTHER`.
       - `MANUAL_QR_RECEIVED` / `MANUAL_QR_REFUNDED`: `QR_OBSERVATION_DIFFERENCE` (default),
         `UNEXPLAINED`, `OTHER`.
     - When a dimension's reason is `OTHER`, shows a required note field (trimmed 1..500 code
       points); for all other reasons, hides the note field and sends `note = null` (matching
       server `ValidateDiscrepancyReason` which forbids notes on non-`OTHER` reasons).
     - Tapping **`Yêu cầu Quản lý duyệt đóng ca`** validates locally, opens
       `ManagerApprovalDialog`, then calls `shiftStore.closeShift(...)` with the approval
       credentials.
   - If the server returns `409 SHIFT_RECONCILIATION_STALE`, `ShiftStore` refreshes
     `GET /shifts/current` automatically and surfaces the error message so the cashier sees the
     updated latest counts before confirming again.
   - On close success: closes `CloseShiftDialog`, stores `lastClosedShift = detail` with
     `closedBannerVisible = true`, and opens `ClosedShiftSummaryDialog`.
6. **`ManagerApprovalDialog`:**
   - 2-column landscape layout matching `SignInScreen`:
     - **Left:** title & action description, **Mã đăng nhập Quản lý** text field (uppercase,
       pre-filled if current staff holds `"MANAGER"`), masked PIN dot indicator (4–8 digits),
       and inline error notice.
     - **Right:** touch `PinPad` (`0–9`, clear, backspace, confirm).
   - Enables `FLAG_SECURE` while open. Never persists or logs the entered PIN.
   - Calls the supplied `suspend (approverLoginCode: String, managerPin: String) -> ApprovalOutcome`
     callback directly inside the dialog while showing busy state: on `MANAGER_APPROVAL_UNAVAILABLE`,
     keeps `ManagerApprovalDialog` open, clears the PIN dots, and shows the Vietnamese error inline
     for immediate retry; on any other failure, dismisses `ManagerApprovalDialog` and lets the
     parent dialog (`CashMovementDialog` / `CloseShiftDialog`) display the error without losing
     form inputs **[call]**.
7. **`ClosedShiftSummaryDialog`:**
   - Read-only modal presented immediately after `POST /shifts/{id}/close` succeeds (and
     re-openable from the success banner while still on the same signed-in session).
   - Shows shift id (8 chars), opened/closed times, **Người mở ca**, **Người đóng ca**,
     **Người duyệt** (when discrepant), **Tiền đầu ca**, a 3-row summary table
     (`Tiền mặt`, `VietQR Đã Nhận`, `VietQR Hoàn Tiền` with `Kỳ vọng`, `Thực tế`, `Chênh lệch`),
     discrepancy reason rows when `hasDiscrepancy == true`, and a single **`Hoàn tất`** button.

### 5.6 Live updates

- `OpenPosApp`'s existing single `runChangeLoop` handles `"shift"`:
  - On initial sign-in / foreground reconnect (`ALL_TOPICS`): launches both
    `saleStore.refresh(NON_SHIFT_TOPICS)` and `shiftStore.refresh()`.
  - On `onTopics(topics)`: if `"shift" in topics`, calls `shiftStore.refresh()` alongside
    `saleStore.refresh(topics - "shift")`.
  - `ShiftStore` pushes every refreshed or mutated `CurrentShift?` to `saleStore.applyShift(shift)`
    so `SaleStore.shiftOpen` (`shift?.state == "OPEN"`) and `ShiftState` stay 100% in sync with
    a single `GET /shifts/current` request per update.

## 6. Correctness & Architecture

### 6.1 New API surface (zero server changes)

Extend `PosApi` and `PosApiClient` with:

| Method | Endpoint | Response DTO |
| --- | --- | --- |
| `openShift(openingFloatVnd, requestId)` | `POST /shifts` | `SalesShiftOpened` |
| `recordCashMovement(shiftId, method, amountVnd, reason, note, approverLoginCode, managerPin, requestId)` | `POST /shifts/{id}/cash-movements` | `CashMovementResult` |
| `startReconciliation(shiftId, countedCashVnd, requestId)` | `POST /shifts/{id}/reconciliation` | `CurrentShift` (`CLOSING`) |
| `recordCashCount(shiftId, countedCashVnd, requestId)` | `POST /shifts/{id}/reconciliation/cash-counts` | `CashCountResult` |
| `recordQrObservation(shiftId, observedReceivedVnd, observedRefundedVnd, requestId)` | `POST /shifts/{id}/reconciliation/qr-observations` | `QrObservationResult` |
| `closeShift(shiftId, finalCashCountId, finalQrObservationId, discrepancies, approverLoginCode, managerPin, requestId)` | `POST /shifts/{id}/close` | `ClosedShiftDetail` |

**HTTP & serialization invariants:**
- `closeShift` serializes `discrepancies` unconditionally as a JSON array (`[]` for exact close,
  never `null` or omitted). `approver_login_code` and `manager_pin` are included only when
  non-blank (discrepant close).
- `PosApiClient` skips `onAuthFailure` when `statusCode == 403 && code == "MANAGER_APPROVAL_UNAVAILABLE"`,
  so a wrong Manager PIN never triggers `SessionManager.refreshForForbidden`.

### 6.2 `ApiModels.kt` additions

- Extend `CurrentShift` with `val reconciliation: ShiftReconciliation? = null`.
- Add DTOs matching `apps/server/internal/shift/dto.go`:
  - `SalesShiftOpened` (`id`, `state`, `opened_at`, `opener`, `opening_float_vnd`)
  - `CashMovement`, `CashMovementResult`
  - `CashCountAttempt`, `CashCountResult`
  - `QrObservationAttempt`, `QrObservationResult`
  - `ReconciliationDimension`, `ReconciliationPreview`, `ShiftReconciliation`
  - `ShiftDiscrepancyInput`, `ShiftDiscrepancy`
  - `ClosedShiftDetail`

### 6.3 Intent-keyed idempotency (`RetryableIntentId`)

In `feature/shift/rules/ShiftCommands.kt`, a pure `RetryableIntentId<K>` stores the last
`(intentKey, requestId)` pair:
- Same `intentKey` → returns the exact same UUIDv7 `request_id` (safe network/timeout retry
  and safe retry after wrong Manager PIN).
- Different `intentKey` → mints a fresh UUIDv7 `request_id`.
- `reset()` clears the stored pair after a confirmed success or dialog dismissal.

Intent keys match the server's idempotency fingerprints in `apps/server/internal/shift/`:
- `OpenShiftIntent(openingFloatVnd)`
- `CashMovementIntent(shiftId, method, amountVnd, reason, normalizedNote, normalizedApproverLoginCode)`
  — excludes `managerPin`.
- `StartReconciliationIntent(shiftId, countedCashVnd)`
- `CashCountIntent(shiftId, countedCashVnd)`
- `QrObservationIntent(shiftId, observedReceivedVnd, observedRefundedVnd)`
- `CloseShiftIntent(shiftId, finalCashCountId, finalQrObservationId, normalizedDiscrepancies)`
  — excludes both `approverLoginCode` and `managerPin`.

### 6.4 Error code mapping (`ErrorMessages.kt` & `strings.xml`)

Add Vietnamese strings and `ERROR_CODE_RESOURCES` entries for every shift error code emitted by
`apps/server/internal/shift/errors.go`:
- `SALES_SHIFT_ALREADY_OPEN`, `SALES_SHIFT_ALREADY_CLOSING`, `SALES_SHIFT_ALREADY_CLOSED`,
  `SALES_SHIFT_NOT_FOUND`, `SHIFT_RECONCILIATION_NOT_STARTED`, `SHIFT_UNSETTLED_CHECK`,
  `SHIFT_PENDING_REFUND`, `SHIFT_UNRESOLVED_CORRECTION`, `SHIFT_AWAITING_SUBMISSION`,
  `SHIFT_ACTIVE_SERVICE_SESSION`, `SHIFT_RECONCILIATION_STALE`,
  `SHIFT_RECONCILIATION_SOURCE_CHANGED`, `SHIFT_CASH_RECOUNT_REQUIRED`,
  `SHIFT_QR_RECHECK_REQUIRED`, `SHIFT_DISCREPANCY_REASON_REQUIRED`,
  `SHIFT_DISCREPANCY_REASON_UNEXPECTED`, `SHIFT_RECONCILIATION_ATTEMPT_NOT_FOUND`,
  `SHIFT_RECONCILIATION_CALCULATION_FAILED`, `MANAGER_APPROVAL_UNAVAILABLE`, `INVALID_INPUT`.

### 6.5 Package layout

- `core/network/`: `PosApi`, `PosApiClient`, `ApiModels`.
- `core/error/ErrorMessages.kt` and `res/values/strings.xml`.
- `feature/auth/SessionManager.kt`: add `roles: List<String>` to `AuthState.Active` / `Locked`.
- `feature/sales/SaleStore.kt`: add `applyShift(shift: CurrentShift?)` and track
  `shiftState: String? = null` alongside `shiftOpen: Boolean? = null` (deriving
  `val shiftClosing: Boolean get() = shiftState == "CLOSING"`) so `SalesScreen`/`TablesScreen`
  banners distinguish `"Chưa mở ca"` from `"Ca đang đối soát kết ca"`.
- `feature/shift/`:
  - `ShiftStore.kt`
  - `rules/`: `Denomination.kt`, `CashMovementRules.kt`, `ShiftDiscrepancy.kt`,
    `ShiftCommands.kt`
  - `ui/`: `ShiftScreen.kt`, `NoActiveShiftView.kt`, `OpenShiftView.kt`,
    `ClosingReconciliationView.kt`, `CashAmountEditor.kt`, `DenominationGrid.kt`,
    `OpenShiftDialog.kt`, `CashMovementDialog.kt`, `CashCountDialog.kt`,
    `QrObservationDialog.kt`, `CloseShiftDialog.kt`, `ManagerApprovalDialog.kt`,
    `ClosedShiftSummaryDialog.kt`
- `ui/components/PosTopBar.kt`: add `PosTab.SHIFT` and status indicator.
- `app/AppContainer.kt` and `app/OpenPosApp.kt`: wire `ShiftStore`, `PosTab.SHIFT`,
  `ManagerApprovalDialog` `FLAG_SECURE` hook, and `"shift"` `/changes` routing.

## 7. Low-RAM Rules

- Zero new dependencies; zero offscreen bitmaps; zero extra polling timers.
- `DenominationGrid` holds only a 9-entry fixed map (`500_000L` down to `1_000L`).
- `ShiftScreen` uses a single lightweight scrollable container (`verticalScroll` or `LazyColumn`)
  with no heavy nested state.
- `lastClosedShift` keeps only the single most recently closed shift in memory and clears on
  sign-out or when a new shift is opened.

## 8. Testing and Acceptance

### 8.1 Automated JVM unit tests (`task android:test`)

- **Pure rules:**
  - `DenominationTest`: 9 denominations, total calculation, overflow/bound guard against
    `MAX_SHIFT_AMOUNT_VND`, zero/negative clamping.
  - `CashMovementRulesTest`: method/amount/reason validation, `OTHER` note requirement,
    500-code-point note cap, trimming/normalization.
  - `ShiftDiscrepancyTest`: `nonZeroDimensions`, `allowedReasonsForDimension`,
    `defaultReasonForDimension`, `evaluateCloseReadiness` (missing cash count, missing QR
    observation, cash recount required, QR recheck required, exact vs discrepant), note
    forbidden on non-`OTHER` reasons and required + ≤ 500 code points on `OTHER`.
  - `ShiftCommandsTest`: `RetryableIntentId` preserves UUID on identical intent (including
    retrying with a different PIN on `CashMovementIntent` and different approver/PIN on
    `CloseShiftIntent`), mints new UUID when business fields change, and resets cleanly.
- **API, Auth, and Store:**
  - `PosApiClientTest`: fake HTTP server tests for all 6 new shift endpoints, `CurrentShift`
    parsing for `null` / `OPEN` / `CLOSING`, `closeShift` emitting `discrepancies: []` for
    exact close, `403 MANAGER_APPROVAL_UNAVAILABLE` skipping `onAuthFailure`, and shift error
    code mapping.
  - `SessionManagerTest`: `roles` populated on sign-in, refresh, lock, and unlock.
  - `ShiftStoreTest`: initial load success/error + retry, `openShift` updates `shift` and
    syncs `onShiftChanged`, `recordCashMovement` keeps blind-count state intact,
    `startReconciliation` transitions `OPEN → CLOSING`, `recordCashCount` &
    `recordQrObservation` append attempts and update preview, `closeShift` exact & discrepant
    clears active shift + sets `lastClosedShift` + `closedBannerVisible`, `409
    SHIFT_RECONCILIATION_STALE` auto-refreshes, `reset()` clears all state on sign-out.
  - `SaleStoreTest`: `applyShift` updates `shiftOpen` / `shiftClosing` consistently.

### 8.2 Build & lint gates

- `task android:test` passes with 0 failures.
- `task android:lint` passes with 0 errors.
- `task android:release` passes with R8 minification and resource shrinking enabled.

### 8.3 Manual acceptance on real seeded server (release build)

Run on a 2 GB RAM emulator (plus API 24 and API 37 smoke checks):

1. **Open shift (direct & denomination):** start with no active shift → verify `Bán hàng` and
   `Bàn` banners offer `Mở ca làm việc` → switch to `Ca làm việc` → open shift using
   denomination grid (or direct keypad) → verify `Bán hàng` immediately enables selling and
   `Ca làm việc` shows `Ca đang hoạt động` with zero opening float or expected cash disclosed.
2. **Cash movements & Manager PIN:** record a `PAY_IN` (*Nộp quỹ*) and a `PAY_OUT` (*Rút quỹ*,
   reason `OTHER` with note) → first enter a wrong Manager PIN, verify error shows inside
   `ManagerApprovalDialog` without losing the form or signing out the cashier → enter valid
   Manager PIN, verify movement succeeds.
3. **Close blockers:** leave an open dine-in table or unpaid takeaway order → attempt
   `Kiểm tiền & Kết ca` → verify Vietnamese blocker error (`SHIFT_ACTIVE_SERVICE_SESSION` /
   `SHIFT_UNSETTLED_CHECK`) appears cleanly → complete/close the order on `Bán hàng`.
4. **Exact close (100% match):** run `Kiểm tiền & Kết ca` with exact counted cash → verify
   frozen snapshot cards and 3-dimension table → attempt close before QR observation and verify
   UI blocks with clear message → record `Cập nhật QR` matching expected QR → close exact
   without Manager PIN → verify `ClosedShiftSummaryDialog` shows accurate handover numbers and
   dismissing shows the green success banner (with `Xem lại biên bản`).
5. **Discrepant close (recount + Manager PIN):** open a new shift, make 1 cash sale + 1 VietQR
   sale, start reconciliation with mismatched cash → verify `CloseShiftDialog` requires a 2nd
   cash count → perform `Đếm lại tiền mặt` (still mismatched) and `Cập nhật QR` → select
   `OTHER` with explanation note → approve with Manager PIN → verify shift closes and
   `ClosedShiftSummaryDialog` lists the discrepancy reason and approving Manager.
6. **Security, orientation, and memory:** verify `FLAG_SECURE` blocks screenshots during
   `ManagerApprovalDialog`; rotate to portrait mid-reconciliation verifying state stays intact;
   confirm PSS memory remains under 250 MB.

## 9. Left to the Builder

- Exact composable decomposition and internal helper naming within `feature/shift/ui/`.
- Exact spacing, card elevation, and M3 component variants within `OpenPosTheme` and
  `ui/components/` primitives.
- Updating `apps/android/AGENTS.md` and `ROADMAP.md` alongside the implementation.
