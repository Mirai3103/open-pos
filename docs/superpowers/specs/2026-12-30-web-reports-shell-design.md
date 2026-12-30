# Design Specification: Web report page shell, UTC-safe date range, and Sales Shift Inspector

- **Date:** 2026-12-30
- **Status:** Approved (owner delegated end-to-end)
- **Scope:** `apps/web` only — shared `src/lib/date-range.ts`, `src/lib/report-query.ts`, `src/lib/download-blob.ts`, `src/components/reports/**`; `src/features/reports/**`, `src/features/inventory-reports/**`, `src/features/inventory/**` (dead gross-profit removal + live gross-profit move), `src/features/history/lib/period.ts`, and the one-line consumer update in `src/features/shift/components/open-shift-dashboard.tsx`
- **Related:** #99, ADR-086, ADR-088, ADR-089

## 1. Intent

Nine report views (`Overview`, `Products`, `Shifts`, `Operations`, `Promotions`, `StockMovement`, `GrossProfit`, `Purchasing`, `Shrinkage`) repeat the same ~70–95-line page shell: `useMidnightRollover`, URL search range resolution, `useStoreProfile`/session identity, `isPrinting` + `printService.print(doc, "a4")` + error toast, `<ReportsToolbar>`, and error/loading/retry markup. Two inventory report slices duplicate query wrappers and Blob download DOM logic. Three date-range modules carry different calendar math (`reports/lib/period.ts` UTC-safe `calendarDayCount`, `inventory/lib/report-range.ts` DST-sensitive `dayCount`, `history/lib/period.ts` fixed Vietnam +7), and a third copy of `useMidnightRollover` lives in dead `gross-profit-report.tsx`. `inventory-reports` reaches into `inventory` legacy gross-profit files for live presentation/transforms. Closed shifts open `ShiftDetailDrawer` while live shifts open `ShiftDetailModal`; both duplicate the same seven analytics sections, staff/VND formatters, and nested `SaleDetailSheet` close guards, and the drawer calls `useGetShiftsShiftId` directly with a different error formatter.

This refactor extracts one deep Report Page Shell, one UTC-safe Date Range & Midnight Clock module, one shared report query helper, one Blob download helper, one unified Sales Shift Inspector, and deletes the dead legacy gross-profit surface while preserving ADR-086 / ADR-088 / ADR-089 boundaries.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. All 9 report views delegate range resolution, midnight rollover, export, print busy/error handling, and loading/error/retry states to one shared Report Page Shell.
2. One UTC-safe calendar-range and midnight-clock module (`apps/web/src/lib/date-range.ts`) serves `reports`, `inventory`, and `history`; fixes the DST-sensitive `dayCount` in `inventory/lib/report-range.ts`; removes the third `useMidnightRollover` copy; gives inventory's stock period picker midnight rollover.
3. One shared `useReportQuery` wraps all 9 Orval report query hooks; one `downloadBlobFile` replaces the duplicated Blob download DOM logic in both report slices.
4. Consolidate `ShiftDetailDrawer` and `ShiftDetailModal` into one Sales Shift Inspector module that conditionally appends closed-shift reconciliation audit blocks; delete `ShiftDetailDrawer`.
5. Delete dead `GrossProfitReport`, `GrossProfitChart`, `useGrossProfit`, `RecipesRouteView`, and `GrossProfitReport`'s local midnight hook; move live gross-profit presentation (`GrossProfitKpis`, `ReportWarnings`, `ReportItemsTable`) and transforms (`toFigures`, `fillDays`, `toReportItems`, `completenessWarning`, `disabledNotices`, `REFUND_NOTE`, etc.) into `features/inventory-reports`.
6. Interface tests cover Report Page Shell (print busy/error, export, retry), UTC/DST date-range edges, and the unified Shift Inspector (open, closing, closed with reconciliation audit).

### Non-Goals

- No server, Android, guest, POS, staff, command, realtime, or generated API client changes. No new dependencies.
- No change to report endpoint URLs, query parameters, capability gating, Excel sheet contents, or pure `PrintDocument` AST builder outputs.
- No visual redesign of report panels/charts; only the page shell and shift-inspector chrome/sections listed above.
- No business-rule change (money/tax math, discount/completion eligibility, permissions, data migration).

### Anti-Goals

- Core POS (`features/reports`) and Inventory (`features/inventory-reports`) must keep separate endpoints, capabilities, error formatters, export configs, and pure `PrintDocument` builders (ADR-086 / ADR-089).
- `features/inventory-reports` must have zero imports from dead `inventory` gross-profit files or `inventory/lib/report-range.ts`.
- `ShiftDetailDrawer` must not remain as an alias/re-export; live-shift modal presentation, closed-shift drawer presentation, and `PrintHandoverButton` flows must keep working.
- Deleting `shift-detail-modal.tsx` must not touch shift reconciliation behavior; only the import/call site in `open-shift-dashboard.tsx` changes.

## 3. Constraints & Decisions

- **ADR-086 / ADR-088 / ADR-089:** Reports vs Inventory reports keep separate query endpoints/hooks, error message translators, export endpoints/section labels, and pure `PrintDocument` builders. Shared primitives (date range, query wrapper, Blob download, page shell, toolbar) live in neutral locations and know nothing about either slice's endpoints.
- **[call] Neutral locations:** `apps/web/src/lib/date-range.ts` (calendar range + rollover + report URL search range), `apps/web/src/lib/report-query.ts` (`useReportQuery`), `apps/web/src/lib/download-blob.ts` (`downloadBlobFile`), `apps/web/src/components/reports/report-page-shell.tsx` (`useReportPage`, `useReportShell`, `ReportPageShell`, print/export runners), `apps/web/src/components/reports/reports-toolbar.tsx` (moved from `features/reports`). `ReportsToolbar` becomes presentational: shell owns export busy state/toasts.
- **[call] Date-range timezone semantics:** Shared calendar math is UTC-safe and key-based (`Date.UTC(year, month-1, day)` for day counting/iteration), so DST transitions cannot change day counts. Reports/inventory URL ranges keep device-local day boundaries + `tz_offset_minutes` via `toReportApiParams`; history keeps its fixed Vietnam +7 day boundaries via shared `dateKeyAtOffset` / `dayStartAtOffset` / `msUntilNextDayAtOffset` helpers. Both conventions call the same shared calendar primitives; no module reimplements local-midnight or day-count arithmetic.
- **[call] Report range ownership:** `ReportPreset`, `REPORT_PRESETS`, `ReportSearchParams`, `ReportViewMode`, `ResolvedReportRange`, `validateReportSearch`, `resolveReportView`, `resolveReportRange`, `MAX_REPORT_DAYS`, `toReportApiParams`, `currentDate`, `useMidnightRollover` move to `lib/date-range.ts` because all 9 report routes share the same `/_app/manage/reports` search schema. Report formatting helpers (`formatDeltaPct`, `formatPercent`, `formatReportTimestamp`, `formatDurationSeconds`, plus new `formatSignedVND`) move to `features/reports/lib/format.ts`; `features/reports/lib/period.ts` and `use-midnight-rollover.ts` are deleted. Inventory keeps a thin preset adapter (`inventory/lib/range.ts`) that only maps its 4 presets onto shared builders; `inventory/lib/report-range.ts` is deleted and its DST-sensitive `dayCount` is replaced by shared `calendarDayCountFromKeys`.
- **[call] Sales Shift Inspector presentation:** One `apps/web/src/features/reports/components/shift-inspector.tsx` exports `SalesShiftInspector` (query wrapper) and `SalesShiftInspectorContent` (SSR-testable body). `presentation: "drawer" | "modal"` keeps closed-shift inspection in the right-side responsive Sheet drawer and live-shift inspection in the modal; `open-shift-dashboard.tsx` switches its import/call site to `SalesShiftInspector`. Closed-shift reconciliation audit blocks (discrepancy badge + `PrintHandoverButton`, shift metadata starter/approver, reconciliation table, drawer scalar stats, cash-count history, QR-observation history, discrepancy reasons) render via a `ClosedShiftReconciliation` child that is mounted only for drawer presentation or when the reports detail's shift state is `CLOSED`; the closed `useGetShiftsShiftId` query is therefore never issued for OPEN/CLOSING live shifts. Both surfaces reuse one `SaleDetailSheet` close guard and one `reportErrorMessage` formatter.
- **[call] Shift inspector shared sections:** `formatSignedVND` moves to `features/reports/lib/format.ts`; `formatStaff` duplicates collapse to `formatShiftStaff` in `shift-detail-sections.tsx`; `ShiftSalesSummarySection` moves into `shift-detail-sections.tsx`; a shared `ShiftAnalyticsSections` renders payment methods, categories, service modes, promotions, manual discounts, and the orders list for both presentations.
- **[call] Print/export error handling:** The shell owns print `isPrinting` state, the `if (!range || !report || isPrinting || isFetching) return` guard, `printService.print(doc, "a4")`, and error toast (`Error.message` when available, else `"Không thể in báo cáo. Vui lòng thử lại."`). Export success/error toasts and `isExporting` state move from `ReportsToolbar` into the shell; download errors keep `"Không thể xuất file Excel. Vui lòng thử lại."` when the thrown value is not an `Error`. Inventory report views keep their section export labels/hints via slice-owned `ReportExportConfig` values.
- **[call] Dead legacy gross-profit removal:** Delete `inventory/components/gross-profit-report.tsx` (moving `RangePicker` to `inventory/components/range-picker.tsx` because stock card/ledger lists use it), `inventory/components/gross-profit-chart.tsx`, dead `inventory/lib/bar-geometry.ts`, `useGrossProfit` + its unused generated imports in `inventory/api/use-inventory.ts`, and `inventory/components/recipes-view.tsx` (route imports `CostingView` directly; `inventory/lib/recipes-view.ts` stays for `parseRecipesView`). Move `GrossProfitKpis`, `ReportWarnings`, `ReportItemsTable` to `inventory-reports/components/gross-profit-sections.tsx` and live transforms (`toFigures`, `fillDays`, `toReportItems`, `completenessWarning`, `disabledNotices`, `REFUND_NOTE`, `EMPTY_FIGURES`, types) to `inventory-reports/lib/report-data.ts`.
- **Decisions needed resolution:** Closed-shift inspection stays in drawer presentation on responsive layouts while sharing the Sales Shift Inspector module and conditionally appending reconciliation audit blocks; live-shift modal presentation and print handover flows are unchanged. Recorded as `[call]` above. No business-behavior escalation is needed.

## 4. Approaches

| Approach | Trade-off |
|---|---|
| **A. Neutral deep modules + thin feature views (chosen)** | One date-range module, one query wrapper, one download helper, one shell, one toolbar, one inspector. Each report view shrinks to ~12–20 lines that only name its slice endpoint hook, error formatter, export config, print builder, and panel. Requires moving a few shared files and updating imports/tests. |
| B. Keep per-slice shells with a shared hook only | Less file movement, but each view still repeats toolbar/error/loading/print markup and the 9 views keep drifting; fails the "one shared Report Page Shell" done criterion. |
| C. Put shell/toolbar in `features/reports` and let `inventory-reports` import them | Smallest diff but keeps a feature-to-feature dependency and violates the neutral shared location requirement; toolbar would still own report-specific export details. |

Chosen: **A**.

## 5. Interface

### 5.1 `apps/web/src/lib/date-range.ts`

```ts
export const DAY_MS = 86_400_000;
export const VIETNAM_UTC_OFFSET_MINUTES = 420;
export const MAX_REPORT_DAYS = 366;

export type ReportPreset = "today" | "yesterday" | "7d" | "30d" | "month" | "last_month" | "custom";
export type ReportViewMode = "chart" | "table";
export interface ReportSearchParams { preset?: ReportPreset; from?: string; to?: string; view?: ReportViewMode }
export interface DateRange { from: Date; to: Date; fromKey: string; toKey: string; dayCount: number }
export interface ResolvedReportRange extends DateRange { label: string }
export const REPORT_PRESETS: readonly { key: ReportPreset; label: string }[];

export function dateKey(d: Date): string;
export function parseDateKey(key: string): Date | null;
export function parseDateKeyParts(key: string): { year: number; month: number; day: number } | null;
export function dayLabel(key: string): string;
export function formatFullDateKey(key: string): string;
export function localMidnight(d: Date): Date;
export function addDays(d: Date, n: number): Date;
export function calendarDayCount(first: Date, last: Date): number;
export function calendarDayCountFromKeys(fromKey: string, toKey: string): number;
export function dateKeysInRange(fromKey: string, toKey: string): string[];
export function buildDateRange(firstDay: Date, lastDay: Date): DateRange;
export function toReportApiParams(range: DateRange): { from: string; to: string; tz_offset_minutes: number };

export function validateReportSearch(search: Record<string, unknown>): ReportSearchParams;
export function resolveReportView(search: ReportSearchParams): ReportViewMode;
export function resolveReportRange(
  search: ReportSearchParams,
  now: Date,
): { ok: true; range: ResolvedReportRange } | { ok: false; error: string };

export const currentDate: () => Date;
export function msUntilNextLocalMidnight(now: Date): number;
export function useMidnightRollover(): void;

export function dateKeyAtOffset(instant: Date, offsetMinutes: number): string;
export function dayStartAtOffset(instant: Date, offsetMinutes: number): number;
export function msUntilNextDayAtOffset(now: Date, offsetMinutes: number): number;
export function dateKeyToOffsetMidnightMs(key: string, offsetMinutes: number): number | null;
```

`calendarDayCountFromKeys` and `dateKeysInRange` derive day count/iteration from UTC-midnight of the `YYYY-MM-DD` components, never from local millisecond differences. `parseDateKeyParts` validates real calendar dates via `Date.UTC` round-trip. `buildDateRange` builds local-midnight `from`, exclusive next-day `to`, keys, and UTC-safe `dayCount`.

### 5.2 `apps/web/src/lib/report-query.ts`

```ts
export interface ReportApiParams { from: string; to: string; tz_offset_minutes?: number }
export interface ReportQueryConfig<TEnvelope, TData> {
  staleTime: number;
  refetchOnWindowFocus: boolean;
  enabled: boolean;
  select: (res: TEnvelope) => TData;
  placeholderData: typeof keepPreviousData;
}
export interface ReportQueryState<TData> {
  data: TData | undefined;
  isPending: boolean;
  isFetching: boolean;
  error: ApiError | null;
  refetch: () => Promise<unknown>;
}
export interface ReportQueryResult<TData> {
  report: TData | null;
  isPending: boolean;
  isFetching: boolean;
  error: ApiError | null;
  refetch: () => Promise<unknown>;
}

export function useReportQuery<TEnvelope, TData>(
  run: (params: ReportApiParams, config: ReportQueryConfig<TEnvelope, TData>) => ReportQueryState<TData>,
  range: DateRange | null,
  select: (res: TEnvelope) => TData,
): ReportQueryResult<TData>;
```

`staleTime: 30_000`, `refetchOnWindowFocus: false`, `placeholderData: keepPreviousData`; params are `toReportApiParams(range)` or `{ from: "", to: "" }`; `enabled` is `range !== null`.

### 5.3 `apps/web/src/lib/download-blob.ts`

```ts
export function downloadBlobFile(blob: Blob, filename: string): void;
```

Throws `"Trình duyệt không hỗ trợ tải xuống tập tin Excel."` when `window`/`document` is unavailable; otherwise creates an object URL, clicks a hidden anchor with `download = filename`, removes it, and revokes the URL after 1000 ms.

### 5.4 `apps/web/src/components/reports/report-page-shell.tsx`

```ts
export type ReportRoutePath =
  | "/manage/reports"
  | "/manage/reports/products"
  | "/manage/reports/operations"
  | "/manage/reports/shifts"
  | "/manage/reports/promotions"
  | "/manage/reports/stock-movement"
  | "/manage/reports/gross-profit"
  | "/manage/reports/purchasing"
  | "/manage/reports/shrinkage";

export interface ReportPageState {
  search: ReportSearchParams;
  range: ResolvedReportRange | null;
  rangeError: string | null;
  view: ReportViewMode;
  onSearchChange: (next: ReportSearchParams) => void;
}
export interface ReportPageQuery<TReport> {
  report: TReport | null;
  isPending: boolean;
  isFetching: boolean;
  error: unknown;
  refetch: () => void | Promise<unknown>;
}
export interface ReportExportConfig {
  allLabel: string;
  allHint: string;
  sectionLabel: string;
  sectionHint: string;
  download: (range: ResolvedReportRange, target: "all" | "section") => Promise<string>;
}
export interface ReportPrintContext<TReport> {
  storeName: string;
  storeAddress?: string;
  storeHotline?: string;
  periodLabel: string;
  printedBy: string;
  report: TReport;
}
export interface ReportShellConfig<TReport> {
  errorMessage: (error: unknown) => string;
  exportConfig: ReportExportConfig;
  buildPrintDocument?: (context: ReportPrintContext<TReport>) => PrintDocument;
}

export function useReportPage(route: ReportRoutePath): ReportPageState;
export function useReportShell<TReport>(
  page: ReportPageState,
  query: ReportPageQuery<TReport>,
  config: ReportShellConfig<TReport>,
): Omit<ReportPageShellProps<TReport>, "children">;

export interface ReportPageShellProps<TReport> {
  page: ReportPageState;
  query: ReportPageQuery<TReport>;
  errorMessage: (error: unknown) => string;
  exportConfig: ReportExportConfig;
  isPrinting: boolean;
  isExporting: boolean;
  onPrint?: () => void;
  onExport: (target: "all" | "section") => void;
  children: (state: { report: TReport; range: ResolvedReportRange }) => ReactNode;
}
export function ReportPageShell<TReport>(props: ReportPageShellProps<TReport>): ReactElement;

export async function printReportDocument<TReport>(
  request: {
    range: ResolvedReportRange | null;
    report: TReport | null;
    isPrinting: boolean;
    isFetching: boolean;
    store: Omit<ReportPrintContext<TReport>, "report" | "periodLabel" | "printedBy">;
    printedBy: string;
    setPrinting: (value: boolean) => void;
    build: (context: ReportPrintContext<TReport>) => PrintDocument;
  },
  deps?: {
    print?: (doc: PrintDocument, paper: "a4") => Promise<void>;
    notifyError?: (message: string) => void;
  },
): Promise<void>;

export async function exportReportFile(
  request: {
    range: ResolvedReportRange | null;
    isExporting: boolean;
    target: "all" | "section";
    download: (range: ResolvedReportRange, target: "all" | "section") => Promise<string>;
    setExporting: (value: boolean) => void;
  },
  deps?: {
    notifySuccess?: (message: string) => void;
    notifyError?: (message: string) => void;
  },
): Promise<void>;
```

Behavior:
- `useReportPage` calls `useMidnightRollover()`, reads `useSearch({ from: "/_app/manage/reports" })`, `useNavigate()`, resolves the range with `resolveReportRange(search, currentDate())`, and navigates on search changes with `{ to: route, search: next, replace: true }`.
- `useReportShell` reads `useStoreProfile` + `useSessionStore` (`displayName`, `loginCode`), owns `isPrinting`/`isExporting` state, and returns bound `onPrint`/`onExport` handlers plus `isPrinting`/`isExporting`/`errorMessage`/`exportConfig`. `onPrint` is defined only when `buildPrintDocument` is provided and `query.report` is non-null; `printedBy` falls back to `"Nhân viên"` and `storeName` to `"Cửa hàng"`.
- `ReportPageShell` renders `<ReportsToolbar>` with the page/query/print/export props, then:
  - `query.error` → `role="alert"` box with `errorMessage(query.error)` and a `Thử lại` button calling `query.refetch()`;
  - no `range` → no body;
  - `query.isPending || !query.report` → `"Đang tải báo cáo…"` paragraph;
  - otherwise `children({ report, range })`.
- `printReportDocument` no-ops unless `range`, `report`, `!isPrinting`, and `!isFetching` hold; sets printing true, builds the document, awaits `printService.print(doc, "a4")`, calls `notifyError` on failure (`error.message` for `Error`, else `"Không thể in báo cáo. Vui lòng thử lại."`), and always resets printing false.
- `exportReportFile` no-ops when `!range` or `isExporting`; sets exporting true, awaits `download(range, target)`, calls `notifySuccess("Đã tải xuống " + filename)`, calls `notifyError` on failure (`error.message` for `Error`, else `"Không thể xuất file Excel. Vui lòng thử lại."`), and always resets exporting false.

### 5.5 `apps/web/src/components/reports/reports-toolbar.tsx`

Moved from `features/reports/components/reports-toolbar.tsx`; presentational only:

```ts
export interface ReportsToolbarExportConfig {
  allLabel: string;
  allHint: string;
  sectionLabel: string;
  sectionHint: string;
}
export interface ReportsToolbarProps {
  range: ResolvedReportRange | null;
  search: ReportSearchParams;
  onSearchChange: (next: ReportSearchParams) => void;
  rangeError: string | null;
  isFetching: boolean;
  isExporting: boolean;
  onRefresh: () => void;
  onPrint?: () => void;
  isPrinting?: boolean;
  exportConfig: ReportsToolbarExportConfig;
  onExport: (target: "all" | "section") => void;
}
```

The toolbar keeps presets, custom date inputs, view toggle, refresh, print/export buttons, popover open state; export click closes the popover and calls `onExport(target)`; export button shows `"Đang xuất…"` and is disabled while `isExporting`. Section metadata (`SECTION_EXPORT_META`) leaves the toolbar and becomes slice-owned export config factories:
- `features/reports/api/use-reports.ts` exports `reportExportConfig(section: Exclude<ReportExportSection, "all">): ReportExportConfig` using `downloadReportsXLSX`.
- `features/inventory-reports/api/use-inventory-reports.ts` exports `inventoryReportExportConfig(section: Exclude<InventoryReportExportSection, "all">, sectionHint: string): ReportExportConfig` using `downloadInventoryReportsXLSX`.

### 5.6 View shape (all 9)

```tsx
export function ProductsView(): ReactElement {
  const page = useReportPage("/manage/reports/products");
  const query = useProductsReport(page.range);
  const shell = useReportShell(page, query, {
    errorMessage: reportErrorMessage,
    exportConfig: reportExportConfig("products"),
  });
  return (
    <ReportPageShell {...shell}>
      {(report) => <ProductsPanel report={report} isFetching={query.isFetching} view={page.view} />}
    </ReportPageShell>
  );
}
```

- Overview combines `useOverviewReport` + `useProductsReport` into one `ReportPageQuery` (combined `isFetching`, refetch both) and supplies `buildPrintDocument` with `overview: report`, `products`, `productsUnavailable`.
- Promotions supplies `buildPrintDocument` with `buildPromotionsReportDocument`.
- Shifts mounts `<SalesShiftInspector shiftId={selectedShiftId} presentation="drawer" .../>` and `<SalesShiftInspector shiftId={activeDetailShiftId} presentation="modal" live .../>`, plus its shell for `ShiftsPanel`.
- Inventory report views supply `inventoryReportExportConfig(section, hint)` and their `build*PrintDocument` builder (`ctx` spread straight into the builder; stock movement also supplies `filteredRows`/`filterSummary`).

### 5.7 Unified Sales Shift Inspector

`apps/web/src/features/reports/components/shift-inspector.tsx`:

```ts
export type ShiftInspectorPresentation = "drawer" | "modal";
export type ShiftInspectorView = "overview" | "pay_in" | "pay_out" | "unpaid";

export interface SalesShiftInspectorProps {
  shiftId: string | null;
  onClose: () => void;
  presentation?: ShiftInspectorPresentation; // default: live ? "modal" : "drawer"
  live?: boolean;
  onNavigateSession?: (serviceSessionId: string) => void;
}

export interface SalesShiftInspectorContentProps {
  shiftId: string;
  presentation: ShiftInspectorPresentation;
  detail: ReportsShiftDetailResponse | null;
  isPending: boolean;
  isFetching?: boolean;
  error: unknown;
  view?: ShiftInspectorView;
  dismissible?: boolean;
  selectedSaleId?: string;
  canInspectAudit?: boolean;
  onViewChange?: (view: ShiftInspectorView) => void;
  onRefresh?: () => void;
  onClose: () => void;
  onCloseSale?: () => void;
  onSelectSale?: (completedSaleId: string) => void;
  onNavigateSession?: (serviceSessionId: string) => void;
  closedAudit?: ReactNode;
}

export function SalesShiftInspector(props: SalesShiftInspectorProps): ReactElement | null;
export function SalesShiftInspectorContent(props: SalesShiftInspectorContentProps): ReactElement;
```

- `SalesShiftInspector` returns `null` for `shiftId === null` without running queries; otherwise mounts `SalesShiftInspectorBody` keyed by `shiftId` to reset local `view`/`selectedSaleId`.
- Body calls `useShiftDetail(shiftId, { enabled: true, live: Boolean(live) })`, computes `closed = presentation === "drawer" || detail?.shift?.state === "CLOSED"`, and passes `closedAudit={closed ? <ClosedShiftReconciliation shiftId={shiftId} /> : null}`.
- `ClosedShiftReconciliation` calls `useGetShiftsShiftId<ShiftClosedShiftDetailResponse, ApiError>(shiftId, { query: { staleTime: 30_000, select: unwrap, enabled: true } })`; pending → `"Đang tải chi tiết ca…"`; error/no data → `reportErrorMessage(error)` alert; loaded → audit blocks (discrepancy badge + `<PrintHandoverButton shiftId compact />`, metadata, reconciliation table, drawer scalar stats, cash-count history, QR-observation history, discrepancy reasons).
- `SalesShiftInspectorContent` renders chrome:
  - `drawer`: `Sheet`/`SheetContent` header `"Chi tiết ca {SHORT_ID}"` / `"Biên bản đối soát và lịch sử kiểm đếm bất biến"`; `onOpenChange` cancels outer close and clears the selected sale when a sale sheet is open; body = `closedAudit`, sales summary (when `detail?.sales_summary`), cash movements section, analytics error alert (`"Không thể tải đầy đủ phân tích bán hàng và danh sách đơn hàng: " + reportErrorMessage(error)` when `error && !detail`), and `ShiftAnalyticsSections` (when `detail`).
  - `modal`: `Modal` with title `"Chi tiết ca #{SHORT_ID}"`, state badge, opener/opened-at, refresh/close buttons; body = existing loading/no-data/error states, transient refresh alert, KPI grid + unpaid card + drill-down views, `ShiftAnalyticsSections`, and `{closedAudit}` appended when closed.
  - Both nest `<SaleDetailSheet saleId={selectedSaleId} onClose={onCloseSale} canInspectAudit={canInspectAudit} />`; modal's `dismissible` is `!selectedSaleId`.
- Shared `ShiftAnalyticsSections({ detail, onSelectSale })`: payment methods card, categories table + service modes/promotions/manual-discount cards, orders section (`"Danh sách đơn hàng trong ca"`).
- `shift-detail-sections.tsx` gains exported `ShiftSalesSummarySection` and uses `formatSignedVND`/`formatShiftStaff` from `features/reports/lib/format.ts` / itself; `shift-detail-drawer.tsx` and `shift-detail-modal.tsx` are deleted.

### 5.8 Deleted/moved legacy inventory files

| Path | Action |
|---|---|
| `features/inventory/components/gross-profit-report.tsx` | Delete; `RangePicker` → `features/inventory/components/range-picker.tsx`; `useMidnightRollover` → shared; `GrossProfitKpis`/`ReportWarnings`/`ReportItemsTable` → `features/inventory-reports/components/gross-profit-sections.tsx` |
| `features/inventory/components/gross-profit-chart.tsx` | Delete |
| `features/inventory/lib/bar-geometry.ts` | Delete (only dead chart + its test used it) |
| `features/inventory/api/use-inventory.ts` | Delete `useGrossProfit`, `selectReport`, and unused gross-profit generated imports; `reportParams` → shared `toReportApiParams`; `ReportRange` → `DateRange` |
| `features/inventory/components/recipes-view.tsx` | Delete; `routes/_app/manage/recipes.tsx` imports `CostingView` directly |
| `features/inventory/lib/report-range.ts` | Delete; date/range → shared `lib/date-range.ts`; inventory preset adapter → `features/inventory/lib/range.ts`; transforms → `features/inventory-reports/lib/report-data.ts` |
| `features/inventory/components/use-period.ts` | Use shared `useMidnightRollover`, `RangePicker` from new file, `range` adapter; add rollover |
| `features/inventory/lib/{stock,stock-card,receipt-draft}.ts`, `components/{ledger-lists,stock-card-sheet}.tsx` | Import shared date helpers / `RangePicker` from new locations |
| `features/inventory/components/gross-profit-components.test.tsx` | Delete; surviving `RangePicker`/gross-profit section assertions move to `inventory-reports/components/gross-profit-sections.test.tsx` and `inventory/components/range-picker.test.tsx` |

## 6. Implementation order

1. **Shared date range + clock:** create `lib/date-range.ts` and tests; update `reports/lib/period.ts` (formatting only) → `reports/lib/format.ts`; replace reports/inventory/history range code and imports; delete `period.ts`, `use-midnight-rollover.ts`, `inventory/lib/report-range.ts`; create `inventory/lib/range.ts` + `lib/range-picker` move; delete dead gross-profit components and move live gross-profit sections/transforms into `inventory-reports`; update routes/tests.
2. **Query/download helpers:** `lib/report-query.ts` + rewrite `use-reports.ts`/`use-inventory-reports.ts` wrappers; `lib/download-blob.ts` used by both download functions; tests.
3. **Report Page Shell:** create `components/reports/reports-toolbar.tsx` (moved/presentational) and `report-page-shell.tsx`; add `reportExportConfig` / `inventoryReportExportConfig`; rewrite all 9 view components onto `useReportPage`/`useReportShell`/`ReportPageShell`; tests for shell.
4. **Sales Shift Inspector:** create `shift-inspector.tsx`; move `ShiftSalesSummarySection`, shared formatters/analytics; update `shifts-view.tsx`, `open-shift-dashboard.tsx`; delete `shift-detail-drawer.tsx`/`shift-detail-modal.tsx`; update/add tests (open, closing, closed with reconciliation audit).
5. **Cleanup/check:** run lint/tests/build; grep for deleted symbols/imports; update any remaining tests.

## 7. Test strategy

- `apps/web/src/lib/date-range.test.ts`: migrated report range/search/view tests; `calendarDayCount`/`calendarDayCountFromKeys` across US/UTC DST transition dates (spring and fall), leap-year boundary, 366-day max, `dateKeysInRange` exact UTC-key iteration, `buildDateRange` half-open bounds, local midnight rollover (`now + msUntilNextLocalMidnight(now) === next local date`), Vietnam fixed-offset key/midnight/year-boundary tests.
- `apps/web/src/features/reports/lib/format.test.ts`: migrated `formatDeltaPct`/`formatPercent` tests + `formatSignedVND`.
- `apps/web/src/features/inventory/lib/range.test.ts`: inventory presets, custom validation, DST range dayCount (`2026-03-07`→`2026-03-09` = 3), 366/367-day limit.
- `apps/web/src/features/inventory-reports/lib/report-data.test.ts`: migrated `toFigures`/`fillDays`/`completenessWarning`/`disabledNotices`/`REFUND_NOTE`/`toReportItems` tests.
- `apps/web/src/features/history/lib/period.test.ts`: existing VN +7 history assertions stay green through shared helpers.
- `apps/web/src/components/reports/report-page-shell.test.tsx`: `useReportQuery` mapping/config/select/enabled; pure `printReportDocument` busy guard/no-op, success `print(doc, "a4")` + busy toggles, error toast message/fallback; `exportReportFile` success filename toast, error toast, busy/no-range no-op; `ReportPageShell` SSR states: error alert + retry button invoking `refetch`, loading state, children render with report/range, range error, print button busy/disabled (`"Đang chuẩn bị…"`), export busy (`"Đang xuất…"`), no print button without builder.
- `apps/web/src/features/reports/components/shift-inspector.test.tsx` + updated `reports-views.test.tsx`/`shift-detail-modal.test.tsx`: unified inspector renders OPEN and CLOSING modal states (state badge, KPI grid, unpaid card only for OPEN, no closed-audit for open), drawer closed state with reconciliation audit (recon table, cash counts, QR observations, discrepancies, print handover), closed modal appends audit, closed-detail query disabled for open modal; SaleDetailSheet close guard/source nesting updated to new file.
- `apps/web/src/lib/download-blob.test.ts`: anchor download/click/remove + URL revoke with stubbed `document`/`window`/`URL` (restored after).
- All checks: `bun run --cwd apps/web lint`, `bun run --cwd apps/web test`, `bun run --cwd apps/web build`.

## 8. Verification

- Re-read #99 "Done when": all 9 views use `ReportPageShell`; one `lib/date-range.ts` is imported by reports/inventory/inventory-reports/history; dead `GrossProfitReport`, `GrossProfitChart`, `useGrossProfit`, `RecipesRouteView`, `ShiftDetailDrawer`, `shift-detail-modal` are gone with no imports from `inventory-reports` into `inventory/lib/report-range` or `gross-profit-report`; tests cover shell print busy/error/export/retry, UTC/DST edges, unified Shift Inspector open/closing/closed.
- `git grep` for deleted symbols/import paths returns no matches (`gross-profit-report`, `gross-profit-chart`, `bar-geometry`, `report-range`, `use-midnight-rollover`, `useGrossProfit`, `RecipesRouteView`, `ShiftDetailDrawer`, `shift-detail-modal`, `shift-detail-drawer`).
- Verify `apps/web/src/features/inventory-reports/**` has zero imports from `features/inventory/components/gross-profit-*` or `features/inventory/lib/report-range`.
- Confirm ADR-086/088/089 boundaries: reports/inventory-reports hooks/configs/builders stay slice-local; neutral modules import neither slice's endpoints.
- Lint, full web test suite, and production build pass with fresh output.
- PR against `master` closes #99; CI green; squash merge; issue state closed verified.
