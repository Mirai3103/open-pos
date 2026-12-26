# Report Charts Upgrade & Chart/Table View Toggle — Design Spec

**Date:** 2026-12-26  
**Scope:** Frontend (`apps/web`) — all 8 report tabs (4 Business Reports + 4 Inventory Reports). Zero backend/API/SQL changes.  
**Related Specs:**  
- `docs/superpowers/specs/2026-12-26-reports-core-pos-design.md`  
- `docs/superpowers/specs/2026-12-26-reports-inventory-design.md`

---

## 1. Problem & Goals

Today, the `/manage/reports/*` suite relies on hand-rolled HTML/CSS bar charts (`ReportBarChart` and `GrossProfitChart`), simple progress bars for share breakdowns, and table-only views on 5 of the 8 tabs (`Products`, `Shifts`, `Operations`, `Stock Movement`, `Shrinkage`). Users cannot switch cleanly between an executive visual summary and a dense tabular audit view.

### Goals
1. Add a **2-state segmented view toggle (`Biểu đồ` | `Bảng`)** in `ReportsToolbar`, synced across all 8 report tabs via URL search params (`?view=table`, defaulting to `"chart"`).
2. Introduce **Recharts** wrapped with the official **`shadcn/ui` Chart** component (`ChartContainer`, `ChartTooltip`, `ChartLegend`) styled with theme-aware CSS variables (`--chart-1..5`) for both Light (*cream & roast*) and Dark (*espresso*) themes.
3. Equip **every one of the 8 report tabs** with purpose-built visualizations matched to its data shape (Area/Line, Composed Bar+Line, Stacked Bar, Horizontal Top-N Bar, Diverging Bar, Donut with center KPI, KDS Stage Bar) while keeping **KPI cards, notices/banners, print, and Excel export** intact in both modes.
4. Reuse 100% of existing API responses—no Go server, SQL, or OpenAPI schema changes.

### Non-Goals
- No custom chart-type picker per chart (each metric uses its single best-fit visualization; small metric switches like *Doanh thu / Số lượng* on Top-N rankings are included where natural).
- No backend aggregation changes (e.g., no new daily time series endpoints for Operations or Shrinkage).
- No changes to A4 print builders or XLSX export payloads; both always export full report data regardless of the active `Biểu đồ` / `Bảng` toggle.
- No removal of legacy `apps/web/src/features/inventory/components/gross-profit-chart.tsx` or `bar-geometry.ts` if still referenced by `gross-profit-report.tsx` and its unit tests.

---

## 2. Architecture Overview

### 2.1 Library & Design Tokens
- **Package:** `recharts` (React 19-compatible release) + official `shadcn/ui` `chart` component installed to `apps/web/src/components/ui/chart.tsx`.
- **Bundle isolation:** Recharts is imported only within `/manage/reports/*` feature components so Vite code-splits it out of POS, KDS, Shift, and Guest bundles.
- **Chart Color Palette (`apps/web/src/index.css`):**
  Define 5 semantic hex chart variables in `:root` and `.dark`, mapped in `@theme inline` as `--color-chart-1` .. `--color-chart-5`:

| Token | Light (`:root`, on `#fffdf9` card) | Contrast | Dark (`.dark`, on `#241811` card) | Contrast | Semantic Role |
| :--- | :--- | :---: | :--- | :---: | :--- |
| `--chart-1` | `#6b3a1e` (Roast Espresso) | 9.19:1 | `#d9a66b` (Golden Crema) | 7.92:1 | Primary metric (revenue, spend, primary series) |
| `--chart-2` | `#2a7348` (Forest Matcha) | 5.67:1 | `#6fbf8a` (Soft Sage) | 7.82:1 | Positive / profit / VietQR / price decrease |
| `--chart-3` | `#376785` (Slate Blue) | 6.01:1 | `#79b4d9` (Mist Blue) | 7.70:1 | Secondary axis (order count, receipts, prepared goods) |
| `--chart-4` | `#b87619` (Warm Amber) | 3.66:1 | `#f2c14e` (Warm Gold) | 10.31:1 | Cost of goods / auxiliary breakdown / warning |
| `--chart-5` | `#b42318` (Deep Crimson) | 6.47:1 | `#f07167` (Coral Red) | 5.98:1 | Loss / negative profit / discrepancy / price increase / shrinkage |

All 10 values exceed WCAG 2.1 non-text graphics contrast (`>= 3.0:1`) against `--card`, enforced automatically in `apps/web/src/lib/theme-contrast.test.ts`.

### 2.2 URL Search Params & Toolbar Toggle
- **`apps/web/src/features/reports/lib/period.ts`:**
  - Export `export type ReportViewMode = "chart" | "table";`
  - Extend `ReportSearchParams` with `view?: ReportViewMode;`.
  - Update `validateReportSearch(search)` to preserve `view: "table"` or `view: "chart"` (dropping unknown values).
  - Export `resolveReportView(search: ReportSearchParams): ReportViewMode` returning `search.view === "table" ? "table" : "chart"`.
- **`apps/web/src/features/reports/components/reports-toolbar.tsx`:**
  - Place a 2-option segmented toggle at the start of the right-hand action cluster:
    `[ Biểu đồ | Bảng ]  [ Làm mới ]  [ In báo cáo ]  [ Xuất Excel ▾ ]`
  - Touch-friendly height (`h-12 min-h-[48px]`), `role="radiogroup"` with `aria-label="Chế độ hiển thị báo cáo"`, each option `role="radio"` with `aria-checked`, icons `BarChart3` (*Biểu đồ*) and `Table2` (*Bảng*).
  - Clicking toggles `onSearchChange({ ...search, view: next === "chart" ? undefined : "table" })`, preserving `preset`, `from`, and `to`. Because `/_app/manage/reports` validates and shares search params across all 8 child routes, switching tabs keeps the selected mode.

### 2.3 View Mode Contract Across Panels
Every pure presentational panel accepts `view?: ReportViewMode` (default `"chart"`):
- **Always rendered (both modes):** active-session/active-shift banners, KPI summary grid, inventory/costing disclosure and disabled-interval notices.
- **`view === "chart"`:** responsive grid of Recharts visualizations; long detail tables are hidden so the screen stays scannable.
- **`view === "table"`:** full detail tables (including existing search inputs, category/kind filter chips, sort selects, expandable size rows, shift detail drawer triggers, audit log links, and direct daily/hourly tables previously hidden inside `<details>`).

---

## 3. Shared Chart Primitives

Located under `apps/web/src/features/reports/components/charts/`:

1. **`chart-format.ts`** — Pure, unit-tested helpers:
   - `formatCompactVND(value: number): string` — compact axis ticks (`0`, `500k`, `1,2tr`, `1,5tỷ`, `-250k`).
   - `formatCompactNumber(value: number): string` — compact count ticks (`0`, `1,2k`).
   - `safeFinite(value: number | null | undefined, fallback = 0): number` — strips `NaN`/`Infinity`/`undefined`.
   - `rollupTopSlices<T>(rows, limit, getValue, otherLabel)` — groups small Donut slices beyond `limit` (default `5`) into `"Khác"`.
   - `xAxisTickInterval(pointCount: number): number` — adaptive X-axis label density for 1–366 points (targeting ~6–8 visible labels).
   - `shouldAnimate(pointCount: number): boolean` — returns `pointCount <= 90` to keep long-range charts responsive.

2. **`chart-card.tsx`** — Shared section wrapper (`rounded-2xl border border-border bg-card p-4 shadow-2xs`):
   - Renders `title`, optional `subtitle`, optional header `action` slot (e.g., compact segmented metric toggle like *Doanh thu / Số lượng*), and unified dashed `emptyMessage` state when `isEmpty` is true.

3. **`time-series-chart.tsx`** — Covers time-ordered Bar, Area, Stacked Bar, Diverging Bar, and Composed (Bar/Area + secondary Line axis):
   - Uses `ChartContainer` + Recharts `ComposedChart` / `BarChart` / `AreaChart`.
   - Supports optional right Y-axis (`secondarySeries`) for order count / receipt count alongside VND left Y-axis.
   - Automatically renders a visible `ReferenceLine y={0}` when any data point is negative and colors negative bars with `var(--chart-5)`.
   - Renders rich multi-row tooltip (`ChartTooltipContent`) with exact VND / unit formatting and optional custom detail rows.
   - Optional `onPointClick(point)` handler (used by Shifts charts to open `ShiftDetailDrawer`).

4. **`donut-share-chart.tsx`** — Donut chart + structured legend:
   - Uses `ChartContainer` + Recharts `PieChart` / `Pie` (`innerRadius`, `outerRadius`, `paddingAngle`).
   - Centered total label + formatted value inside the ring.
   - Accessible side legend (stacks below on narrow viewports) displaying color swatch, label, formatted value, and `%` share.

5. **`horizontal-rank-chart.tsx`** — Top-N horizontal bar chart & diverging horizontal bar chart:
   - Supports standard positive ranking (sorted top N, default 10) and diverging mode around `x={0}` (e.g., purchasing price change `%`, gross profit/loss per item) where positive/negative tones are configurable (`positiveTone` / `negativeTone`, supporting `invertTone` for price increases = red, decreases = green).
   - Dynamic height scaled to item count (`Math.max(200, items.length * 36 + 24)`), truncated Y-axis labels with full name & metrics in tooltip.

6. **`kds-stage-chart.tsx`** — Compact KDS prep-time stage breakdown:
   - Horizontal stacked stage bar showing *Chờ bắt đầu* (`avg_wait_seconds`) → *Pha chế* (`avg_prep_seconds`) → *Chờ giao* (`avg_handoff_seconds`), alongside *Tổng TB* (`avg_total_seconds`), *P90* (`p90_total_seconds`), and waste-rate indicator.

---

## 4. Per-Tab Chart & Table Specification (All 8 Tabs)

### Business Reports (`apps/web/src/features/reports/components/`)

| Tab | `view="chart"` (Default) | `view="table"` |
| :--- | :--- | :--- |
| **1. Tổng quan** (`overview-view.tsx`) | • **Single day (`dayCount === 1`):** Composed Chart — *Doanh thu & số đơn theo giờ* (Bar `net_revenue_vnd` + Line `sales_count` on 24h axis).<br>• **Multi-day (`dayCount > 1`):** Area+Line Composed Chart — *Xu hướng doanh thu & số đơn theo ngày* (gradient Area `net_revenue_vnd` + Line `sales_count`, tooltip includes Tiền mặt ròng & VietQR ròng) **+** Bar Chart — *Khung giờ cao điểm (00h–23h)*.<br>• **2-col row below:** Donut *Phương thức thanh toán* (center: tổng thực thu ròng) **+** Donut *Hình thức phục vụ* (center: tổng đơn). | • 2-col breakdown cards/tables: *Phương thức thanh toán* & *Hình thức phục vụ*.<br>• *Chi tiết theo ngày* (`DailyBreakdownTable`).<br>• *Chi tiết theo giờ* (24h table: Giờ, Số đơn, Số món, Doanh thu thuần). |
| **2. Thực đơn** (`products-view.tsx`) | • **2-col top row:** Donut *Tỷ trọng doanh thu theo nhóm món* (Top 5 + "Khác", center: tổng doanh thu thuần) **+** Horizontal Bar *Top 10 món bán chạy* (metric switch: *Doanh thu* / *Số lượng*).<br>• **Full-width below:** Horizontal Bar *Top 10 Topping & Tùy chọn* (by `selection_count`, tooltip shows `surcharge_total_vnd`). | • *Tỷ trọng theo nhóm món* summary.<br>• *Xếp hạng món bán* (search, category filter, sort, expandable size breakdown, zero-mover badges).<br>• *Topping & Tùy chọn đã bán* table. |
| **3. Ca làm việc** (`shifts-view.tsx`) | • **Stacked Bar:** *Thực thu theo từng ca (Tiền mặt vs VietQR)* — net cash (`cash_payment - cash_refund - cash_payment_void`) stacked with net QR (`manual_qr_payment - manual_qr_refund - manual_qr_payment_void`) per closed shift.<br>• **Diverging Bar:** *Chênh lệch đối soát theo ca* — cash diff & QR diff around zero baseline (`cash_difference_vnd`, `manual_qr_received_difference_vnd + manual_qr_refunded_difference_vnd`).<br>• Clicking any shift bar opens `ShiftDetailDrawer`. If `shifts.length > 30`, plots the 30 most recent closed shifts with a subtitle note pointing to `Bảng` for full history. | • *Danh sách ca đã đóng* table (clickable rows opening `ShiftDetailDrawer` & handover printing). |
| **4. Vận hành** (`operations-view.tsx`) | • **2-col top row:** Donut *Cơ cấu giá trị thất thoát theo loại* (Hủy món, Làm hỏng, Comp, Hoàn tiền, Hủy TT; Remake excluded from total & noted as informational) **+** Horizontal Bar *Top lý do thất thoát* (by `amount_vnd`, tooltip shows kind + count).<br>• **2-col bottom row:** `KdsStageChart` *Cấu trúc thời gian pha chế (KDS)* (Chờ → Pha chế → Chờ giao + P90) **+** Horizontal Bar *Hiệu suất nhân viên* (metric switch: *Tiền thu* / *Ly pha* / *Đơn đóng*). | • *Thất thoát theo lý do* table.<br>• *Tốc độ pha chế (KDS)* 8-stat grid.<br>• *Hoạt động nhân viên* table.<br>• *Sự cố gần đây* list (with *Xem nhật ký* audit links). |

### Inventory Reports (`apps/web/src/features/inventory-reports/components/`)

| Tab | `view="chart"` (Default) | `view="table"` |
| :--- | :--- | :--- |
| **5. Nhập – Xuất – Tồn** (`stock-movement-view.tsx`) | • **2-col top row:** Bar Chart *Luân chuyển giá trị kho trong kỳ* (4 bars: Tồn đầu kỳ, Nhập kho, Xuất bán, Tồn cuối kỳ) **+** Donut *Cơ cấu giá trị tồn cuối kỳ theo loại* (Nguyên liệu thô vs Bán thành phẩm, positive closing values only).<br>• **Full-width below:** Horizontal Bar *Top 10 nguyên liệu giá trị tồn cuối kỳ cao nhất* (positive `closing_value_vnd`). | • *Chi tiết nhập – xuất – tồn* table with existing search input and filter chips (Loại, Chỉ hiện có phát sinh, Hiện NL đã ngưng). |
| **6. Lãi gộp** (`gross-profit-report-view.tsx`) | • **Composed Chart:** *Doanh thu, Giá vốn & Lãi gộp theo ngày* — grouped Bars for Doanh thu (`--chart-1`) & Giá vốn (`--chart-4`) + Line for Lãi gộp (`--chart-2`, zero reference line when negative; tooltip shows Doanh thu, Giá vốn, Lãi gộp, Biên `%`).<br>• **Diverging Horizontal Bar:** *Top 10 món theo lãi gộp* (metric switch: *Lãi cao nhất* / *Lãi thấp & lỗ*, negative profit bars in `--chart-5`). | • *Lãi gộp theo ngày* table (rendered directly, not hidden in `<details>`).<br>• *Lãi gộp theo món* (`ReportItemsTable`). |
| **7. Nhập hàng** (`purchasing-view.tsx`) | • **Area + Line Composed Chart:** *Chi phí nhập hàng & số phiếu theo ngày* (Area `spend_vnd` + Line `receipt_count`).<br>• **2-col bottom row:** Donut *Tỷ trọng chi phí nhập theo nguyên liệu* (Top 5 + "Khác", center: tổng chi nhập hàng) **+** Diverging Horizontal Bar *Biến động giá nhập (%)* (only ingredients with finite non-null `price_change_pct`; price increase right in `--chart-5`, decrease left in `--chart-2`). | • *Chi phí nhập theo nguyên liệu* table.<br>• *Chi phí nhập theo ngày* table (rendered directly). |
| **8. Hao hụt & Kiểm kê** (`shrinkage-view.tsx`) | • **2-col row:** Donut *Cơ cấu hao hụt theo nhóm lý do* (Pha hỏng, Hư hỏng, Hết hạn, Kiểm kê/Khác; center: tổng giá trị hao hụt) **+** Horizontal Bar *Top 10 nguyên liệu hao hụt nhiều nhất* (by `total_loss_value_vnd` in `--chart-5`). | • *Phân tích theo lý do* table.<br>• *Nguyên liệu hao hụt nhiều nhất* table.<br>• *Nhật ký điều chỉnh gần đây* table (with truncation notice when applicable). |

---

## 5. Edge Cases & Reliability

1. **Empty / All-Zero Datasets:** Every chart checks whether any series has a finite non-zero value; if not, `ChartCard` renders its dashed Vietnamese empty state instead of an empty axis or blank donut.
2. **Negative & NaN Values:**
   - All numeric inputs pass through `safeFinite()` so `NaN`/`undefined` never propagates to SVG attributes or labels.
   - Donut charts ignore `<= 0` slices (if all slices are `<= 0`, show empty state—never draw a negative wedge).
   - Time-series and horizontal charts automatically show a `0` reference line and switch negative bars to `--chart-5`.
3. **Dense Ranges (up to 366 days):**
   - `xAxisTickInterval(points.length)` caps visible X ticks to ~6–8 labels so dates never overlap.
   - `shouldAnimate(points.length)` disables SVG transitions above 90 points to keep rendering snappy.
   - Dots on `Area`/`Line` are hidden by default (`dot={false}` when `points.length > 14`, `activeDot={{ r: 4 }}`).
4. **SSR Test Compatibility (`bun test`):**
   - Recharts `ResponsiveContainer` receives `initialDimension={{ width: 640, height: 240 }}` (Recharts v3) / explicit min-height container so `renderToStaticMarkup` and `renderToString` execute cleanly without warnings or crashes.
   - Chart cards emit semantic titles, subtitles, empty-state text, and legend labels in HTML so SSR tests can assert both `view="chart"` and `view="table"` outputs deterministically.
5. **Cleanup:**
   - Remove `apps/web/src/features/reports/components/bar-chart.tsx` once `OverviewPanel` and `PurchasingPanel` migrate off `ReportBarChart`.
   - Keep `apps/web/src/features/inventory/components/gross-profit-chart.tsx` untouched if `gross-profit-report.tsx` still imports it.

---

## 6. Verification & Testing Plan

1. **Pure Helper & URL Tests:**
   - `apps/web/src/features/reports/components/charts/chart-format.test.ts`: test `formatCompactVND`, `rollupTopSlices`, `xAxisTickInterval`, `safeFinite`, negative & zero edge cases.
   - `apps/web/src/features/reports/lib/period.test.ts`: test `validateReportSearch` and `resolveReportView` for missing, `"chart"`, `"table"`, and invalid `view` values.
2. **Theme Contrast Tests:**
   - `apps/web/src/lib/theme-contrast.test.ts`: verify `--chart-1..5` are declared as hex colors in both `:root` and `.dark` and achieve `>= 3.0:1` contrast against `--card`.
3. **Panel & Toolbar SSR Tests:**
   - Update `reports-views.test.tsx`, `overview-view.test.tsx`, and `inventory-reports-views.test.tsx` to cover:
     - `ReportsToolbar` renders the `Biểu đồ` / `Bảng` radiogroup with accurate `aria-checked`.
     - All 8 panels render chart sections when `view="chart"` (default) and render detail tables (hiding chart sections) when `view="table"`, keeping KPIs & warnings visible in both modes.
4. **Static Checks & Visual QA:**
   - Run `bun test`, `bun run lint`, and `bun run build` inside `apps/web`.
   - Visually inspect all 8 tabs in both `Biểu đồ` and `Bảng` modes across Light & Dark themes and desktop/tablet widths.
