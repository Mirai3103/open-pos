# Android POS: phone portrait support (compact width)

Date: 2026-12-30
Status: approved direction; implementation plan pending

Items marked **[call]** were decided by the author, not by the owner.

## 1. Intent

POS terminals are fixed-orientation devices: phone-scale terminals sit in portrait,
tablets in landscape (owner). Parts 1–3C built the Android client landscape-only:

- `apps/android/app/src/main/AndroidManifest.xml` locks `screenOrientation="sensorLandscape"`.
- `OpenPosApp.kt` wraps the app in `OrientationGuard`, which covers any portrait window with
  "Xoay ngang máy để bán hàng" while keeping state underneath.
- Screens assume a wide window: the sales screen is three columns (categories 176dp, item
  grid, order panel 372dp), dialogs and shift views use side-by-side two-column bodies.

The owner wants the app usable on portrait phones without regressing the landscape tablet
experience.

## 2. Goals, non-goals, anti-goals

### Goals

- Every cashier flow works on a phone in portrait: connect, sign-in, lock, takeaway and
  dine-in sales, tables, pending orders, order note, manual discounts, payment (cash and
  VietQR), sales shift open / cash movements / reconciliation / close, shift detail, close
  summary, completed-sale detail, manager approval, PIN screens.
- The landscape tablet layout stays as it is today (visual and behavioral parity, minus the
  orientation cover).
- One codebase: the same stores, controllers, rules, and business logic serve both layouts.
- No new dependencies, permissions, or server changes.

### Non-goals

- Phone landscape layout. Owner states devices are fixed: phone portrait, tablet landscape.
- Foldable, split-screen, or desktop window layouts beyond the width rule in §4.
- A visual redesign of the tablet screens, the theme, or typography.
- New features or new server calls.
- Changing tablet behavior other than removing the orientation cover.

### Anti-goals

- Two divergent screen implementations with duplicated business logic or state.
- Forcing an orientation (we drop the lock instead of inverting it).
- Hiding required actions on phone (lock, payment, shift controls must stay reachable).
- Fixed-width panes (372dp order panel, 176dp category column) on a ~360dp window.
- Truncating amounts or labels that a cashier must read (totals, table names, error copy).

## 3. Constraints

- `apps/android/AGENTS.md` is binding: Kotlin + Compose only, Material 3 and theme tokens,
  `@Preview` on shared components, Vietnamese copy in `res/values/strings.xml`, touch targets
  >= 48dp, minSdk 24, no Google services, no new libraries, JVM unit tests only (no
  `androidTest`, no instrumented/UI tests).
- Sticky-immersive fullscreen (`hideSystemBars`) stays. Compact bars, sheets, and dialogs
  respect `WindowInsets.safeDrawing` / `imePadding` so content is not clipped by cutouts or
  the keyboard.
- State stays where it already lives (`AppContainer` stores/controllers, `OpenPosApp` tab and
  overlay state, `SalesScreen` local dialog state). Switching layout branch on a width change
  must not reset the active order, draft, tab, or open payment.
- Target sizes: phone portrait 360×640dp up to 420×915dp; tablet landscape minimum
  960×600dp (Part 1 target) up to 1280×800dp.
- No instrumented tests. Pure helpers get JVM unit tests; Compose components get `@Preview`s
  at 360dp and at tablet widths; final check is Visual/emulator verification.

## 4. Width breakpoint **[call]**

- Compact layout is selected by window **width only**:
  `isCompactWidth(widthDp) = widthDp < 600` (600dp = Material compact/medium boundary).
- New file `ui/layout/WindowLayout.kt`:
  - `const val COMPACT_WIDTH_BREAKPOINT_DP = 600`
  - `fun isCompactWidth(widthDp: Int): Boolean`
  - `@Composable fun rememberCompactWidth(): Boolean` reading
    `LocalConfiguration.current.screenWidthDp`.
- Screens and components call `rememberCompactWidth()` internally when they need a compact
  variant, so a `@Preview(widthDp = 360)` exercises compact and `widthDp = 960` exercises
  expanded without extra parameters.
- A wide-but-short window (e.g. a phone in landscape at 800×360) selects expanded; that
  orientation is out of scope because owner devices are fixed.
- `LocalConfiguration.current.screenWidthDp < 600` -> compact (phone portrait).
  `>= 600` -> expanded (tablet landscape; current UI).

## 5. App shell

### 5.1 Orientation lock removal

- Remove `android:screenOrientation="sensorLandscape"` from `AndroidManifest.xml`. Keep
  `configChanges` unchanged.
- Delete `OrientationGuard` and `PortraitCover` from `OpenPosApp.kt`, and the
  `rotate_to_landscape` string.
- In `OpenPosApp`, drop every `isLandscape` term: top-level overlays open when `!isLocked`;
  `workspaceDialogsEnabled = !isLocked && !hasTopLevelOverlay`; `TopLevel` rendering is
  unchanged otherwise.

### 5.2 Compact shell

In `OpenPosApp`'s `Scaffold` column, when compact:

```
+------------------------------------+
| Thu ngân 01              Khóa máy  |  PosCompactTopBar (56dp)
+------------------------------------+
|                                    |
|          active tab content        |  weight(1f)
|                                    |
+------------------------------------+
| Bán hàng   Bàn   Đơn chờ    Ca     |  PosBottomBar (NavigationBar)
+------------------------------------+
```

- `PosCompactTopBar(staffName, onLock, modifier)` in `ui/components/PosTopBar.kt`: 56dp
  `surfaceContainer` bar; staff name `bodyMedium` single-line ellipsis, `weight(1f)`; trailing
  text button `Khóa máy` (`auth_lock_button`) with >= 48dp target.
- New `ui/components/PosBottomBar.kt`: Material 3 `NavigationBar` with four
  `NavigationBarItem`s in order `Bán hàng`, `Bàn`, `Đơn chờ`, `Ca` (short new string
  `nav_tab_shift` = "Ca"). Each item has icon + always-visible label.
  - Icons: four new 24dp vector drawables under `res/drawable/` (no icon library dependency):
    `ic_tab_sales.xml`, `ic_tab_tables.xml`, `ic_tab_orders.xml`, `ic_tab_shift.xml`.
  - Tables badge: occupied table count (`BadgedBox` + `Badge` with number) when > 0.
    Orders badge: pending count when > 0. Badge numbers come from the same counts the
    current `PosTopBar` receives (`occupiedTableCount`, `pendingCount`).
  - Shift status: `ShiftTabStatus.OPEN`/`UNKNOWN` -> no badge; `CLOSED` -> badge text
    `Chưa mở` (new `shift_badge_closed`); `CLOSING` -> badge text `Kết ca` (new
    `shift_badge_closing`). The item's accessibility content description carries the full
    status (`Ca làm việc · Chưa mở` / `Ca làm việc · Kết ca` / `Ca làm việc`).
  - Selected item shows the default `NavigationBarItem` indicator + selected label weight.
    Touch targets are the M3 defaults (>= 48dp).
- Expanded shell renders the existing `PosTopBar` unchanged and no bottom bar.
- Workspace dialogs (`PosInTreeDialog`) stay inside their screen's content Box, as today;
  top-level overlays (`PaymentDialog`, `CompletedSaleDialog`, `ClosedShiftSummaryDialog`)
  stay in the outer Box above the whole shell.

## 6. Sales tab

### 6.1 Compact layout

```
+------------------------------------+
| [ Tìm món theo tên...            ] |
| (Cà phê Việt) (Trà sữa) (Đá xay)   |  horizontal chip rail
+------------------------------------+
| [ảnh] Cà phê đen đá                |  item card list
| [ảnh] Cà phê sữa đá                |  (1 column at 360dp)
| ...                                |
+------------------------------------+
| Đơn mang về · 3 món                |
| 166.000 đ                [Xem đơn] |
+------------------------------------+
```

- `MenuPane` (compact):
  - Search field unchanged at the top.
  - Category column (176dp) is replaced by a horizontal `LazyRow` of category pills below the
    search field: same selected/unselected colors and `selectable(role = Role.Tab)` semantics
    as the current column, each pill `heightIn(min = 48.dp)`, horizontal padding `lg`, gaps
    `sm`, start/end padding `lg`.
  - Item grid columns: `GridCells.Adaptive(minSize = 280.dp)` on compact vs `Fixed(2)` on
    expanded. At 360–420dp this yields one column: `MenuItemCard` is a horizontal card
    (96dp thumbnail + text), and two columns at 360dp leave ~56dp for text, which is
    unusable. Cards themselves are unchanged.
- `CompactOrderBar` (new, `feature/sales/ui/CompactOrderBar.kt`): fixed bar below the menu
  (inside the sales column, not overlapping the grid):
  - Surface `surfaceContainer` with a top divider, padding `md`.
  - Left: order title (same rules as the order panel: `Đơn mang về`, `Đơn #<number>`,
    dine-in table label / `Chọn bàn` while no table is picked) and item count line
    (`sales_order_item_count`).
  - Right: grand total in mono tabular style (`monoTitleMedium`), and a 48dp button
    `Xem đơn` (new string `order_bar_open` = "Xem đơn") that opens the order sheet.
  - The bar is always visible on compact, including with no session/draft (title `Đơn mới`
    or `Chưa có bàn`, count 0, total `0 đ`, button still opens the sheet to reach the mode
    switch and table picker).
  - Value, count, and draft hint come from a pure function
    `compactOrderSummary(state: SaleState): CompactOrderSummary` in
    `feature/sales/rules/CompactOrderSummary.kt`:
    - `titleKind: CompactOrderTitleKind` (`NEW_ORDER`, `TAKEAWAY`, `SERVICE_NUMBER`,
      `DINE_IN_NO_TABLE`, `TABLE`) plus `serviceNumber: String?` and `tableLabel: String?`:
      `NO_SESSION` + dine-in preferred -> `DINE_IN_NO_TABLE`; `NO_SESSION` + takeaway ->
      `NEW_ORDER` ("Đơn mới"); session with `serviceNumber` -> `SERVICE_NUMBER`; dine-in
      session -> `TABLE` (label via existing `sessionTableLabel`) or `DINE_IN_NO_TABLE`;
      otherwise `TAKEAWAY`.
    - `itemCount`: billed allocations (live checks, non-withdrawn, `max(1, allocatedQuantity
      ?: 1)`) + editable draft (`max(1, quantity)` per draft item when draft state is
      `DRAFT_EDITABLE`); 0 with no session.
    - `mainTotalVnd`: the headline total the order sheet footer shows for the same state:
      - editable draft with no billed value (takeaway `DRAFTING`, or dine-in "nothing
        billed yet": draft items present and checks' `baseChargeVnd == 0` and
        `totalAppliedVnd == 0`) -> draft `estimate.addedChargeVnd ?: draftSubtotal(items)`;
      - otherwise live checks present: post-payment takeaway phases (`AWAITING_SUBMIT`,
        `IN_PREPARATION`, `READY_TO_CLOSE`) -> `liveChecks.sumOf { it.chargeVnd }`; all
        other phases (`AWAITING_PAYMENT`, dine-in with billed charges) -> `totalChargeVnd`
        if `totalAppliedVnd > 0` else `owedVnd` (open checks' `balanceVnd`);
      - otherwise 0.
    - `unbilledDraftVnd: Long`: > 0 only when live checks have billed value
      (`baseChargeVnd > 0` or `totalAppliedVnd > 0`) and an editable draft exists ->
      draft `estimate.addedChargeVnd ?: draftSubtotal(items)`.
    - **Owner decision (dine-in with billed checks + editable draft):** bar shows the
      collectible amount (not draft-inclusive), total item count of the whole table, and a
      secondary line `+ nháp <amount>` while `unbilledDraftVnd > 0` (new string
      `order_bar_draft_extra` = "+ nháp %1$s"). Example: 3 billed items owing 150.000 đ plus
      one 40.000 đ draft -> `4 món · 150.000 đ` with `+ nháp 40.000 đ`.
    - Covered by unit tests for every phase, both service modes, mixed billed + draft
      dine-in, and partial payment.
- `SalesScreen` compact body: `Column { followNotice; MenuPane(weight 1f); CompactOrderBar }`,
  no side panel.

### 6.2 Order sheet (compact only)

- Tapping `Xem đơn` opens `OrderSheet` (new, `feature/sales/ui/OrderSheet.kt`), a full
  content-area overlay inside `SalesScreen`'s root `Box`, below workspace dialogs in
  composition order:
  - Surface `surfaceContainerLowest` filling the content area; header row with a 48dp
    back/close `IconButton` (`ic_arrow_back`, contentDescription `Quay lại thực đơn`) and
    title `Đơn hàng` (`order_sheet_title`); body fills the rest.
  - Body is the same order panel content (dine-in or takeaway, mode switch, lines, order
    note, discounts, summary, action footer) with all existing callbacks and state.
  - `BackHandler(enabled = sheetOpen)` closes the sheet. Workspace dialogs opened from the
    sheet compose after the sheet and handle Back first.
  - Sheet opens with a short slide-up + fade (`AnimatedVisibility` + `slideInVertically`/
    `fadeIn`), input is never blocked.
  - Sheet closes when the active session id changes (`LaunchedEffect(currentSessionId)`),
    matching the existing dialog reset, and when Back/close is used.
- Refactor for reuse, no duplicated argument list:
  - Split `OrderPanel` into:
    - `OrderPanelSurface(...)` — the existing `Surface(color = surfaceContainerLowest)` plus
      its content, all current parameters, no fixed width, no divider (`modifier` applied).
    - The fixed 372dp pane chrome (`Row(width(ORDER_PANEL_WIDTH)) { VerticalDivider();
      OrderPanelSurface(weight(1f).fillMaxHeight()) }`) moves to the expanded branch of
      `SalesScreen`; `ORDER_PANEL_WIDTH` stays in `OrderPanel.kt`.
  - `SalesScreen` builds one composable lambda that calls `OrderPanelSurface` with all the
    existing callbacks; the expanded branch wraps it in the 372dp row, the compact sheet
    wraps it in `OrderSheet`.
- Everything else in `SalesScreen` (picker, confirm, change tables, merge, withdraw, cancel
  unit, open table, manual discount, order note, zero-discount dialogs) is unchanged and
  composes after the sheet so it appears on top.

## 7. Other tabs on compact

- **Tables** (`TablesScreen`): existing single-column layout (header, banners, unassigned
  strip, `LazyVerticalGrid(Adaptive(200.dp))`) is kept. At 360dp the grid yields one column.
  Fix only actual overflow found at 360dp previews (header stats wrap via existing FlowRow).
- **Pending orders** (`PendingOrdersScreen`):
  - Header: title `FlowRow` and search field are currently side by side; search has
    `widthIn(min = 240.dp, max = 320.dp)`. On compact stack them: title row full width, then
    search field full width (same `PosSearchField`).
  - Mode/status filter strip stays a horizontal scroll row. Cards stay single column.
- **Shift** (`ShiftScreen`):
  - `OpenShiftView`, blind-count variant (`BlindOpenShiftContent`):
    - Header info tiles Row (2 tiles) -> stacked `Column` on compact.
    - Actions: pay-in/pay-out Row (each `weight(1f)`) followed by the primary
      start-reconciliation button full width (replaces the single Row with min 140dp buttons).
  - `OpenShiftView`, live variant (`LiveOpenShiftContent`):
    - Body Row (summary 0.42 | live activity 0.58) -> compact `Column`: summary card
      (wrap content, no inner scroll), then `LiveActivityPanel` with `weight(1f)`
      filling the remainder. Inside the summary, the two `LiveHighlightTile`s stay in
      one Row (two tiles fit at 312dp); the pay-in/pay-out buttons become a Row of two
      `weight(1f)` buttons above the full-width primary, as in the blind variant.
    - Remove the summary's `verticalScroll` on compact (a scroll container above a
      `weight(1f)` list would fight for height); the summary content is short enough to fit
      above a scrolling activity panel at 360×640dp.
  - `ClosingReconciliationView`:
    - Header card Row (info + close button) -> compact Column with the button full width
      below the info.
    - Four KPI cards Row -> 2×2 (two Rows of two `weight(1f)` cards).
    - Comparison card header Row (title/subtitle + two action buttons) -> compact Column:
      title/subtitle, then a Row of two `weight(1f)` action buttons.
    - Dimension table: on compact hide the column header Row and render each
      `ComparisonDimensionRow` as a stacked block: dimension label + recheck hint, then
      labeled amounts `Dự kiến`, `Quan sát`, `Chênh lệch` (value right-aligned; existing
      `shift_closing_expected_label`, `shift_closing_observed_label`,
      `shift_closing_difference_label` strings), then the existing status text/chip. No
      value may truncate.
- Dialogs in the shift feature:
  - `CashAmountEditor`: compact stacks the Direct-mode amount card above the keypad
    (expanded keeps the side-by-side Row); `DenominationGrid` renders one column of 9
    denomination rows on compact (two columns at 320dp are too cramped).
  - `CashMovementDialog` and `QrObservationDialog`: compact stacks the scrollable form
    column above the numeric keypad in one `verticalScroll` container (expanded keeps the
    Row). Footer Row (Cancel min 112dp + primary weight) stays.
  - `CashCountDialog`, `OpenShiftDialog`, `CloseShiftDialog`: single-column bodies already;
    only the embedded `CashAmountEditor`/`DenominationGrid` and any compact reflow of
    `DiscrepancyDimensionCard`/reason lists are needed; verify at 360dp.
  - `ManagerApprovalDialog`: compact Column: description, login code field, hint, error,
    `PinEntryPad`, then the cancel/confirm button Row (expanded keeps form + PIN side by
    side).
  - `ShiftDetailDialog` + `ShiftDetailSections`, `ClosedShiftSummaryDialog`,
    `CompletedSaleDetailDialog`: keep one scroll container per dialog; on compact:
    - KPI tile grids reflow to 2 tiles per row (existing `ShiftDetailSections` `820dp`
      branch already reflows below 820dp; compact tightens to 2 per row where 3 would be
      under ~110dp per tile).
    - Multi-column summary/table rows (5-column reconciliation table, metadata 2-card rows,
      order rows with 4+ columns) become stacked label/value blocks or 2-card rows.
    - Header rows with trailing action buttons put the button full width on the next line.
    - All amounts stay fully visible (no ellipsis on money).

## 8. Auth, connect, checkout, and remaining dialogs

- `SignInScreen` and `LockScreen`: compact order is heading -> login code field (sign-in
  only) -> hint -> error -> `PinPad` -> primary button -> secondary action(s) (sign-out /
  change server) -> server summary (sign-in only). The expanded Row (form | PIN pad) stays.
  On compact `PinEntryPad` uses key height 56dp and 8dp spacing so the whole screen fits
  360×640dp; `PosSetupScreen` already scrolls (`imePadding` + `verticalScroll`).
- `ConnectScreen`: single-column card already; verify at 360dp (`PosSetupScreen` handles
  scrolling and keyboard).
- `PaymentDialog`:
  - Cash tab (`CollectingContent`): compact stacks the summary column (total, tendered,
    change, quick tenders) above the `PosNumericKeypad` inside the existing scroll body
    (expanded keeps the two-column Row). Method switch Row stays.
  - VietQR tab (`PaymentQr.Ready`): compact Column with the QR (`VietQrCode`, 200dp) on
    top and the transfer info column below (expanded keeps the Row).
  - `PaidContent`: verify rows at 360dp; stack header rows where they overflow.
- `ItemPickerDialog`: body sections already wrap (`FlowRow` chips); verify at 360dp and
  stack the footer/price row if it overflows.
- `ManualDiscountDialog`, `OrderNoteDialog`, `ZeroDiscountConfirmDialog`,
  `OpenTableDialog`, `ChangeTablesDialog`, `SessionPickerDialog`, `MergeSessionDialog`,
  `WithdrawRoundDialog`, `CancelUnitDialog`, `PosConfirmDialog`: single-column bodies or
  wrapping rows; verify each at 360dp preview and fix only real overflow (button rows keep
  min 48dp height and do not truncate primary labels).
- `PosDialogSurface` width behavior stays (`padding(horizontal = xl)` + `fillMaxWidth()` +
  `widthIn(max)`), so a 360dp phone gets a ~312dp dialog surface; the compact bodies above
  are designed for that width.

## 9. Shared-components and preview rules

- Every new shared component in `ui/components/` (`PosCompactTopBar`, `PosBottomBar`)
  keeps a `@Preview`; previews cover 360dp (compact) and 960dp (expanded) where relevant,
  including badge counts and shift states.
- Screens touched get a 360dp preview where practical, or rely on emulator verification.
- New strings in `res/values/strings.xml` (Vietnamese, full diacritics):
  `nav_tab_shift` ("Ca"), `shift_badge_closed` ("Chưa mở"), `shift_badge_closing`
  ("Kết ca"), `order_sheet_title` ("Đơn hàng"), `order_sheet_back` ("Quay lại thực đơn"),
  `order_bar_open` ("Xem đơn"), `order_bar_new` ("Đơn mới"),
  `order_bar_draft_extra` ("+ nháp %1$s"), plus any compact-only labels the sections above
  require. Delete `rotate_to_landscape`.

## 10. Verification

- JVM unit tests (new):
  - `isCompactWidth`: 320/360/420/599 -> true; 600/800/960/1280 -> false.
  - `compactOrderSummary`: every phase and both service modes; totals/counts match the
    order panel's footer values; empty state 0 items / 0 đ.
  - Any pure helpers extracted for reflow (only if introduced).
- Existing suite: `:app:testDebugUnitTest` stays green.
- `:app:lintDebug` and `:app:assembleDebug` pass.
- Emulator/manual visual check (no instrumented tests): 360×640 and 412×915 portrait phone
  plus 960×600 landscape tablet:
  - Shell: compact top bar + bottom nav + badges; expanded top bar unchanged.
  - Sales: chip rail, 1-column card list, order bar totals, open/close sheet, Back closes
    sheet, picker/discount/note dialogs above sheet, checkout payment dialog (cash keypad +
    VietQR) completes and returns to menu.
  - Tables, Pending orders, Shift (open, cash movement, reconciliation, QR observation,
    close, shift detail, closed summary, manager approval) at 360dp with no clipped text.
  - Sign-in and lock on 360dp with keyboard and PIN pad.
- Documentation: update `apps/android/AGENTS.md` (Orientation & Fullscreen section, Layout
  table for new files) and note the design here; Part 1 spec "Landscape only" is superseded
  for phones.

## 11. Left to the builder

- Exact drawable path data for the four tab icons.
- Exact compact reflow details inside long existing composables where the rules above leave
  layout latitude, as long as values remain visible and touch targets stay >= 48dp.
- Which local paddings to trim on compact where a 312dp dialog surface is tight (reduce
  horizontal padding from `xl` to `lg` inside compact dialog bodies if needed).
- Exact layout latitude inside compact dialog bodies (stacking order of hint banners vs
  fields) where the rules above do not fix it.
