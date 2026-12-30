# Web Report Shell, Date Range, and Sales Shift Inspector Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Unify the nine report views behind one Report Page Shell, one UTC-safe date-range/midnight-clock module, shared report-query/download helpers, and one Sales Shift Inspector; remove dead legacy gross-profit files and cross-slice imports.

**Architecture:** Neutral `lib/date-range.ts`, `lib/report-query.ts`, `lib/download-blob.ts`, and `components/reports/{report-page-shell,reports-toolbar}.tsx` hold shared primitives without importing slice endpoints. Core POS reports and Inventory reports keep separate endpoint hooks, error translators, export configs, and pure PrintDocument builders. `features/reports/components/shift-inspector.tsx` unifies closed-shift drawer inspection and live-shift modal inspection, conditionally appending closed-shift reconciliation audit blocks.

**Tech Stack:** TypeScript, React 19, TanStack Router, TanStack Query v5, zustand, `bun test`, `oxlint`, Vite.

**Spec:** `docs/superpowers/specs/2026-12-30-web-reports-shell-design.md`

## Global Constraints

- Edit `apps/web` only; no server/android/guest/generated-client edits and no new dependencies.
- Preserve ADR-086 / ADR-088 / ADR-089: reports and inventory-reports keep separate endpoints, capabilities, export sections, error formatters, and pure `PrintDocument` builders.
- Do not edit `features/pos/**`, `features/pending-orders/**`, `features/staff/**`, `lib/command.ts`, `stores/use-manager-approval-store.ts`, realtime, or server code. The only `features/shift` change allowed is the `open-shift-dashboard.tsx` import/call-site swap to `SalesShiftInspector`.
- Delete obsolete files/symbols completely: no shims, aliases, re-exports, or dead code.
- Keep required web checks passing after the last edit:
  - `bun run --cwd apps/web lint`
  - `bun run --cwd apps/web test`
  - `bun run --cwd apps/web build`

## Review Focus

1. A range spanning a DST transition counts calendar days from UTC date keys, never local millisecond differences (e.g. 2026-03-07→2026-03-09 is 3 days in any timezone).
2. Report print/export guards: missing range/report, fetching, or in-flight print/export never double-fire; busy state always resets on failure.
3. Closed-shift `GET /shifts/:shiftId` is never requested for OPEN/CLOSING live shifts; CLOSED shifts/drawers append reconciliation audit blocks.
4. Inventory-reports has zero imports from deleted `gross-profit-report.tsx`, `gross-profit-chart.tsx`, or `inventory/lib/report-range.ts`.
5. `useReportQuery` keeps `keepPreviousData`, enabled only for a non-null range, and each slice keeps its own endpoint hook/error translator.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/lib/date-range.ts` | Create | UTC-safe calendar keys/day count/iteration, ranges, report search/range resolution, local/Vietnam midnight clocks, `useMidnightRollover` |
| `apps/web/src/lib/date-range.test.ts` | Create | Migrated report range tests + UTC/DST + clock tests |
| `apps/web/src/lib/report-query.ts` | Create | `useReportQuery` + `ReportApiParams`/result types |
| `apps/web/src/lib/download-blob.ts` | Create | `downloadBlobFile` Blob DOM download helper |
| `apps/web/src/lib/download-blob.test.ts` | Create | Blob anchor/click/revoke test |
| `apps/web/src/components/reports/reports-toolbar.tsx` | Create (moved) | Presentational toolbar |
| `apps/web/src/components/reports/report-page-shell.tsx` | Create | `useReportPage`, `useReportShell`, `ReportPageShell`, `printReportDocument`, `exportReportFile`, types |
| `apps/web/src/components/reports/report-page-shell.test.tsx` | Create | Shell interface tests (print busy/error, export, retry, states) |
| `apps/web/src/features/reports/lib/format.ts` | Create | `formatDeltaPct`, `formatPercent`, `formatReportTimestamp`, `formatDurationSeconds`, `formatSignedVND` |
| `apps/web/src/features/reports/lib/format.test.ts` | Create | Migrated formatting assertions + signed VND |
| `apps/web/src/features/reports/lib/period.ts` | Delete | Replaced by `lib/date-range.ts` + `lib/format.ts` |
| `apps/web/src/features/reports/lib/period.test.ts` | Delete | Range tests → `lib/date-range.test.ts`; format tests → `format.test.ts` |
| `apps/web/src/features/reports/lib/use-midnight-rollover.ts` | Delete | Folded into `lib/date-range.ts` |
| `apps/web/src/features/inventory/lib/report-range.ts` | Delete | Split to `lib/date-range.ts`, `inventory/lib/range.ts`, `inventory-reports/lib/report-data.ts` |
| `apps/web/src/features/inventory/lib/report-range.test.ts` | Delete | Split to `lib/date-range.test.ts`, `inventory/lib/range.test.ts`, `inventory-reports/lib/report-data.test.ts` |
| `apps/web/src/features/inventory/lib/range.ts` | Create | Inventory presets/custom range adapter using shared builders |
| `apps/web/src/features/inventory/lib/range.test.ts` | Create | Inventory range/DST/limit tests |
| `apps/web/src/features/inventory/components/range-picker.tsx` | Create | `RangePicker` + props moved from deleted gross-profit report |
| `apps/web/src/features/inventory/components/range-picker.test.tsx` | Create | Moved `RangePicker` SSR test |
| `apps/web/src/features/inventory/components/gross-profit-report.tsx` | Delete | Dead `GrossProfitReport` + moved live parts |
| `apps/web/src/features/inventory/components/gross-profit-chart.tsx` | Delete | Dead `GrossProfitChart` |
| `apps/web/src/features/inventory/components/gross-profit-components.test.tsx` | Delete | Tests distributed to surviving modules |
| `apps/web/src/features/inventory/lib/bar-geometry.ts` | Delete | Dead chart-only helper |
| `apps/web/src/features/inventory/components/recipes-view.tsx` | Delete | Dead `RecipesRouteView` pass-through |
| `apps/web/src/features/inventory/components/use-period.ts` | Modify | Shared rollover + new range/RangePicker imports |
| `apps/web/src/features/inventory/components/ledger-lists.tsx`, `stock-card-sheet.tsx` | Modify | Import `RangePicker` from `./range-picker` |
| `apps/web/src/features/inventory/api/use-inventory.ts` | Modify | Delete `useGrossProfit` + unused gross-profit imports; shared params/type |
| `apps/web/src/features/inventory/lib/{stock,stock-card,receipt-draft}.ts` | Modify | Shared date-range imports/params/type |
| `apps/web/src/routes/_app/manage/recipes.tsx` | Modify | Render `CostingView` directly |
| `apps/web/src/features/inventory-reports/components/gross-profit-sections.tsx` | Create | `GrossProfitKpis`, `ReportWarnings`, `ReportItemsTable` |
| `apps/web/src/features/inventory-reports/components/gross-profit-sections.test.tsx` | Create | Moved live gross-profit section tests |
| `apps/web/src/features/inventory-reports/lib/report-data.ts` | Create | `toFigures`, `fillDays`, `toReportItems`, warnings, `disabledNotices`, `REFUND_NOTE`, `EMPTY_FIGURES`, types |
| `apps/web/src/features/inventory-reports/lib/report-data.test.ts` | Create | Moved transform tests |
| `apps/web/src/features/reports/api/use-reports.ts` | Modify | `useReportQuery` wrappers + `reportExportConfig` |
| `apps/web/src/features/inventory-reports/api/use-inventory-reports.ts` | Modify | `useReportQuery` wrappers + `inventoryReportExportConfig` + `downloadBlobFile` |
| `apps/web/src/features/reports/components/{overview,products,operations,promotions-report,shifts}-view.tsx` | Modify | Delegate to shell |
| `apps/web/src/features/reports/components/reports-toolbar.tsx` | Delete | Moved to `components/reports/` |
| `apps/web/src/features/inventory-reports/components/{stock-movement,gross-profit-report,purchasing,shrinkage}-view.tsx` | Modify | Delegate to shell; import moved transforms/sections |
| `apps/web/src/features/reports/components/shift-detail-sections.tsx` | Modify | Add `ShiftSalesSummarySection`, shared `formatShiftStaff`/`formatSignedVND` |
| `apps/web/src/features/reports/components/shift-inspector.tsx` | Create | `SalesShiftInspector`, `SalesShiftInspectorContent`, `ClosedShiftReconciliation`, shared analytics |
| `apps/web/src/features/reports/components/shift-detail-drawer.tsx`, `shift-detail-modal.tsx` | Delete | Consolidated into shift inspector |
| `apps/web/src/features/reports/components/shift-inspector.test.tsx` | Create | Open/closing/closed with reconciliation audit |
| `apps/web/src/features/reports/components/reports-views.test.tsx`, `shift-detail-modal.test.tsx`, `overview-view.test.tsx`, `promotions-report-view.test.tsx` | Modify | Updated imports/names/assertions |
| `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`, `api/use-inventory-reports.test.ts` | Modify | Updated imports/assertions |
| `apps/web/src/features/history/lib/period.ts` | Modify | Delegate VN fixed-offset math to shared helpers |
| `apps/web/src/features/history/lib/period.test.ts` | Keep | Existing assertions green |
| `apps/web/src/features/shift/components/open-shift-dashboard.tsx` | Modify | Import/call `SalesShiftInspector` |
| `apps/web/src/routes/_app/manage/reports.tsx`, `features/manage/components/manage-sidebar.tsx` | Modify | Import `validateReportSearch` from `lib/date-range` |
| `apps/web/src/routes/_app/manage/recipes.tsx` | Modify | Import `CostingView` |

---

### Task 1: Shared date range and midnight clock

**Files:**
- Create: `apps/web/src/lib/date-range.ts`, `apps/web/src/lib/date-range.test.ts`
- Modify: `apps/web/src/features/history/lib/period.ts`, `apps/web/src/features/reports/**`, `apps/web/src/routes/_app/manage/reports.tsx`, `apps/web/src/features/manage/components/manage-sidebar.tsx`
- Delete: `apps/web/src/features/reports/lib/period.ts`, `period.test.ts`, `use-midnight-rollover.ts`

**Interfaces:**
- Produces the full `lib/date-range.ts` interface in spec §5.1.
- History `periodRange`/`msUntilNextLocalDay`/`localDateValue` behavior unchanged while calling shared `dayStartAtOffset`/`dateKeyAtOffset`/`dateKeyToOffsetMidnightMs`/`msUntilNextDayAtOffset`/`DAY_MS`/`VIETNAM_UTC_OFFSET_MINUTES`.
- Report formatting functions move to `features/reports/lib/format.ts` with identical existing behavior.

- [ ] **Step 1: Write failing shared date-range tests**

Create `apps/web/src/lib/date-range.test.ts` migrating `features/reports/lib/period.test.ts` range/search/view cases and adding:
- `validateReportSearch` accepts/strips as before; `resolveReportView` chart default/table.
- `resolveReportRange` defaults today, yesterday across year boundary, 7d/30d, month/last_month leap/year boundary, custom missing/reversed/>366; 366 accepted.
- `calendarDayCountFromKeys("2026-03-07","2026-03-09") === 3` and `"2026-10-31"→"2026-11-02" === 3`, `"2024-02-28"→"2024-03-01" === 3`, `"2025-11-28"→"2026-11-28" === 366`.
- `calendarDayCount(new Date(2026, 2, 7), new Date(2026, 2, 9)) === 3` and `buildDateRange(new Date(2026,2,7), new Date(2026,2,9))` → `{fromKey:"2026-03-07", toKey:"2026-03-09", dayCount:3}` with `to` = local `new Date(2026,2,10)`.
- `dateKeysInRange("2026-03-07","2026-03-09")` = `["2026-03-07","2026-03-08","2026-03-09"]`; reversed → `[]`.
- `toReportApiParams` RFC3339 + offset expectation (same as old period test).
- `msUntilNextLocalMidnight(new Date(2026, 11, 13, 23, 30)) === 30*60*1000`; local midnight + diff lands on next local date.
- Vietnam helpers: `dateKeyAtOffset(new Date("2026-12-13T17:30:00Z"), 420) === "2026-12-14"`; `dayStartAtOffset(new Date("2026-12-13T17:30:00Z"), 420)` = `Date.UTC(2026,11,14) - 420*60_000`; `msUntilNextDayAtOffset(new Date("2026-12-13T16:30:00Z"), 420) === 30*60*1000`; `dateKeyToOffsetMidnightMs("2026-12-01", 420)` = `Date.UTC(2026,11,1) - 420*60_000`; invalid key → `null`.

- [ ] **Step 2: Run new test file and confirm RED**

Run: `bun test apps/web/src/lib/date-range.test.ts`
Expected: FAIL — module `./date-range` not found.

- [ ] **Step 3: Implement `lib/date-range.ts` per spec §5.1**

Use `Date.UTC(year, month-1, day)` for key validation/day counting/iteration; `localMidnight`/`addDays` use local components; `resolveReportRange` preserves existing error strings and `REPORT_PRESETS` labels; `useMidnightRollover` uses `msUntilNextLocalMidnight(currentDate()) + 1000` and `dateKey(currentDate())` state.

- [ ] **Step 4: Move report formatters and history delegation**

Create `features/reports/lib/format.ts` with `formatDeltaPct`, `formatPercent`, `formatReportTimestamp`, `formatDurationSeconds`, `formatSignedVND` (existing drawer logic: null/non-finite → `—`, >0 → `+${formatVND(diff)}`, else `formatVND(diff)`). Create `features/reports/lib/format.test.ts` with migrated delta/pct tests + signed VND (`+20.000 ₫`, `-20.000 ₫`, `0 ₫`, `—`). Rewrite `history/lib/period.ts` to import shared helpers (same exported names); delete `reports/lib/period.ts`, `period.test.ts`, `use-midnight-rollover.ts`; update every importer to `@/lib/date-range` / `../lib/format` / `@/features/reports/lib/format` as appropriate.

- [ ] **Step 5: Run targeted tests and type-check**

Run: `bun test apps/web/src/lib/date-range.test.ts apps/web/src/features/reports/lib/format.test.ts apps/web/src/features/history/lib/period.test.ts`
Expected: PASS.
Run: `bun run --cwd apps/web build` — expect failures only for imports still pointing at deleted `period`/`use-midnight-rollover`; fix all.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/lib/date-range.ts apps/web/src/lib/date-range.test.ts apps/web/src/features/reports/lib/format.ts apps/web/src/features/reports/lib/format.test.ts apps/web/src/features/history/lib/period.ts apps/web/src/routes/_app/manage/reports.tsx apps/web/src/features/manage/components/manage-sidebar.tsx
git add -u apps/web/src/features/reports
git commit -m "refactor(web): add shared UTC-safe date range and midnight clock"
```

---

### Task 2: Inventory range adapter, moved gross-profit code, and dead legacy removal

**Files:**
- Create: `apps/web/src/features/inventory/lib/range.ts`, `inventory/lib/range.test.ts`, `inventory/components/range-picker.tsx`, `inventory/components/range-picker.test.tsx`, `inventory-reports/lib/report-data.ts`, `inventory-reports/lib/report-data.test.ts`, `inventory-reports/components/gross-profit-sections.tsx`, `inventory-reports/components/gross-profit-sections.test.tsx`
- Modify: `inventory/components/use-period.ts`, `inventory/components/{ledger-lists,stock-card-sheet}.tsx`, `inventory/api/use-inventory.ts`, `inventory/lib/{stock,stock-card,receipt-draft}.ts`, `routes/_app/manage/recipes.tsx`, `inventory-reports/components/{gross-profit-report-view,purchasing-view,shrinkage-view,stock-movement-view}.tsx`
- Delete: `inventory/lib/report-range.ts`, `inventory/lib/report-range.test.ts`, `inventory/components/gross-profit-report.tsx`, `inventory/components/gross-profit-chart.tsx`, `inventory/components/gross-profit-components.test.tsx`, `inventory/lib/bar-geometry.ts`, `inventory/components/recipes-view.tsx`

**Interfaces:**
- Consumes `DateRange`, `buildDateRange`, `dateKey`, `parseDateKey`, `calendarDayCountFromKeys`, `currentDate`, `useMidnightRollover`, `toReportApiParams` from `@/lib/date-range`.
- `inventory/lib/range.ts` produces `RangePreset = "today" | "7d" | "month" | "custom"`, `RANGE_PRESETS`, `MAX_REPORT_DAYS`, `rangeForPreset(preset, now): DateRange`, `rangeForDates(fromKey, toKey): {ok:true;range:DateRange}|{ok:false;error:string}` (same Vietnamese error strings as old `report-range.ts`).
- `inventory-reports/lib/report-data.ts` produces `Figures`, `EMPTY_FIGURES`, `toFigures`, `DayPoint`, `fillDays(range: DateRange, days)`, `completenessWarning`, `disabledNotices`, `REFUND_NOTE`, `ReportItemRow`, `toReportItems`. `fillDays` produces every day from `dateKeysInRange(range.fromKey, range.toKey)`.
- `inventory-reports/components/gross-profit-sections.tsx` exports `GrossProfitKpis`, `ReportWarnings`, `ReportItemsTable` (same markup as old live components).
- `inventory/components/range-picker.tsx` exports `RangePickerProps`, `RangePicker` (same markup).

- [ ] **Step 1: Write failing tests**

`inventory/lib/range.test.ts`:
- presets `today`/`7d`/`month` match old keys; `rangeForPreset("7d", new Date(2026, 11, 3, 9))` → `2026-11-27`..`2026-12-03`.
- `rangeForDates("2026-11-01","2026-11-01")` ok; bad/reversed/too-long return exact old errors; `rangeForDates("2025-11-28","2026-11-28").ok === true` (366).
- DST safety: `rangeForDates("2026-03-07","2026-03-09")` → `ok` and `range.dayCount === 3`; `rangeForDates("2026-10-31","2026-11-02")` → dayCount 3.

`inventory-reports/lib/report-data.test.ts` migrating old `report-range.test.ts` transforms cases (`toFigures`, `fillDays`, `completenessWarning`, `disabledNotices`, `REFUND_NOTE`, `toReportItems`) with `fillDays` using shared range from `rangeForPreset`.

`inventory-reports/components/gross-profit-sections.test.tsx`: moved tests for `GrossProfitKpis`, `ReportWarnings`, `ReportItemsTable` from `gross-profit-components.test.tsx` (not `GrossProfitChart`/`barGeometry`).

`inventory/components/range-picker.test.tsx`: moved `RangePicker` preset/custom/error SSR test.

- [ ] **Step 2: Run new tests and confirm RED**

Run: `bun test apps/web/src/features/inventory/lib/range.test.ts apps/web/src/features/inventory-reports/lib/report-data.test.ts apps/web/src/features/inventory-reports/components/gross-profit-sections.test.tsx apps/web/src/features/inventory/components/range-picker.test.tsx`
Expected: FAIL — modules not found.

- [ ] **Step 3: Implement the moved/adapted modules and delete dead files**

Implement the interfaces above; move `GrossProfitKpis`/`ReportWarnings`/`ReportItemsTable` markup from `gross-profit-report.tsx`; move `RangePicker` markup from `gross-profit-report.tsx`; rewrite `use-period.ts` to use `useMidnightRollover`, `RangePicker` from `./range-picker`, and `inventory/lib/range.ts`; update `use-inventory.ts` (`useGrossProfit`, `selectReport`, gross-profit imports deleted; `useStockCard` uses `toReportApiParams`/`DateRange`); update `stock-card.ts` (`cardParams` uses `toReportApiParams`, `ReportRange`→`DateRange`), `stock.ts`/`receipt-draft.ts` (`dateKey`/`parseDateKey` from `@/lib/date-range`), ledger/stock-card components (`RangePicker` path); update `routes/_app/manage/recipes.tsx` to render `<CostingView />`; update inventory-reports views to import `disabledNotices` from `../lib/report-data` and gross-profit sections from `./gross-profit-sections`; delete the dead files.

- [ ] **Step 4: Update remaining test imports and run targeted tests/build**

Update `inventory-reports/components/inventory-reports-views.test.tsx`, `inventory-reports/api/use-inventory-reports.test.ts` to import `resolveReportRange` from `@/lib/date-range`; remove any deleted-symbol references. Run:
`bun test apps/web/src/features/inventory apps/web/src/features/inventory-reports`
Expected: PASS.
Run `bun run --cwd apps/web build`; fix type/import errors.

- [ ] **Step 5: Verify zero legacy imports**

Run: `grep -rn "report-range\|gross-profit-report\|gross-profit-chart\|bar-geometry\|RecipesRouteView\|useGrossProfit" apps/web/src`
Expected: no output.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/features/inventory apps/web/src/features/inventory-reports apps/web/src/routes/_app/manage/recipes.tsx
git add -u apps/web/src/features/inventory apps/web/src/features/inventory-reports
git commit -m "refactor(web): move live gross profit into inventory reports and delete legacy code"
```

---

### Task 3: `useReportQuery` and `downloadBlobFile` helpers

**Files:**
- Create: `apps/web/src/lib/report-query.ts`, `apps/web/src/lib/download-blob.ts`, `apps/web/src/lib/download-blob.test.ts`
- Modify: `apps/web/src/features/reports/api/use-reports.ts`, `apps/web/src/features/inventory-reports/api/use-inventory-reports.ts`, `apps/web/src/features/reports/api/use-reports.test.ts`, `apps/web/src/features/inventory-reports/api/use-inventory-reports.test.ts`

**Interfaces:**
- Produces `useReportQuery`, `ReportApiParams`, `ReportQueryConfig`, `ReportQueryState`, `ReportQueryResult` per spec §5.2.
- Produces `downloadBlobFile(blob: Blob, filename: string): void` per spec §5.3.
- `use-reports.ts` exports `reportExportConfig(section: Exclude<ReportExportSection,"all">): ReportExportConfig`; inventory API exports `inventoryReportExportConfig(section: Exclude<InventoryReportExportSection,"all">, sectionHint: string): ReportExportConfig` (both `ReportExportConfig` from `@/components/reports/report-page-shell`).
- All five report hooks (`useOverviewReport`, `useProductsReport` drop unused `enabled` parameter, `useShiftsReport`, `useOperationsReport`, `usePromotionsReport`) and four inventory hooks delegate to `useReportQuery`; `useShiftHandover`/`useShiftDetail` stay as-is.

- [ ] **Step 1: Write failing tests**

`download-blob.test.ts`: stub `document` (`createElement` returning anchor with `click` flag/style/remove, `body.appendChild`), `window.setTimeout`, and `URL.createObjectURL`/`revokeObjectURL`; assert anchor `download` filename, `href`, click called, removed, timeout revokes after 1000 ms; restore globals in `finally`. Assert SSR-less (`window` undefined) throws `"Trình duyệt không hỗ trợ tải xuống tập tin Excel."`.

Add to `use-inventory-reports.test.ts` or new `use-reports.test.ts` block: `inventoryReportExportConfig("purchasing", "hint")` returns labels/hint and `download(range,"all")`/`("section")` route to `all`/`purchasing` (mock `downloadInventoryReportsXLSX` via axios adapter or assert returned config + stub? Prefer exercising real endpoint via axios adapter asserting request `section` param and Blob download path with DOM stubs). Also add `reportExportConfig("shifts")` filename/section behavior through `downloadReportsXLSX` with axios adapter (or assert config labels + `download` invokes endpoint; use existing axios adapter pattern in `use-inventory-reports.test.ts`).

- [ ] **Step 2: Run and confirm RED**

Run: `bun test apps/web/src/lib/download-blob.test.ts`
Expected: FAIL — module not found.

- [ ] **Step 3: Implement helpers and refactor API modules**

Implement `downloadBlobFile` and `useReportQuery`; double-check `useReportQuery` does not import slice endpoints. Rewrite `use-reports.ts` and `use-inventory-reports.ts`:
- each query hook calls `useReportQuery((params, config) => useGetReportsXxx<Envelope, ApiError>(params, { query: config }), range, selectXxx)`;
- `downloadReportsXLSX`/`downloadInventoryReportsXLSX` build filename, fetch blob, map errors as before, and call `downloadBlobFile(blob, filename)`;
- add export config factories with existing labels/hints (moved `SECTION_EXPORT_META`: overview `"Tổng quan, theo ngày & theo giờ (3 sheet)"`, products `"Thực đơn, món bán & topping"`, shifts `"Ca làm việc & đối soát"`, operations `"Vận hành, KDS & thất thoát"`, promotions `"Chương trình khuyến mãi"`; all `"Xuất toàn bộ kỳ (7 sheet)"` / `"Tổng quan, ngày, giờ, món, ca, vận hành & khuyến mãi"`).

- [ ] **Step 4: Run targeted tests**

Run: `bun test apps/web/src/lib/download-blob.test.ts apps/web/src/features/reports/api apps/web/src/features/inventory-reports/api`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/lib/report-query.ts apps/web/src/lib/download-blob.ts apps/web/src/lib/download-blob.test.ts apps/web/src/features/reports/api apps/web/src/features/inventory-reports/api
git commit -m "refactor(web): share report query wrapper and blob download helper"
```

---

### Task 4: Report Page Shell and migrate all nine report views

**Files:**
- Create: `apps/web/src/components/reports/reports-toolbar.tsx`, `apps/web/src/components/reports/report-page-shell.tsx`, `apps/web/src/components/reports/report-page-shell.test.tsx`
- Modify: `apps/web/src/features/reports/components/{overview,products,operations,promotions-report,shifts}-view.tsx`, `apps/web/src/features/inventory-reports/components/{stock-movement,gross-profit-report,purchasing,shrinkage}-view.tsx`
- Modify tests: `features/reports/components/reports-views.test.tsx` (toolbar import), `overview-view.test.tsx`, `promotions-report-view.test.tsx`, `inventory-reports/components/inventory-reports-views.test.tsx` (toolbar import/props)
- Delete: `apps/web/src/features/reports/components/reports-toolbar.tsx`

**Interfaces:**
- Produces `ReportRoutePath`, `ReportPageState`, `ReportPageQuery`, `ReportExportConfig`, `ReportPrintContext`, `ReportShellConfig`, `ReportPageShellProps`, `useReportPage`, `useReportShell`, `ReportPageShell`, `printReportDocument`, `exportReportFile` per spec §5.4.
- Produces `ReportsToolbarProps` (presentational) per spec §5.5.

- [ ] **Step 1: Write failing shell tests**

Create `apps/web/src/components/reports/report-page-shell.test.tsx`:
- `useReportQuery`: render a Probe component (`renderToStaticMarkup`) calling `useReportQuery` with a fake `run` returning fixed query state; assert params `toReportApiParams(range)` for non-null range vs `{from:"",to:""}` + `enabled:false` for null; assert config `staleTime:30000`, `refetchOnWindowFocus:false`, `select` passed, `placeholderData: keepPreviousData`; assert result maps `data→report`, `null` fallback, error, refetch delegation.
- `printReportDocument`:
  - with `range`, `report`, `isPrinting:false`, `isFetching:false` → calls `build` with context (`storeName`, `storeAddress`, `storeHotline`, `periodLabel: range.label`, `printedBy`, `report`), `print(doc, "a4")`, `setPrinting(true)` then `setPrinting(false)`.
  - rejects → `notifyError` gets `Error.message`, `setPrinting(false)` still called; non-Error rejection → `"Không thể in báo cáo. Vui lòng thử lại."`.
  - no-op when `report:null`, `range:null`, `isFetching:true`, or `isPrinting:true`.
- `exportReportFile`:
  - success → `setExporting(true)`, `download(range, target)`, `notifySuccess("Đã tải xuống " + filename)`, `setExporting(false)`.
  - failure → `notifyError(error.message)` / fallback `"Không thể xuất file Excel. Vui lòng thử lại."`, exporting reset.
  - no-op when `!range` or `isExporting`.
- `ReportPageShell` (call component directly — no hooks — and/or `renderToStaticMarkup`):
  - `query.error` → alert with `errorMessage(error)` + `Thử lại` button; invoke button `onClick`, assert `refetch` called; children not rendered.
  - `range:null` → no loading/children; rangeError still passed to toolbar.
  - `isPending`/`report:null` → `"Đang tải báo cáo…"`; children not rendered.
  - loaded → children receives `{report, range}`; `isPrinting` true renders `"Đang chuẩn bị…"` and disabled print; no `buildPrintDocument`/`onPrint` hides print; `isExporting` true renders `"Đang xuất…"`; export config labels present.

- [ ] **Step 2: Run shell tests and confirm RED**

Run: `bun test apps/web/src/components/reports/report-page-shell.test.tsx`
Expected: FAIL — modules not found.

- [ ] **Step 3: Implement shell and toolbar; migrate all 9 views**

Move toolbar into `components/reports/reports-toolbar.tsx`, making it presentational per spec §5.5 (imports `@/lib/date-range`). Implement `report-page-shell.tsx` per spec §5.4 (`useReportPage` uses `useNavigate()` + `navigate({ to: route, search: next, replace: true })`; `useReportShell` passes `printService.print` and `toast.success/error` defaults to the runners). Migrate all 9 views to the exact shapes in spec §5.6:
- `OverviewView`: combine overview+products query; `buildBusinessReportDocument` with products/productsUnavailable; export `reportExportConfig("overview")`.
- `ProductsView`: `reportExportConfig("products")`.
- `OperationsView`: `reportExportConfig("operations")`, keep audit navigate callback.
- `PromotionsReportView`: `reportExportConfig("promotions")` + `buildPromotionsReportDocument`.
- `ShiftsView`: `reportExportConfig("shifts")`; keep closed/active inspector states.
- Inventory views: each `inventoryReportExportConfig(section, sectionHint)` using existing section hints (`stock_movement`: `"Nhập – Xuất – Tồn nguyên liệu (1 sheet)"`, `gross_profit`: `"Lãi gộp theo món & theo ngày (2 sheet)"`, `purchasing`: `"Chi phí nhập hàng & biến động giá (1 sheet)"`, `shrinkage`: `"Hao hụt pha chế & chênh lệch kiểm kê (1 sheet)"`) and its builder (`buildGrossProfitPrintDocument(ctx)`, `buildPurchasingPrintDocument(ctx)`, `buildShrinkagePrintDocument(ctx)`, `buildStockMovementPrintDocument({...ctx, filteredRows, filterSummary})`).

Update toolbar/promo tests for new props/imports and any removed `section` prop usage.

- [ ] **Step 4: Run targeted tests and build**

Run: `bun test apps/web/src/components/reports apps/web/src/features/reports/components apps/web/src/features/inventory-reports/components`
Expected: PASS.
Run: `bun run --cwd apps/web build`; fix errors.

- [ ] **Step 5: Confirm all views use the shell**

Run: `grep -rn "useReportPage\|ReportPageShell" apps/web/src/features/reports/components/*-view.tsx apps/web/src/features/inventory-reports/components/*-view.tsx`
Expected: every one of the 9 views imports/uses `useReportPage` and `ReportPageShell`, and no view defines its own `useMidnightRollover`, `isPrinting`, `handlePrint`, or loading/error/retry markup.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/components/reports apps/web/src/features/reports/components apps/web/src/features/inventory-reports/components
git add -u apps/web/src/features/reports/components apps/web/src/features/inventory-reports/components
git commit -m "refactor(web): unify report views on shared page shell"
```

---

### Task 5: Unified Sales Shift Inspector

**Files:**
- Create: `apps/web/src/features/reports/components/shift-inspector.tsx`, `apps/web/src/features/reports/components/shift-inspector.test.tsx`
- Modify: `apps/web/src/features/reports/components/shift-detail-sections.tsx`, `shifts-view.tsx`, `features/shift/components/open-shift-dashboard.tsx`
- Modify tests: `apps/web/src/features/reports/components/reports-views.test.tsx`, `shift-detail-modal.test.tsx`
- Delete: `apps/web/src/features/reports/components/shift-detail-drawer.tsx`, `apps/web/src/features/reports/components/shift-detail-modal.tsx`

**Interfaces:**
- Produces `SalesShiftInspector`, `SalesShiftInspectorContent`, `SalesShiftInspectorProps`, `SalesShiftInspectorContentProps`, `ShiftInspectorPresentation`, `ShiftInspectorView` per spec §5.7.
- `shift-detail-sections.tsx` exports `ShiftSalesSummarySection` and continues exporting all seven section components plus `ShiftDetailKpiGrid`, `ShiftUnpaidPanel`, `formatShiftStaff`, `formatShiftStateLabel`, `formatShiftPlaceLabel`.

- [ ] **Step 1: Write failing shift-inspector tests**

Create `shift-inspector.test.tsx` mocking `useShiftDetail` (real module pattern from `shift-detail-modal.test.tsx`) and `useGetShiftsShiftId` (module mock pattern from `reports-views.test.tsx`):
- OPEN modal: renders `"Chi tiết ca #…"`, `"Đang mở"`, KPI grid, unpaid card, payment methods/categories/orders, `"Không có món chưa thanh toán"`/unpaid content as applicable, and does **not** render `"Bảng đối soát"` or call `useGetShiftsShiftId`.
- CLOSING modal: renders `"Đang đối soát"`, hides unpaid card, does not call `useGetShiftsShiftId`.
- CLOSED drawer with reconciliation audit: mock closed detail with counts/QR observations/discrepancies; renders `"Bảng đối soát"`, `"Lịch sử kiểm đếm tiền mặt"`, `"Lịch sử đối soát VietQR"`, `"Lý do chênh lệch"`, discrepancy note, `"In phiếu kết ca"`, sales summary, and analytics sections.
- CLOSED modal: state `CLOSED`, closed detail hook returns audit → appends reconciliation audit blocks after KPI/analytics and hides unpaid card.
- Closed detail error / analytics error fallback (`role="alert"`, `reportErrorMessage` copy) and `shiftId=null` renders nothing without calling `useShiftDetail`.
- `SalesShiftInspectorContent` drawer close guard: source/nesting check updated to `shift-inspector.tsx` (`<SaleDetailSheet` nested inside `<SheetContent>`, `eventDetails?.cancel()`); keep existing drawer/modal content assertions in `reports-views.test.tsx` / `shift-detail-modal.test.tsx` updated to new module/export names (`SalesShiftInspector`, `SalesShiftInspectorContent`).

- [ ] **Step 2: Run new test and confirm RED**

Run: `bun test apps/web/src/features/reports/components/shift-inspector.test.tsx`
Expected: FAIL — module not found.

- [ ] **Step 3: Implement `shift-inspector.tsx` and shared section changes**

Move `ShiftSalesSummarySection` into `shift-detail-sections.tsx`; replace `formatSignedVND` uses with import from `../lib/format`; add shared `ShiftAnalyticsSections` + `ClosedShiftReconciliation` + `SalesShiftInspectorBody`/`SalesShiftInspector`/`SalesShiftInspectorContent` per spec §5.7. Update `shifts-view.tsx` to mount:
```tsx
<SalesShiftInspector shiftId={selectedShiftId} presentation="drawer" onClose={() => setSelectedShiftId(null)} />
<SalesShiftInspector shiftId={activeDetailShiftId} presentation="modal" live onClose={() => setActiveDetailShiftId(null)} />
```
Update `open-shift-dashboard.tsx` import/call to `SalesShiftInspector shiftId={shift.id} live onClose={...} onNavigateSession={...}`. Delete drawer/modal files.

- [ ] **Step 4: Update old tests and run targeted tests**

Update `shift-detail-modal.test.tsx` and `reports-views.test.tsx` imports to `shift-inspector` (`SalesShiftInspector`, `SalesShiftInspectorContent`, `ShiftSalesSummarySection` from `shift-detail-sections`). Run:
`bun test apps/web/src/features/reports/components`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/reports/components apps/web/src/features/shift/components/open-shift-dashboard.tsx
git add -u apps/web/src/features/reports/components
git commit -m "refactor(web): unify Sales Shift detail into one inspector"
```

---

### Task 6: Final verification and cleanup

**Files:** all touched files.

- [ ] **Step 1: Run all required web checks**

Run in order:
```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```
Expected: lint clean, all tests pass (note exact pass count), build exits 0.

- [ ] **Step 2: Verify deleted symbols and boundaries**

Run:
```bash
git grep -n "GrossProfitReport\|GrossProfitChart\|useGrossProfit\|RecipesRouteView\|ShiftDetailDrawer\|shift-detail-drawer\|gross-profit-report\|gross-profit-chart\|bar-geometry\|inventory/lib/report-range\|use-midnight-rollover" -- apps/web/src
```
Expected: no matches from dead symbols/paths (tests/names of new `GrossProfitReportPanel`/`GrossProfitReportView` may match `GrossProfitReport` substring — check matches are only the live `GrossProfitReportPanel`/`GrossProfitReportView`/`useGrossProfitReport` symbols). Also:
```bash
git grep -n "gross-profit-report\|report-range" -- apps/web/src/features/inventory-reports
```
Expected: no matches.

- [ ] **Step 3: Verify each #99 "Done when" item**

Confirm via code + tests: all 9 views delegate to `ReportPageShell`; shared `lib/date-range.ts` used by reports/inventory/inventory-reports/history; dead files deleted and no backward imports; interface tests exist for shell print busy/error/export/retry, DST/UTC range edges, unified Shift Inspector open/closing/closed audit.

- [ ] **Step 4: Commit any final fixes and confirm clean tree**

```bash
git status --short
```
Expected: clean (or commit only the intended review fixes). Then follow dispatch: push, open PR, wait green CI, squash merge, verify #99 closed.
