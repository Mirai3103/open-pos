# Android POS Phone Portrait (Compact Width) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the native Android POS (`apps/android`) fully usable on portrait phones (`screenWidthDp < 600`) while keeping the existing landscape-tablet layout unchanged, by choosing layout from window width and removing the landscape-only orientation lock and cover.

**Architecture:** A single `isCompactWidth(widthDp)` rule (`< 600dp`) read via `rememberCompactWidth()` inside screens/components that need a compact variant. The app shell swaps `PosTopBar` for `PosCompactTopBar` + `PosBottomBar`. The sales tab swaps the three-column layout for `MenuPane` (search, category chip rail, adaptive grid) + `CompactOrderBar` + a full-content `OrderSheet` that hosts the same extracted `OrderPanelContent`. Other tabs, dialog bodies, and auth screens reflow to one column on compact. All business logic, stores, controllers, and rules stay unchanged except one new pure display function `compactOrderSummary`.

**Tech Stack:** Kotlin 2.5.0, Jetpack Compose (BOM 2026.12.00) + Material 3 Expressive 1.5.0, JUnit 4 (`:app:testDebugUnitTest`), Gradle via `apps/android/gradlew.bat`.

**Spec:** [`docs/superpowers/specs/2026-12-30-android-pos-phone-portrait-design.md`](../specs/2026-12-30-android-pos-phone-portrait-design.md)

## Global Constraints

- `apps/android/AGENTS.md` is binding: Compose + Material 3 only; no literal `Color(...)`, `TextStyle`/`fontSize`/`fontWeight` overrides, or `RoundedCornerShape` in feature UI; theme tokens (`MaterialTheme.colorScheme`, `PosTheme.*`, `MaterialTheme.typography` + `mono*`, `MaterialTheme.shapes`, `PosSpacing`).
- Touch targets ≥ `48.dp` (`PosSpacing.touchTarget`); Vietnamese copy with full diacritics in `res/values/strings.xml`; no unused string resources (`:app:lintDebug` 0 errors, 0 `UnusedResources`).
- No new dependencies, no Google Play Services, no server changes, no manifest permission changes.
- JVM unit tests only (`:app:testDebugUnitTest`). Never add `src/androidTest`, Compose UI tests, Robolectric, or E2E runners.
- `@Preview` on new shared components in `ui/components/`; compact preview at `widthDp = 360`, expanded at `widthDp = 960`.
- Never truncate money values with ellipsis; labels may ellipsize, amounts, totals, and error copy may not.
- Keep existing fullscreen/immersive behavior and `WindowInsets`/`imePadding` handling.
- Commands from `apps/android` via `.\gradlew.bat <task>` (repo style). Never `&&` in PowerShell.
- Compact layouts are selected by width only (`isCompactWidth`), never by `Configuration.orientation`.

---

## File Structure Map

| File | Action | Responsibility |
| --- | --- | --- |
| `apps/android/app/src/main/java/com/laffy/openpos/ui/layout/WindowLayout.kt` | Create | `COMPACT_WIDTH_BREAKPOINT_DP`, `isCompactWidth`, `rememberCompactWidth` |
| `apps/android/app/src/test/java/com/laffy/openpos/ui/layout/WindowLayoutTest.kt` | Create | Breakpoint boundary tests |
| `apps/android/app/src/main/AndroidManifest.xml` | Modify | Remove `screenOrientation="sensorLandscape"` |
| `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` | Modify | Drop `OrientationGuard`/`PortraitCover`/`isLandscape`; wire compact shell |
| `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt` | Modify | Add `PosCompactTopBar` |
| `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosBottomBar.kt` | Create | Compact 4-tab bottom navigation with badges and shift status |
| `apps/android/app/src/main/res/drawable/ic_tab_sales.xml`, `ic_tab_tables.xml`, `ic_tab_orders.xml`, `ic_tab_shift.xml` | Create | 24dp tab icons |
| `apps/android/app/src/main/res/values/strings.xml` | Modify | Add compact copy; delete `rotate_to_landscape` |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CompactOrderSummary.kt` | Create | Pure order-bar summary function and types |
| `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CompactOrderSummaryTest.kt` | Create | Phase/mode/mixed-state tests |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/CompactOrderBar.kt` | Create | Fixed bottom order bar for compact sales tab |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/MenuPane.kt` | Modify | Category chip rail + adaptive grid on compact |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt` | Modify | Split pane chrome (`OrderPanelPane`) from content (`OrderPanelContent`) |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderSheet.kt` | Create | Full-content order overlay for compact |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt` | Modify | Compact body, order sheet state, panel reuse |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrdersScreen.kt` | Modify | Stack title/search on compact |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt` | Verify/Modify | Compact overflow fixes only if preview at 360dp shows overflow |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt` | Modify | Stack blind + live layouts on compact |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosingReconciliationView.kt` | Modify | Compact header, 2×2 KPIs, stacked comparison blocks |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt` | Modify | Compact KPI/table/metadata reflow |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashAmountEditor.kt`, `DenominationGrid.kt` | Modify | Compact stack/keypad + one-column denominations |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`, `QrObservationDialog.kt` | Modify | Stack form above keypad on compact |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ManagerApprovalDialog.kt` | Modify | Stack form above PIN pad on compact |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashCountDialog.kt`, `OpenShiftDialog.kt`, `CloseShiftDialog.kt`, `ShiftDetailDialog.kt`, `ClosedShiftSummaryDialog.kt`, `CompletedSaleDetailDialog.kt` | Modify | Compact verify + reflow where listed |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt` | Modify | Compact cash/QR/paid layouts |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SignInScreen.kt`, `LockScreen.kt`, `PinPad.kt` | Modify | Stacked compact auth; smaller compact PIN key height |
| `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ManualDiscountDialog.kt`, `ZeroDiscountConfirmDialog.kt`, `feature/sales/ui/OrderNoteDialog.kt`, `ItemPickerDialog.kt`, `feature/dinein/ui/*Dialog.kt`, `feature/tables/ui/*Dialog.kt` | Modify | Compact reflow only where 360dp preview overflows |
| `apps/android/AGENTS.md` | Modify | Document compact-width layout rules and new files |

---

## Review Focus

Most likely user-visible failure classes the spec implies and tests must pin:

1. **Breakpoint boundaries** (`599` compact vs `600` expanded) and use of width instead of orientation — `WindowLayoutTest` (Task 1).
2. **Dine-in table with billed checks plus an editable draft**: order bar shows the collectible amount, whole-table item count, and `+ nháp` hint, never a misleading total or double count — `CompactOrderSummaryTest` (Task 3).
3. **Partial payment / applied amount on a check**: bar shows total charge (what the sheet footer shows as payable) rather than remaining balance, and outstanding owed when nothing is applied — `CompactOrderSummaryTest` (Task 3).
4. **Displayed money never truncated or dropped** on 320–360dp (order bar total, dialog totals, reconciliation values, KPI tiles) — 360dp previews in Tasks 4, 7, 8, 9 and emulator pass in Task 12.
5. **State survives layout transitions**: opening/closing the order sheet, Back with sheet + dialog open, and width change (`*` back stack, draft lines, payment dialog) preserve order and close only the top layer — emulator steps in Task 12 (no Compose UI tests per repo constraints).

---

### Task 1: Width breakpoint, orientation unlock, remove portrait cover

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/ui/layout/WindowLayout.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/ui/layout/WindowLayoutTest.kt`
- Modify: `apps/android/app/src/main/AndroidManifest.xml:29`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt` (OrientationGuard call ~463, `isLandscape` ~512–519, `OrientationGuard`/`PortraitCover` ~693–end)
- Modify: `apps/android/app/src/main/res/values/strings.xml:120` (delete `rotate_to_landscape`)

**Interfaces:**
- Consumes: existing `OpenPosApp` overlay flags.
- Produces:
  - `const val COMPACT_WIDTH_BREAKPOINT_DP = 600` (`com.laffy.openpos.ui.layout`)
  - `fun isCompactWidth(widthDp: Int): Boolean`
  - `@Composable fun rememberCompactWidth(): Boolean`

- [ ] **Step 1: Write failing test `WindowLayoutTest.kt`**

```kotlin
package com.laffy.openpos.ui.layout

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WindowLayoutTest {
    @Test
    fun `phone portrait widths are compact`() {
        listOf(320, 360, 420, 599).forEach { assertTrue("width $it", isCompactWidth(it)) }
    }

    @Test
    fun `tablet landscape widths are expanded`() {
        listOf(600, 800, 960, 1280).forEach { assertFalse("width $it", isCompactWidth(it)) }
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.ui.layout.WindowLayoutTest"`
Expected: FAIL (unresolved reference `isCompactWidth`).

- [ ] **Step 3: Implement `WindowLayout.kt`**

```kotlin
package com.laffy.openpos.ui.layout

import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalConfiguration

const val COMPACT_WIDTH_BREAKPOINT_DP = 600

fun isCompactWidth(widthDp: Int): Boolean = widthDp < COMPACT_WIDTH_BREAKPOINT_DP

@Composable
fun rememberCompactWidth(): Boolean =
    isCompactWidth(LocalConfiguration.current.screenWidthDp)
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.ui.layout.WindowLayoutTest"`
Expected: PASS (2 tests).

- [ ] **Step 5: Unlock orientation and remove the cover**

- In `AndroidManifest.xml`, remove `android:screenOrientation="sensorLandscape"` from the main activity. Keep `configChanges` unchanged.
- In `OpenPosApp.kt`: replace `OrientationGuard(modifier = modifier) { ... }` with a direct call to its content (keep `modifier` applied where the guard used it; the guard's `Box(Modifier.fillMaxSize())` wrapper can be dropped if the body already fills size).
- Delete `OrientationGuard` and `PortraitCover` (and `SecureWindowEffect` stays as is).
- In the `AuthState.Active, isLocked` branch: remove `val isLandscape = ...`; set
  `isPaymentOpen = !isLocked && checkoutState !is CheckoutState.Closed`,
  `isCompletedSaleOpen = !isLocked && completedSale != null`,
  `isClosedShiftSummaryOpen = !isLocked && closedShiftSummary != null`,
  `workspaceDialogsEnabled = !isLocked && !hasTopLevelOverlay`.
- Delete `rotate_to_landscape` from `strings.xml`.
- Remove now-unused imports in `OpenPosApp.kt` (`BackHandler`, `clickable`, `MutableInteractionSource`, `Configuration`, `LocalConfiguration`, etc.) until `:app:compileDebugKotlin` is clean.

- [ ] **Step 6: Verify compile and no leftover references**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL. Search `OrientationGuard|PortraitCover|rotate_to_landscape|isLandscape` in `apps/android/app/src` returns nothing.

- [ ] **Step 7: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/ui/layout/WindowLayout.kt \
  apps/android/app/src/test/java/com/laffy/openpos/ui/layout/WindowLayoutTest.kt \
  apps/android/app/src/main/AndroidManifest.xml \
  apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt \
  apps/android/app/src/main/res/values/strings.xml
git commit -m "feat(android): add compact width breakpoint and unlock orientation"
```

---

### Task 2: Compact app shell (top bar, bottom nav, badges, shift status)

**Files:**
- Modify: `apps/android/app/src/main/res/values/strings.xml`
- Create: `apps/android/app/src/main/res/drawable/ic_tab_sales.xml`, `ic_tab_tables.xml`, `ic_tab_orders.xml`, `ic_tab_shift.xml`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosBottomBar.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt`

**Interfaces:**
- Consumes: `PosTab { SALES, TABLES, ORDERS, SHIFT }`, `ShiftTabStatus { UNKNOWN, CLOSED, OPEN, CLOSING }` (both in `PosTopBar.kt`), `rememberCompactWidth()`.
- Produces:
  - `@Composable fun PosCompactTopBar(staffName: String, onLock: () -> Unit, modifier: Modifier = Modifier)`
  - `@Composable fun PosBottomBar(activeTab: PosTab, occupiedTableCount: Int, pendingCount: Int, shiftStatus: ShiftTabStatus, onSelectTab: (PosTab) -> Unit, modifier: Modifier = Modifier)`

- [ ] **Step 1: Add strings and icons**

Add to `strings.xml`:
- `nav_tab_shift` = `Ca`
- `shift_badge_closed` = `Chưa mở`
- `shift_badge_closing` = `Kết ca`

Create four 24dp `vector` drawables (`viewportWidth=24`, `viewportHeight=24`, single `path` with `fillColor="#FF000000"`; Compose `Icon` tints them):
- `ic_tab_sales.xml` — receipt/cart glyph
- `ic_tab_tables.xml` — table/grid glyph
- `ic_tab_orders.xml` — list/receipt glyph
- `ic_tab_shift.xml` — cash drawer/clock glyph

- [ ] **Step 2: Add `PosCompactTopBar` to `PosTopBar.kt`**

Add ~56dp `Surface(color = MaterialTheme.colorScheme.surfaceContainer)` with `Row(verticalAlignment = CenterVertically, modifier = Modifier.fillMaxWidth().padding(start = PosSpacing.lg, end = PosSpacing.sm))`:
- `Text(staffName, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))`
- `TextButton(onClick = onLock, modifier = Modifier.heightIn(min = PosSpacing.touchTarget)) { Text(stringResource(R.string.auth_lock_button)) }`

Add a `@Preview(showBackground = true, widthDp = 360)` for it.

- [ ] **Step 3: Create `PosBottomBar.kt`**

Implement with Material 3 `NavigationBar` and four `NavigationBarItem`s in order `SALES`, `TABLES`, `ORDERS`, `SHIFT`:
- labels: `sales_tab_sell`, `sales_tab_tables`, `sales_tab_orders`, `nav_tab_shift`; always show labels (`alwaysShowLabel = true`).
- icons: the four drawables (24dp); selected state uses default indicator; `onClick = { onSelectTab(tab) }`.
- badges (`BadgedBox` + `Badge`):
  - `TABLES`: count badge when `occupiedTableCount > 0`.
  - `ORDERS`: count badge when `pendingCount > 0`.
  - `SHIFT`: when `shiftStatus == CLOSED` badge text `shift_badge_closed`; when `CLOSING` badge text `shift_badge_closing`; `OPEN`/`UNKNOWN` no badge.
- accessibility: each item's content description includes the full status: SHIFT uses `shift_tab_label`, `shift_tab_closed`, `shift_tab_closing` (existing strings); TABLES/ORDERS keep label (count is in the badge text).
- Previews at `widthDp = 360`: default (SALES), with occupied/pending counts, CLOSED SHIFT, CLOSING SHIFT.

- [ ] **Step 4: Wire shell in `OpenPosApp.kt`**

Inside `AuthState.Active, isLocked` branch, above `Box`:
`val compact = rememberCompactWidth()`

In the `Scaffold` content `Column`:
- Top: `if (compact) PosCompactTopBar(staffName = activeIdentity.displayName, onLock = onLock) else PosTopBar(activeTab, occupiedTableCount, pendingCount, activeIdentity.displayName, onSelectTab, onLock, shiftTabStatus)`
- Existing disconnect banner + content `Box(weight(1f))`.
- After content `Box`: `if (compact) PosBottomBar(activeTab = activeTab, occupiedTableCount = occupiedTableCount, pendingCount = saleState.pending.size, shiftStatus = shiftTabStatus, onSelectTab = onSelectTab)`

- [ ] **Step 5: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 6: Commit**

```bash
git add apps/android/app/src/main/res/values/strings.xml \
  apps/android/app/src/main/res/drawable/ic_tab_sales.xml \
  apps/android/app/src/main/res/drawable/ic_tab_tables.xml \
  apps/android/app/src/main/res/drawable/ic_tab_orders.xml \
  apps/android/app/src/main/res/drawable/ic_tab_shift.xml \
  apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosTopBar.kt \
  apps/android/app/src/main/java/com/laffy/openpos/ui/components/PosBottomBar.kt \
  apps/android/app/src/main/java/com/laffy/openpos/app/OpenPosApp.kt
git commit -m "feat(android): compact shell with bottom navigation and badges"
```

---

### Task 3: Pure `compactOrderSummary` rule

**Review:** per-task — money

**Files:**
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CompactOrderSummary.kt`
- Test: `apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CompactOrderSummaryTest.kt`

**Interfaces:**
- Consumes: `SaleState` (`state.session`, `state.phase`, `state.preferredMode`), `isDineIn`, `listLiveChecks`, `isPostPaymentPhase`, `draftSubtotal`, `sessionTableLabel`, `CHECK_OPEN` string convention (`"OPEN"`).
- Produces:
  ```kotlin
  enum class CompactOrderTitleKind { NEW_ORDER, TAKEAWAY, SERVICE_NUMBER, DINE_IN_NO_TABLE, TABLE }

  data class CompactOrderSummary(
      val titleKind: CompactOrderTitleKind,
      val serviceNumber: String?,
      val tableLabel: String?,
      val itemCount: Int,
      val mainTotalVnd: Long,
      val unbilledDraftVnd: Long,
  )

  fun compactOrderSummary(state: SaleState): CompactOrderSummary
  ```

- [ ] **Step 1: Write failing tests `CompactOrderSummaryTest.kt`**

Build sessions with small local helper factories (like `DineInTest.kt`). Cover at least:

```kotlin
// 1. No session
assertEquals(CompactOrderTitleKind.NEW_ORDER, compactOrderSummary(SaleState()).titleKind)
assertEquals(0, compactOrderSummary(SaleState()).itemCount)
assertEquals(0L, compactOrderSummary(SaleState()).mainTotalVnd)
assertEquals(
    CompactOrderTitleKind.DINE_IN_NO_TABLE,
    compactOrderSummary(SaleState(preferredMode = ServiceMode.DINE_IN)).titleKind,
)

// 2. Takeaway drafting: draft estimate wins
// session: serviceMode "TAKEAWAY", draft EDITABLE with 2 items (qty 2 + 1), estimate addedChargeVnd = 111_000
assertSummary(summary, titleKind = SERVICE_NUMBER, itemCount = 3, mainTotalVnd = 111_000, unbilledDraftVnd = 0)

// 3. Takeaway drafting without estimate: draftSubtotal fallback
// items qty 1 price 50_000 + qty 2 price 20_000 -> mainTotalVnd = 90_000

// 4. Takeaway awaiting payment, unpaid: check OPEN charge 150_000 balance 150_000 -> mainTotal 150_000
// 5. Takeaway awaiting payment, partial applied (totalAppliedVnd 50_000, charge 150_000) -> mainTotal 150_000
// 6. Post-payment phases (AWAITING_SUBMIT, IN_PREPARATION, READY_TO_CLOSE): checks sum chargeVnd

// 7. Owner rule: dine-in billed 3 items owing 150_000 + editable draft 1 item added 40_000
assertSummary(
    compactOrderSummary(state),
    titleKind = CompactOrderTitleKind.TABLE,
    tableLabel = "Bàn 1",
    itemCount = 4,
    mainTotalVnd = 150_000,
    unbilledDraftVnd = 40_000,
)

// 8. Dine-in nothing billed yet (baseChargeVnd 0, totalAppliedVnd 0, editable draft 40_000)
//    -> mainTotalVnd = 40_000, unbilledDraftVnd = 0

// 9. Dine-in checks all paid (baseCharge > 0, balance 0, applied > 0, no draft)
//    -> mainTotal = totalCharge, itemCount = allocations count

// 10. Withdrawn allocations are excluded; draft quantity uses max(1, quantity)
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.rules.CompactOrderSummaryTest"`
Expected: FAIL (unresolved reference).

- [ ] **Step 3: Implement `compactOrderSummary(state)`**

Rules (exact, from spec §6.1):
- `session = state.session`; `liveChecks = listLiveChecks(session)`; `draft = session?.draft?.takeIf { it.state == "EDITABLE" }`; `draftItems = draft?.items.orEmpty()`.
- `draftValue = draft?.estimate?.addedChargeVnd ?: draftSubtotal(draftItems)` (only when draft exists and has items; 0 otherwise).
- `baseCharge = liveChecks.sumOf { it.baseChargeVnd ?: it.chargeVnd }`; `totalCharge = liveChecks.sumOf { it.chargeVnd }`; `totalApplied = liveChecks.sumOf { it.totalAppliedVnd }`; `owed = liveChecks.filter { it.state == "OPEN" }.sumOf { it.balanceVnd }`; `billedValue = baseCharge > 0L || totalApplied > 0L` (mirrors `DineInPanel`'s `baseChargeVnd` / `totalAppliedVnd`).
- `nothingBilledYet = draftItems.isNotEmpty() && baseCharge == 0L && totalApplied == 0L`.
- `mainTotalVnd`:
  - `nothingBilledYet` -> `draftValue` (takeaway drafting, dine-in nothing billed yet)
  - else `liveChecks.isNotEmpty()`:
    - `state.phase` in `AWAITING_SUBMIT, IN_PREPARATION, READY_TO_CLOSE` -> `totalCharge`
    - else -> `if (totalApplied > 0L) totalCharge else owed`
  - else `0L`.
- `unbilledDraftVnd`: if `billedValue && draftItems.isNotEmpty()` -> `draftValue` else `0L`.
- `itemCount`: `liveChecks` non-withdrawn allocations `sumOf { maxOf(1, it.allocatedQuantity ?: 1) }` + `if (draft != null) draftItems.sumOf { maxOf(1, it.quantity) } else 0`.
- Title:
  - `session == null`: `DINE_IN_NO_TABLE` if `state.preferredMode == ServiceMode.DINE_IN` else `NEW_ORDER`
  - `!session.serviceNumber.isNullOrBlank()` -> `SERVICE_NUMBER` (serviceNumber = it)
  - `isDineIn(session)`: `TABLE` with `tableLabel = sessionTableLabel(session)` when `session.tables.any { it.name.isNotBlank() }` else `DINE_IN_NO_TABLE`
  - else `TAKEAWAY`
  - `tableLabel` non-null only for `TABLE`; `serviceNumber` non-null only for `SERVICE_NUMBER`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd apps/android; .\gradlew.bat :app:testDebugUnitTest --tests "com.laffy.openpos.feature.sales.rules.CompactOrderSummaryTest"`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/sales/rules/CompactOrderSummary.kt \
  apps/android/app/src/test/java/com/laffy/openpos/feature/sales/rules/CompactOrderSummaryTest.kt
git commit -m "feat(android): add compact order bar summary rules"
```

---

### Task 4: Compact `MenuPane` and `CompactOrderBar`

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/MenuPane.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/CompactOrderBar.kt`
- Modify: `apps/android/app/src/main/res/values/strings.xml`

**Interfaces:**
- Consumes: `rememberCompactWidth()`, `CompactOrderSummary` from Task 3, `formatVnd`, `sessionTableLabel`-style title kinds.
- Produces: `@Composable fun CompactOrderBar(summary: CompactOrderSummary, onOpenOrder: () -> Unit, modifier: Modifier = Modifier)`

- [ ] **Step 1: Add strings**

- `order_bar_open` = `Xem đơn`
- `order_bar_new` = `Đơn mới`
- `order_bar_draft_extra` = `+ nháp %1$s`

- [ ] **Step 2: Refactor `MenuPane.kt` for compact**

- Extract current search field + loading/empty/grid block into `private @Composable fun MenuContent(menu, effectiveCategoryId, isSearching, items, quantitiesByItemId, canSell, connected, onItemClick, imageLoader, serverUrl, columns: GridCells, modifier)`; `columns = GridCells.Fixed(2)` for expanded, `GridCells.Adaptive(minSize = 280.dp)` for compact.
- Extract `private @Composable fun CategoryTab(category, selected, onClick, modifier)` from `CategoryColumn`'s item (same Surface colors `secondaryContainer` / `surfaceContainerLow`, `Role.Tab`, `heightIn(min = 48.dp)`, `titleSmall`).
- `MenuPane`:
  - `val compact = rememberCompactWidth()`
  - compact: `Column(modifier)` with search field (padding start/end `lg`, top `md`), then `CategoryChipRow(...)` = `LazyRow(contentPadding = PaddingValues(horizontal = PosSpacing.lg), horizontalArrangement = Arrangement.spacedBy(PosSpacing.sm), modifier = Modifier.padding(top = PosSpacing.sm))` with `CategoryTab` per category (`maxLines = 1`, horizontal padding `14.dp`, `fillMaxWidth` not applied), then `MenuContent(columns = GridCells.Adaptive(280.dp), modifier = Modifier.weight(1f).fillMaxWidth())`.
  - expanded: existing `Row { CategoryColumn(...); Column(weight 1f) { search; MenuContent(Fixed(2)) } }`.
- Add `@Preview(widthDp = 360, heightDp = 520)` with sample categories/items and `@Preview(widthDp = 960, heightDp = 520)` for expanded (use a small static sample list; no network).

- [ ] **Step 3: Create `CompactOrderBar.kt`**

`Surface(color = MaterialTheme.colorScheme.surfaceContainer, modifier = modifier.fillMaxWidth())` with `HorizontalDivider` on top, `Row(verticalAlignment = CenterVertically, modifier = Modifier.fillMaxWidth().padding(PosSpacing.md))`:
- Left `Column(weight(1f))`:
  - title line: `NEW_ORDER` -> `order_bar_new`; `TAKEAWAY` -> `sales_order_takeaway`; `SERVICE_NUMBER` -> `sales_order_number` with `summary.serviceNumber`; `DINE_IN_NO_TABLE` -> `dine_in_no_table`; `TABLE` -> `summary.tableLabel.orEmpty()`; `titleMedium`, 1 line ellipsis.
  - second line: `stringResource(R.string.sales_order_item_count, summary.itemCount)` (`bodySmall`, `onSurfaceVariant`); when `summary.unbilledDraftVnd > 0L` append ` · ` + `stringResource(R.string.order_bar_draft_extra, formatVnd(summary.unbilledDraftVnd))`.
- Right: `Text(formatVnd(summary.mainTotalVnd), style = MaterialTheme.typography.monoTitleMedium, maxLines = 1)` (never ellipsize: allow the text to take needed width; title column has `weight(1f)`), then `TextButton`/`FilledTonalButton` `onOpenOrder` with label `order_bar_open`, `heightIn(min = PosSpacing.touchTarget)`, `contentPadding` horizontal `md`.
- Previews at `widthDp = 360`: empty NEW_ORDER, takeaway with 3 items/166_000, dine-in `Bàn 1` with `unbilledDraftVnd = 40_000`.

- [ ] **Step 4: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 5: Commit**

```bash
git add apps/android/app/src/main/res/values/strings.xml \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/MenuPane.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/CompactOrderBar.kt
git commit -m "feat(android): compact menu pane and order bar"
```

---

### Task 5: Extract order panel content, add `OrderSheet`, wire compact sales screen

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt`
- Create: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderSheet.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt`
- Modify: `apps/android/app/src/main/res/values/strings.xml` (`order_sheet_title` = `Đơn hàng`, `order_sheet_back` = `Quay lại thực đơn`)

**Interfaces:**
- Consumes: `rememberCompactWidth()`, `compactOrderSummary(state)`, `CompactOrderBar`, `MenuPane`.
- Produces:
  - `@Composable fun OrderPanelPane(modifier: Modifier = Modifier, content: @Composable () -> Unit)` in `OrderPanel.kt` — `Row(modifier.width(ORDER_PANEL_WIDTH).fillMaxHeight()) { VerticalDivider(); Surface(color = surfaceContainerLowest, modifier = Modifier.weight(1f).fillMaxHeight()) { content() } }`
  - `@Composable fun OrderPanelContent(...)` — same parameter list as current `OrderPanel` minus pane wrapping (`modifier: Modifier = Modifier`), containing the current dine-in/takeaway dispatch (moved as-is).
  - `@Composable fun OrderSheet(onClose: () -> Unit, content: @Composable () -> Unit, modifier: Modifier = Modifier)` in `OrderSheet.kt` — `BackHandler(onBack = onClose)`; `Surface(color = surfaceContainerLowest, modifier = modifier.fillMaxSize())`; `Column(fillMaxSize) { Row(verticalAlignment = CenterVertically, padding start sm, end lg, top sm, bottom sm) { IconButton(onClick = onClose, modifier = Modifier.sizeIn(minWidth = PosSpacing.touchTarget, minHeight = PosSpacing.touchTarget)) { Icon(painterResource(R.drawable.ic_arrow_back), contentDescription = stringResource(R.string.order_sheet_back)) }; Text(stringResource(R.string.order_sheet_title), style = titleLarge, maxLines = 1, weight(1f)) }; HorizontalDivider(); Box(Modifier.weight(1f).fillMaxWidth()) { content() } }`.

- [ ] **Step 1: Split `OrderPanel.kt`**

Move the current `Row(modifier.width(ORDER_PANEL_WIDTH)...)` chrome into `OrderPanelPane`, and move the inner `Surface` + dine-in/takeaway dispatch into `OrderPanelContent(...)` with all existing parameters. Delete the old `OrderPanel` entry point (only `SalesScreen` calls it).

- [ ] **Step 2: Create `OrderSheet.kt`** as specified above. No animation library needed; optional short `AnimatedVisibility` slide/fade if trivial, but static is acceptable.

- [ ] **Step 3: Update `SalesScreen.kt`**

- `val compact = rememberCompactWidth()` near the top-level state (next to `selectedCategoryId`, `searchQuery`).
- `var orderSheetOpen by rememberSaveable { mutableStateOf(false) }`; `LaunchedEffect(currentSessionId) { orderSheetOpen = false }`.
- Define once (before the root `Box`) the panel lambda:
  ```kotlin
  val orderPanelContent: @Composable (Modifier) -> Unit = { panelModifier ->
      OrderPanelContent(state = state, showInlineNotice = activePickerTarget == null, ...all current OrderPanel args..., modifier = panelModifier)
  }
  ```
  (same callback bodies currently passed to `OrderPanel`, including `onLineClick`, `onSelectTableClick`, etc.).
- Inside the root `Box` → `Column`: replace the current `Row(weight(1f)) { MenuPane(...); OrderPanel(...) }`:
  - expanded: `Row(Modifier.weight(1f).fillMaxWidth()) { MenuPane(... weight(1f).fillMaxSize()); OrderPanelPane { orderPanelContent(Modifier.fillMaxSize()) } }`
  - compact: `Column(Modifier.weight(1f).fillMaxWidth()) { MenuPane(... weight(1f).fillMaxWidth()); CompactOrderBar(summary = compactOrderSummary(state), onOpenOrder = { orderSheetOpen = true }) }`
- Inside the root `Box`, right after the `Column` (so all workspace dialogs composed later stay above it):
  ```kotlin
  if (compact && orderSheetOpen) {
      OrderSheet(onClose = { orderSheetOpen = false }) {
          orderPanelContent(Modifier.fillMaxSize())
      }
  }
  ```
- Do not change dialog composition order; `overlayOpen` and `clearAndSetSemantics` stay as is for workspace dialogs.

- [ ] **Step 4: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 5: Commit**

```bash
git add apps/android/app/src/main/res/values/strings.xml \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderPanel.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderSheet.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/SalesScreen.kt
git commit -m "feat(android): compact sales screen with order sheet"
```

---

### Task 6: Compact Tables and Pending Orders screens

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrdersScreen.kt`
- Verify/modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt`

**Interfaces:**
- Consumes: `rememberCompactWidth()`.
- Produces: no new public APIs.

- [ ] **Step 1: `PendingOrdersScreen` header**

In the header toolbar, when `compact`:
- Stack: `Column(spacedBy(PosSpacing.sm)) { title FlowRow (weight(1f) removed -> fillMaxWidth); PosSearchField(value, onValueChange, placeholder, clearContentDescription, modifier = Modifier.fillMaxWidth()) }`
- expanded keeps the current `Row { FlowRow(weight 1f); PosSearchField(widthIn(240..320)) }`.
- Leave filter strip, list cards, and search behavior unchanged.

- [ ] **Step 2: `TablesScreen` compact check**

Add `@Preview(widthDp = 360, heightDp = 640)` (or inspect via a temporary preview) with sample tables, `shiftOpen = true`, unassigned order list. Fix only real overflow at 360dp:
- header stats already `FlowRow`;
- ensure `LazyVerticalGrid` keeps `GridCells.Adaptive(minSize = 200.dp)` (yields one column at 360dp);
- if any header row with a trailing action overflows, stack the action below on `rememberCompactWidth()`.

- [ ] **Step 3: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 4: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/pending/ui/PendingOrdersScreen.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/TablesScreen.kt
git commit -m "feat(android): compact tables and pending orders screens"
```

---

### Task 7: Compact Shift tab views

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosingReconciliationView.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt`

**Interfaces:**
- Consumes: `rememberCompactWidth()`.
- Produces: no new public APIs.

- [ ] **Step 1: `BlindOpenShiftContent` (`OpenShiftView.kt`)**

When compact:
- Opener/opened-at Row (two `OpenShiftInfoTile`s) -> `Column(spacedBy(PosSpacing.md))` with each tile `fillMaxWidth()`.
- Actions Row (Pay in / Pay out / Start reconciliation) -> `Column(spacedBy(PosSpacing.md)) { Row(weight 1f each) { Pay in; Pay out }; PosPrimaryButton(Start reconciliation, fillMaxWidth) }`. Expanded keeps the existing Row.

- [ ] **Step 2: `LiveOpenShiftContent` (`OpenShiftView.kt`)**

When compact:
- Outer `Row` (summary `weight(0.42f)` | `LiveActivityPanel` `weight(0.58f)`) -> `Column`:
  1. Summary card (no `verticalScroll` on compact, `fillMaxWidth()`); inside it: two `LiveHighlightTile`s stay in a Row (`weight(1f)` each); actions become `Row` of two `weight(1f)` buttons (Pay in / Pay out) + `PosPrimaryButton` full width below.
  2. `LiveActivityPanel(... modifier = Modifier.weight(1f).fillMaxWidth())`.
- Expanded unchanged.

- [ ] **Step 3: `ClosingReconciliationView` (`ClosingReconciliationView.kt`)**

When compact:
- `ClosingHeaderCard`: info column + close button Row -> `Column { infoColumn; CloseButton(fillMaxWidth) }`; button min height 48/52dp, label not truncated.
- KPI Row (4 `FrozenKpiCard`s) -> two Rows of two cards (`weight(1f)`, `height(IntrinsicSize.Min)`).
- `ComparisonCard` header Row (title/subtitle + action buttons) -> `Column { title/subtitle; Row { ComparisonActionButton(weight 1f, x2) } }`.
- Hide the 5-column header Row; render each `ComparisonDimensionRow` stacked: label + recheck hint; then three lines `Dự kiến`, `Quan sát`, `Chênh lệch` using existing strings with value right-aligned and `maxLines = 1` (no ellipsis on amount; label column can wrap); then status text/chip. Keep observed `—` when `observed == null`.
- Expanded unchanged.

- [ ] **Step 4: `ShiftDetailSections` / `ShiftDetailDialog`**

- `ShiftDetailDialog`: keep complete flow and dialog body as one scroll container; verify header (`ShiftDetailDialogHeader`) at compact: long title + open pill `Row` should wrap via `FlowRow` or keep title weight; action buttons in header (refresh/close) must remain ≥48dp and not clip.
- `ShiftDetailSections`:
  - KPI grid: when `compact` force the multi-row branch and cap rows at 2 tiles per row (two Rows of `weight(1f)` for the 5 tiles, last row may hold 1 or fill).
  - Any Row with 3+ columns of text/amounts in orders/unpaid/reconciliation lists: on compact render as a stacked block (primary label line, then `label: value` lines or 2-column rows) so amounts never wrap or truncate.
  - Metadata 2-card rows in `ClosedShiftSummaryDialog` stay 2-up if values fit at 312dp (amounts `monoBodySmall/Medium`); otherwise stack into one column.

- [ ] **Step 5: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 6: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/OpenShiftView.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ClosingReconciliationView.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailSections.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ShiftDetailDialog.kt
git commit -m "feat(android): compact shift views and reconciliation layout"
```

---

### Task 8: Compact Shift dialogs

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashAmountEditor.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/DenominationGrid.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/CashMovementDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/QrObservationDialog.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/ManagerApprovalDialog.kt`
- Verify/modify: `CashCountDialog.kt`, `OpenShiftDialog.kt`, `CloseShiftDialog.kt`, `ClosedShiftSummaryDialog.kt`, `CompletedSaleDetailDialog.kt`

**Interfaces:**
- Consumes: `rememberCompactWidth()`, existing `PosNumericKeypad`, `PinEntryPad`, `PosChoiceTile`, `PosDialogSurface`.
- Produces: no new public APIs.

- [ ] **Step 1: `CashAmountEditor` + `DenominationGrid`**

- `CashAmountEditor`: on compact, in DIRECT mode stack the amount card above the `PosNumericKeypad` (no side-by-side Row); keypad `keyHeight = 56.dp`, `keySpacing = PosSpacing.sm`; scrollable container stays the dialog body.
- `DenominationGrid`: on compact render `columns = 1` (nine denomination rows, `weight(1f)` each row height unchanged); expanded keeps current grid columns.

- [ ] **Step 2: `CashMovementDialog` and `QrObservationDialog`**

- On compact, replace the body `Row` (form column `weight 1.25f`/`1.1f` | keypad `weight 0.95f`) with a single scrollable `Column`: form content first, then `PosNumericKeypad(keyHeight = 56.dp, keySpacing = PosSpacing.sm, modifier = Modifier.fillMaxWidth())`.
- Use `rememberScrollState()` inside the compact branch; make sure the dialog's height cap (`PosInTreeDialog` maxHeight) allows scrolling with the keypad below (content inside `weight(1f, fill = false)` scroll container).
- Footer Row unchanged (Cancel min 112dp + primary `weight(1f)`), button labels `maxLines = 1` without dropping primary label.
- Error banner stays above body.

- [ ] **Step 3: `ManagerApprovalDialog`**

- On compact, replace inner `Row` (form `weight(1f)` | PIN column `weight(1f)`) with `Column(spacedBy(PosSpacing.lg))`: description, login code field, PIN hint, error banner, PIN label + `PinEntryPad`, then the cancel/confirm Row.
- `PinEntryPad` uses compact key height: add optional `keyHeight: Dp = 64.dp`, `keySpacing: Dp = 10.dp` params on `PinPad`/`PinEntryPad` (Task 10 passes `56.dp`/`8.dp` for auth; here default `56.dp`/`8.dp` inside compact branch via params).

- [ ] **Step 4: Verify remaining shift dialogs at 360dp**

- `CashCountDialog`, `OpenShiftDialog`, `CloseShiftDialog` already have single-column scroll bodies; verify the embedded `CashAmountEditor`/`DenominationGrid` reflow and that footer secondary strips (`GuidedCashDiffStrip`, error banner) fit 312dp. Fix only overflow: e.g. `DiscrepancyDimensionCard` reason choices wrap (already FlowRow/Column), note field full width.
- `ClosedShiftSummaryDialog`: one scroll container; metadata rows and reconciliation table follow Task 7 stacked rules; check `ReconciliationTable` header/rows at 360dp.
- `CompletedSaleDetailDialog`: `SaleDetailLoadedBody` lines with 4+ columns (qty/name/price/discount) -> stacked or 2-column rows on compact; totals not truncated.

- [ ] **Step 5: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 6: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/shift/ui/
git commit -m "feat(android): compact shift dialogs"
```

---

### Task 9: Compact `PaymentDialog`

**Review:** per-task — money

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt`

**Interfaces:**
- Consumes: `rememberCompactWidth()`, `VietQrCode`, `PosNumericKeypad`, existing `CheckoutState`.
- Produces: no new public APIs; all existing callbacks unchanged.

- [ ] **Step 1: Cash collecting layout (`CollectingContent`)**

- On compact, replace the body `Row` (summary `weight(1f)` | keypad `weight(1f)`) with one scrollable `Column`: summary rows (total, tendered, change, quick-tender tiles `FlowRow`/Row), then the numeric keypad (`keyHeight = 56.dp`, `keySpacing = PosSpacing.sm`). Method switch Row stays above; footer confirm button stays.
- Amounts (`monoHeadlineSmall`/`monoTitleMedium`) must not ellipsize; quick tender tiles wrap into multiple lines.

- [ ] **Step 2: VietQR collecting layout (`PaymentQr.Ready`)**

- On compact, replace the side-by-side Row (QR | transfer info) with `Column`: `VietQrCode` centered at `200.dp`, then the transfer info column (`fillMaxWidth`). Info text (amount, content, bank) must wrap, never clip. Footer stays.

- [ ] **Step 3: Paid content**

- On compact, verify `PaidContent` header/amount rows and buttons at 312dp dialog width; stack any Row that would squeeze the amount or change-due text; buttons keep full-width/weighted layout with >=48dp targets.

- [ ] **Step 4: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 5: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/checkout/PaymentDialog.kt
git commit -m "feat(android): compact payment dialog"
```

---

### Task 10: Compact auth screens

**Review:** per-task — authentication

**Files:**
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SignInScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/LockScreen.kt`
- Modify: `apps/android/app/src/main/java/com/laffy/openpos/feature/auth/PinPad.kt`
- Verify: `apps/android/app/src/main/java/com/laffy/openpos/feature/connect/ConnectScreen.kt`

**Interfaces:**
- Consumes: `rememberCompactWidth()`, `PosSetupScreen` (already scrolls + `imePadding`).
- Produces: `PinPad(...)` and `PinEntryPad(...)` gain optional `keyHeight: Dp = 64.dp`, `keySpacing: Dp = 10.dp` forwarded to `PosNumericKeypad`.

- [ ] **Step 1: `PinPad` parameters**

Add `keyHeight: Dp = 64.dp` and `keySpacing: Dp = 10.dp` to `PinPad`, pass to `PosNumericKeypad`; add the same two params to `PinEntryPad` and forward them.

- [ ] **Step 2: `SignInScreen` compact order**

- `val compact = rememberCompactWidth()`; when compact render in a `Column(spacedBy(PosSpacing.lg))` (instead of `Row`): brand heading, login code field, PIN hint, error banner, `PinEntryPad(..., keyHeight = 52.dp, keySpacing = 8.dp, modifier = Modifier.fillMaxWidth())`, primary sign-in button, secondary actions (change server), server summary.
- Expanded keeps the two-column Row unchanged.

- [ ] **Step 3: `LockScreen` compact order**

- When compact render `Column(spacedBy(PosSpacing.lg))`: brand heading, display name + login code, PIN hint, error banner, `PinEntryPad(..., keyHeight = 52.dp, keySpacing = 8.dp, modifier = Modifier.fillMaxWidth())`, primary unlock button, sign-out button.
- Expanded keeps the current Row unchanged.

- [ ] **Step 4: Verify `ConnectScreen` at 360dp**

- It already uses `PosSetupScreen(maxWidth = 520.dp)`; ensure inputs/buttons use `fillMaxWidth` and `imePadding` behavior stays intact. Fix only overflowing rows.

- [ ] **Step 5: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 6: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/auth/SignInScreen.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/auth/LockScreen.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/auth/PinPad.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/connect/ConnectScreen.kt
git commit -m "feat(android): compact sign-in and lock screens"
```

---

### Task 11: Compact remaining dialogs

**Files:**
- Modify as needed (only where 360dp preview overflows):
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ManualDiscountDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui/ZeroDiscountConfirmDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/ItemPickerDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/OpenTableDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui/SessionPickerDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/ChangeTablesDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/MergeSessionDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/WithdrawRoundDialog.kt`
  - `apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui/CancelUnitDialog.kt`

**Interfaces:**
- Consumes: `rememberCompactWidth()`, existing dialog components.
- Produces: no new public APIs.

- [ ] **Step 1: Add 360dp previews / inspect each dialog**

For each dialog, verify at dialog body width ≈ 312dp (`360dp - 2*24dp`):
- body has a single scroll container (`weight(1f, fill = false)` + `verticalScroll` or list); footer stays pinned and buttons keep >=48dp targets;
- any Row of 2+ weighted tiles/fields/buttons either fits at 312dp (short labels, mono amounts) or stacks to a Column on compact;
- `ManualDiscountDialog`: `%`/`đ` mode Row + quick chips row fit (chips can wrap via `FlowRow`); amount field full width; reason field full width; footer buttons fit.
- `ZeroDiscountConfirmDialog`: header/body already Column; confirm/cancel Row keeps primary weight and secondary min width >= 96dp.
- `OrderNoteDialog`: text field fills width, counter + buttons fit.
- `ItemPickerDialog`: modifier chips `FlowRow`, option rows full width; footer (quantity/price/CTA) stacks price above CTA on compact if the Row squeezes the price.
- Dialog tables/session pickers: lists already single column; verify footers.

- [ ] **Step 2: Apply only the overflow fixes found**

Stack rows with `rememberCompactWidth()` branches or `FlowRow`; keep expanded branches identical.

- [ ] **Step 3: Verify compile**

Run: `cd apps/android; .\gradlew.bat :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 4: Commit**

```bash
git add apps/android/app/src/main/java/com/laffy/openpos/feature/discount/ui \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/OrderNoteDialog.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/sales/ui/ItemPickerDialog.kt \
  apps/android/app/src/main/java/com/laffy/openpos/feature/tables/ui \
  apps/android/app/src/main/java/com/laffy/openpos/feature/dinein/ui
git commit -m "feat(android): compact remaining POS dialogs"
```

---

### Task 12: Docs update and end-to-end verification

**Files:**
- Modify: `apps/android/AGENTS.md` (Orientation & Fullscreen section: no orientation lock; compact-width layout rules, breakpoint, shell, order sheet, new files)
- Modify: `docs/superpowers/specs/2026-12-30-android-pos-phone-portrait-design.md` status line to `implemented`
- Optional: `docs/superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md` note that "Landscape only" is superseded for phones.

**Interfaces:**
- Consumes: everything from Tasks 1–11.
- Produces: none.

- [ ] **Step 1: Run unit tests, lint, and debug build**

Run from `apps/android`:
- `.\gradlew.bat :app:testDebugUnitTest` → all tests PASS (including `WindowLayoutTest`, `CompactOrderSummaryTest`).
- `.\gradlew.bat :app:lintDebug` → 0 errors, 0 `UnusedResources` (removed `rotate_to_landscape`; new strings used).
- `.\gradlew.bat :app:assembleDebug` → BUILD SUCCESSFUL.

- [ ] **Step 2: Emulator visual pass (no instrumented tests)**

Install the debug APK on an emulator; verify with screenshots in a 360×640 (and 412×915) portrait AVD and a 960×600 landscape tablet AVD:
1. Shell: compact top bar (`Thu ngân`, `Khóa máy`) + 4-tab bottom bar with labels/badges; expanded shows old `PosTopBar` and no bottom bar.
2. Sales compact: search + category chip rail (select category, search clears filter), 1-column item cards, order bar updates count/total as items are added.
3. Empty order bar shows `Đơn mới` / `0 món` / `0 đ`; tap `Xem đơn` → sheet opens; Back closes sheet, state kept.
4. Takeaway: add items, open sheet, mode switch, note, discount, checkout → payment dialog cash (keypad below summary) completes; paid → closed; VietQR layout (QR above info) renders.
5. Dine-in: select table, add draft → `Chưa có bàn`/table label; send to bar, add second-round draft on same table → bar shows billed total, whole-table item count, `+ nháp` line; open sheet, Back returns to menu; workspace dialog from sheet closes first on Back, then sheet.
6. Tables: grid 1 column, open table dialog, unassigned strip.
7. Pending orders: header stacks title above full-width search; cards single column.
8. Shift: open shift view (pay in/out stack, start reconciliation), cash count (denomination 1 column, direct keypad stacked), cash movement, QR observation, manager approval (form above PIN), close shift, shift detail (2-up KPIs, stacked rows), closed summary, completed sale detail — no truncated amounts.
9. Sign-in and lock screens: stacked layout, PIN pad fits with keyboard, unlock works.
10. Rotate/resize on tablet AVD across 600dp boundary: app switches layout without losing draft/order state.
11. Confirm `rotate_to_landscape` cover no longer exists; portrait phone shows the app directly.

- [ ] **Step 3: Commit docs**

```bash
git add apps/android/AGENTS.md \
  docs/superpowers/specs/2026-12-30-android-pos-phone-portrait-design.md \
  docs/superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md
git commit -m "docs(android): document compact phone portrait layout"
```

---

## Self-Review Notes

- **Spec coverage:** §4 → Task 1; §5.1 → Task 1; §5.2 → Task 2; §6.1 → Tasks 3, 4, 5; §6.2 → Task 5; §7 tables/pending → Task 6; §7 shift views → Task 7; §7 shift dialogs → Task 8; §8 auth → Task 10; §8 payment → Task 9; §8 remaining dialogs → Task 11; §9 previews/strings → embedded in Tasks 2, 4, 5, 10; §10 verification/docs → Task 12.
- **Type consistency:** `CompactOrderSummary` fields, `compactOrderSummary(state)`, `OrderPanelContent`, `OrderPanelPane`, `OrderSheet`, `PosCompactTopBar`, `PosBottomBar`, `rememberCompactWidth`, `isCompactWidth`, `PinPad(keyHeight, keySpacing)` are used with identical names/signatures in all tasks that reference them.
- **No `**Review:**` mark** on layout-only tasks; money (`CompactOrderSummary`, `PaymentDialog`) and authentication (`SignInScreen`/`LockScreen`/`PinPad`) tasks are marked for per-task review.
